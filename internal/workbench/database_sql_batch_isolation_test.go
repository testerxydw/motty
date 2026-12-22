//go:build darwin || windows || linux

package workbench

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/headless"
	"github.com/vivaui/viva/text"
	"motty/internal/dbclient"
)

// 数据页命令不得重置查询页的 SQL 批量状态：批量结果条、各条语句状态与
// 选中项在数据页刷新、写回或结构加载后保持不变。
func TestDatabaseDataPageCommandsKeepSQLBatchState(t *testing.T) {
	var statements []string
	client := &sessionDatabaseClient{kind: dbclient.MySQL}
	client.query = func(_ context.Context, statement string, _ int) (dbclient.Result, error) {
		statements = append(statements, statement)
		switch {
		case strings.HasPrefix(statement, "SELECT COUNT(*)"):
			return dbclient.Result{Columns: []string{"count"}, Rows: [][]string{{"1"}}}, nil
		case strings.HasPrefix(statement, "SHOW INDEX FROM"):
			return dbclient.Result{}, nil
		case strings.HasPrefix(statement, "SELECT "):
			return dbclient.Result{Columns: []string{"one"}, Rows: [][]string{{statement}}}, nil
		default:
			return dbclient.Result{Rows: [][]string{{statement}}}, nil
		}
	}
	client.exec = func(_ context.Context, statement string) (dbclient.Result, error) {
		statements = append(statements, statement)
		return dbclient.Result{Affected: 1}, nil
	}
	w, posted := sessionFixture(t, dbclient.MySQL, client)
	w.profile.Database = "app"
	w.dataPage.browseDatabase, w.dataPage.browseTable = "app", "users"
	w.browseDatabase, w.browseTable = "app", "users"

	// 查询页跑两条语句形成批量结果条，并选中第 2 条。
	w.setBrowserTab(databaseBrowserSQL)
	w.query.ReplaceRange(text.Range{Start: 0, End: w.query.RuneCount()}, "SELECT 1; SELECT 2;")
	w.act(hitDatabaseWindowRun)
	drainDatabasePosts(t, posted, func() bool { return !w.running && w.sqlBatch != nil && w.sqlBatch.finished })
	if w.sqlBatch == nil || !w.sqlBatch.finished || len(w.sqlBatch.statements) != 2 {
		t.Fatalf("batch did not finish: %+v", w.sqlBatch)
	}
	batch := w.sqlBatch
	batchSerial := w.sqlBatchSerial
	w.selectSQLBatchResult("1")
	if w.batchSelectedStatement != "SELECT 2" {
		t.Fatalf("selected statement = %q", w.batchSelectedStatement)
	}

	// 数据页行编辑写回 + 刷新 + 结构加载。
	w.setBrowserTab(databaseBrowserData)
	w.executeWriteOnTab(databaseBrowserData, `UPDATE app.users SET name = "x" WHERE id = 1`, false, runDatabaseCommand, true, nil)
	drainDatabasePosts(t, posted, func() bool { return !w.writeRunning })
	w.browseMySQLData(true)
	drainDatabasePosts(t, posted, func() bool { return !w.browseRunning })
	w.showMySQLStructure("app", "users")
	drainDatabasePosts(t, posted, func() bool { return !w.structureRunning && w.structureCompleted })

	if w.sqlBatch != batch || w.sqlBatchSerial != batchSerial || w.sqlBatchChoice != "1" || w.batchSelectedStatement != "SELECT 2" {
		t.Fatalf("data page commands reset the SQL batch: batch=%p serial=%d choice=%q selected=%q",
			w.sqlBatch, w.sqlBatchSerial, w.sqlBatchChoice, w.batchSelectedStatement)
	}
	for _, entry := range batch.statements {
		if entry.state != databaseSQLSucceeded {
			t.Fatalf("batch statement state = %v, want succeeded", entry.state)
		}
	}

	// 查询页重新运行才重置批量。
	w.setBrowserTab(databaseBrowserSQL)
	w.query.ReplaceRange(text.Range{Start: 0, End: w.query.RuneCount()}, "SELECT 3")
	w.act(hitDatabaseWindowRun)
	drainDatabasePosts(t, posted, func() bool { return !w.running && w.sqlBatch != nil && w.sqlBatch.finished })
	if w.sqlBatch == batch || w.sqlBatchSerial == batchSerial {
		t.Fatal("a new query run did not replace the SQL batch")
	}
}

// 批量运行中切数据页做只读刷新与分页：不取消批量、不打断进度。
func TestDatabaseSQLBatchKeepsRunningAcrossDataRefresh(t *testing.T) {
	release := make(chan struct{})
	client := &sessionDatabaseClient{kind: dbclient.MySQL}
	client.query = func(_ context.Context, statement string, _ int) (dbclient.Result, error) {
		switch {
		case strings.HasPrefix(statement, "SELECT COUNT(*)"):
			return dbclient.Result{Columns: []string{"count"}, Rows: [][]string{{"1"}}}, nil
		case strings.HasPrefix(statement, "SHOW INDEX FROM"):
			return dbclient.Result{}, nil
		case strings.HasPrefix(statement, "SELECT 1"):
			<-release
			return dbclient.Result{Columns: []string{"one"}, Rows: [][]string{{"1"}}}, nil
		case strings.HasPrefix(statement, "SELECT 2"):
			return dbclient.Result{Columns: []string{"two"}, Rows: [][]string{{"2"}}}, nil
		default:
			return dbclient.Result{Rows: [][]string{{statement}}}, nil
		}
	}
	client.exec = func(_ context.Context, statement string) (dbclient.Result, error) {
		return dbclient.Result{Affected: 1}, nil
	}
	w, posted := sessionFixture(t, dbclient.MySQL, client)
	w.profile.Database = "app"
	w.dataPage.browseDatabase, w.dataPage.browseTable = "app", "users"
	w.browseDatabase, w.browseTable = "app", "users"

	w.setBrowserTab(databaseBrowserSQL)
	w.query.ReplaceRange(text.Range{Start: 0, End: w.query.RuneCount()}, "SELECT 1; SELECT 2;")
	w.act(hitDatabaseWindowRun)
	// 第一条语句阻塞在 release 上：只等批量启动，不等它完成。
	deadline := time.After(3 * time.Second)
	for w.sqlBatch == nil {
		select {
		case run := <-posted:
			run()
		case <-deadline:
			t.Fatal("the batch never launched")
		}
	}
	if w.sqlBatch.finished {
		t.Fatalf("batch should still be running: %+v", w.sqlBatch)
	}
	batch := w.sqlBatch
	batchSerial := w.sqlBatchSerial

	// 批量第一条还在跑时，切数据页刷新与分页。
	w.setBrowserTab(databaseBrowserData)
	w.browseMySQLData(true)
	drainDatabasePosts(t, posted, func() bool { return !w.browseRunning })
	w.pagination.Page = 1
	w.scheduleBrowserPagination(1, 50)
	drainDatabasePosts(t, posted, func() bool { return !w.browseRunning })

	if w.sqlBatch != batch || w.sqlBatchSerial != batchSerial || batch.finished || batch.canceled || batch.statements[0].state != databaseSQLRunning {
		t.Fatalf("data refresh disturbed the running batch: finished=%t canceled=%t state=%v",
			batch.finished, batch.canceled, batch.statements[0].state)
	}

	close(release)
	drainDatabasePosts(t, posted, func() bool { return !w.running && batch.finished })
	if batch.statements[0].state != databaseSQLSucceeded || batch.statements[1].state != databaseSQLSucceeded {
		t.Fatalf("batch statements did not finish: %v %v", batch.statements[0].state, batch.statements[1].state)
	}
}

// 查询页批量完成后数据页指针事件不改变批量结果条。
func TestDatabaseQueryCellClickAfterDataWriteKeepsBatchStrip(t *testing.T) {
	client := &sessionDatabaseClient{kind: dbclient.MySQL}
	client.query = func(_ context.Context, statement string, _ int) (dbclient.Result, error) {
		return dbclient.Result{Columns: []string{"one"}, Rows: [][]string{{statement}}}, nil
	}
	w, posted := sessionFixture(t, dbclient.MySQL, client)
	w.setBrowserTab(databaseBrowserSQL)
	w.startSQLBatch([]string{"SELECT 1", "SELECT 2"})
	drainDatabasePosts(t, posted, func() bool { return !w.running && w.sqlBatch != nil && w.sqlBatch.finished })
	batch := w.sqlBatch

	// 直接调用数据页指针入口模拟点击（不依赖窗口几何）。
	w.pointer(gfx.PointerEvent{Kind: gfx.PointerDown, Button: gfx.PointerButtonPrimary, X: 0, Y: 0})
	if w.sqlBatch != batch {
		t.Fatal("a data page pointer event changed the SQL batch")
	}
}

var _ = headless.Session{}
var _ = time.Now
