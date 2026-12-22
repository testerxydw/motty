package workbench

import "github.com/vivaui/viva/gfx"

type databaseGateToggle struct {
	profileID string
	kind      string
	on        bool
}

type databaseGateConfirm struct {
	pending databaseGateToggle
	ack     bool
}

func (confirm *databaseGateConfirm) clear() {
	*confirm = databaseGateConfirm{}
}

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
	// 门禁去保护确认：目录行与安全面板共用同一份待确认意图与勾选状态。
	gateConfirm databaseGateConfirm
}
