package workbench

import (
	"testing"

	"github.com/vivaui/viva/gfx"
	"motty/internal/dbclient"
)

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
