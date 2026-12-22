package workbench

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/text"
	"github.com/vivaui/viva/ui"
	"github.com/vivaui/viva/ui/pagination"
	"motty/internal/dbclient"
)

func databaseBatchTestResult() dbclient.Result {
	return dbclient.Result{
		Columns: []string{"id", "name"},
		Rows:    [][]string{{"1", "Ada"}, {"2", "ada"}, {"3", ""}, {"4", "Ada"}},
		Nulls:   [][]bool{{false, false}, {false, false}, {false, true}, {false, false}},
	}
}

func TestDatabaseBatchReplaceHonorsCaseWholeCellAndNull(t *testing.T) {
	result := databaseBatchTestResult()
	plan, err := databaseBuildBatchPlan("`app`.`users`", result, []int{3, 1, 0}, databaseBatchModeReplace, "name", nil, "a", "X", false, false)
	if err != nil {
		t.Fatal(err)
	}
	if len(plan.operations) != 3 || plan.conflicts != 0 || len(plan.changes) != 3 {
		t.Fatalf("replace plan = %+v", plan)
	}
	if !reflect.DeepEqual(plan.changes[0].before, []any{"1", "Ada"}) || !reflect.DeepEqual(plan.changes[0].after, []any{"1", "XdX"}) {
		t.Fatalf("change preview = %+v", plan.changes[0])
	}
	for index, want := range []string{"XdX", "XdX"} {
		if got := plan.operations[index].args[0]; got != want {
			t.Fatalf("replacement %d = %#v, want %q", index, got, want)
		}
		if strings.Contains(plan.operations[index].statement, want) {
			t.Fatal("replacement text was interpolated into SQL")
		}
	}
	plan, err = databaseBuildBatchPlan("`app`.`users`", result, []int{0, 1}, databaseBatchModeReplace, "name", nil, "ada", "Grace", false, true)
	if err != nil || len(plan.operations) != 2 {
		t.Fatalf("whole-cell plan = %+v, error=%v", plan, err)
	}
	plan, err = databaseBuildBatchPlan("`app`.`users`", result, []int{0}, databaseBatchModeReplace, "name", nil, "ad", "Grace", false, true)
	if err == nil || len(plan.operations) != 0 {
		t.Fatal("whole-cell replacement accepted a partial match")
	}
	if value, matched := databaseReplaceCell("İA", "i", "x", false, false); !matched || value != "xA" {
		t.Fatalf("Unicode replacement = %q, %v", value, matched)
	}
	if value, matched := databaseReplaceCell("Ada", "A", "X", true, false); !matched || value != "Xda" {
		t.Fatalf("case-sensitive replacement = %q, %v", value, matched)
	}
	if value, matched := databaseReplaceCell("Ada", "a", "X", true, false); !matched || value != "AdX" {
		t.Fatalf("case-sensitive replacement = %q, %v", value, matched)
	}
	if value, matched := databaseReplaceCell("Ada", "a", "X", true, true); matched || value != "Ada" {
		t.Fatalf("case-sensitive whole-cell replacement = %q, %v", value, matched)
	}
}

func TestDatabaseBatchRejectsDuplicateRowsAndAcceptsExplicitKeys(t *testing.T) {
	result := databaseBatchTestResult()
	result.Rows[3] = slices.Clone(result.Rows[0])
	result.Nulls[3] = slices.Clone(result.Nulls[0])
	plan, err := databaseBuildBatchPlan("`app`.`users`", result, []int{0, 0}, databaseBatchModeDelete, "", nil, "", "", false, false)
	if !errors.Is(err, errDatabaseRowNotUnique) || plan.selected != 1 || plan.conflicts != 1 || len(plan.operations) != 0 {
		t.Fatalf("duplicate delete plan = %+v, error=%v", plan, err)
	}
	result.Rows[3] = []string{"4", "Ada"}
	result.Nulls[3] = []bool{false, false}
	result.KeyColumns = []string{"id"}
	plan, err = databaseBuildBatchPlan("`app`.`users`", result, []int{0, 1}, databaseBatchModeDelete, "", nil, "", "", false, false)
	if err != nil || len(plan.operations) != 2 {
		t.Fatalf("keyed delete plan = %+v, error=%v", plan, err)
	}
	if plan.operations[0].statement != "DELETE FROM `app`.`users` WHERE `id` <=> ?" || !reflect.DeepEqual(plan.operations[0].args, []any{"1"}) {
		t.Fatalf("keyed delete SQL = %q args=%#v", plan.operations[0].statement, plan.operations[0].args)
	}
	result.KeyColumns = nil
	plan, err = databaseBuildBatchPlan("`app`.`users`", result, []int{0}, databaseBatchModeSet, "name", nil, "", "", false, false)
	if err != nil || len(plan.operations) != 1 {
		t.Fatalf("NULL plan = %+v, error=%v", plan, err)
	}
	if !reflect.DeepEqual(plan.operations[0].args, []any{nil, "1", "Ada"}) {
		t.Fatalf("NULL args = %#v", plan.operations)
	}
	if _, err := databaseBuildBatchPlan("`app`.`users`", result, []int{0}, databaseBatchModeSet, "missing", "x", "", "", false, false); err == nil {
		t.Fatal("unknown column was accepted")
	}
	rows := make([]int, databaseBatchMaxRows+1)
	if _, err := databaseBuildBatchPlan("`app`.`users`", result, rows, databaseBatchModeDelete, "", nil, "", "", false, false); err == nil {
		t.Fatal("oversized batch was accepted")
	}
}

func TestDatabaseBatchFailureRollsBackAndReportsRow(t *testing.T) {
	options := testOptions(t)
	posted := make(chan func(), 16)
	options.Post = func(run func()) { posted <- run }
	options.Invalidate = func() {}
	state := newTestState(t, options)
	window := databaseTabFixture(t, state, 910, "Local", "app")
	window.browseDatabase, window.browseTable = "app", "users"
	result := databaseBatchTestResult()
	plan, err := databaseBuildBatchPlan("`app`.`users`", result, []int{0, 1, 2}, databaseBatchModeDelete, "", nil, "", "", false, false)
	if err != nil {
		t.Fatal(err)
	}
	calls := 0
	client := &synchronizedDatabaseClient{kind: dbclient.MySQL}
	client.execParams = func(context.Context, string, ...any) (dbclient.Result, error) {
		calls++
		if calls == 2 {
			return dbclient.Result{}, errors.New("write denied")
		}
		return dbclient.Result{Affected: 1}, nil
	}
	client.query = func(context.Context, string) (dbclient.Result, error) {
		t.Fatal("failed transaction refreshed the data page")
		return dbclient.Result{}, nil
	}
	window.client = client
	window.executeDatabaseBatch(databasePendingWrite{batch: &plan})
	drainDatabasePosts(t, posted, func() bool { return !window.running && window.resultError != "" })
	want := fmt.Sprintf(state.messages.Database.BatchRollbackFmt, fmt.Sprintf(state.messages.Database.BatchRowFmt, 2), "write denied")
	if len(client.written()) != 2 || window.resultError != want {
		t.Fatalf("rolled-back batch: writes=%d error=%q want %q", len(client.written()), window.resultError, want)
	}
	if window.batchResultError != "" || len(client.statements()) != 0 || len(state.database.history) != 0 {
		t.Fatalf("rolled-back refresh: queries=%q batchError=%q history=%v", client.statements(), window.batchResultError, state.database.history)
	}
}

func TestDatabaseBatchAllFailuresDoNotRefresh(t *testing.T) {
	options := testOptions(t)
	posted := make(chan func(), 8)
	options.Post = func(run func()) { posted <- run }
	options.Invalidate = func() {}
	state := newTestState(t, options)
	window := databaseTabFixture(t, state, 913, "Local", "app")
	plan, err := databaseBuildBatchPlan("`app`.`users`", databaseBatchTestResult(), []int{0}, databaseBatchModeDelete, "", nil, "", "", false, false)
	if err != nil {
		t.Fatal(err)
	}
	client := &synchronizedDatabaseClient{kind: dbclient.MySQL, execParams: func(context.Context, string, ...any) (dbclient.Result, error) {
		return dbclient.Result{}, errors.New("write denied")
	}}
	window.client = client
	window.executeDatabaseBatch(databasePendingWrite{batch: &plan})
	drainDatabasePosts(t, posted, func() bool { return !window.running && window.resultError != "" })
	want := fmt.Sprintf(state.messages.Database.BatchRollbackFmt, fmt.Sprintf(state.messages.Database.BatchRowFmt, 1), "write denied")
	if len(client.written()) != 1 || len(client.statements()) != 0 || window.resultError != want {
		t.Fatalf("all-failed batch: writes=%d queries=%q error=%q want %q", len(client.written()), client.statements(), window.resultError, want)
	}
}

func TestDatabaseBatchCancellationStopsRemainingWritesAndRefresh(t *testing.T) {
	options := testOptions(t)
	posted := make(chan func(), 16)
	options.Post = func(run func()) { posted <- run }
	options.Invalidate = func() {}
	state := newTestState(t, options)
	window := databaseTabFixture(t, state, 911, "Local", "app")
	window.browseDatabase, window.browseTable = "app", "users"
	plan, err := databaseBuildBatchPlan("`app`.`users`", databaseBatchTestResult(), []int{0, 1, 2}, databaseBatchModeDelete, "", nil, "", "", false, false)
	if err != nil {
		t.Fatal(err)
	}
	started := make(chan struct{}, 1)
	finished := make(chan struct{})
	client := &synchronizedDatabaseClient{kind: dbclient.MySQL}
	client.execParams = func(ctx context.Context, _ string, _ ...any) (dbclient.Result, error) {
		started <- struct{}{}
		<-ctx.Done()
		close(finished)
		return dbclient.Result{}, ctx.Err()
	}
	window.client = client
	window.executeDatabaseBatch(databasePendingWrite{batch: &plan})
	select {
	case <-started:
	case <-time.After(3 * time.Second):
		t.Fatal("batch did not start")
	}
	window.cancelCommand()
	select {
	case <-finished:
	case <-time.After(3 * time.Second):
		t.Fatal("batch write did not observe cancellation")
	}
	select {
	case run := <-posted:
		run()
	case <-time.After(3 * time.Second):
		t.Fatal("cancelled batch did not post its completion")
	}
	if len(client.written()) != 1 || len(client.statements()) != 0 || window.batchResultError != "" || window.resultError != "" {
		t.Fatalf("cancelled batch: writes=%d queries=%q error=%q batchError=%q", len(client.written()), client.statements(), window.resultError, window.batchResultError)
	}
}

func TestDatabaseBatchOldSuccessCannotReplaceNewerResult(t *testing.T) {
	options := testOptions(t)
	posted := make(chan func(), 16)
	options.Post = func(run func()) { posted <- run }
	options.Invalidate = func() {}
	state := newTestState(t, options)
	window := databaseTabFixture(t, state, 912, "Local", "app")
	plan, err := databaseBuildBatchPlan("`app`.`users`", databaseBatchTestResult(), []int{0, 1}, databaseBatchModeDelete, "", nil, "", "", false, false)
	if err != nil {
		t.Fatal(err)
	}
	started, release := make(chan struct{}), make(chan struct{})
	var calls int
	client := &synchronizedDatabaseClient{kind: dbclient.MySQL}
	client.execParams = func(context.Context, string, ...any) (dbclient.Result, error) {
		calls++
		if calls == 1 {
			close(started)
			<-release
		}
		return dbclient.Result{Affected: 1}, nil
	}
	client.query = func(context.Context, string) (dbclient.Result, error) {
		return dbclient.Result{Columns: []string{"value"}, Rows: [][]string{{"new"}}}, nil
	}
	window.client = client
	window.executeDatabaseBatch(databasePendingWrite{batch: &plan})
	select {
	case <-started:
	case <-time.After(3 * time.Second):
		t.Fatal("batch did not start")
	}
	window.cancelCommand()
	window.execute("SELECT 'new'")
	drainDatabasePosts(t, posted, func() bool {
		return !window.running && reflect.DeepEqual(window.result.Rows, [][]string{{"new"}})
	})
	close(release)
	select {
	case run := <-posted:
		run()
	case <-time.After(3 * time.Second):
		t.Fatal("old batch did not post its completion")
	}
	if !reflect.DeepEqual(window.result.Rows, [][]string{{"new"}}) || window.resultError != "" || window.batchResultError != "" || len(client.written()) != 1 {
		t.Fatalf("old batch replaced newer state: rows=%v error=%q batchError=%q writes=%d", window.result.Rows, window.resultError, window.batchResultError, len(client.written()))
	}
}

func TestDatabaseBatchDialogUsesNativeSelectionAndFieldRouting(t *testing.T) {
	withRemoteWindowApplication(t, func(application *app.Application, host *remoteWindowHost) {
		options := testOptions(t)
		options.Invalidate = func() {}
		state := newTestState(t, options)
		m := state.messages.Database
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		result := databaseBatchTestResult()
		w := &databaseWindow{
			owner: state, profile: databaseProfile{ID: "batch", Kind: dbclient.MySQL}, client: &fakeDatabaseClient{kind: dbclient.MySQL},
			ctx: ctx, cancel: cancel, browseDatabase: "app", browseTable: "users",
			result: result, resultColumns: result.Columns, resultFromBrowser: true, resultTotal: len(result.Rows),
			browserSidebar: ui.SplitterState{Pos: 224},
			pagination:     pagination.State{Page: 1, PageSize: 50}, previewRow: -1,
		}
		w.resultView = databaseDefaultColumnView(w.resultColumns)
		w.initBrowserSchemaTree()
		w.schemaSearchField.Bind(&w.schemaSearch)
		w.pagination.Jumper().Bind(&w.pageJump)
		w.rebuildBrowserSchemaRows()
		w.rebuildResultColumns()
		w.resultSelection.Add(0)
		window, err := application.OpenContentWindow(w.config(), nil)
		if err != nil {
			t.Fatal(err)
		}
		w.window = window
		state.database.windows = append(state.database.windows, w)
		defer w.close()
		driver := nativeWindowDriver(t, host.windows[0].config)
		if err := driver.Resize(databaseWindowMinWidth, databaseWindowMinHeight); err != nil {
			t.Fatal(err)
		}
		driverClick(t, driver, driverHit(t, driver, m.SelectAllRows, gfx.RoleCheckbox))
		host.until(t, func() bool { return w.resultSelection.Len() == len(result.Rows) })
		if !w.canDeleteResult() {
			t.Fatal("multi-selection did not enable delete")
		}
		if err := driver.Paint(); err != nil {
			t.Fatal(err)
		}
		driverClick(t, driver, driverHit(t, driver, m.BatchSet, gfx.RoleButton))
		host.until(t, func() bool { return w.batchDialog })
		if err := driver.Paint(); err != nil {
			t.Fatal(err)
		}
		for _, problem := range databaseLayoutProblems(driver.Snapshot()) {
			t.Errorf("batch dialog layout: %s %q %s at %+v", problem.Kind, problem.Text, problem.Detail, problem.Bounds)
		}
		input := host.windows[0].config.TextInput(app.TextInputContext{ID: hitDatabaseWindowBatchValue})
		if input == nil || input.Editor != &w.batchEditor.value {
			t.Fatal("batch value was not routed to its editor")
		}
		w.batchEditor.column = "name"
		w.batchEditor.value.ReplaceRange(text.Range{Start: 0, End: w.batchEditor.value.RuneCount()}, "Grace")
		driverClick(t, driver, driverHit(t, driver, m.Apply, gfx.RoleButton))
		host.until(t, func() bool { return w.confirmQuery })
		if err := driver.Paint(); err != nil {
			t.Fatal(err)
		}
		for _, problem := range databaseLayoutProblems(driver.Snapshot()) {
			t.Errorf("batch confirmation layout: %s %q %s at %+v", problem.Kind, problem.Text, problem.Detail, problem.Bounds)
		}
		for _, value := range []string{"Ada", "Grace"} {
			if !slices.ContainsFunc(driver.Snapshot().Texts, func(candidate gfx.Text) bool { return strings.Contains(candidate.Value, value) }) {
				t.Fatalf("confirmation did not preview %q", value)
			}
		}
		if w.pendingWrite == nil || w.pendingWrite.batch == nil || len(w.pendingWrite.batch.operations) != 4 || !strings.Contains(w.pendingWrite.message, "Grace") || !strings.Contains(w.pendingWrite.message, m.BatchAtomicNote) {
			t.Fatalf("batch confirmation = %+v", w.pendingWrite)
		}
		w.act(hitDatabaseWindowCancel)
		if err := driver.Paint(); err != nil {
			t.Fatal(err)
		}
		selected := slices.Collect(w.resultSelection.All())
		slices.Sort(selected)
		if w.confirmQuery || w.pendingWrite != nil || !slices.Equal(selected, []int{0, 1, 2, 3}) {
			t.Fatalf("cancel changed selection: %v", selected)
		}
		driverClick(t, driver, driverHit(t, driver, m.BatchFindReplace, gfx.RoleButton))
		host.until(t, func() bool { return w.batchDialog && w.batchMode == databaseBatchModeReplace })
		if err := driver.Paint(); err != nil {
			t.Fatal(err)
		}
		for _, problem := range databaseLayoutProblems(driver.Snapshot()) {
			t.Errorf("replace dialog layout: %s %q %s at %+v", problem.Kind, problem.Text, problem.Detail, problem.Bounds)
		}
		for _, id := range []gfx.ID{hitDatabaseWindowBatchFind, hitDatabaseWindowBatchReplace} {
			input := host.windows[0].config.TextInput(app.TextInputContext{ID: id})
			if input == nil {
				t.Fatalf("missing text input for %v", id)
			}
		}
		w.act(hitDatabaseWindowCancel)
	})
}

func Example_databaseBatchPlan() {
	result := dbclient.Result{Columns: []string{"id"}, Rows: [][]string{{"1"}}}
	plan, _ := databaseBuildBatchPlan("`app`.`users`", result, []int{0}, databaseBatchModeDelete, "", nil, "", "", false, false)
	fmt.Println(plan.operations[0].statement)
	// Output: DELETE FROM `app`.`users` WHERE `id` <=> ?
}
