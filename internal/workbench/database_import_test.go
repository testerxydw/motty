package workbench

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"motty/internal/dbclient"
)

func writeDatabaseImportFile(t *testing.T, name, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestDatabaseImportParsesTSVWithCSVQuotingAndNulls(t *testing.T) {
	path := writeDatabaseImportFile(t, "rows.tsv", "\ufeffid\tname\tnote\r\n1\tAda\t\"tab\there\"\r\n2\tGrace\t\"line one\nline two\"\r\n3\t\t\r\n4\tEmpty\t\\N\r\n")
	data, err := parseDatabaseImport(path)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(data.columns, []string{"id", "name", "note"}) {
		t.Fatalf("columns = %#v", data.columns)
	}
	wantRows := [][]any{{"1", "Ada", "tab\there"}, {"2", "Grace", "line one\nline two"}, {"3", "", ""}, {"4", "Empty", nil}}
	if !reflect.DeepEqual(data.rows, wantRows) {
		t.Fatalf("rows = %#v; want %#v", data.rows, wantRows)
	}
}

func TestDatabaseImportParsesJSONLObjectsAndSelfDescribingRecords(t *testing.T) {
	path := writeDatabaseImportFile(t, "rows.jsonl", strings.Join([]string{
		"\ufeff{\"id\":1,\"name\":\"Ada\",\"active\":true,\"score\":null}",
		"",
		"{\"id\":2,\"name\":\"Grace\"}",
	}, "\n"))
	data, err := parseDatabaseImport(path)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(data.columns, []string{"active", "id", "name", "score"}) {
		t.Fatalf("object columns = %#v", data.columns)
	}
	if !reflect.DeepEqual(data.rows, [][]any{{"true", "1", "Ada", nil}, {nil, "2", "Grace", nil}}) {
		t.Fatalf("object rows = %#v", data.rows)
	}

	selfPath := writeDatabaseImportFile(t, "self.jsonl", strings.Join([]string{
		`{"columns":["id","name"],"row":[1,"Ada"]}`,
		`{"columns":["id","name","note"],"row":[2,"Grace",null]}`,
	}, "\n"))
	self, err := parseDatabaseImport(selfPath)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(self.columns, []string{"id", "name", "note"}) || !reflect.DeepEqual(self.rows, [][]any{{"1", "Ada", nil}, {"2", "Grace", nil}}) {
		t.Fatalf("self-describing data = %#v", self)
	}

	for name, content := range map[string]string{
		"array.jsonl":     "[1,2]\n",
		"mixed.jsonl":     "{\"columns\":[\"id\"],\"row\":[1]}\n{\"id\":2}\n",
		"duplicate.jsonl": "{\"columns\":[\"id\",\"id\"],\"row\":[1,2]}\n",
		"width.jsonl":     "{\"columns\":[\"id\"],\"row\":[1,2]}\n",
		"empty.jsonl":     "\n \n",
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := parseDatabaseImport(writeDatabaseImportFile(t, name, content)); err == nil {
				t.Fatal("invalid JSONL import was accepted")
			}
		})
	}
}

func TestDatabaseImportEnforcesRowColumnAndFieldLimits(t *testing.T) {
	columns := make([]string, databaseImportMaxColumns)
	fields := make([]string, len(columns))
	for index := range columns {
		columns[index] = fmt.Sprintf("c%d", index)
		fields[index] = "1"
	}
	valid := writeDatabaseImportFile(t, "valid.csv", strings.Join(columns, ",")+"\n"+strings.Join(fields, ",")+"\n")
	if _, err := parseDatabaseImport(valid); err != nil {
		t.Fatalf("64-column import: %v", err)
	}
	tooManyColumns := writeDatabaseImportFile(t, "columns.csv", strings.Join(append(columns, "extra"), ",")+"\n"+strings.Join(append(fields, "1"), ",")+"\n")
	if _, err := parseDatabaseImport(tooManyColumns); err == nil {
		t.Fatal("65-column import was accepted")
	}
	var rows strings.Builder
	rows.WriteString("id\n")
	for index := 0; index < databaseImportMaxRows; index++ {
		fmt.Fprintf(&rows, "%d\n", index)
	}
	if _, err := parseDatabaseImport(writeDatabaseImportFile(t, "rows.csv", rows.String())); err != nil {
		t.Fatalf("1000-row import: %v", err)
	}
	rows.WriteString("1000\n")
	if _, err := parseDatabaseImport(writeDatabaseImportFile(t, "rows.csv", rows.String())); err == nil {
		t.Fatal("1001-row import was accepted")
	}
	longField := strings.Repeat("x", databaseImportMaxFieldBytes+1)
	if _, err := parseDatabaseImport(writeDatabaseImportFile(t, "field.csv", "id\n"+longField+"\n")); err == nil {
		t.Fatal("oversized CSV field was accepted")
	}
	if _, err := parseDatabaseImport(writeDatabaseImportFile(t, "field.jsonl", `{"id":"`+longField+`"}`)); err == nil {
		t.Fatal("oversized JSONL field was accepted")
	}
	if _, err := parseDatabaseImport(writeDatabaseImportFile(t, "header.csv", longField+"\n1\n")); err == nil {
		t.Fatal("oversized column name was accepted")
	}
}

func TestDatabaseImportMappingSkipsReordersAndPreservesValues(t *testing.T) {
	long := strings.Repeat("x", 80)
	dialog := &databaseImportDialog{
		source: databaseImportData{
			columns: []string{"name", "unknown", "id"},
			rows:    [][]any{{long, "ignored", "1"}, {nil, "ignored", "2"}},
		},
		targetColumns: []string{"id", "name"},
		mappings:      []string{"name", "", "id"},
	}
	mapped, err := databaseMappedImport(dialog)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(mapped.columns, []string{"name", "id"}) || !reflect.DeepEqual(mapped.rows[0], []any{long, "1"}) || !reflect.DeepEqual(mapped.rows[1], []any{nil, "2"}) {
		t.Fatalf("mapped import = %#v", mapped)
	}
	header, rows := databaseImportPreview(dialog, mapped, "NULL", 5)
	if header != "name | id" || len(rows) != 2 || !strings.Contains(rows[0], "…") || rows[1] != "NULL | 2" {
		t.Fatalf("preview = %q, %#v", header, rows)
	}
	if mapped.rows[0][0] != long {
		t.Fatal("preview truncation changed the value to write")
	}

	for _, test := range []struct {
		name     string
		mappings []string
		want     error
	}{
		{name: "none", mappings: []string{"", "", ""}, want: errDatabaseImportNoMapping},
		{name: "duplicate", mappings: []string{"name", "", "name"}, want: errDatabaseImportDuplicateMapping},
		{name: "unknown", mappings: []string{"name", "", "missing"}, want: errDatabaseImportUnknownMapping},
		{name: "missing mapping", mappings: []string{"name"}, want: errDatabaseImportInvalidMappingState},
	} {
		t.Run(test.name, func(t *testing.T) {
			copy := *dialog
			copy.mappings = test.mappings
			if _, err := databaseMappedImport(&copy); !errors.Is(err, test.want) {
				t.Fatalf("mapping error = %v; want %v", err, test.want)
			}
		})
	}
}

func databaseImportTestWindow() *databaseWindow {
	state := &State{}
	state.messages.Database.ImportStale = "import snapshot is stale"
	state.messages.Database.WriteBlocked = "writes are blocked"
	state.messages.Database.ProductionWriteBlocked = "production writes are locked"
	state.messages.Database.ProductionProtectionTitle = "production protection"
	state.messages.Database.ProductionProtectionMessage = "confirm every production write"
	state.messages.Database.ImportProductionAck = "confirm production import"
	return &databaseWindow{
		owner: state, profile: databaseProfile{Kind: dbclient.MySQL},
		client: &fakeDatabaseClient{kind: dbclient.MySQL}, browseDatabase: "app", browseTable: "users",
		resultColumns: []string{"id", "name"},
	}
}

func TestDatabaseImportRejectsStaleSnapshots(t *testing.T) {
	window := databaseImportTestWindow()
	window.openDatabaseImport("rows.csv", databaseImportData{columns: []string{"id", "name"}, rows: [][]any{{"1", "Ada"}}})
	if window.importDialog == nil || !reflect.DeepEqual(window.importDialog.mappings, []string{"id", "name"}) {
		t.Fatalf("default mappings = %#v", window.importDialog)
	}
	for name, mutate := range map[string]func(*databaseWindow){
		"generation":    func(w *databaseWindow) { w.generation++ },
		"browse serial": func(w *databaseWindow) { w.browseSerial++ },
		"data serial": func(w *databaseWindow) {
			w.dataSerial++
		},
		"database": func(w *databaseWindow) { w.browseDatabase = "other" },
		"table":    func(w *databaseWindow) { w.browseTable = "other" },
		"columns":  func(w *databaseWindow) { w.resultColumns = []string{"id", "email"} },
		"closed":   func(w *databaseWindow) { w.closed = true },
		"data running": func(w *databaseWindow) {
			w.dataRunning = true
			w.running = true
		},
	} {
		t.Run(name, func(t *testing.T) {
			stale := databaseImportTestWindow()
			stale.openDatabaseImport("rows.csv", databaseImportData{columns: []string{"id"}, rows: [][]any{{"1"}}})
			stale.advanceDatabaseImport()
			contextSnapshot := stale.importDialog.context
			mutate(stale)
			if stale.databaseImportContextCurrent(contextSnapshot) {
				t.Fatal("stale snapshot accepted")
			}
			stale.executePendingWrite(databasePendingWrite{importContext: &contextSnapshot, parameterized: true})
			if len(stale.client.(*fakeDatabaseClient).execs) != 0 || len(stale.client.(*fakeDatabaseClient).params) != 0 {
				t.Fatal("stale pending write executed")
			}
			stale.submitDatabaseImport()
			if stale.importDialog != nil || stale.confirmQuery || stale.pendingWrite != nil || stale.actionError == "" {
				t.Fatalf("stale submit state: dialog=%v confirm=%v error=%q", stale.importDialog, stale.confirmQuery, stale.actionError)
			}
		})
	}
}

func TestDatabaseImportContextSurvivesQueryPageState(t *testing.T) {
	window := databaseImportTestWindow()
	window.openDatabaseImport("rows.csv", databaseImportData{columns: []string{"id"}, rows: [][]any{{"1"}}})
	window.advanceDatabaseImport()
	contextSnapshot := window.importDialog.context
	window.setBrowserTab(databaseBrowserSQL)
	window.commandSerial++
	window.sqlRunning, window.running = true, true
	window.commandCancel = func() {}
	window.browseDatabase, window.browseTable, window.resultColumns = "", "", nil
	if !window.databaseImportContextCurrent(contextSnapshot) {
		t.Fatal("query page state invalidated the data import context")
	}
	window.submitDatabaseImport()
	if window.importDialog != nil || !window.confirmQuery || window.pendingWrite == nil {
		t.Fatalf("import submit state: dialog=%v confirm=%v pending=%v", window.importDialog, window.confirmQuery, window.pendingWrite)
	}
	if window.pendingWrite.tab != databaseBrowserData || window.pendingWrite.database != "app" || window.pendingWrite.table != "users" ||
		!reflect.DeepEqual(window.pendingWrite.columns, []string{"id", "name"}) {
		t.Fatalf("pending import target = %#v", window.pendingWrite)
	}
	if window.pendingWrite.statement != "INSERT INTO `app`.`users` (`id`) VALUES (?)" {
		t.Fatalf("pending import statement = %q", window.pendingWrite.statement)
	}
}

func TestDatabaseImportHonorsReadOnlyAndProductionProtection(t *testing.T) {
	window := databaseImportTestWindow()
	imported := databaseImportData{columns: []string{"id"}, rows: [][]any{{"1"}}}
	window.profile.ReadOnly = true
	window.openDatabaseImport("rows.csv", imported)
	if window.importDialog != nil || window.actionError != window.owner.messages.Database.WriteBlocked {
		t.Fatal("read-only connection opened import mapping")
	}
	window.profile.ReadOnly = false
	window.profile.ProductionProtection = true
	window.openDatabaseImport("rows.csv", imported)
	if window.importDialog != nil || window.actionError != window.owner.messages.Database.ProductionWriteBlocked {
		t.Fatal("locked production connection opened import mapping")
	}
	window.unlockProductionWrites()
	window.openDatabaseImport("rows.csv", imported)
	window.advanceDatabaseImport()
	window.advanceDatabaseImport()
	if window.pendingWrite != nil || window.importDialog == nil || window.importDialog.error == "" {
		t.Fatalf("production import executed without acknowledgement: pending=%v dialog=%+v ack=%t protection=%t", window.pendingWrite, window.importDialog, window.importDialog != nil && window.importDialog.productionAck, window.profile.ProductionProtection)
	}
	window.importDialog.productionAck = true
	window.advanceDatabaseImport()
	if window.pendingWrite == nil || window.pendingWrite.title != window.owner.messages.Database.ProductionProtectionTitle || !strings.Contains(window.pendingWrite.message, window.owner.messages.Database.ProductionProtectionMessage) {
		t.Fatalf("production-protected import = %#v", window.pendingWrite)
	}
}

func TestDatabaseImportSubmitBuildsParameterizedInsert(t *testing.T) {
	window := databaseImportTestWindow()
	payload := "1'); DROP TABLE users; --"
	window.openDatabaseImport("rows.csv", databaseImportData{columns: []string{"name", "id"}, rows: [][]any{{payload, "7"}}})
	window.advanceDatabaseImport()
	window.advanceDatabaseImport()
	if window.importDialog != nil || !window.confirmQuery || window.pendingWrite == nil {
		t.Fatal("valid mapping did not enter write confirmation")
	}
	wantStatement := "INSERT INTO `app`.`users` (`name`, `id`) VALUES (?, ?)"
	if window.pendingWrite.statement != wantStatement || !window.pendingWrite.parameterized || window.pendingWrite.importContext == nil {
		t.Fatalf("pending write = %#v", window.pendingWrite)
	}
	if !reflect.DeepEqual(window.pendingWrite.args, []any{payload, "7"}) || strings.Contains(window.pendingWrite.statement, payload) {
		t.Fatalf("pending write arguments = %#v", window.pendingWrite.args)
	}
}
