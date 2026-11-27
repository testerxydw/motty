package workbench

import (
	"context"
	"encoding/hex"
	"fmt"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/headless"
	"github.com/vivaui/viva/text"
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

func TestDatabaseBrowserOrderUsesKnownColumns(t *testing.T) {
	columns := []string{"id", "select"}
	if got := databaseBrowserOrder(columns, 0, false); got != " ORDER BY `id` ASC" {
		t.Fatalf("ascending order = %q", got)
	}
	if got := databaseBrowserOrder(columns, 1, true); got != " ORDER BY `select` DESC" {
		t.Fatalf("descending order = %q", got)
	}
	for _, column := range []int{-1, 2} {
		if got := databaseBrowserOrder(columns, column, false); got != "" {
			t.Fatalf("invalid column %d produced %q", column, got)
		}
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

func TestDatabaseBrowserPaginationClampsAndTrimsLookahead(t *testing.T) {
	withRemoteWindowApplication(t, func(application *app.Application, host *remoteWindowHost) {
		state := newTestState(t, testOptions(t))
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
			browseSortColumn: -1, previewRow: -1,
		}
		w.rows.rows = &w.result.Rows
		window, err := application.OpenContentWindow(w.config(), nil)
		if err != nil {
			t.Fatal(err)
		}
		w.window = window
		state.databaseWindows = append(state.databaseWindows, w)
		defer w.close()
		w.browseMySQLData()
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
		}
		if !reflect.DeepEqual(client.queries, wantQueries) {
			t.Fatalf("queries = %q, want %q", client.queries, wantQueries)
		}
	})
}

func TestDatabaseBrowserStructureKeepsDataAndReportsOwnErrors(t *testing.T) {
	withRemoteWindowApplication(t, func(application *app.Application, host *remoteWindowHost) {
		state := newTestState(t, testOptions(t))
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		client := &fakeDatabaseClient{
			kind:   dbclient.MySQL,
			result: dbclient.Result{Columns: []string{"Table", "Create Table"}, Rows: [][]string{{"users", "CREATE TABLE `users` (`id` int)"}}},
		}
		w := &databaseWindow{
			owner: state, profile: databaseProfile{ID: "browser", Kind: dbclient.MySQL}, client: client,
			ctx: ctx, cancel: cancel, browseDatabase: "app", browseTable: "users",
			result: dbclient.Result{Columns: []string{"id"}, Rows: [][]string{{"7"}}}, resultColumns: []string{"id"},
			resultError: "data error", browseSortColumn: -1, previewRow: -1,
		}
		w.rows.rows = &w.result.Rows
		w.rebuildResultColumns()
		window, err := application.OpenContentWindow(w.config(), nil)
		if err != nil {
			t.Fatal(err)
		}
		w.window = window
		state.databaseWindows = append(state.databaseWindows, w)
		defer w.close()
		w.showMySQLStructure("app", "users")
		host.until(t, func() bool { return !w.running && w.structureText != "" })
		if w.browserTab != databaseBrowserStructure || !strings.Contains(w.structureText, "CREATE TABLE") {
			t.Fatalf("structure result = tab %d, %q", w.browserTab, w.structureText)
		}
		if !reflect.DeepEqual(w.result.Rows, [][]string{{"7"}}) || w.resultError != "data error" || w.structureError != "" {
			t.Fatalf("structure query changed data state: %+v", w)
		}
	})
}

func TestDatabaseBrowserNativeWindowPaintsNavigationAndRoutesInputs(t *testing.T) {
	withRemoteWindowApplication(t, func(application *app.Application, host *remoteWindowHost) {
		state := newTestState(t, testOptions(t))
		ctx, cancel := context.WithCancel(context.Background())
		w := &databaseWindow{
			owner: state, profile: databaseProfile{Kind: dbclient.MySQL, Name: "Local", Address: "127.0.0.1:3306"}, ctx: ctx, cancel: cancel,
			schemaDatabases: []string{"app"}, schemaTables: map[string][]string{"app": {"users"}}, schemaExpanded: map[string]bool{"app": true},
			browseDatabase: "app", browseTable: "users", resultColumns: []string{"id", "name"},
			filterOpen: true,
			result:     dbclient.Result{Columns: []string{"id", "name"}, Rows: [][]string{{"1", "Ada"}}}, resultTotal: 1,
			pagination: pagination.State{Page: 1, PageSize: 50}, browseSortColumn: -1, previewRow: -1,
		}
		w.initBrowserSchemaTree()
		w.schemaSearchField.Bind(&w.schemaSearch)
		w.filterField.Bind(&w.filterText)
		w.pagination.Jumper().Bind(&w.pageJump)
		w.rebuildBrowserSchemaRows()
		w.rebuildResultColumns()
		w.rows.rows = &w.result.Rows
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

func Example_databaseBrowserFilterWhere() {
	fmt.Println(databaseBrowserFilterWhere([]string{"name"}, "O'Brien"))
	// Output:  WHERE CONCAT_WS(' ', `name`) LIKE CONCAT('%', CONVERT(0x4f27427269656e USING utf8mb4), '%')
}
