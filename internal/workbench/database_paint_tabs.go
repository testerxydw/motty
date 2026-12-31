package workbench

import (
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
	"motty/internal/dbclient"
)

// databaseTabBadgeSpec resolves every database-specific badge decision into a
// neutral icon and colour. The shared painter only draws the returned spec.
func databaseTabBadgeSpec(profile databaseProfile, pal *palette) (gfx.Icon, gfx.Color) {
	icon := lucideIcons[iconDatabase]
	color := pal.accent
	if profile.Kind == dbclient.Redis {
		color = pal.success
	}
	switch databaseBadgeIconStyleChoice(profile.IconStyle) {
	case "mysql":
		color = pal.accent
	case "redis":
		color = pal.success
	case "database":
		color = pal.muted
	}
	switch databaseBadgeColorChoice(profile.Color) {
	case "accent":
		color = pal.accent
	case "success":
		color = pal.success
	case "warning":
		color = pal.warning
	case "danger":
		color = pal.danger
	}
	return icon, color
}

// databaseBeginPaint resets the database window's layout state at the start of
// a paint. Shared paint.go only dispatches here; it does not clear database
// fields itself.
func (state *State) databaseBeginPaint() {
	state.database.tabRect = gfx.Rect{}
}

const databaseTabPart = "database-tab"

func (state *State) declareDatabaseTab() {
	window := state.activeDatabaseWindow()
	if window == nil {
		return
	}
	bounds := state.fileManagerPixelBounds(state.viewport)
	if bounds.Width <= 0 || bounds.Height <= 0 {
		return
	}
	state.database.tabRect = bounds
	ui.Part(databaseTabPart)
	ui.Column().Absolute().Left(bounds.X).Top(bounds.Y).Width(bounds.Width).Height(bounds.Height).
		Clip().Background(state.Theme().Background).Children(func() {
		window.declareBrowserWindow()
	})
}

func (state *State) declareDatabaseBarTab(window *databaseWindow, probe bool, geometry barGeometry, index int, first, scroll float32) barTab {
	chrome := &state.chrome
	id, closeID := databaseTabID(window.id), databaseTabCloseID(window.id)
	if probe {
		width := barTabMax
		if index >= 0 && index < len(geometry.tabWidths) {
			width = geometry.tabWidths[index]
		}
		minimum := barTabMin
		if geometry.locked {
			minimum += 18
		}
		if geometry.numbers {
			minimum += tabNumberMinExtra
		}
		tab := ui.Slot().Width(width).MinWidth(minimum).Height(barTabHeight).Shrink(1).MarginSides(0, barGap, 0, 0)
		chrome.probeTabs = append(chrome.probeTabs, tab)
		return barTab{}
	}
	m, pal := state.messages, state.pal
	entry := barTab{id: id, closeID: closeID}
	icon, ink := databaseTabBadgeSpec(window.profile, pal)
	entry.badgeSpec = &tabBadgeSpec{icon: icon, color: ink}
	if state.tabNumbers {
		entry.number = tabNumber(state.windowTabIndex(windowTab{kind: windowTabDatabase, id: window.id}) + 1)
	}
	active := state.activeDatabaseWindow() == window
	hovered := ui.Canvas().Hovered() == id || ui.Canvas().Hovered() == closeID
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
	tabOptions := gfx.HitOptions{Role: gfx.RoleTab, Selected: active}
	if state.tabHintAllowed(id) {
		tabOptions.Hint = label
	}
	entry.box = ui.Row().Size(geometry.widthAt(index), barTabHeight).Shrink(0).MarginSides(0, barGap, 0, first).
		Glide(tabGlideMotion, gfx.Point{X: scroll}).HitOutset(barTabReach, 0, barTabReach, 0).PadSides(0, 3, 0, 4).Items(ui.Center).Radius(radius.item).Border(1, edge).Background(fill).
		HitWith(id, label, tabOptions).Children(func() {
		entry.badge = ui.Slot().Size(20, 20).MarginSides(0, 7, 0, 0)
		if entry.number != "" {
			ui.Text(entry.number).FontSize(metrics.FontSizeS).Weight(gfx.WeightMedium).Color(foreground).LineHeight(20).Shrink(0).MarginSides(0, tabNumberGap, 0, 0)
		}
		entry.title = ui.Text(label).FontSize(metrics.FontSizeS).Weight(gfx.WeightMedium).Color(foreground).LineHeight(20).Ellipsis()
		entry.spacer = ui.Spacer()
		if !active && !hovered {
			ui.Slot().Size(20, 20)
			return
		}
		var closeFill gfx.Color
		if ui.Canvas().Hovered() == closeID {
			closeFill = pal.line
			if active {
				closeFill = pal.tabCloseHot
			}
		}
		ui.Row().Size(20, 20).Shrink(0).Center().Radius(radius.item).Background(closeFill).
			HitWith(closeID, m.LabelCloseTab, gfx.HitOptions{Role: gfx.RoleButton, SkipFocus: true}).Children(func() {
			ui.Icon(lucideIcons[iconClose]).Size(14, 14).Color(foreground)
		})
	})
	return entry
}
