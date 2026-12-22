package workbench

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/text"
	"github.com/vivaui/viva/ui"
	"github.com/vivaui/viva/ui/pagination"
	"github.com/vivaui/viva/ui/textview"
	"motty/internal/dbclient"
	layoutcore "motty/internal/workspace"
	"slices"
)

func databaseTabFixture(t *testing.T, state *State, id uint32, name, database string) *databaseWindow {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	window := &databaseWindow{
		owner: state, id: id, embedded: true, ctx: ctx, cancel: cancel,
		profile:      databaseProfile{ID: name, Name: name, Kind: dbclient.MySQL, Address: "127.0.0.1:3306", Database: database},
		exportFormat: "csv", exportScope: "current",
		inspectorTextView: &textview.View{},
		browserSidebar:    ui.SplitterState{Pos: 224},
		pagination:        pagination.State{Page: 1, PageSize: 50},
		schemaTables:      make(map[string][]string),
		schemaExpanded:    make(map[string]bool),
		schemaLoaded:      make(map[string]bool),
		previewRow:        -1,
	}
	window.initBrowserSchemaTree()
	window.schemaSearchField.Bind(&window.schemaSearch)
	window.filterField.Bind(&window.filterText)
	window.pagination.Jumper().Bind(&window.pageJump)
	window.rows.rows = &window.displayRows
	state.database.windows = append(state.database.windows, window)
	t.Cleanup(func() {
		if !window.closed {
			window.close()
		}
	})
	return window
}

func drainDatabasePosts(t *testing.T, posted <-chan func(), ready func() bool) {
	t.Helper()
	deadline := time.NewTimer(3 * time.Second)
	defer deadline.Stop()
	for !ready() {
		select {
		case run := <-posted:
			run()
		case <-deadline.C:
			t.Fatal("database did not finish its posted work")
		}
	}
}

func TestDatabaseNavigationHitIsPainted(t *testing.T) {
	state := newTestState(t, testOptions(t))
	canvas, _ := paintedTexts(state)
	hit, ok := hitByID(canvas, hitDatabases)
	if !ok {
		t.Fatal("database navigation hit was not painted")
	}
	if hit.Label != state.messages.Database.Title || hit.Role != gfx.RoleMenuItem {
		t.Fatalf("database navigation hit = %+v", hit)
	}
}

func TestDatabaseOpensAsAnEmbeddedTabAndLoadsSchema(t *testing.T) {
	options := testOptions(t)
	posted := make(chan func(), 32)
	options.Post = func(run func()) { posted <- run }
	options.Invalidate = func() {}
	nativeWindows := 0
	options.OpenContentWindow = func(app.Config, *gfx.Canvas) (*app.ContentWindow, error) {
		nativeWindows++
		return nil, errors.New("database must not open a native window")
	}
	state := newTestState(t, options)
	for range 4 {
		openEmptyTab(state)
	}
	state.Click(hitTabList.At(int(state.workspaceTabs[0].ID)))

	client := &scriptedDatabaseClient{kind: dbclient.MySQL}
	client.query = func(_ context.Context, statement string, _ int) (dbclient.Result, error) {
		switch {
		case statement == "SHOW DATABASES":
			return dbclient.Result{Columns: []string{"Database"}, Rows: [][]string{{"app"}, {"audit"}}}, nil
		case statement == "SHOW TABLES FROM `app`":
			return dbclient.Result{Columns: []string{"Tables"}, Rows: [][]string{{"users"}, {"orders"}}}, nil
		case strings.HasPrefix(statement, "SELECT COUNT(*)"):
			return dbclient.Result{Columns: []string{"count"}, Rows: [][]string{{"1"}}}, nil
		default:
			return dbclient.Result{Columns: []string{"id"}, Rows: [][]string{{"1"}}}, nil
		}
	}
	originalConnect := connectDatabaseClient
	connectDatabaseClient = func(context.Context, dbclient.Config) (databaseClient, error) { return client, nil }
	t.Cleanup(func() { connectDatabaseClient = originalConnect })

	state.openDatabaseWindow(databaseProfile{ID: "local", Name: "Local", Kind: dbclient.MySQL, Address: "127.0.0.1:3306", Database: "app"})
	if nativeWindows != 0 || state.databaseTabCount() != 1 {
		t.Fatalf("native windows=%d embedded tabs=%d", nativeWindows, state.databaseTabCount())
	}
	window := state.activeDatabaseWindow()
	if window == nil || !window.embedded || window.window != nil || state.activeSection != sectionDatabaseView {
		t.Fatalf("active database tab = %+v, section=%d", window, state.activeSection)
	}
	drainDatabasePosts(t, posted, func() bool { return window.client != nil && !window.schemaLoading && !window.running })
	if !reflect.DeepEqual(window.schemaDatabases, []string{"app", "audit"}) ||
		!reflect.DeepEqual(window.schemaTables["app"], []string{"users", "orders"}) {
		t.Fatalf("schema after connect: databases=%v tables=%v error=%q", window.schemaDatabases, window.schemaTables, window.schemaError)
	}
	if window.browseDatabase != "app" || window.browseTable != "users" {
		t.Fatalf("initial table = %s.%s, want app.users", window.browseDatabase, window.browseTable)
	}
	if input := state.DatabaseTabInput(app.TextInputContext{ID: hitDatabaseWindowBrowserSearch}); input == nil || input.Editor != &window.schemaSearch {
		t.Fatal("main window did not resolve the database search editor")
	}
	if !state.shortcutTextInput(hitDatabaseWindowBrowserSearch) {
		t.Fatal("database search was not protected from global shortcuts")
	}

	var canvas gfx.Canvas
	state.Paint(&canvas, gfx.Size{Width: 1400, Height: 900})
	if _, ok := hitByID(&canvas, databaseTabID(window.id)); !ok {
		t.Fatal("database tab was not painted in the shared bar")
	}
	if _, ok := hitByID(&canvas, hitDatabaseWindowBrowserSearch); !ok {
		t.Fatal("embedded database page did not paint its search field")
	}
	search, _ := hitByID(&canvas, hitDatabaseWindowBrowserSearch)
	refresh, ok := hitByID(&canvas, hitDatabaseWindowBrowserRefresh)
	if !ok {
		t.Fatal("embedded database page did not paint its refresh button")
	}
	for _, hit := range []gfx.Hit{search, refresh} {
		if hit.Bounds.X < state.database.tabRect.X || hit.Bounds.Y < state.database.tabRect.Y ||
			hit.Bounds.X+hit.Bounds.Width > state.database.tabRect.X+state.database.tabRect.Width ||
			hit.Bounds.Y+hit.Bounds.Height > state.database.tabRect.Y+state.database.tabRect.Height {
			t.Fatalf("sidebar control is outside the visible database tab: hit=%+v tab=%+v", hit, state.database.tabRect)
		}
	}
	texts := make(map[string]int)
	for _, item := range canvas.Texts() {
		texts[item.Value]++
	}
	if texts["app"] == 0 || texts["users"] == 0 {
		t.Fatalf("database tree labels were not painted: %v", texts)
	}
	if texts[window.profile.Address] != 1 {
		t.Fatalf("address painted %d times, want only the sidebar copy", texts[window.profile.Address])
	}
	title := state.databaseTabTitle(window)
	if title != state.windowBarTitle() || !strings.Contains(title, state.messages.Database.KindMySQL) {
		t.Fatalf("window title = %q, want the tab title containing the %s kind", title, state.messages.Database.KindMySQL)
	}

	state.openDatabaseWindow(window.profile)
	if state.databaseTabCount() != 1 || state.activeDatabaseWindow() != window {
		t.Fatal("opening the same profile duplicated or replaced its tab")
	}
	state.Click(databaseTabCloseID(window.id))
	wantSection := sectionHosts
	if state.deck.ActiveWorkspace() != 0 {
		wantSection = sectionTerminal
	}
	if !window.closed || window.client != nil || state.databaseTabCount() != 0 || state.activeSection != wantSection {
		t.Fatalf("closed=%t client=%v tabs=%d section=%d, want %d", window.closed, window.client, state.databaseTabCount(), state.activeSection, wantSection)
	}
}

func TestDatabaseSchemaSurvivesTableEnumerationFailure(t *testing.T) {
	options := testOptions(t)
	posted := make(chan func(), 8)
	options.Post = func(run func()) { posted <- run }
	options.Invalidate = func() {}
	state := newTestState(t, options)
	window := databaseTabFixture(t, state, 501, "Local", "app")
	client := &scriptedDatabaseClient{kind: dbclient.MySQL}
	client.query = func(_ context.Context, statement string, _ int) (dbclient.Result, error) {
		if statement == "SHOW DATABASES" {
			return dbclient.Result{Columns: []string{"Database"}, Rows: [][]string{{"app"}, {"audit"}}}, nil
		}
		return dbclient.Result{}, errors.New("table enumeration denied")
	}
	window.client = client
	state.activateDatabaseTab(window.id)
	window.loadBrowserSchema("")
	drainDatabasePosts(t, posted, func() bool { return !window.schemaLoading })
	if !reflect.DeepEqual(window.schemaDatabases, []string{"app", "audit"}) || len(window.schemaRows) != 2 {
		t.Fatalf("databases=%v rows=%+v error=%q", window.schemaDatabases, window.schemaRows, window.schemaError)
	}
	if !strings.Contains(window.schemaError, "table enumeration denied") {
		t.Fatalf("table error = %q", window.schemaError)
	}
	var canvas gfx.Canvas
	state.Paint(&canvas, gfx.Size{Width: 1400, Height: 900})
	foundDatabase := false
	for _, item := range canvas.Texts() {
		if item.Value == "app" {
			foundDatabase = true
			break
		}
	}
	if !foundDatabase {
		t.Fatal("successfully enumerated databases disappeared after the table query failed")
	}
}

func fourTabs(t *testing.T) (*State, []layoutcore.WorkspaceID) {
	t.Helper()
	state := newTestState(t, testOptions(t))
	for range 4 {
		openEmptyTab(state)
	}
	state.Paint(&gfx.Canvas{}, gfx.Size{Width: 1400, Height: 900})
	var ids []layoutcore.WorkspaceID
	for _, tab := range state.deck.Workspaces(nil) {
		ids = append(ids, tab.ID)
	}
	return state, ids
}

func windowTabOrder(state *State) []windowTab {
	tabs := make([]windowTab, 0, state.windowTabCount())
	for index := 0; index < state.windowTabCount(); index++ {
		if tab, ok := state.windowTabAt(index); ok {
			tabs = append(tabs, tab)
		}
	}
	return tabs
}

func openSFTPTabFixture(t *testing.T) (*State, *Session, *sftpWindow, *workbenchSFTPRemote, string) {
	t.Helper()
	state, source, _, remote := openTestSFTP(t)
	state.openSFTPWindow(source)
	w := state.sftpWorkspace
	if w == nil {
		t.Fatal("sftpWorkspace not created")
	}
	remoteTab := w.visibleTabOn(1)
	if remoteTab == nil || remoteTab.isLocal() {
		t.Fatalf("right tab = %+v, want the remote tab", remoteTab)
	}
	waitSFTPTab(t, state, func() bool { return !remoteTab.view.busy && len(remoteTab.view.rows) == 2 })

	localDir := t.TempDir()
	localFile := filepath.Join(localDir, "local.yml")
	if err := os.WriteFile(localFile, []byte("name: local\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	localTab := w.visibleTabOn(0)
	w.navigateTab(localTab, localDir)
	waitSFTPTab(t, state, func() bool {
		return !localTab.view.busy && localTab.folder().path == localDir && len(localTab.folder().rows) == 1
	})
	return state, source, w, remote, localDir
}

func waitSFTPTab(t *testing.T, state *State, ready func() bool) {
	t.Helper()
	deadline := time.Now().Add(4 * time.Second)
	for time.Now().Before(deadline) {
		state.Wake()
		if ready() {
			return
		}
		time.Sleep(time.Millisecond)
	}
	t.Fatal("sftp workspace did not settle")
}

func pickerRowLabels(state *State) []string {
	var canvas gfx.Canvas
	state.Paint(&canvas, gfx.Size{Width: 1400, Height: 900})
	var labels []string
	for _, hit := range canvas.Hits() {
		if hit.ID.Scope() == hitCommandPaletteItems || hit.ID.Scope() == hitCommandPaletteHeaders {
			labels = append(labels, hit.Label)
		}
	}
	return labels
}

func clickPickerRow(t *testing.T, state *State, label string) {
	t.Helper()
	var canvas gfx.Canvas
	state.Paint(&canvas, gfx.Size{Width: 1400, Height: 900})
	for _, hit := range canvas.Hits() {
		if hit.ID.Scope() == hitCommandPaletteItems && hit.Label == label {
			state.Click(hit.ID)
			return
		}
	}
	t.Fatalf("the picker has no row for %q", label)
}

// clickPickerGroupHeader folds or opens one picker tree group by its label.
// A foldable header paints its hit under the items scope (declareFoldRow).
func (state *State) clickPickerGroupHeader(t *testing.T, label string) {
	t.Helper()
	var canvas gfx.Canvas
	state.Paint(&canvas, gfx.Size{Width: 1400, Height: 900})
	for _, hit := range canvas.Hits() {
		if hit.ID.Scope() == hitCommandPaletteItems && hit.Label == label {
			state.Click(hit.ID)
			return
		}
	}
	t.Fatalf("the picker has no group header for %q", label)
}

func TestDatabaseTabsShareOrderCyclingAndCloseSelection(t *testing.T) {
	state, tabs := fourTabs(t)
	native := databaseTabFixture(t, state, 604, "Native", "")
	native.embedded = false
	first := databaseTabFixture(t, state, 601, "First", "")
	second := databaseTabFixture(t, state, 602, "Second", "")
	state.Click(hitSettings)

	want := []windowTab{
		{kind: windowTabWorkspace, id: uint32(tabs[0])},
		{kind: windowTabWorkspace, id: uint32(tabs[1])},
		{kind: windowTabWorkspace, id: uint32(tabs[2])},
		{kind: windowTabWorkspace, id: uint32(tabs[3])},
		{kind: windowTabDatabase, id: first.id},
		{kind: windowTabDatabase, id: second.id},
		{kind: windowTabSettings},
	}
	if got := windowTabOrder(state); !reflect.DeepEqual(got, want) {
		t.Fatalf("tab order = %+v, want %+v", got, want)
	}
	if !state.moveSettingsTab(5) {
		t.Fatal("could not move settings after the database tabs")
	}
	want = []windowTab{
		{kind: windowTabWorkspace, id: uint32(tabs[0])},
		{kind: windowTabWorkspace, id: uint32(tabs[1])},
		{kind: windowTabWorkspace, id: uint32(tabs[2])},
		{kind: windowTabWorkspace, id: uint32(tabs[3])},
		{kind: windowTabDatabase, id: first.id},
		{kind: windowTabSettings},
		{kind: windowTabDatabase, id: second.id},
	}
	if got := windowTabOrder(state); !reflect.DeepEqual(got, want) {
		t.Fatalf("settings anchor order = %+v, want %+v", got, want)
	}

	state.activateTopTab(len(tabs))
	if state.activeDatabaseWindow() != first || !state.cycleWindowTabs(1) || state.activeSection != sectionSettings {
		t.Fatalf("cycling from first database: section=%d", state.activeSection)
	}
	if !state.cycleWindowTabs(1) || state.activeDatabaseWindow() != second {
		t.Fatalf("cycling from settings: section=%d", state.activeSection)
	}
	state.activateDatabaseTab(first.id)
	state.requestCloseDatabaseTab(first)
	if state.activeDatabaseWindow() != second {
		t.Fatalf("closing first database selected %+v", state.activeDatabaseWindow())
	}
	state.requestCloseDatabaseTab(second)
	if state.activeSection != sectionSettings || state.databaseTabCount() != 0 {
		t.Fatalf("closing last database: section=%d tabs=%d", state.activeSection, state.databaseTabCount())
	}
}

func TestDatabaseTabRemainsReachableInVerticalTabs(t *testing.T) {
	state := newTestState(t, testOptions(t))
	openEmptyTab(state)
	window := databaseTabFixture(t, state, 701, "Local", "")
	state.setTabOrientation(tabsVertical)
	state.activateDatabaseTab(window.id)
	var canvas gfx.Canvas
	state.Paint(&canvas, gfx.Size{Width: 1000, Height: 700})
	if state.verticalTabs.bounds.Width <= 0 || state.database.tabRect.X < state.verticalTabs.bounds.X+state.verticalTabs.bounds.Width {
		t.Fatalf("vertical tabs=%+v database=%+v", state.verticalTabs.bounds, state.database.tabRect)
	}
	if !state.fileTabVerticalRailAt(state.verticalTabs.bounds.X+10, state.verticalTabs.bounds.Y+10) {
		t.Fatal("database page did not reserve the vertical tab rail")
	}
	if got := state.activeTopTabFocusHit(); got != hitDatabaseWindowBrowserSearch {
		t.Fatalf("database tab focus = %v, want search", got)
	}
}

func TestDatabaseAndFileTabsShareVerticalTabCycling(t *testing.T) {
	state, _, _, _, _ := openSFTPTabFixture(t)
	openEmptyTab(state)
	window := databaseTabFixture(t, state, 702, "Local", "")
	state.setTabOrientation(tabsVertical)
	state.setVerticalTabsGrouping(true)
	state.activateDatabaseTab(window.id)

	workspaceCount := len(state.visualWorkspaceTabs())
	if got, want := state.topTabCount(), workspaceCount+1; got != want {
		t.Fatalf("vertical tab count = %d, want %d", got, want)
	}
	if !state.activateTopTab(workspaceCount) || state.activeDatabaseWindow() != window {
		t.Fatal("database tab was not reachable by its vertical tab index")
	}
	if !state.cycleWindowTabs(1) || state.activeSection != sectionSFTP {
		t.Fatal("cycling forward from the database did not select the file tab")
	}
	if !state.cycleWindowTabs(1) || state.activeSection != sectionTerminal {
		t.Fatal("cycling forward from the file tab did not select a workspace")
	}
	if !state.activateTopTab(workspaceCount - 1) {
		t.Fatal("last workspace was not reachable by its vertical tab index")
	}
	if !state.cycleWindowTabs(1) || state.activeDatabaseWindow() != window {
		t.Fatal("cycling forward from the workspace did not select the database")
	}
}

func TestClosingSFTPTabSelectsNeighboringDatabaseTab(t *testing.T) {
	state, _, w, _, _ := openSFTPTabFixture(t)
	window := databaseTabFixture(t, state, 801, "Local", "")
	state.openTerminalOnlyHome()
	state.activateDatabaseTab(window.id)
	remoteTab := w.visibleTabOn(1)
	if remoteTab == nil || remoteTab.isLocal() {
		t.Fatalf("right pane tab = %+v, want the remote tab", remoteTab)
	}
	w.requestClosePaneTab(1, remoteTab.id)
	w.requestClosePaneTab(0, w.visibleTabOn(0).id)
	if state.activeDatabaseWindow() != window {
		t.Fatalf("closing file tabs selected section %d, want database %d", state.activeSection, window.id)
	}
}

func TestNewTabPickerListsAndOpensSavedDatabaseProfiles(t *testing.T) {
	options := testOptions(t)
	posted := make(chan func(), 8)
	options.Post = func(run func()) { posted <- run }
	options.Invalidate = func() {}
	state := newTestState(t, options)
	state.database.profiles = []databaseProfile{
		{ID: "cache", Name: "Prod Cache", Kind: dbclient.Redis, Address: "10.0.0.2:6379"},
		{ID: "orders", Name: "Orders", Kind: dbclient.MySQL, Address: "10.0.0.1:3306", Database: "orders"},
	}

	state.Click(hitNewTab)
	if state.modal != modalCommandPalette || !state.commandPalette.connect {
		t.Fatalf("modal=%d connect=%v", state.modal, state.commandPalette.connect)
	}
	rows := pickerRowLabels(state)
	if len(rows) == 0 || rows[len(rows)-1] != state.messages.Database.SidebarGroup {
		t.Fatalf("picker rows = %v, want the database group header last", rows)
	}
	// A search reaches the rows inside the closed group, headed by no group.
	state.commandPalette.search.Insert("orders")
	state.refreshCommandPalette()
	if got := pickerRowLabels(state); !slices.Equal(got, []string{"Orders"}) {
		t.Fatalf("search rows = %v", got)
	}
	state.commandPalette.search.ReplaceRange(text.Range{Start: 0, End: state.commandPalette.search.RuneCount()}, "")
	state.refreshCommandPalette()

	// Opening the group lists its profiles under it.
	state.Click(hitNewTab)
	state.clickPickerGroupHeader(t, state.messages.Database.SidebarGroup)
	rows = pickerRowLabels(state)
	if !slices.Equal(rows[len(rows)-3:], []string{state.messages.Database.SidebarGroup, "Orders", "Prod Cache"}) {
		t.Fatalf("picker rows = %v, want the database group with its profiles last", rows)
	}

	clickPickerRow(t, state, "Prod Cache")
	if state.modal != modalNone {
		t.Fatalf("modal=%d: choosing a profile must close the picker", state.modal)
	}
	if state.activeSection != sectionDatabaseView || state.databaseTabCount() != 1 {
		t.Fatalf("section=%d tabs=%d", state.activeSection, state.databaseTabCount())
	}
	window := state.activeDatabaseWindow()
	if window == nil || window.profile.ID != "cache" {
		t.Fatalf("active window = %+v", window)
	}
}
