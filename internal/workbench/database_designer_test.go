package workbench

import (
	"strings"
	"testing"

	"motty/internal/dbclient"
	"motty/internal/i18n"
)

func newDesignerTestWindow() *databaseWindow {
	client := &fakeDatabaseClient{kind: dbclient.MySQL}
	w := &databaseWindow{owner: &State{messages: i18n.For(i18n.English)}, client: client, generation: 1}
	w.structureDatabase, w.structureTable = "app", "users"
	w.structureGeneration, w.structureClient = 1, client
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
	if !strings.Contains(statement, "CHANGE COLUMN `id` `user_id` bigint unsigned NOT NULL AUTO_INCREMENT COMMENT 'pk'") {
		t.Fatalf("rename clause missing: %q", statement)
	}
}

func TestDatabaseTableDesignerRebuildsExtraAttributes(t *testing.T) {
	w := newDesignerTestWindow()
	w.designer.fields[1].kind = "timestamp"
	w.designer.fields[1].nullable = false
	w.designer.fields[1].def = "CURRENT_TIMESTAMP"
	w.designer.fields[1].extra = "DEFAULT_GENERATED on update CURRENT_TIMESTAMP"
	statement, err := w.tableDesignerSQL()
	if err != nil {
		t.Fatalf("on-update extra: %v", err)
	}
	if !strings.Contains(statement, "DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP") {
		t.Fatalf("on-update clause missing: %q", statement)
	}
	if strings.Contains(statement, "DEFAULT_GENERATED") {
		t.Fatalf("metadata leaked into the DDL: %q", statement)
	}

	w = newDesignerTestWindow()
	w.designer.fields[1].extra = "VIRTUAL GENERATED"
	if _, err := w.tableDesignerSQL(); err == nil {
		t.Fatal("virtual generated column was rebuilt without its expression")
	}

	w = newDesignerTestWindow()
	w.designer.fields[1].extra = "STORED GENERATED"
	if _, err := w.tableDesignerSQL(); err == nil {
		t.Fatal("stored generated column was rebuilt without its expression")
	}
}

func TestDatabaseTableDesignerEscapesCommentLiterals(t *testing.T) {
	w := newDesignerTestWindow()
	w.designer.fields[1].comment = `it's a \test\`
	statement, err := w.tableDesignerSQL()
	if err != nil {
		t.Fatalf("comment escape: %v", err)
	}
	if !strings.Contains(statement, `COMMENT 'it''s a \\test\\'`) {
		t.Fatalf("comment literal = %q", statement)
	}

	w = newDesignerTestWindow()
	w.designer.fields[1].def = `a'b\`
	if _, err := w.tableDesignerSQL(); err == nil {
		t.Fatal("default with a trailing backslash was accepted")
	}
	w = newDesignerTestWindow()
	w.designer.fields[1].def = "1 # note"
	if _, err := w.tableDesignerSQL(); err == nil {
		t.Fatal("default with a # comment was accepted")
	}
}

func TestDatabaseTableDesignerRejectsTopLevelCommas(t *testing.T) {
	for name, kind := range map[string]string{
		"injection":  "int, DROP COLUMN other, ADD COLUMN evil int",
		"enum extra": "enum('a','b') , x",
	} {
		t.Run(name, func(t *testing.T) {
			w := newDesignerTestWindow()
			w.designer.fields[1].kind = kind
			if _, err := w.tableDesignerSQL(); err == nil {
				t.Fatalf("type %q was accepted", kind)
			}
		})
	}
	for name, def := range map[string]string{
		"injection":     "1, DROP COLUMN other, ADD COLUMN evil int",
		"function arg":  "0, 0",
		"nested string": "'a', 'b'",
	} {
		t.Run(name, func(t *testing.T) {
			w := newDesignerTestWindow()
			w.designer.fields[1].def = def
			if _, err := w.tableDesignerSQL(); err == nil {
				t.Fatalf("default %q was accepted", def)
			}
		})
	}

	// 括号内的逗号是合法类型参数，如 decimal(10,2)、enum('a','b')。
	for _, kind := range []string{"decimal(10,2)", "varchar(255)", "enum('a','b')"} {
		w := newDesignerTestWindow()
		w.designer.fields[1].kind = kind
		if _, err := w.tableDesignerSQL(); err != nil {
			t.Fatalf("valid type %q was rejected: %v", kind, err)
		}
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
