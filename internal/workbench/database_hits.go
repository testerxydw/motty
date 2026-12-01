package workbench

import "github.com/vivaui/viva/gfx"

// Keep database identities out of the upstream-owned shared hit declarations.
var (
	hitDatabases      = tree.ID(shellHits, "databases")
	dbTabsHits        = tree.Feature("database-tabs")
	databaseTabList   = tree.Sub(dbTabsHits, tree.Name("tab"))
	databaseCloseList = tree.Sub(dbTabsHits, tree.Name("tab-close"))
)

func databaseTabID(id uint32) gfx.ID {
	return databaseTabList.At(int(id))
}

func databaseTabCloseID(id uint32) gfx.ID {
	return databaseCloseList.At(int(id))
}
