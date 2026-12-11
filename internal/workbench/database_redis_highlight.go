package workbench

import (
	"strings"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
	"github.com/vivaui/viva/ui/textview"
)

// 本文件的固定色均为近似 ARDM 取色，深浅主题共用，不向 viva 调色板扩字段。
var (
	redisJSONColorKey  = gfx.RGB24(0xE06C75) // JSON 对象键名（含引号）
	redisJSONColorStr  = gfx.RGB24(0x98C379) // 字符串值
	redisJSONColorNum  = gfx.RGB24(0xD19A66) // 数字
	redisJSONColorBool = gfx.RGB24(0xC678DD) // 布尔与 null
)

// redisTypeBadgeColors maps the key types of the grid to their badge colors
// (近似 ARDM 取色); unknown kinds stay gray.
var redisTypeBadgeColors = map[string]gfx.Color{
	"string": gfx.RGB24(0x7EBA68),
	"hash":   gfx.RGB24(0x5B9BD5),
	"list":   gfx.RGB24(0xE0913D),
	"set":    gfx.RGB24(0x9B72D0),
	"zset":   gfx.RGB24(0x3FB8C4),
	"stream": gfx.RGB24(0xD95C5C),
}

// redisJSONSpan is one colored token run of a normalized JSON line.
type redisJSONSpan struct {
	from, to int
	color    gfx.Color
}

// redisJSONTokens colors one line of normalized JSON (the MarshalIndent output
// of redisDetailJSON). Strings are consumed whole, so what remains outside them
// are punctuation, numbers and the true/false/null literals; an input that is
// not normalized JSON still colors safely without crashing.
func redisJSONTokens(line string) []redisJSONSpan {
	spans := make([]redisJSONSpan, 0, 8)
	for index := 0; index < len(line); {
		switch character := line[index]; {
		case character == '"':
			end := redisJSONStringEnd(line, index)
			color := redisJSONColorStr
			if redisJSONNextMeaningful(line, end) == ':' {
				color = redisJSONColorKey
			}
			spans = append(spans, redisJSONSpan{from: index, to: end, color: color})
			index = end
		case character >= '0' && character <= '9' || character == '-':
			end := index + 1
			for end < len(line) && strings.ContainsRune("0123456789-+.eE", rune(line[end])) {
				end++
			}
			spans = append(spans, redisJSONSpan{from: index, to: end, color: redisJSONColorNum})
			index = end
		case strings.HasPrefix(line[index:], "true"), strings.HasPrefix(line[index:], "false"), strings.HasPrefix(line[index:], "null"):
			end := index + 4
			if character == 'f' {
				end = index + 5
			}
			spans = append(spans, redisJSONSpan{from: index, to: end, color: redisJSONColorBool})
			index = end
		default:
			index++
		}
	}
	return spans
}

// redisJSONStringEnd is the byte after the closing quote of the string that
// starts at start; an unterminated string runs to the end of the line.
func redisJSONStringEnd(line string, start int) int {
	for index := start + 1; index < len(line); index++ {
		if line[index] == '\\' {
			index++
			continue
		}
		if line[index] == '"' {
			return index + 1
		}
	}
	return len(line)
}

// redisJSONNextMeaningful is the next non-blank byte after from, 0 past the end
// of the line: a colon marks the string it follows as an object key.
func redisJSONNextMeaningful(line string, from int) byte {
	for index := from; index < len(line); index++ {
		if line[index] != ' ' && line[index] != '\t' {
			return line[index]
		}
	}
	return 0
}

// redisJSONSpans adapts redisJSONTokens to the textview span callback. Only the
// rows on screen are asked, so a large JSON costs no more than it shows.
func redisJSONSpans(n int, text string, dst []textview.Span) []textview.Span {
	for _, token := range redisJSONTokens(text) {
		dst = append(dst, textview.Span{From: token.from, To: token.to, Color: token.color})
	}
	return dst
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
