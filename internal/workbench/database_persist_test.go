package workbench

import (
	"encoding/json"
	"errors"
	"net"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"motty/internal/configstore"
	"motty/internal/dbclient"
)

func jsonOf(t *testing.T, value any) string {
	t.Helper()
	data, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func vaultValue(t *testing.T, state *State, name string) (string, bool) {
	t.Helper()
	value, found, err := state.secrets.vault.Get(name)
	if err != nil {
		t.Fatal(err)
	}
	return value, found
}

func richDatabaseState() savedState {
	return savedState{
		Version: stateFileVersion, HostCatalogVersion: hostCatalogSchemaVersion, ShortcutVersion: shortcutSchemaVersion,
		DatabaseProfiles: []savedDatabaseProfile{
			{ID: "database_mysql", Name: "Production", Kind: "mysql", Address: "db.example.com:3306", Database: "app", Username: "writer", CredentialID: "credential_db", HostID: "host_b", TLS: true, ServerName: "db.example.com"},
			{ID: "database_redis", Name: "Cache", Kind: "redis", Address: "cache.example.com:6379", Database: "2"},
		},
		DatabaseHistory: []savedDatabaseHistoryEntry{
			{ID: "history_mysql", ProfileID: "database_mysql", Kind: "mysql", Statement: "SELECT  *\nFROM app.orders;", Succeeded: true, At: time.Date(2026, 11, 4, 9, 0, 0, 0, time.UTC)},
			{ID: "history_redis", ProfileID: "database_redis", Kind: "redis", Statement: "SCAN 0 COUNT 200", Succeeded: true, At: time.Date(2026, 11, 4, 9, 1, 0, 0, time.UTC)},
		},
		DatabaseFavorites: []savedDatabaseFavorite{
			{ID: "favorite_mysql", ProfileID: "database_mysql", Kind: "mysql", Name: "Orders", Statement: "SELECT  *\nFROM app.orders;", FolderID: "database_folder"},
		},
		DatabaseFolders: []savedDatabaseQueryFolder{
			{ID: "database_folder", ProfileID: "database_mysql", Kind: "mysql", Name: "Reports"},
		},
		DatabaseColumnViews: []savedDatabaseColumnView{
			{
				ProfileID: "database_mysql", Database: "app", Table: "orders",
				Columns:      []savedDatabaseColumn{{Name: "id", Width: 80}, {Name: "email", Width: 220, Frozen: true}},
				NumberFormat: databaseNumberFormatGroup, DateFormat: databaseDateFormatISO8601, UpdatedAt: 123,
			},
		},
	}
}

func TestDatabaseStateComesBackFromItsRecordsAsItWas(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.db")
	want := richDatabaseState()
	if err := saveState(path, want); err != nil {
		t.Fatal(err)
	}
	got, report, err := loadState(path)
	if err != nil || report.outcome != loadOK {
		t.Fatalf("%+v, %v", report, err)
	}
	if jsonOf(t, got) != jsonOf(t, want) {
		t.Fatalf("the database state changed on the way through the store:\n got %s\nwant %s", jsonOf(t, got), jsonOf(t, want))
	}
}

func TestDatabaseProfilesAreRecordsKeyedByIDAndFormat30BlocksOlderWriters(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.db")
	want := richDatabaseState()
	if err := saveState(path, want); err != nil {
		t.Fatal(err)
	}
	store, err := configstore.Open(path, configFormat)
	if err != nil {
		t.Fatal(err)
	}
	records, err := store.Records()
	store.Close()
	if err != nil {
		t.Fatal(err)
	}
	found := map[string]bool{}
	for _, record := range records {
		if record.Kind != kindDatabaseProfile || record.Deleted {
			continue
		}
		found[record.ID] = true
		if strings.Contains(string(record.Payload), `"password"`) {
			t.Fatalf("database profile %s persisted a password: %s", record.ID, record.Payload)
		}
	}
	for _, profile := range want.DatabaseProfiles {
		if !found[profile.ID] {
			t.Errorf("database profile record %q is missing; records: %v", profile.ID, found)
		}
	}
	if _, _, err := configstore.ReadOnly(path, 29); !errors.Is(err, configstore.ErrTooNew) {
		t.Fatalf("a format-29 build could overwrite database profiles or highlight rules: %v", err)
	}
	got, report, err := loadState(path)
	if err != nil || report.outcome != loadOK || !reflect.DeepEqual(got.DatabaseProfiles, want.DatabaseProfiles) {
		t.Fatalf("database profiles after reload: %+v, %+v, %v", got.DatabaseProfiles, report, err)
	}
}

func TestDatabaseProfilesAndWorkspaceSurviveSnapshotAndRestart(t *testing.T) {
	options := freshOptions(t)
	options.StatePath = filepath.Join(filepath.Dir(options.KnownHostsPath), "config.db")
	state := newTestState(t, options)
	state.database.profiles = []databaseProfile{
		{ID: "database_mysql", Name: "Production", Kind: dbclient.MySQL, Address: "db.example.com:3306", Database: "app", Username: "writer", CredentialID: "credential_db", HostID: "host_b", TLS: true, ServerName: "db.example.com"},
		{ID: "database_redis", Name: "Cache", Kind: dbclient.Redis, Address: "cache.example.com:6379", Database: "2"},
	}
	state.activeSection = sectionDatabases
	statement := "SELECT  *\nFROM app.orders;"
	state.database.history = []databaseHistoryEntry{
		{ID: databaseHistoryID("database_mysql", dbclient.MySQL, statement), ProfileID: "database_mysql", Kind: "mysql", Statement: statement, Succeeded: true, At: time.Date(2026, 11, 4, 9, 0, 0, 0, time.UTC)},
	}
	state.database.favorites = []databaseFavorite{
		{ID: databaseFavoriteID("database_mysql", dbclient.MySQL, statement), ProfileID: "database_mysql", Kind: "mysql", Name: "Orders", Statement: statement},
	}
	if got := state.workspaceName(); got != "databases" {
		t.Fatalf("workspaceName() = %q, want databases", got)
	}
	if snapshot := state.snapshot(); !reflect.DeepEqual(snapshot.DatabaseProfiles, state.savedDatabaseProfiles()) {
		t.Fatalf("snapshot database profiles = %+v", snapshot.DatabaseProfiles)
	}
	if err := state.saveWithResult(); err != nil {
		t.Fatal(err)
	}
	restarted := newTestState(t, options)
	if !reflect.DeepEqual(restarted.database.profiles, state.database.profiles) {
		t.Fatalf("database profiles after restart: %+v, want %+v", restarted.database.profiles, state.database.profiles)
	}
	if !reflect.DeepEqual(restarted.database.history, state.database.history) {
		t.Fatalf("database history after restart: %+v, want %+v", restarted.database.history, state.database.history)
	}
	if !reflect.DeepEqual(restarted.database.favorites, state.database.favorites) {
		t.Fatalf("database favorites after restart: %+v, want %+v", restarted.database.favorites, state.database.favorites)
	}
	if restarted.activeSection != sectionDatabases {
		t.Fatalf("restored section = %d, want databases", restarted.activeSection)
	}
}

// 重开应用时数据库标签按上次的顺序回来，前台标签仍是前台，且恢复后立即自动
// 拨号：无需点一次「重新连接」就能看到数据。拨号断言依赖一个只接受连接、
// 从不响应的本地监听器，让两条连接都停在握手期，connecting 保持为真。
func TestDatabaseTabsReconnectAfterRestart(t *testing.T) {
	options := freshOptions(t)
	options.StatePath = filepath.Join(filepath.Dir(options.KnownHostsPath), "config.db")
	state := newTestState(t, options)
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			_ = conn // 保持打开且不回应，连接停留在拨号中
		}
	}()
	address := listener.Addr().String()
	state.database.profiles = []databaseProfile{
		{ID: "database_mysql", Name: "Production", Kind: dbclient.MySQL, Address: address, Database: "app", Username: "writer"},
		{ID: "database_redis", Name: "Cache", Kind: dbclient.Redis, Address: address, Database: "2"},
	}
	first := state.newDatabaseWindow(state.database.profiles[0])
	second := state.newDatabaseWindow(state.database.profiles[1])
	state.database.windows = []*databaseWindow{first, second}
	state.database.activeTab = second.id
	state.setActiveSection(sectionDatabaseView)
	snapshot := state.snapshot()
	if !reflect.DeepEqual(snapshot.DatabaseOpenTabs, []string{"database_mysql", "database_redis"}) {
		t.Fatalf("snapshot open tabs = %v", snapshot.DatabaseOpenTabs)
	}
	if snapshot.DatabaseActiveTab != "database_redis" {
		t.Fatalf("snapshot active tab = %q, want database_redis", snapshot.DatabaseActiveTab)
	}
	if err := state.saveWithResult(); err != nil {
		t.Fatal(err)
	}
	restarted := newTestState(t, options)
	if got := restarted.databaseTabCount(); got != 2 {
		t.Fatalf("restored %d database tabs, want 2", got)
	}
	if restarted.database.windows[0].profile.ID != "database_mysql" || restarted.database.windows[1].profile.ID != "database_redis" {
		t.Fatalf("restored tab order = %q, %q", restarted.database.windows[0].profile.ID, restarted.database.windows[1].profile.ID)
	}
	if restarted.database.activeTab != restarted.database.windows[1].id || restarted.activeSection != sectionDatabaseView {
		t.Fatalf("restored active tab %d in section %d, want %d in databases", restarted.database.activeTab, restarted.activeSection, restarted.database.windows[1].id)
	}
	for _, window := range restarted.database.windows {
		if !window.connecting {
			t.Fatalf("restored tab %q did not dial on restore", window.profile.ID)
		}
	}
}

// 恢复时只认仍然存在的配置，重复或失效的 ID 不会多开标签，也不会把界面切到数据库页。
func TestRestoredDatabaseTabsSkipUnknownProfilesAndDuplicates(t *testing.T) {
	options := freshOptions(t)
	options.StatePath = filepath.Join(filepath.Dir(options.KnownHostsPath), "config.db")
	state := newTestState(t, options)
	state.database.profiles = []databaseProfile{
		{ID: "database_mysql", Name: "Production", Kind: dbclient.MySQL, Address: "127.0.0.1:1", Database: "app", Username: "writer"},
	}
	state.restoreDatabaseTabs(savedState{
		DatabaseOpenTabs:  []string{"database_missing", "database_mysql", "database_mysql"},
		DatabaseActiveTab: "database_missing",
	})
	if got := state.databaseTabCount(); got != 1 {
		t.Fatalf("restored %d database tabs, want 1", got)
	}
	if state.activeSection == sectionDatabaseView {
		t.Fatal("an unknown active tab switched the window to the database view")
	}
	if state.database.activeTab != 0 {
		t.Fatalf("active tab = %d, want none", state.database.activeTab)
	}
}
