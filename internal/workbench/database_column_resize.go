package workbench

import (
	"slices"

	"github.com/vivaui/viva/components"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

// databaseColumnResize overlays drag handles on the result table's headings.
// Widths live in the existing result view, so a drag survives a refresh and is
// saved through the same path as the column-width sliders.
type databaseColumnResize struct {
	dragging bool
	divider  int
	grab     float32
	count    int
	bounds   gfx.Rect
	widths   []float32
	minimums []float32
	fits     []float32
	ids      []gfx.ID
	labels   []string
	columns  []gfx.Rect
	dividers []gfx.Rect
	hits     []gfx.Rect
}

func (w *databaseWindow) databaseColumnResizeComponent(canvas *gfx.Canvas, theme gfx.Theme) components.ColumnResize {
	resize := &w.columnResize
	return components.BeginColumnResize(canvas, theme, resize.bounds, resize.widths).
		Minimums(resize.minimums).Fits(resize.fits).
		Dividers(resize.ids).HandleSize(8).OnReach()
}

// paintDatabaseColumnResize uses the header rectangles from the table painted
// just before this slot, so scrolled-out and frozen columns keep their real
// positions. The frozen boundary keeps its own line and gets no drag hit.
func (w *databaseWindow) paintDatabaseColumnResize(d *ui.DrawContext) {
	resize := &w.columnResize
	if !w.resultFromBrowser || w.browserTab != databaseBrowserData || len(w.columns) < 3 {
		resize.dragging, resize.count = false, 0
		return
	}
	rects := make([]gfx.Rect, 0, len(w.columns)-1)
	for index := 1; index < len(w.columns); index++ {
		if rect, ok := w.table.HeaderRect(index); ok {
			rects = append(rects, rect)
		}
	}
	// A partially painted header would break the index mapping to displayColumns.
	if len(rects) < 2 || len(rects) != len(w.columns)-1 {
		resize.count = 0
		return
	}
	resize.count = len(rects)
	resize.widths, resize.minimums, resize.fits = resize.widths[:0], resize.minimums[:0], resize.fits[:0]
	resize.ids, resize.labels = resize.ids[:0], resize.labels[:0]
	// frozenDisplayColumns counts the row-number column; data columns start after it.
	frozenData, total := max(w.frozenDisplayColumns()-1, 0), float32(0)
	for index, rect := range rects {
		resize.widths = append(resize.widths, rect.Width)
		resize.minimums = append(resize.minimums, databaseHeaderMinWidth)
		resize.fits = append(resize.fits, rect.Width)
		total += rect.Width
		if index+1 >= len(rects) {
			continue
		}
		id := hitDatabaseColumnResize.At(index)
		if frozenData > 0 && index == frozenData-1 {
			id = gfx.ID{}
		}
		resize.ids = append(resize.ids, id)
		resize.labels = append(resize.labels, w.owner.messages.Database.StructureColumns)
	}
	resize.bounds = gfx.Rect{X: rects[0].X, Y: rects[0].Y, Width: total, Height: rects[0].Height}
	layout := w.databaseColumnResizeComponent(d.Canvas, *d.Theme).
		Paint(resize.columns, resize.dividers, resize.hits, resize.labels)
	resize.columns, resize.dividers, resize.hits = layout.Columns, layout.Dividers, layout.Hits
}

// databaseColumnResizePointer runs before the window's row pointer so a press
// on a divider cannot select a cell or open an editor.
func (w *databaseWindow) databaseColumnResizePointer(event gfx.PointerEvent) (gfx.EventResult, bool) {
	resize := &w.columnResize
	if !w.resultFromBrowser || w.browserTab != databaseBrowserData || resize.count < 2 {
		return gfx.EventResult{}, false
	}
	divider, inside := event.Target.In(hitDatabaseColumnResize)
	if inside && (divider < 0 || divider >= resize.count-1 || resize.ids[divider].IsZero()) {
		inside = false
	}
	if !resize.dragging && !inside {
		return gfx.EventResult{}, false
	}
	switch event.Kind {
	case gfx.PointerDown:
		if event.Button != gfx.PointerButtonPrimary || !inside {
			return gfx.EventResult{}, false
		}
		resize.dragging, resize.divider = true, divider
		resize.grab = event.X - resize.dividers[divider].X
	case gfx.PointerMove, gfx.PointerUp:
		if !resize.dragging {
			return gfx.EventResult{}, false
		}
		edit, valid := w.databaseColumnResizeComponent(nil, gfx.Theme{}).Edit(resize.divider, event.X-resize.grab)
		if valid {
			resize.widths[resize.divider], resize.widths[resize.divider+1] = edit.Left, edit.Right
			w.columns[resize.divider+1].Width, w.columns[resize.divider+2].Width = edit.Left, edit.Right
			w.invalidate()
			if event.Kind == gfx.PointerUp {
				w.persistDatabaseColumnWidths(resize.divider, edit)
				resize.dragging = false
			}
		}
	case gfx.PointerExit:
		resize.dragging = false
	default:
		return gfx.EventResult{}, false
	}
	return gfx.EventResult{Handled: true, Repaint: true}, true
}

func (w *databaseWindow) persistDatabaseColumnWidths(divider int, edit components.ColumnResizeEdit) {
	if divider < 0 || divider+1 >= len(w.displayColumns) {
		return
	}
	view := databaseCloneColumnView(w.resultView)
	for index, name := range []string{w.displayColumns[divider], w.displayColumns[divider+1]} {
		width := edit.Left
		if index == 1 {
			width = edit.Right
		}
		column := slices.IndexFunc(view.columns, func(entry databaseViewColumn) bool { return entry.name == name })
		if column >= 0 {
			view.columns[column].width = int(width)
		}
	}
	w.updateResultView(view)
}
