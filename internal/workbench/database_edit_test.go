package workbench

import (
	"context"
	"fmt"
	"math"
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
	statement, args, changed, err := databaseUpdateStatement("`db`.`odd``table`", result, 0, fields, -1)
	wantStatement := "UPDATE `db`.`odd``table` SET `name` = ?, `note` = ? WHERE `id` <=> ? AND `name` <=> ? AND `note` <=> ?"
	wantArgs := []any{"new", "restored", "1", "old", nil}
	if err != nil || !changed || statement != wantStatement || !reflect.DeepEqual(args, wantArgs) {
		t.Fatalf("update = %q, %#v, %v, %v", statement, args, changed, err)
	}
	fields[1].value = *text.NewEditor("old")
	fields[2].null = true
	statement, args, changed, err = databaseUpdateStatement("`db`.`odd``table`", result, 0, fields, -1)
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

func TestDatabaseResultInsertSQLPreservesNullsAndQuotesValues(t *testing.T) {
	result := dbclient.Result{
		Columns: []string{"id", "na`me", "note"},
		Rows:    [][]string{{"1", "O'Reilly\\路径", ""}},
		Nulls:   [][]bool{{false, false, true}},
	}
	statement, err := databaseResultInsertSQL("`odd``db`.`user``table`", result, 0)
	want := "INSERT INTO `odd``db`.`user``table` (`id`, `na``me`, `note`) VALUES (CONVERT(0x31 USING utf8mb4), CONVERT(0x4f275265696c6c795ce8b7afe5be84 USING utf8mb4), NULL);"
	if err != nil || statement != want {
		t.Fatalf("insert SQL = %q, %v; want %q", statement, err, want)
	}
	for _, invalid := range []dbclient.Result{
		{Columns: []string{"id", "id"}, Rows: [][]string{{"1", "2"}}},
		{Columns: []string{"id"}, Rows: [][]string{{"1"}}, ValueTruncated: true},
		{Columns: []string{"id"}, Rows: [][]string{{"1"}}, Nulls: [][]bool{{false}}, MatchRows: [][]any{{nil}}},
	} {
		if _, err := databaseResultInsertSQL("`users`", invalid, 0); err == nil {
			t.Fatalf("insert SQL accepted invalid result: %+v", invalid)
		}
	}
	if _, err := databaseResultInsertSQL("`users`", result, 1); err == nil {
		t.Fatal("insert SQL accepted an invalid row")
	}
}

func TestDatabaseResultInsertSQLSupportsNativeValues(t *testing.T) {
	result := dbclient.Result{
		Columns: []string{"id", "score", "created", "payload", "active", "empty"},
		Rows:    [][]string{{"1", "1.5", "2026-01-02T03:04:05Z", "displayed", "1", ""}},
		Nulls:   [][]bool{{false, false, false, false, false, false}},
		MatchRows: [][]any{{
			int64(1), float32(1.5), time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC),
			[]byte{0, 1, 255}, true, "",
		}},
	}
	statement, err := databaseResultInsertSQL("`items`", result, 0)
	want := "INSERT INTO `items` (`id`, `score`, `created`, `payload`, `active`, `empty`) VALUES (1, 1.5, CONVERT(0x323032362d30312d30325430333a30343a30355a USING utf8mb4), X'0001ff', 1, '');"
	if err != nil || statement != want {
		t.Fatalf("native insert SQL = %q, %v; want %q", statement, err, want)
	}
	for _, value := range []any{math.NaN(), math.Inf(1), struct{}{}} {
		if literal, err := databaseMySQLInsertLiteral(value); err == nil {
			t.Fatalf("insert literal accepted %#v as %q", value, literal)
		}
	}
}

func TestDatabaseRowWritesRejectAmbiguousOrInvalidResults(t *testing.T) {
	result := dbclient.Result{Columns: []string{"id", "id"}, Rows: [][]string{{"1", "2"}}}
	fields := []databaseEditField{
		{column: "id", value: *text.NewEditor("3")},
		{column: "id", value: *text.NewEditor("2")},
	}
	if _, _, _, err := databaseUpdateStatement("`users`", result, 0, fields, -1); err == nil {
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

// TestDatabaseDelimitedRoundtripFidelity exports a result holding the classic
// loss cases and re-imports it through the matching parser: NULL and the empty
// string must stay distinct, control characters must come back, and the formula
// guard must unguard only what export wrote.
func TestDatabaseDelimitedRoundtripFidelity(t *testing.T) {
	result := dbclient.Result{
		Columns: []string{"value"},
		Rows: [][]string{
			{"plain"},
			{""},
			{`\N`},
			{"with\ttab"},
			{"line1\nline2"},
			{"cr\r"},
			{"=SUM(A1)"},
			{"-1"},
			{"+cmd"},
			{"@x"},
			{"has,comma"},
			{`has"quote`},
			{"'quoted"},
			{"'=guard"},
		},
		Nulls: [][]bool{{false}, {true}, {false}, {false}, {false}, {false}, {false}, {false}, {false}, {false}, {false}, {false}, {false}, {false}},
	}
	// nil 为 SQL NULL；导出侧 NULL 写 \N、守卫字符值加前导引号，导入侧对称还原。
	wantRows := [][]any{
		{"plain"},
		{nil},
		{`\N`},
		{"with\ttab"},
		{"line1\nline2"},
		{"cr\r"},
		{"=SUM(A1)"},
		{"-1"},
		{"+cmd"},
		{"@x"},
		{"has,comma"},
		{`has"quote`},
		{"'quoted"},
		{"'=guard"},
	}
	for name, path := range map[string]func(t *testing.T) (databaseImportData, error){
		"csv": func(t *testing.T) (databaseImportData, error) {
			data, err := databaseResultCSV(result)
			if err != nil {
				t.Fatal(err)
			}
			return parseDatabaseCSVImport(data)
		},
		"tsv": func(t *testing.T) (databaseImportData, error) {
			data, err := databaseResultTSVExport(result)
			if err != nil {
				t.Fatal(err)
			}
			return parseDatabaseTSVImport(data)
		},
	} {
		t.Run(name, func(t *testing.T) {
			imported, err := path(t)
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(imported.columns, result.Columns) {
				t.Fatalf("columns = %#v", imported.columns)
			}
			if !reflect.DeepEqual(imported.rows, wantRows) {
				t.Fatalf("rows = %#v; want %#v", imported.rows, wantRows)
			}
		})
	}
}

func TestDatabaseCSVImportPreservesValuesAndAppliesLimits(t *testing.T) {
	data, err := parseDatabaseCSVImport([]byte("\ufeffid,name,note\n1,Alice,\n2,\"Bob, Jr.\",\\N\n3,'=1+1,'quoted\n"))
	want := databaseImportData{
		columns: []string{"id", "name", "note"},
		rows:    [][]any{{"1", "Alice", ""}, {"2", "Bob, Jr.", nil}, {"3", "=1+1", "'quoted"}},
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

func TestDatabaseImportValidatesFileTypeSizeAndSourceColumns(t *testing.T) {
	directory := t.TempDir()
	csvPath := filepath.Join(directory, "rows.csv")
	if err := os.WriteFile(csvPath, []byte("id,name\n1,Alice\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	data, err := parseDatabaseImport(csvPath)
	if err != nil || len(data.rows) != 1 {
		t.Fatalf("file import = %#v, %v", data, err)
	}
	for _, columns := range [][]string{{"id", "id"}, {""}, nil} {
		if err := validateDatabaseImportTargetColumns(columns); err == nil {
			t.Fatalf("import accepted invalid target columns %#v", columns)
		}
	}
	duplicatePath := filepath.Join(directory, "duplicate.csv")
	if err := os.WriteFile(duplicatePath, []byte("id,id\n1,2\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := parseDatabaseImport(duplicatePath); err == nil {
		t.Fatal("import accepted duplicate source columns")
	}
	unsupported := filepath.Join(directory, "rows.txt")
	if err := os.WriteFile(unsupported, []byte("id\n1\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := parseDatabaseImport(unsupported); err == nil {
		t.Fatal("import accepted an unsupported file extension")
	}
	oversized := filepath.Join(directory, "large.csv")
	if err := os.WriteFile(oversized, make([]byte, databaseImportMaxBytes+1), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := parseDatabaseImport(oversized); err == nil {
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
		state.options.Post = func(fn func()) { application.Delivery().Post(fn) }
		client := &fakeDatabaseClient{kind: dbclient.Redis, result: dbclient.Result{
			Columns: []string{"Key", "Type", "TTL", "Value"}, Rows: [][]string{{"", "string", "-1", "value"}},
		}}
		client.onExec = func(statement string) dbclient.Result {
			if statement == `DEL ""` {
				return dbclient.Result{Affected: 0}
			}
			return dbclient.Result{}
		}
		client.onQuery = func(statement string) dbclient.Result {
			if strings.HasPrefix(statement, "SCAN ") {
				return dbclient.Result{Columns: []string{"Cursor", "Key"}, Cursor: "0"}
			}
			// EVAL 汇总：空结果会让汇总降级，不影响删除断言。
			return dbclient.Result{}
		}
		w := &databaseWindow{
			owner: state, profile: databaseProfile{ID: "database_redis", Name: "Local", Kind: dbclient.Redis},
			client: client, ctx: context.Background(), cancel: func() {}, result: client.result, resultColumns: slices.Clone(client.result.Columns),
		}
		w.queryField.Bind(&w.query)
		w.rows.rows = &w.result.Rows
		w.rebuildResultColumns()
		seedRedisSelection(t, w, "string")
		w.table.Select(0)
		window, err := application.OpenContentWindow(w.config(), nil)
		if err != nil {
			t.Fatal(err)
		}
		w.window = window
		state.database.windows = append(state.database.windows, w)
		defer w.close()
		config := host.windows[0].config
		driver := nativeWindowDriver(t, config)
		if err := driver.Paint(); err != nil {
			t.Fatal(err)
		}
		driverClick(t, driver, hitOf(t, driver, hitDatabaseWindowDelete))
		host.until(t, func() bool { return w.confirmQuery && w.pendingWrite != nil })
		driverClick(t, driver, hitOf(t, driver, hitDatabaseWindowConfirm))
		host.until(t, func() bool { return !w.running && len(client.execs) >= 1 })
		if !reflect.DeepEqual(client.execs[:1], []string{`DEL ""`}) {
			t.Fatalf("Redis delete calls = %#v", client.execs)
		}
		// 删除成功后刷新键空间会写入一条 SCAN 历史，这里只校验删除本身没有失败。
		if w.resultError != "" {
			t.Fatalf("Redis delete error %q, history %+v", w.resultError, state.database.history)
		}
	})
}

func TestDatabaseNativeWindowDoubleClickEditsSelectedRow(t *testing.T) {
	withRemoteWindowApplication(t, func(application *app.Application, host *remoteWindowHost) {
		state := newTestState(t, testOptions(t))
		state.options.Post = func(fn func()) { application.Delivery().Post(fn) }
		client := &fakeDatabaseClient{kind: dbclient.MySQL, result: dbclient.Result{
			Columns: []string{"id", "name"}, Rows: [][]string{{"1", "Ada"}, {"2", "Grace"}}, Nulls: [][]bool{{false, false}, {false, false}},
		}}
		w := &databaseWindow{
			owner: state, profile: databaseProfile{ID: "database_double_click", Name: "Local", Kind: dbclient.MySQL},
			client: client, ctx: context.Background(), cancel: func() {}, browseDatabase: "app", browseTable: "users",
			result: client.result, resultColumns: slices.Clone(client.result.Columns), resultFromBrowser: true,
			browserTab: databaseBrowserData, inspectorHidden: true,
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
		if err := driver.Paint(); err != nil {
			t.Fatal(err)
		}
		cell, ok := w.table.CellRect(1, 2)
		if !ok {
			t.Fatal("name cell of row 1 was not painted")
		}
		x, y := cell.X+cell.Width/2, cell.Y+cell.Height/2
		if err := driver.Click(x, y); err != nil {
			t.Fatal(err)
		}
		if w.table.Selected() != 1 || w.editDialog {
			t.Fatalf("single click state: selected=%d dialog=%v", w.table.Selected(), w.editDialog)
		}
		if err := driver.DoubleClick(x, y); err != nil {
			t.Fatal(err)
		}
		host.until(t, func() bool { return w.editDialog })
		if w.editRow != 1 || w.inserting || w.editingCell != 0 || len(w.editFields) != 1 ||
			w.editFields[0].column != "name" || w.editFields[0].value.String() != "Grace" {
			t.Fatalf("double-click cell editor state: row=%d inserting=%v editingCell=%d fields=%#v", w.editRow, w.inserting, w.editingCell, w.editFields)
		}
		if err := driver.Paint(); err != nil {
			t.Fatal(err)
		}
		for _, problem := range databaseLayoutProblems(driver.Snapshot()) {
			t.Errorf("double-click editor layout: %s %q %s at %+v", problem.Kind, problem.Text, problem.Detail, problem.Bounds)
		}
		driverClick(t, driver, hitOf(t, driver, hitDatabaseWindowCancel))
		if w.editDialog || w.editFields != nil || len(client.execs) != 0 || len(state.database.history) != 0 {
			t.Fatalf("cancelled edit left state: dialog=%v fields=%v writes=%v history=%v", w.editDialog, w.editFields, client.execs, state.database.history)
		}
	})
}

func TestDatabaseNativeWindowCellClickShowsInspector(t *testing.T) {
	withRemoteWindowApplication(t, func(application *app.Application, host *remoteWindowHost) {
		state := newTestState(t, testOptions(t))
		state.options.Post = func(fn func()) { application.Delivery().Post(fn) }
		client := &fakeDatabaseClient{kind: dbclient.MySQL, result: dbclient.Result{
			Columns: []string{"id", "name"}, Rows: [][]string{{"1", "Ada"}, {"2", "Grace"}}, Nulls: [][]bool{{false, false}, {false, false}},
		}}
		w := &databaseWindow{
			owner: state, profile: databaseProfile{ID: "database_inspector", Name: "Local", Kind: dbclient.MySQL},
			client: client, ctx: context.Background(), cancel: func() {}, browseDatabase: "app", browseTable: "users",
			result: client.result, resultColumns: slices.Clone(client.result.Columns), resultFromBrowser: true,
			browserTab: databaseBrowserData, dataPanel: databasePanelNone, inspectorHidden: true,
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
		if err := driver.Paint(); err != nil {
			t.Fatal(err)
		}
		if !w.inspectorHidden {
			t.Fatal("inspector should start hidden")
		}
		name, ok := w.table.CellRect(1, 2)
		if !ok {
			t.Fatal("name cell of row 1 was not painted")
		}
		x, y := name.X+name.Width/2, name.Y+name.Height/2
		if err := driver.Click(x, y); err != nil {
			t.Fatal(err)
		}
		if w.inspectorHidden {
			t.Fatalf("clicking a cell should reveal the inspector")
		}
		if w.previewRow != 1 {
			t.Fatalf("previewRow = %d, want 1", w.previewRow)
		}
		if w.previewColumn != 1 || w.previewColumnName() != "name" {
			t.Fatalf("previewColumn = %d (%q), want 1 (name)", w.previewColumn, w.previewColumnName())
		}
		if err := driver.Paint(); err != nil {
			t.Fatal(err)
		}
		for _, problem := range databaseLayoutProblems(driver.Snapshot()) {
			t.Errorf("inspector layout: %s %q %s at %+v", problem.Kind, problem.Text, problem.Detail, problem.Bounds)
		}
	})
}

func TestDatabaseNativeWindowImportsSelectedFileAfterConfirmation(t *testing.T) {
	withRemoteWindowApplication(t, func(application *app.Application, host *remoteWindowHost) {
		state := newTestState(t, testOptions(t))
		state.options.Post = func(fn func()) { application.Delivery().Post(fn) }
		client := &fakeDatabaseClient{kind: dbclient.MySQL, result: dbclient.Result{
			Columns: []string{"id", "name"}, Rows: [][]string{{"1", "old"}}, Nulls: [][]bool{{false, false}}, Affected: 1,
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
		state.database.windows = append(state.database.windows, w)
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
		host.until(t, func() bool { return w.importDialog != nil })
		if err := driver.Paint(); err != nil {
			t.Fatal(err)
		}
		hitOf(t, driver, hitDatabaseWindowImportColumn.At(0))
		for _, problem := range databaseLayoutProblems(driver.Snapshot()) {
			t.Errorf("import mapping layout: %s %q %s at %+v", problem.Kind, problem.Text, problem.Detail, problem.Bounds)
		}
		driverClick(t, driver, hitOf(t, driver, hitDatabaseWindowCancel))
		host.until(t, func() bool { return w.importDialog == nil })
		if err := driver.QueueOpenFiles([]string{path}, nil); err != nil {
			t.Fatal(err)
		}
		driverClick(t, driver, hitOf(t, driver, hitDatabaseWindowImport))
		host.until(t, func() bool { return w.importDialog != nil })
		if err := driver.Paint(); err != nil {
			t.Fatal(err)
		}
		w.importDialog.mappings[0], w.importDialog.mappings[1] = "", ""
		if err := driver.Paint(); err != nil {
			t.Fatal(err)
		}
		driverClick(t, driver, hitOf(t, driver, hitDatabaseWindowImportNext))
		host.until(t, func() bool { return w.importDialog != nil && w.importDialog.error != "" })
		if w.confirmQuery || w.pendingWrite != nil {
			t.Fatal("invalid mapping entered write confirmation")
		}
		w.importDialog.mappings = []string{"name", "id"}
		if err := driver.Paint(); err != nil {
			t.Fatal(err)
		}
		driverClick(t, driver, hitOf(t, driver, hitDatabaseWindowImportNext))
		host.until(t, func() bool { return w.importDialog != nil && w.importDialog.step == 3 })
		if w.confirmQuery || w.pendingWrite != nil {
			t.Fatal("mapping step entered write confirmation")
		}
		if err := driver.Paint(); err != nil {
			t.Fatal(err)
		}
		for _, problem := range databaseLayoutProblems(driver.Snapshot()) {
			t.Errorf("import preview layout: %s %q %s at %+v", problem.Kind, problem.Text, problem.Detail, problem.Bounds)
		}
		driverClick(t, driver, hitOf(t, driver, hitDatabaseWindowImportNext))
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
		if len(state.database.history) != 0 {
			t.Fatalf("native import leaked into history: %+v", state.database.history)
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
		state.options.Post = func(fn func()) { application.Delivery().Post(fn) }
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
		seedRedisSelection(t, w, "string")
		w.table.Select(0)
		window, err := application.OpenContentWindow(w.config(), nil)
		if err != nil {
			t.Fatal(err)
		}
		w.window = window
		state.database.windows = append(state.database.windows, w)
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
		if !reflect.DeepEqual(client.queries, wantQueries) || len(state.database.history) != 0 {
			t.Fatalf("Redis edit refresh = %#v, history = %+v", client.queries, state.database.history)
		}
		if got := databaseResultCell(w.result, 0, 3); got != "new" {
			t.Fatalf("refreshed Redis value = %q; want new", got)
		}
	})
}

func TestDatabaseNativeWindowEditsResultThroughRealInputPath(t *testing.T) {
	withRemoteWindowApplication(t, func(application *app.Application, host *remoteWindowHost) {
		state := newTestState(t, testOptions(t))
		state.options.Post = func(fn func()) { application.Delivery().Post(fn) }
		client := &fakeDatabaseClient{kind: dbclient.MySQL, result: dbclient.Result{
			Columns: []string{"id", "name"}, Rows: [][]string{{"1", "old"}}, Nulls: [][]bool{{false, false}}, Affected: 1,
		}}
		w := &databaseWindow{
			owner: state, profile: databaseProfile{ID: "database_native_edit", Name: "Local", Kind: dbclient.MySQL},
			client: client, ctx: context.Background(), cancel: func() {}, browseDatabase: "app", browseTable: "users",
			result: client.result, resultColumns: slices.Clone(client.result.Columns),
			sorts: []databaseSortSpec{{column: "id"}}, appliedSorts: []databaseSortSpec{{column: "id"}},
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
		state.database.windows = append(state.database.windows, w)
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
		if !reflect.DeepEqual(client.queries, []string{"SELECT COUNT(*) FROM `app`.`users`", "SELECT * FROM `app`.`users` ORDER BY `id` ASC LIMIT 11 OFFSET 0", "SHOW INDEX FROM `app`.`users`"}) || len(state.database.history) != 0 {
			t.Fatalf("native edit refresh=%#v history=%+v", client.queries, state.database.history)
		}
	})
}
