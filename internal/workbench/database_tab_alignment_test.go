package workbench

import (
	"context"
	"fmt"
	"net"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"motty/internal/dbclient"
)

func databaseTestPoint(t *testing.T, state *State, id uint32) (float32, float32) {
	t.Helper()
	for _, tab := range state.chrome.bar.tabs {
		if tab.id != databaseTabID(id) {
			continue
		}
		rect := tab.title.Rect()
		if rect.Width <= 0 || rect.Height <= 0 {
			rect = tab.box.Rect()
		}
		if rect.Width > 0 && rect.Height > 0 {
			return rect.X + min(rect.Width/2, 24), rect.Y + rect.Height/2
		}
	}
	t.Fatalf("database tab %d was not in the window bar", id)
	return 0, 0
}

func databaseTestBarRect(t *testing.T, state *State, id uint32) gfx.Rect {
	t.Helper()
	for _, tab := range state.chrome.bar.tabs {
		if tab.id == databaseTabID(id) {
			if rect := tab.box.Rect(); rect.Width > 0 && rect.Height > 0 {
				return rect
			}
		}
	}
	t.Fatalf("database tab %d was not in the window bar", id)
	return gfx.Rect{}
}

func databaseTestWorkspaceRect(t *testing.T, state *State) gfx.Rect {
	t.Helper()
	for _, tab := range state.chrome.bar.tabs {
		if tab.workspace.ID != 0 {
			if rect := tab.box.Rect(); rect.Width > 0 && rect.Height > 0 {
				return rect
			}
		}
	}
	t.Fatal("workspace tab was not in the window bar")
	return gfx.Rect{}
}

func databaseTestMenuHit(t *testing.T, driver *app.Driver, label string) gfx.Hit {
	t.Helper()
	for _, hit := range driver.Snapshot().Hits {
		if hit.Role == gfx.RoleMenuItem && hit.Label == label && !hit.Block {
			return hit
		}
	}
	t.Fatalf("context menu has no %q item", label)
	return gfx.Hit{}
}

func databaseTestClickMenu(t *testing.T, driver *app.Driver, label string) {
	t.Helper()
	hit := databaseTestMenuHit(t, driver, label)
	if hit.Disabled {
		t.Fatalf("context menu item %q is disabled", label)
	}
	if err := driver.Click(hit.Bounds.X+hit.Bounds.Width/2, hit.Bounds.Y+hit.Bounds.Height/2); err != nil {
		t.Fatal(err)
	}
	if err := driver.Paint(); err != nil {
		t.Fatal(err)
	}
}

func databaseTestMenuNames(state *State) []string {
	windows := state.databaseWindowList()
	names := make([]string, len(windows))
	for index, window := range windows {
		names[index] = window.profile.Name
	}
	return names
}

func databaseTestTabs(t *testing.T, state *State) []*databaseWindow {
	t.Helper()
	openEmptyTab(state)
	var windows []*databaseWindow
	for index, name := range []string{"A", "B", "C"} {
		windows = append(windows, databaseTabFixture(t, state, uint32(4001+index), name, "app"))
	}
	return windows
}

func databaseTestSettle(t *testing.T, driver *app.Driver) {
	t.Helper()
	if err := driver.Advance(tabGlideMotion.Duration + time.Millisecond); err != nil {
		t.Fatal(err)
	}
	if err := driver.Paint(); err != nil {
		t.Fatal(err)
	}
}

func databaseTestDrag(
	t *testing.T,
	driver *app.Driver,
	state *State,
	from uint32,
	to func(*State) (float32, float32),
) {
	t.Helper()
	if err := driver.Paint(); err != nil {
		t.Fatal(err)
	}
	x, y := databaseTestPoint(t, state, from)
	if err := driver.Press(x, y, gfx.PointerButtonPrimary); err != nil {
		t.Fatal(err)
	}
	if err := driver.Move(x+10, y); err != nil {
		t.Fatal(err)
	}
	toX, toY := to(state)
	if err := driver.Move(toX, toY); err != nil {
		t.Fatal(err)
	}
	if err := driver.Release(toX, toY, gfx.PointerButtonPrimary); err != nil {
		t.Fatal(err)
	}
}

func TestDatabaseTabHitMapsToWindowTab(t *testing.T) {
	tab, ok := databaseTabWindowTabFromHit(databaseTabID(42))
	if !ok {
		t.Fatal("database tab hit did not map")
	}
	if want := (windowTab{kind: windowTabDatabase, id: 42}); tab != want {
		t.Fatalf("databaseTabWindowTabFromHit = %+v, want %+v", tab, want)
	}
	if got := windowTabFromHit(databaseTabID(7)); got != (windowTab{kind: windowTabDatabase, id: 7}) {
		t.Fatalf("windowTabFromHit(database tab) = %+v", got)
	}
	if got := windowTabFromHit(databaseTabCloseID(7)); got != (windowTab{}) {
		t.Fatalf("windowTabFromHit(database close) = %+v, want zero", got)
	}
}

func TestDatabaseTabHoverSwitchFromHit(t *testing.T) {
	state := newTestState(t, testOptions(t))
	openEmptyTab(state)
	databaseTabFixture(t, state, 4101, "First", "app")
	second := databaseTabFixture(t, state, 4102, "Second", "app")
	now := time.Duration(0)
	state.tabHoverDelayMS = 400
	state.options.Now = func() time.Duration { return now }
	var canvas gfx.Canvas
	state.Paint(&canvas, gfx.Size{Width: 1400, Height: 900})
	state.Pointer(gfx.PointerEvent{
		Kind: gfx.PointerMove, Device: gfx.PointerMouse, Target: databaseTabID(second.id), X: 4, Y: 4,
	})
	if want := databaseTabID(second.id); state.tabHover.hit != want || windowTabFromHit(state.tabHover.hit) != (windowTab{kind: windowTabDatabase, id: second.id}) {
		t.Fatalf("hover state = %+v, want hit %v", state.tabHover, want)
	}
	now += 399 * time.Millisecond
	state.Wake()
	if state.activeSection == sectionDatabaseView {
		t.Fatal("hover switched before the delay elapsed")
	}
	now += 2 * time.Millisecond
	state.Wake()
	if state.activeDatabaseWindow() != second || state.activeSection != sectionDatabaseView {
		t.Fatalf("hover did not activate the database tab: window=%+v section=%d", state.activeDatabaseWindow(), state.activeSection)
	}
}

func TestDatabaseTabPickerShowsAndActivatesDatabaseTab(t *testing.T) {
	state := newTestState(t, testOptions(t))
	for i := 1; i <= 16; i++ {
		openNamedTestTab(t, state, fmt.Sprintf("host-%02d", i))
	}
	window := databaseTabFixture(t, state, 4201, "Report DB", "app")
	state.activateDatabaseTab(window.id)
	view := verticalTabsWindow(t, state, gfx.Size{Width: 1000, Height: 680})
	if state.tabStrip.max <= 0 {
		t.Fatalf("expected an overflowing tab strip, max=%v", state.tabStrip.max)
	}
	clickSnapshotHit(t, view, hitWindowBarTabsList)
	title := state.databaseTabTitle(window)
	databaseRow := dualLabelHit(t, view, title, gfx.RoleMenuItem)
	hostRow := dualLabelHit(t, view, "host-01", gfx.RoleMenuItem)
	if !databaseRow.Selected {
		t.Fatal("picker did not mark the database tab as active")
	}
	if hostRow.Selected {
		t.Fatal("picker marked a workspace tab active beside the database tab")
	}
	clickSnapshotHit(t, view, hostRow.ID)
	if state.activeSection == sectionDatabaseView || state.activeDatabaseWindow() != nil {
		t.Fatal("choosing a workspace row did not leave the database tab")
	}
	clickSnapshotHit(t, view, hitWindowBarTabsList)
	clickSnapshotHit(t, view, dualLabelHit(t, view, title, gfx.RoleMenuItem).ID)
	if state.activeDatabaseWindow() != window || state.activeSection != sectionDatabaseView {
		t.Fatalf("picker did not activate the database tab: window=%+v section=%d", state.activeDatabaseWindow(), state.activeSection)
	}
}

func TestMoveDatabaseTabReordersAndRejectsInvalid(t *testing.T) {
	state := newTestState(t, testOptions(t))
	var windows []*databaseWindow
	for index, name := range []string{"A", "B", "C", "D"} {
		windows = append(windows, databaseTabFixture(t, state, uint32(4301+index), name, "app"))
	}
	hidden := databaseTabFixture(t, state, 4390, "Hidden", "app")
	hidden.embedded = false
	closed := &databaseWindow{owner: state, id: 4391, embedded: true, closed: true}
	state.database.windows = append(state.database.windows, closed)
	t.Cleanup(func() {
		for index, window := range state.database.windows {
			if window == closed {
				state.database.windows = append(state.database.windows[:index], state.database.windows[index+1:]...)
				return
			}
		}
	})
	a, b, _, d := windows[0], windows[1], windows[2], windows[3]

	if !state.moveDatabaseTab(a.id, 2) {
		t.Fatal("moving A to index 2 failed")
	}
	if got, want := databaseTestMenuNames(state), []string{"B", "C", "A", "D"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("after A -> 2 = %v, want %v", got, want)
	}
	if !state.moveDatabaseTab(d.id, 0) {
		t.Fatal("moving D to index 0 failed")
	}
	if got, want := databaseTestMenuNames(state), []string{"D", "B", "C", "A"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("after D -> 0 = %v, want %v", got, want)
	}
	if !state.moveDatabaseTab(d.id, 3) {
		t.Fatal("moving D to the last index failed")
	}
	if got, want := databaseTestMenuNames(state), []string{"B", "C", "A", "D"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("after D -> 3 = %v, want %v", got, want)
	}
	for _, tc := range []struct {
		name  string
		id    uint32
		index int
	}{
		{"negative", d.id, -1},
		{"past end", d.id, 4},
		{"same place", b.id, 0},
		{"unknown window", 499999, 0},
	} {
		if state.moveDatabaseTab(tc.id, tc.index) {
			t.Fatalf("moveDatabaseTab(%s) succeeded", tc.name)
		}
	}
	if got, want := databaseTestMenuNames(state), []string{"B", "C", "A", "D"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("invalid moves changed order: %v, want %v", got, want)
	}
	foundHidden, foundClosed := false, false
	for _, window := range state.database.windows {
		if window == hidden {
			foundHidden = true
		}
		if window == closed {
			foundClosed = true
		}
	}
	if !foundHidden || !foundClosed {
		t.Fatalf("hidden/closed windows were dropped: hidden=%v closed=%v", foundHidden, foundClosed)
	}
	if state.databaseTabCount() != 4 {
		t.Fatalf("visible tab count = %d, want 4", state.databaseTabCount())
	}
}

func TestMoveDatabaseTabCarriesSettingsAnchor(t *testing.T) {
	state := newTestState(t, testOptions(t))
	openEmptyTab(state)
	workspace := state.deck.ActiveWorkspace()
	a := databaseTabFixture(t, state, 4401, "A", "app")
	b := databaseTabFixture(t, state, 4402, "B", "app")
	c := databaseTabFixture(t, state, 4403, "C", "app")
	state.openSettings()
	if !state.placeSettingsTab(3) {
		t.Fatal("could not anchor settings after B")
	}
	want := []windowTab{
		{kind: windowTabWorkspace, id: uint32(workspace)},
		{kind: windowTabDatabase, id: a.id},
		{kind: windowTabDatabase, id: b.id},
		{kind: windowTabSettings},
		{kind: windowTabDatabase, id: c.id},
	}
	if got := windowTabOrder(state); !reflect.DeepEqual(got, want) {
		t.Fatalf("initial display order = %+v, want %+v", got, want)
	}
	if !state.moveDatabaseTab(c.id, 0) {
		t.Fatal("moving C to the start failed")
	}
	want = []windowTab{
		{kind: windowTabWorkspace, id: uint32(workspace)},
		{kind: windowTabDatabase, id: c.id},
		{kind: windowTabDatabase, id: a.id},
		{kind: windowTabDatabase, id: b.id},
		{kind: windowTabSettings},
	}
	if got := windowTabOrder(state); !reflect.DeepEqual(got, want) {
		t.Fatalf("after C -> 0 = %+v, want %+v", got, want)
	}
	if !state.moveDatabaseTab(b.id, 0) {
		t.Fatal("moving B to the start failed")
	}
	want = []windowTab{
		{kind: windowTabWorkspace, id: uint32(workspace)},
		{kind: windowTabDatabase, id: b.id},
		{kind: windowTabSettings},
		{kind: windowTabDatabase, id: c.id},
		{kind: windowTabDatabase, id: a.id},
	}
	if got := windowTabOrder(state); !reflect.DeepEqual(got, want) {
		t.Fatalf("after B -> 0 = %+v, want %+v", got, want)
	}
}

func TestMoveDatabaseTabOrderSurvivesRestart(t *testing.T) {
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
			_ = conn.Close()
		}
	}()
	address := listener.Addr().String()
	state.database.profiles = []databaseProfile{
		{ID: "db_one", Name: "One", Kind: dbclient.MySQL, Address: address, Database: "app"},
		{ID: "db_two", Name: "Two", Kind: dbclient.MySQL, Address: address, Database: "app"},
		{ID: "db_three", Name: "Three", Kind: dbclient.MySQL, Address: address, Database: "app"},
	}
	first := state.newDatabaseWindow(state.database.profiles[0])
	second := state.newDatabaseWindow(state.database.profiles[1])
	third := state.newDatabaseWindow(state.database.profiles[2])
	state.database.windows = []*databaseWindow{first, second, third}
	state.database.activeTab = second.id
	state.setActiveSection(sectionDatabaseView)
	if !state.moveDatabaseTab(third.id, 0) {
		t.Fatal("moving the third tab to the start failed")
	}
	snapshot := state.snapshot()
	if want := []string{"db_three", "db_one", "db_two"}; !reflect.DeepEqual(snapshot.DatabaseOpenTabs, want) {
		t.Fatalf("snapshot open tabs = %v, want %v", snapshot.DatabaseOpenTabs, want)
	}
	if snapshot.DatabaseActiveTab != "db_two" {
		t.Fatalf("snapshot active tab = %q, want db_two", snapshot.DatabaseActiveTab)
	}
	if err := state.saveWithResult(); err != nil {
		t.Fatal(err)
	}
	restarted := newTestState(t, options)
	if got := restarted.databaseTabCount(); got != 3 {
		t.Fatalf("restored %d database tabs, want 3", got)
	}
	restored := restarted.databaseWindowList()
	for index, want := range []string{"db_three", "db_one", "db_two"} {
		if restored[index].profile.ID != want {
			t.Fatalf("restored tab %d = %q, want %q", index, restored[index].profile.ID, want)
		}
		if !restored[index].connecting {
			t.Fatalf("restored tab %q did not dial on restore", restored[index].profile.ID)
		}
	}
	if restarted.database.activeTab != restored[2].id || restarted.activeSection != sectionDatabaseView {
		t.Fatalf("restored active = %d in section %d, want %d in database view", restarted.database.activeTab, restarted.activeSection, restored[2].id)
	}
}

func TestDatabaseTabDragReordersWithinSegment(t *testing.T) {
	state := newTestState(t, testOptions(t))
	windows := databaseTestTabs(t, state)
	a, b, c := windows[0], windows[1], windows[2]
	driver := paneDriver(t, state, gfx.Size{Width: 1400, Height: 900})
	if err := driver.Paint(); err != nil {
		t.Fatal(err)
	}
	startX, startY := databaseTestPoint(t, state, a.id)
	if err := driver.Press(startX, startY, gfx.PointerButtonPrimary); err != nil {
		t.Fatal(err)
	}
	if err := driver.Move(startX+10, startY); err != nil {
		t.Fatal(err)
	}
	if !state.database.tabDrag.active || state.database.tabDrag.windowID != a.id {
		t.Fatalf("drag did not become active: %+v", state.database.tabDrag)
	}
	cRect := databaseTestBarRect(t, state, c.id)
	targetX, targetY := cRect.X+cRect.Width-2, cRect.Y+cRect.Height/2
	if err := driver.Move(targetX, targetY); err != nil {
		t.Fatal(err)
	}
	if !state.database.tabDrag.drop.valid || state.database.tabDrag.drop.index != 2 {
		t.Fatalf("drop over C = %+v, want valid index 2", state.database.tabDrag.drop)
	}
	if state.database.tabDrag.drop.zone.Width <= 0 || state.database.tabDrag.drop.zone.Height <= 0 {
		t.Fatalf("drop has no insertion zone: %+v", state.database.tabDrag.drop.zone)
	}
	if err := driver.Paint(); err != nil {
		t.Fatal(err)
	}
	if err := driver.Release(targetX, targetY, gfx.PointerButtonPrimary); err != nil {
		t.Fatal(err)
	}
	if got, want := databaseTestMenuNames(state), []string{"B", "C", "A"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("after dragging A past C = %v, want %v", got, want)
	}
	if state.activeDatabaseWindow() != a || state.activeSection != sectionDatabaseView {
		t.Fatalf("drop did not activate the moved tab: window=%+v section=%d", state.activeDatabaseWindow(), state.activeSection)
	}
	databaseTestSettle(t, driver)
	databaseTestDrag(t, driver, state, a.id, func(state *State) (float32, float32) {
		bRect := databaseTestBarRect(t, state, b.id)
		return bRect.X + 2, bRect.Y + bRect.Height/2
	})
	databaseTestSettle(t, driver)
	if got, want := databaseTestMenuNames(state), []string{"A", "B", "C"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("after dragging A back to the start = %v, want %v", got, want)
	}
}

func TestDatabaseTabDragCancelsOutsideSegment(t *testing.T) {
	state := newTestState(t, testOptions(t))
	windows := databaseTestTabs(t, state)
	a := windows[0]
	driver := paneDriver(t, state, gfx.Size{Width: 1400, Height: 900})
	if err := driver.Paint(); err != nil {
		t.Fatal(err)
	}
	x, y := databaseTestPoint(t, state, a.id)
	if err := driver.Press(x, y, gfx.PointerButtonPrimary); err != nil {
		t.Fatal(err)
	}
	if err := driver.Move(x+10, y); err != nil {
		t.Fatal(err)
	}
	workspace := databaseTestWorkspaceRect(t, state)
	outsideX, outsideY := workspace.X+2, workspace.Y+workspace.Height/2
	if err := driver.Move(outsideX, outsideY); err != nil {
		t.Fatal(err)
	}
	if state.database.tabDrag.drop.valid {
		t.Fatalf("drop over the workspace prefix was valid: %+v", state.database.tabDrag.drop)
	}
	if err := driver.Release(outsideX, outsideY, gfx.PointerButtonPrimary); err != nil {
		t.Fatal(err)
	}
	if state.activeSection == sectionDatabaseView {
		t.Fatal("a cancelled drop activated a database tab")
	}
	if got, want := databaseTestMenuNames(state), []string{"A", "B", "C"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("cancelled drop changed order: %v, want %v", got, want)
	}
}

func TestDatabaseTabDragEscapeAndDialogCancel(t *testing.T) {
	state := newTestState(t, testOptions(t))
	windows := databaseTestTabs(t, state)
	a, b, c := windows[0], windows[1], windows[2]
	driver := paneDriver(t, state, gfx.Size{Width: 1400, Height: 900})
	if err := driver.Paint(); err != nil {
		t.Fatal(err)
	}
	startDrag := func() {
		x, y := databaseTestPoint(t, state, a.id)
		if err := driver.Press(x, y, gfx.PointerButtonPrimary); err != nil {
			t.Fatal(err)
		}
		if err := driver.Move(x+10, y); err != nil {
			t.Fatal(err)
		}
		cRect := databaseTestBarRect(t, state, c.id)
		if err := driver.Move(cRect.X+cRect.Width-2, cRect.Y+cRect.Height/2); err != nil {
			t.Fatal(err)
		}
		if !state.database.tabDrag.active {
			t.Fatalf("drag did not start: %+v", state.database.tabDrag)
		}
	}
	startDrag()
	if err := driver.Key(gfx.KeyEscape, 0); err != nil {
		t.Fatal(err)
	}
	if state.database.tabDrag.active || state.database.tabDrag.pressed {
		t.Fatalf("Escape left the drag in place: %+v", state.database.tabDrag)
	}
	if err := driver.Release(databaseTestBarRect(t, state, c.id).X+2, 20, gfx.PointerButtonPrimary); err != nil {
		t.Fatal(err)
	}
	if got, want := databaseTestMenuNames(state), []string{"A", "B", "C"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("Escape still moved the tab: %v, want %v", got, want)
	}
	startDrag()
	state.openDatabaseProfileDialog("")
	if err := driver.Paint(); err != nil {
		t.Fatal(err)
	}
	if state.database.tabDrag.active || state.database.tabDrag.pressed {
		t.Fatalf("opening a dialog left the drag in place: %+v", state.database.tabDrag)
	}
	state.closeModal()
	if err := driver.Release(20, 20, gfx.PointerButtonPrimary); err != nil {
		t.Fatal(err)
	}
	if err := driver.Paint(); err != nil {
		t.Fatal(err)
	}
	startDrag()
	state.database.tabMenu = databaseTabMenu{open: true, windowID: b.id, at: gfx.Point{X: 50, Y: 50}}
	if err := driver.Paint(); err != nil {
		t.Fatal(err)
	}
	if state.database.tabDrag.active || state.database.tabDrag.pressed {
		t.Fatalf("opening a menu left the drag in place: %+v", state.database.tabDrag)
	}
	state.database.tabMenu = databaseTabMenu{}
	if err := driver.Release(20, 20, gfx.PointerButtonPrimary); err != nil {
		t.Fatal(err)
	}
	if got, want := databaseTestMenuNames(state), []string{"A", "B", "C"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("cancelled drags changed order: %v, want %v", got, want)
	}
}

func TestDatabaseTabDragDisabledInVerticalTabs(t *testing.T) {
	state := newTestState(t, testOptions(t))
	openEmptyTab(state)
	window := databaseTabFixture(t, state, 4501, "Local", "app")
	state.setTabOrientation(tabsVertical)
	state.Pointer(gfx.PointerEvent{
		Kind: gfx.PointerDown, Button: gfx.PointerButtonPrimary, Target: databaseTabID(window.id), X: 100, Y: 20,
	})
	state.Pointer(gfx.PointerEvent{
		Kind: gfx.PointerMove, Button: gfx.PointerButtonPrimary, Target: databaseTabID(window.id), X: 220, Y: 20,
	})
	if state.database.tabDrag.pressed || state.database.tabDrag.active {
		t.Fatalf("vertical tabs armed a database drag: %+v", state.database.tabDrag)
	}
}

func TestWorkspaceDragStaysInWorkspacePrefix(t *testing.T) {
	state := newTestState(t, testOptions(t))
	openEmptyTab(state)
	openEmptyTab(state)
	windows := []*databaseWindow{
		databaseTabFixture(t, state, 4601, "A", "app"),
		databaseTabFixture(t, state, 4602, "B", "app"),
	}
	var canvas gfx.Canvas
	size := gfx.Size{Width: 1400, Height: 900}
	state.Paint(&canvas, size)
	databaseTab := windows[0]
	rect := databaseTestBarRect(t, state, databaseTab.id)
	drop := state.tabDropAt(gfx.Point{X: rect.X + rect.Width/2, Y: rect.Y + rect.Height/2}, 0, 1, nil)
	if drop.kind != dropReorder {
		t.Fatalf("workspace drop over database tabs = %+v, want reorder", drop)
	}
	if drop.boundary < 0 || drop.boundary > len(state.workspaceTabs) {
		t.Fatalf("workspace drop boundary = %d, want within 0..%d", drop.boundary, len(state.workspaceTabs))
	}
	if drop.slot < 0 || drop.slot > len(state.workspaceTabs) {
		t.Fatalf("workspace drop slot = %d, want within workspace prefix", drop.slot)
	}
}

func TestDatabaseTabContextMenuItemsAndDisabled(t *testing.T) {
	state := newTestState(t, testOptions(t))
	openEmptyTab(state)
	a := databaseTabFixture(t, state, 4701, "A", "app")
	b := databaseTabFixture(t, state, 4702, "B", "app")
	c := databaseTabFixture(t, state, 4703, "C", "app")
	state.activateDatabaseTab(b.id)
	driver := paneDriver(t, state, gfx.Size{Width: 1400, Height: 900})
	if err := driver.Paint(); err != nil {
		t.Fatal(err)
	}
	m := state.messages.Database
	x, y := databaseTestPoint(t, state, b.id)
	if err := driver.ClickButton(x, y, gfx.PointerButtonSecondary); err != nil {
		t.Fatal(err)
	}
	if err := driver.Paint(); err != nil {
		t.Fatal(err)
	}
	if !state.databaseTabMenuOpen() {
		t.Fatal("secondary click on a database tab did not open its menu")
	}
	if state.database.tabMenu.at != (gfx.Point{X: x, Y: y}) {
		t.Fatalf("menu opened at %+v, want pointer %v,%v", state.database.tabMenu.at, x, y)
	}
	for _, label := range []string{m.Reconnect, m.TabMenuClose, m.TabMenuCloseOthers, m.TabMenuCloseRight} {
		hit := databaseTestMenuHit(t, driver, label)
		if hit.Disabled {
			t.Errorf("menu item %q disabled on middle tab with three tabs", label)
		}
	}
	if err := driver.Key(gfx.KeyEscape, 0); err != nil {
		t.Fatal(err)
	}
	if err := driver.Paint(); err != nil {
		t.Fatal(err)
	}
	if state.databaseTabMenuOpen() {
		t.Fatal("Escape left the database tab menu open")
	}
	if state.databaseWindowByID(b.id) == nil {
		t.Fatal("Escape on the database tab menu closed its tab")
	}
	cx, cy := databaseTestPoint(t, state, c.id)
	if err := driver.ClickButton(cx, cy, gfx.PointerButtonSecondary); err != nil {
		t.Fatal(err)
	}
	if err := driver.Paint(); err != nil {
		t.Fatal(err)
	}
	if !databaseTestMenuHit(t, driver, m.TabMenuCloseRight).Disabled {
		t.Fatal("Close Database Tabs to the Right stayed enabled on the last tab")
	}
	if databaseTestMenuHit(t, driver, m.TabMenuCloseOthers).Disabled {
		t.Fatal("Close Other Database Tabs disabled with three tabs open")
	}
	if err := driver.Key(gfx.KeyEscape, 0); err != nil {
		t.Fatal(err)
	}
	if err := driver.Paint(); err != nil {
		t.Fatal(err)
	}
	state.closeOtherDatabaseTabs(a.id)
	if err := driver.Paint(); err != nil {
		t.Fatal(err)
	}
	ax, ay := databaseTestPoint(t, state, a.id)
	if err := driver.ClickButton(ax, ay, gfx.PointerButtonSecondary); err != nil {
		t.Fatal(err)
	}
	if err := driver.Paint(); err != nil {
		t.Fatal(err)
	}
	if !databaseTestMenuHit(t, driver, m.TabMenuCloseOthers).Disabled {
		t.Fatal("Close Other Database Tabs stayed enabled with one tab open")
	}
	if !databaseTestMenuHit(t, driver, m.TabMenuCloseRight).Disabled {
		t.Fatal("Close Database Tabs to the Right stayed enabled with one tab open")
	}
	if databaseTestMenuHit(t, driver, m.TabMenuClose).Disabled {
		t.Fatal("Close tab disabled with one tab open")
	}
}

func TestDatabaseTabContextMenuCloseOthersKeepsOtherKinds(t *testing.T) {
	state := newTestState(t, testOptions(t))
	windows := databaseTestTabs(t, state)
	b := windows[1]
	doc := &fileDocument{owner: state, cacheKey: "notes", name: "notes.txt"}
	state.openDocumentInMainTab(doc)
	state.activateDatabaseTab(b.id)
	driver := paneDriver(t, state, gfx.Size{Width: 1400, Height: 900})
	if err := driver.Paint(); err != nil {
		t.Fatal(err)
	}
	x, y := databaseTestPoint(t, state, b.id)
	if err := driver.ClickButton(x, y, gfx.PointerButtonSecondary); err != nil {
		t.Fatal(err)
	}
	if err := driver.Paint(); err != nil {
		t.Fatal(err)
	}
	databaseTestClickMenu(t, driver, state.messages.Database.TabMenuCloseOthers)
	if got := state.databaseWindowList(); len(got) != 1 || got[0] != b {
		t.Fatalf("after Close Other Database Tabs = %v, want only B", databaseTestMenuNames(state))
	}
	if len(state.workspaceTabs) != 1 {
		t.Fatalf("workspace tab was closed: %d left", len(state.workspaceTabs))
	}
	if state.documentTabIndex(doc.tabID) < 0 {
		t.Fatal("document tab was closed by Close Other Database Tabs")
	}
	if state.activeDatabaseWindow() != b {
		t.Fatalf("active database window = %+v, want B", state.activeDatabaseWindow())
	}
}

func TestDatabaseTabContextMenuCloseAndCloseRight(t *testing.T) {
	state := newTestState(t, testOptions(t))
	windows := databaseTestTabs(t, state)
	a, b := windows[0], windows[1]
	doc := &fileDocument{owner: state, cacheKey: "notes", name: "notes.txt"}
	state.openDocumentInMainTab(doc)
	state.activateDatabaseTab(b.id)
	driver := paneDriver(t, state, gfx.Size{Width: 1400, Height: 900})
	if err := driver.Paint(); err != nil {
		t.Fatal(err)
	}
	bx, by := databaseTestPoint(t, state, b.id)
	if err := driver.ClickButton(bx, by, gfx.PointerButtonSecondary); err != nil {
		t.Fatal(err)
	}
	if err := driver.Paint(); err != nil {
		t.Fatal(err)
	}
	databaseTestClickMenu(t, driver, state.messages.Database.TabMenuClose)
	if got, want := databaseTestMenuNames(state), []string{"A", "C"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("after Close tab = %v, want %v", got, want)
	}
	if state.databaseWindowByID(b.id) != nil {
		t.Fatal("Close tab left B open")
	}
	if err := driver.Paint(); err != nil {
		t.Fatal(err)
	}
	ax, ay := databaseTestPoint(t, state, a.id)
	if err := driver.ClickButton(ax, ay, gfx.PointerButtonSecondary); err != nil {
		t.Fatal(err)
	}
	if err := driver.Paint(); err != nil {
		t.Fatal(err)
	}
	databaseTestClickMenu(t, driver, state.messages.Database.TabMenuCloseRight)
	if got, want := databaseTestMenuNames(state), []string{"A"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("after Close Database Tabs to the Right = %v, want %v", got, want)
	}
	if len(state.workspaceTabs) != 1 {
		t.Fatalf("workspace tab was closed: %d left", len(state.workspaceTabs))
	}
	if state.documentTabIndex(doc.tabID) < 0 {
		t.Fatal("document tab was closed by Close Database Tabs to the Right")
	}
	if state.activeDatabaseWindow() != a {
		t.Fatalf("active database window = %+v, want A", state.activeDatabaseWindow())
	}
}

func TestDatabaseTabContextMenuReconnectAndDisablesWhileConnecting(t *testing.T) {
	originalConnect := connectDatabaseClient
	done := make(chan struct{})
	connectDatabaseClient = func(ctx context.Context, _ dbclient.Config) (databaseClient, error) {
		defer close(done)
		<-ctx.Done()
		return nil, ctx.Err()
	}
	t.Cleanup(func() { connectDatabaseClient = originalConnect })
	state := newTestState(t, testOptions(t))
	openEmptyTab(state)
	window := databaseTabFixture(t, state, 4901, "Local", "app")
	driver := paneDriver(t, state, gfx.Size{Width: 1400, Height: 900})
	if err := driver.Paint(); err != nil {
		t.Fatal(err)
	}
	x, y := databaseTestPoint(t, state, window.id)
	if err := driver.ClickButton(x, y, gfx.PointerButtonSecondary); err != nil {
		t.Fatal(err)
	}
	if err := driver.Paint(); err != nil {
		t.Fatal(err)
	}
	if databaseTestMenuHit(t, driver, state.messages.Database.Reconnect).Disabled {
		t.Fatal("Reconnect disabled on an idle tab")
	}
	databaseTestClickMenu(t, driver, state.messages.Database.Reconnect)
	if !window.connecting {
		t.Fatal("Reconnect did not start a connection attempt")
	}
	if state.databaseTabMenuOpen() {
		t.Fatal("choosing Reconnect left the menu open")
	}
	if err := driver.Paint(); err != nil {
		t.Fatal(err)
	}
	if err := driver.ClickButton(x, y, gfx.PointerButtonSecondary); err != nil {
		t.Fatal(err)
	}
	if err := driver.Paint(); err != nil {
		t.Fatal(err)
	}
	if !databaseTestMenuHit(t, driver, state.messages.Database.Reconnect).Disabled {
		t.Fatal("Reconnect stayed enabled while connecting")
	}
	if err := driver.Key(gfx.KeyEscape, 0); err != nil {
		t.Fatal(err)
	}
	if err := driver.Paint(); err != nil {
		t.Fatal(err)
	}
	window.close()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("blocked connection attempt did not end after closing the tab")
	}
}

func TestDatabaseTabMenuClosesWhenItsTabDisappears(t *testing.T) {
	state := newTestState(t, testOptions(t))
	openEmptyTab(state)
	a := databaseTabFixture(t, state, 5001, "A", "app")
	databaseTabFixture(t, state, 5002, "B", "app")
	driver := paneDriver(t, state, gfx.Size{Width: 1400, Height: 900})
	if err := driver.Paint(); err != nil {
		t.Fatal(err)
	}
	x, y := databaseTestPoint(t, state, a.id)
	if err := driver.ClickButton(x, y, gfx.PointerButtonSecondary); err != nil {
		t.Fatal(err)
	}
	if err := driver.Paint(); err != nil {
		t.Fatal(err)
	}
	if !state.databaseTabMenuOpen() {
		t.Fatal("menu did not open")
	}
	a.close()
	if err := driver.Paint(); err != nil {
		t.Fatal(err)
	}
	if state.databaseTabMenuOpen() {
		t.Fatal("menu stayed open after its tab closed")
	}
	for _, hit := range driver.Snapshot().Hits {
		if hit.Role == gfx.RoleMenuItem && hit.Label == state.messages.Database.TabMenuClose {
			t.Fatal("menu rows were still painted after its tab closed")
		}
	}
}

func TestDatabaseTabMenuBlocksMiddleClickClose(t *testing.T) {
	state := newTestState(t, testOptions(t))
	openEmptyTab(state)
	a := databaseTabFixture(t, state, 5101, "A", "app")
	b := databaseTabFixture(t, state, 5102, "B", "app")
	driver := paneDriver(t, state, gfx.Size{Width: 1400, Height: 900})
	if err := driver.Paint(); err != nil {
		t.Fatal(err)
	}
	ax, ay := databaseTestPoint(t, state, a.id)
	if err := driver.ClickButton(ax, ay, gfx.PointerButtonSecondary); err != nil {
		t.Fatal(err)
	}
	if err := driver.Paint(); err != nil {
		t.Fatal(err)
	}
	if !state.databaseTabMenuOpen() {
		t.Fatal("menu did not open")
	}
	bx, by := databaseTestPoint(t, state, b.id)
	if err := driver.ClickButton(bx, by, gfx.PointerButtonMiddle); err != nil {
		t.Fatal(err)
	}
	if err := driver.Paint(); err != nil {
		t.Fatal(err)
	}
	if state.databaseWindowByID(b.id) == nil {
		t.Fatal("middle click closed a tab while the database menu was open")
	}
	if state.databaseTabMenuOpen() {
		if err := driver.Key(gfx.KeyEscape, 0); err != nil {
			t.Fatal(err)
		}
		if err := driver.Paint(); err != nil {
			t.Fatal(err)
		}
	}
	driver2 := paneDriver(t, state, gfx.Size{Width: 1400, Height: 900})
	if err := driver2.Paint(); err != nil {
		t.Fatal(err)
	}
	bx, by = databaseTestPoint(t, state, b.id)
	if err := driver2.ClickButton(bx, by, gfx.PointerButtonMiddle); err != nil {
		t.Fatal(err)
	}
	if state.databaseWindowByID(b.id) != nil {
		t.Fatal("middle click did not close the database tab without a menu")
	}
}

func TestDatabaseTabDoubleClickFollowsSetting(t *testing.T) {
	state := newTestState(t, testOptions(t))
	windows := databaseTestTabs(t, state)
	a, b := windows[0], windows[1]
	driver := paneDriver(t, state, gfx.Size{Width: 1400, Height: 900})
	if err := driver.Paint(); err != nil {
		t.Fatal(err)
	}
	doubleClick := func(id uint32) {
		t.Helper()
		if err := driver.Paint(); err != nil {
			t.Fatal(err)
		}
		x, y := databaseTestPoint(t, state, id)
		if err := driver.DoubleClick(x, y); err != nil {
			t.Fatal(err)
		}
		if err := driver.Paint(); err != nil {
			t.Fatal(err)
		}
	}
	for _, action := range []tabDoubleClickAction{tabDoubleClickTerminal, tabDoubleClickRename, tabDoubleClickDuplicate, tabDoubleClickNone} {
		state.tabDoubleClick = action
		doubleClick(a.id)
		if state.databaseTabCount() != 3 {
			t.Fatalf("double click with %v closed a database tab", action)
		}
		if state.database.tabDrag.pressed || state.database.tabDrag.active {
			t.Fatalf("double click with %v armed a drag", action)
		}
		if state.tabInlineActive() {
			t.Fatalf("double click with %v opened inline editing", action)
		}
	}
	state.tabDoubleClick = tabDoubleClickClose
	doubleClick(b.id)
	if state.databaseWindowByID(b.id) != nil {
		t.Fatal("double click with Close left the database tab open")
	}
	if state.databaseTabCount() != 2 {
		t.Fatalf("double click with Close left %d tabs, want 2", state.databaseTabCount())
	}
}

func TestDatabaseTabHintGuardUsesTooltipQuietStrip(t *testing.T) {
	state := newTestState(t, testOptions(t))
	openEmptyTab(state)
	window := databaseTabFixture(t, state, 5201, "Local", "app")
	state.activateDatabaseTab(window.id)
	size := gfx.Size{Width: 1400, Height: 900}
	var canvas gfx.Canvas
	state.Paint(&canvas, size)
	id := databaseTabID(window.id)
	var target barTab
	found := false
	for _, tab := range state.chrome.bar.tabs {
		if tab.id == id {
			target, found = tab, true
			break
		}
	}
	if !found {
		t.Fatal("database tab was not in the window bar")
	}
	closeHit, ok := hitByID(&canvas, target.closeID)
	if !ok {
		t.Fatal("active database tab has no close hit")
	}
	title := target.title.Rect()
	gapX := closeHit.Bounds.X - 1
	if gapX <= title.X+title.Width {
		t.Fatalf("no gap before close: title=%v close=%v", title, closeHit.Bounds)
	}
	state.Pointer(gfx.PointerEvent{Kind: gfx.PointerMove, Device: gfx.PointerMouse, Target: id, X: gapX, Y: title.Y + title.Height/2})
	if state.chrome.bar.tooltipQuietTab != id {
		t.Fatalf("tooltip quiet strip = %v, want %v", state.chrome.bar.tooltipQuietTab, id)
	}
	var gapCanvas gfx.Canvas
	state.Paint(&gapCanvas, size)
	hit, ok := hitByID(&gapCanvas, id)
	if !ok {
		t.Fatal("database tab hit missing in gap paint")
	}
	if hit.Hint != "" {
		t.Fatalf("Hint = %q in the tooltip quiet strip, want empty", hit.Hint)
	}
	state.Pointer(gfx.PointerEvent{Kind: gfx.PointerMove, Device: gfx.PointerMouse, Target: id, X: title.X, Y: title.Y + title.Height/2})
	if state.chrome.bar.tooltipQuietTab == id {
		t.Fatal("leaving the tooltip quiet strip kept it set")
	}
	var contentCanvas gfx.Canvas
	state.Paint(&contentCanvas, size)
	hit, ok = hitByID(&contentCanvas, id)
	if !ok {
		t.Fatal("database tab hit missing in content paint")
	}
	if hit.Hint != state.databaseTabTitle(window) {
		t.Fatalf("Hint on content = %q, want %q", hit.Hint, state.databaseTabTitle(window))
	}
}
