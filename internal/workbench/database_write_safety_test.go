package workbench

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/vivaui/viva/text"
	"motty/internal/dbclient"
)

func TestDatabaseMySQLKeyColumnsSelectsSafeKeys(t *testing.T) {
	indexes := func(columns []string, rows ...[]string) dbclient.Result {
		return dbclient.Result{Columns: columns, Rows: rows}
	}
	columns := []string{"tenant", "id", "email"}
	primary := indexes(
		[]string{"Key_name", "Non_unique", "Seq_in_index", "Column_name", "Null"},
		[]string{"email_unique", "0", "1", "email", ""},
		[]string{"PRIMARY", "0", "2", "id", ""},
		[]string{"PRIMARY", "0", "1", "tenant", ""},
	)
	if got := databaseMySQLKeyColumns(columns, primary); !reflect.DeepEqual(got, []string{"tenant", "id"}) {
		t.Fatalf("primary key = %v, want [tenant id]", got)
	}

	unique := indexes(
		[]string{"Key_name", "Non_unique", "Seq_in_index", "Column_name", "Null"},
		[]string{"nullable_email", "0", "1", "email", "YES"},
		[]string{"tenant_email", "0", "1", "tenant", ""},
		[]string{"tenant_email", "0", "2", "email", ""},
	)
	if got := databaseMySQLKeyColumns(columns, unique); !reflect.DeepEqual(got, []string{"tenant", "email"}) {
		t.Fatalf("unique key = %v, want [tenant email]", got)
	}
	unique.Rows[2][4] = "YES"
	if got := databaseMySQLKeyColumns(columns, unique); len(got) != 0 {
		t.Fatalf("nullable unique key = %v, want none", got)
	}

	missingColumn := indexes(
		[]string{"Key_name", "Non_unique", "Seq_in_index", "Column_name", "Null"},
		[]string{"PRIMARY", "0", "1", "hidden", ""},
	)
	if got := databaseMySQLKeyColumns(columns, missingColumn); len(got) != 0 {
		t.Fatalf("key outside loaded columns = %v, want none", got)
	}
	truncated := primary
	truncated.Truncated = true
	if got := databaseMySQLKeyColumns(columns, truncated); len(got) != 0 {
		t.Fatalf("truncated index metadata = %v, want none", got)
	}
}

func TestDatabaseRowWritesUseKeyColumnsAndBlockDuplicates(t *testing.T) {
	result := dbclient.Result{
		Columns:    []string{"id", "name"},
		Rows:       [][]string{{"1", "Ada"}, {"2", "Ada"}},
		Nulls:      [][]bool{{false, false}, {false, false}},
		MatchRows:  [][]any{{int64(1), "Ada"}, {int64(2), "Ada"}},
		KeyColumns: []string{"id"},
	}
	fields := []databaseEditField{
		{column: "id", value: *text.NewEditor("1")},
		{column: "name", value: *text.NewEditor("Grace")},
	}
	statement, args, changed, err := databaseUpdateStatement("`app`.`users`", result, 0, fields, -1)
	if err != nil || !changed || statement != "UPDATE `app`.`users` SET `name` = ? WHERE `id` <=> ?" || !reflect.DeepEqual(args, []any{"Grace", int64(1)}) {
		t.Fatalf("keyed update = %q %#v %v %v", statement, args, changed, err)
	}
	statement, args, err = databaseDeleteStatement("`app`.`users`", result, 1)
	if err != nil || statement != "DELETE FROM `app`.`users` WHERE `id` <=> ?" || !reflect.DeepEqual(args, []any{int64(2)}) {
		t.Fatalf("keyed delete = %q %#v %v", statement, args, err)
	}

	duplicate := dbclient.Result{
		Columns: []string{"id", "name"},
		Rows:    [][]string{{"1", "Ada"}, {"1", "Ada"}},
		Nulls:   [][]bool{{false, false}, {false, false}},
	}
	if _, _, _, err := databaseUpdateStatement("`app`.`users`", duplicate, 0, fields, -1); !errors.Is(err, errDatabaseRowNotUnique) {
		t.Fatalf("duplicate update error = %v", err)
	}
	if _, _, err := databaseDeleteStatement("`app`.`users`", duplicate, 0); !errors.Is(err, errDatabaseRowNotUnique) {
		t.Fatalf("duplicate delete error = %v", err)
	}
	plan, err := databaseBuildBatchPlan("`app`.`users`", duplicate, []int{0}, databaseBatchModeDelete, "", nil, "", "", false, false)
	if !errors.Is(err, errDatabaseRowNotUnique) || plan.conflicts != 1 || len(plan.operations) != 0 {
		t.Fatalf("duplicate batch plan = %+v, error=%v", plan, err)
	}
}

func TestDatabaseRowWriteAffectedRowsValidation(t *testing.T) {
	options := testOptions(t)
	posted := make(chan func(), 16)
	options.Post = func(run func()) { posted <- run }
	options.Invalidate = func() {}
	state := newTestState(t, options)
	window := databaseTabFixture(t, state, 940, "Local", "app")
	window.browseDatabase, window.browseTable = "app", "users"
	window.resultColumns = []string{"id"}
	client := &fakeDatabaseClient{kind: dbclient.MySQL, result: dbclient.Result{Affected: 2}}
	window.client = client
	window.confirmWrite("Write", "Update", "UPDATE `app`.`users` SET `name` = ? WHERE `id` = ?", []any{"Ada", "1"}, true, true, "", false)
	pending := *window.pendingWrite
	if !window.executePendingWrite(pending) {
		t.Fatal("confirmed write was not accepted")
	}
	drainDatabasePosts(t, posted, func() bool { return !window.running && window.resultError != "" })
	if want := fmt.Sprintf(state.messages.Database.WriteMultipleRowsFmt, 2); window.resultError != want {
		t.Fatalf("multi-row write error = %q, want %q", window.resultError, want)
	}
	if len(client.queries) != 0 {
		t.Fatalf("failed multi-row write refreshed: %q", client.queries)
	}

	window2 := databaseTabFixture(t, state, 941, "Local", "app")
	window2.browseDatabase, window2.browseTable = "app", "users"
	window2.resultColumns = []string{"id"}
	batchClient := &synchronizedDatabaseClient{kind: dbclient.MySQL}
	batchClient.execParams = func(context.Context, string, ...any) (dbclient.Result, error) {
		return dbclient.Result{Affected: 2}, nil
	}
	batchClient.query = func(context.Context, string) (dbclient.Result, error) {
		return dbclient.Result{}, errors.New("unexpected refresh")
	}
	window2.client = batchClient
	plan, err := databaseBuildBatchPlan("`app`.`users`", databaseBatchTestResult(), []int{0, 1}, databaseBatchModeDelete, "", nil, "", "", false, false)
	if err != nil {
		t.Fatal(err)
	}
	window2.executeDatabaseBatch(databasePendingWrite{batch: &plan})
	drainDatabasePosts(t, posted, func() bool { return !window2.running && window2.resultError != "" })
	wantReason := fmt.Sprintf(state.messages.Database.WriteMultipleRowsFmt, 2)
	if !strings.Contains(window2.resultError, fmt.Sprintf(state.messages.Database.BatchRollbackFmt, fmt.Sprintf(state.messages.Database.BatchRowFmt, 1), wantReason)) {
		t.Fatalf("multi-row batch error = %q", window2.resultError)
	}
	if len(batchClient.statements()) != 0 {
		t.Fatalf("failed multi-row batch refreshed: %q", batchClient.statements())
	}
}

func TestDatabaseBrowseKeyMetadataTargetsWritesAndBlocksDuplicates(t *testing.T) {
	options := testOptions(t)
	posted := make(chan func(), 16)
	options.Post = func(run func()) { posted <- run }
	options.Invalidate = func() {}
	state := newTestState(t, options)
	window := databaseTabFixture(t, state, 942, "Local", "app")
	window.browseDatabase, window.browseTable = "app", "users"
	window.resultColumns = []string{"id", "name"}
	client := &synchronizedDatabaseClient{kind: dbclient.MySQL}
	client.query = func(_ context.Context, statement string) (dbclient.Result, error) {
		switch statement {
		case "SELECT COUNT(*) FROM `app`.`users`":
			return dbclient.Result{Columns: []string{"count"}, Rows: [][]string{{"2"}}}, nil
		case "SELECT * FROM `app`.`users` LIMIT 51 OFFSET 0":
			return dbclient.Result{Columns: []string{"id", "name"}, Rows: [][]string{{"1", "Ada"}, {"2", "Ada"}}}, nil
		case "SHOW INDEX FROM `app`.`users`":
			return dbclient.Result{
				Columns: []string{"Key_name", "Non_unique", "Seq_in_index", "Column_name", "Null"},
				Rows:    [][]string{{"PRIMARY", "0", "1", "id", ""}},
			}, nil
		default:
			return dbclient.Result{}, errors.New("unexpected query: " + statement)
		}
	}
	window.client = client
	window.browseMySQLData(false)
	drainDatabasePosts(t, posted, func() bool { return !window.running && len(window.result.Rows) == 2 })
	if !reflect.DeepEqual(window.result.KeyColumns, []string{"id"}) {
		t.Fatalf("browse key columns = %v, want [id]", window.result.KeyColumns)
	}
	window.table.Select(0)
	window.openResultEditor()
	window.editFields[1].value.ReplaceRange(gfxTextRange(&window.editFields[1].value), "Grace")
	window.submitRowEditor()
	if !window.confirmQuery || window.pendingWrite == nil {
		t.Fatalf("keyed edit did not ask confirmation: %+v", window)
	}
	if window.pendingWrite.statement != "UPDATE `app`.`users` SET `name` = ? WHERE `id` <=> ?" ||
		!reflect.DeepEqual(window.pendingWrite.args, []any{"Grace", "1"}) {
		t.Fatalf("keyed edit statement=%q args=%#v", window.pendingWrite.statement, window.pendingWrite.args)
	}
	if !strings.Contains(window.confirmMessage, fmt.Sprintf(state.messages.Database.WriteExpectedRowsFmt, 1)) {
		t.Fatalf("edit confirmation missing expected rows: %q", window.confirmMessage)
	}
	window.act(hitDatabaseWindowCancel)

	duplicate := databaseTabFixture(t, state, 943, "Local", "app")
	duplicate.browseDatabase, duplicate.browseTable = "app", "users"
	duplicate.resultColumns = []string{"id", "name"}
	duplicateClient := &synchronizedDatabaseClient{kind: dbclient.MySQL}
	duplicateClient.query = func(_ context.Context, statement string) (dbclient.Result, error) {
		switch statement {
		case "SELECT COUNT(*) FROM `app`.`users`":
			return dbclient.Result{Columns: []string{"count"}, Rows: [][]string{{"2"}}}, nil
		case "SELECT * FROM `app`.`users` LIMIT 51 OFFSET 0":
			return dbclient.Result{Columns: []string{"id", "name"}, Rows: [][]string{{"1", "Ada"}, {"1", "Ada"}}}, nil
		case "SHOW INDEX FROM `app`.`users`":
			return dbclient.Result{}, nil
		default:
			return dbclient.Result{}, errors.New("unexpected query: " + statement)
		}
	}
	duplicate.client = duplicateClient
	duplicate.browseMySQLData(false)
	drainDatabasePosts(t, posted, func() bool { return !duplicate.running && len(duplicate.result.Rows) == 2 })
	duplicate.table.Select(0)
	duplicate.deleteSelectedResult()
	if duplicate.confirmQuery || duplicate.actionError != state.messages.Database.RowNotUnique {
		t.Fatalf("duplicate delete was not blocked: confirm=%v error=%q", duplicate.confirmQuery, duplicate.actionError)
	}
	duplicate.openResultEditor()
	duplicate.editFields[1].value.ReplaceRange(gfxTextRange(&duplicate.editFields[1].value), "Grace")
	duplicate.submitRowEditor()
	if duplicate.confirmQuery || duplicate.editError != state.messages.Database.RowNotUnique {
		t.Fatalf("duplicate edit was not blocked: confirm=%v editError=%q", duplicate.confirmQuery, duplicate.editError)
	}
}
