package workbench

import (
	"context"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/text"
	"github.com/vivaui/viva/ui/pagination"
	"motty/internal/dbclient"
)

func TestDatabaseHistoryPersistsLocallyWithStatusAndDeduplicates(t *testing.T) {
	_, options := newWorld(t)
	state := newTestState(t, options)
	profileID := "database_history_test"
	first := time.Date(2026, 11, 26, 10, 0, 0, 0, time.UTC)
	latest := first.Add(time.Minute)
	state.recordDatabaseHistory(profileID, dbclient.MySQL, "  SELECT 1;\n", true, first)
	state.recordDatabaseHistory(profileID, dbclient.MySQL, "SELECT 1;", false, latest)
	state.recordDatabaseHistory(profileID, dbclient.Redis, "SELECT 1;", true, latest)
	if len(state.database.history) != 2 {
		t.Fatalf("history = %+v", state.database.history)
	}
	entry := state.databaseHistoryFor(profileID, dbclient.MySQL)[0]
	if entry.Statement != "SELECT 1;" || entry.Succeeded || !entry.At.Equal(latest) {
		t.Fatalf("updated history entry = %+v", entry)
	}
	data, err := json.Marshal(state.snapshot())
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(data), "password") || strings.Contains(string(data), profileID+"\"password") {
		t.Fatalf("history snapshot contains a password field: %s", data)
	}
	restarted := newTestState(t, options)
	if got := restarted.databaseHistoryFor(profileID, dbclient.MySQL); len(got) != 1 || got[0].Succeeded || !got[0].At.Equal(latest) {
		t.Fatalf("restored history = %+v", got)
	}
	restarted.clearDatabaseHistory(profileID, dbclient.MySQL)
	if len(restarted.databaseHistoryFor(profileID, dbclient.Redis)) != 1 {
		t.Fatal("clearing MySQL history removed Redis history")
	}
	if restarted := newTestState(t, options); len(restarted.databaseHistoryFor(profileID, dbclient.MySQL)) != 0 {
		t.Fatal("cleared history returned after restart")
	}
}

func TestDatabaseLibraryPreservesSQLWhitespaceCommentsAndLiteralCase(t *testing.T) {
	state := newTestState(t, testOptions(t))
	statements := []string{
		"SELECT 'a  b'",
		"SELECT 'a b'",
		"SELECT 'Value'",
		"SELECT 'value'",
		"-- keep this comment\nSELECT 1",
		"SELECT 1 -- and this comment",
	}
	for index, statement := range statements {
		state.recordDatabaseHistory("database_sql", dbclient.MySQL, statement, true, time.Now().Add(time.Duration(index)*time.Second))
	}
	if len(state.database.history) != len(statements) {
		t.Fatalf("distinct SQL was deduplicated: %+v", state.database.history)
	}
	for _, statement := range statements {
		found := slices.ContainsFunc(state.database.history, func(entry databaseHistoryEntry) bool { return entry.Statement == statement })
		if !found {
			t.Fatalf("SQL was rewritten: %q not in %+v", statement, state.database.history)
		}
	}
}

func TestDatabaseFavoritesPersistAndProfileDeletionRemovesOnlyFavorites(t *testing.T) {
	_, options := newWorld(t)
	state := newTestState(t, options)
	profile := databaseProfile{ID: "database_favorite_test", Name: "Local", Kind: dbclient.MySQL, Address: "127.0.0.1:3306"}
	state.database.profiles = []databaseProfile{profile}
	entry, ok := state.saveDatabaseFavorite(profile.ID, profile.Kind, "  Daily\nreport  ", "SELECT *\nFROM reports")
	if !ok || entry.Name != "Daily report" || entry.Statement != "SELECT *\nFROM reports" {
		t.Fatalf("favorite = %+v, %v", entry, ok)
	}
	entry, ok = state.saveDatabaseFavorite(profile.ID, profile.Kind, "Renamed", " \nSELECT *\nFROM reports \n")
	if !ok || entry.Name != "Renamed" || len(state.database.favorites) != 2 || entry.ID == state.database.favorites[1].ID {
		t.Fatalf("copied favorite = %+v, %v; all=%+v", entry, ok, state.database.favorites)
	}
	updated, ok := state.updateDatabaseFavorite(state.database.favorites[1].ID, "Daily renamed", state.database.favorites[1].Statement, "", time.Now())
	if !ok || updated.Name != "Daily renamed" || len(state.database.favorites) != 2 {
		t.Fatalf("renamed favorite = %+v, %v", updated, ok)
	}
	state.recordDatabaseHistory(profile.ID, profile.Kind, "SELECT 1", true, time.Now())
	restarted := newTestState(t, options)
	if got := restarted.databaseFavoritesFor(profile.ID, profile.Kind); len(got) != 2 || !slices.ContainsFunc(got, func(entry databaseFavorite) bool { return entry.Name == "Renamed" }) || !slices.ContainsFunc(got, func(entry databaseFavorite) bool { return entry.Name == "Daily renamed" }) {
		t.Fatalf("restored favorites = %+v", got)
	}
	restored := restarted.databaseFavoritesFor(profile.ID, profile.Kind)
	if entry, ok := restarted.copyDatabaseFavorite(restored[0].ID); !ok || entry.ID == restored[0].ID || len(restarted.database.favorites) != 3 {
		t.Fatal("copy did not preserve an independent query")
	}
	if _, ok := restarted.saveDatabaseFavorite(profile.ID, profile.Kind, "Case sensitive", "select * from reports"); !ok || len(restarted.database.favorites) != 4 {
		t.Fatal("case-sensitive SQL favorites overwrote each other")
	}
	restarted.deleteDatabaseProfile(profile.ID)
	if len(restarted.database.favorites) != 0 || len(restarted.databaseHistoryFor(profile.ID, profile.Kind)) != 1 {
		t.Fatalf("profile deletion left favorites=%+v history=%+v", restarted.database.favorites, restarted.database.history)
	}
}

func TestRestoreDatabaseLibraryRejectsDamagedEntriesAndBoundsCounts(t *testing.T) {
	state := &State{}
	at := time.Now()
	history := make([]savedDatabaseHistoryEntry, databaseHistoryLimit+10)
	for index := range history {
		history[index] = savedDatabaseHistoryEntry{ProfileID: "database_test", Kind: "mysql", Statement: "SELECT " + strconv.Itoa(index), At: at}
	}
	favorites := make([]savedDatabaseFavorite, databaseFavoriteLimit+10)
	for index := range favorites {
		favorites[index] = savedDatabaseFavorite{ProfileID: "database_test", Kind: "redis", Name: "Query", Statement: "PING"}
	}
	history = append(history,
		savedDatabaseHistoryEntry{ID: "bad-kind", ProfileID: "database_test", Kind: "postgres", Statement: "SELECT 1", At: at},
		savedDatabaseHistoryEntry{ID: "bad-time", ProfileID: "database_test", Kind: "mysql", Statement: "SELECT 1"},
	)
	favorites = append(favorites, savedDatabaseFavorite{ID: "bad-name", ProfileID: "database_test", Kind: "redis", Name: " \n ", Statement: "PING"})
	state.restoreDatabaseLibrary(history, favorites, nil)
	if len(state.database.history) != databaseHistoryLimit || len(state.database.favorites) != databaseFavoriteLimit {
		t.Fatalf("restored counts history=%d favorites=%d", len(state.database.history), len(state.database.favorites))
	}
	for _, entry := range state.database.history {
		if entry.ID == "old" || entry.Statement == "" {
			t.Fatalf("damaged history survived: %+v", entry)
		}
	}
	full := newTestState(t, testOptions(t))
	for index := 0; index < databaseFavoriteLimit; index++ {
		entry, ok := full.saveDatabaseFavorite("database_test", dbclient.Redis, "Query", "PING "+strings.Repeat("x", index+1))
		if !ok {
			t.Fatalf("favorite %d was rejected: %+v", index, entry)
		}
	}
	if entry, ok := full.updateDatabaseFavorite(full.database.favorites[0].ID, "Updated", full.database.favorites[0].Statement, "", time.Now()); !ok || entry.Name != "Updated" || len(full.database.favorites) != databaseFavoriteLimit {
		t.Fatalf("favorite at capacity was not updated: %+v, %v", entry, ok)
	}
	if _, ok := full.saveDatabaseFavorite("database_test", dbclient.Redis, "Overflow", "PING overflow"); ok {
		t.Fatal("favorite beyond capacity was accepted")
	}
}

func TestDatabaseSavedQueryFoldersAndLegacyCompatibility(t *testing.T) {
	_, options := newWorld(t)
	state := newTestState(t, options)
	profile := databaseProfile{ID: "database_folder_test", Name: "Local", Kind: dbclient.MySQL, Address: "127.0.0.1:3306"}
	state.database.profiles = []databaseProfile{profile}
	folder, ok := state.saveDatabaseFolder(profile.ID, profile.Kind, "Reports")
	if !ok || folder.ID == "" {
		t.Fatalf("folder = %+v, %v", folder, ok)
	}
	first, ok := state.saveDatabaseFavoriteInFolder(profile.ID, profile.Kind, "Daily", "SELECT 1", folder.ID)
	if !ok || first.FolderID != folder.ID || first.UpdatedAt.IsZero() {
		t.Fatalf("saved query = %+v, %v", first, ok)
	}
	second, ok := state.saveDatabaseFavoriteInFolder(profile.ID, profile.Kind, "Daily copy", "SELECT 1", folder.ID)
	if !ok || second.ID == first.ID {
		t.Fatal("identical SQL did not get independent identities")
	}
	if _, ok := state.saveDatabaseFolder(profile.ID, profile.Kind, " reports "); ok {
		t.Fatal("duplicate folder name was accepted")
	}
	if _, ok := state.renameDatabaseFolder(folder.ID, "Daily reports"); !ok {
		t.Fatal("folder rename failed")
	}
	state.deleteDatabaseFolder(folder.ID)
	if len(state.database.folders) != 0 || len(state.database.favorites) != 2 {
		t.Fatalf("folder deletion cascaded: folders=%+v queries=%+v", state.database.folders, state.database.favorites)
	}
	for _, entry := range state.database.favorites {
		if entry.FolderID != "" {
			t.Fatalf("query was not moved to root: %+v", entry)
		}
	}
	state.recordDatabaseHistory(profile.ID, profile.Kind, "SELECT 1", true, time.Now())
	historyCount := len(state.database.history)
	restarted := newTestState(t, options)
	if len(restarted.database.favorites) != 2 || len(restarted.database.history) != historyCount {
		t.Fatalf("restored library queries=%d history=%d", len(restarted.database.favorites), len(restarted.database.history))
	}
	restarted.deleteDatabaseProfile(profile.ID)
	if len(restarted.database.favorites) != 0 || len(restarted.database.folders) != 0 || len(restarted.database.history) != historyCount {
		t.Fatal("profile deletion did not preserve history and remove query data")
	}

	legacy := &State{}
	legacy.restoreDatabaseLibrary(nil, []savedDatabaseFavorite{
		{ID: "database_favorite_legacy", ProfileID: profile.ID, Kind: "mysql", Name: "Legacy", Statement: "SELECT 'Value'"},
		{ProfileID: profile.ID, Kind: "mysql", Name: "No id", Statement: "SELECT 2"},
	}, nil)
	if len(legacy.database.favorites) != 2 || legacy.database.favorites[0].FolderID != "" || !legacy.database.favorites[0].UpdatedAt.IsZero() {
		t.Fatalf("legacy favorites = %+v", legacy.database.favorites)
	}
	var oldJSON struct {
		Favorites []map[string]any `json:"database_favorites"`
	}
	oldJSON.Favorites = []map[string]any{{"id": "database_favorite_legacy", "profile_id": profile.ID, "kind": "mysql", "name": "Legacy", "statement": "SELECT 1"}}
	data, err := json.Marshal(oldJSON)
	if err != nil || !strings.Contains(string(data), `"database_favorites"`) || strings.Contains(string(data), "folder_id") || strings.Contains(string(data), "updated_at") {
		t.Fatalf("legacy JSON shape = %s, %v", data, err)
	}
}

func TestDatabaseLibraryRejectsOversizeWithoutLosingData(t *testing.T) {
	state := newTestState(t, testOptions(t))
	if _, ok := state.saveDatabaseFavorite("database_test", dbclient.MySQL, "Oversized", strings.Repeat("x", databaseStatementMaxBytes+1)); ok {
		t.Fatal("oversized SQL was accepted")
	}
	if len(state.database.favorites) != 0 || len(state.database.history) != 0 {
		t.Fatal("failed save modified the library")
	}
	state.database.history = []databaseHistoryEntry{{ID: "history", ProfileID: "database_test", Kind: "mysql", Statement: strings.Repeat("h", databaseLibraryMaxBytes), At: time.Now()}}
	before := append([]databaseHistoryEntry(nil), state.database.history...)
	if _, ok := state.saveDatabaseFavorite("database_test", dbclient.MySQL, "No room", "SELECT 1"); ok {
		t.Fatal("save exceeded the aggregate budget")
	}
	if !reflect.DeepEqual(state.database.history, before) || len(state.database.favorites) != 0 {
		t.Fatal("rejected save trimmed existing history")
	}
}

func TestDatabaseHistoryBudgetPreservesSavedQueriesAndFolders(t *testing.T) {
	state := newTestState(t, testOptions(t))
	profile := databaseProfile{ID: "database_budget_test", Kind: dbclient.MySQL}
	if _, ok := state.saveDatabaseFolder(profile.ID, profile.Kind, "Reports"); !ok {
		t.Fatal("folder save failed")
	}
	if _, ok := state.saveDatabaseFavoriteInFolder(profile.ID, profile.Kind, "Daily", "SELECT 1", state.database.folders[0].ID); !ok {
		t.Fatal("query save failed")
	}
	favorite := state.database.favorites[0]
	folder := state.database.folders[0]
	state.database.history = make([]databaseHistoryEntry, databaseHistoryLimit)
	for index := range state.database.history {
		statement := fmt.Sprintf("SELECT %d;", index) + strings.Repeat("x", databaseStatementMaxBytes-10)
		state.database.history[index] = databaseHistoryEntry{ID: databaseHistoryID(profile.ID, profile.Kind, statement), ProfileID: profile.ID, Kind: "mysql", Statement: statement, At: time.Now()}
	}
	state.recordDatabaseHistory(profile.ID, profile.Kind, "SELECT 42", true, time.Now())
	if state.databaseLibrarySize() > databaseLibraryMaxBytes {
		t.Fatalf("library size = %d", state.databaseLibrarySize())
	}
	if len(state.database.favorites) != 1 || state.database.favorites[0] != favorite || len(state.database.folders) != 1 || state.database.folders[0] != folder {
		t.Fatal("history trimming removed saved query data")
	}
}

func TestDatabaseFolderLimitAndRestoreIdentityCollision(t *testing.T) {
	state := newTestState(t, testOptions(t))
	profile := databaseProfile{ID: "database_folder_limit_test", Kind: dbclient.Redis}
	for index := 0; index < databaseFolderLimit; index++ {
		if _, ok := state.saveDatabaseFolder(profile.ID, profile.Kind, fmt.Sprintf("Folder %d", index)); !ok {
			t.Fatalf("folder %d was rejected", index)
		}
	}
	if _, ok := state.saveDatabaseFolder(profile.ID, profile.Kind, "One too many"); ok {
		t.Fatal("folder limit was exceeded")
	}
	restored := &State{}
	restored.restoreDatabaseLibrary(nil, []savedDatabaseFavorite{
		{ID: "database_folder_shared", ProfileID: profile.ID, Kind: "redis", Name: "Collision", Statement: "GET key"},
		{ID: "database_folder_shared", ProfileID: profile.ID, Kind: "redis", Name: "Duplicate", Statement: "GET other"},
	}, []savedDatabaseQueryFolder{
		{ID: "database_folder_shared", ProfileID: profile.ID, Kind: "redis", Name: "Shared"},
	})
	if len(restored.database.folders) != 1 || len(restored.database.favorites) != 0 {
		t.Fatalf("colliding identities restored: folders=%+v favorites=%+v", restored.database.folders, restored.database.favorites)
	}
}

func TestDatabaseQueryLibraryManagementDoesNotExecuteSQL(t *testing.T) {
	var copied string
	options := testOptions(t)
	options.SetClipboardText = func(value string) error {
		copied = value
		return nil
	}
	state := newTestState(t, options)
	profile := databaseProfile{ID: "database_library_ui", Name: "Local", Kind: dbclient.MySQL, Address: "127.0.0.1:3306"}
	client := &scriptedDatabaseClient{kind: dbclient.MySQL}
	client.query = func(context.Context, string, int) (dbclient.Result, error) {
		return dbclient.Result{}, errors.New("management executed SQL")
	}
	w := &databaseWindow{owner: state, profile: profile, client: client}
	w.queryField.Bind(&w.query)
	w.favoriteField.Bind(&w.favoriteName)
	w.favoriteStatementField.Bind(&w.favoriteStatement)
	w.library.searchField.Bind(&w.library.search)
	w.folderNameField.Bind(&w.library.folderName)
	folder, ok := state.saveDatabaseFolder(profile.ID, profile.Kind, "Reports")
	if !ok {
		t.Fatal("folder save failed")
	}
	entry, ok := state.saveDatabaseFavoriteInFolder(profile.ID, profile.Kind, "Daily users", "SELECT * FROM users", folder.ID)
	if !ok {
		t.Fatal("query save failed")
	}
	state.recordDatabaseHistory(profile.ID, profile.Kind, "SELECT 1", false, time.Now())
	historyCount := len(state.database.history)
	w.openQueryLibrary()
	w.library.folderChoice = folder.ID
	w.syncDatabaseLibraryChoices()
	if rows := w.databaseLibraryRows(); len(rows) != 1 || rows[0].ID != entry.ID {
		t.Fatalf("library rows = %+v", rows)
	}
	w.library.search.Insert("missing")
	if rows := w.databaseLibraryRows(); len(rows) != 0 {
		t.Fatalf("search did not filter rows: %+v", rows)
	}
	w.library.search.ReplaceRange(gfxTextRange(&w.library.search), "reports")
	if rows := w.databaseLibraryRows(); len(rows) != 1 {
		t.Fatalf("folder-name search did not match: %+v", rows)
	}
	w.library.search.ReplaceRange(gfxTextRange(&w.library.search), "")
	w.actLibrary(hitDatabaseWindowLibraryCopy)
	if len(state.database.favorites) != 2 || state.database.favorites[0].ID == entry.ID {
		t.Fatal("library copy did not create an independent query")
	}
	w.library.selected = entry.ID
	w.actLibrary(hitDatabaseWindowLibraryRename)
	if !w.favoriteDialog || w.favoriteEditing != entry.ID || w.query.String() != "" {
		t.Fatal("rename did not open an independent query draft")
	}
	w.favoriteName.ReplaceRange(gfxTextRange(&w.favoriteName), "Renamed users")
	w.favoriteStatement.ReplaceRange(gfxTextRange(&w.favoriteStatement), "SELECT id FROM users")
	w.act(hitDatabaseWindowQueryFormSave)
	if got, ok := state.databaseFavoriteByID(entry.ID); !ok || got.Name != "Renamed users" || got.Statement != "SELECT id FROM users" || w.query.String() != "" {
		t.Fatalf("renamed query = %+v, %v; editor=%q", got, ok, w.query.String())
	}
	w.openQueryLibrary()
	w.library.folderChoice = ""
	w.library.selected = entry.ID
	w.actLibrary(hitDatabaseWindowLibraryLoad)
	if w.query.String() != "SELECT id FROM users" || w.library.open {
		t.Fatal("load did not update only the SQL editor")
	}
	w.running = true
	w.openQueryLibrary()
	w.actLibrary(hitDatabaseWindowLibraryLoad)
	if w.query.String() != "SELECT id FROM users" {
		t.Fatal("load changed the editor while a query was running")
	}
	w.running = false
	w.library.history = true
	w.syncDatabaseLibraryChoices()
	w.actLibrary(hitDatabaseWindowLibraryCopy)
	if copied != "SELECT 1" || len(state.database.history) != historyCount || len(client.queries) != 0 {
		t.Fatalf("history copy had side effects: copied=%q history=%d queries=%v", copied, len(state.database.history), client.queries)
	}
	w.actLibrary(hitDatabaseWindowLibraryDelete)
	if len(state.database.history) != historyCount-1 {
		t.Fatal("single history delete did not remove exactly one entry")
	}
	w.library.history = false
	w.library.folderChoice = folder.ID
	w.openLibraryFolderForm(hitDatabaseWindowFolderDelete)
	w.act(hitDatabaseWindowLibraryFormSave)
	if len(state.database.folders) != 0 || len(state.database.favorites) != 2 {
		t.Fatal("folder delete removed queries instead of moving them to root")
	}
	for _, query := range state.database.favorites {
		if query.FolderID != "" {
			t.Fatalf("query remained in deleted folder: %+v", query)
		}
	}
	if len(client.queries) != 0 || len(state.database.history) != historyCount-1 {
		t.Fatalf("management had execution/history side effects: queries=%v history=%d", client.queries, len(state.database.history))
	}
}

func TestDatabaseResultExportFormatsAndPrivateFile(t *testing.T) {
	result := dbclient.Result{Columns: []string{"name", "note", "name"}, Rows: [][]string{{"a,b", "line1\nline2", "=1+1"}}}
	csvData, err := databaseResultCSV(result)
	if err != nil {
		t.Fatal(err)
	}
	rows, err := csv.NewReader(strings.NewReader(string(csvData))).ReadAll()
	wantRows := [][]string{{"name", "note", "name"}, {"a,b", "line1\nline2", "'=1+1"}}
	if err != nil || !reflect.DeepEqual(rows, wantRows) {
		t.Fatalf("csv rows = %#v, %v", rows, err)
	}
	for _, value := range []string{"=SUM(A1)", "+1", "-1", "@SUM(A1)", "\t=1", " \r=1"} {
		if got := databaseCSVCell(value); got != "'"+value {
			t.Fatalf("unsafe CSV cell %q was exported as %q", value, got)
		}
	}
	csvNullData, err := databaseResultCSV(dbclient.Result{Columns: []string{"id", "note"}, Rows: [][]string{{"1", "placeholder"}}, Nulls: [][]bool{{false, true}}})
	if err != nil || string(csvNullData) != "id,note\n1,\\N\n" {
		t.Fatalf("CSV NULL export = %q, %v", csvNullData, err)
	}
	jsonData, err := databaseResultJSON(result)
	if err != nil {
		t.Fatal(err)
	}
	var decoded struct {
		Columns []string   `json:"columns"`
		Rows    [][]string `json:"rows"`
	}
	if err := json.Unmarshal(jsonData, &decoded); err != nil || !reflect.DeepEqual(decoded.Columns, result.Columns) || !reflect.DeepEqual(decoded.Rows, result.Rows) {
		t.Fatalf("json = %s, %v", jsonData, err)
	}

	_, options := newWorld(t)
	path := filepath.Join(t.TempDir(), "result.csv")
	var requested app.SaveFileOptions
	options.SaveFile = func(options app.SaveFileOptions) (string, error) {
		requested = options
		return path, nil
	}
	state := newTestState(t, options)
	w := &databaseWindow{owner: state, profile: databaseProfile{Name: "Production"}, result: result, exportFormat: "csv"}
	w.exportResult("csv")
	data, err := os.ReadFile(path)
	if err != nil || string(data) != string(csvData) || requested.DefaultExtension != "csv" || !strings.HasSuffix(requested.SuggestedName, ".csv") {
		t.Fatalf("export data=%q request=%+v err=%v", data, requested, err)
	}
	if runtime.GOOS != "windows" {
		info, err := os.Stat(path)
		if err != nil || info.Mode().Perm() != 0o600 {
			t.Fatalf("export mode = %v, %v", info, err)
		}
	}

	before := state.status
	state.options.SaveFile = func(app.SaveFileOptions) (string, error) { return "", app.ErrCanceled }
	w.exportResult("json")
	if state.status != before || w.actionError != "" {
		t.Fatal("cancelled export reported a result")
	}
	state.options.SaveFile = func(app.SaveFileOptions) (string, error) { return "", errors.New("picker failed") }
	w.exportResult("json")
	if !strings.Contains(w.actionError, "picker failed") {
		t.Fatalf("export error = %q", w.actionError)
	}
}

func TestDatabaseResultTSVAndMarkdownEscapeCells(t *testing.T) {
	result := dbclient.Result{
		Columns: []string{"id", "note", "tag"},
		Rows:    [][]string{{"1", "", "a\tb"}, {"2", "x\ny", "a|b"}},
		Nulls:   [][]bool{{false, true, false}, {false, false, false}},
	}
	tsvData, err := databaseResultTSVExport(result)
	if err != nil {
		t.Fatal(err)
	}
	// TSV 现在与 CSV 共用 encoding/csv 引号转义：制表符/换行进引号字段，NULL 写 \N。
	wantTSV := "id\tnote\ttag\n1\t\\N\t\"a\tb\"\n2\t\"x\ny\"\ta|b\n"
	if string(tsvData) != wantTSV {
		t.Fatalf("TSV export = %q, want %q", tsvData, wantTSV)
	}
	formulaTSV, err := databaseResultTSVExport(dbclient.Result{
		Columns: []string{"v"},
		Rows:    [][]string{{"=1+1"}, {" =1+1"}, {"@SUM(A1)"}, {"+cmd"}, {"-2+3"}, {"normal"}, {"-1"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	wantFormulaTSV := "v\n'=1+1\n' =1+1\n'@SUM(A1)\n'+cmd\n'-2+3\nnormal\n'-1\n"
	if string(formulaTSV) != wantFormulaTSV {
		t.Fatalf("formula TSV export = %q, want %q", formulaTSV, wantFormulaTSV)
	}
	markdownData, err := databaseResultMarkdownExport(result)
	if err != nil {
		t.Fatal(err)
	}
	wantMarkdown := "| id | note | tag |\n| --- | --- | --- |\n| 1 |  | a\tb |\n| 2 | x<br>y | a\\|b |\n"
	if string(markdownData) != wantMarkdown {
		t.Fatalf("Markdown export = %q, want %q", markdownData, wantMarkdown)
	}
	_, options := newWorld(t)
	state := newTestState(t, options)
	for _, format := range []string{"tsv", "markdown"} {
		var requested app.SaveFileOptions
		state.options.SaveFile = func(options app.SaveFileOptions) (string, error) {
			requested = options
			return filepath.Join(t.TempDir(), "result."+format), nil
		}
		w := &databaseWindow{owner: state, result: result}
		w.exportResult(format)
		if w.actionError != "" || requested.DefaultExtension != format || !strings.HasSuffix(requested.SuggestedName, "."+format) {
			t.Fatalf("%s export request=%+v error=%q", format, requested, w.actionError)
		}
	}
}

func TestDatabaseExportScopeStatement(t *testing.T) {
	window := &databaseWindow{
		profile: databaseProfile{Kind: dbclient.MySQL}, browseDatabase: "app", browseTable: "users",
		resultColumns: []string{"id", "name"}, filterApplied: "Ada",
		appliedSorts: []databaseSortSpec{{column: "id", descending: true}},
	}
	window.exportScope = "filtered"
	statement, err := window.exportScopeStatement()
	if err != nil {
		t.Fatal(err)
	}
	want := "SELECT * FROM `app`.`users` WHERE CONCAT_WS(' ', `id`, `name`) LIKE CONCAT('%', CONVERT(0x416461 USING utf8mb4), '%') ORDER BY `id` DESC LIMIT 10001"
	if statement != want {
		t.Fatalf("filtered export statement = %q, want %q", statement, want)
	}
	window.exportScope = "table"
	statement, err = window.exportScopeStatement()
	if err != nil {
		t.Fatal(err)
	}
	if statement != "SELECT * FROM `app`.`users` LIMIT 10001" {
		t.Fatalf("table export statement = %q", statement)
	}
}

func TestDatabaseExportRequiresExportableRows(t *testing.T) {
	window := &databaseWindow{profile: databaseProfile{Kind: dbclient.MySQL}, result: dbclient.Result{Rows: [][]string{{"1"}}}}
	window.exportScope = "current"
	if !window.exportScopeAvailable() {
		t.Fatal("current result with rows was not exportable")
	}
	window.result = dbclient.Result{}
	if window.exportScopeAvailable() {
		t.Fatal("empty result was offered for export")
	}
	window.result = dbclient.Result{Rows: [][]string{{"1"}}}
	window.exportScope = "filtered"
	if !window.exportScopeAvailable() {
		t.Fatal("scoped export without a browsed table did not fall back to the current result")
	}
	window.result = dbclient.Result{}
	if window.exportScopeAvailable() {
		t.Fatal("empty result without a browsed table was offered for export")
	}
	window.browseTable, window.client = "users", &fakeDatabaseClient{kind: dbclient.MySQL}
	if !window.exportScopeAvailable() {
		t.Fatal("scoped export was hidden for a browsed table")
	}
}

// TestDatabaseExportFormatsMatchAcrossEntries checks the toolbar picker and the
// export menu read one format list: JSONL is always offered, SQL only for
// MySQL, and every listed format is a case the exporter implements.
func TestDatabaseExportFormatsMatchAcrossEntries(t *testing.T) {
	mysql := &databaseWindow{profile: databaseProfile{Kind: dbclient.MySQL}, browseTable: "users"}
	if got := strings.Join(mysql.databaseExportFormats(), ","); got != "csv,json,jsonl,tsv,markdown,sql" {
		t.Fatalf("MySQL export formats = %q", got)
	}
	redis := &databaseWindow{profile: databaseProfile{Kind: dbclient.Redis}}
	if got := strings.Join(redis.databaseExportFormats(), ","); got != "csv,json,jsonl,tsv,markdown" {
		t.Fatalf("Redis export formats = %q", got)
	}
	result := dbclient.Result{Columns: []string{"id"}, Rows: [][]string{{"1"}}}
	implemented := map[string]bool{"csv": true, "json": true, "jsonl": true, "tsv": true, "markdown": true, "sql": true}
	for _, format := range mysql.databaseExportFormats() {
		if !implemented[format] {
			t.Fatalf("format %q is listed but not implemented by exportResultData", format)
		}
	}
	if _, err := databaseResultSQL(databaseQualifiedMySQLTable("app", "users"), result); err != nil {
		t.Fatalf("SQL export was rejected for a browsed table: %v", err)
	}
}

func TestDatabaseResultNullFormatsPreserveValuesAndRoundTrip(t *testing.T) {
	result := dbclient.Result{
		Columns: []string{"id", "note", "tag", "note"},
		Rows:    [][]string{{"1", "", "<tag>", ""}, {"2", "kept", "", "NULL"}},
		Nulls:   [][]bool{{false, true, false, false}, {false, false, true, false}},
	}
	jsonData, err := databaseResultJSON(result)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(jsonData), `"nulls"`) {
		t.Fatalf("JSON did not preserve NULL metadata or literal HTML: %s", jsonData)
	}
	imported, err := parseDatabaseJSONImport(jsonData)
	if err != nil {
		t.Fatal(err)
	}
	wantRows := [][]any{{"1", nil, "<tag>", ""}, {"2", "kept", nil, "NULL"}}
	if !reflect.DeepEqual(imported.columns, result.Columns) || !reflect.DeepEqual(imported.rows, wantRows) {
		t.Fatalf("JSON round trip = %#v, %#v", imported.columns, imported.rows)
	}
	jsonlData, err := databaseResultJSONL(result)
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSuffix(string(jsonlData), "\n"), "\n")
	if len(lines) != len(result.Rows) {
		t.Fatalf("JSONL line count = %d", len(lines))
	}
	for row, line := range lines {
		var record struct {
			Columns []string `json:"columns"`
			Row     []any    `json:"row"`
		}
		if err := json.Unmarshal([]byte(line), &record); err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(record.Columns, result.Columns) || !reflect.DeepEqual(record.Row, wantRows[row]) {
			t.Fatalf("JSONL row %d = %#v, %#v", row, record.Columns, record.Row)
		}
	}
}

func TestDatabaseJSONImportRejectsInvalidNullMatrix(t *testing.T) {
	for _, data := range []string{
		`{"columns":["id"],"rows":[["1"]],"nulls":[]}`,
		`{"columns":["id"],"rows":[["1"]],"nulls":[[true,false]]}`,
		`{"columns":["id"],"rows":[["1"],["2"]],"nulls":[[false]]}`,
	} {
		if _, err := parseDatabaseJSONImport([]byte(data)); err == nil {
			t.Fatalf("import accepted invalid NULL matrix: %s", data)
		}
	}
}

func TestDatabaseResultSQLExportUsesSafeNativeLiterals(t *testing.T) {
	result := dbclient.Result{
		Columns: []string{"na`me", "payload", "active", "score", "missing"},
		Rows:    [][]string{{"O'Reilly", "00ff", "1", "1.25", ""}, {"", "", "0", "2", "plain"}},
		Nulls:   [][]bool{{false, false, false, false, true}, {false, false, false, false, false}},
		MatchRows: [][]any{
			{"O'Reilly", []byte{0, 255}, true, 1.25, nil},
			{"", []byte{}, false, float64(2), "plain"},
		},
	}
	data, err := databaseResultSQL("`app`.`users`", result)
	if err != nil {
		t.Fatal(err)
	}
	want := "-- Review table, columns and values before executing.\n" +
		"INSERT INTO `app`.`users` (`na``me`, `payload`, `active`, `score`, `missing`) VALUES (CONVERT(0x4f275265696c6c79 USING utf8mb4), X'00ff', 1, 1.25, NULL);\n" +
		"INSERT INTO `app`.`users` (`na``me`, `payload`, `active`, `score`, `missing`) VALUES ('', X'', 0, 2, CONVERT(0x706c61696e USING utf8mb4));\n"
	if string(data) != want {
		t.Fatalf("SQL export =\n%s\nwant:\n%s", data, want)
	}
	for _, invalid := range []dbclient.Result{
		{Columns: []string{"id"}, Rows: [][]string{{"1"}}, ValueTruncated: true},
		{Columns: []string{"id", "id"}, Rows: [][]string{{"1", "2"}}},
		{Columns: []string{""}, Rows: [][]string{{"1"}}},
		{Columns: []string{"id"}, Rows: [][]string{{"1", "2"}}},
		{Columns: []string{"id"}, Rows: [][]string{{"1"}}, MatchRows: [][]any{{nil}}},
		{Columns: []string{"score"}, Rows: [][]string{{"NaN"}}, MatchRows: [][]any{{math.Inf(1)}}},
		{Columns: []string{"value"}, Rows: [][]string{{"x"}}, MatchRows: [][]any{{make(chan int)}}},
		{Columns: []string{"id"}, Rows: make([][]string, databaseSQLExportMaxRows+1)},
		{Columns: []string{"value"}, Rows: [][]string{{strings.Repeat("x", databaseSQLExportMaxBytes/2+1)}}},
	} {
		if _, err := databaseResultSQL("`app`.`users`", invalid); err == nil {
			t.Fatalf("SQL export accepted unsafe result: %#v", invalid)
		}
	}
}

func TestDatabaseExportRejectsTruncationAndUnavailableSQLBeforePicker(t *testing.T) {
	_, options := newWorld(t)
	pickerCalls := 0
	options.SaveFile = func(app.SaveFileOptions) (string, error) {
		pickerCalls++
		return filepath.Join(t.TempDir(), "result.jsonl"), nil
	}
	state := newTestState(t, options)
	result := dbclient.Result{Columns: []string{"id"}, Rows: [][]string{{"1"}}}
	w := &databaseWindow{owner: state, profile: databaseProfile{Name: "Local", Kind: dbclient.MySQL}, result: result}
	w.result.ValueTruncated = true
	w.exportResult("jsonl")
	if pickerCalls != 0 || w.actionError != state.messages.Database.ExportTruncated {
		t.Fatalf("truncated export picker=%d error=%q", pickerCalls, w.actionError)
	}
	w.result = result
	w.profile.Kind = dbclient.Redis
	w.exportResult("sql")
	if pickerCalls != 0 || w.actionError != state.messages.Database.ExportSQLUnavailable {
		t.Fatalf("Redis SQL export picker=%d error=%q", pickerCalls, w.actionError)
	}
	w.profile.Kind = dbclient.MySQL
	w.exportResult("sql")
	if pickerCalls != 0 || w.actionError != state.messages.Database.ExportSQLUnavailable {
		t.Fatalf("context-free SQL export picker=%d error=%q", pickerCalls, w.actionError)
	}
	w.result.Nulls = [][]bool{{true, false}}
	w.exportResult("jsonl")
	if pickerCalls != 0 || w.actionError == "" {
		t.Fatalf("invalid NULL matrix picker=%d error=%q", pickerCalls, w.actionError)
	}
	w.result.Nulls = [][]bool{{true}}
	w.exportResult("jsonl")
	if pickerCalls != 1 || w.actionError != "" || !strings.Contains(state.status, ".jsonl") {
		t.Fatalf("JSONL export picker=%d status=%q error=%q", pickerCalls, state.status, w.actionError)
	}
}

func newScopedExportTestWindow(t *testing.T, state *State, client databaseClient) (*databaseWindow, context.CancelFunc) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	w := &databaseWindow{
		owner: state, profile: databaseProfile{ID: "database_scoped_export_test", Name: "Local", Kind: dbclient.MySQL},
		client: client, ctx: ctx, cancel: cancel,
		browserTab: databaseBrowserData, exportScope: "filtered", exportFormat: "sql",
		browseDatabase: "app", browseTable: "users",
		result:        dbclient.Result{Columns: []string{"id", "name"}, Rows: [][]string{{"1", "Ada"}}},
		resultColumns: []string{"id", "name"},
	}
	w.dataPage = newDatabasePageResult()
	w.dataPage.browseDatabase, w.dataPage.browseTable = "app", "users"
	w.dataPage.result = cloneDatabaseResult(w.result)
	w.dataPage.resultColumns = slices.Clone(w.resultColumns)
	w.loadPageResult(&w.dataPage)
	return w, cancel
}

func TestDatabaseScopedExportUsesOriginatingSnapshotAfterPageAndTableSwitch(t *testing.T) {
	_, options := newWorld(t)
	state := newTestState(t, options)
	posted := make(chan func(), 4)
	state.options.Post = func(run func()) { posted <- run }
	savePath := filepath.Join(t.TempDir(), "users.sql")
	state.options.SaveFile = func(app.SaveFileOptions) (string, error) { return savePath, nil }
	started := make(chan string, 1)
	release := make(chan struct{})
	client := &scriptedDatabaseClient{kind: dbclient.MySQL}
	client.query = func(ctx context.Context, statement string, limit int) (dbclient.Result, error) {
		started <- statement
		select {
		case <-release:
			return dbclient.Result{Columns: []string{"id", "name"}, Rows: [][]string{{"1", "Ada"}}}, nil
		case <-ctx.Done():
			return dbclient.Result{}, ctx.Err()
		}
	}
	w, cancel := newScopedExportTestWindow(t, state, client)
	defer cancel()
	w.filterApplied = "Ada"
	w.exportResult("sql")
	statement := <-started
	if !strings.Contains(statement, "`app`.`users`") || !strings.Contains(statement, "LIKE") {
		t.Fatalf("scoped export statement = %q", statement)
	}
	if !w.dataExport.running || !w.activeExportLoading() {
		t.Fatal("scoped export did not mark the data page task running")
	}

	w.dataPage = newDatabasePageResult()
	w.dataPage.browseDatabase, w.dataPage.browseTable = "app", "orders"
	w.dataPage.result = dbclient.Result{Columns: []string{"id"}, Rows: [][]string{{"9"}}}
	w.dataPage.resultColumns = []string{"id"}
	w.loadPageResult(&w.dataPage)
	w.sqlPage = newDatabasePageResult()
	w.sqlPage.result = dbclient.Result{Columns: []string{"q"}, Rows: [][]string{{"keep"}}}
	w.sqlPage.resultColumns = []string{"q"}
	w.sqlPage.actionError = "query error kept"
	w.setBrowserTab(databaseBrowserSQL)
	if w.actionError != "query error kept" {
		t.Fatalf("query page error changed before export completion: %q", w.actionError)
	}

	close(release)
	select {
	case run := <-posted:
		run()
	case <-time.After(2 * time.Second):
		t.Fatal("scoped export completion was not posted")
	}
	data, err := os.ReadFile(savePath)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), "INSERT INTO `app`.`users`") || strings.Contains(string(data), "orders") {
		t.Fatalf("SQL export used the wrong table snapshot:\n%s", data)
	}
	if w.browserTab != databaseBrowserSQL || w.sqlPage.actionError != "query error kept" || w.actionError != "query error kept" {
		t.Fatalf("query page error was overwritten: tab=%v page=%q shared=%q", w.browserTab, w.sqlPage.actionError, w.actionError)
	}
	if len(w.result.Rows) != 1 || len(w.result.Rows[0]) != 1 || w.result.Rows[0][0] != "keep" {
		t.Fatalf("visible query result was overwritten: %#v", w.result.Rows)
	}
	if w.dataExport.running || w.activeExportLoading() {
		t.Fatal("scoped export task remained running after completion")
	}
}

func TestDatabaseScopedExportDoesNotLockOrOverwriteQueryPage(t *testing.T) {
	_, options := newWorld(t)
	state := newTestState(t, options)
	posted := make(chan func(), 4)
	state.options.Post = func(run func()) { posted <- run }
	dir := t.TempDir()
	saveCalls := 0
	state.options.SaveFile = func(options app.SaveFileOptions) (string, error) {
		saveCalls++
		return filepath.Join(dir, "export."+options.DefaultExtension), nil
	}
	started := make(chan string, 1)
	release := make(chan struct{})
	client := &scriptedDatabaseClient{kind: dbclient.MySQL}
	client.query = func(ctx context.Context, statement string, limit int) (dbclient.Result, error) {
		started <- statement
		select {
		case <-release:
			return dbclient.Result{Columns: []string{"id", "name"}, Rows: [][]string{{"1", "Ada"}}}, nil
		case <-ctx.Done():
			return dbclient.Result{}, ctx.Err()
		}
	}
	w, cancel := newScopedExportTestWindow(t, state, client)
	defer cancel()
	w.exportResult("json")
	<-started
	if !w.dataExport.running {
		t.Fatal("data export task did not start")
	}

	w.sqlPage = newDatabasePageResult()
	w.sqlPage.result = dbclient.Result{Columns: []string{"q"}, Rows: [][]string{{"query-row"}}}
	w.sqlPage.resultColumns = []string{"q"}
	w.setBrowserTab(databaseBrowserSQL)
	if w.activeExportLoading() {
		t.Fatal("data page export locked the query page export entry")
	}
	w.exportResult("jsonl")
	if saveCalls != 1 || w.sqlPage.actionError != "" || !strings.Contains(state.status, "export.jsonl") {
		t.Fatalf("query page export while data export ran: saves=%d error=%q status=%q", saveCalls, w.sqlPage.actionError, state.status)
	}
	data, err := os.ReadFile(filepath.Join(dir, "export.jsonl"))
	if err != nil || !strings.Contains(string(data), "query-row") {
		t.Fatalf("query page export file = %q, err=%v", data, err)
	}
	if !w.dataExport.running {
		t.Fatal("query page export cleared the data page task")
	}

	w.result.ValueTruncated = true
	w.sqlPage.result.ValueTruncated = true
	w.exportResult("jsonl")
	if saveCalls != 1 || w.sqlPage.actionError != state.messages.Database.ExportTruncated || w.actionError != state.messages.Database.ExportTruncated {
		t.Fatalf("query page export failure: saves=%d page=%q shared=%q", saveCalls, w.sqlPage.actionError, w.actionError)
	}
	if w.dataPage.actionError != "" {
		t.Fatalf("query page export failure touched data page error: %q", w.dataPage.actionError)
	}

	close(release)
	select {
	case run := <-posted:
		run()
	case <-time.After(2 * time.Second):
		t.Fatal("data export completion was not posted")
	}
	if saveCalls != 2 || w.dataExport.running || w.activeExportLoading() {
		t.Fatalf("data export completion: saves=%d running=%v active=%v", saveCalls, w.dataExport.running, w.activeExportLoading())
	}
	if w.sqlPage.actionError != state.messages.Database.ExportTruncated || w.actionError != state.messages.Database.ExportTruncated {
		t.Fatalf("data export completion overwrote query page error: page=%q shared=%q", w.sqlPage.actionError, w.actionError)
	}
}

func TestDatabaseScopedExportStaleGenerationClearsLoadingAndSkipsSave(t *testing.T) {
	_, options := newWorld(t)
	state := newTestState(t, options)
	posted := make(chan func(), 4)
	state.options.Post = func(run func()) { posted <- run }
	saveCalls := 0
	state.options.SaveFile = func(app.SaveFileOptions) (string, error) {
		saveCalls++
		return filepath.Join(t.TempDir(), "result.sql"), nil
	}
	started := make(chan string, 1)
	release := make(chan struct{})
	client := &scriptedDatabaseClient{kind: dbclient.MySQL}
	client.query = func(ctx context.Context, statement string, limit int) (dbclient.Result, error) {
		started <- statement
		<-release
		return dbclient.Result{Columns: []string{"id"}, Rows: [][]string{{"1"}}}, nil
	}
	w, cancel := newScopedExportTestWindow(t, state, client)
	defer cancel()
	w.exportResult("sql")
	<-started
	w.generation++
	close(release)
	select {
	case run := <-posted:
		run()
	case <-time.After(2 * time.Second):
		t.Fatal("stale export completion was not posted")
	}
	if w.dataExport.running || w.activeExportLoading() {
		t.Fatal("export loading stayed stuck after generation changed")
	}
	if saveCalls != 0 || w.dataPage.actionError != "" || w.actionError != "" {
		t.Fatalf("stale export updated state: saves=%d page=%q shared=%q", saveCalls, w.dataPage.actionError, w.actionError)
	}

	w.exportResult("sql")
	<-started
	select {
	case run := <-posted:
		run()
	case <-time.After(2 * time.Second):
		t.Fatal("new export completion was not posted")
	}
	if saveCalls != 1 || w.dataExport.running {
		t.Fatalf("new export after generation change: saves=%d running=%v", saveCalls, w.dataExport.running)
	}
}

func TestDatabaseScopedExportCancelInterruptsAndIgnoresStaleCompletion(t *testing.T) {
	_, options := newWorld(t)
	state := newTestState(t, options)
	posted := make(chan func(), 4)
	state.options.Post = func(run func()) { posted <- run }
	saveCalls := 0
	state.options.SaveFile = func(app.SaveFileOptions) (string, error) {
		saveCalls++
		return filepath.Join(t.TempDir(), "result.sql"), nil
	}
	startedFirst := make(chan string, 1)
	firstDone := make(chan struct{}, 1)
	first := &scriptedDatabaseClient{kind: dbclient.MySQL}
	first.query = func(ctx context.Context, statement string, limit int) (dbclient.Result, error) {
		startedFirst <- statement
		<-ctx.Done()
		firstDone <- struct{}{}
		return dbclient.Result{}, ctx.Err()
	}
	w, cancel := newScopedExportTestWindow(t, state, first)
	defer cancel()
	w.exportResult("sql")
	<-startedFirst
	w.cancelCommand()
	if w.dataExport.running || w.activeExportLoading() {
		t.Fatal("cancel did not clear export loading")
	}
	if w.dataPage.actionError != state.messages.Database.ExportInterrupted || w.actionError != state.messages.Database.ExportInterrupted {
		t.Fatalf("cancel interruption notice: page=%q shared=%q", w.dataPage.actionError, w.actionError)
	}
	select {
	case <-firstDone:
	case <-time.After(2 * time.Second):
		t.Fatal("canceled export query did not stop")
	}
	var staleRun func()
	select {
	case staleRun = <-posted:
	case <-time.After(2 * time.Second):
		t.Fatal("canceled export completion was not posted")
	}

	startedSecond := make(chan string, 1)
	releaseSecond := make(chan struct{})
	second := &scriptedDatabaseClient{kind: dbclient.MySQL}
	second.query = func(ctx context.Context, statement string, limit int) (dbclient.Result, error) {
		startedSecond <- statement
		select {
		case <-releaseSecond:
			return dbclient.Result{Columns: []string{"id"}, Rows: [][]string{{"2"}}}, nil
		case <-ctx.Done():
			return dbclient.Result{}, ctx.Err()
		}
	}
	w.client = second
	w.exportResult("sql")
	<-startedSecond
	if !w.dataExport.running {
		t.Fatal("new export did not start after cancel")
	}
	staleRun()
	if !w.dataExport.running || saveCalls != 0 {
		t.Fatalf("stale completion affected new export: running=%v saves=%d", w.dataExport.running, saveCalls)
	}
	close(releaseSecond)
	select {
	case run := <-posted:
		run()
	case <-time.After(2 * time.Second):
		t.Fatal("new export completion was not posted")
	}
	if w.dataExport.running || saveCalls != 1 || w.dataPage.actionError != "" || w.actionError != "" {
		t.Fatalf("new export completion: running=%v saves=%d page=%q shared=%q", w.dataExport.running, saveCalls, w.dataPage.actionError, w.actionError)
	}
}

func TestDatabaseScopedExportCloseCancelsWithoutNotice(t *testing.T) {
	_, options := newWorld(t)
	state := newTestState(t, options)
	state.status = "keep status"
	posted := make(chan func(), 4)
	state.options.Post = func(run func()) { posted <- run }
	saveCalls := 0
	state.options.SaveFile = func(app.SaveFileOptions) (string, error) {
		saveCalls++
		return filepath.Join(t.TempDir(), "result.sql"), nil
	}
	started := make(chan string, 1)
	done := make(chan struct{}, 1)
	client := &scriptedDatabaseClient{kind: dbclient.MySQL}
	client.query = func(ctx context.Context, statement string, limit int) (dbclient.Result, error) {
		started <- statement
		<-ctx.Done()
		done <- struct{}{}
		return dbclient.Result{}, ctx.Err()
	}
	w, cancel := newScopedExportTestWindow(t, state, client)
	defer cancel()
	w.exportResult("sql")
	<-started
	w.closed = true
	w.cancelCommand()
	if w.dataExport.running || w.activeExportLoading() {
		t.Fatal("close did not clear export loading")
	}
	if w.dataPage.actionError != "" || w.actionError != "" || state.status != "keep status" {
		t.Fatalf("close wrote export notice: page=%q shared=%q status=%q", w.dataPage.actionError, w.actionError, state.status)
	}
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("closed export query did not stop")
	}
	select {
	case run := <-posted:
		run()
	case <-time.After(2 * time.Second):
		t.Fatal("closed export completion was not posted")
	}
	if saveCalls != 0 || w.dataExport.running {
		t.Fatalf("closed export completion saved or revived task: saves=%d running=%v", saveCalls, w.dataExport.running)
	}
}

func TestDatabaseNativeWindowExportsSelectedFormatsAtWorkingSize(t *testing.T) {
	withRemoteWindowApplication(t, func(application *app.Application, host *remoteWindowHost) {
		state := newTestState(t, testOptions(t))
		state.options.Post = func(fn func()) { application.Delivery().Post(fn) }
		client := &fakeDatabaseClient{kind: dbclient.MySQL, result: dbclient.Result{
			Columns: []string{"id", "name"}, Rows: [][]string{{"1", "Alice"}}, Nulls: [][]bool{{false, false}},
		}}
		w := &databaseWindow{
			owner: state, profile: databaseProfile{ID: "database_export_layout", Name: "Local", Kind: dbclient.MySQL},
			client: client, ctx: context.Background(), cancel: func() {}, browserTab: databaseBrowserSQL,
			browseDatabase: "app", browseTable: "users", result: client.result, resultColumns: slices.Clone(client.result.Columns),
		}
		w.queryField.Bind(&w.query)
		w.rows.rows = &w.result.Rows
		w.rebuildResultColumns()
		window, err := application.OpenContentWindow(w.config(), nil)
		if err != nil {
			t.Fatal(err)
		}
		w.window = window
		state.database.windows = append(state.database.windows, w)
		defer w.close()
		driver := nativeWindowDriver(t, host.windows[0].config)
		if err := driver.Resize(900, 620); err != nil {
			t.Fatal(err)
		}
		for _, format := range []string{"jsonl", "sql", "csv"} {
			path := filepath.Join(t.TempDir(), "result."+format)
			var requested app.SaveFileOptions
			state.options.SaveFile = func(options app.SaveFileOptions) (string, error) {
				requested = options
				return path, nil
			}
			w.exportFormat = format
			if err := driver.Paint(); err != nil {
				t.Fatal(err)
			}
			for _, problem := range databaseLayoutProblems(driver.Snapshot()) {
				t.Errorf("%s export layout: %s %q %s at %+v", format, problem.Kind, problem.Text, problem.Detail, problem.Bounds)
			}
			driverClick(t, driver, hitOf(t, driver, hitDatabaseWindowExport))
			data, err := os.ReadFile(path)
			if err != nil || requested.DefaultExtension != format {
				t.Fatalf("%s export request=%+v err=%v", format, requested, err)
			}
			switch format {
			case "jsonl":
				if !strings.Contains(string(data), `"columns":["id","name"]`) {
					t.Fatalf("JSONL export = %s", data)
				}
			case "sql":
				if !strings.Contains(string(data), "INSERT INTO `app`.`users`") {
					t.Fatalf("SQL export = %s", data)
				}
			case "csv":
				if !strings.Contains(state.status, state.messages.Database.ExportCSVNullHint) {
					t.Fatalf("CSV NULL warning missing: %q", state.status)
				}
			}
		}
		if len(client.queries) != 0 || len(client.execs) != 0 || len(state.database.history) != 0 {
			t.Fatalf("export executed database work: queries=%v execs=%v history=%d", client.queries, client.execs, len(state.database.history))
		}
	})
}

func TestDatabaseIdentifierAndRedisArgumentQuoting(t *testing.T) {
	if got := quoteMySQLIdentifier("odd`name"); got != "`odd``name`" {
		t.Fatalf("MySQL identifier = %q", got)
	}
	value := "a\"b\\c\n\xff"
	if got := quoteRedisArgument(value); got != `"a\"b\\c\n\xff"` {
		t.Fatalf("Redis argument = %q", got)
	}
}

func TestDatabaseHostReferencesBlockDeletionAndInvalidEditingCannotGoDirect(t *testing.T) {
	world, options := newWorld(t)
	state := newTestState(t, options)
	host := state.hosts[0]
	state.database.profiles = []databaseProfile{{ID: "database_host_ref", Name: "Through SSH", Kind: dbclient.MySQL, Address: "127.0.0.1:3306", HostID: host.CatalogID}}
	if message := state.hostReferenceError([]uint32{host.ID}); !strings.Contains(message, "database profiles") {
		t.Fatalf("database host reference did not block deletion: %q", message)
	}
	state.database.profiles[0].HostID = "missing-host"
	state.openDatabaseProfileDialog(state.database.profiles[0].ID)
	if state.database.form.hostChoice != "missing-host" || !slices.Contains(state.databaseHostChoices(), "missing-host") {
		t.Fatal("editing silently replaced the missing SSH host with a direct connection")
	}
	state.submitDatabaseProfile()
	if state.database.form.dialogError == "" || state.database.profiles[0].HostID != "missing-host" {
		t.Fatalf("invalid host was saved: error=%q profile=%+v", state.database.form.dialogError, state.database.profiles[0])
	}

	state.closeModal()
	w := &databaseWindow{owner: state, client: &fakeDatabaseClient{kind: dbclient.MySQL}}
	connection := connect(t, state, world)
	w.startDatabaseClient(w.generation, connection, context.Background())
	if w.clientStarting || w.client == nil {
		t.Fatal("an established database client started a second connection")
	}
}

type databaseQueryFunc func(context.Context, string, int) (dbclient.Result, error)

type scriptedDatabaseClient struct {
	kind    dbclient.Kind
	queries []string
	query   databaseQueryFunc
}

func (client *scriptedDatabaseClient) Query(ctx context.Context, statement string, limit int) (dbclient.Result, error) {
	client.queries = append(client.queries, statement)
	return client.query(ctx, statement, limit)
}
func (client *scriptedDatabaseClient) Exec(context.Context, string) (dbclient.Result, error) {
	return dbclient.Result{}, errors.New("unexpected write")
}
func (client *scriptedDatabaseClient) ExecParams(context.Context, string, ...any) (dbclient.Result, error) {
	return dbclient.Result{}, errors.New("unexpected parameterized write")
}
func (client *scriptedDatabaseClient) ExecTransaction(context.Context, []dbclient.Statement, func(int, dbclient.Result) error) ([]dbclient.Result, error) {
	return nil, errors.New("unexpected transaction")
}
func (client *scriptedDatabaseClient) Close() error        { return nil }
func (client *scriptedDatabaseClient) Kind() dbclient.Kind { return client.kind }

func TestRedisKeyInspectionUsesBoundedReadOnlyCommands(t *testing.T) {
	key := "a\"b\\c\n\xff"
	argument := quoteRedisArgument(key)
	for _, test := range []struct {
		kind    string
		command string
		value   dbclient.Result
		want    string
	}{
		{kind: "string", command: "GET ", value: dbclient.Result{Rows: [][]string{{"hello"}}}, want: "hello"},
		{kind: "hash", command: "HSCAN ", value: dbclient.Result{Rows: [][]string{{"0"}, {`["field","value"]`}}}, want: "field\nvalue"},
		{kind: "list", command: "LRANGE ", value: dbclient.Result{Rows: [][]string{{"one"}, {"two"}}}, want: "one\ntwo"},
		{kind: "set", command: "SSCAN ", value: dbclient.Result{Rows: [][]string{{"0"}, {`["member"]`}}}, want: "member"},
		{kind: "zset", command: "ZRANGE ", value: dbclient.Result{Rows: [][]string{{"member", "1.5"}}}, want: "member\t1.5"},
		{kind: "stream", command: "XRANGE ", value: dbclient.Result{Rows: [][]string{{"1-0", "field", "value"}}}, want: "1-0\tfield\tvalue"},
		{kind: "none", want: ""},
	} {
		t.Run(test.kind, func(t *testing.T) {
			client := &scriptedDatabaseClient{kind: dbclient.Redis}
			client.query = func(_ context.Context, statement string, limit int) (dbclient.Result, error) {
				if limit != 1000 {
					t.Fatalf("inspection limit = %d", limit)
				}
				switch {
				case strings.HasPrefix(statement, "TYPE "):
					return dbclient.Result{Rows: [][]string{{test.kind}}}, nil
				case strings.HasPrefix(statement, "TTL "):
					return dbclient.Result{Rows: [][]string{{"-1"}}}, nil
				default:
					return test.value, nil
				}
			}
			result, err := runRedisKeyInspection(context.Background(), client, key, 1000)
			if err != nil || len(result.Rows) != 1 || result.Rows[0][3] != test.want || result.Rows[0][2] != "-1" {
				t.Fatalf("inspection = %#v, %v", result, err)
			}
			if len(client.queries) < 2 || client.queries[0] != "TYPE "+argument || client.queries[1] != "TTL "+argument {
				t.Fatalf("inspection commands = %#v", client.queries)
			}
			if test.command != "" && (len(client.queries) != 3 || !strings.HasPrefix(client.queries[2], test.command+argument)) {
				t.Fatalf("inspection value command = %#v, want %q", client.queries, test.command+argument)
			}
			for _, command := range client.queries {
				if dbclient.StatementNeedsConfirmation(dbclient.Redis, command) {
					t.Fatalf("inspection issued a destructive command %q", command)
				}
			}
		})
	}
}

func TestRedisScanInspectionMarksContinuationAndSkipsCursor(t *testing.T) {
	result := dbclient.Result{Rows: [][]string{{"7"}, {`["field"]`}, {`["value"]`}}}
	if value := redisScanInspectionValue(result); value != "field\nvalue" || !redisInspectionHasMore(result) {
		t.Fatalf("scan inspection value=%q hasMore=%v", value, redisInspectionHasMore(result))
	}
	result.Rows[0][0] = "0"
	if redisInspectionHasMore(result) {
		t.Fatal("completed Redis scan was marked truncated")
	}
}

func TestDatabaseNativeWindowPaintsLibraryControlsAtMinimumSize(t *testing.T) {
	withRemoteWindowApplication(t, func(application *app.Application, host *remoteWindowHost) {
		state := newTestState(t, testOptions(t))
		state.options.Post = func(fn func()) { application.Delivery().Post(fn) }
		profile := databaseProfile{ID: "database_layout", Name: "Local", Kind: dbclient.MySQL, Address: "127.0.0.1:3306"}
		state.recordDatabaseHistory(profile.ID, profile.Kind, "SELECT * FROM a_very_long_table_name WHERE status = 'pending' ORDER BY created_at DESC", true, time.Now())
		state.recordDatabaseHistory(profile.ID, profile.Kind, "SELECT another_very_long_column_name FROM a_very_long_table_name WHERE created_at > '2026-01-01'", true, time.Now().Add(-time.Minute))
		state.saveDatabaseFavorite(profile.ID, profile.Kind, "A very long saved query name that must stay inside its control", "SHOW TABLES")
		ctx, cancel := context.WithCancel(context.Background())
		client := &fakeDatabaseClient{kind: dbclient.MySQL, result: dbclient.Result{Columns: []string{"Tables"}, Rows: [][]string{{"users"}}}}
		w := &databaseWindow{owner: state, profile: profile, client: client, ctx: ctx, cancel: cancel, schemaMode: true, schemaKind: "mysql-tables", browserTab: databaseBrowserSQL, pagination: pagination.State{Page: 1, PageSize: 50}}
		w.queryField.Bind(&w.query)
		w.favoriteField.Bind(&w.favoriteName)
		w.rows.rows = &w.result.Rows
		w.result, w.resultColumns = client.result, slices.Clone(client.result.Columns)
		w.rebuildResultColumns()
		w.table.Select(0)
		w.syncDatabaseLibraryChoices()
		window, err := application.OpenContentWindow(w.config(), nil)
		if err != nil {
			t.Fatal(err)
		}
		w.window = window
		state.database.windows = append(state.database.windows, w)
		defer w.close()
		config := host.windows[0].config
		driver := nativeWindowDriver(t, config)
		if err := driver.Resize(databaseWindowMinWidth, databaseWindowMinHeight); err != nil {
			t.Fatal(err)
		}
		if err := driver.Paint(); err != nil {
			t.Fatal(err)
		}
		for _, problem := range databaseLayoutProblems(driver.Snapshot()) {
			t.Errorf("database window layout: %s %q %s at %+v", problem.Kind, problem.Text, problem.Detail, problem.Bounds)
		}
		w.confirmQuery = true
		w.pendingQuery = "EVAL " + strconv.Quote(strings.Repeat("redis.call('SET', KEYS[1], ARGV[1]); ", 40)) + " 1 " + strconv.Quote(strings.Repeat("key", 40))
		if err := driver.Paint(); err != nil {
			t.Fatal(err)
		}
		for _, problem := range databaseLayoutProblems(driver.Snapshot()) {
			t.Errorf("long confirmation layout: %s %q %s at %+v", problem.Kind, problem.Text, problem.Detail, problem.Bounds)
		}
		w.act(hitDatabaseWindowCancel)
		if err := driver.Paint(); err != nil {
			t.Fatal(err)
		}
		// 动作条在主区表格上方靠左，最小窗口下也应完整可见。
		for _, id := range []gfx.ID{hitDatabaseWindowRun, hitDatabaseWindowExport, hitDatabaseWindowExportMenu, hitDatabaseWindowQuerySave, hitDatabaseWindowQueryLibrary, hitDatabaseWindowBrowserSearch, hitDatabaseWindowBrowserRefresh, hitDatabaseWindowEdit, hitDatabaseWindowDelete, hitDatabaseWindowImport, hitDatabaseWindowAddRow, hitDatabaseWindowCopyMenu, hitDatabaseWindowRows.At(0)} {
			found := false
			for _, hit := range driver.Snapshot().Hits {
				if hit.ID != id {
					continue
				}
				found = true
				if hit.Bounds.X < 0 || hit.Bounds.Y < 0 || hit.Bounds.Right() > databaseWindowMinWidth || hit.Bounds.Bottom() > databaseWindowMinHeight || hit.Bounds.Width <= 0 || hit.Bounds.Height <= 0 {
					t.Fatalf("control %v is outside the minimum window: %+v", id, hit.Bounds)
				}
			}
			if !found {
				t.Fatalf("minimum window did not paint control %v", id)
			}
		}
		w.setQuery("SELECT 1")
		if err := driver.Paint(); err != nil {
			t.Fatal(err)
		}
		hit := hitOf(t, driver, hitDatabaseWindowQuerySave)
		driverClick(t, driver, hit)
		host.until(t, func() bool { return w.favoriteDialog })
		if input := config.TextInput(app.TextInputContext{ID: hitDatabaseWindowQueryFormName}); input == nil || input.Editor != &w.favoriteName {
			t.Fatal("query name cannot receive text input")
		}
		if input := config.TextInput(app.TextInputContext{ID: hitDatabaseWindowQueryFormSQL}); input == nil || input.Editor != &w.favoriteStatement {
			t.Fatal("query SQL cannot receive text input")
		}
		w.favoriteName.ReplaceRange(gfxTextRange(&w.favoriteName), "Saved query")
		if err := driver.Paint(); err != nil {
			t.Fatal(err)
		}
		for _, problem := range databaseLayoutProblems(driver.Snapshot()) {
			t.Errorf("saved query form layout: %s %q %s at %+v", problem.Kind, problem.Text, problem.Detail, problem.Bounds)
		}
		driverClick(t, driver, hitOf(t, driver, hitDatabaseWindowQueryFormSave))
		host.until(t, func() bool { return !w.favoriteDialog && len(state.database.favorites) == 2 })
		driverClick(t, driver, hitOf(t, driver, hitDatabaseWindowQueryLibrary))
		host.until(t, func() bool { return w.library.open })
		if err := driver.Paint(); err != nil {
			t.Fatal(err)
		}
		for _, problem := range databaseLayoutProblems(driver.Snapshot()) {
			t.Errorf("query library layout: %s %q %s at %+v", problem.Kind, problem.Text, problem.Detail, problem.Bounds)
		}
		for _, id := range []gfx.ID{hitDatabaseWindowLibrarySearch, hitDatabaseWindowLibrarySaved, hitDatabaseWindowLibraryHistory, hitDatabaseWindowLibraryScopeConnection, hitDatabaseWindowLibraryScopeGlobal, hitDatabaseWindowLibraryLoad, hitDatabaseWindowLibraryCopy, hitDatabaseWindowLibraryRename, hitDatabaseWindowLibraryDelete, hitDatabaseWindowFolderAdd} {
			hitOf(t, driver, id)
		}
		// 两个范围按钮必须各有独立命中：切到所有连接后仍能切回当前连接。
		driverClick(t, driver, hitOf(t, driver, hitDatabaseWindowLibraryScopeGlobal))
		host.until(t, func() bool { return w.library.scopeFilter == databaseLibraryScopeGlobal })
		if err := driver.Paint(); err != nil {
			t.Fatal(err)
		}
		driverClick(t, driver, hitOf(t, driver, hitDatabaseWindowLibraryScopeConnection))
		host.until(t, func() bool { return w.library.scopeFilter == databaseLibraryScopeConnection })
		if err := driver.Paint(); err != nil {
			t.Fatal(err)
		}
		driverClick(t, driver, hitOf(t, driver, hitDatabaseWindowCancel))
		host.until(t, func() bool { return !w.library.open })
		path := filepath.Join(t.TempDir(), "native-result.csv")
		state.options.SaveFile = func(app.SaveFileOptions) (string, error) { return path, nil }
		if err := driver.Paint(); err != nil {
			t.Fatal(err)
		}
		driverClick(t, driver, hitOf(t, driver, hitDatabaseWindowExport))
		data, err := os.ReadFile(path)
		if err != nil || !strings.Contains(string(data), "users") || !strings.Contains(state.status, path) {
			t.Fatalf("native export data=%q status=%q err=%v", data, state.status, err)
		}

		navigation := &scriptedDatabaseClient{kind: dbclient.MySQL}
		navigation.query = func(_ context.Context, statement string, _ int) (dbclient.Result, error) {
			switch statement {
			case "SHOW DATABASES":
				return dbclient.Result{Columns: []string{"Database"}, Rows: [][]string{{"odd`name"}}}, nil
			case "SHOW TABLES FROM `odd``name`":
				return dbclient.Result{Columns: []string{"Tables"}, Rows: [][]string{{"user`table"}}}, nil
			case "SELECT COUNT(*) FROM `odd``name`.`user``table`":
				return dbclient.Result{Columns: []string{"count"}, Rows: [][]string{{"1"}}}, nil
			case "SELECT * FROM `odd``name`.`user``table` LIMIT 51 OFFSET 0":
				return dbclient.Result{Columns: []string{"id"}, Rows: [][]string{{"1"}}}, nil
			case "SHOW FULL COLUMNS FROM `odd``name`.`user``table`":
				return dbclient.Result{Columns: []string{"Field", "Type", "Null", "Key", "Default", "Extra", "Comment"}, Rows: [][]string{{"id", "int", "NO", "PRI", "NULL", "auto_increment", ""}}}, nil
			case "SHOW INDEX FROM `odd``name`.`user``table`":
				return dbclient.Result{Columns: []string{"Key_name", "Non_unique", "Seq_in_index", "Column_name", "Index_type", "Comment"}, Rows: [][]string{{"PRIMARY", "0", "1", "id", "BTREE", ""}}}, nil
			case "SHOW CREATE TABLE `odd``name`.`user``table`":
				return dbclient.Result{Columns: []string{"Table", "Create Table"}, Rows: [][]string{{"user`table", "CREATE TABLE `user``table`"}}}, nil
			default:
				return dbclient.Result{}, errors.New("unexpected navigation query: " + statement)
			}
		}
		w.client = navigation
		w.schemaMode, w.schemaKind, w.schemaDatabase = true, "mysql-databases", ""
		w.result, w.resultColumns = dbclient.Result{Columns: []string{"Database"}, Rows: [][]string{{"odd`name"}}}, []string{"Database"}
		w.rebuildResultColumns()
		w.table.Select(0)
		w.runSelectedObject()
		host.until(t, func() bool { return !w.running && !w.structureRunning && len(navigation.queries) == 1 })
		w.table.Select(0)
		w.inspectSelectedMySQLTable()
		host.until(t, func() bool { return !w.running && !w.structureRunning && len(navigation.queries) == 4 })
		w.schemaMode, w.schemaKind, w.schemaDatabase = true, "mysql-tables", "odd`name"
		w.result, w.resultColumns = dbclient.Result{Columns: []string{"Tables"}, Rows: [][]string{{"user`table"}}}, []string{"Tables"}
		w.rebuildResultColumns()
		w.table.Select(0)
		w.runSelectedObject()
		host.until(t, func() bool { return !w.running && !w.structureRunning && len(navigation.queries) == 7 })
		wantQueries := []string{
			"SHOW TABLES FROM `odd``name`",
			"SHOW FULL COLUMNS FROM `odd``name`.`user``table`",
			"SHOW INDEX FROM `odd``name`.`user``table`",
			"SHOW CREATE TABLE `odd``name`.`user``table`",
			"SELECT COUNT(*) FROM `odd``name`.`user``table`",
			"SELECT * FROM `odd``name`.`user``table` LIMIT 51 OFFSET 0",
			"SHOW INDEX FROM `odd``name`.`user``table`",
		}
		if !reflect.DeepEqual(navigation.queries, wantQueries) || w.resultError != "" {
			t.Fatalf("navigation queries=%#v error=%q", navigation.queries, w.resultError)
		}
		w.table.Select(0)
		if w.browseDatabase != "odd`name" || w.browseTable != "user`table" || !w.canEditResult() || !w.canDeleteResult() || !w.canImportResult() || !w.canAddResult() {
			t.Fatalf("browse context=%q/%q edit=%v delete=%v import=%v add=%v", w.browseDatabase, w.browseTable, w.canEditResult(), w.canDeleteResult(), w.canImportResult(), w.canAddResult())
		}
		w.openAddRowEditor()
		if err := driver.Paint(); err != nil {
			t.Fatal(err)
		}
		for _, problem := range databaseLayoutProblems(driver.Snapshot()) {
			t.Errorf("add row layout: %s %q %s at %+v", problem.Kind, problem.Text, problem.Detail, problem.Bounds)
		}
		w.act(hitDatabaseWindowCancel)

		w.profile.Kind = dbclient.Redis
		redis := &scriptedDatabaseClient{kind: dbclient.Redis}
		redis.query = func(_ context.Context, statement string, _ int) (dbclient.Result, error) {
			switch {
			case statement == "SCAN 0 COUNT 200":
				return dbclient.Result{Columns: []string{"Cursor", "Key"}, Cursor: "0", Rows: [][]string{{"0", "key:one"}}}, nil
			case strings.HasPrefix(statement, "TYPE "):
				return dbclient.Result{Rows: [][]string{{"string"}}}, nil
			case strings.HasPrefix(statement, "TTL "):
				return dbclient.Result{Rows: [][]string{{"60"}}}, nil
			case strings.HasPrefix(statement, "GET "):
				return dbclient.Result{Rows: [][]string{{"value"}}}, nil
			default:
				return dbclient.Result{}, errors.New("unexpected Redis query: " + statement)
			}
		}
		w.client = redis
		w.initBrowserSchemaTree()
		w.resetRedisBrowser()
		w.redisMatchField.Bind(&w.redisBrowser.draftPattern)
		w.redisJumpField.Bind(&w.redisBrowser.jump)
		w.redisFormKeyField.Bind(&w.redisBrowser.formKey)
		w.redisFormValueField.Bind(&w.redisBrowser.formValue)
		w.redisFormTTLField.Bind(&w.redisBrowser.formTTL)
		w.runSchemaCommand()
		host.until(t, func() bool { return !w.running && len(redis.queries) == 2 })
		if w.redisCursor != "0" {
			t.Fatalf("Redis cursor = %q", w.redisCursor)
		}
		w.inspectRedisKey("key:one")
		host.until(t, func() bool { return !w.running && len(redis.queries) == 5 })
		if !reflect.DeepEqual(redis.queries[:1], []string{"SCAN 0 COUNT 200"}) || w.result.Rows[0][2] != "60" || w.result.Rows[0][3] != "value" {
			t.Fatalf("Redis pagination/inspection queries=%#v result=%#v", redis.queries, w.result)
		}

		w.schemaMode, w.schemaKind = true, "redis-keys"
		w.result, w.resultColumns = dbclient.Result{Columns: []string{"Cursor", "Key"}, Cursor: "0", Rows: [][]string{{"0", ""}}}, []string{"Cursor", "Key"}
		w.rebuildResultColumns()
		w.redisBrowser.selected, w.redisBrowser.selectedSet = "", true
		if err := driver.Paint(); err != nil {
			t.Fatal(err)
		}
		if _, selected := w.selectedObjectName(); !selected {
			t.Fatal("empty Redis key was treated as no selection")
		}
		hitOf(t, driver, hitDatabaseWindowInspect)
		w.inspectSelectedRedisKey()
		host.until(t, func() bool { return !w.running && len(redis.queries) == 8 })
		if !reflect.DeepEqual(redis.queries[5:], []string{`TYPE ""`, `TTL ""`, `GET ""`}) || w.result.Rows[0][3] != "value" {
			t.Fatalf("empty Redis key inspection queries=%#v result=%#v", redis.queries, w.result)
		}
	})
}

func gfxTextRange(editor *text.Editor) text.Range {
	return text.Range{Start: 0, End: editor.RuneCount()}
}

func TestDatabaseFavoriteScopesFilterAndSurviveProfileDeletion(t *testing.T) {
	_, options := newWorld(t)
	state := newTestState(t, options)
	profile := databaseProfile{ID: "database_scope_a", Kind: dbclient.MySQL, Name: "Scope A", Address: "127.0.0.1:3306", Username: "root"}
	other := databaseProfile{ID: "database_scope_b", Kind: dbclient.MySQL, Name: "Scope B", Address: "127.0.0.1:3307", Username: "root"}
	state.database.profiles = append(state.database.profiles, profile, other)

	localFolder, ok := state.saveDatabaseFolder(profile.ID, profile.Kind, "Local reports")
	if !ok {
		t.Fatal("local folder save failed")
	}
	globalFolder, ok := state.saveDatabaseFolderScoped("", profile.Kind, databaseLibraryScopeGlobal, "Shared reports")
	if !ok {
		t.Fatal("global folder save failed")
	}
	local, ok := state.saveDatabaseFavoriteInFolder(profile.ID, profile.Kind, "Local query", "SELECT 1", localFolder.ID)
	if !ok {
		t.Fatal("local favorite save failed")
	}
	global, ok := state.saveDatabaseFavoriteInFolderScoped("", profile.Kind, databaseLibraryScopeGlobal, "Global query", "SELECT 2", globalFolder.ID)
	if !ok {
		t.Fatal("global favorite save failed")
	}
	if !databaseFavoriteGlobal(global) || databaseFavoriteGlobal(local) {
		t.Fatalf("scope detection wrong: local=%+v global=%+v", local, global)
	}
	if global.ProfileID != "" || local.ProfileID != profile.ID {
		t.Fatalf("profile ids wrong: local=%q global=%q", local.ProfileID, global.ProfileID)
	}

	visible := state.databaseFavoritesFor(profile.ID, profile.Kind)
	if len(visible) != 2 || !slices.ContainsFunc(visible, func(entry databaseFavorite) bool { return entry.ID == global.ID }) {
		t.Fatalf("profile A sees %+v", visible)
	}
	otherVisible := state.databaseFavoritesFor(other.ID, profile.Kind)
	if len(otherVisible) != 1 || otherVisible[0].ID != global.ID {
		t.Fatalf("profile B sees %+v", otherVisible)
	}
	globalOnly := state.databaseFavoritesFor(profile.ID, profile.Kind, databaseLibraryScopeGlobal)
	if len(globalOnly) != 1 || globalOnly[0].ID != global.ID {
		t.Fatalf("global filter sees %+v", globalOnly)
	}
	connOnly := state.databaseFavoritesFor(profile.ID, profile.Kind, databaseLibraryScopeConnection)
	if len(connOnly) != 1 || connOnly[0].ID != local.ID {
		t.Fatalf("connection filter sees %+v", connOnly)
	}
	globalFolders := state.databaseFoldersFor(profile.ID, profile.Kind, databaseLibraryScopeGlobal)
	if len(globalFolders) != 1 || globalFolders[0].ID != globalFolder.ID {
		t.Fatalf("global folders sees %+v", globalFolders)
	}

	if _, ok := state.renameDatabaseFolder(globalFolder.ID, "Renamed shared"); !ok {
		t.Fatal("rename global folder failed")
	}
	state.deleteDatabaseProfile(profile.ID)
	if got, ok := state.databaseFavoriteByID(global.ID); !ok || got.Statement != "SELECT 2" {
		t.Fatalf("global favorite lost after profile delete: %+v", got)
	}
	if got, ok := state.databaseFavoriteByID(local.ID); ok {
		t.Fatalf("local favorite survived profile delete: %+v", got)
	}
	if _, ok := state.databaseFolderByID(localFolder.ID); ok {
		t.Fatal("local folder survived profile delete")
	}
	if got := state.databaseFavoritesFor(other.ID, profile.Kind); len(got) != 1 || got[0].ID != global.ID {
		t.Fatalf("global favorite not shared after deletion: %+v", got)
	}

	state.deleteDatabaseFolder(globalFolder.ID)
	if got, ok := state.databaseFavoriteByID(global.ID); !ok || got.FolderID != "" {
		t.Fatalf("global favorite folder not detached: %+v", got)
	}
}

func TestRestoreDatabaseLibraryKeepsGlobalScopeEntries(t *testing.T) {
	_, options := newWorld(t)
	state := newTestState(t, options)
	state.database.profiles = []databaseProfile{{ID: "database_scope_c", Kind: dbclient.Redis, Name: "Scope C", Address: "127.0.0.1:6379"}}
	folder, ok := state.saveDatabaseFolderScoped("", dbclient.Redis, databaseLibraryScopeGlobal, "Shared folder")
	if !ok {
		t.Fatal("global folder save failed")
	}
	entry, ok := state.saveDatabaseFavoriteInFolderScoped("", dbclient.Redis, databaseLibraryScopeGlobal, "Shared query", "PING", folder.ID)
	if !ok {
		t.Fatal("global favorite save failed")
	}

	restarted := newTestState(t, options)
	restoredFolder, ok := restarted.databaseFolderByID(folder.ID)
	if !ok || !databaseFolderGlobal(restoredFolder) || restoredFolder.ProfileID != "" {
		t.Fatalf("restored global folder = %+v", restoredFolder)
	}
	restored, ok := restarted.databaseFavoriteByID(entry.ID)
	if !ok || !databaseFavoriteGlobal(restored) || restored.ProfileID != "" || restored.FolderID != folder.ID {
		t.Fatalf("restored global favorite = %+v", restored)
	}
	if got := restarted.databaseFavoritesFor("database_scope_c", dbclient.Redis); len(got) != 1 || got[0].ID != entry.ID {
		t.Fatalf("restored global favorite not shared: %+v", got)
	}

	legacy, _ := state.saveDatabaseFavoriteInFolder("database_scope_c", dbclient.Redis, "Legacy", "PING", "")
	if legacy.ID == "" {
		t.Fatal("legacy favorite save failed")
	}
	restarted2 := newTestState(t, options)
	got, ok := restarted2.databaseFavoriteByID(legacy.ID)
	if !ok || databaseFavoriteGlobal(got) {
		t.Fatalf("legacy favorite misclassified: %+v", got)
	}
}
