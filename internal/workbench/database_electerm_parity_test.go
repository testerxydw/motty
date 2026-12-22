package workbench

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/headless"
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

// 点击数据列标题应在升序、降序、取消之间循环，并把变化写进服务端 ORDER BY。
func TestDatabaseHeaderClickCyclesSort(t *testing.T) {
	client := &fakeDatabaseClient{kind: dbclient.MySQL, onQuery: func(statement string) dbclient.Result {
		if strings.HasPrefix(statement, "SELECT COUNT(*)") {
			return dbclient.Result{Columns: []string{"count"}, Rows: [][]string{{"2"}}}
		}
		return dbclient.Result{Columns: []string{"id", "name"}, Rows: [][]string{{"1", "Alice"}, {"2", "Bob"}}}
	}}
	w, posted := sessionFixture(t, dbclient.MySQL, client)
	w.browseDatabase, w.browseTable = "motty_acc", "users"
	w.resultFromBrowser = true
	w.result = dbclient.Result{Columns: []string{"id", "name"}}
	w.resultColumns = []string{"id", "name"}
	w.rebuildResultColumns()
	state := w.owner
	state.activateDatabaseTab(w.id)

	session, err := headless.Open(app.Config{
		Title: "header sort", Width: 1400, Height: 900,
		Paint: state.Paint, OnPointer: state.Pointer, OnKey: state.Key,
		OnShortcut: state.Shortcut, OnResize: state.Resize,
	}, nil, headless.Options{Scale: 1})
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()
	if err := session.Wait(80 * time.Millisecond); err != nil {
		t.Fatal(err)
	}

	// 真实点击一次表头，验证 paint 里的 HeaderClicked 接线确实落到排序状态与查询。
	found := false
	for _, hit := range session.Snapshot().Hits {
		if hit.Role != gfx.RoleColumnHeader || hit.Label != "name" {
			continue
		}
		x, y := hit.Bounds.X+hit.Bounds.Width/2, hit.Bounds.Y+hit.Bounds.Height/2
		if err := session.Click(x, y); err != nil {
			t.Fatal(err)
		}
		found = true
		break
	}
	if !found {
		t.Fatal("name column header hit not found")
	}
	if err := session.Wait(80 * time.Millisecond); err != nil {
		t.Fatal(err)
	}
	drainDatabasePosts(t, posted, func() bool { return !w.running })
	lastDataQuery := func() string {
		for index := len(client.queries) - 1; index >= 0; index-- {
			if strings.HasPrefix(client.queries[index], "SELECT * FROM") {
				return client.queries[index]
			}
		}
		return ""
	}

	if len(w.appliedSorts) != 1 || w.appliedSorts[0].column != "name" || w.appliedSorts[0].descending {
		t.Fatalf("header click sorts = %+v, want name ascending", w.appliedSorts)
	}
	if got := lastDataQuery(); !strings.Contains(got, "ORDER BY `name` ASC") {
		t.Fatalf("last data query missing ORDER BY ASC: %s", got)
	}

	// 降序与取消沿用既有状态机：同一列再次点击的第三态由 resetBrowserSorts 落地。
	w.applyHeaderSort("name", true)
	drainDatabasePosts(t, posted, func() bool { return !w.running })
	if got := lastDataQuery(); !strings.Contains(got, "ORDER BY `name` DESC") {
		t.Fatalf("last data query missing ORDER BY DESC: %s", got)
	}
	w.resetBrowserSorts()
	drainDatabasePosts(t, posted, func() bool { return !w.running })
	if len(w.appliedSorts) != 0 {
		t.Fatalf("reset kept sorts: %+v", w.appliedSorts)
	}
	if got := lastDataQuery(); strings.Contains(got, "ORDER BY") {
		t.Fatalf("reset data query still ordered: %s", got)
	}
}

// 表头分隔线应能被拖动，并把新宽度写回列视图（刷新后仍在）。
func TestDatabaseHeaderColumnResizeDrag(t *testing.T) {
	client := &fakeDatabaseClient{kind: dbclient.MySQL, onQuery: func(statement string) dbclient.Result {
		return dbclient.Result{Columns: []string{"id", "name", "email"}, Rows: [][]string{{"1", "Alice", "a@example.test"}}}
	}}
	w, posted := sessionFixture(t, dbclient.MySQL, client)
	w.browseDatabase, w.browseTable = "motty_acc", "users"
	w.resultFromBrowser = true
	w.result = dbclient.Result{Columns: []string{"id", "name", "email"}}
	w.resultColumns = []string{"id", "name", "email"}
	w.resultView = databaseColumnView{columns: []databaseViewColumn{
		{name: "id", width: 200}, {name: "name", width: 200}, {name: "email", width: 200},
	}}
	w.rebuildResultColumns()
	state := w.owner
	state.activateDatabaseTab(w.id)

	session, err := headless.Open(app.Config{
		Title: "column resize", Width: 1400, Height: 900,
		Paint: state.Paint, OnPointer: state.Pointer, OnKey: state.Key,
		OnShortcut: state.Shortcut, OnResize: state.Resize,
	}, nil, headless.Options{Scale: 1})
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()
	if err := session.Wait(80 * time.Millisecond); err != nil {
		t.Fatal(err)
	}

	divider, found := gfx.Hit{}, false
	for _, hit := range session.Snapshot().Hits {
		if hit.ID == hitDatabaseColumnResize.At(0) {
			divider, found = hit, true
			break
		}
	}
	if !found || divider.Role != gfx.RoleSeparator {
		t.Fatalf("first column divider not painted: found=%v hit=%+v", found, divider)
	}

	beforeID, beforeName := w.columns[1].Width, w.columns[2].Width
	x, y := divider.Bounds.X+divider.Bounds.Width/2, divider.Bounds.Y+divider.Bounds.Height/2
	if err := session.Press(x, y); err != nil {
		t.Fatal(err)
	}
	if err := session.Move(x+40, y); err != nil {
		t.Fatal(err)
	}
	if err := session.Release(x+40, y); err != nil {
		t.Fatal(err)
	}
	if err := session.Wait(80 * time.Millisecond); err != nil {
		t.Fatal(err)
	}
	drainDatabasePosts(t, posted, func() bool { return !w.running })

	if w.columns[1].Width <= beforeID || w.columns[2].Width >= beforeName {
		t.Fatalf("widths after dragging divider right: id=%v name=%v, want id>%v and name<%v", w.columns[1].Width, w.columns[2].Width, beforeID, beforeName)
	}
	idIndex := slices.IndexFunc(w.resultView.columns, func(column databaseViewColumn) bool { return column.name == "id" })
	nameIndex := slices.IndexFunc(w.resultView.columns, func(column databaseViewColumn) bool { return column.name == "name" })
	if idIndex < 0 || nameIndex < 0 ||
		float32(w.resultView.columns[idIndex].width) <= beforeID ||
		float32(w.resultView.columns[nameIndex].width) >= beforeName {
		t.Fatalf("dragged widths not saved in column view: %+v", w.resultView.columns)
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
