//go:build vivahead

package workbench

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/headless"
	"github.com/vivaui/viva/text"
	"motty/internal/dbclient"
	"motty/internal/i18n"
)

func hostPageDBView(t *testing.T, state *State, size gfx.Size) *headless.Session {
	t.Helper()
	view, err := headless.Open(app.Config{
		Width: int(size.Width), Height: int(size.Height), Tree: Tree(), Paint: state.Paint,
		OnKey: state.Key, OnPointer: state.Pointer, OnScroll: state.Scroll, OnResize: state.Resize,
		TextInput: func(c app.TextInputContext) *app.TextInput {
			if editor := state.EditorFor(c.ID); editor != nil {
				return &app.TextInput{Editor: editor}
			}
			return nil
		},
	}, nil, headless.Options{Scale: 1.25})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(view.Close)
	if err := view.Rest(); err != nil {
		t.Fatal(err)
	}
	return view
}

func hostPageDBShot(t *testing.T, view *headless.Session, name string) {
	t.Helper()
	if dir := os.Getenv("MOTTY_HOST_PAGE_DB_SCREENSHOTS"); dir != "" {
		if err := os.MkdirAll(dir, 0700); err != nil {
			t.Fatal(err)
		}
		if err := view.Screenshot(filepath.Join(dir, name+".png")); err != nil {
			t.Fatal(err)
		}
	}
}

// TestHostPageDatabaseGroupNative drives the real window and screenshots the
// hosts page with the database group, and the empty pane with database rows,
// in both light and dark appearances.
func TestHostPageDatabaseGroupNative(t *testing.T) {
	for _, light := range []bool{false, true} {
		t.Run(fmt.Sprintf("light=%v", light), func(t *testing.T) {
			state := newTestState(t, testOptions(t))
			state.setLanguage(i18n.Chinese)
			if light {
				state.setAppearance(appearanceLight)
			} else {
				state.setAppearance(appearanceDark)
			}
			state.database.profiles = append(state.database.profiles,
				databaseProfile{ID: "d1", Name: "生产数据库", Kind: dbclient.MySQL, Address: "127.0.0.1:3306", Database: "orders", ProductionProtection: true},
				databaseProfile{ID: "d2", Name: "缓存 Redis", Kind: dbclient.Redis, Address: "127.0.0.1:6379", ReadOnly: true},
				databaseProfile{ID: "d3", Name: "分析库", Kind: dbclient.MySQL, Address: "10.0.0.9:3306"},
			)
			state.hostSide.open = true
			state.databaseHostPageInit()
			state.setActiveSection(sectionHosts)
			state.rebuildHostTreeRows()
			view := hostPageDBView(t, state, gfx.Size{Width: 1400, Height: 900})
			hostPageDBShot(t, view, fmt.Sprintf("%02d-host-page-db-group-%v-1400x900", 1, map[bool]string{false: "dark", true: "light"}[light]))

			// The pencil of the first profile row opens the edit dialog. The click
			// is delivered through the dispatch the workbench owns; the snapshot
			// here is the dialog that opens.
			state.click(hitHostDatabaseEdit.At(0), true)
			if state.modal != modalDatabaseProfile || state.database.form.editing != "d1" {
				t.Fatalf("modal %d editing %q: the pencil must open profile d1", state.modal, state.database.form.editing)
			}
			if err := view.Rest(); err != nil {
				t.Fatal(err)
			}
			hostPageDBShot(t, view, fmt.Sprintf("%02d-host-page-db-edit-dialog-%v-1400x900", 2, map[bool]string{false: "dark", true: "light"}[light]))
			state.closeModal()
			if err := view.Rest(); err != nil {
				t.Fatal(err)
			}

			// The empty pane lists the saved profiles after the hosts, with a
			// pencil on each database row.
			state.setActiveSection(sectionHosts)
			state.search = text.Editor{}
			state.syncVisible()
			openEmptyTab(state)
			if err := view.Rest(); err != nil {
				t.Fatal(err)
			}
			hostPageDBShot(t, view, fmt.Sprintf("%02d-newtab-database-rows-%v-1400x900", 3, map[bool]string{false: "dark", true: "light"}[light]))
		})
	}
}
