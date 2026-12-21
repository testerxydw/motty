package workbench

import (
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

// databaseTabDrop is where dragging a database tab would land in the top strip:
// an index among the database tabs and the insertion bar's rectangle.
type databaseTabDrop struct {
	valid bool
	index int
	zone  gfx.Rect
}

// databaseTabDrag is a press on a database tab on its way to a reorder. It only
// moves the tab along the window bar, inside the database tabs.
type databaseTabDrag struct {
	pressed  bool
	active   bool
	windowID uint32
	start    gfx.Point
	at       gfx.Point
	drop     databaseTabDrop
}

func (state *State) databaseTabDragPointer(event gfx.PointerEvent) (gfx.EventResult, bool) {
	view := &state.database.tabDrag
	switch event.Kind {
	case gfx.PointerDown:
		*view = databaseTabDrag{}
		if state.modal != modalNone || state.tabOrientation == tabsVertical || state.popupMenuOpen() ||
			(event.Button != gfx.PointerButtonPrimary && event.Button != gfx.PointerButtonNone) ||
			event.Target.Scope() != databaseTabList {
			return gfx.EventResult{}, false
		}
		id := uint32(item(event.Target))
		if state.databaseWindowByID(id) == nil {
			return gfx.EventResult{}, false
		}
		if event.ClickCount == 2 {
			return state.databaseTabDoubleClick(id), true
		}
		*view = databaseTabDrag{pressed: true, windowID: id, start: gfx.Point{X: event.X, Y: event.Y}}
		return gfx.EventResult{}, false
	case gfx.PointerMove:
		if !view.pressed {
			return gfx.EventResult{}, false
		}
		at := gfx.Point{X: event.X, Y: event.Y}
		if !view.active {
			dx, dy := at.X-view.start.X, at.Y-view.start.Y
			if dx*dx+dy*dy < tabDragThreshold*tabDragThreshold {
				return gfx.EventResult{}, false
			}
			if state.dialogOrMenuOpen() || state.databaseWindowByID(view.windowID) == nil || state.tabOrientation == tabsVertical {
				*view = databaseTabDrag{}
				return gfx.EventResult{}, false
			}
			view.active = true
		}
		view.at = at
		// A hovering tab must not switch away while its neighbour is being dragged.
		state.tabHover = windowTabHover{}
		view.drop = state.databaseTabDropAt(at, view.windowID)
		return gfx.EventResult{Handled: true, Repaint: true}, true
	case gfx.PointerUp:
		if !view.pressed {
			return gfx.EventResult{}, false
		}
		finished := *view
		*view = databaseTabDrag{}
		if !finished.active {
			return gfx.EventResult{}, false
		}
		drop := state.databaseTabDropAt(gfx.Point{X: event.X, Y: event.Y}, finished.windowID)
		if drop.valid && state.moveDatabaseTab(finished.windowID, drop.index) {
			state.activateDatabaseTab(finished.windowID)
		}
		return gfx.EventResult{Handled: true, Repaint: true}, true
	}
	return gfx.EventResult{}, false
}

func (state *State) databaseTabDoubleClick(id uint32) gfx.EventResult {
	if state.tabDoubleClick == tabDoubleClickClose {
		state.requestCloseDatabaseTab(state.databaseWindowByID(id))
		return gfx.EventResult{Handled: true, Repaint: true}
	}
	return gfx.EventResult{Handled: true}
}

// databaseTabDropAt works out where dragging dragged would land at window point
// at: a gap among this window's database tabs. The settings tab may stand among
// them; it is not counted, so the index is always among database tabs.
func (state *State) databaseTabDropAt(at gfx.Point, dragged uint32) databaseTabDrop {
	if state.tabOrientation == tabsVertical || state.tabStrip.pitch <= 0 || !pointInRect(at.X, at.Y, state.tabDropArea()) {
		return databaseTabDrop{}
	}
	count := state.databaseTabCount()
	from := state.databaseTabIndex(dragged)
	if from < 0 || count < 2 {
		return databaseTabDrop{}
	}
	dbStart := len(state.workspaceTabs)
	dbEnd := dbStart + count
	place := state.settingsTabPlace()
	slot := state.horizontalTabSlot(at.X, state.windowTabCount())
	baseGap := slot
	if place >= 0 && place < baseGap {
		baseGap--
	}
	// Only gaps within the database segment are drop targets; letting go over a
	// workspace or document tab cancels the drag.
	if baseGap < dbStart || baseGap > dbEnd {
		return databaseTabDrop{}
	}
	index := baseGap - dbStart
	if from < index {
		index--
	}
	if index == from {
		return databaseTabDrop{}
	}
	displaySlot := baseGap
	if place >= 0 && place <= baseGap {
		displaySlot++
	}
	x := state.horizontalTabBoundary(displaySlot)
	return databaseTabDrop{valid: true, index: index, zone: state.tabInsertion(x)}
}

// databaseTabDragReconcile lets go of a database tab drag whose surface no
// longer owns the pointer, as a dialog or menu opens or the tab leaves.
func (state *State) databaseTabDragReconcile() {
	view := &state.database.tabDrag
	if !view.pressed && !view.active {
		return
	}
	if state.modal != modalNone || state.dialogOrMenuOpen() || state.tabOrientation == tabsVertical ||
		state.databaseWindowByID(view.windowID) == nil {
		*view = databaseTabDrag{}
	}
}

func (state *State) databaseTabDragKey(event gfx.KeyEvent) (gfx.EventResult, bool) {
	view := &state.database.tabDrag
	if !view.active || event.Key != gfx.KeyEscape || event.Release {
		return gfx.EventResult{}, false
	}
	*view = databaseTabDrag{}
	return gfx.EventResult{Handled: true, Repaint: true}, true
}

// declareDatabaseTabDragOverlays draws the insertion bar and the dragged
// database tab over the page, on the drag layer below menus and dialogs.
func (state *State) declareDatabaseTabDragOverlays() {
	drag := &state.database.tabDrag
	if !drag.active {
		return
	}
	window := state.databaseWindowByID(drag.windowID)
	if window == nil {
		return
	}
	canvas := ui.Canvas()
	if canvas == nil {
		return
	}
	viewport := state.windowRect()
	ui.Overlay(ui.OverlaySpec{Band: ui.LayerDrag, Bounds: viewport}).Children(func() {
		slot := func(bounds gfx.Rect, draw func(*ui.DrawContext)) {
			if bounds.Width <= 0 || bounds.Height <= 0 {
				return
			}
			ui.Slot().Absolute().Left(bounds.X).Top(bounds.Y).Width(bounds.Width).Height(bounds.Height).Draw(draw)
		}
		if drag.drop.valid {
			slot(drag.drop.zone, state.drawDatabaseTabDragDrop)
		}
		width := tabGhostWidth(canvas, state.databaseTabTitle(window))
		ghost := state.popupAt(canvas, viewport, gfx.Point{X: drag.at.X - width/2, Y: drag.at.Y - barTabHeight/2}, width, barTabHeight, 0)
		slot(ghost, state.drawDatabaseTabDragGhost)
	})
}

func (state *State) drawDatabaseTabDragDrop(d *ui.DrawContext) {
	d.Canvas.Rounded(d.Rect, 1, state.pal.accent)
}

func (state *State) drawDatabaseTabDragGhost(d *ui.DrawContext) {
	drag := &state.database.tabDrag
	window := state.databaseWindowByID(drag.windowID)
	if !drag.active || window == nil {
		return
	}
	canvas, pal, bounds := d.Canvas, state.pal, d.Rect
	fill := pal.tabActive
	canvas.RoundedBorder(bounds, radius.item, 1, pal.windowStroke, fill)
	badge := gfx.Rect{X: bounds.X + 4, Y: bounds.Y + (bounds.Height-20)/2, Width: 20, Height: 20}
	icon, ink := databaseTabBadgeSpec(window.profile, pal)
	canvas.DrawIcon(icon, badge, ink)
	closeSide := float32(20)
	close := gfx.Rect{X: bounds.X + bounds.Width - 3 - closeSide, Y: bounds.Y + (bounds.Height-closeSide)/2, Width: closeSide, Height: closeSide}
	text := gfx.Rect{X: badge.X + badge.Width + 7, Y: bounds.Y, Width: max(close.X-4-(badge.X+badge.Width+7), 0), Height: bounds.Height}
	title := state.databaseTabTitle(window)
	canvas.Label(canvas.FitLine(title, metrics.FontSizeS, gfx.WeightMedium, text.Width), text,
		gfx.TextStyle{Size: metrics.FontSizeS, Weight: gfx.WeightMedium, Color: pal.text})
	canvas.DrawIcon(lucideIcons[iconClose], gfx.Rect{X: close.X + 3, Y: close.Y + 3, Width: 14, Height: 14}, pal.text)
}
