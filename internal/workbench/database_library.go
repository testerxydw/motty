package workbench

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/csv"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/vivaui/viva/app"
	"motty/internal/dbclient"
)

const (
	databaseHistoryLimit       = 200
	databaseFavoriteLimit      = 200
	databaseStatementMaxBytes  = 16 << 10
	databaseLibraryMaxBytes    = 768 << 10
	databaseFavoriteNameLength = 80
)

type databaseHistoryEntry struct {
	ID        string    `json:"id"`
	ProfileID string    `json:"profile_id"`
	Kind      string    `json:"kind"`
	Statement string    `json:"statement"`
	Succeeded bool      `json:"succeeded"`
	At        time.Time `json:"at"`
}

type savedDatabaseHistoryEntry = databaseHistoryEntry

type databaseFavorite struct {
	ID        string `json:"id"`
	ProfileID string `json:"profile_id"`
	Kind      string `json:"kind"`
	Name      string `json:"name"`
	Statement string `json:"statement"`
}

type savedDatabaseFavorite = databaseFavorite

func cleanDatabaseStatement(value string) string {
	return cleanSnippetCommand(value, databaseStatementMaxBytes)
}

func normalizeDatabaseHistoryStatement(value string) string {
	return strings.TrimSpace(cleanDatabaseStatement(value))
}

func databaseHistoryID(profileID string, kind dbclient.Kind, statement string) string {
	sum := sha256.Sum256([]byte(profileID + "\x00" + string(kind) + "\x00" + statement))
	return "database_history_" + hex.EncodeToString(sum[:12])
}

func databaseFavoriteID(profileID string, kind dbclient.Kind, statement string) string {
	sum := sha256.Sum256([]byte(profileID + "\x00" + string(kind) + "\x00" + normalizeDatabaseHistoryStatement(statement)))
	return "database_favorite_" + hex.EncodeToString(sum[:12])
}

func databaseLibraryEntrySize(value any) int {
	data, _ := json.Marshal(value)
	return len(data) + 1
}

func (state *State) trimDatabaseLibrary() {
	total := 0
	for _, entry := range state.databaseHistory {
		total += databaseLibraryEntrySize(entry)
	}
	for _, entry := range state.databaseFavorites {
		total += databaseLibraryEntrySize(entry)
	}
	for total > databaseLibraryMaxBytes && len(state.databaseHistory) > 0 {
		index := len(state.databaseHistory) - 1
		total -= databaseLibraryEntrySize(state.databaseHistory[index])
		state.databaseHistory = state.databaseHistory[:index]
	}
	for total > databaseLibraryMaxBytes && len(state.databaseFavorites) > 0 {
		index := len(state.databaseFavorites) - 1
		total -= databaseLibraryEntrySize(state.databaseFavorites[index])
		state.databaseFavorites = state.databaseFavorites[:index]
	}
}

func (state *State) recordDatabaseHistory(profileID string, kind dbclient.Kind, statement string, succeeded bool, at time.Time) {
	statement = normalizeDatabaseHistoryStatement(cleanDatabaseStatement(statement))
	if statement == "" || profileID == "" {
		return
	}
	entry := databaseHistoryEntry{
		ID: databaseHistoryID(profileID, kind, statement), ProfileID: profileID,
		Kind: string(kind), Statement: statement, Succeeded: succeeded, At: at,
	}
	state.databaseHistory = slices.DeleteFunc(state.databaseHistory, func(have databaseHistoryEntry) bool { return have.ID == entry.ID })
	state.databaseHistory = slices.Insert(state.databaseHistory, 0, entry)
	if len(state.databaseHistory) > databaseHistoryLimit {
		state.databaseHistory = state.databaseHistory[:databaseHistoryLimit]
	}
	state.trimDatabaseLibrary()
	state.save()
}

func (state *State) databaseHistoryFor(profileID string, kind dbclient.Kind) []databaseHistoryEntry {
	var entries []databaseHistoryEntry
	for _, entry := range state.databaseHistory {
		if entry.ProfileID == profileID && dbclient.Kind(entry.Kind) == kind {
			entries = append(entries, entry)
		}
	}
	return entries
}

func (state *State) clearDatabaseHistory(profileID string, kind dbclient.Kind) {
	state.databaseHistory = slices.DeleteFunc(state.databaseHistory, func(entry databaseHistoryEntry) bool {
		return entry.ProfileID == profileID && dbclient.Kind(entry.Kind) == kind
	})
	state.save()
}

func (state *State) databaseFavoritesFor(profileID string, kind dbclient.Kind) []databaseFavorite {
	var entries []databaseFavorite
	for _, entry := range state.databaseFavorites {
		if entry.ProfileID == profileID && dbclient.Kind(entry.Kind) == kind {
			entries = append(entries, entry)
		}
	}
	return entries
}

func (state *State) saveDatabaseFavorite(profileID string, kind dbclient.Kind, name, statement string) (databaseFavorite, bool) {
	name = cleanSnippetText(strings.Join(strings.Fields(name), " "), databaseFavoriteNameLength)
	statement = cleanDatabaseStatement(statement)
	if name == "" || strings.TrimSpace(statement) == "" || profileID == "" {
		return databaseFavorite{}, false
	}
	entry := databaseFavorite{
		ID: databaseFavoriteID(profileID, kind, statement), ProfileID: profileID,
		Kind: string(kind), Name: name, Statement: statement,
	}
	existing := slices.ContainsFunc(state.databaseFavorites, func(have databaseFavorite) bool { return have.ID == entry.ID })
	if !existing && len(state.databaseFavorites) >= databaseFavoriteLimit {
		return databaseFavorite{}, false
	}
	state.databaseFavorites = slices.DeleteFunc(state.databaseFavorites, func(have databaseFavorite) bool { return have.ID == entry.ID })
	state.databaseFavorites = slices.Insert(state.databaseFavorites, 0, entry)
	state.trimDatabaseLibrary()
	state.save()
	return entry, true
}

func (state *State) deleteDatabaseFavorite(id string) {
	state.databaseFavorites = slices.DeleteFunc(state.databaseFavorites, func(entry databaseFavorite) bool { return entry.ID == id })
	state.save()
}

func (state *State) restoreDatabaseLibrary(history []savedDatabaseHistoryEntry, favorites []savedDatabaseFavorite) {
	state.databaseHistory = state.databaseHistory[:0]
	seenHistory := make(map[string]bool)
	for _, entry := range history {
		value := databaseHistoryEntry(entry)
		statement := normalizeDatabaseHistoryStatement(cleanDatabaseStatement(value.Statement))
		kind := dbclient.Kind(value.Kind)
		if value.ProfileID == "" || statement == "" || value.At.IsZero() || kind != dbclient.MySQL && kind != dbclient.Redis || seenHistory[value.ID] {
			continue
		}
		value.ID = databaseHistoryID(value.ProfileID, kind, statement)
		if seenHistory[value.ID] {
			continue
		}
		value.Kind, value.Statement = string(kind), statement
		seenHistory[value.ID] = true
		state.databaseHistory = append(state.databaseHistory, value)
		if len(state.databaseHistory) == databaseHistoryLimit {
			break
		}
	}
	state.databaseFavorites = state.databaseFavorites[:0]
	seenFavorites := make(map[string]bool)
	for _, entry := range favorites {
		value := databaseFavorite(entry)
		name := cleanSnippetText(strings.Join(strings.Fields(value.Name), " "), databaseFavoriteNameLength)
		statement := cleanDatabaseStatement(value.Statement)
		kind := dbclient.Kind(value.Kind)
		if value.ProfileID == "" || name == "" || strings.TrimSpace(statement) == "" || kind != dbclient.MySQL && kind != dbclient.Redis || seenFavorites[value.ID] {
			continue
		}
		value.ID = databaseFavoriteID(value.ProfileID, kind, statement)
		if seenFavorites[value.ID] {
			continue
		}
		value.Kind, value.Name, value.Statement = string(kind), name, statement
		seenFavorites[value.ID] = true
		state.databaseFavorites = append(state.databaseFavorites, value)
		if len(state.databaseFavorites) == databaseFavoriteLimit {
			break
		}
	}
	state.trimDatabaseLibrary()
	for _, window := range state.databaseWindows {
		window.syncDatabaseLibraryChoices()
	}
}

func quoteMySQLIdentifier(value string) string {
	return "`" + strings.ReplaceAll(value, "`", "``") + "`"
}

func quoteRedisArgument(value string) string {
	var quoted strings.Builder
	quoted.WriteByte('"')
	const hexadecimal = "0123456789abcdef"
	for index := 0; index < len(value); index++ {
		ch := value[index]
		switch ch {
		case '\\', '"':
			quoted.WriteByte('\\')
			quoted.WriteByte(ch)
		case '\a':
			quoted.WriteString(`\a`)
		case '\b':
			quoted.WriteString(`\b`)
		case '\t':
			quoted.WriteString(`\t`)
		case '\n':
			quoted.WriteString(`\n`)
		case '\r':
			quoted.WriteString(`\r`)
		default:
			if ch < 0x20 || ch > 0x7e {
				quoted.WriteString(`\x`)
				quoted.WriteByte(hexadecimal[ch>>4])
				quoted.WriteByte(hexadecimal[ch&15])
			} else {
				quoted.WriteByte(ch)
			}
		}
	}
	quoted.WriteByte('"')
	return quoted.String()
}

func databaseCSVCell(value string) string {
	trimmed := strings.TrimLeft(value, " \t\r\n")
	if trimmed == "" {
		return value
	}
	switch trimmed[0] {
	case '=', '+', '-', '@', '\t', '\r', '\n':
		return "'" + value
	default:
		return value
	}
}

func databaseResultCSV(result dbclient.Result) ([]byte, error) {
	var data bytes.Buffer
	writer := csv.NewWriter(&data)
	columns := make([]string, len(result.Columns))
	for index, column := range result.Columns {
		columns[index] = databaseCSVCell(column)
	}
	if err := writer.Write(columns); err != nil {
		return nil, err
	}
	for _, row := range result.Rows {
		values := make([]string, len(row))
		for index, value := range row {
			values[index] = databaseCSVCell(value)
		}
		if err := writer.Write(values); err != nil {
			return nil, err
		}
	}
	writer.Flush()
	if err := writer.Error(); err != nil {
		return nil, err
	}
	return data.Bytes(), nil
}

func databaseResultJSON(result dbclient.Result) ([]byte, error) {
	return json.MarshalIndent(struct {
		Columns []string   `json:"columns"`
		Rows    [][]string `json:"rows"`
	}{Columns: result.Columns, Rows: result.Rows}, "", "  ")
}

func (w *databaseWindow) exportResult(format string) {
	if len(w.result.Columns) == 0 || len(w.result.Rows) == 0 {
		return
	}
	m := w.owner.messages.Database
	var data []byte
	var err error
	switch format {
	case "json":
		data, err = databaseResultJSON(w.result)
	default:
		format = "csv"
		data, err = databaseResultCSV(w.result)
	}
	if err != nil {
		w.failAction(fmt.Sprintf(m.ExportFailedFmt, err))
		return
	}
	path, err := w.owner.options.SaveFile(app.SaveFileOptions{
		Title: m.Export, SuggestedName: exportFileName(w.profile.Name, "query-result", format, time.Now()),
		DefaultExtension: format, Filters: []app.FileFilter{{Name: strings.ToUpper(format), Pattern: "*." + format}},
	})
	if errors.Is(err, app.ErrCanceled) || err == nil && path == "" {
		return
	}
	if err != nil {
		w.failAction(fmt.Sprintf(m.ExportFailedFmt, err))
		return
	}
	if err := writePrivateAtomic(path, data); err != nil {
		w.failAction(fmt.Sprintf(m.ExportFailedFmt, err))
		return
	}
	w.actionError = ""
	w.owner.status = fmt.Sprintf(m.ExportedFmt, path)
	w.invalidate()
}

func databaseResultCell(result dbclient.Result, row, column int) string {
	if row < 0 || row >= len(result.Rows) || column < 0 || column >= len(result.Rows[row]) {
		return ""
	}
	return result.Rows[row][column]
}

func redisInspectionValue(result dbclient.Result) string {
	if len(result.Rows) == 0 {
		return ""
	}
	values := make([]string, 0, len(result.Rows))
	for _, row := range result.Rows {
		if len(row) >= 2 {
			values = append(values, strings.Join(row, "\t"))
		} else if len(row) == 1 {
			var fields []string
			if json.Unmarshal([]byte(row[0]), &fields) == nil && len(fields) > 0 {
				values = append(values, fields...)
			} else {
				values = append(values, row[0])
			}
		}
	}
	return strings.Join(values, "\n")
}

func redisScanInspectionValue(result dbclient.Result) string {
	if len(result.Rows) == 0 {
		return ""
	}
	return redisInspectionValue(dbclient.Result{Rows: result.Rows[1:]})
}

func redisInspectionHasMore(result dbclient.Result) bool {
	cursor := databaseResultCell(result, 0, 0)
	return cursor != "" && redisCursorValue(cursor) != "0"
}

func runRedisKeyInspection(ctx context.Context, client databaseClient, key string, limit int) (dbclient.Result, error) {
	query := func(command string) (dbclient.Result, error) {
		return runDatabaseCommand(ctx, client, dbclient.Redis, command, limit)
	}
	argument := quoteRedisArgument(key)
	typeResult, err := query("TYPE " + argument)
	if err != nil {
		return dbclient.Result{}, err
	}
	kind := databaseResultCell(typeResult, 0, 0)
	ttlResult, err := query("TTL " + argument)
	if err != nil {
		return dbclient.Result{}, err
	}
	ttl := databaseResultCell(ttlResult, 0, 0)
	value := ""
	truncated := typeResult.Truncated || ttlResult.Truncated
	valueTruncated := typeResult.ValueTruncated || ttlResult.ValueTruncated
	switch strings.ToLower(kind) {
	case "string":
		command := "GET " + argument
		result, err := query(command)
		if err != nil {
			return dbclient.Result{}, err
		}
		value, truncated = databaseResultCell(result, 0, 0), truncated || result.Truncated
		valueTruncated = valueTruncated || result.ValueTruncated
	case "hash":
		result, err := query("HSCAN " + argument + " 0 COUNT 100")
		if err != nil {
			return dbclient.Result{}, err
		}
		value, truncated = redisScanInspectionValue(result), truncated || result.Truncated || redisInspectionHasMore(result)
		valueTruncated = valueTruncated || result.ValueTruncated
	case "list":
		result, err := query("LRANGE " + argument + " 0 99")
		if err != nil {
			return dbclient.Result{}, err
		}
		value, truncated = redisInspectionValue(result), truncated || result.Truncated
		valueTruncated = valueTruncated || result.ValueTruncated
	case "set":
		result, err := query("SSCAN " + argument + " 0 COUNT 100")
		if err != nil {
			return dbclient.Result{}, err
		}
		value, truncated = redisScanInspectionValue(result), truncated || result.Truncated || redisInspectionHasMore(result)
		valueTruncated = valueTruncated || result.ValueTruncated
	case "zset":
		result, err := query("ZRANGE " + argument + " 0 99 WITHSCORES")
		if err != nil {
			return dbclient.Result{}, err
		}
		value, truncated = redisInspectionValue(result), truncated || result.Truncated
		valueTruncated = valueTruncated || result.ValueTruncated
	case "stream":
		result, err := query("XRANGE " + argument + " - + COUNT 100")
		if err != nil {
			return dbclient.Result{}, err
		}
		value, truncated = redisInspectionValue(result), truncated || result.Truncated
		valueTruncated = valueTruncated || result.ValueTruncated
	}
	return dbclient.Result{
		Columns: []string{"Key", "Type", "TTL", "Value"},
		Rows:    [][]string{{key, kind, ttl, value}}, Truncated: truncated, ValueTruncated: valueTruncated,
	}, nil
}

func redisCursorValue(cursor string) string {
	if number, err := strconv.ParseUint(cursor, 10, 64); err == nil {
		return strconv.FormatUint(number, 10)
	}
	return cursor
}
