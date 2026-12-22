package workbench

import (
	"context"
	"errors"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"motty/internal/ai/llm"
	"motty/internal/ai/store"
	"motty/internal/dbclient"
)

func TestDatabaseAISQLStatementStripsFences(t *testing.T) {
	cases := map[string]string{
		"```sql\nSELECT 1\n```":     "SELECT 1",
		"SELECT 2":                  "SELECT 2",
		"  ```\nSELECT 3\n```  ":    "SELECT 3",
		"```sql\r\nSELECT 4\r\n```": "SELECT 4",
	}
	for input, want := range cases {
		if got := databaseAISQLStatement(input); got != want {
			t.Fatalf("databaseAISQLStatement(%q) = %q, want %q", input, got, want)
		}
	}
}

type controlledAISQLModel struct {
	mu       sync.Mutex
	streams  []chan llm.Event
	contexts []context.Context
	started  chan int
}

func newControlledAISQLModel() *controlledAISQLModel {
	return &controlledAISQLModel{started: make(chan int, 8)}
}

func (m *controlledAISQLModel) Stream(ctx context.Context, _ llm.Request) (<-chan llm.Event, error) {
	events := make(chan llm.Event, 8)
	m.mu.Lock()
	index := len(m.streams)
	m.streams = append(m.streams, events)
	m.contexts = append(m.contexts, ctx)
	m.mu.Unlock()
	m.started <- index
	return events, nil
}

func (m *controlledAISQLModel) Models(context.Context) ([]llm.ModelInfo, error) {
	return nil, nil
}

func (m *controlledAISQLModel) waitStream(t *testing.T, want int) (chan llm.Event, context.Context) {
	t.Helper()
	deadline := time.NewTimer(3 * time.Second)
	defer deadline.Stop()
	for {
		select {
		case index := <-m.started:
			if index != want {
				t.Fatalf("AI SQL stream started with index %d, want %d", index, want)
			}
			m.mu.Lock()
			events, ctx := m.streams[want], m.contexts[want]
			m.mu.Unlock()
			return events, ctx
		case <-deadline.C:
			t.Fatalf("timed out waiting for AI SQL stream %d", want)
		}
	}
}

func aiSQLFixture(t *testing.T, model llm.Provider) (*databaseWindow, *State, chan func()) {
	t.Helper()
	options := testOptions(t)
	posted := make(chan func(), 64)
	options.Post = func(run func()) { posted <- run }
	options.AIStorePath = filepath.Join(t.TempDir(), "ai.db")
	options.AIProvider = func(store.Provider) llm.Provider { return model }
	state := newTestState(t, options)
	t.Cleanup(state.Close)
	db, err := state.aiStore()
	if err != nil {
		t.Fatal(err)
	}
	if err := db.SaveProvider(store.Provider{ID: "p", Name: "test", Kind: store.KindOpenAI, Enabled: true}); err != nil {
		t.Fatal(err)
	}
	if err := db.SetDefaultModel("p", "m"); err != nil {
		t.Fatal(err)
	}
	state.reloadAI()
	w := databaseTabFixture(t, state, 21, "ai-sql", "app")
	w.client = &fakeDatabaseClient{kind: dbclient.MySQL}
	return w, state, posted
}

func runDatabasePost(t *testing.T, posted <-chan func()) {
	t.Helper()
	select {
	case run := <-posted:
		run()
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for database post")
	}
}

func TestDatabaseAISQLGenerationCanceledByReconnect(t *testing.T) {
	model := newControlledAISQLModel()
	w, state, posted := aiSQLFixture(t, model)
	w.openAISQL()
	if !w.aiSQL.open {
		t.Fatal("AI SQL dialog did not open")
	}
	w.aiSQL.prompt.Insert("list users")
	w.generateAISQL()
	events, ctx := model.waitStream(t, 0)
	if !w.aiSQL.running || w.aiSQL.cancel == nil {
		t.Fatalf("AI SQL generation did not start: %+v", w.aiSQL)
	}
	generation := w.generation
	originalConnect := connectDatabaseClient
	connectDatabaseClient = func(context.Context, dbclient.Config) (databaseClient, error) {
		return nil, errors.New("offline")
	}
	defer func() { connectDatabaseClient = originalConnect }()
	w.connect()
	if w.generation == generation {
		t.Fatal("reconnect did not rotate generation")
	}
	select {
	case <-ctx.Done():
	case <-time.After(3 * time.Second):
		t.Fatal("reconnect did not cancel the AI SQL request")
	}
	if !w.aiSQL.open || w.aiSQL.running || w.aiSQL.cancel != nil || w.aiSQL.statement != "" {
		t.Fatalf("reconnect left AI SQL generation state: %+v", w.aiSQL)
	}
	if w.aiSQL.error != state.messages.Database.AISQLInterrupted {
		t.Fatalf("AI SQL interruption = %q, want %q", w.aiSQL.error, state.messages.Database.AISQLInterrupted)
	}
	drainDatabasePosts(t, posted, func() bool { return !w.clientStarting && !w.connecting })

	events <- llm.Event{Kind: llm.EventText, Text: "SELECT 1"}
	close(events)
	runDatabasePost(t, posted)
	runDatabasePost(t, posted)
	if w.aiSQL.statement != "" || w.aiSQL.error != state.messages.Database.AISQLInterrupted || w.query.String() != "" {
		t.Fatalf("stale AI SQL result updated state: dialog=%+v query=%q", w.aiSQL, w.query.String())
	}

	w.generateAISQL()
	events, ctx = model.waitStream(t, 1)
	if !w.aiSQL.running || w.aiSQL.cancel == nil {
		t.Fatalf("AI SQL regeneration did not start: %+v", w.aiSQL)
	}
	events <- llm.Event{Kind: llm.EventText, Text: "SELECT 2"}
	events <- llm.Event{Kind: llm.EventDone}
	close(events)
	drainDatabasePosts(t, posted, func() bool {
		return w.query.String() == "SELECT 2" && !w.aiSQL.open && !w.aiSQL.running && ctx.Err() != nil
	})
}

func TestDatabaseAISQLCloseDialogCancelsGeneration(t *testing.T) {
	model := newControlledAISQLModel()
	w, _, posted := aiSQLFixture(t, model)
	w.openAISQL()
	w.aiSQL.prompt.Insert("list orders")
	w.generateAISQL()
	events, ctx := model.waitStream(t, 0)
	w.act(hitDatabaseWindowAISQLClose)
	select {
	case <-ctx.Done():
	case <-time.After(3 * time.Second):
		t.Fatal("closing the dialog did not cancel the AI SQL request")
	}
	if w.aiSQL.open || w.aiSQL.running || w.aiSQL.cancel != nil {
		t.Fatalf("closing the dialog left AI SQL state: %+v", w.aiSQL)
	}
	events <- llm.Event{Kind: llm.EventText, Text: "SELECT stale"}
	close(events)
	runDatabasePost(t, posted)
	runDatabasePost(t, posted)
	if w.aiSQL.open || w.query.String() != "" {
		t.Fatalf("stale AI SQL result reopened dialog or updated query: dialog=%+v query=%q", w.aiSQL, w.query.String())
	}
}

func TestDatabaseCloseCancelsAISQLGeneration(t *testing.T) {
	model := newControlledAISQLModel()
	w, _, _ := aiSQLFixture(t, model)
	w.openAISQL()
	w.aiSQL.prompt.Insert("list tables")
	w.generateAISQL()
	events, ctx := model.waitStream(t, 0)
	w.dispose()
	select {
	case <-ctx.Done():
	case <-time.After(3 * time.Second):
		t.Fatal("closing the window did not cancel the AI SQL request")
	}
	if w.aiSQL.open || w.aiSQL.running || w.aiSQL.cancel != nil {
		t.Fatalf("closing the window left AI SQL state: %+v", w.aiSQL)
	}
	close(events)
}
