package workbench

import (
	"context"
	"errors"
	"fmt"
	"os"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/text"
	"motty/internal/dbclient"
)

func TestDatabaseRedisMutationStatementsQuoteEveryArgument(t *testing.T) {
	key := "key\"\\\n"
	cases := []struct {
		action databaseRedisEditAction
		script string
		args   []string
	}{
		{databaseRedisHashSave, databaseRedisHashSetScript, []string{"field\"", "value\n", "old\n", "true"}},
		{databaseRedisHashDelete, databaseRedisHashDelScript, []string{"field"}},
		{databaseRedisSetAdd, databaseRedisSetAddScript, []string{"member"}},
		{databaseRedisSetDelete, databaseRedisSetRemScript, []string{"member"}},
		{databaseRedisZSetSave, databaseRedisZSetAddScript, []string{"member", "1.25", "1", "true"}},
		{databaseRedisZSetDelete, databaseRedisZSetRemScript, []string{"member"}},
		{databaseRedisListPushLeft, databaseRedisListPushScript, []string{"left", "value"}},
		{databaseRedisListPushRight, databaseRedisListPushScript, []string{"right", "value"}},
		{databaseRedisListSave, databaseRedisListSetScript, []string{"2", "old", "new"}},
	}
	for _, test := range cases {
		statement, err := databaseRedisMutationStatement(test.action, key, test.args...)
		want := "EVAL " + quoteRedisArgument(test.script) + " 1 " + quoteRedisArgument(key)
		for _, arg := range test.args {
			want += " " + quoteRedisArgument(arg)
		}
		if err != nil || statement != want {
			t.Errorf("%s statement = %q, %v; want %q", test.action, statement, err, want)
		}
	}
	if statement, err := databaseRedisMutationStatement("unknown", key); err == nil || statement != "" {
		t.Fatalf("unknown action = %q, %v", statement, err)
	}
}

func TestDatabaseRedisEditorLoadsTypedPages(t *testing.T) {
	client := &fakeDatabaseClient{kind: dbclient.Redis}
	client.onQuery = func(statement string) dbclient.Result {
		switch {
		case strings.HasPrefix(statement, "HSCAN "):
			return dbclient.Result{Columns: []string{"Value"}, Rows: [][]string{{"7"}, {`["field","value"]`}}, NestedCells: map[[2]int]bool{{1, 0}: true}}
		case strings.HasPrefix(statement, "SSCAN "):
			return dbclient.Result{Columns: []string{"Value"}, Rows: [][]string{{"8"}, {`["member"]`}}, NestedCells: map[[2]int]bool{{1, 0}: true}}
		case strings.HasPrefix(statement, "LRANGE "):
			return dbclient.Result{Columns: []string{"Value"}, Rows: [][]string{{"one"}, {"two"}}}
		case strings.HasPrefix(statement, "ZRANGE "):
			return dbclient.Result{Columns: []string{"Value"}, Rows: [][]string{{"alice"}, {"1.5"}, {"bob"}, {"2"}}}
		default:
			return dbclient.Result{}
		}
	}
	cases := []struct {
		kind   string
		rows   [][]string
		cursor string
		more   bool
	}{
		{"hash", [][]string{{"field", "value"}}, "7", true},
		{"set", [][]string{{"member"}}, "8", true},
		{"list", [][]string{{"100", "one"}, {"101", "two"}}, "", false},
		{"zset", [][]string{{"alice", "1.5"}, {"bob", "2"}}, "", false},
	}
	for _, test := range cases {
		data, err := loadRedisEditorData(context.Background(), client, "key", test.kind, "0", 100)
		if err != nil || !reflect.DeepEqual(data.rows, test.rows) || data.cursor != test.cursor || data.hasMore != test.more {
			t.Errorf("%s page = %+v, %v; want rows %#v cursor %q more %v", test.kind, data, err, test.rows, test.cursor, test.more)
		}
	}
	if !reflect.DeepEqual(client.queries, []string{
		`HSCAN "key" "0" COUNT 100`, `SSCAN "key" "0" COUNT 100`,
		`LRANGE "key" 100 200`, `ZRANGE "key" 200 400 WITHSCORES`,
	}) {
		t.Fatalf("editor queries = %#v", client.queries)
	}
}

func TestDatabaseRedisEditorCapsOffsetPages(t *testing.T) {
	listRows := make([][]string, 0, databaseRedisEditorPageSize+1)
	zsetRows := make([][]string, 0, (databaseRedisEditorPageSize+1)*2)
	for index := 0; index <= databaseRedisEditorPageSize; index++ {
		listRows = append(listRows, []string{strconv.Itoa(index)})
		zsetRows = append(zsetRows, []string{fmt.Sprintf("member-%d", index)}, []string{strconv.Itoa(index)})
	}
	client := &fakeDatabaseClient{kind: dbclient.Redis}
	client.onQuery = func(statement string) dbclient.Result {
		if strings.HasPrefix(statement, "LRANGE ") {
			return dbclient.Result{Columns: []string{"Value"}, Rows: listRows}
		}
		return dbclient.Result{Columns: []string{"Value"}, Rows: zsetRows}
	}
	for _, kind := range []string{"list", "zset"} {
		data, err := loadRedisEditorData(context.Background(), client, "key", kind, "", 100)
		if err != nil || len(data.rows) != databaseRedisEditorPageSize || !data.hasMore || data.offset != 100 {
			t.Fatalf("%s offset page = %+v, %v", kind, data, err)
		}
		if data.rows[0][0] == "" || data.rows[len(data.rows)-1][0] == "" {
			t.Fatalf("%s offset page has empty identifiers: %+v", kind, data.rows)
		}
	}
}

func TestDatabaseRedisEditorStartsWithFirstScanCursor(t *testing.T) {
	if editor := newDatabaseRedisEditor("key", "hash"); editor.pageCursor != "0" {
		t.Fatalf("initial Redis scan cursor = %q; want 0", editor.pageCursor)
	}
}

func TestDatabaseRedisEditorTracksExpectedValue(t *testing.T) {
	editor := newDatabaseRedisEditor("key", "hash")
	editor.rows = [][]string{{"field", ""}}
	editor.table.Select(0)
	if value, selected := editor.expectedValue("field"); !selected || value != "" {
		t.Fatalf("selected empty value = %q, %v", value, selected)
	}
	if value, selected := editor.expectedValue("other"); selected || value != "" {
		t.Fatalf("different field = %q, %v", value, selected)
	}
	editor.table.Select(-1)
	if _, selected := editor.expectedValue("field"); selected {
		t.Fatal("missing selection supplied an expected value")
	}
}

func TestDatabaseRedisEditorRequiresFreshBaseline(t *testing.T) {
	state := newTestState(t, testOptions(t))
	editor := newDatabaseRedisEditor("key", "hash")
	editor.primary = *text.NewEditor("field")
	editor.value = *text.NewEditor("new")
	w := &databaseWindow{owner: state, redisEditor: editor}
	w.submitRedisEditor(databaseRedisHashSave)
	if w.confirmQuery || w.pendingWrite != nil {
		t.Fatal("Redis write was accepted without a loaded baseline")
	}
	editor.baselineValid = true
	w.submitRedisEditor(databaseRedisHashSave)
	if !w.confirmQuery || w.pendingWrite == nil {
		t.Fatal("Redis write was rejected with a valid baseline")
	}
}

// 写失败后旧基线仍有效：错误展示后编辑器恢复可编辑，允许直接重试；
// 写成功但详情加载失败时基线失效，重载入口能重建基线恢复输入。
func TestDatabaseRedisEditorRecoversFromWriteAndDetailFailures(t *testing.T) {
	var failWrites atomic.Bool
	failDetail := atomic.Bool{}
	client := &sessionDatabaseClient{kind: dbclient.Redis}
	client.exec = func(_ context.Context, statement string) (dbclient.Result, error) {
		if strings.HasPrefix(statement, "EVAL ") {
			if failWrites.Load() {
				return dbclient.Result{}, errors.New("write denied")
			}
			return dbclient.Result{}, nil
		}
		if statement == "INFO keyspace" {
			return dbclient.Result{}, errors.New("no info")
		}
		return dbclient.Result{}, errors.New("unexpected exec " + statement)
	}
	client.query = func(_ context.Context, statement string, _ int) (dbclient.Result, error) {
		switch {
		case failDetail.Load() && strings.HasPrefix(statement, "HSCAN "):
			return dbclient.Result{}, errors.New("detail failed")
		case strings.HasPrefix(statement, "HSCAN "):
			return dbclient.Result{Columns: []string{"Value"}, Rows: [][]string{{"7"}, {`["field","old"]`}}, NestedCells: map[[2]int]bool{{1, 0}: true}}, nil
		case strings.HasPrefix(statement, "TYPE "), strings.HasPrefix(statement, "TTL "):
			// 写成功后的巡检会读回类型与 TTL，保证详情重载是唯一失败点。
			return dbclient.Result{Columns: []string{"Value"}, Rows: [][]string{{"hash"}}}, nil
		default:
			return dbclient.Result{}, errors.New("unexpected query " + statement)
		}
	}
	w, posted := sessionFixture(t, dbclient.Redis, client)
	editor := newDatabaseRedisEditor("key", "hash")
	w.redisEditor = editor
	w.editDialog = true
	w.loadRedisEditor(editor, "0", 0, nil)
	drainDatabasePosts(t, posted, func() bool { return !editor.loading && editor.baselineValid })
	w.invalidate()
	editor.table.Select(0)
	w.selectRedisEditorRow()

	w.submitRedisEditor(databaseRedisHashSave)
	if !w.confirmQuery || w.pendingWrite == nil {
		t.Fatal("write confirmation was not staged")
	}
	statement := w.pendingWrite.statement
	w.clearPendingConfirmation()
	w.pendingWrite = &databasePendingWrite{statement: statement, tab: w.resultTab(), redisEditor: true}

	// 写失败：基线恢复，输入不再禁用。
	failWrites.Store(true)
	if !w.executeRedisEditorWrite(*w.pendingWrite) {
		t.Fatal("redis editor write did not start")
	}
	drainDatabasePosts(t, posted, func() bool { return !w.writeRunning && !editor.loading })
	if editor.error == "" || !editor.baselineValid {
		t.Fatalf("write failure state: error=%q baselineValid=%v", editor.error, editor.baselineValid)
	}

	// 写成功但详情加载失败：基线失效后通过重载入口恢复。
	failWrites.Store(false)
	failDetail.Store(true)
	w.submitRedisEditor(databaseRedisHashSave)
	if !w.confirmQuery || w.pendingWrite == nil {
		t.Fatal("second write confirmation was not staged")
	}
	statement = w.pendingWrite.statement
	w.clearPendingConfirmation()
	w.pendingWrite = &databasePendingWrite{statement: statement, tab: w.resultTab(), redisEditor: true}
	if !w.executeRedisEditorWrite(*w.pendingWrite) {
		t.Fatal("second redis editor write did not start")
	}
	drainDatabasePosts(t, posted, func() bool { return !w.writeRunning && !editor.loading })
	if editor.error == "" || editor.baselineValid {
		t.Fatalf("detail failure state: error=%q baselineValid=%v", editor.error, editor.baselineValid)
	}
	failDetail.Store(false)
	w.loadRedisEditor(editor, editor.pageCursor, editor.offset, nil)
	drainDatabasePosts(t, posted, func() bool { return !editor.loading && editor.baselineValid })
	if editor.error != "" {
		t.Fatalf("reload kept the error: %q", editor.error)
	}
}

func TestDatabaseRedisEditorKeepsJSONLookingScalars(t *testing.T) {
	literal := `["x","y","z"]`
	client := &fakeDatabaseClient{kind: dbclient.Redis}
	client.onQuery = func(statement string) dbclient.Result {
		switch {
		case strings.HasPrefix(statement, "HSCAN "):
			return dbclient.Result{Columns: []string{"Value"}, Rows: [][]string{{"0"}, {"field"}, {literal}}}
		case strings.HasPrefix(statement, "SSCAN "):
			return dbclient.Result{Columns: []string{"Value"}, Rows: [][]string{{"0"}, {literal}}}
		default:
			return dbclient.Result{Columns: []string{"Value"}, Rows: [][]string{{literal}, {"1"}}}
		}
	}
	for _, test := range []struct {
		kind string
		want [][]string
	}{
		{"hash", [][]string{{"field", literal}}},
		{"set", [][]string{{literal}}},
		{"zset", [][]string{{literal, "1"}}},
	} {
		data, err := loadRedisEditorData(context.Background(), client, "key", test.kind, "0", 0)
		if err != nil || !reflect.DeepEqual(data.rows, test.want) {
			t.Fatalf("%s literal scalar page = %+v, %v; want %#v", test.kind, data, err, test.want)
		}
	}
}

func TestDatabaseRedisEditorLoadsResp3SortedSetPairs(t *testing.T) {
	cases := []struct {
		name   string
		rows   [][]string
		nested map[[2]int]bool
		want   [][]string
	}{
		{"flat", [][]string{{"alice"}, {"1.5"}, {"bob"}, {"2"}}, nil, [][]string{{"alice", "1.5"}, {"bob", "2"}}},
		{"pairs", [][]string{{`["alice",1.5]`}, {`["bob",2]`}}, map[[2]int]bool{{0, 0}: true, {1, 0}: true}, [][]string{{"alice", "1.5"}, {"bob", "2"}}},
		{"wrapped pair", [][]string{{`[["alice",1.5]]`}}, map[[2]int]bool{{0, 0}: true}, [][]string{{"alice", "1.5"}}},
		{"wrapped pairs", [][]string{{`[["alice",1.5],["bob",2]]`}}, map[[2]int]bool{{0, 0}: true}, [][]string{{"alice", "1.5"}, {"bob", "2"}}},
		{"literal JSON member", [][]string{{`["alice",1.5]`}, {"2"}}, nil, [][]string{{`["alice",1.5]`, "2"}}},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			client := &fakeDatabaseClient{kind: dbclient.Redis, result: dbclient.Result{
				Columns: []string{"Value"}, Rows: test.rows, NestedCells: test.nested,
			}}
			data, err := loadRedisEditorData(context.Background(), client, "scores", "zset", "", 0)
			if err != nil || !reflect.DeepEqual(data.rows, test.want) {
				t.Fatalf("RESP3 sorted set = %+v, %v; want %#v", data, err, test.want)
			}
		})
	}
}

func TestDatabaseRedisEditorRejectsAmbiguousSortedSetData(t *testing.T) {
	client := &fakeDatabaseClient{kind: dbclient.Redis, result: dbclient.Result{
		Columns: []string{"Value"}, Rows: [][]string{{`["literal",1]`}, {"2"}}, NestedCells: map[[2]int]bool{{0, 0}: true}},
	}
	if _, err := loadRedisEditorData(context.Background(), client, "scores", "zset", "", 0); err == nil {
		t.Fatal("mixed flat and nested sorted-set replies were accepted")
	}
}

func TestDatabaseRedisEditorRejectsUnrepresentableNestedValues(t *testing.T) {
	for _, test := range []struct {
		kind   string
		result dbclient.Result
	}{
		{"hash", dbclient.Result{Columns: []string{"Value"}, Rows: [][]string{{"0"}, {`["field","\x00"]`}}, NestedCells: map[[2]int]bool{{1, 0}: true}}},
		{"set", dbclient.Result{Columns: []string{"Value"}, Rows: [][]string{{"0"}, {`["\x00"]`}}, NestedCells: map[[2]int]bool{{1, 0}: true}}},
		{"zset", dbclient.Result{Columns: []string{"Value"}, Rows: [][]string{{`[["\x00",1]]`}}, NestedCells: map[[2]int]bool{{0, 0}: true}}},
	} {
		t.Run(test.kind, func(t *testing.T) {
			client := &fakeDatabaseClient{kind: dbclient.Redis, result: test.result}
			if _, err := loadRedisEditorData(context.Background(), client, "key", test.kind, "0", 0); err == nil {
				t.Fatal("unrepresentable nested Redis value was accepted for editing")
			}
		})
	}
}

func TestDatabaseRedisEditorRejectsTruncatedData(t *testing.T) {
	client := &fakeDatabaseClient{kind: dbclient.Redis, result: dbclient.Result{Truncated: true}}
	if _, err := loadRedisEditorData(context.Background(), client, "key", "list", "", 0); err == nil {
		t.Fatal("truncated Redis data was accepted for editing")
	}
	client.result = dbclient.Result{ValueTruncated: true}
	if _, err := loadRedisEditorData(context.Background(), client, "key", "hash", "0", 0); err == nil {
		t.Fatal("value-truncated Redis data was accepted for editing")
	}
}

func TestDatabaseRedisEditorValidatesScoresAndSelections(t *testing.T) {
	state := newTestState(t, testOptions(t))
	editor := newDatabaseRedisEditor("scores", "zset")
	editor.baselineValid = true
	editor.primary = *text.NewEditor("alice")
	editor.score = *text.NewEditor("NaN")
	w := &databaseWindow{owner: state, redisEditor: editor}
	w.submitRedisEditor(databaseRedisZSetSave)
	if w.confirmQuery || editor.error != state.messages.Database.RedisInvalidScore {
		t.Fatalf("invalid score confirmation = %v, error = %q", w.confirmQuery, editor.error)
	}
	editor.score = *text.NewEditor(" 2.50 ")
	w.submitRedisEditor(databaseRedisZSetSave)
	if !w.confirmQuery || w.pendingWrite == nil || !w.pendingWrite.redisEditor {
		t.Fatal("valid sorted-set edit did not enter Redis editor confirmation")
	}
	want, err := databaseRedisMutationStatement(databaseRedisZSetSave, "scores", "alice", "2.5", "", "false")
	if err != nil || w.pendingWrite.statement != want {
		t.Fatalf("normalized score statement = %q, %v; want %q", w.pendingWrite.statement, err, want)
	}
	w.pendingQuery, w.pendingWrite, w.confirmQuery = "", nil, false
	editor.table.Select(0)
	w.submitRedisEditor(databaseRedisZSetDelete)
	if w.confirmQuery || editor.error != state.messages.Database.RedisSelectItem {
		t.Fatalf("missing selection confirmation = %v, error = %q", w.confirmQuery, editor.error)
	}
}

func TestDatabaseRedisEditorClosesOnDisconnect(t *testing.T) {
	editor := newDatabaseRedisEditor("key", "hash")
	editor.loading = true
	w := &databaseWindow{
		owner: &State{}, redisEditor: editor, running: true, editDialog: true, confirmQuery: true,
		pendingQuery: "write", pendingWrite: &databasePendingWrite{redisEditor: true},
	}
	w.closeRedisEditorOnDisconnect()
	if w.running || w.editDialog || w.confirmQuery || w.redisEditor != nil || w.pendingWrite != nil || w.pendingQuery != "" {
		t.Fatalf("disconnect left Redis editor state: %+v", w)
	}
}

func TestDatabaseRedisIntegrationEditsCompositeTypes(t *testing.T) {
	address := os.Getenv("MOTTY_TEST_REDIS_ADDR")
	if address == "" {
		t.Skip("set MOTTY_TEST_REDIS_ADDR to run against an isolated Redis server")
	}
	client, err := dbclient.Connect(context.Background(), dbclient.Config{Kind: dbclient.Redis, Address: address, Timeout: 2 * time.Second})
	if err != nil {
		t.Fatal(err)
	}
	prefix := fmt.Sprintf("motty-composite-%d-", time.Now().UnixNano())
	literal := `["x","y","z"]`
	keys := []string{prefix + "hash", prefix + "set", prefix + "zset", prefix + "list", prefix + "stale-hash", prefix + "stale-zset", prefix + "missing-list"}
	defer func() {
		args := make([]string, len(keys))
		for index, key := range keys {
			args[index] = quoteRedisArgument(key)
		}
		_, _ = client.Exec(context.Background(), "DEL "+strings.Join(args, " "))
		_ = client.Close()
	}()
	seed := []string{
		"HSET " + quoteRedisArgument(keys[0]) + " field old",
		"SADD " + quoteRedisArgument(keys[1]) + " old " + quoteRedisArgument(literal),
		"ZADD " + quoteRedisArgument(keys[2]) + " 1 old",
		"RPUSH " + quoteRedisArgument(keys[3]) + " first second",
		"HSET " + quoteRedisArgument(keys[4]) + " field old",
		"ZADD " + quoteRedisArgument(keys[5]) + " 1 old",
		"RPUSH " + quoteRedisArgument(keys[6]) + " only",
	}
	for _, statement := range seed {
		if _, err := client.Exec(context.Background(), statement); err != nil {
			t.Fatal(err)
		}
	}
	for index, kind := range []string{"hash", "set", "zset", "list"} {
		data, err := loadRedisEditorData(context.Background(), client, keys[index], kind, "0", 0)
		if err != nil || len(data.rows) == 0 {
			t.Fatalf("load %s = %+v, %v", kind, data, err)
		}
	}
	setData, err := loadRedisEditorData(context.Background(), client, keys[1], "set", "0", 0)
	if err != nil || !slices.ContainsFunc(setData.rows, func(row []string) bool { return len(row) == 1 && row[0] == literal }) {
		t.Fatalf("literal JSON set member = %+v, %v", setData, err)
	}
	hashData, _ := loadRedisEditorData(context.Background(), client, keys[0], "hash", "0", 0)
	listData, _ := loadRedisEditorData(context.Background(), client, keys[3], "list", "", 0)
	cases := []struct {
		action databaseRedisEditAction
		key    string
		args   []string
		check  string
		want   string
	}{
		{databaseRedisHashSave, keys[0], []string{hashData.rows[0][0], "new", hashData.rows[0][1], "true"}, "HGET " + quoteRedisArgument(keys[0]) + " " + quoteRedisArgument(hashData.rows[0][0]), "new"},
		{databaseRedisHashDelete, keys[0], []string{hashData.rows[0][0]}, "EXISTS " + quoteRedisArgument(keys[0]), "0"},
		{databaseRedisSetAdd, keys[1], []string{"new"}, "SISMEMBER " + quoteRedisArgument(keys[1]) + " new", "1"},
		{databaseRedisSetDelete, keys[1], []string{"old"}, "SISMEMBER " + quoteRedisArgument(keys[1]) + " old", "0"},
		{databaseRedisZSetSave, keys[2], []string{"old", "2.5", "1", "true"}, "ZSCORE " + quoteRedisArgument(keys[2]) + " old", "2.5"},
		{databaseRedisZSetDelete, keys[2], []string{"old"}, "ZCARD " + quoteRedisArgument(keys[2]), "0"},
		{databaseRedisListSave, keys[3], []string{listData.rows[0][0], listData.rows[0][1], "changed"}, "LINDEX " + quoteRedisArgument(keys[3]) + " " + listData.rows[0][0], "changed"},
		{databaseRedisListPushLeft, keys[3], []string{"left", "zero"}, "LINDEX " + quoteRedisArgument(keys[3]) + " 0", "zero"},
		{databaseRedisListPushRight, keys[3], []string{"right", "tail"}, "LINDEX " + quoteRedisArgument(keys[3]) + " -1", "tail"},
	}
	for _, test := range cases {
		statement, err := databaseRedisMutationStatement(test.action, test.key, test.args...)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := client.Exec(context.Background(), statement); err != nil {
			t.Fatalf("%s: %v", test.action, err)
		}
		result, err := client.Query(context.Background(), test.check, 10)
		if err != nil || databaseResultCell(result, 0, 0) != test.want {
			t.Fatalf("%s check = %+v, %v; want %q", test.action, result, err, test.want)
		}
	}
	for _, statement := range []string{
		"HSET " + quoteRedisArgument(keys[4]) + " field external",
		"ZADD " + quoteRedisArgument(keys[5]) + " 9 old",
		"LPOP " + quoteRedisArgument(keys[6]),
	} {
		if _, err := client.Exec(context.Background(), statement); err != nil {
			t.Fatal(err)
		}
	}
	for _, test := range []struct {
		action databaseRedisEditAction
		key    string
		args   []string
		check  string
		want   string
	}{
		{databaseRedisHashSave, keys[4], []string{"field", "stale", "old", "true"}, "HGET " + quoteRedisArgument(keys[4]) + " field", "external"},
		{databaseRedisZSetSave, keys[5], []string{"old", "2.5", "1", "true"}, "ZSCORE " + quoteRedisArgument(keys[5]) + " old", "9"},
		{databaseRedisListSave, keys[6], []string{"0", "only", "stale"}, "EXISTS " + quoteRedisArgument(keys[6]), "0"},
	} {
		statement, err := databaseRedisMutationStatement(test.action, test.key, test.args...)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := client.Exec(context.Background(), statement); err == nil {
			t.Fatalf("%s overwrote externally changed data", test.action)
		}
		result, err := client.Query(context.Background(), test.check, 10)
		if err != nil || databaseResultCell(result, 0, 0) != test.want {
			t.Fatalf("%s stale check = %+v, %v; want %q", test.action, result, err, test.want)
		}
	}
	wrongType, err := databaseRedisMutationStatement(databaseRedisHashSave, keys[3], "field", "value", "", "false")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := client.Exec(context.Background(), wrongType); err == nil {
		t.Fatal("hash mutation replaced a list key")
	}
	stale, err := databaseRedisMutationStatement(databaseRedisListSave, keys[3], listData.rows[0][0], listData.rows[0][1], "stale")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := client.Exec(context.Background(), stale); err == nil {
		t.Fatal("stale list edit overwrote a changed item")
	}
}

func TestDatabaseNativeWindowEditsRedisCompositeTypes(t *testing.T) {
	cases := []struct {
		kind       string
		loadResult dbclient.Result
		inputIndex int
		prepare    func(*databaseRedisEditor)
		action     databaseRedisEditAction
		args       []string
	}{
		{
			kind: "set", inputIndex: 0, action: databaseRedisSetAdd, args: []string{"new"},
			loadResult: dbclient.Result{Columns: []string{"Value"}, Rows: [][]string{{"0"}, {`["old"]`}}, NestedCells: map[[2]int]bool{{1, 0}: true}},
			prepare: func(editor *databaseRedisEditor) {
				editor.primary.ReplaceRange(gfxTextRange(&editor.primary), "new")
			},
		},
		{
			kind: "zset", inputIndex: 1, action: databaseRedisZSetSave, args: []string{"old", "2.5", "1", "true"},
			loadResult: dbclient.Result{Columns: []string{"Value"}, Rows: [][]string{{`[["old",1]]`}}, NestedCells: map[[2]int]bool{{0, 0}: true}},
			prepare: func(editor *databaseRedisEditor) {
				editor.table.Select(0)
				editor.score.ReplaceRange(gfxTextRange(&editor.score), " 2.50 ")
			},
		},
		{
			kind: "list", inputIndex: 0, action: databaseRedisListSave, args: []string{"0", "first", "changed"},
			loadResult: dbclient.Result{Columns: []string{"Value"}, Rows: [][]string{{"first"}, {"second"}}},
			prepare: func(editor *databaseRedisEditor) {
				editor.table.Select(0)
				editor.value.ReplaceRange(gfxTextRange(&editor.value), "changed")
			},
		},
	}
	for _, test := range cases {
		t.Run(test.kind, func(t *testing.T) {
			withRemoteWindowApplication(t, func(application *app.Application, host *remoteWindowHost) {
				state := newTestState(t, testOptions(t))
				state.options.Post = func(fn func()) { application.Delivery().Post(fn) }
				client := &fakeDatabaseClient{
					kind: dbclient.Redis,
					result: dbclient.Result{
						Columns: []string{"Key", "Type", "TTL", "Value"}, Rows: [][]string{{"composite key", test.kind, "60", "preview"}},
					},
					onExec: func(string) dbclient.Result { return dbclient.Result{Affected: 1} },
					onQuery: func(statement string) dbclient.Result {
						switch {
						case strings.HasPrefix(statement, "TYPE "):
							return dbclient.Result{Columns: []string{"Value"}, Rows: [][]string{{test.kind}}}
						case strings.HasPrefix(statement, "TTL "):
							return dbclient.Result{Columns: []string{"Value"}, Rows: [][]string{{"59"}}}
						default:
							return test.loadResult
						}
					},
				}
				w := &databaseWindow{
					owner: state, profile: databaseProfile{ID: "database_native_redis_" + test.kind, Name: "Local", Kind: dbclient.Redis},
					client: client, ctx: context.Background(), cancel: func() {}, result: client.result, resultColumns: slices.Clone(client.result.Columns),
				}
				w.queryField.Bind(&w.query)
				w.rows.rows = &w.result.Rows
				w.rebuildResultColumns()
				seedRedisSelection(t, w, test.kind)
				w.table.Select(0)
				window, err := application.OpenContentWindow(w.config(), nil)
				if err != nil {
					t.Fatal(err)
				}
				w.window = window
				state.database.windows = append(state.database.windows, w)
				defer w.close()
				config := host.windows[0].config
				driver := nativeWindowDriver(t, config)
				if err := driver.Paint(); err != nil {
					t.Fatal(err)
				}
				driverClick(t, driver, hitOf(t, driver, hitDatabaseWindowEdit))
				host.until(t, func() bool { return w.redisEditor != nil && !w.running && len(w.redisEditor.rows) > 0 })
				if err := driver.Paint(); err != nil {
					t.Fatal(err)
				}
				for _, problem := range databaseLayoutProblems(driver.Snapshot()) {
					t.Errorf("Redis %s editor layout: %s %q %s at %+v", test.kind, problem.Kind, problem.Text, problem.Detail, problem.Bounds)
				}
				if test.kind == "set" {
					test.prepare(w.redisEditor)
				} else {
					w.redisEditor.table.Select(0)
					w.selectRedisEditorRow()
					test.prepare(w.redisEditor)
				}
				var bound *text.Editor
				switch test.kind {
				case "set":
					bound = &w.redisEditor.primary
				case "zset":
					bound = &w.redisEditor.score
				case "list":
					bound = &w.redisEditor.value
				}
				input := config.TextInput(app.TextInputContext{ID: hitDatabaseWindowEditFields.At(test.inputIndex)})
				if input == nil || input.Editor != bound {
					t.Fatalf("Redis %s input cannot receive text", test.kind)
				}
				if err := driver.Paint(); err != nil {
					t.Fatal(err)
				}
				driverClick(t, driver, hitOf(t, driver, hitDatabaseWindowEditSave))
				host.until(t, func() bool { return w.confirmQuery && w.pendingWrite != nil })
				if err := driver.Paint(); err != nil {
					t.Fatal(err)
				}
				driverClick(t, driver, hitOf(t, driver, hitDatabaseWindowConfirm))
				host.until(t, func() bool { return !w.running && len(client.execs) == 1 })
				want, err := databaseRedisMutationStatement(test.action, "composite key", test.args...)
				if err != nil || !reflect.DeepEqual(client.execs, []string{want}) {
					t.Fatalf("Redis %s calls = %#v, %v; want %#v", test.kind, client.execs, err, []string{want})
				}
			})
		})
	}
}

func TestDatabaseNativeWindowRedisScanPaginationAndMutationHistory(t *testing.T) {
	withRemoteWindowApplication(t, func(application *app.Application, host *remoteWindowHost) {
		state := newTestState(t, testOptions(t))
		state.options.Post = func(fn func()) { application.Delivery().Post(fn) }
		client := &fakeDatabaseClient{
			kind: dbclient.Redis,
			result: dbclient.Result{
				Columns: []string{"Key", "Type", "TTL", "Value"}, Rows: [][]string{{"hash key", "hash", "60", "preview"}},
			},
			onQuery: func(statement string) dbclient.Result {
				switch statement {
				case `HSCAN "hash key" "0" COUNT 100`:
					return dbclient.Result{Columns: []string{"Value"}, Rows: [][]string{{"1"}, {`["field","first"]`}}, NestedCells: map[[2]int]bool{{1, 0}: true}}
				case `HSCAN "hash key" "1" COUNT 100`:
					return dbclient.Result{Columns: []string{"Value"}, Rows: [][]string{{"2"}, {`["field","second"]`}}, NestedCells: map[[2]int]bool{{1, 0}: true}}
				case `TYPE "hash key"`:
					return dbclient.Result{Columns: []string{"Value"}, Rows: [][]string{{"hash"}}}
				case `TTL "hash key"`:
					return dbclient.Result{Columns: []string{"Value"}, Rows: [][]string{{"59"}}}
				default:
					return dbclient.Result{}
				}
			},
			onExec: func(string) dbclient.Result { return dbclient.Result{Affected: 1} },
		}
		w := &databaseWindow{
			owner: state, profile: databaseProfile{ID: "database_native_redis_pages", Name: "Local", Kind: dbclient.Redis},
			client: client, ctx: context.Background(), cancel: func() {}, result: client.result, resultColumns: slices.Clone(client.result.Columns),
		}
		w.queryField.Bind(&w.query)
		w.rows.rows = &w.result.Rows
		w.rebuildResultColumns()
		seedRedisSelection(t, w, "hash")
		w.table.Select(0)
		window, err := application.OpenContentWindow(w.config(), nil)
		if err != nil {
			t.Fatal(err)
		}
		w.window = window
		state.database.windows = append(state.database.windows, w)
		defer w.close()
		driver := nativeWindowDriver(t, host.windows[0].config)
		if err := driver.Paint(); err != nil {
			t.Fatal(err)
		}
		driverClick(t, driver, hitOf(t, driver, hitDatabaseWindowEdit))
		host.until(t, func() bool { return w.redisEditor != nil && !w.running && len(w.redisEditor.rows) == 1 })
		if w.redisEditor.pageCursor != "0" || w.redisEditor.rows[0][1] != "first" {
			t.Fatalf("initial Redis page = %+v", w.redisEditor)
		}
		client.err = errors.New("temporary scan failure")
		w.nextRedisEditorPage()
		host.until(t, func() bool { return !w.running && w.redisEditor.error != "" })
		client.err = nil
		if w.redisEditor.pageCursor != "0" || len(w.redisEditor.cursorStack) != 0 {
			t.Fatalf("failed next page changed cursor history: %+v", w.redisEditor)
		}
		if err := driver.Paint(); err != nil {
			t.Fatal(err)
		}
		driverClick(t, driver, hitOf(t, driver, hitDatabaseWindowNextPage))
		host.until(t, func() bool { return w.redisEditor != nil && !w.running && w.redisEditor.pageCursor == "1" })
		if w.redisEditor.rows[0][1] != "second" {
			t.Fatalf("next Redis page = %+v", w.redisEditor)
		}
		client.err = errors.New("temporary scan failure")
		w.previousRedisEditorPage()
		host.until(t, func() bool { return !w.running && w.redisEditor.error != "" })
		client.err = nil
		if w.redisEditor.pageCursor != "1" || len(w.redisEditor.cursorStack) != 1 {
			t.Fatalf("failed previous page changed cursor history: %+v", w.redisEditor)
		}
		if err := driver.Paint(); err != nil {
			t.Fatal(err)
		}
		driverClick(t, driver, hitOf(t, driver, hitDatabaseWindowRedisPrevious))
		host.until(t, func() bool { return w.redisEditor != nil && !w.running && w.redisEditor.pageCursor == "0" })
		if w.redisEditor.rows[0][1] != "first" {
			t.Fatalf("previous Redis page = %+v", w.redisEditor)
		}
		want := []string{
			`HSCAN "hash key" "0" COUNT 100`,
			`HSCAN "hash key" "1" COUNT 100`,
			`HSCAN "hash key" "1" COUNT 100`,
			`HSCAN "hash key" "0" COUNT 100`,
			`HSCAN "hash key" "0" COUNT 100`,
		}
		if !reflect.DeepEqual(client.queries, want) {
			t.Fatalf("Redis page queries = %#v; want %#v", client.queries, want)
		}
		if err := driver.Paint(); err != nil {
			t.Fatal(err)
		}
		driverClick(t, driver, hitOf(t, driver, hitDatabaseWindowNextPage))
		host.until(t, func() bool { return w.redisEditor != nil && !w.running && w.redisEditor.pageCursor == "1" })
		w.redisEditor.table.Select(0)
		w.selectRedisEditorRow()
		w.redisEditor.value.ReplaceRange(gfxTextRange(&w.redisEditor.value), "changed")
		if err := driver.Paint(); err != nil {
			t.Fatal(err)
		}
		driverClick(t, driver, hitOf(t, driver, hitDatabaseWindowEditSave))
		host.until(t, func() bool { return w.confirmQuery && w.pendingWrite != nil })
		if err := driver.Paint(); err != nil {
			t.Fatal(err)
		}
		driverClick(t, driver, hitOf(t, driver, hitDatabaseWindowConfirm))
		host.until(t, func() bool { return !w.running && len(client.execs) == 1 })
		want = append(want, `HSCAN "hash key" "1" COUNT 100`, `TYPE "hash key"`, `TTL "hash key"`, `HSCAN "hash key" 0 COUNT 100`, `HSCAN "hash key" "0" COUNT 100`)
		if !reflect.DeepEqual(client.queries, want) || w.redisEditor.pageCursor != "0" || len(w.redisEditor.cursorStack) != 0 {
			t.Fatalf("Redis refresh queries = %#v, page cursor = %q, history = %#v; want %#v on a fresh first page", client.queries, w.redisEditor.pageCursor, w.redisEditor.cursorStack, want)
		}
	})
}

func TestDatabaseNativeWindowRedisDeleteLastFieldClosesEditor(t *testing.T) {
	withRemoteWindowApplication(t, func(application *app.Application, host *remoteWindowHost) {
		state := newTestState(t, testOptions(t))
		state.options.Post = func(fn func()) { application.Delivery().Post(fn) }
		gone := false
		client := &fakeDatabaseClient{
			kind: dbclient.Redis,
			result: dbclient.Result{
				Columns: []string{"Key", "Type", "TTL", "Value"}, Rows: [][]string{{"hash key", "hash", "60", "field\nold"}},
			},
			onExec: func(string) dbclient.Result {
				gone = true
				return dbclient.Result{Affected: 1}
			},
			onQuery: func(statement string) dbclient.Result {
				switch {
				case strings.HasPrefix(statement, "TYPE "):
					if gone {
						return dbclient.Result{Columns: []string{"Value"}, Rows: [][]string{{"none"}}}
					}
					return dbclient.Result{Columns: []string{"Value"}, Rows: [][]string{{"hash"}}}
				case strings.HasPrefix(statement, "TTL "):
					if gone {
						return dbclient.Result{Columns: []string{"Value"}, Rows: [][]string{{"-2"}}}
					}
					return dbclient.Result{Columns: []string{"Value"}, Rows: [][]string{{"59"}}}
				case strings.HasPrefix(statement, "HSCAN "):
					return dbclient.Result{Columns: []string{"Value"}, Rows: [][]string{{"0"}, {`["field","old"]`}}, NestedCells: map[[2]int]bool{{1, 0}: true}}
				default:
					return dbclient.Result{}
				}
			},
		}
		w := &databaseWindow{
			owner: state, profile: databaseProfile{ID: "database_native_redis_delete", Name: "Local", Kind: dbclient.Redis},
			client: client, ctx: context.Background(), cancel: func() {}, result: client.result, resultColumns: slices.Clone(client.result.Columns),
		}
		w.queryField.Bind(&w.query)
		w.rows.rows = &w.result.Rows
		w.rebuildResultColumns()
		seedRedisSelection(t, w, "hash")
		w.table.Select(0)
		window, err := application.OpenContentWindow(w.config(), nil)
		if err != nil {
			t.Fatal(err)
		}
		w.window = window
		state.database.windows = append(state.database.windows, w)
		defer w.close()
		driver := nativeWindowDriver(t, host.windows[0].config)
		if err := driver.Paint(); err != nil {
			t.Fatal(err)
		}
		driverClick(t, driver, hitOf(t, driver, hitDatabaseWindowEdit))
		host.until(t, func() bool { return w.redisEditor != nil && !w.running && len(w.redisEditor.rows) == 1 })
		w.redisEditor.table.Select(0)
		w.selectRedisEditorRow()
		if err := driver.Paint(); err != nil {
			t.Fatal(err)
		}
		driverClick(t, driver, hitOf(t, driver, hitDatabaseWindowRedisDelete))
		host.until(t, func() bool { return w.confirmQuery && w.pendingWrite != nil })
		if err := driver.Paint(); err != nil {
			t.Fatal(err)
		}
		driverClick(t, driver, hitOf(t, driver, hitDatabaseWindowConfirm))
		host.until(t, func() bool { return !w.running && len(client.execs) == 1 && w.redisEditor == nil })
		if w.editDialog || w.result.Notice != state.messages.Database.RedisKeyGone || databaseResultCell(w.result, 0, 1) != "none" {
			t.Fatalf("deleted Redis key state: dialog=%v result=%+v", w.editDialog, w.result)
		}
	})
}

func TestDatabaseNativeWindowEditsRedisHashAndKeepsLayoutClean(t *testing.T) {
	withRemoteWindowApplication(t, func(application *app.Application, host *remoteWindowHost) {
		state := newTestState(t, testOptions(t))
		state.options.Post = func(fn func()) { application.Delivery().Post(fn) }
		value := "old"
		failRefresh := false
		client := &fakeDatabaseClient{
			kind: dbclient.Redis,
			result: dbclient.Result{
				Columns: []string{"Key", "Type", "TTL", "Value"}, Rows: [][]string{{"hash key", "hash", "60", "field\nold"}},
			},
			onExec: func(string) dbclient.Result {
				value = "new"
				return dbclient.Result{Affected: 1}
			},
			onQuery: func(statement string) dbclient.Result {
				switch {
				case strings.HasPrefix(statement, "TYPE "):
					return dbclient.Result{Columns: []string{"Value"}, Rows: [][]string{{"hash"}}}
				case strings.HasPrefix(statement, "TTL "):
					return dbclient.Result{Columns: []string{"Value"}, Rows: [][]string{{"59"}}}
				case strings.HasPrefix(statement, "HSCAN "):
					if failRefresh {
						return dbclient.Result{}
					}
					return dbclient.Result{Columns: []string{"Value"}, Rows: [][]string{{"0"}, {fmt.Sprintf(`["field",%q]`, value)}}, NestedCells: map[[2]int]bool{{1, 0}: true}}
				default:
					return dbclient.Result{}
				}
			},
		}
		w := &databaseWindow{
			owner: state, profile: databaseProfile{ID: "database_native_redis_hash", Name: "Local", Kind: dbclient.Redis},
			client: client, ctx: context.Background(), cancel: func() {}, result: client.result, resultColumns: slices.Clone(client.result.Columns),
		}
		w.queryField.Bind(&w.query)
		w.rows.rows = &w.result.Rows
		w.rebuildResultColumns()
		seedRedisSelection(t, w, "hash")
		w.table.Select(0)
		window, err := application.OpenContentWindow(w.config(), nil)
		if err != nil {
			t.Fatal(err)
		}
		w.window = window
		state.database.windows = append(state.database.windows, w)
		defer w.close()
		config := host.windows[0].config
		driver := nativeWindowDriver(t, config)
		if err := driver.Paint(); err != nil {
			t.Fatal(err)
		}
		driverClick(t, driver, hitOf(t, driver, hitDatabaseWindowEdit))
		host.until(t, func() bool { return w.redisEditor != nil && !w.running && len(w.redisEditor.rows) == 1 })
		if err := driver.Paint(); err != nil {
			t.Fatal(err)
		}
		for _, problem := range databaseLayoutProblems(driver.Snapshot()) {
			t.Errorf("Redis hash editor layout: %s %q %s at %+v", problem.Kind, problem.Text, problem.Detail, problem.Bounds)
		}
		w.redisEditor.table.Select(0)
		w.selectRedisEditorRow()
		input := config.TextInput(app.TextInputContext{ID: hitDatabaseWindowEditFields.At(1)})
		if input == nil || input.Editor != &w.redisEditor.value {
			t.Fatal("Redis hash value editor cannot receive text input")
		}
		w.redisEditor.value.ReplaceRange(gfxTextRange(&w.redisEditor.value), "new")
		if err := driver.Paint(); err != nil {
			t.Fatal(err)
		}
		driverClick(t, driver, hitOf(t, driver, hitDatabaseWindowEditSave))
		host.until(t, func() bool { return w.confirmQuery && w.pendingWrite != nil })
		if err := driver.Paint(); err != nil {
			t.Fatal(err)
		}
		driverClick(t, driver, hitOf(t, driver, hitDatabaseWindowConfirm))
		host.until(t, func() bool { return len(client.execs) == 1 })
		host.until(t, func() bool { return !w.running })
		if w.redisEditor == nil || len(w.redisEditor.rows) != 1 || w.redisEditor.rows[0][1] != "new" {
			t.Fatalf("Redis hash refresh = %+v, error = %q", w.redisEditor, w.resultError)
		}
		want := "EVAL " + quoteRedisArgument(databaseRedisHashSetScript) + ` 1 "hash key" "field" "new" "old" "true"`
		if !reflect.DeepEqual(client.execs, []string{want}) {
			t.Fatalf("Redis hash edit calls = %#v; want %#v", client.execs, []string{want})
		}
		if databaseResultCell(w.result, 0, 3) != "field\nnew" || len(state.database.history) != 0 {
			t.Fatalf("Redis hash refresh = %+v, history = %+v", w.result, state.database.history)
		}
		failRefresh = true
		w.redisEditor.table.Select(0)
		w.selectRedisEditorRow()
		w.redisEditor.value.ReplaceRange(gfxTextRange(&w.redisEditor.value), "newer")
		if err := driver.Paint(); err != nil {
			t.Fatal(err)
		}
		driverClick(t, driver, hitOf(t, driver, hitDatabaseWindowEditSave))
		host.until(t, func() bool { return w.confirmQuery && w.pendingWrite != nil })
		if err := driver.Paint(); err != nil {
			t.Fatal(err)
		}
		driverClick(t, driver, hitOf(t, driver, hitDatabaseWindowConfirm))
		host.until(t, func() bool { return !w.running && len(client.execs) == 2 && w.redisEditor.error != "" })
		if w.redisEditor.baselineValid || w.redisEditor.rows[0][1] != "new" {
			t.Fatalf("failed Redis refresh retained a usable baseline: %+v", w.redisEditor)
		}
		w.submitRedisEditor(databaseRedisHashSave)
		if w.confirmQuery || len(client.execs) != 2 {
			t.Fatal("Redis write was resubmitted after its refresh baseline failed")
		}
	})
}

// seedRedisSelection 模拟键表选中并已检查过该键，供编辑入口测试使用。
func seedRedisSelection(t *testing.T, w *databaseWindow, kind string) {
	t.Helper()
	w.resetRedisBrowser()
	if len(w.result.Rows) == 0 || len(w.result.Columns) == 0 {
		t.Fatal("Redis inspection result is empty")
	}
	key := databaseResultCell(w.result, 0, 0)
	w.redisBrowser.selected, w.redisBrowser.selectedSet = key, true
	w.redisBrowser.detailKey, w.redisBrowser.detailSet = key, true
	w.redisBrowser.detailResult = w.result
	w.redisBrowser.types[key] = kind
}
