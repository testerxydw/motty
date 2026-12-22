package workbench

import (
	"context"
	"reflect"
	"testing"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
	"github.com/vivaui/viva/ui/pagination"
	"motty/internal/dbclient"
)

func newDatabasePageSyncWindow(t *testing.T, application *app.Application, host *remoteWindowHost, sqlResult dbclient.Result, sqlColumns []string) (*State, *databaseWindow, *app.Driver) {
	t.Helper()
	state := newTestState(t, testOptions(t))
	state.options.Post = func(fn func()) { application.Delivery().Post(fn) }
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	client := &fakeDatabaseClient{kind: dbclient.MySQL}
	w := &databaseWindow{
		owner: state, profile: databaseProfile{ID: "browser", Kind: dbclient.MySQL, Name: "Local", Address: "127.0.0.1:3306"},
		client: client, ctx: ctx, cancel: cancel, generation: 1,
		schemaDatabases: []string{"app"}, schemaTables: map[string][]string{"app": {"users"}},
		schemaExpanded: map[string]bool{"app": true}, browserSidebar: ui.SplitterState{Pos: 224},
		pagination: pagination.State{Page: 1, PageSize: 50}, previewRow: -1,
	}
	w.initBrowserSchemaTree()
	w.schemaSearchField.Bind(&w.schemaSearch)
	w.filterField.Bind(&w.filterText)
	w.pagination.Jumper().Bind(&w.pageJump)
	w.queryField.Bind(&w.query)
	w.rebuildBrowserSchemaRows()

	w.result = dbclient.Result{Columns: []string{"data_id"}, Rows: [][]string{{"data-cell"}}}
	w.resultColumns = []string{"data_id"}
	w.resultView = databaseDefaultColumnView(w.resultColumns)
	w.resultFromBrowser = true
	w.browseDatabase, w.browseTable = "app", "users"
	w.resultTotal = 1
	w.rebuildResultColumns()
	w.storePageResult(&w.dataPage)

	w.result = sqlResult
	w.resultColumns = sqlColumns
	w.resultView = databaseColumnView{}
	w.resultFromBrowser = false
	w.browseDatabase, w.browseTable = "", ""
	w.resultTotal = len(sqlResult.Rows)
	w.rebuildResultColumns()
	w.storePageResult(&w.sqlPage)

	w.browserTab = databaseBrowserData
	w.loadPageResult(&w.dataPage)
	w.structureDatabase, w.structureTable = "app", "users"
	w.structureGeneration, w.structureClient = 1, client
	w.structureCompleted = true
	w.structureFieldRows = [][]string{{"field_id", "int", "NO", "PRI", "NULL", "", ""}}
	w.structureIndexRows = [][]string{{"PRIMARY", "Yes", "field_id", "BTREE", ""}}

	window, err := application.OpenContentWindow(w.config(), nil)
	if err != nil {
		t.Fatal(err)
	}
	w.window = window
	state.database.windows = append(state.database.windows, w)
	t.Cleanup(w.close)
	driver := nativeWindowDriver(t, host.windows[0].config)
	if err := driver.Resize(1400, 900); err != nil {
		t.Fatal(err)
	}
	if err := driver.Paint(); err != nil {
		t.Fatal(err)
	}
	return state, w, driver
}

func assertDatabasePageSlotProjection(t *testing.T, w *databaseWindow, tab databaseBrowserTab, wantCell string) {
	t.Helper()
	if w.browserTab != tab {
		t.Fatalf("browser tab = %v, want %v", w.browserTab, tab)
	}
	page := w.pageResult(tab)
	switch {
	case !reflect.DeepEqual(w.result, page.result):
		t.Fatalf("result projection mismatch on tab %v: got %+v want %+v", tab, w.result, page.result)
	case !reflect.DeepEqual(w.resultColumns, page.resultColumns):
		t.Fatalf("columns mismatch on tab %v: got %v want %v", tab, w.resultColumns, page.resultColumns)
	case !reflect.DeepEqual(w.displayColumns, page.displayColumns):
		t.Fatalf("display columns mismatch on tab %v: got %v want %v", tab, w.displayColumns, page.displayColumns)
	case !reflect.DeepEqual(w.displayRows, page.displayRows):
		t.Fatalf("display rows mismatch on tab %v: got %v want %v", tab, w.displayRows, page.displayRows)
	case w.resultFromBrowser != page.fromBrowser:
		t.Fatalf("result source mismatch on tab %v: got %t want %t", tab, w.resultFromBrowser, page.fromBrowser)
	case w.browseDatabase != page.browseDatabase || w.browseTable != page.browseTable:
		t.Fatalf("browse target mismatch on tab %v: got %q.%q want %q.%q", tab, w.browseDatabase, w.browseTable, page.browseDatabase, page.browseTable)
	case w.resultTotal != page.resultTotal:
		t.Fatalf("result total mismatch on tab %v: got %d want %d", tab, w.resultTotal, page.resultTotal)
	case w.resultError != page.error || w.actionError != page.actionError:
		t.Fatalf("errors mismatch on tab %v: got %q/%q want %q/%q", tab, w.resultError, w.actionError, page.error, page.actionError)
	case w.elapsed != page.elapsed:
		t.Fatalf("elapsed mismatch on tab %v: got %v want %v", tab, w.elapsed, page.elapsed)
	case !reflect.DeepEqual(w.resultSelection, page.selection):
		t.Fatalf("selection mismatch on tab %v: got %+v want %+v", tab, w.resultSelection, page.selection)
	}
	if wantCell == "" {
		if len(w.result.Rows) != 0 {
			t.Fatalf("tab %v projection = %+v, want empty", tab, w.result.Rows)
		}
		return
	}
	if len(w.result.Rows) == 0 || databaseResultCell(w.result, 0, 0) != wantCell {
		t.Fatalf("tab %v cell = %+v, want %q", tab, w.result.Rows, wantCell)
	}
}

func pageSyncHasText(driver *app.Driver, want string) bool {
	for _, text := range driver.Snapshot().Texts {
		if text.Value == want {
			return true
		}
	}
	return false
}

func pageSyncHasHit(driver *app.Driver, id gfx.ID) bool {
	for _, hit := range driver.Snapshot().Hits {
		if hit.ID == id {
			return true
		}
	}
	return false
}

func TestDatabaseBrowserUITabSwitchSynchronizesPageProjection(t *testing.T) {
	withRemoteWindowApplication(t, func(application *app.Application, host *remoteWindowHost) {
		state, w, driver := newDatabasePageSyncWindow(t, application, host, dbclient.Result{}, nil)
		m := state.messages.Database
		title := databaseQualifiedMySQLTable("app", "users")
		assertDatabasePageSlotProjection(t, w, databaseBrowserData, "data-cell")
		if !pageSyncHasText(driver, "data-cell") || !pageSyncHasText(driver, title) {
			t.Fatalf("initial data page was not painted: %+v", driver.Snapshot().Texts)
		}
		if hitOf(t, driver, hitDatabaseWindowExport).Disabled {
			t.Fatal("data export was disabled with data rows")
		}

		driverClick(t, driver, driverHit(t, driver, m.Query, gfx.RoleTab))
		if err := driver.Paint(); err != nil {
			t.Fatal(err)
		}
		assertDatabasePageSlotProjection(t, w, databaseBrowserSQL, "")
		if pageSyncHasText(driver, "data-cell") || pageSyncHasText(driver, title) {
			t.Fatalf("data page content was painted after switching to query: %+v", driver.Snapshot().Texts)
		}
		if !pageSyncHasText(driver, "SQL") || !pageSyncHasText(driver, m.EmptyResult) {
			t.Fatalf("query page title/status was not painted from its projection: %+v", driver.Snapshot().Texts)
		}
		if !hitOf(t, driver, hitDatabaseWindowExport).Disabled {
			t.Fatal("query export was enabled with an empty projection")
		}
		if pageSyncHasHit(driver, hitDatabaseWindowBrowserFilter) {
			t.Fatal("data page filter action was painted on the query page")
		}

		driverClick(t, driver, driverHit(t, driver, m.Structure, gfx.RoleTab))
		if err := driver.Paint(); err != nil {
			t.Fatal(err)
		}
		if w.browserTab != databaseBrowserStructure {
			t.Fatalf("browser tab after structure click = %v", w.browserTab)
		}
		if !reflect.DeepEqual(w.result, w.sqlPage.result) || !reflect.DeepEqual(w.resultColumns, w.sqlPage.resultColumns) {
			t.Fatalf("structure switch changed the shared query projection: %+v %v", w.result, w.resultColumns)
		}
		if !pageSyncHasText(driver, m.TableStructure) || !pageSyncHasText(driver, "field_id") || !pageSyncHasText(driver, title) {
			t.Fatalf("structure page was not painted from its dedicated state: %+v", driver.Snapshot().Texts)
		}
		if pageSyncHasText(driver, "data-cell") || pageSyncHasText(driver, "SQL") {
			t.Fatalf("old page content was painted on structure page: %+v", driver.Snapshot().Texts)
		}
		if hitOf(t, driver, hitDatabaseWindowDesigner).Disabled {
			t.Fatal("structure designer was disabled with loaded fields")
		}
		if pageSyncHasHit(driver, hitDatabaseWindowExport) {
			t.Fatal("data/query export action was painted on the structure page")
		}

		driverClick(t, driver, driverHit(t, driver, m.Data, gfx.RoleTab))
		if err := driver.Paint(); err != nil {
			t.Fatal(err)
		}
		assertDatabasePageSlotProjection(t, w, databaseBrowserData, "data-cell")
		if !pageSyncHasText(driver, "data-cell") || !pageSyncHasText(driver, title) {
			t.Fatalf("data page projection was not restored: %+v", driver.Snapshot().Texts)
		}
		if hitOf(t, driver, hitDatabaseWindowExport).Disabled {
			t.Fatal("data export was disabled after returning to data page")
		}
	})
}

func TestDatabaseBrowserSameFrameTabSwitchesUseFinalTarget(t *testing.T) {
	withRemoteWindowApplication(t, func(application *app.Application, host *remoteWindowHost) {
		state, w, driver := newDatabasePageSyncWindow(t, application, host,
			dbclient.Result{Columns: []string{"sql_id"}, Rows: [][]string{{"sql-cell"}}}, []string{"sql_id"})
		m := state.messages.Database
		assertDatabasePageSlotProjection(t, w, databaseBrowserData, "data-cell")

		w.setBrowserTab(databaseBrowserSQL)
		w.setBrowserTab(databaseBrowserStructure)
		w.setBrowserTab(databaseBrowserSQL)
		if err := driver.Paint(); err != nil {
			t.Fatal(err)
		}
		assertDatabasePageSlotProjection(t, w, databaseBrowserSQL, "sql-cell")
		if !pageSyncHasText(driver, "sql-cell") || pageSyncHasText(driver, "data-cell") || pageSyncHasText(driver, "field_id") {
			t.Fatalf("same-frame switches painted a stale page: %+v", driver.Snapshot().Texts)
		}
		if hitOf(t, driver, hitDatabaseWindowExport).Disabled {
			t.Fatal("query export was disabled with query rows")
		}
		if !pageSyncHasHit(driver, hitDatabaseWindowClearResults) {
			t.Fatal("query clear-results action was not painted from the query projection")
		}

		w.browserTabChoice = databaseBrowserData
		w.browserTabChoice = databaseBrowserStructure
		w.applyBrowserTabChoice()
		if err := driver.Paint(); err != nil {
			t.Fatal(err)
		}
		if w.browserTab != databaseBrowserStructure {
			t.Fatalf("deferred choice applied %v, want structure", w.browserTab)
		}
		if !pageSyncHasText(driver, m.TableStructure) || !pageSyncHasText(driver, "field_id") ||
			pageSyncHasText(driver, "sql-cell") || pageSyncHasText(driver, "data-cell") {
			t.Fatalf("deferred choice painted a stale page: %+v", driver.Snapshot().Texts)
		}
		if !reflect.DeepEqual(w.dataPage.result.Rows, [][]string{{"data-cell"}}) ||
			!reflect.DeepEqual(w.sqlPage.result.Rows, [][]string{{"sql-cell"}}) {
			t.Fatalf("slots were not preserved across deferred choices: data=%v sql=%v", w.dataPage.result.Rows, w.sqlPage.result.Rows)
		}

		w.browserTabChoice = databaseBrowserData
		w.browserTabChoice = databaseBrowserSQL
		w.applyBrowserTabChoice()
		if err := driver.Paint(); err != nil {
			t.Fatal(err)
		}
		assertDatabasePageSlotProjection(t, w, databaseBrowserSQL, "sql-cell")
		if !pageSyncHasText(driver, "sql-cell") || pageSyncHasText(driver, "data-cell") || pageSyncHasText(driver, "field_id") {
			t.Fatalf("final deferred choice did not paint the SQL page: %+v", driver.Snapshot().Texts)
		}
	})
}
