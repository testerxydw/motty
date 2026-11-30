package workbench

import (
	"fmt"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

func (state *State) databaseTabCount() int {
	count := 0
	for _, window := range state.database.windows {
		if window != nil && window.embedded && !window.closed {
			count++
		}
	}
	return count
}

func (state *State) databaseTabIndex(id uint32) int {
	index := 0
	for _, window := range state.database.windows {
		if window == nil || !window.embedded || window.closed {
			continue
		}
		if window.id == id {
			return index
		}
		index++
	}
	return -1
}

// activateDatabaseTabAt selects the database tab at index among the tabs that
// follow the workspace tabs; ok is false when that index names no database tab.
func (state *State) activateDatabaseTabAt(index int) (handled, ok bool) {
	if index < 0 || index >= state.databaseTabCount() {
		return false, false
	}
	for _, window := range state.database.windows {
		if window == nil || !window.embedded || window.closed {
			continue
		}
		if index == 0 {
			return state.activateDatabaseTab(window.id), true
		}
		index--
	}
	return false, true
}

// revealTabAtBar brings the tab now standing at index on the bar to the front,
// or the one before it when that index fell off the end. The neighbour can be a
// database tab, which is why closing a file tab is not the next file session.
func (state *State) revealTabAtBar(index int) bool {
	if next, ok := state.windowTabAt(index); ok && state.activateWindowTab(next) {
		return true
	}
	if previous, ok := state.windowTabAt(index - 1); ok && state.activateWindowTab(previous) {
		return true
	}
	return false
}

func (state *State) databaseWindowByID(id uint32) *databaseWindow {
	for _, window := range state.database.windows {
		if window != nil && window.embedded && !window.closed && window.id == id {
			return window
		}
	}
	return nil
}

func (state *State) activeDatabaseWindow() *databaseWindow {
	if state.activeSection != sectionDatabaseView {
		return nil
	}
	return state.databaseWindowByID(state.database.activeTab)
}

func (state *State) openDatabaseTab(window *databaseWindow) {
	if window == nil || window.closed {
		return
	}
	state.database.windows = append(state.database.windows, window)
	state.activateDatabaseTab(window.id)
	window.connect()
}

func (state *State) activateDatabaseTab(id uint32) bool {
	window := state.databaseWindowByID(id)
	if window == nil {
		return false
	}
	state.database.activeTab = id
	state.setActiveSection(sectionDatabaseView)
	if invalidate := state.options.Invalidate; invalidate != nil {
		invalidate()
	}
	return true
}

func (state *State) requestCloseDatabaseTab(window *databaseWindow) {
	if window != nil && state.databaseTabIndex(window.id) >= 0 {
		window.close()
	}
}

func (state *State) databaseTabTitle(window *databaseWindow) string {
	return fmt.Sprintf(state.messages.Database.WindowTitle, window.profile.Name)
}

func (state *State) afterDatabaseTabClosed(window *databaseWindow, index int, wasActive bool) {
	if !wasActive {
		return
	}
	state.database.activeTab = 0
	if next, ok := state.windowTabAt(min(index, state.windowTabCount()-1)); ok {
		if state.activateWindowTab(next) {
			return
		}
	}
	if next, ok := state.windowTabAt(index - 1); ok {
		if state.activateWindowTab(next) {
			return
		}
	}
	if state.deck.ActiveWorkspace() != 0 {
		state.setActiveSection(sectionTerminal)
	} else {
		state.setActiveSection(sectionHosts)
	}
}

const databaseTabPart = "database-tab"

func (state *State) declareDatabaseTab(c ui.C) {
	window := state.activeDatabaseWindow()
	if window == nil {
		return
	}
	bounds := state.fileManagerPixelBounds(state.viewport)
	if bounds.Width <= 0 || bounds.Height <= 0 {
		return
	}
	state.database.tabRect = bounds
	c.Part(databaseTabPart)
	ui.Column(c).Absolute().Left(bounds.X).Top(bounds.Y).Width(bounds.Width).Height(bounds.Height).
		Clip().Background(state.Theme().Background).Children(func() {
		window.declareBrowserWindow(c)
	})
}

func (state *State) declareDatabaseBarTab(c ui.C, window *databaseWindow, probe bool, geometry barGeometry, first, scroll float32) barTab {
	chrome := &state.chrome
	id, closeID := databaseTabID(window.id), databaseTabCloseID(window.id)
	if probe {
		minimum := barTabMin
		if geometry.locked {
			minimum += 18
		}
		if geometry.numbers {
			minimum += tabNumberMinExtra
		}
		tab := ui.Slot(c).Width(barTabMax).MinWidth(minimum).Height(barTabHeight).Shrink(1).MarginSides(0, barGap, 0, 0)
		chrome.probeTabs = append(chrome.probeTabs, tab)
		return barTab{}
	}
	m, pal := state.messages, state.pal
	entry := barTab{databaseID: window.id, id: id, closeID: closeID}
	if state.tabNumbers {
		entry.number = tabNumber(state.windowTabIndex(windowTab{kind: windowTabDatabase, id: window.id}) + 1)
	}
	active := state.activeDatabaseWindow() == window
	hovered := c.Canvas().Hovered() == id || c.Canvas().Hovered() == closeID
	foreground, fill, edge := pal.muted, pal.tab, pal.line
	switch {
	case active:
		fill, edge, foreground = pal.tabActive, pal.windowStroke, pal.text
	case hovered:
		fill, foreground = pal.tabHover, pal.text
	}
	entry.base, entry.background, entry.foreground = fill, fill, foreground
	label := state.databaseTabTitle(window)
	entry.label = label
	entry.glided, entry.glideScroll = true, gfx.Point{X: scroll}
	entry.box = ui.Row(c).Size(geometry.tabWidth, barTabHeight).Shrink(0).MarginSides(0, barGap, 0, first).
		Glide(tabGlideMotion, gfx.Point{X: scroll}).HitOutset(barTabReach, 0, barTabReach, 0).PadSides(0, 3, 0, 4).Items(ui.Center).Radius(radius.item).Border(1, edge).Background(fill).
		HitWith(id, label, gfx.HitOptions{Role: gfx.RoleTab, Selected: active, Hint: label}).Children(func() {
		entry.badge = ui.Slot(c).Size(20, 20).MarginSides(0, 7, 0, 0)
		if entry.number != "" {
			ui.Text(c, entry.number).FontSize(metrics.FontSizeS).Weight(gfx.WeightMedium).Color(foreground).LineHeight(20).Shrink(0).MarginSides(0, tabNumberGap, 0, 0)
		}
		ui.Text(c, label).FontSize(metrics.FontSizeS).Weight(gfx.WeightMedium).Color(foreground).LineHeight(20).Ellipsis()
		ui.Spacer(c)
		if !active && !hovered {
			ui.Slot(c).Size(20, 20)
			return
		}
		var closeFill gfx.Color
		if c.Canvas().Hovered() == closeID {
			closeFill = pal.line
			if active {
				closeFill = pal.tabCloseHot
			}
		}
		ui.Row(c).Size(20, 20).Shrink(0).Center().Radius(radius.item).Background(closeFill).
			HitWith(closeID, m.LabelCloseTab, gfx.HitOptions{Role: gfx.RoleButton, SkipFocus: true}).Children(func() {
			ui.Icon(c, lucideIcons[iconClose]).Size(14, 14).Color(foreground)
		})
	})
	return entry
}

func (state *State) DatabaseTabInput(context app.TextInputContext) *app.TextInput {
	window := state.activeDatabaseWindow()
	if window == nil || context.ID.IsZero() {
		return nil
	}
	return window.textInput(context)
}

func (state *State) databaseTabPointer(event gfx.PointerEvent) (gfx.EventResult, bool) {
	window := state.activeDatabaseWindow()
	if window == nil || state.modal != modalNone {
		return gfx.EventResult{}, false
	}
	if state.aiPanelVisible() && state.ai.panel.rect.Width > 0 && pointInRect(event.X, event.Y, state.ai.panel.rect) {
		return gfx.EventResult{}, false
	}
	scope := tree.Sub(tree.Feature(shellPageRoot), tree.Name(databaseTabPart))
	owns := tree.Within(event.Target.Scope(), databaseWindowHits) || tree.Within(event.Target.Scope(), scope)
	if !owns && !pointInRect(event.X, event.Y, state.database.tabRect) {
		return gfx.EventResult{}, false
	}
	return window.pointer(event), true
}

func (state *State) databaseTabKey(event gfx.KeyEvent) (gfx.EventResult, bool) {
	window := state.activeDatabaseWindow()
	if window == nil || !window.embedded {
		return gfx.EventResult{}, false
	}
	scope := tree.Sub(tree.Feature(shellPageRoot), tree.Name(databaseTabPart))
	if !event.Target.IsZero() && !tree.Within(event.Target.Scope(), databaseWindowHits) && !tree.Within(event.Target.Scope(), scope) {
		return gfx.EventResult{}, false
	}
	return window.key(event), true
}

func (state *State) databaseTabShortcut(event gfx.KeyEvent) (gfx.EventResult, bool) {
	window := state.activeDatabaseWindow()
	if window == nil || !window.embedded || !event.Target.IsZero() {
		return gfx.EventResult{}, false
	}
	result := window.shortcut(event)
	return result, result.Handled
}

func (state *State) databaseTabScroll(event gfx.ScrollEvent) (gfx.EventResult, bool) {
	window := state.activeDatabaseWindow()
	if window == nil || !window.embedded || state.modal != modalNone || !pointInRect(event.X, event.Y, state.database.tabRect) {
		return gfx.EventResult{}, false
	}
	return window.scroll(event), true
}
