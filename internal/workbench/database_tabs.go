package workbench

import (
	"fmt"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"motty/internal/dbclient"
)

// databaseProfileBadge summarizes the open tabs of one saved profile for the
// session manager. The sidebar never reads a databaseWindow's own fields.
func (state *State) databaseProfileBadge(id string) (open int, connecting, failed bool) {
	m := state.messages.Database
	for _, window := range state.database.windows {
		if window == nil || !window.embedded || window.closed || window.profile.ID != id {
			continue
		}
		open++
		status, _ := window.connectionStatus()
		switch {
		case status == m.Connecting:
			connecting = true
		case status == m.ConnectFailed:
			failed = true
		}
	}
	return open, connecting, failed
}

// openDatabaseProfileByID opens a saved profile through the same de-duplicating
// path the database page uses, so a second open only raises the existing tab.
func (state *State) openDatabaseProfileByID(id string) bool {
	profile, ok := state.databaseProfileByID(id)
	if !ok {
		return false
	}
	state.openDatabaseWindow(profile)
	return true
}

// editDatabaseProfileByID opens the profile form for an existing bookmark.
func (state *State) editDatabaseProfileByID(id string) bool {
	if _, ok := state.databaseProfileByID(id); !ok {
		return false
	}
	state.openDatabaseProfileDialog(id)
	return true
}

// testDatabaseProfileByID opens the profile form and starts its connection
// probe, so the sidebar's Test entry reuses the form's result and cancellation.
func (state *State) testDatabaseProfileByID(id string) bool {
	if !state.editDatabaseProfileByID(id) {
		return false
	}
	state.startDatabaseTest()
	return true
}

func (state *State) databaseTabCount() int {
	count := 0
	for _, window := range state.database.windows {
		if window != nil && window.embedded && !window.closed {
			count++
		}
	}
	return count
}

func (state *State) databaseOpenTabCountForProfile(id string) int {
	count := 0
	for _, window := range state.database.windows {
		if window != nil && window.embedded && !window.closed && window.profile.ID == id {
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

// databaseActiveTabID is the id of the database tab in front, or zero when none
// is active. Shared tab logic reaches it here, never through the database state.
func (state *State) databaseActiveTabID() uint32 {
	return state.database.activeTab
}

// databaseTabWindowTabFromHit maps a database tab hit to its window bar tab,
// so shared hover and picker logic treat database tabs like the others.
func databaseTabWindowTabFromHit(id gfx.ID) (windowTab, bool) {
	if id.Scope() != databaseTabList {
		return windowTab{}, false
	}
	return windowTab{kind: windowTabDatabase, id: uint32(item(id))}, true
}

// databaseWindowList returns the open embedded tabs in bar order.
func (state *State) databaseWindowList() []*databaseWindow {
	windows := make([]*databaseWindow, 0, state.databaseTabCount())
	for index := 0; index < state.databaseTabCount(); index++ {
		if window := state.databaseWindowAt(index); window != nil {
			windows = append(windows, window)
		}
	}
	return windows
}

// databaseTabsAfter lists the database tabs standing after id on the bar.
func (state *State) databaseTabsAfter(id uint32) []*databaseWindow {
	var after []*databaseWindow
	found := false
	for _, window := range state.databaseWindowList() {
		if found {
			after = append(after, window)
		} else if window.id == id {
			found = true
		}
	}
	return after
}

// moveDatabaseTab puts the database tab id at index among the visible database
// tabs, counted without it. The window slice order is the bar order and what
// the next save records, so moving the element is all persistence needs.
func (state *State) moveDatabaseTab(id uint32, index int) bool {
	count := state.databaseTabCount()
	from := state.databaseTabIndex(id)
	if from < 0 || index < 0 || index >= count || index == from {
		return false
	}
	sliceAt := -1
	for at, window := range state.database.windows {
		if window != nil && window.id == id {
			sliceAt = at
			break
		}
	}
	if sliceAt < 0 {
		return false
	}
	moved := state.database.windows[sliceAt]
	rest := append(state.database.windows[:sliceAt], state.database.windows[sliceAt+1:]...)
	insertAt := len(rest)
	if index < count-1 {
		seen := 0
		for at, window := range rest {
			if window == nil || !window.embedded || window.closed {
				continue
			}
			if seen == index {
				insertAt = at
				break
			}
			seen++
		}
	} else {
		last := -1
		for at, window := range rest {
			if window != nil && window.embedded && !window.closed {
				last = at
			}
		}
		if last >= 0 {
			insertAt = last + 1
		}
	}
	rest = append(rest, nil)
	copy(rest[insertAt+1:], rest[insertAt:])
	rest[insertAt] = moved
	state.database.windows = rest
	state.rebuildTabOptions()
	state.save()
	return true
}

// closeDatabaseTabs closes the given database tabs, keeping keep in front.
func (state *State) closeDatabaseTabs(keep uint32, closing []*databaseWindow) {
	if len(closing) == 0 {
		return
	}
	if keep != 0 {
		state.activateDatabaseTab(keep)
	}
	for _, window := range closing {
		if window.id == keep || window.closed {
			continue
		}
		window.close()
	}
	if keep != 0 && state.databaseWindowByID(keep) != nil {
		state.activateDatabaseTab(keep)
	}
	state.save()
}

func (state *State) closeOtherDatabaseTabs(keep uint32) {
	var closing []*databaseWindow
	for _, window := range state.databaseWindowList() {
		if window.id != keep {
			closing = append(closing, window)
		}
	}
	state.closeDatabaseTabs(keep, closing)
}

func (state *State) closeDatabaseTabsToRight(keep uint32) {
	state.closeDatabaseTabs(keep, state.databaseTabsAfter(keep))
}

// databaseWindowIDAt names the embedded, open database tab at index among the
// tabs that follow the workspace tabs.
func (state *State) databaseWindowIDAt(index int) (id uint32, ok bool) {
	window := state.databaseWindowAt(index)
	if window == nil {
		return 0, false
	}
	return window.id, true
}

// databaseWindowAt names the embedded, open database window at index among the
// tabs that follow the workspace tabs.
func (state *State) databaseWindowAt(index int) *databaseWindow {
	if index < 0 {
		return nil
	}
	for _, window := range state.database.windows {
		if window == nil || !window.embedded || window.closed {
			continue
		}
		if index == 0 {
			return window
		}
		index--
	}
	return nil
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
		state.save()
	}
}

func (state *State) databaseTabTitle(window *databaseWindow) string {
	// 标签副词是连接协议品牌名（MySQL/Redis），不是内部小写 kind。
	kind := state.messages.Database.KindMySQL
	if window.profile.Kind == dbclient.Redis {
		kind = state.messages.Database.KindRedis
	}
	return fmt.Sprintf(state.messages.Database.WindowTitle, window.profile.Name, kind)
}

func (state *State) afterDatabaseTabClosed(window *databaseWindow, index int, wasActive bool) {
	if !wasActive || state.closed {
		// A window that is closing gives the tab bar nothing to move to: the
		// save it already made recorded which tabs were open.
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
	if window == nil || !window.embedded || state.databaseTabMenuOpen() {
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
