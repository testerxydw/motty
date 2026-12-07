package workbench

import "github.com/vivaui/viva/gfx"

// databaseState is the database browser's share of a window: the saved library
// this computer keeps and the tabs open on it. State holds it as one field, so
// adding or moving one of these never rewrites the lines upstream also edits.
type databaseState struct {
	tabRect       gfx.Rect
	profiles      []databaseProfile
	history       []databaseHistoryEntry
	favorites     []databaseFavorite
	folders       []databaseQueryFolder
	columnViews   []savedDatabaseColumnView
	windows       []*databaseWindow
	activeTab     uint32
	library       databaseLibraryUI
	catalogUI     databaseLibrarySectionUI
	form          databaseProfileForm
	sidebar       databaseSidebar
	pendingDelete string
	deleteAck     bool
}
