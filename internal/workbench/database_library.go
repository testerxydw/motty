package workbench

import (
	"bytes"
	"context"
	"encoding/csv"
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
	databaseFolderLimit        = 50
	databaseStatementMaxBytes  = 16 << 10
	databaseLibraryMaxBytes    = 768 << 10
	databaseFavoriteNameLength = 80
	databaseSQLExportMaxBytes  = 16 << 20
	databaseSQLExportMaxRows   = 10000
	databaseExportRowLimit     = databaseSQLExportMaxRows
)

type databaseHistoryEntry struct {
	ID        string    `json:"id"`
	ProfileID string    `json:"profile_id"`
	Kind      string    `json:"kind"`
	Statement string    `json:"statement"`
	Succeeded bool      `json:"succeeded"`
	At        time.Time `json:"at"`
}

type databaseFavorite struct {
	ID        string    `json:"id"`
	ProfileID string    `json:"profile_id,omitempty"`
	Kind      string    `json:"kind"`
	Scope     string    `json:"scope,omitempty"`
	Name      string    `json:"name"`
	Statement string    `json:"statement"`
	FolderID  string    `json:"folder_id,omitempty"`
	UpdatedAt time.Time `json:"updated_at,omitempty"`
}

type databaseQueryFolder struct {
	ID        string `json:"id"`
	ProfileID string `json:"profile_id,omitempty"`
	Kind      string `json:"kind"`
	Scope     string `json:"scope,omitempty"`
	Name      string `json:"name"`
}

// databaseLibraryScope marks where a favorite or folder lives: "" scopes it to
// one connection profile, "global" makes it available from every connection of
// the same kind. Legacy saved records carry no scope, so they keep the
// connection scope without any migration.
const (
	databaseLibraryScopeAny        = "any"
	databaseLibraryScopeConnection = ""
	databaseLibraryScopeGlobal     = "global"
)

func databaseFavoriteGlobal(entry databaseFavorite) bool {
	return entry.Scope == databaseLibraryScopeGlobal || entry.ProfileID == ""
}

func databaseFavoriteProfileID(entry databaseFavorite) string {
	if databaseFavoriteGlobal(entry) {
		return ""
	}
	return entry.ProfileID
}

func databaseFolderGlobal(entry databaseQueryFolder) bool {
	return entry.Scope == databaseLibraryScopeGlobal
}

func databaseFolderProfileID(entry databaseQueryFolder) string {
	if databaseFolderGlobal(entry) {
		return ""
	}
	return entry.ProfileID
}

func cleanDatabaseStatement(value string) string {
	return cleanSnippetCommand(value, databaseStatementMaxBytes)
}

func normalizeDatabaseHistoryStatement(value string) string {
	return strings.TrimSpace(cleanDatabaseStatement(value))
}

func (state *State) databaseLibraryIDTaken(id string) bool {
	return slices.ContainsFunc(state.database.favorites, func(entry databaseFavorite) bool { return entry.ID == id }) ||
		slices.ContainsFunc(state.database.folders, func(entry databaseQueryFolder) bool { return entry.ID == id })
}

func databaseLibraryEntrySize(value any) int {
	data, _ := json.Marshal(value)
	return len(data) + 1
}

func (state *State) databaseLibrarySize() int {
	total := 0
	for _, entry := range state.database.history {
		total += databaseLibraryEntrySize(entry)
	}
	for _, entry := range state.database.favorites {
		total += databaseLibraryEntrySize(entry)
	}
	for _, entry := range state.database.folders {
		total += databaseLibraryEntrySize(entry)
	}
	return total
}

func (state *State) trimDatabaseHistory() {
	total := state.databaseLibrarySize()
	for total > databaseLibraryMaxBytes && len(state.database.history) > 0 {
		index := len(state.database.history) - 1
		total -= databaseLibraryEntrySize(state.database.history[index])
		state.database.history = state.database.history[:index]
	}
}

func (state *State) trimDatabaseLibrary() {
	state.trimDatabaseHistory()
	total := state.databaseLibrarySize()
	for total > databaseLibraryMaxBytes && len(state.database.favorites) > 0 {
		index := len(state.database.favorites) - 1
		total -= databaseLibraryEntrySize(state.database.favorites[index])
		state.database.favorites = state.database.favorites[:index]
	}
	for total > databaseLibraryMaxBytes && len(state.database.folders) > 0 {
		index := len(state.database.folders) - 1
		total -= databaseLibraryEntrySize(state.database.folders[index])
		state.database.folders = state.database.folders[:index]
	}
	for index := range state.database.favorites {
		if _, ok := state.databaseFolderByID(state.database.favorites[index].FolderID); !ok {
			state.database.favorites[index].FolderID = ""
		}
	}
}

func (state *State) databaseFavoriteFits(entry databaseFavorite, replacingID string) bool {
	total := state.databaseLibrarySize()
	for _, have := range state.database.favorites {
		if have.ID == replacingID {
			total -= databaseLibraryEntrySize(have)
			break
		}
	}
	return total+databaseLibraryEntrySize(entry) <= databaseLibraryMaxBytes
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
	state.database.history = slices.DeleteFunc(state.database.history, func(have databaseHistoryEntry) bool { return have.ID == entry.ID })
	state.database.history = slices.Insert(state.database.history, 0, entry)
	if len(state.database.history) > databaseHistoryLimit {
		state.database.history = state.database.history[:databaseHistoryLimit]
	}
	state.trimDatabaseHistory()
	state.save()
}

func (state *State) databaseHistoryFor(profileID string, kind dbclient.Kind) []databaseHistoryEntry {
	var entries []databaseHistoryEntry
	for _, entry := range state.database.history {
		if entry.ProfileID == profileID && dbclient.Kind(entry.Kind) == kind {
			entries = append(entries, entry)
		}
	}
	return entries
}

func (state *State) clearDatabaseHistory(profileID string, kind dbclient.Kind) {
	state.database.history = slices.DeleteFunc(state.database.history, func(entry databaseHistoryEntry) bool {
		return entry.ProfileID == profileID && dbclient.Kind(entry.Kind) == kind
	})
	state.save()
}

// databaseFavoritesFor returns the favorites visible from the given connection:
// its own plus every global one. filter, when set, narrows to exactly one scope.
func (state *State) databaseFavoritesFor(profileID string, kind dbclient.Kind, filter ...string) []databaseFavorite {
	scopeFilter := databaseLibraryScopeAny
	if len(filter) > 0 {
		scopeFilter = filter[0]
	}
	var entries []databaseFavorite
	for _, entry := range state.database.favorites {
		if dbclient.Kind(entry.Kind) != kind {
			continue
		}
		if scopeFilter == databaseLibraryScopeGlobal && !databaseFavoriteGlobal(entry) {
			continue
		}
		if scopeFilter == databaseLibraryScopeConnection && databaseFavoriteGlobal(entry) {
			continue
		}
		if !databaseFavoriteGlobal(entry) && entry.ProfileID != profileID {
			continue
		}
		entries = append(entries, entry)
	}
	return entries
}

// databaseFoldersFor returns the folders visible from the given connection:
// its own plus every global one. filter, when set, narrows to exactly one scope.
func (state *State) databaseFoldersFor(profileID string, kind dbclient.Kind, filter ...string) []databaseQueryFolder {
	scopeFilter := databaseLibraryScopeAny
	if len(filter) > 0 {
		scopeFilter = filter[0]
	}
	var entries []databaseQueryFolder
	for _, entry := range state.database.folders {
		if dbclient.Kind(entry.Kind) != kind {
			continue
		}
		if scopeFilter == databaseLibraryScopeGlobal && !databaseFolderGlobal(entry) {
			continue
		}
		if scopeFilter == databaseLibraryScopeConnection && databaseFolderGlobal(entry) {
			continue
		}
		if !databaseFolderGlobal(entry) && entry.ProfileID != profileID {
			continue
		}
		entries = append(entries, entry)
	}
	return entries
}

func (state *State) databaseFolderByID(id string) (databaseQueryFolder, bool) {
	index := slices.IndexFunc(state.database.folders, func(entry databaseQueryFolder) bool { return entry.ID == id })
	if index < 0 {
		return databaseQueryFolder{}, false
	}
	return state.database.folders[index], true
}

func (state *State) databaseFolderName(id string) string {
	if id == "" {
		return ""
	}
	if folder, ok := state.databaseFolderByID(id); ok {
		return folder.Name
	}
	return ""
}

func cleanDatabaseLibraryName(value string) string {
	return cleanSnippetText(strings.Join(strings.Fields(value), " "), databaseFavoriteNameLength)
}

func (state *State) saveDatabaseFavorite(profileID string, kind dbclient.Kind, name, statement string) (databaseFavorite, bool) {
	return state.saveDatabaseFavoriteInFolderScoped(profileID, kind, databaseLibraryScopeConnection, name, statement, "")
}

// saveDatabaseFavoriteInFolder keeps the legacy connection-scope signature;
// scoped saves go through saveDatabaseFavoriteInFolderScoped.
func (state *State) saveDatabaseFavoriteInFolder(profileID string, kind dbclient.Kind, name, statement, folderID string) (databaseFavorite, bool) {
	return state.saveDatabaseFavoriteInFolderScoped(profileID, kind, databaseLibraryScopeConnection, name, statement, folderID)
}

func (state *State) saveDatabaseFavoriteInFolderScoped(profileID string, kind dbclient.Kind, scope, name, statement, folderID string) (databaseFavorite, bool) {
	name = cleanDatabaseLibraryName(name)
	scope = normalizeDatabaseLibraryScope(scope)
	global := scope == databaseLibraryScopeGlobal
	if name == "" || strings.TrimSpace(statement) == "" || (!global && profileID == "") || len(statement) > databaseStatementMaxBytes {
		return databaseFavorite{}, false
	}
	if folderID != "" {
		folder, ok := state.databaseFolderByID(folderID)
		if !ok || folder.Kind != string(kind) || databaseFolderGlobal(folder) != global {
			return databaseFavorite{}, false
		}
	}
	if len(state.database.favorites) >= databaseFavoriteLimit {
		return databaseFavorite{}, false
	}
	entry := databaseFavorite{
		ID: freshDatabaseLibraryID("database_query_", state.databaseLibraryIDTaken), ProfileID: databaseFavoriteProfileIDFor(profileID, global),
		Kind: string(kind), Scope: scope, Name: name, Statement: statement, FolderID: folderID, UpdatedAt: time.Now(),
	}
	if !state.databaseFavoriteFits(entry, "") {
		return databaseFavorite{}, false
	}
	state.database.favorites = slices.Insert(state.database.favorites, 0, entry)
	state.save()
	return entry, true
}

func normalizeDatabaseLibraryScope(scope string) string {
	if scope == databaseLibraryScopeGlobal {
		return databaseLibraryScopeGlobal
	}
	return databaseLibraryScopeConnection
}

func databaseFavoriteProfileIDFor(profileID string, global bool) string {
	if global {
		return ""
	}
	return profileID
}

func (state *State) updateDatabaseFavorite(id, name, statement, folderID string, at time.Time) (databaseFavorite, bool) {
	index := slices.IndexFunc(state.database.favorites, func(entry databaseFavorite) bool { return entry.ID == id })
	if index < 0 {
		return databaseFavorite{}, false
	}
	entry := state.database.favorites[index]
	name = cleanDatabaseLibraryName(name)
	if name == "" || strings.TrimSpace(statement) == "" || len(statement) > databaseStatementMaxBytes {
		return databaseFavorite{}, false
	}
	if folderID != "" {
		folder, ok := state.databaseFolderByID(folderID)
		if !ok || folder.Kind != entry.Kind || databaseFolderGlobal(folder) != databaseFavoriteGlobal(entry) {
			return databaseFavorite{}, false
		}
	}
	entry.Name, entry.Statement, entry.FolderID, entry.UpdatedAt = name, statement, folderID, at
	if !state.databaseFavoriteFits(entry, id) {
		return databaseFavorite{}, false
	}
	state.database.favorites = slices.Delete(state.database.favorites, index, index+1)
	state.database.favorites = slices.Insert(state.database.favorites, 0, entry)
	state.save()
	return entry, true
}

func (state *State) copyDatabaseFavorite(id string) (databaseFavorite, bool) {
	entry, ok := state.databaseFavoriteByID(id)
	if !ok {
		return databaseFavorite{}, false
	}
	return state.saveDatabaseFavoriteInFolderScoped(entry.ProfileID, dbclient.Kind(entry.Kind), entry.Scope, entry.Name, entry.Statement, entry.FolderID)
}

func (state *State) databaseFavoriteByID(id string) (databaseFavorite, bool) {
	index := slices.IndexFunc(state.database.favorites, func(entry databaseFavorite) bool { return entry.ID == id })
	if index < 0 {
		return databaseFavorite{}, false
	}
	return state.database.favorites[index], true
}

func (state *State) deleteDatabaseFavorite(id string) {
	state.database.favorites = slices.DeleteFunc(state.database.favorites, func(entry databaseFavorite) bool { return entry.ID == id })
	state.save()
}

func (state *State) deleteDatabaseHistory(id string) {
	state.database.history = slices.DeleteFunc(state.database.history, func(entry databaseHistoryEntry) bool { return entry.ID == id })
	state.save()
}

func (state *State) saveDatabaseFolder(profileID string, kind dbclient.Kind, name string) (databaseQueryFolder, bool) {
	return state.saveDatabaseFolderScoped(profileID, kind, databaseLibraryScopeConnection, name)
}

func (state *State) saveDatabaseFolderScoped(profileID string, kind dbclient.Kind, scope, name string) (databaseQueryFolder, bool) {
	name = cleanDatabaseLibraryName(name)
	scope = normalizeDatabaseLibraryScope(scope)
	global := scope == databaseLibraryScopeGlobal
	if (!global && profileID == "") || name == "" || len(state.database.folders) >= databaseFolderLimit {
		return databaseQueryFolder{}, false
	}
	folderProfile := databaseFavoriteProfileIDFor(profileID, global)
	if slices.ContainsFunc(state.database.folders, func(entry databaseQueryFolder) bool {
		return databaseFolderProfileID(entry) == folderProfile && entry.Kind == string(kind) && databaseFolderGlobal(entry) == global && strings.EqualFold(entry.Name, name)
	}) {
		return databaseQueryFolder{}, false
	}
	entry := databaseQueryFolder{ID: freshDatabaseLibraryID("database_folder_", state.databaseLibraryIDTaken), ProfileID: folderProfile, Kind: string(kind), Scope: scope, Name: name}
	if state.databaseLibrarySize()+databaseLibraryEntrySize(entry) > databaseLibraryMaxBytes {
		return databaseQueryFolder{}, false
	}
	state.database.folders = append(state.database.folders, entry)
	state.save()
	return entry, true
}

func (state *State) renameDatabaseFolder(id, name string) (databaseQueryFolder, bool) {
	index := slices.IndexFunc(state.database.folders, func(entry databaseQueryFolder) bool { return entry.ID == id })
	if index < 0 {
		return databaseQueryFolder{}, false
	}
	entry := state.database.folders[index]
	name = cleanDatabaseLibraryName(name)
	if name == "" || slices.ContainsFunc(state.database.folders, func(have databaseQueryFolder) bool {
		return have.ID != id && databaseFolderProfileID(have) == databaseFolderProfileID(entry) && have.Kind == entry.Kind && databaseFolderGlobal(have) == databaseFolderGlobal(entry) && strings.EqualFold(have.Name, name)
	}) {
		return databaseQueryFolder{}, false
	}
	if state.databaseLibrarySize()-databaseLibraryEntrySize(state.database.folders[index])+databaseLibraryEntrySize(databaseQueryFolder{ID: entry.ID, ProfileID: entry.ProfileID, Kind: entry.Kind, Scope: entry.Scope, Name: name}) > databaseLibraryMaxBytes {
		return databaseQueryFolder{}, false
	}
	entry.Name = name
	state.database.folders[index] = entry
	state.save()
	return entry, true
}

// deleteDatabaseFolder removes the folder and detaches its favorites; global
// folders only lose their FolderID so the saved queries themselves survive.
func (state *State) deleteDatabaseFolder(id string) {
	if _, ok := state.databaseFolderByID(id); !ok {
		return
	}
	state.database.folders = slices.DeleteFunc(state.database.folders, func(entry databaseQueryFolder) bool { return entry.ID == id })
	for index := range state.database.favorites {
		if state.database.favorites[index].FolderID == id {
			state.database.favorites[index].FolderID = ""
		}
	}
	state.save()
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
	for rowIndex, row := range result.Rows {
		values := make([]string, len(row))
		for index, value := range row {
			if databaseResultIsNull(result, rowIndex, index) {
				value = ""
			}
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
		Nulls   [][]bool   `json:"nulls,omitempty"`
	}{Columns: result.Columns, Rows: result.Rows, Nulls: result.Nulls}, "", "  ")
}

func databaseResultJSONL(result dbclient.Result) ([]byte, error) {
	var data bytes.Buffer
	encoder := json.NewEncoder(&data)
	encoder.SetEscapeHTML(false)
	for row := range result.Rows {
		values := make([]any, len(result.Columns))
		for column := range values {
			if !databaseResultIsNull(result, row, column) {
				values[column] = result.Rows[row][column]
			}
		}
		if err := encoder.Encode(struct {
			Columns []string `json:"columns"`
			Row     []any    `json:"row"`
		}{Columns: result.Columns, Row: values}); err != nil {
			return nil, err
		}
	}
	return data.Bytes(), nil
}

func databaseResultTSVExport(result dbclient.Result) ([]byte, error) {
	var data bytes.Buffer
	writeRow := func(cells []string) {
		for index, cell := range cells {
			if index > 0 {
				data.WriteByte('\t')
			}
			data.WriteString(databaseTSVCell(cell))
		}
		data.WriteByte('\n')
	}
	writeRow(result.Columns)
	for rowIndex, row := range result.Rows {
		cells := make([]string, len(row))
		for index, value := range row {
			if databaseResultIsNull(result, rowIndex, index) {
				value = ""
			}
			cells[index] = value
		}
		writeRow(cells)
	}
	return data.Bytes(), nil
}

// databaseTSVCell keeps one value on one TSV line: tabs and line breaks become
// their escaped forms, and NULL is written as an empty cell by the caller.
func databaseTSVCell(value string) string {
	return strings.NewReplacer("\t", `\t`, "\r", `\r`, "\n", `\n`).Replace(value)
}

func databaseResultMarkdownExport(result dbclient.Result) ([]byte, error) {
	var data bytes.Buffer
	writeRow := func(cells []string) {
		data.WriteByte('|')
		for _, cell := range cells {
			data.WriteString(" ")
			data.WriteString(databaseMarkdownCell(cell))
			data.WriteString(" |")
		}
		data.WriteByte('\n')
	}
	writeRow(result.Columns)
	separators := make([]string, len(result.Columns))
	for index := range separators {
		separators[index] = "---"
	}
	writeRow(separators)
	for rowIndex, row := range result.Rows {
		cells := make([]string, len(row))
		for index, value := range row {
			if databaseResultIsNull(result, rowIndex, index) {
				value = ""
			}
			cells[index] = value
		}
		writeRow(cells)
	}
	return data.Bytes(), nil
}

// databaseMarkdownCell keeps a value inside its table cell: pipes are escaped
// and line breaks become <br>; NULL is written as an empty cell by the caller.
func databaseMarkdownCell(value string) string {
	value = strings.ReplaceAll(value, "|", `\|`)
	value = strings.ReplaceAll(value, "\r\n", "<br>")
	value = strings.ReplaceAll(value, "\n", "<br>")
	return strings.ReplaceAll(value, "\r", "<br>")
}

func validateDatabaseResultExport(result dbclient.Result) error {
	if result.ValueTruncated {
		return errors.New("result contains truncated values")
	}
	if len(result.Columns) == 0 || len(result.Rows) == 0 {
		return errors.New("result has no columns or rows")
	}
	if len(result.Nulls) > 0 && len(result.Nulls) != len(result.Rows) {
		return errors.New("NULL matrix does not match result rows")
	}
	for row := range result.Rows {
		if len(result.Rows[row]) != len(result.Columns) {
			return errors.New("result row width does not match its columns")
		}
		if len(result.Nulls) > 0 && len(result.Nulls[row]) != len(result.Columns) {
			return errors.New("NULL matrix row width does not match its columns")
		}
	}
	return nil
}

func (w *databaseWindow) canScopeExport() bool {
	return w.profile.Kind == dbclient.MySQL && w.browseTable != "" && w.client != nil && !w.running && !w.exportLoading
}

func (w *databaseWindow) exportResult(format string) {
	if format == "" {
		format = "csv"
	}
	if w.canScopeExport() && w.exportScope != "" && w.exportScope != "current" {
		w.exportScopedResult(format)
		return
	}
	w.exportResultData(format, w.result)
}

// exportResultData writes the given result; scoped exports reuse it after
// loading their own rows.
// exportScopedResult loads filtered or whole-table rows with a read-only SELECT
// and then reuses the normal export path.
func (w *databaseWindow) exportScopedResult(format string) {
	if w.exportLoading {
		return
	}
	statement, err := w.exportScopeStatement()
	if err != nil {
		w.failAction(fmt.Sprintf(w.owner.messages.Database.ExportFailedFmt, err))
		return
	}
	client, generation := w.client, w.generation
	w.exportLoading = true
	w.invalidate()
	go func() {
		result, err := runDatabaseCommand(w.ctx, client, dbclient.MySQL, statement, databaseExportRowLimit)
		w.post(generation, func() {
			w.exportLoading = false
			m := w.owner.messages.Database
			if err != nil {
				w.failAction(fmt.Sprintf(m.ExportFailedFmt, err))
			} else if result.Truncated {
				w.failAction(m.ExportScopeTruncated)
			} else {
				w.exportResultData(format, result)
			}
			w.invalidate()
		}, nil)
	}()
}

func (w *databaseWindow) exportScopeStatement() (string, error) {
	table := databaseQualifiedMySQLTable(w.browseDatabase, w.browseTable)
	limit := " LIMIT " + strconv.Itoa(databaseExportRowLimit+1)
	if w.exportScope == "table" {
		return "SELECT * FROM " + table + limit, nil
	}
	columns := slices.Clone(w.resultColumns)
	where := databaseBrowserFilterWhere(columns, w.filterApplied)
	if w.filterAppliedMode == databaseFilterColumns {
		conditions, err := databaseConditionsWhere(columns, w.appliedConditions)
		if err != nil {
			return "", err
		}
		where = conditions
	}
	order, err := databaseSortsOrder(columns, w.appliedSorts)
	if err != nil {
		return "", err
	}
	return "SELECT * FROM " + table + where + order + limit, nil
}

func (w *databaseWindow) exportResultData(format string, result dbclient.Result) {
	if len(result.Columns) == 0 || len(result.Rows) == 0 {
		return
	}
	m := w.owner.messages.Database
	if result.ValueTruncated {
		w.failAction(m.ExportTruncated)
		return
	}
	if err := validateDatabaseResultExport(result); err != nil {
		w.failAction(fmt.Sprintf(m.ExportFailedFmt, err))
		return
	}
	format = strings.ToLower(strings.TrimSpace(format))
	var data []byte
	var err error
	switch format {
	case "csv":
		data, err = databaseResultCSV(result)
	case "json":
		data, err = databaseResultJSON(result)
	case "jsonl":
		data, err = databaseResultJSONL(result)
	case "tsv":
		data, err = databaseResultTSVExport(result)
	case "markdown":
		data, err = databaseResultMarkdownExport(result)
	case "sql":
		if w.profile.Kind != dbclient.MySQL || w.browseTable == "" {
			w.failAction(m.ExportSQLUnavailable)
			return
		}
		data, err = databaseResultSQL(databaseQualifiedMySQLTable(w.browseDatabase, w.browseTable), result)
	default:
		err = fmt.Errorf("unsupported export format %q", format)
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
	if format == "csv" {
		w.owner.status += " " + m.ExportCSVNullHint
	}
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
