package workbench

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/text"
	"motty/internal/dbclient"
)

func TestDatabaseKindLabelUsesBrandNames(t *testing.T) {
	w, _ := sessionFixture(t, dbclient.MySQL, &fakeDatabaseClient{kind: dbclient.MySQL})
	if got := w.kindLabel(); got != "MySQL" {
		t.Fatalf("mysql kindLabel = %q", got)
	}
	w.profile.Kind = dbclient.Redis
	if got := w.kindLabel(); got != "Redis" {
		t.Fatalf("redis kindLabel = %q", got)
	}
}

func TestDatabaseHeaderFilterEnterApplies(t *testing.T) {
	w, posted := sessionFixture(t, dbclient.MySQL, &fakeDatabaseClient{kind: dbclient.MySQL})
	w.profile.ReadOnly = false
	w.browseTable = "users"
	w.browseDatabase = "motty_acc"
	w.result = dbclient.Result{Columns: []string{"id", "name"}}
	w.resultColumns = []string{"id", "name"}
	w.resultFromBrowser = true
	w.rebuildResultColumns()
	w.openHeaderBrowserFilter("name")
	if w.headerFilterFocus != "name" {
		t.Fatalf("headerFilterFocus = %q, want the funnel's column", w.headerFilterFocus)
	}
	// 表头漏斗走列条件模式：值草稿就位后走应用的 act 分支，与值框内 Enter 同一条路径。
	w.filterMode = databaseFilterColumns
	w.filterValues[0].ReplaceRange(text.Range{Start: 0, End: w.filterValues[0].RuneCount()}, "Bob")
	client := &fakeDatabaseClient{kind: dbclient.MySQL, onQuery: func(statement string) dbclient.Result {
		if strings.Contains(statement, "COUNT(") {
			return dbclient.Result{Columns: []string{"COUNT(*)"}, Rows: [][]string{{"2"}}}
		}
		return dbclient.Result{Columns: []string{"id", "name"}, Rows: [][]string{{"1", "Bob"}, {"2", "Bob"}}}
	}}
	w.client = client
	w.act(hitDatabaseWindowFilterApply)
	drainDatabasePosts(t, posted, func() bool { return !w.running })
	if len(w.appliedConditions) != 1 || w.appliedConditions[0].column != "name" {
		t.Fatalf("applied conditions = %+v", w.appliedConditions)
	}
	if w.resultError != "" {
		t.Fatalf("apply errored: %q", w.resultError)
	}
}

func TestDatabaseWindowF5RefreshesDataTab(t *testing.T) {
	w, posted := sessionFixture(t, dbclient.MySQL, &fakeDatabaseClient{kind: dbclient.MySQL})
	w.browserTab = databaseBrowserData
	w.browseTable = "users"
	w.browseDatabase = "motty_acc"
	w.result = dbclient.Result{Columns: []string{"id"}, Rows: [][]string{{"1"}}}
	w.resultColumns = []string{"id"}
	w.resultFromBrowser = true
	w.rebuildResultColumns()
	if !w.refreshCurrentTab() {
		t.Fatal("data tab did not schedule a refresh")
	}
	if !w.running {
		t.Fatal("refresh did not start a query")
	}
	drainDatabasePosts(t, posted, func() bool { return !w.running })
	// SQL 结果页无刷新语义，F5 不处理。
	w.browserTab = databaseBrowserSQL
	if w.refreshCurrentTab() {
		t.Fatal("SQL tab claimed a refresh")
	}
	// Redis 数据页同样刷新。
	redisWindow, redisPosted := sessionFixture(t, dbclient.Redis, &fakeDatabaseClient{kind: dbclient.Redis})
	redisWindow.browserTab = databaseBrowserData
	redisWindow.resetRedisBrowser()
	if !redisWindow.refreshCurrentTab() {
		t.Fatal("redis data tab did not schedule a refresh")
	}
	drainDatabasePosts(t, redisPosted, func() bool { return !redisWindow.running })
	// 无连接时 F5 保持未处理。
	redisWindow.client = nil
	if redisWindow.refreshCurrentTab() {
		t.Fatal("F5 scheduled a refresh without a client")
	}
}

func TestDatabaseWindowF5KeyEventRoutesToShortcut(t *testing.T) {
	w, _ := sessionFixture(t, dbclient.MySQL, &fakeDatabaseClient{kind: dbclient.MySQL})
	w.browserTab = databaseBrowserStructure
	// 无表时 F5 不处理，事件落回默认路由。
	if result := w.shortcut(gfx.KeyEvent{Key: gfx.KeyF5}); result.Handled {
		t.Fatal("F5 was handled without a table to refresh")
	}
}

func TestDatabaseRedisDeleteEntryFollowsSelection(t *testing.T) {
	w, _ := sessionFixture(t, dbclient.Redis, &fakeDatabaseClient{kind: dbclient.Redis})
	w.resetRedisBrowser()
	w.redisBrowser.rows = [][]string{{"key:a", "string", "—"}, {"key:b", "set", "—"}, {"key:c", "list", "—"}}
	m := w.owner.messages.Database
	// 无勾选时单入口是「删除键」；勾选后变成「删除选中 (N)」，不再并列两个按钮。
	if got := w.redisDeleteActionLabel(); got != m.DeleteKey {
		t.Fatalf("single-delete label = %q", got)
	}
	w.redisBrowser.selectedKeys["key:b"] = true
	if got := w.redisDeleteActionLabel(); got != m.RedisDeleteSelected+" (1)" {
		t.Fatalf("batch label = %q", got)
	}
	// 勾选存在即走批量路径（勾选集合是删除范围），未勾选才走单键。
	if !w.redisDeleteActionBatch() {
		t.Fatal("a checked key should take the batch path")
	}
	w.redisBrowser.selectedKeys["key:c"] = true
	if !w.redisDeleteActionBatch() {
		t.Fatal("multiple selected keys should take the batch path")
	}
}

func TestDatabaseBrowserActionsGrouping(t *testing.T) {
	options := testOptions(t)
	options.Invalidate = func() {}
	state := newTestState(t, options)
	window := databaseTabFixture(t, state, 907, "Local", "app")
	window.browserTab = databaseBrowserData
	window.browseDatabase, window.browseTable = "app", "users"
	window.result = dbclient.Result{Columns: []string{"id", "name"}, Rows: [][]string{{"1", "Ada"}}}
	window.resultColumns = []string{"id", "name"}
	window.resultFromBrowser = true
	window.rebuildResultColumns()
	window.resultTotal = len(window.result.Rows)
	state.activateDatabaseTab(window.id)
	var canvas gfx.Canvas
	state.Paint(&canvas, gfx.Size{Width: 1400, Height: 900})
	// 视图组与行组的代表按钮同帧可画，动作行分组后入口仍齐全。
	for _, id := range []gfx.ID{hitDatabaseWindowDataRefresh, hitDatabaseWindowBrowserFilter, hitDatabaseWindowBrowserColumns, hitDatabaseWindowAddRow, hitDatabaseWindowExport, hitDatabaseWindowInspectorToggle} {
		if _, ok := hitByID(&canvas, id); !ok {
			t.Fatalf("grouped action %v was not painted", id)
		}
	}
	// 批量按钮仅在结果多选时出现：无勾选时不画 BatchSet。
	if _, ok := hitByID(&canvas, hitDatabaseWindowBatchSet); ok {
		t.Fatal("batch entry was painted without a selection")
	}
}

// TestDatabaseQueryResultCellClickShowsInspector covers the SQL result page:
// clicking a result cell reveals the shared inspector, and the new toolbar
// toggle can reopen it after the user closed the panel.
func TestDatabaseQueryResultCellClickShowsInspector(t *testing.T) {
	withRemoteWindowApplication(t, func(application *app.Application, host *remoteWindowHost) {
		state := newTestState(t, testOptions(t))
		state.options.Post = func(fn func()) { application.Delivery().Post(fn) }
		client := &fakeDatabaseClient{kind: dbclient.MySQL, result: dbclient.Result{
			Columns: []string{"id", "name"}, Rows: [][]string{{"1", "Ada"}, {"2", "Grace"}}, Nulls: [][]bool{{false, false}, {false, false}},
		}}
		w := &databaseWindow{
			owner: state, profile: databaseProfile{ID: "database_sql_inspector", Name: "Local", Kind: dbclient.MySQL},
			client: client, ctx: context.Background(), cancel: func() {}, browserTab: databaseBrowserSQL,
			result: client.result, resultColumns: slices.Clone(client.result.Columns),
			dataPanel: databasePanelNone, inspectorHidden: true,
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
		// 点结果表格里一个可视数据列的单元格：用列头矩形定位列、行命中定位行，
		// 不依赖 lead（复选框列）偏移的具体列号。
		var target gfx.Rect
		for c := 1; c < len(w.columns); c++ {
			if rect, ok := w.table.HeaderRect(c); ok && rect.Width > 0 {
				target = rect
				break
			}
		}
		if target.Width == 0 {
			t.Fatal("no data column header was painted")
		}
		var row1 gfx.Hit
		for _, h := range driver.Snapshot().Hits {
			if h.ID.Scope() == hitDatabaseWindowRows && h.Bounds.Y > target.Y {
				if row1.Bounds.Width == 0 || h.Bounds.Y < row1.Bounds.Y {
					row1 = h
				}
			}
		}
		if row1.Bounds.Width == 0 {
			t.Fatal("query result rows were not painted")
		}
		if err := driver.Click(target.X+target.Width/2, row1.Bounds.Y+row1.Bounds.Height/2); err != nil {
			t.Fatal(err)
		}
		if w.inspectorHidden || w.previewRow < 0 || w.previewColumn < 0 {
			t.Fatalf("click should preview a cell: hidden=%t row=%d col=%d", w.inspectorHidden, w.previewRow, w.previewColumn)
		}
		// Close the panel, then reopen it from the query toolbar toggle.
		w.inspectorHidden = true
		if err := driver.Paint(); err != nil {
			t.Fatal(err)
		}
		toggle := driverHit(t, driver, state.messages.Database.ToggleInspector, gfx.RoleButton)
		driverClick(t, driver, toggle)
		if w.inspectorHidden {
			t.Fatal("the toggle should reopen the inspector")
		}
	})
}

// TestDatabaseRedisConnectLoadsKeyspace covers the reported gap: the connect
// success callback runs only rebuildBrowserSchemaRows + loadBrowserSchema, which
// both no-op for Redis, so the key space stayed empty until the user switched a
// database or pressed refresh. The callback must load the key space directly.
func TestDatabaseRedisConnectLoadsKeyspace(t *testing.T) {
	client := &fakeDatabaseClient{kind: dbclient.Redis, result: dbclient.Result{
		Columns: []string{"Cursor", "Key"}, Cursor: "0", Rows: [][]string{{"0", "first"}},
	}}
	w, _ := sessionFixture(t, dbclient.Redis, client)
	w.resetRedisBrowser()
	if w.schemaMode {
		t.Fatal("fixture should start without a loaded schema mode")
	}
	// loadBrowserSchema is the only schema loader the connect callback calls; it
	// must load Redis keys instead of returning early for the non-MySQL kind.
	w.browserTab = databaseBrowserData
	w.loadBrowserSchema("")
	if !w.running && len(w.redisBrowser.keys) == 0 && w.redisBrowser.error == "" {
		t.Fatal("loadBrowserSchema did not start a Redis key space scan")
	}
}
