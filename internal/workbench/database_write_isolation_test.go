package workbench

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/vivaui/viva/gfx"
	"motty/internal/dbclient"
)

func TestDatabaseDataWriteIsolatedFromQueryPage(t *testing.T) {
	options := testOptions(t)
	posted := make(chan func(), 32)
	options.Post = func(run func()) { posted <- run }
	options.Invalidate = func() {}
	state := newTestState(t, options)
	window := databaseTabFixture(t, state, 930, "Local", "app")
	window.browserTab = databaseBrowserData
	writeStarted, releaseWrite := make(chan struct{}), make(chan struct{})
	var writeOnce sync.Once
	var written atomic.Bool
	client := &synchronizedDatabaseClient{kind: dbclient.MySQL}
	client.query = func(_ context.Context, statement string) (dbclient.Result, error) {
		switch {
		case strings.HasPrefix(statement, "SELECT COUNT(*)"):
			return dbclient.Result{Columns: []string{"count"}, Rows: [][]string{{"1"}}}, nil
		case strings.HasPrefix(statement, "SELECT * FROM `app`.`users`"):
			if written.Load() {
				return dbclient.Result{Columns: []string{"id", "name"}, Rows: [][]string{{"1", "new"}}}, nil
			}
			return dbclient.Result{Columns: []string{"id", "name"}, Rows: [][]string{{"1", "old"}}}, nil
		case strings.HasPrefix(statement, "SHOW INDEX FROM `app`.`users`"):
			return dbclient.Result{}, nil
		case statement == "SELECT 7 AS answer":
			return dbclient.Result{Columns: []string{"answer"}, Rows: [][]string{{"7"}}}, nil
		default:
			return dbclient.Result{}, fmt.Errorf("unexpected query %q", statement)
		}
	}
	client.execParams = func(context.Context, string, ...any) (dbclient.Result, error) {
		writeOnce.Do(func() { close(writeStarted) })
		<-releaseWrite
		written.Store(true)
		return dbclient.Result{Affected: 1}, nil
	}
	window.client = client
	window.selectBrowserTable("app", "users")
	drainDatabasePosts(t, posted, func() bool { return !window.running })
	if !window.executePendingWrite(databasePendingWrite{
		statement: "UPDATE `app`.`users` SET `name` = ? WHERE `id` = ?", args: []any{"new", "1"},
		parameterized: true, refresh: true, generation: window.generation, client: client,
	}) {
		t.Fatal("data write was not accepted")
	}
	select {
	case <-writeStarted:
	case <-time.After(3 * time.Second):
		t.Fatal("data write did not start")
	}

	window.setBrowserTab(databaseBrowserSQL)
	window.setQuery("SELECT 7 AS answer")
	state.activateDatabaseTab(window.id)
	var canvas gfx.Canvas
	state.Paint(&canvas, gfx.Size{Width: 1400, Height: 900})
	m := window.owner.messages.Database
	if slices.ContainsFunc(canvas.Texts(), func(item gfx.Text) bool {
		return item.Value == m.Running || item.Value == m.CancelRun
	}) {
		t.Fatal("query page showed the hidden data write as running")
	}
	if hit, ok := hitByID(&canvas, hitDatabaseWindowRun); !ok || hit.Disabled {
		t.Fatalf("query run button ok=%v disabled=%v while data write runs", ok, hit.Disabled)
	}
	if hit, ok := hitByID(&canvas, hitDatabaseWindowQueryClear); !ok || hit.Disabled {
		t.Fatalf("query clear button ok=%v disabled=%v while data write runs", ok, hit.Disabled)
	}

	window.runEditorQuery()
	drainDatabasePosts(t, posted, func() bool { return window.sqlBatch != nil && window.sqlBatch.finished })
	if window.queryPageRunning() {
		t.Fatal("query page stayed busy after its own query finished")
	}
	if !window.dataRunning || !window.writeRunning {
		t.Fatalf("data write state changed: dataRunning=%t writeRunning=%t", window.dataRunning, window.writeRunning)
	}
	if !reflect.DeepEqual(window.resultColumns, []string{"answer"}) || !reflect.DeepEqual(window.result.Rows, [][]string{{"7"}}) {
		t.Fatalf("query result = columns %v rows %v", window.resultColumns, window.result.Rows)
	}
	if window.resultError != "" || window.actionError != "" {
		t.Fatalf("query page errors: result=%q action=%q", window.resultError, window.actionError)
	}

	close(releaseWrite)
	drainDatabasePosts(t, posted, func() bool { return !window.running })
	if window.browserTab != databaseBrowserSQL {
		t.Fatalf("write completion switched tab to %v", window.browserTab)
	}
	if !reflect.DeepEqual(window.resultColumns, []string{"answer"}) || !reflect.DeepEqual(window.result.Rows, [][]string{{"7"}}) {
		t.Fatalf("hidden data refresh changed query result: columns %v rows %v", window.resultColumns, window.result.Rows)
	}
	if window.resultError != "" || window.actionError != "" {
		t.Fatalf("hidden data refresh changed query errors: result=%q action=%q", window.resultError, window.actionError)
	}
	writes := client.written()
	if len(writes) != 1 || writes[0].statement != "UPDATE `app`.`users` SET `name` = ? WHERE `id` = ?" || !reflect.DeepEqual(writes[0].args, []any{"new", "1"}) {
		t.Fatalf("writes = %#v", writes)
	}

	window.setBrowserTab(databaseBrowserData)
	if !reflect.DeepEqual(window.resultColumns, []string{"id", "name"}) || !reflect.DeepEqual(window.result.Rows, [][]string{{"1", "new"}}) {
		t.Fatalf("data page after write = columns %v rows %v", window.resultColumns, window.result.Rows)
	}
	window.setBrowserTab(databaseBrowserSQL)
	if !reflect.DeepEqual(window.result.Rows, [][]string{{"7"}}) {
		t.Fatalf("query page result after round trip = %v", window.result.Rows)
	}
}

func TestDatabaseImportTargetsDataPageWhileQueryPageActive(t *testing.T) {
	options := testOptions(t)
	posted := make(chan func(), 32)
	options.Post = func(run func()) { posted <- run }
	options.Invalidate = func() {}
	state := newTestState(t, options)
	window := databaseTabFixture(t, state, 931, "Local", "app")
	window.browserTab = databaseBrowserData
	var written atomic.Bool
	client := &synchronizedDatabaseClient{kind: dbclient.MySQL}
	client.query = func(_ context.Context, statement string) (dbclient.Result, error) {
		switch {
		case strings.HasPrefix(statement, "SELECT COUNT(*)"):
			return dbclient.Result{Columns: []string{"count"}, Rows: [][]string{{"1"}}}, nil
		case strings.HasPrefix(statement, "SELECT * FROM `app`.`users`"):
			if written.Load() {
				return dbclient.Result{Columns: []string{"id", "name"}, Rows: [][]string{{"2", "Grace"}}}, nil
			}
			return dbclient.Result{Columns: []string{"id", "name"}, Rows: [][]string{{"1", "Ada"}}}, nil
		case strings.HasPrefix(statement, "SHOW INDEX FROM `app`.`users`"):
			return dbclient.Result{}, nil
		case statement == "SELECT 5 AS query_value":
			return dbclient.Result{Columns: []string{"query_value"}, Rows: [][]string{{"5"}}}, nil
		default:
			return dbclient.Result{}, fmt.Errorf("unexpected query %q", statement)
		}
	}
	client.execParams = func(context.Context, string, ...any) (dbclient.Result, error) {
		written.Store(true)
		return dbclient.Result{Affected: 1}, nil
	}
	window.client = client
	window.selectBrowserTable("app", "users")
	drainDatabasePosts(t, posted, func() bool { return !window.running })

	window.openDatabaseImport("rows.csv", databaseImportData{columns: []string{"id"}, rows: [][]any{{"2"}}})
	window.advanceDatabaseImport()
	if window.importDialog == nil {
		t.Fatal("import dialog did not open")
	}
	contextSnapshot := window.importDialog.context
	window.setBrowserTab(databaseBrowserSQL)
	window.setQuery("SELECT 5 AS query_value")
	window.runEditorQuery()
	drainDatabasePosts(t, posted, func() bool { return window.sqlBatch != nil && window.sqlBatch.finished })
	if !reflect.DeepEqual(window.resultColumns, []string{"query_value"}) || !reflect.DeepEqual(window.result.Rows, [][]string{{"5"}}) {
		t.Fatalf("query result = columns %v rows %v", window.resultColumns, window.result.Rows)
	}
	if !window.databaseImportContextCurrent(contextSnapshot) {
		t.Fatal("query page state invalidated the import context")
	}
	window.setBrowserTab(databaseBrowserData)
	if window.importDialog == nil || !window.databaseImportContextCurrent(window.importDialog.context) {
		t.Fatal("import dialog context did not survive switching back to the data page")
	}
	window.setBrowserTab(databaseBrowserSQL)
	window.submitDatabaseImport()
	if window.importDialog != nil || !window.confirmQuery || window.pendingWrite == nil {
		t.Fatalf("import submit state: dialog=%v confirm=%v pending=%v", window.importDialog, window.confirmQuery, window.pendingWrite)
	}
	pending := *window.pendingWrite
	if pending.tab != databaseBrowserData || pending.database != "app" || pending.table != "users" ||
		!reflect.DeepEqual(pending.columns, []string{"id", "name"}) {
		t.Fatalf("pending import target = %#v", pending)
	}
	if !window.executePendingWrite(pending) {
		t.Fatal("import write was not accepted")
	}
	window.clearPendingConfirmation()
	drainDatabasePosts(t, posted, func() bool { return !window.running })
	writes := client.written()
	wantStatement := "INSERT INTO `app`.`users` (`id`) VALUES (?)"
	if len(writes) != 1 || writes[0].statement != wantStatement || !reflect.DeepEqual(writes[0].args, []any{"2"}) {
		t.Fatalf("writes = %#v", writes)
	}
	if window.browserTab != databaseBrowserSQL {
		t.Fatalf("import completion switched tab to %v", window.browserTab)
	}
	if !reflect.DeepEqual(window.resultColumns, []string{"query_value"}) || !reflect.DeepEqual(window.result.Rows, [][]string{{"5"}}) {
		t.Fatalf("hidden import changed query result: columns %v rows %v", window.resultColumns, window.result.Rows)
	}
	if window.resultError != "" || window.actionError != "" {
		t.Fatalf("hidden import changed query errors: result=%q action=%q", window.resultError, window.actionError)
	}
	if window.dataPage.browseDatabase != "app" || window.dataPage.browseTable != "users" || window.dataPage.error != "" ||
		!reflect.DeepEqual(window.dataPage.result.Rows, [][]string{{"2", "Grace"}}) {
		t.Fatalf("data slot after import: target=%s.%s rows=%v error=%q", window.dataPage.browseDatabase, window.dataPage.browseTable, window.dataPage.result.Rows, window.dataPage.error)
	}
	window.setBrowserTab(databaseBrowserData)
	if !reflect.DeepEqual(window.resultColumns, []string{"id", "name"}) || !reflect.DeepEqual(window.result.Rows, [][]string{{"2", "Grace"}}) {
		t.Fatalf("data page after import = columns %v rows %v", window.resultColumns, window.result.Rows)
	}
}

func TestDatabaseHiddenDataWriteAndQueueErrorsStayOnDataPage(t *testing.T) {
	options := testOptions(t)
	posted := make(chan func(), 16)
	options.Post = func(run func()) { posted <- run }
	options.Invalidate = func() {}
	state := newTestState(t, options)
	window := databaseTabFixture(t, state, 932, "Local", "app")
	window.browserTab = databaseBrowserSQL
	window.result = dbclient.Result{Columns: []string{"answer"}, Rows: [][]string{{"5"}}}
	window.resultColumns = []string{"answer"}
	window.rebuildResultColumns()
	window.dataPage.browseDatabase, window.dataPage.browseTable = "app", "users"
	window.dataPage.resultColumns = []string{"id", "name"}
	window.dataPage.result = dbclient.Result{Columns: []string{"id", "name"}, Rows: [][]string{{"1", "Ada"}}}
	window.dataPage.fromBrowser = true
	client := &synchronizedDatabaseClient{kind: dbclient.MySQL}
	client.execParams = func(context.Context, string, ...any) (dbclient.Result, error) {
		return dbclient.Result{}, errors.New("write denied")
	}
	window.client = client
	pending := databasePendingWrite{
		statement: "UPDATE `app`.`users` SET `name` = ? WHERE `id` = ?", args: []any{"new", "1"},
		parameterized: true, refresh: true, tab: databaseBrowserData,
		database: "app", table: "users", columns: []string{"id", "name"},
		generation: window.generation, client: client,
	}
	if !window.executePendingWrite(pending) {
		t.Fatal("data write was not accepted")
	}
	drainDatabasePosts(t, posted, func() bool { return !window.running })
	if window.browserTab != databaseBrowserSQL {
		t.Fatalf("failed hidden write switched tab to %v", window.browserTab)
	}
	if !reflect.DeepEqual(window.resultColumns, []string{"answer"}) || !reflect.DeepEqual(window.result.Rows, [][]string{{"5"}}) {
		t.Fatalf("failed hidden write changed query result: columns %v rows %v", window.resultColumns, window.result.Rows)
	}
	if window.resultError != "" || window.actionError != "" {
		t.Fatalf("failed hidden write changed query errors: result=%q action=%q", window.resultError, window.actionError)
	}
	if !strings.Contains(window.dataPage.error, "write denied") {
		t.Fatalf("data slot error = %q", window.dataPage.error)
	}

	window.writeQueue = []queuedWrite{{statement: "UPDATE `app`.`users` SET `name` = ?", generation: window.generation, tab: databaseBrowserData}}
	window.clearWriteQueue()
	m := window.owner.messages.Database
	if window.resultError != "" || window.actionError != "" {
		t.Fatalf("queue clear changed query errors: result=%q action=%q", window.resultError, window.actionError)
	}
	if window.dataPage.actionError != m.WriteBusyRetry {
		t.Fatalf("data slot action error = %q, want %q", window.dataPage.actionError, m.WriteBusyRetry)
	}
	window.setBrowserTab(databaseBrowserData)
	if window.actionError != m.WriteBusyRetry {
		t.Fatalf("data page action error after switch = %q, want %q", window.actionError, m.WriteBusyRetry)
	}
}

func TestDatabaseBatchWriteRefreshesHiddenDataPageOnly(t *testing.T) {
	options := testOptions(t)
	posted := make(chan func(), 32)
	options.Post = func(run func()) { posted <- run }
	options.Invalidate = func() {}
	state := newTestState(t, options)
	window := databaseTabFixture(t, state, 933, "Local", "app")
	window.browserTab = databaseBrowserData
	var written atomic.Bool
	client := &synchronizedDatabaseClient{kind: dbclient.MySQL}
	client.query = func(_ context.Context, statement string) (dbclient.Result, error) {
		switch {
		case strings.HasPrefix(statement, "SELECT COUNT(*)"):
			return dbclient.Result{Columns: []string{"count"}, Rows: [][]string{{"1"}}}, nil
		case strings.HasPrefix(statement, "SELECT * FROM `app`.`users`"):
			if written.Load() {
				return dbclient.Result{Columns: []string{"id", "name"}, Rows: [][]string{{"1", "updated"}}}, nil
			}
			return dbclient.Result{Columns: []string{"id", "name"}, Rows: [][]string{{"1", "Ada"}}}, nil
		case strings.HasPrefix(statement, "SHOW INDEX FROM `app`.`users`"):
			return dbclient.Result{}, nil
		case statement == "SELECT 5 AS query_value":
			return dbclient.Result{Columns: []string{"query_value"}, Rows: [][]string{{"5"}}}, nil
		default:
			return dbclient.Result{}, fmt.Errorf("unexpected query %q", statement)
		}
	}
	client.execParams = func(context.Context, string, ...any) (dbclient.Result, error) {
		written.Store(true)
		return dbclient.Result{Affected: 1}, nil
	}
	window.client = client
	window.selectBrowserTable("app", "users")
	drainDatabasePosts(t, posted, func() bool { return !window.running })
	plan, err := databaseBuildBatchPlan("`app`.`users`", window.result, []int{0}, databaseBatchModeSet, "name", "updated", "", "", false, false)
	if err != nil {
		t.Fatal(err)
	}
	window.setBrowserTab(databaseBrowserSQL)
	window.setQuery("SELECT 5 AS query_value")
	window.runEditorQuery()
	drainDatabasePosts(t, posted, func() bool { return window.sqlBatch != nil && window.sqlBatch.finished })
	if !window.executePendingWrite(databasePendingWrite{
		statement: plan.summary, parameterized: true, refresh: true, batch: &plan,
		tab: databaseBrowserData, database: "app", table: "users", columns: []string{"id", "name"},
		generation: window.generation, client: client,
	}) {
		t.Fatal("batch write was not accepted")
	}
	drainDatabasePosts(t, posted, func() bool { return !window.running })
	if len(client.written()) != 1 || !reflect.DeepEqual(client.written()[0].args, []any{"updated", "1", "Ada"}) {
		t.Fatalf("batch writes = %#v", client.written())
	}
	if window.browserTab != databaseBrowserSQL {
		t.Fatalf("batch completion switched tab to %v", window.browserTab)
	}
	if !reflect.DeepEqual(window.resultColumns, []string{"query_value"}) || !reflect.DeepEqual(window.result.Rows, [][]string{{"5"}}) {
		t.Fatalf("hidden batch refresh changed query result: columns %v rows %v", window.resultColumns, window.result.Rows)
	}
	if window.resultError != "" || window.actionError != "" {
		t.Fatalf("hidden batch refresh changed query errors: result=%q action=%q", window.resultError, window.actionError)
	}
	if !reflect.DeepEqual(window.dataPage.result.Rows, [][]string{{"1", "updated"}}) {
		t.Fatalf("data slot after batch = %v", window.dataPage.result.Rows)
	}
	window.setBrowserTab(databaseBrowserData)
	if !reflect.DeepEqual(window.result.Rows, [][]string{{"1", "updated"}}) {
		t.Fatalf("data page after batch = %v", window.result.Rows)
	}
}
