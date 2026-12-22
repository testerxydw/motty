package workbench

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"motty/internal/dbclient"
)

type redisSessionDatabaseClient struct {
	mu         sync.Mutex
	db         int
	failSelect bool
	selects    []int
	queries    []string
	execs      []string
}

func (client *redisSessionDatabaseClient) Query(_ context.Context, statement string, _ int) (dbclient.Result, error) {
	client.mu.Lock()
	client.queries = append(client.queries, statement)
	db := client.db
	client.mu.Unlock()
	switch {
	case strings.HasPrefix(statement, "SCAN "):
		return dbclient.Result{Columns: []string{"Cursor", "Key"}, Cursor: "0", Rows: [][]string{{"0", fmt.Sprintf("db%d:key", db)}}}, nil
	case strings.HasPrefix(statement, "EVAL "):
		return dbclient.Result{Rows: [][]string{{"string"}, {"-1"}}}, nil
	default:
		return dbclient.Result{}, fmt.Errorf("unexpected Redis query %q", statement)
	}
}

func (client *redisSessionDatabaseClient) Exec(_ context.Context, statement string) (dbclient.Result, error) {
	client.mu.Lock()
	client.execs = append(client.execs, statement)
	db := client.db
	client.mu.Unlock()
	if statement == "INFO keyspace" {
		return dbclient.Result{Columns: []string{"Value"}, Rows: [][]string{{fmt.Sprintf("# Keyspace\r\ndb%d:keys=1\r\n", db)}}}, nil
	}
	return dbclient.Result{}, fmt.Errorf("unexpected Redis exec %q", statement)
}

func (client *redisSessionDatabaseClient) SelectRedisDatabase(_ context.Context, database int) error {
	client.mu.Lock()
	defer client.mu.Unlock()
	if client.failSelect {
		return errors.New("DB index is out of range")
	}
	client.db = database
	client.selects = append(client.selects, database)
	return nil
}

func (client *redisSessionDatabaseClient) RedisDatabase() int {
	client.mu.Lock()
	defer client.mu.Unlock()
	return client.db
}

func (client *redisSessionDatabaseClient) ExecParams(context.Context, string, ...any) (dbclient.Result, error) {
	return dbclient.Result{}, errors.New("unexpected parameterized write")
}

func (client *redisSessionDatabaseClient) ExecTransaction(context.Context, []dbclient.Statement, func(int, dbclient.Result) error) ([]dbclient.Result, error) {
	return nil, errors.New("unexpected transaction")
}

func (client *redisSessionDatabaseClient) Close() error        { return nil }
func (client *redisSessionDatabaseClient) Kind() dbclient.Kind { return dbclient.Redis }

func (client *redisSessionDatabaseClient) state() (int, []string, []string, []int) {
	client.mu.Lock()
	defer client.mu.Unlock()
	return client.db, append([]string(nil), client.queries...), append([]string(nil), client.execs...), append([]int(nil), client.selects...)
}

func (client *redisSessionDatabaseClient) setDB(database int) {
	client.mu.Lock()
	client.db = database
	client.mu.Unlock()
}

func (client *redisSessionDatabaseClient) setFailSelect(fail bool) {
	client.mu.Lock()
	client.failSelect = fail
	client.mu.Unlock()
}

func TestDatabaseRedisSessionCommandsBlockedInConsole(t *testing.T) {
	client := &fakeDatabaseClient{kind: dbclient.Redis}
	w, posted := sessionFixture(t, dbclient.Redis, client)
	w.resetRedisBrowser()
	messages := w.owner.messages.Database
	tests := []struct {
		statement string
		want      string
	}{
		{"SELECT 2", messages.RedisSelectBlocked},
		{"  select 2  ", messages.RedisSelectBlocked},
		{"AUTH user pass", messages.RedisSessionBlocked},
		{"HELLO 3", messages.RedisSessionBlocked},
		{"QUIT", messages.RedisSessionBlocked},
	}
	for _, test := range tests {
		w.actionError = ""
		w.setQuery(test.statement)
		w.runEditorQuery()
		if w.actionError != test.want {
			t.Fatalf("statement %q action error = %q, want %q", test.statement, w.actionError, test.want)
		}
		if w.running || w.confirmQuery || w.pendingWrite != nil || len(client.queries) != 0 || len(client.execs) != 0 || len(w.owner.database.history) != 0 {
			t.Fatalf("statement %q reached execution: running=%v confirm=%v queries=%v execs=%v history=%d",
				test.statement, w.running, w.confirmQuery, client.queries, client.execs, len(w.owner.database.history))
		}
	}
	w.profile.ReadOnly = true
	w.actionError = ""
	w.run("SELECT 2")
	if w.actionError != messages.RedisSelectBlocked {
		t.Fatalf("read-only session action error = %q, want %q", w.actionError, messages.RedisSelectBlocked)
	}
	w.actionError = ""
	w.executeWithCompletion("SELECT 2", false, runDatabaseCommand, true, nil)
	if w.actionError != messages.RedisSelectBlocked || w.running || len(client.queries) != 0 || len(client.execs) != 0 {
		t.Fatalf("direct session execution was not blocked: error=%q running=%v queries=%v execs=%v", w.actionError, w.running, client.queries, client.execs)
	}
	w.owner.recordDatabaseHistory(w.profile.ID, w.profile.Kind, "SELECT 2", true, time.Now())
	w.openQueryLibrary()
	w.library.history = true
	w.syncDatabaseLibraryChoices()
	rows := w.databaseLibraryRows()
	if len(rows) == 0 {
		t.Fatal("history row was not available for replay")
	}
	w.library.selected = rows[0].ID
	w.actLibrary(hitDatabaseWindowLibraryLoad)
	if w.query.String() != "SELECT 2" || len(client.queries) != 0 || len(client.execs) != 0 {
		t.Fatalf("history replay executed instead of loading the draft: draft=%q queries=%v execs=%v", w.query.String(), client.queries, client.execs)
	}
	w.actionError = ""
	w.runEditorQuery()
	if w.actionError != messages.RedisSelectBlocked || w.running || len(client.queries) != 0 || len(client.execs) != 0 {
		t.Fatalf("replayed session command was not blocked: error=%q running=%v queries=%v execs=%v", w.actionError, w.running, client.queries, client.execs)
	}
	_ = posted
}

func TestDatabaseRedisBatchBlocksSessionCommands(t *testing.T) {
	for _, test := range []struct {
		name      string
		statement string
		want      string
	}{
		{"select", "SELECT 2", "select"},
		{"auth", "AUTH user pass", "session"},
		{"hello", "HELLO 3", "session"},
		{"quit", "QUIT", "session"},
	} {
		t.Run(test.name, func(t *testing.T) {
			client := &fakeDatabaseClient{kind: dbclient.Redis}
			client.onQuery = func(string) dbclient.Result {
				return dbclient.Result{Columns: []string{"Value"}, Rows: [][]string{{"ok"}}}
			}
			w, posted := sessionFixture(t, dbclient.Redis, client)
			w.resetRedisBrowser()
			w.startSQLBatch([]string{"GET first", test.statement, "GET last"})
			drainDatabasePosts(t, posted, func() bool { return w.sqlBatch != nil && w.sqlBatch.finished })
			if !reflect.DeepEqual(client.queries, []string{"GET first"}) || len(client.execs) != 0 {
				t.Fatalf("batch reached client: queries=%v execs=%v", client.queries, client.execs)
			}
			if got := sqlBatchStates(w.sqlBatch); !reflect.DeepEqual(got, []string{databaseSQLSucceeded, databaseSQLFailed, databaseSQLSkipped}) {
				t.Fatalf("batch states = %v", got)
			}
			want := w.owner.messages.Database.RedisSessionBlocked
			if test.want == "select" {
				want = w.owner.messages.Database.RedisSelectBlocked
			}
			if entry := w.sqlBatch.statements[1]; entry.err != want {
				t.Fatalf("blocked batch entry error = %q, want %q", entry.err, want)
			}
			if len(w.owner.database.history) != 1 {
				t.Fatalf("batch history = %+v; want only the completed read", w.owner.database.history)
			}
		})
	}
}

func TestDatabaseRedisSwitchKeepsDraftAndSyncsState(t *testing.T) {
	client := &redisSessionDatabaseClient{}
	w, posted := sessionFixture(t, dbclient.Redis, client)
	w.resetRedisBrowser()
	w.setQuery("GET draft:key")
	w.loadRedisKeyspace("0", true)
	drainDatabasePosts(t, posted, func() bool {
		return !w.running && len(w.redisBrowser.keys) == 1 && w.redisBrowser.keys[0] == "db0:key"
	})
	w.redisBrowser.detailKey, w.redisBrowser.detailSet = "db0:key", true
	w.redisBrowser.detailResult = dbclient.Result{Columns: []string{"Value"}, Rows: [][]string{{"old"}}}
	w.redisBrowser.detailView, w.redisBrowser.detailJSONRevision = redisViewRaw, 3
	w.redisBrowser.detailCount, w.redisBrowser.detailCountValid = 1, true
	w.redisBrowser.selected, w.redisBrowser.selectedSet = "db0:key", true
	w.redisBrowser.selectedKeys["db0:key"] = true

	w.switchRedisDatabase(2)
	drainDatabasePosts(t, posted, func() bool {
		return !w.running && w.redisBrowser.database == 2 && len(w.redisBrowser.keys) == 1 && w.redisBrowser.keys[0] == "db2:key"
	})
	db, _, execs, selects := client.state()
	if db != 2 || !reflect.DeepEqual(selects, []int{2}) {
		t.Fatalf("switch client state db=%d selects=%v execs=%v", db, selects, execs)
	}
	if w.query.String() != "GET draft:key" {
		t.Fatalf("switch overwrote query draft: %q", w.query.String())
	}
	if w.redisBrowser.detailSet || w.redisBrowser.detailKey != "" || w.redisBrowser.detailCountValid || w.redisBrowser.detailCount != 0 ||
		w.redisBrowser.detailView != 0 || w.redisBrowser.detailJSONRevision != 0 || w.redisBrowser.selectedSet ||
		w.redisBrowser.selected != "" || len(w.redisBrowser.selectedKeys) != 0 {
		t.Fatalf("switch kept stale detail or selection: %+v", w.redisBrowser)
	}
	if w.redisBrowser.keys[0] != "db2:key" || w.schemaRows[2].count != 1 || !w.schemaRows[2].selected || w.schemaRows[0].selected {
		t.Fatalf("switched state keys=%v rows=%+v", w.redisBrowser.keys, w.schemaRows)
	}

	w.switchRedisDatabase(2)
	if len(client.stateSelects()) != 1 || w.running {
		t.Fatalf("same database switch was not a no-op: selects=%v running=%v", client.stateSelects(), w.running)
	}
	client.setDB(0)
	w.switchRedisDatabase(2)
	drainDatabasePosts(t, posted, func() bool {
		return !w.running && w.redisBrowser.database == 2 && len(w.redisBrowser.keys) == 1 && w.redisBrowser.keys[0] == "db2:key"
	})
	if client.RedisDatabase() != 2 || len(client.stateSelects()) != 2 {
		t.Fatalf("mismatched connection was not resynced: db=%d selects=%v", client.RedisDatabase(), client.stateSelects())
	}

	client.setFailSelect(true)
	w.switchRedisDatabase(3)
	drainDatabasePosts(t, posted, func() bool { return !w.running && w.redisBrowser.error != "" })
	if w.redisBrowser.database != 2 || client.RedisDatabase() != 2 || !strings.Contains(w.redisBrowser.error, "out of range") {
		t.Fatalf("failed switch changed state: browser=%d client=%d error=%q", w.redisBrowser.database, client.RedisDatabase(), w.redisBrowser.error)
	}
	if len(client.stateSelects()) != 2 || w.query.String() != "GET draft:key" {
		t.Fatalf("failed switch mutated selects/draft: selects=%v draft=%q", client.stateSelects(), w.query.String())
	}
}

func (client *redisSessionDatabaseClient) stateSelects() []int {
	client.mu.Lock()
	defer client.mu.Unlock()
	return append([]int(nil), client.selects...)
}

func TestDatabaseRedisReadOnlyAllowsControlledDatabaseSwitch(t *testing.T) {
	client := &redisSessionDatabaseClient{db: 1}
	w, posted := sessionFixture(t, dbclient.Redis, client)
	w.profile.ReadOnly = true
	w.resetRedisBrowser()
	w.setQuery("GET draft")
	w.loadRedisKeyspace("0", true)
	drainDatabasePosts(t, posted, func() bool {
		return !w.running && w.redisBrowser.database == 1 && len(w.redisBrowser.keys) == 1 && w.redisBrowser.keys[0] == "db1:key"
	})
	w.switchRedisDatabase(2)
	drainDatabasePosts(t, posted, func() bool {
		return !w.running && w.redisBrowser.database == 2 && len(w.redisBrowser.keys) == 1 && w.redisBrowser.keys[0] == "db2:key"
	})
	if client.RedisDatabase() != 2 || w.actionError != "" || w.query.String() != "GET draft" {
		t.Fatalf("read-only switch failed: db=%d error=%q draft=%q", client.RedisDatabase(), w.actionError, w.query.String())
	}
}

func TestDatabaseRedisReconnectResetsBrowserToProfileDatabase(t *testing.T) {
	state := newTestState(t, testOptions(t))
	posted := make(chan func(), 64)
	state.options.Post = func(run func()) { posted <- run }
	state.options.Invalidate = func() {}
	w := databaseTabFixture(t, state, 1, "redis-reconnect", "1")
	w.profile.Kind = dbclient.Redis
	w.profile.Address = "127.0.0.1:6379"
	w.resetRedisBrowser()
	first := &redisSessionDatabaseClient{db: 1}
	second := &redisSessionDatabaseClient{db: 1}
	clients := []databaseClient{first, second}
	index := 0
	originalConnect := connectDatabaseClient
	connectDatabaseClient = func(context.Context, dbclient.Config) (databaseClient, error) {
		client := clients[index]
		index++
		return client, nil
	}
	defer func() { connectDatabaseClient = originalConnect }()

	w.connect()
	drainDatabasePosts(t, posted, func() bool {
		return w.client == first && !w.running && w.redisBrowser.database == 1 &&
			len(w.redisBrowser.keys) == 1 && w.redisBrowser.keys[0] == "db1:key"
	})
	w.switchRedisDatabase(2)
	drainDatabasePosts(t, posted, func() bool {
		return !w.running && w.redisBrowser.database == 2 &&
			len(w.redisBrowser.keys) == 1 && w.redisBrowser.keys[0] == "db2:key"
	})
	w.connect()
	drainDatabasePosts(t, posted, func() bool {
		return w.client == second && !w.running && w.redisBrowser.database == 1 &&
			len(w.redisBrowser.keys) == 1 && w.redisBrowser.keys[0] == "db1:key"
	})
	if second.RedisDatabase() != 1 || w.redisBrowser.database != 1 || w.schemaRows[1].count != 1 || !w.schemaRows[1].selected || w.schemaRows[2].selected {
		t.Fatalf("reconnect state db=%d browser=%d rows=%+v", second.RedisDatabase(), w.redisBrowser.database, w.schemaRows)
	}
}
