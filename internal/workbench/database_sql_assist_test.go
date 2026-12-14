package workbench

import (
	"context"
	"strings"
	"testing"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/text"
	"motty/internal/dbclient"
)

func newDatabaseSQLAssistWindow(t *testing.T) (*databaseWindow, *scriptedDatabaseClient) {
	t.Helper()
	state := newTestState(t, testOptions(t))
	client := &scriptedDatabaseClient{kind: dbclient.MySQL}
	w := &databaseWindow{
		owner: state, client: client, ctx: context.Background(),
		profile:    databaseProfile{ID: "sql-assist", Name: "Local", Kind: dbclient.MySQL, Database: "app"},
		browserTab: databaseBrowserSQL, browseDatabase: "app", browseTable: "users",
		schemaColumns: map[string][]string{"app\x00users": {"id", "name", "email"}},
	}
	w.queryField.Bind(&w.query)
	t.Cleanup(func() {
		w.closeSQLCompletion()
		w.query.CancelComposition()
	})
	return w, client
}

func databaseSQLQueryEvent(key gfx.Key, modifiers gfx.Modifiers, value string) gfx.KeyEvent {
	return gfx.KeyEvent{Key: key, Modifiers: modifiers, Text: value, Target: hitDatabaseWindowQuery}
}

func TestDatabaseSQLFormattingChangesTextWithoutExecuting(t *testing.T) {
	w, client := newDatabaseSQLAssistWindow(t)
	w.setQuery("select id,name from users where id=1 and name='MiXeD'")
	original := w.query.String()
	if !w.sqlFormatShortcut(databaseSQLQueryEvent(gfx.KeyUnknown, gfx.ModifierControl|gfx.ModifierShift, "f")) {
		t.Fatal("Ctrl+Shift+F did not reach the formatter")
	}
	if got := w.query.String(); got != "SELECT\n  id,\n  name\nFROM users\nWHERE\n  id = 1\n  AND name = 'MiXeD'" {
		t.Fatalf("formatted SQL = %q", got)
	}
	if got := w.query.String(); strings.Contains(got, "mixed") || strings.Contains(got, "MIXED") {
		t.Fatalf("literal case was rewritten: %q", got)
	}
	if w.running || len(client.queries) != 0 || w.sqlAssistNotice == "" {
		t.Fatalf("format ran a query: running=%v queries=%#v notice=%q", w.running, client.queries, w.sqlAssistNotice)
	}

	w.setQuery("select 'unterminated")
	broken := w.query.String()
	w.formatEditorSQL()
	if w.query.String() != broken || broken == original || w.sqlAssistNotice != w.owner.messages.Database.SQLFormatFailed {
		t.Fatalf("invalid SQL was not preserved: %q notice=%q", w.query.String(), w.sqlAssistNotice)
	}
	w.setQuery("SELECT " + strings.Repeat("x", databaseSQLFormatLimit))
	tooLong := w.query.String()
	w.formatEditorSQL()
	if w.query.String() != tooLong || w.sqlAssistNotice == "" || len(client.queries) != 0 {
		t.Fatal("oversized SQL was changed, executed, or left without a notice")
	}
}

func TestDatabaseSQLFormattingAndExecutionIgnoreIMEComposition(t *testing.T) {
	w, client := newDatabaseSQLAssistWindow(t)
	w.setQuery("SELECT 1")
	w.query.SetMarkedText("ni", text.Range{Start: len([]rune("SELECT 1")), End: len([]rune("SELECT 1"))})
	value := w.query.String()
	for _, event := range []gfx.KeyEvent{
		databaseSQLQueryEvent(gfx.KeyUnknown, gfx.ModifierControl|gfx.ModifierShift, "f"),
		databaseSQLQueryEvent(gfx.KeySpace, gfx.ModifierControl, ""),
		databaseSQLQueryEvent(gfx.KeyEnter, gfx.ModifierControl, ""),
	} {
		if result := w.key(event); result.Handled {
			t.Fatalf("IME composition shortcut was handled: %+v", event)
		}
		if result := w.shortcut(event); result.Handled {
			t.Fatalf("IME composition shortcut was handled by shortcut routing: %+v", event)
		}
	}
	w.runEditorQuery()
	if w.query.String() != value || w.running || len(client.queries) != 0 || w.sqlCompletion.open || w.sqlAssistNotice != "" {
		t.Fatalf("IME composition triggered an action: text=%q running=%v queries=%#v", w.query.String(), w.running, client.queries)
	}
	w.query.CancelComposition()
}

func TestDatabaseSQLCompletionUsesLoadedSchemaAndAcceptsWithKeyboard(t *testing.T) {
	w, client := newDatabaseSQLAssistWindow(t)
	w.setQuery("SELECT * FROM users WHERE na")
	if result := w.key(databaseSQLQueryEvent(gfx.KeySpace, gfx.ModifierControl, "")); !result.Handled || !w.sqlCompletion.open {
		t.Fatal("Ctrl+Space did not open completion")
	}
	if len(client.queries) != 0 {
		t.Fatalf("completion issued hidden queries: %#v", client.queries)
	}
	index := -1
	for i, candidate := range w.sqlCompletion.candidates {
		if candidate.Kind == "column" && candidate.Insert == "name" {
			index = i
			break
		}
	}
	if index < 0 {
		t.Fatalf("loaded name column is absent: %+v", w.sqlCompletion.candidates)
	}
	for range index {
		if handled, _ := w.sqlCompletionKey(databaseSQLQueryEvent(gfx.KeyDown, 0, "")); !handled.Handled {
			t.Fatal("completion navigation stopped")
		}
	}
	if result := w.key(databaseSQLQueryEvent(gfx.KeyEnter, 0, "")); !result.Handled {
		t.Fatal("Enter did not accept completion")
	}
	if got := w.query.String(); got != "SELECT * FROM users WHERE name" || w.sqlCompletion.open {
		t.Fatalf("accepted SQL = %q open=%v", got, w.sqlCompletion.open)
	}

	w.setQuery("SELECT * FROM users WHERE em")
	w.updateSQLCompletion(true)
	if result := w.key(databaseSQLQueryEvent(gfx.KeyTab, 0, "")); !result.Handled || w.query.String() != "SELECT * FROM users WHERE email" {
		t.Fatalf("Tab completion = %q handled=%v", w.query.String(), result.Handled)
	}
}

func TestDatabaseSQLCompletionNavigationAndEscapeStayInsidePopup(t *testing.T) {
	w, _ := newDatabaseSQLAssistWindow(t)
	w.setQuery("SELECT * FROM users WHERE ")
	w.query.MoveTo(w.query.RuneCount(), false)
	columns := make([]string, 30)
	for i := range columns {
		columns[i] = "column_" + string(rune('a'+i))
	}
	w.rememberMySQLColumns("app", "users", columns)
	w.updateSQLCompletion(true)
	count := len(w.sqlCompletion.candidates)
	if count < databaseSQLCompletionRows {
		t.Fatalf("not enough candidates for paging: %d text=%q caret=%d candidates=%+v", count, w.query.String(), w.query.Caret(), w.sqlCompletion.candidates)
	}
	for _, event := range []gfx.KeyEvent{
		databaseSQLQueryEvent(gfx.KeyEnd, 0, ""),
		databaseSQLQueryEvent(gfx.KeyPageUp, 0, ""),
		databaseSQLQueryEvent(gfx.KeyHome, 0, ""),
		databaseSQLQueryEvent(gfx.KeyPageDown, 0, ""),
		databaseSQLQueryEvent(gfx.KeyUp, 0, ""),
		databaseSQLQueryEvent(gfx.KeyDown, 0, ""),
	} {
		if handled, _ := w.sqlCompletionKey(event); !handled.Handled {
			t.Fatalf("completion navigation did not handle %v", event.Key)
		}
		if w.sqlCompletion.selected < 0 || w.sqlCompletion.selected >= count || w.sqlCompletion.top < 0 || w.sqlCompletion.top > w.sqlCompletion.selected {
			t.Fatalf("invalid completion window: selected=%d top=%d count=%d", w.sqlCompletion.selected, w.sqlCompletion.top, count)
		}
	}
	version := w.sqlCompletion.version
	if result := w.key(databaseSQLQueryEvent(gfx.KeyEscape, 0, "")); !result.Handled || w.sqlCompletion.open || w.closed || w.running {
		t.Fatalf("Escape did more than dismiss completion: %+v", result)
	}
	if w.sqlCompletion.version == version || !w.sqlCompletion.suppressed {
		t.Fatal("dismissal did not invalidate and suppress completion")
	}
	w.updateSQLCompletion(false)
	if w.sqlCompletion.open {
		t.Fatal("dismissed completion reopened without an edit or explicit request")
	}
	w.updateSQLCompletion(true)
	if !w.sqlCompletion.open {
		t.Fatal("Ctrl+Space did not explicitly reopen completion")
	}
}

func TestDatabaseSQLCompletionRejectsStaleSnapshots(t *testing.T) {
	for _, test := range []struct {
		name   string
		change func(*databaseWindow)
	}{
		{name: "text", change: func(w *databaseWindow) {
			w.query.ReplaceRange(text.Range{Start: w.query.RuneCount(), End: w.query.RuneCount()}, "x")
		}},
		{name: "caret", change: func(w *databaseWindow) { w.query.MoveTo(0, false) }},
		{name: "selection", change: func(w *databaseWindow) {
			w.query.SetSelection(text.Range{Start: 0, End: 1})
		}},
		{name: "schema generation", change: func(w *databaseWindow) {
			w.rememberMySQLColumns("app", "users", []string{"id", "name", "email", "created_at"})
		}},
		{name: "wrong tab", change: func(w *databaseWindow) { w.browserTab = databaseBrowserData }},
		{name: "running", change: func(w *databaseWindow) { w.running = true }},
		{name: "disconnected", change: func(w *databaseWindow) { w.client = nil }},
	} {
		t.Run(test.name, func(t *testing.T) {
			w, _ := newDatabaseSQLAssistWindow(t)
			w.setQuery("SELECT * FROM users WHERE na")
			w.updateSQLCompletion(true)
			version, index := w.sqlCompletion.version, w.sqlCompletion.selected
			test.change(w)
			before := w.query.String()
			w.acceptSQLCompletion(version, index)
			if w.query.String() != before {
				t.Fatalf("stale candidate changed text to %q", w.query.String())
			}
		})
	}

	w, _ := newDatabaseSQLAssistWindow(t)
	w.setQuery("SELECT * FROM users WHERE na")
	w.updateSQLCompletion(true)
	oldVersion, oldCandidate := w.sqlCompletion.version, w.sqlCompletion.candidates[0]
	w.setQuery("SELECT * FROM users WHERE em")
	w.updateSQLCompletion(true)
	before := w.query.String()
	w.acceptSQLCompletion(oldVersion, 0)
	if w.query.String() != before || oldCandidate.Insert == w.sqlCompletion.candidates[0].Insert {
		t.Fatal("an old click overwrote a newer completion snapshot")
	}
}

func TestDatabaseSQLCompletionCacheDeduplicatesWithoutHiddenReads(t *testing.T) {
	w, client := newDatabaseSQLAssistWindow(t)
	generation := w.schemaCompletionSerial
	w.rememberMySQLColumns("app", "users", []string{"id", "name", "id", ""})
	if w.schemaCompletionSerial != generation+1 || strings.Join(w.schemaColumns["app\x00users"], ",") != "id,name" {
		t.Fatalf("column cache = %#v generation=%d", w.schemaColumns, w.schemaCompletionSerial)
	}
	w.rememberMySQLColumns("app", "users", []string{"name", "id"})
	if w.schemaCompletionSerial != generation+1 {
		t.Fatal("an identical set of columns invalidated completion")
	}
	w.rememberMySQLColumns("db.with.dot", "table.with.dot", []string{"odd.name"})
	if got := w.sqlCompletionSchema().TableColumns["db.with.dot\x00table.with.dot"]; len(got) != 1 || got[0] != "odd.name" {
		t.Fatalf("qualified column cache = %#v", got)
	}
	w.rememberMySQLColumns("", "users", []string{"ignored"})
	w.rememberMySQLColumns("app", "", []string{"ignored"})
	w.rememberMySQLColumns("app", "users", nil)
	if len(client.queries) != 0 || len(w.schemaColumns) != 2 {
		t.Fatalf("caching queried the server or accepted incomplete metadata: %#v %#v", client.queries, w.schemaColumns)
	}
}

func TestDatabaseSQLAssistNativeControlsAndPopupAtWorkingSize(t *testing.T) {
	withRemoteWindowApplication(t, func(application *app.Application, host *remoteWindowHost) {
		state := newTestState(t, testOptions(t))
		state.options.Post = func(fn func()) { application.Delivery().Post(fn) }
		client := &fakeDatabaseClient{kind: dbclient.MySQL}
		ctx, cancel := context.WithCancel(context.Background())
		w := &databaseWindow{
			owner: state, client: client, ctx: ctx, cancel: cancel,
			profile:    databaseProfile{ID: "sql-assist-layout", Name: "Local", Kind: dbclient.MySQL},
			browserTab: databaseBrowserSQL, browseDatabase: "app", browseTable: "users",
			schemaDatabases: []string{"app"}, schemaTables: map[string][]string{"app": {"users"}},
			schemaColumns: map[string][]string{"app\x00users": {"id", "name", "email"}},
		}
		w.queryField.Bind(&w.query)
		w.setQuery("SELECT * FROM app.users WHERE na")
		window, err := application.OpenContentWindow(w.config(), nil)
		if err != nil {
			t.Fatal(err)
		}
		w.window = window
		state.database.windows = append(state.database.windows, w)
		defer w.close()
		driver := nativeWindowDriver(t, host.windows[0].config)
		if err := driver.Resize(900, 620); err != nil {
			t.Fatal(err)
		}
		if err := driver.Paint(); err != nil {
			t.Fatal(err)
		}
		driverClick(t, driver, hitOf(t, driver, hitDatabaseWindowQuery))
		w.query.MoveTo(w.query.RuneCount(), false)
		host.until(t, func() bool { return w.query.Caret() == w.query.RuneCount() })
		w.updateSQLCompletion(true)
		if err := driver.Paint(); err != nil {
			t.Fatal(err)
		}
		for _, problem := range databaseLayoutProblems(driver.Snapshot()) {
			t.Errorf("completion layout: %s %q %s at %+v", problem.Kind, problem.Text, problem.Detail, problem.Bounds)
		}
		chosen := -1
		for index, candidate := range w.sqlCompletion.candidates {
			if candidate.Insert == "name" {
				chosen = index
			}
		}
		if chosen < 0 {
			t.Fatalf("popover has no name candidate: text=%q caret=%d candidates=%+v", w.query.String(), w.query.Caret(), w.sqlCompletion.candidates)
		}
		driverClick(t, driver, hitOf(t, driver, hitDatabaseWindowSQLCompletion.At(chosen)))
		host.until(t, func() bool { return !w.sqlCompletion.open })
		if w.query.String() != "SELECT * FROM app.users WHERE name" {
			t.Fatalf("clicked completion = %q", w.query.String())
		}

		w.setQuery("select id,name from app.users where id=1")
		if err := driver.Paint(); err != nil {
			t.Fatal(err)
		}
		driverClick(t, driver, hitOf(t, driver, hitDatabaseWindowSQLFormat))
		host.until(t, func() bool { return w.query.String() != "select id,name from app.users where id=1" })
		if !strings.Contains(w.query.String(), "SELECT\n") || !strings.Contains(w.query.String(), "FROM app.users") || w.running {
			t.Fatalf("format button result = %q running=%v", w.query.String(), w.running)
		}
		if len(client.queries) != 0 {
			t.Fatalf("native SQL assist executed queries: %#v", client.queries)
		}
	})
}
