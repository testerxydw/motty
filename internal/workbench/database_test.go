package workbench

import (
	"bufio"
	"context"
	"errors"
	"io"
	"net"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/text"
	"motty/internal/dbclient"
	"motty/internal/sshconn"
)

func addDatabaseProfile(t *testing.T, state *State, name, password string) databaseProfile {
	t.Helper()
	state.activeSection = sectionDatabases
	state.Click(hitDatabaseAdd)
	typeInto(state, hitDatabaseName, name)
	typeInto(state, hitDatabasePassword, password)
	state.Click(hitDatabaseSubmit)
	if state.modal != modalNone {
		t.Fatalf("database dialog stayed open: %q", state.database.form.dialogError)
	}
	profile, ok := state.databaseProfileByID(state.database.library.selected)
	if !ok || profile.Name != name {
		t.Fatalf("database profile = %+v, %v", profile, ok)
	}
	return profile
}

func showIdentities(state *State) {
	state.activeSection = sectionKeys
	state.keychainTab = keychainIdentities
	state.modal = modalNone
}

func addCredential(t *testing.T, state *State, name, password string) credential {
	t.Helper()
	showIdentities(state)
	state.Click(hitCredentialAdd)
	typeInto(state, hitCredentialName, name)
	typeInto(state, hitCredentialPassword, password)
	state.Click(hitCredentialSubmit)
	if state.modal != modalNone {
		t.Fatalf("the dialog stayed open: %q", state.credentialForm.dialogError)
	}
	entry, ok := state.credentials[len(state.credentials)-1], true
	if !ok || entry.Name != name {
		t.Fatalf("credentials = %+v", state.credentials)
	}
	return entry
}

func TestDatabaseProfileDialogEnablesEditableFields(t *testing.T) {
	state := newTestState(t, testOptions(t))
	state.activeSection = sectionDatabases
	state.openDatabaseProfileDialog("")
	var canvas gfx.Canvas
	state.Paint(&canvas, gfx.Size{Width: 1400, Height: 900})
	for _, id := range []gfx.ID{hitDatabaseName, hitDatabaseAddress, hitDatabaseNameField, hitDatabaseUsername, hitDatabasePassword} {
		hit, ok := hitByID(&canvas, id)
		if !ok || hit.Disabled {
			t.Fatalf("editable database field %v is missing or disabled: %+v", id, hit)
		}
	}
	if !state.database.form.serverField.Disabled {
		t.Fatal("TLS server name should stay disabled until TLS is enabled")
	}
	state.database.form.tls = true
	var enabled gfx.Canvas
	state.Paint(&enabled, gfx.Size{Width: 1400, Height: 900})
	if state.database.form.serverField.Disabled {
		t.Fatal("TLS server name should become editable once TLS is enabled")
	}
}

func TestDatabaseChoiceSnippetsAreBoundedAndMarkTruncation(t *testing.T) {
	if got := databaseChoiceSnippet("short", 10); got != "short" {
		t.Fatalf("short snippet = %q", got)
	}
	if got := databaseChoiceSnippet("abcdefghijklmnop", 10); got != "abcdefghij…" {
		t.Fatalf("truncated snippet = %q", got)
	}
	if got := databaseChoiceSnippet("你好世界你好世界", 5); !utf8.ValidString(got) || !strings.HasSuffix(got, "…") {
		t.Fatalf("Unicode snippet is invalid or unmarked: %q", got)
	}
}

func TestDatabaseConnectionErrorIsVisibleInDangerColor(t *testing.T) {
	state := newTestState(t, testOptions(t))
	w := &databaseWindow{owner: state, connectError: "dial tcp 127.0.0.1:3306: connection refused"}
	var canvas gfx.Canvas
	w.paint(&canvas, gfx.Size{Width: databaseWindowMinWidth, Height: databaseWindowMinHeight})
	for _, painted := range canvas.Texts() {
		if painted.Value == w.connectError {
			if painted.Style.Color != state.pal.danger {
				t.Fatalf("connection error color = %+v, want danger %+v", painted.Style.Color, state.pal.danger)
			}
			return
		}
	}
	t.Fatal("connection error detail was not painted")
}

func TestDatabaseProfileUsesVaultAndSurvivesRestart(t *testing.T) {
	_, options := newWorld(t)
	state := newTestState(t, options)
	profile := addDatabaseProfile(t, state, "Production", "database-secret")
	if profile.Kind != dbclient.MySQL || profile.Address != "127.0.0.1:3306" {
		t.Fatalf("new profile defaults = %+v", profile)
	}
	if password, err := state.databasePassword(profile); err != nil || password != "database-secret" {
		t.Fatalf("databasePassword() = %q, %v", password, err)
	}
	restarted := newTestState(t, options)
	restored, ok := restarted.databaseProfileByID(profile.ID)
	password, err := restarted.databasePassword(restored)
	if !ok || !reflect.DeepEqual(restored, profile) || err != nil || password != "database-secret" {
		t.Fatalf("restored profile = %+v, password %q, %v", restored, password, err)
	}
}

func TestEditingDatabaseProfileWithoutPasswordKeepsTheVaultEntry(t *testing.T) {
	state := newTestState(t, testOptions(t))
	profile := addDatabaseProfile(t, state, "Production", "database-secret")
	state.Click(hitDatabaseEditList.At(0))
	state.database.form.password = text.Editor{}
	state.database.form.address = text.Editor{}
	typeInto(state, hitDatabaseAddress, "db.example.com:3306")
	state.Click(hitDatabaseSubmit)
	if state.modal != modalNone {
		t.Fatalf("edit stayed open: %q", state.database.form.dialogError)
	}
	updated, _ := state.databaseProfileByID(profile.ID)
	if updated.Address != "db.example.com:3306" {
		t.Fatalf("address = %q", updated.Address)
	}
	if value, found := vaultValue(t, state, databaseSecretName(profile.ID)); !found || value != "database-secret" {
		t.Fatalf("saved password = %q, %v", value, found)
	}
}

func TestSwitchingDatabaseToSharedCredentialRemovesItsOwnPassword(t *testing.T) {
	state := newTestState(t, testOptions(t))
	profile := addDatabaseProfile(t, state, "Production", "database-secret")
	credential := addCredential(t, state, "Shared", "shared-secret")
	state.activeSection = sectionDatabases
	state.Click(hitDatabaseEditList.At(0))
	state.database.form.credentialChoice = state.databaseCredentialChoice(credential.ID)
	state.Click(hitDatabaseSubmit)
	if state.modal != modalNone {
		t.Fatalf("edit stayed open: %q", state.database.form.dialogError)
	}
	if _, found := vaultValue(t, state, databaseSecretName(profile.ID)); found {
		t.Fatal("profile password remained after switching to a shared credential")
	}
	updated, _ := state.databaseProfileByID(profile.ID)
	if password, err := state.databasePassword(updated); err != nil || password != "shared-secret" {
		t.Fatalf("shared password = %q, %v", password, err)
	}
}

func TestDatabaseProfilesRejectInvalidSavedConfiguration(t *testing.T) {
	got := decodeDatabaseProfiles([]savedDatabaseProfile{
		{ID: "database_valid", Name: "Valid", Kind: "redis", Address: "localhost:6379", Database: "2"},
		{ID: "database_bad_port", Name: "Bad port", Kind: "mysql", Address: "localhost:0"},
		{ID: "database_bad_kind", Name: "Bad kind", Kind: "postgres", Address: "localhost:5432"},
		{ID: "database_bad_db", Name: "Bad database", Kind: "redis", Address: "localhost:6379", Database: "-1"},
		{ID: "database_valid", Name: "Duplicate", Kind: "mysql", Address: "localhost:3306"},
	})
	if len(got) != 1 || got[0].ID != "database_valid" || got[0].Database != "2" {
		t.Fatalf("decoded profiles = %+v", got)
	}
}

type fakeDatabaseClient struct {
	kind    dbclient.Kind
	queries []string
	execs   []string
	params  [][]any
	limits  []int
	result  dbclient.Result
	err     error
	closed  bool
	onQuery func(string) dbclient.Result
	onExec  func(string) dbclient.Result
}

func (client *fakeDatabaseClient) Query(_ context.Context, statement string, limit int) (dbclient.Result, error) {
	client.queries = append(client.queries, statement)
	client.limits = append(client.limits, limit)
	result := client.result
	if client.onQuery != nil {
		result = client.onQuery(statement)
	}
	return result, client.err
}

func (client *fakeDatabaseClient) Exec(_ context.Context, statement string) (dbclient.Result, error) {
	client.execs = append(client.execs, statement)
	result := client.result
	if client.onExec != nil {
		result = client.onExec(statement)
	}
	return result, client.err
}
func (client *fakeDatabaseClient) ExecParams(_ context.Context, statement string, args ...any) (dbclient.Result, error) {
	client.execs = append(client.execs, statement)
	client.params = append(client.params, slices.Clone(args))
	return client.result, client.err
}

func (client *fakeDatabaseClient) ExecTransaction(_ context.Context, statements []dbclient.Statement, validate func(int, dbclient.Result) error) ([]dbclient.Result, error) {
	results := make([]dbclient.Result, 0, len(statements))
	for index, statement := range statements {
		client.execs = append(client.execs, statement.Statement)
		client.params = append(client.params, slices.Clone(statement.Args))
		result := client.result
		if client.onExec != nil {
			result = client.onExec(statement.Statement)
		}
		if client.err != nil {
			return nil, &dbclient.StatementError{Index: index, Err: client.err}
		}
		results = append(results, result)
		if validate != nil {
			if err := validate(index, result); err != nil {
				return nil, &dbclient.StatementError{Index: index, Err: err, RolledBack: true}
			}
		}
	}
	return results, nil
}

func (client *fakeDatabaseClient) Close() error        { client.closed = true; return nil }
func (client *fakeDatabaseClient) Kind() dbclient.Kind { return client.kind }

type closeCountingDatabaseClient struct {
	fakeDatabaseClient
	closes atomic.Int32
	done   chan struct{}
	once   sync.Once
}

func newCloseCountingDatabaseClient(kind dbclient.Kind) *closeCountingDatabaseClient {
	return &closeCountingDatabaseClient{fakeDatabaseClient: fakeDatabaseClient{kind: kind}, done: make(chan struct{})}
}

func (client *closeCountingDatabaseClient) Close() error {
	client.closes.Add(1)
	client.once.Do(func() { close(client.done) })
	return nil
}

func TestDatabaseConnectResultClaimTransfersOwnership(t *testing.T) {
	client := newCloseCountingDatabaseClient(dbclient.Redis)
	result := &databaseConnectResult{}
	result.set(client)
	claimed := result.claim()
	if claimed != client {
		t.Fatal("connect result claim did not return the connected client")
	}
	result.discard()
	if client.closes.Load() != 0 {
		t.Fatal("discard closed a client after ownership was claimed")
	}
	_ = claimed.Close()
	if client.closes.Load() != 1 {
		t.Fatalf("claimed client close count = %d", client.closes.Load())
	}
}

func TestDatabaseWindowClosesPendingConnectResultWhenWindowCloses(t *testing.T) {
	withRemoteWindowApplication(t, func(application *app.Application, _ *remoteWindowHost) {
		state := newTestState(t, testOptions(t))
		state.options.Post = func(fn func()) { application.Delivery().Post(fn) }
		ctx, cancel := context.WithCancel(context.Background())
		client := newCloseCountingDatabaseClient(dbclient.Redis)
		w := &databaseWindow{owner: state, profile: databaseProfile{Kind: dbclient.Redis}, ctx: ctx, cancel: cancel}
		window, err := application.OpenContentWindow(w.config(), nil)
		if err != nil {
			t.Fatal(err)
		}
		w.window = window
		state.database.windows = append(state.database.windows, w)
		result := &databaseConnectResult{}
		result.set(client)
		w.connectDiscard = result.discard
		updated := false
		if !w.post(w.generation, func() { updated = true }, result.discard) {
			t.Fatal("window did not accept the pending connect result")
		}
		w.close()
		if client.closes.Load() != 1 || updated {
			t.Fatalf("dropped connect result closes=%d updated=%v", client.closes.Load(), updated)
		}
	})
}

func TestDatabaseWindowClosesPendingConnectResultWhenCallbacksClose(t *testing.T) {
	withRemoteWindowApplication(t, func(application *app.Application, host *remoteWindowHost) {
		state := newTestState(t, testOptions(t))
		state.options.Post = func(fn func()) { application.Delivery().Post(fn) }
		ctx, cancel := context.WithCancel(context.Background())
		client := newCloseCountingDatabaseClient(dbclient.Redis)
		w := &databaseWindow{owner: state, profile: databaseProfile{Kind: dbclient.Redis}, ctx: ctx, cancel: cancel}
		window, err := application.OpenContentWindow(w.config(), nil)
		if err != nil {
			t.Fatal(err)
		}
		w.window = window
		state.database.windows = append(state.database.windows, w)
		defer w.close()
		result := &databaseConnectResult{}
		result.set(client)
		w.connectDiscard = result.discard
		state.callbacksClosed.Store(true)
		if !w.post(w.generation, func() { t.Error("closed callbacks applied a connect result") }, result.discard) {
			t.Fatal("window did not accept the pending connect result")
		}
		host.windows[0].config.OnWake()
		if client.closes.Load() != 1 {
			t.Fatalf("suppressed connect result close count = %d", client.closes.Load())
		}
	})
}

func TestDatabaseWindowRejectedConnectResultClosesClientExactlyOnce(t *testing.T) {
	withRemoteWindowApplication(t, func(application *app.Application, host *remoteWindowHost) {
		state := newTestState(t, testOptions(t))
		state.options.Post = func(fn func()) { application.Delivery().Post(fn) }
		ctx, cancel := context.WithCancel(context.Background())
		client := newCloseCountingDatabaseClient(dbclient.Redis)
		w := &databaseWindow{owner: state, profile: databaseProfile{Kind: dbclient.Redis, Address: "127.0.0.1:6379"}, ctx: ctx, cancel: cancel}
		window, err := application.OpenContentWindow(w.config(), nil)
		if err != nil {
			t.Fatal(err)
		}
		w.window = window
		state.database.windows = append(state.database.windows, w)

		started, release := make(chan struct{}), make(chan struct{})
		originalConnect := connectDatabaseClient
		connectDatabaseClient = func(context.Context, dbclient.Config) (databaseClient, error) {
			close(started)
			<-release
			return client, nil
		}
		defer func() { connectDatabaseClient = originalConnect }()

		// 新 Viva 的投递不再因窗口队列满而拒收（Delivery 只在应用级背压时拒绝）。
		// 拒收路径改为直接验证：没有投递通道时结果必须当场丢弃。
		state.options.Post = nil
		w.startDatabaseClient(w.generation, nil, ctx)
		select {
		case <-started:
		case <-time.After(3 * time.Second):
			t.Fatal("database Connect did not start")
		}
		close(release)
		host.until(t, func() bool { return client.closes.Load() == 1 })
		w.close()
		if client.closes.Load() != 1 || w.client != nil {
			t.Fatalf("rejected connect result closes=%d client=%v", client.closes.Load(), w.client)
		}
	})
}

func TestDatabaseWindowInvalidatedConnectResultClosesClientExactlyOnce(t *testing.T) {
	withRemoteWindowApplication(t, func(application *app.Application, host *remoteWindowHost) {
		state := newTestState(t, testOptions(t))
		state.options.Post = func(fn func()) { application.Delivery().Post(fn) }
		ctx, cancel := context.WithCancel(context.Background())
		client := newCloseCountingDatabaseClient(dbclient.Redis)
		w := &databaseWindow{owner: state, profile: databaseProfile{Kind: dbclient.Redis, Address: "127.0.0.1:6379"}, ctx: ctx, cancel: cancel}
		window, err := application.OpenContentWindow(w.config(), nil)
		if err != nil {
			t.Fatal(err)
		}
		w.window = window
		state.database.windows = append(state.database.windows, w)
		defer w.close()

		started, release := make(chan struct{}), make(chan struct{})
		originalConnect := connectDatabaseClient
		connectDatabaseClient = func(context.Context, dbclient.Config) (databaseClient, error) {
			close(started)
			<-release
			return client, nil
		}
		defer func() { connectDatabaseClient = originalConnect }()

		w.startDatabaseClient(w.generation, nil, ctx)
		select {
		case <-started:
		case <-time.After(3 * time.Second):
			t.Fatal("database Connect did not start")
		}
		generation := w.generation
		w.invalidateConnectAttempt()
		if w.generation == generation {
			t.Fatal("connect invalidation did not advance the generation")
		}
		close(release)
		host.until(t, func() bool { return client.closes.Load() == 1 })
		if w.client != nil {
			t.Fatal("invalidated connect result was installed")
		}
		w.close()
		if client.closes.Load() != 1 {
			t.Fatalf("invalidated connect result close count = %d", client.closes.Load())
		}
	})
}

func TestDatabaseWindowCompletedConnectResultTransfersOwnership(t *testing.T) {
	withRemoteWindowApplication(t, func(application *app.Application, host *remoteWindowHost) {
		state := newTestState(t, testOptions(t))
		state.options.Post = func(fn func()) { application.Delivery().Post(fn) }
		ctx, cancel := context.WithCancel(context.Background())
		client := newCloseCountingDatabaseClient(dbclient.Redis)
		w := &databaseWindow{owner: state, profile: databaseProfile{Kind: dbclient.Redis, Address: "127.0.0.1:6379"}, ctx: ctx, cancel: cancel}
		window, err := application.OpenContentWindow(w.config(), nil)
		if err != nil {
			t.Fatal(err)
		}
		w.window = window
		state.database.windows = append(state.database.windows, w)

		originalConnect := connectDatabaseClient
		connectDatabaseClient = func(context.Context, dbclient.Config) (databaseClient, error) { return client, nil }
		defer func() { connectDatabaseClient = originalConnect }()

		w.startDatabaseClient(w.generation, nil, ctx)
		host.until(t, func() bool { return w.client == client })
		if w.clientStarting || w.connecting || client.closes.Load() != 0 {
			t.Fatalf("completed connect starting=%v connecting=%v closes=%d", w.clientStarting, w.connecting, client.closes.Load())
		}
		w.close()
		if client.closes.Load() != 1 {
			t.Fatalf("installed client close count = %d", client.closes.Load())
		}
	})
}

func TestDatabaseCommandsUseBoundedReadsAndWrites(t *testing.T) {
	want := dbclient.Result{Columns: []string{"id"}, Rows: [][]string{{"1"}}}
	client := &fakeDatabaseClient{kind: dbclient.MySQL, result: want}
	got, err := runDatabaseCommand(context.Background(), client, client.kind, "SELECT * FROM users", 1000)
	if err != nil || !reflect.DeepEqual(got, want) || !reflect.DeepEqual(client.queries, []string{"SELECT * FROM users"}) || !reflect.DeepEqual(client.limits, []int{1000}) {
		t.Fatalf("read = %+v, %v; calls %+v", got, err, client)
	}
	client.result = dbclient.Result{Affected: 1}
	got, err = runDatabaseCommand(context.Background(), client, client.kind, "DELETE FROM users", 1000)
	if err != nil || got.Affected != 1 || !reflect.DeepEqual(client.execs, []string{"DELETE FROM users"}) {
		t.Fatalf("write = %+v, %v; calls %+v", got, err, client)
	}
	client.kind = dbclient.Redis
	if _, err := runDatabaseCommand(context.Background(), client, client.kind, "SCAN 0", 1000); err != nil || len(client.queries) != 2 {
		t.Fatalf("redis call = %+v, %v", client, err)
	}
	client.result = dbclient.Result{Affected: 2}
	got, err = runDatabaseCommand(context.Background(), client, client.kind, "DEL list", 1000)
	if err != nil || got.Affected != 2 || !reflect.DeepEqual(client.execs, []string{"DELETE FROM users", "DEL list"}) {
		t.Fatalf("Redis write = %+v, %v; calls %+v", got, err, client)
	}
}

func TestDatabaseNativeWindowPaintsResultsAndConfirmsWrites(t *testing.T) {
	withRemoteWindowApplication(t, func(application *app.Application, host *remoteWindowHost) {
		state := newTestState(t, testOptions(t))
		state.options.Post = func(fn func()) { application.Delivery().Post(fn) }
		profile := databaseProfile{ID: "database_test", Name: "Local", Kind: dbclient.MySQL, Address: "127.0.0.1:3306"}
		ctx, cancel := context.WithCancel(context.Background())
		client := &fakeDatabaseClient{kind: dbclient.MySQL, result: dbclient.Result{Columns: []string{"id"}, Rows: [][]string{{"1"}}}}
		w := &databaseWindow{owner: state, profile: profile, client: client, ctx: ctx, cancel: cancel, browserTab: databaseBrowserSQL}
		w.queryField.Bind(&w.query)
		w.rows.rows = &w.result.Rows
		w.result, w.resultColumns = client.result, slices.Clone(client.result.Columns)
		w.rebuildResultColumns()
		window, err := application.OpenContentWindow(w.config(), nil)
		if err != nil {
			t.Fatal(err)
		}
		w.window = window
		state.database.windows = append(state.database.windows, w)
		config := host.windows[0].config
		if config.OnWake == nil || config.TextInput == nil {
			t.Fatal("database window is missing wake or text-input routing")
		}
		driver := nativeWindowDriver(t, config)
		if err := driver.Paint(); err != nil {
			t.Fatal(err)
		}
		snapshot := driver.Snapshot()
		for index, id := range []gfx.ID{hitDatabaseWindowQuery, hitDatabaseWindowRun, hitDatabaseWindowBrowserRefresh, hitDatabaseWindowRows.At(0)} {
			if !slices.ContainsFunc(snapshot.Hits, func(hit gfx.Hit) bool { return hit.ID == id }) {
				t.Fatalf("database window did not paint hit %d (%v)", index, id)
			}
		}
		if input := config.TextInput(app.TextInputContext{ID: hitDatabaseWindowQuery}); input == nil || input.Editor != &w.query {
			t.Fatal("query field cannot receive text input")
		}
		click := func(id gfx.ID) {
			t.Helper()
			if err := driver.Paint(); err != nil {
				t.Fatal(err)
			}
			var hit gfx.Hit
			found := false
			for _, candidate := range driver.Snapshot().Hits {
				if candidate.ID == id {
					hit, found = candidate, true
					break
				}
			}
			if !found {
				t.Fatalf("cannot click unpainted database control %v", id)
			}
			driverClick(t, driver, hit)
		}
		w.setQuery("DELETE FROM users")
		click(hitDatabaseWindowRun)
		host.until(t, func() bool { return w.confirmQuery })
		var painted []string
		for _, value := range driver.Snapshot().Texts {
			painted = append(painted, value.Value)
		}
		if !contains(painted, state.messages.Database.DestructiveTitle) {
			t.Fatal("destructive confirmation dialog was not painted")
		}
		click(hitDatabaseWindowConfirm)
		host.until(t, func() bool { return !w.running && len(client.execs) == 1 })
		if !reflect.DeepEqual(client.execs, []string{"DELETE FROM users"}) {
			t.Fatalf("confirmed write calls = %q", client.execs)
		}
		w.setQuery("SELECT * FROM users")
		click(hitDatabaseWindowRun)
		host.until(t, func() bool { return !w.running && len(client.queries) == 1 })
		if !reflect.DeepEqual(client.queries, []string{"SELECT * FROM users"}) || len(w.result.Rows) != 1 {
			t.Fatalf("query window result = %+v, calls %q", w.result, client.queries)
		}
		w.result.Truncated, w.result.Notice = true, dbclient.MySQLSessionResetNotice
		if err := driver.Paint(); err != nil {
			t.Fatal(err)
		}
		painted = painted[:0]
		for _, value := range driver.Snapshot().Texts {
			painted = append(painted, value.Value)
		}
		if !contains(painted, state.messages.Database.Truncated) || !contains(painted, state.messages.Database.SessionResetAfterTruncation) {
			t.Fatalf("truncated result did not paint its reset notice: %q", painted)
		}
		w.close()
		if !client.closed || len(state.database.windows) != 0 {
			t.Fatal("closing the native database window did not release its client")
		}
	})
}

func TestDatabaseWindowClosesClientWhenSSHDisconnects(t *testing.T) {
	state := newTestState(t, testOptions(t))
	client := &fakeDatabaseClient{kind: dbclient.MySQL}
	connection := &fakeConn{}
	connection.set(func(status *sshconn.Status) {
		status.Phase = sshconn.PhaseClosed
		status.Err = sshconn.ErrDisconnected
	})
	w := &databaseWindow{
		owner: state, client: client, connection: connection, ctx: context.Background(),
		profile: databaseProfile{ReadOnly: true}, readOnlyUntil: time.Now().Add(time.Minute), unlockDialog: true,
	}
	w.session.phase = sshconn.PhaseConnected
	w.running = true
	w.pumpConnection()
	if !client.closed || w.client != nil || w.running || w.connectError == "" {
		t.Fatalf("disconnect left an active query window: %+v", w)
	}
	if !w.readOnlyUntil.IsZero() || w.unlockDialog {
		t.Fatal("SSH disconnect retained a temporary write unlock")
	}
}

type lateRedisConn struct {
	net.Conn
	closed atomic.Bool
}

func (conn *lateRedisConn) Close() error {
	conn.closed.Store(true)
	return nil
}

func (conn *lateRedisConn) SetDeadline(time.Time) error      { return nil }
func (conn *lateRedisConn) SetReadDeadline(time.Time) error  { return nil }
func (conn *lateRedisConn) SetWriteDeadline(time.Time) error { return nil }

func blockingRedisConn(t *testing.T, reached, release chan struct{}) *lateRedisConn {
	t.Helper()
	server, client := net.Pipe()
	t.Cleanup(func() {
		_ = server.Close()
		_ = client.Close()
	})
	go func() {
		defer server.Close()
		reader := bufio.NewReader(server)
		for {
			line, err := reader.ReadString('\n')
			if err != nil {
				return
			}
			if len(line) < 2 || line[0] != '*' {
				t.Errorf("invalid Redis array header %q", line)
				return
			}
			count, err := strconv.Atoi(strings.TrimSpace(line[1:]))
			if err != nil {
				t.Errorf("invalid Redis array length %q", line)
				return
			}
			args := make([]string, count)
			for i := range args {
				line, err = reader.ReadString('\n')
				if err != nil || len(line) < 2 || line[0] != '$' {
					t.Errorf("invalid Redis bulk header %q, %v", line, err)
					return
				}
				size, err := strconv.Atoi(strings.TrimSpace(line[1:]))
				if err != nil || size < 0 {
					t.Errorf("invalid Redis bulk length %q, %v", line, err)
					return
				}
				payload := make([]byte, size+2)
				if _, err := io.ReadFull(reader, payload); err != nil {
					return
				}
				args[i] = string(payload[:size])
			}
			switch strings.ToUpper(args[0]) {
			case "HELLO":
				_, _ = io.WriteString(server, "-ERR unknown command 'hello'\r\n")
			case "PING":
				close(reached)
				<-release
				_, _ = io.WriteString(server, "+PONG\r\n")
				return
			default:
				t.Errorf("unexpected Redis command %q", args[0])
				return
			}
		}
	}()
	return &lateRedisConn{Conn: client}
}

func TestDatabaseSSHTunnelDisablesShellAndSystemProbes(t *testing.T) {
	world, options := newWorld(t)
	state := newTestState(t, options)
	host := state.hosts[0]
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	w := &databaseWindow{
		owner: state,
		profile: databaseProfile{
			Kind: dbclient.Redis, Address: "127.0.0.1:6379", HostID: host.CatalogID,
		},
		ctx: ctx, cancel: cancel,
	}
	defer w.close()
	w.connect()
	if len(world.configs) != 1 {
		t.Fatalf("database tunnel dialed %d connections, want one", len(world.configs))
	}
	config := world.configs[0]
	if config.PrimaryShell || !config.NoProbes {
		t.Fatalf("database tunnel config = %+v, want no shell and no probes", config)
	}
}

func TestDatabaseSSHDisconnectInvalidatesLateConnect(t *testing.T) {
	withRemoteWindowApplication(t, func(application *app.Application, host *remoteWindowHost) {
		state := newTestState(t, testOptions(t))
		state.options.Post = func(fn func()) { application.Delivery().Post(fn) }
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		w := &databaseWindow{
			owner: state, profile: databaseProfile{Kind: dbclient.Redis, Address: "127.0.0.1:6379"},
			ctx: ctx, cancel: cancel, connecting: true, generation: 1,
		}
		window, err := application.OpenContentWindow(w.config(), nil)
		if err != nil {
			t.Fatal(err)
		}
		w.window = window
		defer w.close()

		reached, release := make(chan struct{}), make(chan struct{})
		lateConn := blockingRedisConn(t, reached, release)
		connection := &fakeConn{}
		connection.dial = func(context.Context, string, string) (net.Conn, error) { return lateConn, nil }
		w.connection, w.session.conn, w.session.phase = connection, connection, sshconn.PhaseConnected
		attemptCtx, attemptCancel := context.WithCancel(ctx)
		w.connectCtx, w.connectCancel = attemptCtx, attemptCancel
		w.startDatabaseClient(w.generation, connection, attemptCtx)
		select {
		case <-reached:
		case <-time.After(3 * time.Second):
			t.Fatal("database Connect did not reach Redis Ping")
		}

		generation := w.generation
		connection.set(func(status *sshconn.Status) {
			status.Phase = sshconn.PhaseClosed
			status.Err = sshconn.ErrDisconnected
		})
		w.pumpConnection()
		if w.generation == generation || w.connectCtx != nil || w.connectCancel != nil || w.connection != nil {
			t.Fatalf("SSH disconnect did not invalidate the pending Connect: %+v", w)
		}
		select {
		case <-attemptCtx.Done():
		default:
			t.Fatal("SSH disconnect did not cancel the pending Connect")
		}
		close(release)
		host.until(t, func() bool { return lateConn.closed.Load() })
		if w.client != nil || w.clientStarting || w.connecting || w.connectError == "" {
			t.Fatalf("late Connect was installed after SSH disconnect: %+v", w)
		}
	})
}

func TestDatabaseHistoryReplacesQueryText(t *testing.T) {
	w := &databaseWindow{query: *text.NewEditor("unfinished query")}
	w.setQuery("SELECT 1")
	if got := w.query.String(); got != "SELECT 1" {
		t.Fatalf("history selection left query %q", got)
	}
}

func TestEditingDatabaseProfileClosesItsQueryWindow(t *testing.T) {
	state := newTestState(t, testOptions(t))
	profile := addDatabaseProfile(t, state, "Production", "database-secret")
	ctx, cancel := context.WithCancel(context.Background())
	w := &databaseWindow{owner: state, profile: profile, ctx: ctx, cancel: cancel}
	state.database.windows = append(state.database.windows, w)
	state.Click(hitDatabaseEditList.At(0))
	state.database.form.name = *text.NewEditor("Renamed")
	state.Click(hitDatabaseSubmit)
	if !w.closed || len(state.database.windows) != 0 {
		t.Fatal("editing a profile left a query window with stale configuration")
	}
}

func TestDatabaseCancellationInvalidatesOldCommand(t *testing.T) {
	w := &databaseWindow{ctx: context.Background(), running: true}
	w.commandCancel = func() {}
	w.commandSerial = 4
	w.cancelCommand()
	if w.running || w.commandCancel != nil || w.commandSerial != 5 {
		t.Fatalf("cancel left command state: %+v", w)
	}
}

func TestDatabaseWindowConfirmsDestructiveCommandsAndClosesClient(t *testing.T) {
	client := &fakeDatabaseClient{kind: dbclient.MySQL, err: errors.New("unused")}
	w := &databaseWindow{owner: &State{}, client: client, profile: databaseProfile{Kind: dbclient.MySQL}, ctx: context.Background()}
	w.run("DELETE FROM users")
	if !w.confirmQuery || w.pendingQuery != "DELETE FROM users" || w.running || len(client.execs) != 0 {
		t.Fatalf("destructive command ran without confirmation: %+v", w)
	}
	w.act(hitDatabaseWindowCancel)
	if w.confirmQuery || w.pendingQuery != "" {
		t.Fatal("cancelling confirmation did not clear it")
	}
	w.cancel = func() {}
	w.dispose()
	if !client.closed || !w.closed {
		t.Fatal("window close did not close its database client")
	}
}

func TestDirectDatabaseWindowDoesNotDismissTheOwnersDialog(t *testing.T) {
	state := newTestState(t, testOptions(t))
	state.activeSection = sectionDatabases
	state.Click(hitDatabaseAdd)
	state.database.form.name.Insert("unsaved")
	ctx, cancel := context.WithCancel(context.Background())
	w := &databaseWindow{owner: state, ctx: ctx, cancel: cancel}
	w.dispose()
	if state.modal != modalDatabaseProfile || state.database.form.name.String() != "unsaved" {
		t.Fatal("closing a direct database window dismissed the owner's unsaved form")
	}
}

func TestDatabaseFormEnterWaitsForComposition(t *testing.T) {
	state := newTestState(t, testOptions(t))
	state.activeSection = sectionDatabases
	state.Click(hitDatabaseAdd)
	typeInto(state, hitDatabaseName, "Production")
	state.database.form.name.SetMarkedText("输入", text.Range{Start: 0, End: 2})
	state.Key(gfx.KeyEvent{Target: hitDatabaseName, Key: gfx.KeyEnter})
	if state.modal != modalDatabaseProfile || len(state.database.profiles) != 0 {
		t.Fatal("confirming an IME candidate submitted the database form")
	}
}

func TestDatabaseSharedCredentialMustExist(t *testing.T) {
	state := newTestState(t, testOptions(t))
	profile := addDatabaseProfile(t, state, "Production", "database-secret")
	credential := addCredential(t, state, "Shared", "shared-secret")
	state.activeSection = sectionDatabases
	state.Click(hitDatabaseEditList.At(0))
	state.database.form.credentialChoice = credential.ID
	state.Click(hitDatabaseSubmit)
	profile, _ = state.databaseProfileByID(profile.ID)
	if profile.CredentialID != credential.ID {
		t.Fatalf("shared identity = %q, want %q", profile.CredentialID, credential.ID)
	}
	state.deleteCredential(credential.ID)
	foundCredential := false
	for _, entry := range state.credentials {
		if entry.ID == credential.ID {
			foundCredential = true
			break
		}
	}
	if !foundCredential {
		t.Fatal("an identity still used by a database profile was deleted")
	}
	if value, found := vaultValue(t, state, credentialSecretName(credential.ID)); !found || value != "shared-secret" {
		t.Fatal("deleting a rejected identity removed its saved password")
	}
	if err := state.secrets.vault.Delete(credentialSecretName(credential.ID)); err != nil {
		t.Fatal(err)
	}
	if password, err := state.databasePassword(profile); err == nil || password != "" {
		t.Fatalf("missing shared password = %q, %v; want an error", password, err)
	}
	state.credentials = nil
	if password, err := state.databasePassword(profile); err == nil || password != "" {
		t.Fatalf("missing shared identity = %q, %v; want an error", password, err)
	}
}

func TestDatabaseReloadClosesOnlyStaleQueryWindows(t *testing.T) {
	state := newTestState(t, testOptions(t))
	profiles := []databaseProfile{
		{ID: "database_same", Name: "Same", Kind: dbclient.MySQL, Address: "127.0.0.1:3306"},
		{ID: "database_changed", Name: "Changed", Kind: dbclient.MySQL, Address: "127.0.0.1:3306"},
		{ID: "database_deleted", Name: "Deleted", Kind: dbclient.MySQL, Address: "127.0.0.1:3306"},
	}
	state.database.profiles = slices.Clone(profiles)
	var windows []*databaseWindow
	for _, profile := range profiles {
		ctx, cancel := context.WithCancel(context.Background())
		window := &databaseWindow{owner: state, profile: profile, ctx: ctx, cancel: cancel}
		state.database.windows = append(state.database.windows, window)
		windows = append(windows, window)
	}
	changed := profiles[1]
	changed.Address = "db.example.com:3306"
	state.restoreDatabaseProfiles(savedState{DatabaseProfiles: []savedDatabaseProfile{
		{ID: profiles[0].ID, Name: profiles[0].Name, Kind: "mysql", Address: profiles[0].Address},
		{ID: changed.ID, Name: changed.Name, Kind: "mysql", Address: changed.Address},
	}})
	if windows[0].closed || !windows[1].closed || !windows[2].closed || len(state.database.windows) != 1 {
		t.Fatalf("stale windows after reload: same=%v changed=%v deleted=%v open=%d", windows[0].closed, windows[1].closed, windows[2].closed, len(state.database.windows))
	}
}

func TestDatabaseCatalogFiltersKeepOriginalIndexes(t *testing.T) {
	state := &State{}
	state.database.profiles = []databaseProfile{
		{ID: "prod_orders", Name: "Production Orders", Kind: dbclient.MySQL, Address: "10.0.0.1", Groups: []string{"Production"}, Tags: []string{"orders", "core"}},
		{ID: "dev_cache", Name: "Dev Cache", Kind: dbclient.Redis, Address: "127.0.0.1"},
		{ID: "prod_cache", Name: "Prod Cache", Kind: dbclient.Redis, Address: "10.0.0.2", Groups: []string{"Production"}},
	}
	state.database.library.kindFilter = string(dbclient.Redis)
	entries := state.databaseCatalogEntries()
	if len(entries) != 2 || entries[0].index != 1 || entries[1].index != 2 {
		t.Fatalf("kind filter entries = %+v, want indexes 1 and 2", entries)
	}

	state.database.library.kindFilter = "all"
	state.database.library.search = *text.NewEditor("core")
	entries = state.databaseCatalogEntries()
	if len(entries) != 1 || entries[0].index != 0 {
		t.Fatalf("search entries = %+v, want the first profile", entries)
	}
	groups, named := databaseCatalogGroups(entries, "Ungrouped")
	if !named || len(groups) != 1 || groups[0].name != "Production" || len(groups[0].entries) != 1 {
		t.Fatalf("groups = %+v named=%v, want Production", groups, named)
	}

	groups, named = databaseCatalogGroups([]databaseCatalogEntry{
		{index: 0, profile: databaseProfile{}},
		{index: 1, profile: databaseProfile{Groups: []string{"Production"}}},
		{index: 2, profile: databaseProfile{}},
	}, "Ungrouped")
	if !named || len(groups) != 2 || groups[0].name != "Ungrouped" || len(groups[0].entries) != 2 || groups[1].name != "Production" {
		t.Fatalf("groups = %+v named=%v, want Ungrouped then Production", groups, named)
	}
}

func TestDatabaseLabelsTrimDedupeAndBound(t *testing.T) {
	if labels := databaseLabels("  ,  "); labels != nil {
		t.Fatalf("blank labels = %v, want nil", labels)
	}
	labels := databaseLabels(" a, , A, a, b, c, d, e, f, g, h, i ")
	if len(labels) != maxDatabaseLabels {
		t.Fatalf("labels = %v, want %d entries", labels, maxDatabaseLabels)
	}
	if labels[0] != "a" || labels[1] != "A" || labels[2] != "b" {
		t.Fatalf("labels = %v, want trimmed and case-sensitive order", labels)
	}
}
