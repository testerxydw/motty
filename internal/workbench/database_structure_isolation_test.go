package workbench

import (
	"context"
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/vivaui/viva/gfx"
	"motty/internal/dbclient"
)

func TestDatabaseStructurePageIgnoresQuerySelectionWhenDataHasNoTarget(t *testing.T) {
	options := testOptions(t)
	posted := make(chan func(), 16)
	options.Post = func(run func()) { posted <- run }
	options.Invalidate = func() {}
	state := newTestState(t, options)
	window := databaseTabFixture(t, state, 940, "Local", "app")
	client := &synchronizedDatabaseClient{kind: dbclient.MySQL}
	client.query = func(_ context.Context, statement string) (dbclient.Result, error) {
		return dbclient.Result{}, fmt.Errorf("unexpected query %q", statement)
	}
	window.client = client
	window.setBrowserTab(databaseBrowserSQL)
	window.result = dbclient.Result{Columns: []string{"Tables"}, Rows: [][]string{{"query_table"}}}
	window.resultColumns = []string{"Tables"}
	window.schemaMode, window.schemaKind, window.schemaDatabase = true, "mysql-tables", "app"
	window.resultSelection.Add(0)
	window.table.Select(0)

	window.setBrowserTab(databaseBrowserStructure)
	if len(client.statements()) != 0 {
		t.Fatalf("structure page queried query selection: %q", client.statements())
	}
	if window.structureTable != "" || window.structureRunning || window.structureCompleted {
		t.Fatalf("structure target = %q running=%t completed=%t", window.structureTable, window.structureRunning, window.structureCompleted)
	}
	if !reflect.DeepEqual(window.sqlPage.result, dbclient.Result{Columns: []string{"Tables"}, Rows: [][]string{{"query_table"}}}) ||
		!reflect.DeepEqual(window.sqlPage.resultColumns, []string{"Tables"}) ||
		!window.sqlPage.schemaMode || window.sqlPage.schemaKind != "mysql-tables" || window.sqlPage.schemaDatabase != "app" ||
		!window.sqlPage.selection.Has(0) {
		t.Fatalf("query page slot changed: %+v", window.sqlPage)
	}

	state.activateDatabaseTab(window.id)
	var canvas gfx.Canvas
	state.Paint(&canvas, gfx.Size{Width: 1400, Height: 900})
	m := window.owner.messages.Database
	if !slicesContainsText(canvas.Texts(), m.SelectTableHint) {
		t.Fatal("structure page did not show the missing-target hint")
	}
	if slicesContainsSubstring(canvas.Texts(), "query_table") {
		t.Fatal("structure page title or content used the query page selection")
	}
}

func TestDatabaseStructurePageLoadsDataSlotTargetDespiteQuerySelection(t *testing.T) {
	options := testOptions(t)
	posted := make(chan func(), 32)
	options.Post = func(run func()) { posted <- run }
	options.Invalidate = func() {}
	state := newTestState(t, options)
	window := databaseTabFixture(t, state, 941, "Local", "app")
	client := &synchronizedDatabaseClient{kind: dbclient.MySQL}
	client.query = func(_ context.Context, statement string) (dbclient.Result, error) {
		switch statement {
		case "SHOW FULL COLUMNS FROM `app`.`orders`":
			return dbclient.Result{Columns: []string{"Field", "Type", "Null", "Key", "Default", "Extra", "Comment"}, Rows: [][]string{{"id", "int", "NO", "PRI", "NULL", "", "pk"}}}, nil
		case "SHOW INDEX FROM `app`.`orders`":
			return dbclient.Result{Columns: []string{"Key_name", "Non_unique", "Seq_in_index", "Column_name", "Index_type", "Comment"}}, nil
		case "SHOW CREATE TABLE `app`.`orders`":
			return dbclient.Result{Columns: []string{"Table", "Create Table"}, Rows: [][]string{{"orders", "CREATE TABLE `orders` (`id` int)"}}}, nil
		default:
			return dbclient.Result{}, fmt.Errorf("unexpected query %q", statement)
		}
	}
	window.client = client
	window.dataPage = newDatabasePageResult()
	window.dataPage.browseDatabase, window.dataPage.browseTable = "app", "orders"
	window.loadPageResult(&window.dataPage)
	window.setBrowserTab(databaseBrowserSQL)
	window.browseDatabase, window.browseTable = "", ""
	window.result = dbclient.Result{Columns: []string{"Tables"}, Rows: [][]string{{"query_table"}}}
	window.resultColumns = []string{"Tables"}
	window.schemaMode, window.schemaKind, window.schemaDatabase = true, "mysql-tables", "app"
	window.resultSelection.Add(0)
	window.table.Select(0)

	window.setBrowserTab(databaseBrowserStructure)
	drainDatabasePosts(t, posted, func() bool { return window.structureCompleted })
	wantQueries := []string{
		"SHOW FULL COLUMNS FROM `app`.`orders`",
		"SHOW INDEX FROM `app`.`orders`",
		"SHOW CREATE TABLE `app`.`orders`",
	}
	if !reflect.DeepEqual(client.statements(), wantQueries) {
		t.Fatalf("structure queries = %q, want %q", client.statements(), wantQueries)
	}
	if window.structureDatabase != "app" || window.structureTable != "orders" {
		t.Fatalf("structure target = %s.%s", window.structureDatabase, window.structureTable)
	}
	if !reflect.DeepEqual(window.sqlPage.result, dbclient.Result{Columns: []string{"Tables"}, Rows: [][]string{{"query_table"}}}) ||
		!window.sqlPage.selection.Has(0) || !window.sqlPage.schemaMode {
		t.Fatalf("query page slot changed: %+v", window.sqlPage)
	}

	state.activateDatabaseTab(window.id)
	var canvas gfx.Canvas
	state.Paint(&canvas, gfx.Size{Width: 1400, Height: 900})
	if !slicesContainsText(canvas.Texts(), "`app`.`orders`") {
		t.Fatal("structure page title did not show the data page target")
	}
	if slicesContainsSubstring(canvas.Texts(), "query_table") {
		t.Fatal("structure page title used the query page selection")
	}
}

func TestDatabaseStructurePageDropsTargetFromOldGeneration(t *testing.T) {
	options := testOptions(t)
	posted := make(chan func(), 32)
	options.Post = func(run func()) { posted <- run }
	options.Invalidate = func() {}
	state := newTestState(t, options)
	window := databaseTabFixture(t, state, 942, "Local", "app")
	client := &synchronizedDatabaseClient{kind: dbclient.MySQL}
	client.query = func(_ context.Context, statement string) (dbclient.Result, error) {
		switch statement {
		case "SHOW FULL COLUMNS FROM `app`.`users`":
			return dbclient.Result{Columns: []string{"Field", "Type", "Null", "Key", "Default", "Extra", "Comment"}, Rows: [][]string{{"id", "int", "NO", "PRI", "NULL", "", "pk"}}}, nil
		case "SHOW INDEX FROM `app`.`users`":
			return dbclient.Result{Columns: []string{"Key_name", "Non_unique", "Seq_in_index", "Column_name", "Index_type", "Comment"}}, nil
		case "SHOW CREATE TABLE `app`.`users`":
			return dbclient.Result{Columns: []string{"Table", "Create Table"}, Rows: [][]string{{"users", "CREATE TABLE `users` (`id` int)"}}}, nil
		default:
			return dbclient.Result{}, fmt.Errorf("unexpected query %q", statement)
		}
	}
	window.client = client
	window.showMySQLStructure("app", "users")
	drainDatabasePosts(t, posted, func() bool { return window.structureCompleted })
	if !window.structureTargetCurrent() {
		t.Fatal("structure target was not current before generation change")
	}
	queriesBefore := len(client.statements())
	window.generation++
	window.setBrowserTab(databaseBrowserData)
	window.setBrowserTab(databaseBrowserStructure)
	if window.structureTable != "" || window.structureRunning || window.structureCompleted {
		t.Fatalf("stale structure target survived generation change: %q", window.structureTable)
	}
	if len(client.statements()) != queriesBefore {
		t.Fatalf("stale structure target ran new queries: %q", client.statements()[queriesBefore:])
	}
}

func slicesContainsText(texts []gfx.Text, want string) bool {
	for _, item := range texts {
		if item.Value == want {
			return true
		}
	}
	return false
}

func slicesContainsSubstring(texts []gfx.Text, want string) bool {
	for _, item := range texts {
		if strings.Contains(item.Value, want) {
			return true
		}
	}
	return false
}
