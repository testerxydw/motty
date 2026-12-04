# 数据页 / Redis 页 electerm 对齐说明书（批次 4）

> 编号：006-database-browser / electerm-parity
> 依据：用户截图 2 张（数据页、Redis 页）+ electerm 本地源码 `../electerm/src/client/components/database/`
> 状态：待用户审批；审批前不修改产品代码
> 更新日期：2026-12-03
> 关联：`../pages-redesign/spec.md`（检查器批次）、`../database-workbench-v2.md`

## 1. 目标

1. 数据页（MySQL）的**结构与主轴**照搬截图 1：面包屑 + 统计、行号列、表头筛选、内联分页。
2. Redis 数据页照搬截图 2：左侧 db0–db15、键/类型/TTL 三列、下方值面板。
3. 数据页与 SQL 查询结果页**共用**表格、行号、动作组、导出、检查器，不维护第二套展示。
4. **只读 / 生产保护从连接配置（database profile）读取**，页面不提供直接开关；生产保护可临时解除（保持现有能力）。
5. **动作组位于主区表格上方的一行、靠左排列**（对齐 electerm 网格工具条），主区其余部分为面包屑、统计、分页与表格；左侧栏只保留对象树与搜索。

## 2. 证据

| 来源 | 位置 | 用途 |
| --- | --- | --- |
| 截图 1 | `.trae-cn/attachments/...17d236b8...png` | 数据页布局 |
| 截图 2 | `.trae-cn/attachments/...d70ba712...png` | Redis 页布局 |
| electerm | `db-session-head-bar.jsx` | 页签行右侧：查找/全屏（窗口级） |
| electerm | `db-view-bar.jsx`、`db-grid-pager.jsx` | 条件条、分页条（上/下页、页码、跳页、每页） |
| electerm | `db-grid-table.jsx`、`db-session.jsx` | 网格、行号、行内动作、统计文案 |
| electerm | `db-grid-columns.jsx` | 列头筛选/排序入口 |
| electerm | `db-redis-key-space.jsx`（1028 行） | Redis 工具条、键/类型/TTL、值区、动作集合 |
| electerm | `db-redis-detail.jsx`（873 行） | 选中键后的值面板 |
| motty | `internal/workbench/database_browser_page.go` | 数据页布局与网格 |
| motty | `internal/workbench/database_window_page.go` | SQL 查询结果区 |
| motty | `internal/workbench/database_redis_browser.go` | Redis 键空间、SCAN 分页、键表单 |
| motty | `internal/workbench/database_window.go` | 状态、`rebuildResultColumns`、结果源 |
| motty | `internal/workbench/database_edit.go` | 行编辑、批量、导入、写确认 |
| motty | `internal/workbench/database_browser.go` | 对象树、`rebuildBrowserSchemaRows` |
| motty | `internal/i18n/database.go` | 三语文案 |
| motty | `internal/workbench/database_persist.go`、`database_security.go` | 只读/生产配置字段与会话级临时解除 |
| 草图 | `electerm-parity/interaction-sketch.html` | 可点击交互稿（与本文档同步） |
| viva | `base/table.go`、`style/moved_types.go` | Table 能力边界（见 §3） |

## 3. viva 能力边界（照搬的硬约束）

| 能力 | 结论 | 影响 |
| --- | --- | --- |
| 列头筛选按钮 | 支持：`TableColumn.Filterable/Filtered` + `Box.FilterClicked()` + `TableState.HeaderRect` | 字段筛选以「表头漏斗」落地，而非表头下输入行 |
| 单元格自定义绘制/彩色徽标 | 不支持：`TableSource.Cell` 只返回文本 | 类型徽标降级为纯文本（`string`/`hash`/…） |
| 行号列 | 不支持内建行号 | 前插一列 `#`，在结果源中合成行号 |
| 表头与外部控件水平同步 | 不支持（表格自管 `OffsetX`） | 不做“表头下筛选输入行”，避免错位 |
| 工具栏内嵌控件 | 支持 Row/Button/TextField/pagination | 分页、动作组可内联 |

## 4. 差异矩阵与决策

### 4.1 数据页

| # | electerm 元素（截图 1） | motty 现状 | 决策 | 优先级 |
| --- | --- | --- | --- | --- |
| D1 | 页签行右侧「查找 / 导出 / 表信息」 | 页签行右侧是连接状态/重连/只读/安全徽标；导出在结果动作里 | 保留安全徽标（安全能力不删）；「表信息」映射到已有“结构”页签；「查找」由 D4 表头筛选承担 | P0（等价） |
| D2 | 第二行：面包屑 `库.表` + `统计: N 总: N (大小) 编辑: Nx` | 状态行只有 `表 · 总 N` | 新建面包屑 + 统计行，统计取当前页行数 / 总数 / 可编辑行数；**不编造表大小**（需 information_schema，列 P2） | P0 |
| D3 | 第二行右侧图标组：全屏/回收站/导出/新增数据/复制/删除数据/查找替换 | `declareResultActions` 已有复制▾/编辑/删除/导入/＋/导出/▾，横向铺开 | **收敛为主区表格上方一行、靠左的图标+文字动作组**（与面包屑同一主轴，菜单锚点跟随按钮）；导出沿用 `declareExportMenu` | P0 |
| D4 | 第三行：每列表头下筛选输入 | 顶部「筛选」按钮 + 条件面板（列/算子/值/AND-OR） | 表头列加漏斗：点击 → 打开条件面板并预填该列，`Filtered` 标记生效列 | P0（等价） |
| D5 | 行号列 | 无 | 前插 `#` 列，冻结；SQL 结果页同步获得 | P0 |
| D6 | 分页在工具条右侧（总页数/第N页/上下页/50 每页） | 分页在表格下方 | 上移到工具条右侧，移除下方分页 | P0 |
| D7 | 表格下空状态“未选择任何记录” | 检查器（Splitter）显示选中单元格；未选时提示 | 保留检查器（已按批次 2 交付），文案对齐“选择一行查看详情” | P1 |
| D8 | 行内操作图标（编辑铅笔） | 右键菜单 + 工具栏编辑 | 保留右键；行内图标暂不做（viva 无法在单元格内绘制按钮） | P2 |
| D9 | 全屏 | 无窗口级全屏语义（共享标签） | 不做 | P2 |
| D10 | 只读 / 生产保护 | 已由 `profile.ReadOnly` / `profile.ProductionProtection` 驱动，徽标在页签行 | **维持配置驱动**：页面不加开关；生产保留临时解除 5 分钟，只读保留 1/5 分钟临时解锁（均为会话级） | P0 |

### 4.2 Redis 页

| # | electerm 元素（截图 2） | motty 现状 | 决策 | 优先级 |
| --- | --- | --- | --- | --- |
| R1 | 左侧 db0–db15（带键数） | 对象树只有“键空间”+键 | 侧栏列出 db0–db15 + 键数；点击 `SELECT n` 切换并重载 | P0 |
| R2 | 页签「数据 / 终端」 | 「数据 / 控制台 / MONITOR」 | 控制台标签改为「终端」，保留 MONITOR | P0 |
| R3 | 面包屑 `db1` | 无 | 工具条左侧显示 `db{N}` | P0 |
| R4 | 按钮组：刷新/新增/复制/删除/查看数据/TTL/批量导出/PubSub/Profiler/MONITOR | 已有 匹配/应用/上一页/跳游标/下一页/新增/查看/重命名/TTL | **收敛为主区表格上方一行、靠左的动作组**（含 MATCH 过滤）；主区上方只保留 db 面包屑与分页 | P0 |
| R5 | 键表格：键 / 类型 / TTL | 直接展示 SCAN 的 `Cursor`,`Key` 两列 | 键/类型/TTL 三列；类型为文本，TTL 格式化为 `无过期 / 1d / 2h30m` | P0 |
| R6 | 下方值区（选中键显示值） | 无；“查看键”把值打进主网格 | 键表下方 Splitter 值面板：只读结果表 + 编辑入口 | P0 |
| R7 | 类型彩色徽标 | 无 | 不做（§3 单元格不能着色），记录为依赖 viva | P1（阻塞） |
| R8 | 批量 Tar 导出 / Pub-Sub / Profiler | 无 | 不做，列 P2 并记录原因 | P2 |
| R9 | 每页 200 | 固定 200 | 保持 200，按钮区显示 `200/页` 只读文案 | P1 |
| R10 | 只读 / 生产保护 | 同数据页，来自连接配置 | 左侧动作区提供「编辑连接配置」「临时解锁只读」；页签行保留只读/生产徽标与生产解除按钮 | P0 |

## 5. 详细设计

### 5.1 页布局：主区工具条（动作行在表格上方、靠左）

左侧栏只保留对象树与搜索（Redis 侧栏为 db0–db15 + 键）。主区按页签复用同一动作入口 `declareBrowserActions`，渲染为表格上方的一行，左对齐、可换行：

```
主区（database_browser_page.go）
Row A（34px）：[面包屑 库.表] [统计: n 总: N 编辑: nx] [Spacer] [分页]
Row B（28px，Flow 左对齐）：[刷新][筛选][排序][列][导出结果][导出结果▾][新增数据][复制][编辑][删除][导入][检查器]
Row C（可选）：[已应用条件 chips]（保留 declareBrowserChips）
Row D（可选）：[筛选面板]（保留）
Row E（Grow）：[Table]
Row F（可选）：[Splitter + 检查器]（保留）
```

- 页签切换时同一行换成该页签的动作：查询（运行/取消、格式化、结果动作）、结构（设计表/复制表/比较/关系/刷新）、会话（刷新/终止）、连接（编辑配置/临时解锁只读）。
- 动作按钮复用既有 `act()` 命中 ID，不新增分发分支；导出/筛选菜单以本行按钮为锚点（`ui.Menu(c, anchor, ...)`）。
- 分页仍在 Row A 右侧，`pagination.View(...).Shrink(0)`，按钮 ID 不变（`hitDatabaseWindowPageJump`）。
- 统计文案模板（i18n `BrowseStatsFmt`）：统计 = 当前页行数，总 = `resultTotal`，编辑 = `len(result.Rows)`。
- 动作行使用 `ui.Flow` 自动换行，900x620 / 960x600 下不溢出；原左侧动作区与对象树争高度的风险随之消除。
- Redis：`db{N}` 面包屑与分页留 Row A；MATCH 输入与动作同处 Row B；键表与值面板见 §5.4。

### 5.2 行号列（共用）

文件：`internal/workbench/database_window.go`

1. `databaseResultSource` 增加 `numbered bool`；`Cell(row, column)`：`numbered && column == 0` → `strconv.Itoa(row+1)`；否则读 `column-1`（`numbered` 时）。
2. `rebuildResultColumns`：
   - 两分支都在 `w.columns` 头部插入 `components.TableColumn{Title: "#", Width: 56}`；
   - `w.rows.numbered = true`（在 `w.rows.rows = &w.displayRows` 同处设置）；
   - 其他列索引整体 +1（宽度计算仍用数据列索引）。
3. 索引消费者同步（grep `w.columns`、`table.Sort()`、`previewColumn`、`frozenDisplayColumns`、`FilterClicked`）：
   - `database_browser_page.go` 表头排序：`name := w.displayColumns[column-1]`；
   - `database_window_page.go` SQL 结果区排序/预览：同样 `column-1`；
   - `frozenDisplayColumns()` 返回值 +1；
   - `previewColumn` 继续表示**数据列**索引，不偏移（`RowClicked` 不传列号）。
4. 表格 `FrozenColumns` 使用 `frozenDisplayColumns()+1`，行号列不参与排序（`Sortable:false`）。

验收：数据页与 SQL 结果页首列显示 1..N；排序点击第二列仍按第一数据列排序。

### 5.3 表头筛选（数据页）

1. `rebuildResultColumns` 中为数据页（`w.browseTable != ""`）的每列设置 `Filterable:true`、`Filtered` = 该列已有生效条件。
2. `declareBrowserData` 表格声明后：

```go
if column, ok := area.FilterClicked(); ok {
    name := w.displayColumns[column-1]
    c.After(func() { w.openHeaderBrowserFilter(name) })
}
```

3. 新增 `openHeaderBrowserFilter(column string)`（`database_view_page.go`）：
   - 若已有该列条件 → 只打开条件面板；
   - 否则追加一条 `enabled:true, column, operator:"contains", joiner:"AND"`；
   - `w.dataPanel = databasePanelConditions`、`syncFilterConditionValues(true)`、`invalidate()`；不自动查询（保持“输入值后点应用”）。
4. 表头筛选只对数据页启用；SQL 结果页不加漏斗（结果集不可回查）。

### 5.4 Redis 数据页（`database_redis_browser.go`）

结构：

```
Row A（34px）：[db{N}] [Rows: n] [Spacer] [200/页] [上一页][游标输入][应用][下一页]
Row B（28px，Flow 左对齐）：[刷新][新增][复制键名][删除键][查看数据][TTL][重命名][MONITOR][匹配输入][应用][重置]
Row C（Grow）：键表（键/类型/TTL）
Row D：Splitter + 值面板（选中键的 TYPE/TTL/值）
```

1. **键表数据源**

   `databaseRedisBrowser` 新增：
   ```go
   database   int
   dbKeys     map[int]int
   rows       [][]string   // 键/类型/TTL
   types      map[string]string
   ttls       map[string]int64
   table      ui.TableState
   pageSize   int          // 200
   detailKey  string
   detail     ui.TableState
   ```

   `loadRedisKeyspace` 完成回调里按 `browser.keys`（已排序）生成 `rows`，类型/TTL 来自汇总结果；失败缺项显示 `—`。

2. **类型/TTL 汇总（一次往返）**

   新增 `runRedisKeySummaries(ctx, client, keys) (map[string]string, map[string]int64, error)`：
   - 语句：`EVAL "<lua>" <n> <key...>`；Lua 返回扁平数组 `[type, pttl, type, pttl, ...]`；
   - Lua 单行（避免多行 token 化风险）：
     `local o={} for i=1,#KEYS do o[#o+1]=redis.call('TYPE',KEYS[i])['ok'] o[#o+1]=redis.call('PTTL',KEYS[i]) end return o`
   - 复用 `quoteRedisArgument` 逐个转义键；单批上限 200（与页大小一致）。
   - 结果解析：`result.Rows[i]` 为 `Value` 单列，按偶数位配对；`-1` → 无过期，`-2` → 已消失（跳过）。
   - 失败（ACL 禁 EVAL、脚本错误、行数不匹配）：**整页降级为仅键列**，状态行显示 `m.RedisSummaryUnavailable`，不阻塞键列表。

3. **键表渲染**（`declareBrowserData` 的 Redis 分支）

   ```go
   ui.Table(c, &browser.table, ui.TableSpec{
       Rows: hitDatabaseWindowRedisKeys, Columns: redisKeyColumns(m),
       Source: &browser.source, Striped: true, RowHeight: 30,
       Scrollbar: hitDatabaseWindowRedisKeyScrollbar,
   })
   ```
   - 列为 键（弹性）/ 类型（120）/ TTL（120）；`Sortable:true`，点击仅本地排序 `browser.rows`。
   - `RowClicked()` → `browser.selected = rows[row][0]`；`selectObject` 语义保持不变。
   - 双击行 → `openRedisKeyEditor`（复用现有编辑入口）。

4. **值面板**

   - `inspectRedisKey` 结果不再依赖主网格：完成后 `browser.detailKey = key`，值面板用独立 `ui.Table`（只读，列取 `w.result.Columns`，源 `databaseResultSource`）渲染，顶部条显示 `键 · 类型 · TTL` + 「编辑」按钮。
   - `Splitter` 默认比例 0.62，最小 160/120；未选键时显示 `m.RedisSelectKeyHint`。
   - 键表与值面板各自 `TableState`，互不串选。

5. **删除键**

   - `deleteRedisKey()`：`confirmWrite(m.DeleteRow, fmt.Sprintf(m.RedisDeleteMessage, key), "DEL "+quoteRedisArgument(key), nil, false, false, key, false)`；`pendingWrite.redisBrowser = true`；沿用 `executeRedisBrowserWrite` 的刷新与只读/生产门禁。

6. **复制键名**

   - 复用 `copyDatabaseText(key, m.CellCopied, m.CellCopyFailed)`（`RedisCopyKey` = 复制键名）。
   - 键值复制与跨键复制（COPY 命令，需 Redis 6.2）列 P2。

### 5.5 Redis 侧栏 db0–db15（`database_browser.go`）

1. 载入键空间时并行执行 `INFO keyspace`（`Exec`，解析 `dbN:keys=`），写入 `browser.dbKeys`；失败不清空已有计数，仅记录 `browser.infoError`。
2. `rebuildRedisTreeRows` 改为：
   - 顶部 16 行 `db0..db15`（`databaseSchemaRow{database: "dbN", depth: 0, count: N}`），当前库高亮/展开；
   - 当前库的键作为 depth 1 列表（沿用现有搜索过滤）。
3. `chooseBrowserSchemaRow` 对 `dbN` 行调用 `switchRedisDatabase(n)`：
   - `Exec("SELECT n")` → 成功 `browser.database = n`、`loadRedisKeyspace("0", true)`；
   - 失败 → `browser.error`，当前库不变（连接可能已切库，提示重新扫描）。
4. 连接初始库：沿用 `profile.Database`（为空按 0），连接后首次扫描前再 `SELECT` 一次，保证状态一致。

### 5.6 i18n（`internal/i18n/database.go`，三语同步）

| 键 | zh | en | ja |
| --- | --- | --- | --- |
| `BrowseStatsFmt` | `统计: %d 总: %d 编辑: %dx` | `Rows: %d Total: %d Editable: %dx` | `行: %d 合計: %d 編集: %dx` |
| `RedisTerminal` | 终端 | Terminal | ターミナル |
| `RedisKey` | 键 | Key | キー |
| `RedisType` | 类型 | Type | 型 |
| `RedisTTLColumn` | TTL | TTL | TTL |
| `RedisNoExpiry` | 无过期 | No expiry | 期限なし |
| `RedisSelectKeyHint` | 选择一个键查看值 | Select a key to view its value | キーを選択して値を表示 |
| `RedisCopyKey` | 复制键名 | Copy key name | キー名をコピー |
| `RedisDeleteMessage` | 删除键 %s？ | Delete key %s? | キー %s を削除しますか？ |
| `RedisSummaryUnavailable` | 类型/TTL 不可用（服务器未启用 EVAL） | Type/TTL unavailable (EVAL disabled) | 型/TTL 利用不可（EVAL 無効） |
| `RedisSwitchDatabaseFmt` | 已切换到 db%d | Switched to db%d | db%d に切り替えました |
| `Actions` | 动作 | Actions | アクション |

### 5.7 只读 / 生产保护（配置驱动）

来源：`internal/workbench/database_persist.go` 的 profile 字段 `ReadOnly` / `ProductionProtection`（JSON `read_only` / `production_protection`），由连接表单（`database_ui.go`）编辑并持久化。

- 页面只读取 profile：页签行徽标、生产警示条、写前门禁（`database_security.go`）都以 profile 为唯一依据；**不新增页面级开关**。
- 生产保护临时解除：沿用 `unlockProductionWrites`（5 分钟，`productionUntil`，会话级，不写配置）。
- 只读临时解锁：沿用 `unlockWrites`（1/5 分钟，`readOnlyUntil`，会话级，不写配置）。
- 左栏「编辑连接配置」复用现有连接编辑入口；保存后 profile 更新，徽标与门禁即时生效。
- 左栏「临时解锁只读」仅在 `profile.ReadOnly` 为真时渲染。

## 6. 明确不做（P2，含原因）

| 项 | 原因 |
| --- | --- |
| 类型彩色徽标 | viva 表格单元格不支持自定义绘制（§3） |
| 行内编辑铅笔图标 | 同上，保留右键菜单 |
| 表头下筛选输入行 | 表格自管水平滚动，外部控件必然错位 |
| 全屏 | motty 数据库是共享标签，无单窗口全屏语义 |
| 批量 Tar 导出 / Pub-Sub / Profiler | 超出本批次，需独立协议与安全设计 |
| 表大小统计 `(20.0KB)` | 需 `information_schema.TABLES` 额外查询，先不编造 |

## 7. 验收标准

1. 数据页出现 `库.表` 面包屑与统计文案，数值与 `resultTotal` / 当前页行数一致。
2. 数据页与 SQL 结果页首列为行号 1..N，排序点击列头仍对应正确数据列。
3. 数据页列头出现漏斗；点击一个未筛选列 → 条件面板打开且该列已预填；应用后该列表头漏斗呈激活态。
4. 分页只出现在工具条右侧一处，翻页/跳页/每页条数行为不变。
5. Redis 侧栏显示 db0–db15，非空库显示键数；点击 dbN 后键列表与面包屑同步切换。
6. Redis 键表三列为 键/类型/TTL；TTL 显示 `无过期` 或 `1d`/`2h30m`；EVAL 被禁时降级为仅键列并给出提示。
7. 选中键后下方值面板显示该键值与类型、TTL；编辑入口仍可用；删除键走确认与只读/生产门禁。
8. 900x620 最小窗口下工具条不溢出、命中测试通过；`gofmt` 无输出、`go vet` 通过、`go test ./internal/workbench -run TestDatabase -count=1` 全绿。
9. 只读/生产徽标完全由连接配置驱动：修改配置后徽标与写门禁即时变化，重开连接仍沿用配置；页面不存在直接切换开关。
10. 生产保护可临时解除 5 分钟（会话级，配置不变），解除期间写入免二次确认；只读可临时解锁 1/5 分钟，重连后恢复。
11. 动作组在主区表格上方一行、靠左排列（对齐 electerm 工具条）；左侧栏只保留对象树/搜索；900x620 下动作行可换行且不溢出，筛选/导出菜单以本行按钮为锚点弹出。

## 8. 验证命令

```sh
/home/dp25/.local/opt/go1.26.11/bin/gofmt -l internal/workbench internal/i18n
/home/dp25/.local/opt/go1.26.11/bin/go vet ./internal/workbench ./internal/i18n
/home/dp25/.local/opt/go1.26.11/bin/go build ./...
/home/dp25/.local/opt/go1.26.11/bin/go test ./internal/workbench -run TestDatabase -count=1
```

## 9. 风险与回滚

| 风险 | 缓解 |
| --- | --- |
| 行号列导致列索引偏移遗漏 | 只改 `rebuildResultColumns` 与两处排序消费；加单元测试断言 `displayColumns[column-1]` |
| EVAL 在部分托管 Redis 被禁 | 整页降级为键列 + 明确提示，不清空列表 |
| 切换库后旧 SCAN 结果串页 | 切换时 `cancelCommand()` + 重置 cursor/keys/types |
| 工具条在 900x620 溢出 | 图标化动作 + `Spacer` + 溢出时隐藏文字标签；hit 测试兜底 |
| 回滚 | 改动集中在 5 个 workbench 文件 + 1 个 i18n 文件，按任务批次独立提交 |
| 动作行在窄窗口溢出 | `ui.Flow` 自动换行 + `Spacer`；960x600 / 900x620 截图与命中测试兜底 |
| 只读/生产被误当成页面开关 | 配置驱动：左栏只跳转连接编辑；临时解除明确标注会话级、不写配置 |

## 10. 七维自检

- 功能：D1–D9、R1–R9 均有结论，未实现项有理由。
- 性能：Redis 每页 1 次 SCAN 批次 + 1 次 EVAL；INFO keyspace 一次；无逐键命令。
- 安全：删除/重命名/TTL 走既有只读与生产保护链路；EVAL 只读（TYPE/PTTL）。
- 兼容：MySQL 页面结构变化不影响查询页；Redis 保留 MONITOR/控制台。
- 可维护：无新抽象层，均在既有文件与函数内扩展；行号列复用同一结果源。
- 可测试：新增纯函数（TTL 格式化、INFO 解析、EVAL 配对）单测。
- 可回滚：按 §9 分批提交。

## 11. 审批

请确认 §4 决策（尤其：表头筛选替代筛选输入行、类型徽标降级为文本、表大小暂不做）。批准后按 `tasks.md` 顺序实施。
