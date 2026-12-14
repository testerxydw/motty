package workbench

import (
	"context"
	"errors"
	"fmt"
	"strings"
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
	count atomic.Int32
}

func (client *sessionDatabaseClient) Query(ctx context.Context, statement string, limit int) (dbclient.Result, error) {
	client.count.Add(1)
	return client.query(ctx, statement, limit)
}
func (client *sessionDatabaseClient) Exec(context.Context, string) (dbclient.Result, error) {
	return dbclient.Result{}, errors.New("unexpected write")
}
func (client *sessionDatabaseClient) ExecParams(context.Context, string, ...any) (dbclient.Result, error) {
	return dbclient.Result{}, errors.New("unexpected parameterized write")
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
	if window.sessionKill.open || window.actionError == "" {
		t.Fatalf("read-only kill dialog opened: %+v error=%q", window.sessionKill, window.actionError)
	}
}
