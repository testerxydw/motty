package workbench

import (
	"strings"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
	"github.com/vivaui/viva/ui/textview"
	"motty/internal/highlight"
)

// 数据库高亮的固定色均为近似 ARDM 取色，深浅主题共用，不向 viva 调色板扩字
// 段。JSON 着色器只依赖文本本身，Redis 详情面板与 MySQL 检查器共用，后续新
// 增数据库的 JSON 预览也走这里；SQL 规则高亮（database_window_page.go）与
// JSON 高亮的色档统一在本文件管理。
var (
	databaseJSONColorKey  = gfx.RGB24(0xE06C75) // JSON 对象键名（含引号）
	databaseJSONColorStr  = gfx.RGB24(0x98C379) // 字符串值
	databaseJSONColorNum  = gfx.RGB24(0xD19A66) // 数字
	databaseJSONColorBool = gfx.RGB24(0xC678DD) // 布尔与 null
	databaseKeywordColor  = highlight.RGB(0xC6, 0x78, 0xDD)
	databaseLiteralColor  = highlight.RGB(0x56, 0xB6, 0xC2)
	databaseValueColor    = highlight.RGB(0xD1, 0x9A, 0x66)
	// databaseLightInk 是浅色主题下同一批规则的字色：色相不变，明度压深，
	// 免得固定在深色底上的亮色落在浅色底上看不清。
	databaseLightInk = map[highlight.Color]gfx.Color{
		databaseKeywordColor: gfx.RGB(0x7C, 0x3A, 0xED),
		databaseLiteralColor: gfx.RGB(0x0E, 0x74, 0x90),
		databaseValueColor:   gfx.RGB(0xB4, 0x53, 0x09),
	}
)

// databaseJSONSpan is one colored token run of a normalized JSON line.
type databaseJSONSpan struct {
	from, to int
	color    gfx.Color
}

// databaseJSONTokens colors one line of normalized JSON (the MarshalIndent
// output of databasePrettyJSON). Strings are consumed whole, so what remains
// outside them are punctuation, numbers and the true/false/null literals; an
// input that is not normalized JSON still colors safely without crashing.
func databaseJSONTokens(line string) []databaseJSONSpan {
	spans := make([]databaseJSONSpan, 0, 8)
	for index := 0; index < len(line); {
		switch character := line[index]; {
		case character == '"':
			end := databaseJSONStringEnd(line, index)
			color := databaseJSONColorStr
			if databaseJSONNextMeaningful(line, end) == ':' {
				color = databaseJSONColorKey
			}
			spans = append(spans, databaseJSONSpan{from: index, to: end, color: color})
			index = end
		case character >= '0' && character <= '9' || character == '-':
			end := index + 1
			for end < len(line) && strings.ContainsRune("0123456789-+.eE", rune(line[end])) {
				end++
			}
			spans = append(spans, databaseJSONSpan{from: index, to: end, color: databaseJSONColorNum})
			index = end
		case strings.HasPrefix(line[index:], "true"), strings.HasPrefix(line[index:], "false"), strings.HasPrefix(line[index:], "null"):
			end := index + 4
			if character == 'f' {
				end = index + 5
			}
			spans = append(spans, databaseJSONSpan{from: index, to: end, color: databaseJSONColorBool})
			index = end
		default:
			index++
		}
	}
	return spans
}

// databaseJSONStringEnd is the byte after the closing quote of the string that
// starts at start; an unterminated string runs to the end of the line.
func databaseJSONStringEnd(line string, start int) int {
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

// databaseJSONNextMeaningful is the next non-blank byte after from, 0 past the
// end of the line: a colon marks the string it follows as an object key.
func databaseJSONNextMeaningful(line string, from int) byte {
	for index := from; index < len(line); index++ {
		if line[index] != ' ' && line[index] != '\t' {
			return line[index]
		}
	}
	return 0
}

// databaseJSONSpans adapts databaseJSONTokens to the textview span callback.
// Only the rows on screen are asked, so a large JSON costs no more than it shows.
func databaseJSONSpans(n int, text string, dst []textview.Span) []textview.Span {
	for _, token := range databaseJSONTokens(text) {
		dst = append(dst, textview.Span{From: token.from, To: token.to, Color: token.color})
	}
	return dst
}

// declareJSONTextView declares a read-only, highlighted JSON view: the layout
// the Redis detail panel and the MySQL cell inspector share, with the caller's
// view state, label and revision. Declared again on every paint.
func declareJSONTextView(view *textview.View, label, pretty string, revision uint64) {
	if view == nil {
		return
	}
	theme := ui.PageTheme()
	view.Declare(textview.Spec{
		Label:      label,
		Source:     textview.Strings(strings.Split(pretty, "\n")),
		Font:       gfx.TextStyle{Size: theme.Metrics.FontSizeM, Mono: true, Color: theme.Foreground},
		LineHeight: 21,
		PadX:       10,
		PadY:       8,
		Selection:  theme.Selection,
		Wrap:       true,
		Revision:   revision,
		Spans:      databaseJSONSpans,
	})
}
