package workbench

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	mysqldriver "github.com/go-sql-driver/mysql"
	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/text"
	"github.com/vivaui/viva/ui"
	"github.com/vivaui/viva/ui/pagination"
	"motty/internal/dbclient"
)

type sessionDatabaseClient struct {
	kind  dbclient.Kind
	query func(context.Context, string, int) (dbclient.Result, error)
	exec  func(context.Context, string) (dbclient.Result, error)
	count atomic.Int32
}

func (client *sessionDatabaseClient) Query(ctx context.Context, statement string, limit int) (dbclient.Result, error) {
	client.count.Add(1)
	return client.query(ctx, statement, limit)
}
func (client *sessionDatabaseClient) Exec(ctx context.Context, statement string) (dbclient.Result, error) {
	if client.exec != nil {
		return client.exec(ctx, statement)
	}
	return dbclient.Result{}, errors.New("unexpected write")
}
func (client *sessionDatabaseClient) ExecParams(context.Context, string, ...any) (dbclient.Result, error) {
	return dbclient.Result{}, errors.New("unexpected parameterized write")
}
func (client *sessionDatabaseClient) ExecTransaction(context.Context, []dbclient.Statement, func(int, dbclient.Result) error) ([]dbclient.Result, error) {
	return nil, errors.New("unexpected transaction")
}
func (client *sessionDatabaseClient) Close() error        { return nil }
func (client *sessionDatabaseClient) Kind() dbclient.Kind { return client.kind }

func sessionFixture(t *testing.T, kind dbclient.Kind, client databaseClient) (*databaseWindow, chan func()) {
	t.Helper()
	state := newTestState(t, testOptions(t))
	posted := make(chan func(), 64)
	state.options.Post = func(run func()) { posted <- run }
	state.options.Invalidate = func() {}
	w := databaseTabFixture(t, state, 1, "sessions", "")
	w.profile.Kind = kind
	w.client = client
	w.bindSessionSources()
	return w, posted
}

func TestDatabaseSessionsMySQLRefreshIsReadOnlyAndIsolated(t *testing.T) {
	var queries []string
	client := &sessionDatabaseClient{kind: dbclient.MySQL}
	client.query = func(_ context.Context, statement string, limit int) (dbclient.Result, error) {
		if limit != databaseSessionRowLimit {
			t.Fatalf("limit = %d", limit)
		}
		queries = append(queries, statement)
		if statement == "SHOW FULL PROCESSLIST" {
			return dbclient.Result{Columns: []string{"Id", "User"}, Rows: [][]string{{"1", "app"}}}, nil
		}
		return dbclient.Result{Columns: []string{"Variable_name", "Value"}, Rows: [][]string{{"Uptime", "42"}}, Truncated: true}, nil
	}
	w, posted := sessionFixture(t, dbclient.MySQL, client)
	w.browseDatabase, w.browseTable = "app", "users"
	w.result = dbclient.Result{Columns: []string{"id"}, Rows: [][]string{{"7"}}}
	w.resultColumns = []string{"id"}
	w.query.ReplaceRange(text.Range{Start: 0, End: w.query.RuneCount()}, "SELECT 7")
	history := len(w.owner.database.history)

	w.refreshSessions()
	drainDatabasePosts(t, posted, func() bool { return !w.sessionRefreshRunning })
	if strings.Join(queries, "|") != "SHOW FULL PROCESSLIST|SHOW GLOBAL STATUS" {
		t.Fatalf("queries = %v", queries)
	}
	if len(w.sessionProcessRows) != 1 || len(w.sessionStatusRows) != 1 || w.sessionLastRefresh.IsZero() || !w.sessionTruncated() {
		t.Fatalf("session snapshot = %+v / %+v", w.sessionProcessResult, w.sessionStatusResult)
	}
	if w.browseDatabase != "app" || w.browseTable != "users" || len(w.result.Rows) != 1 || w.query.String() != "SELECT 7" || len(w.owner.database.history) != history {
		t.Fatal("session refresh changed data-page state or SQL history")
	}
	for _, statement := range queries {
		if dbclient.StatementMayWrite(dbclient.MySQL, statement) {
			t.Fatalf("session refresh issued a writing statement %q", statement)
		}
	}
}

func TestDatabaseSessionsRedisRefreshParsesClients(t *testing.T) {
	client := &sessionDatabaseClient{kind: dbclient.Redis}
	client.query = func(_ context.Context, statement string, _ int) (dbclient.Result, error) {
		if statement != "CLIENT LIST" {
			t.Fatalf("statement = %q", statement)
		}
		return dbclient.Result{Rows: [][]string{{"id=4 addr=127.0.0.1:1234 cmd=get\nid=5 addr=127.0.0.1:1235 cmd=set"}}}, nil
	}
	w, posted := sessionFixture(t, dbclient.Redis, client)
	w.refreshSessions()
	drainDatabasePosts(t, posted, func() bool { return !w.sessionRefreshRunning })
	if client.count.Load() != 1 || len(w.sessionProcessRows) != 2 || w.sessionProcessRows[0][0] != "4" {
		t.Fatalf("Redis clients = %+v", w.sessionProcessRows)
	}
	if len(w.sessionStatusRows) != 0 {
		t.Fatal("Redis refresh produced MySQL server status")
	}
}

func TestDatabaseSessionsFailurePreservesLastSnapshotAndDistinguishesPermission(t *testing.T) {
	var fail atomic.Bool
	client := &sessionDatabaseClient{kind: dbclient.MySQL}
	client.query = func(_ context.Context, statement string, _ int) (dbclient.Result, error) {
		if fail.Load() {
			return dbclient.Result{}, &mysqldriver.MySQLError{Number: 1142, Message: "SELECT denied"}
		}
		return dbclient.Result{Columns: []string{"Value"}, Rows: [][]string{{"old"}}}, nil
	}
	w, posted := sessionFixture(t, dbclient.MySQL, client)
	w.refreshSessions()
	drainDatabasePosts(t, posted, func() bool { return !w.sessionRefreshRunning })
	last := w.sessionLastRefresh
	fail.Store(true)
	w.refreshSessions()
	drainDatabasePosts(t, posted, func() bool { return !w.sessionRefreshRunning })
	if len(w.sessionProcessRows) != 1 || w.sessionProcessRows[0][0] != "old" || !w.sessionLastRefresh.Equal(last) {
		t.Fatal("failed refresh replaced the last successful snapshot")
	}
	if !strings.Contains(w.sessionRefreshError, w.owner.messages.Database.ErrorPermissionFmt[:strings.Index(w.owner.messages.Database.ErrorPermissionFmt, "%")]) {
		t.Fatalf("permission error = %q", w.sessionRefreshError)
	}
}

func TestDatabaseSessionsSingleFlightAndStaleResponse(t *testing.T) {
	started, release := make(chan struct{}), make(chan struct{})
	var calls atomic.Int32
	client := &sessionDatabaseClient{kind: dbclient.Redis}
	client.query = func(ctx context.Context, _ string, _ int) (dbclient.Result, error) {
		if calls.Add(1) == 1 {
			close(started)
			select {
			case <-release:
				return dbclient.Result{Rows: [][]string{{"id=1 cmd=get"}}}, nil
			case <-ctx.Done():
				return dbclient.Result{}, ctx.Err()
			}
		}
		return dbclient.Result{Rows: [][]string{{"id=2 cmd=get"}}}, nil
	}
	w, posted := sessionFixture(t, dbclient.Redis, client)
	w.refreshSessions()
	select {
	case <-started:
	case <-time.After(time.Second):
		t.Fatal("refresh did not start")
	}
	w.refreshSessions()
	if calls.Load() != 1 {
		t.Fatal("single-flight allowed a second refresh")
	}
	w.stopSessionRefresh()
	w.refreshSessions()
	drainDatabasePosts(t, posted, func() bool { return !w.sessionRefreshRunning })
	if calls.Load() != 2 || len(w.sessionProcessRows) != 1 || w.sessionProcessRows[0][0] != "2" || w.sessionRefreshError != "" {
		t.Fatalf("stale response won: calls=%d rows=%+v error=%q", calls.Load(), w.sessionProcessRows, w.sessionRefreshError)
	}
	close(release)
}

func TestDatabaseSessionsAutoRefreshAndPageLeave(t *testing.T) {
	oldInterval := databaseSessionRefreshInterval
	databaseSessionRefreshInterval = 15 * time.Millisecond
	t.Cleanup(func() { databaseSessionRefreshInterval = oldInterval })
	client := &sessionDatabaseClient{kind: dbclient.Redis}
	client.query = func(_ context.Context, _ string, _ int) (dbclient.Result, error) {
		return dbclient.Result{Rows: [][]string{{"id=1 cmd=get"}}}, nil
	}
	w, posted := sessionFixture(t, dbclient.Redis, client)
	w.browserTab = databaseBrowserSessions
	w.toggleSessionAutoRefresh()
	if !w.sessionAutoRefresh || w.sessionRefreshTimer == nil {
		t.Fatal("auto refresh did not start")
	}
	deadline := time.NewTimer(2 * time.Second)
	defer deadline.Stop()
	for client.count.Load() < 2 {
		select {
		case run := <-posted:
			run()
		case <-deadline.C:
			t.Fatal("auto refresh did not poll")
		}
	}
	w.syncBrowserTab(databaseBrowserSessions, databaseBrowserData)
	if w.sessionAutoRefresh || w.sessionRefreshTimer != nil || w.sessionRefreshRunning {
		t.Fatal("leaving sessions did not stop auto refresh")
	}
	count := client.count.Load()
	time.Sleep(40 * time.Millisecond)
	if client.count.Load() != count {
		t.Fatal("auto refresh continued after leaving the page")
	}
}

func TestDatabaseSessionsMySQLStatusFailureDoesNotCommitPartialSnapshot(t *testing.T) {
	var fail atomic.Bool
	client := &sessionDatabaseClient{kind: dbclient.MySQL}
	client.query = func(_ context.Context, statement string, _ int) (dbclient.Result, error) {
		if fail.Load() && statement == "SHOW GLOBAL STATUS" {
			return dbclient.Result{}, errors.New("status denied")
		}
		return dbclient.Result{Columns: []string{"Value"}, Rows: [][]string{{statement}}}, nil
	}
	w, posted := sessionFixture(t, dbclient.MySQL, client)
	w.refreshSessions()
	drainDatabasePosts(t, posted, func() bool { return !w.sessionRefreshRunning })
	process, status, last := w.sessionProcessRows, w.sessionStatusRows, w.sessionLastRefresh
	fail.Store(true)
	w.refreshSessions()
	drainDatabasePosts(t, posted, func() bool { return !w.sessionRefreshRunning })
	if fmt.Sprint(w.sessionProcessRows) != fmt.Sprint(process) || fmt.Sprint(w.sessionStatusRows) != fmt.Sprint(status) || !w.sessionLastRefresh.Equal(last) {
		t.Fatal("second-query failure committed a partial process/status snapshot")
	}
	if w.sessionRefreshError == "" {
		t.Fatal("second-query failure was not displayed")
	}
}

func TestDatabaseSessionsRedisEmptyAndMalformed(t *testing.T) {
	for _, test := range []struct {
		name string
		rows [][]string
		want string
	}{
		{"empty", nil, ""},
		{"blank", [][]string{{"\n\r\n"}}, ""},
		{"malformed", [][]string{{"broken record"}}, "invalid Redis CLIENT LIST"},
	} {
		t.Run(test.name, func(t *testing.T) {
			client := &sessionDatabaseClient{kind: dbclient.Redis}
			client.query = func(context.Context, string, int) (dbclient.Result, error) {
				return dbclient.Result{Rows: test.rows}, nil
			}
			w, posted := sessionFixture(t, dbclient.Redis, client)
			w.refreshSessions()
			drainDatabasePosts(t, posted, func() bool { return !w.sessionRefreshRunning })
			if test.want == "" {
				if w.sessionRefreshError != "" || len(w.sessionProcessRows) != 0 || w.sessionLastRefresh.IsZero() {
					t.Fatalf("empty clients = %+v, error=%q", w.sessionProcessRows, w.sessionRefreshError)
				}
			} else if !strings.Contains(w.sessionRefreshError, test.want) || !w.sessionLastRefresh.IsZero() {
				t.Fatalf("malformed clients error=%q", w.sessionRefreshError)
			}
		})
	}
}

func TestDatabaseSessionsStaleTimerCannotClearReplacement(t *testing.T) {
	oldInterval := databaseSessionRefreshInterval
	databaseSessionRefreshInterval = 100 * time.Millisecond
	t.Cleanup(func() { databaseSessionRefreshInterval = oldInterval })
	client := &sessionDatabaseClient{kind: dbclient.Redis}
	client.query = func(context.Context, string, int) (dbclient.Result, error) { return dbclient.Result{}, nil }
	w, posted := sessionFixture(t, dbclient.Redis, client)
	w.browserTab = databaseBrowserSessions
	w.sessionAutoRefresh = true
	w.scheduleSessionRefresh()
	var stale func()
	select {
	case stale = <-posted:
	case <-time.After(time.Second):
		t.Fatal("old timer did not post")
	}
	w.stopSessionRefresh()
	w.sessionAutoRefresh = true
	w.scheduleSessionRefresh()
	serial, timer := w.sessionTimerSerial, w.sessionRefreshTimer
	stale()
	if w.sessionTimerSerial != serial || w.sessionRefreshTimer != timer {
		t.Fatal("stale timer callback cleared or replaced the new timer")
	}
	w.stopSessionRefresh()
}

func TestDatabaseSessionsCloseClearsSnapshot(t *testing.T) {
	client := &sessionDatabaseClient{kind: dbclient.Redis}
	client.query = func(context.Context, string, int) (dbclient.Result, error) {
		return dbclient.Result{Rows: [][]string{{"id=1 cmd=get"}}}, nil
	}
	w, posted := sessionFixture(t, dbclient.Redis, client)
	w.refreshSessions()
	drainDatabasePosts(t, posted, func() bool { return !w.sessionRefreshRunning })
	w.sessionAutoRefresh = true
	w.close()
	if !w.closed || len(w.sessionProcessRows) != 0 || w.sessionAutoRefresh || w.sessionRefreshTimer != nil || w.sessionRefreshRunning {
		t.Fatal("closed window retained session state")
	}
}

func TestDatabaseSessionsNativeMinimumWindow(t *testing.T) {
	withRemoteWindowApplication(t, func(application *app.Application, host *remoteWindowHost) {
		state := newTestState(t, testOptions(t))
		state.options.Post = func(fn func()) { application.Delivery().Post(fn) }
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		client := &sessionDatabaseClient{kind: dbclient.Redis}
		client.query = func(context.Context, string, int) (dbclient.Result, error) {
			return dbclient.Result{Rows: [][]string{{fmt.Sprintf("id=%d addr=127.0.0.1 cmd=get", client.count.Load())}}}, nil
		}
		w := &databaseWindow{
			owner: state, ctx: ctx, cancel: cancel, embedded: true,
			profile: databaseProfile{ID: "sessions", Name: "Sessions", Kind: dbclient.Redis, Address: "127.0.0.1:6379"},
			client:  client, browserTab: databaseBrowserSessions,
			browserSidebar: ui.SplitterState{Pos: 224},
			pagination:     pagination.State{Page: 1, PageSize: 50}, previewRow: -1,
		}
		w.initBrowserSchemaTree()
		w.schemaSearchField.Bind(&w.schemaSearch)
		w.pagination.Jumper().Bind(&w.pageJump)
		w.rows.rows = &w.displayRows
		w.bindSessionSources()
		state.database.windows = append(state.database.windows, w)
		window, err := application.OpenContentWindow(w.config(), nil)
		if err != nil {
			t.Fatal(err)
		}
		w.window = window
		defer w.close()
		driver := nativeWindowDriver(t, host.windows[0].config)
		if err := driver.Resize(databaseWindowMinWidth, databaseWindowMinHeight); err != nil {
			t.Fatal(err)
		}
		if err := driver.Paint(); err != nil {
			t.Fatal(err)
		}
		for _, problem := range databaseLayoutProblems(driver.Snapshot()) {
			t.Errorf("sessions layout: %s %q %s at %+v", problem.Kind, problem.Text, problem.Detail, problem.Bounds)
		}
		driverClick(t, driver, driverHit(t, driver, state.messages.Database.AutoRefresh, gfx.RoleSwitch))
		host.until(t, func() bool { return w.sessionAutoRefresh })
		host.until(t, func() bool { return client.count.Load() == 1 && !w.sessionRefreshRunning })
		if len(w.sessionProcessRows) != 1 {
			t.Fatalf("session rows = %+v, error = %q", w.sessionProcessRows, w.sessionRefreshError)
		}
		driverClick(t, driver, driverHit(t, driver, state.messages.Database.AutoRefresh, gfx.RoleSwitch))
		host.until(t, func() bool { return !w.sessionAutoRefresh })
	})
}

func TestDatabaseSessionKillTargetsRowsAndProtectsCurrentConnection(t *testing.T) {
	state := &State{}
	state.messages.Database.WriteBlocked = "writes are blocked"
	window := &databaseWindow{
		owner:   state,
		profile: databaseProfile{Kind: dbclient.MySQL, ID: "profile"},
		client:  &fakeDatabaseClient{kind: dbclient.MySQL},
		sessionProcessResult: dbclient.Result{
			Columns: []string{"Id", "User", "Host", "db", "Command"},
			Rows:    [][]string{{"7", "app", "10.0.0.1:5", "shop", "Sleep"}},
		},
		sessionProcessRows: [][]string{{"7", "app", "10.0.0.1:5", "shop", "Sleep"}},
	}
	window.sessionProcessTable.Select(0)
	if !window.canKillSession() {
		t.Fatal("selected session is not killable")
	}
	if statement := window.sessionKillStatement("7"); statement != "KILL 7" {
		t.Fatalf("MySQL kill statement = %q", statement)
	}
	window.openKillSession()
	if !window.sessionKill.open || window.sessionKill.id != "7" || window.sessionKill.user != "app" ||
		window.sessionKill.host != "10.0.0.1:5" || window.sessionKill.database != "shop" || window.sessionKill.command != "Sleep" {
		t.Fatalf("kill dialog = %+v", window.sessionKill)
	}
	window.closeSessionKill()
	window.profile.Kind = dbclient.Redis
	if statement := window.sessionKillStatement("7"); statement != "CLIENT KILL ID 7" {
		t.Fatalf("Redis kill statement = %q", statement)
	}
	window.profile.Kind = dbclient.MySQL
	window.sessionConnectionID = "7"
	if window.canKillSession() {
		t.Fatal("current connection is killable")
	}
	window.sessionConnectionID = "9"
	window.profile.ReadOnly = true
	window.openKillSession()
	if window.sessionKill.open || window.sessionKillError == "" || window.actionError != "" {
		t.Fatalf("read-only kill dialog opened: %+v sessionError=%q actionError=%q", window.sessionKill, window.sessionKillError, window.actionError)
	}
}

func TestDatabaseSessionKillConfirmationBindsConnectionAndTarget(t *testing.T) {
	state := newTestState(t, testOptions(t))
	client := &fakeDatabaseClient{kind: dbclient.MySQL, onQuery: func(statement string) dbclient.Result {
		if statement == "SHOW FULL PROCESSLIST" {
			return dbclient.Result{
				Columns: []string{"Id", "User", "Host", "db", "Command"},
				Rows:    [][]string{{"7", "app", "10.0.0.1:5", "shop", "Sleep"}},
			}
		}
		return dbclient.Result{Columns: []string{"Variable_name", "Value"}, Rows: [][]string{{"Uptime", "10"}}}
	}}
	posted := make(chan func(), 16)
	state.options.Post = func(run func()) { posted <- run }
	state.options.Invalidate = func() {}
	w := databaseTabFixture(t, state, 1, "kill-confirm", "app")
	w.client = client
	w.sessionProcessResult = dbclient.Result{
		Columns: []string{"Id", "User", "Host", "db", "Command"},
		Rows:    [][]string{{"7", "app", "10.0.0.1:5", "shop", "Sleep"}},
	}
	w.sessionProcessRows = [][]string{{"7", "app", "10.0.0.1:5", "shop", "Sleep"}}
	w.sessionProcessTable.Select(0)
	w.sessionConnectionID = "9"
	w.openKillSession()
	if !w.sessionKill.open || w.sessionKill.generation != w.generation || !sameDatabaseClient(w.sessionKill.client, client) || w.sessionKill.connectionID != "9" {
		t.Fatalf("kill confirmation was not bound: %+v", w.sessionKill)
	}

	// A refreshed session list invalidates the open confirmation.
	w.refreshSessions()
	if w.sessionKill.open {
		t.Fatalf("session refresh left stale kill confirmation: %+v", w.sessionKill)
	}
	drainDatabasePosts(t, posted, func() bool { return !w.sessionRefreshRunning })
	w.sessionProcessTable.Select(0)
	w.openKillSession()

	// Reconnect generation changes must reject the old confirmation without KILL.
	w.generation++
	w.submitSessionKill()
	if w.sessionKill.open || w.sessionKillError != state.messages.Database.ConfirmationStale || w.actionError != "" || len(client.execs) != 0 {
		t.Fatalf("stale kill confirmation: open=%v sessionError=%q actionError=%q execs=%v", w.sessionKill.open, w.sessionKillError, w.actionError, client.execs)
	}

	// A target that disappeared from the current list is rejected.
	w.sessionKillError = ""
	w.openKillSession()
	w.sessionProcessRows = nil
	w.sessionProcessResult.Rows = nil
	w.submitSessionKill()
	if w.sessionKill.open || w.sessionKillError != state.messages.Database.ConfirmationStale || w.actionError != "" || len(client.execs) != 0 {
		t.Fatalf("missing kill target: open=%v sessionError=%q actionError=%q execs=%v", w.sessionKill.open, w.sessionKillError, w.actionError, client.execs)
	}

	// A target that became the current connection is rejected explicitly.
	w.sessionKillError = ""
	w.sessionProcessResult.Rows = [][]string{{"7", "app", "10.0.0.1:5", "shop", "Sleep"}}
	w.sessionProcessRows = [][]string{{"7", "app", "10.0.0.1:5", "shop", "Sleep"}}
	w.sessionProcessTable.Select(0)
	w.openKillSession()
	w.sessionConnectionID = "7"
	w.submitSessionKill()
	if w.sessionKill.open || w.sessionKillError != state.messages.Database.KillSessionCurrent || w.actionError != "" || len(client.execs) != 0 {
		t.Fatalf("current session kill: open=%v sessionError=%q actionError=%q execs=%v", w.sessionKill.open, w.sessionKillError, w.actionError, client.execs)
	}

	// Reset and disconnect paths clear both the confirmation and connection ID.
	w.sessionConnectionID = "9"
	w.openKillSession()
	if !w.sessionKill.open {
		t.Fatal("kill confirmation did not reopen after restoring the target")
	}
	w.resetSessionState()
	if w.sessionKill.open || w.sessionConnectionID != "" {
		t.Fatalf("reset session state left kill state: %+v id=%q", w.sessionKill, w.sessionConnectionID)
	}
}

func sessionKillFixture(t *testing.T, client *sessionDatabaseClient) (*databaseWindow, chan func()) {
	t.Helper()
	w, posted := sessionFixture(t, dbclient.MySQL, client)
	w.sessionProcessResult = dbclient.Result{
		Columns: []string{"Id", "User", "Host", "db", "Command"},
		Rows:    [][]string{{"7", "app", "10.0.0.1:5", "shop", "Sleep"}},
	}
	w.sessionProcessRows = [][]string{{"7", "app", "10.0.0.1:5", "shop", "Sleep"}}
	w.sessionProcessTable.Select(0)
	w.sessionConnectionID = "9"
	return w, posted
}

func sessionKillStatusQuery(statement string) (dbclient.Result, error) {
	switch statement {
	case "SHOW FULL PROCESSLIST":
		return dbclient.Result{
			Columns: []string{"Id", "User", "Host", "db", "Command"},
			Rows:    [][]string{{"7", "app", "10.0.0.1:5", "shop", "Sleep"}},
		}, nil
	case "SHOW GLOBAL STATUS":
		return dbclient.Result{Columns: []string{"Variable_name", "Value"}, Rows: [][]string{{"Uptime", "10"}}}, nil
	default:
		return dbclient.Result{}, fmt.Errorf("unexpected query %q", statement)
	}
}

func TestDatabaseSessionKillIsolatedFromQueryPageState(t *testing.T) {
	execStarted, releaseExec := make(chan struct{}), make(chan struct{})
	var statement string
	client := &sessionDatabaseClient{kind: dbclient.MySQL}
	client.query = func(_ context.Context, query string, _ int) (dbclient.Result, error) {
		return sessionKillStatusQuery(query)
	}
	client.exec = func(ctx context.Context, query string) (dbclient.Result, error) {
		statement = query
		close(execStarted)
		select {
		case <-releaseExec:
			return dbclient.Result{}, nil
		case <-ctx.Done():
			return dbclient.Result{}, ctx.Err()
		}
	}
	w, posted := sessionKillFixture(t, client)
	w.setQuery("SELECT 7 AS answer")
	w.sqlPage = newDatabasePageResult()
	w.sqlPage.result = dbclient.Result{Columns: []string{"answer"}, Rows: [][]string{{"7"}}}
	w.sqlPage.resultColumns = []string{"answer"}
	w.sqlPage.actionError = "query warning kept"
	w.loadPageResult(&w.sqlPage)
	w.browserTab = databaseBrowserSessions

	w.openKillSession()
	w.submitSessionKill()
	select {
	case <-execStarted:
	case <-time.After(time.Second):
		t.Fatal("session kill did not start")
	}
	if statement != "KILL 7" {
		t.Fatalf("kill statement = %q", statement)
	}
	if !w.sessionKillRunning || w.running || w.sqlRunning || w.dataRunning || w.queryPageRunning() {
		t.Fatalf("running state: kill=%t shared=%t sql=%t data=%t", w.sessionKillRunning, w.running, w.sqlRunning, w.dataRunning)
	}
	if !reflect.DeepEqual(w.resultColumns, []string{"answer"}) || !reflect.DeepEqual(w.result.Rows, [][]string{{"7"}}) ||
		w.actionError != "query warning kept" || w.resultError != "" ||
		w.sqlPage.actionError != "query warning kept" || !reflect.DeepEqual(w.sqlPage.resultColumns, []string{"answer"}) {
		t.Fatalf("query page state changed: columns=%v rows=%v error=%q action=%q pageError=%q", w.resultColumns, w.result.Rows, w.resultError, w.actionError, w.sqlPage.actionError)
	}
	if w.canKillSession() || !w.reconnectBlocked() {
		t.Fatalf("session task state: canKill=%t reconnectBlocked=%t", w.canKillSession(), w.reconnectBlocked())
	}

	w.owner.activateDatabaseTab(w.id)
	var canvas gfx.Canvas
	w.owner.Paint(&canvas, gfx.Size{Width: 1400, Height: 900})
	m := w.owner.messages.Database
	if hit, ok := hitByID(&canvas, hitDatabaseWindowSessionKill); !ok || !hit.Disabled {
		t.Fatalf("session kill button ok=%v disabled=%v", ok, hit.Disabled)
	}
	if hit, ok := hitByID(&canvas, hitDatabaseWindowSessionRefresh); !ok || hit.Disabled {
		t.Fatalf("session refresh button ok=%v disabled=%v", ok, hit.Disabled)
	}
	if _, ok := hitByID(&canvas, hitDatabaseWindowReconnect); !ok {
		t.Fatal("session reconnect button was not painted")
	}
	if !slicesContainsText(canvas.Texts(), m.Running) {
		t.Fatal("session page did not show the kill in-flight state")
	}

	w.setBrowserTab(databaseBrowserSQL)
	if !w.sessionKillRunning {
		t.Fatal("leaving sessions cancelled the running kill")
	}
	canvas = gfx.Canvas{}
	w.owner.Paint(&canvas, gfx.Size{Width: 1400, Height: 900})
	if slicesContainsText(canvas.Texts(), m.Running) || slicesContainsText(canvas.Texts(), m.CancelRun) {
		t.Fatal("query page showed the hidden session kill as running")
	}
	if hit, ok := hitByID(&canvas, hitDatabaseWindowRun); !ok || hit.Disabled {
		t.Fatalf("query run button ok=%v disabled=%v while session kill runs", ok, hit.Disabled)
	}
	if hit, ok := hitByID(&canvas, hitDatabaseWindowQueryClear); !ok || hit.Disabled {
		t.Fatalf("query clear button ok=%v disabled=%v while session kill runs", ok, hit.Disabled)
	}

	close(releaseExec)
	drainDatabasePosts(t, posted, func() bool { return !w.sessionKillRunning && !w.sessionRefreshRunning })
	if w.sessionKillError != "" {
		t.Fatalf("kill error = %q", w.sessionKillError)
	}
	if !reflect.DeepEqual(w.resultColumns, []string{"answer"}) || !reflect.DeepEqual(w.result.Rows, [][]string{{"7"}}) ||
		w.actionError != "query warning kept" || w.resultError != "" ||
		w.sqlPage.actionError != "query warning kept" {
		t.Fatalf("kill completion changed query page: columns=%v rows=%v error=%q action=%q", w.resultColumns, w.result.Rows, w.resultError, w.actionError)
	}
}

func TestDatabaseSessionKillFailureIsShownOnlyOnSessionsPage(t *testing.T) {
	client := &sessionDatabaseClient{kind: dbclient.MySQL}
	client.query = func(_ context.Context, query string, _ int) (dbclient.Result, error) {
		return sessionKillStatusQuery(query)
	}
	client.exec = func(context.Context, string) (dbclient.Result, error) {
		return dbclient.Result{}, errors.New("KILL denied")
	}
	w, posted := sessionKillFixture(t, client)
	w.sqlPage = newDatabasePageResult()
	w.sqlPage.result = dbclient.Result{Columns: []string{"answer"}, Rows: [][]string{{"7"}}}
	w.sqlPage.resultColumns = []string{"answer"}
	w.sqlPage.actionError = "query error kept"
	w.sqlPage.error = "query result error kept"
	w.loadPageResult(&w.sqlPage)
	w.browserTab = databaseBrowserSessions

	w.openKillSession()
	w.submitSessionKill()
	drainDatabasePosts(t, posted, func() bool { return !w.sessionKillRunning })
	if !strings.Contains(w.sessionKillError, "KILL denied") {
		t.Fatalf("session kill error = %q", w.sessionKillError)
	}
	if w.actionError != "query error kept" || w.resultError != "query result error kept" ||
		w.sqlPage.actionError != "query error kept" || w.sqlPage.error != "query result error kept" ||
		!reflect.DeepEqual(w.resultColumns, []string{"answer"}) || !reflect.DeepEqual(w.result.Rows, [][]string{{"7"}}) {
		t.Fatalf("kill failure changed query state: action=%q result=%q pageAction=%q pageError=%q", w.actionError, w.resultError, w.sqlPage.actionError, w.sqlPage.error)
	}
	w.owner.activateDatabaseTab(w.id)
	var canvas gfx.Canvas
	w.owner.Paint(&canvas, gfx.Size{Width: 1400, Height: 900})
	if !slicesContainsSubstring(canvas.Texts(), "KILL denied") {
		t.Fatal("session page did not display the kill failure")
	}
	w.setBrowserTab(databaseBrowserSQL)
	if w.actionError != "query error kept" || w.resultError != "query result error kept" ||
		!reflect.DeepEqual(w.resultColumns, []string{"answer"}) || !reflect.DeepEqual(w.result.Rows, [][]string{{"7"}}) {
		t.Fatalf("switching to query page lost its state: action=%q result=%q columns=%v rows=%v", w.actionError, w.resultError, w.resultColumns, w.result.Rows)
	}
}

func TestDatabaseSessionKillAndRefreshAreIndependent(t *testing.T) {
	refreshStarted, releaseRefresh := make(chan struct{}), make(chan struct{})
	execStarted, releaseExec := make(chan struct{}), make(chan struct{})
	var refreshOnce, execOnce sync.Once
	var queries atomic.Int32
	client := &sessionDatabaseClient{kind: dbclient.MySQL}
	client.query = func(ctx context.Context, query string, _ int) (dbclient.Result, error) {
		if query == "SHOW FULL PROCESSLIST" && queries.Add(1) == 1 {
			refreshOnce.Do(func() { close(refreshStarted) })
			select {
			case <-releaseRefresh:
			case <-ctx.Done():
				return dbclient.Result{}, ctx.Err()
			}
		}
		return sessionKillStatusQuery(query)
	}
	var execStatement string
	client.exec = func(ctx context.Context, query string) (dbclient.Result, error) {
		execStatement = query
		execOnce.Do(func() { close(execStarted) })
		select {
		case <-releaseExec:
			return dbclient.Result{}, nil
		case <-ctx.Done():
			return dbclient.Result{}, ctx.Err()
		}
	}
	w, posted := sessionKillFixture(t, client)
	w.browserTab = databaseBrowserSessions

	w.refreshSessions()
	select {
	case <-refreshStarted:
	case <-time.After(time.Second):
		t.Fatal("session refresh did not start")
	}
	if !w.sessionRefreshRunning || !w.canKillSession() {
		t.Fatalf("kill blocked by refresh: refreshRunning=%t canKill=%t", w.sessionRefreshRunning, w.canKillSession())
	}
	w.openKillSession()
	if !w.sessionKill.open {
		t.Fatalf("kill dialog did not open during refresh: %q", w.sessionKillError)
	}
	w.submitSessionKill()
	select {
	case <-execStarted:
	case <-time.After(time.Second):
		t.Fatal("session kill did not start during refresh")
	}
	if execStatement != "KILL 7" || !w.sessionKillRunning || !w.sessionRefreshRunning {
		t.Fatalf("concurrent tasks: statement=%q kill=%t refresh=%t", execStatement, w.sessionKillRunning, w.sessionRefreshRunning)
	}
	close(releaseRefresh)
	drainDatabasePosts(t, posted, func() bool { return !w.sessionRefreshRunning })
	if !w.sessionKillRunning || w.canKillSession() {
		t.Fatalf("refresh completion changed kill state: kill=%t canKill=%t", w.sessionKillRunning, w.canKillSession())
	}
	w.owner.activateDatabaseTab(w.id)
	var canvas gfx.Canvas
	w.owner.Paint(&canvas, gfx.Size{Width: 1400, Height: 900})
	if hit, ok := hitByID(&canvas, hitDatabaseWindowSessionRefresh); !ok || hit.Disabled {
		t.Fatalf("refresh button blocked by kill: ok=%v disabled=%v", ok, hit.Disabled)
	}
	if hit, ok := hitByID(&canvas, hitDatabaseWindowSessionKill); !ok || !hit.Disabled {
		t.Fatalf("kill button state while killing: ok=%v disabled=%v", ok, hit.Disabled)
	}
	close(releaseExec)
	drainDatabasePosts(t, posted, func() bool { return !w.sessionKillRunning && !w.sessionRefreshRunning })
	if w.sessionKillError != "" {
		t.Fatalf("kill completion error = %q", w.sessionKillError)
	}
}
