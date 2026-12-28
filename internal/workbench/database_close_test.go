package workbench

import (
	"path/filepath"
	"testing"

	"motty/internal/dbclient"
)

// 关窗时数据库标签要在最后一次保存里留下来。标签销毁发生在保存之后，任何
// 因销毁触发的再次保存都会写入一个已经丢掉标签的状态。
func TestDatabaseTabsSurviveWindowClose(t *testing.T) {
	options := freshOptions(t)
	options.StatePath = filepath.Join(filepath.Dir(options.KnownHostsPath), "config.db")
	state := newTestState(t, options)
	state.database.profiles = []databaseProfile{
		{ID: "database_mysql", Name: "Production", Kind: dbclient.MySQL, Address: "127.0.0.1:1", Database: "app", Username: "writer"},
	}
	state.setActiveSection(sectionDatabases)
	state.openDatabaseWindow(state.database.profiles[0])
	if got := state.databaseTabCount(); got != 1 {
		t.Fatalf("open database tabs = %d, want 1", got)
	}
	state.Close()
	if !state.closed {
		t.Fatal("close left the window open")
	}
	reloaded, _, err := loadState(options.StatePath)
	if err != nil {
		t.Fatal(err)
	}
	if len(reloaded.DatabaseOpenTabs) != 1 || reloaded.DatabaseOpenTabs[0] != "database_mysql" {
		t.Fatalf("database tabs lost on close: %v", reloaded.DatabaseOpenTabs)
	}
	if reloaded.DatabaseActiveTab != "database_mysql" {
		t.Fatalf("active database tab lost on close: %q", reloaded.DatabaseActiveTab)
	}
}

// 关闭最后一个数据库标签也是一次用户选择：下一次启动不得再把它恢复出来。
func TestClosedDatabaseTabStaysClosedAfterReload(t *testing.T) {
	options := freshOptions(t)
	options.StatePath = filepath.Join(filepath.Dir(options.KnownHostsPath), "config.db")
	state := newTestState(t, options)
	state.database.profiles = []databaseProfile{
		{ID: "database_redis", Name: "Local", Kind: dbclient.Redis, Address: "127.0.0.1:6379"},
	}
	state.setActiveSection(sectionDatabases)
	state.openDatabaseWindow(state.database.profiles[0])
	window := state.activeDatabaseWindow()
	if window == nil {
		t.Fatal("the database tab did not open")
	}
	state.save()
	state.requestCloseDatabaseTab(window)
	if got := state.databaseTabCount(); got != 0 {
		t.Fatalf("open database tabs = %d, want 0", got)
	}
	reloaded, _, err := loadState(options.StatePath)
	if err != nil {
		t.Fatal(err)
	}
	if len(reloaded.DatabaseOpenTabs) != 0 {
		t.Fatalf("closed database tab restored: %v", reloaded.DatabaseOpenTabs)
	}
}

// 正在关闭的窗口不给标签栏换页：拆除时标签的销毁只是释放资源，不能改变前台
// 标签，也不能因此触发一次保存。
func TestAfterDatabaseTabClosedIsInertWhileClosing(t *testing.T) {
	state := newTestState(t, testOptions(t))
	state.database.profiles = []databaseProfile{
		{ID: "database_mysql", Name: "Production", Kind: dbclient.MySQL, Address: "127.0.0.1:1"},
	}
	state.setActiveSection(sectionDatabases)
	state.openDatabaseWindow(state.database.profiles[0])
	window := state.activeDatabaseWindow()
	if window == nil {
		t.Fatal("the database tab did not open")
	}
	active := state.database.activeTab
	// dispose 先把窗口从列表里删掉，再调用这个方法：此时标签栏没有别的标签可换。
	state.database.windows = nil
	state.closed = true
	state.afterDatabaseTabClosed(window, 0, true)
	if state.database.activeTab != active {
		t.Fatalf("a closing window moved the active tab: %d -> %d", active, state.database.activeTab)
	}
	if state.activeSection != sectionDatabaseView {
		t.Fatalf("a closing window switched section to %d", state.activeSection)
	}
}
