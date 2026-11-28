package workbench

import (
	"context"
	"fmt"
	"net"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/components"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/keymap"
	"github.com/vivaui/viva/text"
	"github.com/vivaui/viva/ui"
	"github.com/vivaui/viva/ui/pagination"
	"motty/internal/dbclient"
	"motty/internal/sshconn"
)

const (
	databaseWindowMinWidth  = 900
	databaseWindowMinHeight = 620
	databaseResultLimit     = 1000
)

var databaseWindowPageSeq atomic.Uint32

var databaseWindowHits = tree.Feature("database-window")

var (
	hitDatabaseWindowRun            = tree.ID(databaseWindowHits, "run")
	hitDatabaseWindowCancel         = tree.ID(databaseWindowHits, "cancel")
	hitDatabaseWindowReconnect      = tree.ID(databaseWindowHits, "reconnect")
	hitDatabaseWindowClose          = tree.ID(databaseWindowHits, "close")
	hitDatabaseWindowQuery          = tree.ID(databaseWindowHits, "query")
	hitDatabaseWindowSchema         = tree.ID(databaseWindowHits, "schema")
	hitDatabaseWindowExport         = tree.ID(databaseWindowHits, "export")
	hitDatabaseWindowFavorite       = tree.ID(databaseWindowHits, "favorite")
	hitDatabaseWindowFavorites      = tree.ID(databaseWindowHits, "favorites")
	hitDatabaseWindowFavDelete      = tree.ID(databaseWindowHits, "favorite-delete")
	hitDatabaseWindowFavTitle       = tree.ID(databaseWindowHits, "favorite-title")
	hitDatabaseWindowFavSave        = tree.ID(databaseWindowHits, "favorite-save")
	hitDatabaseWindowHistoryClear   = tree.ID(databaseWindowHits, "history-clear")
	hitDatabaseWindowObject         = tree.ID(databaseWindowHits, "object")
	hitDatabaseWindowNextPage       = tree.ID(databaseWindowHits, "next-page")
	hitDatabaseWindowInspect        = tree.ID(databaseWindowHits, "inspect")
	hitDatabaseWindowStructure      = tree.ID(databaseWindowHits, "structure")
	hitDatabaseWindowEdit           = tree.ID(databaseWindowHits, "edit")
	hitDatabaseWindowDelete         = tree.ID(databaseWindowHits, "delete")
	hitDatabaseWindowImport         = tree.ID(databaseWindowHits, "import")
	hitDatabaseWindowEditFields     = tree.Feature("database-window-edit-fields")
	hitDatabaseWindowEditSave       = tree.ID(databaseWindowHits, "edit-save")
	hitDatabaseWindowRows           = tree.Sub(databaseWindowHits, tree.Name("rows"))
	hitDatabaseWindowScrollbar      = tree.ID(databaseWindowHits, "scrollbar")
	hitDatabaseWindowConfirm        = tree.ID(databaseWindowHits, "confirm")
	hitDatabaseWindowRedisPrevious  = tree.ID(databaseWindowHits, "redis-previous")
	hitDatabaseWindowRedisPushLeft  = tree.ID(databaseWindowHits, "redis-push-left")
	hitDatabaseWindowRedisPushRight = tree.ID(databaseWindowHits, "redis-push-right")
	hitDatabaseWindowRedisDelete    = tree.ID(databaseWindowHits, "redis-delete")
	hitDatabaseWindowRedisRows      = tree.Sub(databaseWindowHits, tree.Name("redis-rows"))
	hitDatabaseWindowRedisScrollbar = tree.ID(databaseWindowHits, "redis-scrollbar")
	hitDatabaseWindowBrowserRefresh = tree.ID(databaseWindowHits, "browser-refresh")
	hitDatabaseWindowBrowserFilter  = tree.ID(databaseWindowHits, "browser-filter")
	hitDatabaseWindowFilterApply    = tree.ID(databaseWindowHits, "filter-apply")
	hitDatabaseWindowFilterReset    = tree.ID(databaseWindowHits, "filter-reset")
	hitDatabaseWindowBrowserSearch  = tree.ID(databaseWindowHits, "browser-search")
	hitDatabaseWindowFilterText     = tree.ID(databaseWindowHits, "filter-text")
	hitDatabaseWindowStructureOpen  = tree.ID(databaseWindowHits, "structure-open")
	hitDatabaseWindowPageJump       = tree.ID(databaseWindowHits, "page-jump")
	hitDatabaseWindowCopyCell       = tree.ID(databaseWindowHits, "copy-cell")
)

type databaseClient interface {
	Query(context.Context, string, int) (dbclient.Result, error)
	Exec(context.Context, string) (dbclient.Result, error)
	ExecParams(context.Context, string, ...any) (dbclient.Result, error)
	Close() error
	Kind() dbclient.Kind
}

var connectDatabaseClient = func(ctx context.Context, config dbclient.Config) (databaseClient, error) {
	return dbclient.Connect(ctx, config)
}

type databaseConnectResult struct {
	mu     sync.Mutex
	client databaseClient
}

func (result *databaseConnectResult) set(client databaseClient) {
	result.mu.Lock()
	defer result.mu.Unlock()
	result.client = client
}

func (result *databaseConnectResult) claim() databaseClient {
	result.mu.Lock()
	defer result.mu.Unlock()
	client := result.client
	result.client = nil
	return client
}

func (result *databaseConnectResult) discard() {
	if client := result.claim(); client != nil {
		_ = client.Close()
	}
}

type databaseCommandRunner func(context.Context, databaseClient, dbclient.Kind, string, int) (dbclient.Result, error)

type databaseWindow struct {
	owner      *State
	profile    databaseProfile
	client     databaseClient
	connection Connection
	session    Session
	window     *app.ContentWindow
	embedded   bool
	id         uint32
	ctx        context.Context
	cancel     context.CancelFunc
	closed     bool
	connecting bool

	clientStarting bool
	generation     uint64
	commandSerial  uint64
	connectCtx     context.Context
	connectCancel  context.CancelFunc
	connectDiscard func()
	connectError   string
	query          text.Editor
	queryField     ui.Field
	favoriteName   text.Editor
	favoriteField  ui.Field
	favoriteDialog bool
	favoriteError  string
	favoriteChoice string
	exportFormat   string
	result         dbclient.Result
	resultColumns  []string
	resultError    string
	actionError    string
	running        bool
	commandCancel  context.CancelFunc
	elapsed        time.Duration
	historyChoice  string
	schemaMode     bool
	schemaKind     string
	schemaDatabase string
	redisCursor    string
	pendingQuery   string
	confirmQuery   bool
	pendingWrite   *databasePendingWrite
	editDialog     bool
	editError      string
	editRow        int
	editFields     []databaseEditField
	redisEditor    *databaseRedisEditor
	browseDatabase string
	browseTable    string
	table          ui.TableState
	columns        []components.TableColumn
	rows           databaseResultSource

	browserTab           databaseBrowserTab
	browserSidebar       ui.SplitterState
	browserPreview       ui.SplitterState
	schemaTree           ui.TreeState
	schemaRows           []databaseSchemaRow
	schemaDatabases      []string
	schemaTables         map[string][]string
	schemaExpanded       map[string]bool
	schemaLoaded         map[string]bool
	schemaLoading        bool
	schemaPending        []string
	schemaError          string
	schemaSerial         uint64
	schemaSearch         text.Editor
	schemaSearchField    ui.Field
	filterOpen           bool
	filterText           text.Editor
	filterField          ui.Field
	filterApplied        string
	pageJump             text.Editor
	pagination           pagination.State
	resultTotal          int
	browseSerial         uint64
	browseRunning        bool
	browseSortColumn     int
	browseSortDescending bool
	previewRow           int
	previewColumn        int
	structureText        string
	structureError       string

	page *ui.Page
}

type databaseResultSource struct {
	rows *[][]string
}

func (source *databaseResultSource) Len() int {
	if source == nil || source.rows == nil {
		return 0
	}
	return len(*source.rows)
}

func (source *databaseResultSource) Cell(row, column int) string {
	if source == nil || source.rows == nil || row < 0 || row >= len(*source.rows) || column < 0 || column >= len((*source.rows)[row]) {
		return ""
	}
	return (*source.rows)[row][column]
}

func (state *State) openDatabaseWindow(profile databaseProfile) {
	for _, window := range state.databaseWindows {
		if window != nil && window.embedded && !window.closed && window.profile.ID == profile.ID {
			state.activateDatabaseTab(window.id)
			return
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	w := &databaseWindow{
		owner: state, profile: profile, ctx: ctx, cancel: cancel, exportFormat: "csv", embedded: true,
		id:             databaseWindowPageSeq.Add(1),
		browserSidebar: ui.SplitterState{Pos: 224}, browserPreview: ui.SplitterState{Pos: 330},
		pagination:   pagination.State{Page: 1, PageSize: 50},
		schemaTables: make(map[string][]string), schemaExpanded: make(map[string]bool), schemaLoaded: make(map[string]bool),
		previewRow: -1, previewColumn: 0, browseSortColumn: -1,
	}
	w.initBrowserSchemaTree()
	w.queryField.Bind(&w.query)
	w.favoriteField.Bind(&w.favoriteName)
	w.schemaSearchField.Bind(&w.schemaSearch)
	w.filterField.Bind(&w.filterText)
	w.pagination.Jumper().Bind(&w.pageJump)
	w.rows.rows = &w.result.Rows
	w.syncDatabaseLibraryChoices()
	state.openDatabaseTab(w)
}

func (w *databaseWindow) pageRoot() string {
	if w.id == 0 {
		w.id = databaseWindowPageSeq.Add(1)
	}
	return fmt.Sprintf("database-window-%d", w.id)
}

func (w *databaseWindow) windowPage() *ui.Page {
	if w.page == nil {
		w.page = ui.NewPage(ui.PageConfig{Tree: &tree, Root: w.pageRoot(), Theme: &w.owner.theme, View: w.declareWindow})
	}
	return w.page
}

func (w *databaseWindow) config() app.Config {
	m, pal := w.owner.messages.Database, w.owner.pal
	base := app.Config{
		Title: fmt.Sprintf(m.WindowTitle, w.profile.Name), Icon: AppIcon(), Tree: &tree,
		Width: 1440, Height: 900, WindowMode: app.WindowCustomTitlebar, TitlebarHeight: TitlebarHeight,
		MinWidth: databaseWindowMinWidth, MinHeight: databaseWindowMinHeight,
		ClearColor: app.Color{Red: float64(pal.workspace.Red), Green: float64(pal.workspace.Green), Blue: float64(pal.workspace.Blue), Alpha: 1},
		Paint:      w.paint, OnKey: w.key, OnPointer: w.pointer, OnClosed: w.dispose, OnWake: w.wake,
		OnShortcut: w.shortcut, TextInput: w.textInput,
	}
	config := ui.Configure(w.windowPage(), base)
	config.Paint = w.paint
	config.OnScroll = w.scroll
	return config
}

func (w *databaseWindow) paint(canvas *gfx.Canvas, size gfx.Size) {
	if w.closed {
		return
	}
	w.windowPage().Paint(canvas, size)
}

func (w *databaseWindow) wake() {
	if w.closed {
		return
	}
	w.owner.pumpDatabaseConnections()
	w.owner.showNextPrompt()
	w.pumpConnection()
}

func (w *databaseWindow) invalidate() {
	if w.closed || w.owner.callbacksClosed.Load() {
		return
	}
	if w.window != nil {
		w.window.Invalidate()
	} else if invalidate := w.owner.options.Invalidate; invalidate != nil {
		invalidate()
	}
}

func (w *databaseWindow) connect() {
	if w.closed || w.connecting {
		return
	}
	w.invalidateConnectAttempt()
	w.cancelCommand()
	if w.client != nil {
		_ = w.client.Close()
		w.client = nil
	}
	if w.connection != nil {
		w.connection.Cancel()
		w.connection = nil
	}
	if w.session.ID != 0 && w.owner.modalSession == w.session.ID {
		w.owner.closeModal()
	}
	w.result, w.resultColumns, w.resultError = dbclient.Result{}, nil, ""
	w.schemaMode, w.schemaKind, w.schemaDatabase, w.redisCursor = false, "", "", ""
	w.schemaLoading, w.schemaError, w.structureText, w.structureError = false, "", "", ""
	w.schemaPending = nil
	w.schemaDatabases = nil
	w.schemaTables = make(map[string][]string)
	w.schemaExpanded = make(map[string]bool)
	w.schemaLoaded = make(map[string]bool)
	w.rebuildBrowserSchemaRows()
	w.editDialog, w.redisEditor = false, nil
	w.browseDatabase, w.browseTable = "", ""
	w.connecting, w.connectError, w.clientStarting = true, "", false
	attemptCtx, attemptCancel := context.WithCancel(w.ctx)
	w.connectCtx, w.connectCancel = attemptCtx, attemptCancel
	if w.profile.HostID == "" {
		w.startDatabaseClient(w.generation, nil, attemptCtx)
		return
	}
	host, ok := w.owner.hostByCatalogID(w.profile.HostID)
	if !ok || !host.isSSH() || host.mosh() {
		w.finishConnectAttempt()
		w.connecting, w.connectError = false, w.owner.messages.History.StatusNotConnected
		w.invalidate()
		return
	}
	source := Session{ID: w.owner.nextSessionID, HostID: host.ID, Title: host.Label, Address: w.owner.sessionAddress(host), host: host, phase: sshconn.PhaseConnecting}
	w.owner.nextSessionID++
	w.session = source
	s := &w.session
	s.attempt, s.questions, s.role = 0, nil, sshconn.EndpointTarget
	s.endpoint = sshconn.Endpoint{Host: host.Address, Port: host.Port, User: w.owner.login(host)}
	s.freezeDialedSSHPolicy(host)
	config, valid := w.owner.sshConfigFor(s, host)
	config.PrimaryShell = false
	config.NoProbes = true
	if !valid {
		w.finishConnectAttempt()
		w.connecting, w.connectError = false, w.owner.status
		w.invalidate()
		return
	}
	if w.owner.shareConnections == shareConnectionsOn {
		w.connection, _ = w.owner.shareFrom(s, host)
	}
	if w.connection == nil {
		w.connection = w.owner.options.Dial(config)
	}
	w.session.conn = w.connection
	if s.relay != nil {
		s.relay.set(w.invalidate)
	}
	w.invalidate()
}

func (w *databaseWindow) invalidateConnectAttempt() {
	w.generation++
	if w.connectDiscard != nil {
		w.connectDiscard()
		w.connectDiscard = nil
	}
	if w.connectCancel != nil {
		w.connectCancel()
	}
	w.connectCtx, w.connectCancel = nil, nil
	w.clientStarting = false
}

func (w *databaseWindow) finishConnectAttempt() {
	if w.connectCancel != nil {
		w.connectCancel()
	}
	w.connectCtx, w.connectCancel = nil, nil
}

func (w *databaseWindow) startDatabaseClient(generation uint64, connection Connection, ctx context.Context) {
	if w.closed || generation != w.generation || w.clientStarting || w.client != nil {
		return
	}
	w.clientStarting = true
	profile := w.profile
	username := profile.Username
	password, err := w.owner.databasePassword(profile)
	if err != nil {
		w.finishConnectAttempt()
		w.clientStarting, w.connecting = false, false
		w.connectError = fmt.Sprintf(w.owner.messages.Database.ErrorPasswordFmt, w.owner.vaultErrorText(err))
		w.invalidate()
		return
	}
	if profile.CredentialID != "" {
		for _, credential := range w.owner.credentials {
			if credential.ID == profile.CredentialID {
				if username == "" {
					username = credential.User
				}
				break
			}
		}
	}
	config := dbclient.Config{
		Kind: profile.Kind, Address: profile.Address, Database: profile.Database,
		Username: username, Password: password, TLS: profile.TLS, ServerName: profile.ServerName,
		Timeout: 15 * time.Second,
	}
	if connection != nil {
		config.Dial = func(ctx context.Context, network, address string) (net.Conn, error) {
			return connection.DialContext(ctx, network, address)
		}
	}
	result := &databaseConnectResult{}
	w.connectDiscard = result.discard
	go func() {
		client, err := connectDatabaseClient(ctx, config)
		result.set(client)
		if !w.post(generation, func() {
			client := result.claim()
			w.connectDiscard = nil
			w.finishConnectAttempt()
			w.clientStarting, w.connecting = false, false
			w.client, w.connectError = client, ""
			if err != nil {
				w.connectError = err.Error()
				if client != nil {
					_ = client.Close()
				}
			} else {
				w.schemaTables = make(map[string][]string)
				w.schemaExpanded = make(map[string]bool)
				w.schemaLoaded = make(map[string]bool)
				w.schemaDatabases = nil
				w.rebuildBrowserSchemaRows()
				w.loadBrowserSchema("")
			}
			w.invalidate()
		}, result.discard) {
			result.discard()
		}
	}()
}

func (w *databaseWindow) post(generation uint64, update, discard func()) bool {
	run := func() {
		if w.closed || w.owner.callbacksClosed.Load() || generation != w.generation {
			if discard != nil {
				discard()
			}
			return
		}
		update()
	}
	if w.window != nil {
		return w.window.Post(run)
	}
	if post := w.owner.options.Post; post != nil {
		post(run)
		return true
	}
	return false
}

func (w *databaseWindow) pumpConnection() {
	if w.closed || w.connection == nil {
		return
	}
	s, status := &w.session, w.connection.Status()
	if s.version == status.Version && s.phase == status.Phase && !(status.Phase == sshconn.PhaseConnected && w.clientStarting) {
		return
	}
	s.version, s.phase, s.attempt = status.Version, status.Phase, status.Attempt
	s.hostKey, s.questions, s.identity = status.HostKey, status.Questions, status.IdentityPath
	s.role, s.err = status.EndpointRole, status.Err
	if status.Endpoint.Host != "" {
		s.endpoint = status.Endpoint
	}
	if w.owner.modalSession == s.ID && !isPromptPhase(s.phase) {
		w.owner.closeModal()
	}
	switch {
	case status.Phase == sshconn.PhaseConnected:
		if s.role == sshconn.EndpointTarget {
			w.owner.rememberSecret(s)
			w.startDatabaseClient(w.generation, w.connection, w.connectCtx)
		}
	case status.Phase == sshconn.PhaseFailed || status.Phase == sshconn.PhaseClosed:
		w.invalidateConnectAttempt()
		w.connection = nil
		w.cancelCommand()
		if w.client != nil {
			_ = w.client.Close()
			w.client = nil
		}
		w.connecting, w.clientStarting = false, false
		w.closeRedisEditorOnDisconnect()
		if status.Err != nil {
			w.connectError = status.Err.Error()
		} else if status.Phase == sshconn.PhaseClosed {
			w.connectError = w.owner.messages.History.StatusNotConnected
		}
	}
	w.invalidate()
}

func (w *databaseWindow) closeRedisEditorOnDisconnect() {
	if w.redisEditor == nil {
		return
	}
	if w.running {
		w.cancelCommand()
	}
	w.closeRowEditor()
	if w.pendingWrite != nil && w.pendingWrite.redisEditor {
		w.pendingQuery, w.pendingWrite, w.confirmQuery = "", nil, false
	}
}

func (state *State) pumpDatabaseConnections() {
	for _, w := range state.databaseWindows {
		w.pumpConnection()
	}
}

func (w *databaseWindow) run(statement string) {
	statement = strings.TrimSpace(statement)
	if w.closed || w.running || w.client == nil || statement == "" {
		return
	}
	if dbclient.StatementNeedsConfirmation(w.profile.Kind, statement) {
		w.pendingQuery, w.confirmQuery = statement, true
		w.invalidate()
		return
	}
	w.execute(statement)
}

func (w *databaseWindow) execute(statement string) {
	w.browseDatabase, w.browseTable = "", ""
	w.executeWith(statement, false, runDatabaseCommand, true)
}

func (w *databaseWindow) executeWith(statement string, schema bool, runner databaseCommandRunner, recordHistory bool) {
	if w.closed || w.running || w.client == nil {
		return
	}
	client, kind, generation := w.client, w.client.Kind(), w.generation
	w.commandSerial++
	serial := w.commandSerial
	ctx, cancel := context.WithCancel(w.ctx)
	w.commandCancel, w.running = cancel, true
	w.browseRunning = false
	w.result, w.resultColumns, w.resultError, w.actionError = dbclient.Result{}, nil, "", ""
	w.schemaMode = schema
	if !schema {
		w.schemaKind, w.schemaDatabase, w.redisCursor = "", "", ""
	}
	started := time.Now()
	w.invalidate()
	go func() {
		result, err := runner(ctx, client, kind, statement, databaseResultLimit)
		w.post(generation, func() {
			if w.closed || generation != w.generation || serial != w.commandSerial {
				return
			}
			w.running, w.commandCancel = false, nil
			w.elapsed = time.Since(started)
			w.result, w.resultColumns = result, slices.Clone(result.Columns)
			if err != nil {
				w.resultError = err.Error()
			}
			if kind == dbclient.Redis && schema {
				w.redisCursor = redisCursorValue(result.Cursor)
			}
			if recordHistory {
				w.owner.recordDatabaseHistory(w.profile.ID, kind, statement, err == nil, time.Now())
				w.syncDatabaseLibraryChoices()
			}
			w.rebuildResultColumns()
			w.invalidate()
		}, nil)
	}()
}

func runDatabaseCommand(ctx context.Context, client databaseClient, kind dbclient.Kind, statement string, limit int) (dbclient.Result, error) {
	if kind == dbclient.MySQL && !dbclient.MySQLStatementReturnsRows(statement) || kind == dbclient.Redis && dbclient.StatementNeedsConfirmation(kind, statement) {
		return client.Exec(ctx, statement)
	}
	return client.Query(ctx, statement, limit)
}

func (w *databaseWindow) cancelCommand() {
	w.commandSerial++
	w.browseSerial++
	if w.commandCancel != nil {
		w.commandCancel()
		w.commandCancel = nil
	}
	w.running = false
	w.browseRunning = false
}

func (w *databaseWindow) rebuildResultColumns() {
	width := 180.0
	if len(w.resultColumns) > 0 {
		width = max(80, min(360, 760/float64(len(w.resultColumns))))
	}
	w.columns = w.columns[:0]
	for index := range w.resultColumns {
		w.columns = append(w.columns, components.TableColumn{Title: w.resultColumns[index], Width: float32(width), Sortable: w.browseTable != ""})
	}
	w.table.Select(-1)
	w.previewRow, w.previewColumn = -1, 0
}

func (w *databaseWindow) act(id gfx.ID) {
	if w.closed {
		return
	}
	if w.favoriteDialog {
		switch id {
		case hitDatabaseWindowFavSave:
			w.submitFavorite()
		case hitDatabaseWindowCancel, hitDatabaseWindowClose:
			w.closeFavoriteDialog()
		}
		return
	}
	if w.confirmQuery {
		switch id {
		case hitDatabaseWindowConfirm:
			if pending := w.pendingWrite; pending != nil {
				w.pendingQuery, w.pendingWrite, w.confirmQuery = "", nil, false
				w.executePendingWrite(*pending)
			} else {
				statement := w.pendingQuery
				w.pendingQuery, w.confirmQuery = "", false
				w.execute(statement)
			}
		case hitDatabaseWindowCancel, hitDatabaseWindowClose:
			w.pendingQuery, w.pendingWrite, w.confirmQuery = "", nil, false
		}
		return
	}
	if w.editDialog {
		if w.redisEditor != nil {
			switch id {
			case hitDatabaseWindowEditSave:
				w.submitRedisEditor(w.redisEditorSaveAction())
			case hitDatabaseWindowRedisDelete:
				w.submitRedisEditor(w.redisEditorDeleteAction())
			case hitDatabaseWindowNextPage:
				w.nextRedisEditorPage()
			case hitDatabaseWindowRedisPrevious:
				w.previousRedisEditorPage()
			case hitDatabaseWindowRedisPushLeft:
				w.submitRedisEditor(databaseRedisListPushLeft)
			case hitDatabaseWindowRedisPushRight:
				w.submitRedisEditor(databaseRedisListPushRight)
			case hitDatabaseWindowCancel, hitDatabaseWindowClose:
				w.closeRowEditor()
			}
			return
		}
		switch id {
		case hitDatabaseWindowEditSave:
			w.submitRowEditor()
		case hitDatabaseWindowCancel, hitDatabaseWindowClose:
			w.closeRowEditor()
		}
		return
	}
	switch {
	case id == hitDatabaseWindowClose:
		w.close()
	case id == hitDatabaseWindowReconnect:
		w.connect()
	case id == hitDatabaseWindowRun:
		w.run(w.query.String())
	case id == hitDatabaseWindowCancel:
		w.cancelCommand()
	case id == hitDatabaseWindowSchema:
		w.runSchemaCommand()
	case id == hitDatabaseWindowObject:
		w.runSelectedObject()
	case id == hitDatabaseWindowNextPage:
		w.nextRedisPage()
	case id == hitDatabaseWindowInspect:
		w.inspectSelectedRedisKey()
	case id == hitDatabaseWindowStructure:
		w.inspectSelectedMySQLTable()
	case id == hitDatabaseWindowEdit:
		w.openResultEditor()
	case id == hitDatabaseWindowDelete:
		w.deleteSelectedResult()
	case id == hitDatabaseWindowImport:
		w.importResultFile()
	case id == hitDatabaseWindowExport:
		w.exportResult(w.exportFormat)
	case id == hitDatabaseWindowFavorite:
		w.toggleFavorite()
	case id == hitDatabaseWindowFavDelete:
		if favorite, ok := w.selectedFavorite(); ok {
			w.owner.deleteDatabaseFavorite(favorite.ID)
			w.syncDatabaseLibraryChoices()
			w.invalidate()
		}
	case id == hitDatabaseWindowHistoryClear:
		w.owner.clearDatabaseHistory(w.profile.ID, w.profile.Kind)
		w.syncDatabaseLibraryChoices()
		w.invalidate()
	case id == hitDatabaseWindowBrowserRefresh:
		w.refreshBrowserSchema()
	case id == hitDatabaseWindowBrowserFilter:
		w.filterOpen = !w.filterOpen
		w.invalidate()
	case id == hitDatabaseWindowFilterApply:
		w.applyBrowserFilter()
	case id == hitDatabaseWindowFilterReset:
		w.resetBrowserFilter()
	case id == hitDatabaseWindowStructureOpen:
		w.showBrowserStructure()
	case id == hitDatabaseWindowCopyCell:
		w.copyPreviewCell()
	}
}

func (w *databaseWindow) setQuery(statement string) {
	w.query.ReplaceRange(text.Range{Start: 0, End: w.query.RuneCount()}, statement)
}

func (w *databaseWindow) syncDatabaseLibraryChoices() {
	history := w.owner.databaseHistoryFor(w.profile.ID, w.profile.Kind)
	if !slices.ContainsFunc(history, func(entry databaseHistoryEntry) bool { return entry.ID == w.historyChoice }) {
		w.historyChoice = ""
		if len(history) > 0 {
			w.historyChoice = history[0].ID
		}
	}
	favorites := w.owner.databaseFavoritesFor(w.profile.ID, w.profile.Kind)
	if !slices.ContainsFunc(favorites, func(entry databaseFavorite) bool { return entry.ID == w.favoriteChoice }) {
		w.favoriteChoice = ""
	}
}

func (w *databaseWindow) selectedHistory() (databaseHistoryEntry, bool) {
	for _, entry := range w.owner.databaseHistoryFor(w.profile.ID, w.profile.Kind) {
		if entry.ID == w.historyChoice {
			return entry, true
		}
	}
	return databaseHistoryEntry{}, false
}

func (w *databaseWindow) selectedFavorite() (databaseFavorite, bool) {
	for _, entry := range w.owner.databaseFavoritesFor(w.profile.ID, w.profile.Kind) {
		if entry.ID == w.favoriteChoice {
			return entry, true
		}
	}
	return databaseFavorite{}, false
}

func (w *databaseWindow) toggleFavorite() {
	statement := cleanDatabaseStatement(w.query.String())
	if strings.TrimSpace(statement) == "" {
		return
	}
	id := databaseFavoriteID(w.profile.ID, w.profile.Kind, statement)
	if slices.ContainsFunc(w.owner.databaseFavorites, func(entry databaseFavorite) bool { return entry.ID == id }) {
		w.owner.deleteDatabaseFavorite(id)
		w.syncDatabaseLibraryChoices()
		w.invalidate()
		return
	}
	w.favoriteName = *text.NewEditor(cleanSnippetText(statement, databaseFavoriteNameLength))
	w.favoriteError = ""
	w.favoriteDialog = true
	w.invalidate()
}

func (w *databaseWindow) submitFavorite() {
	entry, ok := w.owner.saveDatabaseFavorite(w.profile.ID, w.profile.Kind, w.favoriteName.String(), w.query.String())
	if !ok {
		w.favoriteError = w.owner.messages.Database.ErrorFavorite
		w.invalidate()
		return
	}
	w.favoriteChoice = entry.ID
	w.closeFavoriteDialog()
	w.invalidate()
}

func (w *databaseWindow) closeFavoriteDialog() {
	w.favoriteDialog = false
	w.favoriteError = ""
	w.favoriteName = text.Editor{}
}

func (w *databaseWindow) failAction(message string) {
	w.actionError = message
	w.owner.status = message
	w.invalidate()
}

func (w *databaseWindow) runSchemaCommand() {
	w.refreshBrowserSchema()
}

func (w *databaseWindow) selectedObjectName() (string, bool) {
	if w.result.ValueTruncated || !w.schemaMode || (w.schemaKind != "mysql-databases" && w.schemaKind != "mysql-tables" && w.schemaKind != "redis-keys") {
		return "", false
	}
	row := w.table.Selected()
	if row < 0 || row >= len(w.result.Rows) {
		return "", false
	}
	if w.profile.Kind == dbclient.Redis {
		if len(w.result.Columns) < 2 {
			return "", false
		}
		return databaseResultCell(w.result, row, 1), true
	}
	return databaseResultCell(w.result, row, 0), true
}

func (w *databaseWindow) runSelectedObject() {
	name, selected := w.selectedObjectName()
	if !selected || w.client == nil {
		return
	}
	if w.profile.Kind == dbclient.Redis {
		return
	}
	switch w.schemaKind {
	case "mysql-databases":
		w.schemaDatabase = name
		w.schemaKind = "mysql-tables"
		statement := "SHOW TABLES FROM " + quoteMySQLIdentifier(name)
		w.setQuery(statement)
		w.executeWith(statement, true, runDatabaseCommand, true)
	case "mysql-tables":
		database := w.schemaDatabase
		if database == "" {
			database = w.profile.Database
		}
		w.selectBrowserTable(database, name)
	}
}

func (w *databaseWindow) nextRedisPage() {
	if w.client == nil || w.profile.Kind != dbclient.Redis || w.schemaKind != "redis-keys" || w.redisCursor == "" || w.redisCursor == "0" {
		return
	}
	statement := "SCAN " + w.redisCursor + " COUNT 200"
	w.setQuery(statement)
	w.executeWith(statement, true, runDatabaseCommand, true)
}

func (w *databaseWindow) inspectSelectedMySQLTable() {
	if w.schemaKind != "mysql-tables" {
		return
	}
	name, selected := w.selectedObjectName()
	if !selected || w.client == nil {
		return
	}
	database := w.schemaDatabase
	if database == "" {
		database = w.profile.Database
	}
	w.showMySQLStructure(database, name)
}

func (w *databaseWindow) inspectSelectedRedisKey() {
	key, selected := w.selectedObjectName()
	if !selected || w.profile.Kind != dbclient.Redis || w.client == nil {
		return
	}
	w.browseDatabase, w.browseTable = "", ""
	statement := "TYPE " + quoteRedisArgument(key)
	w.setQuery(statement)
	w.executeWith(statement, false, func(ctx context.Context, client databaseClient, _ dbclient.Kind, _ string, limit int) (dbclient.Result, error) {
		return runRedisKeyInspection(ctx, client, key, limit)
	}, true)
}

func (w *databaseWindow) key(event gfx.KeyEvent) gfx.EventResult {
	if w.closed {
		return gfx.EventResult{Handled: true}
	}
	if w.confirmQuery {
		return gfx.EventResult{}
	}
	if w.editDialog {
		if event.Key == gfx.KeyEscape && !event.Repeat {
			w.closeRowEditor()
			return gfx.EventResult{Handled: true, Repaint: true}
		}
		return gfx.EventResult{}
	}
	if w.favoriteDialog {
		if event.Key == gfx.KeyEscape && !event.Repeat {
			w.closeFavoriteDialog()
			return gfx.EventResult{Handled: true, Repaint: true}
		}
		return gfx.EventResult{}
	}
	if event.Key == gfx.KeyEscape && !event.Repeat {
		if w.running {
			w.cancelCommand()
		} else {
			w.close()
		}
		return gfx.EventResult{Handled: true, Repaint: true}
	}
	if event.Key == gfx.KeyEnter && event.Modifiers&gfx.ModifierControl != 0 && !event.Repeat {
		w.run(w.query.String())
		return gfx.EventResult{Handled: true, Repaint: true}
	}
	return gfx.EventResult{}
}

func (w *databaseWindow) shortcut(event gfx.KeyEvent) gfx.EventResult {
	if w.closed {
		return gfx.EventResult{Handled: true}
	}
	if chord, ok := keymap.FromEvent(event); ok && w.owner.shortcuts.actionFor(chord) == shortcutCloseTab {
		if !event.Release && !event.Repeat {
			w.close()
		}
		return gfx.EventResult{Handled: true}
	}
	return gfx.EventResult{}
}

func (w *databaseWindow) pointer(event gfx.PointerEvent) gfx.EventResult {
	if w.closed {
		return gfx.EventResult{Handled: true}
	}
	if event.Kind == gfx.PointerDown && event.Button == gfx.PointerButtonPrimary && w.browserTab == databaseBrowserData && len(w.resultColumns) > 0 {
		for row := 0; row < len(w.result.Rows); row++ {
			for column := range w.resultColumns {
				rect, ok := w.table.CellRect(row, column)
				if ok && event.X >= rect.X && event.X < rect.X+rect.Width && event.Y >= rect.Y && event.Y < rect.Y+rect.Height {
					w.previewRow, w.previewColumn = row, column
					w.invalidate()
					break
				}
			}
		}
	}
	return gfx.EventResult{}
}

func (w *databaseWindow) scroll(event gfx.ScrollEvent) gfx.EventResult {
	if w.closed {
		return gfx.EventResult{Handled: true}
	}
	if w.embedded {
		return w.owner.windowPage().RouteWheel(event)
	}
	return w.windowPage().RouteWheel(event)
}

func (w *databaseWindow) textInput(context app.TextInputContext) *app.TextInput {
	if context.ID == hitDatabaseWindowQuery {
		return &app.TextInput{Editor: &w.query}
	}
	if context.ID == hitDatabaseWindowFavTitle {
		return &app.TextInput{Editor: &w.favoriteName}
	}
	if context.ID == hitDatabaseWindowBrowserSearch {
		return &app.TextInput{Editor: &w.schemaSearch}
	}
	if context.ID == hitDatabaseWindowFilterText {
		return &app.TextInput{Editor: &w.filterText}
	}
	if context.ID == hitDatabaseWindowPageJump {
		return &app.TextInput{Editor: &w.pageJump}
	}
	for index := range w.editFields {
		if context.ID == hitDatabaseWindowEditFields.At(index) {
			return &app.TextInput{Editor: &w.editFields[index].value}
		}
	}
	return nil
}

func (w *databaseWindow) dispose() {
	if w.closed {
		return
	}
	index := -1
	if w.embedded {
		index = w.owner.windowTabIndex(windowTab{kind: windowTabDatabase, id: w.id})
	}
	wasActive := index >= 0 && w.owner.activeSection == sectionDatabaseView && w.owner.activeDatabaseTab == w.id
	w.closed = true
	w.cancel()
	w.invalidateConnectAttempt()
	w.cancelCommand()
	if w.client != nil {
		_ = w.client.Close()
		w.client = nil
	}
	if w.connection != nil {
		w.connection.Cancel()
		w.connection = nil
	}
	if w.session.ID != 0 && w.owner.modalSession == w.session.ID {
		w.owner.closeModal()
	}
	w.owner.databaseWindows = slices.DeleteFunc(w.owner.databaseWindows, func(other *databaseWindow) bool { return other == w })
	w.owner.afterDatabaseTabClosed(w, index, wasActive)
	w.query = text.Editor{}
	w.favoriteName = text.Editor{}
	w.editFields = nil
	w.pendingWrite = nil
}

func (w *databaseWindow) close() {
	w.dispose()
	if w.window != nil {
		w.window.Close()
	} else if invalidate := w.owner.options.Invalidate; invalidate != nil {
		invalidate()
	}
}

func (state *State) closeDatabaseWindows() {
	for len(state.databaseWindows) > 0 {
		window := state.databaseWindows[len(state.databaseWindows)-1]
		window.close()
	}
	state.databaseWindows = nil
}

func (state *State) databaseSessionByID(id uint32) *Session {
	for _, window := range state.databaseWindows {
		if !window.closed && window.connection != nil && window.session.ID == id {
			return &window.session
		}
	}
	return nil
}

func (state *State) raiseDatabaseAuthentication(session *Session) {
	if state.options.Raise == nil {
		return
	}
	for _, window := range state.databaseWindows {
		if !window.closed && window.connection != nil && &window.session == session {
			state.options.Raise()
			return
		}
	}
}
