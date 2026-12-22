package workbench

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	mysqldriver "github.com/go-sql-driver/mysql"
	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/headless"
	"github.com/vivaui/viva/text"
	"github.com/vivaui/viva/ui"
	"github.com/vivaui/viva/ui/pagination"
	"motty/internal/dbclient"
)

func databaseSecurityFixture(t *testing.T, state *State, kind dbclient.Kind) (*databaseWindow, *fakeDatabaseClient, chan func()) {
	t.Helper()
	posted := make(chan func(), 64)
	state.options.Post = func(run func()) { posted <- run }
	state.options.Invalidate = func() {}
	w := databaseTabFixture(t, state, uint32(len(state.database.windows)+1), "security", "")
	w.profile.Kind = kind
	w.profile.ReadOnly = true
	client := &fakeDatabaseClient{kind: kind}
	w.client = client
	return w, client, posted
}

func assertDatabaseWriteBlocked(t *testing.T, w *databaseWindow, client *fakeDatabaseClient, state *State, history int) {
	t.Helper()
	if w.actionError != state.messages.Database.WriteBlocked {
		t.Fatalf("action error = %q, want read-only rejection", w.actionError)
	}
	if w.running || w.confirmQuery || w.pendingWrite != nil {
		t.Fatalf("rejected write started or created a confirmation: running=%v confirm=%v pending=%+v", w.running, w.confirmQuery, w.pendingWrite)
	}
	if len(client.queries) != 0 || len(client.execs) != 0 || len(client.params) != 0 {
		t.Fatalf("rejected write reached client: queries=%v execs=%v params=%v", client.queries, client.execs, client.params)
	}
	if len(state.database.history) != history {
		t.Fatalf("rejected write changed history: got %d, want %d", len(state.database.history), history)
	}
}

func TestDatabaseReadOnlyRejectsEveryWriteEntryPoint(t *testing.T) {
	state := newTestState(t, testOptions(t))
	w, client, _ := databaseSecurityFixture(t, state, dbclient.MySQL)
	w.browseDatabase, w.browseTable = "app", "users"
	w.result = dbclient.Result{Columns: []string{"id", "name"}, Rows: [][]string{{"1", "Ada"}}}
	w.resultColumns = []string{"id", "name"}
	w.resultFromBrowser = true
	w.table.Select(0)
	history := len(state.database.history)
	calls := 0
	runner := func(context.Context, databaseClient, dbclient.Kind, string, int) (dbclient.Result, error) {
		calls++
		return dbclient.Result{}, nil
	}

	w.run("DELETE FROM users WHERE id = 1")
	assertDatabaseWriteBlocked(t, w, client, state, history)
	w.executeWithCompletion("UPDATE users SET name = ?", false, runner, true, func(error) { calls++ })
	w.executeWriteWithCompletion("`app`.`users` (1)", false, runner, true, func(error) { calls++ })
	w.executePendingWrite(databasePendingWrite{statement: "INSERT INTO users (id) VALUES (?)", args: []any{2}, parameterized: true, refresh: true})
	w.executePendingWrite(databasePendingWrite{statement: "`app`.`users` (1)", args: []any{2}, parameterized: true, refresh: true})
	w.confirmWrite("Write", "Apply update", "UPDATE users SET name = ?", []any{"Grace"}, true, true, "", false)
	w.deleteSelectedResult()
	w.submitBatchDialog()
	openFiles := 0
	state.options.OpenFiles = func(app.OpenFileOptions) ([]string, error) {
		openFiles++
		return nil, app.ErrCanceled
	}
	w.importResultFile()
	plan, err := databaseBuildBatchPlan("`app`.`users`", w.result, []int{0}, databaseBatchModeDelete, "", nil, "", "", false, false)
	if err != nil {
		t.Fatal(err)
	}
	w.executeDatabaseBatch(databasePendingWrite{batch: &plan})

	redisState := newTestState(t, testOptions(t))
	redis, redisClient, _ := databaseSecurityFixture(t, redisState, dbclient.Redis)
	redis.redisEditor = newDatabaseRedisEditor("key", "string")
	redis.executeRedisEditorWrite(databasePendingWrite{statement: `SET "key" "value"`})
	assertDatabaseWriteBlocked(t, redis, redisClient, redisState, 0)

	if calls != 0 || openFiles != 0 {
		t.Fatalf("rejected paths invoked runners=%d or file chooser=%d", calls, openFiles)
	}
	assertDatabaseWriteBlocked(t, w, client, state, history)
}

func TestDatabaseReadOnlyAllowsRecognizedReads(t *testing.T) {
	for _, test := range []struct {
		kind      dbclient.Kind
		statement string
	}{
		{dbclient.MySQL, "SELECT * FROM users"},
		{dbclient.MySQL, "SHOW TABLES FROM app"},
		{dbclient.Redis, "SCAN 0 MATCH user:* COUNT 20"},
		{dbclient.Redis, `GET "user:1"`},
	} {
		t.Run(test.statement, func(t *testing.T) {
			state := newTestState(t, testOptions(t))
			w, client, posted := databaseSecurityFixture(t, state, test.kind)
			client.result = dbclient.Result{Columns: []string{"Value"}, Rows: [][]string{{"ok"}}}
			w.execute(test.statement)
			drainDatabasePosts(t, posted, func() bool { return !w.running })
			if w.resultError != "" || w.actionError != "" {
				t.Fatalf("recognized read failed: result=%q action=%q", w.resultError, w.actionError)
			}
			if test.kind == dbclient.MySQL && len(client.queries) != 1 || test.kind == dbclient.Redis && len(client.queries) != 1 {
				t.Fatalf("read calls = %v", client.queries)
			}
			if len(client.execs) != 0 || len(state.database.history) != 1 {
				t.Fatalf("read used write API or lost history: execs=%v history=%d", client.execs, len(state.database.history))
			}
		})
	}
}

func TestDatabaseUnlockDurationExpiryAndTabIsolation(t *testing.T) {
	state := newTestState(t, testOptions(t))
	w, _, _ := databaseSecurityFixture(t, state, dbclient.MySQL)
	other := databaseTabFixture(t, state, 2, "security-other", "")
	other.profile.ReadOnly = true
	other.client = &fakeDatabaseClient{kind: dbclient.MySQL}
	now := time.Now()
	for _, test := range []struct {
		choice string
		want   time.Duration
	}{
		{"1", databaseUnlockOneMinute},
		{"5", databaseUnlockFiveMinutes},
	} {
		w.openUnlockDialog()
		if !w.unlockDialog || w.unlockChoice != "1" {
			t.Fatalf("unlock dialog did not default to one minute: %+v", w.unlockDialog)
		}
		w.unlockChoice = test.choice
		before := time.Now()
		w.unlockWrites()
		after := time.Now()
		if w.unlockDialog || !w.databaseWritesAllowed(after) {
			t.Fatal("valid unlock did not enable writes")
		}
		minimum, maximum := before.Add(test.want-time.Second), after.Add(test.want+time.Second)
		if w.readOnlyUntil.Before(minimum) || w.readOnlyUntil.After(maximum) {
			t.Fatalf("unlock expiry = %v, want between %v and %v", w.readOnlyUntil, minimum, maximum)
		}
		if w.readOnlyUnlockRemaining(w.readOnlyUntil.Add(-100*time.Millisecond)) != time.Second {
			t.Fatal("remaining time did not round a live unlock up to one second")
		}
	}
	if !other.readOnlyUntil.IsZero() || other.databaseWritesAllowed(now) {
		t.Fatal("unlock leaked to another tab with the same profile")
	}
	w.readOnlyUntil = now.Add(-time.Second)
	if w.databaseWritesAllowed(now) || w.readOnlyUnlockRemaining(now) != 0 || !w.rejectReadOnlyWrite() {
		t.Fatal("expired unlock still allowed writes")
	}
	w.readOnlyUntil = now.Add(time.Minute)
	w.lockWrites()
	if !w.readOnlyUntil.IsZero() || w.unlockDialog || w.databaseWritesAllowed(now) {
		t.Fatal("manual lock did not clear the unlock")
	}
	w.unlockChoice = "10"
	w.readOnlyUntil = now.Add(time.Minute)
	w.unlockWrites()
	if w.actionError != state.messages.Database.ErrorUnlockDuration {
		t.Fatalf("invalid unlock duration error = %q", w.actionError)
	}
}

func TestDatabaseUnlockExpiresBeforeConfirmationAndDoesNotSkipProductionConfirmation(t *testing.T) {
	state := newTestState(t, testOptions(t))
	w, client, posted := databaseSecurityFixture(t, state, dbclient.MySQL)
	w.readOnlyUntil = time.Now().Add(time.Minute)
	w.run("DELETE FROM users WHERE id = 1")
	if !w.confirmQuery || w.pendingQuery == "" {
		t.Fatal("unlocked write did not request confirmation")
	}
	w.readOnlyUntil = time.Now().Add(-time.Second)
	w.act(hitDatabaseWindowConfirm)
	assertDatabaseWriteBlocked(t, w, client, state, 0)

	w.profile.ReadOnly = false
	w.profile.ProductionProtection = true
	m := state.messages.Database
	w.run("DELETE FROM users WHERE id = 1")
	if w.confirmQuery || w.pendingQuery != "" || w.actionError != m.ProductionWriteBlocked {
		t.Fatalf("locked production write = confirm %v pending %q error %q", w.confirmQuery, w.pendingQuery, w.actionError)
	}
	w.unlockProductionWrites()
	if !w.databaseWritesAllowed(time.Now()) {
		t.Fatal("production unlock did not enable writes")
	}
	for range 2 {
		w.run("DELETE FROM users WHERE id = 1")
		if !w.confirmQuery || w.confirmTitle != m.ProductionProtectionTitle || !strings.Contains(w.confirmMessage, m.ProductionProtectionMessage) {
			t.Fatalf("production confirmation = %q, %q", w.confirmTitle, w.confirmMessage)
		}
		w.act(hitDatabaseWindowCancel)
		if w.confirmQuery {
			t.Fatal("production confirmation could not be cancelled")
		}
	}
	w.run("DELETE FROM users WHERE id = 1")
	w.act(hitDatabaseWindowConfirm)
	drainDatabasePosts(t, posted, func() bool { return !w.running })
	if len(client.execs) != 1 || len(state.database.history) != 1 {
		t.Fatalf("confirmed production write calls=%v history=%d", client.execs, len(state.database.history))
	}
}

func TestDatabaseReconnectAndCloseClearUnlock(t *testing.T) {
	state := newTestState(t, testOptions(t))
	w, _, posted := databaseSecurityFixture(t, state, dbclient.MySQL)
	w.client = nil
	w.readOnlyUntil = time.Now().Add(5 * time.Minute)
	w.unlockDialog = true
	started, release := make(chan struct{}), make(chan struct{})
	originalConnect := connectDatabaseClient
	connectDatabaseClient = func(context.Context, dbclient.Config) (databaseClient, error) {
		close(started)
		<-release
		return &fakeDatabaseClient{kind: dbclient.MySQL}, nil
	}
	defer func() { connectDatabaseClient = originalConnect }()
	w.startDatabaseClient(w.generation, nil, w.ctx)
	if !w.readOnlyUntil.IsZero() || w.unlockDialog {
		t.Fatal("new connection inherited a previous unlock")
	}
	select {
	case <-started:
	case <-time.After(3 * time.Second):
		t.Fatal("replacement connection did not start")
	}
	close(release)
	drainDatabasePosts(t, posted, func() bool { return w.client != nil && !w.clientStarting })
	w.readOnlyUntil = time.Now().Add(time.Minute)
	w.close()
	if !w.readOnlyUntil.IsZero() || w.unlockDialog {
		t.Fatal("closed tab retained an unlock")
	}
}

func TestDatabaseSecurityConfigurationIsOptionalAndPersistent(t *testing.T) {
	state := newTestState(t, testOptions(t))
	old := decodeDatabaseProfiles([]savedDatabaseProfile{{ID: "database_legacy", Name: "Legacy", Kind: "mysql", Address: "127.0.0.1:3306"}})
	if len(old) != 1 || old[0].ReadOnly || old[0].ProductionProtection {
		t.Fatalf("legacy profile security defaults = %+v", old)
	}
	state.database.profiles = []databaseProfile{{ID: "database_secure", Name: "Secure", Kind: dbclient.MySQL, Address: "127.0.0.1:3306", Database: "app", ReadOnly: true, ProductionProtection: true}}
	state.openDatabaseProfileDialog("database_secure")
	if !state.database.form.open || !state.database.form.readOnly || !state.database.form.productionProtection {
		t.Fatal("connection form did not restore security settings")
	}
	state.database.form.name.ReplaceRange(text.Range{Start: 0, End: state.database.form.name.RuneCount()}, "Secure updated")
	state.submitDatabaseProfile()
	profile, ok := state.databaseProfileByID("database_secure")
	if !ok || !profile.ReadOnly || !profile.ProductionProtection || profile.Name != "Secure updated" {
		t.Fatalf("submitted security profile = %+v, %v", profile, ok)
	}
	restored := decodeDatabaseProfiles(state.savedDatabaseProfiles())
	if len(restored) != 1 || !sameDatabaseProfile(restored[0], profile) {
		t.Fatalf("security profile did not round-trip: %+v", restored)
	}
}

func TestDatabaseReadOnlyTogglePersistsToConnectionProfile(t *testing.T) {
	state := newTestState(t, testOptions(t))
	w, _, _ := databaseSecurityFixture(t, state, dbclient.MySQL)
	w.profile.ID = "database_toggle"
	state.database.profiles = []databaseProfile{w.profile}
	other := databaseTabFixture(t, state, 2, "database_toggle", "")
	other.profile.ReadOnly = true
	other.client = &fakeDatabaseClient{kind: dbclient.MySQL}
	w.readOnlyUntil = time.Now().Add(time.Minute)
	w.applyReadOnly(false)
	if w.profile.ReadOnly || other.profile.ReadOnly || !other.readOnlyUntil.IsZero() {
		t.Fatalf("read-only toggle did not reach every tab: self=%v other=%v", w.profile.ReadOnly, other.profile.ReadOnly)
	}
	profile, ok := state.databaseProfileByID("database_toggle")
	if !ok || profile.ReadOnly {
		t.Fatalf("persisted profile = %+v, %v", profile, ok)
	}
	if restored := decodeDatabaseProfiles(state.savedDatabaseProfiles()); len(restored) != 1 || restored[0].ReadOnly {
		t.Fatalf("saved profiles = %+v", restored)
	}
	w.applyReadOnly(true)
	if !w.profile.ReadOnly || !other.profile.ReadOnly || w.databaseWritesAllowed(time.Now()) {
		t.Fatal("restoring read-only did not block writes again")
	}
}

func TestDatabaseProductionUnlockIsPerTabAndExpires(t *testing.T) {
	state := newTestState(t, testOptions(t))
	w, _, _ := databaseSecurityFixture(t, state, dbclient.MySQL)
	w.profile.ReadOnly = false
	w.profile.ProductionProtection = true
	other := databaseTabFixture(t, state, 2, "security-other", "")
	other.profile.ReadOnly = false
	other.profile.ProductionProtection = true
	other.client = &fakeDatabaseClient{kind: dbclient.MySQL}
	if w.databaseWritesAllowed(time.Now()) || other.databaseWritesAllowed(time.Now()) {
		t.Fatal("production connection allowed writes before unlocking")
	}
	before := time.Now()
	w.unlockProductionWrites()
	after := time.Now()
	if !w.databaseWritesAllowed(after) || other.databaseWritesAllowed(after) {
		t.Fatal("production unlock did not stay on its own tab")
	}
	minimum, maximum := before.Add(databaseUnlockFiveMinutes-time.Second), after.Add(databaseUnlockFiveMinutes+time.Second)
	if w.productionUntil.Before(minimum) || w.productionUntil.After(maximum) {
		t.Fatalf("production unlock expiry = %v, want between %v and %v", w.productionUntil, minimum, maximum)
	}
	if w.productionUnlockRemaining(after) <= 0 {
		t.Fatal("live production unlock reported no remaining time")
	}
	w.productionUntil = after.Add(-time.Second)
	if w.databaseWritesAllowed(time.Now()) || w.productionUnlockRemaining(time.Now()) != 0 {
		t.Fatal("expired production unlock still allowed writes")
	}
	w.unlockProductionWrites()
	w.lockProductionWrites()
	if !w.productionUntil.IsZero() || w.databaseWritesAllowed(time.Now()) {
		t.Fatal("locking production writes left the unlock in place")
	}
}

func TestDatabaseSecurityProfileDialogFitsMinimumWindow(t *testing.T) {
	state := newTestState(t, testOptions(t))
	state.activeSection = sectionDatabases
	state.openDatabaseProfileDialog("")
	view, err := headless.Open(state.WindowConfig(app.Config{
		Title: "Database security", Width: 900, Height: 620, Tree: Tree(),
		Paint: state.Paint, OnPointer: state.Pointer, OnKey: state.Key, OnShortcut: state.Shortcut, OnScroll: state.Scroll,
		TextInput: func(context app.TextInputContext) *app.TextInput {
			if editor := state.EditorFor(context.ID); editor != nil {
				return &app.TextInput{Editor: editor, NavigationKeys: context.NavigationKeys}
			}
			return nil
		},
	}), nil, headless.Options{Scale: 1, ReferenceText: true})
	if err != nil {
		t.Fatal(err)
	}
	defer view.Close()
	if err := view.Wait(100 * time.Millisecond); err != nil {
		t.Fatal(err)
	}
	var scroll gfx.Rect
	for _, node := range state.windowPage().View.Frame.Nodes {
		if node.Flags&ui.FlagScroll != 0 {
			// The navigation sidebar scrolls too; the dialog body comes last.
			scroll = node.Rect
		}
	}
	if scroll.Width <= 0 || scroll.Height <= 0 {
		t.Fatal("the connection form has no scrollable body")
	}
	at := gfx.Point{X: scroll.X + scroll.Width/2, Y: scroll.Y + scroll.Height/2}
	for _, label := range []string{state.messages.Database.ReadOnly, state.messages.Database.ProductionProtection} {
		hit, ok := view.Hit(label)
		for range 8 {
			if ok {
				break
			}
			if err := view.Scroll(gfx.ScrollEvent{X: at.X, Y: at.Y, DeltaY: 120, Precise: true}); err != nil {
				t.Fatal(err)
			}
			if err := view.Rest(); err != nil {
				t.Fatal(err)
			}
			hit, ok = view.Hit(label)
		}
		if !ok {
			t.Fatalf("security switch %q was not reachable by scrolling", label)
		}
		if hit.Role != gfx.RoleSwitch {
			t.Fatalf("security switch %q role = %v, want switch", label, hit.Role)
		}
		if err := view.Click(hit.Bounds.X+hit.Bounds.Width/2, hit.Bounds.Y+hit.Bounds.Height/2); err != nil {
			t.Fatal(err)
		}
		if err := view.Rest(); err != nil {
			t.Fatal(err)
		}
	}
	if !state.database.form.readOnly || !state.database.form.productionProtection {
		t.Fatal("native security switches did not update the connection form")
	}
}

func TestDatabasePermissionErrorsAreDistinctFromReadOnlyRejection(t *testing.T) {
	state := newTestState(t, testOptions(t))
	w, _, _ := databaseSecurityFixture(t, state, dbclient.MySQL)
	w.rejectReadOnlyWrite()
	blocked := w.actionError
	for _, err := range []error{
		&mysqldriver.MySQLError{Number: 1142, Message: "UPDATE denied"},
		errors.New("NOPERM this user has no permissions"),
	} {
		message := w.databaseErrorText(err)
		if message == blocked || !strings.Contains(message, err.Error()) || !strings.Contains(message, fmt.Sprintf(state.messages.Database.ErrorPermissionFmt, "")) {
			t.Fatalf("permission error was not distinguished: %q", message)
		}
	}
	if got := w.databaseErrorText(errors.New("connection refused")); got != "connection refused" {
		t.Fatalf("ordinary error text = %q", got)
	}
}

func TestDatabaseUnlockDialogUsesNativeControlsAtMinimumSize(t *testing.T) {
	withRemoteWindowApplication(t, func(application *app.Application, host *remoteWindowHost) {
		state := newTestState(t, testOptions(t))
		state.options.Post = func(fn func()) { application.Delivery().Post(fn) }
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		w := &databaseWindow{
			owner: state, ctx: ctx, cancel: cancel,
			profile:        databaseProfile{ID: "security", Name: "Secure", Kind: dbclient.MySQL, Address: "127.0.0.1:3306", ReadOnly: true},
			client:         &fakeDatabaseClient{kind: dbclient.MySQL},
			browserSidebar: ui.SplitterState{Pos: 224},
			pagination:     pagination.State{Page: 1, PageSize: 50}, previewRow: -1,
		}
		w.initBrowserSchemaTree()
		w.schemaSearchField.Bind(&w.schemaSearch)
		w.pagination.Jumper().Bind(&w.pageJump)
		w.rows.rows = &w.displayRows
		state.database.windows = append(state.database.windows, w)
		window, err := application.OpenContentWindow(w.config(), nil)
		if err != nil {
			t.Fatal(err)
		}
		w.window = window
		defer w.close()
		driver := nativeWindowDriver(t, host.windows[0].config)
		if err := driver.Resize(databaseWindowMinWidth, databaseWindowMinHeight); err != nil {
			t.Fatal(err)
		}
		if err := driver.Paint(); err != nil {
			t.Fatal(err)
		}
		for _, problem := range databaseLayoutProblems(driver.Snapshot()) {
			t.Errorf("security toolbar layout: %s %q %s at %+v", problem.Kind, problem.Text, problem.Detail, problem.Bounds)
		}
		driverClick(t, driver, driverHit(t, driver, state.messages.Database.UnlockWrites, gfx.RoleButton))
		host.until(t, func() bool { return w.unlockDialog })
		if err := driver.Paint(); err != nil {
			t.Fatal(err)
		}
		for _, problem := range databaseLayoutProblems(driver.Snapshot()) {
			t.Errorf("unlock dialog layout: %s %q %s at %+v", problem.Kind, problem.Text, problem.Detail, problem.Bounds)
		}
		driverClick(t, driver, driverHit(t, driver, state.messages.Database.UnlockFiveMinutes, gfx.RoleRadio))
		host.until(t, func() bool { return w.unlockChoice == "5" })
		driverClick(t, driver, driverHit(t, driver, state.messages.Database.Unlock, gfx.RoleButton))
		host.until(t, func() bool { return !w.unlockDialog && w.databaseWritesAllowed(time.Now()) })
		if err := driver.Paint(); err != nil {
			t.Fatal(err)
		}
		for _, problem := range databaseLayoutProblems(driver.Snapshot()) {
			t.Errorf("unlocked toolbar layout: %s %q %s at %+v", problem.Kind, problem.Text, problem.Detail, problem.Bounds)
		}
		driverClick(t, driver, driverHit(t, driver, state.messages.Database.LockWrites, gfx.RoleButton))
		host.until(t, func() bool { return !w.databaseWritesAllowed(time.Now()) })
	})
}

func TestDatabaseSecurityPanelPaintsStateAndToggles(t *testing.T) {
	state := newTestState(t, testOptions(t))
	w, _, _ := databaseSecurityFixture(t, state, dbclient.MySQL)
	w.profile.ID = "security_panel"
	w.profile.ProductionProtection = true
	w.profile.ReadOnly = true
	w.productionUntil = time.Now().Add(time.Minute)
	state.database.profiles = []databaseProfile{w.profile}
	other := databaseTabFixture(t, state, w.id+1, "security_panel", "")
	other.profile.ProductionProtection = true
	other.profile.ReadOnly = true
	state.activateDatabaseTab(w.id)
	var canvas gfx.Canvas
	state.Paint(&canvas, gfx.Size{Width: 1400, Height: 900})
	// 页签栏徽章与安全按钮都在，点任意一个打开统一面板。
	if _, ok := hitByID(&canvas, hitDatabaseWindowProductionBadge); !ok {
		t.Fatal("the production state badge was not painted")
	}
	if _, ok := hitByID(&canvas, hitDatabaseWindowSecurityPanel); !ok {
		t.Fatal("the security panel button was not painted")
	}
	w.act(hitDatabaseWindowSecurityPanel)
	if w.securityDialog != "panel" || !w.securityProductionSwitch || !w.securityReadOnlySwitch {
		t.Fatalf("security panel = %q switches %v/%v", w.securityDialog, w.securityProductionSwitch, w.securityReadOnlySwitch)
	}
	var panel gfx.Canvas
	state.Paint(&panel, gfx.Size{Width: 1400, Height: 900})
	if _, ok := hitByID(&panel, hitDatabaseWindowProductionToggle); !ok {
		t.Fatal("the panel production switch was not painted")
	}
	// 关生产保护不改 profile，而是弹出持久门禁关闭确认。
	w.securityProductionSwitch = false
	w.act(hitDatabaseWindowProductionToggle)
	if !w.profile.ProductionProtection || !other.profile.ProductionProtection {
		t.Fatal("the confirmation step must not change the profile before accepting")
	}
	wantPending := databaseGateToggle{profileID: "security_panel", kind: "production"}
	if w.securityDialog != "gate" || state.database.gateConfirm.pending != wantPending || state.database.gateConfirm.ack {
		t.Fatalf("gate dialog = %q confirm=%+v", w.securityDialog, state.database.gateConfirm)
	}
	var gate gfx.Canvas
	state.Paint(&gate, gfx.Size{Width: 1400, Height: 900})
	texts := strings.Join(strings.Fields(strings.Join(canvasTexts(&gate), " ")), " ")
	if !strings.Contains(texts, state.messages.Database.ProductionDisable) ||
		!strings.Contains(texts, fmt.Sprintf(state.messages.Database.ProductionCatalogOffMessage, w.profile.Name)) ||
		!strings.Contains(texts, state.messages.Database.ProductionDisableAck) {
		t.Fatalf("gate dialog texts = %v", texts)
	}
	if _, ok := hitByID(&gate, hitDatabaseWindowGateConfirm); !ok {
		t.Fatal("the gate confirmation button was not painted")
	}
	// 未勾选不能关闭生产保护。
	w.act(hitDatabaseWindowGateConfirm)
	if !w.profile.ProductionProtection || w.securityDialog != "gate" {
		t.Fatalf("unchecked confirmation changed state: prod=%v dialog=%q", w.profile.ProductionProtection, w.securityDialog)
	}
	// 取消确认：profile 不变，开关恢复到真实门禁状态。
	w.act(hitDatabaseWindowCancel)
	if !w.profile.ProductionProtection || w.securityDialog != "" || !w.securityProductionSwitch || !w.securityReadOnlySwitch {
		t.Fatalf("cancel changed state: prod=%v dialog=%q switches=%v/%v",
			w.profile.ProductionProtection, w.securityDialog, w.securityProductionSwitch, w.securityReadOnlySwitch)
	}
	if state.database.gateConfirm.pending.profileID != "" || state.database.gateConfirm.ack {
		t.Fatalf("cancel kept pending confirmation: %+v", state.database.gateConfirm)
	}
	// 重新打开面板并确认关闭：profile、同连接窗口、临时解锁与持久化同步。
	w.act(hitDatabaseWindowSecurityPanel)
	w.securityProductionSwitch = false
	w.act(hitDatabaseWindowProductionToggle)
	state.database.gateConfirm.ack = true
	w.act(hitDatabaseWindowGateConfirm)
	if w.profile.ProductionProtection || other.profile.ProductionProtection {
		t.Fatalf("confirmed disable did not reach windows: main=%v other=%v", w.profile.ProductionProtection, other.profile.ProductionProtection)
	}
	if profile, ok := state.databaseProfileByID("security_panel"); !ok || profile.ProductionProtection {
		t.Fatalf("persisted profile = %+v, %v", profile, ok)
	}
	if !w.productionUntil.IsZero() || w.securityDialog != "" || w.securityProductionSwitch || !w.securityReadOnlySwitch {
		t.Fatalf("confirmed disable left stale state: productionUntil=%v dialog=%q switches=%v/%v",
			w.productionUntil, w.securityDialog, w.securityProductionSwitch, w.securityReadOnlySwitch)
	}
	if other.securityProductionSwitch {
		t.Fatal("other window production switch did not sync off")
	}
	if state.database.gateConfirm.pending.profileID != "" || state.database.gateConfirm.ack {
		t.Fatalf("confirmation state was not cleared: %+v", state.database.gateConfirm)
	}
	// 重新打开面板：生产保护显示为关。
	w.act(hitDatabaseWindowSecurityPanel)
	if w.securityProductionSwitch || !w.securityReadOnlySwitch {
		t.Fatalf("reopened panel switches = %v/%v", w.securityProductionSwitch, w.securityReadOnlySwitch)
	}
	var reopened gfx.Canvas
	state.Paint(&reopened, gfx.Size{Width: 1400, Height: 900})
	if !hasText(canvasTexts(&reopened), fmt.Sprintf(state.messages.Database.ProductionStateFmt, state.messages.Database.StateOff)) {
		t.Fatal("reopened panel did not show production protection off")
	}
	// 重新开启生产保护仍立即生效并持久化。
	w.securityProductionSwitch = true
	w.act(hitDatabaseWindowProductionToggle)
	if !w.profile.ProductionProtection || !other.profile.ProductionProtection || !other.securityProductionSwitch {
		t.Fatalf("re-enable did not sync windows: main=%v other=%v switch=%v", w.profile.ProductionProtection, other.profile.ProductionProtection, other.securityProductionSwitch)
	}
	if profile, ok := state.databaseProfileByID("security_panel"); !ok || !profile.ProductionProtection {
		t.Fatalf("re-enabled profile = %+v, %v", profile, ok)
	}
	// 只读开关关闭同样确认；取消恢复开关，确认后持久关闭并同步窗口。
	w.securityReadOnlySwitch = false
	w.act(hitDatabaseWindowReadOnlyToggle)
	if !w.profile.ReadOnly || w.securityDialog != "gate" || state.database.gateConfirm.pending.kind != "readonly" {
		t.Fatalf("read-only gate dialog: ro=%v dialog=%q pending=%+v", w.profile.ReadOnly, w.securityDialog, state.database.gateConfirm.pending)
	}
	w.act(hitDatabaseWindowCancel)
	if !w.profile.ReadOnly || !w.securityReadOnlySwitch || !w.securityProductionSwitch || w.securityDialog != "" {
		t.Fatalf("read-only cancel did not restore switch: ro=%v switches=%v/%v dialog=%q",
			w.profile.ReadOnly, w.securityProductionSwitch, w.securityReadOnlySwitch, w.securityDialog)
	}
	w.act(hitDatabaseWindowSecurityPanel)
	w.securityReadOnlySwitch = false
	w.act(hitDatabaseWindowReadOnlyToggle)
	state.database.gateConfirm.ack = true
	w.act(hitDatabaseWindowGateConfirm)
	if w.profile.ReadOnly || other.profile.ReadOnly || w.securityReadOnlySwitch || other.securityReadOnlySwitch || w.securityDialog != "" {
		t.Fatalf("read-only disable did not sync: main=%v other=%v switches=%v/%v dialog=%q",
			w.profile.ReadOnly, other.profile.ReadOnly, w.securityReadOnlySwitch, other.securityReadOnlySwitch, w.securityDialog)
	}
	if profile, ok := state.databaseProfileByID("security_panel"); !ok || profile.ReadOnly {
		t.Fatalf("read-only disable was not persisted: %+v, %v", profile, ok)
	}
}

func TestDatabaseSecurityPanelWriteSummaryMatchesBadge(t *testing.T) {
	state := newTestState(t, testOptions(t))
	w, _, _ := databaseSecurityFixture(t, state, dbclient.MySQL)
	w.profile.ReadOnly = false
	w.profile.ProductionProtection = false
	state.database.profiles = []databaseProfile{w.profile}
	state.activateDatabaseTab(w.id)
	w.act(hitDatabaseWindowSecurityPanel)
	var panel gfx.Canvas
	state.Paint(&panel, gfx.Size{Width: 1400, Height: 900})
	texts := canvasTexts(&panel)
	if hasText(texts, state.messages.Database.WritesLocked) {
		t.Fatalf("writable panel still says writes are locked: %v", texts)
	}
	if !hasText(texts, state.messages.Database.WritesAllowed) {
		t.Fatalf("writable panel does not say writes are allowed: %v", texts)
	}
}

func TestDatabaseSecurityWriteSummaryMatrix(t *testing.T) {
	state := newTestState(t, testOptions(t))
	w, _, _ := databaseSecurityFixture(t, state, dbclient.MySQL)
	m := state.messages.Database
	now := time.Now()
	future := now.Add(time.Minute)
	cases := []struct {
		name            string
		readOnly        bool
		production      bool
		readOnlyUntil   time.Time
		productionUntil time.Time
		want            string
		wantWritable    bool
	}{
		{"open", false, false, time.Time{}, time.Time{}, m.WritesAllowed, true},
		{"readonly", true, false, time.Time{}, time.Time{}, m.WritesLocked, false},
		{"readonly unlock", true, false, future, time.Time{}, fmt.Sprintf(m.WriteUnlockedFmt, 60), true},
		{"production", false, true, time.Time{}, time.Time{}, m.WritesLocked, false},
		{"production unlock", false, true, time.Time{}, future, fmt.Sprintf(m.ProductionUnlockedFmt, 60), true},
		{"both", true, true, time.Time{}, time.Time{}, m.WritesLocked, false},
		{"both partial", true, true, future, time.Time{}, m.WritesLocked, false},
		{"both unlock", true, true, future, future, fmt.Sprintf(m.ProductionUnlockedFmt, 60), true},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			w.profile.ReadOnly = test.readOnly
			w.profile.ProductionProtection = test.production
			w.readOnlyUntil = test.readOnlyUntil
			w.productionUntil = test.productionUntil
			label, reason, writable := w.securityWriteSummary(now)
			if label != test.want || writable != test.wantWritable {
				t.Fatalf("write summary = %q, %v; want %q, %v", label, writable, test.want, test.wantWritable)
			}
			if reason == "" {
				t.Fatal("write summary has no reason")
			}
		})
	}
}

func TestDatabaseSecurityApplyUnlocksBothGatesInTwoSteps(t *testing.T) {
	state := newTestState(t, testOptions(t))
	w, _, _ := databaseSecurityFixture(t, state, dbclient.MySQL)
	w.profile.ProductionProtection = true
	w.openSecurityApply()
	if w.securityDialog != "apply" || w.securityApplyStep != 1 || w.securityAck {
		t.Fatalf("apply dialog = %q step=%d ack=%v", w.securityDialog, w.securityApplyStep, w.securityAck)
	}
	w.act(hitDatabaseWindowSecurityApplyConfirm)
	if w.securityApplyStep != 1 {
		t.Fatal("unchecked confirmation advanced to step 2")
	}
	w.securityAck = true
	w.act(hitDatabaseWindowSecurityApplyConfirm)
	if w.securityDialog != "apply" || w.securityApplyStep != 2 || w.securityAck {
		t.Fatalf("after step 1: dialog=%q step=%d ack=%v", w.securityDialog, w.securityApplyStep, w.securityAck)
	}
	if w.unlockChoice != "5" || w.readOnlyUntil.IsZero() || !w.productionUntil.IsZero() {
		t.Fatalf("step 1 = choice %q readOnly %v production %v", w.unlockChoice, w.readOnlyUntil, w.productionUntil)
	}
	if w.productionTimer == nil {
		t.Fatal("temporary unlock did not schedule a countdown refresh")
	}
	w.securityAck = true
	w.act(hitDatabaseWindowSecurityApplyConfirm)
	if w.securityDialog != "" || w.securityApplyStep != 0 {
		t.Fatalf("after step 2: dialog=%q step=%d", w.securityDialog, w.securityApplyStep)
	}
	if !w.databaseWritesAllowed(time.Now()) {
		t.Fatal("two-step apply did not allow writes")
	}
	w.lockWrites()
}

func TestDatabaseCatalogRowTogglesGateOffWithConfirmation(t *testing.T) {
	state := newTestState(t, testOptions(t))
	w, _, _ := databaseSecurityFixture(t, state, dbclient.MySQL)
	w.profile.ID = "catalog_toggle"
	w.profile.ProductionProtection = true
	w.profile.ReadOnly = true
	state.database.profiles = []databaseProfile{w.profile}
	state.database.windows = append(state.database.windows, w)
	state.activeSection = sectionDatabases
	// 只读开关关闭 → 确认弹窗；确认后 profile 与窗口同步关闭。
	state.toggleCatalogSecurity(hitDatabaseCatalogReadOnly.At(0))
	if state.modal != modalDatabaseSecurity {
		t.Fatalf("modal = %v, want modalDatabaseSecurity", state.modal)
	}
	if state.database.gateConfirm.pending.profileID != "catalog_toggle" || state.database.gateConfirm.pending.kind != "readonly" {
		t.Fatalf("pending toggle = %+v", state.database.gateConfirm.pending)
	}
	if w.profile.ReadOnly != true {
		t.Fatal("the confirmation dialog must not change the profile before accepting")
	}
	state.database.gateConfirm.ack = true
	state.clickDatabaseLibrary(hitDatabaseSecurityAccept)
	if w.profile.ReadOnly {
		t.Fatal("accepting the dialog did not turn read-only off")
	}
	if profile, ok := state.databaseProfileByID("catalog_toggle"); ok && profile.ReadOnly {
		t.Fatal("the read-only change was not persisted")
	}
	if state.modal != modalNone {
		t.Fatalf("modal = %v after accept", state.modal)
	}
	// 开启方向即时生效，不需要确认。
	state.toggleCatalogSecurity(hitDatabaseCatalogReadOnly.At(0))
	if !w.profile.ReadOnly || state.modal != modalNone {
		t.Fatalf("turning read-only on should apply at once: ro=%v modal=%v", w.profile.ReadOnly, state.modal)
	}
	// 生产保护关闭走同样的确认路径。
	state.toggleCatalogSecurity(hitDatabaseCatalogProduction.At(0))
	if state.database.gateConfirm.pending.kind != "production" {
		t.Fatalf("pending toggle = %+v", state.database.gateConfirm.pending)
	}
	state.database.gateConfirm.ack = true
	state.clickDatabaseLibrary(hitDatabaseSecurityAccept)
	if w.profile.ProductionProtection {
		t.Fatal("accepting the dialog did not turn production protection off")
	}
}

func canvasTexts(canvas *gfx.Canvas) []string {
	texts := make([]string, 0, len(canvas.Texts()))
	for _, text := range canvas.Texts() {
		texts = append(texts, text.Value)
	}
	return texts
}

func TestClosedDatabaseCategoryExcludesProfilesAndPasswords(t *testing.T) {
	scope := newSyncScope([]syncCategory{syncCategoryDatabases})
	if scope.allowsRecord(kindDatabaseProfile) {
		t.Fatal("closed database category still exchanges database profiles")
	}
	if scope.allowsSecret(databaseSecretName("database_test")) {
		t.Fatal("closed database category still exchanges database passwords")
	}
}
