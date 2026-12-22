package dbclient

import (
	"reflect"
	"strings"
	"testing"
)

func completionTestSchema() SQLCompletionSchema {
	return SQLCompletionSchema{
		Database:  "app",
		Table:     "users",
		Databases: []string{"app", "audit"},
		Tables:    []string{"users", "orders", "order items"},
		Columns:   []string{"id", "name", "email", "名字"},
		TableColumns: map[string][]string{
			"app\x00users":       {"id", "name", "email"},
			"app\x00orders":      {"id", "user_id", "total"},
			"app\x00order items": {"item_id", "名字"},
			"audit\x00events":    {"event_id"},
		},
	}
}

func TestCompleteMySQLSQLContexts(t *testing.T) {
	schema := completionTestSchema()
	tests := []struct {
		name   string
		sql    string
		labels []string
	}{
		{name: "keyword", sql: "SEL", labels: []string{"SELECT"}},
		{name: "columns", sql: "SELECT na", labels: []string{"name"}},
		{name: "tables", sql: "SELECT * FROM us", labels: []string{"users"}},
		{name: "database", sql: "USE au", labels: []string{"audit"}},
		{name: "database tables", sql: "SELECT * FROM app.or", labels: []string{"order items", "orders"}},
		{name: "qualified table", sql: "SELECT * FROM `app`.us", labels: []string{"users"}},
		{name: "qualified columns", sql: "SELECT * FROM app.users.em", labels: []string{"email"}},
		{name: "special identifier", sql: "SELECT * FROM order", labels: []string{"order items", "orders"}},
		{name: "dollar identifier before from", sql: "SELECT $a$, $$ FROM us", labels: []string{"users"}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got := CompleteMySQLSQL(test.sql, len([]rune(test.sql)), schema)
			var labels []string
			for _, candidate := range got {
				labels = append(labels, candidate.Label)
			}
			if !reflect.DeepEqual(labels, test.labels) {
				t.Fatalf("labels = %v, want %v", labels, test.labels)
			}
		})
	}
}

func TestCompleteMySQLSQLUsesSafeIdentifierInsertion(t *testing.T) {
	got := CompleteMySQLSQL("SELECT * FROM order", len([]rune("SELECT * FROM order")), completionTestSchema())
	if len(got) == 0 || got[0].Insert != "`order items`" {
		t.Fatalf("completion = %#v", got)
	}
}

func TestCompleteMySQLSQLRuneCursorAndReplacement(t *testing.T) {
	sql := "SELECT 名字 FROM app.users"
	cursor := len([]rune("SELECT 名"))
	got := CompleteMySQLSQL(sql, cursor, completionTestSchema())
	if len(got) != 1 || got[0].Label != "名字" {
		t.Fatalf("completion = %#v", got)
	}
	if got[0].Start != len([]rune("SELECT ")) || got[0].End != cursor {
		t.Fatalf("rune range = %d:%d, cursor = %d", got[0].Start, got[0].End, cursor)
	}
	runes := []rune(sql)
	accepted := string(runes[:got[0].Start]) + got[0].Insert + string(runes[got[0].End:])
	if accepted != "SELECT 名字字 FROM app.users" {
		t.Fatalf("accepted SQL = %q", accepted)
	}
}

func TestCompleteMySQLSQLSuppressesUnsafeContexts(t *testing.T) {
	for _, sql := range []string{
		"SELECT 'na", "SELECT \"na", "SELECT `na", "SELECT 1 /* na",
		"SELECT na -- comment", "SELECT na # comment", "SELECT 123",
	} {
		if got := CompleteMySQLSQL(sql, len([]rune(sql)), completionTestSchema()); len(got) != 0 {
			t.Errorf("CompleteMySQLSQL(%q) = %#v", sql, got)
		}
	}
}

func TestCompleteMySQLSQLLineCommentBeforeCursor(t *testing.T) {
	sql := "-- SELECT na\nSELECT id FROM users"
	cursor := len([]rune("-- SELECT na\nSELECT "))
	got := CompleteMySQLSQL(sql, cursor, completionTestSchema())
	if len(got) == 0 {
		t.Fatal("expected columns after a completed line comment")
	}
}

func TestCompleteMySQLSQLArithmeticIsNotComment(t *testing.T) {
	sql := "SELECT 2--1, "
	got := CompleteMySQLSQL(sql, len([]rune(sql)), completionTestSchema())
	if len(got) == 0 || got[0].Kind != "column" {
		t.Fatalf("completion = %#v", got)
	}
}

func TestCompleteMySQLSQLLimitAndDeduplication(t *testing.T) {
	schema := completionTestSchema()
	schema.Columns = nil
	for index := 0; index < 70; index++ {
		schema.Tables = append(schema.Tables, "table_"+strings.Repeat("x", index%3+1)+string(rune('a'+index%26))+string(rune('a'+index/26)))
	}
	schema.Tables = append(schema.Tables, schema.Tables[0])
	got := CompleteMySQLSQL("SELECT * FROM ", len([]rune("SELECT * FROM ")), schema)
	if len(got) != DatabaseSQLCompletionLimit {
		t.Fatalf("got %d candidates, want %d", len(got), DatabaseSQLCompletionLimit)
	}
	seen := make(map[string]bool)
	for _, candidate := range got {
		key := candidate.Kind + "\x00" + candidate.Insert
		if seen[key] {
			t.Fatalf("duplicate candidate %#v", candidate)
		}
		seen[key] = true
	}
}

func TestCompleteMySQLSQLClampsCursor(t *testing.T) {
	schema := completionTestSchema()
	negative := CompleteMySQLSQL("SEL", -10, schema)
	zero := CompleteMySQLSQL("SEL", 0, schema)
	excessive := CompleteMySQLSQL("SEL", 1000, schema)
	if !reflect.DeepEqual(negative, zero) || len(excessive) != 1 {
		t.Fatalf("negative = %#v, excessive = %#v", negative, excessive)
	}
}
