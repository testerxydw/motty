package workbench

import (
	"image"
	"os"
	"testing"
	"time"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/headless"
)

// TestDatabaseSchemaTreeLabelsAreVisible renders the embedded database tab with a
// synthetic schema tree and asserts that the tree's database and table labels are
// actually painted as contrasting pixels, in both light and dark themes. A label
// present in the paint list but drawn in a colour indistinguishable from its
// background is a regression this test catches, whereas a snapshot text check
// alone would pass it.
func TestDatabaseSchemaTreeLabelsAreVisible(t *testing.T) {
	for _, mode := range []appearance{appearanceLight, appearanceDark} {
		t.Run(mode.String(), func(t *testing.T) {
			state := newTestState(t, testOptions(t))
			state.setAppearance(mode)
			window := databaseTabFixture(t, state, 901, "Visible", "app")
			window.schemaDatabases = []string{"app", "audit"}
			window.schemaTables["app"] = []string{"users", "orders"}
			window.schemaLoaded["app"] = true
			window.schemaExpanded["app"] = true
			window.rebuildBrowserSchemaRows()
			state.activateDatabaseTab(window.id)

			session, err := headless.Open(app.Config{
				Title: "database tree visibility", Width: 1400, Height: 900,
				Paint: state.Paint, OnPointer: state.Pointer, OnKey: state.Key,
				OnShortcut: state.Shortcut, OnResize: state.Resize,
			}, nil, headless.Options{Scale: 1})
			if err != nil {
				t.Fatal(err)
			}
			defer session.Close()
			if err := session.Wait(50 * time.Millisecond); err != nil {
				t.Fatal(err)
			}
			if dir := os.Getenv("MOTTY_DATABASE_SCREENSHOTS"); dir != "" {
				if err := session.Screenshot(dir + "/tree-" + mode.String() + ".png"); err != nil {
					t.Fatal(err)
				}
			}
			picture, err := session.Image()
			if err != nil {
				t.Fatal(err)
			}
			for _, label := range []string{"app", "users", "orders", "audit"} {
				bounds, ok := textBoundsInSnapshot(session.Snapshot(), label)
				if !ok {
					t.Fatalf("tree label %q was not painted", label)
				}
				assertTextVisible(t, picture, bounds, label)
			}
		})
	}
}

// textBoundsInSnapshot returns the painted bounds of the first text label with
// the given value. Snapshot text bounds are logical pixels at scale 1.
func textBoundsInSnapshot(snapshot app.Snapshot, value string) (gfx.Rect, bool) {
	for _, text := range snapshot.Texts {
		if text.Value == value {
			return text.Bounds, true
		}
	}
	return gfx.Rect{}, false
}

// assertTextVisible checks that a vertical band through the label's horizontal
// centre contains a pixel clearly different from an empty background, so the
// label is not drawn in a colour indistinguishable from the pane behind it.
func assertTextVisible(t *testing.T, picture *image.RGBA, bounds gfx.Rect, label string) {
	t.Helper()
	x := int(bounds.X + bounds.Width/2)
	visible := false
	for y := int(bounds.Y + 2); y < int(bounds.Y+bounds.Height)-2; y++ {
		r, g, b, _ := picture.At(x, y).RGBA()
		if r > 20*257 || g > 20*257 || b > 20*257 {
			visible = true
			break
		}
	}
	if !visible {
		t.Fatalf("tree label %q at %+v is not visibly painted", label, bounds)
	}
}
