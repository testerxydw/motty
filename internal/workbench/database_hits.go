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
	hitDatabaseTestConnection = tree.ID(databaseHits, "test-connection")
	hitDatabaseRemovePassword = tree.ID(databaseHits, "remove-password")
	hitDatabaseOpenAfterSave  = tree.ID(databaseHits, "open-after-save")
)

func databaseTabID(id uint32) gfx.ID {
	return databaseTabList.At(int(id))
}

func databaseTabCloseID(id uint32) gfx.ID {
	return databaseCloseList.At(int(id))
}

// databaseIconMotion names the motion the database glyph plays, out of the
// shared icon table so a database icon never edits an upstream case list.
func databaseIconMotion(icon uint8) (iconMotion, bool) {
	if icon == iconDatabase {
		return iconMotionSquash, true
	}
	return iconMotion{}, false
}

// databasePlaysIconMotion says the database navigation row plays a motion.
func databasePlaysIconMotion(id gfx.ID) bool {
	return id == hitDatabases
}
