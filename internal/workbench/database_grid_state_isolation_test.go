//go:build darwin || windows || linux

package workbench

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/headless"
	"github.com/vivaui/viva/text"
	"motty/internal/dbclient"
)

func gridStateIsolationData(rows, columns int) ([]string, [][]string) {
	names := make([]string, 0, columns)
	for index := range columns {
		names = append(names, strings.Join([]string{"col", string(rune('a' + index))}, "_"))
	}
	data := make([][]string, 0, rows)
	for row := range rows {
		cells := make([]string, 0, columns)
		for column := range columns {
			cells = append(cells, strings.Join([]string{"v", string(rune('a' + row)), string(rune('a' + column))}, ""))
		}
		data = append(data, cells)
	}
	return names, data
}

// 数据页滚动并排序后切查询页执行查询：查询结果不得带着数据页的排序箭头、
// 滚动位置或多选行为；切回数据页要恢复原滚动、排序指示与选择。
func TestDatabaseGridStateIsolatedAcrossTabSwitch(t *testing.T) {
	client := &sessionDatabaseClient{kind: dbclient.MySQL}
	client.query = func(_ context.Context, statement string, _ int) (dbclient.Result, error) {
		switch {
		case strings.HasPrefix(statement, "SELECT COUNT(*)"):
			return dbclient.Result{Columns: []string{"count"}, Rows: [][]string{{"6"}}}, nil
		case strings.HasPrefix(statement, "SHOW INDEX FROM"):
			return dbclient.Result{}, nil
		case strings.HasPrefix(statement, "SELECT 7"):
			return dbclient.Result{Columns: []string{"one"}, Rows: [][]string{{"x"}, {"y"}, {"z"}}}, nil
		default:
			return dbclient.Result{}, errors.New("unexpected query " + statement)
		}
	}
	w, posted := sessionFixture(t, dbclient.MySQL, client)
	w.profile.Database = "app"
	names, data := gridStateIsolationData(40, 3)
	client.query = func(_ context.Context, statement string, _ int) (dbclient.Result, error) {
		switch {
		case strings.HasPrefix(statement, "SELECT COUNT(*)"):
			return dbclient.Result{Columns: []string{"count"}, Rows: [][]string{{"40"}}}, nil
		case strings.HasPrefix(statement, "SHOW INDEX FROM"):
			return dbclient.Result{}, nil
		default:
			return dbclient.Result{Columns: names, Rows: data}, nil
		}
	}
	w.browseDatabase, w.browseTable = "app", "users"
	w.dataPage.browseDatabase, w.dataPage.browseTable = "app", "users"
	w.browseMySQLData(true)
	drainDatabasePosts(t, posted, func() bool { return !w.browseRunning && len(w.result.Rows) == 40 })

	w.owner.activateDatabaseTab(w.id)
	session, err := headless.Open(app.Config{
		Title: "grid state isolation", Width: 1100, Height: 760,
		Paint: w.owner.Paint, OnPointer: w.owner.Pointer, OnKey: w.owner.Key,
		OnShortcut: w.owner.Shortcut, OnScroll: w.owner.Scroll, OnResize: w.owner.Resize,
	}, nil, headless.Options{Scale: 1})
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()
	if err := session.Wait(150 * time.Millisecond); err != nil {
		t.Fatal(err)
	}
	cell, ok := w.table.CellRect(0, 1)
	if !ok {
		t.Fatal("the data grid has no cell rect")
	}

	// 点第 0 行行号列选中该行（多选 Selection 记录），滚到表的中部，再点
	// 第 2 列表头升序：行选择要在滚动前点，滚动后第 0 行已出视口。表头点击
	// 会触发一次数据刷新（既有行为，刷新清空行选择），刷新后重新点选。
	rowRect, ok := w.table.CellRect(0, 0)
	if !ok {
		t.Fatal("the data grid has no row-number cell rect")
	}
	if err := session.Click(rowRect.X+rowRect.Width/2, rowRect.Y+rowRect.Height/2); err != nil {
		t.Fatal(err)
	}
	if err := session.Wait(80 * time.Millisecond); err != nil {
		t.Fatal(err)
	}
	if w.table.Selected() != 0 || w.resultSelection.Len() == 0 {
		t.Fatalf("row click did not select row 0: selected=%d keys=%d", w.table.Selected(), w.resultSelection.Len())
	}
	if err := session.Scroll(gfx.ScrollEvent{X: cell.X + 40, Y: cell.Y + 40, DeltaY: 500}); err != nil {
		t.Fatal(err)
	}
	if err := session.Wait(80 * time.Millisecond); err != nil {
		t.Fatal(err)
	}
	if w.table.Scroll.Offset <= 0 {
		t.Fatalf("the data grid did not scroll: %+v", w.table.Scroll)
	}
	header, ok := w.table.HeaderRect(2)
	if !ok {
		t.Fatal("the data grid has no header rect for column 2")
	}
	if err := session.Click(header.X+header.Width/2, header.Y+header.Height/2); err != nil {
		t.Fatal(err)
	}
	if err := session.Wait(150 * time.Millisecond); err != nil {
		t.Fatal(err)
	}
	column, _, sorted := w.table.Sort()
	if !sorted || column != 2 {
		t.Fatalf("header click did not sort: column=%d sorted=%t", column, sorted)
	}
	// 刷新回调投递在 posted 通道里，先抽干再滚回顶部重选。
	drainDatabasePosts(t, posted, func() bool { return !w.browseRunning })
	// 刷新后行选择被清空是既有行为：滚回顶部重新点选可见首行，作为跨页基线。
	// 刷新回调刚在 drainDatabasePosts 里执行，先补一帧让快照带新几何。
	if err := session.Frame(); err != nil {
		t.Fatal(err)
	}
	if err := session.Scroll(gfx.ScrollEvent{X: cell.X + 40, Y: cell.Y + 40, DeltaY: -5000}); err != nil {
		t.Fatal(err)
	}
	if err := session.Wait(80 * time.Millisecond); err != nil {
		t.Fatal(err)
	}
	var rowHit gfx.Hit
	for _, hit := range session.Snapshot().Hits {
		if hit.ID.Scope() == hitDatabaseWindowRows && hit.Bounds.Width > 0 {
			if rowHit.Bounds.Width == 0 || hit.Bounds.Y < rowHit.Bounds.Y {
				rowHit = hit
			}
		}
	}
	if rowHit.Bounds.Width == 0 {
		t.Fatal("the data grid rows were not painted after the sort refresh")
	}
	if err := session.Click(rowHit.Bounds.X+8, rowHit.Bounds.Y+rowHit.Bounds.Height/2); err != nil {
		t.Fatal(err)
	}
	if err := session.Wait(80 * time.Millisecond); err != nil {
		t.Fatal(err)
	}
	wantSort := w.headerSort
	wantScroll := w.table.Scroll
	wantSelection := w.table.Selected()
	if wantSelection != 0 || w.resultSelection.Len() == 0 {
		t.Fatalf("reselect after sort refresh failed: selected=%d keys=%d", wantSelection, w.resultSelection.Len())
	}

	// 切查询页，执行查询。
	w.setBrowserTab(databaseBrowserSQL)
	w.query.ReplaceRange(text.Range{Start: 0, End: w.query.RuneCount()}, "SELECT 7")
	w.act(hitDatabaseWindowRun)
	drainDatabasePosts(t, posted, func() bool { return !w.running })
	if len(w.result.Rows) != 40 {
		t.Fatalf("query result rows = %d", len(w.result.Rows))
	}
	if column, _, sorted := w.table.Sort(); sorted {
		t.Fatalf("query grid inherited the data sort indicator: column=%d", column)
	}
	if w.table.Scroll.Offset != 0 {
		t.Fatalf("query grid inherited the data scroll offset %v", w.table.Scroll.Offset)
	}
	if w.table.Selection != nil {
		t.Fatal("query grid inherited the data multi-select selection")
	}
	if w.headerSort.active {
		t.Fatalf("query page headerSort = %+v", w.headerSort)
	}

	// 切回数据页：滚动、排序指示与选择恢复。
	w.setBrowserTab(databaseBrowserData)
	column, descending, sorted := w.table.Sort()
	if !sorted || column != wantSort.column || descending != wantSort.descending {
		t.Fatalf("data sort indicator not restored: column=%d descending=%t sorted=%t", column, descending, sorted)
	}
	if w.headerSort != wantSort {
		t.Fatalf("data headerSort = %+v, want %+v", w.headerSort, wantSort)
	}
	if w.table.Scroll.Offset != wantScroll.Offset {
		t.Fatalf("data scroll offset = %v, want %v", w.table.Scroll.Offset, wantScroll.Offset)
	}
	if w.table.Selected() != wantSelection {
		t.Fatalf("data selected row = %d, want %d", w.table.Selected(), wantSelection)
	}
	if w.resultSelection.Len() == 0 {
		t.Fatal("data checkbox selection was not restored")
	}
}

// 查询页点单元格不得关掉数据页打开的面板；数据页点单元格仍收起面板。
func TestDatabaseQueryCellClickKeepsDataPagePanels(t *testing.T) {
	client := &sessionDatabaseClient{kind: dbclient.MySQL}
	client.query = func(_ context.Context, statement string, _ int) (dbclient.Result, error) {
		switch {
		case strings.HasPrefix(statement, "SELECT COUNT(*)"):
			return dbclient.Result{Columns: []string{"count"}, Rows: [][]string{{"2"}}}, nil
		case strings.HasPrefix(statement, "SHOW INDEX FROM"):
			return dbclient.Result{}, nil
		case strings.HasPrefix(statement, "SELECT 7"):
			return dbclient.Result{Columns: []string{"one"}, Rows: [][]string{{"x"}, {"y"}}}, nil
		default:
			return dbclient.Result{}, errors.New("unexpected query " + statement)
		}
	}
	w, posted := sessionFixture(t, dbclient.MySQL, client)
	w.profile.Database = "app"
	names, data := gridStateIsolationData(2, 3)
	client.query = func(_ context.Context, statement string, _ int) (dbclient.Result, error) {
		switch {
		case strings.HasPrefix(statement, "SELECT COUNT(*)"):
			return dbclient.Result{Columns: []string{"count"}, Rows: [][]string{{"2"}}}, nil
		case strings.HasPrefix(statement, "SHOW INDEX FROM"):
			return dbclient.Result{}, nil
		default:
			return dbclient.Result{Columns: names, Rows: data}, nil
		}
	}
	w.browseDatabase, w.browseTable = "app", "users"
	w.dataPage.browseDatabase, w.dataPage.browseTable = "app", "users"
	w.browseMySQLData(true)
	drainDatabasePosts(t, posted, func() bool { return !w.browseRunning && len(w.result.Rows) == 2 })

	w.owner.activateDatabaseTab(w.id)
	session, err := headless.Open(app.Config{
		Title: "query click keeps panels", Width: 1100, Height: 760,
		Paint: w.owner.Paint, OnPointer: w.owner.Pointer, OnKey: w.owner.Key,
		OnShortcut: w.owner.Shortcut, OnScroll: w.owner.Scroll, OnResize: w.owner.Resize,
	}, nil, headless.Options{Scale: 1})
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()
	if err := session.Wait(150 * time.Millisecond); err != nil {
		t.Fatal(err)
	}
	cell, ok := w.table.CellRect(0, 1)
	if !ok {
		t.Fatal("the data grid has no cell rect")
	}

	// 数据页点数据单元格：面板无、检查器开（既有行为），随后打开排序面板。
	if err := session.Click(cell.X+8, cell.Y+8); err != nil {
		t.Fatal(err)
	}
	if err := session.Wait(80 * time.Millisecond); err != nil {
		t.Fatal(err)
	}
	w.setDataPanel(databasePanelSorts)
	if w.dataPanel != databasePanelSorts {
		t.Fatalf("data panel = %v", w.dataPanel)
	}

	w.setBrowserTab(databaseBrowserSQL)
	w.query.ReplaceRange(text.Range{Start: 0, End: w.query.RuneCount()}, "SELECT 7")
	w.act(hitDatabaseWindowRun)
	drainDatabasePosts(t, posted, func() bool { return !w.running })
	if len(w.result.Rows) != 2 {
		t.Fatalf("query result rows = %d", len(w.result.Rows))
	}
	if err := session.Frame(); err != nil {
		t.Fatal(err)
	}
	queryCell, ok := w.table.CellRect(0, 1)
	if !ok {
		t.Fatal("the query grid has no cell rect")
	}
	if err := session.Click(queryCell.X+8, queryCell.Y+8); err != nil {
		t.Fatal(err)
	}
	if err := session.Wait(80 * time.Millisecond); err != nil {
		t.Fatal(err)
	}
	if w.dataPanel != databasePanelSorts {
		t.Fatalf("query cell click changed the data panel to %v", w.dataPanel)
	}

	// 回数据页：面板仍在；点数据单元格仍按既有行为收起面板。
	w.setBrowserTab(databaseBrowserData)
	if w.dataPanel != databasePanelSorts {
		t.Fatalf("data panel lost on return: %v", w.dataPanel)
	}
	if err := session.Frame(); err != nil {
		t.Fatal(err)
	}
	cell, ok = w.table.CellRect(0, 1)
	if !ok {
		t.Fatal("the data grid has no cell rect after returning")
	}
	if err := session.Click(cell.X+8, cell.Y+8); err != nil {
		t.Fatal(err)
	}
	if err := session.Wait(80 * time.Millisecond); err != nil {
		t.Fatal(err)
	}
	if w.dataPanel != databasePanelNone {
		t.Fatalf("data cell click kept the panel open: %v", w.dataPanel)
	}
}

// 两页列数不同反复切换：列宽、冻结列、选择与行数不得串用。
func TestDatabaseGridColumnsDoNotMixAcrossTabSwitches(t *testing.T) {
	client := &sessionDatabaseClient{kind: dbclient.MySQL}
	names, data := gridStateIsolationData(4, 6)
	client.query = func(_ context.Context, statement string, _ int) (dbclient.Result, error) {
		switch {
		case strings.HasPrefix(statement, "SELECT COUNT(*)"):
			return dbclient.Result{Columns: []string{"count"}, Rows: [][]string{{"4"}}}, nil
		case strings.HasPrefix(statement, "SHOW INDEX FROM"):
			return dbclient.Result{}, nil
		case strings.HasPrefix(statement, "SELECT 7"):
			return dbclient.Result{Columns: []string{"q1"}, Rows: [][]string{{"x"}, {"y"}, {"z"}, {"w"}}}, nil
		default:
			return dbclient.Result{Columns: names, Rows: data}, nil
		}
	}
	w, posted := sessionFixture(t, dbclient.MySQL, client)
	w.profile.Database = "app"
	w.browseDatabase, w.browseTable = "app", "users"
	w.dataPage.browseDatabase, w.dataPage.browseTable = "app", "users"
	w.browseMySQLData(true)
	drainDatabasePosts(t, posted, func() bool { return !w.browseRunning && len(w.result.Rows) == 4 })

	w.owner.activateDatabaseTab(w.id)
	session, err := headless.Open(app.Config{
		Title: "grid columns isolation", Width: 1100, Height: 760,
		Paint: w.owner.Paint, OnPointer: w.owner.Pointer, OnKey: w.owner.Key,
		OnShortcut: w.owner.Shortcut, OnScroll: w.owner.Scroll, OnResize: w.owner.Resize,
	}, nil, headless.Options{Scale: 1})
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()
	if err := session.Wait(150 * time.Millisecond); err != nil {
		t.Fatal(err)
	}
	// 先在查询页执行一次查询填上 SQL 槽，再回数据页做滚动与选择基线。
	w.setBrowserTab(databaseBrowserSQL)
	w.query.ReplaceRange(text.Range{Start: 0, End: w.query.RuneCount()}, "SELECT 7")
	w.act(hitDatabaseWindowRun)
	drainDatabasePosts(t, posted, func() bool { return !w.running })
	w.setBrowserTab(databaseBrowserData)
	if err := session.Wait(80 * time.Millisecond); err != nil {
		t.Fatal(err)
	}
	if err := session.Scroll(gfx.ScrollEvent{X: 600, Y: 300, DeltaY: 500}); err != nil {
		t.Fatal(err)
	}
	if err := session.Wait(80 * time.Millisecond); err != nil {
		t.Fatal(err)
	}
	w.table.Select(2)
	wantDataSelected := w.table.Selected()
	wantDataScroll := w.table.Scroll.Offset
	wantDataColumns := len(w.columns)
	wantDataFrozen := w.frozenDisplayColumns()

	for range 3 {
		w.setBrowserTab(databaseBrowserSQL)
		if len(w.resultColumns) != 1 || w.resultColumns[0] != "q1" {
			t.Fatalf("query columns = %v", w.resultColumns)
		}
		if len(w.result.Rows) != 4 || databaseResultCell(w.result, 0, 0) != "x" {
			t.Fatalf("query rows = %v", w.result.Rows)
		}
		if len(w.columns) != 2 {
			t.Fatalf("query column count = %d", len(w.columns))
		}
		if w.columns[1].Width != 0 {
			t.Fatalf("query column width = %v, want the shared 0 width", w.columns[1].Width)
		}
		if w.frozenDisplayColumns() != 1 {
			t.Fatalf("query frozen columns = %d, want 1 for a non-browser result", w.frozenDisplayColumns())
		}
		if w.table.Selected() == wantDataSelected {
			t.Fatalf("query grid kept the data selection row %d", w.table.Selected())
		}
		if w.table.Scroll.Offset != 0 {
			t.Fatalf("query grid inherited scroll %v", w.table.Scroll.Offset)
		}
		if w.resultSelection.Len() != 0 {
			t.Fatalf("query grid inherited %d checkbox selections", w.resultSelection.Len())
		}

		w.setBrowserTab(databaseBrowserData)
		if len(w.resultColumns) != 6 {
			t.Fatalf("data columns = %v", w.resultColumns)
		}
		if len(w.result.Rows) != 4 || databaseResultCell(w.result, 0, 0) != "vaa" {
			t.Fatalf("data rows = %v", w.result.Rows)
		}
		if len(w.columns) != wantDataColumns {
			t.Fatalf("data column count = %d, want %d", len(w.columns), wantDataColumns)
		}
		if w.columns[1].Width <= 0 {
			t.Fatalf("data column width = %v, want the restored per-view width", w.columns[1].Width)
		}
		if w.frozenDisplayColumns() != wantDataFrozen {
			t.Fatalf("data frozen columns = %d, want %d", w.frozenDisplayColumns(), wantDataFrozen)
		}
		if w.table.Selected() != wantDataSelected {
			t.Fatalf("data selected row = %d, want %d", w.table.Selected(), wantDataSelected)
		}
		if w.table.Scroll.Offset != wantDataScroll {
			t.Fatalf("data scroll = %v, want %v", w.table.Scroll.Offset, wantDataScroll)
		}
	}
}
