package workbench

import (
	"context"
	"errors"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/vivaui/viva/text"
	"motty/internal/ai/llm"
	"motty/internal/dbclient"
)

func setDatabaseQueryDraft(w *databaseWindow, draft string, selection text.Range) (string, text.Range, int) {
	w.query.ReplaceRange(text.Range{Start: 0, End: w.query.RuneCount()}, draft)
	w.query.SetSelection(selection)
	return w.query.String(), w.query.Selection(), w.query.Caret()
}

func assertDatabaseQueryDraft(t *testing.T, w *databaseWindow, textValue string, selection text.Range, caret int) {
	t.Helper()
	if got := w.query.String(); got != textValue {
		t.Fatalf("query editor text = %q, want %q", got, textValue)
	}
	if got := w.query.Selection(); got != selection {
		t.Fatalf("query editor selection = %+v, want %+v", got, selection)
	}
	if got := w.query.Caret(); got != caret {
		t.Fatalf("query editor caret = %d, want %d", got, caret)
	}
}

func TestDatabaseRedisDraftSurvivesDataPageOperations(t *testing.T) {
	var statements []string
	client := &sessionDatabaseClient{kind: dbclient.Redis}
	client.query = func(_ context.Context, statement string, _ int) (dbclient.Result, error) {
		statements = append(statements, statement)
		switch {
		case strings.HasPrefix(statement, "SCAN "):
			return dbclient.Result{Columns: []string{"Cursor", "Key"}, Cursor: "0", Rows: [][]string{{"0", "draft-key"}}}, nil
		case strings.HasPrefix(statement, "EVAL "):
			return dbclient.Result{Rows: [][]string{{"string"}, {"-1"}}}, nil
		case strings.HasPrefix(statement, "TYPE "):
			return dbclient.Result{Rows: [][]string{{"string"}}}, nil
		case strings.HasPrefix(statement, "TTL "):
			return dbclient.Result{Rows: [][]string{{"-1"}}}, nil
		case strings.HasPrefix(statement, "GET "):
			return dbclient.Result{Rows: [][]string{{"draft-value"}}}, nil
		default:
			return dbclient.Result{}, errors.New("unexpected query " + statement)
		}
	}
	client.exec = func(_ context.Context, statement string) (dbclient.Result, error) {
		statements = append(statements, statement)
		switch statement {
		case "INFO keyspace":
			return dbclient.Result{Rows: [][]string{{"db0:keys=1,expires=0,avg_ttl=0\ndb2:keys=0"}}}, nil
		case `SET "draft-key" "value" NX`, "SELECT 2":
			return dbclient.Result{Affected: 1}, nil
		default:
			return dbclient.Result{}, errors.New("unexpected exec " + statement)
		}
	}
	w, posted := sessionFixture(t, dbclient.Redis, client)
	w.resetRedisBrowser()
	w.setBrowserTab(databaseBrowserSQL)
	textValue, selection, caret := setDatabaseQueryDraft(w, "GET draft-key", text.Range{Start: 4, End: 9})

	w.loadRedisKeyspace("0", true)
	drainDatabasePosts(t, posted, func() bool { return !w.running })
	if len(w.redisBrowser.rows) != 1 || w.redisBrowser.rows[0][0] != "draft-key" {
		t.Fatalf("keyspace rows = %v", w.redisBrowser.rows)
	}
	assertDatabaseQueryDraft(t, w, textValue, selection, caret)

	w.inspectRedisKey("draft-key")
	drainDatabasePosts(t, posted, func() bool { return !w.running })
	if w.redisBrowser.detailKey != "draft-key" || len(w.redisBrowser.detailResult.Rows) != 1 {
		t.Fatalf("inspected key detail = %q rows=%v", w.redisBrowser.detailKey, w.redisBrowser.detailResult.Rows)
	}
	assertDatabaseQueryDraft(t, w, textValue, selection, caret)

	w.inspectSelectedRedisKey()
	drainDatabasePosts(t, posted, func() bool { return !w.running })
	assertDatabaseQueryDraft(t, w, textValue, selection, caret)

	w.switchRedisDatabase(2)
	drainDatabasePosts(t, posted, func() bool { return !w.running })
	if w.redisBrowser.database != 2 {
		t.Fatalf("redis database = %d, want 2", w.redisBrowser.database)
	}
	assertDatabaseQueryDraft(t, w, textValue, selection, caret)

	w.executeRedisBrowserWrite(databasePendingWrite{statement: `SET "draft-key" "value" NX`, redisBrowser: true})
	drainDatabasePosts(t, posted, func() bool { return !w.running })
	if len(w.redisBrowser.rows) != 1 {
		t.Fatalf("keyspace was not refreshed after write: rows=%v", w.redisBrowser.rows)
	}
	assertDatabaseQueryDraft(t, w, textValue, selection, caret)

	w.setBrowserTab(databaseBrowserSQL)
	assertDatabaseQueryDraft(t, w, textValue, selection, caret)
	joined := strings.Join(statements, "\n")
	for _, want := range []string{"SCAN ", "TYPE ", "SELECT 2", `SET "draft-key" "value" NX`} {
		if !strings.Contains(joined, want) {
			t.Fatalf("data page operation %q did not run: %v", want, statements)
		}
	}
}

func newDraftIsolationMySQLClient() *sessionDatabaseClient {
	client := &sessionDatabaseClient{kind: dbclient.MySQL}
	client.query = func(_ context.Context, statement string, _ int) (dbclient.Result, error) {
		switch {
		case strings.HasPrefix(statement, "SELECT COUNT(*) FROM `app`.`users`"):
			return dbclient.Result{Columns: []string{"count"}, Rows: [][]string{{"1"}}}, nil
		case strings.HasPrefix(statement, "SELECT * FROM `app`.`users`"):
			return dbclient.Result{Columns: []string{"id", "name"}, Rows: [][]string{{"1", "Ada"}}}, nil
		case strings.HasPrefix(statement, "SHOW INDEX FROM `app`.`users`"):
			return structureIndexesResult([]string{"PRIMARY", "0", "1", "id", "NULL", "BTREE", ""}), nil
		case strings.HasPrefix(statement, "SHOW FULL COLUMNS FROM `app`.`users`"):
			return structureColumnsResult([]string{"id", "int", "NO", "PRI", "NULL", "", ""}), nil
		case strings.HasPrefix(statement, "SHOW CREATE TABLE `app`.`users`"):
			return dbclient.Result{Columns: []string{"Table", "Create Table"}, Rows: [][]string{{"users", "CREATE TABLE users (id int)"}}}, nil
		case strings.HasPrefix(statement, "SHOW TABLES FROM `app`"):
			return dbclient.Result{Columns: []string{"Tables_in_app"}, Rows: [][]string{{"users"}}}, nil
		default:
			return dbclient.Result{}, errors.New("unexpected query " + statement)
		}
	}
	return client
}

func TestDatabaseQueryDraftSurvivesDataAndStructureLoads(t *testing.T) {
	client := newDraftIsolationMySQLClient()
	w, posted := sessionFixture(t, dbclient.MySQL, client)
	w.profile.Database = "app"
	w.setBrowserTab(databaseBrowserSQL)
	textValue, selection, caret := setDatabaseQueryDraft(w, "SELECT 42;", text.Range{Start: 2, End: 6})

	w.setBrowserTab(databaseBrowserData)
	w.dataPage.browseDatabase, w.dataPage.browseTable = "app", "users"
	w.browseDatabase, w.browseTable = "app", "users"
	w.browseMySQLData(true)
	drainDatabasePosts(t, posted, func() bool { return !w.dataRunning })
	if len(w.result.Rows) != 1 {
		t.Fatalf("data page was not refreshed: %v", w.result.Rows)
	}
	assertDatabaseQueryDraft(t, w, textValue, selection, caret)

	w.schemaMode, w.schemaKind = true, "mysql-databases"
	w.result = dbclient.Result{Columns: []string{"Database"}, Rows: [][]string{{"app"}}}
	w.resultColumns = []string{"Database"}
	w.table.Select(0)
	w.runSelectedObject()
	drainDatabasePosts(t, posted, func() bool { return !w.dataRunning })
	assertDatabaseQueryDraft(t, w, textValue, selection, caret)

	w.showMySQLStructure("app", "users")
	drainDatabasePosts(t, posted, func() bool { return !w.structureRunning && w.structureCompleted })
	if len(w.structureFieldRows) != 1 || w.structureFieldRows[0][0] != "id" {
		t.Fatalf("structure was not loaded: %v", w.structureFieldRows)
	}
	assertDatabaseQueryDraft(t, w, textValue, selection, caret)
}

func TestDatabaseQueryCompletionStateSurvivesDataAndStructureLoads(t *testing.T) {
	client := newDraftIsolationMySQLClient()
	w, posted := sessionFixture(t, dbclient.MySQL, client)
	w.profile.Database = "app"
	w.schemaTables["app"] = []string{"users"}
	w.schemaColumns = map[string][]string{"app\x00users": {"id", "name"}}
	w.setBrowserTab(databaseBrowserSQL)
	w.browseDatabase, w.browseTable = "app", "users"
	w.query.ReplaceRange(text.Range{Start: 0, End: w.query.RuneCount()}, "SELECT na")
	end := w.query.RuneCount()
	w.query.SetSelection(text.Range{Start: end, End: end})
	w.updateSQLCompletion(true)
	if !w.sqlCompletion.open || len(w.sqlCompletion.candidates) == 0 {
		t.Fatalf("completion was not opened: %+v", w.sqlCompletion)
	}
	want := w.sqlCompletion
	want.candidates = slices.Clone(w.sqlCompletion.candidates)
	assertCompletion := func(stage string) {
		t.Helper()
		if !reflect.DeepEqual(w.sqlCompletion, want) {
			t.Fatalf("%s changed completion state: got %+v want %+v", stage, w.sqlCompletion, want)
		}
	}

	w.setBrowserTab(databaseBrowserData)
	w.dataPage.browseDatabase, w.dataPage.browseTable = "app", "users"
	w.browseDatabase, w.browseTable = "app", "users"
	w.browseMySQLData(true)
	drainDatabasePosts(t, posted, func() bool { return !w.dataRunning })
	assertCompletion("data refresh")

	w.showMySQLStructure("app", "users")
	drainDatabasePosts(t, posted, func() bool { return !w.structureRunning && w.structureCompleted })
	assertCompletion("structure load")

	w.setBrowserTab(databaseBrowserSQL)
	assertCompletion("returning to query")
	if w.sqlCompletion.text != "SELECT na" || w.sqlCompletion.caret != end {
		t.Fatalf("completion text/caret = %q/%d", w.sqlCompletion.text, w.sqlCompletion.caret)
	}
}

func TestDatabaseGeneratedSQLAppendsToExistingQueryDraft(t *testing.T) {
	t.Run("designer", func(t *testing.T) {
		w := newDesignerTestWindow()
		w.designer.fields[1].comment = "display name"
		statement, err := w.tableDesignerSQL()
		if err != nil {
			t.Fatalf("designer SQL: %v", err)
		}
		w.query.ReplaceRange(text.Range{Start: 0, End: w.query.RuneCount()}, "SELECT 1;")
		w.generateDesignerSQL()
		if got := w.query.String(); got != "SELECT 1;\n\n"+statement {
			t.Fatalf("designer query editor = %q, want draft followed by generated SQL", got)
		}
	})

	t.Run("duplicate", func(t *testing.T) {
		w := newDesignerTestWindow()
		w.openDuplicateTable()
		w.duplicate.name = "users_archive"
		statement, err := w.duplicateTableSQL()
		if err != nil {
			t.Fatalf("duplicate SQL: %v", err)
		}
		w.query.ReplaceRange(text.Range{Start: 0, End: w.query.RuneCount()}, "SELECT 1;")
		w.generateDuplicateSQL()
		if got := w.query.String(); got != "SELECT 1;\n\n"+statement {
			t.Fatalf("duplicate query editor = %q, want draft followed by generated SQL", got)
		}
	})

	t.Run("ai", func(t *testing.T) {
		model := newControlledAISQLModel()
		w, _, posted := aiSQLFixture(t, model)
		w.query.ReplaceRange(text.Range{Start: 0, End: w.query.RuneCount()}, "SELECT 1;")
		w.openAISQL()
		w.aiSQL.prompt.Insert("list users")
		w.generateAISQL()
		events, ctx := model.waitStream(t, 0)
		events <- llm.Event{Kind: llm.EventText, Text: "SELECT 2"}
		events <- llm.Event{Kind: llm.EventDone}
		close(events)
		drainDatabasePosts(t, posted, func() bool {
			return w.query.String() == "SELECT 1;\n\nSELECT 2" && !w.aiSQL.open && !w.aiSQL.running && ctx.Err() != nil
		})
	})
}
