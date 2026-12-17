package workbench

import (
	"slices"
	"testing"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui/textview"
	"motty/internal/dbclient"
)

// databaseJSONTokenTexts is the text of each colored span, in order.
func databaseJSONTokenTexts(line string) []string {
	tokens := make([]string, 0, 8)
	for _, span := range databaseJSONTokens(line) {
		tokens = append(tokens, line[span.from:span.to])
	}
	return tokens
}

func TestDatabaseJSONTokensClassifiesKeysValuesNumbersAndLiterals(t *testing.T) {
	for _, test := range []struct {
		name  string
		line  string
		texts []string
		color []gfx.Color
	}{
		{
			"object", `{"name": "Alice"}`,
			[]string{`"name"`, `"Alice"`},
			[]gfx.Color{databaseJSONColorKey, databaseJSONColorStr},
		},
		{
			"number", `{"n": -3.5e2}`,
			[]string{`"n"`, `-3.5e2`},
			[]gfx.Color{databaseJSONColorKey, databaseJSONColorNum},
		},
		{
			"literals", `{"ok": true, "off": false, "x": null}`,
			[]string{`"ok"`, `true`, `"off"`, `false`, `"x"`, `null`},
			[]gfx.Color{databaseJSONColorKey, databaseJSONColorBool, databaseJSONColorKey, databaseJSONColorBool, databaseJSONColorKey, databaseJSONColorBool},
		},
		{
			"escaped quotes", `{"a": "he said \"hi\" \\"}`,
			[]string{`"a"`, `"he said \"hi\" \\"`},
			[]gfx.Color{databaseJSONColorKey, databaseJSONColorStr},
		},
		{
			"array line", `    1,`,
			[]string{`1`},
			[]gfx.Color{databaseJSONColorNum},
		},
		{
			"pretty key line", `  "items": [`,
			[]string{`"items"`},
			[]gfx.Color{databaseJSONColorKey},
		},
		{
			"literal in array", `[true, "x"]`,
			[]string{`true`, `"x"`},
			[]gfx.Color{databaseJSONColorBool, databaseJSONColorStr},
		},
		{
			"unterminated string", `{"a": "open`,
			[]string{`"a"`, `"open`},
			[]gfx.Color{databaseJSONColorKey, databaseJSONColorStr},
		},
		{"punctuation only", `},  : `, nil, nil},
	} {
		t.Run(test.name, func(t *testing.T) {
			spans := databaseJSONTokens(test.line)
			texts := databaseJSONTokenTexts(test.line)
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

// TestDatabaseJSONTokensEmptyAndNonJSONInput 锁定 tokenizer 对空串与非 JSON 输
// 入的安全性：不 panic、不产出误导性 span；普通文本里夹带的数字/字面量按原样
// 上色（该函数只吃 databasePrettyJSON 的归一化输出，宽松行为实际不可达）。
func TestDatabaseJSONTokensEmptyAndNonJSONInput(t *testing.T) {
	if spans := databaseJSONTokens(""); len(spans) != 0 {
		t.Fatalf("empty line spans = %+v, want none", spans)
	}
	for _, line := range []string{"plain text value", "hello world", "  \t "} {
		if spans := databaseJSONTokens(line); len(spans) != 0 {
			t.Fatalf("non-json %q spans = %+v, want none", line, spans)
		}
	}
	spans := databaseJSONTokens("port 6379 up")
	if len(spans) != 1 || spans[0].from != 5 || spans[0].to != 9 || spans[0].color != databaseJSONColorNum {
		t.Fatalf("embedded number spans = %+v", spans)
	}
	// 字面量按前缀匹配，越界单词只上色前缀——记录现状行为以防回归时 panic。
	spans = databaseJSONTokens("truest")
	if len(spans) != 1 || spans[0].from != 0 || spans[0].to != 4 || spans[0].color != databaseJSONColorBool {
		t.Fatalf("literal prefix spans = %+v", spans)
	}
}

func TestDatabaseJSONSpansAdapterMapsTokensToTextviewSpans(t *testing.T) {
	line := `{"n": 1}`
	spans := databaseJSONSpans(0, line, nil)
	if len(spans) != 2 {
		t.Fatalf("spans = %d, want 2", len(spans))
	}
	if spans[0].From != 1 || spans[0].To != 4 || spans[0].Color != databaseJSONColorKey {
		t.Fatalf("key span = %+v", spans[0])
	}
	if spans[1].From != 6 || spans[1].To != 7 || spans[1].Color != databaseJSONColorNum {
		t.Fatalf("number span = %+v", spans[1])
	}
	// 回调复用调用方的切片，追加而不新建。
	dst := databaseJSONSpans(0, line, make([]textview.Span, 0, 4))
	if len(dst) != 2 || cap(dst) < 2 {
		t.Fatalf("reused dst = %+v", dst)
	}
}

// TestDatabaseRedisJSONViewPaintsSpans 是 textview 子包的接入验证：Redis 详情
// 的 JSON 在 headless 画布上按行声明、整体可见，不回退到纯文本路径。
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
