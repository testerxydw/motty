package workbench

import (
	"testing"

	"github.com/vivaui/viva/gfx"
	"motty/internal/dbclient"
)

// TestDatabaseQueryKeepsDataPageTable covers the tab-slot regression: a query on
// the SQL page clears the shared browseTable, and switching back to the data page
// must restore the table it was browsing (toolbar state depends on it).
func TestDatabaseQueryKeepsDataPageTable(t *testing.T) {
	w, posted := sessionFixture(t, dbclient.MySQL, &fakeDatabaseClient{kind: dbclient.MySQL})
	w.browserTab = databaseBrowserData
	w.browseDatabase, w.browseTable = "app", "users"
	w.result = dbclient.Result{Columns: []string{"id", "name"}, Rows: [][]string{{"1", "Ada"}}}
	w.resultColumns = []string{"id", "name"}
	w.resultFromBrowser = true
	w.rebuildResultColumns()
	w.storePageResult(&w.dataPage)

	// The user runs a query on the SQL page.
	w.browserTab = databaseBrowserSQL
	w.run("SELECT 1")
	drainDatabasePosts(t, posted, func() bool { return !w.running })
	if w.browseTable != "" {
		t.Fatalf("query cleared the shared table name to %q, want empty on SQL page", w.browseTable)
	}

	// Back to the data page: the browsed table and its projection return.
	w.syncBrowserTab(databaseBrowserSQL, databaseBrowserData)
	w.browserTab = databaseBrowserData
	if w.browseDatabase != "app" || w.browseTable != "users" {
		t.Fatalf("data page restored %q.%q, want app.users", w.browseDatabase, w.browseTable)
	}
	if !w.resultFromBrowser || len(w.resultColumns) != 2 {
		t.Fatalf("data page result not restored: browser=%t columns=%v", w.resultFromBrowser, w.resultColumns)
	}
}

// TestDatabaseQueryDoesNotGreyDataPageActions asserts the toolbar is not disabled
// after a query round trip: the refresh/filter/sort/columns entries all depend on
// browseTable, which the page slot now restores.
func TestDatabaseQueryDoesNotGreyDataPageActions(t *testing.T) {
	options := testOptions(t)
	options.Invalidate = func() {}
	state := newTestState(t, options)
	posted := make(chan func(), 64)
	state.options.Post = func(run func()) { posted <- run }
	window := databaseTabFixture(t, state, 907, "Local", "app")
	window.browserTab = databaseBrowserData
	window.browseDatabase, window.browseTable = "app", "users"
	window.result = dbclient.Result{Columns: []string{"id", "name"}, Rows: [][]string{{"1", "Ada"}}}
	window.resultColumns = []string{"id", "name"}
	window.resultFromBrowser = true
	window.rebuildResultColumns()
	window.resultTotal = len(window.result.Rows)
	window.storePageResult(&window.dataPage)
	state.activateDatabaseTab(window.id)

	window.browserTab = databaseBrowserSQL
	window.run("SELECT 1")
	drainDatabasePosts(t, posted, func() bool { return !window.running })
	// The Tabs control swaps browserTab and then syncBrowserTab moves the page
	// data; reproduce that handoff by hand.
	window.syncBrowserTab(databaseBrowserSQL, databaseBrowserData)
	window.browserTab = databaseBrowserData

	var canvas gfx.Canvas
	state.Paint(&canvas, gfx.Size{Width: 1400, Height: 900})
	if window.browserTab != databaseBrowserData || window.browseTable != "users" {
		t.Fatalf("pre-paint state: tab=%v table=%q", window.browserTab, window.browseTable)
	}
	if len(canvas.Hits()) == 0 {
		t.Fatalf("paint produced no hits at all; database view did not paint (activeSection=%d activeTab=%d)", state.activeSection, state.database.activeTab)
	}
	for _, id := range []gfx.ID{hitDatabaseWindowDataRefresh, hitDatabaseWindowBrowserFilter, hitDatabaseWindowBrowserSort, hitDatabaseWindowBrowserColumns} {
		hit, ok := hitByID(&canvas, id)
		if !ok {
			t.Fatalf("data page action %v was not painted after query round trip (total hits %d)", id, len(canvas.Hits()))
		}
		if hit.Disabled {
			t.Fatalf("data page action %v is greyed after query round trip", id)
		}
	}
}
