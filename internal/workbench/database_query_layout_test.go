package workbench

import (
	"context"
	"slices"
	"testing"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
	"motty/internal/dbclient"
)

// TestDatabaseQueryPageLayoutKeepsEditorOpen proves the query page layout keeps
// the SQL editor (hitDatabaseWindowQuery) usable in its own row above the action
// bar (hitDatabaseWindowRun): the reported regression was the editor being
// squeezed by the button row after running a query.
func TestDatabaseQueryPageLayoutKeepsEditorOpen(t *testing.T) {
	withRemoteWindowApplication(t, func(application *app.Application, host *remoteWindowHost) {
		state := newTestState(t, testOptions(t))
		state.options.Post = func(fn func()) { application.Delivery().Post(fn) }
		client := &fakeDatabaseClient{kind: dbclient.MySQL, result: dbclient.Result{
			Columns: []string{"id", "name"}, Rows: [][]string{{"1", "Ada"}, {"2", "Grace"}}, Nulls: [][]bool{{false, false}, {false, false}},
		}}
		w := &databaseWindow{
			owner: state, profile: databaseProfile{ID: "database_query_layout", Name: "Local", Kind: dbclient.MySQL},
			client: client, ctx: context.Background(), cancel: func() {}, browserTab: databaseBrowserSQL,
			result: client.result, resultColumns: slices.Clone(client.result.Columns),
			dataPanel: databasePanelNone, inspectorHidden: true,
			querySplit:     ui.SplitterState{Pos: 280},
			browserSidebar: ui.SplitterState{Pos: 224},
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
		if err := driver.Paint(); err != nil {
			t.Fatal(err)
		}
		snapshot := driver.Snapshot()
		var editor, run gfx.Hit
		for _, hit := range snapshot.Hits {
			if hit.ID == hitDatabaseWindowQuery {
				editor = hit
			}
			if hit.ID == hitDatabaseWindowRun {
				run = hit
			}
		}
		if editor.Bounds.Width == 0 {
			t.Fatal("SQL editor was not painted")
		}
		if run.Bounds.Width == 0 {
			t.Fatal("action row was not painted")
		}
		if editor.Bounds.Height < 120 {
			t.Fatalf("SQL editor squeezed to %gpx; want a usable editor", editor.Bounds.Height)
		}
		if run.Bounds.Y < editor.Bounds.Y {
			t.Fatalf("action row (%g) sits above the editor (%g): editor overlapped", run.Bounds.Y, editor.Bounds.Y)
		}
	})
}

// TestDatabaseQueryPageEditorSurvivesShortWindow proves the query pane minimum
// keeps the editor usable: the SQL editor is driven by querySplit.Pos, and on a
// short window the result pane's minimum must not eat the editor below a usable
// height.
func TestDatabaseQueryPageEditorSurvivesShortWindow(t *testing.T) {
	options := testOptions(t)
	options.Invalidate = func() {}
	state := newTestState(t, options)
	window := databaseTabFixture(t, state, 908, "Local", "")
	window.browserTab = databaseBrowserSQL
	window.result = dbclient.Result{Columns: []string{"id", "name"}, Rows: [][]string{{"1", "Ada"}}}
	window.resultColumns = []string{"id", "name"}
	window.rebuildResultColumns()
	state.activateDatabaseTab(window.id)

	for _, height := range []float32{900, 620} {
		var canvas gfx.Canvas
		state.Paint(&canvas, gfx.Size{Width: 1400, Height: height})
		hit, ok := hitByID(&canvas, hitDatabaseWindowQuery)
		if !ok {
			t.Fatalf("height %g: SQL editor was not painted", height)
		}
		if hit.Bounds.Height < 150 {
			t.Fatalf("height %g: SQL editor squeezed to %gpx; the query pane minimum must keep it usable", height, hit.Bounds.Height)
		}
	}
}
