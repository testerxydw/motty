package workbench

import (
	"context"
	"encoding/csv"
	"encoding/json"
	"errors"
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
	"github.com/vivaui/viva/headless"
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
	if len(state.databaseHistory) != 2 {
		t.Fatalf("history = %+v", state.databaseHistory)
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
	if len(state.databaseHistory) != len(statements) {
		t.Fatalf("distinct SQL was deduplicated: %+v", state.databaseHistory)
	}
	for _, statement := range statements {
		found := slices.ContainsFunc(state.databaseHistory, func(entry databaseHistoryEntry) bool { return entry.Statement == statement })
		if !found {
			t.Fatalf("SQL was rewritten: %q not in %+v", statement, state.databaseHistory)
		}
	}
}

func TestDatabaseFavoritesPersistAndProfileDeletionRemovesOnlyFavorites(t *testing.T) {
	_, options := newWorld(t)
	state := newTestState(t, options)
	profile := databaseProfile{ID: "database_favorite_test", Name: "Local", Kind: dbclient.MySQL, Address: "127.0.0.1:3306"}
	state.databaseProfiles = []databaseProfile{profile}
	entry, ok := state.saveDatabaseFavorite(profile.ID, profile.Kind, "  Daily\nreport  ", "SELECT *\nFROM reports")
	if !ok || entry.Name != "Daily report" || entry.Statement != "SELECT *\nFROM reports" {
		t.Fatalf("favorite = %+v, %v", entry, ok)
	}
	entry, ok = state.saveDatabaseFavorite(profile.ID, profile.Kind, "Renamed", " \nSELECT *\nFROM reports \n")
	if !ok || entry.Name != "Renamed" || len(state.databaseFavorites) != 1 {
		t.Fatalf("updated favorite = %+v, %v; all=%+v", entry, ok, state.databaseFavorites)
	}
	state.recordDatabaseHistory(profile.ID, profile.Kind, "SELECT 1", true, time.Now())
	restarted := newTestState(t, options)
	if got := restarted.databaseFavoritesFor(profile.ID, profile.Kind); len(got) != 1 || got[0].Name != "Renamed" {
		t.Fatalf("restored favorites = %+v", got)
	}
	if _, ok := restarted.saveDatabaseFavorite(profile.ID, profile.Kind, "Case sensitive", "select * from reports"); !ok || len(restarted.databaseFavorites) != 2 {
		t.Fatal("case-sensitive SQL favorites overwrote each other")
	}
	restarted.deleteDatabaseProfile(profile.ID)
	if len(restarted.databaseFavorites) != 0 || len(restarted.databaseHistoryFor(profile.ID, profile.Kind)) != 1 {
		t.Fatalf("profile deletion left favorites=%+v history=%+v", restarted.databaseFavorites, restarted.databaseHistory)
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
	state.restoreDatabaseLibrary(history, favorites)
	if len(state.databaseHistory) != databaseHistoryLimit || len(state.databaseFavorites) != 1 {
		t.Fatalf("restored counts history=%d favorites=%d", len(state.databaseHistory), len(state.databaseFavorites))
	}
	for _, entry := range state.databaseHistory {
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
	if entry, ok := full.saveDatabaseFavorite("database_test", dbclient.Redis, "Updated", " PING "+strings.Repeat("x", 1)+" "); !ok || entry.Name != "Updated" || len(full.databaseFavorites) != databaseFavoriteLimit {
		t.Fatalf("favorite at capacity was not updated: %+v, %v", entry, ok)
	}
	if _, ok := full.saveDatabaseFavorite("database_test", dbclient.Redis, "Overflow", "PING overflow"); ok {
		t.Fatal("favorite beyond capacity was accepted")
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
	state.databaseProfiles = []databaseProfile{{ID: "database_host_ref", Name: "Through SSH", Kind: dbclient.MySQL, Address: "127.0.0.1:3306", HostID: host.CatalogID}}
	if message := state.hostReferenceError([]uint32{host.ID}); !strings.Contains(message, "database profiles") {
		t.Fatalf("database host reference did not block deletion: %q", message)
	}
	state.databaseProfiles[0].HostID = "missing-host"
	state.openDatabaseProfileDialog(state.databaseProfiles[0].ID)
	if state.databaseForm.hostChoice != "missing-host" || !slices.Contains(state.databaseHostChoices(), "missing-host") {
		t.Fatal("editing silently replaced the missing SSH host with a direct connection")
	}
	state.submitDatabaseProfile()
	if state.databaseForm.dialogError == "" || state.databaseProfiles[0].HostID != "missing-host" {
		t.Fatalf("invalid host was saved: error=%q profile=%+v", state.databaseForm.dialogError, state.databaseProfiles[0])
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
		state.databaseWindows = append(state.databaseWindows, w)
		defer w.close()
		config := host.windows[0].config
		driver := nativeWindowDriver(t, config)
		if err := driver.Resize(databaseWindowMinWidth, databaseWindowMinHeight); err != nil {
			t.Fatal(err)
		}
		if err := driver.Paint(); err != nil {
			t.Fatal(err)
		}
		for _, problem := range headless.CheckLayout(driver.Snapshot()) {
			t.Errorf("database window layout: %s %q %s at %+v", problem.Kind, problem.Text, problem.Detail, problem.Bounds)
		}
		w.confirmQuery = true
		w.pendingQuery = "EVAL " + strconv.Quote(strings.Repeat("redis.call('SET', KEYS[1], ARGV[1]); ", 40)) + " 1 " + strconv.Quote(strings.Repeat("key", 40))
		if err := driver.Paint(); err != nil {
			t.Fatal(err)
		}
		for _, problem := range headless.CheckLayout(driver.Snapshot()) {
			t.Errorf("long confirmation layout: %s %q %s at %+v", problem.Kind, problem.Text, problem.Detail, problem.Bounds)
		}
		w.act(hitDatabaseWindowCancel)
		if err := driver.Paint(); err != nil {
			t.Fatal(err)
		}
		for _, id := range []gfx.ID{hitDatabaseWindowRun, hitDatabaseWindowExport, hitDatabaseWindowHistoryClear, hitDatabaseWindowFavorite, hitDatabaseWindowFavDelete, hitDatabaseWindowBrowserSearch, hitDatabaseWindowBrowserRefresh, hitDatabaseWindowEdit, hitDatabaseWindowDelete, hitDatabaseWindowImport, hitDatabaseWindowRows.At(0)} {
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
		hit := hitOf(t, driver, hitDatabaseWindowFavorite)
		driverClick(t, driver, hit)
		host.until(t, func() bool { return w.favoriteDialog })
		if input := config.TextInput(app.TextInputContext{ID: hitDatabaseWindowFavTitle}); input == nil || input.Editor != &w.favoriteName {
			t.Fatal("favorite title cannot receive text input")
		}
		w.favoriteName.ReplaceRange(gfxTextRange(&w.favoriteName), "Saved query")
		if err := driver.Paint(); err != nil {
			t.Fatal(err)
		}
		driverClick(t, driver, hitOf(t, driver, hitDatabaseWindowFavSave))
		host.until(t, func() bool { return !w.favoriteDialog && len(state.databaseFavorites) == 2 })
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
		host.until(t, func() bool { return !w.running && len(navigation.queries) == 1 })
		w.table.Select(0)
		w.inspectSelectedMySQLTable()
		host.until(t, func() bool { return !w.running && len(navigation.queries) == 2 })
		w.schemaMode, w.schemaKind, w.schemaDatabase = true, "mysql-tables", "odd`name"
		w.result, w.resultColumns = dbclient.Result{Columns: []string{"Tables"}, Rows: [][]string{{"user`table"}}}, []string{"Tables"}
		w.rebuildResultColumns()
		w.table.Select(0)
		w.runSelectedObject()
		host.until(t, func() bool { return !w.running && len(navigation.queries) == 4 })
		wantQueries := []string{"SHOW TABLES FROM `odd``name`", "SHOW CREATE TABLE `odd``name`.`user``table`", "SELECT COUNT(*) FROM `odd``name`.`user``table`", "SELECT * FROM `odd``name`.`user``table` LIMIT 51 OFFSET 0"}
		if !reflect.DeepEqual(navigation.queries, wantQueries) || w.resultError != "" {
			t.Fatalf("navigation queries=%#v error=%q", navigation.queries, w.resultError)
		}
		w.table.Select(0)
		if w.browseDatabase != "odd`name" || w.browseTable != "user`table" || !w.canEditResult() || !w.canDeleteResult() || !w.canImportResult() {
			t.Fatalf("browse context=%q/%q edit=%v delete=%v import=%v", w.browseDatabase, w.browseTable, w.canEditResult(), w.canDeleteResult(), w.canImportResult())
		}

		w.profile.Kind = dbclient.Redis
		redis := &scriptedDatabaseClient{kind: dbclient.Redis}
		redis.query = func(_ context.Context, statement string, _ int) (dbclient.Result, error) {
			switch {
			case statement == "SCAN 0 COUNT 200":
				return dbclient.Result{Columns: []string{"Cursor", "Key"}, Cursor: "42", Rows: [][]string{{"42", "key:one"}}}, nil
			case statement == "SCAN 42 COUNT 200":
				return dbclient.Result{Columns: []string{"Cursor", "Key"}, Cursor: "0", Rows: [][]string{{"0", "key:two"}}}, nil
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
		w.runSchemaCommand()
		host.until(t, func() bool { return !w.running && len(redis.queries) == 1 })
		if w.redisCursor != "42" {
			t.Fatalf("Redis cursor = %q", w.redisCursor)
		}
		w.nextRedisPage()
		host.until(t, func() bool { return !w.running && len(redis.queries) == 2 })
		w.table.Select(0)
		w.inspectSelectedRedisKey()
		host.until(t, func() bool { return !w.running && len(redis.queries) == 5 })
		if !reflect.DeepEqual(redis.queries[:2], []string{"SCAN 0 COUNT 200", "SCAN 42 COUNT 200"}) || w.result.Rows[0][2] != "60" || w.result.Rows[0][3] != "value" {
			t.Fatalf("Redis pagination/inspection queries=%#v result=%#v", redis.queries, w.result)
		}

		w.schemaMode, w.schemaKind = true, "redis-keys"
		w.result, w.resultColumns = dbclient.Result{Columns: []string{"Cursor", "Key"}, Cursor: "0", Rows: [][]string{{"0", ""}}}, []string{"Cursor", "Key"}
		w.rebuildResultColumns()
		w.table.Select(0)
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
