package workbench

import "motty/internal/dbclient"

const (
	databaseKindMariaDB    dbclient.Kind = "mariadb"
	databaseKindPostgreSQL dbclient.Kind = "postgresql"
	databaseKindSQLServer  dbclient.Kind = "sqlserver"
	databaseKindMongoDB    dbclient.Kind = "mongodb"
)

type databaseCapability struct {
	Kind          dbclient.Kind
	DefaultPort   uint16
	Available     bool
	SupportsTLS   bool
	SupportsJump  bool
	DatabaseField string
	Icon          uint8
}

var databaseCapabilities = []databaseCapability{
	{Kind: dbclient.MySQL, DefaultPort: 3306, Available: true, SupportsTLS: true, SupportsJump: true, DatabaseField: "schema", Icon: iconDatabase},
	{Kind: dbclient.Redis, DefaultPort: 6379, Available: true, SupportsTLS: true, SupportsJump: true, DatabaseField: "redis-index", Icon: iconDatabase},
	{Kind: databaseKindMariaDB, DefaultPort: 3306, DatabaseField: "schema", Icon: iconDatabase},
	{Kind: databaseKindPostgreSQL, DefaultPort: 5432, DatabaseField: "schema", Icon: iconDatabase},
	{Kind: databaseKindSQLServer, DefaultPort: 1433, DatabaseField: "schema", Icon: iconDatabase},
	{Kind: databaseKindMongoDB, DefaultPort: 27017, DatabaseField: "collection", Icon: iconDatabase},
}

func databaseCapabilityFor(kind dbclient.Kind) databaseCapability {
	for _, capability := range databaseCapabilities {
		if capability.Kind == kind {
			return capability
		}
	}
	return databaseCapability{Kind: kind, DefaultPort: 3306, Icon: iconDatabase}
}

func databaseAvailableKinds() []dbclient.Kind {
	kinds := make([]dbclient.Kind, 0, len(databaseCapabilities))
	for _, capability := range databaseCapabilities {
		if capability.Available {
			kinds = append(kinds, capability.Kind)
		}
	}
	return kinds
}

func databaseCapabilityAvailable(kind dbclient.Kind) bool {
	return databaseCapabilityFor(kind).Available
}
