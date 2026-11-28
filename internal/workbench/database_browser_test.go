package workbench

import (
	"context"
	"encoding/hex"
	"fmt"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/headless"
	"github.com/vivaui/viva/text"
	"github.com/vivaui/viva/ui/pagination"
	"motty/internal/dbclient"
)

func TestDatabaseBrowserFilterEncodesValuesAndQuotesColumns(t *testing.T) {
	columns := []string{"id", "display name", "odd`column"}
	filter := "' OR 1=1 -- 你好"
	got := databaseBrowserFilterWhere(columns, filter)
	encoded := "CONVERT(0x" + hex.EncodeToString([]byte(filter)) + " USING utf8mb4)"
	want := " WHERE CONCAT_WS(' ', `id`, `display name`, `odd``column`) LIKE CONCAT('%', " + encoded + ", '%')"
	if got != want {
		t.Fatalf("filter SQL = %q, want %q", got, want)
	}
	if strings.Contains(got, filter) {
		t.Fatalf("filter text was interpolated into SQL: %q", got)
	}
	if got := databaseBrowserFilterWhere(columns, "  "); got != "" {
		t.Fatalf("blank filter SQL = %q", got)
	}
	if got := databaseBrowserFilterWhere([]string{""}, "value"); got != "" {
		t.Fatalf("unnamed column filter SQL = %q", got)
	}
}

func TestDatabaseBrowserOrderUsesKnownColumns(t *testing.T) {
	columns := []string{"id", "select"}
	if got := databaseBrowserOrder(columns, 0, false); got != " ORDER BY `id` ASC" {
		t.Fatalf("ascending order = %q", got)
	}
	if got := databaseBrowserOrder(columns, 1, true); got != " ORDER BY `select` DESC" {
		t.Fatalf("descending order = %q", got)
	}
	for _, column := range []int{-1, 2} {
		if got := databaseBrowserOrder(columns, column, false); got != "" {
			t.Fatalf("invalid column %d produced %q", column, got)
		}
	}
}

func TestDatabaseBrowserSchemaTreeExpandsAndFilters(t *testing.T) {
	w := &databaseWindow{
		profile:         databaseProfile{Kind: dbclient.MySQL},
		schemaDatabases: []string{"app", "audit"},
		schemaTables:    map[string][]string{"app": {"users", "orders"}, "audit": {"events"}},
		schemaExpanded:  map[string]bool{"app": true},
	}
	w.rebuildBrowserSchemaRows()
	want := []databaseSchemaRow{
		{database: "app", branch: true, expanded: true},
		{database: "app", table: "users", depth: 1},
		{database: "app", table: "orders", depth: 1},
		{database: "audit", branch: true},
	}
	if !reflect.DeepEqual(w.schemaRows, want) {
		t.Fatalf("schema rows = %+v, want %+v", w.schemaRows, want)
	}
	w.schemaSearch = *text.NewEditor("event")
	w.rebuildBrowserSchemaRows()
	want = []databaseSchemaRow{
		{database: "audit", branch: true, expanded: true},
		{database: "audit", table: "events", depth: 1},
	}
	if !reflect.DeepEqual(w.schemaRows, want) {
		t.Fatalf("filtered schema rows = %+v, want %+v", w.schemaRows, want)
	}
}

func TestDatabaseBrowserPaginationClampsAndTrimsLookahead(t *testing.T) {
	withRemoteWindowApplication(t, func(application *app.Application, host *remoteWindowHost) {
		state := newTestState(t, testOptions(t))
		ctx, cancel := context.WithCancel(context.Background())
		client := &fakeDatabaseClient{kind: dbclient.MySQL}
		client.onQuery = func(statement string) dbclient.Result {
			if strings.HasPrefix(statement, "SELECT COUNT(*)") {
				return dbclient.Result{Columns: []string{"count"}, Rows: [][]string{{"3"}}}
			}
			rows := make([][]string, 51)
			for index := range rows {
				rows[index] = []string{strconv.Itoa(index + 1)}
			}
			return dbclient.Result{Columns: []string{"id"}, Rows: rows, Truncated: true, Notice: "lookahead"}
		}
		w := &databaseWindow{
			owner: state, profile: databaseProfile{ID: "browser", Kind: dbclient.MySQL}, client: client,
			ctx: ctx, cancel: cancel, browseDatabase: "app", browseTable: "users",
			resultColumns: []string{"id"}, pagination: pagination.State{Page: 3, PageSize: 50},
			browseSortColumn: -1, previewRow: -1,
		}
		w.rows.rows = &w.result.Rows
		window, err := application.OpenContentWindow(w.config(), nil)
		if err != nil {
			t.Fatal(err)
		}
		w.window = window
		state.databaseWindows = append(state.databaseWindows, w)
		defer w.close()
		w.browseMySQLData()
		host.until(t, func() bool { return !w.running && len(w.result.Rows) > 0 })
		if w.pagination.Page != 1 || w.resultTotal != 3 || len(w.result.Rows) != 50 {
			t.Fatalf("page=%d total=%d rows=%d", w.pagination.Page, w.resultTotal, len(w.result.Rows))
		}
		if w.result.Truncated || w.result.Notice != "" {
			t.Fatalf("lookahead markers survived trimming: %+v", w.result)
		}
		wantQueries := []string{
			"SELECT COUNT(*) FROM `app`.`users`",
			"SELECT * FROM `app`.`users` LIMIT 51 OFFSET 0",
		}
		if !reflect.DeepEqual(client.queries, wantQueries) {
			t.Fatalf("queries = %q, want %q", client.queries, wantQueries)
		}
	})
}

func TestDatabaseBrowserStructureKeepsDataAndReportsOwnErrors(t *testing.T) {
	withRemoteWindowApplication(t, func(application *app.Application, host *remoteWindowHost) {
		state := newTestState(t, testOptions(t))
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		client := &fakeDatabaseClient{
			kind:   dbclient.MySQL,
			result: dbclient.Result{Columns: []string{"Table", "Create Table"}, Rows: [][]string{{"users", "CREATE TABLE `users` (`id` int)"}}},
		}
		w := &databaseWindow{
			owner: state, profile: databaseProfile{ID: "browser", Kind: dbclient.MySQL}, client: client,
			ctx: ctx, cancel: cancel, browseDatabase: "app", browseTable: "users",
			result: dbclient.Result{Columns: []string{"id"}, Rows: [][]string{{"7"}}}, resultColumns: []string{"id"},
			resultError: "data error", browseSortColumn: -1, previewRow: -1,
		}
		w.rows.rows = &w.result.Rows
		w.rebuildResultColumns()
		window, err := application.OpenContentWindow(w.config(), nil)
		if err != nil {
			t.Fatal(err)
		}
		w.window = window
		state.databaseWindows = append(state.databaseWindows, w)
		defer w.close()
		w.showMySQLStructure("app", "users")
		host.until(t, func() bool { return !w.running && w.structureText != "" })
		if w.browserTab != databaseBrowserStructure || !strings.Contains(w.structureText, "CREATE TABLE") {
			t.Fatalf("structure result = tab %d, %q", w.browserTab, w.structureText)
		}
		if !reflect.DeepEqual(w.result.Rows, [][]string{{"7"}}) || w.resultError != "data error" || w.structureError != "" {
			t.Fatalf("structure query changed data state: %+v", w)
		}
	})
}

func TestDatabaseBrowserNativeWindowPaintsNavigationAndRoutesInputs(t *testing.T) {
	withRemoteWindowApplication(t, func(application *app.Application, host *remoteWindowHost) {
		state := newTestState(t, testOptions(t))
		ctx, cancel := context.WithCancel(context.Background())
		w := &databaseWindow{
			owner: state, profile: databaseProfile{Kind: dbclient.MySQL, Name: "Local", Address: "127.0.0.1:3306"}, ctx: ctx, cancel: cancel,
			schemaDatabases: []string{"app"}, schemaTables: map[string][]string{"app": {"users"}}, schemaExpanded: map[string]bool{"app": true},
			browseDatabase: "app", browseTable: "users", resultColumns: []string{"id", "name"},
			filterOpen: true,
			result:     dbclient.Result{Columns: []string{"id", "name"}, Rows: [][]string{{"1", "Ada"}}}, resultTotal: 1,
			pagination: pagination.State{Page: 1, PageSize: 50}, browseSortColumn: -1, previewRow: -1,
		}
		w.initBrowserSchemaTree()
		w.schemaSearchField.Bind(&w.schemaSearch)
		w.filterField.Bind(&w.filterText)
		w.pagination.Jumper().Bind(&w.pageJump)
		w.rebuildBrowserSchemaRows()
		w.rebuildResultColumns()
		w.rows.rows = &w.result.Rows
		window, err := application.OpenContentWindow(w.config(), nil)
		if err != nil {
			t.Fatal(err)
		}
		w.window = window
		state.databaseWindows = append(state.databaseWindows, w)
		defer w.close()
		config := host.windows[0].config
		driver := nativeWindowDriver(t, config)
		if err := driver.Resize(databaseWindowMinWidth, databaseWindowMinHeight); err != nil {
			t.Fatal(err)
		}
		if err := driver.Paint(); err != nil {
			t.Fatal(err)
		}
		for _, problem := range headless.CheckLayout(driver.Snapshot()) {
			t.Errorf("database browser layout: %s %q %s at %+v", problem.Kind, problem.Text, problem.Detail, problem.Bounds)
		}
		snapshot := driver.Snapshot()
		for _, id := range []gfx.ID{
			hitDatabaseWindowBrowserSearch, hitDatabaseWindowBrowserRefresh, hitDatabaseWindowBrowserFilter, hitDatabaseWindowFilterText,
			hitDatabaseWindowRows.At(0), hitDatabaseWindowPageJump,
		} {
			if !slices.ContainsFunc(snapshot.Hits, func(hit gfx.Hit) bool { return hit.ID == id }) {
				t.Fatalf("database browser did not paint control %v", id)
			}
		}
		for _, test := range []struct {
			name   string
			id     gfx.ID
			editor *text.Editor
		}{
			{"schema search", hitDatabaseWindowBrowserSearch, &w.schemaSearch},
			{"filter", hitDatabaseWindowFilterText, &w.filterText},
			{"page jump", hitDatabaseWindowPageJump, &w.pageJump},
		} {
			input := config.TextInput(app.TextInputContext{ID: test.id})
			if input == nil || input.Editor != test.editor {
				t.Fatalf("%s input %v was not routed to its editor", test.name, test.id)
			}
		}
	})
}

type synchronizedDatabaseClient struct {
	kind    dbclient.Kind
	query   func(context.Context, string) (dbclient.Result, error)
	mu      sync.Mutex
	queries []string
}

func (client *synchronizedDatabaseClient) Query(ctx context.Context, statement string, _ int) (dbclient.Result, error) {
	client.mu.Lock()
	client.queries = append(client.queries, statement)
	client.mu.Unlock()
	return client.query(ctx, statement)
}

func (client *synchronizedDatabaseClient) statements() []string {
	client.mu.Lock()
	defer client.mu.Unlock()
	return slices.Clone(client.queries)
}

func (client *synchronizedDatabaseClient) Exec(context.Context, string) (dbclient.Result, error) {
	return dbclient.Result{}, fmt.Errorf("unexpected write")
}

func (client *synchronizedDatabaseClient) ExecParams(context.Context, string, ...any) (dbclient.Result, error) {
	return dbclient.Result{}, fmt.Errorf("unexpected parameterized write")
}

func (client *synchronizedDatabaseClient) Close() error { return nil }
func (client *synchronizedDatabaseClient) Kind() dbclient.Kind {
	return client.kind
}

func TestDatabaseBrowserTreeClickLoadsTablesAndPaintsRows(t *testing.T) {
	options := testOptions(t)
	posted := make(chan func(), 16)
	options.Post = func(run func()) { posted <- run }
	options.Invalidate = func() {}
	state := newTestState(t, options)
	window := databaseTabFixture(t, state, 904, "Local", "")
	queryStarted, releaseQuery := make(chan struct{}), make(chan struct{})
	defer func() {
		select {
		case <-releaseQuery:
		default:
			close(releaseQuery)
		}
	}()
	var queryOnce sync.Once
	client := &synchronizedDatabaseClient{kind: dbclient.MySQL}
	client.query = func(_ context.Context, statement string) (dbclient.Result, error) {
		switch {
		case statement == "SHOW DATABASES":
			return dbclient.Result{Columns: []string{"Database"}, Rows: [][]string{{"app"}}}, nil
		case statement == "SHOW TABLES FROM `app`":
			return dbclient.Result{Columns: []string{"Tables"}, Rows: [][]string{{"users"}}}, nil
		case strings.HasPrefix(statement, "SELECT COUNT(*)"):
			queryOnce.Do(func() { close(queryStarted) })
			<-releaseQuery
			return dbclient.Result{Columns: []string{"count"}, Rows: [][]string{{"1"}}}, nil
		case strings.HasPrefix(statement, "SELECT * FROM `app`.`users`"):
			return dbclient.Result{Columns: []string{"id", "name"}, Rows: [][]string{{"1", "Ada"}}}, nil
		default:
			return dbclient.Result{}, fmt.Errorf("unexpected query %q", statement)
		}
	}
	window.client = client
	window.refreshBrowserSchema()
	drainDatabasePosts(t, posted, func() bool { return !window.schemaLoading })
	if !reflect.DeepEqual(window.schemaDatabases, []string{"app"}) {
		t.Fatalf("loaded databases = %v, error=%q", window.schemaDatabases, window.schemaError)
	}
	driver := nativeWindowDriver(t, window.config())
	if err := driver.Resize(1400, 900); err != nil {
		t.Fatal(err)
	}
	if err := driver.Paint(); err != nil {
		t.Fatal(err)
	}
	driverClick(t, driver, driverHit(t, driver, "app", gfx.RoleButton))
	drainDatabasePosts(t, posted, func() bool { return !window.schemaLoading })
	if err := driver.Paint(); err != nil {
		t.Fatal(err)
	}
	driverClick(t, driver, driverHit(t, driver, "users", gfx.RoleButton))
	select {
	case <-queryStarted:
	case <-time.After(3 * time.Second):
		t.Fatal("table data query did not start")
	}
	if err := driver.Paint(); err != nil {
		t.Fatal(err)
	}
	if !slices.ContainsFunc(driver.Snapshot().Texts, func(text gfx.Text) bool { return text.Value == window.owner.messages.Database.Running }) {
		t.Fatal("running table query did not show its loading state")
	}
	if slices.ContainsFunc(driver.Snapshot().Texts, func(text gfx.Text) bool { return text.Value == window.owner.messages.Database.SelectTableHint }) {
		t.Fatal("running table query still showed the select-table hint")
	}
	close(releaseQuery)
	drainDatabasePosts(t, posted, func() bool { return !window.running })
	if err := driver.Paint(); err != nil {
		t.Fatal(err)
	}
	if window.browseDatabase != "app" || window.browseTable != "users" || !reflect.DeepEqual(window.result.Rows, [][]string{{"1", "Ada"}}) {
		t.Fatalf("table selection or result = %s.%s %+v, error=%q", window.browseDatabase, window.browseTable, window.result, window.resultError)
	}
	if !slices.ContainsFunc(driver.Snapshot().Hits, func(candidate gfx.Hit) bool { return candidate.ID == hitDatabaseWindowRows.At(0) }) {
		t.Fatalf("result control %v was not painted", hitDatabaseWindowRows.At(0))
	}
	for _, value := range []string{"id", "name", "Ada"} {
		if !slices.ContainsFunc(driver.Snapshot().Texts, func(text gfx.Text) bool { return text.Value == value }) {
			t.Fatalf("result text %q was not painted", value)
		}
	}
	statements := client.statements()
	for _, want := range []string{"SHOW TABLES FROM `app`", "SELECT COUNT(*) FROM `app`.`users`", "SELECT * FROM `app`.`users` LIMIT 51 OFFSET 0"} {
		if !slices.Contains(statements, want) {
			t.Fatalf("queries %q do not contain %q", statements, want)
		}
	}
	if err := driver.Resize(900, 600); err != nil {
		t.Fatal(err)
	}
	for _, label := range []string{"app", "users"} {
		driverHit(t, driver, label, gfx.RoleButton)
	}
}

func TestDatabaseBrowserQueuesSchemaLoadForAnotherDatabase(t *testing.T) {
	options := testOptions(t)
	posted := make(chan func(), 8)
	options.Post = func(run func()) { posted <- run }
	options.Invalidate = func() {}
	state := newTestState(t, options)
	window := databaseTabFixture(t, state, 905, "Local", "")
	window.schemaDatabases = []string{"app", "audit"}
	window.rebuildBrowserSchemaRows()
	started, release := make(chan struct{}), make(chan struct{})
	var once sync.Once
	client := &synchronizedDatabaseClient{kind: dbclient.MySQL}
	client.query = func(_ context.Context, statement string) (dbclient.Result, error) {
		if statement == "SHOW TABLES FROM `app`" {
			once.Do(func() { close(started) })
			<-release
		}
		return dbclient.Result{Columns: []string{"Tables"}, Rows: [][]string{{"events"}}}, nil
	}
	window.client = client
	window.chooseBrowserSchemaRow(0)
	select {
	case <-started:
	case <-time.After(3 * time.Second):
		t.Fatal("first schema query did not start")
	}
	window.chooseBrowserSchemaRow(1)
	close(release)
	drainDatabasePosts(t, posted, func() bool {
		return !window.schemaLoading && window.schemaLoaded["audit"]
	})
	if !reflect.DeepEqual(window.schemaTables["audit"], []string{"events"}) {
		t.Fatalf("second database tables = %v, queries=%q", window.schemaTables["audit"], client.statements())
	}
}

func TestDatabaseBrowserReplacesRunningQueryWhenTableChanges(t *testing.T) {
	options := testOptions(t)
	posted := make(chan func(), 16)
	options.Post = func(run func()) { posted <- run }
	options.Invalidate = func() {}
	state := newTestState(t, options)
	window := databaseTabFixture(t, state, 901, "Local", "app")
	started, finished := make(chan struct{}), make(chan struct{})
	var once sync.Once
	client := &synchronizedDatabaseClient{kind: dbclient.MySQL}
	client.query = func(ctx context.Context, statement string) (dbclient.Result, error) {
		if strings.HasPrefix(statement, "SELECT COUNT(*) FROM `app`.`users`") {
			once.Do(func() { close(started) })
			<-ctx.Done()
			close(finished)
			return dbclient.Result{}, ctx.Err()
		}
		if strings.HasPrefix(statement, "SELECT COUNT(*)") {
			return dbclient.Result{Columns: []string{"count"}, Rows: [][]string{{"1"}}}, nil
		}
		return dbclient.Result{Columns: []string{"id"}, Rows: [][]string{{"22"}}}, nil
	}
	window.client = client
	window.selectBrowserTable("app", "users")
	select {
	case <-started:
	case <-time.After(3 * time.Second):
		t.Fatal("initial table query did not start")
	}
	window.selectBrowserTable("app", "orders")
	select {
	case <-finished:
	case <-time.After(3 * time.Second):
		t.Fatal("switching tables did not cancel the previous query")
	}
	drainDatabasePosts(t, posted, func() bool {
		return !window.running && reflect.DeepEqual(window.result.Rows, [][]string{{"22"}})
	})
drain:
	for {
		select {
		case run := <-posted:
			run()
		default:
			break drain
		}
	}
	if window.browseTable != "orders" || window.resultError != "" || !reflect.DeepEqual(window.result.Rows, [][]string{{"22"}}) {
		t.Fatalf("replacement result: table=%q error=%q rows=%v", window.browseTable, window.resultError, window.result.Rows)
	}
	if !slices.Contains(client.statements(), "SELECT * FROM `app`.`orders` LIMIT 51 OFFSET 0") {
		t.Fatalf("replacement queries = %q", client.statements())
	}
}

func TestDatabaseBrowserRefreshReloadsSelectedDatabaseAndData(t *testing.T) {
	options := testOptions(t)
	posted := make(chan func(), 16)
	options.Post = func(run func()) { posted <- run }
	options.Invalidate = func() {}
	state := newTestState(t, options)
	window := databaseTabFixture(t, state, 902, "Local", "app")
	window.browseDatabase, window.browseTable = "audit", "events"
	window.resultColumns = []string{"id"}
	window.filterApplied = "failure"
	window.browseSortColumn, window.browseSortDescending = 0, true
	window.pagination.Page = 2
	client := &synchronizedDatabaseClient{kind: dbclient.MySQL}
	client.query = func(_ context.Context, statement string) (dbclient.Result, error) {
		switch {
		case statement == "SHOW DATABASES":
			return dbclient.Result{Columns: []string{"Database"}, Rows: [][]string{{"app"}, {"audit"}}}, nil
		case statement == "SHOW TABLES FROM `audit`":
			return dbclient.Result{Columns: []string{"Tables"}, Rows: [][]string{{"events"}, {"archive"}}}, nil
		case strings.HasPrefix(statement, "SELECT COUNT(*)"):
			return dbclient.Result{Columns: []string{"count"}, Rows: [][]string{{"75"}}}, nil
		default:
			return dbclient.Result{Columns: []string{"id"}, Rows: [][]string{{"99"}}}, nil
		}
	}
	window.client = client
	window.refreshBrowserSchema()
	drainDatabasePosts(t, posted, func() bool { return !window.schemaLoading && !window.running })
	if !reflect.DeepEqual(window.schemaTables["audit"], []string{"events", "archive"}) {
		t.Fatalf("refreshed tables = %v", window.schemaTables["audit"])
	}
	if window.browserTab != databaseBrowserData || window.browseDatabase != "audit" || window.browseTable != "events" || window.pagination.Page != 2 {
		t.Fatalf("refresh changed selection: tab=%d table=%s.%s page=%d", window.browserTab, window.browseDatabase, window.browseTable, window.pagination.Page)
	}
	if window.resultTotal != 75 || !reflect.DeepEqual(window.result.Rows, [][]string{{"99"}}) {
		t.Fatalf("refresh did not reload data: total=%d rows=%v error=%q", window.resultTotal, window.result.Rows, window.resultError)
	}
	statements := client.statements()
	if !slices.Contains(statements, "SHOW TABLES FROM `audit`") ||
		!slices.ContainsFunc(statements, func(statement string) bool {
			return strings.HasPrefix(statement, "SELECT * FROM `audit`.`events`") && strings.Contains(statement, "LIKE") && strings.HasSuffix(statement, "ORDER BY `id` DESC LIMIT 51 OFFSET 50")
		}) {
		t.Fatalf("refresh queries = %q", statements)
	}
}

func TestDatabaseBrowserCopiesSelectedPreviewCell(t *testing.T) {
	options := testOptions(t)
	options.Invalidate = func() {}
	state := newTestState(t, options)
	window := databaseTabFixture(t, state, 903, "Local", "app")
	window.result = dbclient.Result{Columns: []string{"id", "name"}, Rows: [][]string{{"1", "Ada"}}, Nulls: [][]bool{{false, false}}}
	window.resultColumns = []string{"id", "name"}
	window.previewRow, window.previewColumn = 0, 1
	var copied string
	state.options.SetClipboardText = func(value string) error { copied = value; return nil }
	state.activateDatabaseTab(window.id)
	var canvas gfx.Canvas
	state.Paint(&canvas, gfx.Size{Width: 1400, Height: 900})
	if _, ok := hitByID(&canvas, hitDatabaseWindowCopyCell); !ok {
		t.Fatal("copy cell button was not painted")
	}
	window.copyPreviewCell()
	selected, ok := window.selectedPreviewCell()
	if copied != "Ada" {
		t.Fatalf("copied %q, want Ada (selected=%q ok=%t preview=%d,%d rows=%v)", copied, selected, ok, window.previewRow, window.previewColumn, window.result.Rows)
	}
	window.result.Nulls[0][1] = true
	window.copyPreviewCell()
	if copied != state.messages.Database.NullValue {
		t.Fatalf("copied null as %q", copied)
	}
	window.previewRow = -1
	window.copyPreviewCell()
	if copied != state.messages.Database.NullValue {
		t.Fatal("copy without a selection changed the clipboard")
	}
}

func TestDatabaseBrowserRedisScanPagesAndInspectsKeys(t *testing.T) {
	options := testOptions(t)
	posted := make(chan func(), 16)
	options.Post = func(run func()) { posted <- run }
	options.Invalidate = func() {}
	state := newTestState(t, options)
	window := databaseTabFixture(t, state, 905, "Local", "")
	window.profile.Kind = dbclient.Redis
	window.profile.Address = "127.0.0.1:6379"
	var scans []string
	client := &synchronizedDatabaseClient{kind: dbclient.Redis}
	client.query = func(_ context.Context, statement string) (dbclient.Result, error) {
		switch {
		case statement == "SCAN 0 COUNT 200":
			return dbclient.Result{Columns: []string{"Cursor", "Key"}, Rows: [][]string{{"37", "session:1"}}, Cursor: "37"}, nil
		case statement == "SCAN 37 COUNT 200":
			return dbclient.Result{Columns: []string{"Cursor", "Key"}, Rows: [][]string{{"0", "users"}}, Cursor: "0"}, nil
		case statement == `TYPE "session:1"`:
			return dbclient.Result{Columns: []string{"Type"}, Rows: [][]string{{"string"}}}, nil
		case statement == `TTL "session:1"`:
			return dbclient.Result{Columns: []string{"TTL"}, Rows: [][]string{{"-1"}}}, nil
		case statement == `GET "session:1"`:
			return dbclient.Result{Columns: []string{"Value"}, Rows: [][]string{{"payload"}}}, nil
		default:
			return dbclient.Result{}, fmt.Errorf("unexpected Redis statement %q", statement)
		}
	}
	window.client = client

	// The first scan opens the browse and leaves a cursor so a next page is offered.
	window.refreshBrowserSchema()
	drainDatabasePosts(t, posted, func() bool { return !window.running })
	scans = client.statements()
	if window.redisCursor != "37" || !slices.Contains(scans, "SCAN 0 COUNT 200") {
		t.Fatalf("first scan cursor=%q queries=%v", window.redisCursor, scans)
	}
	if len(window.result.Rows) != 1 || window.result.Rows[0][1] != "session:1" {
		t.Fatalf("first scan results = %+v", window.result.Rows)
	}
	// Advancing with a live cursor issues a SCAN from that cursor.
	window.nextRedisPage()
	drainDatabasePosts(t, posted, func() bool { return !window.running })
	scans = client.statements()
	if window.redisCursor != "0" || !slices.Contains(scans, "SCAN 37 COUNT 200") {
		t.Fatalf("second scan cursor=%q queries=%v", window.redisCursor, scans)
	}
	// A cursor of "0" ends the browse: the next page is not offered again.
	if window.redisCursor != "0" {
		t.Fatalf("browse did not end after cursor 0: %q", window.redisCursor)
	}
	before := len(client.statements())
	window.nextRedisPage()
	if len(client.statements()) != before {
		t.Fatalf("next page ran after the scan ended: %v", client.statements())
	}
	// Inspect loads the selected key's type and value into the result preview.
	window.result = dbclient.Result{Columns: []string{"Cursor", "Key"}, Rows: [][]string{{"37", "session:1"}}}
	window.resultColumns = []string{"Cursor", "Key"}
	window.table.Select(0)
	window.inspectSelectedRedisKey()
	drainDatabasePosts(t, posted, func() bool { return !window.running })
	if len(window.result.Rows) != 1 || window.result.Rows[0][1] != "string" || window.result.Rows[0][3] != "payload" {
		t.Fatalf("inspect results = %+v", window.result.Rows)
	}
}

func Example_databaseBrowserFilterWhere() {
	fmt.Println(databaseBrowserFilterWhere([]string{"name"}, "O'Brien"))
	// Output:  WHERE CONCAT_WS(' ', `name`) LIKE CONCAT('%', CONVERT(0x4f27427269656e USING utf8mb4), '%')
}
