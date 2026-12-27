package workbench

import (
	"slices"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

// newtabPageHits is the place of the controls this file paints.
var newtabPageHits = tree.Feature("newtab-page")

// The new-tab page lists where a tab can connect: this computer first, then the
// saved hosts, then the full host list. Its hit identities are a block of their own.
var (
	hitNewTabLocal    = tree.ID(newtabPageHits, "new-tab-local")
	hitNewTabShells   = tree.ID(newtabPageHits, "new-tab-shells")
	hitNewTabHostList = tree.Sub(newtabPageHits, tree.Name("new-tab-host"))
	// hitNewTabHostEdit is the pencil of a host row, by the row's place: it
	// opens the host for editing instead of connecting.
	hitNewTabHostEdit = tree.Sub(newtabPageHits, tree.Name("new-tab-host-edit"))
	// hitNewTabHostNew adds a host right from the page.
	hitNewTabHostNew = tree.ID(newtabPageHits, "new-tab-host-new")
)

const (
	newTabMaxHosts = 8
)

const (
	newTabCardWidth = float32(440)
	newTabRowHeight = float32(48)
	newTabTitle     = float32(44)
	newTabFooter    = float32(56)
)

// declareNewTabPage declares the empty pane's places a connection can go, in the
// page at the pane's room. It shows as many hosts as the pane's height holds; the
// rest are one click away under All hosts. The badges and footer buttons are
// painted after the page, into the slots it leaves.
func (state *State) declareNewTabPage(bounds gfx.Rect) {
	pal := state.pal
	chrome := &state.chrome
	chrome.newTabBadges = chrome.newTabBadges[:0]
	chrome.newTabShells = ui.Box{}
	chrome.newTabAdd = ui.Box{}
	chrome.newTabAll = ui.Box{}
	chrome.newTabShown = min(newTabCardWidth, bounds.Width-48) >= 200
	if !chrome.newTabShown {
		ui.Column().Fill().Background(state.wallpaperSurface(pal.workspace))
		return
	}
	m := state.messages
	width := min(newTabCardWidth, bounds.Width-48)
	room := int((bounds.Height - newTabTitle - newTabFooter - 48) / newTabRowHeight)
	rows := min(max(room, 1), newTabMaxHosts+1)
	hosts := min(rows-1, len(state.hosts))
	databases := min(max(rows-1-hosts, 0), len(state.database.profiles))
	if state.terminalOnly {
		hosts = 0
	}
	state.orderNewTabHosts(hosts)
	local := localHost(m.LocalTerminalTitle)

	ui.Column().Fill().PadSides(16, 0, 0, 0).Items(ui.Center).Justify(ui.Center).Background(state.wallpaperSurface(pal.workspace)).Children(func() {
		ui.Column().Width(width).Shrink(0).MarginSides(0, 0, 48, 0).Children(func() {
			ui.Text(m.NewTabConnectTo).FontSize(16).Weight(gfx.WeightSemibold).Color(pal.text).LineHeight(26).MarginSides(0, 0, newTabTitle-26, 0)
			ui.Stack().Children(func() {
				ui.Row().Fill().Radius(radius.popup).Border(1, pal.line).Background(pal.surface)
				ui.Column().Children(func() {
					state.newTabRow(hitNewTabLocal, local, m.LocalTerminal, local.Address, hosts+databases > 0, width, localShellSettingVisible())
					for index := 0; index < hosts; index++ {
						host := state.hosts[chrome.newTabOrder[index]]
						state.newTabRow(hitNewTabHostList.At(index), host, host.Label, state.sessionAddress(host), index < hosts-1 || databases > 0, width, false)
					}
					for index := 0; index < databases; index++ {
						state.newTabDatabaseRow(hitNewTabDatabaseList.At(index), index, index < databases-1, width)
					}
				})
			})
			// The terminal-only window has no hosts page or host-management dialogs.
			if !state.terminalOnly {
				ui.Row().Shrink(0).Gap(8).MarginSides(12, 0, 0, 0).Children(func() {
					chrome.newTabAdd = state.declareButtonSized(hitNewTabHostNew, m.AddHost, 0, false, false, true, 12, false).Size(toolbarButtonWidth(ui.Canvas(), m.AddHost, false), 32).Self(ui.Center)
					databaseLabel := m.Database.PickerNewDatabase
					chrome.newTabDatabase = state.declareButtonSized(hitNewTabDatabaseNew, databaseLabel, 0, false, false, true, 12, false).Size(toolbarButtonWidth(ui.Canvas(), databaseLabel, false), 32).Self(ui.Center)
					chrome.newTabAll = state.declareButtonSized(hitPaneChooseHost, m.NewTabAllHosts, 0, false, false, true, 12, false).Size(toolbarButtonWidth(ui.Canvas(), m.NewTabAllHosts, false), 32).Self(ui.Center)
				})
			}
		})
	})
	if canvas := ui.Canvas(); canvas != nil && !state.terminalOnly {
		if canvas.Clicked(hitNewTabHostNew) {
			state.openNewConnectionPicker()
		}
		if canvas.Clicked(hitNewTabDatabaseNew) {
			state.databaseHostAddClick()
		}
		if canvas.Clicked(hitPaneChooseHost) {
			state.chooseHostSection()
		}
	}
}

// orderNewTabHosts picks the count hosts the page lists: the ones with a live
// connection first, since a pane is most often given a machine already at hand,
// then the rest in the host list's own order.
func (state *State) orderNewTabHosts(count int) {
	order := state.chrome.newTabOrder[:0]
	for index := 0; index < len(state.hosts) && len(order) < count; index++ {
		if kind, _ := state.hostLight(state.hosts[index]); kind == lightOn {
			order = append(order, index)
		}
	}
	for index := 0; index < len(state.hosts) && len(order) < count; index++ {
		if !slices.Contains(order, index) {
			order = append(order, index)
		}
	}
	state.chrome.newTabOrder = order
}

// newTabHost is the host the page lists at a row's place.
func (state *State) newTabHost(position int) (Host, bool) {
	order := state.chrome.newTabOrder
	if position < 0 || position >= len(order) || order[position] >= len(state.hosts) {
		return Host{}, false
	}
	return state.hosts[order[position]], true
}

// paintNewTabDetails paints what the empty pane's declaration leaves to the
// window: the system and host badges of its rows, and its footer buttons.
func (state *State) paintNewTabDetails(canvas *gfx.Canvas) {
	chrome, pal := &state.chrome, state.pal
	if !chrome.newTabShown {
		return
	}
	local := localHost(state.messages.LocalTerminalTitle)
	hostCount := len(chrome.newTabOrder)
	for index, badge := range chrome.newTabBadges {
		switch {
		case index == 0:
			paintSystemBadge(canvas, local.System, badge.Rect(), pal)
		case index-1 < hostCount:
			state.paintHostCatalogIcon(canvas, state.hosts[chrome.newTabOrder[index-1]], badge.Rect(), pal.workspace)
		default:
			profile := state.database.profiles[index-1-hostCount]
			pal := state.pal
			room := badge.Rect()
			canvas.Rounded(room, 4, pal.surfaceSoft)
			canvas.RoundedBorder(room, 4, 1, pal.line, pal.workspace)
			glyph, glyphColor := databaseKindGlyph(profile.Kind), pal.muted
			if glyph == "RE" {
				glyphColor = pal.danger
			}
			canvas.LabelCenter(glyph, room, gfx.TextStyle{Size: 10, Weight: gfx.WeightSemibold, Color: glyphColor})
		}
	}
}

// newTabRow declares one place a tab can connect to: its system, its name and,
// at the far end, where it is. The system's badge is drawn into the slot kept for it.
// A host row also has a pencil that opens the host for editing, and takes a
// secondary press as its menu; a row with shells has an arrow after the address,
// which opens the menu of the shells this computer can start. A secondary press
// on the row does too.
func (state *State) newTabRow(id gfx.ID, host Host, title, address string, separator bool, width float32, shells bool) {
	pal, m := state.pal, state.messages
	canvas := ui.Canvas()
	if shells {
		state.openLocalShellPickerOn(canvas, id, true)
	}
	if id.Scope() == hitNewTabHostList {
		state.openHostMenuOn(canvas, id, host)
	}
	var wash gfx.Color
	if canvas != nil && (canvas.Hovered() == id || canvas.FocusVisible() == id) {
		wash = pal.surfaceSoft
	}
	row := ui.Stack().Height(newTabRowHeight).HitWith(id, title, gfx.HitOptions{Role: gfx.RoleButton, Hint: address})
	if row.Clicked() {
		state.chooseNewTabRow(id)
	}
	row.Children(func() {
		ui.Row().Fill().Margin(4).Radius(radius.control).Background(wash)
		ui.Row().Fill().PadX(16).Items(ui.Center).Children(func() {
			state.chrome.newTabBadges = append(state.chrome.newTabBadges, ui.Slot().Size(28, 28).MarginSides(0, 12, 0, 0))
			ui.Text(title).FontSize(metrics.FontSizeM).Weight(gfx.WeightMedium).Color(pal.text).LineHeight(22).Ellipsis()
			ui.Spacer()
			ui.Text(address).FontSize(metrics.FontSizeS).Color(pal.muted).LineHeight(20).Ellipsis().Shrink(0).MaxWidth(width*0.4).MarginSides(0, 0, 0, 12)
			if id.Scope() == hitNewTabHostList {
				edit := hitNewTabHostEdit.At(item(id))
				var editWash gfx.Color
				if canvas != nil && (canvas.Hovered() == edit || canvas.FocusVisible() == edit) {
					editWash = pal.line
				}
				button := ui.Stack().Size(28, 28).Shrink(0).MarginSides(0, -8, 0, 0).HitWith(edit, m.EditHost, gfx.HitOptions{Role: gfx.RoleButton, Hint: m.EditHost})
				if button.Clicked() {
					if host, ok := state.newTabHost(item(id)); ok {
						state.openEditHostID(host.ID)
					}
				}
				button.Children(func() {
					ui.Row().Fill().Radius(radius.control).Background(editWash)
					ui.Row().Fill().Items(ui.Center).Justify(ui.Center).Children(func() {
						ui.Icon(lucideIcons[iconPencil]).Size(14, 14).Color(pal.muted).Shrink(0)
					})
				})
			}
			if shells {
				var arrowWash gfx.Color
				if canvas != nil && (canvas.Hovered() == hitNewTabShells || canvas.FocusVisible() == hitNewTabShells) {
					arrowWash = pal.line
				}
				arrow := ui.Stack().Size(28, 28).Shrink(0).MarginSides(0, -8, 0, 0).HitWith(hitNewTabShells, m.LocalShellChoose, gfx.HitOptions{Role: gfx.RoleButton, Hint: m.LocalShellChoose})
				state.chrome.newTabShells = arrow
				arrow.Children(func() {
					ui.Row().Fill().Radius(radius.control).Background(arrowWash)
					ui.Row().Fill().Items(ui.Center).Justify(ui.Center).Children(func() {
						ui.Icon(lucideIcons[iconChevronDown]).Size(14, 14).Color(pal.muted).Shrink(0)
					})
				})
			}
		})
		if separator {
			ui.Column().Fill().Justify(ui.End).Children(func() {
				ui.Divider().Background(withAlpha(pal.line, 0.6)).MarginX(16)
			})
		}
	})
}

// chooseNewTabRow connects the choice in the empty pane the page is shown in.
func (state *State) chooseNewTabRow(id gfx.ID) {
	if id == hitNewTabLocal {
		state.pendingWorkspace = state.deck.ActiveWorkspace()
		state.pendingPane = state.deck.ActivePane(state.pendingWorkspace)
		state.openLocalTerminal()
		return
	}
	if id.Scope() != hitNewTabHostList {
		return
	}
	host, ok := state.newTabHost(item(id))
	if !ok {
		return
	}
	state.pendingWorkspace = state.deck.ActiveWorkspace()
	state.pendingPane = state.deck.ActivePane(state.pendingWorkspace)
	state.newHostSession(host)
}

// newTabDatabase is the profile the page lists at a row's place.
func (state *State) newTabDatabase(position int) (databaseProfile, bool) {
	if position < 0 || position >= len(state.database.profiles) {
		return databaseProfile{}, false
	}
	return state.database.profiles[position], true
}

// chooseNewTabDatabase opens the database profile the row lists, in the empty
// pane the page is shown in.
func (state *State) chooseNewTabDatabase(position int) {
	if position < 0 || position >= len(state.database.profiles) {
		return
	}
	state.pendingWorkspace = state.deck.ActiveWorkspace()
	state.pendingPane = state.deck.ActivePane(state.pendingWorkspace)
	state.openDatabaseProfileByID(state.database.profiles[position].ID)
}

// chooseNewTabDatabaseEdit opens the profile's edit dialog instead of connecting.
func (state *State) chooseNewTabDatabaseEdit(position int) {
	if profile, ok := state.newTabDatabase(position); ok {
		state.openDatabaseProfileDialog(profile.ID)
	}
}

// newTabDatabaseRow declares one database row of the empty pane: the MY/RE
// badge, the name and where it is, and a pencil that opens the edit dialog.
// The badge is painted into the slot the row leaves for it.
func (state *State) newTabDatabaseRow(id gfx.ID, position int, separator bool, width float32) {
	profile, ok := state.newTabDatabase(position)
	if !ok {
		return
	}
	pal, m := state.pal, state.messages.Database
	canvas := ui.Canvas()
	address := databaseCatalogDetail(profile)
	var wash gfx.Color
	if canvas.Hovered() == id || canvas.FocusVisible() == id {
		wash = pal.surfaceSoft
	}
	row := ui.Stack().Height(newTabRowHeight).HitWith(id, profile.Name, gfx.HitOptions{Role: gfx.RoleButton, Hint: address})
	if row.Clicked() {
		state.chooseNewTabDatabase(position)
	}
	row.Children(func() {
		ui.Row().Fill().Margin(4).Radius(radius.control).Background(wash)
		ui.Row().Fill().PadX(16).Items(ui.Center).Children(func() {
			state.chrome.newTabBadges = append(state.chrome.newTabBadges, ui.Slot().Size(28, 28).MarginSides(0, 12, 0, 0))
			ui.Text(profile.Name).FontSize(metrics.FontSizeM).Weight(gfx.WeightMedium).Color(pal.text).LineHeight(22).Ellipsis()
			ui.Spacer()
			ui.Text(address).FontSize(metrics.FontSizeS).Color(pal.muted).LineHeight(20).Ellipsis().Shrink(0).MaxWidth(width*0.4).MarginSides(0, 0, 0, 12)
			edit := hitNewTabDatabaseEdit.At(position)
			var editWash gfx.Color
			if canvas.Hovered() == edit || canvas.FocusVisible() == edit {
				editWash = pal.line
			}
			button := ui.Stack().Size(28, 28).Shrink(0).MarginSides(0, -8, 0, 0).HitWith(edit, m.Edit, gfx.HitOptions{Role: gfx.RoleButton, Hint: m.Edit})
			if button.Clicked() {
				state.chooseNewTabDatabaseEdit(position)
			}
			button.Children(func() {
				ui.Row().Fill().Radius(radius.control).Background(editWash)
				ui.Row().Fill().Items(ui.Center).Justify(ui.Center).Children(func() {
					ui.Icon(lucideIcons[iconPencil]).Size(14, 14).Color(pal.muted).Shrink(0)
				})
			})
		})
		if separator {
			ui.Column().Fill().Justify(ui.End).Children(func() {
				ui.Divider().Background(withAlpha(pal.line, 0.6)).MarginX(16)
			})
		}
	})
}

// chooseHostSection shows the hosts page, remembering the pane a host chosen
// there connects in: what the page's All hosts button does.
func (state *State) chooseHostSection() {
	state.pendingWorkspace = state.deck.ActiveWorkspace()
	state.pendingPane = state.deck.ActivePane(state.pendingWorkspace)
	state.setActiveSection(sectionHosts)
	state.save()
}

// clickNewTabPage opens the shell menu of the page's local row. The arrow's
// rectangle is kept from the paint that drew it, so the menu hangs under it.
func (state *State) clickNewTabPage(id gfx.ID) bool {
	if id != hitNewTabShells {
		return false
	}
	arrow := state.chrome.newTabShells.Rect()
	state.openLocalShellPicker(gfx.Point{X: arrow.X + arrow.Width - 8, Y: arrow.Y + arrow.Height + 4}, true)
	return true
}
