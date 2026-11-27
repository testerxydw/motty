package workbench

import (
	"bytes"
	"context"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"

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
	return !w.running && w.client != nil && w.profile.Kind == dbclient.MySQL && w.browseTable != "" && len(w.result.Columns) > 0
}

func (w *databaseWindow) openResultEditor() {
	if !w.canEditResult() {
		return
	}
	row := w.table.Selected()
	w.editRow, w.editError, w.editDialog = row, "", true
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

func (w *databaseWindow) closeRowEditor() {
	if w.redisEditor != nil && w.running {
		w.cancelCommand()
	}
	w.editDialog, w.editError, w.redisEditor = false, "", nil
	w.editFields = nil
	w.invalidate()
}

func (w *databaseWindow) submitRowEditor() {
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
	if !w.canDeleteResult() {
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
	statement, args, err := databaseDeleteStatement(table, w.result, row)
	if err != nil {
		w.failAction(m.ErrorEditResult)
		return
	}
	w.confirmWrite(m.DeleteRowTitle, fmt.Sprintf(m.DeleteRowMessage, table), statement, args, true, true, "", false)
}

func (w *databaseWindow) confirmWrite(title, message, statement string, args []any, parameterized, refresh bool, redisKey string, redisDelete bool) {
	w.pendingQuery, w.pendingWrite, w.confirmQuery = statement, &databasePendingWrite{
		title: title, message: message, statement: statement, args: args,
		parameterized: parameterized, refresh: refresh, redisKey: redisKey, redisDelete: redisDelete,
	}, true
	w.invalidate()
}

func (w *databaseWindow) executePendingWrite(pending databasePendingWrite) {
	if w.client == nil {
		return
	}
	if w.profile.Kind == dbclient.Redis {
		if pending.redisEditor {
			w.executeRedisEditorWrite(pending)
			return
		}
		key := pending.redisKey
		w.executeWith(pending.statement, false, func(ctx context.Context, client databaseClient, _ dbclient.Kind, _ string, limit int) (dbclient.Result, error) {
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
		}, false)
		return
	}
	table := databaseQualifiedMySQLTable(w.browseDatabase, w.browseTable)
	statement, args := pending.statement, pending.args
	w.executeWith(statement, false, func(ctx context.Context, client databaseClient, _ dbclient.Kind, _ string, limit int) (dbclient.Result, error) {
		writeResult, err := client.ExecParams(ctx, statement, args...)
		if err != nil {
			return dbclient.Result{}, err
		}
		if !pending.refresh {
			return writeResult, nil
		}
		return client.Query(ctx, "SELECT * FROM "+table+" LIMIT "+strconv.Itoa(databaseResultLimit), limit)
	}, false)
}

func (w *databaseWindow) importResultFile() {
	if !w.canImportResult() {
		return
	}
	m := w.owner.messages.Database
	paths, err := w.owner.options.OpenFiles(app.OpenFileOptions{
		Title: m.Import, Filters: []app.FileFilter{{Name: "CSV, JSON", Pattern: "*.csv;*.json"}},
	})
	if errors.Is(err, app.ErrCanceled) || err == nil && len(paths) == 0 {
		return
	}
	if err != nil {
		w.failAction(fmt.Sprintf(m.ImportFailedFmt, err))
		return
	}
	data, err := parseDatabaseImport(paths[0], w.result.Columns)
	if err != nil {
		w.failAction(fmt.Sprintf(m.ImportFailedFmt, err))
		return
	}
	table := databaseQualifiedMySQLTable(w.browseDatabase, w.browseTable)
	statement, args := databaseInsertStatement(table, data)
	w.confirmWrite(m.ImportTitle, fmt.Sprintf(m.ImportMessage, len(data.rows), table), statement, args, true, true, "", false)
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

func parseDatabaseImport(path string, targetColumns []string) (databaseImportData, error) {
	data, err := readDatabaseImportFile(path)
	if err != nil {
		return databaseImportData{}, err
	}
	var imported databaseImportData
	switch strings.ToLower(filepath.Ext(path)) {
	case ".json":
		imported, err = parseDatabaseJSONImport(data)
	case ".csv":
		imported, err = parseDatabaseCSVImport(data)
	default:
		err = errors.New("choose a CSV or JSON file")
	}
	if err != nil {
		return databaseImportData{}, err
	}
	if len(imported.columns) == 0 || len(imported.columns) > databaseImportMaxColumns || len(imported.rows) == 0 || len(imported.rows) > databaseImportMaxRows {
		return databaseImportData{}, errors.New("import has no rows or exceeds its limits")
	}
	available := make(map[string]bool, len(targetColumns))
	for _, column := range targetColumns {
		if column == "" || available[column] {
			return databaseImportData{}, errors.New("target columns are empty or ambiguous")
		}
		available[column] = true
	}
	seen := make(map[string]bool, len(imported.columns))
	for _, column := range imported.columns {
		if column == "" || seen[column] || !available[column] {
			return databaseImportData{}, fmt.Errorf("unknown or duplicate column %q", column)
		}
		seen[column] = true
	}
	return imported, nil
}

func parseDatabaseCSVImport(data []byte) (databaseImportData, error) {
	reader := csv.NewReader(strings.NewReader(strings.TrimPrefix(string(data), "\ufeff")))
	reader.FieldsPerRecord = -1
	columns, err := reader.Read()
	if err != nil {
		return databaseImportData{}, err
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
			return databaseImportData{}, errors.New("CSV row width does not match its header")
		}
		if len(imported.rows) == databaseImportMaxRows {
			return databaseImportData{}, errors.New("import exceeds 1000 rows")
		}
		values := make([]any, len(row))
		for index, value := range row {
			if len(value) > databaseImportMaxFieldBytes {
				return databaseImportData{}, errors.New("CSV field exceeds 65536 bytes")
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
	}
	if err := json.Unmarshal(data, &document); err != nil {
		return databaseImportData{}, err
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
		}
		imported.rows = append(imported.rows, values)
	}
	return imported, nil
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

func (w *databaseWindow) declareResultActions(c ui.C) {
	m := w.owner.messages.Database
	ui.Row(c).Height(32).Shrink(0).Gap(8).Items(ui.Center).MarginSides(0, 0, 6, 0).Children(func() {
		ui.Text(c, w.browseTable).FontSize(c.Theme().Metrics.FontSizeS).Color(c.Theme().MutedForeground).Grow(1).Ellipsis()
		if ui.Button(c, m.Edit).Small().Ghost().Hit(hitDatabaseWindowEdit, m.Edit).Disabled(!w.canEditResult()).Clicked() {
			c.After(func() { w.act(hitDatabaseWindowEdit) })
		}
		deleteLabel := m.DeleteRow
		if w.profile.Kind == dbclient.Redis {
			deleteLabel = m.DeleteKey
		}
		if ui.Button(c, deleteLabel).Small().Ghost().Hit(hitDatabaseWindowDelete, deleteLabel).Disabled(!w.canDeleteResult()).Clicked() {
			c.After(func() { w.act(hitDatabaseWindowDelete) })
		}
		if w.profile.Kind == dbclient.MySQL && ui.Button(c, m.Import).Small().Ghost().Hit(hitDatabaseWindowImport, m.Import).Disabled(!w.canImportResult()).Clicked() {
			c.After(func() { w.act(hitDatabaseWindowImport) })
		}
	})
}

func (w *databaseWindow) declareRowEditor(c ui.C) {
	m := w.owner.messages.Database
	dialog := ui.Dialog(c, ui.DialogSpec{
		Title: m.EditTitle, Width: 620, BodyHeight: 380, Layer: dialogLayer, Scope: dialogScope,
		CloseID: hitDatabaseWindowCancel, InitialFocusID: hitDatabaseWindowEditFields.At(0),
	})
	dialog.Body(func() {
		ui.Scroll(c).Fill().Children(func() {
			ui.Column(c).FillWidth().Gap(8).Children(func() {
				ui.Paragraph(c, m.EditHint, 0).FontSize(c.Theme().Metrics.FontSizeS).Color(c.Theme().MutedForeground).LineHeight(19)
				for index := range w.editFields {
					field := &w.editFields[index]
					ui.Column(c).FillWidth().Gap(4).Children(func() {
						ui.Row(c).FillWidth().Items(ui.Center).Children(func() {
							ui.Text(c, field.column).FontSize(c.Theme().Metrics.FontSizeS).Weight(gfx.WeightMedium).Color(c.Theme().Foreground).Grow(1).Ellipsis()
							if w.profile.Kind == dbclient.MySQL && ui.Switch(c, &field.null, "").Label(m.NullValue).Changed() {
								field.field.Disabled = field.null
							}
						})
						field.field.Disabled = field.null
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
		if dialogButton(c, m.Save, components.ButtonDefault, false).Hit(hitDatabaseWindowEditSave, m.Save).Clicked() {
			c.After(func() { w.act(hitDatabaseWindowEditSave) })
		}
	})
	if dialog.Dismissed() {
		c.After(func() { w.act(hitDatabaseWindowCancel) })
	}
}
