package workbench

import (
	"bufio"
	"bytes"
	"context"
	"encoding/csv"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/components"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/text"
	"github.com/vivaui/viva/ui"
	"motty/internal/dbclient"
)

const (
	databaseImportMaxBytes      = 4 << 20
	databaseImportMaxRows       = 1000
	databaseImportMaxColumns    = 64
	databaseImportMaxFieldBytes = 64 << 10
	databaseRedisSetScript      = `local kind = redis.call('TYPE', KEYS[1])['ok']
local ttl = redis.call('PTTL', KEYS[1])
if ttl == -2 or ttl == 0 then
  return 0
end
if kind ~= 'string' then
  return redis.error_reply('key is not a string')
end
if ttl > 0 then
  redis.call('SET', KEYS[1], ARGV[1], 'PX', ttl)
else
  redis.call('SET', KEYS[1], ARGV[1])
end
return 1`
)

type databaseEditField struct {
	column string
	value  text.Editor
	field  ui.Field
	null   bool
	mode   string
}

type databasePendingWrite struct {
	title         string
	message       string
	statement     string
	args          []any
	parameterized bool
	refresh       bool
	redisKey      string
	redisDelete   bool
	redisEditor   bool
	redisBrowser  bool
	batch         *databaseBatchPlan
	importContext *databaseImportContext
}

type databaseImportData struct {
	columns []string
	rows    [][]any
}

func databaseQualifiedMySQLTable(database, table string) string {
	quoted := quoteMySQLIdentifier(table)
	if database != "" {
		quoted = quoteMySQLIdentifier(database) + "." + quoted
	}
	return quoted
}

func databaseResultIsNull(result dbclient.Result, row, column int) bool {
	return row >= 0 && row < len(result.Nulls) && column >= 0 && column < len(result.Nulls[row]) && result.Nulls[row][column]
}

func databaseOriginalRowArgs(result dbclient.Result, row int) ([]any, error) {
	if row < 0 || row >= len(result.Rows) || len(result.Rows[row]) != len(result.Columns) {
		return nil, errors.New("invalid result row")
	}
	args := make([]any, len(result.Columns))
	for column := range args {
		if databaseResultIsNull(result, row, column) {
			continue
		}
		if row < len(result.MatchRows) && column < len(result.MatchRows[row]) {
			args[column] = result.MatchRows[row][column]
		} else {
			args[column] = result.Rows[row][column]
		}
	}
	return args, nil
}

func databaseUpdateStatement(table string, result dbclient.Result, row int, fields []databaseEditField) (string, []any, bool, error) {
	if table == "" || row < 0 || row >= len(result.Rows) || len(result.Rows[row]) != len(result.Columns) || len(fields) != len(result.Columns) {
		return "", nil, false, errors.New("invalid row editor state")
	}
	original, err := databaseOriginalRowArgs(result, row)
	if err != nil {
		return "", nil, false, err
	}
	changed := false
	args := make([]any, 0, len(fields)*2)
	set := make([]string, 0, len(fields))
	where := make([]string, len(fields))
	seen := make(map[string]bool, len(fields))
	for column, field := range fields {
		if field.column == "" || seen[field.column] {
			return "", nil, false, errors.New("result columns are empty or ambiguous")
		}
		seen[field.column] = true
		if field.column != result.Columns[column] {
			return "", nil, false, errors.New("result columns changed while editing")
		}
		var value any
		if !field.null {
			value = field.value.String()
		}
		if field.null != databaseResultIsNull(result, row, column) || !field.null && value != result.Rows[row][column] {
			changed = true
			args = append(args, value)
			set = append(set, quoteMySQLIdentifier(field.column)+" = ?")
		}
		where[column] = quoteMySQLIdentifier(field.column) + " <=> ?"
	}
	if !changed {
		return "", nil, false, nil
	}
	args = append(args, original...)
	return "UPDATE " + table + " SET " + strings.Join(set, ", ") + " WHERE " + strings.Join(where, " AND "), args, true, nil
}

func databaseDeleteStatement(table string, result dbclient.Result, row int) (string, []any, error) {
	args, err := databaseOriginalRowArgs(result, row)
	if err != nil || table == "" || len(result.Columns) == 0 {
		return "", nil, errors.New("invalid row selection")
	}
	where := make([]string, len(result.Columns))
	seen := make(map[string]bool, len(result.Columns))
	for column, name := range result.Columns {
		if name == "" || seen[name] {
			return "", nil, errors.New("empty or ambiguous result column")
		}
		seen[name] = true
		where[column] = quoteMySQLIdentifier(name) + " <=> ?"
	}
	return "DELETE FROM " + table + " WHERE " + strings.Join(where, " AND "), args, nil
}

func databaseRedisSetStatement(key, value, ttl string) (string, error) {
	seconds, err := strconv.ParseInt(strings.TrimSpace(ttl), 10, 64)
	if err != nil || seconds < -1 {
		return "", errors.New("invalid Redis TTL")
	}
	if seconds == 0 {
		return "", errors.New("the Redis key has expired")
	}
	return "EVAL " + quoteRedisArgument(databaseRedisSetScript) + " 1 " + quoteRedisArgument(key) + " " + quoteRedisArgument(value), nil
}

func (w *databaseWindow) selectedRedisInspection() (key, kind, ttl string, ok bool) {
	row := w.table.Selected()
	if w.profile.Kind != dbclient.Redis || row < 0 || row >= len(w.result.Rows) || len(w.result.Rows[row]) < 4 || len(w.result.Columns) < 4 || w.result.Columns[0] != "Key" || w.result.Columns[1] != "Type" || w.result.Columns[2] != "TTL" {
		return "", "", "", false
	}
	return databaseResultCell(w.result, row, 0), databaseResultCell(w.result, row, 1), databaseResultCell(w.result, row, 2), true
}

func (w *databaseWindow) canEditResult() bool {
	if w.running || w.client == nil || w.table.Selected() < 0 || w.result.ValueTruncated {
		return false
	}
	if w.profile.Kind == dbclient.Redis {
		_, kind, _, ok := w.selectedRedisInspection()
		return ok && (strings.EqualFold(kind, "string") || databaseRedisEditorKind(kind))
	}
	return w.browseTable != "" && len(w.result.Columns) > 0
}

func (w *databaseWindow) canDeleteResult() bool {
	if w.hasBatchSelection() {
		return true
	}
	if w.running || w.client == nil || w.table.Selected() < 0 || w.result.ValueTruncated {
		return false
	}
	if w.profile.Kind == dbclient.Redis {
		_, _, _, ok := w.selectedRedisInspection()
		return ok
	}
	return w.browseTable != "" && len(w.result.Columns) > 0
}

func (w *databaseWindow) canImportResult() bool {
	return !w.running && w.client != nil && w.profile.Kind == dbclient.MySQL && w.browseTable != "" && len(w.resultColumns) > 0
}

func (w *databaseWindow) canAddResult() bool {
	return w.canImportResult()
}

func (w *databaseWindow) canCopyResults() bool {
	return len(w.result.Columns) > 0 && len(w.result.Rows) > 0 && !w.result.ValueTruncated
}

func (w *databaseWindow) canCopyResultRow() bool {
	row := w.table.Selected()
	return w.canCopyResults() && row >= 0 && row < len(w.result.Rows)
}

func (w *databaseWindow) openResultEditor() {
	if !w.canEditResult() {
		return
	}
	row := w.table.Selected()
	w.editRow, w.editError, w.editDialog, w.inserting = row, "", true, false
	w.editFields = w.editFields[:0]
	if w.profile.Kind == dbclient.Redis {
		key, kind, _, _ := w.selectedRedisInspection()
		if databaseRedisEditorKind(kind) {
			w.openRedisEditor(key, kind)
			return
		}
		w.editFields = append(w.editFields, databaseEditField{column: key, value: *text.NewEditor(databaseResultCell(w.result, row, 3))})
	} else {
		if len(w.result.Rows[row]) != len(w.result.Columns) {
			w.failAction(w.owner.messages.Database.ErrorEditResult)
			w.closeRowEditor()
			return
		}
		for column, name := range w.result.Columns {
			value := ""
			if !databaseResultIsNull(w.result, row, column) {
				value = w.result.Rows[row][column]
			}
			w.editFields = append(w.editFields, databaseEditField{column: name, value: *text.NewEditor(value), null: databaseResultIsNull(w.result, row, column)})
		}
	}
	for index := range w.editFields {
		w.editFields[index].field.Bind(&w.editFields[index].value)
	}
	w.invalidate()
}

func (w *databaseWindow) openAddRowEditor() {
	if !w.canAddResult() {
		return
	}
	seen := make(map[string]bool, len(w.resultColumns))
	for _, column := range w.resultColumns {
		if column == "" || seen[column] {
			w.failAction(w.owner.messages.Database.ErrorAddRow)
			return
		}
		seen[column] = true
	}
	w.editRow, w.editError, w.editDialog, w.inserting = -1, "", true, true
	w.editFields = w.editFields[:0]
	for _, column := range w.resultColumns {
		w.editFields = append(w.editFields, databaseEditField{column: column, value: *text.NewEditor(""), mode: "default"})
	}
	for index := range w.editFields {
		w.editFields[index].field.Bind(&w.editFields[index].value)
	}
	w.invalidate()
}

func (w *databaseWindow) closeRowEditor() {
	if w.redisEditor != nil && w.running {
		w.cancelCommand()
	}
	w.editDialog, w.editError, w.redisEditor, w.inserting = false, "", nil, false
	w.editFields = nil
	w.invalidate()
}

func (w *databaseWindow) submitRowEditor() {
	if w.inserting {
		w.submitAddRow()
		return
	}
	if w.editRow < 0 || w.editRow >= len(w.result.Rows) {
		w.closeRowEditor()
		return
	}
	m := w.owner.messages.Database
	if w.profile.Kind == dbclient.Redis {
		key, _, ttl, ok := w.selectedRedisInspection()
		if !ok || len(w.editFields) != 1 {
			w.closeRowEditor()
			return
		}
		statement, err := databaseRedisSetStatement(key, w.editFields[0].value.String(), ttl)
		if err != nil {
			w.editError = m.ErrorRedisTTL
			w.invalidate()
			return
		}
		w.closeRowEditor()
		w.confirmWrite(m.EditTitle, fmt.Sprintf(m.EditRedisMessage, key), statement, nil, false, true, key, false)
		return
	}
	table := databaseQualifiedMySQLTable(w.browseDatabase, w.browseTable)
	statement, args, changed, err := databaseUpdateStatement(table, w.result, w.editRow, w.editFields)
	if err != nil {
		w.editError = m.ErrorEditResult
		w.invalidate()
		return
	}
	if !changed {
		w.editError = m.EditUnchanged
		w.invalidate()
		return
	}
	w.closeRowEditor()
	w.confirmWrite(m.EditTitle, fmt.Sprintf(m.EditRowMessage, table), statement, args, true, true, "", false)
}

func (w *databaseWindow) deleteSelectedResult() {
	if !w.canDeleteResult() || w.rejectReadOnlyWrite() {
		return
	}
	row := w.table.Selected()
	m := w.owner.messages.Database
	if w.profile.Kind == dbclient.Redis {
		key, _, _, ok := w.selectedRedisInspection()
		if !ok {
			return
		}
		w.confirmWrite(m.DeleteKeyTitle, fmt.Sprintf(m.DeleteKeyMessage, key), "DEL "+quoteRedisArgument(key), nil, false, false, key, true)
		return
	}
	table := databaseQualifiedMySQLTable(w.browseDatabase, w.browseTable)
	if w.hasBatchSelection() {
		rows, err := w.selectedBatchRows()
		if err == nil {
			plan, planErr := databaseBuildBatchPlan(table, w.result, rows, databaseBatchModeDelete, "", nil, "", "", false, false)
			if planErr == nil {
				plan.title = m.DeleteRowTitle
				plan.message = fmt.Sprintf(m.BatchDeleteMessageFmt, plan.table, plan.selected)
				if plan.conflicts > 0 {
					plan.message += "\n" + m.BatchConflictWarning
				}
				plan.title, plan.message = w.writeConfirmation(plan.title, plan.message)
				w.confirmTitle, w.confirmMessage = plan.title, plan.message
				w.pendingWrite = &databasePendingWrite{
					title: plan.title, message: plan.message, statement: plan.summary,
					parameterized: true, refresh: true, batch: &plan,
				}
				w.pendingQuery, w.confirmQuery = plan.summary, true
				w.invalidate()
				return
			}
		}
		w.failAction(m.BatchNoSelection)
		if w.resultSelection.Len() > databaseBatchMaxRows {
			w.failAction(m.BatchTooMany)
		}
		return
	}
	statement, args, err := databaseDeleteStatement(table, w.result, row)
	if err != nil {
		w.failAction(m.ErrorEditResult)
		return
	}
	w.confirmWrite(m.DeleteRowTitle, fmt.Sprintf(m.DeleteRowMessage, table), statement, args, true, true, "", false)
}

func (w *databaseWindow) confirmWrite(title, message, statement string, args []any, parameterized, refresh bool, redisKey string, redisDelete bool) {
	if w.rejectReadOnlyWrite() {
		return
	}
	title, message = w.writeConfirmation(title, message)
	w.confirmTitle, w.confirmMessage = title, message
	w.pendingQuery, w.pendingWrite, w.confirmQuery = statement, &databasePendingWrite{
		title: title, message: message, statement: statement, args: args,
		parameterized: parameterized, refresh: refresh, redisKey: redisKey, redisDelete: redisDelete,
	}, true
	w.invalidate()
}

func (w *databaseWindow) executePendingWrite(pending databasePendingWrite) {
	if pending.importContext != nil && !w.databaseImportContextCurrent(*pending.importContext) {
		w.failAction(w.owner.messages.Database.ImportStale)
		return
	}
	if w.client == nil || w.rejectReadOnlyWrite() {
		return
	}
	if pending.batch != nil {
		w.executeDatabaseBatch(pending)
		return
	}
	if w.profile.Kind == dbclient.Redis {
		if pending.redisBrowser {
			w.executeRedisBrowserWrite(pending)
			return
		}
		if pending.redisEditor {
			w.executeRedisEditorWrite(pending)
			return
		}
		key := pending.redisKey
		w.executeWriteWithCompletion(pending.statement, false, func(ctx context.Context, client databaseClient, _ dbclient.Kind, _ string, limit int) (dbclient.Result, error) {
			if pending.redisDelete {
				return runDatabaseCommand(ctx, client, dbclient.Redis, pending.statement, limit)
			}
			writeResult, err := client.Exec(ctx, pending.statement)
			if err != nil {
				return dbclient.Result{}, err
			}
			if writeResult.Affected == 0 {
				return dbclient.Result{}, errors.New(w.owner.messages.Database.ErrorRedisTTL)
			}
			return runRedisKeyInspection(ctx, client, key, limit)
		}, false, nil)
		return
	}
	statement, args := pending.statement, pending.args
	columns := slices.Clone(w.resultColumns)
	var done func()
	if pending.refresh {
		done = func() {
			w.resultColumns = columns
			w.browseMySQLData(false)
		}
	}
	w.executeWriteWithCompletion(statement, false, func(ctx context.Context, client databaseClient, _ dbclient.Kind, _ string, _ int) (dbclient.Result, error) {
		return client.ExecParams(ctx, statement, args...)
	}, false, func(err error) {
		if err == nil && done != nil {
			done()
		}
	})
}

func (w *databaseWindow) importResultFile() {
	if !w.canImportResult() || w.rejectReadOnlyWrite() {
		return
	}
	m := w.owner.messages.Database
	generation, browseSerial, commandSerial := w.generation, w.browseSerial, w.commandSerial
	paths, err := w.owner.options.OpenFiles(app.OpenFileOptions{
		Title: m.Import, Filters: []app.FileFilter{{Name: "CSV, TSV, JSON, JSONL", Pattern: "*.csv;*.tsv;*.json;*.jsonl"}},
	})
	if errors.Is(err, app.ErrCanceled) || err == nil && len(paths) == 0 {
		return
	}
	if err != nil {
		w.failAction(fmt.Sprintf(m.ImportFailedFmt, err))
		return
	}
	if generation != w.generation || browseSerial != w.browseSerial || commandSerial != w.commandSerial || !w.canImportResult() {
		w.failAction(m.ImportStale)
		return
	}
	imported, err := parseDatabaseImport(paths[0])
	if err != nil {
		w.failAction(fmt.Sprintf(m.ImportFailedFmt, err))
		return
	}
	w.openDatabaseImport(paths[0], imported)
}

func readDatabaseImportFile(path string) ([]byte, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return nil, err
	}
	if info.Size() > databaseImportMaxBytes {
		return nil, fmt.Errorf("file exceeds %d bytes", databaseImportMaxBytes)
	}
	data, err := io.ReadAll(io.LimitReader(file, databaseImportMaxBytes+1))
	if err != nil {
		return nil, err
	}
	if len(data) > databaseImportMaxBytes {
		return nil, fmt.Errorf("file exceeds %d bytes", databaseImportMaxBytes)
	}
	return data, nil
}

func parseDatabaseImport(path string) (databaseImportData, error) {
	extension := strings.ToLower(filepath.Ext(path))
	switch extension {
	case ".json", ".csv", ".tsv", ".jsonl":
	default:
		return databaseImportData{}, errors.New("choose a CSV, TSV, JSON or JSONL file")
	}
	data, err := readDatabaseImportFile(path)
	if err != nil {
		return databaseImportData{}, err
	}
	var imported databaseImportData
	switch extension {
	case ".json":
		imported, err = parseDatabaseJSONImport(data)
	case ".csv":
		imported, err = parseDatabaseCSVImport(data)
	case ".tsv":
		imported, err = parseDatabaseTSVImport(data)
	case ".jsonl":
		imported, err = parseDatabaseJSONLImport(data)
	}
	if err != nil {
		return databaseImportData{}, err
	}
	if len(imported.columns) == 0 || len(imported.columns) > databaseImportMaxColumns || len(imported.rows) == 0 || len(imported.rows) > databaseImportMaxRows {
		return databaseImportData{}, errors.New("import has no rows or exceeds its limits")
	}
	seen := make(map[string]bool, len(imported.columns))
	for _, column := range imported.columns {
		if len(column) > databaseImportMaxFieldBytes {
			return databaseImportData{}, errors.New("import column name exceeds 65536 bytes")
		}
		if column == "" || seen[column] {
			return databaseImportData{}, fmt.Errorf("empty or duplicate source column %q", column)
		}
		seen[column] = true
	}
	for _, row := range imported.rows {
		if len(row) != len(imported.columns) {
			return databaseImportData{}, errors.New("import row width does not match its columns")
		}
	}
	return imported, nil
}

func parseDatabaseDelimitedImport(data []byte, delimiter rune) (databaseImportData, error) {
	reader := csv.NewReader(strings.NewReader(strings.TrimPrefix(string(data), "\ufeff")))
	reader.Comma = delimiter
	reader.FieldsPerRecord = -1
	columns, err := reader.Read()
	if err != nil {
		return databaseImportData{}, err
	}
	if len(columns) > databaseImportMaxColumns {
		return databaseImportData{}, errors.New("import exceeds 64 columns")
	}
	for index := range columns {
		columns[index] = strings.TrimSpace(columns[index])
	}
	imported := databaseImportData{columns: columns}
	for {
		row, err := reader.Read()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return databaseImportData{}, err
		}
		if len(row) != len(columns) {
			return databaseImportData{}, errors.New("delimited row width does not match its header")
		}
		if len(imported.rows) == databaseImportMaxRows {
			return databaseImportData{}, errors.New("import exceeds 1000 rows")
		}
		values := make([]any, len(row))
		for index, value := range row {
			if len(value) > databaseImportMaxFieldBytes {
				return databaseImportData{}, errors.New("delimited field exceeds 65536 bytes")
			}
			if value == "" {
				continue
			}
			values[index] = value
		}
		imported.rows = append(imported.rows, values)
	}
	return imported, nil
}

func parseDatabaseCSVImport(data []byte) (databaseImportData, error) {
	return parseDatabaseDelimitedImport(data, ',')
}

func parseDatabaseTSVImport(data []byte) (databaseImportData, error) {
	return parseDatabaseDelimitedImport(data, '\t')
}

func parseDatabaseJSONImport(data []byte) (databaseImportData, error) {
	if len(bytes.TrimSpace(data)) == 0 {
		return databaseImportData{}, errors.New("empty JSON file")
	}
	if bytes.TrimSpace(data)[0] == '[' {
		var rawRecords []json.RawMessage
		if err := json.Unmarshal(data, &rawRecords); err != nil {
			return databaseImportData{}, err
		}
		records := make([]map[string]json.RawMessage, 0, len(rawRecords))
		columns := make([]string, 0)
		for _, raw := range rawRecords {
			var record map[string]json.RawMessage
			if err := json.Unmarshal(raw, &record); err != nil || record == nil {
				return databaseImportData{}, errors.New("JSON record must be an object")
			}
			records = append(records, record)
			for column := range record {
				if !slices.Contains(columns, column) {
					columns = append(columns, column)
				}
			}
		}
		sort.Strings(columns)
		imported := databaseImportData{columns: columns}
		for _, record := range records {
			if len(imported.rows) == databaseImportMaxRows {
				return databaseImportData{}, errors.New("import exceeds 1000 rows")
			}
			values, err := databaseJSONRow(record, columns)
			if err != nil {
				return databaseImportData{}, err
			}
			imported.rows = append(imported.rows, values)
		}
		return imported, nil
	}
	var document struct {
		Columns []string            `json:"columns"`
		Rows    [][]json.RawMessage `json:"rows"`
		Nulls   json.RawMessage     `json:"nulls"`
	}
	if err := json.Unmarshal(data, &document); err != nil {
		return databaseImportData{}, err
	}
	var nulls [][]bool
	if len(document.Nulls) > 0 {
		if err := json.Unmarshal(document.Nulls, &nulls); err != nil || nulls == nil {
			return databaseImportData{}, errors.New("JSON NULL matrix must be an array")
		}
		if len(nulls) != len(document.Rows) {
			return databaseImportData{}, errors.New("JSON NULL matrix does not match its rows")
		}
		for _, row := range nulls {
			if len(row) != len(document.Columns) {
				return databaseImportData{}, errors.New("JSON NULL matrix row width does not match its columns")
			}
		}
	}
	imported := databaseImportData{columns: document.Columns}
	for _, row := range document.Rows {
		if len(imported.rows) == databaseImportMaxRows {
			return databaseImportData{}, errors.New("import exceeds 1000 rows")
		}
		if len(row) != len(document.Columns) {
			return databaseImportData{}, errors.New("JSON row width does not match its columns")
		}
		values := make([]any, len(row))
		for index, raw := range row {
			value, err := databaseJSONValue(raw)
			if err != nil {
				return databaseImportData{}, err
			}
			values[index] = value
			if nulls != nil && nulls[len(imported.rows)][index] {
				values[index] = nil
			}
		}
		imported.rows = append(imported.rows, values)
	}
	return imported, nil
}

func parseDatabaseJSONLImport(data []byte) (databaseImportData, error) {
	scanner := bufio.NewScanner(bytes.NewReader(bytes.TrimPrefix(data, []byte{0xef, 0xbb, 0xbf})))
	scanner.Buffer(make([]byte, 64<<10), databaseImportMaxBytes+1)
	imported := databaseImportData{}
	columnIndexes := make(map[string]int)
	selfDescribing := false
	plainObjects := false
	for scanner.Scan() {
		line := bytes.TrimSpace(scanner.Bytes())
		if len(line) == 0 {
			continue
		}
		if len(imported.rows) == databaseImportMaxRows {
			return databaseImportData{}, errors.New("import exceeds 1000 rows")
		}
		var object map[string]json.RawMessage
		if err := json.Unmarshal(line, &object); err != nil || object == nil {
			return databaseImportData{}, errors.New("JSONL record must be an object")
		}
		columns, values, self, err := databaseJSONLRecord(object)
		if err != nil {
			return databaseImportData{}, err
		}
		if self && plainObjects || !self && selfDescribing {
			return databaseImportData{}, errors.New("JSONL cannot mix object and self-describing records")
		}
		if self {
			selfDescribing = true
		} else {
			plainObjects = true
		}
		for _, column := range columns {
			if _, ok := columnIndexes[column]; ok {
				continue
			}
			columnIndexes[column] = len(imported.columns)
			imported.columns = append(imported.columns, column)
			for row := range imported.rows {
				imported.rows[row] = append(imported.rows[row], nil)
			}
		}
		row := make([]any, len(imported.columns))
		for index, column := range columns {
			row[columnIndexes[column]] = values[index]
		}
		imported.rows = append(imported.rows, row)
	}
	if err := scanner.Err(); err != nil {
		return databaseImportData{}, err
	}
	if len(imported.rows) == 0 {
		return databaseImportData{}, errors.New("JSONL file has no records")
	}
	if !selfDescribing {
		order := make([]int, len(imported.columns))
		for index := range order {
			order[index] = index
		}
		sort.Slice(order, func(left, right int) bool {
			return imported.columns[order[left]] < imported.columns[order[right]]
		})
		columns := make([]string, len(order))
		for index, old := range order {
			columns[index] = imported.columns[old]
		}
		for row := range imported.rows {
			values := make([]any, len(order))
			for index, old := range order {
				values[index] = imported.rows[row][old]
			}
			imported.rows[row] = values
		}
		imported.columns = columns
	}
	return imported, nil
}

func databaseJSONLRecord(object map[string]json.RawMessage) ([]string, []any, bool, error) {
	rawColumns, hasColumns := object["columns"]
	rawRow, hasRow := object["row"]
	if hasColumns != hasRow {
		return nil, nil, false, errors.New("JSONL self-describing record requires both columns and row")
	}
	if hasColumns && hasRow {
		var columns []string
		var values []json.RawMessage
		if json.Unmarshal(rawColumns, &columns) == nil && json.Unmarshal(rawRow, &values) == nil && columns != nil && values != nil {
			if len(columns) != len(values) {
				return nil, nil, true, errors.New("JSONL columns and row widths differ")
			}
			seen := make(map[string]bool, len(columns))
			for _, column := range columns {
				if column == "" || seen[column] {
					return nil, nil, true, errors.New("JSONL source columns are empty or duplicated")
				}
				seen[column] = true
			}
			row := make([]any, len(values))
			for index, raw := range values {
				value, err := databaseJSONValue(raw)
				if err != nil {
					return nil, nil, true, err
				}
				row[index] = value
			}
			return columns, row, true, nil
		}
	}
	columns := make([]string, 0, len(object))
	for column := range object {
		columns = append(columns, column)
	}
	sort.Strings(columns)
	values, err := databaseJSONRow(object, columns)
	if err != nil {
		return nil, nil, false, err
	}
	return columns, values, false, nil
}

func databaseJSONRow(record map[string]json.RawMessage, columns []string) ([]any, error) {
	values := make([]any, len(columns))
	for index, column := range columns {
		raw, ok := record[column]
		if !ok {
			continue
		}
		value, err := databaseJSONValue(raw)
		if err != nil {
			return nil, err
		}
		values[index] = value
	}
	return values, nil
}

func databaseJSONValue(raw json.RawMessage) (any, error) {
	if len(raw) == 0 || string(raw) == "null" {
		return nil, nil
	}
	var value string
	if err := json.Unmarshal(raw, &value); err == nil {
		if len(value) > databaseImportMaxFieldBytes {
			return nil, errors.New("JSON field exceeds 65536 bytes")
		}
		return value, nil
	}
	var compact bytes.Buffer
	if err := json.Compact(&compact, raw); err != nil {
		return nil, err
	}
	if compact.Len() > databaseImportMaxFieldBytes {
		return nil, errors.New("JSON field exceeds 65536 bytes")
	}
	return compact.String(), nil
}

func databaseInsertStatement(table string, imported databaseImportData) (string, []any) {
	quoted := make([]string, len(imported.columns))
	for index, column := range imported.columns {
		quoted[index] = quoteMySQLIdentifier(column)
	}
	args := make([]any, 0, len(imported.rows)*len(imported.columns))
	rows := make([]string, len(imported.rows))
	for rowIndex, row := range imported.rows {
		placeholders := make([]string, len(imported.columns))
		for index := range imported.columns {
			placeholders[index] = "?"
			args = append(args, row[index])
		}
		rows[rowIndex] = "(" + strings.Join(placeholders, ", ") + ")"
	}
	return "INSERT INTO " + table + " (" + strings.Join(quoted, ", ") + ") VALUES " + strings.Join(rows, ", "), args
}

func databaseInsertEditorStatement(table string, fields []databaseEditField) (string, []any, error) {
	if table == "" || len(fields) == 0 {
		return "", nil, errors.New("invalid row editor state")
	}
	imported := databaseImportData{rows: [][]any{make([]any, 0, len(fields))}}
	seen := make(map[string]bool, len(fields))
	for _, field := range fields {
		if field.column == "" || seen[field.column] {
			return "", nil, errors.New("result columns are empty or ambiguous")
		}
		seen[field.column] = true
		switch field.mode {
		case "default":
			continue
		case "value":
			imported.columns = append(imported.columns, field.column)
			imported.rows[0] = append(imported.rows[0], field.value.String())
		case "null":
			imported.columns = append(imported.columns, field.column)
			imported.rows[0] = append(imported.rows[0], nil)
		default:
			return "", nil, errors.New("invalid insert field mode")
		}
	}
	if len(imported.columns) == 0 {
		return "INSERT INTO " + table + " () VALUES ()", nil, nil
	}
	statement, args := databaseInsertStatement(table, imported)
	return statement, args, nil
}

func (w *databaseWindow) submitAddRow() {
	table := databaseQualifiedMySQLTable(w.browseDatabase, w.browseTable)
	statement, args, err := databaseInsertEditorStatement(table, w.editFields)
	if err != nil {
		w.editError = w.owner.messages.Database.ErrorAddRow
		w.invalidate()
		return
	}
	m := w.owner.messages.Database
	w.closeRowEditor()
	w.confirmWrite(m.AddRowTitle, fmt.Sprintf(m.AddRowMessage, table), statement, args, true, true, "", false)
}

func databaseResultTSV(result dbclient.Result, rows []int, header bool) string {
	var data strings.Builder
	writeRow := func(values []string) {
		for index, value := range values {
			if index > 0 {
				data.WriteByte('\t')
			}
			value = strings.NewReplacer("\r", " ", "\n", " ", "\t", " ").Replace(value)
			data.WriteString(databaseCSVCell(value))
		}
		data.WriteByte('\n')
	}
	if header {
		writeRow(result.Columns)
	}
	for _, row := range rows {
		if row < 0 || row >= len(result.Rows) {
			continue
		}
		values := make([]string, len(result.Columns))
		for column := range values {
			if !databaseResultIsNull(result, row, column) {
				values[column] = databaseResultCell(result, row, column)
			}
		}
		writeRow(values)
	}
	return strings.TrimSuffix(data.String(), "\n")
}

func (w *databaseWindow) resultDisplayColumnIndexes() []int {
	if !w.resultFromBrowser {
		indexes := make([]int, len(w.result.Columns))
		for index := range indexes {
			indexes[index] = index
		}
		return indexes
	}
	return w.columnIndexes
}

func databaseResultForColumns(result dbclient.Result, indexes []int) dbclient.Result {
	projected := dbclient.Result{Columns: make([]string, 0, len(indexes))}
	for _, index := range indexes {
		if index >= 0 && index < len(result.Columns) {
			projected.Columns = append(projected.Columns, result.Columns[index])
		}
	}
	projected.Rows = make([][]string, len(result.Rows))
	if len(result.Nulls) > 0 {
		projected.Nulls = make([][]bool, len(result.Nulls))
	}
	for row := range result.Rows {
		projected.Rows[row] = make([]string, len(indexes))
		if row < len(projected.Nulls) {
			projected.Nulls[row] = make([]bool, len(indexes))
		}
		for column, index := range indexes {
			if index < 0 || index >= len(result.Rows[row]) {
				continue
			}
			projected.Rows[row][column] = result.Rows[row][index]
			if row < len(projected.Nulls) && index < len(projected.Nulls[row]) {
				projected.Nulls[row][column] = result.Nulls[row][index]
			}
		}
	}
	return projected
}

func (w *databaseWindow) copyDatabaseText(value, copied, failed string) {
	if w.owner.options.SetClipboardText == nil {
		w.owner.fileNotices.show(failed, "", components.ToastError)
		return
	}
	if err := w.owner.options.SetClipboardText(value); err != nil {
		w.owner.fileNotices.show(failed, err.Error(), components.ToastError)
		return
	}
	w.owner.fileNotices.show(copied, "", components.ToastSuccess)
}

func (w *databaseWindow) copySelectedResultRow() {
	row := w.table.Selected()
	if !w.canCopyResultRow() {
		return
	}
	m := w.owner.messages.Database
	result := databaseResultForColumns(w.result, w.resultDisplayColumnIndexes())
	w.copyDatabaseText(databaseResultTSV(result, []int{row}, false), m.ResultCopied, m.ResultCopyFailed)
}

func (w *databaseWindow) copyLoadedResults() {
	if !w.canCopyResults() {
		return
	}
	result := databaseResultForColumns(w.result, w.resultDisplayColumnIndexes())
	rows := make([]int, len(result.Rows))
	for index := range rows {
		rows[index] = index
	}
	m := w.owner.messages.Database
	w.copyDatabaseText(databaseResultTSV(result, rows, true), m.ResultCopied, m.ResultCopyFailed)
}

func databaseMySQLInsertLiteral(value any) (string, error) {
	switch value := value.(type) {
	case nil:
		return "NULL", nil
	case string:
		if value == "" {
			return "''", nil
		}
		return "CONVERT(0x" + hex.EncodeToString([]byte(value)) + " USING utf8mb4)", nil
	case []byte:
		return "X'" + hex.EncodeToString(value) + "'", nil
	case time.Time:
		return databaseMySQLInsertLiteral(value.Format(time.RFC3339Nano))
	case bool:
		if value {
			return "1", nil
		}
		return "0", nil
	case int:
		return strconv.Itoa(value), nil
	case int8:
		return strconv.FormatInt(int64(value), 10), nil
	case int16:
		return strconv.FormatInt(int64(value), 10), nil
	case int32:
		return strconv.FormatInt(int64(value), 10), nil
	case int64:
		return strconv.FormatInt(value, 10), nil
	case uint:
		return strconv.FormatUint(uint64(value), 10), nil
	case uint8:
		return strconv.FormatUint(uint64(value), 10), nil
	case uint16:
		return strconv.FormatUint(uint64(value), 10), nil
	case uint32:
		return strconv.FormatUint(uint64(value), 10), nil
	case uint64:
		return strconv.FormatUint(value, 10), nil
	case float32:
		if math.IsNaN(float64(value)) || math.IsInf(float64(value), 0) {
			return "", errors.New("non-finite result value")
		}
		return strconv.FormatFloat(float64(value), 'g', -1, 32), nil
	case float64:
		if math.IsNaN(value) || math.IsInf(value, 0) {
			return "", errors.New("non-finite result value")
		}
		return strconv.FormatFloat(value, 'g', -1, 64), nil
	default:
		return "", errors.New("unsupported result value")
	}
}

func databaseResultSQLColumns(columns []string) ([]string, error) {
	quoted := make([]string, len(columns))
	seen := make(map[string]bool, len(columns))
	for index, column := range columns {
		if column == "" || seen[column] {
			return nil, errors.New("empty or ambiguous result column")
		}
		seen[column] = true
		quoted[index] = quoteMySQLIdentifier(column)
	}
	if len(quoted) == 0 {
		return nil, errors.New("result has no columns")
	}
	return quoted, nil
}

func databaseResultSQLRow(table string, columns []string, result dbclient.Result, row int) (string, error) {
	args, err := databaseOriginalRowArgs(result, row)
	if err != nil {
		return "", err
	}
	values := make([]string, len(args))
	for index, value := range args {
		if value == nil && !databaseResultIsNull(result, row, index) {
			return "", errors.New("missing original result value")
		}
		values[index], err = databaseMySQLInsertLiteral(value)
		if err != nil {
			return "", err
		}
	}
	return "INSERT INTO " + table + " (" + strings.Join(columns, ", ") + ") VALUES (" + strings.Join(values, ", ") + ");", nil
}

func databaseResultSQL(table string, result dbclient.Result) ([]byte, error) {
	if table == "" || result.ValueTruncated || len(result.Rows) == 0 || len(result.Rows) > databaseSQLExportMaxRows {
		return nil, errors.New("invalid or oversized result for SQL export")
	}
	columns, err := databaseResultSQLColumns(result.Columns)
	if err != nil {
		return nil, err
	}
	var data strings.Builder
	data.WriteString("-- Review table, columns and values before executing.\n")
	for row := range result.Rows {
		statement, err := databaseResultSQLRow(table, columns, result, row)
		if err != nil {
			return nil, err
		}
		data.WriteString(statement)
		data.WriteByte('\n')
		if data.Len() > databaseSQLExportMaxBytes {
			return nil, errors.New("SQL export exceeds 16777216 bytes")
		}
	}
	return []byte(data.String()), nil
}

func databaseResultInsertSQL(table string, result dbclient.Result, row int) (string, error) {
	if table == "" || result.ValueTruncated || len(result.Columns) == 0 {
		return "", errors.New("invalid result row")
	}
	columns, err := databaseResultSQLColumns(result.Columns)
	if err != nil {
		return "", err
	}
	return databaseResultSQLRow(table, columns, result, row)
}

func (w *databaseWindow) canCopyInsertResult() bool {
	return w.profile.Kind == dbclient.MySQL && w.browseTable != "" && w.canCopyResultRow()
}

func (w *databaseWindow) copySelectedResultInsert() {
	if !w.canCopyInsertResult() {
		return
	}
	statement, err := databaseResultInsertSQL(databaseQualifiedMySQLTable(w.browseDatabase, w.browseTable), w.result, w.table.Selected())
	if err != nil {
		w.failAction(w.owner.messages.Database.ResultCopyFailed)
		return
	}
	m := w.owner.messages.Database
	w.copyDatabaseText(statement, m.ResultCopied, m.ResultCopyFailed)
}

func (w *databaseWindow) declareResultActions(c ui.C) {
	m := w.owner.messages.Database
	ui.Column(c).Shrink(0).Children(func() {
		ui.Row(c).Height(32).Gap(6).Items(ui.Center).MarginSides(0, 0, 6, 0).Children(func() {
			ui.Text(c, w.browseTable).FontSize(c.Theme().Metrics.FontSizeS).Color(c.Theme().MutedForeground).Grow(1).Ellipsis()
			// 三种复制合并成一个菜单，行内只留一个入口。
			copyButton := ui.Button(c, m.Copy).Small().Ghost().Icon(lucideIcons[iconCopy]).Hit(hitDatabaseWindowCopyMenu, m.Copy).
				Disabled(!w.canCopyResultRow() && !w.canCopyResults() && !w.canCopyInsertResult())
			if copyButton.Clicked() {
				w.copyMenu = !w.copyMenu
			}
			w.copyAnchor = copyButton
			if ui.Button(c, m.Edit).Small().Ghost().Hit(hitDatabaseWindowEdit, m.Edit).Disabled(!w.canEditResult()).Clicked() {
				c.After(func() { w.act(hitDatabaseWindowEdit) })
			}
			deleteLabel := m.DeleteRow
			if w.canBatchResult() {
				deleteLabel = fmt.Sprintf("%s (%d)", m.DeleteRow, w.resultSelection.Len())
			}
			if w.profile.Kind == dbclient.Redis {
				deleteLabel = m.DeleteKey
			}
			if ui.Button(c, deleteLabel).Small().Ghost().Hit(hitDatabaseWindowDelete, deleteLabel).Disabled(!w.canDeleteResult()).Clicked() {
				c.After(func() { w.act(hitDatabaseWindowDelete) })
			}
			if w.profile.Kind == dbclient.MySQL && ui.Button(c, m.Import).Small().Ghost().Hit(hitDatabaseWindowImport, m.Import).Disabled(!w.canImportResult()).Clicked() {
				c.After(func() { w.act(hitDatabaseWindowImport) })
			}
			if w.profile.Kind == dbclient.MySQL && ui.Button(c, m.AddRow).Small().Ghost().Icon(lucideIcons[iconPlus]).IconOnly().Hit(hitDatabaseWindowAddRow, m.AddRow).Disabled(!w.canAddResult()).Clicked() {
				c.After(func() { w.act(hitDatabaseWindowAddRow) })
			}
			// 导出保留一键导出当前范围，右侧箭头调整范围与格式。
			if ui.Button(c, m.Export).Small().Ghost().Icon(lucideIcons[iconDownload]).Hit(hitDatabaseWindowExport, m.Export).
				Disabled(w.running || w.exportLoading || !w.exportScopeAvailable()).Clicked() {
				c.After(func() { w.act(hitDatabaseWindowExport) })
			}
			exportMenu := ui.Button(c, "").Small().Ghost().Icon(lucideIcons[iconChevronDown]).IconOnly().
				Hit(hitDatabaseWindowExportMenu, m.Export).Disabled(w.running || w.exportLoading)
			if exportMenu.Clicked() {
				w.exportMenu = !w.exportMenu
			}
			w.exportAnchor = exportMenu
		})
		if w.profile.Kind == dbclient.MySQL && w.resultFromBrowser && w.resultSelection.Len() > 0 {
			ui.Row(c).Height(32).Gap(8).Items(ui.Center).MarginSides(0, 0, 6, 0).Children(func() {
				ui.Text(c, fmt.Sprintf(m.SelectedRowsFmt, w.resultSelection.Len())).FontSize(c.Theme().Metrics.FontSizeS).Color(c.Theme().MutedForeground).Grow(1)
				if ui.Button(c, m.BatchSet).Small().Ghost().Hit(hitDatabaseWindowBatchSet, m.BatchSet).Disabled(!w.canBatchResult()).Clicked() {
					c.After(func() { w.act(hitDatabaseWindowBatchSet) })
				}
				if ui.Button(c, m.BatchFindReplace).Small().Ghost().Hit(hitDatabaseWindowBatchFindReplace, m.BatchFindReplace).Disabled(!w.canBatchResult()).Clicked() {
					c.After(func() { w.act(hitDatabaseWindowBatchFindReplace) })
				}
			})
		}
	})
}

// declareCopyMenu is the copy entry of the result row: the row, every shown
// result or an INSERT statement, chosen from one place.
func (w *databaseWindow) declareCopyMenu(c ui.C) {
	m := w.owner.messages.Database
	if !w.copyAnchor.Valid() {
		w.copyMenu = false
		return
	}
	ui.PopupLayer(c, popupLayer)
	ui.Menu(c, w.copyAnchor, &w.copyMenu, func(menu *ui.MenuItems) {
		menu.WidthRange(168, 168)
		if menu.Item(m.CopyRow).Disabled(!w.canCopyResultRow()).Clicked() {
			c.After(func() { w.act(hitDatabaseWindowCopyRow) })
		}
		if menu.Item(m.CopyResults).Disabled(!w.canCopyResults()).Clicked() {
			c.After(func() { w.act(hitDatabaseWindowCopyResults) })
		}
		if w.profile.Kind == dbclient.MySQL {
			if menu.Item(m.CopyInsert).Disabled(!w.canCopyInsertResult()).Clicked() {
				c.After(func() { w.act(hitDatabaseWindowCopyInsert) })
			}
		}
	})
}

func (w *databaseWindow) declareRowEditor(c ui.C) {
	m := w.owner.messages.Database
	title, hint, save := m.EditTitle, m.EditHint, m.Save
	if w.inserting {
		title, hint, save = m.AddRowTitle, m.AddRowHint, m.AddRow
	}
	dialog := ui.Dialog(c, ui.DialogSpec{
		Title: title, Width: 620, BodyHeight: 380, Layer: dialogLayer, Scope: dialogScope,
		CloseID: hitDatabaseWindowCancel, InitialFocusID: hitDatabaseWindowEditFields.At(0),
	})
	dialog.Body(func() {
		ui.Scroll(c).Fill().Children(func() {
			ui.Column(c).FillWidth().Gap(8).Children(func() {
				ui.Paragraph(c, hint, 0).FontSize(c.Theme().Metrics.FontSizeS).Color(c.Theme().MutedForeground).LineHeight(19)
				for index := range w.editFields {
					field := &w.editFields[index]
					ui.Column(c).FillWidth().Gap(4).Children(func() {
						ui.Row(c).FillWidth().Items(ui.Center).Children(func() {
							ui.Text(c, field.column).FontSize(c.Theme().Metrics.FontSizeS).Weight(gfx.WeightMedium).Color(c.Theme().Foreground).Grow(1).Ellipsis()
							if w.inserting {
								ui.Choice(c, &field.mode, []string{"default", "value", "null"}, func(value string) string {
									switch value {
									case "value":
										return m.ValueOption
									case "null":
										return m.NullValue
									default:
										return m.DefaultOption
									}
								}).Width(150).Shrink(0)
							} else if w.profile.Kind == dbclient.MySQL && ui.Switch(c, &field.null, "").Label(m.NullValue).Changed() {
								field.field.Disabled = field.null
							}
						})
						field.field.Disabled = field.null || w.inserting && field.mode != "value"
						ui.TextArea(c, &field.field, field.column, m.NullValue, ui.WithID(hitDatabaseWindowEditFields.At(index))).Height(52).FillWidth().Shrink(0)
					})
				}
				if w.editError != "" {
					w.owner.problemLineC(c, w.editError)
				}
			})
		})
	})
	dialog.Footer(func() {
		if dialogButton(c, m.Cancel, components.ButtonSecondary, false).Hit(hitDatabaseWindowCancel, m.Cancel).Clicked() {
			c.After(func() { w.act(hitDatabaseWindowCancel) })
		}
		if dialogButton(c, save, components.ButtonDefault, false).Hit(hitDatabaseWindowEditSave, save).Clicked() {
			c.After(func() { w.act(hitDatabaseWindowEditSave) })
		}
	})
	if dialog.Dismissed() {
		c.After(func() { w.act(hitDatabaseWindowCancel) })
	}
}
