package workbench

import (
	"context"
	"errors"
	"testing"

	"motty/internal/dbclient"
)

func pendingConfirmationEmpty(w *databaseWindow) bool {
	return !w.confirmQuery && w.pendingQuery == "" && w.pendingWrite == nil && w.pendingBatch == nil &&
		w.confirmTitle == "" && w.confirmMessage == "" && w.confirmClient == nil &&
		w.confirmGeneration == 0 && w.confirmSerial == 0
}

func TestDatabaseReconnectClearsPendingConfirmationWithNotice(t *testing.T) {
	options := testOptions(t)
	posted := make(chan func(), 16)
	options.Post = func(run func()) { posted <- run }
	state := newTestState(t, options)
	w := databaseTabFixture(t, state, 1, "confirm-reconnect", "app")
	oldClient := &fakeDatabaseClient{kind: dbclient.MySQL}
	w.client = oldClient
	w.run("DELETE FROM users")
	if !w.confirmQuery || w.pendingQuery != "DELETE FROM users" || w.pendingConfirmationCurrent() != true {
		t.Fatalf("confirmation did not open: %+v", w)
	}
	generation := w.generation
	originalConnect := connectDatabaseClient
	connectDatabaseClient = func(context.Context, dbclient.Config) (databaseClient, error) {
		return nil, errors.New("offline")
	}
	defer func() { connectDatabaseClient = originalConnect }()
	w.connect()
	if w.confirmQuery || w.pendingQuery != "" || w.pendingWrite != nil || w.pendingBatch != nil ||
		w.confirmTitle != "" || w.confirmMessage != "" || w.confirmClient != nil || w.confirmGeneration != 0 || w.confirmSerial != 0 {
		t.Fatalf("reconnect left confirmation state: %+v", w)
	}
	if w.generation == generation || !oldClient.closed {
		t.Fatalf("reconnect did not rotate connection: generation=%d closed=%v", w.generation, oldClient.closed)
	}
	if w.actionError != state.messages.Database.ConfirmationStale {
		t.Fatalf("reconnect interruption = %q, want %q", w.actionError, state.messages.Database.ConfirmationStale)
	}
	drainDatabasePosts(t, posted, func() bool { return !w.clientStarting && !w.connecting })
	if len(oldClient.execs) != 0 {
		t.Fatalf("reconnect executed stale write: %v", oldClient.execs)
	}
}

func TestDatabaseConfirmationRejectsChangedConnection(t *testing.T) {
	state := newTestState(t, testOptions(t))
	w := databaseTabFixture(t, state, 2, "confirm-stale", "app")
	client := &fakeDatabaseClient{kind: dbclient.MySQL}
	w.client = client
	w.confirmWrite("Write", "Apply update", "UPDATE users SET name = ?", []any{"Grace"}, true, true, "", false)
	pending := *w.pendingWrite
	w.generation++
	w.act(hitDatabaseWindowConfirm)
	if !pendingConfirmationEmpty(w) || w.actionError != state.messages.Database.ConfirmationStale || len(client.execs) != 0 {
		t.Fatalf("stale generation confirmation executed: confirm=%v error=%q execs=%v", w.confirmQuery, w.actionError, client.execs)
	}
	if w.executePendingWrite(pending) || len(client.execs) != 0 {
		t.Fatalf("stale pending write accepted: %v", client.execs)
	}

	replacement := &fakeDatabaseClient{kind: dbclient.MySQL}
	w.client = replacement
	if w.executePendingWrite(pending) || len(replacement.execs) != 0 {
		t.Fatalf("pending write ran on replacement client: %v", replacement.execs)
	}
}

func TestDatabaseSQLBatchConfirmationClearsOnCancelAndRejectsStale(t *testing.T) {
	client := &sqlBatchDatabaseClient{kind: dbclient.MySQL}
	w, posted := sqlBatchFixture(t, client)
	w.startSQLBatch([]string{"UPDATE t SET n=1"})
	drainDatabasePosts(t, posted, func() bool { return w.confirmQuery })
	if w.pendingBatch == nil || !w.pendingConfirmationCurrent() {
		t.Fatalf("SQL batch confirmation was not bound: %+v", w)
	}
	w.act(hitDatabaseWindowCancel)
	if !pendingConfirmationEmpty(w) || w.sqlBatch == nil || !w.sqlBatch.finished || !w.sqlBatch.canceled || len(client.execs) != 0 {
		t.Fatalf("SQL batch cancel left state: confirm=%+v batch=%+v execs=%v", w, w.sqlBatch, client.execs)
	}

	client = &sqlBatchDatabaseClient{kind: dbclient.MySQL}
	w, posted = sqlBatchFixture(t, client)
	w.startSQLBatch([]string{"UPDATE t SET n=2"})
	drainDatabasePosts(t, posted, func() bool { return w.confirmQuery })
	w.generation++
	w.act(hitDatabaseWindowConfirm)
	if !pendingConfirmationEmpty(w) || w.actionError != w.owner.messages.Database.ConfirmationStale || len(client.execs) != 0 {
		t.Fatalf("stale SQL batch confirmation executed: confirm=%v error=%q execs=%v", w.confirmQuery, w.actionError, client.execs)
	}
}

func TestDatabaseCloseClearsPendingConfirmation(t *testing.T) {
	state := newTestState(t, testOptions(t))
	w := databaseTabFixture(t, state, 3, "confirm-close", "app")
	w.confirmWrite("Write", "Apply update", "UPDATE users SET name = ?", []any{"Grace"}, true, true, "", false)
	w.dispose()
	if !pendingConfirmationEmpty(w) {
		t.Fatalf("close left confirmation state: %+v", w)
	}
}
