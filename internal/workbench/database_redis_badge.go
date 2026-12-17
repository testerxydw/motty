package workbench

import (
	"strings"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

// redisTypeBadgeColors maps the key types of the grid to their badge colors
// (近似 ARDM 取色); unknown kinds stay gray. JSON 值的着色在
// database_json_highlight.go，与检查器预览共用。
var redisTypeBadgeColors = map[string]gfx.Color{
	"string": gfx.RGB24(0x7EBA68),
	"hash":   gfx.RGB24(0x5B9BD5),
	"list":   gfx.RGB24(0xE0913D),
	"set":    gfx.RGB24(0x9B72D0),
	"zset":   gfx.RGB24(0x3FB8C4),
	"stream": gfx.RGB24(0xD95C5C),
}

// redisTypeBadgeColor picks the badge color of a key type; unknown kinds stay gray.
func redisTypeBadgeColor(kind string, pal *palette) gfx.Color {
	if color, ok := redisTypeBadgeColors[strings.ToLower(strings.TrimSpace(kind))]; ok {
		return color
	}
	return pal.muted
}

// paintRedisTypeBadges draws a colored pill over each painted type cell of the
// key grid, from the cell rectangles the table's last paint recorded. It only
// reads recorded geometry and paints; rows and table come from the same state
// the table drew.
func paintRedisTypeBadges(d *ui.DrawContext, rows [][]string, table *ui.TableState, typeColumn int, pal *palette) {
	if table == nil {
		return
	}
	for row, cells := range rows {
		if len(cells) <= typeColumn {
			continue
		}
		kind := strings.ToLower(strings.TrimSpace(cells[typeColumn]))
		if kind == "" || kind == "—" {
			continue
		}
		rect, ok := table.CellRect(row, typeColumn)
		if !ok {
			continue
		}
		paintRedisTypeBadge(d, rect, kind, redisTypeBadgeColor(kind, pal))
	}
}

// paintRedisTypeBadge draws one pill: a near-solid fill of the type color with a
// same-color outline and centered light text, wide enough for its label.
func paintRedisTypeBadge(d *ui.DrawContext, cell gfx.Rect, kind string, color gfx.Color) {
	text := gfx.TextStyle{Size: d.Theme.Metrics.FontSizeS, Color: gfx.RGBA(255, 255, 255, 0.95)}
	width := d.Canvas.TextWidthStyle(kind, text)
	height := min(cell.Height-6, 20)
	if height <= 0 || width <= 0 {
		return
	}
	pill := gfx.Rect{
		X: cell.X + 8, Y: cell.Y + (cell.Height-height)/2,
		Width: width + 14, Height: height,
	}
	d.Canvas.RoundedBorder(pill, height/2, 1, color, color.WithAlpha(0.82))
	d.Canvas.LabelCenter(kind, pill, text)
}
