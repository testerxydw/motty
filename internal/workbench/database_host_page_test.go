package workbench

import (
	"testing"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/text"
	"motty/internal/dbclient"
)

func newTabState(t *testing.T) *State {
	t.Helper()
	state := newTestState(t, testOptions(t))
	openEmptyTab(state)
	return state
}

func newTabClick(t *testing.T, state *State, id gfx.ID) {
	t.Helper()
	var canvas gfx.Canvas
	canvas.BeginEventPass(id, gfx.ClickInfo{})
	state.Paint(&canvas, gfx.Size{Width: 1400, Height: 900})
	canvas.EndEventPass()
}

// hostPageState returns a state with hosts and saved database profiles, on the
// hosts page with its list and side tree open.
func hostPageState(t *testing.T, profiles int) *State {
	t.Helper()
	state := newTestState(t, testOptions(t))
	for index := 0; index < profiles; index++ {
		state.database.profiles = append(state.database.profiles, databaseProfile{
			ID:      "database_host_page_" + string(rune('a'+index)),
			Name:    "Database " + string(rune('A'+index)),
			Kind:    dbclient.MySQL,
			Address: "127.0.0.1:3306",
		})
	}
	state.hostSide.open = true
	state.databaseHostPageInit()
	state.setActiveSection(sectionHosts)
	state.rebuildHostTreeRows()
	return state
}

// TestHostPageDatabasePencilTakesTheClick checks the row's pencil answers a
// press on its own rectangle. A Tree row's hit covers the pencil drawn inside
// it, so the page matches the press against the rectangle it painted.
func TestHostPageDatabasePencilTakesTheClick(t *testing.T) {
	state := hostPageState(t, 2)
	var canvas gfx.Canvas
	state.Paint(&canvas, gfx.Size{Width: 1400, Height: 900})
	rect, ok := state.database.hostPage.pencil[0]
	if !ok {
		t.Fatal("the first profile row recorded no pencil rectangle")
	}
	pencil, ok := hitByID(&canvas, hitHostDatabaseEdit.At(0))
	if !ok {
		t.Fatal("the database row has no pencil")
	}
	if d := pencil.Bounds.X - rect.X; d > 4 || d < -4 {
		t.Fatalf("the pencil is painted at x=%v but the page placed it at %v", pencil.Bounds.X, rect.X)
	}
	if d := pencil.Bounds.Y - rect.Y; d > 4 || d < -4 {
		t.Fatalf("the pencil is painted at y=%v but the page placed it at %v", pencil.Bounds.Y, rect.Y)
	}
	row, ok := state.databaseHostPageRowAt(state.database.hostPage.first + 1)
	if !ok {
		t.Fatal("the hosts list has no first profile row")
	}
	event := gfx.PointerEvent{
		Kind:   gfx.PointerDown,
		Button: gfx.PointerButtonPrimary,
		X:      rect.X + rect.Width/2,
		Y:      rect.Y + rect.Height/2,
	}
	if _, handled := state.databaseHostListPointer(event, row); !handled {
		t.Fatal("a press on the pencil was not handled")
	}
	if state.modal != modalDatabaseProfile || state.database.form.editing != state.database.profiles[0].ID {
		t.Fatalf("modal %d editing %q: the press must open profile %q", state.modal, state.database.form.editing, state.database.profiles[0].ID)
	}
}

// TestSavingADatabaseProfileRebuildsTheHostsList checks a saved profile joins
// the hosts page's list at once, without waiting for a reload.
func TestSavingADatabaseProfileRebuildsTheHostsList(t *testing.T) {
	state := hostPageState(t, 0)
	state.openDatabaseProfileDialog("")
	state.database.form.name.ReplaceRange(text.Range{Start: 0, End: state.database.form.name.RuneCount()}, "Fresh")
	state.submitDatabaseProfile()
	if state.database.form.dialogError != "" {
		t.Fatalf("saving reported %q", state.database.form.dialogError)
	}
	profiles := 0
	for _, row := range state.database.hostPage.rows {
		if row.profile >= 0 {
			profiles++
		}
	}
	if profiles != 1 {
		t.Fatalf("the hosts page lists %d database profiles after saving, want 1", profiles)
	}
}

// TestHostPageListsTheDatabaseGroupAfterTheHosts checks the hosts page's list
// appends the database virtual group and its profiles after the host rows, and
// that a profile row carries an edit pencil.
func TestHostPageListsTheDatabaseGroupAfterTheHosts(t *testing.T) {
	state := hostPageState(t, 3)
	var canvas gfx.Canvas
	state.Paint(&canvas, gfx.Size{Width: 1400, Height: 900})
	first := state.database.hostPage.first
	groupRow, ok := state.databaseHostPageRowAt(first)
	if !ok || groupRow.profile != databaseSidebarGroupRow {
		t.Fatalf("no database group row after the hosts: %+v, %v", groupRow, ok)
	}
	for index := 0; index < 3; index++ {
		row, ok := state.databaseHostPageRowAt(first + 1 + index)
		if !ok || row.profile != index {
			t.Fatalf("database profile row %d: %+v, %v", index, row, ok)
		}
	}
	if _, ok := hitByID(&canvas, hitHostDatabaseEdit.At(0)); !ok {
		t.Fatal("the first database row has no edit pencil")
	}
}

// TestHostPageDatabaseEditPencilOpensTheProfileForm drives a click on the
// pencil and checks it opens the edit dialog for that profile.
func TestHostPageDatabaseEditPencilOpensTheProfileForm(t *testing.T) {
	state := hostPageState(t, 2)
	var canvas gfx.Canvas
	canvas.BeginEventPass(hitHostDatabaseEdit.At(1), gfx.ClickInfo{})
	state.Paint(&canvas, gfx.Size{Width: 1400, Height: 900})
	canvas.EndEventPass()
	state.click(hitHostDatabaseEdit.At(1), true)
	if state.modal != modalDatabaseProfile || state.database.form.editing != "database_host_page_b" {
		t.Fatalf("modal %d editing %q: the pencil must open profile %q for editing", state.modal, state.database.form.editing, "database_host_page_b")
	}
}

// TestNewTabDatabaseRowsOfferEditAndNew drives the empty pane's database rows:
// the pencil opens the edit dialog, the row opens the profile, and the footer's
// database button opens the shared new-connection picker, focused on the entry
// that starts a profile - the same entry every other protocol creates from.
func TestNewTabDatabaseRowsOfferEditAndNew(t *testing.T) {
	state := newTabState(t)
	state.database.profiles = append(state.database.profiles,
		databaseProfile{ID: "a", Name: "Orders", Kind: dbclient.MySQL, Address: "127.0.0.1:3306", Database: "app"},
		databaseProfile{ID: "b", Name: "Cache", Kind: dbclient.Redis, Address: "127.0.0.1:6379"},
	)
	var canvas gfx.Canvas
	state.Paint(&canvas, gfx.Size{Width: 1400, Height: 900})
	if _, ok := hitByID(&canvas, hitNewTabDatabaseList.At(0)); !ok {
		t.Fatal("the empty pane has no database row")
	}
	if _, ok := hitByID(&canvas, hitNewTabDatabaseEdit.At(1)); !ok {
		t.Fatal("the second database row has no pencil")
	}
	if _, ok := hitByID(&canvas, hitNewTabDatabaseNew); !ok {
		t.Fatal("the footer has no database button")
	}
	state.modal = modalNone
	newTabClick(t, state, hitNewTabDatabaseEdit.At(1))
	if state.modal != modalDatabaseProfile || state.database.form.editing != "b" {
		t.Fatalf("modal %d editing %q: the pencil must open profile %q for editing", state.modal, state.database.form.editing, "b")
	}
	state.modal = modalNone
	newTabClick(t, state, hitNewTabDatabaseNew)
	if state.modal != modalNewConnection {
		t.Fatalf("modal %d: the database button must open the new-connection picker", state.modal)
	}
	choices := state.newConnectionChoices()
	if state.newConnection.selected != len(choices)-1 {
		t.Fatalf("picker selected %d of %d: the database button must focus the new-profile entry", state.newConnection.selected, len(choices))
	}
}

// TestHostPageDatabaseGroupOffersTheCreateEntry checks the database group row of
// the hosts page carries the same "+" create entry as the new-tab page, and that
// it opens the one shared picker with the new-profile entry selected.
func TestHostPageDatabaseGroupOffersTheCreateEntry(t *testing.T) {
	state := hostPageState(t, 1)
	var canvas gfx.Canvas
	canvas.BeginEventPass(hitHostDatabaseAdd, gfx.ClickInfo{})
	state.Paint(&canvas, gfx.Size{Width: 1400, Height: 900})
	canvas.EndEventPass()
	if _, ok := hitByID(&canvas, hitHostDatabaseAdd); !ok {
		t.Fatal("the database group row has no add button")
	}
	state.click(hitHostDatabaseAdd, true)
	if state.modal != modalNewConnection {
		t.Fatalf("modal %d: the group row's + must open the new-connection picker", state.modal)
	}
	choices := state.newConnectionChoices()
	if state.newConnection.selected != len(choices)-1 {
		t.Fatalf("picker selected %d of %d: the + must focus the new-profile entry", state.newConnection.selected, len(choices))
	}
}

// TestHostPageDatabaseGroupFoldsItsProfiles checks that folding the group row
// hides the profile rows and keeps the group row itself.
func TestHostPageDatabaseGroupFoldsItsProfiles(t *testing.T) {
	state := hostPageState(t, 2)
	var canvas gfx.Canvas
	state.Paint(&canvas, gfx.Size{Width: 1400, Height: 900})
	before := len(state.hostTreeRows)
	state.database.hostPage.expanded = false
	state.rebuildHostTreeRows()
	if got := len(state.hostTreeRows); got != before-2 {
		t.Fatalf("folding the database group hid %d rows, want 2: %d -> %d", before-got, before, got)
	}
	if _, ok := state.databaseHostPageRowAt(state.database.hostPage.first); !ok {
		t.Fatal("the database group row vanished when folded")
	}
	if _, ok := state.databaseHostPageRowAt(state.database.hostPage.first + 1); ok {
		t.Fatal("the database profile row survived the fold")
	}
}

// TestHostPageDatabaseGroupCountStaysWhenFolded checks the group badge counts
// the matched profiles, not the visible rows: folding must keep the same number
// the sidebar shows for the same filter.
func TestHostPageDatabaseGroupCountStaysWhenFolded(t *testing.T) {
	state := hostPageState(t, 3)
	state.database.hostPage.expanded = false
	state.rebuildHostTreeRows()
	if state.database.hostPage.count != 3 {
		t.Fatalf("folded group count = %d, want 3", state.database.hostPage.count)
	}
	var canvas gfx.Canvas
	state.Paint(&canvas, gfx.Size{Width: 1400, Height: 900})
	if state.database.hostPage.count != 3 {
		t.Fatalf("folded group count = %d, want 3", state.database.hostPage.count)
	}
	var found bool
	for _, line := range canvasTexts(&canvas) {
		if line == "3" {
			found = true
		}
	}
	if !found {
		t.Fatal("folded group badge did not paint the count 3")
	}
}
