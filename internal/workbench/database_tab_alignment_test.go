package workbench

import (
	"fmt"
	"testing"
	"time"

	"github.com/vivaui/viva/gfx"
)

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
	if want := (windowTab{kind: windowTabDatabase, id: second.id}); state.tabHover.tab != want || state.tabHover.hit != databaseTabID(second.id) {
		t.Fatalf("hover state = %+v, want %+v", state.tabHover, want)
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
