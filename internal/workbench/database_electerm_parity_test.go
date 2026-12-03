package workbench

import (
	"testing"

	"motty/internal/dbclient"
)

func TestDatabaseRowNumberColumn(t *testing.T) {
	w := &databaseWindow{browseTable: "users"}
	w.result = dbclient.Result{Columns: []string{"id", "name"}, Rows: [][]string{{"1", "Alice"}, {"2", "Bob"}}}
	w.resultColumns = []string{"id", "name"}
	w.resultFromBrowser = true
	w.rebuildResultColumns()
	if len(w.columns) != 3 || w.columns[0].Title != "#" {
		t.Fatalf("columns = %+v", w.columns)
	}
	if w.rows.Cell(0, 0) != "1" || w.rows.Cell(1, 0) != "2" {
		t.Fatalf("row numbers = %q, %q", w.rows.Cell(0, 0), w.rows.Cell(1, 0))
	}
	if w.rows.Cell(0, 1) != "1" || w.rows.Cell(1, 2) != "Bob" {
		t.Fatalf("data columns shifted incorrectly: %q, %q", w.rows.Cell(0, 1), w.rows.Cell(1, 2))
	}
	if frozen := w.frozenDisplayColumns(); frozen < 1 {
		t.Fatalf("row number column is not frozen: %d", frozen)
	}
}

func TestDatabaseHeaderFilterPrefill(t *testing.T) {
	w := &databaseWindow{owner: newTestState(t, testOptions(t)), browseTable: "users"}
	w.result = dbclient.Result{Columns: []string{"id", "name"}}
	w.resultColumns = []string{"id", "name"}
	w.resultFromBrowser = true
	w.rebuildResultColumns()
	w.openHeaderBrowserFilter("name")
	if w.dataPanel != databasePanelConditions || len(w.filterConditions) != 1 {
		t.Fatalf("panel=%v conditions=%+v", w.dataPanel, w.filterConditions)
	}
	condition := w.filterConditions[0]
	if condition.column != "name" || condition.operator != "contains" || !condition.enabled {
		t.Fatalf("condition = %+v", condition)
	}
	w.openHeaderBrowserFilter("name")
	if len(w.filterConditions) != 1 {
		t.Fatalf("duplicate condition added: %+v", w.filterConditions)
	}
}

func TestRedisTTLLabel(t *testing.T) {
	cases := []struct {
		millis int64
		want   string
	}{
		{-1, "无过期"},
		{45_000, "45s"},
		{90_000, "1m"},
		{7_200_000, "2h"},
		{9_000_000, "2h30m"},
		{90_000_000, "1d"},
	}
	for _, test := range cases {
		if got := redisTTLLabel(test.millis, "无过期"); got != test.want {
			t.Fatalf("redisTTLLabel(%d) = %q, want %q", test.millis, got, test.want)
		}
	}
}

func TestParseRedisKeySummaries(t *testing.T) {
	result := dbclient.Result{Rows: [][]string{{"string"}, {"-1"}, {"hash"}, {"9000"}}}
	types, ttls, err := parseRedisKeySummaries(result)
	if err != nil || len(types) != 2 || types[1] != "hash" || ttls[0] != -1 || ttls[1] != 9000 {
		t.Fatalf("types=%v ttls=%v err=%v", types, ttls, err)
	}
	if _, _, err := parseRedisKeySummaries(dbclient.Result{Rows: [][]string{{"string"}}}); err == nil {
		t.Fatal("odd reply was accepted")
	}
	if _, _, err := parseRedisKeySummaries(dbclient.Result{Rows: [][]string{{"string", "extra"}, {"-1", "x"}}}); err == nil {
		t.Fatal("multi-column reply was accepted")
	}
}

func TestParseRedisInfoKeyspace(t *testing.T) {
	text := "# Keyspace\r\ndb0:keys=3,expires=1,avg_ttl=0\r\ndb5:keys=10\r\n"
	counts := parseRedisInfoKeyspace(text)
	if len(counts) != 2 || counts[0] != 3 || counts[5] != 10 {
		t.Fatalf("counts = %v", counts)
	}
}

func TestDatabaseRedisDetailPaneSelection(t *testing.T) {
	w := &databaseWindow{profile: databaseProfile{Kind: dbclient.Redis}}
	w.result = dbclient.Result{
		Columns: []string{"Key", "Type", "TTL", "Value"},
		Rows:    [][]string{{"key:one", "string", "-1", "value"}},
	}
	w.resultColumns = []string{"Key", "Type", "TTL", "Value"}
	w.rows.rows = &w.result.Rows
	w.rebuildResultColumns()
	seedRedisSelection(t, w, "string")
	if key, kind, ttl, ok := w.selectedRedisInspection(); !ok || key != "key:one" || kind != "string" || ttl != "-1" {
		t.Fatalf("inspection = %q %q %q %v", key, kind, ttl, ok)
	}
	w.redisBrowser.selected = "key:other"
	w.redisBrowser.selectedSet = true
	if _, _, _, ok := w.selectedRedisInspection(); ok {
		t.Fatal("stale inspection was accepted for another key")
	}
}

func TestDatabaseRedisDatabaseSwitch(t *testing.T) {
	w := &databaseWindow{profile: databaseProfile{Kind: dbclient.Redis}}
	w.resetRedisBrowser()
	if w.redisBrowser.database != 0 {
		t.Fatalf("initial database = %d", w.redisBrowser.database)
	}
	// 没有客户端时切换是安全的空操作。
	w.switchRedisDatabase(3)
	if w.redisBrowser.database != 0 {
		t.Fatalf("switch without client changed database to %d", w.redisBrowser.database)
	}
	if number, ok := redisDatabaseRowNumber("db3"); !ok || number != 3 {
		t.Fatalf("redisDatabaseRowNumber(db3) = %d %v", number, ok)
	}
	if _, ok := redisDatabaseRowNumber("db16"); ok {
		t.Fatal("db16 was accepted")
	}
}
