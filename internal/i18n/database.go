package i18n

// DatabaseMessages are the texts of the saved MySQL and Redis profiles, their
// editor and delete confirmation, and the query window opened from a profile.
type DatabaseMessages struct {
	Title, Subtitle, Empty, EmptySub string
	Add, Open, Edit, Delete          string

	DialogAddTitle, DialogEditTitle string
	DeleteTitle, DeleteMessage      string
	DeleteConfirm                   string

	Direct, ProfilePassword       string
	Kind, Name, NamePlaceholder   string
	Address, AddressPlaceholder   string
	Database, DatabasePlaceholder string
	Username, UsernamePlaceholder string
	Password, PasswordKeep        string
	Credential, Transport         string
	TLS, ServerName               string
	ServerNamePlaceholder         string
	Save, Cancel                  string

	ErrorName, ErrorNameTaken         string
	ErrorAddress, ErrorLogin          string
	ErrorHostUnavailable              string
	ErrorDatabase, ErrorRedisDatabase string
	ErrorTooMany, ErrorVaultFmt       string
	ErrorPasswordFmt                  string
	ErrorCredentialMissing            string
	ErrorCredentialInUse              string

	WindowTitle, Reconnect, Close           string
	Query, QueryPlaceholder                 string
	Run, CancelRun, Running                 string
	Connected, Connecting, ConnectFailed    string
	QueryFailed                             string
	RowsFmt, AffectedFmt, ElapsedFmt        string
	Truncated                               string
	SessionResetAfterTruncation             string
	DestructiveTitle, DestructiveMessage    string
	DestructiveConfirm                      string
	History, Schema                         string
	ShowDatabases, ShowTables               string
	HistoryClear, HistoryOK, HistoryFail    string
	Favorites, FavoriteAdd, FavoriteRemove  string
	FavoriteTitle, FavoriteNamePlaceholder  string
	ErrorFavorite                           string
	Export, ExportedFmt, ExportFailedFmt    string
	BrowseData, ShowCreate, NextPage        string
	InspectKey, KeyDetails                  string
	Keyspace, ScanKeys, EmptyResult         string
	EditTitle, EditHint, EditUnchanged      string
	EditRowMessage, EditRedisMessage        string
	ErrorEditResult                         string
	ErrorRedisTTL                           string
	DeleteRow, DeleteRowTitle               string
	DeleteRowMessage, DeleteKey             string
	DeleteKeyTitle, DeleteKeyMessage        string
	Import, ImportTitle, ImportMessage      string
	ImportFailedFmt, NullValue              string
	RedisField, RedisMember, RedisScore     string
	RedisAdd, RedisPushLeft                 string
	RedisPushRight, RedisPreviousPage       string
	RedisEditMessage                        string
	RedisFieldRequired, RedisMemberRequired string
	RedisInvalidScore, RedisSelectItem      string
	RedisKeyGone                            string
	Ready, Disconnected                     string
	Data, Structure, Sessions               string
	SearchObjects, SearchPlaceholder        string
	Refresh, Filter, FilterPlaceholder      string
	Apply, Reset, CellPreview               string
	CopyCell, CellCopied, CellCopyFailed    string
	Total, RowsPerPage, GoToPage            string
	SessionDetails, TableStructure          string
	SelectTableHint                         string
}

var englishDatabase = DatabaseMessages{
	Title: "Databases", Subtitle: "Save MySQL and Redis connections and run queries.",
	Empty: "No database profiles yet", EmptySub: "Add a connection to get started.",
	Add: "Add database", Open: "Open", Edit: "Edit", Delete: "Delete",

	DialogAddTitle: "Add database", DialogEditTitle: "Edit database",
	DeleteTitle: "Delete database", DeleteMessage: "Delete the database profile %q? Its saved password will also be removed from the vault.",
	DeleteConfirm: "Delete",

	Direct: "Direct", ProfilePassword: "Profile password",
	Kind: "Database type", Name: "Name", NamePlaceholder: "e.g. Production database",
	Address: "Address (host:port)", AddressPlaceholder: "127.0.0.1:3306",
	Database: "Database", DatabasePlaceholder: "Database name or Redis index (0–15)",
	Username: "Username", UsernamePlaceholder: "e.g. root",
	Password: "Password", PasswordKeep: "Leave empty to keep the saved password",
	Credential: "Identity", Transport: "Transport",
	TLS: "Use TLS", ServerName: "TLS server name",
	ServerNamePlaceholder: "Optional; defaults to the address host",
	Save:                  "Save", Cancel: "Cancel",

	ErrorName: "Enter a name.", ErrorNameTaken: "A database profile with this name already exists.",
	ErrorAddress: "Enter host:port with a port from 1 to 65535.", ErrorLogin: "The username or password is too long.",
	ErrorHostUnavailable: "The selected SSH host is missing or is not available for database connections.",
	ErrorDatabase:        "The database name or TLS server name is too long.", ErrorRedisDatabase: "Enter a non-negative Redis database number.",
	ErrorTooMany: "There are too many database profiles.", ErrorVaultFmt: "Could not save the password: %s",
	ErrorPasswordFmt:       "Could not read the saved password: %s",
	ErrorCredentialMissing: "The selected identity or its saved password is missing.",
	ErrorCredentialInUse:   "Change the database profiles that use this identity before deleting it.",

	WindowTitle: "%s — Database", Reconnect: "Reconnect", Close: "Close",
	Query: "Query", QueryPlaceholder: "Enter SQL or a Redis command…",
	Run: "Run", CancelRun: "Cancel", Running: "Running…",
	Connected: "Connected", Connecting: "Connecting…", ConnectFailed: "Connection failed",
	QueryFailed: "Query failed",
	RowsFmt:     "%d rows", AffectedFmt: "%d affected", ElapsedFmt: "%s elapsed",
	Truncated:                   "Results were truncated",
	SessionResetAfterTruncation: "The MySQL connection was reset to stop reading the remaining result; any transaction or session state was discarded.",
	DestructiveTitle:            "Run destructive query?", DestructiveMessage: "This query may modify or delete data. Run it anyway?",
	DestructiveConfirm: "Run anyway",
	History:            "History", Schema: "Schema",
	ShowDatabases: "Show databases", ShowTables: "Show tables",
	HistoryClear: "Clear history", HistoryOK: "OK", HistoryFail: "Failed",
	Favorites: "Favorites", FavoriteAdd: "Save query", FavoriteRemove: "Remove saved query",
	FavoriteTitle: "Save query", FavoriteNamePlaceholder: "Query name",
	ErrorFavorite: "Enter a query name and query, and stay within the saved-query limit.",
	Export:        "Export results", ExportedFmt: "Results exported to %s", ExportFailedFmt: "Could not export results: %s",
	BrowseData: "Browse data", ShowCreate: "Show create table", NextPage: "Next page",
	InspectKey: "Inspect key", KeyDetails: "Key details",
	Keyspace: "Keyspace", ScanKeys: "Scan keys", EmptyResult: "No results",
	EditTitle: "Edit result", EditHint: "Changes match every row with the same displayed values. Duplicate rows are updated or deleted together.",
	EditUnchanged: "No values changed.", EditRowMessage: "Update all rows in %s matching the displayed values?", EditRedisMessage: "Update Redis key %q and keep its remaining TTL?",
	ErrorEditResult: "The selected result row cannot be edited safely.", ErrorRedisTTL: "The Redis key TTL is invalid or has expired.",
	DeleteRow: "Delete row", DeleteRowTitle: "Delete matching rows?", DeleteRowMessage: "Delete every row in %s matching the displayed values?",
	DeleteKey: "Delete key", DeleteKeyTitle: "Delete Redis key?", DeleteKeyMessage: "Delete Redis key %q?",
	Import: "Import CSV/JSON", ImportTitle: "Import rows", ImportMessage: "Insert %d rows into %s? CSV empty fields and JSON null values become SQL NULL.",
	ImportFailedFmt: "Could not import rows: %s", NullValue: "NULL",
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
	Total: "Total", RowsPerPage: "Rows per page", GoToPage: "Go to page",
	SessionDetails: "Session details", TableStructure: "Table structure",
	SelectTableHint: "Select a table to browse its data and structure.",
}

var chineseDatabase = DatabaseMessages{
	Title: "数据库", Subtitle: "保存 MySQL 和 Redis 连接，并执行查询。",
	Empty: "还没有数据库连接", EmptySub: "添加一个连接即可开始使用。",
	Add: "添加数据库", Open: "打开", Edit: "编辑", Delete: "删除",

	DialogAddTitle: "添加数据库", DialogEditTitle: "编辑数据库",
	DeleteTitle: "删除数据库", DeleteMessage: "删除数据库连接“%s”？保存在密码库中的密码也会被移除。",
	DeleteConfirm: "删除",

	Direct: "直连", ProfilePassword: "连接密码",
	Kind: "数据库类型", Name: "名称", NamePlaceholder: "例如：生产数据库",
	Address: "地址（主机：端口）", AddressPlaceholder: "127.0.0.1:3306",
	Database: "数据库", DatabasePlaceholder: "数据库名称或 Redis 编号（0–15）",
	Username: "用户名", UsernamePlaceholder: "例如：root",
	Password: "密码", PasswordKeep: "留空则保留已保存的密码",
	Credential: "身份", Transport: "传输方式",
	TLS: "使用 TLS", ServerName: "TLS 服务器名称",
	ServerNamePlaceholder: "可选；默认使用地址中的主机名",
	Save:                  "保存", Cancel: "取消",

	ErrorName: "请输入名称。", ErrorNameTaken: "已存在同名的数据库连接。",
	ErrorAddress: "请输入主机：端口格式的地址，端口范围为 1 到 65535。", ErrorLogin: "用户名或密码过长。",
	ErrorHostUnavailable: "所选 SSH 主机不存在，或不能用于数据库连接。",
	ErrorDatabase:        "数据库名称或 TLS 服务器名称过长。", ErrorRedisDatabase: "请输入非负的 Redis 数据库编号。",
	ErrorTooMany: "数据库连接过多。", ErrorVaultFmt: "无法保存密码：%s",
	ErrorPasswordFmt:       "无法读取已保存的密码：%s",
	ErrorCredentialMissing: "所选身份或已保存的密码不存在。",
	ErrorCredentialInUse:   "请先修改使用此身份的数据库连接，再删除该身份。",

	WindowTitle: "%s — 数据库", Reconnect: "重新连接", Close: "关闭",
	Query: "查询", QueryPlaceholder: "输入 SQL 或 Redis 命令…",
	Run: "运行", CancelRun: "取消运行", Running: "正在运行…",
	Connected: "已连接", Connecting: "正在连接…", ConnectFailed: "连接失败",
	QueryFailed: "查询失败",
	RowsFmt:     "%d 行", AffectedFmt: "影响 %d 行", ElapsedFmt: "耗时 %s",
	Truncated:                   "结果已截断",
	SessionResetAfterTruncation: "为停止读取剩余结果，MySQL 连接已重置；事务或会话状态已丢弃。",
	DestructiveTitle:            "运行破坏性查询？", DestructiveMessage: "此查询可能会修改或删除数据。仍要运行吗？",
	DestructiveConfirm: "仍要运行",
	History:            "历史记录", Schema: "数据库结构",
	ShowDatabases: "显示数据库", ShowTables: "显示数据表",
	HistoryClear: "清空历史", HistoryOK: "成功", HistoryFail: "失败",
	Favorites: "收藏", FavoriteAdd: "收藏查询", FavoriteRemove: "移除收藏查询",
	FavoriteTitle: "收藏查询", FavoriteNamePlaceholder: "查询名称",
	ErrorFavorite: "请输入查询名称和内容，并确保收藏数量未超过上限。",
	Export:        "导出结果", ExportedFmt: "结果已导出到 %s", ExportFailedFmt: "无法导出结果：%s",
	BrowseData: "浏览数据", ShowCreate: "显示建表语句", NextPage: "下一页",
	InspectKey: "查看键", KeyDetails: "键详情",
	Keyspace: "Keyspace", ScanKeys: "扫描键", EmptyResult: "没有查询结果",
	EditTitle: "编辑结果", EditHint: "修改会作用于所有显示值相同的行；重复行会一起更新或删除。",
	EditUnchanged: "没有值发生变化。", EditRowMessage: "更新 %s 中所有显示值相同的行？", EditRedisMessage: "更新 Redis 键 %q 并保留剩余 TTL？",
	ErrorEditResult: "无法安全编辑所选结果行。", ErrorRedisTTL: "Redis 键的 TTL 无效或已过期。",
	DeleteRow: "删除行", DeleteRowTitle: "删除匹配行？", DeleteRowMessage: "删除 %s 中所有显示值相同的行？",
	DeleteKey: "删除键", DeleteKeyTitle: "删除 Redis 键？", DeleteKeyMessage: "删除 Redis 键 %q？",
	Import: "导入 CSV/JSON", ImportTitle: "导入数据", ImportMessage: "向 %2$s 插入 %1$d 行？CSV 空字段和 JSON null 会写入 SQL NULL。",
	ImportFailedFmt: "无法导入数据：%s", NullValue: "NULL",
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
	CopyCell: "复制单元格", CellCopied: "已复制单元格", CellCopyFailed: "无法复制单元格",
	Total: "总数", RowsPerPage: "每页行数", GoToPage: "跳转页码",
	SessionDetails: "会话详情", TableStructure: "数据表结构",
	SelectTableHint: "选择数据表后可浏览数据和查看结构。",
}

var traditionalDatabase = DatabaseMessages{
	Title: "資料庫", Subtitle: "儲存 MySQL 與 Redis 連線，並執行查詢。",
	Empty: "還沒有資料庫連線", EmptySub: "新增連線即可開始使用。",
	Add: "新增資料庫", Open: "開啟", Edit: "編輯", Delete: "刪除",

	DialogAddTitle: "新增資料庫", DialogEditTitle: "編輯資料庫",
	DeleteTitle: "刪除資料庫", DeleteMessage: "刪除資料庫連線「%s」？儲存在密碼庫中的密碼也會被移除。",
	DeleteConfirm: "刪除",

	Direct: "直接連線", ProfilePassword: "連線密碼",
	Kind: "資料庫類型", Name: "名稱", NamePlaceholder: "例如：正式資料庫",
	Address: "位址（主機：連接埠）", AddressPlaceholder: "127.0.0.1:3306",
	Database: "資料庫", DatabasePlaceholder: "資料庫名稱或 Redis 編號（0–15）",
	Username: "使用者名稱", UsernamePlaceholder: "例如：root",
	Password: "密碼", PasswordKeep: "留空則保留已儲存的密碼",
	Credential: "身分", Transport: "傳輸方式",
	TLS: "使用 TLS", ServerName: "TLS 伺服器名稱",
	ServerNamePlaceholder: "選填；預設使用位址中的主機名稱",
	Save:                  "儲存", Cancel: "取消",

	ErrorName: "請輸入名稱。", ErrorNameTaken: "已存在同名的資料庫連線。",
	ErrorAddress: "請輸入主機：連接埠格式的位址，連接埠範圍為 1 到 65535。", ErrorLogin: "使用者名稱或密碼過長。",
	ErrorHostUnavailable: "所選 SSH 主機不存在，或不能用於資料庫連線。",
	ErrorDatabase:        "資料庫名稱或 TLS 伺服器名稱過長。", ErrorRedisDatabase: "請輸入非負的 Redis 資料庫編號。",
	ErrorTooMany: "資料庫連線過多。", ErrorVaultFmt: "無法儲存密碼：%s",
	ErrorPasswordFmt:       "無法讀取已儲存的密碼：%s",
	ErrorCredentialMissing: "所選身分或已儲存的密碼不存在。",
	ErrorCredentialInUse:   "請先修改使用此身分的資料庫連線，再刪除該身分。",

	WindowTitle: "%s — 資料庫", Reconnect: "重新連線", Close: "關閉",
	Query: "查詢", QueryPlaceholder: "輸入 SQL 或 Redis 指令…",
	Run: "執行", CancelRun: "取消執行", Running: "正在執行…",
	Connected: "已連線", Connecting: "正在連線…", ConnectFailed: "連線失敗",
	QueryFailed: "查詢失敗",
	RowsFmt:     "%d 行", AffectedFmt: "影響 %d 行", ElapsedFmt: "耗時 %s",
	Truncated:                   "結果已截斷",
	SessionResetAfterTruncation: "為停止讀取其餘結果，MySQL 連線已重設；交易或工作階段狀態已捨棄。",
	DestructiveTitle:            "執行破壞性查詢？", DestructiveMessage: "此查詢可能會修改或刪除資料。仍要執行嗎？",
	DestructiveConfirm: "仍要執行",
	History:            "歷史記錄", Schema: "資料庫結構",
	ShowDatabases: "顯示資料庫", ShowTables: "顯示資料表",
	HistoryClear: "清空歷史", HistoryOK: "成功", HistoryFail: "失敗",
	Favorites: "收藏", FavoriteAdd: "收藏查詢", FavoriteRemove: "移除收藏查詢",
	FavoriteTitle: "收藏查詢", FavoriteNamePlaceholder: "查詢名稱",
	ErrorFavorite: "請輸入查詢名稱和內容，並確保收藏數量未超過上限。",
	Export:        "匯出結果", ExportedFmt: "結果已匯出到 %s", ExportFailedFmt: "無法匯出結果：%s",
	BrowseData: "瀏覽資料", ShowCreate: "顯示建表語句", NextPage: "下一頁",
	InspectKey: "查看鍵", KeyDetails: "鍵詳情",
	Keyspace: "Keyspace", ScanKeys: "掃描鍵值", EmptyResult: "沒有查詢結果",
	EditTitle: "編輯結果", EditHint: "修改會作用於所有顯示值相同的列；重複列會一起更新或刪除。",
	EditUnchanged: "沒有值發生變化。", EditRowMessage: "更新 %s 中所有顯示值相同的列？", EditRedisMessage: "更新 Redis 鍵 %q 並保留剩餘 TTL？",
	ErrorEditResult: "無法安全編輯所選結果列。", ErrorRedisTTL: "Redis 鍵的 TTL 無效或已過期。",
	DeleteRow: "刪除列", DeleteRowTitle: "刪除符合列？", DeleteRowMessage: "刪除 %s 中所有顯示值相同的列？",
	DeleteKey: "刪除鍵", DeleteKeyTitle: "刪除 Redis 鍵？", DeleteKeyMessage: "刪除 Redis 鍵 %q？",
	Import: "匯入 CSV/JSON", ImportTitle: "匯入資料", ImportMessage: "向 %2$s 插入 %1$d 列？CSV 空欄位和 JSON null 會寫入 SQL NULL。",
	ImportFailedFmt: "無法匯入資料：%s", NullValue: "NULL",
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
	Total: "總數", RowsPerPage: "每頁列數", GoToPage: "跳轉頁碼",
	SessionDetails: "工作階段詳細資料", TableStructure: "資料表結構",
	SelectTableHint: "選擇資料表後即可瀏覽資料與查看結構。",
}
