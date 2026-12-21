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
	hostPage      databaseHostPage
	pendingDelete string
	deleteAck     bool
	tabDrag       databaseTabDrag
	tabMenu       databaseTabMenu
	// 目录行开关去保护的待确认意图：弹窗期间保留要关哪个连接的哪个门禁。
	pendingCatalogToggle databaseCatalogToggle
	catalogSecurityAck   bool
}
