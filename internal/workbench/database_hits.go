package workbench

import "github.com/vivaui/viva/gfx"

// Keep database identities out of the upstream-owned shared hit declarations.
// The navigation row sits in the database scope for the same reason: the chrome
// test walks the shell scope, and a database row is not the shell's to audit.
var (
	hitDatabases      = tree.ID(databaseHits, "databases")
	databaseHits      = tree.Feature("databases")
	dbTabsHits        = tree.Feature("database-tabs")
	databaseTabList   = tree.Sub(dbTabsHits, tree.Name("tab"))
	databaseCloseList = tree.Sub(dbTabsHits, tree.Name("tab-close"))
)

// Window-level database hits live here too, in the database-window scope, so
// newly added database identities never land in an upstream-owned hit set.
var hitDatabaseWindowEditCell = tree.ID(databaseWindowHits, "edit-cell")

// Column dividers are their own scope: a press on one must not be mistaken for
// a press on the header or a row, and each divider gets a stable index.
var hitDatabaseColumnResize = tree.Sub(databaseWindowHits, tree.Name("column-resize"))

var (
	hitDatabaseAdd            = tree.ID(databaseHits, "add")
	hitDatabaseSearch         = tree.ID(databaseHits, "search")
	hitDatabaseOpenList       = tree.Sub(databaseHits, tree.Name("open"))
	hitDatabaseEditList       = tree.Sub(databaseHits, tree.Name("edit"))
	hitDatabaseDeleteList     = tree.Sub(databaseHits, tree.Name("delete"))
	hitDatabaseSubmit         = tree.ID(databaseHits, "submit")
	hitDatabaseCancel         = tree.ID(databaseHits, "cancel")
	hitDatabaseClose          = tree.ID(databaseHits, "close")
	hitDatabaseName           = tree.ID(databaseHits, "name")
	hitDatabaseGroups         = tree.ID(databaseHits, "groups")
	hitDatabaseTags           = tree.ID(databaseHits, "tags")
	hitDatabaseAddress        = tree.ID(databaseHits, "address")
	hitDatabasePort           = tree.ID(databaseHits, "port")
	hitDatabaseNameField      = tree.ID(databaseHits, "database")
	hitDatabaseUsername       = tree.ID(databaseHits, "username")
	hitDatabasePassword       = tree.ID(databaseHits, "password")
	hitDatabaseServerName     = tree.ID(databaseHits, "server-name")
	hitDatabaseReadOnly       = tree.ID(databaseHits, "read-only")
	hitDatabaseProduction     = tree.ID(databaseHits, "production-protection")
	hitDatabaseDeleteAccept   = tree.ID(databaseHits, "delete-accept")
	hitDatabaseSecurityAccept = tree.ID(databaseHits, "security-accept")
	hitDatabaseTestConnection = tree.ID(databaseHits, "test-connection")
	hitDatabaseRemovePassword = tree.ID(databaseHits, "remove-password")
	hitDatabaseOpenAfterSave  = tree.ID(databaseHits, "open-after-save")
	hitDatabaseColor          = tree.ID(databaseHits, "color")
	hitDatabaseIconStyle      = tree.ID(databaseHits, "icon-style")
	// 目录行内直接开关生产保护/只读：At(profileIndex) 定位连接。
	hitDatabaseCatalogProduction = tree.Sub(databaseHits, tree.Name("catalog-production"))
	hitDatabaseCatalogReadOnly   = tree.Sub(databaseHits, tree.Name("catalog-read-only"))
)

// Session-manager sidebar and "new connection" picker identities stay in the
// database scope, away from the shell and hosts-panel ID sets.
var (
	hitDatabaseSidebarDismiss = tree.ID(databaseHits, "sidebar-menu-dismiss")
	hitDatabaseSidebarOpen    = tree.ID(databaseHits, "sidebar-menu-open")
	hitDatabaseSidebarEdit    = tree.ID(databaseHits, "sidebar-menu-edit")
	hitDatabaseSidebarTest    = tree.ID(databaseHits, "sidebar-menu-test")

	hitNewConnectionDismiss    = tree.ID(databaseHits, "new-connection-dismiss")
	hitNewConnectionClose      = tree.ID(databaseHits, "new-connection-close")
	hitNewConnectionProtocol   = tree.Sub(databaseHits, tree.Name("new-connection-protocol"))
	hitNewConnectionProfile    = tree.Sub(databaseHits, tree.Name("new-connection-profile"))
	hitNewConnectionNewProfile = tree.ID(databaseHits, "new-connection-new-profile")

	// The new-tab picker's database rows sit in the database feature, past the
	// host rows' item numbers, so the two lists cannot hand out the same row.
	hitConnectPickDatabase = tree.Sub(databaseHits, tree.Name("connect-pick-database"))

	// The hosts page's database group: the group row and the profile rows under
	// it share the host list's Tree, but live in the database feature so they
	// never land in the shell's hit sets.
	// hitHostDatabaseEdit is the pencil of a hosts-page database row, by the
	// row's item: it opens the profile's edit dialog instead of connecting.
	hitHostDatabaseEdit = tree.Sub(databaseHits, tree.Name("host-database-edit"))
	// hitHostDatabaseAdd is the "+" of the hosts page's database group row: it
	// opens the same new-connection picker the new-tab page uses, with the new
	// profile entry selected, so a database starts from one entry everywhere.
	hitHostDatabaseAdd = tree.ID(databaseHits, "host-database-add")

	// The new-tab page's database rows, by the row's item.
	hitNewTabDatabaseList = tree.Sub(databaseHits, tree.Name("new-tab-database"))
	// hitNewTabDatabaseEdit is the pencil of a new-tab database row: it opens
	// the profile's edit dialog instead of connecting.
	hitNewTabDatabaseEdit = tree.Sub(databaseHits, tree.Name("new-tab-database-edit"))
	// hitNewTabDatabaseNew opens the shared new-connection picker from the
	// new-tab page, focused on the new-profile entry.
	hitNewTabDatabaseNew = tree.ID(databaseHits, "new-tab-database-new")
)

func connectPickDatabaseID(index int) gfx.ID {
	return hitConnectPickDatabase.At(hostsPanelDatabaseKeyBase + index)
}

// connectPickDatabaseIndex reads a picker row's profile index back from its
// identity; ok is false for any other row.
func connectPickDatabaseIndex(id gfx.ID) (index int, ok bool) {
	if id.Scope() != hitConnectPickDatabase {
		return 0, false
	}
	at, ok := id.In(hitConnectPickDatabase)
	if !ok || at < hostsPanelDatabaseKeyBase {
		return 0, false
	}
	return at - hostsPanelDatabaseKeyBase, true
}

func databaseTabID(id uint32) gfx.ID {
	return databaseTabList.At(int(id))
}

func databaseTabCloseID(id uint32) gfx.ID {
	return databaseCloseList.At(int(id))
}

// 数据库标签右键菜单：独立 feature，不进入上游标签菜单的命中集合。
var databaseTabMenuHits = tree.Feature("database-tab-menu")

var (
	hitDatabaseTabMenuDismiss     = tree.ID(databaseTabMenuHits, "dismiss")
	hitDatabaseTabMenuReconnect   = tree.ID(databaseTabMenuHits, "reconnect")
	hitDatabaseTabMenuClose       = tree.ID(databaseTabMenuHits, "close")
	hitDatabaseTabMenuCloseOthers = tree.ID(databaseTabMenuHits, "close-others")
	hitDatabaseTabMenuCloseRight  = tree.ID(databaseTabMenuHits, "close-right")
)
