package workbench

import (
	"testing"

	"motty/internal/dbclient"
)

func TestDatabaseRelationsStatementEscapesIdentifiers(t *testing.T) {
	outgoing := databaseRelationsStatement("app's", `us\ers`, true)
	wantOutgoing := "SELECT CONSTRAINT_NAME, TABLE_NAME, COLUMN_NAME, REFERENCED_TABLE_NAME, REFERENCED_COLUMN_NAME" +
		" FROM information_schema.KEY_COLUMN_USAGE WHERE TABLE_SCHEMA = 'app''s'" +
		" AND TABLE_NAME = 'us\\\\ers'" +
		" AND REFERENCED_TABLE_NAME IS NOT NULL ORDER BY TABLE_NAME, CONSTRAINT_NAME, ORDINAL_POSITION"
	if outgoing != wantOutgoing {
		t.Fatalf("outgoing relations statement = %q, want %q", outgoing, wantOutgoing)
	}
	incoming := databaseRelationsStatement("app", "users", false)
	wantIncoming := "SELECT CONSTRAINT_NAME, TABLE_NAME, COLUMN_NAME, REFERENCED_TABLE_NAME, REFERENCED_COLUMN_NAME" +
		" FROM information_schema.KEY_COLUMN_USAGE WHERE TABLE_SCHEMA = 'app'" +
		" AND REFERENCED_TABLE_NAME = 'users'" +
		" AND REFERENCED_TABLE_NAME IS NOT NULL ORDER BY TABLE_NAME, CONSTRAINT_NAME, ORDINAL_POSITION"
	if incoming != wantIncoming {
		t.Fatalf("incoming relations statement = %q, want %q", incoming, wantIncoming)
	}
}

func TestDatabaseRelationRowsSwapIncomingTables(t *testing.T) {
	result := dbclient.Result{
		Columns: []string{"CONSTRAINT_NAME", "TABLE_NAME", "COLUMN_NAME", "REFERENCED_TABLE_NAME", "REFERENCED_COLUMN_NAME"},
		Rows:    [][]string{{"fk_child", "child", "parent_id", "parent", "id"}},
	}
	outgoing := databaseRelationRows(result, true)
	if len(outgoing) != 1 || outgoing[0][1] != "child" || outgoing[0][3] != "parent" {
		t.Fatalf("outgoing rows = %+v", outgoing)
	}
	incoming := databaseRelationRows(result, false)
	if len(incoming) != 1 || incoming[0][1] != "parent" || incoming[0][3] != "child" || incoming[0][2] != "id" || incoming[0][4] != "parent_id" {
		t.Fatalf("incoming rows = %+v", incoming)
	}
}
