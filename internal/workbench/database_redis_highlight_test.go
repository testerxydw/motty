package workbench

import (
	"slices"
	"strings"
	"testing"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui/textview"
	"motty/internal/dbclient"
)

// redisJSONTokenTexts is the text of each colored span, in order.
func redisJSONTokenTexts(line string) []string {
	tokens := make([]string, 0, 8)
	for _, span := range redisJSONTokens(line) {
		tokens = append(tokens, line[span.from:span.to])
	}
	return tokens
}

func TestRedisJSONTokensClassifiesKeysValuesNumbersAndLiterals(t *testing.T) {
	for _, test := range []struct {
		name  string
		line  string
		texts []string
		color []gfx.Color
	}{
		{
			"object", `{"name": "Alice"}`,
			[]string{`"name"`, `"Alice"`},
			[]gfx.Color{redisJSONColorKey, redisJSONColorStr},
		},
		{
			"number", `{"n": -3.5e2}`,
			[]string{`"n"`, `-3.5e2`},
			[]gfx.Color{redisJSONColorKey, redisJSONColorNum},
		},
		{
			"literals", `{"ok": true, "off": false, "x": null}`,
			[]string{`"ok"`, `true`, `"off"`, `false`, `"x"`, `null`},
			[]gfx.Color{redisJSONColorKey, redisJSONColorBool, redisJSONColorKey, redisJSONColorBool, redisJSONColorKey, redisJSONColorBool},
		},
		{
			"escaped quotes", `{"a": "he said \"hi\" \\"}`,
			[]string{`"a"`, `"he said \"hi\" \\"`},
			[]gfx.Color{redisJSONColorKey, redisJSONColorStr},
		},
		{
			"array line", `    1,`,
			[]string{`1`},
			[]gfx.Color{redisJSONColorNum},
		},
		{
			"pretty key line", `  "items": [`,
			[]string{`"items"`},
			[]gfx.Color{redisJSONColorKey},
		},
		{
			"literal in array", `[true, "x"]`,
			[]string{`true`, `"x"`},
			[]gfx.Color{redisJSONColorBool, redisJSONColorStr},
		},
		{
			"unterminated string", `{"a": "open`,
			[]string{`"a"`, `"open`},
			[]gfx.Color{redisJSONColorKey, redisJSONColorStr},
		},
		{"punctuation only", `},  : `, nil, nil},
	} {
		t.Run(test.name, func(t *testing.T) {
			spans := redisJSONTokens(test.line)
			texts := redisJSONTokenTexts(test.line)
			if !slices.Equal(texts, test.texts) {
				t.Fatalf("token texts = %v, want %v", texts, test.texts)
			}
			for index, span := range spans {
				if span.color != test.color[index] {
					t.Fatalf("span %d %q color = %v, want %v", index, test.line[span.from:span.to], span.color, test.color[index])
				}
			}
		})
	}
}

// TestRedisJSONTokensEmptyAndNonJSONInput 锁定 tokenizer 对空串与非 JSON 输入
// 的安全性：不 panic、不产出误导性 span；普通文本里夹带的数字/字面量按原样
// 上色（该函数只吃 redisDetailJSON 的归一化输出，宽松行为实际不可达）。
func TestRedisJSONTokensEmptyAndNonJSONInput(t *testing.T) {
	if spans := redisJSONTokens(""); len(spans) != 0 {
		t.Fatalf("empty line spans = %+v, want none", spans)
	}
	for _, line := range []string{"plain text value", "hello world", "  \t "} {
		if spans := redisJSONTokens(line); len(spans) != 0 {
			t.Fatalf("non-json %q spans = %+v, want none", line, spans)
		}
	}
	spans := redisJSONTokens("port 6379 up")
	if len(spans) != 1 || spans[0].from != 5 || spans[0].to != 9 || spans[0].color != redisJSONColorNum {
		t.Fatalf("embedded number spans = %+v", spans)
	}
	// 字面量按前缀匹配，越界单词只上色前缀——记录现状行为以防回归时 panic。
	spans = redisJSONTokens("truest")
	if len(spans) != 1 || spans[0].from != 0 || spans[0].to != 4 || spans[0].color != redisJSONColorBool {
		t.Fatalf("literal prefix spans = %+v", spans)
	}
}

// TestRedisTypeBadgeColorUnknownBlankAndDashStayGray 未知、空白与占位破折号都
// 映射灰色（键表 skip 空/—后，颜色层兜底仍是 muted，不落到任意彩色）。
func TestRedisTypeBadgeColorUnknownBlankAndDashStayGray(t *testing.T) {
	for _, kind := range []string{"", "   ", "—", "unknown", "BLOB", " module "} {
		if got := redisTypeBadgeColor(kind, &darkPalette); got != darkPalette.muted {
			t.Fatalf("kind %q color = %v, want the muted gray", kind, got)
		}
	}
}

func TestRedisJSONSpansAdapterMapsTokensToTextviewSpans(t *testing.T) {
	line := `{"n": 1}`
	spans := redisJSONSpans(0, line, nil)
	if len(spans) != 2 {
		t.Fatalf("spans = %d, want 2", len(spans))
	}
	if spans[0].From != 1 || spans[0].To != 4 || spans[0].Color != redisJSONColorKey {
		t.Fatalf("key span = %+v", spans[0])
	}
	if spans[1].From != 6 || spans[1].To != 7 || spans[1].Color != redisJSONColorNum {
		t.Fatalf("number span = %+v", spans[1])
	}
	// 回调复用调用方的切片，追加而不新建。
	dst := redisJSONSpans(0, line, make([]textview.Span, 0, 4))
	if len(dst) != 2 || cap(dst) < 2 {
		t.Fatalf("reused dst = %+v", dst)
	}
}

func TestRedisTypeBadgeColorMapsAllKeyTypes(t *testing.T) {
	for kind, want := range redisTypeBadgeColors {
		if got := redisTypeBadgeColor(kind, &darkPalette); got != want {
			t.Fatalf("type %s color = %v, want %v", kind, got, want)
		}
		if got := redisTypeBadgeColor(strings.ToUpper(kind), &darkPalette); got != want {
			t.Fatalf("type %s color = %v, want %v", strings.ToUpper(kind), got, want)
		}
	}
	if got := redisTypeBadgeColor("unknown", &darkPalette); got != darkPalette.muted {
		t.Fatalf("unknown type color = %v, want the muted gray", got)
	}
	if got := redisTypeBadgeColor("  hash ", &darkPalette); got != redisTypeBadgeColors["hash"] {
		t.Fatalf("padded type color = %v, want %v", got, redisTypeBadgeColors["hash"])
	}
}

// TestDatabaseRedisJSONViewPaintsSpans 是 textview 子包的接入验证：JSON 详情在
// headless 画布上按行声明、整体可见，不回退到纯文本路径。
func TestDatabaseRedisJSONViewPaintsSpans(t *testing.T) {
	options := testOptions(t)
	options.Invalidate = func() {}
	state := newTestState(t, options)
	w := databaseTabFixture(t, state, 908, "Redis", "")
	w.profile.Kind = dbclient.Redis
	w.profile.Address = "127.0.0.1:6379"
	w.client = &fakeDatabaseClient{kind: dbclient.Redis}
	w.browserTab = databaseBrowserData
	w.resetRedisBrowser()
	w.redisMatchField.Bind(&w.redisBrowser.draftPattern)
	w.redisJumpField.Bind(&w.redisBrowser.jump)
	w.redisFormKeyField.Bind(&w.redisBrowser.formKey)
	w.redisFormValueField.Bind(&w.redisBrowser.formValue)
	w.redisFormTTLField.Bind(&w.redisBrowser.formTTL)
	w.result = dbclient.Result{
		Columns: []string{"Key", "Type", "TTL", "Value"},
		Rows:    [][]string{{"config", "string", "-1", `{"b":1,"a":[1,2]}`}},
	}
	w.resultColumns = slices.Clone(w.result.Columns)
	w.rows.rows = &w.result.Rows
	w.rebuildResultColumns()
	seedRedisSelection(t, w, "string")
	state.activateDatabaseTab(w.id)
	var canvas gfx.Canvas
	state.Paint(&canvas, gfx.Size{Width: 1200, Height: 1200})
	view := w.redisBrowser.detailTextView
	if view == nil {
		t.Fatal("the json text view was not declared")
	}
	from, to := view.Visible()
	// MarshalIndent of {"b":1,"a":[1,2]} 展开为 8 行；断言按行声明且可见（行数
	// 取决于详情面板视口高度，这里只要求见到大半而非回退到纯文本路径）。
	if from != 0 || to < 4 {
		t.Fatalf("visible lines = %d..%d, want from 0 with most of the 8 lines visible", from, to)
	}
}
