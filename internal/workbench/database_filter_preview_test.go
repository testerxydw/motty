//go:build darwin || windows || linux

package workbench

import (
	"image"
	"slices"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/headless"
	"motty/internal/dbclient"
	"motty/internal/highlight"
)

// 点击 JSON 单元格后检查器默认按格式化显示，与 Redis 详情面板一致；「原文」
// 按钮切回原始文本，再点「格式化」恢复。走真实指针路径，pointer() 是默认值
// 的唯一赋值点。
func TestFilteredResultCellClickDefaultsToFormattedJSON(t *testing.T) {
	compact := `{"b":1,"a":[1,2]}`
	client := &fakeDatabaseClient{kind: dbclient.MySQL, result: dbclient.Result{
		Columns: []string{"id", "payload"},
		Rows:    [][]string{{"1", compact}},
	}}
	window, posted := sessionFixture(t, dbclient.MySQL, client)
	window.profile.Database = "app"
	window.browseDatabase, window.browseTable = "app", "users"
	window.browseMySQLData(true)
	drainDatabasePosts(t, posted, func() bool { return !window.running && len(window.result.Rows) == 1 })
	window.inspectorHidden = true
	window.owner.setActiveSection(sectionDatabaseView)
	window.owner.activateDatabaseTab(window.id)

	session, err := headless.Open(app.Config{
		Title: "formatted json default", Width: 1400, Height: 900,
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

	// 第 0 行第 2 列是 payload 单元格，第 0 列是行号。
	cell, ok := window.table.CellRect(0, 2)
	if !ok {
		t.Fatal("the grid has no payload cell rect to click")
	}
	if err := session.Click(cell.X+cell.Width/2, cell.Y+cell.Height/2); err != nil {
		t.Fatal(err)
	}
	if err := session.Wait(120 * time.Millisecond); err != nil {
		t.Fatal(err)
	}
	if window.previewRow != 0 || window.previewColumn != 1 {
		t.Fatalf("preview = row %d column %d, want row 0 column 1", window.previewRow, window.previewColumn)
	}
	if !window.previewFormatted {
		t.Fatal("a clicked JSON cell should default to the formatted view")
	}
	if got, want := window.previewCellJSON(), "{\n  \"a\": [\n    1,\n    2\n  ],\n  \"b\": 1\n}"; got != want {
		t.Fatalf("formatted cell = %q, want %q", got, want)
	}

	// 「原文」切回原始文本，再点「格式化」恢复默认的格式化视图。
	window.act(hitDatabaseWindowPreviewFormat)
	if window.previewFormatted {
		t.Fatal("the raw action did not switch formatting off")
	}
	window.act(hitDatabaseWindowPreviewFormat)
	if !window.previewFormatted {
		t.Fatal("the format action did not switch formatting on")
	}
}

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

// 数据库高亮是内置且收起的规则：编辑器和结果表共用同一套 SQL 词表，
// 用固定颜色确认两条绘制路径都不依赖终端高亮规则。
func TestDatabaseBuiltInHighlightPaintsQueryAndResult(t *testing.T) {
	for _, scenario := range []struct {
		name, query, cell string
		data              bool
	}{
		{name: "SQL editor", query: "SELECT plain", cell: "plain result"},
		{name: "result cell", query: "plain", cell: "select value 42 127.0.0.1", data: true},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			window := databaseHighlightWindow(t, scenario.query, scenario.cell)
			window.browserTab = databaseBrowserSQL
			if scenario.data {
				window.browserTab = databaseBrowserData
			}
			session := openDatabaseHighlightSession(t, scenario.name, window)
			defer session.Close()
			img, err := session.Image()
			if err != nil {
				t.Fatal(err)
			}
			count := databaseBuiltInInkPixels(img)
			if count < 8 {
				t.Fatalf("found %d highlighted pixels, want the built-in word list to paint in %s", count, scenario.name)
			}
			// 字符高亮不是背景高亮：一条铺满行高的背景色块要上千个像素，
			// 只把字形笔画染色的量级远小于它。
			if count > 400 {
				t.Fatalf("%d pixels in the built-in highlight color, want glyph ink rather than a filled band", count)
			}
		})
	}
}

func TestDatabaseHighlightIgnoresTerminalRules(t *testing.T) {
	window := databaseHighlightWindow(t, "TERMINALMARK", "TERMINALMARK")
	window.browserTab = databaseBrowserSQL
	session := openDatabaseHighlightSession(t, "terminal rules", window)
	defer session.Close()
	window.owner.highlights = highlight.Compile([]highlight.Rule{{
		Pattern: "TERMINALMARK", Color: highlight.RGB(255, 0, 255),
	}})
	window.invalidate()
	if err := session.Frame(); err != nil {
		t.Fatal(err)
	}
	if err := session.Wait(120 * time.Millisecond); err != nil {
		t.Fatal(err)
	}
	img, err := session.Image()
	if err != nil {
		t.Fatal(err)
	}
	if pixels := databaseColorPixels(img, highlight.RGB(255, 0, 255)); pixels != 0 {
		t.Fatalf("terminal highlight painted %d pixels in the database panel", pixels)
	}
}

func databaseHighlightWindow(t *testing.T, query, cell string) *databaseWindow {
	t.Helper()
	window, _ := sessionFixture(t, dbclient.MySQL, &fakeDatabaseClient{kind: dbclient.MySQL})
	window.result = dbclient.Result{Columns: []string{"name"}, Rows: [][]string{{cell}}}
	window.resultColumns = []string{"name"}
	window.rebuildResultColumns()
	window.queryField.Bind(&window.query)
	window.setQuery(query)
	return window
}

func openDatabaseHighlightSession(t *testing.T, title string, window *databaseWindow) *headless.Session {
	t.Helper()
	window.owner.activateDatabaseTab(window.id)
	session, err := headless.Open(app.Config{
		Title: title, Width: 1200, Height: 800,
		Paint: window.owner.Paint, OnPointer: window.owner.Pointer, OnKey: window.owner.Key,
		OnShortcut: window.owner.Shortcut, OnResize: window.owner.Resize,
	}, nil, headless.Options{Scale: 1})
	if err != nil {
		t.Fatal(err)
	}
	if err := session.Wait(120 * time.Millisecond); err != nil {
		session.Close()
		t.Fatal(err)
	}
	return session
}

// databaseBuiltInInkPixels counts the pixels the built-in rules recolor. A word
// drawn in its own ink covers the strokes of its glyphs only; a background tint
// would fill the whole row instead.
func databaseBuiltInInkPixels(img *image.RGBA) int {
	count := 0
	for y := img.Bounds().Min.Y; y < img.Bounds().Max.Y; y++ {
		for x := img.Bounds().Min.X; x < img.Bounds().Max.X; x++ {
			pixel := img.RGBAAt(x, y)
			if pixel.A > 128 && pixel.R > pixel.G+24 && pixel.B > pixel.G+48 && pixel.B > 100 {
				count++
			}
		}
	}
	return count
}

func databaseColorPixels(img *image.RGBA, color highlight.Color) int {
	red, green, blue := color.Channels()
	near := func(value, want uint8) bool {
		delta := int(value) - int(want)
		return delta >= -16 && delta <= 16
	}
	count := 0
	for y := img.Bounds().Min.Y; y < img.Bounds().Max.Y; y++ {
		for x := img.Bounds().Min.X; x < img.Bounds().Max.X; x++ {
			pixel := img.RGBAAt(x, y)
			if pixel.A > 128 && near(pixel.R, red) && near(pixel.G, green) && near(pixel.B, blue) {
				count++
			}
		}
	}
	return count
}

func TestDatabaseGraphemeColorUsesLastMarkInGlyph(t *testing.T) {
	marks := []highlight.Color{highlight.Red, highlight.None, highlight.Green, highlight.None, highlight.None}
	if color := databaseGraphemeColor("a你", marks, 1, 4); color != highlight.Green {
		t.Fatalf("glyph color = %v, want green", color)
	}
}

func TestDatabaseBuiltInRulesMarkCommonValues(t *testing.T) {
	for _, item := range []struct {
		value string
		color highlight.Color
	}{
		{value: "select", color: databaseKeywordColor},
		{value: "NULL", color: databaseLiteralColor},
		{value: "true", color: databaseLiteralColor},
		{value: "42", color: databaseValueColor},
		{value: "12.50", color: databaseValueColor},
		{value: "2026-01-02 03:04:05", color: databaseValueColor},
		{value: "127.0.0.1", color: databaseValueColor},
		{value: "dev@example.test", color: databaseValueColor},
		{value: "https://example.test/path", color: databaseValueColor},
	} {
		marks := make([]highlight.Color, len(item.value))
		if !databaseHighlights.Mark([]byte(item.value), marks) {
			t.Errorf("%q was not marked by the built-in rules", item.value)
			continue
		}
		if !slices.Contains(marks, item.color) {
			t.Errorf("%q marks = %v, want a %v run", item.value, marks, item.color)
		}
	}
}

// 分段绘制要求 run 连续覆盖整行且不切断多字节字符，否则整行会被画成一段
// 或丢字。
func TestDatabaseHighlightRunsCoverWholeLine(t *testing.T) {
	value := "名字 select 42 值"
	marks := make([]highlight.Color, len(value))
	if !databaseHighlights.Mark([]byte(value), marks) {
		t.Fatalf("%q was not marked by the built-in rules", value)
	}
	at, rebuilt := 0, ""
	for _, run := range databaseHighlightRuns(nil, value, marks) {
		if run.from != at {
			t.Fatalf("run at %d starts at %d, want %d", run.from, run.from, at)
		}
		if !utf8.ValidString(value[run.from:run.to]) {
			t.Fatalf("run %q cuts a character", value[run.from:run.to])
		}
		rebuilt += value[run.from:run.to]
		at = run.to
	}
	if rebuilt != value || at != len(value) {
		t.Fatalf("runs cover %q, want %q", rebuilt, value)
	}
}
