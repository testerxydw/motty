package workbench

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/text"
	"motty/internal/dbclient"
)

func TestDatabaseUpdateUsesChangedColumnsAndNullSafeOriginalValues(t *testing.T) {
	result := dbclient.Result{
		Columns: []string{"id", "name", "note"},
		Rows:    [][]string{{"1", "old", "original"}},
		Nulls:   [][]bool{{false, false, true}},
	}
	fields := []databaseEditField{
		{column: "id", value: *text.NewEditor("1")},
		{column: "name", value: *text.NewEditor("new")},
		{column: "note", value: *text.NewEditor("restored")},
	}
	statement, args, changed, err := databaseUpdateStatement("`db`.`odd``table`", result, 0, fields)
	wantStatement := "UPDATE `db`.`odd``table` SET `name` = ?, `note` = ? WHERE `id` <=> ? AND `name` <=> ? AND `note` <=> ?"
	wantArgs := []any{"new", "restored", "1", "old", nil}
	if err != nil || !changed || statement != wantStatement || !reflect.DeepEqual(args, wantArgs) {
		t.Fatalf("update = %q, %#v, %v, %v", statement, args, changed, err)
	}
	fields[1].value = *text.NewEditor("old")
	fields[2].null = true
	statement, args, changed, err = databaseUpdateStatement("`db`.`odd``table`", result, 0, fields)
	if err != nil || changed || statement != "" || args != nil {
		t.Fatalf("unchanged update = %q, %#v, %v, %v", statement, args, changed, err)
	}
}

func TestDatabaseRowWritesPreferNativeMatchValues(t *testing.T) {
	original := []byte{0, 1, 2}
	result := dbclient.Result{
		Columns:   []string{"id", "score", "created", "payload"},
		Rows:      [][]string{{"1", "1.5", "2026-01-02T03:04:05Z", "displayed"}},
		Nulls:     [][]bool{{false, false, false, false}},
		MatchRows: [][]any{{int64(1), float64(1.5), time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC), original}},
	}
	_, args, err := databaseDeleteStatement("`items`", result, 0)
	want := []any{int64(1), float64(1.5), time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC), original}
	if err != nil || !reflect.DeepEqual(args, want) {
		t.Fatalf("native row args = %#v, %v; want %#v", args, err, want)
	}
}

func TestDatabaseResultActionsRejectTruncatedValues(t *testing.T) {
	client := &fakeDatabaseClient{kind: dbclient.MySQL}
	w := &databaseWindow{
		profile: databaseProfile{Kind: dbclient.MySQL}, client: client, browseTable: "users",
		result: dbclient.Result{Columns: []string{"id"}, Rows: [][]string{{"1"}}},
	}
	w.table.Select(0)
	if !w.canEditResult() || !w.canDeleteResult() {
		t.Fatal("complete result row cannot be edited or deleted")
	}
	w.result.ValueTruncated = true
	if w.canEditResult() || w.canDeleteResult() {
		t.Fatal("truncated result values were allowed to participate in a write")
	}
}

func TestDatabaseRowWritesRejectAmbiguousOrInvalidResults(t *testing.T) {
	result := dbclient.Result{Columns: []string{"id", "id"}, Rows: [][]string{{"1", "2"}}}
	fields := []databaseEditField{
		{column: "id", value: *text.NewEditor("3")},
		{column: "id", value: *text.NewEditor("2")},
	}
	if _, _, _, err := databaseUpdateStatement("`users`", result, 0, fields); err == nil {
		t.Fatal("UPDATE accepted duplicate result columns")
	}
	if _, _, err := databaseDeleteStatement("`users`", result, 0); err == nil {
		t.Fatal("DELETE accepted duplicate result columns")
	}
	result.Columns, result.Rows = []string{"id"}, [][]string{{"1"}, {"2"}}
	statement, args, err := databaseDeleteStatement("`db`.`users`", result, 1)
	if err != nil || statement != "DELETE FROM `db`.`users` WHERE `id` <=> ?" || !reflect.DeepEqual(args, []any{"2"}) {
		t.Fatalf("delete = %q, %#v, %v", statement, args, err)
	}
	result.Nulls = [][]bool{{false}, {true}}
	if _, _, err := databaseDeleteStatement("`db`.`users`", result, 1); err != nil {
		t.Fatal(err)
	}
}

func TestDatabaseRedisSetQuotesValuesAndValidatesTTL(t *testing.T) {
	key := "key\"\\\n"
	value := "value\"\\\r\n"
	prefix := "EVAL " + quoteRedisArgument(databaseRedisSetScript) + " 1 " + quoteRedisArgument(key) + " " + quoteRedisArgument(value)
	for _, ttl := range []string{"-1", " 60 "} {
		got, err := databaseRedisSetStatement(key, value, ttl)
		if err != nil || got != prefix {
			t.Fatalf("SET with TTL %q = %q, %v; want %q", ttl, got, err, prefix)
		}
	}
	for _, ttl := range []string{"", "0", "-2", "1.5", "invalid"} {
		if statement, err := databaseRedisSetStatement(key, value, ttl); err == nil {
			t.Fatalf("SET accepted invalid TTL %q: %q", ttl, statement)
		}
	}
}

func TestDatabaseCSVImportPreservesValuesAndAppliesLimits(t *testing.T) {
	data, err := parseDatabaseCSVImport([]byte("\ufeffid,name,note\n1,Alice,\n2,\"Bob, Jr.\",text\n"))
	want := databaseImportData{
		columns: []string{"id", "name", "note"},
		rows:    [][]any{{"1", "Alice", nil}, {"2", "Bob, Jr.", "text"}},
	}
	if err != nil || !reflect.DeepEqual(data, want) {
		t.Fatalf("CSV import = %#v, %v", data, err)
	}
	for _, invalid := range []string{
		"id,name\n1\n",
		"id\n" + strings.Repeat("1\n", databaseImportMaxRows+1),
		"id\n\"" + strings.Repeat("x", databaseImportMaxFieldBytes+1) + "\"\n",
	} {
		if _, err := parseDatabaseCSVImport([]byte(invalid)); err == nil {
			t.Fatalf("CSV import accepted invalid input of %d bytes", len(invalid))
		}
	}
}

func TestDatabaseJSONImportSupportsDocumentsAndRecordArrays(t *testing.T) {
	document, err := parseDatabaseJSONImport([]byte(`{"columns":["id","note","active"],"rows":[[1,null,true],["2",{"a":1},false]]}`))
	wantDocument := databaseImportData{
		columns: []string{"id", "note", "active"},
		rows:    [][]any{{"1", nil, "true"}, {"2", `{"a":1}`, "false"}},
	}
	if err != nil || !reflect.DeepEqual(document, wantDocument) {
		t.Fatalf("JSON document = %#v, %v", document, err)
	}
	records, err := parseDatabaseJSONImport([]byte(`[{"name":"Alice","id":1},{"id":2,"name":null}]`))
	wantRecords := databaseImportData{
		columns: []string{"id", "name"},
		rows:    [][]any{{"1", "Alice"}, {"2", nil}},
	}
	if err != nil || !reflect.DeepEqual(records, wantRecords) {
		t.Fatalf("JSON records = %#v, %v", records, err)
	}
	for _, invalid := range []string{
		`{"columns":["id"],"rows":[[1,2]]}`,
		`{"columns":["id"],"rows":[[1],[2,3]]}`,
		`[null]`,
		`[{"id":1},null]`,
		`[{"id":1},2]`,
		`[{"id":"` + strings.Repeat("x", databaseImportMaxFieldBytes+1) + `"}]`,
		`not json`,
	} {
		if _, err := parseDatabaseJSONImport([]byte(invalid)); err == nil {
			t.Fatalf("JSON import accepted invalid input of %d bytes", len(invalid))
		}
	}
}

func TestDatabaseImportValidatesFileTypeSizeAndTargetColumns(t *testing.T) {
	directory := t.TempDir()
	csvPath := filepath.Join(directory, "rows.csv")
	if err := os.WriteFile(csvPath, []byte("id,name\n1,Alice\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	data, err := parseDatabaseImport(csvPath, []string{"id", "name"})
	if err != nil || len(data.rows) != 1 {
		t.Fatalf("file import = %#v, %v", data, err)
	}
	for _, columns := range [][]string{{"id", "missing"}, {"id", "id"}} {
		if _, err := parseDatabaseImport(csvPath, columns); err == nil {
			t.Fatalf("import accepted invalid target columns %#v", columns)
		}
	}
	duplicatePath := filepath.Join(directory, "duplicate.csv")
	if err := os.WriteFile(duplicatePath, []byte("id,id\n1,2\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := parseDatabaseImport(duplicatePath, []string{"id"}); err == nil {
		t.Fatal("import accepted duplicate source columns")
	}
	unsupported := filepath.Join(directory, "rows.txt")
	if err := os.WriteFile(unsupported, []byte("id\n1\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := parseDatabaseImport(unsupported, []string{"id"}); err == nil {
		t.Fatal("import accepted an unsupported file extension")
	}
	oversized := filepath.Join(directory, "large.csv")
	if err := os.WriteFile(oversized, make([]byte, databaseImportMaxBytes+1), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := parseDatabaseImport(oversized, []string{"id"}); err == nil {
		t.Fatal("import accepted a file over the byte limit")
	}
}

func TestDatabaseInsertMapsColumnsAndQuotesIdentifiers(t *testing.T) {
	imported := databaseImportData{
		columns: []string{"na`me", "id"},
		rows:    [][]any{{nil, "1"}, {"Alice", "2"}},
	}
	statement, args := databaseInsertStatement("`db`.`users`", imported)
	wantStatement := "INSERT INTO `db`.`users` (`na``me`, `id`) VALUES (?, ?), (?, ?)"
	wantArgs := []any{nil, "1", "Alice", "2"}
	if statement != wantStatement || !reflect.DeepEqual(args, wantArgs) {
		t.Fatalf("insert = %q, %#v", statement, args)
	}
}

func TestDatabaseRedisDeleteReportsActualAffectedCount(t *testing.T) {
	withRemoteWindowApplication(t, func(application *app.Application, host *remoteWindowHost) {
		state := newTestState(t, testOptions(t))
		client := &fakeDatabaseClient{kind: dbclient.Redis, result: dbclient.Result{
			Columns: []string{"Key", "Type", "TTL", "Value"}, Rows: [][]string{{"", "string", "-1", "value"}},
		}}
		w := &databaseWindow{
			owner: state, profile: databaseProfile{ID: "database_redis", Name: "Local", Kind: dbclient.Redis},
			client: client, ctx: context.Background(), cancel: func() {}, result: client.result, resultColumns: slices.Clone(client.result.Columns),
		}
		w.queryField.Bind(&w.query)
		w.rows.rows = &w.result.Rows
		w.rebuildResultColumns()
		w.table.Select(0)
		window, err := application.OpenContentWindow(w.config(), nil)
		if err != nil {
			t.Fatal(err)
		}
		w.window = window
		state.databaseWindows = append(state.databaseWindows, w)
		defer w.close()
		config := host.windows[0].config
		driver := nativeWindowDriver(t, config)
		if err := driver.Paint(); err != nil {
			t.Fatal(err)
		}
		driverClick(t, driver, hitOf(t, driver, hitDatabaseWindowDelete))
		host.until(t, func() bool { return w.confirmQuery && w.pendingWrite != nil })
		driverClick(t, driver, hitOf(t, driver, hitDatabaseWindowConfirm))
		host.until(t, func() bool { return !w.running && len(client.execs) == 1 })
		if !reflect.DeepEqual(client.execs, []string{`DEL ""`}) {
			t.Fatalf("Redis delete calls = %#v", client.execs)
		}
		if w.result.Affected != 0 || w.resultError != "" || len(state.databaseHistory) != 0 {
			t.Fatalf("Redis delete result = %+v, error %q, history %+v", w.result, w.resultError, state.databaseHistory)
		}
	})
}

func TestDatabaseNativeWindowImportsSelectedFileAfterConfirmation(t *testing.T) {
	withRemoteWindowApplication(t, func(application *app.Application, host *remoteWindowHost) {
		state := newTestState(t, testOptions(t))
		client := &fakeDatabaseClient{kind: dbclient.MySQL, result: dbclient.Result{
			Columns: []string{"id", "name"}, Rows: [][]string{{"1", "old"}}, Nulls: [][]bool{{false, false}},
		}}
		w := &databaseWindow{
			owner: state, profile: databaseProfile{ID: "database_native_import", Name: "Local", Kind: dbclient.MySQL},
			client: client, ctx: context.Background(), cancel: func() {}, browseDatabase: "app", browseTable: "users",
			result: client.result, resultColumns: slices.Clone(client.result.Columns),
		}
		w.queryField.Bind(&w.query)
		w.rows.rows = &w.result.Rows
		w.rebuildResultColumns()
		window, err := application.OpenContentWindow(w.config(), nil)
		if err != nil {
			t.Fatal(err)
		}
		w.window = window
		state.databaseWindows = append(state.databaseWindows, w)
		defer w.close()
		driver := nativeWindowDriver(t, host.windows[0].config)
		if err := driver.Paint(); err != nil {
			t.Fatal(err)
		}
		path := filepath.Join(t.TempDir(), "rows.csv")
		if err := os.WriteFile(path, []byte("name,id\nAlice,2\nBob,3\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := driver.QueueOpenFiles([]string{path}, nil); err != nil {
			t.Fatal(err)
		}
		driverClick(t, driver, hitOf(t, driver, hitDatabaseWindowImport))
		host.until(t, func() bool { return w.confirmQuery && w.pendingWrite != nil })
		wantMessage := fmt.Sprintf(state.messages.Database.ImportMessage, 2, "`app`.`users`")
		if w.pendingWrite.message != wantMessage {
			t.Fatalf("import confirmation = %q, want %q", w.pendingWrite.message, wantMessage)
		}
		driverClick(t, driver, hitOf(t, driver, hitDatabaseWindowConfirm))
		host.until(t, func() bool { return !w.running && len(client.execs) == 1 })
		wantStatement := "INSERT INTO `app`.`users` (`name`, `id`) VALUES (?, ?), (?, ?)"
		wantArgs := []any{"Alice", "2", "Bob", "3"}
		if !reflect.DeepEqual(client.execs, []string{wantStatement}) || !reflect.DeepEqual(client.params, [][]any{wantArgs}) {
			t.Fatalf("native import calls = %q, %#v", client.execs, client.params)
		}
		if len(state.databaseHistory) != 0 {
			t.Fatalf("native import leaked into history: %+v", state.databaseHistory)
		}
	})
}

func TestDatabaseRedisIntegrationEditsPreserveTTLAndRejectUnsafeWrites(t *testing.T) {
	address := os.Getenv("MOTTY_TEST_REDIS_ADDR")
	if address == "" {
		t.Skip("set MOTTY_TEST_REDIS_ADDR to run against an isolated Redis server")
	}
	client, err := dbclient.Connect(context.Background(), dbclient.Config{Kind: dbclient.Redis, Address: address, Timeout: 2 * time.Second})
	if err != nil {
		t.Fatal(err)
	}
	prefix := fmt.Sprintf("motty-test-%d-", time.Now().UnixNano())
	key, missing, list := prefix+"string", prefix+"missing", prefix+"list"
	defer func() {
		_, _ = client.Exec(context.Background(), "DEL "+quoteRedisArgument(key)+" "+quoteRedisArgument(missing)+" "+quoteRedisArgument(list))
		_ = client.Close()
	}()
	if result, err := client.Exec(context.Background(), "SET "+quoteRedisArgument(key)+" old PX 60000"); err != nil || result.Affected != 0 {
		t.Fatalf("seed Redis string = %#v, %v", result, err)
	}
	before, err := runRedisKeyInspection(context.Background(), client, key, 1000)
	if err != nil || databaseResultCell(before, 0, 3) != "old" {
		t.Fatalf("initial inspection = %#v, %v", before, err)
	}
	statement, err := databaseRedisSetStatement(key, "new", databaseResultCell(before, 0, 2))
	if err != nil {
		t.Fatal(err)
	}
	writeResult, err := client.Exec(context.Background(), statement)
	if err != nil || writeResult.Affected != 1 {
		t.Fatalf("Redis edit = %#v, %v", writeResult, err)
	}
	after, err := runRedisKeyInspection(context.Background(), client, key, 1000)
	if err != nil || databaseResultCell(after, 0, 3) != "new" {
		t.Fatalf("edited inspection = %#v, %v", after, err)
	}
	beforeTTL, afterTTL := databaseResultCell(before, 0, 2), databaseResultCell(after, 0, 2)
	beforeSeconds, beforeErr := strconv.Atoi(beforeTTL)
	afterSeconds, afterErr := strconv.Atoi(afterTTL)
	if beforeErr != nil || afterErr != nil || beforeSeconds <= 0 || afterSeconds <= 0 || afterSeconds > beforeSeconds {
		t.Fatalf("Redis TTL changed from %q to %q", beforeTTL, afterTTL)
	}
	if _, err := client.Exec(context.Background(), "RPUSH "+quoteRedisArgument(list)+" item"); err != nil {
		t.Fatal(err)
	}
	statement, err = databaseRedisSetStatement(list, "new", "-1")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := client.Exec(context.Background(), statement); err == nil {
		t.Fatal("Redis edit replaced a non-string key")
	}
	statement, err = databaseRedisSetStatement(missing, "new", "-1")
	if err != nil {
		t.Fatal(err)
	}
	if result, err := client.Exec(context.Background(), statement); err != nil || result.Affected != 0 {
		t.Fatalf("missing Redis edit = %#v, %v; want zero affected rows", result, err)
	}
	result, err := runDatabaseCommand(context.Background(), client, dbclient.Redis, "DEL "+quoteRedisArgument(key), 1000)
	if err != nil || result.Affected != 1 {
		t.Fatalf("Redis delete = %#v, %v", result, err)
	}
}

func TestDatabaseNativeWindowEditsRedisStringAndRefreshesInspection(t *testing.T) {
	withRemoteWindowApplication(t, func(application *app.Application, host *remoteWindowHost) {
		state := newTestState(t, testOptions(t))
		client := &fakeDatabaseClient{
			kind: dbclient.Redis,
			result: dbclient.Result{
				Columns: []string{"Key", "Type", "TTL", "Value"}, Rows: [][]string{{"key with space", "string", "60", "old"}},
			},
			onExec: func(string) dbclient.Result { return dbclient.Result{Affected: 1} },
			onQuery: func(statement string) dbclient.Result {
				switch {
				case strings.HasPrefix(statement, "TYPE "):
					return dbclient.Result{Columns: []string{"Value"}, Rows: [][]string{{"string"}}}
				case strings.HasPrefix(statement, "TTL "):
					return dbclient.Result{Columns: []string{"Value"}, Rows: [][]string{{"59"}}}
				case strings.HasPrefix(statement, "GET "):
					return dbclient.Result{Columns: []string{"Value"}, Rows: [][]string{{"new"}}}
				default:
					return dbclient.Result{}
				}
			},
		}
		w := &databaseWindow{
			owner: state, profile: databaseProfile{ID: "database_native_redis_edit", Name: "Local", Kind: dbclient.Redis},
			client: client, ctx: context.Background(), cancel: func() {}, result: client.result, resultColumns: slices.Clone(client.result.Columns),
		}
		w.queryField.Bind(&w.query)
		w.rows.rows = &w.result.Rows
		w.rebuildResultColumns()
		w.table.Select(0)
		window, err := application.OpenContentWindow(w.config(), nil)
		if err != nil {
			t.Fatal(err)
		}
		w.window = window
		state.databaseWindows = append(state.databaseWindows, w)
		defer w.close()
		config := host.windows[0].config
		driver := nativeWindowDriver(t, config)
		if err := driver.Paint(); err != nil {
			t.Fatal(err)
		}
		driverClick(t, driver, hitOf(t, driver, hitDatabaseWindowEdit))
		host.until(t, func() bool { return w.editDialog })
		input := config.TextInput(app.TextInputContext{ID: hitDatabaseWindowEditFields.At(0)})
		if input == nil || input.Editor != &w.editFields[0].value {
			t.Fatal("Redis value editor cannot receive text input")
		}
		w.editFields[0].value.ReplaceRange(gfxTextRange(&w.editFields[0].value), "new")
		if err := driver.Paint(); err != nil {
			t.Fatal(err)
		}
		driverClick(t, driver, hitOf(t, driver, hitDatabaseWindowEditSave))
		host.until(t, func() bool { return w.confirmQuery && w.pendingWrite != nil })
		if !strings.Contains(w.pendingWrite.message, "key with space") {
			t.Fatalf("Redis edit confirmation = %q", w.pendingWrite.message)
		}
		driverClick(t, driver, hitOf(t, driver, hitDatabaseWindowConfirm))
		host.until(t, func() bool { return !w.running && len(client.execs) == 1 && len(client.queries) == 3 })
		wantStatement := "EVAL " + quoteRedisArgument(databaseRedisSetScript) + ` 1 "key with space" "new"`
		if !reflect.DeepEqual(client.execs, []string{wantStatement}) {
			t.Fatalf("Redis edit calls = %#v; want %#v", client.execs, []string{wantStatement})
		}
		wantQueries := []string{`TYPE "key with space"`, `TTL "key with space"`, `GET "key with space"`}
		if !reflect.DeepEqual(client.queries, wantQueries) || len(state.databaseHistory) != 0 {
			t.Fatalf("Redis edit refresh = %#v, history = %+v", client.queries, state.databaseHistory)
		}
		if got := databaseResultCell(w.result, 0, 3); got != "new" {
			t.Fatalf("refreshed Redis value = %q; want new", got)
		}
	})
}

func TestDatabaseNativeWindowEditsResultThroughRealInputPath(t *testing.T) {
	withRemoteWindowApplication(t, func(application *app.Application, host *remoteWindowHost) {
		state := newTestState(t, testOptions(t))
		client := &fakeDatabaseClient{kind: dbclient.MySQL, result: dbclient.Result{
			Columns: []string{"id", "name"}, Rows: [][]string{{"1", "old"}}, Nulls: [][]bool{{false, false}},
		}}
		w := &databaseWindow{
			owner: state, profile: databaseProfile{ID: "database_native_edit", Name: "Local", Kind: dbclient.MySQL},
			client: client, ctx: context.Background(), cancel: func() {}, browseDatabase: "app", browseTable: "users",
			result: client.result, resultColumns: slices.Clone(client.result.Columns),
		}
		w.queryField.Bind(&w.query)
		w.rows.rows = &w.result.Rows
		w.rebuildResultColumns()
		w.table.Select(0)
		window, err := application.OpenContentWindow(w.config(), nil)
		if err != nil {
			t.Fatal(err)
		}
		w.window = window
		state.databaseWindows = append(state.databaseWindows, w)
		defer w.close()
		config := host.windows[0].config
		driver := nativeWindowDriver(t, config)
		if err := driver.Paint(); err != nil {
			t.Fatal(err)
		}
		driverClick(t, driver, hitOf(t, driver, hitDatabaseWindowEdit))
		host.until(t, func() bool { return w.editDialog })
		input := config.TextInput(app.TextInputContext{ID: hitDatabaseWindowEditFields.At(1)})
		if input == nil || input.Editor != &w.editFields[1].value {
			t.Fatal("row editor value cannot receive text input")
		}
		w.editFields[1].value.ReplaceRange(gfxTextRange(&w.editFields[1].value), "new")
		if err := driver.Paint(); err != nil {
			t.Fatal(err)
		}
		driverClick(t, driver, hitOf(t, driver, hitDatabaseWindowEditSave))
		host.until(t, func() bool { return w.confirmQuery && w.pendingWrite != nil })
		if !strings.Contains(w.pendingWrite.message, "`app`.`users`") {
			t.Fatalf("write confirmation message = %q", w.pendingWrite.message)
		}
		driverClick(t, driver, hitOf(t, driver, hitDatabaseWindowConfirm))
		host.until(t, func() bool { return !w.running && len(client.execs) == 1 })
		wantArgs := []any{"new", "1", "old"}
		if len(client.params) != 1 || !reflect.DeepEqual(client.params[0], wantArgs) {
			t.Fatalf("native edit args = %#v", client.params)
		}
		if !reflect.DeepEqual(client.queries, []string{"SELECT * FROM `app`.`users` LIMIT 1000"}) || len(state.databaseHistory) != 0 {
			t.Fatalf("native edit refresh=%#v history=%+v", client.queries, state.databaseHistory)
		}
	})
}
