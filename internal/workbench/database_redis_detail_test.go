package workbench

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/vivaui/viva/gfx"
	"motty/internal/dbclient"
)

func TestRedisBreadcrumbSegmentsSplitsAndCompresses(t *testing.T) {
	if segments := redisBreadcrumbSegments(""); segments != nil {
		t.Fatalf("empty key = %+v, want nil", segments)
	}
	single := redisBreadcrumbSegments("user")
	if len(single) != 1 || single[0].text != "user" || single[0].separator != "" {
		t.Fatalf("single segment = %+v", single)
	}
	segments := redisBreadcrumbSegments("user:session:gw01")
	if len(segments) != 3 {
		t.Fatalf("colon split = %+v", segments)
	}
	for index, want := range []struct{ text, separator string }{
		{"user", ""}, {"session", ":"}, {"gw01", ":"},
	} {
		if segments[index].text != want.text || segments[index].separator != want.separator {
			t.Fatalf("segment %d = %+v, want %+v", index, segments[index], want)
		}
	}
	slashes := redisBreadcrumbSegments("a/b/c/d")
	if len(slashes) != 4 || slashes[3].separator != "/" {
		t.Fatalf("four segments = %+v", slashes)
	}
	compressed := redisBreadcrumbSegments("a/b/c/d/e")
	if len(compressed) != 3 ||
		compressed[0].text != "a" || compressed[0].separator != "" ||
		compressed[1].text != "…" || compressed[1].separator != "" ||
		compressed[2].text != "e" || compressed[2].separator != "/" {
		t.Fatalf("compressed path = %+v", compressed)
	}
}

func TestRedisDetailLengthText(t *testing.T) {
	w, _ := sessionFixture(t, dbclient.Redis, &fakeDatabaseClient{kind: dbclient.Redis})
	w.resetRedisBrowser()
	browser := w.redisBrowser
	browser.detailKey, browser.detailSet = "k", true
	browser.detailResult = dbclient.Result{
		Columns: []string{"Key", "Type", "TTL", "Value"},
		Rows:    [][]string{{"k", "string", "-1", "hello"}},
	}
	browser.types["k"] = "string"
	m := w.owner.messages.Database
	if got := w.redisDetailLengthText(); got != fmt.Sprintf(m.RedisLengthFmt, 5) {
		t.Fatalf("string length = %q, want %q", got, fmt.Sprintf(m.RedisLengthFmt, 5))
	}
	// 复杂类型没有 count 时长度区降级为不显示；拿到 count 后显示元素个数。
	browser.types["k"] = "hash"
	if got := w.redisDetailLengthText(); got != "" {
		t.Fatalf("hash without count = %q, want empty", got)
	}
	browser.detailCount, browser.detailCountValid = 12, true
	if got := w.redisDetailLengthText(); got != fmt.Sprintf(m.RedisElementsFmt, 12) {
		t.Fatalf("hash elements = %q, want %q", got, fmt.Sprintf(m.RedisElementsFmt, 12))
	}
	browser.detailCountValid = false
	if got := w.redisDetailLengthText(); got != "" {
		t.Fatalf("failed count = %q, want empty", got)
	}
}

func TestRedisDetailCompactJSON(t *testing.T) {
	w, _ := sessionFixture(t, dbclient.Redis, &fakeDatabaseClient{kind: dbclient.Redis})
	w.resetRedisBrowser()
	browser := w.redisBrowser
	browser.detailKey, browser.detailSet = "k", true
	browser.detailResult = dbclient.Result{
		Columns: []string{"Key", "Type", "TTL", "Value"},
		Rows:    [][]string{{"k", "string", "-1", `{"b":1,"a":[1,2]}`}},
	}
	if got := w.redisDetailCompactJSON(); got != `{"a":[1,2],"b":1}` {
		t.Fatalf("compact = %q", got)
	}
	browser.detailResult.Rows[0][3] = "plain text"
	if got := w.redisDetailCompactJSON(); got != "" {
		t.Fatalf("plain value compact = %q, want empty", got)
	}
}

// TestRedisBreadcrumbSegmentsEdgeCases 锁定分割器的边界行为：连续分隔符产生
// 空段、开头分隔符产生空首段、超长单段不压缩、混合分隔符四段不压缩。
func TestRedisBreadcrumbSegmentsEdgeCases(t *testing.T) {
	// 连续分隔符保留空段，渲染层显示空文本但分隔符完整。
	doubles := redisBreadcrumbSegments("a::b")
	if len(doubles) != 3 || doubles[1].text != "" || doubles[1].separator != ":" || doubles[2].text != "b" {
		t.Fatalf("consecutive separators = %+v", doubles)
	}
	leading := redisBreadcrumbSegments("/a")
	if len(leading) != 2 || leading[0].text != "" || leading[1].text != "a" || leading[1].separator != "/" {
		t.Fatalf("leading separator = %+v", leading)
	}
	// 超长单段不压缩：压缩只看段数，不看字节长度。
	long := strings.Repeat("x", 500)
	single := redisBreadcrumbSegments(long)
	if len(single) != 1 || single[0].text != long {
		t.Fatalf("long single segment = %d segments, text kept=%v", len(single), len(single) == 1 && single[0].text == long)
	}
	// 恰四段（混合分隔符）是压缩的上界，保持逐段展开。
	four := redisBreadcrumbSegments("a/b:c/d")
	if len(four) != 4 || four[1].separator != "/" || four[2].separator != ":" || four[3].separator != "/" {
		t.Fatalf("four mixed segments = %+v", four)
	}
	// 冒号结尾的深路径压缩后末段分隔符是冒号。
	colon := redisBreadcrumbSegments("a:b:c:d:e")
	if len(colon) != 3 || colon[0].text != "a" || colon[1].text != "…" || colon[2].text != "e" || colon[2].separator != ":" {
		t.Fatalf("colon compressed path = %+v", colon)
	}
}

// TestDatabaseRedisViewToggleKeepsRevisionConsistent 验证三态切换的状态一致性：
// 视图切换递增 revision，重复点同一视图是幂等空操作，检视新键复位为 JSON 视图。
func TestDatabaseRedisViewToggleKeepsRevisionConsistent(t *testing.T) {
	w, _ := sessionFixture(t, dbclient.Redis, &fakeDatabaseClient{kind: dbclient.Redis})
	w.resetRedisBrowser()
	browser := w.redisBrowser
	start := browser.detailJSONRevision
	w.act(hitDatabaseWindowRedisViewLine)
	if browser.detailView != redisViewLine || browser.detailJSONRevision != start+1 {
		t.Fatalf("line switch: view=%d revision=%d, want %d/%d", browser.detailView, browser.detailJSONRevision, redisViewLine, start+1)
	}
	// 同一视图的重复命中不改状态也不重排。
	w.act(hitDatabaseWindowRedisViewLine)
	if browser.detailView != redisViewLine || browser.detailJSONRevision != start+1 {
		t.Fatalf("idempotent line switch: view=%d revision=%d, want unchanged %d/%d", browser.detailView, browser.detailJSONRevision, redisViewLine, start+1)
	}
	w.act(hitDatabaseWindowRedisViewRaw)
	if browser.detailView != redisViewRaw || browser.detailJSONRevision != start+2 {
		t.Fatalf("raw switch: view=%d revision=%d, want %d/%d", browser.detailView, browser.detailJSONRevision, redisViewRaw, start+2)
	}
	w.act(hitDatabaseWindowRedisViewJSON)
	if browser.detailView != redisViewJSON || browser.detailJSONRevision != start+3 {
		t.Fatalf("json switch: view=%d revision=%d, want %d/%d", browser.detailView, browser.detailJSONRevision, redisViewJSON, start+3)
	}
}

func TestDatabaseRedisDetailHeaderActionsHeadless(t *testing.T) {
	options := testOptions(t)
	options.Invalidate = func() {}
	state := newTestState(t, options)
	w := databaseTabFixture(t, state, 907, "Redis", "")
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
		Rows:    [][]string{{"user:session:gw01", "string", "-1", "v"}},
	}
	w.resultColumns = slices.Clone(w.result.Columns)
	w.rows.rows = &w.result.Rows
	w.rebuildResultColumns()
	seedRedisSelection(t, w, "string")
	state.activateDatabaseTab(w.id)
	var canvas gfx.Canvas
	state.Paint(&canvas, gfx.Size{Width: 1400, Height: 900})
	for _, id := range []gfx.ID{hitDatabaseWindowRedisTTL, hitDatabaseWindowRedisCopy, hitDatabaseWindowRedisRename} {
		if hit, ok := hitByID(&canvas, id); !ok || hit.Disabled {
			t.Fatalf("header action ok=%v disabled=%v, want an enabled button", ok, hit.Disabled)
		}
	}
	// TTL 与重命名打开既有表单，复制键名落到剪贴板。
	w.act(hitDatabaseWindowRedisTTL)
	if w.redisBrowser.form != "ttl" {
		t.Fatalf("ttl form = %q", w.redisBrowser.form)
	}
	w.closeRedisKeyForm()
	w.act(hitDatabaseWindowRedisRename)
	if w.redisBrowser.form != "rename" {
		t.Fatalf("rename form = %q", w.redisBrowser.form)
	}
	w.closeRedisKeyForm()
	var copied string
	state.options.SetClipboardText = func(value string) error { copied = value; return nil }
	w.copyRedisKeyName()
	if copied != "user:session:gw01" {
		t.Fatalf("copied key = %q", copied)
	}
}
