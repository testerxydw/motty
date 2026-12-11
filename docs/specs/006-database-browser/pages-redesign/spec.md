# 数据库页面改版 · 第二批（数据页检查器 / 查询页 / 查询库）

> 设计源：`../database-pages-redesign.html`（数据页 723-794、查询页 797-853、查询库 1076-1154）。
> 状态：第一批（目录页 + 连接表单）已完成；本文件锁定第二批实现口径，用户已批准「分批落地」。
> 约束：不重写既有查询/库逻辑；只做布局与入口对齐；三语文案同步；不动 `../viva`。

## 1. 范围

| 区域 | 设计目标 | 本批落地 |
| --- | --- | --- |
| 数据页 | 表格右侧固定 292px 单元格检查器，panelbar 右侧切换按钮 | 删除底部分栏预览，改右侧检查器；新增显示/隐藏 |
| 检查器内容 | 列 / 类型 / 行 / 长度 + 值 + 复制值 / 编辑行 | 列 / 行 / 长度 + 值 + 复制值 / 编辑行；**类型无元数据，不显示、不伪造** |
| 查询页 | 编辑器卡片（SQL + 类型徽标 + 格式化/历史/收藏；底部提示 + 清空 + 运行） | 按此重排；删除页内历史/收藏下拉与清空历史按钮；查询库入口移到 Tabs 行末 |
| 查询页分隔 | qsplit 可拖动编辑器高度 | 新增 `querySplit ui.SplitterState`，默认 280 |
| 查询库 | 840 宽三段式：文件夹栏 / 列表 / SQL 预览，底部提示 + 关闭 + 载入 | 按此重排；历史模式隐藏文件夹栏，保留预览与清空历史 |

## 2. 数据页检查器

文件：`internal/workbench/database_browser_page.go`、`internal/workbench/database_window.go`

1. 删除 `browserPreview ui.SplitterState` 字段、初始化与 `declareBrowserCellPreview` 的底部分栏调用。
2. `declareBrowserData` 的有结果分支改为：
   `ui.Row` → 左列（表格 / 数据面板 + 分页）Grow；右列（`!inspectorHidden && dataPanel == none`）宽 292。
3. `declareBrowserResultStatus` 行尾新增检查器切换按钮（`hitDatabaseWindowInspectorToggle`，`iconColumns2`）。
4. 新 `declareBrowserCellInspector`：
   - 头部：`CellInspector` 标题 + 关闭按钮（`hitDatabaseWindowInspectorClose`）。
   - 元信息：`InspectorColumn`（列名）、`InspectorRow`（`InspectorRowFmt`，页码偏移 + 首列名/值）、`InspectorLength`（rune 数）。
   - 值区：`selectedPreviewCell()`，空选中显示 `InspectorEmpty`。
   - 底部：`CopyCell`（复用 `hitDatabaseWindowCopyCell` / `copyPreviewCell`）+ `InspectorEdit`（`hitDatabaseWindowInspectorEdit`，`canEditResult()` 时调用 `openResultEditor()`）。
5. 新增辅助：`previewColumnName()`、`previewRowLabel()`（含分页偏移）、`previewValueLength()`；新增 `unicode/utf8` 导入。
6. `act` 新增三个 hit 分支：toggle 翻转 `inspectorHidden`、close 置 true、edit 走现有编辑入口。
7. 测试字面量删除 `browserPreview`：`database_tabs_test.go`、`database_browser_test.go`、`database_security_test.go`、`database_sessions_test.go`、`database_redis_browser_test.go`、`database_batch_test.go`。

## 3. 查询页

文件：`internal/workbench/database_window_page.go`、`database_browser_page.go`、`database_window.go`

1. `declareBrowserWindow` 的 SQL 分支：外层 `ui.Column` 内放「编辑器固定高 `querySplit.Pos`（≤0 时按 280）」→ `ui.Splitter(&w.querySplit).Mins(160, 120)` → `declareResult`。
2. Tabs 行改为 `ui.Row`：`ui.Tabs(...).Grow(1)` + 行末查询库按钮（`hitDatabaseWindowQueryLibrary`，`iconDatabase`）。
3. `declareQuery` 重写为卡片：
   - head：`SQL` 标题 + 类型徽标（`strings.ToUpper(kind)`）+ Spacer + 格式化（MySQL）+ 历史（`hitDatabaseWindowQueryHistory`）+ 收藏（`hitDatabaseWindowQuerySave`）。
   - body：TextArea `Grow(1).Shrink(1)`，去掉固定 150。
   - foot：提示 `QueryHint` / `QueryHintReadOnly` + Spacer + 清空（`hitDatabaseWindowQueryClear` → `setQuery("")`）+ 运行/取消。
4. 删除页内历史下拉、收藏下拉、清空历史按钮；删除 `historyChoice`、`selectedHistory`、`favoriteChoice`、`selectedFavorite`、`hitDatabaseWindowFavDelete` 分支与对应 sync 块。
5. 新增 hit：`hitDatabaseWindowQueryHistory`、`hitDatabaseWindowQueryClear`、`hitDatabaseWindowInspectorToggle/Close/Edit`。
6. `database_library_test.go` 最小尺寸断言移除 `hitDatabaseWindowHistoryClear`（该按钮已迁入查询库历史模式）。

## 4. 查询库

文件：`internal/workbench/database_query_library.go`

1. 对话框 840 宽；保留「已保存 / 历史记录」切换按钮与既有 hit。
2. Body 三段式：
   - 左栏（仅已保存，宽 180）：`文件夹` 标签；`全部`（新增 `folderAll` 状态）+ `根目录` + 各文件夹（名称 + 数量）；新建/重命名/删除文件夹入口。
   - 中栏 Grow：搜索框 + `ui.List`；行高 64，三行：标题 + 文件夹徽标、SQL 摘要、更新时间。
   - 右栏（宽 300）：标题 + `LibraryNoRun` 徽标、SQL 只读预览、复制/重命名/删除。
3. 行结构 `databaseLibraryRow` 增加 `Folder`、`Snippet`、`Meta`、`Statement`；`Detail` 由上述字段替代。历史行：`Snippet`=SQL 摘要，`Meta`=状态 · 时间；已保存行：`Meta`=`LibraryUpdatedFmt`。
4. Footer：左侧提示（已保存 `LibraryFooterSavedFmt` / 历史 `LibraryFooterHistoryFmt`）+ 历史模式清空按钮（`hitDatabaseWindowHistoryClear`）；右侧关闭 + 载入编辑器（primary）。
5. `databaseLibraryRows` 过滤：`!history && !folderAll` 时按 `folderChoice` 过滤；`""` = 根目录。
6. `syncDatabaseLibraryChoices`：文件夹失效时回退 `folderChoice=""`；删除收藏/历史后行选择回退首条。

## 5. i18n（三语同步）

`internal/i18n/database.go` 的 `DatabaseMessages` 新增：
`CellInspector`、`ToggleInspector`、`InspectorColumn`、`InspectorRow`、`InspectorLength`、`InspectorEmpty`、`InspectorRowFmt`、`InspectorEdit`、
`QueryClear`、`QueryHistory`、`QueryHint`、`QueryHintReadOnly`、
`AllFolders`、`LibraryNoRun`、`LibraryPreviewEmpty`、`LibraryUpdatedFmt`、`LibraryFooterSavedFmt`、`LibraryFooterHistoryFmt`。

英文 / 简体 / 繁体三张表同键同占位符；快捷键文案用 `Ctrl+Enter`（Linux 桌面）。

## 6. 验证

1. `gofmt -l` 无输出（仅针对改动文件）。
2. `/home/dp25/.local/opt/go1.26.11/bin/go vet ./internal/workbench ./internal/i18n`。
3. `/home/dp25/.local/opt/go1.26.11/bin/go test ./internal/workbench -run 'TestDatabase' -count=1`。
4. 若测试暴露布局问题（`headless.CheckLayout`），以最小改动修正间距/高度，不降低既有断言。
5. 不做本地 `go build`（仓库 AGENTS 禁止）；界面外观与真实交互未在 CI deb 上验证，报告中列为未验证项。

## 7. 七维自检

- 功能：检查器无选中时给空态；隐藏后可从状态行恢复；查询清空只在非运行态可用。
- 性能：检查器只读取当前行/列，无额外查询；查询库计数来自内存快照。
- 可靠性：旧 hit 行为保留；删除收藏/文件夹后选择回退。
- 资源：无新增后台任务或缓存。
- 安全：检查器/预览只读，不执行 SQL；编辑行沿用既有写门禁。
- 可维护性：布局改动集中在两个页面文件；文案单一真源。
- 兼容性：Redis 与 MySQL 共用查询页；历史模式隐藏文件夹栏；明暗主题使用现有令牌。

---

# 数据库页面改版 · 第三批（目录页 / panelbar / 结构页 / 会话页 / 收藏与删除对话框）

> 设计源：`../database-pages-redesign.html`（目录页 537-676、数据页 panelbar 723-794、结构页 856-917、会话页 918-982、收藏 1156-1177、删除 1179-1201）。
> 状态：第一、二批已完成（未提交）。本批只做剩余布局与入口对齐，不改查询/库/权限语义。
> 约束：不改 `../viva`；三语文案同步；最小改动；不做无关重构。

## 8. 范围与取舍

| 区域 | 设计目标 | 本批落地 | 取舍 |
| --- | --- | --- | --- |
| 目录页类型筛选 | 三段式「全部/MySQL/Redis」 | 三个 Small 按钮，选中 `ButtonSecondary`、未选中 `Ghost` | 去掉 `ui.Choice` 下拉 |
| 目录页右侧统计 | `显示 X / 共 Y` | 搜索框行末灰字 `CatalogSummaryFmt` | 不做“已连接”计数（无真实连接态快照） |
| 分组头 | 名称 + 数量 | 仅在存在命名分组时显示 `名称 + 数量` | 未分组模式保持现状 |
| 行内最近打开 | 刚刚 / N 分钟前 / N 小时前 / N 天前 | `LastOpenedAt` 相对时间；为 0 不显示 | 打开窗口时写入时间戳（当前代码从不写） |
| 空态 | 无连接：添加入口；无匹配：清除筛选 + 添加 | 无连接传 `m.Add`/`hitDatabaseAdd`；无匹配加两个按钮 | `reserveEmptyPage` 只支持单动作，无匹配单独声明 |
| 数据页 panelbar | 可移除筛选/排序 chip | 按已应用条件/排序渲染 chip，× 单条移除并重查 | 保留现有筛选/排序/列按钮与 hit |
| 数据页状态行 | 表名 · 总数 · 筛选/排序计数 | 在现有状态行追加表名与 `Filter N · Sort M` | 不新增耗时字段（已有） |
| 结构页状态行 | `N 个字段 · M 个索引` | 已加载视图计数；未加载不显示 0 | engine/charset 无元数据，不伪造 |
| 会话页 | 工具栏 + 7 项摘要 + 双表并排 | 按设计重排；保留只读解锁/刷新/重连/关闭 | TLS 仍以 ON/OFF 呈现（无 verify 明细） |
| 收藏对话框 | 480 宽 + 说明 + 三个显式标签 | 宽度 480、顶部说明、名称/文件夹/SQL 标签 | 不改保存逻辑 |
| 删除连接对话框 | 480 宽 + 影响清单 + 勾选后可用 | 四项影响清单 + `deleteAck` 勾选门禁 | 新增状态在 `databaseState`，打开/关闭重置 |
| 查询结果头复制/导出 | 结果头按钮 | **不重复添加** | 现有操作行/工具栏已有同 hit，重复会冲突；报告说明 |

## 9. 目录页

文件：`internal/workbench/database_ui.go`、`internal/workbench/database_window.go`（写入时间戳）、`internal/workbench/database_state.go`（如需）、i18n。

1. `declareDatabaseCatalogTools`：
   - 搜索框保持 `Grow(1)`。
   - `kindFilter == ""` 归一为 `"all"`。
   - 三个 `ui.Button(...).Small()`：`FilterAll` / `MySQL` / `Redis`；选中用 `components.ButtonSecondary`，未选中 `.Ghost()`；点击 `c.After` 写 `library.kindFilter` 并 `state.invalidate()`（包一层 `state.invalidate` 由现有 `State` 提供）。
   - 行末 `ui.Text(fmt.Sprintf(m.CatalogSummaryFmt, len(state.databaseCatalogEntries()), len(state.database.profiles)))`，`Shrink(0)`、`pal.muted`。
2. `declareDatabaseRows` 分组头：命名分组时 `ui.Row` 内放名称 + 数量（`fmt.Sprintf("%d", len(group.entries))`，muted）；无命名分组不显示头。
3. `declareDatabaseRow`：在状态列后、打开按钮前加固定宽（约 64）相对时间文本：
   - 新增 `databaseLastOpenedLabel(unix int64, now time.Time) string`：`<=0` 返回 ""；`<60s` → `OpenedJustNow`；`<60m` → `OpenedMinutesFmt`；`<24h` → `OpenedHoursFmt`；否则 `OpenedDaysFmt`。
   - 标签为 0 时不渲染文本（保持最小布局）。
4. 写入 `LastOpenedAt`：`openDatabaseWindow` 首次打开时调用 `state.touchDatabaseLastOpened(profile.ID)`：
   - 找到 `state.database.profiles` 对应项，写 `time.Now().Unix()`；
   - 用现有持久化入口保存（实现时以 `database_persist.go` 现有 save 函数为准；若保存函数会整表写盘，沿用）。
   - 仅内存 + 现有保存通道，不新增后台任务。
5. 空态：
   - `declareDatabaseLibrary` 的无连接分支：`reserveEmptyPage(..., m.Add, hitDatabaseAdd, iconDatabase, true)`。
   - `declareDatabaseNoMatches`：标题/说明沿用 `NoMatches`；两个按钮：
     - `m.ClearFilters`（新键）→ `library.kindFilter="all"` 并清空搜索编辑器（`ReplaceRange` 全清）+ invalidate；
     - `m.Add` → `hitDatabaseAdd`。

## 10. 数据页 panelbar

文件：`internal/workbench/database_browser_page.go`、`database_browser.go`、i18n。

1. 工具栏行（`declareBrowserData` 的 34 高 Row）改为：
   - 若 `len(appliedConditions) > 0`：每个 condition 一个 chip（`ui.Button` Small Ghost）：`列 运算符 值`（`IS NULL`/`IS NOT NULL` 无值）；点击 ×（按钮标签含 `×`）调用新 `removeAppliedBrowserCondition(index)`。
   - 否则若 `filterApplied != ""`：一个 chip `Filter: value`，× 调 `resetBrowserFilter()`。
   - 每个 `appliedSorts` 一个 chip：`列 升序/降序`（复用 `SortAscending`/`SortDescending`），× 调新 `removeAppliedBrowserSort(index)`。
   - 保留「筛选 / 排序 / 列」按钮（现 hit）与 `ui.Spacer`。
2. 新方法（`database_browser.go`）：
   - `removeAppliedBrowserCondition(index int)`：越界返回；从 `appliedConditions` 与 `filterConditions`（同下标存在时）各删一条；`pagination.Page=1`；`browseMySQLData(true)`。
   - `removeAppliedBrowserSort(index int)`：越界返回；从 `appliedSorts` 与 `sorts` 各删一条；`pagination.Page=1`；`browseMySQLData(true)`。
3. 状态行（`declareBrowserResultStatus`）：在现有状态文本后追加：
   - 表名（`browseTable`，非空时，muted）；
   - `fmt.Sprintf(m.FilterCountFmt, len(appliedConditions))` / `fmt.Sprintf(m.SortCountFmt, len(appliedSorts))`，仅计数 >0 时显示。
4. 不改 `browseMySQLData` 的查询构造与历史记录语义。

## 11. 结构页状态行

文件：`internal/workbench/database_browser_page.go`、i18n。

1. 在现有状态行（`declareBrowserStructure` 的 26 高 Row）右端追加计数文本：
   - `len(structureFieldRows) > 0` 时 `fmt.Sprintf(m.StructureFieldsFmt, ...)`；
   - `len(structureIndexRows) > 0` 时再拼 `fmt.Sprintf(m.StructureIndexesFmt, ...)`，两者都有用 `StructureCountsFmt`。
2. 出错/加载中不显示计数；不新增 engine/charset（`dbclient` 无该元数据）。

## 12. 会话页

文件：`internal/workbench/database_sessions_page.go`、i18n。

1. 工具栏（32 高）：刷新按钮（图标 + `Refresh`，`hitDatabaseWindowSessionRefresh`）→ Switch（`hitDatabaseWindowSessionAutoRefresh`）+ `fmt.Sprintf(m.AutoRefreshSecondsFmt, 10)` → Spacer → 右侧 `fmt.Sprintf(m.SessionLastOKFmt, w.sessionRefreshStatus())`。
   - `sessionRefreshStatus()` 已有“从未/运行中/上次刷新”，直接复用；文案键按状态组合。
2. 连接摘要：7 项单行 `ui.Row`，每项 `ui.Column`（label 小灰字 + value 文本，`Grow(1)`）：
   `Name` / `Address`（mono）/ `Database` / `Username` / `Transport`（`Direct`/`Credential`）/ `TLS`（`strconvBool`）/ `ReadOnly`（`strconvBool`）。
   窄宽度靠 `Ellipsis`，不新增换行布局。
3. 保留：刷新错误行、`Truncated`、`SessionReadOnlyHint`。
4. 双表并排：MySQL 时 `ui.Row` 内两个 `ui.Column` 各 `Grow(1)`，分别声明客户端/服务器状态表；Redis 只声明客户端表并占满宽度。
   - `declareSessionTable` 增加“填满高度”行为：并排时两表都 `Grow(1).Shrink(1)`，去掉状态表固定 190 高。
5. 保留只读解锁、重连、关闭按钮与现有 hit。

## 13. 收藏对话框

文件：`internal/workbench/database_window_page.go`、i18n。

1. `ui.DialogSpec.Width` 560 → 480；高度保持自适应（不写死 430，若布局测试要求可保留）。
2. Body 顶部加 `ui.Paragraph(m.FavoriteNote)`（muted，12）。
3. 三个显式标签：`m.FavoriteNamePlaceholder`（名称，已存在）、`m.Folders`（文件夹）、`m.Query`（SQL），置于对应控件前。
4. 保存/取消逻辑不变。

## 14. 删除连接对话框

文件：`internal/workbench/database_ui.go`、`database.go`、`database_state.go`、i18n。

1. `databaseState` 增加 `deleteAck bool`。
2. 打开删除（`database.go` 中设置 `pendingDelete` 处）置 `deleteAck=false`；关闭/接受后同样重置。
3. `declareDatabaseDeleteDialog`：
   - 宽度 460 → 480。
   - Body：四项影响清单（label + value，两列 Row）：
     - `DeleteScopeConnection` → `profile.Name`
     - `DeleteScopeAddress` → `profile.Address`（`profile.Database` 非空时拼 ` · database`）
     - `DeleteScopeRemoves` → `DeleteScopeRemovesValue`
     - `DeleteScopeNoRemote` → `DeleteScopeNoRemoteValue`
   - 勾选行：`ui.Checkbox(c, &state.database.deleteAck, m.DeleteAck)`。
   - 确认按钮 `Disabled(!state.database.deleteAck)`。
4. 不改变 `deleteDatabaseProfile` 的删除范围。

## 15. i18n（三语同步）

`internal/i18n/database.go` 的 `DatabaseMessages` 新增：
`CatalogSummaryFmt`、`OpenedJustNow`、`OpenedMinutesFmt`、`OpenedHoursFmt`、`OpenedDaysFmt`、`ClearFilters`、
`FilterCountFmt`、`SortCountFmt`、`StructureFieldsFmt`、`StructureIndexesFmt`、`StructureCountsFmt`、
`AutoRefreshSecondsFmt`、`SessionLastOKFmt`、`FavoriteNote`、
`DeleteScopeConnection`、`DeleteScopeAddress`、`DeleteScopeRemoves`、`DeleteScopeRemovesValue`、
`DeleteScopeNoRemote`、`DeleteScopeNoRemoteValue`、`DeleteAck`。

英文 / 简体 / 繁体三张表同键同占位符。

## 16. 验证

1. `gofmt -l` 无输出（改动文件）。
2. `/home/dp25/.local/opt/go1.26.11/bin/go vet ./internal/workbench ./internal/i18n`。
3. `/home/dp25/.local/opt/go1.26.11/bin/go test ./internal/workbench -run 'TestDatabase' -count=1`。
4. 若布局测试失败，按最小改动调整间距/高度，不放宽既有断言。
5. 不做本地 `go build`（仓库 AGENTS 禁止）；实机外观与真实交互列为未验证项。

## 17. 七维自检（本批）

- 功能：无匹配空态有两条出路；删除必须勾选；排序/筛选 chip 可单条撤销。
- 性能：chip 与计数只读内存切片；相对时间仅格式化，无轮询。
- 可靠性：移除条件/排序沿用现有重查路径；删除勾选状态打开即重置。
- 资源：无新增定时器/缓存；`LastOpenedAt` 只写一次。
- 安全：删除仍只删本地配置；勾选门禁不绕过现有 `hitDatabaseDeleteAccept`。
- 可维护性：chip 移除抽两个小方法；文案单一真源；不改查询构造。
- 兼容性：Redis 会话页只显示客户端表；TLS 仍 ON/OFF；明暗主题用现有令牌。
