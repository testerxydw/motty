//go:build darwin || windows || linux

package workbench

import (
	"fmt"
	"image"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/headless"
	"motty/internal/dbclient"
	"motty/internal/highlight"
)

// 结果表滚动时高亮层跟的是 CellRect 的整格坐标：滚出视口的列会落在表格左侧
// 的侧栏上，半滚出顶部的行会画进表头。DrawOver 又在 Viva 弹掉表格裁剪之后
// 运行，所以高亮必须自己裁回表格视口。这里用真实滚轮把表滚到底，断言侧栏
// 与表格上方不因滚动出现新的内置高亮墨水。
//
// 已知限制：滚动后的帧里 Viva 会把表格路由分离（HeaderRect/CellRect 全部
// 失效），且 memo 保留式重放会把早前记录的高亮命令平移重放，表头带与冻结
// 列带上仍可能出现高亮残影——这是 Viva 保留式绘制的缺陷，待上游修复后再
// 补充表头带的断言。
//
// 工具栏和侧栏图标里恰好有接近内置高亮色值的像素，所以以滚动前的计数为基
// 线，只对滚动带来的增量断言。
func TestDatabaseHighlightStaysInsideScrolledTable(t *testing.T) {
	const columns, rows = 20, 80
	names := make([]string, 0, columns)
	for index := range columns {
		names = append(names, fmt.Sprintf("wide_column_%02d", index))
	}
	value := "select 42"
	data := make([][]string, 0, rows)
	for range rows {
		row := make([]string, 0, columns)
		for range columns {
			row = append(row, value)
		}
		data = append(data, row)
	}
	// 与 databaseHighlightWindow 相同的直接赋值路径：绕过分页浏览，
	// 由 rebuildResultColumns 重建 displayRows 与表格源。
	window, _ := sessionFixture(t, dbclient.MySQL, &fakeDatabaseClient{kind: dbclient.MySQL})
	window.result = dbclient.Result{Columns: names, Rows: data}
	window.resultColumns = names
	window.rebuildResultColumns()

	window.owner.activateDatabaseTab(window.id)
	session, err := headless.Open(app.Config{
		Title: "scrolled highlight", Width: 1200, Height: 800,
		Paint: window.owner.Paint, OnPointer: window.owner.Pointer, OnKey: window.owner.Key,
		OnShortcut: window.owner.Shortcut, OnScroll: window.owner.Scroll, OnResize: window.owner.Resize,
	}, nil, headless.Options{Scale: 1})
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()
	if err := session.Wait(120 * time.Millisecond); err != nil {
		t.Fatal(err)
	}

	// 滚动前记录表格上缘与侧栏边界：表头顶就是表格节点顶；行号列左缘减去
	// 一个列宽近似侧栏右缘。滚动后表格路由可能被 Viva 分离，这两条线要在
	// 滚动前取好。
	cell, ok := window.table.CellRect(0, 1)
	if !ok {
		t.Fatal("the result grid has no data cell rect")
	}
	header, ok := window.table.HeaderRect(0)
	if !ok {
		t.Fatal("the result grid has no header rect")
	}
	aboveTop := header.Y
	sidebarRight := header.X - window.columns[0].Width

	// escaped 数滚动帧里侧栏与表格上方的内置高亮墨水，第三个返回值是表格
	// 视口内的墨水，用来确认高亮本身确实画了。
	escaped := func(img *image.RGBA) (above, left, inside int) {
		bounds := img.Bounds()
		colors := []highlight.Color{databaseKeywordColor, databaseLiteralColor, databaseValueColor}
		for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
			for x := bounds.Min.X; x < bounds.Max.X; x++ {
				pixel := img.RGBAAt(x, y)
				if pixel.A <= 128 {
					continue
				}
				for _, want := range colors {
					red, green, blue := want.Channels()
					near := func(value, target uint8) bool {
						delta := int(value) - int(target)
						return delta >= -16 && delta <= 16
					}
					if !near(pixel.R, red) || !near(pixel.G, green) || !near(pixel.B, blue) {
						continue
					}
					switch {
					case float32(x) < sidebarRight:
						left++
					case float32(y) < aboveTop:
						above++
					default:
						inside++
					}
				}
			}
		}
		return above, left, inside
	}
	before, err := session.Image()
	if err != nil {
		t.Fatal(err)
	}
	baseAbove, baseLeft, _ := escaped(before)

	// 在结果表上滚到底：横向和纵向都用大步长，一次滚轮滚不完就多给几次。
	scroll := gfx.ScrollEvent{X: cell.X + cell.Width/2, Y: cell.Y + cell.Height/2, DeltaX: 4000, DeltaY: 4000}
	for range 4 {
		if err := session.Scroll(scroll); err != nil {
			t.Fatal(err)
		}
		if err := session.Wait(80 * time.Millisecond); err != nil {
			t.Fatal(err)
		}
	}
	if state := window.table.Scroll; state.ContentWidth <= state.ViewportWidth || state.Content <= state.Viewport {
		t.Fatalf("the result grid has nothing to scroll: content %vx%v viewport %vx%v",
			state.ContentWidth, state.Content, state.ViewportWidth, state.Viewport)
	}
	if state := window.table.Scroll; state.OffsetX <= 0 || state.Offset <= 0 {
		t.Fatalf("the wheel did not scroll the grid: offsetX=%v offsetY=%v", state.OffsetX, state.Offset)
	}

	img, err := session.Image()
	if err != nil {
		t.Fatal(err)
	}
	// 排查或入库截图：设置 MOTTY_HIGHLIGHT_SCROLL_SHOT_DIR 后输出滚动态截图。
	if dir := os.Getenv("MOTTY_HIGHLIGHT_SCROLL_SHOT_DIR"); dir != "" {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := session.Screenshot(filepath.Join(dir, "01-database-data-highlight-scrolled-1200x800.png")); err != nil {
			t.Fatal(err)
		}
	}
	above, left, inside := escaped(img)
	if left > baseLeft || above > baseAbove {
		t.Fatalf("sidebarRight=%v aboveTop=%v scrolling pushed highlight out of the result grid: sidebar %d -> %d pixels, above %d -> %d pixels",
			sidebarRight, aboveTop, baseLeft, left, baseAbove, above)
	}
	if inside == 0 {
		t.Fatal("no highlight inside the table viewport, so the assertion proves nothing")
	}
}
