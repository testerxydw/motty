//go:build darwin || windows || linux

package workbench

import (
	"slices"
	"testing"
	"time"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/headless"
	"motty/internal/dbclient"
)

// 筛选面板和单元格检查器抢表格下面同一块地方。面板开着时点数据单元格，预览
// 已经指向新值却显示不出来，看上去像点击无效；点数据单元格就是要看这个值，
// 所以点击要把底部让给检查器，筛选后的结果也能预览。
func TestFilteredResultCellClickSwapsPanelForInspector(t *testing.T) {
	client := &fakeDatabaseClient{kind: dbclient.MySQL, result: dbclient.Result{
		Columns: []string{"id", "name"},
		Rows:    [][]string{{"1", "alpha"}, {"2", "beta"}},
	}}
	window, posted := sessionFixture(t, dbclient.MySQL, client)
	window.profile.Database = "app"
	window.browseDatabase, window.browseTable = "app", "users"
	window.browseMySQLData(true)
	drainDatabasePosts(t, posted, func() bool { return !window.running && len(window.result.Rows) == 2 })

	// 应用一条筛选并打开面板：这就是用户点完「筛选」后的界面状态。
	window.filterMode, window.filterAppliedMode = databaseFilterColumns, databaseFilterColumns
	window.filterConditions = []databaseFilterCondition{{
		enabled: true, column: "name", operator: "contains", joiner: "AND", value: "a",
	}}
	window.appliedConditions = slices.Clone(window.filterConditions)
	window.setDataPanel(databasePanelConditions)
	window.inspectorHidden = true
	window.previewRow = -1
	window.owner.setActiveSection(sectionDatabaseView)
	window.owner.activateDatabaseTab(window.id)

	session, err := headless.Open(app.Config{
		Title: "filtered cell preview", Width: 1400, Height: 900,
		Paint: window.owner.Paint, OnPointer: window.owner.Pointer, OnKey: window.owner.Key,
		OnShortcut: window.owner.Shortcut, OnResize: window.owner.Resize,
	}, nil, headless.Options{Scale: 1})
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()
	if err := session.Wait(120 * time.Millisecond); err != nil {
		t.Fatal(err)
	}

	// 第 0 行第 2 列是筛选结果里的 name 单元格（alpha），第 0 列是行号。
	cell, ok := window.table.CellRect(0, 2)
	if !ok {
		t.Fatal("the filtered grid has no cell rect to click")
	}
	if err := session.Click(cell.X+cell.Width/2, cell.Y+cell.Height/2); err != nil {
		t.Fatal(err)
	}
	if err := session.Wait(120 * time.Millisecond); err != nil {
		t.Fatal(err)
	}
	if window.dataPanel != databasePanelNone {
		t.Fatalf("the filter panel kept the inspector's place after a cell click: panel=%d", window.dataPanel)
	}
	if window.inspectorHidden {
		t.Fatal("the inspector stayed hidden after a cell click")
	}
	if window.previewRow != 0 || window.previewColumn != 1 {
		t.Fatalf("preview = row %d column %d, want row 0 column 1", window.previewRow, window.previewColumn)
	}
	if value, ok := window.selectedPreviewCell(); !ok || value != "alpha" {
		t.Fatalf("previewed value = %q, %v; want alpha", value, ok)
	}

	// 行号/勾选那一列不是数据：勾选时面板不该被收走，否则正在调的筛选条件
	// 会在勾一下复选框之后消失。
	window.setDataPanel(databasePanelConditions)
	if err := session.Wait(120 * time.Millisecond); err != nil {
		t.Fatal(err)
	}
	number, ok := window.table.CellRect(0, 0)
	if !ok {
		t.Fatal("the filtered grid has no row-number cell rect to click")
	}
	if err := session.Click(number.X+number.Width/2, number.Y+number.Height/2); err != nil {
		t.Fatal(err)
	}
	if err := session.Wait(120 * time.Millisecond); err != nil {
		t.Fatal(err)
	}
	if window.dataPanel != databasePanelConditions {
		t.Fatalf("clicking the row-number column dropped the filter panel: panel=%d", window.dataPanel)
	}
}
