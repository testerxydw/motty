package workbench

import (
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/vivaui/viva/components"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

// hostTreeDatabase is the session manager's row kind for the database group.
// The value lives here rather than in the shared row kinds, so a merge from
// upstream never edits that const block; it sits far above the shared values so
// a kind upstream adds later cannot take its place.
const hostTreeDatabase hostTreeRowKind = 200

// hostsPanelDatabaseKeyBase keeps database rows' tree keys apart from the host
// groups' odd and the hosts' even keys, without depending on the host count.
const hostsPanelDatabaseKeyBase = 1 << 20

// The scope is the sidebar's own view choice, never a saved host field. When a
// protocol filter is active the effective scope is always hosts: database
// profiles have no host protocol, and restoring the stored scope when the
// filter returns to "all" keeps the user's last choice.
const (
	hostsPanelScopeAll       = "all"
	hostsPanelScopeHosts     = "hosts"
	hostsPanelScopeDatabases = "databases"
)

// databaseSidebarRow is the profile one session-manager row repeats. The group
// row and the "no profile" hint name no profile, so their index is negative.
type databaseSidebarRow struct {
	at      int
	profile int
}

const (
	databaseSidebarGroupRow = -1
	databaseSidebarEmptyRow = -2
)

// databaseSidebar is the session manager's database view: the rows the database
// group added, which of them is open, and the menu a secondary press opened. It
// lives with the database state, so merging upstream never carries these fields
// in the shared host structures. first is the panel row the database rows start
// at, or -1 when the group is not shown; rows holds them in that order, so a
// row's position names the profile it repeats.
type databaseSidebar struct {
	scope    string
	expanded bool
	selected string
	count    int
	menu     databaseSidebarMenu
	first    int
	rows     []databaseSidebarRow
}

// databaseSidebarMenu is a secondary press on one database row. The profile ID
// is captured when the menu opens, so a rebuild in between cannot retarget it.
type databaseSidebarMenu struct {
	open bool
	at   gfx.Point
	id   string
}

// initDatabaseSidebar gives the view its first defaults and reports whether it
// changed what the panel shows.
func (state *State) initDatabaseSidebar() bool {
	sidebar := &state.database.sidebar
	if sidebar.scope != "" {
		return false
	}
	sidebar.scope, sidebar.expanded = hostsPanelScopeAll, true
	return true
}

// databaseSidebarEffectiveScope narrows the view to hosts while a protocol
// filter is on: a protocol says nothing about a database profile. The stored
// scope is left alone, so turning the filter back to "all" restores it.
func (state *State) databaseSidebarEffectiveScope() string {
	if state.hostsPanel.kind != connectionAll {
		return hostsPanelScopeHosts
	}
	return state.database.sidebar.scope
}

func (state *State) databaseSidebarShowsHosts() bool {
	return state.databaseSidebarEffectiveScope() != hostsPanelScopeDatabases
}

func (state *State) databaseSidebarShowsDatabases() bool {
	return state.databaseSidebarEffectiveScope() != hostsPanelScopeHosts
}

func (state *State) databaseSidebarScopeLabel(value string) string {
	m := state.messages.Database
	switch value {
	case hostsPanelScopeHosts:
		return m.SidebarScopeHosts
	case hostsPanelScopeDatabases:
		return m.SidebarScopeDatabases
	}
	return m.SidebarScopeAll
}

// declareDatabaseSidebarScope declares the scope switch beside the protocol
// filter and reports whether the choice changed.
func (state *State) declareDatabaseSidebarScope() bool {
	scope := &state.database.sidebar.scope
	return ui.Choice(scope, []string{hostsPanelScopeAll, hostsPanelScopeHosts, hostsPanelScopeDatabases}, state.databaseSidebarScopeLabel).
		Width(112).Shrink(0).Height(28).Changed()
}

// databaseNewConnectionLabel and databaseSidebarSearchLabel keep the shared
// header reading database text through this file, the same way it reads a
// database row's label.
func (state *State) databaseNewConnectionLabel() string {
	return state.messages.Database.PickerTitle
}

func (state *State) databaseSidebarSearchLabel() string {
	return state.messages.Database.SidebarSearchPlaceholder
}

// databaseConnectPickerCandidates lists the saved profiles the new-tab picker
// offers after the hosts, under a virtual group built here so the picker's own
// heading, sorting and recency logic treat them like hosts from one group. The
// candidate's item number is the profile's place in state.database.profiles,
// kept so a hit always names the bookmark the row was built from.
func (state *State) databaseConnectPickerCandidates(add func(connectPickerCandidate)) {
	if len(state.database.profiles) == 0 {
		return
	}
	group := &hostGroup{Name: state.messages.Database.SidebarGroup, Count: strconv.Itoa(len(state.database.profiles))}
	indexes := make([]int, 0, len(state.database.profiles))
	for index := range state.database.profiles {
		indexes = append(indexes, index)
	}
	sort.SliceStable(indexes, func(left, right int) bool {
		first, second := state.database.profiles[indexes[left]], state.database.profiles[indexes[right]]
		firstGroup, secondGroup := databaseSidebarGroupName(first), databaseSidebarGroupName(second)
		if (firstGroup == "") != (secondGroup == "") {
			return secondGroup == ""
		}
		if firstGroup != secondGroup {
			return strings.ToLower(firstGroup) < strings.ToLower(secondGroup)
		}
		return strings.ToLower(first.Name) < strings.ToLower(second.Name)
	})
	for _, index := range indexes {
		profile := state.database.profiles[index]
		add(connectPickerCandidate{label: profile.Name, detail: databaseCatalogDetail(profile), target: connectPickDatabaseID(index), group: group})
	}
}

// connectPickerDatabaseGroupKey is the tree fold key of the database group: it
// cannot collide with a folder name or the unnamed bucket's key.
const connectPickerDatabaseGroupKey = "\x00connect-picker-databases"

// appendDatabaseConnectPickerTree appends the saved profiles to the new-tab
// picker's host tree as one virtual group at the root, folded like a host
// group; a search still matches the rows inside a closed group.
func (state *State) appendDatabaseConnectPickerTree(entries []commandPaletteEntry) []commandPaletteEntry {
	if len(state.database.profiles) == 0 {
		return entries
	}
	palette := &state.commandPalette
	key := connectPickerDatabaseGroupKey
	expanded := palette.connectGroupExpanded(key)
	group := &hostGroup{Name: state.messages.Database.SidebarGroup, Count: strconv.Itoa(len(state.database.profiles))}
	entries = append(entries, commandPaletteEntry{
		label: state.connectPickerGroupLabel(*group), detail: group.Count,
		header: true, foldKey: key, expanded: expanded, depth: 0,
	})
	indexes := make([]int, 0, len(state.database.profiles))
	for index := range state.database.profiles {
		indexes = append(indexes, index)
	}
	sort.SliceStable(indexes, func(left, right int) bool {
		first, second := state.database.profiles[indexes[left]], state.database.profiles[indexes[right]]
		firstGroup, secondGroup := databaseSidebarGroupName(first), databaseSidebarGroupName(second)
		if (firstGroup == "") != (secondGroup == "") {
			return secondGroup == ""
		}
		if firstGroup != secondGroup {
			return strings.ToLower(firstGroup) < strings.ToLower(secondGroup)
		}
		return strings.ToLower(first.Name) < strings.ToLower(second.Name)
	})
	for _, index := range indexes {
		profile := state.database.profiles[index]
		entry := connectPickerCandidate{label: profile.Name, detail: databaseCatalogDetail(profile), target: connectPickDatabaseID(index), group: group}.entry()
		entry.hostGroup = state.hostGroupLabel(*group)
		entry.depth = 1
		entry.groupFolded = !expanded
		entries = append(entries, entry)
	}
	return entries
}

// databaseSidebarRowAt is the database view of one session-manager row: the
// database rows are the panel's tail, so its position names the row.
func (state *State) databaseSidebarRowAt(i int) (databaseSidebarRow, bool) {
	sidebar := &state.database.sidebar
	at := i - sidebar.first
	if sidebar.first < 0 || at < 0 || at >= len(sidebar.rows) || sidebar.rows[at].at != i {
		return databaseSidebarRow{}, false
	}
	return sidebar.rows[at], true
}

// databaseSidebarProfile is the only way the shared sidebar reaches a saved
// profile: it is a bounds check around the database-owned slice.
func (state *State) databaseSidebarProfile(index int) (databaseProfile, bool) {
	if index < 0 || index >= len(state.database.profiles) {
		return databaseProfile{}, false
	}
	return state.database.profiles[index], true
}

// databaseSidebarEntryOK says the row still names a saved profile: a paint may
// come between a profile's removal and the rebuild of the rows.
func (state *State) databaseSidebarEntryOK(i int) bool {
	row, ok := state.databaseSidebarRowAt(i)
	if !ok || row.profile < 0 {
		return ok
	}
	_, ok = state.databaseSidebarProfile(row.profile)
	return ok
}

// databaseSidebarProfileFromHit maps a tree row or its label to its profile.
func (state *State) databaseSidebarProfileFromHit(id gfx.ID) (databaseProfile, bool) {
	panel := &state.hostsPanel
	if id.IsZero() || !panel.open {
		return databaseProfile{}, false
	}
	for i := range panel.rows {
		if id != panel.tree.RowID(i) {
			continue
		}
		row, ok := state.databaseSidebarRowAt(i)
		if !ok || row.profile < 0 {
			return databaseProfile{}, false
		}
		return state.databaseSidebarProfile(row.profile)
	}
	return databaseProfile{}, false
}

// databaseSidebarGroupFromHit maps a press on the virtual group's row or
// disclosure to its row.
func (state *State) databaseSidebarGroupFromHit(id gfx.ID) bool {
	panel := &state.hostsPanel
	if id.IsZero() || !panel.open {
		return false
	}
	for i := range panel.rows {
		if id != panel.tree.RowID(i) && id != panel.tree.DisclosureID(i) {
			continue
		}
		row, ok := state.databaseSidebarRowAt(i)
		return ok && row.profile == databaseSidebarGroupRow
	}
	return false
}

// databaseSidebarMatches applies the search box's words to the same catalog
// text the database page uses (name, address, database, kind, tags, groups).
func (state *State) databaseSidebarMatches(profile databaseProfile, words []string) bool {
	if len(words) == 0 {
		return true
	}
	text := strings.ToLower(databaseCatalogEntryText(profile))
	for _, word := range words {
		if !strings.Contains(text, word) {
			return false
		}
	}
	return true
}

func databaseSidebarGroupName(profile databaseProfile) string {
	if len(profile.Groups) == 0 {
		return ""
	}
	return strings.TrimSpace(profile.Groups[0])
}

// appendDatabaseHostsPanelRows adds the virtual group and its profiles after
// the host rows. Profiles follow the database page's first-group order, with
// ungrouped profiles last; the profile each row repeats is kept in the sidebar's
// own table rather than in the shared row struct.
func (state *State) appendDatabaseHostsPanelRows(panel *hostsPanel, words []string) {
	sidebar := &state.database.sidebar
	sidebar.rows = sidebar.rows[:0]
	sidebar.first = -1
	// The connected-only filter is about live sessions: saved database
	// profiles are bookmarks, not connections, so they stand aside with the
	// disconnected hosts.
	if !state.databaseSidebarShowsDatabases() || panel.connectedOnly {
		sidebar.count = 0
		return
	}
	sidebar.first = len(panel.rows)
	sidebar.rows = append(sidebar.rows, databaseSidebarRow{at: len(panel.rows), profile: databaseSidebarGroupRow})
	panel.rows = append(panel.rows, hostTreeRow{Kind: hostTreeDatabase, GroupIndex: -1, HostIndex: -1})
	indexes := make([]int, 0, len(state.database.profiles))
	for index, profile := range state.database.profiles {
		if state.databaseSidebarMatches(profile, words) {
			indexes = append(indexes, index)
		}
	}
	sidebar.count = len(indexes)
	sort.SliceStable(indexes, func(left, right int) bool {
		first, second := state.database.profiles[indexes[left]], state.database.profiles[indexes[right]]
		firstGroup, secondGroup := databaseSidebarGroupName(first), databaseSidebarGroupName(second)
		if firstGroup == "" && secondGroup != "" {
			return false
		}
		if secondGroup == "" && firstGroup != "" {
			return true
		}
		if firstGroup != secondGroup {
			return strings.ToLower(firstGroup) < strings.ToLower(secondGroup)
		}
		return strings.ToLower(first.Name) < strings.ToLower(second.Name)
	})
	if len(indexes) == 0 {
		sidebar.rows = append(sidebar.rows, databaseSidebarRow{at: len(panel.rows), profile: databaseSidebarEmptyRow})
		panel.rows = append(panel.rows, hostTreeRow{Kind: hostTreeDatabase, GroupIndex: -1, HostIndex: -1, Depth: 1})
		return
	}
	if !sidebar.expanded {
		return
	}
	for _, index := range indexes {
		sidebar.rows = append(sidebar.rows, databaseSidebarRow{at: len(panel.rows), profile: index})
		panel.rows = append(panel.rows, hostTreeRow{Kind: hostTreeDatabase, GroupIndex: -1, HostIndex: -1, Depth: 1})
	}
}

// databaseSidebarRowKey names a database row so the Tree keeps its focus as
// rows above it open and close, apart from the groups' odd and hosts' even keys.
func (state *State) databaseSidebarRowKey(i int) int {
	row, ok := state.databaseSidebarRowAt(i)
	switch {
	case !ok:
		return hostsPanelDatabaseKeyBase + i
	case row.profile == databaseSidebarGroupRow:
		return hostsPanelDatabaseKeyBase - 1
	case row.profile == databaseSidebarEmptyRow:
		return hostsPanelDatabaseKeyBase
	}
	return hostsPanelDatabaseKeyBase + 2*row.profile + 2
}

func (state *State) databaseSidebarRowNode(i int) ui.TreeNode {
	row, ok := state.databaseSidebarRowAt(i)
	if !ok {
		return ui.TreeNode{Height: hostsPanelHostRow}
	}
	sidebar := &state.database.sidebar
	switch row.profile {
	case databaseSidebarGroupRow:
		return ui.TreeNode{Depth: 0, Branch: true, Expanded: sidebar.expanded, Height: hostsPanelGroupRow}
	case databaseSidebarEmptyRow:
		return ui.TreeNode{Depth: 1, Height: hostsPanelHostRow}
	}
	selected := false
	if profile, ok := state.databaseSidebarProfile(row.profile); ok {
		selected = sidebar.selected == profile.ID
	}
	return ui.TreeNode{Depth: 1, Height: hostsPanelHostRow, Selected: selected}
}

func (state *State) databaseSidebarRowLabel(i int) string {
	row, ok := state.databaseSidebarRowAt(i)
	if !ok {
		return ""
	}
	switch row.profile {
	case databaseSidebarGroupRow:
		return state.messages.Database.SidebarGroup
	case databaseSidebarEmptyRow:
		return state.messages.Database.SidebarEmpty
	}
	if profile, ok := state.databaseSidebarProfile(row.profile); ok {
		return profile.Name
	}
	return state.messages.Database.SidebarEmpty
}

// declareDatabaseSidebarRow declares what is in a database row after the Tree's
// chevron: the group's name and count, the empty hint, or a profile's badge,
// name and status light. The badge and the light are painted into their slots
// by the row's drawer.
func (state *State) declareDatabaseSidebarRow(i int) {
	row, ok := state.databaseSidebarRowAt(i)
	if !ok {
		return
	}
	panel, sidebar, pal := &state.hostsPanel, &state.database.sidebar, state.pal
	if row.profile == databaseSidebarGroupRow {
		ui.Row().Fill().Gap(6).Items(ui.Center).Children(func() {
			folder := lucideIcons[iconFolderSolid]
			if sidebar.expanded {
				folder = lucideIcons[iconFolderSolidOpen]
			}
			ui.Icon(folder).Size(16, 16).Shrink(0)
			ui.Text(state.messages.Database.SidebarGroup).FontSize(metrics.FontSizeM).Weight(gfx.WeightSemibold).Color(pal.text).Ellipsis().Shrink(1)
			ui.Text(strconv.Itoa(sidebar.count)).FontSize(metrics.FontSizeS).Weight(gfx.WeightMedium).Color(pal.faint).Shrink(0)
		})
		return
	}
	profile, ok := state.databaseSidebarProfile(row.profile)
	if !ok {
		ui.Row().Fill().Items(ui.Center).Children(func() {
			ui.Text(state.messages.Database.SidebarEmpty).FontSize(metrics.FontSizeS).Color(pal.muted).Ellipsis()
		})
		return
	}
	d := panel.drawer(state, i)
	ui.Row().Fill().Gap(8).Items(ui.Center).PadSides(0, 0, 0, 4).Draw(d.fn).Children(func() {
		ui.Slot().Size(hostsPanelBadge, hostsPanelBadge).Shrink(0)
		ui.Text(profile.Name).FontSize(metrics.FontSizeM).Weight(gfx.WeightMedium).Color(pal.text).Ellipsis().Shrink(1)
		if panel.bounds.Width >= 260 {
			if profile.ProductionProtection {
				state.declareDatabaseBadge(state.messages.Database.ProductionBadge, pal.warning)
			}
			if profile.ReadOnly {
				state.declareDatabaseBadge(state.messages.Database.ReadOnly, pal.muted)
			}
		}
		ui.Spacer()
		ui.Slot().Size(hostsPanelLight, hostsPanelLight).Shrink(0)
	})
}

// paintDatabaseHostsPanelRow paints the MY/RE glyph and the aggregated status
// light into the slots the row's declaration leaves for them.
func (state *State) paintDatabaseHostsPanelRow(d *ui.DrawContext, i int) {
	row, ok := state.databaseSidebarRowAt(i)
	if !ok {
		return
	}
	profile, ok := state.databaseSidebarProfile(row.profile)
	if !ok {
		return
	}
	m, pal := state.messages.Database, state.pal
	open, connecting, failed := state.databaseProfileBadge(profile.ID)
	kind, color, status := lightIdle, pal.faint, m.NotOpen
	switch {
	case connecting:
		kind, color, status = lightBusy, pal.accent, m.Connecting
	case failed:
		kind, color, status = lightFault, pal.danger, m.ConnectFailed
	case open > 0:
		kind, color, status = lightOn, pal.success, fmt.Sprintf(m.OpenTabsFmt, open)
	}
	// The tooltip is address and database only: no credential ever reaches it.
	d.Canvas.HintSince(gfx.Mark{}, state.hostsPanel.tree.RowID(i), databaseCatalogDetail(profile)+" · "+status)
	room := d.Rect
	badge := gfx.Rect{X: room.X + 4, Y: room.Y + (room.Height-hostsPanelBadge)/2, Width: hostsPanelBadge, Height: hostsPanelBadge}
	d.Canvas.Rounded(badge, 4, pal.surfaceSoft)
	d.Canvas.RoundedBorder(badge, 4, 1, pal.line, pal.workspace)
	glyph, glyphColor := databaseKindGlyph(profile.Kind), pal.muted
	if glyph == "RE" {
		glyphColor = pal.danger
	}
	d.Canvas.LabelCenter(glyph, badge, gfx.TextStyle{Size: 10, Weight: gfx.WeightSemibold, Color: glyphColor})
	paintLight(d.Canvas, room.X+room.Width-hostsPanelLight/2, room.Y+room.Height/2, kind, color, pal.workspace)
}

// databaseSidebarToggled opens or closes the database group after the paint
// that declared it.
func (state *State) databaseSidebarToggled() {
	ui.After(func() {
		state.database.sidebar.expanded = !state.database.sidebar.expanded
		state.hostsPanel.stale = true
	})
}

// databaseSidebarChosen applies a click on a database row: the group opens or
// closes, and a profile is remembered without joining the host batch.
func (state *State) databaseSidebarChosen(i int) {
	row, ok := state.databaseSidebarRowAt(i)
	if !ok {
		return
	}
	if row.profile == databaseSidebarGroupRow {
		state.databaseSidebarToggled()
		return
	}
	if profile, ok := state.databaseSidebarProfile(row.profile); ok {
		state.database.sidebar.selected = profile.ID
	}
}

// databaseSidebarPointer handles a press on a database row: a double click
// opens the profile, and a secondary press opens its menu or, on the group row,
// leaves for the database page.
func (state *State) databaseSidebarPointer(event gfx.PointerEvent, at gfx.Point) (gfx.EventResult, bool) {
	sidebar := &state.database.sidebar
	if profile, ok := state.databaseSidebarProfileFromHit(event.Target); ok {
		switch {
		case event.Button == gfx.PointerButtonPrimary && event.DoubleClick():
			return state.openDatabaseProfileFromPanel(profile), true
		case event.Button == gfx.PointerButtonSecondary:
			state.hostBlankMenu.open = false
			state.hostMenu.open = false
			state.groupActions.open = false
			sidebar.selected = profile.ID
			sidebar.menu = databaseSidebarMenu{open: true, at: at, id: profile.ID}
			return gfx.EventResult{Handled: true, Repaint: true}, true
		}
		return gfx.EventResult{}, false
	}
	if state.databaseSidebarGroupFromHit(event.Target) && event.Button == gfx.PointerButtonSecondary {
		state.hostBlankMenu.open = false
		state.hostMenu.open = false
		state.groupActions.open = false
		sidebar.menu.open = false
		state.setActiveSection(sectionDatabases)
		state.save()
		return gfx.EventResult{Handled: true, Repaint: true}, true
	}
	return gfx.EventResult{}, false
}

// databaseSidebarKey opens the profile the keyboard is on when Enter is pressed;
// a database row is never part of the host batch.
func (state *State) databaseSidebarKey(event gfx.KeyEvent) (gfx.EventResult, bool) {
	profile, ok := state.databaseSidebarProfileFromHit(event.Target)
	if !ok {
		return gfx.EventResult{}, false
	}
	if event.Key == gfx.KeyEnter && event.Modifiers == 0 {
		return state.openDatabaseProfileFromPanel(profile), true
	}
	return gfx.EventResult{}, false
}

// openDatabaseProfileFromPanel opens the row's profile and records the row as
// selected, without touching the host batch.
func (state *State) openDatabaseProfileFromPanel(profile databaseProfile) gfx.EventResult {
	if !state.openDatabaseProfileByID(profile.ID) {
		return gfx.EventResult{}
	}
	state.database.sidebar.selected = profile.ID
	return gfx.EventResult{Handled: true, Repaint: true}
}

// declareDatabaseSidebarMenu declares the secondary-press menu of a database
// row; the entries all route through database_tabs.go's exposed functions.
func (state *State) declareDatabaseSidebarMenu() {
	menu := &state.database.sidebar.menu
	if !menu.open {
		return
	}
	if state.modal != modalNone || !state.hostsPanelLive() {
		menu.open = false
		return
	}
	m := state.messages.Database
	var rows menuRows
	rows.add(components.ContextMenuItem{ID: hitDatabaseSidebarOpen, Label: m.SidebarOpen, Icon: lucideIcons[iconPlay]})
	rows.add(components.ContextMenuItem{ID: hitDatabaseSidebarEdit, Label: m.SidebarEdit, Icon: lucideIcons[iconPencil]})
	rows.add(components.ContextMenuItem{ID: hitDatabaseSidebarTest, Label: m.SidebarTest, Icon: lucideIcons[iconPlug]})
	id := menu.id
	state.declareRowsMenu(&menu.open, menu.at, hitDatabaseSidebarDismiss, &rows, func(hit gfx.ID) {
		state.chooseDatabaseSidebarMenu(id, hit)
	})
}

func (state *State) chooseDatabaseSidebarMenu(id string, hit gfx.ID) {
	switch hit {
	case hitDatabaseSidebarOpen:
		state.openDatabaseProfileByID(id)
	case hitDatabaseSidebarEdit:
		state.editDatabaseProfileByID(id)
	case hitDatabaseSidebarTest:
		state.testDatabaseProfileByID(id)
	}
}
