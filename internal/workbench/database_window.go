package workbench

import (
	"context"
	"fmt"
	"net"
	"reflect"
	"slices"
	"strconv"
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
	"github.com/vivaui/viva/ui/desktop"
	"github.com/vivaui/viva/ui/pagination"
	"github.com/vivaui/viva/ui/textview"
	"motty/internal/dbclient"
	"motty/internal/sshconn"
)

const (
	databaseWindowMinWidth  = 900
	databaseWindowMinHeight = 620
	databaseResultLimit     = 1000
	// databaseMaxSharedColumns bounds the result columns that share the grid's
	// width; a wider result keeps fixed widths and scrolls instead.
	databaseMaxSharedColumns = 16
)

var databaseWindowPageSeq atomic.Uint32

var databaseWindowHits = tree.Feature("database-window")

var (
	hitDatabaseWindowRun                          = tree.ID(databaseWindowHits, "run")
	hitDatabaseWindowSQLFormat                    = tree.ID(databaseWindowHits, "sql-format")
	hitDatabaseWindowSQLCompletionDismiss         = tree.ID(databaseWindowHits, "sql-completion-dismiss")
	hitDatabaseWindowSQLCompletion                = tree.Sub(databaseWindowHits, tree.Name("sql-completion"))
	hitDatabaseWindowCancel                       = tree.ID(databaseWindowHits, "cancel")
	hitDatabaseWindowReconnect                    = tree.ID(databaseWindowHits, "reconnect")
	hitDatabaseWindowUnlock                       = tree.ID(databaseWindowHits, "unlock")
	hitDatabaseWindowUnlockSave                   = tree.ID(databaseWindowHits, "unlock-save")
	hitDatabaseWindowLock                         = tree.ID(databaseWindowHits, "lock")
	hitDatabaseWindowProductionBadge              = tree.ID(databaseWindowHits, "production-badge")
	hitDatabaseWindowProductionUnlock             = tree.ID(databaseWindowHits, "production-unlock")
	hitDatabaseWindowProductionLock               = tree.ID(databaseWindowHits, "production-lock")
	hitDatabaseWindowProductionConfirm            = tree.ID(databaseWindowHits, "production-confirm")
	hitDatabaseWindowReadOnlyBadge                = tree.ID(databaseWindowHits, "readonly-badge")
	hitDatabaseWindowGateConfirm                  = tree.ID(databaseWindowHits, "gate-confirm")
	hitDatabaseWindowSecurityPanel                = tree.ID(databaseWindowHits, "security-panel")
	hitDatabaseWindowSecurityClose                = tree.ID(databaseWindowHits, "security-close")
	hitDatabaseWindowSecurityApply                = tree.ID(databaseWindowHits, "security-apply")
	hitDatabaseWindowSecurityApplyConfirm         = tree.ID(databaseWindowHits, "security-apply-confirm")
	hitDatabaseWindowProductionToggle             = tree.ID(databaseWindowHits, "production-toggle")
	hitDatabaseWindowReadOnlyToggle               = tree.ID(databaseWindowHits, "readonly-toggle")
	hitDatabaseWindowClose                        = tree.ID(databaseWindowHits, "close")
	hitDatabaseWindowQuery                        = tree.ID(databaseWindowHits, "query")
	hitDatabaseWindowSchema                       = tree.ID(databaseWindowHits, "schema")
	hitDatabaseWindowExport                       = tree.ID(databaseWindowHits, "export")
	hitDatabaseWindowExportMenu                   = tree.ID(databaseWindowHits, "export-menu")
	hitDatabaseWindowCopyMenu                     = tree.ID(databaseWindowHits, "copy-menu")
	hitDatabaseWindowDataRefresh                  = tree.ID(databaseWindowHits, "data-refresh")
	hitDatabaseWindowFavorite                     = tree.ID(databaseWindowHits, "favorite")
	hitDatabaseWindowFavorites                    = tree.ID(databaseWindowHits, "favorites")
	hitDatabaseWindowFavDelete                    = tree.ID(databaseWindowHits, "favorite-delete")
	hitDatabaseWindowFavTitle                     = tree.ID(databaseWindowHits, "favorite-title")
	hitDatabaseWindowFavSave                      = tree.ID(databaseWindowHits, "favorite-save")
	hitDatabaseWindowQuerySave                    = tree.ID(databaseWindowHits, "query-save")
	hitDatabaseWindowQueryHistory                 = tree.ID(databaseWindowHits, "query-history")
	hitDatabaseWindowQueryClear                   = tree.ID(databaseWindowHits, "query-clear")
	hitDatabaseWindowClearResults                 = tree.ID(databaseWindowHits, "clear-results")
	hitDatabaseWindowQueryLibrary                 = tree.ID(databaseWindowHits, "query-library")
	hitDatabaseWindowLibrarySearch                = tree.ID(databaseWindowHits, "library-search")
	hitDatabaseWindowLibraryHistory               = tree.ID(databaseWindowHits, "library-history")
	hitDatabaseWindowLibrarySaved                 = tree.ID(databaseWindowHits, "library-saved")
	hitDatabaseWindowLibraryScopeConnection       = tree.ID(databaseWindowHits, "library-scope-connection")
	hitDatabaseWindowLibraryScopeGlobal           = tree.ID(databaseWindowHits, "library-scope-global")
	hitDatabaseWindowLibraryLoad                  = tree.ID(databaseWindowHits, "library-load")
	hitDatabaseWindowLibraryCopy                  = tree.ID(databaseWindowHits, "library-copy")
	hitDatabaseWindowLibraryRename                = tree.ID(databaseWindowHits, "library-rename")
	hitDatabaseWindowLibraryDelete                = tree.ID(databaseWindowHits, "library-delete")
	hitDatabaseWindowLibraryClear                 = tree.ID(databaseWindowHits, "library-clear")
	hitDatabaseWindowLibraryFolder                = tree.ID(databaseWindowHits, "library-folder")
	hitDatabaseWindowFolderAdd                    = tree.ID(databaseWindowHits, "folder-add")
	hitDatabaseWindowFolderRename                 = tree.ID(databaseWindowHits, "folder-rename")
	hitDatabaseWindowFolderDelete                 = tree.ID(databaseWindowHits, "folder-delete")
	hitDatabaseWindowLibraryFormName              = tree.ID(databaseWindowHits, "library-form-name")
	hitDatabaseWindowLibraryFormSave              = tree.ID(databaseWindowHits, "library-form-save")
	hitDatabaseWindowQueryFormName                = tree.ID(databaseWindowHits, "query-form-name")
	hitDatabaseWindowQueryFormFolder              = tree.ID(databaseWindowHits, "query-form-folder")
	hitDatabaseWindowFavoriteScope                = tree.ID(databaseWindowHits, "favorite-scope")
	hitDatabaseWindowQueryFormSQL                 = tree.ID(databaseWindowHits, "query-form-sql")
	hitDatabaseWindowQueryFormSave                = tree.ID(databaseWindowHits, "query-form-save")
	hitDatabaseWindowLibraryRows                  = tree.Sub(databaseWindowHits, tree.Name("library-rows"))
	hitDatabaseWindowHistoryClear                 = tree.ID(databaseWindowHits, "history-clear")
	hitDatabaseWindowObject                       = tree.ID(databaseWindowHits, "object")
	hitDatabaseWindowNextPage                     = tree.ID(databaseWindowHits, "next-page")
	hitDatabaseWindowInspect                      = tree.ID(databaseWindowHits, "inspect")
	hitDatabaseWindowStructure                    = tree.ID(databaseWindowHits, "structure")
	hitDatabaseWindowEdit                         = tree.ID(databaseWindowHits, "edit")
	hitDatabaseWindowDelete                       = tree.ID(databaseWindowHits, "delete")
	hitDatabaseWindowImport                       = tree.ID(databaseWindowHits, "import")
	hitDatabaseWindowImportColumn                 = tree.Feature("database-window-import-column")
	hitDatabaseWindowImportNext                   = tree.ID(databaseWindowHits, "import-next")
	hitDatabaseWindowImportBack                   = tree.ID(databaseWindowHits, "import-back")
	hitDatabaseWindowImportAck                    = tree.ID(databaseWindowHits, "import-ack")
	hitDatabaseWindowSessionKill                  = tree.ID(databaseWindowHits, "session-kill")
	hitDatabaseWindowSessionKillConfirm           = tree.ID(databaseWindowHits, "session-kill-confirm")
	hitDatabaseWindowSessionKillCancel            = tree.ID(databaseWindowHits, "session-kill-cancel")
	hitDatabaseWindowCompare                      = tree.ID(databaseWindowHits, "compare")
	hitDatabaseWindowCompareClose                 = tree.ID(databaseWindowHits, "compare-close")
	hitDatabaseWindowCompareTable                 = tree.ID(databaseWindowHits, "compare-table")
	hitDatabaseWindowRelations                    = tree.ID(databaseWindowHits, "relations")
	hitDatabaseWindowRelationsClose               = tree.ID(databaseWindowHits, "relations-close")
	hitDatabaseWindowAISQL                        = tree.ID(databaseWindowHits, "ai-sql")
	hitDatabaseWindowAISQLClose                   = tree.ID(databaseWindowHits, "ai-sql-close")
	hitDatabaseWindowAISQLGenerate                = tree.ID(databaseWindowHits, "ai-sql-generate")
	hitDatabaseWindowAISQLPrompt                  = tree.ID(databaseWindowHits, "ai-sql-prompt")
	hitDatabaseWindowAddRow                       = tree.ID(databaseWindowHits, "add-row")
	hitDatabaseWindowBatchSet                     = tree.ID(databaseWindowHits, "batch-set")
	hitDatabaseWindowBatchFindReplace             = tree.ID(databaseWindowHits, "batch-find-replace")
	hitDatabaseWindowBatchColumn                  = tree.ID(databaseWindowHits, "batch-column")
	hitDatabaseWindowBatchValue                   = tree.ID(databaseWindowHits, "batch-value")
	hitDatabaseWindowBatchFind                    = tree.ID(databaseWindowHits, "batch-find")
	hitDatabaseWindowBatchReplace                 = tree.ID(databaseWindowHits, "batch-replace")
	hitDatabaseWindowBatchSave                    = tree.ID(databaseWindowHits, "batch-save")
	hitDatabaseWindowCopyRow                      = tree.ID(databaseWindowHits, "copy-row")
	hitDatabaseWindowCopyResults                  = tree.ID(databaseWindowHits, "copy-results")
	hitDatabaseWindowCopyInsert                   = tree.ID(databaseWindowHits, "copy-insert")
	hitDatabaseWindowEditFields                   = tree.Feature("database-window-edit-fields")
	hitDatabaseWindowEditSave                     = tree.ID(databaseWindowHits, "edit-save")
	hitDatabaseWindowRows                         = tree.Sub(databaseWindowHits, tree.Name("rows"))
	hitDatabaseWindowScrollbar                    = tree.ID(databaseWindowHits, "scrollbar")
	hitDatabaseWindowConfirm                      = tree.ID(databaseWindowHits, "confirm")
	hitDatabaseWindowRedisPrevious                = tree.ID(databaseWindowHits, "redis-previous")
	hitDatabaseWindowRedisEditorReload            = tree.ID(databaseWindowHits, "redis-editor-reload")
	hitDatabaseWindowRedisPushLeft                = tree.ID(databaseWindowHits, "redis-push-left")
	hitDatabaseWindowRedisPushRight               = tree.ID(databaseWindowHits, "redis-push-right")
	hitDatabaseWindowRedisDelete                  = tree.ID(databaseWindowHits, "redis-delete")
	hitDatabaseWindowRedisRows                    = tree.Sub(databaseWindowHits, tree.Name("redis-rows"))
	hitDatabaseWindowRedisScrollbar               = tree.ID(databaseWindowHits, "redis-scrollbar")
	hitDatabaseWindowRedisHorizontalScrollbar     = tree.ID(databaseWindowHits, "redis-horizontal-scrollbar")
	hitDatabaseWindowBrowserRefresh               = tree.ID(databaseWindowHits, "browser-refresh")
	hitDatabaseWindowBrowserFilter                = tree.ID(databaseWindowHits, "browser-filter")
	hitDatabaseWindowFilterApply                  = tree.ID(databaseWindowHits, "filter-apply")
	hitDatabaseWindowFilterReset                  = tree.ID(databaseWindowHits, "filter-reset")
	hitDatabaseWindowBrowserSearch                = tree.ID(databaseWindowHits, "browser-search")
	hitDatabaseWindowFilterText                   = tree.ID(databaseWindowHits, "filter-text")
	hitDatabaseWindowBrowserSort                  = tree.ID(databaseWindowHits, "browser-sort")
	hitDatabaseWindowBrowserColumns               = tree.ID(databaseWindowHits, "browser-columns")
	hitDatabaseWindowHorizontalScrollbar          = tree.ID(databaseWindowHits, "horizontal-scrollbar")
	hitDatabaseWindowConditionValue               = tree.Sub(databaseWindowHits, tree.Name("condition-value"))
	hitDatabaseWindowStructureOpen                = tree.ID(databaseWindowHits, "structure-open")
	hitDatabaseWindowPageJump                     = tree.ID(databaseWindowHits, "page-jump")
	hitDatabaseWindowCopyCell                     = tree.ID(databaseWindowHits, "copy-cell")
	hitDatabaseWindowPreviewFormat                = tree.ID(databaseWindowHits, "preview-format")
	hitDatabaseWindowInspectorToggle              = tree.ID(databaseWindowHits, "inspector-toggle")
	hitDatabaseWindowInspectorClose               = tree.ID(databaseWindowHits, "inspector-close")
	hitDatabaseWindowInspectorEdit                = tree.ID(databaseWindowHits, "inspector-edit")
	hitDatabaseWindowStructureRows                = tree.Sub(databaseWindowHits, tree.Name("structure-rows"))
	hitDatabaseWindowStructureScrollbar           = tree.ID(databaseWindowHits, "structure-scrollbar")
	hitDatabaseWindowStructureHorizontalScrollbar = tree.ID(databaseWindowHits, "structure-horizontal-scrollbar")
	hitDatabaseWindowDesigner                     = tree.ID(databaseWindowHits, "designer")
	hitDatabaseWindowDesignerAdd                  = tree.ID(databaseWindowHits, "designer-add")
	hitDatabaseWindowDesignerGenerate             = tree.ID(databaseWindowHits, "designer-generate")
	hitDatabaseWindowDesignerClose                = tree.ID(databaseWindowHits, "designer-close")
	hitDatabaseWindowDesignerName                 = tree.Sub(databaseWindowHits, tree.Name("designer-name"))
	hitDatabaseWindowDesignerType                 = tree.Sub(databaseWindowHits, tree.Name("designer-type"))
	hitDatabaseWindowDesignerDefault              = tree.Sub(databaseWindowHits, tree.Name("designer-default"))
	hitDatabaseWindowDesignerComment              = tree.Sub(databaseWindowHits, tree.Name("designer-comment"))
	hitDatabaseWindowDesignerRemove               = tree.Sub(databaseWindowHits, tree.Name("designer-remove"))
	hitDatabaseWindowDesignerRestore              = tree.Sub(databaseWindowHits, tree.Name("designer-restore"))
	hitDatabaseWindowDesignerIndexAdd             = tree.ID(databaseWindowHits, "designer-index-add")
	hitDatabaseWindowDesignerIndexName            = tree.Sub(databaseWindowHits, tree.Name("designer-index-name"))
	hitDatabaseWindowDesignerIndexColumns         = tree.Sub(databaseWindowHits, tree.Name("designer-index-columns"))
	hitDatabaseWindowDesignerIndexRemove          = tree.Sub(databaseWindowHits, tree.Name("designer-index-remove"))
	hitDatabaseWindowDesignerIndexRestore         = tree.Sub(databaseWindowHits, tree.Name("designer-index-restore"))
	hitDatabaseWindowDuplicate                    = tree.ID(databaseWindowHits, "duplicate")
	hitDatabaseWindowDuplicateClose               = tree.ID(databaseWindowHits, "duplicate-close")
	hitDatabaseWindowDuplicateGenerate            = tree.ID(databaseWindowHits, "duplicate-generate")
	hitDatabaseWindowDuplicateName                = tree.ID(databaseWindowHits, "duplicate-name")
	hitDatabaseWindowDuplicateData                = tree.ID(databaseWindowHits, "duplicate-data")
	hitDatabaseWindowSessionRefresh               = tree.ID(databaseWindowHits, "session-refresh")
	hitDatabaseWindowSessionAutoRefresh           = tree.ID(databaseWindowHits, "session-auto-refresh")
	hitDatabaseWindowSessionRows                  = tree.Sub(databaseWindowHits, tree.Name("session-rows"))
	hitDatabaseWindowSessionScrollbar             = tree.ID(databaseWindowHits, "session-scrollbar")
	hitDatabaseWindowSessionHorizontalScrollbar   = tree.ID(databaseWindowHits, "session-horizontal-scrollbar")
	hitDatabaseWindowStatusRows                   = tree.Sub(databaseWindowHits, tree.Name("status-rows"))
	hitDatabaseWindowStatusScrollbar              = tree.ID(databaseWindowHits, "status-scrollbar")
	hitDatabaseWindowStatusHorizontalScrollbar    = tree.ID(databaseWindowHits, "status-horizontal-scrollbar")
	hitDatabaseWindowRedisMatchApply              = tree.ID(databaseWindowHits, "redis-match-apply")
	hitDatabaseWindowRedisMatchReset              = tree.ID(databaseWindowHits, "redis-match-reset")
	hitDatabaseWindowRedisJump                    = tree.ID(databaseWindowHits, "redis-jump")
	hitDatabaseWindowRedisJumpPanel               = tree.ID(databaseWindowHits, "redis-jump-panel")
	hitDatabaseWindowRedisJumpApply               = tree.ID(databaseWindowHits, "redis-jump-apply")
	hitDatabaseWindowRedisAdd                     = tree.ID(databaseWindowHits, "redis-add")
	hitDatabaseWindowRedisRename                  = tree.ID(databaseWindowHits, "redis-rename")
	hitDatabaseWindowRedisTTL                     = tree.ID(databaseWindowHits, "redis-ttl")
	hitDatabaseWindowRedisFormSave                = tree.ID(databaseWindowHits, "redis-form-save")
	hitDatabaseWindowRedisFormKey                 = tree.ID(databaseWindowHits, "redis-form-key")
	hitDatabaseWindowRedisFormValue               = tree.ID(databaseWindowHits, "redis-form-value")
	hitDatabaseWindowRedisFormTTL                 = tree.ID(databaseWindowHits, "redis-form-ttl")
	hitDatabaseWindowSQLResults                   = tree.ID(databaseWindowHits, "sql-results")
	hitDatabaseWindowRedisConsoleClear            = tree.ID(databaseWindowHits, "redis-console-clear")
	hitDatabaseWindowRedisConsoleHistory          = tree.Sub(databaseWindowHits, tree.Name("redis-console-history"))
	hitDatabaseWindowRedisMonitorStart            = tree.ID(databaseWindowHits, "redis-monitor-start")
	hitDatabaseWindowRedisMonitorStop             = tree.ID(databaseWindowHits, "redis-monitor-stop")
	hitDatabaseWindowRedisMonitorPause            = tree.ID(databaseWindowHits, "redis-monitor-pause")
	hitDatabaseWindowRedisMonitorClear            = tree.ID(databaseWindowHits, "redis-monitor-clear")
	hitDatabaseWindowRedisMonitorCopy             = tree.ID(databaseWindowHits, "redis-monitor-copy")
	hitDatabaseWindowRedisMonitorChannel          = tree.ID(databaseWindowHits, "redis-monitor-channel")
	hitDatabaseWindowRedisKeys                    = tree.Sub(databaseWindowHits, tree.Name("redis-keys"))
	hitDatabaseWindowRedisKeyScrollbar            = tree.ID(databaseWindowHits, "redis-key-scrollbar")
	hitDatabaseWindowRedisKeyHorizontalScrollbar  = tree.ID(databaseWindowHits, "redis-key-horizontal-scrollbar")
	hitDatabaseWindowRedisCopy                    = tree.ID(databaseWindowHits, "redis-copy-key")
	hitDatabaseWindowRedisCopyValue               = tree.ID(databaseWindowHits, "redis-copy-value")
	hitDatabaseWindowRedisViewJSON                = tree.ID(databaseWindowHits, "redis-view-json")
	hitDatabaseWindowRedisViewLine                = tree.ID(databaseWindowHits, "redis-view-line")
	hitDatabaseWindowRedisViewRaw                 = tree.ID(databaseWindowHits, "redis-view-raw")
	hitDatabaseWindowRedisMonitorOpen             = tree.ID(databaseWindowHits, "redis-monitor-open")
	hitDatabaseWindowRedisDeleteSelected          = tree.ID(databaseWindowHits, "redis-delete-selected")
	hitDatabaseWindowRedisPagePrevious            = tree.ID(databaseWindowHits, "redis-page-previous")
	hitDatabaseWindowRedisPageNext                = tree.ID(databaseWindowHits, "redis-page-next")
	hitDatabaseWindowEditProfile                  = tree.ID(databaseWindowHits, "edit-profile")
)

type databaseExportTask struct {
	running bool
	serial  uint64
	cancel  context.CancelFunc
}

type databaseClient interface {
	Query(context.Context, string, int) (dbclient.Result, error)
	Exec(context.Context, string) (dbclient.Result, error)
	ExecParams(context.Context, string, ...any) (dbclient.Result, error)
	ExecTransaction(context.Context, []dbclient.Statement, func(int, dbclient.Result) error) ([]dbclient.Result, error)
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

// queuedWrite keeps a confirmed write that arrived while a query was in
// flight. Generation is captured so a stale item can never run against a
// different connection; cancellation and switches empty the queue instead.
type queuedWrite struct {
	statement     string
	schema        bool
	runner        databaseCommandRunner
	recordHistory bool
	done          func(error)
	generation    uint64
	tab           databaseBrowserTab
}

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

	clientStarting           bool
	generation               uint64
	commandSerial            uint64
	connectCtx               context.Context
	connectCancel            context.CancelFunc
	connectDiscard           func()
	connectError             string
	readOnlyUntil            time.Time
	productionUntil          time.Time
	productionTimer          *time.Timer
	securityDialog           string
	securityAck              bool
	securityApplyStep        int
	securityProductionSwitch bool
	securityReadOnlySwitch   bool
	unlockDialog             bool
	unlockChoice             string
	query                    text.Editor
	queryField               ui.Field
	favoriteName             text.Editor
	favoriteField            ui.Field
	favoriteStatement        text.Editor
	favoriteStatementField   ui.Field
	favoriteDialog           bool
	favoriteError            string
	favoriteEditing          string
	favoriteFolderChoice     string
	favoriteScope            string
	library                  databaseQueryLibraryUI
	folderNameField          ui.Field
	exportFormat             string
	exportScope              string
	exportSerial             uint64
	dataExport               databaseExportTask
	sqlExport                databaseExportTask
	exportMenu               bool
	exportAnchor             ui.Box
	copyMenu                 bool
	copyAnchor               ui.Box
	rowMenu                  bool
	rowMenuAt                gfx.Point
	result                   dbclient.Result
	resultColumns            []string
	resultView               databaseColumnView
	displayColumns           []string
	columnIndexes            []int
	displayRows              [][]string
	resultFromBrowser        bool
	resultError              string
	actionError              string
	running                  bool
	dataRunning              bool
	dataSerial               uint64
	dataCancel               context.CancelFunc
	sqlRunning               bool
	writeRunning             bool
	writeTab                 databaseBrowserTab
	commandCancel            context.CancelFunc
	writeQueue               []queuedWrite
	elapsed                  time.Duration
	sqlBatch                 *databaseSQLBatch
	sqlBatchSerial           uint64
	sqlBatchChoice           string
	batchSelectedStatement   string
	sqlCompletion            databaseSQLCompletionUI
	sqlAssistNotice          string
	schemaMode               bool
	schemaKind               string
	schemaDatabase           string
	redisCursor              string
	redisBrowser             *databaseRedisBrowser
	redisMatchField          ui.Field
	redisJumpField           ui.Field
	redisJumpPanel           bool
	redisFormKeyField        ui.Field
	redisFormValueField      ui.Field
	redisFormTTLField        ui.Field
	redisMonitor             *databaseRedisMonitor
	redisMonitorMode         string
	redisMonitorChannel      text.Editor
	redisMonitorChannelField ui.Field
	pendingQuery             string
	confirmQuery             bool
	confirmTitle             string
	confirmMessage           string
	pendingWrite             *databasePendingWrite
	pendingBatch             *databaseSQLBatch
	confirmGeneration        uint64
	confirmClient            databaseClient
	confirmSerial            uint64
	confirmationSerial       uint64
	importDialog             *databaseImportDialog
	editDialog               bool
	editError                string
	editRow                  int
	editingCell              int
	inserting                bool
	editFields               []databaseEditField
	batchDialog              bool
	batchMode                string
	batchError               string
	batchEditor              databaseBatchEditor
	batchResultError         string
	redisEditor              *databaseRedisEditor
	browseDatabase           string
	browseTable              string
	table                    ui.TableState
	resultSelection          ui.Selection
	columns                  []components.TableColumn
	rows                     databaseResultSource
	columnResize             databaseColumnResize

	browserTab       databaseBrowserTab
	browserTabChoice databaseBrowserTab
	// dataPage and sqlPage each hold one result set for the window's lifetime
	// (electerm-style): a query never overwrites the table being browsed, and
	// switching pages only rebinds the shared rendering projection. The fields
	// above (result … previewFormatted) are that projection: shared rendering
	// state loaded from the active page, never page ownership.
	dataPage               databasePageResult
	sqlPage                databasePageResult
	browserSidebar         ui.SplitterState
	querySplit             ui.SplitterState
	inspectorSplit         ui.SplitterState
	inspectorHidden        bool
	schemaTree             ui.TreeState
	schemaRows             []databaseSchemaRow
	schemaDatabases        []string
	schemaTables           map[string][]string
	schemaColumns          map[string][]string
	schemaExpanded         map[string]bool
	schemaLoaded           map[string]bool
	schemaLoading          bool
	schemaPending          []string
	schemaError            string
	schemaSerial           uint64
	schemaCompletionSerial uint64
	schemaSearch           text.Editor
	schemaSearchField      ui.Field
	filterMode             databaseFilterMode
	filterAppliedMode      databaseFilterMode
	filterText             text.Editor
	filterField            ui.Field
	filterApplied          string
	filterConditions       []databaseFilterCondition
	filterValues           []text.Editor
	filterValueFields      []ui.Field
	appliedConditions      []databaseFilterCondition
	filterError            string
	dataPanel              databaseDataPanel
	headerFilterFocus      string
	sorts                  []databaseSortSpec
	appliedSorts           []databaseSortSpec
	sortError              string
	columnError            string
	columnWidthSliders     []ui.SliderState
	headerSort             databaseGridSort
	designer               databaseTableDesigner
	duplicate              databaseDuplicateTable
	pageJump               text.Editor
	pagination             pagination.State
	resultTotal            int
	browseSerial           uint64
	paginationRequest      uint64
	browseRunning          bool
	previewRow             int
	previewColumn          int
	previewFormatted       bool
	inspectorTextView      *textview.View // 检查器 JSON 预览的高亮视图状态（构造时创建）
	inspectorRevision      uint64         // 预览内容或格式变化的动作处递增，让 textview 重排
	structureView          databaseStructureView
	structureDatabase      string
	structureTable         string
	structureGeneration    uint64
	structureClient        databaseClient
	structureCompleted     bool
	structureElapsed       time.Duration
	structureFieldRows     [][]string
	structureIndexRows     [][]string
	structureRows          databaseResultSource
	structureTableState    ui.TableState
	structureColumnError   string
	structureIndexError    string
	structureText          string
	structureError         string
	structureSerial        uint64
	structureRunning       bool
	structureCancel        context.CancelFunc
	compare                databaseCompareDialog
	compareSerial          uint64
	compareCancel          context.CancelFunc
	relations              databaseRelationsDialog
	relationsSerial        uint64
	relationsCancel        context.CancelFunc
	aiSQL                  databaseAISQLDialog
	aiSQLSerial            uint64

	sessionProcessResult  dbclient.Result
	sessionStatusResult   dbclient.Result
	sessionProcessRows    [][]string
	sessionStatusRows     [][]string
	sessionProcessTable   ui.TableState
	sessionConnectionID   string
	sessionKill           databaseSessionKill
	sessionKillRunning    bool
	sessionKillCancel     context.CancelFunc
	sessionKillSerial     uint64
	sessionKillError      string
	sessionStatusTable    ui.TableState
	sessionProcessSource  databaseResultSource
	sessionStatusSource   databaseResultSource
	sessionRefreshRunning bool
	sessionRefreshCancel  context.CancelFunc
	sessionRefreshSerial  uint64
	sessionAutoRefresh    bool
	sessionRefreshTimer   *time.Timer
	sessionTimerSerial    uint64
	sessionLastRefresh    time.Time
	sessionRefreshError   string

	page *ui.Page
}

type databaseResultSource struct {
	rows     *[][]string
	numbered bool
}

func (source *databaseResultSource) Len() int {
	if source == nil || source.rows == nil {
		return 0
	}
	return len(*source.rows)
}

func (source *databaseResultSource) Cell(row, column int) string {
	if source == nil || source.rows == nil || row < 0 || row >= len(*source.rows) {
		return ""
	}
	// 行号列在结果源里合成，数据列整体后移一列。
	if source.numbered {
		if column == 0 {
			return strconv.Itoa(row + 1)
		}
		column--
	}
	if column < 0 || column >= len((*source.rows)[row]) {
		return ""
	}
	return (*source.rows)[row][column]
}

// clearResultProjection empties the shared rendering projection. Page data is
// owned by the page slots (dataPage/sqlPage); this only resets what the grid
// shows for the active page, so a caller that just assigned w.result keeps it.
func (w *databaseWindow) clearResultProjection() {
	w.resultView = databaseColumnView{}
	w.displayColumns, w.columnIndexes, w.displayRows = nil, nil, nil
	w.resultFromBrowser = false
	w.resultSelection.Clear()
	w.previewRow, w.previewColumn, w.previewFormatted = -1, 0, true
	w.rows.rows = &w.displayRows
	w.rows.numbered = false
}

// touchDatabaseLastOpened records the open time so the catalog can show a
// relative label. It saves once per open instead of once per render.
func (state *State) touchDatabaseLastOpened(id string) {
	for index := range state.database.profiles {
		if state.database.profiles[index].ID != id {
			continue
		}
		state.database.profiles[index].LastOpenedAt = time.Now().Unix()
		state.save()
		return
	}
}

func (state *State) openDatabaseWindow(profile databaseProfile) {
	state.hostsPanel.stale = true
	state.touchDatabaseLastOpened(profile.ID)
	for _, window := range state.database.windows {
		if window != nil && window.embedded && !window.closed && window.profile.ID == profile.ID {
			state.activateDatabaseTab(window.id)
			return
		}
	}
	state.openDatabaseTab(state.newDatabaseWindow(profile))
}

// newDatabaseWindow builds one embedded tab for a profile without opening or
// dialing it: the caller decides whether the tab connects now — openDatabaseTab
// dials right away, and so does restoreDatabaseTabs since 0.4.68.
func (state *State) newDatabaseWindow(profile databaseProfile) *databaseWindow {
	ctx, cancel := context.WithCancel(context.Background())
	w := &databaseWindow{
		owner: state, profile: profile, ctx: ctx, cancel: cancel, exportFormat: "csv", exportScope: "current", embedded: true,
		id:             databaseWindowPageSeq.Add(1),
		browserSidebar: ui.SplitterState{Pos: 224}, querySplit: ui.SplitterState{Pos: 280},
		inspectorSplit: ui.SplitterState{Ratio: 0.68}, inspectorHidden: true,
		inspectorTextView: &textview.View{},
		pagination:        pagination.State{Page: 1, PageSize: 50},
		schemaTables:      make(map[string][]string), schemaColumns: make(map[string][]string), schemaExpanded: make(map[string]bool), schemaLoaded: make(map[string]bool),
		previewRow: -1, previewColumn: 0, editingCell: -1,
	}
	w.initBrowserSchemaTree()
	w.resetRedisBrowser()
	w.redisMatchField.Bind(&w.redisBrowser.draftPattern)
	w.redisJumpField.Bind(&w.redisBrowser.jump)
	w.redisFormKeyField.Bind(&w.redisBrowser.formKey)
	w.redisFormValueField.Bind(&w.redisBrowser.formValue)
	w.redisFormTTLField.Bind(&w.redisBrowser.formTTL)
	w.redisMonitorChannelField.Bind(&w.redisMonitorChannel)
	w.clearMySQLStructure()
	w.queryField.Bind(&w.query)
	w.favoriteField.Bind(&w.favoriteName)
	w.favoriteStatementField.Bind(&w.favoriteStatement)
	w.library.searchField.Bind(&w.library.search)
	w.folderNameField.Bind(&w.library.folderName)
	w.schemaSearchField.Bind(&w.schemaSearch)
	w.filterField.Bind(&w.filterText)
	w.pagination.Jumper().Bind(&w.pageJump)
	w.rows.rows = &w.displayRows
	w.bindSessionSources()
	w.syncDatabaseLibraryChoices()
	return w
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

func (w *databaseWindow) kindLabel() string {
	m := w.owner.messages.Database
	if w.profile.Kind == dbclient.Redis {
		return m.KindRedis
	}
	return m.KindMySQL
}

func (w *databaseWindow) config() app.Config {
	m, pal := w.owner.messages.Database, w.owner.pal
	base := app.Config{
		Title: fmt.Sprintf(m.WindowTitle, w.profile.Name, w.kindLabel()), Icon: AppIcon(), Tree: &tree,
		Width: 1440, Height: 900, WindowMode: app.WindowCustomTitlebar, TitlebarHeight: TitlebarHeight,
		MinWidth: databaseWindowMinWidth, MinHeight: databaseWindowMinHeight,
		ClearColor: app.Color{Red: float64(pal.workspace.Red), Green: float64(pal.workspace.Green), Blue: float64(pal.workspace.Blue), Alpha: 1},
		Paint:      w.paint, OnKey: w.key, OnPointer: w.pointer, OnClosed: w.dispose, OnWake: w.wake,
		OnShortcut: w.shortcut, TextInput: w.textInput,
	}
	config := desktop.Configure(w.windowPage(), base)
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
	w.lockWrites()
	w.invalidateConnectAttempt()
	w.closeDatabaseImport()
	w.resetSessionState()
	w.resetRedisBrowser()
	w.resetRedisMonitor()
	interruptedExports := w.cancelExports()
	w.cancelCommand()
	w.resetSQLBatch()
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
	w.dataPage, w.sqlPage = newDatabasePageResult(), newDatabasePageResult()
	w.notifyExportInterrupted(interruptedExports)
	w.loadPageResult(w.activePageResult())
	w.clearPendingConfirmationWithNotice()
	w.schemaMode, w.schemaKind, w.schemaDatabase, w.redisCursor = false, "", "", ""
	w.schemaLoading, w.schemaError = false, ""
	w.clearMySQLStructure()
	w.schemaPending = nil
	w.schemaDatabases = nil
	w.schemaTables = make(map[string][]string)
	w.schemaColumns = make(map[string][]string)
	w.schemaCompletionSerial++
	w.closeSQLCompletion()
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
		w.connection, _ = w.owner.shareFrom(s, host, 0)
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
	w.interruptAISQLGeneration()
	w.clearWriteQueue()
	if w.connectDiscard != nil {
		w.connectDiscard()
		w.connectDiscard = nil
	}
	if w.connectCancel != nil {
		w.connectCancel()
	}
	w.connectCtx, w.connectCancel = nil, nil
	w.clientStarting = false
	// 结构派生对话框的旁路查询必须在关连接前取消：client.Close() 会等
	// 命令门禁释放，在途对比/关系查询能把断线拖成界面卡顿。
	if w.compareCancel != nil {
		w.compareCancel()
		w.compareCancel = nil
	}
	if w.relationsCancel != nil {
		w.relationsCancel()
		w.relationsCancel = nil
	}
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
	w.closeDatabaseImport()
	w.lockWrites()
	w.resetSessionState()
	w.clearPendingConfirmationWithNotice()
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
				// A failed attempt installs no client: every status surface reads an
				// installed client as a live connection, so a client returned beside
				// an error is closed and dropped instead of left behind.
				w.client = nil
				w.connectError = w.databaseErrorText(err)
				if client != nil {
					_ = client.Close()
				}
			} else {
				w.schemaTables = make(map[string][]string)
				w.schemaColumns = make(map[string][]string)
				w.schemaCompletionSerial++
				w.closeSQLCompletion()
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

func sameDatabaseClient(left, right databaseClient) bool {
	if left == nil || right == nil {
		return left == nil && right == nil
	}
	lv, rv := reflect.ValueOf(left), reflect.ValueOf(right)
	if lv.Type() != rv.Type() {
		return false
	}
	if lv.Kind() == reflect.Pointer {
		return lv.Pointer() == rv.Pointer()
	}
	return reflect.DeepEqual(left, right)
}

func (w *databaseWindow) clearPendingConfirmation() {
	w.pendingQuery, w.pendingWrite, w.pendingBatch, w.confirmQuery = "", nil, nil, false
	w.confirmTitle, w.confirmMessage = "", ""
	w.confirmGeneration, w.confirmClient, w.confirmSerial = 0, nil, 0
}

func (w *databaseWindow) clearPendingConfirmationWithNotice() {
	if !w.confirmQuery && w.pendingWrite == nil && w.pendingBatch == nil && w.pendingQuery == "" && w.confirmTitle == "" && w.confirmMessage == "" {
		return
	}
	w.clearPendingConfirmation()
	if !w.closed {
		w.failAction(w.owner.messages.Database.ConfirmationStale)
	}
}

func (w *databaseWindow) showWriteConfirmation(title, message, statement string, pending *databasePendingWrite) {
	w.showWriteConfirmationOnTab(w.resultTab(), title, message, statement, pending)
}

func (w *databaseWindow) showWriteConfirmationOnTab(tab databaseBrowserTab, title, message, statement string, pending *databasePendingWrite) {
	w.confirmationSerial++
	w.confirmTitle, w.confirmMessage = title, message
	w.pendingQuery, w.pendingWrite, w.pendingBatch, w.confirmQuery = statement, pending, nil, true
	if pending != nil {
		database, table, columns := w.pageProjection(tab)
		pending.tab = tab
		pending.database, pending.table, pending.columns = database, table, slices.Clone(columns)
		pending.generation = w.generation
		pending.client = w.client
		pending.serial = w.confirmationSerial
	}
	w.confirmGeneration, w.confirmClient, w.confirmSerial = w.generation, w.client, w.confirmationSerial
}

func (w *databaseWindow) showSQLBatchConfirmation(batch *databaseSQLBatch, title, message, statement string) {
	w.confirmationSerial++
	w.confirmTitle, w.confirmMessage = title, message
	w.pendingQuery, w.pendingWrite, w.pendingBatch, w.confirmQuery = statement, nil, batch, true
	w.confirmGeneration, w.confirmClient, w.confirmSerial = w.generation, w.client, w.confirmationSerial
}

func (w *databaseWindow) pendingConfirmationCurrent() bool {
	if !w.confirmQuery || w.client == nil || w.confirmGeneration != w.generation ||
		w.confirmSerial != w.confirmationSerial || !sameDatabaseClient(w.confirmClient, w.client) {
		return false
	}
	if pending := w.pendingWrite; pending != nil {
		if pending.generation != w.generation || pending.serial != w.confirmSerial || !sameDatabaseClient(pending.client, w.client) {
			return false
		}
	}
	if batch := w.pendingBatch; batch != nil {
		if !w.currentSQLBatch(batch) || batch.generation != w.generation || !sameDatabaseClient(batch.client, w.client) {
			return false
		}
	}
	return true
}

func (w *databaseWindow) post(generation uint64, update, discard func()) bool {
	if w.owner.callbacksClosed.Load() {
		if discard != nil {
			discard()
		}
		return true
	}
	run := func() {
		if w.closed || w.owner.callbacksClosed.Load() || generation != w.generation {
			if discard != nil {
				discard()
			}
			return
		}
		update()
	}
	if post := w.owner.post; post != nil {
		post(run)
		return true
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
		w.lockWrites()
		w.invalidateConnectAttempt()
		w.resetSessionState()
		w.connection = nil
		w.cancelCommand()
		w.clearPendingConfirmationWithNotice()
		if w.client != nil {
			_ = w.client.Close()
			w.client = nil
		}
		w.connecting, w.clientStarting = false, false
		w.closeRedisEditorOnDisconnect()
		if status.Err != nil {
			w.connectError = w.databaseErrorText(status.Err)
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
		w.clearPendingConfirmation()
	}
}

func (state *State) pumpDatabaseConnections() {
	for _, w := range state.database.windows {
		w.pumpConnection()
	}
}

func (w *databaseWindow) redisSessionMessage(statement string) string {
	if w.profile.Kind != dbclient.Redis {
		return ""
	}
	switch dbclient.RedisSessionCommand(statement) {
	case "SELECT":
		return w.owner.messages.Database.RedisSelectBlocked
	case "AUTH", "HELLO", "QUIT":
		return w.owner.messages.Database.RedisSessionBlocked
	}
	return ""
}

func (w *databaseWindow) run(statement string) {
	statement = strings.TrimSpace(statement)
	if w.closed || w.queryPageRunning() || w.client == nil || statement == "" {
		return
	}
	if message := w.redisSessionMessage(statement); message != "" {
		w.failAction(message)
		return
	}
	if dbclient.StatementMayWrite(w.profile.Kind, statement) {
		if w.rejectReadOnlyWrite() {
			return
		}
		m := w.owner.messages.Database
		title, message := w.writeConfirmation(m.DestructiveTitle, m.DestructiveMessage)
		w.showWriteConfirmation(title, message, statement, nil)
		w.invalidate()
		return
	}
	w.execute(statement)
}

func (w *databaseWindow) execute(statement string) {
	w.closeSQLCompletion()
	w.sqlAssistNotice = ""
	w.clearPageBrowse(w.resultTab())
	w.executeWith(statement, false, runDatabaseCommand, true, nil)
}

func (w *databaseWindow) executeWith(statement string, schema bool, runner databaseCommandRunner, recordHistory bool, done func()) {
	w.executeWithCompletion(statement, schema, runner, recordHistory, func(err error) {
		if err == nil && done != nil {
			done()
		}
	})
}

func (w *databaseWindow) executeWithCompletion(statement string, schema bool, runner databaseCommandRunner, recordHistory bool, done func(error)) {
	if message := w.redisSessionMessage(statement); message != "" {
		w.failAction(message)
		return
	}
	tab := w.resultTab()
	if dbclient.StatementMayWrite(w.profile.Kind, statement) {
		w.executeWriteOnTab(tab, statement, schema, runner, recordHistory, done)
		return
	}
	w.executeDatabaseCommand(tab, statement, schema, runner, recordHistory, false, done)
}

func (w *databaseWindow) executeWriteWithCompletion(statement string, schema bool, runner databaseCommandRunner, recordHistory bool, done func(error)) bool {
	return w.executeWriteOnTab(w.resultTab(), statement, schema, runner, recordHistory, done)
}

func (w *databaseWindow) executeWriteOnTab(tab databaseBrowserTab, statement string, schema bool, runner databaseCommandRunner, recordHistory bool, done func(error)) bool {
	return w.executeDatabaseCommand(tab, statement, schema, runner, recordHistory, true, done)
}

func (w *databaseWindow) pageRunning(tab databaseBrowserTab) bool {
	if w.dataRunning || w.sqlRunning {
		switch tab {
		case databaseBrowserSQL:
			return w.sqlRunning
		case databaseBrowserData:
			return w.dataRunning
		}
		return false
	}
	return w.running
}

func (w *databaseWindow) activePageRunning() bool {
	return w.pageRunning(w.browserTab)
}

func (w *databaseWindow) dataPageRunning() bool {
	return w.pageRunning(databaseBrowserData)
}

func (w *databaseWindow) queryPageRunning() bool {
	return w.pageRunning(databaseBrowserSQL)
}

func (w *databaseWindow) syncRunning() {
	w.running = w.dataRunning || w.sqlRunning
}

func (w *databaseWindow) startDataTask(cancel context.CancelFunc) uint64 {
	w.dataSerial++
	w.dataCancel = cancel
	w.dataRunning = true
	w.running = true
	return w.dataSerial
}

func (w *databaseWindow) startSQLTask(cancel context.CancelFunc) uint64 {
	w.commandSerial++
	serial := w.commandSerial
	w.commandCancel = cancel
	w.sqlRunning = true
	w.running = true
	return serial
}

func (w *databaseWindow) finishDataTask(serial uint64) {
	if serial != w.dataSerial {
		return
	}
	if w.dataCancel != nil {
		w.dataCancel()
		w.dataCancel = nil
	}
	w.dataRunning = false
	w.syncRunning()
}

func (w *databaseWindow) finishSQLTask(serial uint64) {
	if serial != w.commandSerial {
		return
	}
	if w.commandCancel != nil {
		w.commandCancel()
		w.commandCancel = nil
	}
	w.sqlRunning = false
	w.syncRunning()
}

func (w *databaseWindow) finishPageWrite(tab databaseBrowserTab, serial uint64) {
	if !w.writeRunning || w.writeTab != tab {
		return
	}
	if tab == databaseBrowserSQL && serial != w.commandSerial {
		return
	}
	if tab != databaseBrowserSQL && serial != w.dataSerial {
		return
	}
	w.writeRunning = false
}

func (w *databaseWindow) cancelDataTask() {
	w.dataSerial++
	w.browseSerial++
	if w.dataCancel != nil {
		w.dataCancel()
		w.dataCancel = nil
	}
	if w.writeRunning && w.writeTab != databaseBrowserSQL {
		w.writeRunning = false
	}
	w.dataRunning = false
	w.browseRunning = false
	w.syncRunning()
}

func (w *databaseWindow) cancelSQLTask() {
	if w.sqlBatch != nil && !w.sqlBatch.finished {
		w.cancelSQLBatch()
		return
	}
	w.commandSerial++
	if w.commandCancel != nil {
		w.commandCancel()
		w.commandCancel = nil
	}
	if w.writeRunning && w.writeTab == databaseBrowserSQL {
		w.writeRunning = false
	}
	w.sqlRunning = false
	w.syncRunning()
}

func (w *databaseWindow) cancelActiveCommand() {
	if !w.dataRunning && !w.sqlRunning {
		if w.running {
			w.cancelCommand()
		}
		return
	}
	if w.browserTab == databaseBrowserSQL {
		w.cancelSQLTask()
		return
	}
	w.cancelDataTask()
}

func (w *databaseWindow) cancelDataPageTask() {
	if w.dataRunning {
		w.cancelDataTask()
		return
	}
	if !w.sqlRunning && w.running {
		w.cancelCommand()
	}
}

// clearWriteQueue drops writes that can no longer be safely replayed. Closing
// is silent; a cancelled or switched connection reports the dropped intent.
func (w *databaseWindow) clearWriteQueue() {
	if len(w.writeQueue) == 0 {
		return
	}
	queue := w.writeQueue
	w.writeQueue = nil
	if w.closed {
		return
	}
	reported := make(map[databaseBrowserTab]bool, 2)
	for _, item := range queue {
		if reported[item.tab] {
			continue
		}
		reported[item.tab] = true
		w.setPageActionError(item.tab, w.owner.messages.Database.WriteBusyRetry)
	}
}

// drainWriteQueue replays the oldest confirmed write once the target page and
// any in-flight write are idle. Only the generation is checked: the queue is
// emptied on cancellation and connection switches, so a later serial only
// means another queued write already ran, not that this one went stale.
func (w *databaseWindow) drainWriteQueue() {
	if w.closed || w.client == nil || w.writeRunning || len(w.writeQueue) == 0 {
		return
	}
	for len(w.writeQueue) > 0 {
		item := w.writeQueue[0]
		if w.pageRunning(item.tab) {
			return
		}
		w.writeQueue = w.writeQueue[1:]
		if item.generation != w.generation {
			w.setPageActionError(item.tab, w.owner.messages.Database.WriteBusyRetry)
			continue
		}
		w.executeDatabaseCommand(item.tab, item.statement, item.schema, item.runner, item.recordHistory, true, item.done)
		return
	}
}

func (w *databaseWindow) executeDatabaseCommand(tab databaseBrowserTab, statement string, schema bool, runner databaseCommandRunner, recordHistory, write bool, done func(error)) bool {
	if w.closed || w.client == nil {
		if write && !w.closed {
			w.setPageActionError(tab, w.owner.messages.Database.WriteBusyRetry)
		}
		return false
	}
	if write {
		if w.writeRunning || w.pageRunning(tab) {
			w.writeQueue = append(w.writeQueue, queuedWrite{
				statement: statement, schema: schema, runner: runner, recordHistory: recordHistory,
				done: done, generation: w.generation, tab: tab,
			})
			return true
		}
	} else if w.pageRunning(tab) {
		return false
	}
	w.closeDatabaseImport()
	if write && w.anyExportRunning() {
		w.setPageActionError(tab, w.owner.messages.Database.WriteBusyRetry)
		return false
	}
	if write && w.rejectReadOnlyWriteOn(tab) {
		return false
	}
	// 只有查询页自己的命令能重置批量：数据/结构/会话页命令不得清掉
	// 查询页的批量结果条与选中语句。
	if tab == databaseBrowserSQL {
		w.resetSQLBatch()
	}
	if w.browserTab == tab {
		w.storePageResult(w.pageResult(tab))
	}
	slot := w.pageResult(tab)
	keepGrid, keepSort := slot.table, slot.headerSort
	keepDatabase, keepTable := slot.browseDatabase, slot.browseTable
	keepKind, keepSchemaDatabase, keepCursor := slot.schemaKind, slot.schemaDatabase, slot.redisCursor
	*slot = newDatabasePageResult()
	// 数据页命令完成后的表格与刷新同构：滚动和排序指示保留，选择清空；
	// 查询页的新结果从零开始，不继承上一份结果的网格状态。
	if tab == databaseBrowserData {
		slot.table, slot.headerSort = keepGrid, keepSort
		slot.table.Selection = nil
		slot.table.Select(-1)
	}
	if write && tab == databaseBrowserData {
		slot.browseDatabase, slot.browseTable = keepDatabase, keepTable
	}
	slot.schemaMode = schema
	if schema {
		slot.schemaKind, slot.schemaDatabase, slot.redisCursor = keepKind, keepSchemaDatabase, keepCursor
	}
	if w.browserTab == tab {
		w.loadPageResult(slot)
	}
	client, kind, generation := w.client, w.client.Kind(), w.generation
	ctx, cancel := context.WithCancel(w.ctx)
	var serial uint64
	if tab == databaseBrowserSQL {
		serial = w.startSQLTask(cancel)
	} else {
		serial = w.startDataTask(cancel)
		w.browseRunning = false
	}
	if write {
		w.writeRunning, w.writeTab = true, tab
	}
	started := time.Now()
	w.invalidate()
	go func() {
		result, err := runner(ctx, client, kind, statement, databaseResultLimit)
		taskCurrent := func() bool {
			if tab == databaseBrowserSQL {
				return serial == w.commandSerial
			}
			return serial == w.dataSerial
		}
		finishTask := func() {
			if !taskCurrent() {
				return
			}
			if tab == databaseBrowserSQL {
				w.finishSQLTask(serial)
			} else {
				w.finishDataTask(serial)
				w.browseRunning = false
			}
			if write {
				w.finishPageWrite(tab, serial)
			}
		}
		// Only the command that is still current may reset running; a newer
		// command's state must not be clobbered by a discarded callback.
		discard := func() {
			if w.owner.callbacksClosed.Load() || w.closed || !taskCurrent() {
				return
			}
			finishTask()
		}
		w.post(generation, func() {
			if w.closed || generation != w.generation || !taskCurrent() {
				return
			}
			finishTask()
			slot := w.pageResult(tab)
			slot.elapsed = time.Since(started)
			slot.result = result
			slot.resultColumns = slices.Clone(result.Columns)
			if err != nil {
				slot.error = w.databaseErrorText(err)
			}
			if kind == dbclient.Redis && schema {
				slot.redisCursor = redisCursorValue(result.Cursor)
			}
			if w.browserTab == tab {
				w.loadPageResult(slot)
			}
			if recordHistory {
				w.owner.recordDatabaseHistory(w.profile.ID, kind, statement, err == nil, time.Now())
				w.syncDatabaseLibraryChoices()
			}
			w.invalidate()
			if done != nil {
				done(err)
			}
			w.drainWriteQueue()
		}, discard)
	}()
	return true
}

func runDatabaseCommand(ctx context.Context, client databaseClient, kind dbclient.Kind, statement string, limit int) (dbclient.Result, error) {
	if kind == dbclient.MySQL && !dbclient.MySQLStatementReturnsRows(statement) || kind == dbclient.Redis && dbclient.StatementNeedsConfirmation(kind, statement) {
		return client.Exec(ctx, statement)
	}
	return client.Query(ctx, statement, limit)
}

func (w *databaseWindow) cancelCommand() {
	interruptedExports := w.cancelExports()
	w.commandSerial++
	w.dataSerial++
	w.browseSerial++
	w.clearWriteQueue()
	if w.sqlBatch != nil && !w.sqlBatch.finished {
		w.sqlBatch.canceled = true
		w.finishSQLBatch(w.sqlBatch)
	}
	if w.commandCancel != nil {
		w.commandCancel()
		w.commandCancel = nil
	}
	if w.dataCancel != nil {
		w.dataCancel()
		w.dataCancel = nil
	}
	w.running = false
	w.dataRunning = false
	w.sqlRunning = false
	w.writeRunning = false
	w.browseRunning = false
	w.notifyExportInterrupted(interruptedExports)
}

func (w *databaseWindow) rebuildResultColumns() {
	w.columns = w.columns[:0]
	// 行号列在数据页与查询结果页共用，永远是第一列且不参与排序与筛选。
	w.columns = append(w.columns, components.TableColumn{Title: "#", Width: 56})
	if w.resultFromBrowser {
		w.resultView = databaseNormalizeColumnView(w.resultColumns, w.resultView)
		w.displayColumns = databaseDisplayColumnNames(w.resultColumns, w.resultView)
		w.columnIndexes = databaseDisplayColumnIndexes(w.resultColumns, w.resultView)
		w.displayRows = databaseProjectRows(w.result.Rows, w.columnIndexes)
		for row := range w.displayRows {
			for column, rawIndex := range w.columnIndexes {
				w.displayRows[row][column] = databaseFormatDisplayValue(w.displayRows[row][column], databaseResultIsNull(w.result, row, rawIndex), w.resultView)
			}
		}
		display := 0
		for _, column := range w.resultView.columns {
			if column.hidden {
				continue
			}
			width := column.width
			if width == 0 {
				width = databaseAutoColumnWidth(column.name, w.displayRows, display)
			}
			// 表头同时有排序与筛选两个图标，列太窄会把图标挤出单元格。
			width = max(width, databaseHeaderMinWidth)
			w.columns = append(w.columns, components.TableColumn{
				Title: column.name, Width: float32(width), Sortable: true,
				Filterable: true, Filtered: w.browserConditionApplied(column.name),
			})
			display++
		}
	} else {
		w.displayColumns = slices.Clone(w.resultColumns)
		w.columnIndexes = make([]int, len(w.resultColumns))
		for index := range w.columnIndexes {
			w.columnIndexes[index] = index
		}
		w.displayRows = databaseProjectRows(w.result.Rows, w.columnIndexes)
		// A narrow result lets the table share its width between the columns;
		// a wide one keeps fixed widths and scrolls instead of squeezing every
		// heading into a sliver.
		width := 0.0
		if len(w.resultColumns) > databaseMaxSharedColumns {
			width = max(80, min(360, 760/float64(len(w.resultColumns))))
		}
		for index := range w.resultColumns {
			w.columns = append(w.columns, components.TableColumn{Title: w.resultColumns[index], Width: float32(width), Sortable: false})
		}
	}
	w.rows.rows = &w.displayRows
	w.rows.numbered = true
	// 选择与 Shift 锚点由页槽的表格快照保留；仅空结果或行越界时清掉，
	// 翻页/刷新重建列不会抹掉用户刚选的行。
	if len(w.result.Rows) == 0 || w.table.Selected() >= len(w.result.Rows) {
		w.table.Select(-1)
	}
	// 筛选/翻页/刷新重建后保留用户真实的预览选择；仅在空结果或行越界时清空，
	// 并对列索引做夹紧，避免列数变化时 selectedPreviewCell 取到旧列。
	if len(w.result.Rows) == 0 || w.previewRow >= len(w.result.Rows) {
		w.previewRow, w.previewColumn, w.previewFormatted = -1, 0, true
	} else if w.previewRow >= 0 {
		columns := len(w.displayColumns)
		if !w.resultFromBrowser {
			columns = len(w.resultColumns)
		}
		w.previewColumn = min(max(w.previewColumn, 0), max(columns-1, 0))
	}
}

// browserConditionApplied reports whether the shown rows were loaded with an
// enabled condition on this column, so the header funnel stays on.
func (w *databaseWindow) browserConditionApplied(column string) bool {
	if w.browseTable == "" {
		return false
	}
	for _, condition := range w.appliedConditions {
		if condition.enabled && condition.column == column {
			return true
		}
	}
	return false
}

func (w *databaseWindow) act(id gfx.ID) {
	if w.closed {
		return
	}
	if id == hitDatabaseWindowSQLCompletionDismiss {
		w.dismissSQLCompletion()
		w.invalidate()
		return
	}
	if w.unlockDialog {
		switch id {
		case hitDatabaseWindowUnlockSave:
			w.unlockWrites()
		case hitDatabaseWindowCancel, hitDatabaseWindowClose:
			w.unlockDialog = false
			w.invalidate()
		}
		return
	}
	if w.securityDialog != "" {
		switch id {
		case hitDatabaseWindowSecurityApply:
			w.openSecurityApply()
		case hitDatabaseWindowSecurityApplyConfirm:
			w.confirmSecurityApply()
		case hitDatabaseWindowLock:
			w.lockWrites()
			w.invalidate()
		case hitDatabaseWindowUnlock:
			w.securityDialog, w.securityAck = "", false
			w.openUnlockDialog()
		case hitDatabaseWindowProductionConfirm:
			w.unlockProductionWrites()
		case hitDatabaseWindowProductionLock:
			w.lockProductionWrites()
		case hitDatabaseWindowGateConfirm:
			w.confirmGateToggle()
		case hitDatabaseWindowProductionToggle:
			w.toggleSecurityProduction()
		case hitDatabaseWindowReadOnlyToggle:
			w.toggleSecurityReadOnly()
		case hitDatabaseWindowSecurityClose, hitDatabaseWindowCancel, hitDatabaseWindowClose:
			if w.securityDialog == "gate" {
				w.cancelGateToggleConfirm()
				return
			}
			w.securityDialog, w.securityAck = "", false
			w.invalidate()
		}
		return
	}
	if w.library.folderForm && !w.favoriteDialog {
		w.actLibraryFolder(id)
		return
	}
	if w.library.open && !w.favoriteDialog {
		w.actLibrary(id)
		return
	}
	if w.favoriteDialog {
		switch id {
		case hitDatabaseWindowFavSave, hitDatabaseWindowQueryFormSave:
			w.submitFavorite()
		case hitDatabaseWindowCancel, hitDatabaseWindowClose:
			w.closeFavoriteDialog()
		}
		return
	}
	if w.aiSQL.open {
		switch id {
		case hitDatabaseWindowAISQLClose, hitDatabaseWindowClose:
			w.closeAISQL()
		case hitDatabaseWindowAISQLGenerate:
			w.generateAISQL()
		}
		return
	}
	if w.compare.open {
		if id == hitDatabaseWindowCompareClose || id == hitDatabaseWindowClose {
			w.closeCompareTable()
		}
		return
	}
	if w.relations.open {
		if id == hitDatabaseWindowRelationsClose || id == hitDatabaseWindowClose {
			w.closeRelations()
		}
		return
	}
	if w.sessionKill.open {
		switch id {
		case hitDatabaseWindowSessionKillConfirm:
			w.submitSessionKill()
		case hitDatabaseWindowSessionKillCancel, hitDatabaseWindowClose:
			w.closeSessionKill()
			w.invalidate()
		}
		return
	}
	if w.importDialog != nil {
		switch id {
		case hitDatabaseWindowImportNext:
			w.advanceDatabaseImport()
		case hitDatabaseWindowImportBack:
			w.retreatDatabaseImport()
		case hitDatabaseWindowCancel, hitDatabaseWindowClose:
			w.closeDatabaseImport()
			w.invalidate()
		}
		return
	}
	if w.batchDialog {
		switch id {
		case hitDatabaseWindowBatchSave:
			w.submitBatchDialog()
		case hitDatabaseWindowCancel, hitDatabaseWindowClose:
			w.closeBatchDialog()
		}
		return
	}
	if w.confirmQuery {
		switch id {
		case hitDatabaseWindowConfirm:
			if !w.pendingConfirmationCurrent() {
				staleBatch := w.pendingBatch
				w.clearPendingConfirmation()
				if staleBatch != nil && !staleBatch.finished {
					w.cancelSQLBatch()
				}
				w.failAction(w.owner.messages.Database.ConfirmationStale)
				w.invalidate()
				return
			}
			if pending := w.pendingWrite; pending != nil {
				// 只有写入被受理（已执行或已入队）才关闭确认框，失败时保留供重试。
				if w.executePendingWrite(*pending) {
					w.clearPendingConfirmation()
				}
			} else if w.pendingBatch != nil {
				w.confirmSQLBatchStatement()
			} else {
				statement := w.pendingQuery
				w.clearPendingConfirmation()
				w.execute(statement)
			}
		case hitDatabaseWindowCancel, hitDatabaseWindowClose:
			w.clearPendingConfirmation()
			if w.sqlBatch != nil {
				w.cancelSQLBatch()
			}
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
			case hitDatabaseWindowRedisEditorReload:
				if editor := w.redisEditor; editor != nil && !editor.loading {
					w.loadRedisEditor(editor, editor.pageCursor, editor.offset, nil)
				}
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
	case id == hitDatabaseWindowUnlock:
		w.openUnlockDialog()
	case id == hitDatabaseWindowLock:
		w.lockWrites()
		w.invalidate()
	case id == hitDatabaseWindowProductionBadge, id == hitDatabaseWindowReadOnlyBadge, id == hitDatabaseWindowSecurityPanel:
		w.openSecurityPanel()
	case id == hitDatabaseWindowSecurityApply:
		w.openSecurityApply()
	case id == hitDatabaseWindowProductionUnlock:
		w.openSecurityDialog("production")
	case id == hitDatabaseWindowProductionLock:
		w.lockProductionWrites()
	case id == hitDatabaseWindowRun:
		w.runEditorQuery()
	case id == hitDatabaseWindowSQLFormat:
		w.formatEditorSQL()
	case id == hitDatabaseWindowCancel:
		if w.redisBrowser != nil && w.redisBrowser.form != "" {
			w.closeRedisKeyForm()
			w.invalidate()
			return
		}
		if w.browserTab == databaseBrowserSQL && w.sqlBatch != nil && !w.sqlBatch.finished {
			w.cancelSQLBatch()
		} else {
			w.cancelActiveCommand()
		}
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
	case id == hitDatabaseWindowEditCell:
		w.openCellEditor()
	case id == hitDatabaseWindowAddRow:
		w.openAddRowEditor()
	case id == hitDatabaseWindowBatchSet:
		w.openBatchDialog(databaseBatchModeSet)
	case id == hitDatabaseWindowBatchFindReplace:
		w.openBatchDialog(databaseBatchModeReplace)
	case id == hitDatabaseWindowCopyRow:
		w.copySelectedResultRow()
	case id == hitDatabaseWindowCopyResults:
		w.copyLoadedResults()
	case id == hitDatabaseWindowCopyInsert:
		w.copySelectedResultInsert()
	case id == hitDatabaseWindowDelete:
		w.deleteSelectedResult()
	case id == hitDatabaseWindowImport:
		w.importResultFile()
	case id == hitDatabaseWindowExport:
		w.exportResult(w.exportFormat)
	case id == hitDatabaseWindowFavorite, id == hitDatabaseWindowQuerySave:
		w.toggleFavorite()
	case id == hitDatabaseWindowQueryHistory:
		w.openQueryLibrary()
		w.library.history = true
		w.syncDatabaseLibraryChoices()
		w.invalidate()
	case id == hitDatabaseWindowQueryClear:
		w.setQuery("")
		w.invalidate()
	case id == hitDatabaseWindowClearResults:
		w.clearQueryResults()
		w.invalidate()
	case id == hitDatabaseWindowQueryLibrary:
		w.openQueryLibrary()
	case id == hitDatabaseWindowInspectorToggle:
		w.inspectorHidden = !w.inspectorHidden
		w.invalidate()
	case id == hitDatabaseWindowInspectorClose:
		w.inspectorHidden = true
		w.invalidate()
	case id == hitDatabaseWindowInspectorEdit:
		if w.canEditResult() {
			w.openResultEditor()
		}
	case id == hitDatabaseWindowBrowserRefresh:
		w.refreshBrowserSchema()
	case id == hitDatabaseWindowBrowserFilter:
		w.setDataPanel(databasePanelConditions)
	case id == hitDatabaseWindowBrowserSort:
		w.setDataPanel(databasePanelSorts)
	case id == hitDatabaseWindowBrowserColumns:
		w.setDataPanel(databasePanelColumns)
	case id == hitDatabaseWindowFilterApply:
		w.applyBrowserFilter()
	case id == hitDatabaseWindowFilterReset:
		w.resetBrowserFilter()
	case id == hitDatabaseWindowStructureOpen:
		w.showBrowserStructure()
	case id == hitDatabaseWindowDesigner:
		w.openTableDesigner()
	case id == hitDatabaseWindowDesignerAdd:
		w.addDesignerField()
	case id == hitDatabaseWindowDesignerGenerate:
		w.generateDesignerSQL()
	case id == hitDatabaseWindowDesignerClose:
		w.closeTableDesigner()
	case id.Scope() == hitDatabaseWindowDesignerRemove:
		if index, ok := id.In(hitDatabaseWindowDesignerRemove); ok {
			w.removeDesignerField(index)
		}
	case id.Scope() == hitDatabaseWindowDesignerRestore:
		if index, ok := id.In(hitDatabaseWindowDesignerRestore); ok {
			w.restoreDesignerField(index)
		}
	case id == hitDatabaseWindowDesignerIndexAdd:
		w.addDesignerIndex()
	case id.Scope() == hitDatabaseWindowDesignerIndexRemove:
		if index, ok := id.In(hitDatabaseWindowDesignerIndexRemove); ok {
			w.removeDesignerIndex(index)
		}
	case id.Scope() == hitDatabaseWindowDesignerIndexRestore:
		if index, ok := id.In(hitDatabaseWindowDesignerIndexRestore); ok {
			w.restoreDesignerIndex(index)
		}
	case id == hitDatabaseWindowDuplicate:
		w.openDuplicateTable()
	case id == hitDatabaseWindowDuplicateClose:
		w.closeDuplicateTable()
	case id == hitDatabaseWindowDuplicateGenerate:
		w.generateDuplicateSQL()
	case id == hitDatabaseWindowCopyCell:
		w.copyPreviewCell()
	case id == hitDatabaseWindowPreviewFormat:
		w.previewFormatted = !w.previewFormatted
		w.inspectorRevision++
		w.invalidate()
	case id == hitDatabaseWindowSessionRefresh:
		w.refreshSessions()
	case id == hitDatabaseWindowSessionKill:
		w.openKillSession()
	case id == hitDatabaseWindowCompare:
		w.openCompareTable()
	case id == hitDatabaseWindowRelations:
		w.openRelations()
	case id == hitDatabaseWindowAISQL:
		w.openAISQL()
	case id == hitDatabaseWindowSessionAutoRefresh:
		w.toggleSessionAutoRefresh()
	case id == hitDatabaseWindowRedisMatchApply:
		w.loadRedisKeyspace("0", true)
	case id == hitDatabaseWindowRedisMatchReset:
		w.resetRedisKeyspaceMatch()
	case id == hitDatabaseWindowRedisViewJSON, id == hitDatabaseWindowRedisViewLine, id == hitDatabaseWindowRedisViewRaw:
		if browser := w.redisBrowser; browser != nil {
			view := redisViewJSON
			switch id {
			case hitDatabaseWindowRedisViewLine:
				view = redisViewLine
			case hitDatabaseWindowRedisViewRaw:
				view = redisViewRaw
			}
			if browser.detailView != view {
				browser.detailView = view
				browser.detailJSONRevision++
				w.invalidate()
			}
		}
	case id == hitDatabaseWindowRedisCopyValue:
		w.copyRedisKeyValue()
	case id == hitDatabaseWindowRedisJumpApply:
		w.jumpRedisKeyspacePage()
	case id == hitDatabaseWindowRedisAdd:
		w.openRedisKeyForm("add")
	case id == hitDatabaseWindowRedisRename:
		w.openRedisKeyForm("rename")
	case id == hitDatabaseWindowRedisTTL:
		w.openRedisKeyForm("ttl")
	case id == hitDatabaseWindowRedisDeleteSelected:
		// 动作行已合并到统一删除入口，此分支保留给键盘/测试直达批量路径。
		w.deleteSelectedRedisKeys()
	case id == hitDatabaseWindowRedisFormSave:
		w.submitRedisKeyForm()
	case id == hitDatabaseWindowRedisConsoleClear:
		w.clearRedisConsoleHistory()
	case id == hitDatabaseWindowRedisMonitorStart:
		w.startRedisMonitor()
	case id == hitDatabaseWindowRedisMonitorStop:
		w.stopRedisMonitor()
	case id == hitDatabaseWindowRedisMonitorPause:
		w.toggleRedisMonitorPause()
	case id == hitDatabaseWindowRedisMonitorClear:
		w.clearRedisMonitor()
	case id == hitDatabaseWindowRedisMonitorCopy:
		w.copyRedisMonitor()
	}
}

func (w *databaseWindow) setQuery(statement string) {
	w.closeSQLCompletion()
	w.sqlAssistNotice = ""
	w.query.ReplaceRange(text.Range{Start: 0, End: w.query.RuneCount()}, statement)
}

// stageQueryStatement keeps an existing draft and appends generated SQL after it.
func (w *databaseWindow) stageQueryStatement(statement string) {
	if current := w.query.String(); strings.TrimSpace(current) != "" {
		statement = strings.TrimRight(current, "\n") + "\n\n" + statement
	}
	w.setQuery(statement)
}

func (w *databaseWindow) syncDatabaseLibraryChoices() {
	rows := w.databaseLibraryRows()
	if !slices.ContainsFunc(rows, func(entry databaseLibraryRow) bool { return entry.ID == w.library.selected }) {
		w.library.selected = ""
		if len(rows) > 0 {
			w.library.selected = rows[0].ID
		}
	}
	if w.library.folderChoice != "" {
		if folder, ok := w.owner.databaseFolderByID(w.library.folderChoice); !ok ||
			(databaseFolderGlobal(folder) != (w.library.scopeFilter == databaseLibraryScopeGlobal)) {
			w.library.folderChoice = ""
			w.library.folderOnly = false
		}
	}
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
	// Redis 的选中键由键表维护，主结果表不再承载键空间。
	if w.profile.Kind == dbclient.Redis && w.redisBrowser != nil && w.redisBrowser.selectedSet {
		return w.redisBrowser.selected, true
	}
	if w.schemaMode && (w.schemaKind == "mysql-databases" || w.schemaKind == "mysql-tables") {
		row := w.table.Selected()
		if row >= 0 && row < len(w.result.Rows) && !w.result.ValueTruncated {
			if w.profile.Kind == dbclient.MySQL {
				return databaseResultCell(w.result, row, 0), true
			}
		}
	}
	return "", false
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
		tab := w.resultTab()
		slot := w.pageResult(tab)
		if w.browserTab == tab {
			w.storePageResult(slot)
		}
		slot.schemaDatabase = name
		slot.schemaKind = "mysql-tables"
		if w.browserTab == tab {
			w.schemaDatabase, w.schemaKind = name, "mysql-tables"
		}
		statement := "SHOW TABLES FROM " + quoteMySQLIdentifier(name)
		if w.browserTab == databaseBrowserSQL {
			w.stageQueryStatement(statement)
		}
		w.executeWith(statement, true, runDatabaseCommand, true, nil)
	case "mysql-tables":
		database := w.schemaDatabase
		if database == "" {
			database = w.profile.Database
		}
		w.selectBrowserTable(database, name)
	}
}

func (w *databaseWindow) nextRedisPage() {
	if w.redisCursor == "0" {
		return
	}
	w.loadRedisKeyspace(w.redisCursor, false)
}

func (w *databaseWindow) inspectSelectedMySQLTable() {
	if w.schemaKind != "mysql-tables" {
		return
	}
	name, selected := w.selectedObjectName()
	if !selected || w.client == nil {
		return
	}
	tab := w.resultTab()
	slot := w.pageResult(tab)
	database := slot.schemaDatabase
	if database == "" && w.browserTab == tab {
		database = w.schemaDatabase
	}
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
	w.clearPageBrowse(w.resultTab())
	statement := "TYPE " + quoteRedisArgument(key)
	w.executeWith(statement, false, func(ctx context.Context, client databaseClient, _ dbclient.Kind, _ string, limit int) (dbclient.Result, error) {
		return runRedisKeyInspection(ctx, client, key, limit)
	}, true, nil)
}

func (w *databaseWindow) key(event gfx.KeyEvent) gfx.EventResult {
	if w.closed {
		return gfx.EventResult{Handled: true}
	}
	if _, composing := w.query.Composition(); composing {
		return gfx.EventResult{}
	}
	if w.unlockDialog {
		if event.Key == gfx.KeyEscape && !event.Repeat {
			w.unlockDialog = false
			w.invalidate()
			return gfx.EventResult{Handled: true, Repaint: true}
		}
		return gfx.EventResult{}
	}
	if w.confirmQuery {
		return gfx.EventResult{}
	}
	if w.batchDialog {
		if event.Key == gfx.KeyEscape && !event.Repeat {
			w.closeBatchDialog()
			return gfx.EventResult{Handled: true, Repaint: true}
		}
		return gfx.EventResult{}
	}
	if w.editDialog {
		if event.Key == gfx.KeyEscape && !event.Repeat {
			w.closeRowEditor()
			return gfx.EventResult{Handled: true, Repaint: true}
		}
		return gfx.EventResult{}
	}
	if w.library.folderForm || w.library.open {
		if event.Key == gfx.KeyEscape && !event.Repeat {
			if w.library.folderForm {
				w.library.folderForm = false
			} else {
				w.closeQueryLibrary()
			}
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
	if result, handled := w.sqlCompletionKey(event); handled {
		return result
	}
	if event.Key == gfx.KeyEscape && !event.Repeat {
		if w.activePageRunning() {
			if w.browserTab == databaseBrowserSQL && w.sqlBatch != nil && !w.sqlBatch.finished {
				w.cancelSQLBatch()
			} else {
				w.cancelActiveCommand()
			}
		} else {
			w.close()
		}
		return gfx.EventResult{Handled: true, Repaint: true}
	}
	if w.sqlFormatShortcut(event) {
		return gfx.EventResult{Handled: true, Repaint: true}
	}
	if event.Key == gfx.KeyEnter && event.Modifiers&gfx.ModifierControl != 0 && !event.Repeat {
		w.runEditorQuery()
		return gfx.EventResult{Handled: true, Repaint: true}
	}
	return gfx.EventResult{}
}

func (w *databaseWindow) shortcut(event gfx.KeyEvent) gfx.EventResult {
	if w.closed {
		return gfx.EventResult{Handled: true}
	}
	if _, composing := w.query.Composition(); composing {
		return gfx.EventResult{}
	}
	if w.sqlFormatShortcut(event) {
		return gfx.EventResult{Handled: true, Repaint: true}
	}
	if event.Key == gfx.KeyEnter && event.Modifiers&gfx.ModifierControl != 0 && !event.Release && !event.Repeat {
		w.runEditorQuery()
		return gfx.EventResult{Handled: true, Repaint: true}
	}
	// F5 对齐桌面心智：按当前页签刷新对应数据，不新增命令入口。
	if event.Key == gfx.KeyF5 && !event.Release && !event.Repeat && w.refreshCurrentTab() {
		return gfx.EventResult{Handled: true, Repaint: true}
	}
	if chord, ok := keymap.FromEvent(event); ok && w.owner.shortcuts.actionFor(chord) == shortcutCloseTab {
		if !event.Release && !event.Repeat {
			w.close()
		}
		return gfx.EventResult{Handled: true}
	}
	return gfx.EventResult{}
}

// refreshCurrentTab reruns the data behind the active tab. It reports whether a
// refresh was scheduled, so an unrelated F5 stays unhandled.
func (w *databaseWindow) refreshCurrentTab() bool {
	if w.client == nil || w.closed {
		return false
	}
	switch w.browserTab {
	case databaseBrowserData:
		if w.profile.Kind == dbclient.Redis {
			if w.dataPageRunning() && !w.browseRunning {
				w.cancelDataPageTask()
			}
			w.loadRedisKeyspace("0", true)
			return true
		}
		if w.browseTable == "" {
			return false
		}
		w.browseMySQLData(true)
		return true
	case databaseBrowserSQL:
		return false
	case databaseBrowserStructure:
		database, table := w.structureDatabase, w.structureTable
		if table == "" {
			database, table = w.dataBrowseTarget()
		}
		if table == "" {
			return false
		}
		w.showMySQLStructure(database, table)
		return true
	case databaseBrowserSessions:
		w.refreshSessions()
		return true
	case databaseBrowserMonitor:
		return false
	}
	return false
}

func (w *databaseWindow) pointer(event gfx.PointerEvent) gfx.EventResult {
	if w.closed {
		return gfx.EventResult{Handled: true}
	}
	if result, ok := w.databaseColumnResizePointer(event); ok {
		return result
	}
	if event.Kind == gfx.PointerDown && len(w.resultColumns) > 0 &&
		w.profile.Kind != dbclient.Redis &&
		(event.Button == gfx.PointerButtonPrimary || event.Button == gfx.PointerButtonSecondary) &&
		(w.browserTab == databaseBrowserData || w.browserTab == databaseBrowserSQL) {
		for row := 0; row < len(w.result.Rows); row++ {
			for column := 0; column < len(w.columns); column++ {
				rect, ok := w.table.CellRect(row, column)
				if ok && event.X >= rect.X && event.X < rect.X+rect.Width && event.Y >= rect.Y && event.Y < rect.Y+rect.Height {
					w.previewRow, w.previewColumn = row, max(column-1, 0)
					// JSON 值默认按格式化显示，与 Redis 详情面板一致；非 JSON
					// 值 previewCellJSON 为空，落回原文，「原文」按钮同时禁用。
					w.previewFormatted = true
					// 预览单元格切换会改检查器文本，修订号在真实动作处递增，
					// 让 textview 重排；无交互重绘不得动它。
					w.inspectorRevision++
					w.inspectorHidden = false
					// 筛选/排序/列面板和检查器共用表格下面这块地方：面板开着时点
					// 数据单元格，预览已经指向新值却显示不出来。点数据单元格就是
					// 要看这个值，所以把底部让给检查器；面板只是收起，已应用的
					// 筛选仍在 chips 上，再点工具栏按钮就能展开继续调。行号列
					// （勾选框那一列）不算数据，勾选时不动面板。面板只属于数据页，
					// 查询页点单元格不得关掉数据页的面板。
					if column >= 1 && w.browserTab == databaseBrowserData {
						w.dataPanel = databasePanelNone
					}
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
	if context.ID == hitDatabaseWindowFavTitle || context.ID == hitDatabaseWindowQueryFormName {
		return &app.TextInput{Editor: &w.favoriteName}
	}
	if context.ID == hitDatabaseWindowQueryFormSQL {
		return &app.TextInput{Editor: &w.favoriteStatement}
	}
	if context.ID == hitDatabaseWindowLibrarySearch {
		return &app.TextInput{Editor: &w.library.search}
	}
	if context.ID == hitDatabaseWindowLibraryFormName {
		return &app.TextInput{Editor: &w.library.folderName}
	}
	if context.ID == hitDatabaseWindowBrowserSearch {
		return &app.TextInput{Editor: &w.schemaSearch}
	}
	if context.ID == hitDatabaseWindowFilterText {
		return &app.TextInput{Editor: &w.filterText}
	}
	for index := range w.filterValues {
		if context.ID == hitDatabaseWindowConditionValue.At(index) {
			return &app.TextInput{Editor: &w.filterValues[index]}
		}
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
	wasActive := index >= 0 && w.owner.activeSection == sectionDatabaseView && w.owner.database.activeTab == w.id
	w.closed = true
	w.lockWrites()
	w.resetSessionState()
	w.resetRedisMonitor()
	w.cancel()
	w.invalidateConnectAttempt()
	w.closeAISQL()
	w.cancelCommand()
	w.resetSQLBatch()
	w.closeSQLCompletion()
	w.sqlAssistNotice = ""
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
	w.owner.database.windows = slices.DeleteFunc(w.owner.database.windows, func(other *databaseWindow) bool { return other == w })
	w.owner.afterDatabaseTabClosed(w, index, wasActive)
	w.query = text.Editor{}
	w.favoriteName = text.Editor{}
	w.favoriteStatement = text.Editor{}
	w.favoriteDialog = false
	w.library.search = text.Editor{}
	w.library.folderName = text.Editor{}
	w.library.open = false
	w.library.folderForm = false
	w.clearMySQLStructure()
	w.editFields = nil
	w.clearPendingConfirmation()
	w.closeDatabaseImport()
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
	for len(state.database.windows) > 0 {
		window := state.database.windows[len(state.database.windows)-1]
		window.close()
	}
	state.database.windows = nil
}

func (state *State) databaseSessionByID(id uint32) *Session {
	for _, window := range state.database.windows {
		if !window.closed && window.connection != nil && window.session.ID == id {
			return &window.session
		}
	}
	return nil
}

// databaseConnectionSessions yields the database windows whose own connection
// takes part in the shared authentication prompts. It reports whether the
// caller may keep iterating.
func (state *State) databaseConnectionSessions(yield func(*Session) bool) bool {
	for _, window := range state.database.windows {
		if window.connection != nil && !window.closed {
			if !yield(&window.session) {
				return false
			}
		}
	}
	return true
}

func (state *State) raiseDatabaseAuthentication(session *Session) {
	if state.options.Raise == nil {
		return
	}
	for _, window := range state.database.windows {
		if !window.closed && window.connection != nil && &window.session == session {
			state.options.Raise()
			return
		}
	}
}
