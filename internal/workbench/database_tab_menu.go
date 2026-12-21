package workbench

import (
	"github.com/vivaui/viva/components"
	"github.com/vivaui/viva/gfx"
)

// databaseTabMenu is the secondary-press menu of a database tab: which tab, and
// where it was asked for. Closed, it costs nothing.
type databaseTabMenu struct {
	open     bool
	windowID uint32
	at       gfx.Point
}

// databaseTabMenuOpen reports whether the database tab's menu owns the pointer,
// so shared popup exclusivity and middle-click handling let it win first.
func (state *State) databaseTabMenuOpen() bool {
	return state.database.tabMenu.open
}

// openDatabaseTabMenuOn is called while painting a tab and its close button:
// when this paint is the event pass of a secondary press on a database tab, it
// opens the tab's own menu. Any other tab is left to the shared menu.
func (state *State) openDatabaseTabMenuOn(canvas *gfx.Canvas, tab, closeButton gfx.ID) {
	if tab.Scope() != databaseTabList {
		return
	}
	event, ok := canvas.PointerOn(tab)
	if !ok {
		event, ok = canvas.PointerOn(closeButton)
	}
	if !ok || event.Kind != gfx.PointerDown || event.Button != gfx.PointerButtonSecondary || state.modal != modalNone {
		return
	}
	id := uint32(item(tab))
	if state.databaseWindowByID(id) == nil {
		return
	}
	state.tabMenu.open = false
	state.database.tabMenu = databaseTabMenu{open: true, windowID: id, at: gfx.Point{X: event.X, Y: event.Y}}
	canvas.Consume()
}

func (state *State) declareDatabaseTabMenu() {
	menu := &state.database.tabMenu
	if !menu.open {
		return
	}
	window := state.databaseWindowByID(menu.windowID)
	if state.modal != modalNone || window == nil {
		menu.open = false
		return
	}
	m := state.messages.Database
	var rows menuRows
	rows.add(components.ContextMenuItem{
		ID: hitDatabaseTabMenuReconnect, Label: m.Reconnect, Icon: lucideIcons[iconRefresh],
		Disabled: window.connecting || window.running,
	})
	rows.separate()
	rows.add(components.ContextMenuItem{ID: hitDatabaseTabMenuClose, Label: m.TabMenuClose, Icon: lucideIcons[iconClose]})
	rows.add(components.ContextMenuItem{
		ID: hitDatabaseTabMenuCloseOthers, Label: m.TabMenuCloseOthers, Icon: lucideIcons[iconCloseOthers],
		Disabled: state.databaseTabCount() < 2,
	})
	rows.add(components.ContextMenuItem{
		ID: hitDatabaseTabMenuCloseRight, Label: m.TabMenuCloseRight, Icon: lucideIcons[iconCloseRight],
		Disabled: len(state.databaseTabsAfter(menu.windowID)) == 0,
	})
	id := menu.windowID
	state.declareRowsMenu(&menu.open, menu.at, hitDatabaseTabMenuDismiss, &rows, func(hit gfx.ID) {
		state.chooseDatabaseTabMenu(id, hit)
	})
}

func (state *State) chooseDatabaseTabMenu(id uint32, hit gfx.ID) {
	window := state.databaseWindowByID(id)
	if window == nil {
		return
	}
	switch hit {
	case hitDatabaseTabMenuReconnect:
		if !window.connecting && !window.running {
			window.connect()
		}
	case hitDatabaseTabMenuClose:
		state.requestCloseDatabaseTab(window)
	case hitDatabaseTabMenuCloseOthers:
		state.closeOtherDatabaseTabs(id)
	case hitDatabaseTabMenuCloseRight:
		state.closeDatabaseTabsToRight(id)
	}
}
