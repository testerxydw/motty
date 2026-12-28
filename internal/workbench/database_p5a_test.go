package workbench

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"motty/internal/configstore"
	"motty/internal/dbclient"
	"motty/internal/i18n"
	"motty/internal/vault"

	"github.com/vivaui/viva/text"
)

// P5a 切片（能力注册表、地址/端口分离、保存协调器、测试连接状态机、epoch 31）
// 的 headless 测试。凭据一律使用临时值，绝不触碰真实配置。

var p5aMessages = i18n.For(i18n.English).Database

func p5aOptions(t testing.TB, keys *memKeys) Options {
	options := testOptions(t)
	options.Keystore = keys // never the real keychain
	return options
}

// p5aPostQueue stands in for Options.Post. The real Post hands the callback to
// the UI thread; running it on the test-connection goroutine instead would let
// the race detector see one form from two goroutines at once, which the product
// never does. The queue therefore only records the callback and lets the test
// goroutine — the one that plays the UI thread here — run it.
type p5aPostQueue struct {
	mu      sync.Mutex
	pending []func()
	arrived chan struct{}
}

func p5aSyncPost(state *State) *p5aPostQueue {
	queue := &p5aPostQueue{arrived: make(chan struct{}, 8)}
	state.options.Post = func(callback func()) {
		queue.mu.Lock()
		queue.pending = append(queue.pending, callback)
		queue.mu.Unlock()
		queue.arrived <- struct{}{}
	}
	return queue
}

// p5aWaitPosted waits for the next posted callback and runs it on the calling
// goroutine, exactly as the UI thread would.
func p5aWaitPosted(t *testing.T, queue *p5aPostQueue) {
	t.Helper()
	select {
	case <-queue.arrived:
	case <-time.After(10 * time.Second):
		t.Fatal("the test connection result never reached the form")
	}
	queue.mu.Lock()
	callback := queue.pending[0]
	queue.pending = queue.pending[1:]
	queue.mu.Unlock()
	callback()
}

func p5aOpenProbeDialog(t *testing.T, state *State) {
	t.Helper()
	state.activeSection = sectionDatabases
	state.Click(hitDatabaseAdd)
	if state.modal != modalDatabaseProfile {
		t.Fatalf("database dialog did not open: modal=%d error=%q", state.modal, state.database.form.dialogError)
	}
	typeInto(state, hitDatabaseName, "Probe")
}

// p5aClearAddressFields empties the prefilled host and port editors, so a later
// typeInto replaces the default instead of appending to it.
func p5aClearAddressFields(state *State) {
	state.database.form.address = text.Editor{}
	state.database.form.port = text.Editor{}
}

// --- 能力注册表 ---

func TestDatabaseCapabilitiesRegisterAvailableAndPlannedKinds(t *testing.T) {
	available := databaseAvailableKinds()
	if len(available) != 2 || available[0] != dbclient.MySQL || available[1] != dbclient.Redis {
		t.Fatalf("available kinds = %v, want [mysql redis]", available)
	}
	for _, capability := range databaseCapabilities {
		want := capability.Kind == dbclient.MySQL || capability.Kind == dbclient.Redis
		if databaseCapabilityAvailable(capability.Kind) != want {
			t.Fatalf("kind %s availability = %t, want %t", capability.Kind, !want, want)
		}
	}
	if got := databaseCapabilityFor(dbclient.MySQL).DefaultPort; got != 3306 {
		t.Fatalf("MySQL default port = %d, want 3306", got)
	}
	if got := databaseCapabilityFor(dbclient.Redis).DefaultPort; got != 6379 {
		t.Fatalf("Redis default port = %d, want 6379", got)
	}
	// 未知类型回落到 MySQL 端口而不是崩溃。
	if got := databaseCapabilityFor("unknown").DefaultPort; got != 3306 {
		t.Fatalf("unknown kind default port = %d, want 3306", got)
	}
}

// --- 草稿规范化 ---

func TestDatabaseDraftNormalizationSplitsAndValidatesAddresses(t *testing.T) {
	cases := []struct {
		name        string
		kind        dbclient.Kind
		host        string
		port        uint16
		database    string
		user        string
		wantAddress string
		wantProblem string
	}{
		{"ipv4 with custom port", dbclient.MySQL, "db.example.com", 3307, "", "ops", "db.example.com:3307", ""},
		{"compat host:port input", dbclient.MySQL, "db.example.com:13306", 0, "", "ops", "db.example.com:13306", ""},
		{"embedded port wins over port field", dbclient.MySQL, "db.example.com:13306", 3306, "", "ops", "db.example.com:13306", ""},
		{"bare ipv6 gains brackets", dbclient.MySQL, "::1", 0, "", "ops", "[::1]:3306", ""},
		{"bracketed ipv6 keeps port", dbclient.MySQL, "[::1]", 6379, "", "ops", "[::1]:6379", ""},
		{"empty port falls back to default", dbclient.Redis, "cache.example.com", 0, "", "ops", "cache.example.com:6379", ""},
		{"empty host", dbclient.MySQL, "", 0, "", "ops", "", p5aMessages.ErrorHost},
		{"space in host", dbclient.MySQL, "bad host", 0, "", "ops", "", p5aMessages.ErrorHost},
		{"label with leading dash", dbclient.MySQL, "-bad.example.com", 0, "", "ops", "", p5aMessages.ErrorHost},
		{"embedded port zero", dbclient.MySQL, "db.example.com:0", 0, "", "ops", "", p5aMessages.ErrorHost},
		{"planned kind refused", databaseKindPostgreSQL, "db.example.com", 5432, "", "ops", "",
			fmt.Sprintf(p5aMessages.ErrorKindPlanned, "POSTGRESQL")},
		{"redis negative index", dbclient.Redis, "127.0.0.1", 0, "-1", "ops", "", p5aMessages.ErrorRedisDatabase},
		{"redis index beyond 15 stays local-valid", dbclient.Redis, "127.0.0.1", 0, "16", "ops", "127.0.0.1:6379", ""},
		{"overlong username", dbclient.MySQL, "db.example.com", 0, "", strings.Repeat("u", 256), "", p5aMessages.ErrorLogin},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			draft := databaseDefaultDraft(test.kind)
			draft.Host, draft.Port, draft.Profile.Database = test.host, test.port, test.database
			draft.Profile.Username = test.user
			problem := normalizeDatabaseDraft(&draft, p5aMessages)
			if problem != test.wantProblem {
				t.Fatalf("normalize problem = %q, want %q", problem, test.wantProblem)
			}
			if test.wantProblem != "" {
				return
			}
			profile := draft.Profile
			if profile.Address != test.wantAddress {
				t.Fatalf("address = %q, want %q", profile.Address, test.wantAddress)
			}
			if profile.Host == "" || profile.Port == 0 {
				t.Fatalf("split host/port missing: host=%q port=%d", profile.Host, profile.Port)
			}
			if rebuilt := databaseAddressFor(profile.Host, profile.Port); rebuilt != profile.Address {
				t.Fatalf("address %q is not derived from host %q port %d", profile.Address, profile.Host, profile.Port)
			}
			if profile.Kind != test.kind {
				t.Fatalf("kind = %s, want %s", profile.Kind, test.kind)
			}
		})
	}
}

func TestDatabaseDraftMigratesLegacyHostIDToJumpHost(t *testing.T) {
	legacy := databaseProfile{
		ID: "database_legacy", Name: "Legacy", Kind: dbclient.MySQL,
		Address: "legacy.example.com:13306", HostID: "host_b",
	}
	draft := databaseDefaultDraft(dbclient.MySQL)
	draft.Editing = true
	draft.Profile = legacy
	draft.Host, draft.Port = "legacy.example.com", 13306
	if problem := normalizeDatabaseDraft(&draft, p5aMessages); problem != "" {
		t.Fatalf("normalize problem = %q", problem)
	}
	if draft.Profile.JumpHostID != "host_b" || draft.Profile.HostID != "host_b" {
		t.Fatalf("legacy host_id did not migrate: jump=%q host=%q", draft.Profile.JumpHostID, draft.Profile.HostID)
	}
}

func TestDatabaseAddressHelpersAgreeWithEachOther(t *testing.T) {
	valid := []string{"127.0.0.1:3306", "[::1]:6379", "db.example.com:13306"}
	for _, address := range valid {
		if !validDatabaseAddress(address) {
			t.Fatalf("%q should be valid", address)
		}
		host, port, ok := databaseSplitAddress(address)
		if !ok || databaseAddressFor(host, port) != address {
			t.Fatalf("split of %q = %q, %d, %v", address, host, port, ok)
		}
	}
	invalid := []string{"", "127.0.0.1", "db.example.com:", "::1:3306", "host:70000", "host:0", "[::1]"}
	for _, address := range invalid {
		if validDatabaseAddress(address) {
			t.Fatalf("%q should be invalid", address)
		}
	}
}

// --- epoch 31 持久化 ---

func TestDatabaseProfileP5aFieldsSurviveTheStore(t *testing.T) {
	want := richDatabaseState()
	want.DatabaseProfiles[0].Host = "db.example.com"
	want.DatabaseProfiles[0].Port = 3306
	want.DatabaseProfiles[0].JumpHostID = "host_b"
	want.DatabaseProfiles[0].Groups = []string{"prod"}
	want.DatabaseProfiles[0].Tags = []string{"primary"}
	want.DatabaseProfiles[0].Color = "#2563eb"
	want.DatabaseProfiles[0].IconStyle = "bolt"
	want.DatabaseProfiles[0].Favorite = true
	want.DatabaseProfiles[0].LastOpenedAt = 1764500000

	path := filepath.Join(t.TempDir(), "config.db")
	if err := saveState(path, want); err != nil {
		t.Fatal(err)
	}
	got, report, err := loadState(path)
	if err != nil || report.outcome != loadOK {
		t.Fatalf("%+v, %v", report, err)
	}
	if jsonOf(t, got) != jsonOf(t, want) {
		t.Fatalf("the p5a profile fields changed on the way through the store:\n got %s\nwant %s", jsonOf(t, got), jsonOf(t, want))
	}
	store, err := configstore.Open(path, configFormat)
	if err != nil {
		t.Fatal(err)
	}
	records, recordsErr := store.Records()
	closeErr := store.Close()
	if err := errors.Join(recordsErr, closeErr); err != nil {
		t.Fatal(err)
	}
	for _, record := range records {
		if record.Kind != kindDatabaseProfile || record.ID != "database_mysql" {
			continue
		}
		payload := string(record.Payload)
		if !strings.Contains(payload, `"jump_host_id"`) || !strings.Contains(payload, `"groups"`) {
			t.Fatalf("profile record lost the p5a keys: %s", payload)
		}
		if strings.Contains(payload, `"password"`) {
			t.Fatalf("profile record persisted a password: %s", payload)
		}
	}
}

func TestDatabaseProfilesDecodeLegacyAndSplitEntries(t *testing.T) {
	got := decodeDatabaseProfiles([]savedDatabaseProfile{
		{ID: "database_legacy", Name: "Legacy", Kind: "mysql", Address: "legacy.example.com:13306", HostID: "host_b"},
		{ID: "database_split", Name: "Split", Kind: "mysql", Host: "split.example.com", Port: 23306, JumpHostID: "host_c"},
		{ID: "database_missing_port", Name: "Half", Kind: "mysql", Host: "split.example.com", Port: 0, Address: "split.example.com:23306"},
	})
	if len(got) != 3 {
		t.Fatalf("decoded profiles = %+v", got)
	}
	if got[0].Host != "" || got[0].Port != 0 || got[0].Address != "legacy.example.com:13306" || got[0].HostID != "host_b" {
		t.Fatalf("legacy entry decoded = %+v", got[0])
	}
	if got[1].Address != "split.example.com:23306" || got[1].Host != "split.example.com" || got[1].Port != 23306 {
		t.Fatalf("split entry decoded = %+v", got[1])
	}
	if got[1].JumpHostID != "host_c" || got[1].HostID != "host_c" {
		t.Fatalf("jump host reference = %q/%q, want host_c/host_c", got[1].JumpHostID, got[1].HostID)
	}
	if got[2].Host != "" || got[2].Port != 0 || got[2].Address != "split.example.com:23306" {
		t.Fatalf("half-migrated entry decoded = %+v", got[2])
	}
}

func TestDatabaseProfilesUpgradeFromThePreviousFormat(t *testing.T) {
	options := testOptions(t)
	if err := os.Remove(options.StatePath); err != nil {
		t.Fatal(err)
	}
	legacy := savedState{DatabaseProfiles: []savedDatabaseProfile{
		{ID: "database_legacy", Name: "Legacy", Kind: "mysql", Address: "legacy.example.com:13306", Database: "app"},
	}}
	entries, local, _, err := splitState(legacy, newConfigBase(), nil)
	if err != nil {
		t.Fatal(err)
	}
	store, err := configstore.Open(options.StatePath, configFormat-1)
	if err != nil {
		t.Fatal(err)
	}
	_, err = store.Commit(configstore.Change{Put: entries, Local: map[string][]byte{localKey: local}})
	closeErr := store.Close()
	if err := errors.Join(err, closeErr); err != nil {
		t.Fatal(err)
	}

	state := newTestState(t, options)
	if len(state.database.profiles) != 1 || state.database.profiles[0].Address != "legacy.example.com:13306" {
		t.Fatalf("profiles after opening the previous format = %+v", state.database.profiles)
	}
	if err := state.saveWithResult(); err != nil {
		t.Fatal(err)
	}
	again := newTestState(t, options)
	if len(again.database.profiles) != 1 || again.database.profiles[0].ID != "database_legacy" {
		t.Fatalf("profiles after the upgrade restart = %+v", again.database.profiles)
	}
	// 升级后的文件必须挡住旧 writer（FN-24）。
	if _, _, err := configstore.ReadOnly(options.StatePath, configFormat-1); !errors.Is(err, configstore.ErrTooNew) {
		t.Fatalf("an older writer could open the upgraded file: %v", err)
	}
}

// --- 保存协调器 ---

func TestDatabaseSaveCoordinatorSavesSplitHostPortAndSecret(t *testing.T) {
	state := newTestState(t, p5aOptions(t, &memKeys{}))
	state.activeSection = sectionDatabases
	state.Click(hitDatabaseAdd)
	p5aClearAddressFields(state)
	typeInto(state, hitDatabaseName, "P5A Probe")
	typeInto(state, hitDatabaseAddress, "db.example.com")
	typeInto(state, hitDatabasePort, "3307")
	typeInto(state, hitDatabasePassword, "probe-secret")
	state.Click(hitDatabaseSubmit)
	if state.modal != modalNone {
		t.Fatalf("save failed: %q", state.database.form.dialogError)
	}
	profile, ok := state.databaseProfileByID(state.database.library.selected)
	if !ok {
		t.Fatal("the saved profile is not selected")
	}
	if profile.Host != "db.example.com" || profile.Port != 3307 || profile.Address != "db.example.com:3307" {
		t.Fatalf("saved profile = %+v", profile)
	}
	if value, found := vaultValue(t, state, databaseSecretName(profile.ID)); !found || value != "probe-secret" {
		t.Fatalf("vault secret = %q, %v", value, found)
	}
	saved := state.lastSaved()
	if !slices.ContainsFunc(saved.DatabaseProfiles, func(entry savedDatabaseProfile) bool {
		return entry.ID == profile.ID && entry.Port == 3307
	}) {
		t.Fatalf("the saved snapshot lost the profile: %+v", saved.DatabaseProfiles)
	}
	if state.database.form.password.String() != "" {
		t.Fatal("the password editor was not cleared after saving")
	}
}

func TestDatabaseSaveCoordinatorRollsBackWhenTheVaultFails(t *testing.T) {
	state := newTestState(t, p5aOptions(t, &memKeys{}))
	state.activeSection = sectionDatabases
	keeper := addDatabaseProfile(t, state, "Keeper", "keeper-secret")

	// 让凭据写入在 commit 之前失败：换一个还没解开过密钥的 vault，它的密钥库
	// 不可用，ApplyWithCommit 在写文件之前就报错，因此 commit 没跑、新书签
	// 根本没入列。用目录权限做不到这件事——Windows 上 chmod 是空操作，测试会
	// 假绿，所以这里改用不可用的密钥库注入失败。
	healthy := state.secrets.vault
	broken, err := vault.Open(filepath.Join(t.TempDir(), "vault.json"), &memKeys{unavailable: true})
	if err != nil {
		t.Fatal(err)
	}
	state.Click(hitDatabaseAdd)
	typeInto(state, hitDatabaseName, "Ephemeral")
	typeInto(state, hitDatabasePassword, "probe-secret")
	state.secrets.vault = broken
	state.Click(hitDatabaseSubmit)
	state.secrets.vault = healthy

	if state.modal != modalDatabaseProfile {
		t.Fatalf("a failed save closed the dialog: modal=%d", state.modal)
	}
	if !strings.HasPrefix(state.database.form.dialogError, "Could not save the connection:") {
		t.Fatalf("dialog error = %q", state.database.form.dialogError)
	}
	// 回滚不得波及既有书签：vault 在 commit 之前失败时没有新 profile 入列。
	if !slices.ContainsFunc(state.database.profiles, func(entry databaseProfile) bool {
		return entry.ID == keeper.ID
	}) {
		t.Fatalf("the failed new-profile save removed an unrelated profile: %+v", state.database.profiles)
	}
	if slices.ContainsFunc(state.database.profiles, func(entry databaseProfile) bool {
		return entry.Name == "Ephemeral"
	}) {
		t.Fatalf("the failed profile stayed in the list: %+v", state.database.profiles)
	}
	if state.database.library.selected != keeper.ID {
		t.Fatalf("selection = %q, want %q", state.database.library.selected, keeper.ID)
	}
	// 草稿保留，用户不必重填。
	if state.database.form.name.String() != "Ephemeral" {
		t.Fatalf("draft name = %q, want Ephemeral", state.database.form.name.String())
	}
	if value, found := vaultValue(t, state, databaseSecretName(keeper.ID)); !found || value != "keeper-secret" {
		t.Fatalf("keeper secret = %q, %v", value, found)
	}
}

func TestDatabaseSaveCoordinatorRollsBackWhenTheStoreFails(t *testing.T) {
	state := newTestState(t, p5aOptions(t, &memKeys{}))
	profile := addDatabaseProfile(t, state, "Compensation", "compensation-secret")

	state.Click(hitDatabaseEditList.At(0))
	typeInto(state, hitDatabaseName, "Renamed")
	typeInto(state, hitDatabasePassword, "replacement-secret")
	state.pauseSave = 1
	state.Click(hitDatabaseSubmit)

	if state.modal != modalDatabaseProfile {
		t.Fatalf("a failed save closed the dialog: modal=%d", state.modal)
	}
	if !strings.HasPrefix(state.database.form.dialogError, "Could not save the connection:") {
		t.Fatalf("dialog error = %q", state.database.form.dialogError)
	}
	updated, ok := state.databaseProfileByID(profile.ID)
	if !ok || updated.Name != "Compensation" {
		t.Fatalf("profile after failed save = %+v, %v", updated, ok)
	}
	if state.database.library.selected != profile.ID {
		t.Fatalf("selection = %q, want %q", state.database.library.selected, profile.ID)
	}
	// commit 失败后 vault 必须补偿回旧密文。
	if value, found := vaultValue(t, state, databaseSecretName(profile.ID)); !found || value != "compensation-secret" {
		t.Fatalf("vault secret after failed commit = %q, %v", value, found)
	}
	state.pauseSave = 0
}

func TestDatabaseSaveCoordinatorRemovesThePasswordWhenAsked(t *testing.T) {
	state := newTestState(t, p5aOptions(t, &memKeys{}))
	profile := addDatabaseProfile(t, state, "Removal", "removal-secret")

	state.Click(hitDatabaseEditList.At(0))
	state.clickDatabaseLibrary(hitDatabaseRemovePassword)
	state.Click(hitDatabaseSubmit)
	if state.modal != modalNone {
		t.Fatalf("save failed: %q", state.database.form.dialogError)
	}
	if _, found := vaultValue(t, state, databaseSecretName(profile.ID)); found {
		t.Fatal("the saved password stayed in the vault after the removal request")
	}
	if _, ok := state.databaseProfileByID(profile.ID); !ok {
		t.Fatal("the profile itself was removed")
	}
}

// --- 测试连接状态机 ---

func TestDatabaseTestConnectionReportsSuccessAndNeverEchoesSecrets(t *testing.T) {
	state := newTestState(t, testOptions(t))
	posted := p5aSyncPost(state)
	p5aOpenProbeDialog(t, state)
	p5aClearAddressFields(state)
	typeInto(state, hitDatabaseAddress, "probe.example.com")
	typeInto(state, hitDatabasePassword, "probe-secret")

	client := &fakeDatabaseClient{kind: dbclient.MySQL}
	originalConnect := connectDatabaseClient
	connectDatabaseClient = func(context.Context, dbclient.Config) (databaseClient, error) { return client, nil }
	t.Cleanup(func() { connectDatabaseClient = originalConnect })

	state.clickDatabaseLibrary(hitDatabaseTestConnection)
	p5aWaitPosted(t, posted)

	form := &state.database.form
	if form.testResult.Status != databaseTestSucceeded {
		t.Fatalf("test status = %d (%q), want succeeded", form.testResult.Status, form.testResult.Message)
	}
	if form.testing || form.testSession != nil {
		t.Fatalf("the session did not finish: testing=%t session=%v", form.testing, form.testSession)
	}
	if !strings.Contains(form.testResult.Message, "reachable") {
		t.Fatalf("success message = %q", form.testResult.Message)
	}
	if strings.Contains(form.testResult.Message, "probe-secret") || strings.Contains(form.testResult.Message, "probe.example.com") {
		t.Fatalf("the result message leaks credentials: %q", form.testResult.Message)
	}
	if !client.closed {
		t.Fatal("the probe client was not closed")
	}
}

func TestDatabaseTestConnectionClassifiesTimeoutAsFailure(t *testing.T) {
	state := newTestState(t, testOptions(t))
	posted := p5aSyncPost(state)
	p5aOpenProbeDialog(t, state)

	originalConnect := connectDatabaseClient
	connectDatabaseClient = func(context.Context, dbclient.Config) (databaseClient, error) {
		return nil, context.DeadlineExceeded
	}
	t.Cleanup(func() { connectDatabaseClient = originalConnect })

	state.clickDatabaseLibrary(hitDatabaseTestConnection)
	p5aWaitPosted(t, posted)

	form := &state.database.form
	if form.testResult.Status != databaseTestFailed || form.testResult.Message != p5aMessages.TestTimeout {
		t.Fatalf("timeout result = %+v, want failed with %q", form.testResult, p5aMessages.TestTimeout)
	}
}

func TestDatabaseTestConnectionCancelIsIdempotent(t *testing.T) {
	state := newTestState(t, testOptions(t))
	posted := p5aSyncPost(state)
	p5aOpenProbeDialog(t, state)

	originalConnect := connectDatabaseClient
	connectDatabaseClient = func(ctx context.Context, _ dbclient.Config) (databaseClient, error) {
		<-ctx.Done()
		return nil, ctx.Err()
	}
	t.Cleanup(func() { connectDatabaseClient = originalConnect })

	state.clickDatabaseLibrary(hitDatabaseTestConnection)
	state.cancelDatabaseTest()
	form := &state.database.form
	if form.testing || form.testSession != nil || form.testResult.Status != databaseTestCanceled {
		t.Fatalf("after cancel: %+v", form.testResult)
	}
	state.cancelDatabaseTest() // 二次取消必须是无操作。
	if form.testResult.Status != databaseTestCanceled {
		t.Fatalf("second cancel changed the result: %+v", form.testResult)
	}
	p5aWaitPosted(t, posted) // 旧 goroutine 收尾，结果必须仍是已取消。
	if form.testResult.Status != databaseTestCanceled {
		t.Fatalf("late goroutine overwrote the cancel: %+v", form.testResult)
	}
}

func TestDatabaseTestConnectionMarksChangedDraftStale(t *testing.T) {
	state := newTestState(t, testOptions(t))
	posted := p5aSyncPost(state)
	p5aOpenProbeDialog(t, state)

	gate := make(chan struct{})
	originalConnect := connectDatabaseClient
	connectDatabaseClient = func(context.Context, dbclient.Config) (databaseClient, error) {
		<-gate
		return &fakeDatabaseClient{kind: dbclient.MySQL}, nil
	}
	t.Cleanup(func() { connectDatabaseClient = originalConnect })

	state.clickDatabaseLibrary(hitDatabaseTestConnection)
	typeInto(state, hitDatabaseName, "Renamed") // 指纹随草稿变化。
	close(gate)
	p5aWaitPosted(t, posted)

	form := &state.database.form
	if form.testResult.Status != databaseTestStale || form.testResult.Message != p5aMessages.TestStale {
		t.Fatalf("stale result = %+v, want stale with %q", form.testResult, p5aMessages.TestStale)
	}
	if form.testing || form.testSession != nil {
		t.Fatal("the stale session did not finish")
	}
}

func TestDatabaseTestConnectionDiscardsResultsFromOlderSerials(t *testing.T) {
	state := newTestState(t, testOptions(t))
	posted := p5aSyncPost(state)
	p5aOpenProbeDialog(t, state)

	var calls atomic.Int32
	gate := make(chan struct{})
	originalConnect := connectDatabaseClient
	connectDatabaseClient = func(ctx context.Context, _ dbclient.Config) (databaseClient, error) {
		if calls.Add(1) == 1 {
			<-gate // 第一次连接停在半路，等第二次完成后再收尾。
			<-ctx.Done()
			return nil, ctx.Err()
		}
		return &fakeDatabaseClient{kind: dbclient.MySQL}, nil
	}
	t.Cleanup(func() { connectDatabaseClient = originalConnect })

	state.clickDatabaseLibrary(hitDatabaseTestConnection) // serial 1，挂起。
	state.cancelDatabaseTest()
	state.clickDatabaseLibrary(hitDatabaseTestConnection) // serial 2，立即成功。
	p5aWaitPosted(t, posted)
	close(gate) // 放行旧连接，其结果必须因代次不符被丢弃。
	p5aWaitPosted(t, posted)

	form := &state.database.form
	if form.testResult.Status != databaseTestSucceeded {
		t.Fatalf("final status = %d (%q), want succeeded from serial 2", form.testResult.Status, form.testResult.Message)
	}
	if form.testSerial != 2 {
		t.Fatalf("test serial = %d, want 2", form.testSerial)
	}
}

func TestDatabaseTestErrorClassificationHidesCredentials(t *testing.T) {
	cases := []struct {
		name string
		err  error
		want string
	}{
		{"canceled", context.Canceled, p5aMessages.TestCanceled},
		{"deadline", context.DeadlineExceeded, p5aMessages.TestTimeout},
		{"network", errors.New("dial tcp 10.0.0.1:3306: connect: connection refused"), p5aMessages.TestErrorNetwork},
		{"auth", errors.New("ERROR 1045 (28000): Access denied for user 'ops' (using password: YES)"), p5aMessages.TestErrorAuth},
		{"tls", errors.New("x509: certificate signed by unknown authority"), p5aMessages.TestErrorTLS},
		{"ssh", errors.New("ssh: handshake failed: host key mismatch"), p5aMessages.TestErrorSSH},
		{"database", errors.New("Redis ERR DB index is out of range"), p5aMessages.TestErrorDatabase},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			got := databaseTestErrorText(test.err, p5aMessages)
			if got != test.want {
				t.Fatalf("classification of %v = %q, want %q", test.err, got, test.want)
			}
			if strings.Contains(got, test.err.Error()) {
				t.Fatalf("the classification echoes the raw error: %q", got)
			}
		})
	}
	if got := databaseTestErrorText(errors.New("sup3r-secret failure"), p5aMessages); strings.Contains(got, "sup3r-secret") {
		t.Fatalf("unknown errors leak their text: %q", got)
	}
}

// --- 编辑保存必须原地替换，不能追加 ---

// TestDatabaseEditSaveKeepsIdentity guards the identity handover from the form
// to the draft: a rename must replace the bookmark in place. When the draft
// loses the profile ID the save appends a second bookmark, the duplicate check
// then compares the new row against the untouched one, and the tab closer is
// handed an ID no window ever had.
func TestDatabaseEditSaveKeepsIdentityAndClosesItsTabs(t *testing.T) {
	state := newTestState(t, p5aOptions(t, &memKeys{}))
	profile := addDatabaseProfile(t, state, "Original", "original-secret")
	originalID := profile.ID
	before := len(state.database.profiles)

	databaseTabFixture(t, state, 7, originalID, "")
	if got := state.databaseOpenTabCountForProfile(originalID); got != 1 {
		t.Fatalf("tab fixtures = %d, want 1", got)
	}

	state.Click(hitDatabaseEditList.At(0))
	if state.database.form.editing != originalID {
		t.Fatalf("the edit dialog opened for %q, want %q", state.database.form.editing, originalID)
	}
	state.database.form.name = text.Editor{} // 替换名称，而不是追加字符。
	typeInto(state, hitDatabaseName, "Renamed")
	state.Click(hitDatabaseSubmit)
	if state.modal != modalNone {
		t.Fatalf("rename failed: %q", state.database.form.dialogError)
	}

	if got := len(state.database.profiles); got != before {
		t.Fatalf("profiles = %d after a rename, want %d: the edit was saved as a new bookmark", got, before)
	}
	if state.database.profiles[0].ID != originalID {
		t.Fatalf("bookmark order changed: %q at index 0, want %q", state.database.profiles[0].ID, originalID)
	}
	renamed, ok := state.databaseProfileByID(originalID)
	if !ok {
		t.Fatal("the edited bookmark lost its id")
	}
	if renamed.Name != "Renamed" {
		t.Fatalf("bookmark name = %q, want %q", renamed.Name, "Renamed")
	}
	if got := state.databaseOpenTabCountForProfile(originalID); got != 0 {
		t.Fatalf("tabs for the edited bookmark = %d, want 0: the old tab outlived its connection", got)
	}

	names, err := state.secrets.vault.Names()
	if err != nil {
		t.Fatal(err)
	}
	secrets := 0
	for _, name := range names {
		if strings.HasPrefix(name, "database:") {
			secrets++
		}
	}
	if secrets != 1 {
		t.Fatalf("vault holds %d database secrets (%v), want 1: an orphan secret was written for a fresh id", secrets, names)
	}
	if _, found := vaultValue(t, state, databaseSecretName(originalID)); !found {
		t.Fatal("the password left the bookmark that was edited")
	}
}

// --- 4b64725c 回归：一次点击只派发一次 ---

// TestDatabaseTestButtonDispatchesOncePerClick pins the toggle semantics of the
// footer test button. Dispatching one click twice starts and immediately
// cancels a test: the button never reads "取消测试", no connection is dialled and
// the result line keeps saying the test was canceled, which is what the deb
// acceptance run observed as a dead button.
//
// The gate below holds connectDatabaseClient, not startDatabaseTest: the start
// path waits for a "started" signal that runDatabaseTest closes before it
// dials. Keep that order — signalling after the dial would deadlock this test
// instead of failing it.
func TestDatabaseTestButtonDispatchesOncePerClick(t *testing.T) {
	options := testOptions(t)
	repaints := 0
	options.Invalidate = func() { repaints++ }
	state := newTestState(t, options)
	posted := p5aSyncPost(state)
	p5aOpenProbeDialog(t, state)

	gate := make(chan struct{})
	released := false
	releaseGate := func() {
		if !released {
			released = true
			close(gate)
		}
	}
	originalConnect := connectDatabaseClient
	connectDatabaseClient = func(ctx context.Context, _ dbclient.Config) (databaseClient, error) {
		select {
		case <-gate:
			return &fakeDatabaseClient{kind: dbclient.MySQL}, nil
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	t.Cleanup(func() {
		connectDatabaseClient = originalConnect
		releaseGate()
	})

	form := &state.database.form
	repaintsBeforeClick := repaints
	state.clickDatabaseLibrary(hitDatabaseTestConnection)
	if !form.testing || form.testSession == nil || form.testResult.Status != databaseTestRunning {
		t.Fatalf("first click did not start a test: testing=%t status=%d", form.testing, form.testResult.Status)
	}
	if repaints == repaintsBeforeClick {
		t.Fatal("starting a test asked for no repaint: the dialog shows a dead button")
	}

	state.clickDatabaseLibrary(hitDatabaseTestConnection)
	if form.testing || form.testSession != nil || form.testResult.Status != databaseTestCanceled {
		t.Fatalf("second click did not cancel: testing=%t status=%d", form.testing, form.testResult.Status)
	}
	p5aWaitPosted(t, posted) // 取消的这一次也要收尾，结果必须仍是已取消。

	state.clickDatabaseLibrary(hitDatabaseTestConnection)
	if !form.testing || form.testResult.Status != databaseTestRunning {
		t.Fatalf("third click did not restart the test: testing=%t status=%d", form.testing, form.testResult.Status)
	}
	releaseGate()
	for form.testing || form.testResult.Status == databaseTestRunning {
		p5aWaitPosted(t, posted)
	}
	if form.testResult.Status != databaseTestSucceeded {
		t.Fatalf("restarted test result = %+v, want succeeded", form.testResult)
	}
}

// TestDatabaseTestConnectionNeedsNoBookmarkName keeps testing and saving apart:
// the name is a save-time field, so an unnamed draft must still probe.
func TestDatabaseTestConnectionNeedsNoBookmarkName(t *testing.T) {
	state := newTestState(t, testOptions(t))
	posted := p5aSyncPost(state)
	state.activeSection = sectionDatabases
	state.Click(hitDatabaseAdd)
	if state.modal != modalDatabaseProfile {
		t.Fatalf("database dialog did not open: modal=%d", state.modal)
	}

	client := &fakeDatabaseClient{kind: dbclient.MySQL}
	originalConnect := connectDatabaseClient
	connectDatabaseClient = func(context.Context, dbclient.Config) (databaseClient, error) { return client, nil }
	t.Cleanup(func() { connectDatabaseClient = originalConnect })

	state.clickDatabaseLibrary(hitDatabaseTestConnection)
	p5aWaitPosted(t, posted)

	form := &state.database.form
	if form.testResult.Status != databaseTestSucceeded {
		t.Fatalf("test without a name = %+v, want succeeded", form.testResult)
	}
	if form.dialogError != "" {
		t.Fatalf("a nameless test reported %q", form.dialogError)
	}

	state.Click(hitDatabaseSubmit)
	if state.modal != modalDatabaseProfile {
		t.Fatal("saving without a name closed the dialog")
	}
	if form.dialogError != p5aMessages.ErrorName {
		t.Fatalf("save without a name reported %q, want %q", form.dialogError, p5aMessages.ErrorName)
	}
}
