package workbench

import (
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

// databaseHostPage is the database group at the tail of the hosts page's list:
// a virtual group row and, under it, the saved profiles, all rows of the hosts
// Tree. The group is a view of the page, not a saved host, so its state lives
// here with the database feature and never in the shared host structures.
type databaseHostPage struct {
	expanded bool
	first    int
	rows     []databaseSidebarRow
	// pencil holds each profile row's edit button rectangle from the last paint.
	// A Tree row's own hit covers the pencil drawn inside it, so the pointer
	// reads this rectangle instead of a hit the row would swallow.
	pencil map[int]gfx.Rect
}

func (state *State) databaseHostPageInit() {
	state.database.hostPage.expanded = true
}

// databaseHostListHasRows reports whether the hosts page's list has any row at
// all: a visible host or a saved database profile. The page shows its empty
// state only when both are absent, so the database group never hides it.
func (state *State) databaseHostListHasRows() bool {
	return len(state.visible) > 0 || len(state.database.profiles) > 0
}

// databaseHostPageKeyBase sits past the hosts' even keys, whose range is
// 2*[0, 2^30): a database row's key can never collide with a host's. It stays
// below 2^31, the numbers gfx.Index names.
const databaseHostPageKeyBase = 1 << 29

// appendDatabaseHostPageRows adds the database virtual group and its matching
// profiles after the host rows, in the same first-group order the sidebar uses.
// It is called from the one place that rebuilds the hosts page's rows.
func (state *State) appendDatabaseHostPageRows(rows []hostTreeRow) []hostTreeRow {
	page := &state.database.hostPage
	page.rows = page.rows[:0]
	page.first = len(rows)
	page.rows = append(page.rows, databaseSidebarRow{at: page.first, profile: databaseSidebarGroupRow})
	rows = append(rows, hostTreeRow{Kind: hostTreeDatabase, GroupIndex: -1, HostIndex: -1, Depth: 0})
	indexes := make([]int, 0, len(state.database.profiles))
	for index, profile := range state.database.profiles {
		if state.databaseSidebarMatches(profile, state.hostSearchGroups.words) {
			indexes = append(indexes, index)
		}
	}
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
		page.rows = append(page.rows, databaseSidebarRow{at: page.first + 1, profile: databaseSidebarEmptyRow})
		return append(rows, hostTreeRow{Kind: hostTreeDatabase, GroupIndex: -1, HostIndex: -1, Depth: 1})
	}
	if !page.expanded {
		return rows
	}
	for _, index := range indexes {
		page.rows = append(page.rows, databaseSidebarRow{at: len(rows), profile: index})
		rows = append(rows, hostTreeRow{Kind: hostTreeDatabase, GroupIndex: -1, HostIndex: -1, Depth: 1})
	}
	return rows
}

// databaseHostPageRowAt is the database view of one hosts-page row; the group
// row and the profiles are the list's tail, so its position names the row.
func (state *State) databaseHostPageRowAt(i int) (databaseSidebarRow, bool) {
	page := &state.database.hostPage
	at := i - page.first
	if page.first < 0 || at < 0 || at >= len(page.rows) || page.rows[at].at != i {
		return databaseSidebarRow{}, false
	}
	return page.rows[at], true
}

// databaseHostPageEntryOK says the row still names a saved profile.
func (state *State) databaseHostPageEntryOK(i int) bool {
	row, ok := state.databaseHostPageRowAt(i)
	if !ok || row.profile < 0 {
		return ok
	}
	_, ok = state.databaseSidebarProfile(row.profile)
	return ok
}

// databaseHostPageKey names a database row of the hosts page's Tree apart from
// the hosts' even keys; the empty and profile keys stay even too, so the
// hosts' odd-and-even reading never mistakes one for a group.
func (state *State) databaseHostPageKey(i int) int {
	row, ok := state.databaseHostPageRowAt(i)
	if !ok {
		return databaseHostPageKeyBase
	}
	switch row.profile {
	case databaseSidebarGroupRow:
		return databaseHostPageKeyBase
	case databaseSidebarEmptyRow:
		return databaseHostPageKeyBase + 2
	}
	return databaseHostPageKeyBase + 2*(row.profile+2)
}

// databaseHostPageNode describes one database row of the hosts page's Tree.
func (state *State) databaseHostPageNode(i int) (ui.TreeNode, bool) {
	row, ok := state.databaseHostPageRowAt(i)
	if !ok {
		return ui.TreeNode{}, false
	}
	page := &state.database.hostPage
	switch row.profile {
	case databaseSidebarGroupRow:
		return ui.TreeNode{Depth: 0, Branch: true, Expanded: page.expanded, Height: hostGroupRowHeight}, true
	case databaseSidebarEmptyRow:
		return ui.TreeNode{Depth: 1, Height: hostRowHeight}, true
	}
	return ui.TreeNode{Depth: 1, Height: hostRowHeight}, true
}

// databaseHostPageLabel names a database row for the Tree and typing ahead.
func (state *State) databaseHostPageLabel(i int) string {
	row, ok := state.databaseHostPageRowAt(i)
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
	return ""
}

// databaseHostRowLead is the air a database row's badge takes before its name,
// mirroring the host rows' avatar lead and trail without their checkbox.
const databaseHostRowLead = float32(hostAvatarLead + hostAvatarSize + hostAvatarTrail)

// declareDatabaseHostPageRow declares a database row's content in the hosts
// page's list: the group's name and count, or a profile's badge, name and
// badges, with the status light and the edit pencil at the far end.
func (state *State) declareDatabaseHostPageRow(c ui.C, d *hostRowDrawer, i, left int, rowWidth float32) {
	row, ok := state.databaseHostPageRowAt(i)
	if !ok {
		return
	}
	pal, m := state.pal, state.messages.Database
	if row.profile == databaseSidebarGroupRow {
		page := &state.database.hostPage
		folder := lucideIcons[iconFolderSolid]
		if page.expanded {
			folder = lucideIcons[iconFolderSolidOpen]
		}
		count := 0
		for _, r := range page.rows {
			if r.profile >= 0 {
				count++
			}
		}
		ui.Row(c).Fill().Height(hostGroupRowHeight).Gap(6).Items(ui.Center).Children(func() {
			ui.Icon(c, folder).Size(16, 16).Shrink(0)
			ui.Text(c, m.SidebarGroup).FontSize(metrics.FontSizeM).Weight(gfx.WeightSemibold).Color(pal.text).Ellipsis().Shrink(1)
			ui.Text(c, strconv.Itoa(count)).FontSize(metrics.FontSizeS).Weight(gfx.WeightMedium).Color(pal.faint).Shrink(0)
			ui.Spacer(c)
			state.declareDatabaseHostPageAdd(c)
		})
		return
	}
	profile, ok := state.databaseSidebarProfile(row.profile)
	if !ok {
		ui.Row(c).Fill().Height(hostRowHeight).Items(ui.Center).Children(func() {
			ui.Text(c, m.SidebarEmpty).FontSize(metrics.FontSizeS).Color(pal.muted).Ellipsis()
		})
		return
	}
	// The row is its own Stack and Row, as a host row is. Declaring the columns
	// straight into the row's slot let a full-width name column overflow and wrap
	// the buttons under it, drawing the pencil in the next row where that row's
	// hit took the press.
	ui.Stack(c).Fill().Height(hostRowHeight).Children(func() {
		ui.Row(c).Fill().Items(ui.Center).Children(func() {
			d.avatar = ui.Slot(c).Size(hostsPanelBadge, hostsPanelBadge).Shrink(0).MarginSides(0, hostAvatarTrail, 0, hostAvatarLead)
			// The name takes the room the buttons leave, and the buttons keep their
			// own width, so neither is squeezed or pushed to the next row.
			ui.Column(c).Grow(1).Shrink(1).Children(func() {
				ui.Text(c, profile.Name).FontSize(metrics.FontSizeM).Weight(gfx.WeightSemibold).Color(pal.text).LineHeight(hostNameLeading).Ellipsis()
				detail := databaseCatalogDetail(profile)
				if profile.ProductionProtection {
					detail += " · " + m.ProductionBadge
				}
				if profile.ReadOnly {
					detail += " · " + m.ReadOnly
				}
				ui.Text(c, detail).FontSize(metrics.FontSizeS).Color(pal.muted).LineHeight(hostSubtitleLeading).Ellipsis()
			})
			ui.Row(c).Shrink(0).Items(ui.Center).Children(func() {
				edit := hitHostDatabaseEdit.At(row.profile)
				var wash gfx.Color
				if canvas := c.Canvas(); canvas != nil && (canvas.Hovered() == edit || canvas.FocusVisible() == edit) {
					wash = pal.line
				}
				ui.Stack(c).Size(28, 28).Shrink(0).HitWith(edit, m.Edit, gfx.HitOptions{Role: gfx.RoleButton, SkipFocus: true, Hint: m.Edit}).Children(func() {
					ui.Row(c).Fill().Radius(radius.control).Background(wash)
					ui.Row(c).Fill().Items(ui.Center).Justify(ui.Center).Children(func() {
						ui.Icon(c, lucideIcons[iconPencil]).Size(14, 14).Color(pal.muted).Shrink(0)
					})
				})
				d.light = ui.Slot(c).Size(hostConnectionLight, hostConnectionLight).MarginSides(0, 8, 0, 0)
			})
		})
	})
}

// hostRowTrail is the room a database row's status light and edit pencil take
// after its name: the pencil, the light, and the air between and after them. A
// row's columns stop short of it, so a long name ellipsizes before the buttons
// rather than under them.
const hostRowTrail = 28 + 8 + hostConnectionLight + 8

// declareDatabaseHostPageAdd declares the "+" at the group row's end: it is the
// hosts page's create entry for a database, matching the pencil the profile rows
// carry and the new-connection picker every other protocol starts from.
func (state *State) declareDatabaseHostPageAdd(c ui.C) {
	m, pal := state.messages.Database, state.pal
	add := hitHostDatabaseAdd
	var wash gfx.Color
	if canvas := c.Canvas(); canvas != nil && (canvas.Hovered() == add || canvas.FocusVisible() == add) {
		wash = pal.line
	}
	ui.Stack(c).Size(28, 28).Shrink(0).HitWith(add, m.Add, gfx.HitOptions{Role: gfx.RoleButton, SkipFocus: true, Hint: m.Add}).Children(func() {
		ui.Row(c).Fill().Radius(radius.control).Background(wash)
		ui.Row(c).Fill().Items(ui.Center).Justify(ui.Center).Children(func() {
			ui.Icon(c, lucideIcons[iconPlus]).Size(14, 14).Color(pal.muted).Shrink(0)
		})
	})
}

// databaseHostAddClick opens the shared new-connection picker focused on the
// entry that starts a new database profile. The new-tab page's database button
// and the hosts page's group row both come through here, so a database is created
// from one dialog whatever the entry point.
func (state *State) databaseHostAddClick() {
	state.openNewConnectionPicker()
	state.newConnection.selected = len(state.newConnectionChoices()) - 1
}

// recordDatabasePencilBounds reads each database row's pencil rectangle from
// the hits the paint just declared. The pencil's own hit names the row, so it
// carries the rectangle the pencil was drawn in; a Tree row's hit is declared
// after it and covers it, which is why the press is matched here instead.
func (state *State) recordDatabasePencilBounds(canvas *gfx.Canvas) {
	page := &state.database.hostPage
	if len(page.rows) == 0 {
		return
	}
	if page.pencil == nil {
		page.pencil = map[int]gfx.Rect{}
	}
	clear(page.pencil)
	hits := canvas.Hits()
	for _, row := range page.rows {
		if row.profile < 0 {
			continue
		}
		id := hitHostDatabaseEdit.At(row.profile)
		for index := len(hits) - 1; index >= 0; index-- {
			if hits[index].ID != id || hits[index].IsLabel || hits[index].Bounds.Width <= 0 {
				continue
			}
			page.pencil[row.profile] = hits[index].Bounds
			break
		}
	}
}

// paintDatabaseHostPageRow paints a database row's MY/RE glyph and status light
// into the slot the declaration left, as the session manager does.
func (state *State) paintDatabaseHostPageRow(ctx *ui.DrawContext, i int) {
	row, ok := state.databaseHostPageRowAt(i)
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
	ctx.Canvas.HintSince(gfx.Mark{}, state.hostList.tree.RowID(i), databaseCatalogDetail(profile)+" · "+status)
	room := ctx.Rect
	badge := gfx.Rect{X: room.X + hostAvatarLead, Y: room.Y + (room.Height-hostsPanelBadge)/2, Width: hostsPanelBadge, Height: hostsPanelBadge}
	ctx.Canvas.Rounded(badge, 4, pal.surfaceSoft)
	ctx.Canvas.RoundedBorder(badge, 4, 1, pal.line, pal.workspace)
	glyph, glyphColor := databaseKindGlyph(profile.Kind), pal.muted
	if glyph == "RE" {
		glyphColor = pal.danger
	}
	ctx.Canvas.LabelCenter(glyph, badge, gfx.TextStyle{Size: 10, Weight: gfx.WeightSemibold, Color: glyphColor})
	if room.Width > 0 {
		paintLight(ctx.Canvas, room.X+room.Width-8, room.Y+room.Height/2, kind, color, pal.workspace)
	}
}

// databaseHostPageToggled flips the group after the paint that declared it.
func (state *State) databaseHostPageToggled(c ui.C) {
	c.After(func() {
		state.database.hostPage.expanded = !state.database.hostPage.expanded
		state.rebuildHostTreeRows()
	})
}

// databaseHostPageChosen applies a click on a database row: the group opens or
// closes, and a profile row is remembered as the hosts page's selection.
func (state *State) databaseHostPageChosen(c ui.C, i int) {
	row, ok := state.databaseHostPageRowAt(i)
	if !ok {
		return
	}
	if row.profile == databaseSidebarGroupRow {
		state.databaseHostPageToggled(c)
		return
	}
	if profile, ok := state.databaseSidebarProfile(row.profile); ok {
		state.selectedHostID = 0
		state.status = state.messages.StatusSelected + profile.Name
	}
}

// databaseHostPageRowFromHit maps a hosts-page Tree hit to its database row,
// by the row's own identity or its disclosure's, like the sidebar does.
func (state *State) databaseHostPageRowFromHit(id gfx.ID) (databaseSidebarRow, bool) {
	if id.IsZero() {
		return databaseSidebarRow{}, false
	}
	for i := range state.hostTreeRows {
		if state.hostTreeRows[i].Kind != hostTreeDatabase {
			continue
		}
		if id == state.hostList.tree.RowID(i) || id == state.hostList.tree.DisclosureID(i) {
			return state.databaseHostPageRowAt(i)
		}
	}
	return databaseSidebarRow{}, false
}

// databaseHostListPointer handles a press on a hosts-page database row: a
// double click opens the profile, a secondary press opens its menu, and the
// edit pencil opens the edit dialog.
func (state *State) databaseHostListPointer(event gfx.PointerEvent, row databaseSidebarRow) (gfx.EventResult, bool) {
	if row.profile == databaseSidebarGroupRow {
		if event.Button == gfx.PointerButtonSecondary {
			state.setActiveSection(sectionDatabases)
			state.save()
			return gfx.EventResult{Handled: true, Repaint: true}, true
		}
		return gfx.EventResult{}, false
	}
	profile, ok := state.databaseSidebarProfile(row.profile)
	if !ok {
		return gfx.EventResult{}, false
	}
	if event.Button == gfx.PointerButtonPrimary && event.Kind == gfx.PointerDown {
		if rect, ok := state.database.hostPage.pencil[row.profile]; ok && pointInRect(event.X, event.Y, rect) {
			state.databaseHostEditClick(hitHostDatabaseEdit.At(row.profile))
			return gfx.EventResult{Handled: true, Repaint: true}, true
		}
	}
	switch {
	case event.Button == gfx.PointerButtonPrimary && event.DoubleClick():
		return state.openDatabaseProfileFromPanel(profile), true
	case event.Button == gfx.PointerButtonSecondary:
		state.hostMenu.open = false
		state.hostBlankMenu.open = false
		state.database.sidebar.menu = databaseSidebarMenu{open: true, at: gfx.Point{X: event.X, Y: event.Y}, id: profile.ID}
		return gfx.EventResult{Handled: true, Repaint: true}, true
	}
	return gfx.EventResult{}, false
}

// databaseHostEditClick opens a hosts-page database row's edit dialog.
func (state *State) databaseHostEditClick(id gfx.ID) {
	profileIndex, ok := id.In(hitHostDatabaseEdit)
	if !ok {
		return
	}
	if profile, ok := state.databaseSidebarProfile(profileIndex); ok {
		state.openDatabaseProfileDialog(profile.ID)
	}
}
