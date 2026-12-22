package workbench

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/text"
	"github.com/vivaui/viva/ui"
	"github.com/vivaui/viva/ui/pagination"
	"motty/internal/dbclient"
)

func TestRunRedisKeyspacePageBoundsDeduplicatesAndStops(t *testing.T) {
	var calls []string
	client := &fakeDatabaseClient{kind: dbclient.Redis}
	client.onQuery = func(statement string) dbclient.Result {
		calls = append(calls, statement)
		switch len(calls) {
		case 1:
			return dbclient.Result{Columns: []string{"Cursor", "Key"}, Cursor: "1", Rows: [][]string{{"1", "same"}, {"1", "same"}}}
		case 2:
			return dbclient.Result{Columns: []string{"Cursor", "Key"}, Cursor: "2", Rows: [][]string{{"2", "other"}}}
		default:
			return dbclient.Result{Columns: []string{"Cursor", "Key"}, Cursor: "0"}
		}
	}
	result, err := runRedisKeyspacePage(context.Background(), client, "0", "a*")
	if err != nil {
		t.Fatal(err)
	}
	if len(calls) != 3 || result.Cursor != "0" || len(result.Rows) != 3 {
		t.Fatalf("calls=%v result=%+v", calls, result)
	}
	for _, statement := range calls {
		if !strings.Contains(statement, ` MATCH "a*" COUNT 200`) {
			t.Fatalf("statement = %q", statement)
		}
	}
}

func TestRunRedisKeyspacePageSparseMatchUsesBatchBudget(t *testing.T) {
	calls := 0
	client := &fakeDatabaseClient{kind: dbclient.Redis}
	client.onQuery = func(statement string) dbclient.Result {
		calls++
		return dbclient.Result{Columns: []string{"Cursor", "Key"}, Cursor: "42", Rows: [][]string{{"42", "hit"}}}
	}
	result, err := runRedisKeyspacePage(context.Background(), client, "0", "hit")
	if err != nil {
		t.Fatal(err)
	}
	if calls != databaseRedisScanBatches || !result.Truncated || result.Cursor != "42" {
		t.Fatalf("calls=%d result=%+v", calls, result)
	}
}

func TestRunRedisKeyspacePageRejectsTruncation(t *testing.T) {
	for _, test := range []struct {
		name   string
		result dbclient.Result
	}{
		{"truncated", dbclient.Result{Columns: []string{"Cursor", "Key"}, Cursor: "1", Truncated: true}},
		{"value truncated", dbclient.Result{Columns: []string{"Cursor", "Key"}, Cursor: "1", ValueTruncated: true}},
		{"missing cursor", dbclient.Result{Columns: []string{"Cursor", "Key"}}},
	} {
		t.Run(test.name, func(t *testing.T) {
			client := &fakeDatabaseClient{kind: dbclient.Redis, result: test.result}
			if _, err := runRedisKeyspacePage(context.Background(), client, "0", ""); err == nil {
				t.Fatal("invalid scan reply was accepted")
			}
		})
	}
}

func fullRedisKeyspacePage(cursor string) [][]string {
	rows := make([][]string, databaseRedisKeyPageSize)
	for index := range rows {
		rows[index] = []string{cursor, "key:" + cursor}
	}
	return rows
}

func TestDatabaseRedisKeyspaceHistoryMatchAndStaleResponse(t *testing.T) {
	client := &fakeDatabaseClient{kind: dbclient.Redis}
	client.onQuery = func(statement string) dbclient.Result {
		cursor := "7"
		if strings.Contains(statement, "SCAN 7 ") {
			cursor = "8"
		}
		return dbclient.Result{Columns: []string{"Cursor", "Key"}, Cursor: cursor, Rows: fullRedisKeyspacePage(cursor)}
	}
	w, posted := sessionFixture(t, dbclient.Redis, client)
	w.resetRedisBrowser()
	w.redisBrowser.draftPattern.ReplaceRange(text.Range{Start: 0, End: 0}, "key:*")
	w.loadRedisKeyspace("0", true)
	drainDatabasePosts(t, posted, func() bool { return !w.running && w.redisCursor == "7" })
	if w.resultError != "" || w.redisCursor != "7" || w.redisBrowser.pattern != "key:*" || len(w.redisBrowser.keys) != 1 {
		t.Fatalf("first page: error=%q result=%+v browser=%+v", w.resultError, w.result, w.redisBrowser)
	}
	w.nextRedisPage()
	drainDatabasePosts(t, posted, func() bool { return !w.running && w.redisCursor == "8" })
	if w.redisBrowser.page != 1 || len(w.redisBrowser.keys) != 2 {
		t.Fatalf("next page: %+v", w.redisBrowser)
	}
	w.previousRedisKeyspacePage()
	drainDatabasePosts(t, posted, func() bool { return !w.running && w.redisBrowser.page == 0 && w.redisCursor == "7" })
	if w.redisCursor != "7" || w.redisBrowser.page != 0 {
		t.Fatalf("previous page: %+v", w.redisBrowser)
	}
}

func TestDatabaseRedisKeyspaceCancelledScanCannotOverwriteReplacement(t *testing.T) {
	started := make(chan struct{})
	var calls int
	client := &sessionDatabaseClient{kind: dbclient.Redis}
	client.query = func(ctx context.Context, statement string, _ int) (dbclient.Result, error) {
		if strings.HasPrefix(statement, "EVAL ") {
			return dbclient.Result{Rows: [][]string{{"string"}, {"-1"}}}, nil
		}
		calls++
		if calls == 1 {
			close(started)
			<-ctx.Done()
			return dbclient.Result{}, ctx.Err()
		}
		return dbclient.Result{Columns: []string{"Cursor", "Key"}, Cursor: "0", Rows: [][]string{{"0", "key:new"}}}, nil
	}
	w, posted := sessionFixture(t, dbclient.Redis, client)
	w.resetRedisBrowser()
	w.loadRedisKeyspace("0", true)
	select {
	case <-started:
	case <-time.After(time.Second):
		t.Fatal("scan did not start")
	}
	w.redisBrowser.draftPattern.ReplaceRange(text.Range{Start: 0, End: w.redisBrowser.draftPattern.RuneCount()}, "new:*")
	w.loadRedisKeyspace("0", true)
	drainDatabasePosts(t, posted, func() bool { return !w.running && w.redisBrowser.pattern == "new:*" })
	if w.resultError != "" || len(w.redisBrowser.keys) != 1 || w.redisBrowser.keys[0] != "key:new" || calls != 2 {
		t.Fatalf("cancelled scan changed replacement: calls=%d error=%q keys=%v", calls, w.resultError, w.redisBrowser.keys)
	}
}

func TestDatabaseRedisKeyspaceEmptyAndCacheLimit(t *testing.T) {
	t.Run("empty", func(t *testing.T) {
		client := &fakeDatabaseClient{kind: dbclient.Redis, result: dbclient.Result{Columns: []string{"Cursor", "Key"}, Cursor: "0"}}
		w, posted := sessionFixture(t, dbclient.Redis, client)
		w.resetRedisBrowser()
		w.loadRedisKeyspace("0", true)
		drainDatabasePosts(t, posted, func() bool { return !w.running })
		if w.resultError != "" || len(w.redisBrowser.keys) != 0 || w.redisCursor != "0" || len(w.schemaRows) != 16 {
			t.Fatalf("empty keyspace: error=%q cursor=%q keys=%v tree=%v", w.resultError, w.redisCursor, w.redisBrowser.keys, w.schemaRows)
		}
	})
	t.Run("cache limit", func(t *testing.T) {
		client := &fakeDatabaseClient{kind: dbclient.Redis, result: dbclient.Result{Columns: []string{"Cursor", "Key"}, Cursor: "0", Rows: [][]string{{"0", "overflow"}}}}
		w, posted := sessionFixture(t, dbclient.Redis, client)
		w.resetRedisBrowser()
		for index := 0; index < databaseRedisTreeLimit; index++ {
			key := fmt.Sprintf("key:%04d", index)
			w.redisBrowser.keys = append(w.redisBrowser.keys, key)
			w.redisBrowser.seen[key] = true
		}
		w.loadRedisKeyspace("0", false)
		drainDatabasePosts(t, posted, func() bool { return !w.running })
		if len(w.redisBrowser.keys) != databaseRedisTreeLimit || !w.redisBrowser.truncated {
			t.Fatalf("cache limit: keys=%d truncated=%v", len(w.redisBrowser.keys), w.redisBrowser.truncated)
		}
	})
}

func TestDatabaseRedisKeyspaceFailurePreservesHistory(t *testing.T) {
	var fail atomic.Bool
	client := &sessionDatabaseClient{kind: dbclient.Redis}
	client.query = func(context.Context, string, int) (dbclient.Result, error) {
		if fail.Load() {
			return dbclient.Result{}, errors.New("scan denied")
		}
		return dbclient.Result{Columns: []string{"Cursor", "Key"}, Cursor: "7", Rows: [][]string{{"7", "key:7"}}}, nil
	}
	w, posted := sessionFixture(t, dbclient.Redis, client)
	w.resetRedisBrowser()
	w.loadRedisKeyspace("0", true)
	drainDatabasePosts(t, posted, func() bool { return !w.running })
	cursors := append([]string(nil), w.redisBrowser.cursors...)
	page := w.redisBrowser.page
	fail.Store(true)
	w.loadRedisKeyspace("9", false)
	drainDatabasePosts(t, posted, func() bool { return !w.running })
	if w.resultError == "" || w.redisBrowser.page != page || !reflect.DeepEqual(w.redisBrowser.cursors, cursors) {
		t.Fatalf("failed navigation changed history: error=%q page=%d cursors=%v", w.resultError, w.redisBrowser.page, w.redisBrowser.cursors)
	}
}

// 翻页把新键追加进 keys 后，旧页键的类型与 TTL 必须仍在：摘要按 key 合并，
// 不整页替换。重扫（reset）反过来要清掉旧摘要，不残留已删除键的元数据。
func TestDatabaseRedisKeyspaceSummariesAccumulateAcrossPages(t *testing.T) {
	// 每个 SCAN 回复填满一页（200 行、同一键），让 runRedisKeyspacePage 的
	// 批处理循环在第一批后停下：pages 记录各游标的下一游标与本页键名。
	pages := map[string][2]string{
		"0": {"7", "key:one"},
		"7": {"8", "key:two"},
	}
	client := &sessionDatabaseClient{kind: dbclient.Redis}
	client.query = func(_ context.Context, statement string, _ int) (dbclient.Result, error) {
		if strings.HasPrefix(statement, "EVAL ") {
			// 摘要按查询里出现的键名回 TYPE/PTTL。
			rows := make([][]string, 0, 4)
			for _, key := range []string{"key:one", "key:two"} {
				if !strings.Contains(statement, `"`+key+`"`) {
					continue
				}
				kind := "string"
				if key == "key:two" {
					kind = "hash"
				}
				rows = append(rows, []string{kind}, []string{"-1"})
			}
			return dbclient.Result{Rows: rows}, nil
		}
		cursor := "0"
		if fields := strings.Fields(statement); len(fields) >= 2 && fields[0] == "SCAN" {
			cursor = fields[1]
		}
		next, key := pages[cursor][0], pages[cursor][1]
		rows := make([][]string, databaseRedisKeyPageSize)
		for index := range rows {
			rows[index] = []string{next, key}
		}
		return dbclient.Result{Columns: []string{"Cursor", "Key"}, Cursor: next, Rows: rows}, nil
	}
	w, posted := sessionFixture(t, dbclient.Redis, client)
	w.resetRedisBrowser()
	w.loadRedisKeyspace("0", true)
	drainDatabasePosts(t, posted, func() bool { return !w.running && w.redisCursor == "7" })
	if len(w.redisBrowser.keys) != 1 || w.redisBrowser.types["key:one"] != "string" || w.redisBrowser.ttls["key:one"] != -1 {
		t.Fatalf("first page summaries: %+v", w.redisBrowser)
	}
	w.nextRedisPage()
	drainDatabasePosts(t, posted, func() bool { return !w.running && w.redisCursor == "8" })
	if len(w.redisBrowser.keys) != 2 || w.redisBrowser.types["key:two"] != "hash" {
		t.Fatalf("second page: keys=%v types=%v", w.redisBrowser.keys, w.redisBrowser.types)
	}
	if w.redisBrowser.types["key:one"] != "string" || w.redisBrowser.ttls["key:one"] != -1 {
		t.Fatalf("paging to page two dropped page one summaries: types=%v ttls=%v", w.redisBrowser.types, w.redisBrowser.ttls)
	}
	if row := w.redisBrowser.rows[0]; row[0] != "key:one" || row[1] != "string" {
		t.Fatalf("page one key row = %v, want type kept", row)
	}

	// 重扫清空旧摘要。
	w.loadRedisKeyspace("0", true)
	drainDatabasePosts(t, posted, func() bool { return !w.running && len(w.redisBrowser.keys) == 1 })
	if _, ok := w.redisBrowser.ttls["key:two"]; ok {
		t.Fatalf("reset kept a stale summary: ttls=%v", w.redisBrowser.ttls)
	}
}

func TestDatabaseRedisKeyFormsUseSafeWrites(t *testing.T) {
	w, _ := sessionFixture(t, dbclient.Redis, &fakeDatabaseClient{kind: dbclient.Redis})
	w.resetRedisBrowser()
	for _, test := range []struct {
		form string
		set  func()
		want string
	}{
		{"add", func() {
			w.redisBrowser.formKey.ReplaceRange(text.Range{Start: 0, End: 0}, "a\"\n")
			w.redisBrowser.formValue.ReplaceRange(text.Range{Start: 0, End: 0}, "value")
			w.redisBrowser.formTTL.ReplaceRange(text.Range{Start: 0, End: 0}, "30")
		}, `SET "a\"\n" "value" NX EX 30`},
		{"rename", func() {
			w.redisBrowser.formKey.ReplaceRange(text.Range{Start: 0, End: 0}, "old")
			w.redisBrowser.formValue.ReplaceRange(text.Range{Start: 0, End: 0}, " new ")
		}, `RENAMENX "old" " new "`},
		{"ttl", func() {
			w.redisBrowser.formKey.ReplaceRange(text.Range{Start: 0, End: 0}, "old")
			w.redisBrowser.formValue.ReplaceRange(text.Range{Start: 0, End: 0}, "0")
		}, `PERSIST "old"`},
	} {
		t.Run(test.form, func(t *testing.T) {
			for _, editor := range []*text.Editor{&w.redisBrowser.formKey, &w.redisBrowser.formValue, &w.redisBrowser.formTTL} {
				editor.ReplaceRange(text.Range{Start: 0, End: editor.RuneCount()}, "")
			}
			w.redisBrowser.form = test.form
			test.set()
			w.submitRedisKeyForm()
			if !w.confirmQuery || w.pendingWrite == nil || w.pendingWrite.statement != test.want || !w.pendingWrite.redisBrowser {
				t.Fatalf("pending = %+v", w.pendingWrite)
			}
			w.confirmQuery, w.pendingWrite = false, nil
		})
	}
}

func TestDatabaseRedisBrowserWriteRefreshesAndHandlesNoOp(t *testing.T) {
	for _, test := range []struct {
		name      string
		statement string
		affected  int64
		wantError bool
	}{
		{"add", `SET "key" "value" NX`, 1, false},
		{"existing key", `SET "key" "value" NX`, 0, true},
		{"persistent key", `PERSIST "key"`, 0, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			var statements []string
			client := &fakeDatabaseClient{kind: dbclient.Redis}
			client.onExec = func(statement string) dbclient.Result {
				statements = append(statements, statement)
				return dbclient.Result{Affected: test.affected}
			}
			client.onQuery = func(string) dbclient.Result {
				return dbclient.Result{Columns: []string{"Cursor", "Key"}, Cursor: "0", Rows: [][]string{{"0", "key"}}}
			}
			w, posted := sessionFixture(t, dbclient.Redis, client)
			w.resetRedisBrowser()
			w.executeRedisBrowserWrite(databasePendingWrite{statement: test.statement, redisBrowser: true})
			drainDatabasePosts(t, posted, func() bool { return !w.running })
			wantStatements := []string{test.statement}
			if !test.wantError {
				// 成功的写入会刷新键空间，INFO keyspace 用来更新左侧 db 键数。
				wantStatements = append(wantStatements, "INFO keyspace")
			}
			if !reflect.DeepEqual(statements, wantStatements) || (w.resultError != "") != test.wantError {
				t.Fatalf("statements=%v error=%q wantError=%v keys=%v", statements, w.resultError, test.wantError, w.redisBrowser.keys)
			}
			if !test.wantError && (len(w.redisBrowser.keys) != 1 || w.redisBrowser.keys[0] != "key") {
				t.Fatalf("successful write did not refresh keys: %v", w.redisBrowser.keys)
			}
		})
	}
}

func TestDatabaseRedisDeleteSelectedKeys(t *testing.T) {
	w, _ := sessionFixture(t, dbclient.Redis, &fakeDatabaseClient{kind: dbclient.Redis})
	w.resetRedisBrowser()
	w.redisBrowser.rows = [][]string{{`key:"a"`, "string", "—"}, {"key:b", "set", "—"}, {"key:c", "string", "—"}}
	// 选择按键名持有：勾选由渲染同步到 keySelection，删除按键名收集。
	w.redisBrowser.keySelection.Add(0)
	w.redisBrowser.keySelection.Add(2)
	w.redisBrowser.selectedKeys[`key:"a"`] = true
	w.redisBrowser.selectedKeys["key:c"] = true
	w.deleteSelectedRedisKeys()
	if !w.confirmQuery || w.pendingWrite == nil {
		t.Fatalf("no confirmation: pending = %+v", w.pendingWrite)
	}
	if w.pendingWrite.statement != `DEL "key:\"a\"" "key:c"` || !w.pendingWrite.redisBrowser {
		t.Fatalf("statement = %q", w.pendingWrite.statement)
	}
	if w.confirmMessage != fmt.Sprintf(w.owner.messages.Database.RedisDeleteSelectedMessage, 2) {
		t.Fatalf("message = %q", w.confirmMessage)
	}
	w.confirmQuery, w.pendingWrite = false, nil
	w.redisBrowser.keySelection.Clear()
	for key := range w.redisBrowser.selectedKeys {
		delete(w.redisBrowser.selectedKeys, key)
	}
	w.deleteSelectedRedisKeys()
	if w.confirmQuery || w.pendingWrite != nil {
		t.Fatal("empty selection asked for confirmation")
	}
}

func TestDatabaseRedisSelectionSurvivesRebuildAndSort(t *testing.T) {
	w, _ := sessionFixture(t, dbclient.Redis, &fakeDatabaseClient{kind: dbclient.Redis})
	w.resetRedisBrowser()
	// 选择按键名持有：重建把选中的键从行里剔除，排序后行号变了选择仍在。
	w.redisBrowser.selectedKeys["key:b"] = true
	w.redisBrowser.selectedKeys["key:gone"] = true
	w.redisBrowser.keys = []string{"key:a", "key:b", "key:c"}
	w.redisBrowser.types = map[string]string{"key:a": "string", "key:b": "set", "key:c": "list"}
	w.rebuildRedisKeyRows()
	if !w.redisBrowser.selectedKeys["key:b"] {
		t.Fatal("rebuild dropped a selection whose key still exists")
	}
	if w.redisBrowser.selectedKeys["key:gone"] {
		t.Fatal("rebuild kept a selection whose key disappeared")
	}
	if w.redisBrowser.keySelection.Len() == 0 {
		t.Fatal("row-number selection was not re-projected after rebuild")
	}
	rowByKey := map[string]int{}
	for index, row := range w.redisBrowser.rows {
		rowByKey[row[0]] = index
	}
	if !w.redisBrowser.keySelection.Has(rowByKey["key:b"]) {
		t.Fatal("checkbox choice did not follow the key to its new row")
	}
	w.redisBrowser.sortColumn, w.redisBrowser.sortDesc = 0, true
	w.sortRedisKeyRows()
	if !w.redisBrowser.keySelection.Has(rowByKey["key:b"]) {
		t.Fatal("sort dropped the name-based selection")
	}
	if w.redisBrowser.selectedKeys["key:b"] != true {
		t.Fatal("name-based selection lost after sort")
	}
}

func TestDatabaseRedisProductionProtectionCoversKeyManagement(t *testing.T) {
	w, _ := sessionFixture(t, dbclient.Redis, &fakeDatabaseClient{kind: dbclient.Redis})
	w.resetRedisBrowser()
	w.profile.ProductionProtection = true
	w.redisBrowser.form = "add"
	w.redisBrowser.formKey.ReplaceRange(text.Range{Start: 0, End: 0}, "key")
	w.redisBrowser.formTTL.ReplaceRange(text.Range{Start: 0, End: 0}, "0")
	w.submitRedisKeyForm()
	if w.confirmQuery || w.actionError != w.owner.messages.Database.ProductionWriteBlocked {
		t.Fatalf("locked production write = confirm %v error %q", w.confirmQuery, w.actionError)
	}
	w.unlockProductionWrites()
	w.submitRedisKeyForm()
	if !w.confirmQuery || w.confirmTitle != w.owner.messages.Database.ProductionProtectionTitle || !strings.Contains(w.confirmMessage, w.owner.messages.Database.ProductionProtectionMessage) {
		t.Fatalf("production confirmation = %q / %q", w.confirmTitle, w.confirmMessage)
	}
}

func TestDatabaseRedisNativeMinimumWindowAndKeyForm(t *testing.T) {
	withRemoteWindowApplication(t, func(application *app.Application, host *remoteWindowHost) {
		state := newTestState(t, testOptions(t))
		state.options.Post = func(fn func()) { application.Delivery().Post(fn) }
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		client := &sessionDatabaseClient{kind: dbclient.Redis}
		client.query = func(_ context.Context, statement string, _ int) (dbclient.Result, error) {
			if strings.HasPrefix(statement, "SCAN ") {
				return dbclient.Result{Columns: []string{"Cursor", "Key"}, Cursor: "0", Rows: [][]string{{"0", "user:1"}}}, nil
			}
			return dbclient.Result{Columns: []string{"Value"}, Rows: [][]string{{"string"}}}, nil
		}
		w := &databaseWindow{
			owner: state, ctx: ctx, cancel: cancel, embedded: true,
			profile: databaseProfile{ID: "redis", Name: "Redis", Kind: dbclient.Redis, Address: "127.0.0.1:6379"},
			client:  client, browserTab: databaseBrowserData,
			browserSidebar: ui.SplitterState{Pos: 224},
			pagination:     pagination.State{Page: 1, PageSize: 50}, previewRow: -1,
		}
		w.initBrowserSchemaTree()
		w.resetRedisBrowser()
		w.redisMatchField.Bind(&w.redisBrowser.draftPattern)
		w.redisJumpField.Bind(&w.redisBrowser.jump)
		w.redisFormKeyField.Bind(&w.redisBrowser.formKey)
		w.redisFormValueField.Bind(&w.redisBrowser.formValue)
		w.redisFormTTLField.Bind(&w.redisBrowser.formTTL)
		w.schemaSearchField.Bind(&w.schemaSearch)
		w.pagination.Jumper().Bind(&w.pageJump)
		w.rows.rows = &w.displayRows
		state.database.windows = append(state.database.windows, w)
		window, err := application.OpenContentWindow(w.config(), nil)
		if err != nil {
			t.Fatal(err)
		}
		w.window = window
		defer w.close()
		w.loadRedisKeyspace("0", true)
		host.until(t, func() bool { return !w.running && len(w.redisBrowser.keys) == 1 })
		driver := nativeWindowDriver(t, host.windows[0].config)
		if err := driver.Resize(databaseWindowMinWidth, databaseWindowMinHeight); err != nil {
			t.Fatal(err)
		}
		for _, step := range []string{"keyspace", "add form", "cancel form", "rename form", "cancel rename form"} {
			if err := driver.Paint(); err != nil {
				t.Fatal(err)
			}
			for _, problem := range databaseLayoutProblems(driver.Snapshot()) {
				t.Errorf("%s layout: %s %q %s at %+v", step, problem.Kind, problem.Text, problem.Detail, problem.Bounds)
			}
			switch step {
			case "keyspace":
				driverClick(t, driver, driverHit(t, driver, state.messages.Database.RedisAdd, gfx.RoleButton))
			case "add form":
				if w.redisBrowser.form != "add" || w.redisBrowser.formTTL.String() != "0" {
					t.Fatalf("add form = %q, TTL = %q", w.redisBrowser.form, w.redisBrowser.formTTL.String())
				}
				driverClick(t, driver, driverHit(t, driver, state.messages.Database.Cancel, gfx.RoleButton))
			case "cancel form":
				if w.redisBrowser.form != "" {
					t.Fatal("cancel did not close add form")
				}
				w.redisBrowser.selected = "user:1"
				w.openRedisKeyForm("rename")
			case "rename form":
				key := hitOf(t, driver, hitDatabaseWindowRedisFormKey)
				if w.redisBrowser.form != "rename" || !key.ReadOnly || w.redisBrowser.formKey.String() != "user:1" {
					t.Fatalf("rename form = %q, key = %q, read-only = %v", w.redisBrowser.form, w.redisBrowser.formKey.String(), key.ReadOnly)
				}
				driverClick(t, driver, driverHit(t, driver, state.messages.Database.Cancel, gfx.RoleButton))
			case "cancel rename form":
				if w.redisBrowser.form != "" {
					t.Fatal("cancel did not close rename form")
				}
			}
		}
	})
}

func TestDatabaseRedisReadOnlyRejectsKeyManagement(t *testing.T) {
	w, _ := sessionFixture(t, dbclient.Redis, &fakeDatabaseClient{kind: dbclient.Redis})
	w.resetRedisBrowser()
	w.profile.ReadOnly = true
	w.redisBrowser.form = "add"
	w.redisBrowser.formKey.ReplaceRange(text.Range{Start: 0, End: 0}, "key")
	w.submitRedisKeyForm()
	if w.confirmQuery || w.pendingWrite != nil {
		t.Fatal("read-only connection accepted Redis key management")
	}
}

func TestDatabaseRedisDetailPaneViewToggleAndCopy(t *testing.T) {
	options := testOptions(t)
	options.Invalidate = func() {}
	state := newTestState(t, options)
	w := databaseTabFixture(t, state, 906, "Redis", "")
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
	compact := `{"b":1,"a":[1,2]}`
	w.result = dbclient.Result{
		Columns: []string{"Key", "Type", "TTL", "Value"},
		Rows:    [][]string{{"config", "string", "-1", compact}},
	}
	w.resultColumns = slices.Clone(w.result.Columns)
	w.rows.rows = &w.result.Rows
	w.rebuildResultColumns()
	seedRedisSelection(t, w, "string")
	state.activateDatabaseTab(w.id)
	var canvas gfx.Canvas
	state.Paint(&canvas, gfx.Size{Width: 1400, Height: 900})
	for _, id := range []gfx.ID{hitDatabaseWindowRedisViewJSON, hitDatabaseWindowRedisViewLine, hitDatabaseWindowRedisViewRaw} {
		if _, ok := hitByID(&canvas, id); !ok {
			t.Fatal("the view toggle was not painted")
		}
	}
	if hit, ok := hitByID(&canvas, hitDatabaseWindowRedisViewJSON); !ok || !hit.Checked {
		t.Fatalf("json view ok=%v checked=%v, want the default checked json view", ok, hit.Checked)
	}
	if _, ok := hitByID(&canvas, hitDatabaseWindowRedisCopyValue); !ok {
		t.Fatal("the copy value button was not painted")
	}
	// 复制值取原始值。
	var copied string
	state.options.SetClipboardText = func(value string) error { copied = value; return nil }
	w.act(hitDatabaseWindowRedisCopyValue)
	if copied != compact {
		t.Fatalf("copied %q, want %q", copied, compact)
	}
	// 行视图是紧凑单行 JSON，原文视图回到原始文本。
	w.act(hitDatabaseWindowRedisViewLine)
	if w.redisBrowser.detailView != redisViewLine {
		t.Fatal("the line view action did not switch the detail view")
	}
	if got := w.redisDetailCompactJSON(); got != `{"a":[1,2],"b":1}` {
		t.Fatalf("compact value = %q", got)
	}
	w.act(hitDatabaseWindowRedisViewRaw)
	if w.redisBrowser.detailView != redisViewRaw {
		t.Fatal("the raw view action did not switch the detail view")
	}
	w.act(hitDatabaseWindowRedisViewJSON)
	if w.redisBrowser.detailView != redisViewJSON {
		t.Fatal("the json view action did not switch the detail view back")
	}
	// 非 JSON 值只有原文可用；复制值仍可用。
	w.redisBrowser.detailResult.Rows[0][3] = "plain text"
	var plain gfx.Canvas
	state.Paint(&plain, gfx.Size{Width: 1400, Height: 900})
	for _, id := range []gfx.ID{hitDatabaseWindowRedisViewJSON, hitDatabaseWindowRedisViewLine} {
		if hit, ok := hitByID(&plain, id); !ok || !hit.Disabled {
			t.Fatalf("plain value view toggle ok=%v disabled=%v, want disabled", ok, hit.Disabled)
		}
	}
	if hit, ok := hitByID(&plain, hitDatabaseWindowRedisViewRaw); !ok || hit.Disabled {
		t.Fatalf("raw view toggle ok=%v disabled=%v, want enabled", ok, hit.Disabled)
	}
	if _, ok := hitByID(&plain, hitDatabaseWindowRedisCopyValue); !ok {
		t.Fatal("the copy value button disappeared for a plain value")
	}
}

func TestDatabaseRedisInspectFetchesElementCount(t *testing.T) {
	for _, test := range []struct {
		name      string
		kind      string
		count     string
		countFail bool
		wantCount int64
		wantValid bool
	}{
		{"hash", "hash", "3", false, 3, true},
		{"list", "list", "7", false, 7, true},
		{"count denied", "hash", "", true, 0, false},
		{"string", "string", "", false, 0, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			client := &sessionDatabaseClient{kind: dbclient.Redis}
			client.query = func(_ context.Context, statement string, _ int) (dbclient.Result, error) {
				switch {
				case strings.HasPrefix(statement, "TYPE "):
					return dbclient.Result{Rows: [][]string{{test.kind}}}, nil
				case strings.HasPrefix(statement, "TTL "):
					return dbclient.Result{Rows: [][]string{{"-1"}}}, nil
				case strings.HasPrefix(statement, "GET "):
					return dbclient.Result{Rows: [][]string{{"v"}}}, nil
				case strings.HasPrefix(statement, "HSCAN "), strings.HasPrefix(statement, "LRANGE "),
					strings.HasPrefix(statement, "SSCAN "), strings.HasPrefix(statement, "ZRANGE "),
					strings.HasPrefix(statement, "XRANGE "):
					return dbclient.Result{Rows: [][]string{{"0"}, {"member", "v"}}}, nil
				}
				if statement == redisCountStatement(test.kind, "h") {
					if test.countFail {
						return dbclient.Result{}, errors.New("count denied")
					}
					return dbclient.Result{Rows: [][]string{{test.count}}}, nil
				}
				return dbclient.Result{}, errors.New("unexpected statement " + statement)
			}
			w, posted := sessionFixture(t, dbclient.Redis, client)
			w.resetRedisBrowser()
			w.inspectRedisKey("h")
			drainDatabasePosts(t, posted, func() bool { return !w.running })
			if w.resultError != "" {
				t.Fatalf("inspection failed: %q", w.resultError)
			}
			if w.redisBrowser.detailCount != test.wantCount || w.redisBrowser.detailCountValid != test.wantValid {
				t.Fatalf("count=%d valid=%v, want %d/%v", w.redisBrowser.detailCount, w.redisBrowser.detailCountValid, test.wantCount, test.wantValid)
			}
			if w.redisBrowser.detailView != redisViewJSON {
				t.Fatalf("detail view = %d, want the json default", w.redisBrowser.detailView)
			}
		})
	}
}

// TestDatabaseRedisInspectAtomicCommitAndEditIntent covers 9.14: a failed or
// busy inspection must keep the previously committed detail snapshot intact,
// and a double-click edit intent must die with its own request instead of
// firing on a later successful single click.
func TestDatabaseRedisInspectAtomicCommitAndEditIntent(t *testing.T) {
	client := &sessionDatabaseClient{kind: dbclient.Redis}
	inspected := make(map[string]bool)
	client.query = func(_ context.Context, statement string, _ int) (dbclient.Result, error) {
		switch {
		case strings.HasPrefix(statement, "TYPE "):
			key := strings.TrimPrefix(statement, "TYPE ")
			if key == `"gone"` && inspected["fail-armed"] {
				return dbclient.Result{}, errors.New("key expired")
			}
			return dbclient.Result{Rows: [][]string{{"string"}}}, nil
		case strings.HasPrefix(statement, "TTL "):
			return dbclient.Result{Rows: [][]string{{"-1"}}}, nil
		case strings.HasPrefix(statement, "GET "):
			key := strings.TrimPrefix(statement, "GET ")
			return dbclient.Result{Rows: [][]string{{"value-of-" + key}}}, nil
		}
		return dbclient.Result{}, errors.New("unexpected statement " + statement)
	}
	client.exec = func(_ context.Context, statement string) (dbclient.Result, error) {
		if statement == "DEL `pending-key`" {
			return dbclient.Result{}, nil
		}
		return dbclient.Result{}, errors.New("unexpected write " + statement)
	}
	w, posted := sessionFixture(t, dbclient.Redis, client)
	w.resetRedisBrowser()
	drainInspection := func(key string) {
		t.Helper()
		drainDatabasePosts(t, posted, func() bool { return !w.running && w.redisBrowser.detailKey == key })
	}

	w.inspectRedisKeyWithEdit("a", false)
	drainInspection("a")
	if w.redisBrowser.selected != "a" || !w.redisBrowser.detailSet {
		t.Fatalf("first inspection = selected %q set %v", w.redisBrowser.selected, w.redisBrowser.selectedSet)
	}
	committedA := w.redisBrowser.detailResult
	drainPageError := func() {
		t.Helper()
		drainDatabasePosts(t, posted, func() bool { return !w.running && w.pageResult(databaseBrowserData).error != "" })
	}

	// 键 B 检查失败：选中与详情仍指向 A，面板不出现 B 键名配 A 值之外的混合态。
	inspected["fail-armed"] = true
	w.inspectRedisKey("gone")
	drainPageError()
	if w.redisBrowser.selected != "a" || w.redisBrowser.detailKey != "a" {
		t.Fatalf("failed inspection switched detail to %q/%q", w.redisBrowser.selected, w.redisBrowser.detailKey)
	}
	if !reflect.DeepEqual(w.redisBrowser.detailResult, committedA) {
		t.Fatal("failed inspection replaced the committed detail snapshot")
	}
	inspected["fail-armed"] = false
	w.pageResult(databaseBrowserData).error = ""

	// 忙碌期间点击 C：详情保持 A，只提示忙碌；忙碌检查不产生回调。
	w.dataRunning = true
	w.inspectRedisKey("c")
	if w.redisBrowser.detailKey != "a" || w.redisBrowser.error == "" {
		t.Fatalf("busy inspection = detail %q error %q", w.redisBrowser.detailKey, w.redisBrowser.error)
	}
	w.dataRunning = false
	w.redisBrowser.error = ""
	drainDatabasePosts(t, posted, func() bool { return !w.running })

	// 双击 B 检查失败后单击 C 成功：编辑器不得自动打开；双击成功才开一次。
	inspected["fail-armed"] = true
	w.inspectRedisKeyWithEdit("gone", true)
	drainPageError()
	if w.editDialog {
		t.Fatal("a failed double-click request opened the editor")
	}
	inspected["fail-armed"] = false
	w.pageResult(databaseBrowserData).error = ""
	w.inspectRedisKeyWithEdit("c", true)
	drainInspection("c")
	if !w.editDialog {
		t.Fatal("a successful double-click request did not open the editor once")
	}
	w.editDialog = false
	w.inspectRedisKey("a")
	drainInspection("a")
	if w.editDialog {
		t.Fatal("a later single click auto-opened the editor")
	}
}
