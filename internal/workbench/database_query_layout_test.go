package workbench

import (
	"context"
	"slices"
	"testing"
	"time"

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

// TestDatabaseQueryRunAndFormatLiveUnderEditor proves the run/format entries sit
// in the editor's own hint row below the SQL box (and above the result grid),
// not side by side with the result-grid action row.
func TestDatabaseQueryRunAndFormatLiveUnderEditor(t *testing.T) {
	options := testOptions(t)
	options.Invalidate = func() {}
	state := newTestState(t, options)
	window := databaseTabFixture(t, state, 909, "Local", "")
	window.browserTab = databaseBrowserSQL
	window.querySplit = ui.SplitterState{Pos: 280}
	window.result = dbclient.Result{Columns: []string{"id", "name"}, Rows: [][]string{{"1", "Ada"}}}
	window.resultColumns = []string{"id", "name"}
	window.rebuildResultColumns()
	state.activateDatabaseTab(window.id)

	var canvas gfx.Canvas
	state.Paint(&canvas, gfx.Size{Width: 1400, Height: 900})
	editor, ok := hitByID(&canvas, hitDatabaseWindowQuery)
	if !ok {
		t.Fatal("SQL editor was not painted")
	}
	run, ok := hitByID(&canvas, hitDatabaseWindowRun)
	if !ok {
		t.Fatal("run button was not painted")
	}
	format, ok := hitByID(&canvas, hitDatabaseWindowSQLFormat)
	if !ok {
		t.Fatal("format button was not painted")
	}
	clearQuery, ok := hitByID(&canvas, hitDatabaseWindowQueryClear)
	if !ok {
		t.Fatal("query clear button was not painted")
	}
	// 提示行在编辑器下沿之下、结果区之上；清空 SQL 紧跟格式化之后。
	if run.Bounds.Y < editor.Bounds.Bottom() || format.Bounds.Y < editor.Bounds.Bottom() {
		t.Fatalf("run (%g) or format (%g) not below the editor bottom (%g)", run.Bounds.Y, format.Bounds.Y, editor.Bounds.Bottom())
	}
	// hitByID 可能命中按钮的文本 label hit，其框比按钮本体窄；比较命中框的
	// 右缘与左缘即可验证同排先后，不依赖具体命中是按钮还是文字。
	if format.Bounds.Right() > clearQuery.Bounds.X {
		t.Fatalf("query clear (left %g) overlaps format (right %g)", clearQuery.Bounds.X, format.Bounds.Right())
	}
}

// TestDatabaseClearResultsButtonEmptiesQueryResult proves the action row's
// 清空查询结果 entry only paints with results and empties the SQL page slot
// (grid, status strip metadata) without touching the editor text.
func TestDatabaseClearResultsButtonEmptiesQueryResult(t *testing.T) {
	options := testOptions(t)
	options.Invalidate = func() {}
	state := newTestState(t, options)
	window := databaseTabFixture(t, state, 910, "Local", "")
	window.browserTab = databaseBrowserSQL
	window.setQuery("SELECT 1")
	window.result = dbclient.Result{Columns: []string{"id", "name"}, Rows: [][]string{{"1", "Ada"}}}
	window.resultColumns = []string{"id", "name"}
	window.rebuildResultColumns()
	window.resultTotal = len(window.result.Rows)
	window.storePageResult(&window.sqlPage)
	window.elapsed = 2 * time.Second
	state.activateDatabaseTab(window.id)

	var canvas gfx.Canvas
	state.Paint(&canvas, gfx.Size{Width: 1400, Height: 900})
	clear, ok := hitByID(&canvas, hitDatabaseWindowClearResults)
	if !ok {
		t.Fatal("clear-results entry was not painted although results exist")
	}
	if clear.Disabled {
		t.Fatal("clear-results entry is greyed while results are shown")
	}
	window.act(hitDatabaseWindowClearResults)
	if len(window.result.Rows) != 0 || len(window.resultColumns) != 0 {
		t.Fatalf("results survived clear: rows=%d columns=%d", len(window.result.Rows), len(window.resultColumns))
	}
	if window.sqlPage.resultColumns != nil {
		t.Fatal("sql page slot kept result columns after clear")
	}
	if window.elapsed != 0 || window.resultTotal != 0 {
		t.Fatalf("status strip metadata survived clear: elapsed=%v total=%d", window.elapsed, window.resultTotal)
	}
	if window.query.String() != "SELECT 1" {
		t.Fatalf("clear results also wiped the editor text %q", window.query.String())
	}

	// 没有结果列时动作行不再画该入口。
	window.act(hitDatabaseWindowRun)
	var empty gfx.Canvas
	state.Paint(&empty, gfx.Size{Width: 1400, Height: 900})
	if _, ok := hitByID(&empty, hitDatabaseWindowClearResults); ok {
		t.Fatal("clear-results entry painted without results")
	}
}
