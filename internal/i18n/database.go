package i18n

// DatabaseMessages are the texts of the saved MySQL and Redis profiles, their
// editor and delete confirmation, and the query window opened from a profile.
type DatabaseMessages struct {
	Title, Subtitle, Empty, EmptySub string
	Add, Open, Edit, Delete          string
	Search, CatalogSearchPlaceholder string
	FilterAll, NoMatches, Ungrouped  string
	OpenTabsFmt, NotOpen             string

	// Texts used by the session-manager sidebar and the "new connection" picker.
	SidebarGroup, SidebarEmpty, SidebarSearchPlaceholder         string
	SidebarScopeAll, SidebarScopeHosts, SidebarScopeDatabases    string
	SidebarOpen, SidebarEdit, SidebarTest                        string
	PickerTitle, PickerHosts, PickerDatabases, PickerNewDatabase string

	DialogAddTitle, DialogEditTitle string
	DeleteTitle, DeleteMessage      string
	DeleteConfirm                   string

	Direct, ProfilePassword                                string
	Kind, Name, NamePlaceholder                            string
	Group, GroupPlaceholder, Tags, TagsPlaceholder         string
	Address, AddressPlaceholder                            string
	HostAddress, HostAddressPlaceholder                    string
	Port, PortPlaceholder                                  string
	Database, DatabasePlaceholder                          string
	Username, UsernamePlaceholder                          string
	Password, PasswordKeep                                 string
	Credential, Transport                                  string
	RemoveSavedPassword, OpenAfterSave, SaveBookmark       string
	NavSessions, NavBookmarks, NavHistory                  string
	TypePlannedFmt, CustomPortKeptFmt                      string
	ReadOnlyWarning                                        string
	ProductionHint                                         string
	ErrorPort, ErrorHost, ErrorKindPlanned                 string
	ErrorSaveFmt, EditClosesTabsFmt                        string
	TestConnection, Testing, TestCancel                    string
	TestSuccessFmt, TestCanceled, TestTimeout, TestStale   string
	TestErrorNetwork, TestErrorAuth, TestErrorDatabase     string
	TestErrorTLS, TestErrorSSH, TestErrorProtocol          string
	TestErrorPermission, TestErrorUnknown                  string
	TLS, ServerName                                        string
	ServerNamePlaceholder                                  string
	ReadOnly, ProductionProtection                         string
	UnlockWrites, LockWrites                               string
	UnlockWriteTitle, UnlockWriteMessage                   string
	UnlockOneMinute, UnlockFiveMinutes                     string
	Unlock, WriteUnlockedFmt                               string
	WriteBlocked, ErrorPermissionFmt                       string
	ErrorUnlockDuration                                    string
	ProductionProtectionTitle, ProductionProtectionMessage string
	ProductionBadge, ProductionLockedHint                  string
	ProductionUnlockedFmt, ProductionUnlockAction          string
	ProductionUnlockTitle, ProductionUnlockMessage         string
	ProductionUnlockAck, ProductionWriteBlocked            string
	ProductionLockNow, ProductionDisable                   string
	ProductionDisableAck                                   string
	Writable, ReadOnlyManageTitle                          string
	ReadOnlyDisable, ReadOnlyRestore                       string
	ReadOnlyDisableMessage, ReadOnlyDisableAck             string
	SecurityPanelTitle, SecurityManage                     string
	StateOn, StateOff                                      string
	WritesLocked, WritesAllowed                            string
	CurrentWrite, WriteNeedsConfirm                        string
	WriteReasonNone, WriteReasonReadOnlyFmt                string
	WriteReasonProductionFmt, WriteReasonBothFmt           string
	WriteScopeHint                                         string
	SecuritySettingsHint, TemporaryGrantHint               string
	GrantNotUnlocked, GrantRemainingFmt, LockAllWrites     string
	ApplyTemporaryWrite, ApplyStepTitleFmt                 string
	ApplyReadOnlyMessage, ApplyProductionMessage           string
	ApplyReadOnlyAck, ApplyProductionAck                   string
	AckRequiredHint                                        string
	ProductionStateFmt, ReadOnlyStateFmt                   string
	SecurityWriteStateHint                                 string
	ReadOnlyCatalogOffMessage, ProductionCatalogOffMessage string
	Save, Cancel                                           string

	ErrorName, ErrorNameTaken         string
	ErrorAddress, ErrorLogin          string
	ErrorHostUnavailable              string
	ErrorDatabase, ErrorRedisDatabase string
	ErrorTooMany, ErrorVaultFmt       string
	ErrorPasswordFmt                  string
	ErrorCredentialMissing            string
	ErrorCredentialInUse              string

	SyncScopeDatabases            string
	SyncScopeDatabasesDescription string
	HostDeleteBlockedDatabaseFmt  string

	WindowTitle, Reconnect, Close                                string
	TabMenuClose, TabMenuCloseOthers, TabMenuCloseRight          string
	ConnectionInfoFmt                                            string
	Query, QueryPlaceholder                                      string
	Run, CancelRun, Running                                      string
	Connected, Connecting, ConnectFailed                         string
	ConnectionState                                              string
	QueryFailed                                                  string
	RowsFmt, AffectedFmt, ElapsedFmt                             string
	Truncated                                                    string
	SessionResetAfterTruncation                                  string
	DestructiveTitle, DestructiveMessage                         string
	DestructiveConfirm, ConfirmationStale                        string
	History, Schema                                              string
	ShowDatabases, ShowTables                                    string
	HistoryClear, HistoryOK, HistoryFail                         string
	Favorites, FavoriteAdd, FavoriteRemove                       string
	FavoriteTitle, FavoriteNamePlaceholder                       string
	FavoriteScope, ScopeConnection, ScopeGlobal                  string
	ErrorFavorite                                                string
	QuerySave, QueryLibrary, SavedQueries                        string
	LibraryTitle, LibraryHint                                    string
	LibrarySearchPlaceholder, HistoryTab, SavedTab               string
	LoadQuery, CopyQuery, RenameQuery, DeleteQuery               string
	ClearCurrentHistory, RootFolder                              string
	NewFolder, RenameFolder, DeleteFolder                        string
	FolderTitle, FolderNamePlaceholder                           string
	FolderDeleteMessage                                          string
	EmptyLibrary, NoLibraryMatches                               string
	ErrorFolderName, ErrorFolderLimit                            string
	ErrorQueryTooLong, LoadQueryRunning                          string
	QueryCopied, QueryCopyFailed                                 string
	QueryClear, QueryHistory, QueryHint                          string
	ClearResults                                                 string
	QueryHintReadOnly                                            string
	SQLSplitFailed                                               string
	SQLBatchProgressFmt, SQLBatchPartial                         string
	SQLBatchCanceled                                             string
	SQLStatePending, SQLStateRunning                             string
	SQLStateSucceeded, SQLStateFailed                            string
	SQLStateCanceled, SQLStateSkipped                            string
	SQLFormat, SQLFormatDone, SQLFormatFailed                    string
	SQLFormatTooLong, SQLCompletionHint                          string
	SQLCompletionEmpty, SQLCompletionLimit                       string
	SQLCompletionKeyword, SQLCompletionColumn                    string
	SQLCompletionTable, SQLCompletionDatabase                    string
	Export, ExportedFmt, ExportFailedFmt                         string
	ExportTruncated, ExportSQLUnavailable                        string
	ExportCSVNullHint                                            string
	BrowseData, BrowseBusy, ShowCreate, NextPage                 string
	InspectKey, KeyDetails                                       string
	Keyspace, ScanKeys, EmptyResult                              string
	EditTitle, EditHint, EditUnchanged                           string
	EditRowMessage, EditCellMessage, EditRedisMessage            string
	EditCell, EditRow                                            string
	EditNoRowsAffected, WriteBusyRetry                           string
	ErrorEditResult                                              string
	RowNotUnique, WriteExpectedRowsFmt, WriteMultipleRowsFmt     string
	ErrorRedisTTL                                                string
	DeleteRow, DeleteRowTitle                                    string
	DeleteRowMessage, DeleteKey                                  string
	DeleteKeyTitle, DeleteKeyMessage                             string
	Import, ImportTitle, ImportMessage                           string
	ImportFailedFmt, NullValue                                   string
	ImportFileFmt, ImportMappingHint                             string
	ImportSkip, ImportPreviewTitle, ImportNext                   string
	ImportNoMapping, ImportDuplicateMapping                      string
	ImportInvalidMapping, ImportStale                            string
	AddRow, AddRowTitle, AddRowHint, AddRowMessage               string
	DefaultOption, ValueOption, ErrorAddRow                      string
	SelectAllRows, SelectRow                                     string
	SelectedRowsFmt                                              string
	BatchSet, BatchSetTitle, BatchSetHint                        string
	BatchFindReplace, BatchFindReplaceTitle                      string
	BatchFindReplaceHint, BatchColumn                            string
	BatchFind, BatchReplace                                      string
	BatchCaseSensitive, BatchWholeCell                           string
	BatchNoSelection, BatchTooMany                               string
	BatchNoMatch, BatchNoChanges, BatchFindRequired              string
	BatchDeleteMessageFmt, BatchSetMessageFmt                    string
	BatchReplaceMessageFmt, BatchConflictWarning                 string
	BatchAtomicNote, BatchRollbackFmt, BatchTransactionFailedFmt string
	BatchDoneFmt, BatchRowFmt                                    string
	CopyRow, CopyResults, CopyInsert, Copy                       string
	ResultCopied, ResultCopyFailed                               string
	RedisField, RedisMember, RedisScore                          string
	RedisAdd, RedisPushLeft                                      string
	RedisPushRight, RedisPreviousPage                            string
	RedisEditMessage                                             string
	RedisFieldRequired, RedisMemberRequired                      string
	RedisInvalidScore, RedisSelectItem                           string
	RedisKeyGone                                                 string
	Ready, Disconnected                                          string
	Data, Structure, Sessions                                    string
	SearchObjects, SearchPlaceholder                             string
	Refresh, Filter, FilterPlaceholder                           string
	Apply, Reset, CellPreview                                    string
	CopyCell, CellCopied, CellCopyFailed                         string
	CellInspector, ToggleInspector                               string
	InspectorColumn, InspectorRow, InspectorLength               string
	InspectorEmpty, InspectorEdit, InspectorRowFmt               string
	InspectorFormat                                              string
	InspectorRaw                                                 string
	AllFolders, LibraryNoRun, LibraryPreviewEmpty                string
	Folders                                                      string
	LibraryUpdatedFmt                                            string
	LibraryFooterSavedFmt, LibraryFooterHistoryFmt               string
	Total, RowsPerPage, GoToPage                                 string
	SessionDetails, TableStructure                               string
	SessionClients, ServerStatus                                 string
	AutoRefresh, SessionLastRefreshFmt                           string
	SessionRefreshNever, SessionReadOnlyHint                     string
	KillSession, KillSessionTitle, KillSessionMessage            string
	KillSessionCurrent, SelectSessionHint, SessionId             string
	SessionCommand, ImportStepFmt, ImportBack                    string
	ImportPreviewSQL, ImportExecute, ImportProductionAck         string
	ExportScopeCurrent, ExportScopeFiltered, ExportScopeTable    string
	ExportScopeTruncated, ExportInterrupted                      string
	CompareTables, CompareHint, ComparePickTable                 string
	CompareOnlyLeft, CompareOnlyRight, CompareChanged            string
	CompareEmpty, Relations, RelationsHint                       string
	RelationsOutgoing, RelationsIncoming, RelationsEmpty         string
	AISQL, AISQLTitle, AISQLHint, AISQLPrompt                    string
	AISQLPreview, AISQLGenerate, AISQLRunning                    string
	AISQLUnavailable, AISQLFailed, AISQLPromptRequired           string
	AISQLInterrupted                                             string
	StructureFields, StructureIndexes                            string
	StructureDDL, StructureColumns                               string
	ColumnName, ColumnType, ColumnNullable                       string
	ColumnKey, ColumnDefault                                     string
	ColumnExtra, ColumnComment                                   string
	IndexName, IndexUnique, IndexColumns                         string
	IndexType, IndexComment, Yes, No                             string
	SelectTableHint                                              string
	Sort, Columns, FilterQuick, FilterColumns                    string
	Enabled, Value, FilterValuePlaceholder, Remove               string
	AddSort, SortAscending, SortDescending                       string
	NumberRaw, NumberGrouped, DateRaw, DateISO8601               string
	ResetView, Visible, Frozen, MoveUp, MoveDown                 string
	AutoWidth                                                    string
	CatalogSummaryFmt                                            string
	OpenedJustNow, OpenedMinutesFmt                              string
	OpenedHoursFmt, OpenedDaysFmt, ClearFilters, ClearAll        string
	FilterCountFmt, SortCountFmt                                 string
	StructureFieldsFmt, StructureIndexesFmt                      string
	StructureCountsFmt                                           string
	Designer, DesignerHint, DesignerAddField                     string
	DesignerGenerateSQL, DesignerDiscard                         string
	DesignerChangesFmt, DesignerNeedFields                       string
	DesignerFieldRequired, DesignerNameInvalid                   string
	DesignerTypeInvalid, DesignerDefaultInvalid                  string
	DesignerExtraUnsupported                                     string
	DesignerRemove, DesignerRestore                              string
	DesignerWillRemove, DesignerNoChanges                        string
	DesignerIndexes, DesignerAddIndex                            string
	DesignerIndexName, DesignerIndexColumns                      string
	DesignerIndexUnique, DesignerIndexPrimary                    string
	DesignerIndexNameInvalid                                     string
	DesignerIndexColumnsInvalid                                  string
	DuplicateTable, DuplicateTableHint                           string
	DuplicateTableName, DuplicateTableInvalid                    string
	DuplicateTableWithData                                       string
	AutoRefreshSecondsFmt, SessionLastOKFmt                      string
	FavoriteNote                                                 string
	DeleteScopeConnection, DeleteScopeAddress                    string
	DeleteScopeRemoves, DeleteScopeRemovesValue                  string
	DeleteScopeNoRemote, DeleteScopeNoRemoteValue                string
	DeleteAck                                                    string
	ErrorFilterLimit, ErrorFilterColumn                          string
	ErrorFilterOperator, ErrorFilterJoiner                       string
	ErrorFilterNumber, ErrorSortLimit                            string
	ErrorSortDuplicate, ErrorViewHidden                          string
	RedisMatch, RedisMatchPlaceholder                            string
	RedisKey, RedisNewKey, RedisKeyRequired                      string
	RedisAddTitle, RedisAddMessage                               string
	RedisRename, RedisRenameMessage                              string
	RedisTTL, RedisTTLSeconds, RedisTTLHint                      string
	RedisTTLMessage, RedisInvalidTTL                             string
	RedisInvalidCursor, RedisKeyExists, RedisCursor              string
	RedisScanHint, RedisScanTruncated                            string
	Console, Monitor                                             string
	RedisReadOnly, RedisNeedsConfirm                             string
	RedisConsoleHistory, RedisConsoleEmpty                       string
	RedisMonitorPubSub, RedisMonitorChannel                      string
	RedisMonitorChannelPlaceholder                               string
	RedisMonitorChannelRequired                                  string
	RedisMonitorStart, RedisMonitorStop                          string
	RedisMonitorPause, RedisMonitorResume                        string
	RedisMonitorClear, RedisMonitorCopy                          string
	RedisMonitorEmpty, RedisMonitorHint                          string
	RedisMonitorLinesFmt                                         string
	RedisTerminal, RedisType, RedisTTLColumn                     string
	RedisNoExpiry, RedisSelectKeyHint, RedisCopyKey              string
	RedisCopyValue                                               string
	RedisViewJSON, RedisViewLine, RedisViewRaw                   string
	RedisLengthFmt, RedisElementsFmt                             string
	RedisDeleteMessage, RedisSummaryUnavailable                  string
	RedisDeleteSelected, RedisDeleteSelectedMessage              string
	RedisSessionBlocked, RedisSelectBlocked                      string
	RedisSwitchDatabaseFmt, Actions, BrowseStatsFmt              string
	RowsThisPageFmt, RowsTotalFmt                                string
	RedisCursorHint                                              string
	KindMySQL, KindRedis                                         string
	TabIcon, TabColor, TabIconAuto                               string
	TabIconStyleHint, TabColorHint                               string
}

var englishDatabase = DatabaseMessages{
	Title: "Databases", Subtitle: "Save MySQL and Redis connections and run queries.",
	Empty: "No database profiles yet", EmptySub: "Add a connection to get started.",
	Add: "Add database", Open: "Open", Edit: "Edit", Delete: "Delete",
	Search: "Search", CatalogSearchPlaceholder: "Search name, address, database or tags",
	FilterAll: "All", NoMatches: "No connections match your search.", Ungrouped: "Ungrouped",
	OpenTabsFmt: "Open · %d", NotOpen: "Not open",

	SidebarGroup: "Databases", SidebarEmpty: "No database connections yet", SidebarSearchPlaceholder: "Search hosts or databases",
	SidebarScopeAll: "All", SidebarScopeHosts: "Hosts", SidebarScopeDatabases: "Databases",
	SidebarOpen: "Open", SidebarEdit: "Edit profile", SidebarTest: "Test connection",
	PickerTitle: "New connection", PickerHosts: "Host protocols", PickerDatabases: "Database profiles", PickerNewDatabase: "New database profile…",

	DialogAddTitle: "Add database", DialogEditTitle: "Edit database",
	DeleteTitle: "Delete database", DeleteMessage: "Delete the database profile %q? Its saved password will also be removed from the vault.",
	DeleteConfirm: "Delete",

	Direct: "Direct", ProfilePassword: "Profile password",
	Kind: "Database type", Name: "Name", NamePlaceholder: "e.g. Production database",
	Group: "Group", GroupPlaceholder: "e.g. Production", Tags: "Tags", TagsPlaceholder: "Comma separated",
	Address: "Address (host:port)", AddressPlaceholder: "127.0.0.1:3306",
	HostAddress: "Host address", HostAddressPlaceholder: "127.0.0.1 or ::1",
	Port: "Port", PortPlaceholder: "3306",
	Database: "Database", DatabasePlaceholder: "Database name or Redis index (0–15)",
	Username: "Username", UsernamePlaceholder: "e.g. root",
	Password: "Password", PasswordKeep: "Saved; leave empty to keep it",
	Credential: "Identity", Transport: "Transport",
	RemoveSavedPassword: "Remove saved password", OpenAfterSave: "Open connection after saving", SaveBookmark: "Save connection",
	NavSessions: "Sessions", NavBookmarks: "Bookmarks", NavHistory: "Recent",
	TypePlannedFmt: "Planned types: %s", CustomPortKeptFmt: "Kept the custom port %s.",
	ReadOnlyWarning: "Read-only does not replace database permissions. It applies to this connection's interface and execution gate.",
	ProductionHint:  "Every write asks for confirmation again.",
	ErrorPort:       "Enter a port from 1 to 65535.", ErrorHost: "Enter a valid IPv4, IPv6 or host name.",
	ErrorKindPlanned:  "%s is planned and cannot be saved or connected yet.",
	ErrorSaveFmt:      "Could not save the connection: %s",
	EditClosesTabsFmt: "Saving closes %d open tab(s) for this connection. Reopen it explicitly if needed.",
	TestConnection:    "Test connection", Testing: "Testing…", TestCancel: "Cancel test",
	TestSuccessFmt: "%s reachable · %d ms", TestCanceled: "Test canceled", TestTimeout: "Test timed out after 5 seconds", TestStale: "Configuration changed; test again.",
	TestErrorNetwork:    "Network error: check the host, port and reachability.",
	TestErrorAuth:       "Authentication failed: check the user and password.",
	TestErrorDatabase:   "The database or logical index is not available.",
	TestErrorTLS:        "TLS or certificate verification failed.",
	TestErrorSSH:        "The SSH jump host could not be used.",
	TestErrorProtocol:   "The server protocol did not match the selected type.",
	TestErrorPermission: "The account lacks permission for this check.",
	TestErrorUnknown:    "The connection could not be verified.",
	TLS:                 "Use TLS", ServerName: "TLS server name",
	ServerNamePlaceholder: "Optional; defaults to the address host",
	ReadOnly:              "Read-only", ProductionProtection: "Production protection",
	UnlockWrites: "Unlock writes", LockWrites: "Lock writes", UnlockWriteTitle: "Temporarily unlock writes?",
	UnlockWriteMessage: "Writes are allowed only in this database tab until the timer expires. Reconnecting or closing the tab locks writes again.",
	UnlockOneMinute:    "1 minute", UnlockFiveMinutes: "5 minutes", Unlock: "Unlock", WriteUnlockedFmt: "Writes unlocked · %ds",
	WriteBlocked:       "This connection is read-only. Temporarily unlock writes in this tab before trying again.",
	ErrorPermissionFmt: "The database account was denied permission: %s", ErrorUnlockDuration: "Choose a valid unlock duration.",
	ProductionProtectionTitle: "Confirm production write", ProductionProtectionMessage: "Production protection is enabled. This confirmation is required again for every write operation.",
	ProductionBadge: "Production", ProductionLockedHint: "Production writes are blocked. Temporary unlock lasts 5 minutes and locks again on expiry, reconnect, or tab close.",
	ProductionUnlockedFmt: "Production unlocked · locks in %ds", ProductionUnlockAction: "Unlock 5 minutes",
	ProductionUnlockTitle: "Temporarily unlock production writes?", ProductionUnlockMessage: "The unlock lasts exactly 5 minutes, then locks automatically; reconnecting or closing the tab locks immediately. Every write still needs confirmation.",
	ProductionUnlockAck: "I understand the risk and will only make necessary changes", ProductionWriteBlocked: "Production writes are locked. Temporarily unlock for 5 minutes before trying again.",
	ProductionLockNow: "Lock now", ProductionDisable: "Turn off production protection",
	ProductionDisableAck: "I understand this removes the write confirmation gate for this connection",
	Writable:             "Writable", ReadOnlyManageTitle: "Read-only mode",
	ReadOnlyDisable: "Turn off read-only", ReadOnlyRestore: "Restore read-only",
	ReadOnlyDisableMessage: "Turning off read-only updates this connection's saved profile and immediately allows writes. If this is a production database, the production unlock is still required. Read-only does not replace database permissions.",
	ReadOnlyDisableAck:     "I understand this changes the connection's default read-only setting",
	SecurityPanelTitle:     "Connection security", SecurityManage: "Security",
	StateOn: "On", StateOff: "Off",
	WritesLocked: "Writes locked", WritesAllowed: "Writes allowed",
	CurrentWrite: "Current write", WriteNeedsConfirm: "Allowed · each write still needs confirmation",
	WriteReasonNone:          "No write gate is enabled.",
	WriteReasonReadOnlyFmt:   "%s is on, so writes are blocked.",
	WriteReasonProductionFmt: "%s is on and not temporarily unlocked.",
	WriteReasonBothFmt:       "%s and %s are on; both block writes.",
	WriteScopeHint:           "Temporary access applies to this tab only. It reverts on expiry, reconnect, or close.",
	SecuritySettingsHint:     "Applies to every tab of this connection.",
	TemporaryGrantHint:       "Applies to this tab only.",
	GrantNotUnlocked:         "Locked", GrantRemainingFmt: "%ds left", LockAllWrites: "Lock all now",
	ApplyTemporaryWrite:    "Request temporary write access (2 confirmations)",
	ApplyStepTitleFmt:      "Temporary write access · step %d of 2",
	ApplyReadOnlyMessage:   "Step 1: temporarily allow writes on this read-only connection for 5 minutes. This tab only; it reverts on expiry, reconnect, or close.",
	ApplyProductionMessage: "Step 2: temporarily allow production writes for 5 minutes. Every write still needs confirmation.",
	ApplyReadOnlyAck:       "I understand the read-only gate is temporarily lifted in this tab",
	ApplyProductionAck:     "I understand the risk and will only make necessary changes",
	AckRequiredHint:        "Check the box to continue",
	ProductionStateFmt:     "Production · %s", ReadOnlyStateFmt: "Read-only · %s",
	SecurityWriteStateHint:      "Production protection is on and not temporarily unlocked; read-only gates every write.",
	ReadOnlyCatalogOffMessage:   "Turning off read-only updates the saved profile of %s and immediately allows writes; the confirmation still applies to every write on a protected connection.",
	ProductionCatalogOffMessage: "Turning off production protection removes the write confirmation gate of %s. Every write would then run without the extra confirmation.",
	Save:                        "Save", Cancel: "Cancel",

	ErrorName: "Enter a name.", ErrorNameTaken: "A database profile with this name already exists.",
	ErrorAddress: "Enter host:port with a port from 1 to 65535.", ErrorLogin: "The username or password is too long.",
	ErrorHostUnavailable: "The selected SSH host is missing or is not available for database connections.",
	ErrorDatabase:        "The database name or TLS server name is too long.", ErrorRedisDatabase: "Enter a non-negative Redis database number.",
	ErrorTooMany: "There are too many database profiles.", ErrorVaultFmt: "Could not save the password: %s",
	ErrorPasswordFmt:       "Could not read the saved password: %s",
	ErrorCredentialMissing: "The selected identity or its saved password is missing.",
	ErrorCredentialInUse:   "Change the database profiles that use this identity before deleting it.",

	SyncScopeDatabases:            "Databases",
	SyncScopeDatabasesDescription: "Database connection profiles and their saved passwords.",
	HostDeleteBlockedDatabaseFmt:  "Remove the database profiles using %s before deleting this host.",

	WindowTitle: "%s — %s", Reconnect: "Reconnect", Close: "Close",
	TabMenuClose: "Close tab", TabMenuCloseOthers: "Close Other Database Tabs", TabMenuCloseRight: "Close Database Tabs to the Right",
	ConnectionInfoFmt: "%s · %s",
	KindMySQL:         "MySQL", KindRedis: "Redis",
	TabIcon: "Tab icon", TabColor: "Tab color", TabIconAuto: "Auto",
	TabIconStyleHint: "Auto follows the database type. Presets are generic glyphs and colours, not vendor logos.", TabColorHint: "Choose a theme token; custom colours are not supported.",
	RedisCursorHint: "The cursor is a SCAN protocol value; use the page buttons for everyday browsing.",
	Query:           "Query", QueryPlaceholder: "Enter SQL or a Redis command…",
	Run: "Run", CancelRun: "Cancel", Running: "Running…",
	Connected: "Connected", Connecting: "Connecting…", ConnectFailed: "Connection failed",
	ConnectionState: "Connection",
	QueryFailed:     "Query failed",
	RowsFmt:         "%d rows", AffectedFmt: "%d affected", ElapsedFmt: "%s elapsed",
	Truncated:                   "Results were truncated",
	SessionResetAfterTruncation: "The MySQL connection was reset to stop reading the remaining result; any transaction or session state was discarded.",
	DestructiveTitle:            "Run destructive query?", DestructiveMessage: "This query may modify or delete data. Run it anyway?",
	DestructiveConfirm: "Run anyway", ConfirmationStale: "The connection changed; the previous confirmation was canceled. Start the operation again.",
	History: "History", Schema: "Schema",
	ShowDatabases: "Show databases", ShowTables: "Show tables",
	HistoryClear: "Clear history", HistoryOK: "OK", HistoryFail: "Failed",
	Favorites: "Favorites", FavoriteAdd: "Save query", FavoriteRemove: "Remove saved query",
	FavoriteTitle: "Save query", FavoriteNamePlaceholder: "Query name",
	FavoriteScope: "Scope", ScopeConnection: "This connection", ScopeGlobal: "All connections",
	ErrorFavorite: "Enter a query name and query, and stay within the saved-query limit.",
	QuerySave:     "Save query", QueryLibrary: "Query library", SavedQueries: "Saved queries",
	LibraryTitle: "Query library", LibraryHint: "Local to this connection and database type. Management never runs SQL or adds history.",
	LibrarySearchPlaceholder: "Search names, SQL, folders or status", HistoryTab: "History", SavedTab: "Saved queries",
	LoadQuery: "Load", CopyQuery: "Copy", RenameQuery: "Rename / move", DeleteQuery: "Delete", ClearCurrentHistory: "Clear current history",
	RootFolder: "Root", NewFolder: "New folder", RenameFolder: "Rename folder", DeleteFolder: "Delete folder",
	FolderTitle: "Query folder", FolderNamePlaceholder: "Folder name", FolderDeleteMessage: "Delete this folder? Its saved queries will move to the root folder.", EmptyLibrary: "No entries in this view.", NoLibraryMatches: "No entries match the current search and folder.",
	ErrorFolderName: "Enter a unique folder name.", ErrorFolderLimit: "The folder or local storage limit has been reached.",
	ErrorQueryTooLong: "SQL exceeds the 16 KiB saved-query limit and was not saved.", LoadQueryRunning: "Wait for the running query before loading SQL.",
	QueryCopied: "SQL copied", QueryCopyFailed: "Could not copy SQL",
	QueryClear: "Clear", QueryHistory: "History", QueryHint: "Ctrl+Enter to run", QueryHintReadOnly: "Ctrl+Enter to run · connection is read-only",
	ClearResults:   "Clear results",
	SQLSplitFailed: "SQL contains an unterminated quote or comment; nothing was executed.", SQLBatchProgressFmt: "Statement %d/%d",
	SQLBatchPartial: "Batch stopped after a failure; later statements were skipped.", SQLBatchCanceled: "Batch canceled; already completed results were kept.",
	SQLStatePending: "Pending", SQLStateRunning: "Running", SQLStateSucceeded: "Succeeded", SQLStateFailed: "Failed", SQLStateCanceled: "Canceled", SQLStateSkipped: "Skipped",
	SQLFormat: "Format SQL", SQLFormatDone: "SQL formatted without executing it.", SQLFormatFailed: "SQL could not be formatted safely; the original text was kept.",
	SQLFormatTooLong: "SQL exceeds the 64 KiB formatting limit and was not changed.", SQLCompletionHint: "Completion uses only loaded schema objects and fixed SQL keywords; it never runs hidden queries.",
	SQLCompletionEmpty: "No completion matches the current context.", SQLCompletionLimit: "Completion results are limited to 50 entries.",
	SQLCompletionKeyword: "Keyword", SQLCompletionColumn: "Column", SQLCompletionTable: "Table", SQLCompletionDatabase: "Database",
	Export: "Export results", ExportedFmt: "Results exported to %s", ExportFailedFmt: "Could not export results: %s",
	ExportTruncated: "Results contain truncated cell values and were not exported. Narrow the query or increase the client limit.", ExportSQLUnavailable: "SQL export requires MySQL and a currently browsed table.",
	ExportScopeCurrent: "Current", ExportScopeFiltered: "Filtered", ExportScopeTable: "Table",
	ExportScopeTruncated: "The scoped export hit the row limit; narrow the filter or export from the server.",
	ExportInterrupted:    "The export was canceled because the connection changed; start it again.",
	CompareTables:        "Compare", CompareHint: "Differences against another table in the same database; read-only.",
	ComparePickTable: "Compare with", CompareOnlyLeft: "Only here", CompareOnlyRight: "Only there",
	CompareChanged: "Changed", CompareEmpty: "No differences.",
	Relations: "Relations", RelationsHint: "Foreign keys from information_schema; read-only.",
	RelationsOutgoing: "Keys defined here", RelationsIncoming: "Referenced by", RelationsEmpty: "No foreign keys.",
	AISQL: "AI", AISQLTitle: "Generate SQL with AI",
	AISQLHint:   "Describe the statement; the result is written to the query editor and is not executed.",
	AISQLPrompt: "Requirement", AISQLPreview: "Generated SQL",
	AISQLGenerate: "Generate", AISQLRunning: "Generating…",
	AISQLUnavailable: "No AI model is enabled. Choose a model in AI settings first.",
	AISQLFailed:      "The model returned no SQL.", AISQLPromptRequired: "Describe what the statement should do.",
	AISQLInterrupted:  "The connection changed; AI SQL generation was canceled. Generate again.",
	ExportCSVNullHint: "CSV/TSV write NULL as \\N (MySQL convention); empty fields are empty strings and import back unchanged.",
	BrowseData:        "Browse data", BrowseBusy: "The connection is busy; wait for the current operation to finish before changing pages.", ShowCreate: "Show create table", NextPage: "Next page",
	InspectKey: "Inspect key", KeyDetails: "Key details",
	Keyspace: "Keyspace", ScanKeys: "Scan keys", EmptyResult: "No results",
	EditTitle: "Edit result", EditHint: "Changes target the selected row by its primary or unique key. Rows that cannot be uniquely identified are blocked.",
	EditUnchanged: "No values changed.", EditRowMessage: "Update the selected row in %s?", EditCellMessage: "Update this cell in %s?", EditRedisMessage: "Update Redis key %q and keep its remaining TTL?",
	EditCell: "Edit cell", EditRow: "Edit row",
	EditNoRowsAffected: "No rows were updated. Rows with the same displayed values may have changed; refresh and retry.", WriteBusyRetry: "The connection is busy or unavailable; retry the write.",
	ErrorEditResult: "The selected result row cannot be edited safely.", ErrorRedisTTL: "The Redis key TTL is invalid or has expired.",
	RowNotUnique: "This row cannot be targeted safely: no usable primary/unique key is available and another loaded row has identical values. Refresh or add a unique key before writing.", WriteExpectedRowsFmt: "Expected to affect %d row(s).", WriteMultipleRowsFmt: "The statement affected %d rows instead of 1; refresh and check the data.",
	DeleteRow: "Delete row", DeleteRowTitle: "Delete matching rows?", DeleteRowMessage: "Delete the selected row in %s?",
	DeleteKey: "Delete key", DeleteKeyTitle: "Delete Redis key?", DeleteKeyMessage: "Delete Redis key %q?",
	Import: "Import CSV/TSV/JSON/JSONL", ImportTitle: "Import rows", ImportMessage: "Insert %d rows into %s? CSV/TSV empty fields and JSON/JSONL null values become SQL NULL.",
	ImportFailedFmt: "Could not import rows: %s", NullValue: "NULL",
	ImportFileFmt: "File: %s · %d rows · %d columns", ImportMappingHint: "Map each source column to a loaded table field or skip it. CSV/TSV \\N fields and JSON/JSONL null values become SQL NULL; empty fields stay empty strings.",
	ImportSkip: "Skip", ImportPreviewTitle: "Preview", ImportNext: "Next",
	ImportNoMapping: "Map at least one source column to a table field.", ImportDuplicateMapping: "Each table field can be mapped only once.",
	ImportInvalidMapping: "Choose target fields from the current table's loaded columns.", ImportStale: "The table, columns or connection changed; reopen the file and review the import again.",
	AddRow: "Add row", AddRowTitle: "Add row", AddRowHint: "Leave a field empty to use its database default or auto-increment value. Select NULL to insert SQL NULL explicitly.",
	AddRowMessage: "Insert this row into %s?",
	DefaultOption: "Default", ValueOption: "Value", ErrorAddRow: "The row cannot be inserted safely.",
	SelectAllRows: "Select all rows", SelectRow: "Select row", SelectedRowsFmt: "%d selected",
	BatchSet: "Batch edit", BatchSetTitle: "Batch edit selected rows", BatchSetHint: "Set one field to the same value or NULL in the selected rows on this page.",
	BatchFindReplace: "Find / replace", BatchFindReplaceTitle: "Find / replace in selected rows", BatchFindReplaceHint: "Replace text in one field for the selected rows on this page.",
	BatchColumn: "Field", BatchFind: "Find", BatchReplace: "Replace with", BatchCaseSensitive: "Case sensitive", BatchWholeCell: "Whole cell",
	BatchNoSelection: "Select at least one row on this page.", BatchTooMany: "A batch can contain at most 200 rows.",
	BatchNoMatch: "No selected rows match the find text.", BatchNoChanges: "The selected rows already have these values.", BatchFindRequired: "Enter text to find.",
	BatchDeleteMessageFmt: "Delete selected rows from %s (%d)?", BatchSetMessageFmt: "In %s, set %s to %s in %d selected rows?",
	BatchReplaceMessageFmt: "In %s, replace %q with %q in %s in %d selected rows?", BatchConflictWarning: "Some selected rows have identical identifying values and cannot be targeted safely.",
	BatchAtomicNote: "All statements run in one transaction; any failure rolls back the whole batch.", BatchRollbackFmt: "Batch rolled back after %s: %s. No rows were changed.", BatchTransactionFailedFmt: "Batch transaction failed: %s. Refresh and check the data before retrying.",
	BatchDoneFmt: "%d statements completed.", BatchRowFmt: "row %d",
	CopyRow: "Copy row", CopyResults: "Copy results", CopyInsert: "Copy INSERT", Copy: "Copy", ResultCopied: "Results copied", ResultCopyFailed: "Could not copy results",
	RedisField: "Field", RedisMember: "Member", RedisScore: "Score", RedisAdd: "Add",
	RedisPushLeft: "Push left", RedisPushRight: "Push right", RedisPreviousPage: "Previous page",
	RedisEditMessage:   "Apply this change to Redis %s key %q?",
	RedisFieldRequired: "Enter a field name.", RedisMemberRequired: "Enter a member.", RedisInvalidScore: "Enter a finite numeric score.",
	RedisSelectItem: "Select an item to change.", RedisKeyGone: "The Redis key no longer exists.",
	Ready: "Ready", Disconnected: "Disconnected",
	Data: "Data", Structure: "Structure", Sessions: "Sessions",
	SearchObjects: "Database objects", SearchPlaceholder: "Filter databases and tables",
	Refresh: "Refresh", Filter: "Filter", FilterPlaceholder: "Filter all columns",
	Apply: "Apply", Reset: "Reset", CellPreview: "Cell preview",
	CopyCell: "Copy cell", CellCopied: "Cell copied", CellCopyFailed: "Could not copy cell",
	CellInspector: "Cell inspector", ToggleInspector: "Show or hide the cell inspector",
	InspectorColumn: "Column", InspectorRow: "Row", InspectorLength: "Length", InspectorEmpty: "Select a cell to inspect its value", InspectorEdit: "Edit row",
	InspectorRowFmt: "Row %d · %s %s", InspectorFormat: "Format", InspectorRaw: "Raw",
	AllFolders: "All", LibraryNoRun: "No execution", LibraryPreviewEmpty: "Select a query to preview its SQL", Folders: "Folders",
	LibraryUpdatedFmt: "Updated %s", LibraryFooterSavedFmt: "Current connection · %s · %d saved queries", LibraryFooterHistoryFmt: "Current connection · %s · %d history entries",
	Total: "Total", RowsPerPage: "Rows per page", GoToPage: "Go to page",
	SessionDetails: "Session details", TableStructure: "Table structure",
	SessionClients: "Clients", ServerStatus: "Server status", AutoRefresh: "Auto refresh",
	SessionLastRefreshFmt: "Last success: %s", SessionRefreshNever: "Not refreshed yet",
	SessionReadOnlyHint: "Kill session still respects the read-only lock and the production confirmation.",
	KillSession:         "Kill session", KillSessionTitle: "Kill session?",
	KillSessionMessage: "The server disconnects client %s immediately; unsaved work on that connection is lost.",
	KillSessionCurrent: "This is the session this window is using.",
	SelectSessionHint:  "Select a client row to kill that session.",
	SessionId:          "Id", SessionCommand: "Command",
	ImportStepFmt: "Step %d of %d", ImportBack: "Back",
	ImportPreviewSQL: "Statement preview", ImportExecute: "Execute",
	ImportProductionAck: "This is a production connection; I understand the import writes rows.",
	StructureFields:     "Fields", StructureIndexes: "Indexes", StructureDDL: "Create statement", StructureColumns: "Table columns",
	ColumnName: "Field", ColumnType: "Type", ColumnNullable: "Null", ColumnKey: "Key", ColumnDefault: "Default", ColumnExtra: "Extra", ColumnComment: "Comment",
	IndexName: "Index name", IndexUnique: "Unique", IndexColumns: "Columns", IndexType: "Type", IndexComment: "Comment", Yes: "Yes", No: "No",
	SelectTableHint: "Select a table to browse its data and structure.",
	Sort:            "Sort", Columns: "Columns", FilterQuick: "Quick filter", FilterColumns: "Column conditions",
	Enabled: "Enabled", Value: "Value", FilterValuePlaceholder: "Filter value", Remove: "Remove",
	AddSort: "Add sort", SortAscending: "Ascending", SortDescending: "Descending",
	NumberRaw: "Original numbers", NumberGrouped: "Grouped numbers", DateRaw: "Original dates", DateISO8601: "ISO 8601 dates",
	ResetView: "Reset view", Visible: "Visible", Frozen: "Frozen", MoveUp: "Move up", MoveDown: "Move down", AutoWidth: "Auto width",
	CatalogSummaryFmt: "Showing %d of %d", ClearFilters: "Clear filters", ClearAll: "Clear all",
	OpenedJustNow: "Just now", OpenedMinutesFmt: "%dm ago", OpenedHoursFmt: "%dh ago", OpenedDaysFmt: "%dd ago",
	FilterCountFmt: "Filter %d", SortCountFmt: "Sort %d",
	StructureFieldsFmt: "%d fields", StructureIndexesFmt: "%d indexes", StructureCountsFmt: "%d fields · %d indexes",
	Designer: "Table designer", DesignerHint: "The designer only generates ALTER statements. Nothing runs until you execute them in the query tab.",
	DesignerAddField: "Add column", DesignerGenerateSQL: "Generate SQL (no execution)", DesignerDiscard: "Discard changes",
	DesignerChangesFmt: "%d added · %d modified · %d removed", DesignerNeedFields: "Column information is not loaded yet",
	DesignerFieldRequired: "column name is required", DesignerNameInvalid: "column name %q is not valid",
	DesignerTypeInvalid: "column type %q is not valid", DesignerDefaultInvalid: "default expression %q is not valid",
	DesignerExtraUnsupported: "column extra %q cannot be rebuilt by the designer; edit the column with SQL",
	DesignerRemove:           "Remove", DesignerRestore: "Restore", DesignerWillRemove: "will be dropped", DesignerNoChanges: "no changes to generate",
	DesignerIndexes: "Indexes", DesignerAddIndex: "Add index", DesignerIndexName: "Index name",
	DesignerIndexColumns: "Index columns (comma separated)", DesignerIndexUnique: "Unique",
	DesignerIndexPrimary:     "Primary key columns can only change their column list",
	DesignerIndexNameInvalid: "index name %q is not valid", DesignerIndexColumnsInvalid: "index columns %q are not valid",
	DuplicateTable: "Duplicate table", DuplicateTableHint: "Generates CREATE TABLE ... LIKE; nothing runs until you execute it in the query tab.",
	DuplicateTableName: "New table name", DuplicateTableInvalid: "Enter a valid table name different from the source.",
	DuplicateTableWithData: "Copy rows",
	AutoRefreshSecondsFmt:  "Auto refresh · %ds", SessionLastOKFmt: "%s · read-only view",
	FavoriteNote:          "Saved to the local query library only; nothing is executed.",
	DeleteScopeConnection: "Connection", DeleteScopeAddress: "Address",
	DeleteScopeRemoves: "Removes", DeleteScopeRemovesValue: "The local bookmark, saved password, and this connection's query history and saved queries.",
	DeleteScopeNoRemote: "Does not run", DeleteScopeNoRemoteValue: "DROP DATABASE, DROP TABLE, or any remote write.",
	DeleteAck:        "I understand only the local connection is deleted",
	ErrorFilterLimit: "At most 20 filter conditions are allowed.", ErrorFilterColumn: "Choose a field from the current result.",
	ErrorFilterOperator: "Choose a supported filter operator.", ErrorFilterJoiner: "Conditions must be joined with AND or OR.",
	ErrorFilterNumber: "Enter a finite number for this comparison.", ErrorSortLimit: "At most three sort fields are allowed.",
	ErrorSortDuplicate: "Each sort field can be used only once.", ErrorViewHidden: "At least one column must remain visible.",
	RedisMatch: "MATCH", RedisMatchPlaceholder: "e.g. user:*",
	RedisKey: "Key", RedisNewKey: "New key", RedisKeyRequired: "Enter a valid Redis key.",
	RedisAddTitle: "Add Redis string key", RedisAddMessage: "Create Redis string key %q? An existing key will not be overwritten.",
	RedisRename: "Rename", RedisRenameMessage: "Rename Redis key %q to %q? The target key will not be overwritten.",
	RedisTTL: "TTL", RedisTTLSeconds: "TTL in seconds (0 keeps the key)", RedisTTLHint: "Set a new expiry in seconds, or 0 to remove the current expiry.",
	RedisTTLMessage: "Set Redis key %q TTL to %d seconds?", RedisInvalidTTL: "Enter a non-negative whole number of seconds.",
	RedisInvalidCursor: "Enter a valid non-negative Redis cursor.", RedisKeyExists: "The Redis key already exists or no longer exists.", RedisCursor: "Cursor",
	RedisScanHint: "SCAN is not a snapshot; results can contain duplicates or omit keys.", RedisScanTruncated: "Scan or key-tree limit reached. Narrow MATCH or jump to another cursor; the tree may be incomplete.",
	Console: "Console", Monitor: "Monitor", RedisReadOnly: "Read-only", RedisNeedsConfirm: "Needs confirmation",
	RedisConsoleHistory: "Recent commands", RedisConsoleEmpty: "No commands yet.",
	RedisMonitorPubSub: "PubSub", RedisMonitorChannel: "Channel", RedisMonitorChannelPlaceholder: "e.g. events",
	RedisMonitorChannelRequired: "Enter a channel name.",
	RedisMonitorStart:           "Start", RedisMonitorStop: "Stop", RedisMonitorPause: "Pause", RedisMonitorResume: "Resume",
	RedisMonitorClear: "Clear", RedisMonitorCopy: "Copy",
	RedisMonitorEmpty:    "No monitor lines yet.",
	RedisMonitorHint:     "MONITOR streams every command the server handles; stop it when you are done.",
	RedisMonitorLinesFmt: "%d lines",
	RedisTerminal:        "Terminal", RedisType: "Type", RedisTTLColumn: "TTL",
	RedisNoExpiry: "No expiry", RedisSelectKeyHint: "Click a key to view its value · double-click to edit", RedisCopyKey: "Copy key name",
	RedisCopyValue: "Copy value",
	RedisViewJSON:  "JSON", RedisViewLine: "Line", RedisViewRaw: "Raw",
	RedisLengthFmt: "Length: %d bytes", RedisElementsFmt: "%d elements",
	RedisDeleteMessage: "Delete key %s?", RedisSummaryUnavailable: "Type/TTL unavailable (EVAL disabled)",
	RedisDeleteSelected: "Delete selected", RedisDeleteSelectedMessage: "Delete %d selected Redis keys?",
	RedisSessionBlocked:    "AUTH, HELLO, and QUIT cannot run in the query console because they change the shared Redis connection.",
	RedisSelectBlocked:     "Switch Redis databases from the db list so the browser and connection stay in sync.",
	RedisSwitchDatabaseFmt: "Switched to db%d", Actions: "Actions",
	BrowseStatsFmt:  "Rows: %d Total: %d Editable: %dx",
	RowsThisPageFmt: "%d rows", RowsTotalFmt: "Total: %d",
}

var russianDatabase = DatabaseMessages{
	Title: "Базы данных", Subtitle: "Сохраняйте подключения MySQL и Redis и выполняйте запросы.",
	Empty: "Профилей баз данных ещё нет", EmptySub: "Добавьте подключение, чтобы начать.",
	Add: "Добавить базу данных", Open: "Открыть", Edit: "Изменить", Delete: "Удалить",
	Search: "Поиск", CatalogSearchPlaceholder: "Поиск по названию, адресу, базе данных или тегам",
	FilterAll: "Все", NoMatches: "Нет подключений, соответствующих запросу.", Ungrouped: "Без группы",
	OpenTabsFmt: "Открыто · %d", NotOpen: "Не открыто",

	SidebarGroup: "Базы данных", SidebarEmpty: "Подключений к базам данных ещё нет", SidebarSearchPlaceholder: "Поиск по хостам или базам данных",
	SidebarScopeAll: "Все", SidebarScopeHosts: "Хосты", SidebarScopeDatabases: "Базы данных",
	SidebarOpen: "Открыть", SidebarEdit: "Изменить профиль", SidebarTest: "Проверить подключение",
	PickerTitle: "Новое подключение", PickerHosts: "Протоколы хостов", PickerDatabases: "Профили баз данных", PickerNewDatabase: "Новый профиль базы данных…",

	DialogAddTitle: "Добавить базу данных", DialogEditTitle: "Изменить базу данных",
	DeleteTitle: "Удалить базу данных", DeleteMessage: "Удалить профиль базы данных %q? Сохранённый пароль также будет удалён из хранилища.",
	DeleteConfirm: "Удалить",

	Direct: "Напрямую", ProfilePassword: "Пароль профиля",
	Kind: "Тип базы данных", Name: "Название", NamePlaceholder: "например, Продакшен-база",
	Group: "Группа", GroupPlaceholder: "например, Продакшен", Tags: "Теги", TagsPlaceholder: "Через запятую",
	Address: "Адрес (хост:порт)", AddressPlaceholder: "127.0.0.1:3306",
	HostAddress: "Адрес хоста", HostAddressPlaceholder: "127.0.0.1 или ::1",
	Port: "Порт", PortPlaceholder: "3306",
	Database: "База данных", DatabasePlaceholder: "Имя базы данных или индекс Redis (0–15)",
	Username: "Имя пользователя", UsernamePlaceholder: "например, root",
	Password: "Пароль", PasswordKeep: "Сохранён; оставьте пустым, чтобы не менять",
	Credential: "Удостоверение", Transport: "Транспорт",
	RemoveSavedPassword: "Удалить сохранённый пароль", OpenAfterSave: "Открыть подключение после сохранения", SaveBookmark: "Сохранить подключение",
	NavSessions: "Сеансы", NavBookmarks: "Закладки", NavHistory: "Недавние",
	TypePlannedFmt: "Планируемые типы: %s", CustomPortKeptFmt: "Сохранён пользовательский порт %s.",
	ReadOnlyWarning: "Режим «только чтение» не заменяет права базы данных. Он действует только в интерфейсе и механизме выполнения этого подключения.",
	ProductionHint:  "Для каждой записи потребуется повторное подтверждение.",
	ErrorPort:       "Введите порт от 1 до 65535.", ErrorHost: "Введите корректный IPv4, IPv6 или имя хоста.",
	ErrorKindPlanned:  "%s запланирован и пока не может быть сохранён или подключён.",
	ErrorSaveFmt:      "Не удалось сохранить подключение: %s",
	EditClosesTabsFmt: "Сохранение закроет открытые вкладки этого подключения (%d). При необходимости откройте их снова.",
	TestConnection:    "Проверить подключение", Testing: "Проверка…", TestCancel: "Отменить проверку",
	TestSuccessFmt: "%s доступен · %d мс", TestCanceled: "Проверка отменена", TestTimeout: "Проверка не завершилась за 5 секунд", TestStale: "Конфигурация изменилась; проверьте снова.",
	TestErrorNetwork:    "Сетевая ошибка: проверьте хост, порт и доступность.",
	TestErrorAuth:       "Ошибка аутентификации: проверьте пользователя и пароль.",
	TestErrorDatabase:   "База данных или логический индекс недоступны.",
	TestErrorTLS:        "Ошибка TLS или проверки сертификата.",
	TestErrorSSH:        "Не удалось использовать промежуточный SSH-хост.",
	TestErrorProtocol:   "Протокол сервера не соответствует выбранному типу.",
	TestErrorPermission: "У учётной записи нет прав для этой проверки.",
	TestErrorUnknown:    "Не удалось проверить подключение.",
	TLS:                 "Использовать TLS", ServerName: "Имя сервера TLS",
	ServerNamePlaceholder: "Необязательно; по умолчанию используется хост из адреса",
	ReadOnly:              "Только чтение", ProductionProtection: "Защита продакшена",
	UnlockWrites: "Разблокировать запись", LockWrites: "Заблокировать запись", UnlockWriteTitle: "Временно разблокировать запись?",
	UnlockWriteMessage: "Запись разрешена только в этой вкладке базы данных до истечения таймера. Повторное подключение или закрытие вкладки снова блокирует запись.",
	UnlockOneMinute:    "1 минута", UnlockFiveMinutes: "5 минут", Unlock: "Разблокировать", WriteUnlockedFmt: "Запись разблокирована · %d с",
	WriteBlocked:       "Это подключение доступно только для чтения. Временно разблокируйте запись в этой вкладке и повторите попытку.",
	ErrorPermissionFmt: "Учётной записи базы данных отказано в разрешении: %s", ErrorUnlockDuration: "Выберите корректную длительность разблокировки.",
	ProductionProtectionTitle: "Подтвердите запись в продакшен", ProductionProtectionMessage: "Включена защита продакшена. Это подтверждение требуется для каждой операции записи.",
	ProductionBadge: "Продакшен", ProductionLockedHint: "Запись в продакшен заблокирована. Временная разблокировка действует 5 минут и снова блокирует запись при истечении срока, переподключении или закрытии вкладки.",
	ProductionUnlockedFmt: "Продакшен разблокирован · блокировка через %d с", ProductionUnlockAction: "Разблокировать на 5 минут",
	ProductionUnlockTitle: "Временно разблокировать запись в продакшен?", ProductionUnlockMessage: "Разблокировка действует ровно 5 минут, затем блокировка включается автоматически; переподключение или закрытие вкладки блокирует её сразу. Каждая запись всё равно требует подтверждения.",
	ProductionUnlockAck: "Я понимаю риск и внесу только необходимые изменения", ProductionWriteBlocked: "Запись в продакшен заблокирована. Временно разблокируйте её на 5 минут и повторите попытку.",
	ProductionLockNow: "Заблокировать сейчас", ProductionDisable: "Отключить защиту продакшена",
	ProductionDisableAck: "Я понимаю, что это отключает подтверждение записи для этого подключения",
	Writable:             "Доступно для записи", ReadOnlyManageTitle: "Режим только чтения",
	ReadOnlyDisable: "Отключить режим только чтения", ReadOnlyRestore: "Восстановить режим только чтения",
	ReadOnlyDisableMessage: "Отключение режима только чтения обновляет сохранённый профиль этого подключения и сразу разрешает запись. Если это продакшен-база, разблокировка продакшена всё равно потребуется. Режим только чтения не заменяет права базы данных.",
	ReadOnlyDisableAck:     "Я понимаю, что это изменяет режим только чтения по умолчанию для подключения",
	SecurityPanelTitle:     "Безопасность подключения", SecurityManage: "Безопасность",
	StateOn: "Вкл", StateOff: "Выкл",
	WritesLocked: "Запись заблокирована", WritesAllowed: "Запись разрешена",
	CurrentWrite: "Текущая запись", WriteNeedsConfirm: "Разрешено · каждая запись требует подтверждения",
	WriteReasonNone:          "Ни один механизм ограничения записи не включён.",
	WriteReasonReadOnlyFmt:   "«%s» включён, поэтому запись заблокирована.",
	WriteReasonProductionFmt: "«%s» включён и не разблокирован временно.",
	WriteReasonBothFmt:       "«%s» и «%s» включены; оба блокируют запись.",
	WriteScopeHint:           "Временный доступ действует только в этой вкладке. Он сбрасывается при истечении срока, переподключении или закрытии.",
	SecuritySettingsHint:     "Действует для всех вкладок этого подключения.",
	TemporaryGrantHint:       "Действует только в этой вкладке.",
	GrantNotUnlocked:         "Заблокировано", GrantRemainingFmt: "осталось %d с", LockAllWrites: "Заблокировать всё сейчас",
	ApplyTemporaryWrite:    "Запросить временный доступ на запись (2 подтверждения)",
	ApplyStepTitleFmt:      "Временный доступ на запись · шаг %d из 2",
	ApplyReadOnlyMessage:   "Шаг 1: временно разрешить запись для этого подключения только для чтения на 5 минут. Только эта вкладка; доступ сбрасывается при истечении срока, переподключении или закрытии.",
	ApplyProductionMessage: "Шаг 2: временно разрешить запись в продакшен на 5 минут. Каждая запись всё равно требует подтверждения.",
	ApplyReadOnlyAck:       "Я понимаю, что ограничение только чтения временно снято в этой вкладке",
	ApplyProductionAck:     "Я понимаю риск и внесу только необходимые изменения",
	AckRequiredHint:        "Установите флажок, чтобы продолжить",
	ProductionStateFmt:     "Продакшен · %s", ReadOnlyStateFmt: "Только чтение · %s",
	SecurityWriteStateHint:      "Защита продакшена включена и не разблокирована временно; режим только чтения блокирует любую запись.",
	ReadOnlyCatalogOffMessage:   "Отключение режима только чтения обновляет сохранённый профиль %s и сразу разрешает запись; для защищённого подключения подтверждение по-прежнему требуется для каждой записи.",
	ProductionCatalogOffMessage: "Отключение защиты продакшена убирает подтверждение записи для %s. После этого любая запись будет выполняться без дополнительного подтверждения.",
	Save:                        "Сохранить", Cancel: "Отмена",

	ErrorName: "Введите название.", ErrorNameTaken: "Профиль базы данных с таким названием уже существует.",
	ErrorAddress: "Введите хост:порт с портом от 1 до 65535.", ErrorLogin: "Имя пользователя или пароль слишком длинные.",
	ErrorHostUnavailable: "Выбранный SSH-хост отсутствует или недоступен для подключений к базам данных.",
	ErrorDatabase:        "Имя базы данных или имя сервера TLS слишком длинное.", ErrorRedisDatabase: "Введите неотрицательный номер базы данных Redis.",
	ErrorTooMany: "Слишком много профилей баз данных.", ErrorVaultFmt: "Не удалось сохранить пароль: %s",
	ErrorPasswordFmt:       "Не удалось прочитать сохранённый пароль: %s",
	ErrorCredentialMissing: "Выбранное удостоверение или его сохранённый пароль отсутствуют.",
	ErrorCredentialInUse:   "Измените профили баз данных, использующие это удостоверение, прежде чем удалять его.",

	SyncScopeDatabases:            "Базы данных",
	SyncScopeDatabasesDescription: "Профили подключений к базам данных и их сохранённые пароли.",
	HostDeleteBlockedDatabaseFmt:  "Удалите профили баз данных, использующие %s, прежде чем удалять этот хост.",

	WindowTitle: "%s — %s", Reconnect: "Переподключиться", Close: "Закрыть",
	TabMenuClose: "Закрыть вкладку", TabMenuCloseOthers: "Закрыть другие вкладки баз данных", TabMenuCloseRight: "Закрыть вкладки баз данных справа",
	ConnectionInfoFmt: "%s · %s",
	KindMySQL:         "MySQL", KindRedis: "Redis",
	TabIcon: "Значок вкладки", TabColor: "Цвет вкладки", TabIconAuto: "Авто",
	TabIconStyleHint: "Автоматически соответствует типу базы данных. Заданные значки и цвета — универсальные, а не логотипы производителей.", TabColorHint: "Выберите цвет темы; пользовательские цвета не поддерживаются.",
	RedisCursorHint: "Курсор — внутреннее значение протокола SCAN; для обычного просмотра используйте кнопки страниц.",
	Query:           "Запрос", QueryPlaceholder: "Введите SQL или команду Redis…",
	Run: "Выполнить", CancelRun: "Отмена", Running: "Выполняется…",
	Connected: "Подключено", Connecting: "Подключение…", ConnectFailed: "Не удалось подключиться",
	ConnectionState: "Подключение",
	QueryFailed:     "Ошибка запроса",
	RowsFmt:         "%d строк", AffectedFmt: "Затронуто %d", ElapsedFmt: "Прошло %s",
	Truncated:                   "Результаты были обрезаны",
	SessionResetAfterTruncation: "Соединение MySQL было сброшено, чтобы прекратить чтение оставшегося результата; состояние транзакции или сеанса потеряно.",
	DestructiveTitle:            "Выполнить разрушительный запрос?", DestructiveMessage: "Этот запрос может изменить или удалить данные. Всё равно выполнить?",
	DestructiveConfirm: "Всё равно выполнить", ConfirmationStale: "Подключение изменилось; предыдущее подтверждение отменено. Начните операцию заново.",
	History: "История", Schema: "Структура",
	ShowDatabases: "Показать базы данных", ShowTables: "Показать таблицы",
	HistoryClear: "Очистить историю", HistoryOK: "Успешно", HistoryFail: "Ошибка",
	Favorites: "Избранное", FavoriteAdd: "Сохранить запрос", FavoriteRemove: "Удалить сохранённый запрос",
	FavoriteTitle: "Сохранить запрос", FavoriteNamePlaceholder: "Название запроса",
	FavoriteScope: "Область", ScopeConnection: "Это подключение", ScopeGlobal: "Все подключения",
	ErrorFavorite: "Введите название и текст запроса и не превышайте лимит сохранённых запросов.",
	QuerySave:     "Сохранить запрос", QueryLibrary: "Библиотека запросов", SavedQueries: "Сохранённые запросы",
	LibraryTitle: "Библиотека запросов", LibraryHint: "Локально для этого подключения и типа базы данных. Управление никогда не выполняет SQL и не добавляет историю.",
	LibrarySearchPlaceholder: "Поиск по названиям, SQL, папкам или статусу", HistoryTab: "История", SavedTab: "Сохранённые запросы",
	LoadQuery: "Загрузить", CopyQuery: "Копировать", RenameQuery: "Переименовать / переместить", DeleteQuery: "Удалить", ClearCurrentHistory: "Очистить текущую историю",
	RootFolder: "Корень", NewFolder: "Новая папка", RenameFolder: "Переименовать папку", DeleteFolder: "Удалить папку",
	FolderTitle: "Папка запросов", FolderNamePlaceholder: "Название папки", FolderDeleteMessage: "Удалить эту папку? Сохранённые в ней запросы будут перемещены в корневую папку.", EmptyLibrary: "В этом представлении нет записей.", NoLibraryMatches: "Нет записей, соответствующих текущему поиску и папке.",
	ErrorFolderName: "Введите уникальное название папки.", ErrorFolderLimit: "Достигнут лимит папок или локального хранилища.",
	ErrorQueryTooLong: "SQL превышает лимит сохранённого запроса 16 КиБ и не был сохранён.", LoadQueryRunning: "Дождитесь завершения выполняющегося запроса, прежде чем загружать SQL.",
	QueryCopied: "SQL скопирован", QueryCopyFailed: "Не удалось скопировать SQL",
	QueryClear: "Очистить", QueryHistory: "История", QueryHint: "Ctrl+Enter — выполнить", QueryHintReadOnly: "Ctrl+Enter — выполнить · подключение только для чтения",
	ClearResults:   "Очистить результаты",
	SQLSplitFailed: "SQL содержит незакрытую кавычку или комментарий; ничего не выполнено.", SQLBatchProgressFmt: "Инструкция %d/%d",
	SQLBatchPartial: "Пакет остановлен после ошибки; последующие инструкции пропущены.", SQLBatchCanceled: "Пакет отменён; уже завершённые результаты сохранены.",
	SQLStatePending: "Ожидание", SQLStateRunning: "Выполняется", SQLStateSucceeded: "Успешно", SQLStateFailed: "Ошибка", SQLStateCanceled: "Отменено", SQLStateSkipped: "Пропущено",
	SQLFormat: "Форматировать SQL", SQLFormatDone: "SQL отформатирован без выполнения.", SQLFormatFailed: "Не удалось безопасно отформатировать SQL; исходный текст сохранён.",
	SQLFormatTooLong: "SQL превышает лимит форматирования 64 КиБ и не был изменён.", SQLCompletionHint: "Автодополнение использует только загруженные объекты схемы и фиксированные ключевые слова SQL; оно никогда не выполняет скрытые запросы.",
	SQLCompletionEmpty: "Нет подходящих вариантов дополнения для текущего контекста.", SQLCompletionLimit: "Результаты дополнения ограничены 50 пунктами.",
	SQLCompletionKeyword: "Ключевое слово", SQLCompletionColumn: "Столбец", SQLCompletionTable: "Таблица", SQLCompletionDatabase: "База данных",
	Export: "Экспортировать результаты", ExportedFmt: "Результаты экспортированы в %s", ExportFailedFmt: "Не удалось экспортировать результаты: %s",
	ExportTruncated: "Результаты содержат обрезанные значения ячеек и не были экспортированы. Сузьте запрос или увеличьте лимит клиента.", ExportSQLUnavailable: "Экспорт SQL требует MySQL и таблицы, открытой для просмотра.",
	ExportScopeCurrent: "Текущие", ExportScopeFiltered: "Отфильтрованные", ExportScopeTable: "Таблица",
	ExportScopeTruncated: "Экспорт с ограничением достиг лимита строк; сузьте фильтр или используйте экспорт с сервера.",
	ExportInterrupted:    "Экспорт был отменён, так как подключение изменилось; запустите его заново.",
	CompareTables:        "Сравнить", CompareHint: "Отличия от другой таблицы в той же базе данных; только чтение.",
	ComparePickTable: "Сравнить с", CompareOnlyLeft: "Только здесь", CompareOnlyRight: "Только там",
	CompareChanged: "Отличается", CompareEmpty: "Различий нет.",
	Relations: "Связи", RelationsHint: "Внешние ключи из information_schema; только чтение.",
	RelationsOutgoing: "Ключи, определённые здесь", RelationsIncoming: "Ссылаются на", RelationsEmpty: "Внешних ключей нет.",
	AISQL: "ИИ", AISQLTitle: "Сгенерировать SQL с помощью ИИ",
	AISQLHint:   "Опишите инструкцию; результат будет записан в редактор запроса и не выполнен.",
	AISQLPrompt: "Требование", AISQLPreview: "Сгенерированный SQL",
	AISQLGenerate: "Сгенерировать", AISQLRunning: "Генерация…",
	AISQLUnavailable: "Ни одна модель ИИ не включена. Сначала выберите модель в настройках ИИ.",
	AISQLFailed:      "Модель не вернула SQL.", AISQLPromptRequired: "Опишите, что должна делать инструкция.",
	AISQLInterrupted:  "Подключение изменилось; генерация SQL с помощью ИИ отменена. Запустите её снова.",
	ExportCSVNullHint: "CSV/TSV записывает NULL как \\N (соглашение MySQL); пустые поля — пустые строки и при импорте остаются без изменений.",
	BrowseData:        "Просмотр данных", BrowseBusy: "Подключение занято; дождитесь завершения текущей операции перед сменой страницы.", ShowCreate: "Показать CREATE TABLE", NextPage: "Следующая страница",
	InspectKey: "Проверить ключ", KeyDetails: "Детали ключа",
	Keyspace: "Пространство ключей", ScanKeys: "Сканировать ключи", EmptyResult: "Нет результатов",
	EditTitle: "Изменить результат", EditHint: "Изменения нацелены на выбранную строку по первичному или уникальному ключу. Строки, которые нельзя однозначно идентифицировать, заблокированы для изменения.",
	EditUnchanged: "Значения не изменены.", EditRowMessage: "Обновить выбранную строку в %s?", EditCellMessage: "Обновить эту ячейку в %s?", EditRedisMessage: "Обновить ключ Redis %q и сохранить оставшийся TTL?",
	EditCell: "Изменить ячейку", EditRow: "Изменить строку",
	EditNoRowsAffected: "Ни одна строка не была обновлена. Строки с теми же отображаемыми значениями могли измениться; обновите данные и повторите попытку.", WriteBusyRetry: "Подключение занято или недоступно; повторите запись.",
	ErrorEditResult: "Выбранную строку результата нельзя безопасно изменить.", ErrorRedisTTL: "TTL ключа Redis недопустим или истёк.",
	RowNotUnique: "Эту строку нельзя безопасно выбрать: нет пригодного первичного или уникального ключа, а другая загруженная строка имеет те же значения. Обновите данные или добавьте уникальный ключ перед записью.", WriteExpectedRowsFmt: "Ожидалось затронуть строк: %d.", WriteMultipleRowsFmt: "Инструкция затронула %d строк вместо 1; обновите данные и проверьте их.",
	DeleteRow: "Удалить строку", DeleteRowTitle: "Удалить подходящие строки?", DeleteRowMessage: "Удалить выбранную строку в %s?",
	DeleteKey: "Удалить ключ", DeleteKeyTitle: "Удалить ключ Redis?", DeleteKeyMessage: "Удалить ключ Redis %q?",
	Import: "Импорт CSV/TSV/JSON/JSONL", ImportTitle: "Импортировать строки", ImportMessage: "Вставить %d строк в %s? Пустые поля CSV/TSV и значения null в JSON/JSONL становятся SQL NULL.",
	ImportFailedFmt: "Не удалось импортировать строки: %s", NullValue: "NULL",
	ImportFileFmt: "Файл: %s · %d строк · %d столбцов", ImportMappingHint: "Сопоставьте каждый исходный столбец с загруженным полем таблицы или пропустите его. Поля \\N в CSV/TSV и значения null в JSON/JSONL становятся SQL NULL; пустые поля остаются пустыми строками.",
	ImportSkip: "Пропустить", ImportPreviewTitle: "Предпросмотр", ImportNext: "Далее",
	ImportNoMapping: "Сопоставьте хотя бы один исходный столбец с полем таблицы.", ImportDuplicateMapping: "Каждое поле таблицы можно сопоставить только один раз.",
	ImportInvalidMapping: "Выберите целевые поля из загруженных столбцов текущей таблицы.", ImportStale: "Таблица, столбцы или подключение изменились; снова откройте файл и проверьте импорт.",
	AddRow: "Добавить строку", AddRowTitle: "Добавить строку", AddRowHint: "Оставьте поле пустым, чтобы использовать значение по умолчанию или автоинкремент базы данных. Выберите NULL, чтобы явно вставить SQL NULL.",
	AddRowMessage: "Вставить эту строку в %s?",
	DefaultOption: "По умолчанию", ValueOption: "Значение", ErrorAddRow: "Эту строку нельзя безопасно вставить.",
	SelectAllRows: "Выбрать все строки", SelectRow: "Выбрать строку", SelectedRowsFmt: "Выбрано %d",
	BatchSet: "Пакетное изменение", BatchSetTitle: "Пакетное изменение выбранных строк", BatchSetHint: "Установите для одного поля одинаковое значение или NULL в выбранных строках на этой странице.",
	BatchFindReplace: "Найти / заменить", BatchFindReplaceTitle: "Найти / заменить в выбранных строках", BatchFindReplaceHint: "Заменить текст в одном поле для выбранных строк на этой странице.",
	BatchColumn: "Поле", BatchFind: "Найти", BatchReplace: "Заменить на", BatchCaseSensitive: "С учётом регистра", BatchWholeCell: "Вся ячейка",
	BatchNoSelection: "Выберите хотя бы одну строку на этой странице.", BatchTooMany: "Пакет может содержать не более 200 строк.",
	BatchNoMatch: "В выбранных строках нет совпадений с текстом поиска.", BatchNoChanges: "В выбранных строках уже установлены эти значения.", BatchFindRequired: "Введите текст для поиска.",
	BatchDeleteMessageFmt: "Удалить выбранные строки из %s (%d)?", BatchSetMessageFmt: "В таблице %s установить %s в %s для выбранных строк (%d)?",
	BatchReplaceMessageFmt: "В таблице %s заменить %q на %q в поле %s для выбранных строк (%d)?", BatchConflictWarning: "Некоторые выбранные строки имеют одинаковые идентифицирующие значения и не могут быть безопасно выбраны для изменения.",
	BatchAtomicNote: "Все инструкции выполняются в одной транзакции; любая ошибка отменяет весь пакет.", BatchRollbackFmt: "Пакет отменён после %s: %s. Ни одна строка не изменена.", BatchTransactionFailedFmt: "Ошибка транзакции пакета: %s. Обновите данные и проверьте их перед повторной попыткой.",
	BatchDoneFmt: "Завершено инструкций: %d.", BatchRowFmt: "строка %d",
	CopyRow: "Копировать строку", CopyResults: "Копировать результаты", CopyInsert: "Копировать INSERT", Copy: "Копировать", ResultCopied: "Результаты скопированы", ResultCopyFailed: "Не удалось скопировать результаты",
	RedisField: "Поле", RedisMember: "Элемент", RedisScore: "Оценка", RedisAdd: "Добавить",
	RedisPushLeft: "Вставить слева", RedisPushRight: "Вставить справа", RedisPreviousPage: "Предыдущая страница",
	RedisEditMessage:   "Применить это изменение к ключу Redis %s %q?",
	RedisFieldRequired: "Введите имя поля.", RedisMemberRequired: "Введите элемент.", RedisInvalidScore: "Введите конечную числовую оценку.",
	RedisSelectItem: "Выберите элемент для изменения.", RedisKeyGone: "Ключ Redis больше не существует.",
	Ready: "Готово", Disconnected: "Отключено",
	Data: "Данные", Structure: "Структура", Sessions: "Сеансы",
	SearchObjects: "Объекты базы данных", SearchPlaceholder: "Фильтровать базы данных и таблицы",
	Refresh: "Обновить", Filter: "Фильтр", FilterPlaceholder: "Фильтровать все столбцы",
	Apply: "Применить", Reset: "Сбросить", CellPreview: "Предпросмотр ячейки",
	CopyCell: "Копировать ячейку", CellCopied: "Ячейка скопирована", CellCopyFailed: "Не удалось скопировать ячейку",
	CellInspector: "Инспектор ячеек", ToggleInspector: "Показать или скрыть инспектор ячеек",
	InspectorColumn: "Столбец", InspectorRow: "Строка", InspectorLength: "Длина", InspectorEmpty: "Выберите ячейку для просмотра её значения", InspectorEdit: "Изменить строку",
	InspectorRowFmt: "Строка %d · %s %s", InspectorFormat: "Формат", InspectorRaw: "Исходное",
	AllFolders: "Все", LibraryNoRun: "Без выполнения", LibraryPreviewEmpty: "Выберите запрос для предпросмотра его SQL", Folders: "Папки",
	LibraryUpdatedFmt: "Обновлено %s", LibraryFooterSavedFmt: "Текущее подключение · %s · сохранённых запросов: %d", LibraryFooterHistoryFmt: "Текущее подключение · %s · записей истории: %d",
	Total: "Всего", RowsPerPage: "Строк на странице", GoToPage: "Перейти к странице",
	SessionDetails: "Детали сеанса", TableStructure: "Структура таблицы",
	SessionClients: "Клиенты", ServerStatus: "Состояние сервера", AutoRefresh: "Автообновление",
	SessionLastRefreshFmt: "Последний успех: %s", SessionRefreshNever: "Ещё не обновлялось",
	SessionReadOnlyHint: "Завершение сеанса также подчиняется блокировке только чтения и подтверждению продакшена.",
	KillSession:         "Завершить сеанс", KillSessionTitle: "Завершить сеанс?",
	KillSessionMessage: "Сервер немедленно отключит клиента %s; несохранённая работа в этом подключении будет потеряна.",
	KillSessionCurrent: "Это сеанс, который использует текущее окно.",
	SelectSessionHint:  "Выберите строку клиента, чтобы завершить этот сеанс.",
	SessionId:          "ID сеанса", SessionCommand: "Команда",
	ImportStepFmt: "Шаг %d из %d", ImportBack: "Назад",
	ImportPreviewSQL: "Предпросмотр инструкции", ImportExecute: "Выполнить",
	ImportProductionAck: "Это продакшен-подключение; я понимаю, что импорт записывает строки.",
	StructureFields:     "Поля", StructureIndexes: "Индексы", StructureDDL: "Инструкция создания", StructureColumns: "Столбцы таблицы",
	ColumnName: "Поле", ColumnType: "Тип", ColumnNullable: "Допускает NULL", ColumnKey: "Ключ", ColumnDefault: "По умолчанию", ColumnExtra: "Дополнительно", ColumnComment: "Комментарий",
	IndexName: "Название индекса", IndexUnique: "Уникальный", IndexColumns: "Столбцы", IndexType: "Тип", IndexComment: "Комментарий", Yes: "Да", No: "Нет",
	SelectTableHint: "Выберите таблицу для просмотра данных и структуры.",
	Sort:            "Сортировка", Columns: "Столбцы", FilterQuick: "Быстрый фильтр", FilterColumns: "Условия по столбцам",
	Enabled: "Включено", Value: "Значение", FilterValuePlaceholder: "Значение фильтра", Remove: "Удалить",
	AddSort: "Добавить сортировку", SortAscending: "По возрастанию", SortDescending: "По убыванию",
	NumberRaw: "Исходные числа", NumberGrouped: "Числа с разделителями", DateRaw: "Исходные даты", DateISO8601: "Даты ISO 8601",
	ResetView: "Сбросить представление", Visible: "Видимые", Frozen: "Закреплённые", MoveUp: "Переместить вверх", MoveDown: "Переместить вниз", AutoWidth: "Автоширина",
	CatalogSummaryFmt: "Показано %d из %d", ClearFilters: "Очистить фильтры", ClearAll: "Очистить всё",
	OpenedJustNow: "Только что", OpenedMinutesFmt: "%d мин назад", OpenedHoursFmt: "%d ч назад", OpenedDaysFmt: "%d дн назад",
	FilterCountFmt: "Фильтр %d", SortCountFmt: "Сортировка %d",
	StructureFieldsFmt: "Полей: %d", StructureIndexesFmt: "Индексов: %d", StructureCountsFmt: "Полей: %d · индексов: %d",
	Designer: "Конструктор таблиц", DesignerHint: "Конструктор только генерирует инструкции ALTER. Ничего не выполняется, пока вы не запустите их на вкладке запроса.",
	DesignerAddField: "Добавить столбец", DesignerGenerateSQL: "Сгенерировать SQL (без выполнения)", DesignerDiscard: "Отменить изменения",
	DesignerChangesFmt: "Добавлено: %d · изменено: %d · удалено: %d", DesignerNeedFields: "Сведения о столбцах ещё не загружены",
	DesignerFieldRequired: "необходимо имя столбца", DesignerNameInvalid: "имя столбца %q недопустимо",
	DesignerTypeInvalid: "тип столбца %q недопустим", DesignerDefaultInvalid: "выражение по умолчанию %q недопустимо",
	DesignerExtraUnsupported: "дополнительное свойство столбца %q не может быть восстановлено конструктором; измените столбец с помощью SQL",
	DesignerRemove:           "Удалить", DesignerRestore: "Восстановить", DesignerWillRemove: "будет удалено", DesignerNoChanges: "нет изменений для генерации",
	DesignerIndexes: "Индексы", DesignerAddIndex: "Добавить индекс", DesignerIndexName: "Название индекса",
	DesignerIndexColumns: "Столбцы индекса (через запятую)", DesignerIndexUnique: "Уникальный",
	DesignerIndexPrimary:     "Столбцы первичного ключа можно изменить только в списке столбцов",
	DesignerIndexNameInvalid: "название индекса %q недопустимо", DesignerIndexColumnsInvalid: "столбцы индекса %q недопустимы",
	DuplicateTable: "Дублировать таблицу", DuplicateTableHint: "Генерирует CREATE TABLE ... LIKE; ничего не выполняется, пока вы не запустите это на вкладке запроса.",
	DuplicateTableName: "Название новой таблицы", DuplicateTableInvalid: "Введите допустимое название таблицы, отличное от исходного.",
	DuplicateTableWithData: "Копировать строки",
	AutoRefreshSecondsFmt:  "Автообновление · %d с", SessionLastOKFmt: "%s · только чтение",
	FavoriteNote:          "Сохраняется только в локальной библиотеке запросов; ничего не выполняется.",
	DeleteScopeConnection: "Подключение", DeleteScopeAddress: "Адрес",
	DeleteScopeRemoves: "Удаляет", DeleteScopeRemovesValue: "Локальную закладку, сохранённый пароль, а также историю запросов и сохранённые запросы этого подключения.",
	DeleteScopeNoRemote: "Не выполняет", DeleteScopeNoRemoteValue: "DROP DATABASE, DROP TABLE или любые удалённые изменения.",
	DeleteAck:        "Я понимаю, что удаляется только локальное подключение",
	ErrorFilterLimit: "Допускается не более 20 условий фильтрации.", ErrorFilterColumn: "Выберите поле из текущего результата.",
	ErrorFilterOperator: "Выберите поддерживаемый оператор фильтрации.", ErrorFilterJoiner: "Условия должны соединяться с помощью AND или OR.",
	ErrorFilterNumber: "Введите конечное число для этого сравнения.", ErrorSortLimit: "Допускается не более трёх полей сортировки.",
	ErrorSortDuplicate: "Каждое поле сортировки можно использовать только один раз.", ErrorViewHidden: "Должен остаться видимым хотя бы один столбец.",
	RedisMatch: "MATCH", RedisMatchPlaceholder: "например, user:*",
	RedisKey: "Ключ", RedisNewKey: "Новый ключ", RedisKeyRequired: "Введите допустимый ключ Redis.",
	RedisAddTitle: "Добавить строковый ключ Redis", RedisAddMessage: "Создать строковый ключ Redis %q? Существующий ключ не будет перезаписан.",
	RedisRename: "Переименовать", RedisRenameMessage: "Переименовать ключ Redis %q в %q? Целевой ключ не будет перезаписан.",
	RedisTTL: "TTL", RedisTTLSeconds: "TTL в секундах (0 сохраняет ключ)", RedisTTLHint: "Задайте новый срок действия в секундах или 0, чтобы снять текущий срок.",
	RedisTTLMessage: "Установить TTL ключу Redis %q равным %d секунд?", RedisInvalidTTL: "Введите неотрицательное целое число секунд.",
	RedisInvalidCursor: "Введите допустимый неотрицательный курсор Redis.", RedisKeyExists: "Ключ Redis уже существует или больше не существует.", RedisCursor: "Курсор",
	RedisScanHint: "SCAN не является снимком; результаты могут содержать дубликаты или пропускать ключи.", RedisScanTruncated: "Достигнут лимит сканирования или дерева ключей. Сузьте MATCH или перейдите к другому курсору; дерево может быть неполным.",
	Console: "Консоль", Monitor: "Мониторинг", RedisReadOnly: "Только чтение", RedisNeedsConfirm: "Требуется подтверждение",
	RedisConsoleHistory: "Недавние команды", RedisConsoleEmpty: "Команд ещё нет.",
	RedisMonitorPubSub: "Публикация/подписка", RedisMonitorChannel: "Канал", RedisMonitorChannelPlaceholder: "например, events",
	RedisMonitorChannelRequired: "Введите название канала.",
	RedisMonitorStart:           "Запустить", RedisMonitorStop: "Остановить", RedisMonitorPause: "Пауза", RedisMonitorResume: "Продолжить",
	RedisMonitorClear: "Очистить", RedisMonitorCopy: "Копировать",
	RedisMonitorEmpty:    "Строк мониторинга ещё нет.",
	RedisMonitorHint:     "MONITOR передаёт каждую команду, обрабатываемую сервером; остановите его, когда закончите.",
	RedisMonitorLinesFmt: "Строк: %d",
	RedisTerminal:        "Терминал", RedisType: "Тип", RedisTTLColumn: "TTL",
	RedisNoExpiry: "Без срока действия", RedisSelectKeyHint: "Нажмите на ключ, чтобы увидеть значение · двойной щелчок — изменить", RedisCopyKey: "Копировать имя ключа",
	RedisCopyValue: "Копировать значение",
	RedisViewJSON:  "JSON", RedisViewLine: "Строка", RedisViewRaw: "Исходное",
	RedisLengthFmt: "Длина: %d байт", RedisElementsFmt: "Элементов: %d",
	RedisDeleteMessage: "Удалить ключ %s?", RedisSummaryUnavailable: "Тип/TTL недоступны (EVAL отключён)",
	RedisDeleteSelected: "Удалить выбранные", RedisDeleteSelectedMessage: "Удалить выбранные ключи Redis (%d)?",
	RedisSessionBlocked:    "AUTH, HELLO и QUIT нельзя выполнять в консоли запросов, так как они меняют общее подключение Redis.",
	RedisSelectBlocked:     "Переключайте базы данных Redis в списке db, чтобы браузер и подключение оставались синхронизированы.",
	RedisSwitchDatabaseFmt: "Переключено на db%d", Actions: "Действия",
	BrowseStatsFmt:  "Строк: %d Всего: %d Редактируемых: %dx",
	RowsThisPageFmt: "%d строк", RowsTotalFmt: "Всего: %d",
}

var chineseDatabase = DatabaseMessages{
	Title: "数据库", Subtitle: "保存 MySQL 和 Redis 连接，并执行查询。",
	Empty: "还没有数据库连接", EmptySub: "添加一个连接即可开始使用。",
	Add: "添加数据库", Open: "打开", Edit: "编辑", Delete: "删除",
	Search: "搜索", CatalogSearchPlaceholder: "搜索名称、地址、数据库或标签",
	FilterAll: "全部", NoMatches: "没有匹配的数据库连接。", Ungrouped: "未分组",
	OpenTabsFmt: "已打开 %d", NotOpen: "未打开",

	SidebarGroup: "数据库", SidebarEmpty: "还没有数据库连接", SidebarSearchPlaceholder: "搜索主机或数据库",
	SidebarScopeAll: "全部", SidebarScopeHosts: "主机", SidebarScopeDatabases: "数据库",
	SidebarOpen: "打开", SidebarEdit: "编辑配置", SidebarTest: "测试连接",
	PickerTitle: "新建连接", PickerHosts: "主机协议", PickerDatabases: "数据库配置", PickerNewDatabase: "新建数据库配置…",

	DialogAddTitle: "添加数据库", DialogEditTitle: "编辑数据库",
	DeleteTitle: "删除数据库", DeleteMessage: "删除数据库连接“%s”？保存在密码库中的密码也会被移除。",
	DeleteConfirm: "删除",

	Direct: "直连", ProfilePassword: "连接密码",
	Kind: "数据库类型", Name: "名称", NamePlaceholder: "例如：生产数据库",
	Group: "分组", GroupPlaceholder: "例如：生产", Tags: "标签", TagsPlaceholder: "用逗号分隔",
	Address: "地址（主机：端口）", AddressPlaceholder: "127.0.0.1:3306",
	HostAddress: "主机地址", HostAddressPlaceholder: "127.0.0.1 或 ::1",
	Port: "端口", PortPlaceholder: "3306",
	Database: "数据库", DatabasePlaceholder: "数据库名称或 Redis 编号（0–15）",
	Username: "用户名", UsernamePlaceholder: "例如：root",
	Password: "密码", PasswordKeep: "已保存，留空不修改",
	Credential: "身份", Transport: "传输方式",
	RemoveSavedPassword: "移除已保存密码", OpenAfterSave: "保存后打开连接", SaveBookmark: "保存连接",
	NavSessions: "会话", NavBookmarks: "书签", NavHistory: "最近访问",
	TypePlannedFmt: "规划中的类型：%s", CustomPortKeptFmt: "已保留自定义端口 %s。",
	ReadOnlyWarning: "只读模式不能替代数据库权限设置，仅对此连接的界面与执行门禁生效。",
	ProductionHint:  "每次写入都需要重新确认。",
	ErrorPort:       "请输入 1 到 65535 之间的端口。", ErrorHost: "请输入有效的 IPv4、IPv6 或主机名。",
	ErrorKindPlanned:  "%s 尚在规划中，暂不能保存或连接。",
	ErrorSaveFmt:      "保存连接失败：%s",
	EditClosesTabsFmt: "保存后将关闭此连接的 %d 个标签页，需要时请显式重新打开。",
	TestConnection:    "测试连接", Testing: "正在测试…", TestCancel: "取消测试",
	TestSuccessFmt: "%s 可连接，%d 毫秒", TestCanceled: "测试已取消", TestTimeout: "测试超过 5 秒，已超时", TestStale: "配置已更改，请重新测试。",
	TestErrorNetwork:    "网络错误：请检查主机、端口与可达性。",
	TestErrorAuth:       "认证失败：请检查用户名与密码。",
	TestErrorDatabase:   "数据库或逻辑库编号不可用。",
	TestErrorTLS:        "TLS 或证书校验失败。",
	TestErrorSSH:        "无法使用所选 SSH 跳板机。",
	TestErrorProtocol:   "服务端协议与所选类型不匹配。",
	TestErrorPermission: "账号权限不足，无法完成检查。",
	TestErrorUnknown:    "无法验证此连接。",
	TLS:                 "使用 TLS", ServerName: "TLS 服务器名称",
	ServerNamePlaceholder: "可选；默认使用地址中的主机名",
	ReadOnly:              "只读", ProductionProtection: "生产保护",
	UnlockWrites: "临时解锁写入", LockWrites: "重新锁定", UnlockWriteTitle: "临时解锁写入？",
	UnlockWriteMessage: "仅在当前数据库标签页内允许写入，直到计时结束。重新连接或关闭标签页后会重新锁定。",
	UnlockOneMinute:    "1 分钟", UnlockFiveMinutes: "5 分钟", Unlock: "解锁", WriteUnlockedFmt: "写入已解锁，%d 秒",
	WriteBlocked:       "此连接为只读连接，请先在当前标签页临时解锁写入后再试。",
	ErrorPermissionFmt: "数据库账号权限不足：%s", ErrorUnlockDuration: "请选择有效的解锁时长。",
	ProductionProtectionTitle: "确认生产写入", ProductionProtectionMessage: "已启用生产保护，每次写入都需要重新确认。",
	ProductionBadge: "生产", ProductionLockedHint: "生产库写入默认拦截；临时解锁仅 5 分钟，到期 / 重连 / 关闭标签页自动锁定。",
	ProductionUnlockedFmt: "生产库已临时解锁，%d 秒后自动锁定", ProductionUnlockAction: "临时解锁 5 分钟",
	ProductionUnlockTitle: "临时解锁生产库写入？", ProductionUnlockMessage: "解锁仅持续 5 分钟，到期自动锁定；重新连接或关闭标签页会立即锁定。解锁后每次写入仍需二次确认。",
	ProductionUnlockAck: "我已知晓风险，只执行本次必要的变更", ProductionWriteBlocked: "生产库写入已锁定，请先临时解锁 5 分钟后再试。",
	ProductionLockNow: "立即锁定", ProductionDisable: "关闭生产保护（持久）",
	ProductionDisableAck: "我知道这会移除该连接的写入确认门禁",
	Writable:             "可写", ReadOnlyManageTitle: "只读模式",
	ReadOnlyDisable: "关闭只读（持久）", ReadOnlyRestore: "恢复只读",
	ReadOnlyDisableMessage: "关闭只读会更新当前连接的持久化配置，并立即允许写操作。若这是生产库，仍需临时解锁。只读模式不能替代数据库权限设置。",
	ReadOnlyDisableAck:     "我知道这会改变该连接的默认只读状态",
	SecurityPanelTitle:     "连接安全", SecurityManage: "安全",
	StateOn: "开", StateOff: "关",
	WritesLocked: "写入已锁定", WritesAllowed: "可写入",
	CurrentWrite: "当前写入", WriteNeedsConfirm: "可写入，每次仍需确认",
	WriteReasonNone:          "没有写入门禁。",
	WriteReasonReadOnlyFmt:   "%s开启，写入被拦截。",
	WriteReasonProductionFmt: "%s开启且未临时解锁。",
	WriteReasonBothFmt:       "%s与%s同时开启，写入被双重拦截。",
	WriteScopeHint:           "临时授权仅影响当前标签页；到期、重连或关闭后自动恢复。",
	SecuritySettingsHint:     "影响该连接的所有标签页。",
	TemporaryGrantHint:       "仅影响当前标签页。",
	GrantNotUnlocked:         "未解锁", GrantRemainingFmt: "剩余 %d 秒", LockAllWrites: "立即锁定全部",
	ApplyTemporaryWrite:    "申请临时写入（两步确认）",
	ApplyStepTitleFmt:      "临时允许写入，第 %d 步，共 2 步",
	ApplyReadOnlyMessage:   "第 1 步：临时允许只读连接写入 5 分钟。仅影响当前标签页；到期、重连或关闭后自动恢复只读。",
	ApplyProductionMessage: "第 2 步：临时允许生产库写入 5 分钟；解锁后每次写入仍需二次确认。",
	ApplyReadOnlyAck:       "我知晓只读拦截将在本标签页临时解除",
	ApplyProductionAck:     "我已知晓风险，只执行本次必要的变更",
	AckRequiredHint:        "勾选后可继续",
	ProductionStateFmt:     "生产保护：%s", ReadOnlyStateFmt: "只读：%s",
	SecurityWriteStateHint:      "生产保护开启且未临时解锁；只读模式拦截全部写入。",
	ReadOnlyCatalogOffMessage:   "关闭只读会更新连接 %s 的持久化配置并立即允许写操作；若该连接开启了生产保护，写入仍需确认。",
	ProductionCatalogOffMessage: "关闭生产保护将移除连接 %s 的写入确认门禁，之后所有写入不再需要二次确认。",
	Save:                        "保存", Cancel: "取消",

	ErrorName: "请输入名称。", ErrorNameTaken: "已存在同名的数据库连接。",
	ErrorAddress: "请输入主机：端口格式的地址，端口范围为 1 到 65535。", ErrorLogin: "用户名或密码过长。",
	ErrorHostUnavailable: "所选 SSH 主机不存在，或不能用于数据库连接。",
	ErrorDatabase:        "数据库名称或 TLS 服务器名称过长。", ErrorRedisDatabase: "请输入非负的 Redis 数据库编号。",
	ErrorTooMany: "数据库连接过多。", ErrorVaultFmt: "无法保存密码：%s",
	ErrorPasswordFmt:       "无法读取已保存的密码：%s",
	ErrorCredentialMissing: "所选身份或已保存的密码不存在。",
	ErrorCredentialInUse:   "请先修改使用此身份的数据库连接，再删除该身份。",

	SyncScopeDatabases:            "数据库",
	SyncScopeDatabasesDescription: "数据库连接配置及其保存的密码。",
	HostDeleteBlockedDatabaseFmt:  "请先删除使用“%s”的数据库配置，再删除此主机。",

	WindowTitle: "%s — %s", Reconnect: "重新连接", Close: "关闭",
	TabMenuClose: "关闭标签页", TabMenuCloseOthers: "关闭其他数据库标签页", TabMenuCloseRight: "关闭右侧数据库标签页",
	ConnectionInfoFmt: "%s — %s",
	KindMySQL:         "MySQL", KindRedis: "Redis",
	TabIcon: "标签图标", TabColor: "标签颜色", TabIconAuto: "自动",
	TabIconStyleHint: "自动按数据库类型显示；预设为通用图形与配色，不使用厂商 logo。", TabColorHint: "从主题色中选择，不支持自定义颜色。",
	RedisCursorHint: "游标是 SCAN 协议内部值；日常浏览用上/下页即可。",
	Query:           "查询", QueryPlaceholder: "输入 SQL 或 Redis 命令…",
	Run: "运行", CancelRun: "取消运行", Running: "正在运行…",
	Connected: "已连接", Connecting: "正在连接…", ConnectFailed: "连接失败",
	ConnectionState: "连接状态",
	QueryFailed:     "查询失败",
	RowsFmt:         "%d 行", AffectedFmt: "影响 %d 行", ElapsedFmt: "耗时 %s",
	Truncated:                   "结果已截断",
	SessionResetAfterTruncation: "为停止读取剩余结果，MySQL 连接已重置；事务或会话状态已丢弃。",
	DestructiveTitle:            "运行破坏性查询？", DestructiveMessage: "此查询可能会修改或删除数据。仍要运行吗？",
	DestructiveConfirm: "仍要运行", ConfirmationStale: "连接已变化，之前的确认已取消，请重新发起操作。",
	History: "历史记录", Schema: "数据库结构",
	ShowDatabases: "显示数据库", ShowTables: "显示数据表",
	HistoryClear: "清空历史", HistoryOK: "成功", HistoryFail: "失败",
	Favorites: "收藏", FavoriteAdd: "收藏查询", FavoriteRemove: "移除收藏查询",
	FavoriteTitle: "收藏查询", FavoriteNamePlaceholder: "查询名称",
	FavoriteScope: "范围", ScopeConnection: "当前连接", ScopeGlobal: "所有连接",
	ErrorFavorite: "请输入查询名称和内容，并确保收藏数量未超过上限。",
	QuerySave:     "保存查询", QueryLibrary: "查询资料", SavedQueries: "已保存查询",
	LibraryTitle: "查询资料管理", LibraryHint: "仅限当前连接与数据库类型；管理操作不执行 SQL，也不新增历史。",
	LibrarySearchPlaceholder: "搜索名称、SQL、文件夹或状态", HistoryTab: "历史记录", SavedTab: "已保存查询",
	LoadQuery: "载入编辑器", CopyQuery: "复制", RenameQuery: "重命名 / 移动", DeleteQuery: "删除", ClearCurrentHistory: "清空当前历史",
	RootFolder: "根目录", NewFolder: "新建文件夹", RenameFolder: "重命名文件夹", DeleteFolder: "删除文件夹",
	FolderTitle: "查询文件夹", FolderNamePlaceholder: "文件夹名称", FolderDeleteMessage: "删除此文件夹？其中的已保存查询会移入根目录。", EmptyLibrary: "当前视图没有资料。", NoLibraryMatches: "当前搜索和文件夹下没有匹配资料。",
	ErrorFolderName: "请输入不重复的文件夹名称。", ErrorFolderLimit: "已达到文件夹数量或本地存储上限。",
	ErrorQueryTooLong: "SQL 超过 16 KiB 保存上限，未保存。", LoadQueryRunning: "请等待当前查询结束后再载入 SQL。",
	QueryCopied: "已复制 SQL", QueryCopyFailed: "无法复制 SQL",
	QueryClear: "清空", QueryHistory: "历史", QueryHint: "Ctrl+Enter 运行", QueryHintReadOnly: "Ctrl+Enter 运行，当前连接只读",
	ClearResults:   "清空查询结果",
	SQLSplitFailed: "SQL 存在未闭合的引号或注释，未执行任何语句。", SQLBatchProgressFmt: "语句 %d/%d",
	SQLBatchPartial: "批次因失败停止，后续语句已跳过。", SQLBatchCanceled: "批次已取消，已完成的结果已保留。",
	SQLStatePending: "待执行", SQLStateRunning: "执行中", SQLStateSucceeded: "成功", SQLStateFailed: "失败", SQLStateCanceled: "已取消", SQLStateSkipped: "已跳过",
	SQLFormat: "格式化 SQL", SQLFormatDone: "SQL 已格式化，未执行。", SQLFormatFailed: "无法安全格式化 SQL，已保留原文。",
	SQLFormatTooLong: "SQL 超过 64 KiB 格式化上限，未修改。", SQLCompletionHint: "补全只使用已加载的结构对象和固定 SQL 关键字，不发起隐藏查询。",
	SQLCompletionEmpty: "当前上下文没有匹配的补全项。", SQLCompletionLimit: "补全结果最多显示 50 项。",
	SQLCompletionKeyword: "关键字", SQLCompletionColumn: "列", SQLCompletionTable: "表", SQLCompletionDatabase: "数据库",
	Export: "导出结果", ExportedFmt: "结果已导出到 %s", ExportFailedFmt: "无法导出结果：%s",
	ExportTruncated: "结果包含已截断的单元格值，未导出。请缩小查询范围或提高客户端上限。", ExportSQLUnavailable: "SQL 导出需要 MySQL 连接和当前正在浏览的表。",
	ExportScopeCurrent: "当前结果", ExportScopeFiltered: "筛选后", ExportScopeTable: "整表",
	ExportScopeTruncated: "按范围的导出已达到行数上限；请缩小筛选范围或改用服务器导出。",
	ExportInterrupted:    "连接已变化，导出已取消，请重新发起导出。",
	CompareTables:        "对比", CompareHint: "与同一数据库中的另一张表比较结构差异，只读。",
	ComparePickTable: "对比表", CompareOnlyLeft: "仅此表", CompareOnlyRight: "仅对方",
	CompareChanged: "不同", CompareEmpty: "没有差异。",
	Relations: "关系", RelationsHint: "来自 information_schema 的外键，只读。",
	RelationsOutgoing: "本表外键", RelationsIncoming: "被引用", RelationsEmpty: "没有外键。",
	AISQL: "AI", AISQLTitle: "用 AI 生成 SQL",
	AISQLHint:   "描述需求；生成的语句只写入查询编辑器，不会自动执行。",
	AISQLPrompt: "需求", AISQLPreview: "生成的 SQL",
	AISQLGenerate: "生成", AISQLRunning: "生成中…",
	AISQLUnavailable: "没有启用 AI 模型，请先在 AI 设置中选择模型。",
	AISQLFailed:      "模型没有返回 SQL。", AISQLPromptRequired: "请描述这条语句要做什么。",
	AISQLInterrupted:  "连接已变化，AI SQL 生成已取消，请重新生成。",
	ExportCSVNullHint: "CSV/TSV 将 NULL 写为 \\N（MySQL 约定）；空字段是空字符串，导入后保持不变。",
	BrowseData:        "浏览数据", BrowseBusy: "连接正忙，请等待当前操作完成后再翻页。", ShowCreate: "显示建表语句", NextPage: "下一页",
	InspectKey: "查看键", KeyDetails: "键详情",
	Keyspace: "Keyspace", ScanKeys: "扫描键", EmptyResult: "没有查询结果",
	EditTitle: "编辑结果", EditHint: "修改会优先按主键或唯一键定位所选行；无法唯一确定的行会被阻止写入。",
	EditUnchanged: "没有值发生变化。", EditRowMessage: "更新 %s 中的这一行？", EditCellMessage: "更新 %s 中该单元格的值？", EditRedisMessage: "更新 Redis 键 %q 并保留剩余 TTL？",
	EditCell: "编辑单元格", EditRow: "编辑行",
	EditNoRowsAffected: "没有更新任何行。显示值相同的行可能已被修改，请刷新后重试。", WriteBusyRetry: "连接繁忙或不可用，请重试写入。",
	ErrorEditResult: "无法安全编辑所选结果行。", ErrorRedisTTL: "Redis 键的 TTL 无效或已过期。",
	RowNotUnique: "无法安全定位该行：没有可用的主键或唯一键，且当前结果中存在完全相同的行。请刷新或添加唯一键后再写入。", WriteExpectedRowsFmt: "预计影响 %d 行。", WriteMultipleRowsFmt: "该语句影响了 %d 行而不是 1 行，请刷新并检查数据。",
	DeleteRow: "删除行", DeleteRowTitle: "删除匹配行？", DeleteRowMessage: "删除 %s 中的这一行？",
	DeleteKey: "删除键", DeleteKeyTitle: "删除 Redis 键？", DeleteKeyMessage: "删除 Redis 键 %q？",
	Import: "导入 CSV/TSV/JSON/JSONL", ImportTitle: "导入数据", ImportMessage: "向 %2$s 插入 %1$d 行？CSV/TSV 空字段和 JSON/JSONL null 会写入 SQL NULL。",
	ImportFailedFmt: "无法导入数据：%s", NullValue: "NULL",
	ImportFileFmt: "文件：%s，%d 行，%d 列", ImportMappingHint: "将每个源列映射到当前表已加载字段或跳过。CSV/TSV 的 \\N 字段和 JSON/JSONL 的 null 会写入 SQL NULL；空字段保持空字符串。",
	ImportSkip: "跳过", ImportPreviewTitle: "预览", ImportNext: "下一步",
	ImportNoMapping: "至少将一个源列映射到表字段。", ImportDuplicateMapping: "每个表字段只能映射一次。",
	ImportInvalidMapping: "请从当前表已加载的字段中选择目标列。", ImportStale: "表、字段或连接已变化，请重新选择文件并审阅导入。",
	AddRow: "新增行", AddRowTitle: "新增行", AddRowHint: "留空字段将使用数据库默认值或自增值；选择 NULL 可显式写入 SQL NULL。",
	AddRowMessage: "向 %s 插入这一行？",
	DefaultOption: "默认值", ValueOption: "值", ErrorAddRow: "无法安全插入这一行。",
	SelectAllRows: "选择本页全部行", SelectRow: "选择行", SelectedRowsFmt: "已选择 %d 行",
	BatchSet: "批量修改", BatchSetTitle: "批量修改所选行", BatchSetHint: "将本页所选行的同一字段设为相同值或 NULL。",
	BatchFindReplace: "查找 / 替换", BatchFindReplaceTitle: "替换所选行中的文本", BatchFindReplaceHint: "仅替换本页所选行中指定字段的文本。",
	BatchColumn: "字段", BatchFind: "查找", BatchReplace: "替换为", BatchCaseSensitive: "区分大小写", BatchWholeCell: "整格匹配",
	BatchNoSelection: "请至少选择本页的一行。", BatchTooMany: "单批最多处理 200 行。",
	BatchNoMatch: "所选行中没有匹配的文本。", BatchNoChanges: "所选行的值没有变化。", BatchFindRequired: "请输入要查找的文本。",
	BatchDeleteMessageFmt: "删除 %s 中所选的 %d 行？", BatchSetMessageFmt: "将 %s 中所选 %d 行的 %s 设为 %s？",
	BatchReplaceMessageFmt: "在 %s 的 %d 行所选行中，将 %s 中的 %q 替换为 %q？", BatchConflictWarning: "部分所选行的定位值完全相同，无法安全定位。",
	BatchAtomicNote: "所有语句在同一事务中执行，任一失败都会回滚整批修改。", BatchRollbackFmt: "批次在 %s 处回滚：%s。没有修改任何行。", BatchTransactionFailedFmt: "批次事务失败：%s。请刷新并检查数据后再重试。",
	BatchDoneFmt: "已完成 %d 条语句。", BatchRowFmt: "第 %d 行",
	CopyRow: "复制行", CopyResults: "复制结果", CopyInsert: "复制 INSERT", Copy: "复制", ResultCopied: "已复制结果", ResultCopyFailed: "无法复制结果",
	RedisField: "字段", RedisMember: "成员", RedisScore: "分数", RedisAdd: "新增",
	RedisPushLeft: "左侧入队", RedisPushRight: "右侧入队", RedisPreviousPage: "上一页",
	RedisEditMessage:   "确认修改 Redis %s 键 %q？",
	RedisFieldRequired: "请输入字段名。", RedisMemberRequired: "请输入成员。", RedisInvalidScore: "请输入有限数字分数。",
	RedisSelectItem: "请选择要修改的项。", RedisKeyGone: "Redis 键已不存在。",
	Ready: "就绪", Disconnected: "已断开连接",
	Data: "数据", Structure: "结构", Sessions: "会话",
	SearchObjects: "数据库对象", SearchPlaceholder: "筛选数据库和数据表",
	Refresh: "刷新", Filter: "筛选", FilterPlaceholder: "筛选所有列",
	Apply: "应用", Reset: "重置", CellPreview: "单元格预览",
	CellInspector: "单元格检查器", ToggleInspector: "显示或隐藏单元格检查器",
	InspectorColumn: "列", InspectorRow: "行", InspectorLength: "长度", InspectorEmpty: "选择一个单元格查看值", InspectorEdit: "编辑行",
	InspectorRowFmt: "第 %d 行：%s %s", InspectorFormat: "格式化", InspectorRaw: "原文",
	AllFolders: "全部", LibraryNoRun: "不执行", LibraryPreviewEmpty: "选择一条查询查看 SQL", Folders: "文件夹",
	LibraryUpdatedFmt: "更新于 %s", LibraryFooterSavedFmt: "当前连接，%s，%d 条已保存查询", LibraryFooterHistoryFmt: "当前连接，%s，%d 条历史记录",
	CopyCell: "复制单元格", CellCopied: "已复制单元格", CellCopyFailed: "无法复制单元格",
	Total: "总数", RowsPerPage: "每页行数", GoToPage: "跳转页码",
	SessionDetails: "会话详情", TableStructure: "数据表结构",
	SessionClients: "客户端", ServerStatus: "服务器状态", AutoRefresh: "自动刷新",
	SessionLastRefreshFmt: "上次成功：%s", SessionRefreshNever: "尚未刷新",
	SessionReadOnlyHint: "终止会话同样受只读锁与生产确认保护。",
	KillSession:         "终止会话", KillSessionTitle: "终止会话？",
	KillSessionMessage: "服务器会立即断开客户端 %s，该连接上未保存的工作将丢失。",
	KillSessionCurrent: "这是当前窗口正在使用的会话。",
	SelectSessionHint:  "选择一行客户端会话后可以终止。",
	SessionId:          "会话 ID", SessionCommand: "命令",
	ImportStepFmt: "第 %d 步，共 %d 步", ImportBack: "上一步",
	ImportPreviewSQL: "语句预览", ImportExecute: "执行",
	ImportProductionAck: "这是生产连接，我确认导入会写入数据。",
	StructureFields:     "字段", StructureIndexes: "索引", StructureDDL: "建表语句", StructureColumns: "表格列",
	ColumnName: "字段", ColumnType: "类型", ColumnNullable: "允许 NULL", ColumnKey: "键", ColumnDefault: "默认值", ColumnExtra: "额外信息", ColumnComment: "注释",
	IndexName: "索引名称", IndexUnique: "唯一", IndexColumns: "列", IndexType: "类型", IndexComment: "注释", Yes: "是", No: "否",
	SelectTableHint: "选择数据表后可浏览数据和查看结构。",
	Sort:            "排序", Columns: "列", FilterQuick: "快速筛选", FilterColumns: "逐列条件",
	Enabled: "启用", Value: "值", FilterValuePlaceholder: "筛选值", Remove: "移除",
	AddSort: "添加排序", SortAscending: "升序", SortDescending: "降序",
	NumberRaw: "数字原值", NumberGrouped: "数字千分位", DateRaw: "日期原值", DateISO8601: "ISO 8601 日期",
	ResetView: "重置视角", Visible: "显示", Frozen: "冻结", MoveUp: "上移", MoveDown: "下移", AutoWidth: "自适应宽度",
	CatalogSummaryFmt: "显示 %d / 共 %d", ClearFilters: "清除筛选", ClearAll: "清除全部",
	OpenedJustNow: "刚刚", OpenedMinutesFmt: "%d 分钟前", OpenedHoursFmt: "%d 小时前", OpenedDaysFmt: "%d 天前",
	FilterCountFmt: "筛选 %d", SortCountFmt: "排序 %d",
	StructureFieldsFmt: "%d 个字段", StructureIndexesFmt: "%d 个索引", StructureCountsFmt: "%d 个字段，%d 个索引",
	Designer: "表设计器", DesignerHint: "设计器只生成 ALTER 语句，不会执行；请到查询页确认后手动运行。",
	DesignerAddField: "添加字段", DesignerGenerateSQL: "生成 SQL（不执行）", DesignerDiscard: "放弃变更",
	DesignerChangesFmt: "新增 %d，修改 %d，删除 %d", DesignerNeedFields: "字段信息尚未加载",
	DesignerFieldRequired: "字段名不能为空", DesignerNameInvalid: "字段名 %q 不合法",
	DesignerTypeInvalid: "字段类型 %q 不合法", DesignerDefaultInvalid: "默认值 %q 不合法",
	DesignerExtraUnsupported: "字段附加属性 %q 无法由设计器重建，请改用 SQL 编辑该列",
	DesignerRemove:           "删除", DesignerRestore: "恢复", DesignerWillRemove: "将删除", DesignerNoChanges: "暂无变更",
	DesignerIndexes: "索引", DesignerAddIndex: "添加索引", DesignerIndexName: "索引名",
	DesignerIndexColumns: "索引列（逗号分隔）", DesignerIndexUnique: "唯一",
	DesignerIndexPrimary:     "主键只能修改列清单",
	DesignerIndexNameInvalid: "索引名 %q 不合法", DesignerIndexColumnsInvalid: "索引列 %q 不合法",
	DuplicateTable: "复制表", DuplicateTableHint: "生成 CREATE TABLE ... LIKE，不会执行；请到查询页确认后手动运行。",
	DuplicateTableName: "新表名", DuplicateTableInvalid: "请输入与源表不同的合法表名",
	DuplicateTableWithData: "复制数据",
	AutoRefreshSecondsFmt:  "自动刷新，%d 秒", SessionLastOKFmt: "%s，只读视图",
	FavoriteNote:          "只保存到本地查询库，不会执行。",
	DeleteScopeConnection: "连接", DeleteScopeAddress: "地址",
	DeleteScopeRemoves: "将移除", DeleteScopeRemovesValue: "本地书签、已保存密码，以及该连接的查询历史与收藏。",
	DeleteScopeNoRemote: "不会执行", DeleteScopeNoRemoteValue: "DROP DATABASE、DROP TABLE 或任何远端写入。",
	DeleteAck:        "我确认只删除本地连接配置",
	ErrorFilterLimit: "最多允许 20 条筛选条件。", ErrorFilterColumn: "请从当前结果中选择字段。",
	ErrorFilterOperator: "请选择支持的筛选操作符。", ErrorFilterJoiner: "条件之间只能使用 AND 或 OR。",
	ErrorFilterNumber: "数值比较请输入有限数字。", ErrorSortLimit: "最多允许三个排序字段。",
	ErrorSortDuplicate: "每个排序字段只能使用一次。", ErrorViewHidden: "至少需要保留一列可见。",
	RedisMatch: "MATCH", RedisMatchPlaceholder: "例如 user:*",
	RedisKey: "键", RedisNewKey: "新键名", RedisKeyRequired: "请输入有效的 Redis 键。",
	RedisAddTitle: "新增 Redis 字符串键", RedisAddMessage: "创建 Redis 字符串键 %q？不会覆盖已有键。",
	RedisRename: "改名", RedisRenameMessage: "将 Redis 键 %q 改名为 %q？不会覆盖目标键。",
	RedisTTL: "有效期", RedisTTLSeconds: "TTL 秒数（0 表示保留）", RedisTTLHint: "输入新的有效秒数，或输入 0 移除当前过期时间。",
	RedisTTLMessage: "将 Redis 键 %q 的 TTL 设置为 %d 秒？", RedisInvalidTTL: "请输入非负整数秒数。",
	RedisInvalidCursor: "请输入有效的非负 Redis 游标。", RedisKeyExists: "Redis 目标键已存在，或源键已不存在。", RedisCursor: "游标",
	RedisScanHint: "SCAN 不是快照，结果可能重复或遗漏键。", RedisScanTruncated: "已达到扫描或键树上限。请缩小 MATCH 范围或跳转到其他游标；键树可能不完整。",
	Console: "控制台", Monitor: "监控", RedisReadOnly: "只读", RedisNeedsConfirm: "需确认",
	RedisConsoleHistory: "最近命令", RedisConsoleEmpty: "还没有命令记录。",
	RedisMonitorPubSub: "订阅", RedisMonitorChannel: "频道", RedisMonitorChannelPlaceholder: "例如 events",
	RedisMonitorChannelRequired: "请输入频道名称。",
	RedisMonitorStart:           "开始", RedisMonitorStop: "停止", RedisMonitorPause: "暂停", RedisMonitorResume: "继续",
	RedisMonitorClear: "清空", RedisMonitorCopy: "复制",
	RedisMonitorEmpty:    "还没有监控输出。",
	RedisMonitorHint:     "MONITOR 会持续输出服务器上的所有命令；用完后请停止。",
	RedisMonitorLinesFmt: "%d 行",
	RedisTerminal:        "终端", RedisType: "类型", RedisTTLColumn: "TTL",
	RedisNoExpiry: "无", RedisSelectKeyHint: "点击键名查看值，双击直接编辑", RedisCopyKey: "复制键名",
	RedisCopyValue: "复制值",
	RedisViewJSON:  "JSON", RedisViewLine: "行", RedisViewRaw: "原文",
	RedisLengthFmt: "长度: %d 字节", RedisElementsFmt: "元素: %d",
	RedisDeleteMessage: "删除键 %s？", RedisSummaryUnavailable: "类型/TTL 不可用（服务器未启用 EVAL）",
	RedisDeleteSelected: "删除选中", RedisDeleteSelectedMessage: "删除选中的 %d 个 Redis 键？",
	RedisSessionBlocked:    "AUTH、HELLO 和 QUIT 会改变共享的 Redis 连接，不能在查询控制台中执行。",
	RedisSelectBlocked:     "请从左侧数据库列表切换 Redis 数据库，以保持浏览与连接同步。",
	RedisSwitchDatabaseFmt: "已切换到 db%d", Actions: "动作",
	BrowseStatsFmt:  "统计: %d 总: %d 编辑: %dx",
	RowsThisPageFmt: "本页 %d 行", RowsTotalFmt: "总 %d 行",
}

var traditionalDatabase = DatabaseMessages{
	Title: "資料庫", Subtitle: "儲存 MySQL 與 Redis 連線，並執行查詢。",
	Empty: "還沒有資料庫連線", EmptySub: "新增連線即可開始使用。",
	Add: "新增資料庫", Open: "開啟", Edit: "編輯", Delete: "刪除",
	Search: "搜尋", CatalogSearchPlaceholder: "搜尋名稱、位址、資料庫或標籤",
	FilterAll: "全部", NoMatches: "沒有符合的資料庫連線。", Ungrouped: "未分組",
	OpenTabsFmt: "已開啟 %d", NotOpen: "未開啟",

	SidebarGroup: "資料庫", SidebarEmpty: "還沒有資料庫連線", SidebarSearchPlaceholder: "搜尋主機或資料庫",
	SidebarScopeAll: "全部", SidebarScopeHosts: "主機", SidebarScopeDatabases: "資料庫",
	SidebarOpen: "開啟", SidebarEdit: "編輯設定", SidebarTest: "測試連線",
	PickerTitle: "新增連線", PickerHosts: "主機協定", PickerDatabases: "資料庫設定", PickerNewDatabase: "新增資料庫設定…",

	DialogAddTitle: "新增資料庫", DialogEditTitle: "編輯資料庫",
	DeleteTitle: "刪除資料庫", DeleteMessage: "刪除資料庫連線「%s」？儲存在密碼庫中的密碼也會被移除。",
	DeleteConfirm: "刪除",

	Direct: "直接連線", ProfilePassword: "連線密碼",
	Kind: "資料庫類型", Name: "名稱", NamePlaceholder: "例如：正式資料庫",
	Group: "分組", GroupPlaceholder: "例如：正式", Tags: "標籤", TagsPlaceholder: "以逗號分隔",
	Address: "位址（主機：連接埠）", AddressPlaceholder: "127.0.0.1:3306",
	HostAddress: "主機位址", HostAddressPlaceholder: "127.0.0.1 或 ::1",
	Port: "連接埠", PortPlaceholder: "3306",
	Database: "資料庫", DatabasePlaceholder: "資料庫名稱或 Redis 編號（0–15）",
	Username: "使用者名稱", UsernamePlaceholder: "例如：root",
	Password: "密碼", PasswordKeep: "已儲存，留空不修改",
	Credential: "身分", Transport: "傳輸方式",
	RemoveSavedPassword: "移除已儲存的密碼", OpenAfterSave: "儲存後開啟連線", SaveBookmark: "儲存連線",
	NavSessions: "連線", NavBookmarks: "書籤", NavHistory: "最近造訪",
	TypePlannedFmt: "規劃中的類型：%s", CustomPortKeptFmt: "已保留自訂連接埠 %s。",
	ReadOnlyWarning: "唯讀模式不能取代資料庫權限設定，僅對此連線的介面與執行門禁生效。",
	ProductionHint:  "每次寫入都需要重新確認。",
	ErrorPort:       "請輸入 1 到 65535 之間的連接埠。", ErrorHost: "請輸入有效的 IPv4、IPv6 或主機名稱。",
	ErrorKindPlanned:  "%s 仍在規劃中，暫無法儲存或連線。",
	ErrorSaveFmt:      "儲存連線失敗：%s",
	EditClosesTabsFmt: "儲存後將關閉此連線的 %d 個分頁，需要時請明確重新開啟。",
	TestConnection:    "測試連線", Testing: "正在測試…", TestCancel: "取消測試",
	TestSuccessFmt: "%s 可連線，%d 毫秒", TestCanceled: "測試已取消", TestTimeout: "測試超過 5 秒，已逾時", TestStale: "設定已變更，請重新測試。",
	TestErrorNetwork:    "網路錯誤：請檢查主機、連接埠與可達性。",
	TestErrorAuth:       "驗證失敗：請檢查使用者名稱與密碼。",
	TestErrorDatabase:   "資料庫或邏輯資料庫編號無法使用。",
	TestErrorTLS:        "TLS 或憑證驗證失敗。",
	TestErrorSSH:        "無法使用所選 SSH 跳板。",
	TestErrorProtocol:   "服務端協定與所選類型不符。",
	TestErrorPermission: "帳號權限不足，無法完成檢查。",
	TestErrorUnknown:    "無法驗證此連線。",
	TLS:                 "使用 TLS", ServerName: "TLS 伺服器名稱",
	ServerNamePlaceholder: "選填；預設使用位址中的主機名稱",
	ReadOnly:              "唯讀", ProductionProtection: "正式環境保護",
	UnlockWrites: "暫時解鎖寫入", LockWrites: "重新鎖定", UnlockWriteTitle: "暫時解鎖寫入？",
	UnlockWriteMessage: "僅在目前資料庫分頁內允許寫入，直到計時結束。重新連線或關閉分頁後會重新鎖定。",
	UnlockOneMinute:    "1 分鐘", UnlockFiveMinutes: "5 分鐘", Unlock: "解鎖", WriteUnlockedFmt: "寫入已解鎖，%d 秒",
	WriteBlocked:       "此連線為唯讀連線，請先在目前分頁暫時解鎖寫入後再試。",
	ErrorPermissionFmt: "資料庫帳號權限不足：%s", ErrorUnlockDuration: "請選擇有效的解鎖時長。",
	ProductionProtectionTitle: "確認正式環境寫入", ProductionProtectionMessage: "已啟用正式環境保護，每次寫入都需要重新確認。",
	ProductionBadge: "正式", ProductionLockedHint: "正式環境寫入預設攔截；暫時解鎖僅 5 分鐘，到期 / 重新連線 / 關閉分頁會自動鎖定。",
	ProductionUnlockedFmt: "正式環境已暫時解鎖，%d 秒後自動鎖定", ProductionUnlockAction: "暫時解鎖 5 分鐘",
	ProductionUnlockTitle: "暫時解鎖正式環境寫入？", ProductionUnlockMessage: "解鎖僅持續 5 分鐘，到期自動鎖定；重新連線或關閉分頁會立即鎖定。解鎖後每次寫入仍需二次確認。",
	ProductionUnlockAck: "我已知曉風險，只執行本次必要的變更", ProductionWriteBlocked: "正式環境寫入已鎖定，請先暫時解鎖 5 分鐘後再試。",
	ProductionLockNow: "立即鎖定", ProductionDisable: "關閉正式環境保護（持久）",
	ProductionDisableAck: "我知道這會移除該連線的寫入確認門禁",
	Writable:             "可寫", ReadOnlyManageTitle: "唯讀模式",
	ReadOnlyDisable: "關閉唯讀（持久）", ReadOnlyRestore: "恢復唯讀",
	ReadOnlyDisableMessage: "關閉唯讀會更新目前連線的持久化設定，並立即允許寫入操作。若這是正式環境，仍需暫時解鎖。唯讀模式不能取代資料庫權限設定。",
	ReadOnlyDisableAck:     "我知道這會改變該連線的預設唯讀狀態",
	SecurityPanelTitle:     "連線安全", SecurityManage: "安全",
	StateOn: "開", StateOff: "關",
	WritesLocked: "寫入已鎖定", WritesAllowed: "可寫入",
	CurrentWrite: "當前寫入", WriteNeedsConfirm: "可寫入，每次仍需確認",
	WriteReasonNone:          "沒有寫入門禁。",
	WriteReasonReadOnlyFmt:   "%s開啟，寫入被攔截。",
	WriteReasonProductionFmt: "%s開啟且未暫時解鎖。",
	WriteReasonBothFmt:       "%s與%s同時開啟，寫入被雙重攔截。",
	WriteScopeHint:           "暫時授權僅影響目前標籤頁；到期、重新連線或關閉後自動恢復。",
	SecuritySettingsHint:     "影響該連線的所有標籤頁。",
	TemporaryGrantHint:       "僅影響目前標籤頁。",
	GrantNotUnlocked:         "未解鎖", GrantRemainingFmt: "剩餘 %d 秒", LockAllWrites: "立即鎖定全部",
	ApplyTemporaryWrite:    "申請暫時寫入（兩步確認）",
	ApplyStepTitleFmt:      "暫時允許寫入，第 %d 步，共 2 步",
	ApplyReadOnlyMessage:   "第 1 步：暫時允許唯讀連線寫入 5 分鐘。僅影響目前標籤頁；到期、重新連線或關閉後自動恢復唯讀。",
	ApplyProductionMessage: "第 2 步：暫時允許正式環境寫入 5 分鐘；解鎖後每次寫入仍需二次確認。",
	ApplyReadOnlyAck:       "我知曉唯讀攔截將在本標籤頁暫時解除",
	ApplyProductionAck:     "我已知曉風險，只執行本次必要的變更",
	AckRequiredHint:        "勾選後可繼續",
	ProductionStateFmt:     "生產保護：%s", ReadOnlyStateFmt: "唯讀：%s",
	SecurityWriteStateHint:      "生產保護開啟且未暫時解鎖；唯讀模式攔截全部寫入。",
	ReadOnlyCatalogOffMessage:   "關閉唯讀會更新連線 %s 的持久化設定並立即允許寫入操作；若該連線開啟了生產保護，寫入仍需確認。",
	ProductionCatalogOffMessage: "關閉生產保護將移除連線 %s 的寫入確認門禁，之後所有寫入不再需要二次確認。",
	Save:                        "儲存", Cancel: "取消",

	ErrorName: "請輸入名稱。", ErrorNameTaken: "已存在同名的資料庫連線。",
	ErrorAddress: "請輸入主機：連接埠格式的位址，連接埠範圍為 1 到 65535。", ErrorLogin: "使用者名稱或密碼過長。",
	ErrorHostUnavailable: "所選 SSH 主機不存在，或不能用於資料庫連線。",
	ErrorDatabase:        "資料庫名稱或 TLS 伺服器名稱過長。", ErrorRedisDatabase: "請輸入非負的 Redis 資料庫編號。",
	ErrorTooMany: "資料庫連線過多。", ErrorVaultFmt: "無法儲存密碼：%s",
	ErrorPasswordFmt:       "無法讀取已儲存的密碼：%s",
	ErrorCredentialMissing: "所選身分或已儲存的密碼不存在。",
	ErrorCredentialInUse:   "請先修改使用此身分的資料庫連線，再刪除該身分。",

	SyncScopeDatabases:            "資料庫",
	SyncScopeDatabasesDescription: "資料庫連線設定及其儲存的密碼。",
	HostDeleteBlockedDatabaseFmt:  "請先刪除使用「%s」的資料庫設定，再刪除此主機。",

	WindowTitle: "%s — %s", Reconnect: "重新連線", Close: "關閉",
	TabMenuClose: "關閉分頁", TabMenuCloseOthers: "關閉其他資料庫分頁", TabMenuCloseRight: "關閉右側資料庫分頁",
	ConnectionInfoFmt: "%s — %s",
	KindMySQL:         "MySQL", KindRedis: "Redis",
	TabIcon: "標籤圖示", TabColor: "標籤顏色", TabIconAuto: "自動",
	TabIconStyleHint: "自動依資料庫類型顯示；預設為通用圖形與配色，不使用廠商 logo。", TabColorHint: "請選擇主題色彩，不支援自訂顏色。",
	RedisCursorHint: "游標是 SCAN 協定內部值；日常瀏覽用上/下頁即可。",
	Query:           "查詢", QueryPlaceholder: "輸入 SQL 或 Redis 指令…",
	Run: "執行", CancelRun: "取消執行", Running: "正在執行…",
	Connected: "已連線", Connecting: "正在連線…", ConnectFailed: "連線失敗",
	ConnectionState: "連線狀態",
	QueryFailed:     "查詢失敗",
	RowsFmt:         "%d 行", AffectedFmt: "影響 %d 行", ElapsedFmt: "耗時 %s",
	Truncated:                   "結果已截斷",
	SessionResetAfterTruncation: "為停止讀取其餘結果，MySQL 連線已重設；交易或工作階段狀態已捨棄。",
	DestructiveTitle:            "執行破壞性查詢？", DestructiveMessage: "此查詢可能會修改或刪除資料。仍要執行嗎？",
	DestructiveConfirm: "仍要執行", ConfirmationStale: "連線已變更，之前的確認已取消，請重新發起操作。",
	History: "歷史記錄", Schema: "資料庫結構",
	ShowDatabases: "顯示資料庫", ShowTables: "顯示資料表",
	HistoryClear: "清空歷史", HistoryOK: "成功", HistoryFail: "失敗",
	Favorites: "收藏", FavoriteAdd: "收藏查詢", FavoriteRemove: "移除收藏查詢",
	FavoriteTitle: "收藏查詢", FavoriteNamePlaceholder: "查詢名稱",
	FavoriteScope: "範圍", ScopeConnection: "目前連線", ScopeGlobal: "所有連線",
	ErrorFavorite: "請輸入查詢名稱和內容，並確保收藏數量未超過上限。",
	QuerySave:     "儲存查詢", QueryLibrary: "查詢資料", SavedQueries: "已儲存查詢",
	LibraryTitle: "查詢資料管理", LibraryHint: "僅限目前連線與資料庫類型；管理操作不執行 SQL，也不新增歷史。",
	LibrarySearchPlaceholder: "搜尋名稱、SQL、資料夾或狀態", HistoryTab: "歷史記錄", SavedTab: "已儲存查詢",
	LoadQuery: "載入編輯器", CopyQuery: "複製", RenameQuery: "重新命名 / 移動", DeleteQuery: "刪除", ClearCurrentHistory: "清空目前歷史",
	RootFolder: "根目錄", NewFolder: "新增資料夾", RenameFolder: "重新命名資料夾", DeleteFolder: "刪除資料夾",
	FolderTitle: "查詢資料夾", FolderNamePlaceholder: "資料夾名稱", FolderDeleteMessage: "刪除此資料夾？其中的已儲存查詢會移入根目錄。", EmptyLibrary: "目前檢視沒有資料。", NoLibraryMatches: "目前搜尋和資料夾下沒有符合資料。",
	ErrorFolderName: "請輸入不重複的資料夾名稱。", ErrorFolderLimit: "已達到資料夾數量或本機儲存上限。",
	ErrorQueryTooLong: "SQL 超過 16 KiB 儲存上限，未儲存。", LoadQueryRunning: "請等待目前查詢結束後再載入 SQL。",
	QueryCopied: "已複製 SQL", QueryCopyFailed: "無法複製 SQL",
	QueryClear: "清空", QueryHistory: "歷史", QueryHint: "Ctrl+Enter 執行", QueryHintReadOnly: "Ctrl+Enter 執行，目前連線唯讀",
	ClearResults:   "清空查詢結果",
	SQLSplitFailed: "SQL 存在未閉合的引號或註解，未執行任何陳述式。", SQLBatchProgressFmt: "陳述式 %d/%d",
	SQLBatchPartial: "批次因失敗停止，後續陳述式已略過。", SQLBatchCanceled: "批次已取消，已完成的結果已保留。",
	SQLStatePending: "待執行", SQLStateRunning: "執行中", SQLStateSucceeded: "成功", SQLStateFailed: "失敗", SQLStateCanceled: "已取消", SQLStateSkipped: "已略過",
	SQLFormat: "格式化 SQL", SQLFormatDone: "SQL 已格式化，未執行。", SQLFormatFailed: "無法安全格式化 SQL，已保留原文。",
	SQLFormatTooLong: "SQL 超過 64 KiB 格式化上限，未修改。", SQLCompletionHint: "補全只使用已載入的結構物件和固定 SQL 關鍵字，不發起隱藏查詢。",
	SQLCompletionEmpty: "目前內容沒有符合的補全項。", SQLCompletionLimit: "補全結果最多顯示 50 項。",
	SQLCompletionKeyword: "關鍵字", SQLCompletionColumn: "欄", SQLCompletionTable: "表", SQLCompletionDatabase: "資料庫",
	Export: "匯出結果", ExportedFmt: "結果已匯出到 %s", ExportFailedFmt: "無法匯出結果：%s",
	ExportTruncated: "結果包含已截斷的儲存格值，未匯出。請縮小查詢範圍或提高用戶端上限。", ExportSQLUnavailable: "SQL 匯出需要 MySQL 連線和目前正在瀏覽的表。",
	ExportScopeCurrent: "目前結果", ExportScopeFiltered: "篩選後", ExportScopeTable: "整表",
	ExportScopeTruncated: "依範圍匯出已達列數上限；請縮小篩選範圍或改用伺服器匯出。",
	ExportInterrupted:    "連線已變更，匯出已取消，請重新發起匯出。",
	CompareTables:        "對比", CompareHint: "與同一資料庫中的另一張表比較結構差異，唯讀。",
	ComparePickTable: "對比表", CompareOnlyLeft: "僅此表", CompareOnlyRight: "僅對方",
	CompareChanged: "不同", CompareEmpty: "沒有差異。",
	Relations: "關聯", RelationsHint: "來自 information_schema 的外鍵，唯讀。",
	RelationsOutgoing: "本表外鍵", RelationsIncoming: "被引用", RelationsEmpty: "沒有外鍵。",
	AISQL: "AI", AISQLTitle: "用 AI 產生 SQL",
	AISQLHint:   "描述需求；產生的語句只寫入查詢編輯器，不會自動執行。",
	AISQLPrompt: "需求", AISQLPreview: "產生的 SQL",
	AISQLGenerate: "產生", AISQLRunning: "產生中…",
	AISQLUnavailable: "沒有啟用 AI 模型，請先在 AI 設定中選擇模型。",
	AISQLFailed:      "模型沒有回傳 SQL。", AISQLPromptRequired: "請描述這條語句要做什麼。",
	AISQLInterrupted:  "連線已變更，AI SQL 產生已取消，請重新產生。",
	ExportCSVNullHint: "CSV/TSV 將 NULL 寫為 \\N（MySQL 約定）；空欄位是空字串，匯入後保持不變。",
	BrowseData:        "瀏覽資料", BrowseBusy: "連線正忙，請等待目前操作完成後再翻頁。", ShowCreate: "顯示建表語句", NextPage: "下一頁",
	InspectKey: "查看鍵", KeyDetails: "鍵詳情",
	Keyspace: "Keyspace", ScanKeys: "掃描鍵值", EmptyResult: "沒有查詢結果",
	EditTitle: "編輯結果", EditHint: "修改會優先依主鍵或唯一鍵定位所選列；無法唯一確定的列會被阻止寫入。",
	EditUnchanged: "沒有值發生變化。", EditRowMessage: "更新 %s 中所選的這一列？", EditCellMessage: "更新 %s 中該儲存格的值？", EditRedisMessage: "更新 Redis 鍵 %q 並保留剩餘 TTL？",
	EditCell: "編輯儲存格", EditRow: "編輯列",
	EditNoRowsAffected: "沒有更新任何列。顯示值相同的列可能已被修改，請重新整理後重試。", WriteBusyRetry: "連線繁忙或無法使用，請重試寫入。",
	ErrorEditResult: "無法安全編輯所選結果列。", ErrorRedisTTL: "Redis 鍵的 TTL 無效或已過期。",
	RowNotUnique: "無法安全定位該列：沒有可用的主鍵或唯一鍵，且目前結果中存在完全相同的列。請重新整理或新增唯一鍵後再寫入。", WriteExpectedRowsFmt: "預計影響 %d 列。", WriteMultipleRowsFmt: "該陳述式影響了 %d 列而不是 1 列，請重新整理並檢查資料。",
	DeleteRow: "刪除列", DeleteRowTitle: "刪除符合列？", DeleteRowMessage: "刪除 %s 中的這一列？",
	DeleteKey: "刪除鍵", DeleteKeyTitle: "刪除 Redis 鍵？", DeleteKeyMessage: "刪除 Redis 鍵 %q？",
	Import: "匯入 CSV/TSV/JSON/JSONL", ImportTitle: "匯入資料", ImportMessage: "向 %2$s 插入 %1$d 列？CSV/TSV 空欄位和 JSON/JSONL null 會寫入 SQL NULL。",
	ImportFailedFmt: "無法匯入資料：%s", NullValue: "NULL",
	ImportFileFmt: "檔案：%s，%d 列，%d 欄", ImportMappingHint: "將每個來源欄對應到目前資料表已載入欄位或略過。CSV/TSV 的 \\N 欄位和 JSON/JSONL 的 null 會寫入 SQL NULL；空欄位保持空字串。",
	ImportSkip: "略過", ImportPreviewTitle: "預覽", ImportNext: "下一步",
	ImportNoMapping: "至少將一個來源欄對應到資料表欄位。", ImportDuplicateMapping: "每個資料表欄位只能對應一次。",
	ImportInvalidMapping: "請從目前資料表已載入的欄位中選擇目標欄位。", ImportStale: "資料表、欄位或連線已變更，請重新選擇檔案並審閱匯入。",
	AddRow: "新增列", AddRowTitle: "新增列", AddRowHint: "留空欄位將使用資料庫預設值或自動遞增值；選擇 NULL 可明確寫入 SQL NULL。",
	AddRowMessage: "向 %s 插入這一列？",
	DefaultOption: "預設值", ValueOption: "值", ErrorAddRow: "無法安全插入這一列。",
	SelectAllRows: "選取本頁全部列", SelectRow: "選取列", SelectedRowsFmt: "已選取 %d 列",
	BatchSet: "批次修改", BatchSetTitle: "批次修改所選列", BatchSetHint: "將本頁所選列的同一欄位設為相同值或 NULL。",
	BatchFindReplace: "尋找 / 取代", BatchFindReplaceTitle: "取代所選列中的文字", BatchFindReplaceHint: "僅取代本頁所選列中指定欄位的文字。",
	BatchColumn: "欄位", BatchFind: "尋找", BatchReplace: "取代為", BatchCaseSensitive: "區分大小寫", BatchWholeCell: "全格符合",
	BatchNoSelection: "請至少選取本頁的一列。", BatchTooMany: "單批最多處理 200 列。",
	BatchNoMatch: "所選列中沒有符合的文字。", BatchNoChanges: "所選列的值沒有變化。", BatchFindRequired: "請輸入要尋找的文字。",
	BatchDeleteMessageFmt: "刪除 %s 中所選的 %d 列？", BatchSetMessageFmt: "將 %s 中所選 %d 列的 %s 設為 %s？",
	BatchReplaceMessageFmt: "在 %s 的 %d 列所選列中，將 %s 中的 %q 取代為 %q？", BatchConflictWarning: "部分所選列的定位值完全相同，無法安全定位。",
	BatchAtomicNote: "所有陳述式在同一交易中執行，任一失敗都會回滾整批修改。", BatchRollbackFmt: "批次在 %s 處回滾：%s。沒有修改任何列。", BatchTransactionFailedFmt: "批次交易失敗：%s。請重新整理並檢查資料後再重試。",
	BatchDoneFmt: "已完成 %d 條陳述式。", BatchRowFmt: "第 %d 列",
	CopyRow: "複製列", CopyResults: "複製結果", CopyInsert: "複製 INSERT", Copy: "複製", ResultCopied: "已複製結果", ResultCopyFailed: "無法複製結果",
	RedisField: "欄位", RedisMember: "成員", RedisScore: "分數", RedisAdd: "新增",
	RedisPushLeft: "左側入隊", RedisPushRight: "右側入隊", RedisPreviousPage: "上一頁",
	RedisEditMessage:   "確認修改 Redis %s 鍵 %q？",
	RedisFieldRequired: "請輸入欄位名稱。", RedisMemberRequired: "請輸入成員。", RedisInvalidScore: "請輸入有限數字分數。",
	RedisSelectItem: "請選擇要修改的項目。", RedisKeyGone: "Redis 鍵已不存在。",
	Ready: "就緒", Disconnected: "已中斷連線",
	Data: "資料", Structure: "結構", Sessions: "工作階段",
	SearchObjects: "資料庫物件", SearchPlaceholder: "篩選資料庫與資料表",
	Refresh: "重新整理", Filter: "篩選", FilterPlaceholder: "篩選所有欄位",
	Apply: "套用", Reset: "重設", CellPreview: "儲存格預覽",
	CellInspector: "儲存格檢查器", ToggleInspector: "顯示或隱藏儲存格檢查器",
	InspectorColumn: "欄", InspectorRow: "列", InspectorLength: "長度", InspectorEmpty: "選擇一個儲存格檢視值", InspectorEdit: "編輯列",
	InspectorRowFmt: "第 %d 列：%s %s", InspectorFormat: "格式化", InspectorRaw: "原文",
	AllFolders: "全部", LibraryNoRun: "不執行", LibraryPreviewEmpty: "選擇一筆查詢檢視 SQL", Folders: "資料夾",
	LibraryUpdatedFmt: "更新於 %s", LibraryFooterSavedFmt: "目前連線，%s，%d 筆已儲存查詢", LibraryFooterHistoryFmt: "目前連線，%s，%d 筆歷史記錄",
	CopyCell: "複製儲存格", CellCopied: "已複製儲存格", CellCopyFailed: "無法複製儲存格",
	Total: "總數", RowsPerPage: "每頁列數", GoToPage: "跳轉頁碼",
	SessionDetails: "工作階段詳細資料", TableStructure: "資料表結構",
	SessionClients: "用戶端", ServerStatus: "伺服器狀態", AutoRefresh: "自動重新整理",
	SessionLastRefreshFmt: "上次成功：%s", SessionRefreshNever: "尚未重新整理",
	SessionReadOnlyHint: "終止工作階段同樣受唯讀鎖與正式環境確認保護。",
	KillSession:         "終止工作階段", KillSessionTitle: "終止工作階段？",
	KillSessionMessage: "伺服器會立即斷開用戶端 %s，該連線上未儲存的工作將遺失。",
	KillSessionCurrent: "這是目前視窗正在使用的連線。",
	SelectSessionHint:  "選擇一列用戶端連線後可以終止。",
	SessionId:          "工作階段 ID", SessionCommand: "指令",
	ImportStepFmt: "第 %d 步，共 %d 步", ImportBack: "上一步",
	ImportPreviewSQL: "語句預覽", ImportExecute: "執行",
	ImportProductionAck: "這是正式環境連線，我確認匯入會寫入資料。",
	StructureFields:     "欄位", StructureIndexes: "索引", StructureDDL: "建表語句", StructureColumns: "表格欄位",
	ColumnName: "欄位", ColumnType: "類型", ColumnNullable: "允許 NULL", ColumnKey: "鍵", ColumnDefault: "預設值", ColumnExtra: "額外資訊", ColumnComment: "註解",
	IndexName: "索引名稱", IndexUnique: "唯一", IndexColumns: "欄位", IndexType: "類型", IndexComment: "註解", Yes: "是", No: "否",
	SelectTableHint: "選擇資料表後即可瀏覽資料與查看結構。",
	Sort:            "排序", Columns: "欄", FilterQuick: "快速篩選", FilterColumns: "逐欄條件",
	Enabled: "啟用", Value: "值", FilterValuePlaceholder: "篩選值", Remove: "移除",
	AddSort: "新增排序", SortAscending: "升冪", SortDescending: "降冪",
	NumberRaw: "數字原值", NumberGrouped: "數字千分位", DateRaw: "日期原值", DateISO8601: "ISO 8601 日期",
	ResetView: "重設視角", Visible: "顯示", Frozen: "凍結", MoveUp: "上移", MoveDown: "下移", AutoWidth: "自動調整欄寬",
	CatalogSummaryFmt: "顯示 %d / 共 %d", ClearFilters: "清除篩選", ClearAll: "清除全部",
	OpenedJustNow: "剛剛", OpenedMinutesFmt: "%d 分鐘前", OpenedHoursFmt: "%d 小時前", OpenedDaysFmt: "%d 天前",
	FilterCountFmt: "篩選 %d", SortCountFmt: "排序 %d",
	StructureFieldsFmt: "%d 個欄位", StructureIndexesFmt: "%d 個索引", StructureCountsFmt: "%d 個欄位，%d 個索引",
	Designer: "表設計器", DesignerHint: "設計器只產生 ALTER 語句，不會執行；請到查詢頁確認後手動執行。",
	DesignerAddField: "新增欄位", DesignerGenerateSQL: "產生 SQL（不執行）", DesignerDiscard: "放棄變更",
	DesignerChangesFmt: "新增 %d，修改 %d，刪除 %d", DesignerNeedFields: "欄位資訊尚未載入",
	DesignerFieldRequired: "欄位名不能為空", DesignerNameInvalid: "欄位名 %q 不合法",
	DesignerTypeInvalid: "欄位類型 %q 不合法", DesignerDefaultInvalid: "預設值 %q 不合法",
	DesignerExtraUnsupported: "欄位附加屬性 %q 無法由設計器重建，請改用 SQL 編輯該欄",
	DesignerRemove:           "刪除", DesignerRestore: "還原", DesignerWillRemove: "將刪除", DesignerNoChanges: "暫無變更",
	DesignerIndexes: "索引", DesignerAddIndex: "新增索引", DesignerIndexName: "索引名",
	DesignerIndexColumns: "索引欄位（逗號分隔）", DesignerIndexUnique: "唯一",
	DesignerIndexPrimary:     "主鍵只能修改欄位清單",
	DesignerIndexNameInvalid: "索引名 %q 不合法", DesignerIndexColumnsInvalid: "索引欄位 %q 不合法",
	DuplicateTable: "複製表", DuplicateTableHint: "產生 CREATE TABLE ... LIKE，不會執行；請到查詢頁確認後手動執行。",
	DuplicateTableName: "新表名", DuplicateTableInvalid: "請輸入與來源表不同的合法表名",
	DuplicateTableWithData: "複製資料",
	AutoRefreshSecondsFmt:  "自動重新整理，%d 秒", SessionLastOKFmt: "%s，唯讀檢視",
	FavoriteNote:          "只儲存到本機查詢庫，不會執行。",
	DeleteScopeConnection: "連線", DeleteScopeAddress: "位址",
	DeleteScopeRemoves: "將移除", DeleteScopeRemovesValue: "本機書籤、已儲存密碼，以及此連線的查詢歷史與收藏。",
	DeleteScopeNoRemote: "不會執行", DeleteScopeNoRemoteValue: "DROP DATABASE、DROP TABLE 或任何遠端寫入。",
	DeleteAck:        "我確認只刪除本機連線設定",
	ErrorFilterLimit: "最多允許 20 條篩選條件。", ErrorFilterColumn: "請從目前結果中選擇欄位。",
	ErrorFilterOperator: "請選擇支援的篩選運算子。", ErrorFilterJoiner: "條件之間只能使用 AND 或 OR。",
	ErrorFilterNumber: "數值比較請輸入有限數字。", ErrorSortLimit: "最多允許三個排序欄位。",
	ErrorSortDuplicate: "每個排序欄位只能使用一次。", ErrorViewHidden: "至少需要保留一欄可見。",
	RedisMatch: "MATCH", RedisMatchPlaceholder: "例如 user:*",
	RedisKey: "鍵", RedisNewKey: "新鍵名", RedisKeyRequired: "請輸入有效的 Redis 鍵。",
	RedisAddTitle: "新增 Redis 字串鍵", RedisAddMessage: "建立 Redis 字串鍵 %q？不會覆寫已有鍵。",
	RedisRename: "重新命名", RedisRenameMessage: "將 Redis 鍵 %q 改名為 %q？不會覆寫目標鍵。",
	RedisTTL: "有效期限", RedisTTLSeconds: "TTL 秒數（0 表示保留）", RedisTTLHint: "輸入新的有效秒數，或輸入 0 移除目前過期時間。",
	RedisTTLMessage: "將 Redis 鍵 %q 的 TTL 設為 %d 秒？", RedisInvalidTTL: "請輸入非負整數秒數。",
	RedisInvalidCursor: "請輸入有效的非負 Redis 游標。", RedisKeyExists: "Redis 目標鍵已存在，或來源鍵已不存在。", RedisCursor: "游標",
	RedisScanHint: "SCAN 不是快照，結果可能重複或遺漏鍵。", RedisScanTruncated: "已達到掃描或鍵樹上限。請縮小 MATCH 範圍或跳至其他游標；鍵樹可能不完整。",
	Console: "控制台", Monitor: "監控", RedisReadOnly: "唯讀", RedisNeedsConfirm: "需確認",
	RedisConsoleHistory: "最近指令", RedisConsoleEmpty: "尚無指令記錄。",
	RedisMonitorPubSub: "訂閱", RedisMonitorChannel: "頻道", RedisMonitorChannelPlaceholder: "例如 events",
	RedisMonitorChannelRequired: "請輸入頻道名稱。",
	RedisMonitorStart:           "開始", RedisMonitorStop: "停止", RedisMonitorPause: "暫停", RedisMonitorResume: "繼續",
	RedisMonitorClear: "清空", RedisMonitorCopy: "複製",
	RedisMonitorEmpty:    "尚無監控輸出。",
	RedisMonitorHint:     "MONITOR 會持續輸出伺服器上的所有指令；用完後請停止。",
	RedisMonitorLinesFmt: "%d 行",
	RedisTerminal:        "終端", RedisType: "類型", RedisTTLColumn: "TTL",
	RedisNoExpiry: "無", RedisSelectKeyHint: "點擊鍵名查看值，雙擊直接編輯", RedisCopyKey: "複製鍵名",
	RedisCopyValue: "複製值",
	RedisViewJSON:  "JSON", RedisViewLine: "行", RedisViewRaw: "原文",
	RedisLengthFmt: "長度: %d 位元組", RedisElementsFmt: "元素: %d",
	RedisDeleteMessage: "刪除鍵 %s？", RedisSummaryUnavailable: "類型/TTL 無法取得（伺服器未啟用 EVAL）",
	RedisDeleteSelected: "刪除選取", RedisDeleteSelectedMessage: "刪除選取的 %d 個 Redis 鍵？",
	RedisSessionBlocked:    "AUTH、HELLO 和 QUIT 會改變共用的 Redis 連線，不能在查詢控制台中執行。",
	RedisSelectBlocked:     "請從左側資料庫清單切換 Redis 資料庫，以保持瀏覽與連線同步。",
	RedisSwitchDatabaseFmt: "已切換至 db%d", Actions: "動作",
	BrowseStatsFmt:  "統計: %d 總: %d 編輯: %dx",
	RowsThisPageFmt: "本頁 %d 行", RowsTotalFmt: "總 %d 行",
}
