package workbench

import (
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

// modalNewConnection lives with its picker rather than in the shared modal
// enum: the picker is the only owner of this modal, and the upstream-owned
// connection.go stays untouched for merges. It sits past every value in use.
const modalNewConnection modalKind = 250

// newConnectionPickerState is the selection of the "new connection" dialog.
// The rows are derived from the host protocol choices and the saved database
// profiles on every paint, so no index into either list is saved.
type newConnectionPickerState struct {
	selected int
}

func (state *State) openNewConnectionPicker() {
	state.hostBlankMenu.open = false
	state.hostMenu.open = false
	state.groupActions.open = false
	state.database.sidebar.menu.open = false
	state.newConnection.selected = 0
	state.modal = modalNewConnection
}

// newConnectionChoices lists the dialog's rows in the order they are painted:
// the host protocols, then the saved database profiles, then the new-profile
// entry. Keeping both in one function stops keyboard navigation from drifting
// away from the hit identities.
func (state *State) newConnectionChoices() []gfx.ID {
	choices := make([]gfx.ID, 0, len(hostConnectionChoices)+len(state.database.profiles)+1)
	for index := range hostConnectionChoices {
		choices = append(choices, hitNewConnectionProtocol.At(index))
	}
	for index := range state.database.profiles {
		choices = append(choices, hitNewConnectionProfile.At(index))
	}
	return append(choices, hitNewConnectionNewProfile)
}

func (state *State) declareNewConnectionPicker(c ui.C) {
	if state.modal != modalNewConnection {
		return
	}
	picker := &state.newConnection
	choices := state.newConnectionChoices()
	if picker.selected >= len(choices) {
		picker.selected = len(choices) - 1
	}
	if picker.selected < 0 {
		picker.selected = 0
	}
	ui.PopupLayer(c, dialogLayer)
	dialog := ui.Dialog(c, ui.DialogSpec{
		Title: state.messages.Database.PickerTitle, Width: 460, Height: 480,
		Layer: dialogLayer, Scope: dialogScope,
		DismissID: hitNewConnectionDismiss, CloseID: hitNewConnectionClose,
		InitialFocusID: hitNewConnectionProtocol.At(0),
	})
	dialog.Body(func() { state.declareNewConnectionPickerBody(c) })
	if dialog.Dismissed() {
		state.closeModal()
	}
}

func (state *State) declareNewConnectionPickerBody(c ui.C) {
	picker := &state.newConnection
	m, pal := state.messages.Database, state.pal
	protocolCount := len(hostConnectionChoices)
	ui.Column(c).Fill().Children(func() {
		ui.Scroll(c).Grow(1).FillWidth().Children(func() {
			ui.Column(c).FillWidth().Gap(6).Children(func() {
				ui.Text(c, m.PickerHosts).FontSize(metrics.FontSizeS).Weight(gfx.WeightSemibold).Color(pal.faint).MarginSides(10, 6, 0, 0)
				ui.Grid(c, 118).FillWidth().Gap(6).Children(func() {
					for index, kind := range hostConnectionChoices {
						state.declareNewConnectionProtocol(c, kind, index, picker.selected == index)
					}
				})
				ui.Text(c, m.PickerDatabases).FontSize(metrics.FontSizeS).Weight(gfx.WeightSemibold).Color(pal.faint).MarginSides(10, 8, 0, 0)
				if len(state.database.profiles) == 0 {
					ui.Text(c, m.SidebarEmpty).FontSize(metrics.FontSizeS).Color(pal.muted).MarginSides(10, 0, 0, 0)
				}
				for index, profile := range state.database.profiles {
					state.declareNewConnectionProfile(c, profile, index, picker.selected == protocolCount+index)
				}
				state.declareNewConnectionNewProfile(c, picker.selected == protocolCount+len(state.database.profiles))
			})
		})
	})
}

// declareNewConnectionProtocol paints one host protocol as a compact choice.
func (state *State) declareNewConnectionProtocol(c ui.C, kind hostConnectionType, index int, selected bool) {
	label := state.hostConnectionChoiceLabel(kind)
	id := hitNewConnectionProtocol.At(index)
	color := state.pal.text
	row := ui.Row(c).Height(30).PadX(8).Gap(6).Items(ui.Center).Shrink(0)
	if selected {
		row.Background(state.pal.accent).Radius(radius.item)
		color = state.pal.onAccent
	}
	row.HitWith(id, label, gfx.HitOptions{Role: gfx.RoleButton, SkipTab: true}).Children(func() {
		ui.Text(c, label).FontSize(metrics.FontSizeM).Weight(gfx.WeightMedium).Color(color).Ellipsis()
	})
}

// declareNewConnectionProfile paints one saved profile: MY/RE glyph, name and
// the same detail line the database catalog shows.
func (state *State) declareNewConnectionProfile(c ui.C, profile databaseProfile, index int, selected bool) {
	id := hitNewConnectionProfile.At(index)
	color, detailColor := state.pal.text, state.pal.muted
	row := ui.Row(c).Height(32).PadX(10).Gap(8).Items(ui.Center).Shrink(0)
	if selected {
		row.Background(state.pal.accent).Radius(radius.item)
		color, detailColor = state.pal.onAccent, state.pal.onAccent
	}
	row.HitWith(id, profile.Name, gfx.HitOptions{Role: gfx.RoleButton, SkipTab: true}).Children(func() {
		ui.Text(c, databaseKindGlyph(profile.Kind)).FontSize(metrics.FontSizeS).Weight(gfx.WeightSemibold).Color(color).Shrink(0)
		ui.Text(c, profile.Name).FontSize(metrics.FontSizeM).Weight(gfx.WeightMedium).Color(color).Ellipsis().Shrink(1)
		ui.Text(c, databaseCatalogDetail(profile)).FontSize(metrics.FontSizeS).Color(detailColor).Ellipsis().Shrink(1)
	})
}

func (state *State) declareNewConnectionNewProfile(c ui.C, selected bool) {
	m, pal := state.messages.Database, state.pal
	color := pal.accent
	row := ui.Row(c).Height(32).PadX(10).Gap(8).Items(ui.Center).Shrink(0)
	if selected {
		row.Background(pal.accent).Radius(radius.item)
		color = pal.onAccent
	}
	row.HitWith(hitNewConnectionNewProfile, m.PickerNewDatabase, gfx.HitOptions{Role: gfx.RoleButton, SkipTab: true}).Children(func() {
		ui.Icon(c, lucideIcons[iconPlus]).Size(14, 14).Color(color).Shrink(0)
		ui.Text(c, m.PickerNewDatabase).FontSize(metrics.FontSizeM).Weight(gfx.WeightMedium).Color(color).Ellipsis()
	})
}

func (state *State) newConnectionPickerKey(event gfx.KeyEvent) (gfx.EventResult, bool) {
	if state.modal != modalNewConnection || event.Release {
		return gfx.EventResult{}, false
	}
	if event.Key == gfx.KeyEscape && event.Modifiers == 0 {
		state.closeModal()
		return gfx.EventResult{Handled: true, Repaint: true}, true
	}
	choices := state.newConnectionChoices()
	picker := &state.newConnection
	switch event.Key {
	case gfx.KeyUp:
		if picker.selected > 0 {
			picker.selected--
		}
		return gfx.EventResult{Handled: true, Repaint: true}, true
	case gfx.KeyDown:
		if picker.selected < len(choices)-1 {
			picker.selected++
		}
		return gfx.EventResult{Handled: true, Repaint: true}, true
	case gfx.KeyEnter:
		if event.Modifiers == 0 && picker.selected >= 0 && picker.selected < len(choices) {
			return state.chooseNewConnection(choices[picker.selected]), true
		}
		return gfx.EventResult{Handled: true, Repaint: true}, true
	}
	return gfx.EventResult{}, false
}

// chooseNewConnection closes the picker and hands the choice to the existing
// host form or database form; no connection field is duplicated here.
func (state *State) chooseNewConnection(id gfx.ID) gfx.EventResult {
	switch {
	case id == hitNewConnectionDismiss || id == hitNewConnectionClose:
		state.closeModal()
	case id.Scope() == hitNewConnectionProtocol:
		index, ok := id.In(hitNewConnectionProtocol)
		if !ok || index < 0 || index >= len(hostConnectionChoices) {
			break
		}
		state.closeModal()
		kind := hostConnectionChoices[index]
		state.openHostDialog()
		state.editor.connection = kind
		state.editor.protocol = kind.protocol()
		state.editor.terminal = kind.terminal()
	case id.Scope() == hitNewConnectionProfile:
		index, ok := id.In(hitNewConnectionProfile)
		if !ok || index < 0 || index >= len(state.database.profiles) {
			break
		}
		profile := state.database.profiles[index]
		state.closeModal()
		state.openDatabaseProfileByID(profile.ID)
	case id == hitNewConnectionNewProfile:
		state.closeModal()
		state.openDatabaseProfileDialog("")
	default:
		return gfx.EventResult{}
	}
	return gfx.EventResult{Handled: true, Repaint: true}
}
