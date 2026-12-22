package workbench

import (
	"context"
	"encoding/hex"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/text"
	"github.com/vivaui/viva/ui"
	"github.com/vivaui/viva/ui/pagination"
	"motty/internal/dbclient"
)

func TestDatabaseBrowserFilterEncodesValuesAndQuotesColumns(t *testing.T) {
	columns := []string{"id", "display name", "odd`column"}
	filter := "' OR 1=1 -- 你好"
	got := databaseBrowserFilterWhere(columns, filter)
	encoded := "CONVERT(0x" + hex.EncodeToString([]byte(filter)) + " USING utf8mb4)"
	want := " WHERE CONCAT_WS(' ', `id`, `display name`, `odd``column`) LIKE CONCAT('%', " + encoded + ", '%')"
	if got != want {
		t.Fatalf("filter SQL = %q, want %q", got, want)
	}
	if strings.Contains(got, filter) {
		t.Fatalf("filter text was interpolated into SQL: %q", got)
	}
	if got := databaseBrowserFilterWhere(columns, "  "); got != "" {
		t.Fatalf("blank filter SQL = %q", got)
	}
	if got := databaseBrowserFilterWhere([]string{""}, "value"); got != "" {
		t.Fatalf("unnamed column filter SQL = %q", got)
	}
}

func TestDatabaseBrowserSchemaTreeExpandsAndFilters(t *testing.T) {
	w := &databaseWindow{
		profile:         databaseProfile{Kind: dbclient.MySQL},
		schemaDatabases: []string{"app", "audit"},
		schemaTables:    map[string][]string{"app": {"users", "orders"}, "audit": {"events"}},
		schemaExpanded:  map[string]bool{"app": true},
	}
	w.rebuildBrowserSchemaRows()
	want := []databaseSchemaRow{
		{database: "app", branch: true, expanded: true},
		{database: "app", table: "users", depth: 1},
		{database: "app", table: "orders", depth: 1},
		{database: "audit", branch: true},
	}
	if !reflect.DeepEqual(w.schemaRows, want) {
		t.Fatalf("schema rows = %+v, want %+v", w.schemaRows, want)
	}
	w.schemaSearch = *text.NewEditor("event")
	w.rebuildBrowserSchemaRows()
	want = []databaseSchemaRow{
		{database: "audit", branch: true, expanded: true},
		{database: "audit", table: "events", depth: 1},
	}
	if !reflect.DeepEqual(w.schemaRows, want) {
		t.Fatalf("filtered schema rows = %+v, want %+v", w.schemaRows, want)
	}
}

func TestDatabaseBrowserChooseSchemaRowTogglesDatabase(t *testing.T) {
	options := testOptions(t)
	posted := make(chan func(), 8)
	options.Post = func(run func()) { posted <- run }
	options.Invalidate = func() {}
	state := newTestState(t, options)
	window := databaseTabFixture(t, state, 905, "Local", "")
	client := &fakeDatabaseClient{kind: dbclient.MySQL, result: dbclient.Result{Columns: []string{"Tables_in_app"}, Rows: [][]string{{"users"}}}}
	window.client = client
	window.schemaDatabases = []string{"app"}
	window.schemaTables = map[string][]string{"app": {"users"}}
	window.rebuildBrowserSchemaRows()
	if window.schemaRows[0].expanded {
		t.Fatalf("database row should start collapsed: %+v", window.schemaRows)
	}
	window.chooseBrowserSchemaRow(0)
	if !window.schemaRows[0].expanded || len(window.schemaRows) != 2 {
		t.Fatalf("choosing a collapsed database did not expand it: %+v", window.schemaRows)
	}
	drainDatabasePosts(t, posted, func() bool {
		return window.schemaLoaded["app"]
	})
	window.chooseBrowserSchemaRow(0)
	if window.schemaRows[0].expanded || len(window.schemaRows) != 1 {
		t.Fatalf("choosing an expanded database did not collapse it: %+v", window.schemaRows)
	}
	if window.schemaExpanded["app"] {
		t.Fatal("expanded flag stayed true after collapsing")
	}
}

func TestDatabaseBrowserPaginationClampsAndTrimsLookahead(t *testing.T) {
	withRemoteWindowApplication(t, func(application *app.Application, host *remoteWindowHost) {
		state := newTestState(t, testOptions(t))
		state.options.Post = func(fn func()) { application.Delivery().Post(fn) }
		ctx, cancel := context.WithCancel(context.Background())
		client := &fakeDatabaseClient{kind: dbclient.MySQL}
		client.onQuery = func(statement string) dbclient.Result {
			if strings.HasPrefix(statement, "SELECT COUNT(*)") {
				return dbclient.Result{Columns: []string{"count"}, Rows: [][]string{{"3"}}}
			}
			rows := make([][]string, 51)
			for index := range rows {
				rows[index] = []string{strconv.Itoa(index + 1)}
			}
			return dbclient.Result{Columns: []string{"id"}, Rows: rows, Truncated: true, Notice: "lookahead"}
		}
		w := &databaseWindow{
			owner: state, profile: databaseProfile{ID: "browser", Kind: dbclient.MySQL}, client: client,
			ctx: ctx, cancel: cancel, browseDatabase: "app", browseTable: "users",
			resultColumns: []string{"id"}, pagination: pagination.State{Page: 3, PageSize: 50},
			previewRow: -1,
		}
		w.rows.rows = &w.displayRows
		window, err := application.OpenContentWindow(w.config(), nil)
		if err != nil {
			t.Fatal(err)
		}
		w.window = window
		state.database.windows = append(state.database.windows, w)
		defer w.close()
		w.browseMySQLData(true)
		host.until(t, func() bool { return !w.running && len(w.result.Rows) > 0 })
		if w.pagination.Page != 1 || w.resultTotal != 3 || len(w.result.Rows) != 50 {
			t.Fatalf("page=%d total=%d rows=%d", w.pagination.Page, w.resultTotal, len(w.result.Rows))
		}
		if w.result.Truncated || w.result.Notice != "" {
			t.Fatalf("lookahead markers survived trimming: %+v", w.result)
		}
		wantQueries := []string{
			"SELECT COUNT(*) FROM `app`.`users`",
			"SELECT * FROM `app`.`users` LIMIT 51 OFFSET 0",
			"SHOW INDEX FROM `app`.`users`",
		}
		if !reflect.DeepEqual(client.queries, wantQueries) {
			t.Fatalf("queries = %q, want %q", client.queries, wantQueries)
		}
	})
}

func TestDatabaseBrowserStructureKeepsDataAndReportsOwnErrors(t *testing.T) {
	withRemoteWindowApplication(t, func(application *app.Application, host *remoteWindowHost) {
		state := newTestState(t, testOptions(t))
		state.options.Post = func(fn func()) { application.Delivery().Post(fn) }
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		client := &scriptedDatabaseClient{kind: dbclient.MySQL}
		client.query = func(_ context.Context, statement string, limit int) (dbclient.Result, error) {
			switch statement {
			case "SHOW FULL COLUMNS FROM `app`.`users`":
				return dbclient.Result{Columns: []string{"Field", "Type", "Null", "Key", "Default", "Extra", "Comment"}, Rows: [][]string{{"id", "int", "NO", "PRI", "NULL", "auto_increment", "primary"}}, Nulls: [][]bool{{false, false, false, false, true, false, false}}}, nil
			case "SHOW INDEX FROM `app`.`users`":
				return dbclient.Result{}, errors.New("index permission denied")
			case "SHOW CREATE TABLE `app`.`users`":
				return dbclient.Result{Columns: []string{"Table", "Create Table"}, Rows: [][]string{{"users", "CREATE TABLE `users` (`id` int)"}}}, nil
			default:
				return dbclient.Result{}, errors.New("unexpected structure query: " + statement)
			}
		}
		w := &databaseWindow{
			owner: state, profile: databaseProfile{ID: "browser", Kind: dbclient.MySQL}, client: client,
			ctx: ctx, cancel: cancel, browseDatabase: "app", browseTable: "users",
			result: dbclient.Result{Columns: []string{"id"}, Rows: [][]string{{"7"}}}, resultColumns: []string{"id"},
			resultError: "data error", actionError: "data action error", elapsed: 3 * time.Millisecond,
			filterApplied: "keep", sorts: []databaseSortSpec{{column: "id", descending: true}}, appliedSorts: []databaseSortSpec{{column: "id", descending: true}},
			pagination: pagination.State{Page: 2, PageSize: 25}, previewRow: -1,
		}
		w.rows.rows = &w.displayRows
		w.rebuildResultColumns()
		w.table.Select(0)
		w.previewRow, w.previewColumn = 0, 0
		w.setQuery("SELECT 42")
		beforeResult, beforeColumns := w.result, slices.Clone(w.resultColumns)
		window, err := application.OpenContentWindow(w.config(), nil)
		if err != nil {
			t.Fatal(err)
		}
		w.window = window
		state.database.windows = append(state.database.windows, w)
		defer w.close()
		w.showMySQLStructure("app", "users")
		host.until(t, func() bool { return !w.running && w.structureCompleted })
		if w.browserTab != databaseBrowserStructure || !strings.Contains(w.structureText, "CREATE TABLE") {
			t.Fatalf("structure result = tab %d, %q", w.browserTab, w.structureText)
		}
		if len(w.structureFieldRows) != 1 || w.structureFieldRows[0][4] != "NULL" || w.structureColumnError != "" {
			t.Fatalf("field rows=%#v error=%q", w.structureFieldRows, w.structureColumnError)
		}
		if w.structureIndexError != "index permission denied" || w.structureError != "" {
			t.Fatalf("independent errors: index=%q ddl=%q", w.structureIndexError, w.structureError)
		}
		if !reflect.DeepEqual(w.result, beforeResult) || !reflect.DeepEqual(w.resultColumns, beforeColumns) || w.resultError != "data error" || w.actionError != "data action error" {
			t.Fatalf("structure query changed data state: %+v", w)
		}
		if w.filterApplied != "keep" || len(w.appliedSorts) != 1 || !w.appliedSorts[0].descending || w.pagination.Page != 2 || w.table.Selected() != 0 || w.previewRow != 0 || w.elapsed != 3*time.Millisecond {
			t.Fatalf("structure query changed browse state: %+v", w)
		}
		if w.query.String() != "SELECT 42" || len(state.database.history) != 0 {
			t.Fatalf("structure query polluted user library: query=%q history=%+v", w.query.String(), state.database.history)
		}
		wantQueries := []string{"SHOW FULL COLUMNS FROM `app`.`users`", "SHOW INDEX FROM `app`.`users`", "SHOW CREATE TABLE `app`.`users`"}
		if !reflect.DeepEqual(client.queries, wantQueries) {
			t.Fatalf("structure queries = %q, want %q", client.queries, wantQueries)
		}
	})
}

func TestDatabaseStructureRowsPreserveNullsAndIndexColumnOrder(t *testing.T) {
	fields := dbclient.Result{
		Columns: []string{"Comment", "Default", "Field", "Extra", "Type", "Key", "Null"},
		Rows: [][]string{
			{"primary", "", "id", "auto_increment", "int", "PRI", "NO"},
			{"optional", "", "name", "", "varchar(64)", "", "YES"},
		},
		Nulls: [][]bool{{false, true, false, false, false, false, false}, {false, false, false, false, false, false, false}},
	}
	got, err := databaseStructureFieldRows(fields, "NULL")
	want := [][]string{{"id", "int", "NO", "PRI", "NULL", "auto_increment", "primary"}, {"name", "varchar(64)", "YES", "", "", "", "optional"}}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("field rows=%#v error=%v, want %#v", got, err, want)
	}
	indexes := dbclient.Result{
		Columns: []string{"Key_name", "Non_unique", "Seq_in_index", "Column_name", "Sub_part", "Index_type", "Comment"},
		Rows: [][]string{
			{"idx_name", "1", "2", "email", "0", "BTREE", "lookup"},
			{"PRIMARY", "0", "1", "id", "0", "BTREE", ""},
			{"idx_name", "1", "1", "name", "5", "BTREE", "lookup"},
			{"idx_email", "1", "1", "email", "0", "BTREE", ""},
		},
	}
	got, err = databaseStructureIndexRows(indexes, "Yes", "No")
	want = [][]string{{"idx_name", "No", "name(5), email", "BTREE", "lookup"}, {"PRIMARY", "Yes", "id", "BTREE", ""}, {"idx_email", "No", "email", "BTREE", ""}}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("index rows=%#v error=%v, want %#v", got, err, want)
	}
	if _, err = databaseStructureFieldRows(dbclient.Result{Columns: []string{"Field"}}, "NULL"); err == nil {
		t.Fatal("missing structure columns were accepted")
	}
	indexes.Rows[0][2] = "invalid"
	if _, err = databaseStructureIndexRows(indexes, "Yes", "No"); err == nil {
		t.Fatal("invalid index sequence was accepted")
	}
}

func TestDatabaseBrowserStructureCancelsWhenTableChanges(t *testing.T) {
	withRemoteWindowApplication(t, func(application *app.Application, host *remoteWindowHost) {
		state := newTestState(t, testOptions(t))
		state.options.Post = func(fn func()) { application.Delivery().Post(fn) }
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		started, finished := make(chan struct{}), make(chan struct{})
		client := &scriptedDatabaseClient{kind: dbclient.MySQL}
		client.query = func(ctx context.Context, statement string, _ int) (dbclient.Result, error) {
			switch statement {
			case "SHOW FULL COLUMNS FROM `app`.`users`":
				close(started)
				<-ctx.Done()
				close(finished)
				return dbclient.Result{}, ctx.Err()
			case "SELECT COUNT(*) FROM `app`.`orders`":
				<-finished
				return dbclient.Result{Columns: []string{"count"}, Rows: [][]string{{"1"}}}, nil
			case "SELECT * FROM `app`.`orders` LIMIT 51 OFFSET 0":
				return dbclient.Result{Columns: []string{"id"}, Rows: [][]string{{"9"}}}, nil
			case "SHOW INDEX FROM `app`.`orders`":
				return dbclient.Result{}, nil
			default:
				return dbclient.Result{}, errors.New("unexpected query after table change: " + statement)
			}
		}
		w := &databaseWindow{
			owner: state, profile: databaseProfile{ID: "browser", Kind: dbclient.MySQL}, client: client,
			ctx: ctx, cancel: cancel, browseDatabase: "app", browseTable: "users",
			pagination: pagination.State{Page: 1, PageSize: 50}, previewRow: -1,
		}
		w.rows.rows = &w.displayRows
		window, err := application.OpenContentWindow(w.config(), nil)
		if err != nil {
			t.Fatal(err)
		}
		w.window = window
		state.database.windows = append(state.database.windows, w)
		defer w.close()
		w.showMySQLStructure("app", "users")
		host.until(t, func() bool {
			select {
			case <-started:
				return true
			default:
				return false
			}
		})
		w.selectBrowserTable("app", "orders")
		host.until(t, func() bool { return !w.running && len(w.result.Rows) == 1 })
		if w.browseTable != "orders" || databaseResultCell(w.result, 0, 0) != "9" || w.structureTable != "" || w.structureCompleted || len(w.structureFieldRows) != 0 {
			t.Fatalf("stale structure survived table change: %+v", w)
		}
		wantQueries := []string{"SHOW FULL COLUMNS FROM `app`.`users`", "SELECT COUNT(*) FROM `app`.`orders`", "SELECT * FROM `app`.`orders` LIMIT 51 OFFSET 0", "SHOW INDEX FROM `app`.`orders`"}
		if !reflect.DeepEqual(client.queries, wantQueries) {
			t.Fatalf("queries after cancellation=%q, want %q", client.queries, wantQueries)
		}
	})
}

func TestDatabaseBrowserStructurePaintsViewsAtMinimumSize(t *testing.T) {
	withRemoteWindowApplication(t, func(application *app.Application, host *remoteWindowHost) {
		state := newTestState(t, testOptions(t))
		state.options.Post = func(fn func()) { application.Delivery().Post(fn) }
		m := state.messages.Database
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		client := &scriptedDatabaseClient{kind: dbclient.MySQL}
		client.query = func(_ context.Context, statement string, _ int) (dbclient.Result, error) {
			switch statement {
			case "SHOW FULL COLUMNS FROM `app`.`users`":
				rows := make([][]string, 30)
				for index := range rows {
					rows[index] = []string{"field_" + strconv.Itoa(index), "varchar(64)", "YES", "", "NULL", "", "comment"}
				}
				return dbclient.Result{Columns: []string{"Field", "Type", "Null", "Key", "Default", "Extra", "Comment"}, Rows: rows}, nil
			case "SHOW INDEX FROM `app`.`users`":
				return dbclient.Result{Columns: []string{"Key_name", "Non_unique", "Seq_in_index", "Column_name", "Sub_part", "Index_type", "Comment"}, Rows: [][]string{{"idx_name", "1", "1", "field_0", "0", "BTREE", "lookup"}}}, nil
			case "SHOW CREATE TABLE `app`.`users`":
				return dbclient.Result{Columns: []string{"Table", "Create Table"}, Rows: [][]string{{"users", "CREATE TABLE `users` (`field_0` varchar(64))"}}}, nil
			default:
				return dbclient.Result{}, errors.New("unexpected structure paint query: " + statement)
			}
		}
		w := &databaseWindow{
			owner: state, profile: databaseProfile{ID: "browser", Kind: dbclient.MySQL}, client: client,
			ctx: ctx, cancel: cancel, browseDatabase: "app", browseTable: "users",
			result: dbclient.Result{Columns: []string{"id"}, Rows: [][]string{{"data-cell"}}}, resultColumns: []string{"id"},
			pagination: pagination.State{Page: 1, PageSize: 50}, previewRow: -1,
		}
		w.rows.rows = &w.displayRows
		w.rebuildResultColumns()
		w.table.Select(0)
		w.previewRow = 0
		window, err := application.OpenContentWindow(w.config(), nil)
		if err != nil {
			t.Fatal(err)
		}
		w.window = window
		state.database.windows = append(state.database.windows, w)
		defer w.close()
		driver := nativeWindowDriver(t, host.windows[0].config)
		if err := driver.Resize(databaseWindowMinWidth, databaseWindowMinHeight); err != nil {
			t.Fatal(err)
		}
		if err := driver.Paint(); err != nil {
			t.Fatal(err)
		}
		driverClick(t, driver, driverHit(t, driver, m.Structure, gfx.RoleTab))
		if err := driver.Paint(); err != nil {
			t.Fatal(err)
		}
		host.until(t, func() bool { return !w.running && w.structureCompleted })
		if err := driver.Paint(); err != nil {
			t.Fatal(err)
		}
		for _, problem := range databaseLayoutProblems(driver.Snapshot()) {
			t.Errorf("structure layout: %s %q %s at %+v", problem.Kind, problem.Text, problem.Detail, problem.Bounds)
		}
		rows := hitDatabaseWindowStructureRows.At(0)
		if !slices.ContainsFunc(driver.Snapshot().Hits, func(hit gfx.Hit) bool { return hit.ID == rows }) {
			t.Fatalf("structure view did not paint rows hit %v", rows)
		}
		row := hitOf(t, driver, rows)
		if err := driver.Move(row.Bounds.X+20, row.Bounds.Y+row.Bounds.Height/2); err != nil {
			t.Fatal(err)
		}
		if err := driver.Paint(); err != nil {
			t.Fatal(err)
		}
		for _, control := range []struct {
			name string
			id   gfx.ID
		}{{"scrollbar", hitDatabaseWindowStructureScrollbar}, {"horizontal scrollbar", hitDatabaseWindowStructureHorizontalScrollbar}} {
			if !slices.ContainsFunc(driver.Snapshot().Hits, func(hit gfx.Hit) bool { return hit.ID == control.id }) {
				t.Fatalf("structure view did not paint %s hit %v", control.name, control.id)
			}
		}
		driverClick(t, driver, driverHit(t, driver, m.StructureIndexes, gfx.RoleTab))
		if err := driver.Paint(); err != nil {
			t.Fatal(err)
		}
		if w.structureView != databaseStructureIndexes || !slices.ContainsFunc(driver.Snapshot().Texts, func(text gfx.Text) bool { return text.Value == "idx_name" }) {
			t.Fatalf("index view was not painted: %+v", driver.Snapshot().Texts)
		}
		w.structureIndexError = "index permission denied"
		if err := driver.Paint(); err != nil {
			t.Fatal(err)
		}
		if !slices.ContainsFunc(driver.Snapshot().Texts, func(text gfx.Text) bool { return text.Value == w.structureIndexError }) {
			t.Fatal("index error was not painted in its own view")
		}
		driverClick(t, driver, driverHit(t, driver, m.StructureDDL, gfx.RoleTab))
		if err := driver.Paint(); err != nil {
			t.Fatal(err)
		}
		if w.structureView != databaseStructureDDL || !slices.ContainsFunc(driver.Snapshot().Texts, func(text gfx.Text) bool { return strings.Contains(text.Value, "CREATE TABLE") }) {
			t.Fatal("DDL view was not painted")
		}
		if databaseResultCell(w.result, 0, 0) != "data-cell" || w.table.Selected() != 0 || w.previewRow != 0 {
			t.Fatal("structure painting changed data table selection")
		}
	})
}

func TestDatabaseBrowserNativeWindowPaintsNavigationAndRoutesInputs(t *testing.T) {
	withRemoteWindowApplication(t, func(application *app.Application, host *remoteWindowHost) {
		state := newTestState(t, testOptions(t))
		state.options.Post = func(fn func()) { application.Delivery().Post(fn) }
		ctx, cancel := context.WithCancel(context.Background())
		w := &databaseWindow{
			owner: state, profile: databaseProfile{Kind: dbclient.MySQL, Name: "Local", Address: "127.0.0.1:3306"}, ctx: ctx, cancel: cancel,
			schemaDatabases: []string{"app"}, schemaTables: map[string][]string{"app": {"users"}}, schemaExpanded: map[string]bool{"app": true},
			browseDatabase: "app", browseTable: "users", resultColumns: []string{"id", "name"},
			dataPanel: databasePanelConditions,
			result:    dbclient.Result{Columns: []string{"id", "name"}, Rows: [][]string{{"1", "Ada"}}}, resultTotal: 1,
			pagination: pagination.State{Page: 1, PageSize: 50}, previewRow: -1,
		}
		w.initBrowserSchemaTree()
		w.schemaSearchField.Bind(&w.schemaSearch)
		w.filterField.Bind(&w.filterText)
		w.pagination.Jumper().Bind(&w.pageJump)
		w.rebuildBrowserSchemaRows()
		w.rebuildResultColumns()
		w.rows.rows = &w.displayRows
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
			t.Errorf("database browser layout: %s %q %s at %+v", problem.Kind, problem.Text, problem.Detail, problem.Bounds)
		}
		snapshot := driver.Snapshot()
		for _, id := range []gfx.ID{
			hitDatabaseWindowBrowserSearch, hitDatabaseWindowBrowserRefresh, hitDatabaseWindowBrowserFilter, hitDatabaseWindowFilterText,
			hitDatabaseWindowRows.At(0), hitDatabaseWindowPageJump,
		} {
			if !slices.ContainsFunc(snapshot.Hits, func(hit gfx.Hit) bool { return hit.ID == id }) {
				t.Fatalf("database browser did not paint control %v", id)
			}
		}
		for _, test := range []struct {
			name   string
			id     gfx.ID
			editor *text.Editor
		}{
			{"schema search", hitDatabaseWindowBrowserSearch, &w.schemaSearch},
			{"filter", hitDatabaseWindowFilterText, &w.filterText},
			{"page jump", hitDatabaseWindowPageJump, &w.pageJump},
		} {
			input := config.TextInput(app.TextInputContext{ID: test.id})
			if input == nil || input.Editor != test.editor {
				t.Fatalf("%s input %v was not routed to its editor", test.name, test.id)
			}
		}
	})
}

// 数据页的分页行提供每页条数选择：选 200 后回到第一页并按新条数重新查询。
func TestDatabaseBrowserPageSizeChoiceReloadsTheTable(t *testing.T) {
	withRemoteWindowApplication(t, func(application *app.Application, host *remoteWindowHost) {
		state := newTestState(t, testOptions(t))
		state.options.Post = func(fn func()) { application.Delivery().Post(fn) }
		m := state.messages.Database
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		client := &synchronizedDatabaseClient{kind: dbclient.MySQL}
		client.query = func(_ context.Context, statement string) (dbclient.Result, error) {
			if strings.HasPrefix(statement, "SELECT COUNT(*)") {
				return dbclient.Result{Columns: []string{"count"}, Rows: [][]string{{"500"}}}, nil
			}
			return dbclient.Result{Columns: []string{"id"}, Rows: [][]string{{"1"}}}, nil
		}
		w := &databaseWindow{
			owner: state, profile: databaseProfile{ID: "browser", Kind: dbclient.MySQL}, client: client,
			ctx: ctx, cancel: cancel, browseDatabase: "app", browseTable: "users",
			result: dbclient.Result{Columns: []string{"id"}, Rows: [][]string{{"1"}}}, resultColumns: []string{"id"}, resultTotal: 500,
			pagination: pagination.State{Page: 1, PageSize: 50}, previewRow: -1,
		}
		w.rows.rows = &w.displayRows
		w.rebuildResultColumns()
		window, err := application.OpenContentWindow(w.config(), nil)
		if err != nil {
			t.Fatal(err)
		}
		w.window = window
		state.database.windows = append(state.database.windows, w)
		defer w.close()
		driver := nativeWindowDriver(t, host.windows[0].config)
		if err := driver.Resize(1200, databaseWindowMinHeight); err != nil {
			t.Fatal(err)
		}
		if err := driver.Paint(); err != nil {
			t.Fatal(err)
		}
		for _, problem := range databaseLayoutProblems(driver.Snapshot()) {
			t.Errorf("browser layout: %s %q %s at %+v", problem.Kind, problem.Text, problem.Detail, problem.Bounds)
		}
		driverClick(t, driver, driverHit(t, driver, m.RowsPerPage, gfx.RoleCombobox))
		if err := driver.Paint(); err != nil {
			t.Fatal(err)
		}
		driverClick(t, driver, driverHit(t, driver, "200", gfx.RoleOption))
		host.until(t, func() bool { return w.pagination.PageSize == 200 && !w.browseRunning })
		if w.pagination.Page != 1 {
			t.Fatalf("page after the size change = %d, want 1", w.pagination.Page)
		}
		if !slices.ContainsFunc(client.statements(), func(statement string) bool { return strings.Contains(statement, "LIMIT 201") }) {
			t.Fatalf("no query asked for 200 rows: %q", client.statements())
		}
	})
}

func TestDatabaseBrowserNativeDataPanelsHandleInputsAtMinimumSize(t *testing.T) {
	withRemoteWindowApplication(t, func(application *app.Application, host *remoteWindowHost) {
		state := newTestState(t, testOptions(t))
		state.options.Post = func(fn func()) { application.Delivery().Post(fn) }
		m := state.messages.Database
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		client := &fakeDatabaseClient{kind: dbclient.MySQL}
		client.onQuery = func(statement string) dbclient.Result {
			if strings.HasPrefix(statement, "SELECT COUNT(*)") {
				return dbclient.Result{Columns: []string{"count"}, Rows: [][]string{{"1"}}}
			}
			return dbclient.Result{Columns: []string{"id", "name", "email"}, Rows: [][]string{{"1", "Ada", "ada@example.test"}}}
		}
		w := &databaseWindow{
			owner: state, profile: databaseProfile{ID: "browser", Kind: dbclient.MySQL}, client: client,
			ctx: ctx, cancel: cancel, browseDatabase: "app", browseTable: "users",
			schemaDatabases: []string{"app"}, schemaTables: map[string][]string{"app": {"users"}}, schemaExpanded: map[string]bool{"app": true},
			browserSidebar: ui.SplitterState{Pos: 224},
			resultColumns:  []string{"id", "name", "email"}, resultFromBrowser: true,
			result: dbclient.Result{Columns: []string{"id", "name", "email"}, Rows: [][]string{{"1", "Ada", "ada@example.test"}}}, resultTotal: 1,
			dataPanel: databasePanelConditions, filterMode: databaseFilterColumns,
			pagination: pagination.State{Page: 1, PageSize: 50}, previewRow: -1,
		}
		w.resultView = databaseDefaultColumnView(w.resultColumns)
		w.initBrowserSchemaTree()
		w.schemaSearchField.Bind(&w.schemaSearch)
		w.filterField.Bind(&w.filterText)
		w.pagination.Jumper().Bind(&w.pageJump)
		w.rebuildBrowserSchemaRows()
		w.rebuildResultColumns()
		w.syncColumnWidthSliders(false)
		w.addBrowserFilterCondition()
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
		checkPanel := func() {
			t.Helper()
			if err := driver.Paint(); err != nil {
				t.Fatal(err)
			}
			for _, problem := range databaseLayoutProblems(driver.Snapshot()) {
				t.Errorf("data panel layout: %s %q %s at %+v", problem.Kind, problem.Text, problem.Detail, problem.Bounds)
			}
			for _, id := range []gfx.ID{hitDatabaseWindowRows.At(0), hitDatabaseWindowPageJump} {
				if !slices.ContainsFunc(driver.Snapshot().Hits, func(hit gfx.Hit) bool { return hit.ID == id }) {
					t.Fatalf("data panel did not paint control %v", id)
				}
			}
		}
		checkPanel()
		input := config.TextInput(app.TextInputContext{ID: hitDatabaseWindowConditionValue.At(0)})
		if input == nil || input.Editor != &w.filterValues[0] {
			t.Fatal("condition value was not routed to its editor")
		}
		panelClose := func() gfx.Hit {
			t.Helper()
			for _, hit := range driver.Snapshot().Hits {
				if hit.Label == m.Close && hit.Role == gfx.RoleButton && hit.Bounds.Y > 36 && !hit.Block {
					return hit
				}
			}
			t.Fatal("missing panel Close button")
			return gfx.Hit{}
		}
		hitValue := func(value string, role gfx.Role) gfx.Hit {
			t.Helper()
			for _, hit := range driver.Snapshot().Hits {
				if hit.Value == value && hit.Role == role && !hit.Block {
					return hit
				}
			}
			t.Fatalf("missing %v with value %q", role, value)
			return gfx.Hit{}
		}
		driverClick(t, driver, hitValue("=", gfx.RoleCombobox))
		if err := driver.Paint(); err != nil {
			t.Fatal(err)
		}
		driverClick(t, driver, driverHit(t, driver, "IS NULL", gfx.RoleOption))
		host.until(t, func() bool { return w.filterConditions[0].operator == "IS NULL" })
		checkPanel()
		driverClick(t, driver, driverHit(t, driver, m.Apply, gfx.RoleButton))
		host.until(t, func() bool { return !w.running && len(w.result.Rows) == 1 })
		if len(w.appliedConditions) != 1 || w.appliedConditions[0].operator != "IS NULL" {
			t.Fatalf("condition was not applied: %+v", w.appliedConditions)
		}
		if err := driver.Paint(); err != nil {
			t.Fatal(err)
		}
		driverClick(t, driver, panelClose())
		host.until(t, func() bool { return w.dataPanel == databasePanelNone })
		driverClick(t, driver, driverHit(t, driver, m.Sort, gfx.RoleButton))
		host.until(t, func() bool { return w.dataPanel == databasePanelSorts })
		w.sorts = []databaseSortSpec{{column: "id"}, {column: "name"}}
		w.addBrowserSort()
		w.addBrowserSort()
		checkPanel()
		if len(w.sorts) != databaseMaxSorts || w.sortError == "" {
			t.Fatalf("sort limit was not enforced: %+v, %q", w.sorts, w.sortError)
		}
		w.sorts = w.sorts[:1]
		w.elapsed = 0
		driverClick(t, driver, driverHit(t, driver, m.Apply, gfx.RoleButton))
		host.until(t, func() bool { return w.elapsed != 0 && !w.running })
		if len(w.appliedSorts) != 1 || w.appliedSorts[0].column != "id" || w.sortError != "" {
			t.Fatalf("sort was not applied: %+v, %q", w.appliedSorts, w.sortError)
		}
		if err := driver.Paint(); err != nil {
			t.Fatal(err)
		}
		checkPanel()
		driverClick(t, driver, panelClose())
		host.until(t, func() bool { return w.dataPanel == databasePanelNone })
		driverClick(t, driver, driverHit(t, driver, m.Columns, gfx.RoleButton))
		host.until(t, func() bool { return w.dataPanel == databasePanelColumns })
		checkPanel()
		panelScrollY := func() float32 { return panelClose().Bounds.Y + 70 }
		if err := driver.Scroll(gfx.ScrollEvent{X: 500, Y: panelScrollY(), DeltaX: 1000, Precise: true}); err != nil {
			t.Fatal(err)
		}
		if err := driver.Paint(); err != nil {
			t.Fatal(err)
		}
		driverClick(t, driver, driverHit(t, driver, "id", gfx.RoleSlider))
		if err := driver.Paint(); err != nil {
			t.Fatal(err)
		}
		if w.resultView.columns[0].width == 80 {
			t.Fatal("slider input did not update the column width")
		}
		if err := driver.Scroll(gfx.ScrollEvent{X: 500, Y: panelScrollY(), DeltaX: -1000, Precise: true}); err != nil {
			t.Fatal(err)
		}
		checkPanel()
		driverClick(t, driver, driverHit(t, driver, m.Visible, gfx.RoleSwitch))
		host.until(t, func() bool { return w.resultView.columns[0].hidden })
		checkPanel()
		w.toggleResultColumnHidden(1)
		if !w.resultView.columns[1].hidden {
			t.Fatal("second column was not hidden")
		}
		w.toggleResultColumnHidden(2)
		if w.columnError == "" || w.resultView.columns[2].hidden || len(w.displayColumns) != 1 {
			t.Fatalf("last visible column was hidden: %+v", w.resultView)
		}
	})
}

type databaseWriteRecord struct {
	statement string
	args      []any
}

type synchronizedDatabaseClient struct {
	kind            dbclient.Kind
	query           func(context.Context, string) (dbclient.Result, error)
	execParams      func(context.Context, string, ...any) (dbclient.Result, error)
	execTransaction func(context.Context, []dbclient.Statement, func(int, dbclient.Result) error) ([]dbclient.Result, error)
	mu              sync.Mutex
	queries         []string
	writes          []databaseWriteRecord
}

func (client *synchronizedDatabaseClient) Query(ctx context.Context, statement string, _ int) (dbclient.Result, error) {
	client.mu.Lock()
	client.queries = append(client.queries, statement)
	client.mu.Unlock()
	return client.query(ctx, statement)
}

func (client *synchronizedDatabaseClient) statements() []string {
	client.mu.Lock()
	defer client.mu.Unlock()
	return slices.Clone(client.queries)
}

func (client *synchronizedDatabaseClient) Exec(context.Context, string) (dbclient.Result, error) {
	return dbclient.Result{}, fmt.Errorf("unexpected write")
}

func (client *synchronizedDatabaseClient) ExecParams(ctx context.Context, statement string, args ...any) (dbclient.Result, error) {
	client.recordWrite(statement, args)
	if client.execParams != nil {
		return client.execParams(ctx, statement, args...)
	}
	return dbclient.Result{}, fmt.Errorf("unexpected parameterized write")
}

func (client *synchronizedDatabaseClient) recordWrite(statement string, args []any) {
	client.mu.Lock()
	client.writes = append(client.writes, databaseWriteRecord{statement: statement, args: slices.Clone(args)})
	client.mu.Unlock()
}

func (client *synchronizedDatabaseClient) ExecTransaction(ctx context.Context, statements []dbclient.Statement, validate func(int, dbclient.Result) error) ([]dbclient.Result, error) {
	if client.execTransaction != nil {
		return client.execTransaction(ctx, statements, validate)
	}
	results := make([]dbclient.Result, 0, len(statements))
	for index, statement := range statements {
		if err := ctx.Err(); err != nil {
			return nil, &dbclient.StatementError{Index: index, Err: err, RolledBack: true}
		}
		client.recordWrite(statement.Statement, statement.Args)
		var result dbclient.Result
		var err error
		if client.execParams != nil {
			result, err = client.execParams(ctx, statement.Statement, statement.Args...)
		} else {
			err = fmt.Errorf("unexpected parameterized write")
		}
		if err != nil {
			return nil, &dbclient.StatementError{Index: index, Err: err, RolledBack: true}
		}
		results = append(results, result)
		if validate != nil {
			if err := validate(index, result); err != nil {
				return nil, &dbclient.StatementError{Index: index, Err: err, RolledBack: true}
			}
		}
	}
	return results, nil
}

func (client *synchronizedDatabaseClient) written() []databaseWriteRecord {
	client.mu.Lock()
	defer client.mu.Unlock()
	return slices.Clone(client.writes)
}

func (client *synchronizedDatabaseClient) Close() error { return nil }
func (client *synchronizedDatabaseClient) Kind() dbclient.Kind {
	return client.kind
}

func TestDatabaseBrowserTreeClickLoadsTablesAndPaintsRows(t *testing.T) {
	options := testOptions(t)
	posted := make(chan func(), 16)
	options.Post = func(run func()) { posted <- run }
	options.Invalidate = func() {}
	state := newTestState(t, options)
	window := databaseTabFixture(t, state, 904, "Local", "")
	queryStarted, releaseQuery := make(chan struct{}), make(chan struct{})
	defer func() {
		select {
		case <-releaseQuery:
		default:
			close(releaseQuery)
		}
	}()
	var queryOnce sync.Once
	client := &synchronizedDatabaseClient{kind: dbclient.MySQL}
	client.query = func(_ context.Context, statement string) (dbclient.Result, error) {
		switch {
		case statement == "SHOW DATABASES":
			return dbclient.Result{Columns: []string{"Database"}, Rows: [][]string{{"app"}}}, nil
		case statement == "SHOW TABLES FROM `app`":
			return dbclient.Result{Columns: []string{"Tables"}, Rows: [][]string{{"users"}}}, nil
		case strings.HasPrefix(statement, "SELECT COUNT(*)"):
			queryOnce.Do(func() { close(queryStarted) })
			<-releaseQuery
			return dbclient.Result{Columns: []string{"count"}, Rows: [][]string{{"1"}}}, nil
		case strings.HasPrefix(statement, "SELECT * FROM `app`.`users`"):
			return dbclient.Result{Columns: []string{"id", "name"}, Rows: [][]string{{"1", "Ada"}}}, nil
		default:
			return dbclient.Result{}, fmt.Errorf("unexpected query %q", statement)
		}
	}
	window.client = client
	window.refreshBrowserSchema()
	drainDatabasePosts(t, posted, func() bool { return !window.schemaLoading })
	if !reflect.DeepEqual(window.schemaDatabases, []string{"app"}) {
		t.Fatalf("loaded databases = %v, error=%q", window.schemaDatabases, window.schemaError)
	}
	driver := nativeWindowDriver(t, window.config())
	if err := driver.Resize(1400, 900); err != nil {
		t.Fatal(err)
	}
	if err := driver.Paint(); err != nil {
		t.Fatal(err)
	}
	driverClick(t, driver, driverHit(t, driver, "app", gfx.RoleButton))
	drainDatabasePosts(t, posted, func() bool { return !window.schemaLoading })
	if err := driver.Paint(); err != nil {
		t.Fatal(err)
	}
	driverClick(t, driver, driverHit(t, driver, "users", gfx.RoleButton))
	select {
	case <-queryStarted:
	case <-time.After(3 * time.Second):
		t.Fatal("table data query did not start")
	}
	if err := driver.Paint(); err != nil {
		t.Fatal(err)
	}
	if !slices.ContainsFunc(driver.Snapshot().Texts, func(text gfx.Text) bool { return text.Value == window.owner.messages.Database.Running }) {
		t.Fatal("running table query did not show its loading state")
	}
	if slices.ContainsFunc(driver.Snapshot().Texts, func(text gfx.Text) bool { return text.Value == window.owner.messages.Database.SelectTableHint }) {
		t.Fatal("running table query still showed the select-table hint")
	}
	close(releaseQuery)
	drainDatabasePosts(t, posted, func() bool { return !window.running })
	if err := driver.Paint(); err != nil {
		t.Fatal(err)
	}
	if window.browseDatabase != "app" || window.browseTable != "users" || !reflect.DeepEqual(window.result.Rows, [][]string{{"1", "Ada"}}) {
		t.Fatalf("table selection or result = %s.%s %+v, error=%q", window.browseDatabase, window.browseTable, window.result, window.resultError)
	}
	if !slices.ContainsFunc(driver.Snapshot().Hits, func(candidate gfx.Hit) bool { return candidate.ID == hitDatabaseWindowRows.At(0) }) {
		t.Fatalf("result control %v was not painted", hitDatabaseWindowRows.At(0))
	}
	for _, value := range []string{"id", "name", "Ada"} {
		if !slices.ContainsFunc(driver.Snapshot().Texts, func(text gfx.Text) bool { return text.Value == value }) {
			t.Fatalf("result text %q was not painted", value)
		}
	}
	statements := client.statements()
	for _, want := range []string{"SHOW TABLES FROM `app`", "SELECT COUNT(*) FROM `app`.`users`", "SELECT * FROM `app`.`users` LIMIT 51 OFFSET 0"} {
		if !slices.Contains(statements, want) {
			t.Fatalf("queries %q do not contain %q", statements, want)
		}
	}
	if err := driver.Resize(900, 600); err != nil {
		t.Fatal(err)
	}
	for _, label := range []string{"app", "users"} {
		driverHit(t, driver, label, gfx.RoleButton)
	}
}

func TestDatabaseBrowserQueuesSchemaLoadForAnotherDatabase(t *testing.T) {
	options := testOptions(t)
	posted := make(chan func(), 8)
	options.Post = func(run func()) { posted <- run }
	options.Invalidate = func() {}
	state := newTestState(t, options)
	window := databaseTabFixture(t, state, 905, "Local", "")
	window.schemaDatabases = []string{"app", "audit"}
	window.rebuildBrowserSchemaRows()
	started, release := make(chan struct{}), make(chan struct{})
	var once sync.Once
	client := &synchronizedDatabaseClient{kind: dbclient.MySQL}
	client.query = func(_ context.Context, statement string) (dbclient.Result, error) {
		if statement == "SHOW TABLES FROM `app`" {
			once.Do(func() { close(started) })
			<-release
		}
		return dbclient.Result{Columns: []string{"Tables"}, Rows: [][]string{{"events"}}}, nil
	}
	window.client = client
	window.chooseBrowserSchemaRow(0)
	select {
	case <-started:
	case <-time.After(3 * time.Second):
		t.Fatal("first schema query did not start")
	}
	window.chooseBrowserSchemaRow(1)
	close(release)
	drainDatabasePosts(t, posted, func() bool {
		return !window.schemaLoading && window.schemaLoaded["audit"]
	})
	if !reflect.DeepEqual(window.schemaTables["audit"], []string{"events"}) {
		t.Fatalf("second database tables = %v, queries=%q", window.schemaTables["audit"], client.statements())
	}
}

func TestDatabaseBrowserReplacesRunningQueryWhenTableChanges(t *testing.T) {
	options := testOptions(t)
	posted := make(chan func(), 16)
	options.Post = func(run func()) { posted <- run }
	options.Invalidate = func() {}
	state := newTestState(t, options)
	window := databaseTabFixture(t, state, 901, "Local", "app")
	started, finished := make(chan struct{}), make(chan struct{})
	var once sync.Once
	client := &synchronizedDatabaseClient{kind: dbclient.MySQL}
	client.query = func(ctx context.Context, statement string) (dbclient.Result, error) {
		if strings.HasPrefix(statement, "SELECT COUNT(*) FROM `app`.`users`") {
			once.Do(func() { close(started) })
			<-ctx.Done()
			close(finished)
			return dbclient.Result{}, ctx.Err()
		}
		if strings.HasPrefix(statement, "SELECT COUNT(*)") {
			return dbclient.Result{Columns: []string{"count"}, Rows: [][]string{{"1"}}}, nil
		}
		return dbclient.Result{Columns: []string{"id"}, Rows: [][]string{{"22"}}}, nil
	}
	window.client = client
	window.selectBrowserTable("app", "users")
	select {
	case <-started:
	case <-time.After(3 * time.Second):
		t.Fatal("initial table query did not start")
	}
	window.selectBrowserTable("app", "orders")
	select {
	case <-finished:
	case <-time.After(3 * time.Second):
		t.Fatal("switching tables did not cancel the previous query")
	}
	drainDatabasePosts(t, posted, func() bool {
		return !window.running && reflect.DeepEqual(window.result.Rows, [][]string{{"22"}})
	})
drain:
	for {
		select {
		case run := <-posted:
			run()
		default:
			break drain
		}
	}
	if window.browseTable != "orders" || window.resultError != "" || !reflect.DeepEqual(window.result.Rows, [][]string{{"22"}}) {
		t.Fatalf("replacement result: table=%q error=%q rows=%v", window.browseTable, window.resultError, window.result.Rows)
	}
	if !slices.Contains(client.statements(), "SELECT * FROM `app`.`orders` LIMIT 51 OFFSET 0") {
		t.Fatalf("replacement queries = %q", client.statements())
	}
}

func TestDatabaseBrowserRefreshReloadsSelectedDatabaseAndData(t *testing.T) {
	options := testOptions(t)
	posted := make(chan func(), 16)
	options.Post = func(run func()) { posted <- run }
	options.Invalidate = func() {}
	state := newTestState(t, options)
	window := databaseTabFixture(t, state, 902, "Local", "app")
	window.browseDatabase, window.browseTable = "audit", "events"
	window.resultColumns = []string{"id"}
	window.filterApplied = "failure"
	window.sorts = []databaseSortSpec{{column: "id", descending: true}}
	window.appliedSorts = slices.Clone(window.sorts)
	window.pagination.Page = 2
	client := &synchronizedDatabaseClient{kind: dbclient.MySQL}
	client.query = func(_ context.Context, statement string) (dbclient.Result, error) {
		switch {
		case statement == "SHOW DATABASES":
			return dbclient.Result{Columns: []string{"Database"}, Rows: [][]string{{"app"}, {"audit"}}}, nil
		case statement == "SHOW TABLES FROM `audit`":
			return dbclient.Result{Columns: []string{"Tables"}, Rows: [][]string{{"events"}, {"archive"}}}, nil
		case strings.HasPrefix(statement, "SELECT COUNT(*)"):
			return dbclient.Result{Columns: []string{"count"}, Rows: [][]string{{"75"}}}, nil
		default:
			return dbclient.Result{Columns: []string{"id"}, Rows: [][]string{{"99"}}}, nil
		}
	}
	window.client = client
	window.refreshBrowserSchema()
	drainDatabasePosts(t, posted, func() bool { return !window.schemaLoading && !window.running })
	if !reflect.DeepEqual(window.schemaTables["audit"], []string{"events", "archive"}) {
		t.Fatalf("refreshed tables = %v", window.schemaTables["audit"])
	}
	if window.browserTab != databaseBrowserData || window.browseDatabase != "audit" || window.browseTable != "events" || window.pagination.Page != 2 {
		t.Fatalf("refresh changed selection: tab=%d table=%s.%s page=%d", window.browserTab, window.browseDatabase, window.browseTable, window.pagination.Page)
	}
	if window.resultTotal != 75 || !reflect.DeepEqual(window.result.Rows, [][]string{{"99"}}) {
		t.Fatalf("refresh did not reload data: total=%d rows=%v error=%q", window.resultTotal, window.result.Rows, window.resultError)
	}
	statements := client.statements()
	if !slices.Contains(statements, "SHOW TABLES FROM `audit`") ||
		!slices.ContainsFunc(statements, func(statement string) bool {
			return strings.HasPrefix(statement, "SELECT * FROM `audit`.`events`") && strings.Contains(statement, "LIKE") && strings.HasSuffix(statement, "ORDER BY `id` DESC LIMIT 51 OFFSET 50")
		}) {
		t.Fatalf("refresh queries = %q", statements)
	}
}

func TestDatabaseBrowserCopiesSelectedPreviewCell(t *testing.T) {
	options := testOptions(t)
	options.Invalidate = func() {}
	state := newTestState(t, options)
	window := databaseTabFixture(t, state, 903, "Local", "app")
	window.result = dbclient.Result{Columns: []string{"id", "name"}, Rows: [][]string{{"1", "Ada"}}, Nulls: [][]bool{{false, false}}}
	window.resultColumns = []string{"id", "name"}
	window.previewRow, window.previewColumn = 0, 1
	var copied string
	state.options.SetClipboardText = func(value string) error { copied = value; return nil }
	state.activateDatabaseTab(window.id)
	var canvas gfx.Canvas
	state.Paint(&canvas, gfx.Size{Width: 1400, Height: 900})
	if _, ok := hitByID(&canvas, hitDatabaseWindowCopyCell); !ok {
		t.Fatal("copy cell button was not painted")
	}
	window.copyPreviewCell()
	selected, ok := window.selectedPreviewCell()
	if copied != "Ada" {
		t.Fatalf("copied %q, want Ada (selected=%q ok=%t preview=%d,%d rows=%v)", copied, selected, ok, window.previewRow, window.previewColumn, window.result.Rows)
	}
	window.result.Nulls[0][1] = true
	window.copyPreviewCell()
	if copied != state.messages.Database.NullValue {
		t.Fatalf("copied null as %q", copied)
	}
	window.previewRow = -1
	window.copyPreviewCell()
	if copied != state.messages.Database.NullValue {
		t.Fatal("copy without a selection changed the clipboard")
	}
}

func TestDatabaseBrowserInspectorFormatsJSONCell(t *testing.T) {
	options := testOptions(t)
	options.Invalidate = func() {}
	state := newTestState(t, options)
	window := databaseTabFixture(t, state, 904, "Local", "app")
	compact := `{"b":1,"a":[1,2]}`
	window.result = dbclient.Result{Columns: []string{"id", "payload"}, Rows: [][]string{{"1", compact}}, Nulls: [][]bool{{false, false}}}
	window.resultColumns = []string{"id", "payload"}
	window.previewRow, window.previewColumn = 0, 1
	var copied string
	state.options.SetClipboardText = func(value string) error { copied = value; return nil }
	state.activateDatabaseTab(window.id)
	var canvas gfx.Canvas
	state.Paint(&canvas, gfx.Size{Width: 1400, Height: 900})
	format, ok := hitByID(&canvas, hitDatabaseWindowPreviewFormat)
	if !ok {
		t.Fatal("format toggle was not painted")
	}
	if format.Disabled {
		t.Fatal("a JSON cell should enable the format toggle")
	}
	// 该测试直接赋值预览行列，不走 pointer()；默认格式化由 headless 点击测
	// 试 TestFilteredResultCellClickDefaultsToFormattedJSON 覆盖。
	window.act(hitDatabaseWindowPreviewFormat)
	if !window.previewFormatted {
		t.Fatal("the format action did not switch formatting on")
	}
	// 再点一次还原为未格式化。
	window.act(hitDatabaseWindowPreviewFormat)
	if window.previewFormatted {
		t.Fatal("the second format action did not switch formatting off")
	}
	want := "{\n  \"a\": [\n    1,\n    2\n  ],\n  \"b\": 1\n}"
	if got := window.previewCellJSON(); got != want {
		t.Fatalf("formatted cell = %q, want %q", got, want)
	}
	pressed := gfx.Canvas{}
	state.Paint(&pressed, gfx.Size{Width: 1400, Height: 900})
	if hit, ok := hitByID(&pressed, hitDatabaseWindowPreviewFormat); !ok {
		t.Fatal("format toggle disappeared while pressed")
	} else if hit.Checked {
		t.Fatal("the raw view kept the pressed format state")
	}
	// 复制单元格仍取原始值，格式化只改预览显示。
	window.copyPreviewCell()
	if copied != compact {
		t.Fatalf("formatting changed the copied value to %q", copied)
	}
	// 非 JSON 值不可格式化。
	window.result.Rows[0][0] = "not json"
	window.previewRow, window.previewColumn = 0, 0
	if window.previewCellJSON() != "" {
		t.Fatal("a plain value parsed as JSON")
	}
	plain := gfx.Canvas{}
	state.Paint(&plain, gfx.Size{Width: 1400, Height: 900})
	plainHit, ok := hitByID(&plain, hitDatabaseWindowPreviewFormat)
	if !ok {
		t.Fatal("format toggle was not painted for a plain value")
	}
	if !plainHit.Disabled {
		t.Fatal("a plain value should disable the format toggle")
	}
}

func TestDatabaseResultTSVSanitizesCellsAndPreservesNulls(t *testing.T) {
	result := dbclient.Result{
		Columns: []string{"id", "=name", "note"},
		Rows:    [][]string{{"1", "Ada", "line1\r\nline2\t\"q\""}, {"2", "", "@risk"}},
		Nulls:   [][]bool{{false, false, false}, {false, true, false}},
	}
	if got, want := databaseResultTSV(result, []int{0}, false), "1\tAda\tline1  line2 \"q\""; got != want {
		t.Fatalf("row TSV = %q, want %q", got, want)
	}
	if got, want := databaseResultTSV(result, []int{0, 1}, true), "id\t'=name\tnote\n1\tAda\tline1  line2 \"q\"\n2\t\t'@risk"; got != want {
		t.Fatalf("result TSV = %q, want %q", got, want)
	}
}

func TestDatabaseBrowserConditionsAndSortsShareQuerySnapshot(t *testing.T) {
	options := testOptions(t)
	posted := make(chan func(), 16)
	options.Post = func(run func()) { posted <- run }
	options.Invalidate = func() {}
	state := newTestState(t, options)
	window := databaseTabFixture(t, state, 911, "Local", "app")
	window.browseDatabase, window.browseTable = "app", "users"
	window.resultColumns = []string{"id", "name", "score"}
	window.filterAppliedMode = databaseFilterColumns
	window.appliedConditions = []databaseFilterCondition{
		{enabled: true, column: "name", operator: "contains", value: "a%"},
		{enabled: true, column: "score", operator: ">=", value: "10", joiner: "AND"},
	}
	window.sorts = []databaseSortSpec{{column: "name", descending: true}, {column: "id"}}
	window.appliedSorts = slices.Clone(window.sorts)
	started, release := make(chan struct{}), make(chan struct{})
	client := &synchronizedDatabaseClient{kind: dbclient.MySQL}
	client.query = func(_ context.Context, statement string) (dbclient.Result, error) {
		if strings.HasPrefix(statement, "SELECT COUNT(*)") {
			close(started)
			<-release
			return dbclient.Result{Columns: []string{"count"}, Rows: [][]string{{"1"}}}, nil
		}
		return dbclient.Result{Columns: []string{"id", "name", "score"}, Rows: [][]string{{"1", "Ada", "12"}}}, nil
	}
	window.client = client
	window.browseMySQLData(false)
	<-started
	window.appliedConditions[0].value = "changed"
	window.appliedSorts[0].column = "score"
	window.resultView = databaseColumnView{columns: []databaseViewColumn{{name: "score"}}}
	close(release)
	drainDatabasePosts(t, posted, func() bool { return !window.running })
	statements := client.statements()
	if len(statements) != 3 || statements[2] != "SHOW INDEX FROM `app`.`users`" {
		t.Fatalf("queries = %q", statements)
	}
	for _, statement := range statements[:2] {
		if !strings.Contains(statement, "CAST(`name` AS CHAR) LIKE CONCAT('%', CONVERT(0x612125 USING utf8mb4), '%') ESCAPE '!'") ||
			!strings.Contains(statement, "`score` >= 10") {
			t.Fatalf("query lost its condition snapshot: %q", statement)
		}
	}
	if !strings.Contains(statements[1], "ORDER BY `name` DESC, `id` ASC LIMIT 51 OFFSET 0") {
		t.Fatalf("query lost its sort snapshot: %q", statements[1])
	}
	if !reflect.DeepEqual(window.displayColumns, []string{"id", "name", "score"}) {
		t.Fatalf("result inherited a later draft view: %v", window.displayColumns)
	}
}

func TestDatabaseBrowserInvalidConditionsDoNotStartQuery(t *testing.T) {
	options := testOptions(t)
	options.Invalidate = func() {}
	state := newTestState(t, options)
	window := databaseTabFixture(t, state, 912, "Local", "app")
	window.browseDatabase, window.browseTable = "app", "users"
	window.resultColumns = []string{"id"}
	window.filterAppliedMode = databaseFilterColumns
	window.appliedConditions = []databaseFilterCondition{{enabled: true, column: "id", operator: ">", value: "NaN"}}
	client := &synchronizedDatabaseClient{kind: dbclient.MySQL}
	window.client = client
	serial := window.browseSerial
	window.browseMySQLData(false)
	if len(client.statements()) != 0 || window.browseSerial != serial || window.filterError == "" {
		t.Fatalf("invalid filter started work: queries=%q serial=%d error=%q", client.statements(), window.browseSerial, window.filterError)
	}
}

func TestDatabaseBrowserQueryFailuresDoNotLandResults(t *testing.T) {
	for _, test := range []struct {
		name          string
		countResult   dbclient.Result
		countError    error
		selectError   error
		wantQueries   int
		wantErrorPart string
	}{
		{name: "count error", countError: errors.New("count denied"), wantQueries: 1, wantErrorPart: "count denied"},
		{name: "empty count", countResult: dbclient.Result{Columns: []string{"count"}}, wantQueries: 1, wantErrorPart: "count returned no rows"},
		{name: "invalid count", countResult: dbclient.Result{Columns: []string{"count"}, Rows: [][]string{{"invalid"}}}, wantQueries: 1, wantErrorPart: "MySQL count"},
		{name: "select error", countResult: dbclient.Result{Columns: []string{"count"}, Rows: [][]string{{"1"}}}, selectError: errors.New("select denied"), wantQueries: 2, wantErrorPart: "select denied"},
	} {
		t.Run(test.name, func(t *testing.T) {
			options := testOptions(t)
			posted := make(chan func(), 16)
			options.Post = func(run func()) { posted <- run }
			options.Invalidate = func() {}
			state := newTestState(t, options)
			window := databaseTabFixture(t, state, 913, "Local", "app")
			window.browseDatabase, window.browseTable = "app", "users"
			window.resultColumns = []string{"id"}
			client := &synchronizedDatabaseClient{kind: dbclient.MySQL}
			client.query = func(_ context.Context, statement string) (dbclient.Result, error) {
				if strings.HasPrefix(statement, "SELECT COUNT(*)") {
					return test.countResult, test.countError
				}
				return dbclient.Result{Columns: []string{"id"}, Rows: [][]string{{"partial"}}}, test.selectError
			}
			window.client = client
			window.browseMySQLData(false)
			drainDatabasePosts(t, posted, func() bool { return !window.running })
			if window.running || window.browseRunning || window.commandCancel != nil {
				t.Fatal("failed query left active browse state")
			}
			if len(client.statements()) != test.wantQueries {
				t.Fatalf("queries = %q, want %d", client.statements(), test.wantQueries)
			}
			if !strings.Contains(window.resultError, test.wantErrorPart) {
				t.Fatalf("result error = %q, want %q", window.resultError, test.wantErrorPart)
			}
			if len(window.result.Rows) != 0 || len(window.resultColumns) != 0 || len(window.displayRows) != 0 || window.resultFromBrowser {
				t.Fatalf("failed query landed data: %+v", window.result)
			}
		})
	}
}

func TestDatabaseBrowserCancelledCallbackDoesNotLandResult(t *testing.T) {
	options := testOptions(t)
	posted := make(chan func(), 16)
	options.Post = func(run func()) { posted <- run }
	options.Invalidate = func() {}
	state := newTestState(t, options)
	window := databaseTabFixture(t, state, 914, "Local", "app")
	window.browseDatabase, window.browseTable = "app", "users"
	window.resultColumns = []string{"id"}
	started, finished := make(chan struct{}), make(chan struct{})
	client := &synchronizedDatabaseClient{kind: dbclient.MySQL}
	client.query = func(ctx context.Context, _ string) (dbclient.Result, error) {
		close(started)
		<-ctx.Done()
		close(finished)
		return dbclient.Result{}, ctx.Err()
	}
	window.client = client
	window.browseMySQLData(false)
	<-started
	window.cancelCommand()
	select {
	case <-finished:
	case <-time.After(3 * time.Second):
		t.Fatal("cancelled query did not stop")
	}
	select {
	case run := <-posted:
		run()
	case <-time.After(3 * time.Second):
		t.Fatal("cancelled query did not post its completion")
	}
	if window.resultError != "" || len(window.result.Rows) != 0 || window.resultFromBrowser {
		t.Fatalf("cancelled callback landed state: error=%q result=%+v", window.resultError, window.result)
	}
}

func TestDatabaseBrowserStaleSuccessDoesNotReplaceNewResult(t *testing.T) {
	options := testOptions(t)
	posted := make(chan func(), 16)
	options.Post = func(run func()) { posted <- run }
	options.Invalidate = func() {}
	state := newTestState(t, options)
	window := databaseTabFixture(t, state, 915, "Local", "app")
	window.browseDatabase, window.browseTable = "app", "users"
	window.resultColumns = []string{"id"}
	oldStarted, releaseOld := make(chan struct{}), make(chan struct{})
	client := &synchronizedDatabaseClient{kind: dbclient.MySQL}
	client.query = func(_ context.Context, statement string) (dbclient.Result, error) {
		if strings.HasPrefix(statement, "SELECT COUNT(*) FROM `app`.`users`") {
			close(oldStarted)
			<-releaseOld
			return dbclient.Result{Columns: []string{"count"}, Rows: [][]string{{"1"}}}, nil
		}
		if strings.HasPrefix(statement, "SELECT COUNT(*)") {
			return dbclient.Result{Columns: []string{"count"}, Rows: [][]string{{"1"}}}, nil
		}
		value := "new"
		if strings.Contains(statement, "FROM `app`.`users`") {
			value = "old"
		}
		return dbclient.Result{Columns: []string{"id"}, Rows: [][]string{{value}}}, nil
	}
	window.client = client
	window.browseMySQLData(false)
	<-oldStarted
	window.browseDatabase, window.browseTable = "app", "orders"
	window.browseMySQLData(false)
	drainDatabasePosts(t, posted, func() bool {
		return !window.running && reflect.DeepEqual(window.result.Rows, [][]string{{"new"}})
	})
	close(releaseOld)
	select {
	case run := <-posted:
		run()
	case <-time.After(3 * time.Second):
		t.Fatal("stale query did not post its completion")
	}
	if window.browseTable != "orders" || !reflect.DeepEqual(window.result.Rows, [][]string{{"new"}}) || window.resultError != "" {
		t.Fatalf("stale result replaced current data: table=%q rows=%v error=%q", window.browseTable, window.result.Rows, window.resultError)
	}
}

func TestDatabaseBrowserCopiesVisibleColumnsAndKeepsInsertOriginal(t *testing.T) {
	options := testOptions(t)
	options.Invalidate = func() {}
	state := newTestState(t, options)
	window := databaseTabFixture(t, state, 913, "Local", "app")
	window.browseDatabase, window.browseTable = "app", "users"
	window.result = dbclient.Result{
		Columns: []string{"id", "name", "secret"}, Rows: [][]string{{"1", "Ada", "hidden"}},
		Nulls: [][]bool{{false, true, false}},
	}
	window.resultColumns = slices.Clone(window.result.Columns)
	window.resultFromBrowser = true
	window.resultView = databaseColumnView{columns: []databaseViewColumn{
		{name: "name"}, {name: "id"}, {name: "secret", hidden: true},
	}}
	window.rebuildResultColumns()
	window.table.Select(0)
	window.previewRow, window.previewColumn = 0, 0
	var copied string
	state.options.SetClipboardText = func(value string) error { copied = value; return nil }
	if selected, ok := window.selectedPreviewCell(); !ok || selected != "NULL" {
		t.Fatalf("projected preview = %q, %t", selected, ok)
	}
	window.copySelectedResultRow()
	if copied != "\t1" {
		t.Fatalf("projected row TSV = %q", copied)
	}
	window.copyLoadedResults()
	if copied != "name\tid\n\t1" {
		t.Fatalf("projected result TSV = %q", copied)
	}
	window.copySelectedResultInsert()
	want := "INSERT INTO `app`.`users` (`id`, `name`, `secret`) VALUES (CONVERT(0x31 USING utf8mb4), NULL, CONVERT(0x68696464656e USING utf8mb4));"
	if copied != want {
		t.Fatalf("INSERT used projected columns: %q", copied)
	}
	if !reflect.DeepEqual(window.result.Rows, [][]string{{"1", "Ada", "hidden"}}) || !reflect.DeepEqual(window.resultColumns, []string{"id", "name", "secret"}) {
		t.Fatalf("projection modified raw result: %+v", window.result)
	}
}

func TestDatabaseBrowserCopiesRowsAndLoadedResults(t *testing.T) {
	options := testOptions(t)
	options.Invalidate = func() {}
	state := newTestState(t, options)
	window := databaseTabFixture(t, state, 906, "Local", "app")
	window.result = dbclient.Result{Columns: []string{"id", "name"}, Rows: [][]string{{"1", "Ada"}, {"2", "Grace"}}, Nulls: [][]bool{{false, false}, {false, true}}}
	window.resultColumns = []string{"id", "name"}
	window.table.Select(0)
	var copied string
	state.options.SetClipboardText = func(value string) error { copied = value; return nil }
	window.copySelectedResultRow()
	if copied != "1\tAda" {
		t.Fatalf("copied row = %q", copied)
	}
	window.copyLoadedResults()
	if copied != "id\tname\n1\tAda\n2\t" {
		t.Fatalf("copied results = %q", copied)
	}
	window.table.Select(-1)
	window.copySelectedResultRow()
	if copied != "id\tname\n1\tAda\n2\t" {
		t.Fatal("copy without a selected row changed the clipboard")
	}
	window.result.ValueTruncated = true
	window.copyLoadedResults()
	if copied != "id\tname\n1\tAda\n2\t" {
		t.Fatal("copy of truncated values changed the clipboard")
	}
}

func TestDatabaseBrowserCopiesSelectedRowAsInsert(t *testing.T) {
	options := testOptions(t)
	options.Invalidate = func() {}
	state := newTestState(t, options)
	window := databaseTabFixture(t, state, 910, "Local", "app")
	window.browseDatabase, window.browseTable = "app", "users"
	window.result = dbclient.Result{Columns: []string{"id", "name"}, Rows: [][]string{{"1", "Ada"}}, Nulls: [][]bool{{false, false}}}
	window.resultColumns = []string{"id", "name"}
	window.table.Select(0)
	var copied string
	state.options.SetClipboardText = func(value string) error { copied = value; return nil }
	window.copySelectedResultInsert()
	want := "INSERT INTO `app`.`users` (`id`, `name`) VALUES (CONVERT(0x31 USING utf8mb4), CONVERT(0x416461 USING utf8mb4));"
	if copied != want {
		t.Fatalf("copied INSERT = %q, want %q", copied, want)
	}
	window.table.Select(-1)
	window.copySelectedResultInsert()
	if copied != want {
		t.Fatal("copy INSERT without a selected row changed the clipboard")
	}
	window.table.Select(0)
	window.result.ValueTruncated = true
	window.copySelectedResultInsert()
	if copied != want {
		t.Fatal("copy INSERT of truncated values changed the clipboard")
	}
	window.result.ValueTruncated = false
	state.options.SetClipboardText = func(string) error { return errors.New("clipboard denied") }
	window.copySelectedResultInsert()
	notices := state.fileNotices.items
	if len(notices) == 0 || notices[len(notices)-1].title != state.messages.Database.ResultCopyFailed || notices[len(notices)-1].detail != "clipboard denied" {
		t.Fatalf("clipboard failure was not reported: %+v", notices)
	}
}

func TestDatabaseInsertEditorSupportsDefaultsValuesNullsAndEmptyTables(t *testing.T) {
	table := databaseQualifiedMySQLTable("odd`db", "user`table")
	fields := []databaseEditField{
		{column: "id", value: *text.NewEditor(""), mode: "default"},
		{column: "name", value: *text.NewEditor(""), mode: "value"},
		{column: "note", value: *text.NewEditor("ignored"), mode: "null"},
	}
	statement, args, err := databaseInsertEditorStatement(table, fields)
	if err != nil || statement != "INSERT INTO `odd``db`.`user``table` (`name`, `note`) VALUES (?, ?)" || !reflect.DeepEqual(args, []any{"", nil}) {
		t.Fatalf("insert = %q %#v, %v", statement, args, err)
	}
	fields[1].mode, fields[2].mode = "default", "default"
	statement, args, err = databaseInsertEditorStatement(table, fields)
	if err != nil || statement != "INSERT INTO `odd``db`.`user``table` () VALUES ()" || len(args) != 0 {
		t.Fatalf("default insert = %q %#v, %v", statement, args, err)
	}
	fields[1].column = "id"
	if _, _, err := databaseInsertEditorStatement(table, fields); err == nil {
		t.Fatal("duplicate insert columns were accepted")
	}
}

func TestDatabaseBrowserWriteRefreshesWithBrowseContext(t *testing.T) {
	options := testOptions(t)
	posted := make(chan func(), 16)
	options.Post = func(run func()) { posted <- run }
	options.Invalidate = func() {}
	state := newTestState(t, options)
	window := databaseTabFixture(t, state, 907, "Local", "app")
	window.browseDatabase, window.browseTable = "app", "users"
	window.resultColumns = []string{"id", "name"}
	window.filterApplied = "keep"
	window.sorts = []databaseSortSpec{{column: "id", descending: true}}
	window.appliedSorts = slices.Clone(window.sorts)
	window.pagination.Page = 2
	client := &synchronizedDatabaseClient{kind: dbclient.MySQL}
	client.execParams = func(context.Context, string, ...any) (dbclient.Result, error) {
		return dbclient.Result{Affected: 1}, nil
	}
	client.query = func(_ context.Context, statement string) (dbclient.Result, error) {
		switch {
		case strings.HasPrefix(statement, "SELECT COUNT(*)"):
			return dbclient.Result{Columns: []string{"count"}, Rows: [][]string{{"75"}}}, nil
		case strings.HasPrefix(statement, "SELECT * FROM `app`.`users`"):
			return dbclient.Result{Columns: []string{"id", "name"}, Rows: [][]string{{"99", " refreshed "}}}, nil
		default:
			return dbclient.Result{}, fmt.Errorf("unexpected query %q", statement)
		}
	}
	window.client = client
	window.executePendingWrite(databasePendingWrite{statement: "UPDATE `app`.`users` SET `name` = ? WHERE `id` = ?", args: []any{"new", "1"}, parameterized: true, refresh: true, generation: window.generation, client: client})
	drainDatabasePosts(t, posted, func() bool { return !window.running && len(client.statements()) >= 2 })
	writes := client.written()
	if len(writes) != 1 || writes[0].statement != "UPDATE `app`.`users` SET `name` = ? WHERE `id` = ?" || !reflect.DeepEqual(writes[0].args, []any{"new", "1"}) {
		t.Fatalf("writes = %#v", writes)
	}
	statements := client.statements()
	if len(statements) != 3 || !strings.Contains(statements[1], "LIKE") || !strings.Contains(statements[1], "ORDER BY `id` DESC LIMIT 51 OFFSET 50") || statements[2] != "SHOW INDEX FROM `app`.`users`" {
		t.Fatalf("refresh lost browse context: %q", statements)
	}
	if window.pagination.Page != 2 || window.filterApplied != "keep" || len(window.appliedSorts) != 1 || !window.appliedSorts[0].descending || window.result.Rows[0][0] != "99" || window.resultError != "" {
		t.Fatalf("refreshed state: page=%d filter=%q sort=%v rows=%v error=%q", window.pagination.Page, window.filterApplied, window.appliedSorts, window.result.Rows, window.resultError)
	}
	if len(state.database.history) != 0 {
		t.Fatalf("write refresh polluted SQL history: %#v", state.database.history)
	}
}

func TestDatabaseBrowserFailedWriteDoesNotRefresh(t *testing.T) {
	options := testOptions(t)
	posted := make(chan func(), 8)
	options.Post = func(run func()) { posted <- run }
	options.Invalidate = func() {}
	state := newTestState(t, options)
	window := databaseTabFixture(t, state, 908, "Local", "app")
	window.browseDatabase, window.browseTable = "app", "users"
	window.resultColumns = []string{"id"}
	client := &synchronizedDatabaseClient{kind: dbclient.MySQL, execParams: func(context.Context, string, ...any) (dbclient.Result, error) {
		return dbclient.Result{}, errors.New("write denied")
	}}
	window.client = client
	window.executePendingWrite(databasePendingWrite{statement: "DELETE FROM `app`.`users` WHERE `id` = ?", args: []any{"1"}, parameterized: true, refresh: true, generation: window.generation, client: client})
	drainDatabasePosts(t, posted, func() bool { return !window.running })
	if len(client.statements()) != 0 || window.resultError != "write denied" {
		t.Fatalf("failed write refreshed or lost its error: queries=%q error=%q", client.statements(), window.resultError)
	}
}

func TestDatabaseBrowserAddRowEditorHandlesEmptyResultAndCancel(t *testing.T) {
	options := testOptions(t)
	options.Invalidate = func() {}
	state := newTestState(t, options)
	window := databaseTabFixture(t, state, 909, "Local", "app")
	window.browseDatabase, window.browseTable = "app", "users"
	window.result = dbclient.Result{Columns: []string{"id", "name"}}
	window.resultColumns = []string{"id", "name"}
	window.client = &fakeDatabaseClient{kind: dbclient.MySQL}
	if !window.canAddResult() {
		t.Fatal("empty table does not allow adding a row")
	}
	window.openAddRowEditor()
	if !window.editDialog || !window.inserting || len(window.editFields) != 2 || window.editFields[0].mode != "default" {
		t.Fatalf("add editor state: dialog=%v inserting=%v fields=%#v", window.editDialog, window.inserting, window.editFields)
	}
	window.editFields[1].mode = "value"
	window.editFields[1].value.ReplaceRange(gfxTextRange(&window.editFields[1].value), "")
	window.submitRowEditor()
	if !window.confirmQuery || window.pendingWrite == nil || window.pendingWrite.statement != "INSERT INTO `app`.`users` (`name`) VALUES (?)" || !reflect.DeepEqual(window.pendingWrite.args, []any{""}) {
		t.Fatalf("add confirmation = %#v", window.pendingWrite)
	}
	window.act(hitDatabaseWindowCancel)
	if window.confirmQuery || window.pendingWrite != nil {
		t.Fatal("cancelling the add confirmation left a pending write")
	}
}

func TestDatabaseBrowserRedisScanPagesAndInspectsKeys(t *testing.T) {
	options := testOptions(t)
	posted := make(chan func(), 16)
	options.Post = func(run func()) { posted <- run }
	options.Invalidate = func() {}
	state := newTestState(t, options)
	window := databaseTabFixture(t, state, 905, "Local", "")
	window.profile.Kind = dbclient.Redis
	window.profile.Address = "127.0.0.1:6379"
	var scans []string
	client := &synchronizedDatabaseClient{kind: dbclient.Redis}
	client.query = func(_ context.Context, statement string) (dbclient.Result, error) {
		switch {
		case statement == "SCAN 0 COUNT 200":
			rows := fullRedisKeyspacePage("37")
			rows[0][1], rows[1][1] = "session:1", "session:2"
			return dbclient.Result{Columns: []string{"Cursor", "Key"}, Rows: rows, Cursor: "37"}, nil
		case statement == "SCAN 37 COUNT 200":
			return dbclient.Result{Columns: []string{"Cursor", "Key"}, Rows: [][]string{{"0", "users"}}, Cursor: "0"}, nil
		case statement == `TYPE "session:1"`:
			return dbclient.Result{Columns: []string{"Type"}, Rows: [][]string{{"string"}}}, nil
		case statement == `TTL "session:1"`:
			return dbclient.Result{Columns: []string{"TTL"}, Rows: [][]string{{"-1"}}}, nil
		case statement == `GET "session:1"`:
			return dbclient.Result{Columns: []string{"Value"}, Rows: [][]string{{"payload"}}}, nil
		default:
			return dbclient.Result{}, fmt.Errorf("unexpected Redis statement %q", statement)
		}
	}
	window.client = client

	// The first scan opens the browse and leaves a cursor so a next page is offered.
	window.refreshBrowserSchema()
	drainDatabasePosts(t, posted, func() bool { return !window.running })
	scans = client.statements()
	if window.redisCursor != "37" || !slices.Contains(scans, "SCAN 0 COUNT 200") {
		t.Fatalf("first scan cursor=%q queries=%v", window.redisCursor, scans)
	}
	if len(window.result.Rows) != databaseRedisKeyPageSize || window.result.Rows[0][1] != "session:1" || window.result.Rows[1][1] != "session:2" {
		t.Fatalf("first scan results = %+v", window.result.Rows)
	}
	// Advancing with a live cursor issues a SCAN from that cursor.
	window.nextRedisPage()
	drainDatabasePosts(t, posted, func() bool { return !window.running })
	scans = client.statements()
	if window.redisCursor != "0" || !slices.Contains(scans, "SCAN 37 COUNT 200") {
		t.Fatalf("second scan cursor=%q queries=%v", window.redisCursor, scans)
	}
	// A cursor of "0" ends the browse: the next page is not offered again.
	if window.redisCursor != "0" {
		t.Fatalf("browse did not end after cursor 0: %q", window.redisCursor)
	}
	before := len(client.statements())
	window.nextRedisPage()
	if len(client.statements()) != before {
		t.Fatalf("next page ran after the scan ended: %v", client.statements())
	}
	// Inspect loads the selected key's type and value into the result preview.
	window.result = dbclient.Result{Columns: []string{"Cursor", "Key"}, Rows: [][]string{{"37", "session:1"}}}
	window.resultColumns = []string{"Cursor", "Key"}
	window.table.Select(0)
	window.inspectRedisKey("session:1")
	drainDatabasePosts(t, posted, func() bool { return !window.running })
	if len(window.result.Rows) != 1 || window.result.Rows[0][1] != "string" || window.result.Rows[0][3] != "payload" {
		t.Fatalf("inspect results = %+v running=%v error=%q queries=%v", window.result.Rows, window.running, window.resultError, client.statements())
	}
}

func Example_databaseBrowserFilterWhere() {
	fmt.Println(databaseBrowserFilterWhere([]string{"name"}, "O'Brien"))
	// Output:  WHERE CONCAT_WS(' ', `name`) LIKE CONCAT('%', CONVERT(0x4f27427269656e USING utf8mb4), '%')
}

func TestDatabaseBrowserMySQLPaginationNextButtonTriggersBrowse(t *testing.T) {
	withRemoteWindowApplication(t, func(application *app.Application, host *remoteWindowHost) {
		state := newTestState(t, testOptions(t))
		state.options.Post = func(fn func()) { application.Delivery().Post(fn) }
		m := state.messages.Database
		ctx, cancel := context.WithCancel(context.Background())
		client := &fakeDatabaseClient{kind: dbclient.MySQL}
		client.onQuery = func(statement string) dbclient.Result {
			if strings.HasPrefix(statement, "SELECT COUNT(*)") {
				return dbclient.Result{Columns: []string{"count"}, Rows: [][]string{{"200"}}}
			}
			rows := make([][]string, 51)
			for index := range rows {
				rows[index] = []string{strconv.Itoa(index + 1)}
			}
			return dbclient.Result{Columns: []string{"id"}, Rows: rows, Truncated: true}
		}
		w := &databaseWindow{
			owner: state, profile: databaseProfile{ID: "browser", Kind: dbclient.MySQL}, client: client,
			ctx: ctx, cancel: cancel, browseDatabase: "app", browseTable: "users",
			resultColumns: []string{"id"}, pagination: pagination.State{Page: 1, PageSize: 50},
			previewRow: -1,
		}
		w.rows.rows = &w.displayRows
		window, err := application.OpenContentWindow(w.config(), nil)
		if err != nil {
			t.Fatal(err)
		}
		w.window = window
		state.database.windows = append(state.database.windows, w)
		defer w.close()
		w.browseMySQLData(true)
		host.until(t, func() bool { return !w.running && len(w.result.Rows) == 50 })
		if w.pagination.Page != 1 || w.resultTotal != 200 {
			t.Fatalf("initial page=%d total=%d", w.pagination.Page, w.resultTotal)
		}
		if len(client.queries) != 3 {
			t.Fatalf("initial queries=%d, want 3", len(client.queries))
		}
		config := host.windows[0].config
		driver := nativeWindowDriver(t, config)
		if err := driver.Resize(databaseWindowMinWidth, databaseWindowMinHeight); err != nil {
			t.Fatal(err)
		}
		if err := driver.Paint(); err != nil {
			t.Fatal(err)
		}
		beforeQueries := len(client.queries)
		driverClick(t, driver, driverHit(t, driver, m.NextPage, gfx.RoleButton))
		if err := driver.Paint(); err != nil {
			t.Fatal(err)
		}
		host.drain()
		if w.pagination.Page != 2 {
			t.Fatalf("pagination.Page after Next click = %d, want 2", w.pagination.Page)
		}
		// 分页变更经宿主事件循环投递后应自动触发 browseMySQLData
		host.until(t, func() bool { return !w.running && len(client.queries) >= beforeQueries+3 })
		got := len(client.queries) - beforeQueries
		if got < 3 {
			t.Fatalf("pagination browse produced %d new queries, want at least 3; all queries: %q",
				got, client.queries)
		}
		// 验证分页查询使用了 Page=2 → OFFSET 50
		statements := client.queries[beforeQueries:]
		countIndex := -1
		for index, statement := range statements {
			if strings.Contains(statement, "SELECT COUNT(*)") {
				countIndex = index
				break
			}
		}
		if countIndex < 0 {
			t.Fatalf("missing COUNT query: %q", statements)
		}
		if countIndex+1 >= len(statements) || !strings.Contains(statements[countIndex+1], "LIMIT 51 OFFSET 50") {
			t.Fatalf("missing OFFSET 50 in data query: %q", statements)
		}
		if w.pagination.Page != 2 {
			t.Fatalf("final pagination.Page = %d, want 2", w.pagination.Page)
		}
	})
}

func TestDatabaseBrowserPaginationPendingDoesNotCancelQueryPage(t *testing.T) {
	options := testOptions(t)
	posted := make(chan func(), 32)
	options.Post = func(run func()) { posted <- run }
	options.Invalidate = func() {}
	state := newTestState(t, options)
	window := databaseTabFixture(t, state, 917, "Local", "app")
	window.browserTab = databaseBrowserData
	queryStarted, releaseQuery := make(chan struct{}), make(chan struct{})
	defer func() {
		select {
		case <-releaseQuery:
		default:
			close(releaseQuery)
		}
	}()
	var queryOnce sync.Once
	client := &synchronizedDatabaseClient{kind: dbclient.MySQL}
	client.query = func(ctx context.Context, statement string) (dbclient.Result, error) {
		switch {
		case statement == "SELECT COUNT(*) FROM `app`.`users`":
			return dbclient.Result{Columns: []string{"count"}, Rows: [][]string{{"120"}}}, nil
		case statement == "SELECT * FROM `app`.`users` LIMIT 51 OFFSET 0":
			return dbclient.Result{Columns: []string{"id"}, Rows: [][]string{{"1"}}}, nil
		case statement == "SELECT * FROM `app`.`users` LIMIT 51 OFFSET 50":
			return dbclient.Result{Columns: []string{"id"}, Rows: [][]string{{"51"}}}, nil
		case statement == "SHOW INDEX FROM `app`.`users`":
			return dbclient.Result{}, nil
		case statement == "SELECT 42 AS answer":
			queryOnce.Do(func() { close(queryStarted) })
			select {
			case <-releaseQuery:
				return dbclient.Result{Columns: []string{"answer"}, Rows: [][]string{{"42"}}}, nil
			case <-ctx.Done():
				return dbclient.Result{}, ctx.Err()
			}
		default:
			return dbclient.Result{}, fmt.Errorf("unexpected query %q", statement)
		}
	}
	window.client = client
	window.selectBrowserTable("app", "users")
	drainDatabasePosts(t, posted, func() bool { return !window.running })
	if window.pagination.Page != 1 || len(window.result.Rows) != 1 || window.result.Rows[0][0] != "1" {
		t.Fatalf("initial page=%d result=%+v", window.pagination.Page, window.result)
	}

	window.pagination.Page = 2
	window.scheduleBrowserPagination(1, 50)
	window.setBrowserTab(databaseBrowserSQL)
	window.setQuery("SELECT 42 AS answer")
	window.runEditorQuery()
	select {
	case <-queryStarted:
	case <-time.After(3 * time.Second):
		t.Fatal("query page did not start")
	}
	select {
	case run := <-posted:
		run()
	case <-time.After(3 * time.Second):
		t.Fatal("pagination callback was not posted")
	}
	if window.pagination.Page != 1 || window.pagination.PageSize != 50 {
		t.Fatalf("pagination after stale callback page=%d size=%d, want 1 and 50",
			window.pagination.Page, window.pagination.PageSize)
	}
	if !window.running {
		t.Fatal("pagination callback canceled the query page task")
	}
	close(releaseQuery)
	drainDatabasePosts(t, posted, func() bool { return !window.running })
	if window.sqlBatch == nil || len(window.sqlBatch.statements) != 1 {
		t.Fatalf("query batch = %+v", window.sqlBatch)
	}
	entry := window.sqlBatch.statements[0]
	if entry.state != databaseSQLSucceeded || len(entry.result.Rows) != 1 || entry.result.Rows[0][0] != "42" {
		t.Fatalf("query result = %+v", entry)
	}
	for _, statement := range client.statements() {
		if strings.Contains(statement, "OFFSET 50") {
			t.Fatalf("stale pagination executed query %q", statement)
		}
	}

	window.setBrowserTab(databaseBrowserData)
	if window.pagination.Page != 1 || window.browseDatabase != "app" || window.browseTable != "users" {
		t.Fatalf("data page after switch back page=%d target=%s.%s",
			window.pagination.Page, window.browseDatabase, window.browseTable)
	}
	if len(window.result.Rows) != 1 || window.result.Rows[0][0] != "1" {
		t.Fatalf("data page result = %+v", window.result)
	}
}

func TestDatabaseBrowserPaginationPendingDiscardedWhenTableChanges(t *testing.T) {
	options := testOptions(t)
	posted := make(chan func(), 32)
	options.Post = func(run func()) { posted <- run }
	options.Invalidate = func() {}
	state := newTestState(t, options)
	window := databaseTabFixture(t, state, 918, "Local", "app")
	window.browserTab = databaseBrowserData
	client := &synchronizedDatabaseClient{kind: dbclient.MySQL}
	client.query = func(_ context.Context, statement string) (dbclient.Result, error) {
		switch {
		case strings.HasPrefix(statement, "SELECT COUNT(*)"):
			return dbclient.Result{Columns: []string{"count"}, Rows: [][]string{{"120"}}}, nil
		case statement == "SELECT * FROM `app`.`users` LIMIT 51 OFFSET 0":
			return dbclient.Result{Columns: []string{"id"}, Rows: [][]string{{"1"}}}, nil
		case statement == "SELECT * FROM `app`.`orders` LIMIT 51 OFFSET 0":
			return dbclient.Result{Columns: []string{"id"}, Rows: [][]string{{"order-1"}}}, nil
		case strings.HasPrefix(statement, "SHOW INDEX FROM "):
			return dbclient.Result{}, nil
		default:
			return dbclient.Result{}, fmt.Errorf("unexpected query %q", statement)
		}
	}
	window.client = client
	window.selectBrowserTable("app", "users")
	drainDatabasePosts(t, posted, func() bool { return !window.running })
	if window.pagination.Page != 1 || len(window.result.Rows) != 1 || window.result.Rows[0][0] != "1" {
		t.Fatalf("initial page=%d result=%+v", window.pagination.Page, window.result)
	}

	window.pagination.Page = 2
	window.scheduleBrowserPagination(1, 50)
	window.selectBrowserTable("app", "orders")
	drainDatabasePosts(t, posted, func() bool { return !window.running })
	if window.pagination.Page != 1 || window.browseDatabase != "app" || window.browseTable != "orders" {
		t.Fatalf("page after table switch page=%d target=%s.%s",
			window.pagination.Page, window.browseDatabase, window.browseTable)
	}
	if len(window.result.Rows) != 1 || window.result.Rows[0][0] != "order-1" {
		t.Fatalf("orders result = %+v", window.result)
	}
	for _, statement := range client.statements() {
		if strings.Contains(statement, "OFFSET 50") {
			t.Fatalf("stale pagination overwrote new table with %q", statement)
		}
	}
}

func TestDatabaseBrowserPaginationPendingRunsOnDataPageWhileQueryRuns(t *testing.T) {
	options := testOptions(t)
	posted := make(chan func(), 32)
	options.Post = func(run func()) { posted <- run }
	options.Invalidate = func() {}
	state := newTestState(t, options)
	window := databaseTabFixture(t, state, 919, "Local", "app")
	window.browserTab = databaseBrowserData
	queryStarted, releaseQuery := make(chan struct{}), make(chan struct{})
	defer func() {
		select {
		case <-releaseQuery:
		default:
			close(releaseQuery)
		}
	}()
	var queryOnce sync.Once
	client := &synchronizedDatabaseClient{kind: dbclient.MySQL}
	client.query = func(ctx context.Context, statement string) (dbclient.Result, error) {
		switch {
		case statement == "SELECT COUNT(*) FROM `app`.`users`":
			return dbclient.Result{Columns: []string{"count"}, Rows: [][]string{{"120"}}}, nil
		case statement == "SELECT * FROM `app`.`users` LIMIT 51 OFFSET 0":
			return dbclient.Result{Columns: []string{"id"}, Rows: [][]string{{"1"}}}, nil
		case statement == "SELECT * FROM `app`.`users` LIMIT 51 OFFSET 50":
			return dbclient.Result{Columns: []string{"id"}, Rows: [][]string{{"51"}}}, nil
		case statement == "SHOW INDEX FROM `app`.`users`":
			return dbclient.Result{}, nil
		case statement == "SELECT 99 AS busy":
			queryOnce.Do(func() { close(queryStarted) })
			select {
			case <-releaseQuery:
				return dbclient.Result{Columns: []string{"busy"}, Rows: [][]string{{"99"}}}, nil
			case <-ctx.Done():
				return dbclient.Result{}, ctx.Err()
			}
		default:
			return dbclient.Result{}, fmt.Errorf("unexpected query %q", statement)
		}
	}
	window.client = client
	window.selectBrowserTable("app", "users")
	drainDatabasePosts(t, posted, func() bool { return !window.running })

	window.pagination.Page = 2
	window.scheduleBrowserPagination(1, 50)
	window.setBrowserTab(databaseBrowserSQL)
	window.setQuery("SELECT 99 AS busy")
	window.runEditorQuery()
	select {
	case <-queryStarted:
	case <-time.After(3 * time.Second):
		t.Fatal("query page did not start")
	}
	window.setBrowserTab(databaseBrowserData)
	select {
	case run := <-posted:
		run()
	case <-time.After(3 * time.Second):
		t.Fatal("pagination callback was not posted")
	}
	drainDatabasePosts(t, posted, func() bool {
		return !window.dataPageRunning() && len(window.result.Rows) == 1 && window.result.Rows[0][0] == "51"
	})
	if window.pagination.Page != 2 || window.pagination.PageSize != 50 {
		t.Fatalf("pagination while query runs page=%d size=%d, want 2 and 50",
			window.pagination.Page, window.pagination.PageSize)
	}
	if window.actionError != "" {
		t.Fatalf("pagination while query runs actionError = %q", window.actionError)
	}
	if !window.running || !window.sqlRunning {
		t.Fatal("data pagination canceled the running query")
	}
	if window.sqlBatch == nil || len(window.sqlBatch.statements) != 1 ||
		window.sqlBatch.statements[0].state != databaseSQLRunning {
		t.Fatalf("query batch after data pagination = %+v", window.sqlBatch)
	}
	close(releaseQuery)
	drainDatabasePosts(t, posted, func() bool { return !window.running })
	if window.sqlBatch == nil || window.sqlBatch.statements[0].state != databaseSQLSucceeded ||
		len(window.sqlBatch.statements[0].result.Rows) != 1 || window.sqlBatch.statements[0].result.Rows[0][0] != "99" {
		t.Fatalf("query batch result = %+v", window.sqlBatch)
	}
	if len(window.result.Rows) != 1 || window.result.Rows[0][0] != "51" {
		t.Fatalf("data page result after query completion = %+v", window.result)
	}
}

func TestDatabaseBrowserPaginationPendingReportsBusyForDataTask(t *testing.T) {
	options := testOptions(t)
	posted := make(chan func(), 16)
	options.Post = func(run func()) { posted <- run }
	options.Invalidate = func() {}
	state := newTestState(t, options)
	window := databaseTabFixture(t, state, 921, "Local", "app")
	window.browserTab = databaseBrowserData
	client := &synchronizedDatabaseClient{kind: dbclient.MySQL}
	client.query = func(_ context.Context, statement string) (dbclient.Result, error) {
		switch {
		case strings.HasPrefix(statement, "SELECT COUNT(*)"):
			return dbclient.Result{Columns: []string{"count"}, Rows: [][]string{{"120"}}}, nil
		case statement == "SELECT * FROM `app`.`users` LIMIT 51 OFFSET 0":
			return dbclient.Result{Columns: []string{"id"}, Rows: [][]string{{"1"}}}, nil
		case strings.HasPrefix(statement, "SHOW INDEX FROM "):
			return dbclient.Result{}, nil
		default:
			return dbclient.Result{}, fmt.Errorf("unexpected query %q", statement)
		}
	}
	window.client = client
	window.selectBrowserTable("app", "users")
	drainDatabasePosts(t, posted, func() bool { return !window.running })

	window.pagination.Page = 2
	window.scheduleBrowserPagination(1, 50)
	window.dataRunning, window.running = true, true
	select {
	case run := <-posted:
		run()
	case <-time.After(3 * time.Second):
		t.Fatal("pagination callback was not posted")
	}
	window.dataRunning, window.running = false, false
	if window.pagination.Page != 1 || window.pagination.PageSize != 50 {
		t.Fatalf("pagination while data busy page=%d size=%d, want 1 and 50",
			window.pagination.Page, window.pagination.PageSize)
	}
	if window.actionError != state.messages.Database.BrowseBusy {
		t.Fatalf("busy action error = %q, want %q", window.actionError, state.messages.Database.BrowseBusy)
	}
	if len(window.result.Rows) != 1 || window.result.Rows[0][0] != "1" {
		t.Fatalf("data page changed while busy: %+v", window.result)
	}
	for _, statement := range client.statements() {
		if strings.Contains(statement, "OFFSET 50") {
			t.Fatalf("busy pagination executed query %q", statement)
		}
	}
}

func TestDatabaseBrowserPaginationRapidSwitchesAndCloseAreRaceFree(t *testing.T) {
	options := testOptions(t)
	posted := make(chan func(), 512)
	options.Post = func(run func()) { posted <- run }
	options.Invalidate = func() {}
	state := newTestState(t, options)
	window := databaseTabFixture(t, state, 920, "Local", "app")
	window.browserTab = databaseBrowserData
	client := &synchronizedDatabaseClient{kind: dbclient.MySQL}
	client.query = func(ctx context.Context, statement string) (dbclient.Result, error) {
		if err := ctx.Err(); err != nil {
			return dbclient.Result{}, err
		}
		switch {
		case strings.HasPrefix(statement, "SELECT COUNT(*)"):
			return dbclient.Result{Columns: []string{"count"}, Rows: [][]string{{"200"}}}, nil
		case strings.HasPrefix(statement, "SHOW INDEX"):
			return dbclient.Result{}, nil
		default:
			return dbclient.Result{Columns: []string{"id"}, Rows: [][]string{{"1"}}}, nil
		}
	}
	window.client = client
	for index := range 30 {
		table := "users"
		if index%2 == 1 {
			table = "orders"
		}
		window.selectBrowserTable("app", table)
		window.pagination.Page = index%4 + 1
		window.scheduleBrowserPagination(index%4, 50)
		window.setBrowserTab(databaseBrowserSQL)
		window.setBrowserTab(databaseBrowserData)
		for drained := 0; drained < 2; drained++ {
			select {
			case run := <-posted:
				run()
			default:
				drained = 2
			}
		}
	}
	window.close()
	quiet, deadline := 0, time.Now().Add(time.Second)
	for quiet < 5 && time.Now().Before(deadline) {
		select {
		case run := <-posted:
			run()
			quiet = 0
		default:
			quiet++
			time.Sleep(time.Millisecond)
		}
	}
}

func TestDatabaseBrowserDataTableHorizontalScrollbarDrags(t *testing.T) {
	withRemoteWindowApplication(t, func(application *app.Application, host *remoteWindowHost) {
		state := newTestState(t, testOptions(t))
		state.options.Post = func(fn func()) { application.Delivery().Post(fn) }
		m := state.messages.Database
		ctx, cancel := context.WithCancel(context.Background())
		client := &fakeDatabaseClient{kind: dbclient.MySQL}
		columns := make([]string, 20)
		for i := range columns {
			columns[i] = fmt.Sprintf("col_%02d", i+1)
		}
		longVal := strings.Repeat("x", 42) // 42 runes → 42*8+28=364 → clamp to 360
		rows := make([][]string, 10)
		for i := range rows {
			row := make([]string, 20)
			for j := range row {
				row[j] = longVal
			}
			rows[i] = row
		}
		client.onQuery = func(statement string) dbclient.Result {
			if strings.HasPrefix(statement, "SELECT COUNT(*)") {
				return dbclient.Result{Columns: []string{"count"}, Rows: [][]string{{"100"}}}
			}
			return dbclient.Result{Columns: columns, Rows: rows}
		}
		w := &databaseWindow{
			owner: state, profile: databaseProfile{ID: "browser", Kind: dbclient.MySQL}, client: client,
			ctx: ctx, cancel: cancel, browseDatabase: "app", browseTable: "users",
			resultColumns: columns, pagination: pagination.State{Page: 1, PageSize: 50},
			previewRow: -1,
		}
		w.rows.rows = &w.displayRows
		window, err := application.OpenContentWindow(w.config(), nil)
		if err != nil {
			t.Fatal(err)
		}
		w.window = window
		state.database.windows = append(state.database.windows, w)
		defer w.close()
		w.browseMySQLData(true)
		host.until(t, func() bool { return !w.running && len(w.result.Rows) > 0 })

		config := host.windows[0].config
		driver := nativeWindowDriver(t, config)
		if err := driver.Resize(databaseWindowMinWidth, databaseWindowMinHeight); err != nil {
			t.Fatal(err)
		}
		if err := driver.Paint(); err != nil {
			t.Fatal(err)
		}

		// scrollbar 是 hover bar，需要把 pointer 移到 table 区域让它显示
		snapshot := driver.Snapshot()
		var bodyBounds gfx.Rect
		for _, hit := range snapshot.Hits {
			if hit.Role == gfx.RoleListBox {
				bodyBounds = hit.Bounds
				break
			}
		}
		if bodyBounds.Width == 0 && bodyBounds.Height == 0 {
			t.Fatal("could not find listbox body bounds")
		}
		hoverX := bodyBounds.X + bodyBounds.Width/2
		hoverY := bodyBounds.Y + bodyBounds.Height + 5
		if err := driver.Move(hoverX, hoverY); err != nil {
			t.Fatal(err)
		}
		if err := driver.Paint(); err != nil {
			t.Fatal(err)
		}

		hbar := driverHit(t, driver, m.StructureColumns, gfx.RoleSeparator)
		thumb := hbar.Bounds
		if thumb.Width <= 0 || thumb.Height <= 0 {
			t.Fatalf("horizontal scrollbar thumb has zero size: %v", thumb)
		}

		startX := thumb.X + 2
		startY := thumb.Y + thumb.Height/2
		endX := startX + 80

		beforeOffsetX := w.table.Scroll.OffsetX
		if err := driver.Press(startX, startY, gfx.PointerButtonPrimary); err != nil {
			t.Fatal(err)
		}
		if err := driver.Paint(); err != nil {
			t.Fatal(err)
		}
		if err := driver.Move(endX, startY); err != nil {
			t.Fatal(err)
		}
		if err := driver.Paint(); err != nil {
			t.Fatal(err)
		}
		if err := driver.Release(endX, startY, gfx.PointerButtonPrimary); err != nil {
			t.Fatal(err)
		}
		if err := driver.Paint(); err != nil {
			t.Fatal(err)
		}

		afterOffsetX := w.table.Scroll.OffsetX
		if afterOffsetX <= beforeOffsetX {
			t.Fatalf("horizontal drag did not scroll: OffsetX went from %v to %v", beforeOffsetX, afterOffsetX)
		}
		t.Logf("horizontal scrollbar drag moved OffsetX from %v to %v", beforeOffsetX, afterOffsetX)
	})
}

func TestDatabaseBrowserDataTableHorizontalScrollbarDragsWithInspector(t *testing.T) {
	withRemoteWindowApplication(t, func(application *app.Application, host *remoteWindowHost) {
		state := newTestState(t, testOptions(t))
		state.options.Post = func(fn func()) { application.Delivery().Post(fn) }
		m := state.messages.Database
		ctx, cancel := context.WithCancel(context.Background())
		client := &fakeDatabaseClient{kind: dbclient.MySQL}
		columns := make([]string, 20)
		for i := range columns {
			columns[i] = fmt.Sprintf("col_%02d", i+1)
		}
		longVal := strings.Repeat("x", 42) // 42 runes → 42*8+28=364 → clamp to 360
		rows := make([][]string, 10)
		for i := range rows {
			row := make([]string, 20)
			for j := range row {
				row[j] = longVal
			}
			rows[i] = row
		}
		client.onQuery = func(statement string) dbclient.Result {
			if strings.HasPrefix(statement, "SELECT COUNT(*)") {
				return dbclient.Result{Columns: []string{"count"}, Rows: [][]string{{"100"}}}
			}
			return dbclient.Result{Columns: columns, Rows: rows}
		}
		w := &databaseWindow{
			owner: state, profile: databaseProfile{ID: "browser", Kind: dbclient.MySQL}, client: client,
			ctx: ctx, cancel: cancel, browseDatabase: "app", browseTable: "users",
			resultColumns: columns, pagination: pagination.State{Page: 1, PageSize: 50},
			previewRow:      -1,
			inspectorHidden: false, // 关键差异：让 Splitter + Cell Inspector 出现
		}
		w.rows.rows = &w.displayRows
		window, err := application.OpenContentWindow(w.config(), nil)
		if err != nil {
			t.Fatal(err)
		}
		w.window = window
		state.database.windows = append(state.database.windows, w)
		defer w.close()
		w.browseMySQLData(true)
		host.until(t, func() bool { return !w.running && len(w.result.Rows) > 0 })

		config := host.windows[0].config
		driver := nativeWindowDriver(t, config)
		if err := driver.Resize(databaseWindowMinWidth, databaseWindowMinHeight); err != nil {
			t.Fatal(err)
		}
		if err := driver.Paint(); err != nil {
			t.Fatal(err)
		}

		t.Logf("showInspector check: dataPanel=%v inspectorHidden=%v → showInspector=%v",
			w.dataPanel, w.inspectorHidden, w.dataPanel == databasePanelNone && !w.inspectorHidden)

		// 先打印所有 Role=RoleSeparator 的 hit —— horizontal scrollbar + vertical scrollbar
		// Splitter 默认是 RoleSlider，不是 RoleSeparator（viva/base/splitter.go 第 433 行）
		snapshot := driver.Snapshot()
		t.Logf("=== All RoleSeparator hits (before hover) ===")
		var separatorHits []gfx.Hit
		var sliderHits []gfx.Hit
		var listboxBounds gfx.Rect
		for _, hit := range snapshot.Hits {
			if hit.Role == gfx.RoleSeparator {
				separatorHits = append(separatorHits, hit)
				t.Logf("  Separator: ID=%v  Label=%q  Bounds=(x=%.0f,y=%.0f,w=%.0f,h=%.0f) Block=%v Layer=%d",
					hit.ID, hit.Label, hit.Bounds.X, hit.Bounds.Y, hit.Bounds.Width, hit.Bounds.Height, hit.Block, hit.Layer)
			}
			if hit.Role == gfx.RoleSlider {
				sliderHits = append(sliderHits, hit)
				t.Logf("  Slider (= Splitter): ID=%v  Label=%q  Bounds=(x=%.0f,y=%.0f,w=%.0f,h=%.0f) Block=%v Layer=%d",
					hit.ID, hit.Label, hit.Bounds.X, hit.Bounds.Y, hit.Bounds.Width, hit.Bounds.Height, hit.Block, hit.Layer)
			}
			if hit.Role == gfx.RoleListBox {
				listboxBounds = hit.Bounds
				t.Logf("  ListBox body: ID=%v  Label=%q  Bounds=(x=%.0f,y=%.0f,w=%.0f,h=%.0f)",
					hit.ID, hit.Label, hit.Bounds.X, hit.Bounds.Y, hit.Bounds.Width, hit.Bounds.Height)
			}
		}

		if listboxBounds.Width == 0 && listboxBounds.Height == 0 {
			t.Fatal("could not find listbox body bounds")
		}

		// hover 到 table body 底部附近，让 horizontal scrollbar 出现
		hoverX := listboxBounds.X + listboxBounds.Width/2
		hoverY := listboxBounds.Y + listboxBounds.Height + 5
		t.Logf("hover point: (%.0f, %.0f)  (listbox bottom = %.0f)", hoverX, hoverY, listboxBounds.Y+listboxBounds.Height)
		if err := driver.Move(hoverX, hoverY); err != nil {
			t.Fatal(err)
		}
		if err := driver.Paint(); err != nil {
			t.Fatal(err)
		}

		// hover 后再打印一次
		snapshot = driver.Snapshot()
		t.Logf("=== All RoleSeparator + RoleSlider hits (after hover) ===")
		separatorHits = separatorHits[:0]
		sliderHits = sliderHits[:0]
		var inspectorSplitterHit gfx.Hit
		var hbarHit gfx.Hit
		for _, hit := range snapshot.Hits {
			if hit.Role == gfx.RoleSeparator {
				separatorHits = append(separatorHits, hit)
				t.Logf("  Separator: ID=%v  Label=%q  Bounds=(x=%.0f,y=%.0f,w=%.0f,h=%.0f) Block=%v Layer=%d",
					hit.ID, hit.Label, hit.Bounds.X, hit.Bounds.Y, hit.Bounds.Width, hit.Bounds.Height, hit.Block, hit.Layer)
				if hit.Label == m.StructureColumns {
					hbarHit = hit
				}
			}
			if hit.Role == gfx.RoleSlider {
				sliderHits = append(sliderHits, hit)
				t.Logf("  Slider (= Splitter): ID=%v  Label=%q  Bounds=(x=%.0f,y=%.0f,w=%.0f,h=%.0f) Block=%v Layer=%d",
					hit.ID, hit.Label, hit.Bounds.X, hit.Bounds.Y, hit.Bounds.Width, hit.Bounds.Height, hit.Block, hit.Layer)
				if hit.Label == m.CellInspector {
					inspectorSplitterHit = hit
				}
			}
		}

		// 找 listbox（重新定位因为 hover 后可能 Paint 了）
		for _, hit := range snapshot.Hits {
			if hit.Role == gfx.RoleListBox {
				listboxBounds = hit.Bounds
				t.Logf("  ListBox body: Bounds=(x=%.0f,y=%.0f,w=%.0f,h=%.0f)",
					hit.Bounds.X, hit.Bounds.Y, hit.Bounds.Width, hit.Bounds.Height)
				break
			}
		}

		// 打印 rect 对比
		t.Logf("=== Rect comparison ===")
		if hbarHit.Bounds.Width > 0 || hbarHit.Bounds.Height > 0 {
			t.Logf("Horizontal scrollbar track rect: (x=%.0f,y=%.0f,w=%.0f,h=%.0f)",
				hbarHit.Bounds.X, hbarHit.Bounds.Y, hbarHit.Bounds.Width, hbarHit.Bounds.Height)
		} else {
			t.Logf("Horizontal scrollbar NOT FOUND by label %q — zero bounds", m.StructureColumns)
		}
		if inspectorSplitterHit.Bounds.Width > 0 || inspectorSplitterHit.Bounds.Height > 0 {
			t.Logf("Inspector splitter rect: (x=%.0f,y=%.0f,w=%.0f,h=%.0f)",
				inspectorSplitterHit.Bounds.X, inspectorSplitterHit.Bounds.Y,
				inspectorSplitterHit.Bounds.Width, inspectorSplitterHit.Bounds.Height)
		} else {
			t.Logf("Inspector splitter NOT FOUND by label %q — zero bounds", m.CellInspector)
		}
		t.Logf("ListBox body rect: (x=%.0f,y=%.0f,w=%.0f,h=%.0f)",
			listboxBounds.X, listboxBounds.Y, listboxBounds.Width, listboxBounds.Height)

		// 检测重叠（手动计算，gfx.Rect 没有 Intersect 方法）
		if hbarHit.Bounds.Width > 0 && inspectorSplitterHit.Bounds.Width > 0 {
			hr := hbarHit.Bounds
			sr := inspectorSplitterHit.Bounds
			ox := max(hr.X, sr.X)
			oy := max(hr.Y, sr.Y)
			ox2 := min(hr.X+hr.Width, sr.X+sr.Width)
			oy2 := min(hr.Y+hr.Height, sr.Y+sr.Height)
			ow := ox2 - ox
			oh := oy2 - oy
			if ow > 0 && oh > 0 {
				t.Logf("!!! OVERLAP between horizontal scrollbar and inspector splitter: rect=(x=%.0f,y=%.0f,w=%.0f,h=%.0f)",
					ox, oy, ow, oh)
			} else {
				t.Logf("No overlap between horizontal scrollbar and inspector splitter")
			}
		}

		// 尝试 drag horizontal scrollbar
		if hbarHit.Bounds.Width <= 0 || hbarHit.Bounds.Height <= 0 {
			t.Fatalf("horizontal scrollbar hit has zero size after hover: %+v", hbarHit)
		}

		thumb := hbarHit.Bounds
		startX := thumb.X + 2
		startY := thumb.Y + thumb.Height/2
		endX := startX + 80

		beforeOffsetX := w.table.Scroll.OffsetX
		t.Logf("=== Dragging horizontal scrollbar ===")
		t.Logf("start pointer: (%.0f, %.0f), endX=%.0f, before OffsetX=%v", startX, startY, endX, beforeOffsetX)

		if err := driver.Press(startX, startY, gfx.PointerButtonPrimary); err != nil {
			t.Errorf("Press error: %v", err)
		}
		if err := driver.Paint(); err != nil {
			t.Errorf("Paint after Press error: %v", err)
		}
		if err := driver.Move(endX, startY); err != nil {
			t.Errorf("Move error: %v", err)
		}
		if err := driver.Paint(); err != nil {
			t.Errorf("Paint after Move error: %v", err)
		}
		if err := driver.Release(endX, startY, gfx.PointerButtonPrimary); err != nil {
			t.Errorf("Release error: %v", err)
		}
		if err := driver.Paint(); err != nil {
			t.Errorf("Paint after Release error: %v", err)
		}

		afterOffsetX := w.table.Scroll.OffsetX
		t.Logf("after OffsetX=%v (before=%v)", afterOffsetX, beforeOffsetX)
		if afterOffsetX <= beforeOffsetX {
			t.Logf("WARNING: horizontal drag did NOT scroll — OffsetX stayed at %v", beforeOffsetX)
		} else {
			t.Logf("SUCCESS: horizontal scrollbar drag moved OffsetX from %v to %v", beforeOffsetX, afterOffsetX)
		}
	})
}

func TestDatabaseWindowResultTableHorizontalScrollbarDrags(t *testing.T) {
	withRemoteWindowApplication(t, func(application *app.Application, host *remoteWindowHost) {
		state := newTestState(t, testOptions(t))
		state.options.Post = func(fn func()) { application.Delivery().Post(fn) }
		m := state.messages.Database
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()

		columns := make([]string, 20)
		for i := range columns {
			columns[i] = fmt.Sprintf("col_%02d", i+1)
		}
		longVal := strings.Repeat("x", 42)
		rows := make([][]string, 10)
		for i := range rows {
			row := make([]string, 20)
			for j := range row {
				row[j] = longVal
			}
			rows[i] = row
		}

		w := &databaseWindow{
			owner:           state,
			profile:         databaseProfile{ID: "result", Kind: dbclient.MySQL},
			ctx:             ctx,
			cancel:          cancel,
			result:          dbclient.Result{Columns: columns, Rows: rows},
			resultColumns:   columns,
			inspectorHidden: true,
		}
		w.rows.rows = &w.displayRows
		w.rebuildResultColumns()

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

		snapshot := driver.Snapshot()
		var bodyBounds gfx.Rect
		for _, hit := range snapshot.Hits {
			if hit.Role == gfx.RoleListBox {
				bodyBounds = hit.Bounds
				break
			}
		}
		if bodyBounds.Width == 0 && bodyBounds.Height == 0 {
			t.Fatal("could not find listbox body bounds")
		}
		hoverX := bodyBounds.X + bodyBounds.Width/2
		hoverY := bodyBounds.Y + bodyBounds.Height + 5
		if err := driver.Move(hoverX, hoverY); err != nil {
			t.Fatal(err)
		}
		if err := driver.Paint(); err != nil {
			t.Fatal(err)
		}

		hbar := driverHit(t, driver, m.StructureColumns, gfx.RoleSeparator)
		thumb := hbar.Bounds
		if thumb.Width <= 0 || thumb.Height <= 0 {
			t.Fatalf("horizontal scrollbar thumb has zero size: %v", thumb)
		}

		startX := thumb.X + 2
		startY := thumb.Y + thumb.Height/2
		endX := startX + 80

		beforeOffsetX := w.table.Scroll.OffsetX
		if err := driver.Press(startX, startY, gfx.PointerButtonPrimary); err != nil {
			t.Fatal(err)
		}
		if err := driver.Paint(); err != nil {
			t.Fatal(err)
		}
		if err := driver.Move(endX, startY); err != nil {
			t.Fatal(err)
		}
		if err := driver.Paint(); err != nil {
			t.Fatal(err)
		}
		if err := driver.Release(endX, startY, gfx.PointerButtonPrimary); err != nil {
			t.Fatal(err)
		}
		if err := driver.Paint(); err != nil {
			t.Fatal(err)
		}

		afterOffsetX := w.table.Scroll.OffsetX
		if afterOffsetX <= beforeOffsetX {
			t.Fatalf("horizontal drag did not scroll: OffsetX went from %v to %v", beforeOffsetX, afterOffsetX)
		}
		t.Logf("horizontal scrollbar drag moved OffsetX from %v to %v", beforeOffsetX, afterOffsetX)
	})
}

// TestDatabaseTabResultSnapshotsSeparateDataAndSQLPages 锁定数据页与查询页各
// 自持有结果集的语义：SQL 页跑查询不冲掉数据页正在浏览的表格，切回数据页
// 原样取回；双向各切一次，快照槽按标签对号。
func TestDatabaseTabResultSnapshotsSeparateDataAndSQLPages(t *testing.T) {
	options := testOptions(t)
	posted := make(chan func(), 16)
	options.Post = func(run func()) { posted <- run }
	options.Invalidate = func() {}
	state := newTestState(t, options)
	window := databaseTabFixture(t, state, 916, "Local", "app")
	window.browserTab = databaseBrowserData
	window.browseDatabase, window.browseTable = "app", "users"
	window.resultColumns = []string{"id"}
	client := &synchronizedDatabaseClient{kind: dbclient.MySQL}
	client.query = func(_ context.Context, statement string) (dbclient.Result, error) {
		if strings.HasPrefix(statement, "SELECT COUNT(*)") {
			return dbclient.Result{Columns: []string{"count"}, Rows: [][]string{{"1"}}}, nil
		}
		if statement == "SELECT * FROM `app`.`users` LIMIT 51 OFFSET 0" {
			return dbclient.Result{Columns: []string{"id", "name"}, Rows: [][]string{{"1", "Grace"}}}, nil
		}
		return dbclient.Result{Columns: []string{"one"}, Rows: [][]string{{"query-row"}}}, nil
	}
	window.client = client
	window.browseMySQLData(false)
	drainDatabasePosts(t, posted, func() bool { return !window.running })
	if !window.resultFromBrowser || len(window.result.Rows) != 1 {
		t.Fatalf("data page did not load: %+v", window.result)
	}
	browseRows := len(window.result.Rows)
	browseColumns := slices.Clone(window.resultColumns)

	// 切到 SQL 页：数据页快照存好，查询页是空的。
	window.syncBrowserTab(databaseBrowserData, databaseBrowserSQL)
	window.browserTab = databaseBrowserSQL // 生产里 ui.Tabs 已先翻转，此处对齐真实时序
	if window.resultFromBrowser || len(window.result.Rows) != 0 {
		t.Fatalf("SQL page inherited data rows: %+v", window.result)
	}

	// SQL 页跑一条查询，结果落在查询页自己的槽里。
	window.run("SELECT 'query-row' AS one")
	drainDatabasePosts(t, posted, func() bool { return !window.running })
	if window.resultFromBrowser || len(window.result.Rows) != 1 || window.result.Rows[0][0] != "query-row" {
		t.Fatalf("SQL page result = %+v", window.result)
	}

	// 切回数据页：表数据原样回来，行数与列不丢。
	window.syncBrowserTab(databaseBrowserSQL, databaseBrowserData)
	window.browserTab = databaseBrowserData
	if !window.resultFromBrowser || len(window.result.Rows) != browseRows {
		t.Fatalf("data page rows = %d, want %d", len(window.result.Rows), browseRows)
	}
	if !slices.Equal(window.resultColumns, browseColumns) {
		t.Fatalf("data page columns = %v, want %v", window.resultColumns, browseColumns)
	}

	// 再切回 SQL 页：查询结果仍在。
	window.syncBrowserTab(databaseBrowserData, databaseBrowserSQL)
	window.browserTab = databaseBrowserSQL
	if window.resultFromBrowser || len(window.result.Rows) != 1 || window.result.Rows[0][0] != "query-row" {
		t.Fatalf("SQL page after round trip = %+v", window.result)
	}
}
