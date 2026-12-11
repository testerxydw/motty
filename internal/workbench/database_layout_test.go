package workbench

import (
	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/headless"
)

// databaseLayoutProblems is headless.CheckLayout for a page that shows the
// built-in database highlight. A matched run of a result cell is painted again
// clipped out of the cell's own line, in the rule's ink — the same repaint Viva
// makes for the text of a selected cell, whose exemption in headless.CheckLayout
// compares whole styles and so misses a repaint that changes only the color.
// That pair is dropped here; every other problem is returned unchanged.
func databaseLayoutProblems(snapshot app.Snapshot) []headless.LayoutProblem {
	problems := headless.CheckLayout(snapshot)
	kept := problems[:0]
	for _, problem := range problems {
		if problem.Kind == headless.LayoutOverlap && databaseInkRepaint(snapshot, problem.Bounds) {
			continue
		}
		kept = append(kept, problem)
	}
	return kept
}

// databaseInkRepaint reports an overlap inside bounds where one pair of texts
// is one line painted twice: same value, same place, same face and size, only
// the color different.
func databaseInkRepaint(snapshot app.Snapshot, bounds gfx.Rect) bool {
	for first, a := range snapshot.Texts {
		if a.Value == "" || !databaseRectContains(a.Bounds, bounds) {
			continue
		}
		for _, b := range snapshot.Texts[first+1:] {
			if b.Value != a.Value || b.Bounds != a.Bounds {
				continue
			}
			if databaseStyleWithoutInk(a.Style) != databaseStyleWithoutInk(b.Style) {
				continue
			}
			if a.Style.Color != b.Style.Color {
				return true
			}
		}
	}
	return false
}

func databaseStyleWithoutInk(style gfx.TextStyle) gfx.TextStyle {
	style.Color = gfx.Color{}
	return style
}

func databaseRectContains(outer, inner gfx.Rect) bool {
	return inner.X >= outer.X-1 && inner.Y >= outer.Y-1 &&
		inner.X+inner.Width <= outer.X+outer.Width+1 && inner.Y+inner.Height <= outer.Y+outer.Height+1
}
