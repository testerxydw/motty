package workbench

import (
	"context"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"motty/internal/dbclient"
)

func structureDialogFixture(t *testing.T, client databaseClient) (*databaseWindow, chan func()) {
	t.Helper()
	state := newTestState(t, testOptions(t))
	posted := make(chan func(), 64)
	state.options.Post = func(run func()) { posted <- run }
	state.options.Invalidate = func() {}
	w := databaseTabFixture(t, state, 1, "structure-dialogs", "app")
	w.profile.Kind = dbclient.MySQL
	w.client = client
	w.generation = 1
	w.structureDatabase, w.structureTable = "app", "users"
	w.structureGeneration, w.structureClient = 1, client
	w.structureSerial = 5
	w.structureCompleted = true
	w.structureFieldRows = [][]string{
		{"id", "int", "NO", "PRI", "NULL", "", ""},
		{"name", "varchar(10)", "YES", "", "NULL", "", ""},
	}
	w.structureIndexRows = [][]string{{"PRIMARY", "Yes", "id", "BTREE", ""}}
	w.schemaTables["app"] = []string{"users", "orders"}
	w.syncStructureRows()
	return w, posted
}

func structureColumnsResult(rows ...[]string) dbclient.Result {
	return dbclient.Result{
		Columns: []string{"Field", "Type", "Null", "Key", "Default", "Extra", "Comment"},
		Rows:    rows,
	}
}

func structureIndexesResult(rows ...[]string) dbclient.Result {
	return dbclient.Result{
		Columns: []string{"Key_name", "Non_unique", "Seq_in_index", "Column_name", "Sub_part", "Index_type", "Comment"},
		Rows:    rows,
	}
}

func TestDatabaseCompareUsesOpeningSnapshotForLeftSide(t *testing.T) {
	columnsStarted, releaseColumns := make(chan struct{}), make(chan struct{})
	var columnsOnce sync.Once
	client := &sessionDatabaseClient{kind: dbclient.MySQL}
	client.query = func(ctx context.Context, statement string, _ int) (dbclient.Result, error) {
		switch {
		case strings.HasPrefix(statement, "SHOW FULL COLUMNS FROM `app`.`orders`"):
			columnsOnce.Do(func() { close(columnsStarted) })
			select {
			case <-releaseColumns:
			case <-ctx.Done():
				return dbclient.Result{}, ctx.Err()
			}
			return structureColumnsResult(
				[]string{"id", "int", "NO", "PRI", "NULL", "", ""},
				[]string{"total", "decimal(10,2)", "YES", "", "NULL", "", ""},
			), nil
		case strings.HasPrefix(statement, "SHOW INDEX FROM `app`.`orders`"):
			return structureIndexesResult([]string{"idx_total", "1", "1", "total", "NULL", "BTREE", ""}), nil
		default:
			return dbclient.Result{}, nil
		}
	}
	w, posted := structureDialogFixture(t, client)
	w.openCompareTable()
	if !w.compare.open || w.compare.database != "app" || w.compare.table != "users" || w.compare.other != "orders" {
		t.Fatalf("compare dialog = %+v", w.compare)
	}
	if !reflect.DeepEqual(w.compare.leftFields, w.structureFieldRows) || !reflect.DeepEqual(w.compare.leftIndexes, w.structureIndexRows) {
		t.Fatalf("compare snapshot = fields %v indexes %v", w.compare.leftFields, w.compare.leftIndexes)
	}
	select {
	case <-columnsStarted:
	case <-time.After(time.Second):
		t.Fatal("compare query did not start")
	}
	w.structureFieldRows = [][]string{{"changed", "text", "YES", "", "NULL", "", ""}}
	w.structureIndexRows = [][]string{{"idx_live", "Yes", "changed", "BTREE", ""}}
	close(releaseColumns)
	drainDatabasePosts(t, posted, func() bool { return !w.compare.loading })
	if w.compare.error != "" || len(w.compare.fields) != 2 || len(w.compare.indexes) != 2 {
		t.Fatalf("compare result = error %q fields %+v indexes %+v", w.compare.error, w.compare.fields, w.compare.indexes)
	}
	fields := make(map[string]databaseCompareDiff, len(w.compare.fields))
	for _, diff := range w.compare.fields {
		fields[diff.name] = diff
	}
	if fields["name"].change != databaseCompareOnlyLeft || fields["total"].change != databaseCompareOnlyRight {
		t.Fatalf("field diffs = %+v", w.compare.fields)
	}
	if _, ok := fields["changed"]; ok {
		t.Fatal("compare used live structure rows instead of the opening snapshot")
	}
	indexes := make(map[string]databaseCompareDiff, len(w.compare.indexes))
	for _, diff := range w.compare.indexes {
		indexes[diff.name] = diff
	}
	if indexes["PRIMARY"].change != databaseCompareOnlyLeft || indexes["idx_total"].change != databaseCompareOnlyRight {
		t.Fatalf("index diffs = %+v", w.compare.indexes)
	}
	if _, ok := indexes["idx_live"]; ok {
		t.Fatal("compare used live structure indexes instead of the opening snapshot")
	}
}

func TestDatabaseCompareInFlightResultDiscardedAfterTargetChange(t *testing.T) {
	columnsStarted, columnsCancelled := make(chan struct{}), make(chan struct{}, 1)
	releaseCancelled := make(chan struct{})
	var columnsOnce sync.Once
	client := &sessionDatabaseClient{kind: dbclient.MySQL}
	client.query = func(ctx context.Context, statement string, _ int) (dbclient.Result, error) {
		switch {
		case strings.HasPrefix(statement, "SHOW FULL COLUMNS FROM `app`.`orders`"):
			blocked := false
			columnsOnce.Do(func() {
				blocked = true
				close(columnsStarted)
			})
			if blocked {
				// 挂住直到目标切换取消上下文，再等测试放行，保证错误投递时机确定。
				<-ctx.Done()
				columnsCancelled <- struct{}{}
				<-releaseCancelled
				return dbclient.Result{}, ctx.Err()
			}
			return structureColumnsResult(
				[]string{"id", "int", "NO", "PRI", "NULL", "", ""},
				[]string{"total", "decimal(10,2)", "YES", "", "NULL", "", ""},
			), nil
		case strings.HasPrefix(statement, "SHOW INDEX FROM `app`.`orders`"):
			return structureIndexesResult([]string{"idx_total", "1", "1", "total", "NULL", "BTREE", ""}), nil
		case strings.HasPrefix(statement, "SHOW CREATE TABLE `app`.`orders`"):
			return dbclient.Result{Columns: []string{"Table", "Create Table"}, Rows: [][]string{{"orders", "CREATE TABLE orders (id int)"}}}, nil
		case strings.HasPrefix(statement, "SELECT COUNT(*)"):
			return dbclient.Result{Columns: []string{"count"}, Rows: [][]string{{"0"}}}, nil
		default:
			return dbclient.Result{}, nil
		}
	}
	w, posted := structureDialogFixture(t, client)
	w.openCompareTable()
	select {
	case <-columnsStarted:
	case <-time.After(time.Second):
		t.Fatal("compare query did not start")
	}
	w.selectBrowserTable("app", "orders")
	drainDatabasePosts(t, posted, func() bool { return !w.dataRunning })
	if w.compare.open || w.designer.open || w.relations.open || w.structureDatabase != "" || w.structureTable != "" {
		t.Fatalf("target switch left structure dialogs: compare=%v designer=%v relations=%v target=%q.%q",
			w.compare.open, w.designer.open, w.relations.open, w.structureDatabase, w.structureTable)
	}
	select {
	case <-columnsCancelled:
	case <-time.After(time.Second):
		t.Fatal("compare query was not cancelled by the target change")
	}
	// 取消后仍会投递一次错误回调；serial 已被目标切换推进，它必须什么都不能提交。
	close(releaseCancelled)
	select {
	case run := <-posted:
		run()
	case <-time.After(time.Second):
		t.Fatal("cancelled compare callback was not posted")
	}
	if w.compare.open || w.compare.loading || w.compare.error != "" || len(w.compare.fields) != 0 || len(w.compare.indexes) != 0 {
		t.Fatalf("stale compare result was committed: %+v", w.compare)
	}

	w.showMySQLStructure("app", "orders")
	drainDatabasePosts(t, posted, func() bool { return !w.structureRunning && w.structureCompleted })
	if w.structureDatabase != "app" || w.structureTable != "orders" || len(w.structureFieldRows) != 2 {
		t.Fatalf("reloaded structure = %q.%q rows=%v", w.structureDatabase, w.structureTable, w.structureFieldRows)
	}
	w.openCompareTable()
	if !w.compare.open || w.compare.database != "app" || w.compare.table != "orders" || len(w.compare.leftFields) != 2 ||
		w.compare.leftFields[1][0] != "total" || len(w.compare.leftIndexes) != 1 || w.compare.leftIndexes[0][0] != "idx_total" {
		t.Fatalf("reopened compare = %+v", w.compare)
	}
	drainDatabasePosts(t, posted, func() bool { return !w.compare.loading })
}

func TestDatabaseDesignerAndRelationsInvalidatedOnTargetChange(t *testing.T) {
	relationStarted, relationCancelled := make(chan struct{}), make(chan struct{}, 1)
	releaseCancelled := make(chan struct{})
	var relationOnce sync.Once
	client := &sessionDatabaseClient{kind: dbclient.MySQL}
	client.query = func(ctx context.Context, statement string, _ int) (dbclient.Result, error) {
		switch {
		case strings.Contains(statement, "information_schema.KEY_COLUMN_USAGE"):
			blocked := false
			relationOnce.Do(func() {
				blocked = true
				close(relationStarted)
			})
			if blocked {
				// 挂住直到目标切换取消上下文，再等测试放行，保证错误投递时机确定。
				<-ctx.Done()
				relationCancelled <- struct{}{}
				<-releaseCancelled
				return dbclient.Result{}, ctx.Err()
			}
			return dbclient.Result{Columns: []string{"CONSTRAINT_NAME", "TABLE_NAME", "COLUMN_NAME", "REFERENCED_TABLE_NAME", "REFERENCED_COLUMN_NAME"}}, nil
		case strings.HasPrefix(statement, "SHOW FULL COLUMNS FROM `app`.`orders`"):
			return structureColumnsResult(
				[]string{"id", "int", "NO", "PRI", "NULL", "", ""},
				[]string{"total", "decimal(10,2)", "YES", "", "NULL", "", ""},
			), nil
		case strings.HasPrefix(statement, "SHOW INDEX FROM `app`.`orders`"):
			return structureIndexesResult([]string{"idx_total", "1", "1", "total", "NULL", "BTREE", ""}), nil
		case strings.HasPrefix(statement, "SHOW CREATE TABLE `app`.`orders`"):
			return dbclient.Result{Columns: []string{"Table", "Create Table"}, Rows: [][]string{{"orders", "CREATE TABLE orders (id int)"}}}, nil
		case strings.HasPrefix(statement, "SELECT COUNT(*)"):
			return dbclient.Result{Columns: []string{"count"}, Rows: [][]string{{"0"}}}, nil
		default:
			return dbclient.Result{}, nil
		}
	}
	w, posted := structureDialogFixture(t, client)
	w.openTableDesigner()
	if !w.designer.open || w.designer.database != "app" || w.designer.table != "users" {
		t.Fatalf("designer on users = %+v", w.designer)
	}
	w.openRelations()
	if !w.relations.open || w.relations.database != "app" || w.relations.table != "users" || !w.relations.loading {
		t.Fatalf("relations on users = %+v", w.relations)
	}
	select {
	case <-relationStarted:
	case <-time.After(time.Second):
		t.Fatal("relations query did not start")
	}
	w.selectBrowserTable("app", "orders")
	drainDatabasePosts(t, posted, func() bool { return !w.dataRunning })
	if w.designer.open || w.relations.open || w.compare.open {
		t.Fatalf("target change left dialogs: designer=%t relations=%t compare=%t", w.designer.open, w.relations.open, w.compare.open)
	}
	select {
	case <-relationCancelled:
	case <-time.After(time.Second):
		t.Fatal("relations query was not cancelled by the target change")
	}
	// 取消后仍会投递一次错误回调；serial 已被目标切换推进，它必须什么都不能提交。
	close(releaseCancelled)
	select {
	case run := <-posted:
		run()
	case <-time.After(time.Second):
		t.Fatal("cancelled relations callback was not posted")
	}
	if w.relations.open || w.relations.loading || w.relations.error != "" || len(w.relations.outgoing) != 0 || len(w.relations.incoming) != 0 {
		t.Fatalf("cancelled relations result was committed: %+v", w.relations)
	}

	w.showMySQLStructure("app", "orders")
	drainDatabasePosts(t, posted, func() bool { return !w.structureRunning && w.structureCompleted })
	w.openTableDesigner()
	if !w.designer.open || w.designer.database != "app" || w.designer.table != "orders" || len(w.designer.fields) != 2 || w.designer.fields[1].name != "total" {
		t.Fatalf("reopened designer = %+v", w.designer)
	}
	w.openRelations()
	if !w.relations.open || w.relations.database != "app" || w.relations.table != "orders" {
		t.Fatalf("reopened relations = %+v", w.relations)
	}
	drainDatabasePosts(t, posted, func() bool { return !w.relations.loading })
}
