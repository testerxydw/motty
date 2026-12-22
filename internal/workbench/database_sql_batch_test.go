package workbench

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/text"
	"motty/internal/dbclient"
)

type sqlBatchDatabaseClient struct {
	kind    dbclient.Kind
	mu      sync.Mutex
	queries []string
	execs   []string
	query   func(context.Context, string) (dbclient.Result, error)
	exec    func(context.Context, string) (dbclient.Result, error)
}

func (client *sqlBatchDatabaseClient) Query(ctx context.Context, statement string, _ int) (dbclient.Result, error) {
	client.mu.Lock()
	client.queries = append(client.queries, statement)
	client.mu.Unlock()
	return client.query(ctx, statement)
}

func (client *sqlBatchDatabaseClient) Exec(ctx context.Context, statement string) (dbclient.Result, error) {
	client.mu.Lock()
	client.execs = append(client.execs, statement)
	client.mu.Unlock()
	if client.exec != nil {
		return client.exec(ctx, statement)
	}
	return dbclient.Result{Affected: 1}, nil
}

func (client *sqlBatchDatabaseClient) ExecParams(context.Context, string, ...any) (dbclient.Result, error) {
	return dbclient.Result{}, errors.New("unexpected parameterized write")
}
func (client *sqlBatchDatabaseClient) ExecTransaction(context.Context, []dbclient.Statement, func(int, dbclient.Result) error) ([]dbclient.Result, error) {
	return nil, errors.New("unexpected transaction")
}
func (client *sqlBatchDatabaseClient) Close() error        { return nil }
func (client *sqlBatchDatabaseClient) Kind() dbclient.Kind { return client.kind }

func (client *sqlBatchDatabaseClient) queryCount() int {
	client.mu.Lock()
	defer client.mu.Unlock()
	return len(client.queries)
}

func (client *sqlBatchDatabaseClient) execCount() int {
	client.mu.Lock()
	defer client.mu.Unlock()
	return len(client.execs)
}

func sqlBatchFixture(t *testing.T, client databaseClient) (*databaseWindow, chan func()) {
	t.Helper()
	options := testOptions(t)
	posted := make(chan func(), 64)
	options.Post = func(run func()) { posted <- run }
	options.Invalidate = func() {}
	state := newTestState(t, options)
	w := databaseTabFixture(t, state, 1, "sql-batch", "")
	w.client = client
	return w, posted
}

func sqlBatchStates(batch *databaseSQLBatch) []string {
	states := make([]string, len(batch.statements))
	for index, entry := range batch.statements {
		states[index] = entry.state
	}
	return states
}

func TestDatabaseSQLBatchSelectionUsesRunesAndSplitsStatements(t *testing.T) {
	client := &sqlBatchDatabaseClient{kind: dbclient.MySQL}
	client.query = func(_ context.Context, statement string) (dbclient.Result, error) {
		return dbclient.Result{Columns: []string{"statement"}, Rows: [][]string{{statement}}}, nil
	}
	w, posted := sqlBatchFixture(t, client)
	w.setQuery("SELECT 'ignored'; SELECT '你;好', \"a;b\"; SELECT 3")
	runes := []rune(w.query.String())
	selectionStart := strings.Index(string(runes), "SELECT '你")
	selectionEnd := strings.Index(string(runes), "; SELECT 3")
	w.query.SetSelection(text.Range{Start: len([]rune(string(runes)[:selectionStart])), End: len([]rune(string(runes)[:selectionEnd]))})
	w.runEditorQuery()
	drainDatabasePosts(t, posted, func() bool { return w.sqlBatch != nil && w.sqlBatch.finished })

	want := []string{"SELECT '你;好', \"a;b\""}
	if !reflect.DeepEqual(client.queries, want) || !reflect.DeepEqual(sqlBatchStates(w.sqlBatch), []string{databaseSQLSucceeded}) {
		t.Fatalf("selection batch = %v, states=%v", client.queries, sqlBatchStates(w.sqlBatch))
	}
	if len(w.owner.database.history) != 1 || w.owner.database.history[0].Statement != want[0] {
		t.Fatalf("history = %+v", w.owner.database.history)
	}
	if w.query.String() != "SELECT 'ignored'; SELECT '你;好', \"a;b\"; SELECT 3" {
		t.Fatal("running a selection changed the editor")
	}
}

func TestDatabaseSQLBatchConfirmsEachWriteAndStopsAfterFailure(t *testing.T) {
	client := &sqlBatchDatabaseClient{kind: dbclient.MySQL}
	client.query = func(_ context.Context, statement string) (dbclient.Result, error) {
		if statement == "SELECT 3" {
			return dbclient.Result{}, errors.New("third statement failed")
		}
		return dbclient.Result{Columns: []string{"value"}, Rows: [][]string{{statement}}}, nil
	}
	w, posted := sqlBatchFixture(t, client)
	w.startSQLBatch([]string{"SELECT 1", "UPDATE t SET n=1", "SELECT 3", "DELETE FROM t", "SELECT 5"})
	drainDatabasePosts(t, posted, func() bool { return w.confirmQuery })
	if w.sqlBatch.current != 1 || w.pendingQuery != "UPDATE t SET n=1" || len(client.execs) != 0 {
		t.Fatalf("first write confirmation = index %d, pending %q, execs %v", w.sqlBatch.current, w.pendingQuery, client.execs)
	}
	w.act(hitDatabaseWindowConfirm)
	drainDatabasePosts(t, posted, func() bool { return w.sqlBatch.finished })
	wantStates := []string{databaseSQLSucceeded, databaseSQLSucceeded, databaseSQLFailed, databaseSQLSkipped, databaseSQLSkipped}
	if !reflect.DeepEqual(sqlBatchStates(w.sqlBatch), wantStates) || !reflect.DeepEqual(client.execs, []string{"UPDATE t SET n=1"}) {
		t.Fatalf("failed batch states=%v execs=%v", sqlBatchStates(w.sqlBatch), client.execs)
	}
	if len(w.owner.database.history) != 3 {
		t.Fatalf("history count = %d, want only executed statements", len(w.owner.database.history))
	}
	w.selectSQLBatchResult("0")
	if len(w.result.Rows) != 1 || w.result.Rows[0][0] != "SELECT 1" {
		t.Fatalf("completed result was not retained: %+v", w.result)
	}
	if status, ok := w.sqlBatchStatus(w.owner.messages.Database); !ok || status != w.owner.messages.Database.SQLBatchPartial {
		t.Fatalf("partial status = %q, %v", status, ok)
	}
}

func TestDatabaseSQLBatchConfirmsEveryWriteIndependently(t *testing.T) {
	client := &sqlBatchDatabaseClient{kind: dbclient.MySQL}
	client.query = func(context.Context, string) (dbclient.Result, error) {
		return dbclient.Result{Columns: []string{"value"}, Rows: [][]string{{"ok"}}}, nil
	}
	w, posted := sqlBatchFixture(t, client)
	w.startSQLBatch([]string{"UPDATE t SET n=1", "UPDATE t SET n=2"})
	drainDatabasePosts(t, posted, func() bool { return w.confirmQuery })
	if w.pendingQuery != "UPDATE t SET n=1" {
		t.Fatalf("first pending write = %q", w.pendingQuery)
	}
	w.act(hitDatabaseWindowConfirm)
	drainDatabasePosts(t, posted, func() bool { return w.confirmQuery })
	if w.pendingQuery != "UPDATE t SET n=2" || len(client.execs) != 1 {
		t.Fatalf("second confirmation = %q, execs=%v", w.pendingQuery, client.execs)
	}
	w.act(hitDatabaseWindowConfirm)
	drainDatabasePosts(t, posted, func() bool { return w.sqlBatch.finished })
	if !reflect.DeepEqual(client.execs, []string{"UPDATE t SET n=1", "UPDATE t SET n=2"}) {
		t.Fatalf("confirmed writes = %v", client.execs)
	}
}

func TestDatabaseSQLBatchReadOnlyRejectsWriteAtExecutionBoundary(t *testing.T) {
	client := &sqlBatchDatabaseClient{kind: dbclient.MySQL}
	client.query = func(context.Context, string) (dbclient.Result, error) {
		return dbclient.Result{Columns: []string{"value"}, Rows: [][]string{{"ok"}}}, nil
	}
	w, posted := sqlBatchFixture(t, client)
	w.profile.ReadOnly = true
	w.startSQLBatch([]string{"SELECT 1", "UPDATE t SET n=1", "SELECT 2"})
	drainDatabasePosts(t, posted, func() bool { return w.sqlBatch != nil && w.sqlBatch.finished })
	want := []string{databaseSQLSucceeded, databaseSQLFailed, databaseSQLSkipped}
	if !reflect.DeepEqual(sqlBatchStates(w.sqlBatch), want) || len(client.execs) != 0 || w.confirmQuery {
		t.Fatalf("read-only batch states=%v execs=%v confirm=%v", sqlBatchStates(w.sqlBatch), client.execs, w.confirmQuery)
	}
	if w.sqlBatch.statements[1].err != w.owner.messages.Database.WriteBlocked || len(w.owner.database.history) != 1 {
		t.Fatalf("read-only failure=%q history=%+v", w.sqlBatch.statements[1].err, w.owner.database.history)
	}
}

func TestDatabaseSQLBatchCancellationPreservesCompletedResults(t *testing.T) {
	started := make(chan struct{})
	client := &sqlBatchDatabaseClient{kind: dbclient.MySQL}
	client.query = func(ctx context.Context, statement string) (dbclient.Result, error) {
		if statement == "SELECT 2" {
			close(started)
			<-ctx.Done()
			return dbclient.Result{}, ctx.Err()
		}
		return dbclient.Result{Columns: []string{"value"}, Rows: [][]string{{statement}}}, nil
	}
	w, posted := sqlBatchFixture(t, client)
	w.startSQLBatch([]string{"SELECT 1", "SELECT 2", "SELECT 3"})
	deadline := time.NewTimer(3 * time.Second)
	defer deadline.Stop()
	ticker := time.NewTicker(time.Millisecond)
	defer ticker.Stop()
	secondStarted := false
	for !secondStarted && client.queryCount() < 2 {
		select {
		case run := <-posted:
			run()
		case <-started:
			secondStarted = true
		case <-ticker.C:
		case <-deadline.C:
			t.Fatal("second statement did not start")
		}
	}
	if client.queryCount() != 2 {
		t.Fatal("second statement started without being recorded")
	}
	w.cancelSQLBatch()
	drainDatabasePosts(t, posted, func() bool { return w.sqlBatch.finished })
	drainDatabasePosts(t, posted, func() bool { return w.sqlBatch.finished })
	want := []string{databaseSQLSucceeded, databaseSQLCanceled, databaseSQLSkipped}
	if !reflect.DeepEqual(sqlBatchStates(w.sqlBatch), want) || len(client.queries) != 2 || len(w.owner.database.history) != 1 {
		t.Fatalf("canceled batch states=%v queries=%v history=%+v", sqlBatchStates(w.sqlBatch), client.queries, w.owner.database.history)
	}
	w.selectSQLBatchResult("0")
	if len(w.result.Rows) != 1 || w.result.Rows[0][0] != "SELECT 1" {
		t.Fatalf("cancel discarded completed result: %+v", w.result)
	}
}

func TestDatabaseSQLBatchStaleCompletionCannotOverwriteNewBatch(t *testing.T) {
	oldStarted := make(chan struct{})
	releaseOld := make(chan struct{})
	client := &sqlBatchDatabaseClient{kind: dbclient.MySQL}
	client.query = func(_ context.Context, statement string) (dbclient.Result, error) {
		if statement == "SELECT old" {
			close(oldStarted)
			<-releaseOld
			return dbclient.Result{Columns: []string{"value"}, Rows: [][]string{{"old"}}}, nil
		}
		return dbclient.Result{Columns: []string{"value"}, Rows: [][]string{{"new"}}}, nil
	}
	w, posted := sqlBatchFixture(t, client)
	w.startSQLBatch([]string{"SELECT old"})
	select {
	case <-oldStarted:
	case <-time.After(3 * time.Second):
		t.Fatal("old statement did not start")
	}
	oldBatch := w.sqlBatch
	w.cancelCommand()
	w.startSQLBatch([]string{"SELECT new"})
	drainDatabasePosts(t, posted, func() bool { return w.sqlBatch != oldBatch && w.sqlBatch.finished })
	newBatch := w.sqlBatch
	close(releaseOld)
	select {
	case run := <-posted:
		run()
	case <-time.After(3 * time.Second):
		t.Fatal("old statement completion was not posted")
	}
	if w.sqlBatch != newBatch || w.sqlBatch.finished != true || len(w.result.Rows) != 1 || w.result.Rows[0][0] != "new" {
		t.Fatalf("old completion replaced new batch: batch=%p result=%+v", w.sqlBatch, w.result)
	}
	if len(w.owner.database.history) != 1 || w.owner.database.history[0].Statement != "SELECT new" {
		t.Fatalf("stale completion changed history: %+v", w.owner.database.history)
	}
}

func TestDatabaseSQLBatchRejectsUnterminatedSelectionWithoutExecution(t *testing.T) {
	client := &sqlBatchDatabaseClient{kind: dbclient.MySQL}
	client.query = func(context.Context, string) (dbclient.Result, error) {
		return dbclient.Result{}, errors.New("must not execute")
	}
	w, _ := sqlBatchFixture(t, client)
	w.setQuery("SELECT 1; SELECT 'unterminated")
	w.runEditorQuery()
	if w.sqlBatch != nil || w.running || len(client.queries) != 0 || w.actionError != w.owner.messages.Database.SQLSplitFailed {
		t.Fatalf("invalid SQL batch=%v running=%v queries=%v error=%q", w.sqlBatch, w.running, client.queries, w.actionError)
	}
}

func TestDatabaseSQLBatchNativeLayoutShowsProgressAndPartialFailure(t *testing.T) {
	withRemoteWindowApplication(t, func(application *app.Application, host *remoteWindowHost) {
		client := &sqlBatchDatabaseClient{kind: dbclient.MySQL}
		client.query = func(_ context.Context, statement string) (dbclient.Result, error) {
			if statement == "SELECT 2" {
				return dbclient.Result{}, errors.New("second failed")
			}
			return dbclient.Result{Columns: []string{"value"}, Rows: [][]string{{statement}}}, nil
		}
		state := newTestState(t, testOptions(t))
		state.options.Post = func(fn func()) { application.Delivery().Post(fn) }
		ctx, cancel := context.WithCancel(context.Background())
		w := &databaseWindow{owner: state, profile: databaseProfile{ID: "sql-batch-ui", Name: "Local", Kind: dbclient.MySQL}, client: client, ctx: ctx, cancel: cancel, browserTab: databaseBrowserSQL}
		w.queryField.Bind(&w.query)
		w.rows.rows = &w.displayRows
		window, err := application.OpenContentWindow(w.config(), nil)
		if err != nil {
			t.Fatal(err)
		}
		w.window = window
		w.startSQLBatch([]string{"SELECT 1", "SELECT 2", "SELECT 3"})
		host.until(t, func() bool { return w.sqlBatch != nil && w.sqlBatch.finished })
		driver := nativeWindowDriver(t, host.windows[0].config)
		if err := driver.Resize(databaseWindowMinWidth, databaseWindowMinHeight); err != nil {
			t.Fatal(err)
		}
		if err := driver.Paint(); err != nil {
			t.Fatal(err)
		}
		for _, problem := range databaseLayoutProblems(driver.Snapshot()) {
			t.Errorf("SQL batch layout: %s %q %s at %+v", problem.Kind, problem.Text, problem.Detail, problem.Bounds)
		}
		var selector gfx.Hit
		for _, hit := range driver.Snapshot().Hits {
			if hit.ID == hitDatabaseWindowSQLResults {
				selector = hit
				break
			}
		}
		if selector.ID == (gfx.ID{}) || selector.Disabled {
			t.Fatalf("SQL result selector missing or disabled: %+v; hits=%+v; texts=%+v", selector, driver.Snapshot().Hits, driver.Snapshot().Texts)
		}
		painted := make([]string, 0)
		for _, value := range driver.Snapshot().Texts {
			painted = append(painted, value.Value)
		}
		if !contains(painted, state.messages.Database.SQLBatchPartial) {
			t.Fatalf("partial failure notice not painted: %v", painted)
		}
		if w.batchSelectedStatement != "SELECT 2" {
			t.Fatalf("selected batch statement = %q", w.batchSelectedStatement)
		}
		if !contains(painted, "SELECT 2") || !contains(painted, "second failed") {
			t.Fatalf("failed statement message not painted: %v", painted)
		}
		w.close()
		cancel()
	})
}
