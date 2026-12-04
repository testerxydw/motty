package workbench

import (
	"errors"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"motty/internal/configstore"
	"motty/internal/dbclient"
)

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
