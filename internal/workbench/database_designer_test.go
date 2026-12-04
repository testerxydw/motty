package workbench

import (
	"strings"
	"testing"

	"motty/internal/i18n"
)

func newDesignerTestWindow() *databaseWindow {
	w := &databaseWindow{owner: &State{messages: i18n.For(i18n.English)}}
	w.structureDatabase, w.structureTable = "app", "users"
	w.structureFieldRows = [][]string{
		{"id", "bigint unsigned", "NO", "PRI", "NULL", "auto_increment", "pk"},
		{"name", "varchar(64)", "NO", "", "", "", "name"},
		{"note", "text", "YES", "", "NULL", "", "memo"},
	}
	w.structureIndexRows = [][]string{
		{"PRIMARY", "Yes", "id", "BTREE", ""},
		{"idx_name", "Yes", "name", "BTREE", ""},
	}
	w.openTableDesigner()
	return w
}

func TestDatabaseTableDesignerBuildsAlterStatements(t *testing.T) {
	w := newDesignerTestWindow()
	if !w.designer.open || len(w.designer.fields) != 3 {
		t.Fatalf("designer = open %v, fields %d", w.designer.open, len(w.designer.fields))
	}
	w.designer.fields[1].kind = "varchar(120)"
	w.removeDesignerField(2)
	w.addDesignerField()
	added := w.designer.fields[len(w.designer.fields)-1]
	added.name, added.kind, added.nullable, added.comment = "email", "varchar(255)", false, "contact"

	statement, err := w.tableDesignerSQL()
	if err != nil {
		t.Fatalf("designer SQL: %v", err)
	}
	want := "ALTER TABLE `app`.`users`\n" +
		"  MODIFY COLUMN `name` varchar(120) NOT NULL COMMENT 'name',\n" +
		"  DROP COLUMN `note`,\n" +
		"  ADD COLUMN `email` varchar(255) NOT NULL COMMENT 'contact';"
	if statement != want {
		t.Fatalf("designer SQL = %q, want %q", statement, want)
	}

	w.designer.fields[0].name = "user_id"
	statement, err = w.tableDesignerSQL()
	if err != nil {
		t.Fatalf("rename SQL: %v", err)
	}
	if !strings.Contains(statement, "CHANGE COLUMN `id` `user_id` bigint unsigned NOT NULL auto_increment COMMENT 'pk'") {
		t.Fatalf("rename clause missing: %q", statement)
	}
}

func TestDatabaseTableDesignerRejectsUnsafeInput(t *testing.T) {
	w := newDesignerTestWindow()
	w.designer.fields[1].name = "bad name"
	if _, err := w.tableDesignerSQL(); err == nil {
		t.Fatal("invalid column name was accepted")
	}

	w = newDesignerTestWindow()
	w.designer.fields[1].kind = "varchar(64); DROP TABLE users"
	if _, err := w.tableDesignerSQL(); err == nil {
		t.Fatal("invalid column type was accepted")
	}

	w = newDesignerTestWindow()
	w.designer.fields[1].def = "'; DROP TABLE users; --"
	if _, err := w.tableDesignerSQL(); err == nil {
		t.Fatal("invalid default expression was accepted")
	}
}

func TestDatabaseTableDesignerGeneratesIntoQueryEditor(t *testing.T) {
	w := newDesignerTestWindow()
	w.designer.fields[1].comment = "display name"
	w.generateDesignerSQL()
	if w.browserTab != databaseBrowserSQL {
		t.Fatalf("tab = %v, want query", w.browserTab)
	}
	if w.designer.open {
		t.Fatal("designer stayed open after generating SQL")
	}
	if statement := w.query.String(); !strings.Contains(statement, "ALTER TABLE `app`.`users`") {
		t.Fatalf("query editor = %q", statement)
	}
}

func TestDatabaseTableDesignerReportsNoChanges(t *testing.T) {
	w := newDesignerTestWindow()
	if _, err := w.tableDesignerSQL(); err == nil {
		t.Fatal("unchanged draft generated SQL")
	}
}

func TestDatabaseTableDesignerBuildsIndexStatements(t *testing.T) {
	w := newDesignerTestWindow()
	if len(w.designer.indexes) != 2 || !w.designer.indexes[0].primary || w.designer.indexes[1].name != "idx_name" {
		t.Fatalf("index draft = %#v", w.designer.indexes)
	}
	w.designer.indexes[1].columns = "name, note"
	w.removeDesignerIndex(0)
	if w.designer.error == "" || w.designer.indexes[0].removed {
		t.Fatalf("primary key was removed, error %q", w.designer.error)
	}
	w.addDesignerIndex()
	added := w.designer.indexes[len(w.designer.indexes)-1]
	if added.name != "idx_1" || added.columns != "id" {
		t.Fatalf("added index = %q (%q)", added.name, added.columns)
	}

	statement, err := w.tableDesignerSQL()
	if err != nil {
		t.Fatalf("index SQL: %v", err)
	}
	want := "ALTER TABLE `app`.`users`\n" +
		"  DROP INDEX `idx_name`,\n" +
		"  ADD UNIQUE INDEX `idx_name` (`name`, `note`),\n" +
		"  ADD INDEX `idx_1` (`id`);"
	if statement != want {
		t.Fatalf("index SQL = %q, want %q", statement, want)
	}

	w.designer.indexes[0].columns = "id, name"
	statement, err = w.tableDesignerSQL()
	if err != nil {
		t.Fatalf("primary SQL: %v", err)
	}
	if !strings.Contains(statement, "DROP PRIMARY KEY") || !strings.Contains(statement, "ADD PRIMARY KEY (`id`, `name`)") {
		t.Fatalf("primary clause missing: %q", statement)
	}
}

func TestDatabaseTableDesignerRejectsUnsafeIndexInput(t *testing.T) {
	w := newDesignerTestWindow()
	w.designer.indexes[1].columns = "name); DROP TABLE users; --"
	if _, err := w.tableDesignerSQL(); err == nil {
		t.Fatal("unsafe index columns were accepted")
	}

	w = newDesignerTestWindow()
	w.designer.indexes[1].name = "bad index"
	if _, err := w.tableDesignerSQL(); err == nil {
		t.Fatal("unsafe index name was accepted")
	}
}

func TestDatabaseDuplicateTableSQL(t *testing.T) {
	w := &databaseWindow{owner: &State{messages: i18n.For(i18n.English)}}
	w.structureDatabase, w.structureTable = "app", "users"
	w.openDuplicateTable()
	statement, err := w.duplicateTableSQL()
	if err != nil {
		t.Fatalf("duplicate SQL: %v", err)
	}
	want := "CREATE TABLE `app`.`users_copy` LIKE `app`.`users`;\n" +
		"INSERT INTO `app`.`users_copy` SELECT * FROM `app`.`users`;"
	if statement != want {
		t.Fatalf("duplicate SQL = %q, want %q", statement, want)
	}

	w.duplicate.withData = false
	statement, err = w.duplicateTableSQL()
	if err != nil {
		t.Fatalf("structure-only SQL: %v", err)
	}
	if strings.Contains(statement, "INSERT INTO") {
		t.Fatalf("structure-only SQL copied rows: %q", statement)
	}

	w.duplicate.name = "bad name"
	if _, err := w.duplicateTableSQL(); err == nil {
		t.Fatal("invalid table name was accepted")
	}
	w.duplicate.name = "users"
	if _, err := w.duplicateTableSQL(); err == nil {
		t.Fatal("source table name was accepted")
	}
}

func TestDatabaseDuplicateTableGeneratesIntoQueryEditor(t *testing.T) {
	w := &databaseWindow{owner: &State{messages: i18n.For(i18n.English)}}
	w.structureDatabase, w.structureTable = "app", "users"
	w.openDuplicateTable()
	w.generateDuplicateSQL()
	if w.browserTab != databaseBrowserSQL {
		t.Fatalf("tab = %v, want query", w.browserTab)
	}
	if w.duplicate.open {
		t.Fatal("duplicate dialog stayed open after generating SQL")
	}
	if statement := w.query.String(); !strings.Contains(statement, "CREATE TABLE `app`.`users_copy` LIKE `app`.`users`;") {
		t.Fatalf("query editor = %q", statement)
	}
}
