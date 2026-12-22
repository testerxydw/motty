# 数据库数据页 / 查询页 / 结构页状态隔离修复设计

> 状态：设计稿，2026-12-21。
> 范围：仅分析与修复思路、落地规划和验收标准，不涉及本轮代码实现。
> 对象：`motty/internal/workbench/database*.go` 中同一数据库窗口内的「数据」「查询」「结构」三个页签。
> 证据口径：以函数名和状态字段语义为准；涉及的具体行为以 `database_window.go`、`database_browser.go`、`database_sessions.go`、`database_result_state.go`、`database_sql_batch.go`、`database_redis_browser.go`、`database_edit.go`、`database_redis_edit.go` 及对应测试为准。
> 约束：遵守 `AGENTS.md`：不修改 `../viva`；本地禁止 `go build`/`make`/`tools/test-deb.sh`；本地 Go 命令只能经 `tools/go-guard.sh`；`Paint` 声明无副作用；异步结果保留代次/序号校验；跨页逻辑收敛在 `database*.go` 独立文件，不向共享结构体追加数据库字段。

---

## 1. 结论摘要

两个偶现问题的共同根因不是某一个按钮或某一条查询，而是三个页签共享了同一份可变的「结果投影 + 浏览目标 + 运行态」：

1. **查询页与数据页共用** `result/resultColumns/resultError/actionError/elapsed/browseDatabase/browseTable/schema*` 等字段，查询执行、批量查询、清理结果或异步回调会清空或覆盖这些字段。
2. **结构页没有独立生命周期**：它的目标表取自共享的 `browseDatabase/browseTable`，它的运行态和取消信号复用了查询的命令状态（`running/commandSerial/commandCancel`），并且 UI 用共享 `running` 判断加载/禁用。
3. **页签切换同步不完整**：`ui.Tabs` 只会触发部分路径的 `After` 同步，程序化切页、异步完成和单页清理不一定经过同步；完成回调还可能无条件把查询结果写回共享投影。
4. **按钮可用性绑定了错误状态**：数据页工具栏按共享 `running` 或共享 `browseTable` 禁用；查询在后台运行或清空浏览目标后，数据页即使自身状态完好也会呈现「按钮失效」。

目标态是：**数据页、查询页、结构页各自拥有独立的数据与生命周期；共享字段只作为当前可见的 Data/SQL 页的渲染投影；结构页只消费数据页对应的表并拥有独立加载/取消/序号。** 查询结果永不改写数据页，查询状态永不清空或阻塞结构页，结构页也永不改写数据页或查询页的状态。

除上述两个现象外，继续排查发现的同类污染问题（共享运行态、侧栏/Redis 强制切页、结构目标回退读取查询投影、会话操作复用结果页命令、导出/写入异步任务未绑定来源页、结构派生对话框快照缺失、切页延迟同步窗口、声明期分页 goroutine、共享查询编辑器草稿、共享结果网格状态、非查询页重置 SQL 批量状态、渲染期状态写入等）见第 8 节。

---

## 2. 问题现象与复现路径

### 2.1 现象一：查询页切回数据页偶现按钮失效

典型路径：

1. 数据页已浏览某张表（`browseDatabase/browseTable` 非空，表格有数据）。
2. 切到查询页执行 SQL（单条查询或 SQL 批量），查询执行路径清空共享 `browseDatabase/browseTable`、清空共享结果并重建投影；查询完成后又把结果写入共享投影。
3. 在查询执行中或完成后切回数据页。若切页只走 `ui.Tabs` 且上一次 `previous/current` 判断、延迟 `After`、或程序化 `browserTab` 赋值（AI SQL、设计器、复制表、Redis 查询等直接赋值）没有走统一的槽同步，共享投影仍停留在查询结果或空投影。
4. 数据页工具栏的刷新/筛选/排序/列等按钮依赖 `browseTable` 非空且 `running == false`。查询清空浏览目标或查询在后台仍为 `running` 时，按钮被禁用；即便数据页槽中仍保存着原表格，用户也无法点击。

结论：按钮失效是「数据页浏览身份丢失 + 查询运行态污染 + 投影未恢复」三者叠加后的 UI 表现，不是按钮自身逻辑损坏。

### 2.2 现象二：查询页切到结构页下方偶发无数据

典型路径：

1. 数据页浏览表 A，结构页已具备 A 的字段/索引/DDL。
2. 在查询页执行查询（或切到查询页执行过命令）：查询执行清空共享 `browseDatabase/browseTable`，或把共享投影改写为查询结果。
3. 点击结构页：旧逻辑用共享 `browseDatabase/browseTable` 作为结构目标；共享值为空时，结构页目标为空或回退到当前查询结果选中的对象/旧 `schemaDatabase`，导致请求参数为空、目标表错误，或仅判断 `structureTable == "" && browseTable != ""` 才发起加载。
4. 即使目标表可用，`showMySQLStructure` 曾以共享 `running` 为入口守卫，并与查询共用 `commandSerial/commandCancel`。查询在途或取消时，结构加载会被拒绝、被旧序号判定为过期，或查询取消顺带取消结构上下文。
5. 结构页 UI 与操作按钮读取共享 `running`；查询运行态会让结构页显示 Running/禁用刷新，进一步掩盖「实际未加载」的状态。

结论：结构页偶发无数据是「目标表从查询页共享状态推导 + 结构生命周期与查询命令共用 + 切页触发条件不完整」造成的，不是结构 SQL 自身失败。

---

## 3. 现状逻辑与根因拆解

### 3.1 当前共享状态结构（问题基线）

`databaseWindow` 中同时存在三类字段：

- 两页结果槽：`dataPage`、`sqlPage`（`databasePageResult`），设计意图是数据页与查询页各持一份结果；`loadPageResult/storePageResult` 负责在槽与共享投影之间搬运。
- 共享渲染投影：`result`、`resultColumns`、`resultView`、`displayColumns`、`columnIndexes`、`displayRows`、`resultFromBrowser`、`resultError`、`actionError`、`elapsed`、`browseDatabase`、`browseTable`、`resultSelection`、`previewRow/Column/Formatted`、`resultTotal`、`schemaMode/schemaKind/schemaDatabase`、`redisCursor`、`batchResultError` 等。
- 数据页专属编辑/筛选/排序/分页状态：`filter*`、`sorts/appliedSorts`、`pagination`、`dataPanel`、`designer` 等。
- 结构页字段：`structureView/Database/Table/Completed/Elapsed/FieldRows/IndexRows/Rows/TableState/ColumnErrors/IndexError/Text/Error`。
- 共享命令生命周期：`running`、`browseRunning`、`commandSerial`、`browseSerial`、`commandCancel`。

问题不是「没有槽」，而是**槽与共享投影的边界没有成为唯一规则**：

- `execute` / `executeDatabaseCommand` 会清空共享 `browseDatabase/browseTable`、共享结果与投影；查询完成时又无条件 `storePageResult(&sqlPage)` + `rebuildResultColumns()`。
- `browseMySQLData` 启动时新建 `dataPage` 并清空共享投影；完成时再 `storePageResult(&dataPage)`。若期间切到查询页，共享字段被查询占用时，这些「先清共享/后写共享」都会跨页。
- SQL 批量 `startSQLBatch` / `showSQLBatchResult` 直接重置 `sqlPage` 并重写共享投影，不带目标页身份。
- Redis 键空间/检查/编辑器、行编辑写入、批量写入等异步完成回调直接读取或写入共享 `w.result`、`w.elapsed`、`w.resultError`、`storePageResult(&w.sqlPage)`。
- 结构加载与查询共用 `running/commandSerial/commandCancel`。

### 3.2 页签切换与同步缺口

`syncBrowserTab(previous, current)` 仅在部分切换路径上被调用，且依赖 `ui.Tabs` 声明处识别 `previous != w.browserTab` 后通过 `ui.After` 延迟同步。存在以下缺口：

- 程序化直接赋值 `w.browserTab = ...` 的路径绕过同步；
- 异步回调发生时页签可能已经切换，回调仍按当前共享字段写结果；
- `clearPageResult` / `clearQueryResults` / `clearPageBrowse` 等清理路径对投影的处理与当前激活页不总一致；
- 进入结构页的自动加载条件依赖共享 `browseTable`，查询清空后条件不成立；
- 同一帧内多次切页或事件/绘制时序下，`After` 只捕获一次 `previous/current` 快照，若中间还有代码改页签，可能漏掉最终状态。

### 3.3 运行态与按钮耦合

- 数据页刷新/筛选/排序/列按钮：禁用条件使用 `w.browseTable == "" || w.running`。查询在途时 `running` 为真，即使切回数据页且数据页自身没有任务，按钮也禁用；查询执行清空共享 `browseTable` 后更会永久禁用直到重新选表。
- 结构页按钮与加载状态：使用共享 `w.running`；查询取消/完成会影响结构页刷新、设计器、复制、对比、关系、重新加载等入口。
- `refreshCurrentTab`（F5）入口先检查 `w.running`，查询在途时数据页/结构页 F5 被整体拒绝。
- 写操作与行编辑完成时读取共享 `resultColumns` 并调用 `browseMySQLData`；若用户已切到查询页，会把数据页刷新结果或 `resultColumns` 写到共享查询投影上。

### 3.4 根因归纳（按优先级）

| 编号 | 根因 | 直接后果 |
|---|---|---|
| R1 | 查询命令清空/改写共享浏览目标与共享投影，完成回调无条件写共享 | 现象一、现象二 |
| R2 | 数据浏览开始/完成直接清空和写共享字段，未按目标页槽归属 | 数据页在查询页激活时被污染/恢复不全 |
| R3 | 结构页目标从共享浏览状态推导，加载入口和生命周期依赖共享 `running/commandSerial/commandCancel` | 现象二 |
| R4 | 切页同步不覆盖全部入口，程序化切页与异步回调缺少统一槽同步 | 偶现（时序相关） |
| R5 | UI 按钮/加载状态绑定共享运行态而非页面自身状态 | 按钮失效、结构页误显示 Running/被禁用 |
| R6 | SQL 批量、Redis、写入/行编辑等旁路直接操作共享结果或固定写 `sqlPage` | 跨页数据交叉的次级入口 |

---

## 4. 修复设计原则

### 4.1 状态归属单一事实源

每个页签的数据只从自己的归属状态读取；共享字段不是事实源，只是「当前可见的 Data/SQL 页」的渲染投影。

| 状态 | 归属 | 说明 |
|---|---|---|
| 数据页结果、列、列视图、显示行、选择、预览、错误、耗时、总行数 | `dataPage` | 数据浏览/数据写后刷新唯一写入目标 |
| 数据页浏览身份 `browseDatabase/browseTable` | `dataPage`（Data 激活时投影到共享） | 结构目标与数据页按钮依赖它 |
| 查询页结果、列、错误、耗时、schema 标识、Redis 分页游标 | `sqlPage` | 单条 SQL、SQL 批量、Redis 查询结果唯一写入目标 |
| SQL 批量条目与进度 | `sqlBatch`（记录目标页） | 结果条带展示写目标页槽 |
| 筛选/排序/分页/行编辑/批量编辑状态 | 数据页专属 | 仅数据页渲染和操作使用，不被查询路径修改 |
| 结构字段/索引/DDL、目标库表、加载/错误/耗时、独立序号/取消 | 结构页字段（新增独立 `structureSerial/structureRunning/structureCancel` 语义） | 不写入共享结果投影，不读取查询结果/浏览目标 |
| 共享渲染投影（`result/resultColumns/.../preview*`） | 当前 Data 或 SQL 页的只读投影 | 由统一投影函数从槽装载；结构页不使用、不修改 |

若实现时保留 `databasePageResult` 的槽结构与 `loadPageResult/storePageResult`，应把它们收紧为唯一搬运入口；任何页面逻辑不再直接零散地「先清共享、后写共享」。

### 4.2 不变量（必须逐条满足）

- **I1 数据隔离**：向 `sqlPage` 写结果（自然查询、批量、Redis 检查、SQL 页 schema 查询）绝不修改 `dataPage` 的浏览目标、结果、筛选、排序、分页、预览与错误。
- **I2 查询隔离**：向 `dataPage` 写结果/浏览目标绝不修改 `sqlPage` 的结果、错误、耗时、游标、SQL 编辑器文本与批量状态。
- **I3 结构隔离**：结构加载/完成/失败只写结构字段；结构页不读取共享 `result/browse*` 作为目标，也不写入共享投影、数据页错误或查询错误。
- **I4 结构目标一致**：结构页目标恒等于数据页当前浏览目标（库 + 表）；数据页切表时使旧结构失效并取消旧结构请求；进入结构页时若目标未加载或目标变化，必须发起对应表的加载。
- **I5 切换一致**：任何 Data ↔ SQL 切换（`ui.Tabs`、程序化切页、按键/菜单/重连恢复）在切换时把旧页投影存回其槽并装载新页投影；切换目标页为结构页时不改写共享 Data/SQL 投影（仅切走时保存原页）。
- **I6 异步归属**：异步任务启动时捕获目标页（Data/SQL）与 `generation/serial/context`；完成回调只写捕获目标页的槽，仅当该页仍是当前可见的 Data/SQL 页时才刷新共享投影；过期结果必须丢弃。
- **I7 生命周期独立**：查询取消/完成/失败不取消结构请求、不清空结构字段、不改变结构加载判定；结构取消/完成不改变查询 `commandSerial/running` 语义（物理连接上的串行门禁可保留，但不得串改页面状态）。
- **I8 UI 自持**：按钮启用、加载文案、空态与错误提示按当前页面自身状态计算：数据页按数据页目标与数据页任务，结构页按 `structureTable/structureCompleted/structureRunning`，查询页按查询任务与查询结果。

### 4.3 目标状态迁移模型

```
                 ┌────────────── Data slot ──────────────┐
                 │ result/columns/view/rows/selection    │
                 │ browseDatabase/browseTable            │
                 │ errors/elapsed/total/batchError       │
                 │ + Data-only filter/sort/pagination    │
                 └──────────────┬────────────────────────┘
                                │ load/store（仅 Data 可见时投影）
                                ▼
共享渲染投影（grid/status/buttons 的渲染输入） ◄── load/store（仅 SQL 可见时投影）
                                ▲
                 ┌──────────────┴─ Query slot ───────────┐
                 │ result/columns/error/elapsed/schema*  │
                 │ redisCursor + sqlBatch/batch state    │
                 └───────────────────────────────────────┘

结构页独立：structureDatabase/Table + structureRows/Text/Errors + structureSerial/Running/Cancel
           目标 = Data slot 的 browseDatabase/browseTable
           不进入共享投影，不读写 Data/Query 结果
```

关键流程：

- **查询执行**：`tab := resultTab()`（SQL 可见时为 SQL，兼容测试/默认 Data 场景时按当前页规则）→ 清空目标槽结果（保留该槽的 schema 标识规则）→ 运行 → 完成后写目标槽 → 仅当 `browserTab == tab` 时投影并重建列。
- **数据浏览**：先记录/读取 Data 槽浏览目标 → 新建数据页结果（保留 `browseDatabase/browseTable`）→ 运行计数与分页查询 → 完成后写 Data 槽 → 仅当 Data 可见时装载投影；查询页激活期间在后台完成也不触碰查询投影。
- **结构加载**：`ensureBrowserStructure()` 从 Data 槽取目标（必要时回退到结构自身目标/选中对象）→ 若目标相同且已完成/运行中则复用 → 否则 `showMySQLStructure` 使用独立 `structureSerial/structureRunning/structureCancel` 启动三组只读查询 → 完成只写结构字段；切页同步负责在进入结构页时触发 `ensureBrowserStructure`。
- **页签切换**：统一 `setBrowserTab`/`syncBrowserTab`：退出 Data/SQL 时保存其投影到槽；进入 Data/SQL 时装载目标槽并重建列；进入结构页时调用 `ensureBrowserStructure()`；离开 Monitor/Sessions 保持原有计时器清理。`ui.Tabs` 与所有程序化改页签路径统一走该入口或同样的同步规则。

### 4.4 运行态与并发策略

- 物理层：`dbclient.Client` 的命令门禁仍串行同一连接上的命令，这是协议层现实；设计上不声称「查询与结构并发到驱动」。
- UI 状态层：
  - 查询在途时切到数据页：数据页按钮不得因查询 `running` 禁用；数据页目标保留；用户触发数据刷新时按既有取消/排队策略处理（查询可被取消或等待门禁，但不能清空数据页状态）。
  - 查询在途时切到结构页：结构页必须显示数据页表结构或正在加载/Running；结构请求使用独立上下文与序号；查询取消/完成不得让结构结果被判过期；查询完成后结构仍可完成；结构失败显示结构自身错误。
  - 数据页切表：`clearMySQLStructure` 取消旧结构请求、递增结构序号并使旧结果不可落地；随后数据页加载新表；切到结构页时加载新表结构。
  - 结构页刷新/按钮：使用 `structureRunning` 与结构目标判断禁用，不使用查询 `w.running`。
  - `refreshCurrentTab`（F5）按当前页分别判断：数据页看数据目标/数据任务，结构页看结构目标/结构状态，不因查询运行整体拒绝。

---

## 5. 修复思路与落地规划

按「先建立槽所有权与统一同步，再逐条切断旁路，再独立结构生命周期，最后处理 UI 与回归」分阶段落地。每阶段保持小 diff、可单独定向测试。

### 阶段 0：基线与测试固化（实施前）

1. 确认并整理工作区未提交改动，避免与并行标签对齐改动混在同一提交；锁定当前 HEAD 作为行为对照。
2. 先补齐能稳定复现两个现象的 headless 测试（失败测试先行）：
   - 数据页有表 → 切查询页执行查询 → 切回数据页：数据表名/列/行仍在，刷新/筛选/排序/列按钮非禁用且点击能发起数据请求且结果仍落数据页。
   - 查询执行中切回数据页：按钮不被查询运行态禁用；查询完成不覆盖数据页结果。
   - 查询执行（清空共享浏览目标的路径）或查询在途 → 切结构页：结构页加载的是数据页当前表，字段/索引/DDL 可见；查询取消/完成不取消结构请求、不清空结构结果。
   - 查询页错误/耗时/结果不出现在数据页或结构页；结构页错误不写入数据页/查询页 `resultError/actionError/elapsed`。
3. 固化测试时段：涉及异步与跨 goroutine 的用 `application.Delivery().Post` 或受控队列驱动，使用 `tools/go-guard.sh go test ...`。

### 阶段 1：槽所有权与统一投影入口

涉及文件：`internal/workbench/database_result_state.go`、`database_sessions.go`、`database_browser_page.go`、`database_window.go`。

设计动作：

- 明确并注释 `databasePageResult` 字段完整性：结果、列、视图、显示行、fromBrowser、selection、preview、错误、耗时、总数、schema 标识、Redis 游标、批量错误、浏览标识等，`loadPageResult/storePageResult` 必须对称搬运，避免新增字段漏搬造成「切页丢状态」。
- 引入统一语义函数（命名可按实现调整）：
  - `resultTab()`：确定命令应落入的结果页（SQL 可见时为 SQL；Data 可见时为 Data，用于兼容测试与默认态）。
  - `dataBrowseTarget()`：始终从数据页槽（Data 激活时从共享投影/已存槽）读取当前库表，不读取查询页清空后的共享值。
  - `clearPageBrowse(tab)`：只清目标页浏览标识，不触碰其他页。
  - `clearPageResult(tab)`：清空指定槽，仅当该页可见时同步投影。
  - `switchPageResult/loadPageResult/storePageResult`：明确「仅搬运，不做页面业务清理」。
- 重写 `syncBrowserTab(previous, current)`：
  - 离开 Data/SQL 时只保存其投影到对应槽；
  - 进入 Data/SQL 时只装载对应槽并重建列；
  - 进入结构页时触发 `ensureBrowserStructure()`；
  - 保留离开 Monitor/Sessions 的计时器清理既有行为；
  - 不在 `syncBrowserTab` 内再次直接赋 `browserTab`，避免测试与 UI 的调用顺序错乱。
- 提供 `setBrowserTab(tab)` 供所有程序化切页调用，内部执行 `browserTab = tab; syncBrowserTab(previous, tab)`；`ui.Tabs` 的延迟 `After` 也统一走同步规则。
- 替换所有程序化直接赋值 `w.browserTab = ...`（AI SQL、设计器、复制表、Redis 键空间/详情/监控等），统一走 `setBrowserTab` 或明确的槽保存规则。
- `connect()` 重连时重置两槽后装载当前激活页槽的投影，而不是无条件装载 Data 槽；共享 schema 字段按激活页语义清零。
- `clearQueryResults` 只清 SQL 槽；仅当 SQL 页可见时更新投影；保留 SQL 编辑器文本与无结果时隐藏按钮的既有行为。

产出验收：页签切换测试、页槽快照测试通过；静态检查 `gofmt -l`、`go vet`、`git diff --check`。

### 阶段 2：切断查询/批量/旁路写入对共享状态的跨页影响

涉及文件：`database_window.go`、`database_sql_batch.go`、`database_edit.go`、`database_redis_browser.go`、`database_redis_edit.go`、`database_browser.go`。

设计动作：

- `execute(statement)`：只 `clearPageBrowse(resultTab())`，不再直接清共享 `browseDatabase/browseTable`。
- `executeDatabaseCommand`：
  - 参数化目标页或在入口捕获目标页；写队列 `queuedWrite` 记录入队时的目标页，重放时写回原目标页。
  - 启动时只重置目标槽（写操作命中 Data 时保留其浏览目标；schema=true 时按既有语义保留目标槽 schema 标识）；仅目标页可见时装载投影。
  - 完成回调写捕获目标槽的 result/columns/error/elapsed/游标；仅目标页仍可见时 `loadPageResult` + `rebuildResultColumns`；不再无条件 `storePageResult(&sqlPage)`。
  - 写失败/成功错误只进目标槽；不再用共享 `failAction` 把非当前页错误显示到当前页。
- `execute`/`executeWith*` 调用方：查询结果目标由 `resultTab()`/显式页决定；行编辑完成后的 `browseMySQLData` 与 `resultColumns` 恢复只按 Data 目标处理，查询页激活时不改写共享查询列。
- SQL 批量：
  - `databaseSQLBatch` 记录目标页；`startSQLBatch` 只重置目标槽并清目标页浏览标识；`launchSQLBatchStatement` 只清目标槽投影；`showSQLBatchResult` 写目标槽，仅目标可见时装载投影。
  - 批量部分失败提示 `batchResultError` 归属于目标页槽并在数据刷新过程中保留（数据页自己的提示不被覆盖丢失）。
- Redis：
  - `loadRedisKeyspace` 切到 Data 页（统一入口），完成回调从 Data 槽读取结果，不读共享 `w.result`。
  - `inspectRedisKey` 写 Data 槽详情，不再把结果无条件存到 `sqlPage`；`inspectSelectedRedisKey` 只清目标页浏览标识。
  - `executeRedisEditorWrite` 以入口捕获的目标页槽为结果归属，不再固定写 `sqlPage`，错误/耗时/游标只进目标槽。
- `loadBrowserSchema` 完成回调：非 Data 激活时错误写入数据页槽的 `actionError`，不污染当前页共享 `actionError`；自动选择首表仅在数据页可见且数据页无浏览目标时触发，避免后台 schema 完成把用户从查询页强行拉回数据页。

产出验收：SQL 批量/写入/Redis/行编辑测试全部通过；新增「查询激活时 Data 后台刷新不触碰查询投影」「查询激活时 Redis 数据页操作不影响查询」测试。

### 阶段 3：数据页浏览路径与按钮状态解耦

涉及文件：`database_browser.go`、`database_browser_page.go`、`database_window.go`。

设计动作：

- `refreshBrowserSchema`：切到数据页后进行；数据页浏览/刷新不再因查询 `running` 整体返回；需要时按既有策略取消后台查询（只取消查询自身上下文），不修改结构状态。
- `selectBrowserTable`：
  - 先 `setBrowserTab(Data)` 使 Data 槽就绪；
  - 以 Data 槽浏览目标判断是否切表；
  - 切表时清理筛选/排序/错误/面板/选择器文本，调用 `clearMySQLStructure()` 取消并失效旧结构；
  - 更新 Data 槽浏览标识，仅当前 Data 时同步共享投影；重置分页并调用 `browseMySQLData`。
- `browseMySQLData`：
  - 入口将当前 Data 共享投影存回槽（当 Data 可见），读取 Data 槽目标与列；
  - 新建数据页结果时保留 `browseDatabase/browseTable`、预览默认值；
  - 启动时只清理/装载 Data 槽，不触碰查询槽与查询共享投影；
  - 完成回调校验 `browseSerial/generation`，写入 Data 槽 result/columns/total/view/fromBrowser/elapsed/error；仅 Data 可见时 `loadPageResult` + 列宽滑块同步；否则静默更新槽等待下次进入数据页；
  - 筛选/排序/分页应用只在 Data 槽列上校验；查询页可见时后台完成也不改写查询页的排序/分页共享字段（若这些字段仍共享，应只在 Data 可见时操作，或一并收纳到数据页状态；至少确保查询页面不读取它们且完成回调不覆盖查询投影）。
- `declareBrowserDataActions` / 空态重试：禁用条件改为数据页自身状态：`browseTable == "" || browseRunning`（写操作进行中是否禁用按数据页任务状态决定，但不得使用查询的 `running`）；重试按钮使用数据页任务状态。
- 数据页状态栏/结果提示：避免把后台查询的 `running` 显示为数据页正在加载；数据页任务态与查询任务态分离展示。
- `refreshCurrentTab`：按当前页分别守卫；Data 页检查 Data 目标/数据任务；Structure 页检查结构目标/结构状态；查询页保持不刷新；Session/Monitor 保持原行为。

产出验收：现象一回归测试通过（查询后/查询中切回数据页按钮可用且结果正确）。

### 阶段 4：结构页独立生命周期与目标规则

涉及文件：`database_browser.go`、`database_browser_page.go`、`database_window.go`、`database_duplicate.go`。

设计动作：

- 新增/明确独立结构生命周期状态：`structureSerial`、`structureRunning`、`structureCancel`；`clearMySQLStructure` 递增 `structureSerial`、取消并清空 `structureCancel`、复位 `structureRunning` 与所有结构字段/表状态/行投影。
- 重写 `showMySQLStructure(database, table)`：
  - 入口只要求未关闭、client 可用、目标库表非空；**移除共享 `running` 守卫**；
  - 目标变化时先 `clearMySQLStructure`；同一目标重新加载时取消旧 `structureCancel` 并递增新结构序号；
  - 使用独立 `ctx, cancel := context.WithCancel(w.ctx)` 与 `structureSerial`，不修改共享 `commandSerial/running/commandCancel`；
  - 进入结构页通过 `setBrowserTab(Structure)`（或等价槽保存/切页逻辑），使从 Data/Query 进入时正确保存旧页投影；不重建/不清空共享 Data/SQL 投影；
  - 三组查询在独立 goroutine 执行，完成校验 `closed/generation/structureSerial`；成功/失败只写结构字段；完成释放 `structureCancel`。
- 新增 `ensureBrowserStructure()`：
  - 仅 MySQL/client 可用；
  - 目标优先 `dataBrowseTarget()`（数据页当前表）；若为空只回退到结构自身当前目标或连接默认库/数据页槽内已保存的选择上下文，不得读取查询页共享 `result/schemaMode/schemaKind/table.Selected()/browse*` 推导目标；
  - 若与当前结构目标相同且正在运行或已完成，则不重复加载；
  - 否则调用 `showMySQLStructure(database, table)`；
  - 进入结构页由 `syncBrowserTab` 调用该函数，不再依赖 UI 的第二个 `After` 条件。
- `showBrowserStructure`（结构页刷新按钮/操作入口）：
  - 结构页可见且已有结构目标时重载该目标；
  - 否则优先 Data 页目标，再回退结构自身目标或连接默认库，不使用查询页共享结果/选中对象推导。
- `clearMySQLStructure` 调用点核对：数据页切表、连接重置/关闭窗口（dispose 需能取消结构上下文）、目标变化；`clearMySQLStructure` 不触碰查询命令状态。
- 结构页 UI `declareBrowserStructure` / 操作声明：
  - 加载、错误、空态、耗时全部使用结构字段与 `structureRunning`；
  - 设计器/对比/关系/刷新/复制表按钮禁用逻辑使用 `structureRunning`、结构目标或 `dataBrowseTarget()`，不使用查询 `w.running`；
  - 复制表回退目标改用 `dataBrowseTarget()`；对比/关系/设计器目标继续使用结构库表字段（进入结构页时已由 `ensureBrowserStructure` 绑定到数据页表）。
- 结构目标与数据页切表一致性：数据页 `selectBrowserTable` 清空结构后，若用户当前就在结构页（极少数路径）应确保重新绑定或按切页逻辑处理；常规路径切到结构页时由 `ensureBrowserStructure` 加载新目标。
- 兼容现有测试：`showMySQLStructure` 本身仍可独立调用（测试与工具入口），调用后应进入结构页且不依赖共享查询状态；结构请求完成判定保持 `!w.running && w.structureCompleted` 可成立（因为结构不设置共享 running）。

产出验收：现象二回归测试通过（查询执行/查询在途/清空浏览目标后进入结构页仍显示数据页表结构；查询取消/完成不影响结构；结构错误独立；结构不改写数据/查询状态）。

### 阶段 5：收尾与一致性巡检

1. 全局搜索并审计所有 `w.browserTab =` 直接赋值、`storePageResult`、`resultColumns =`、`resultError =`、`actionError =`、`elapsed =`、`running =` 写入点，确认每个写入都有明确目标页/当前页条件。
2. 审计异步完成回调（browse、command、batch、Redis keyspace/inspect/editor、edit/batch write、structure、schema load、sessions）均校验代次/序号与目标页。
3. 更新或补充数据库测试与必要的测试辅助（例如受控 Post 队列），确保无 flaky：异步等待以状态条件/通道驱动，不用固定 sleep。
4. 验证层级：静态检查（`gofmt -l`、`git diff --check`、`tools/go-guard.sh go vet ./internal/workbench`）→ 定向测试（`tools/go-guard.sh go test ./internal/workbench -run 'TestDatabase|TestRedis' -count=1`）→ 竞态测试（相关异步测试 `-race`）→ 由 CI 构建/打包后在 Xvfb 虚拟屏验证真实界面并保存截图到 `artifacts/`；本地不执行 `go build`/`make`。

---

## 6. 测试与验收矩阵

| 场景 | 前置 | 操作与断言 | 对应问题 |
|---|---|---|---|
| 查询后切回数据页 | 数据页浏览 `app.users` 有行 | 切查询页执行单条查询成功；切回数据页：`browseDatabase/browseTable` 保持，结果列/行仍为数据页内容，刷新/筛选/排序/列按钮非禁用且可触发数据查询 | 现象一 |
| 查询在途切回数据页 | 查询块挂起（受控 client/Post） | 切数据页：按钮可用，数据页结果仍在；查询完成后查询结果只进 `sqlPage`，数据页投影与按钮状态不变 | 现象一 |
| SQL 批量后切回数据页 | 数据页已有表 | 执行多条查询批量并切换结果条目；切回数据页结果不被覆盖、浏览标识不丢 | 现象一 |
| 程序化切页 | 数据页有状态 | AI SQL/设计器/复制表/Redis 等路径切到查询页再切回，槽同步完整，无需依赖 UI `After` 偶然触发 | 现象一/四 |
| 查询后进结构页 | 数据页 `app.users`，先执行查询（含会清空共享 browse 的路径） | 点结构页：请求为 `app.users` 的 FULL COLUMNS/INDEX/CREATE；字段/索引/DDL 可见；结构目标/结果不被查询结果替换 | 现象二 |
| 查询在途进结构页 | 查询挂起或持续运行 | 进入结构页后结构页处于自身加载/完成状态；取消查询不取消结构请求；查询结束后结构结果正确落地，不被序号判过期 | 现象二 |
| 数据页切表后进结构页 | 数据页先表 A 后切表 B | 旧结构被取消/清空；进入结构页加载 B；旧 A 的迟到完成结果被 `structureSerial` 丢弃；显示 B 的字段/索引/DDL | 现象二/I4 |
| 结构隔离 | 数据页有结果/错误/耗时/筛选排序分页预览；查询页有结果/错误 | 加载结构前后：共享数据/查询结果、`resultError/actionError/elapsed/filter/sorts/pagination/preview` 不变；结构错误只在结构字段显示；结构请求不带查询结果/选中对象污染 | 现象二/I3 |
| 查询与数据错误隔离 | 数据页/查询页各自可失败 | 查询失败只显示查询错误；数据浏览失败只显示数据错误；结构失败只显示结构错误；互不覆盖 | R1/R3 |
| 清理查询结果 | 数据页有表、查询页有结果 | 查询页清空结果仅清 SQL 槽/投影并保留查询文本；切数据页仍显示原表原数据 | I1 |
| 写/行编辑/Redis | 数据页编辑或 Redis 详情/编辑 | 写完成刷新只作用于目标页槽；查询页激活时不被数据刷新覆盖；SQL 页写不影响数据页 | R6 |
| F5 刷新 | 数据页/结构页/查询页 | 数据页/结构页不受查询 `running` 拒绝；结构刷新只重载结构目标；查询页行为保持 | R5 |
| 关闭/重连 | 结构请求/查询在途 | `clearMySQLStructure` 与 `cancelCommand` 各自取消对应上下文与序号；关闭后旧回调不更新已关闭窗口或新连接状态；幂等无遗留 goroutine 修改状态 | I7 |

验收标准（对应原始两项需求）：

1. 任意查询（单条、批量、Redis 查询、写后刷新）完成后或进行中，从查询页切回数据页，数据页保留其原表浏览状态与结果；数据页刷新/筛选/排序/列/分页等按钮不被查询运行态或查询清理逻辑禁用；操作结果仍写回数据页。
2. 任意查询状态（刚执行完、正在运行、已取消、失败、已清空结果）下从查询页切到结构页，结构页始终展示数据页当前表的结构（或正在加载该表结构）；查询结果、错误、运行态与取消不改变结构目标，不清空结构数据，不阻止结构加载完成。

---

## 7. 风险、边界与实施注意事项

1. **物理连接串行**：`dbclient` 对同一连接的命令门禁仍会串行执行；上述隔离是页面状态/生命周期隔离，不代表结构请求与查询在协议层并发。若查询长时间占用门禁，结构页应显示自身加载状态并可等待查询结束/取消，而不是显示空数据。
2. **测试与生产的目标页规则**：现有部分测试将 `browserTab` 留为默认值（Data）执行查询并断言 `w.result`；生产查询页处于 SQL 激活态。`resultTab()` 及相关目标规则需兼容这种测试习惯，同时保证生产 SQL 页结果落 SQL 槽。推荐在测试中明确设置页签，减少对默认零值的隐性依赖。
3. **共享字段残留清理**：过滤/排序/分页/预览等如果继续保存在共享结构（数据页专属），必须保证查询页不读取/不写它们、查询完成不覆盖投影时也不误清它们；若后续继续解耦，可再收敛为数据页私有状态，但不应在本修复中扩大结构改动面。
4. **`Paint` 无副作用**：所有切页加载、刷新、结构请求仍由事件/回调/`After` 后的异步任务触发，不在声明绘制期间同步启动连接或查询；`ui.After` 只做状态同步与任务触发，不执行数据库 I/O。
5. **旧结果丢弃**：每个异步入口捕获 `generation`、页面槽身份与对应 serial；窗口关闭、重连、取消、切表/目标变化后，旧回调必须直接返回，不得更新新状态或覆盖新请求的 `running/structureRunning`。
6. **上游解耦**：改动全部限制在 `internal/workbench/database*.go` 与 `internal/i18n/database.go`（如涉及文案需同步三语）；若需触碰共享文件，仅按 `AGENTS.md` 白名单最小入口，不向共享结构体追加数据库字段。
7. **工作区并行改动**：实施前确认当前分支/工作区无未提交的并行改动混淆基线（例如标签对齐相关改动），避免与状态隔离修复混交；每阶段独立验证再进入下一阶段。
8. **不宣称本地真机验证**：自动化测试仅证明 headless 状态与交互逻辑；真实界面验收须由 CI 构建 Debian 包后在虚拟显示中按验收清单执行并留存截图，不将测试结果表述为真机/真实数据库验证。

---

## 8. 扩展审计：其他同类跨页/跨状态污染问题

> 说明：以下问题是在原始两个现象之外继续排查所得，根因与 R1–R6 同类：同一窗口内的可变状态被多个页面或非页面动作共用，且入口守卫、异步完成回调或清理动作按「当前页」而非「发起页/归属页」判定。本节只记录问题与设计修复方向，不代表代码已修改。
> 证据以现有实现函数语义为准，重点涉及 `database_window.go`、`database_browser.go`、`database_browser_page.go`、`database_window_page.go`、`database_redis_browser.go`、`database_redis_edit.go`、`database_edit.go`、`database_import.go`、`database_library.go`、`database_sessions_kill.go`、`database_sessions_page.go`、`database_compare.go` 及对应测试。

### 8.1 共享运行态仍横跨数据页、查询页及其他页面

**现象与证据**

- 数据页浏览 `browseMySQLData` 使用共享 `running`、`commandCancel`、`browseRunning`；入口发现 `w.running` 时直接 `cancelCommand()`。`cancelCommand()` 会递增 `commandSerial/browseSerial`、清空写队列、取消正在执行的 SQL 批量并取消当前命令上下文。
- 查询页 `runEditorQuery`、`startSQLBatch` 在 `w.running` 时直接返回；`executeDatabaseCommand` 对所有非写命令在 `w.running` 时静默返回 `false`；`formatEditorSQL`、`sqlCompletionEligible`、查询库加载、收藏保存、导出菜单等也读取共享 `running`。
- 查询页 `declareQuery` 按 `w.running` 决定显示「运行」还是「取消运行」并禁用编辑器、保存/清空/格式化按钮。若数据页后台浏览仍在进行，用户切到查询页会看到「取消运行」被禁用编辑器；此时点击「取消运行」实际可能取消的是数据页任务，而不是查询。
- 反向同理：SQL 查询或 SQL 批量运行期间切到数据页刷新/分页/切表，数据页入口可能取消查询或批量；批量写队列错误通过 `clearWriteQueue` → `failAction` 写入当前共享 `actionError`，可能显示到查询页。
- Redis 编辑器翻页/保存、Redis 详情 TTL/复制/重命名、Redis 键空间分页、会话页 Reconnect/KillSession、侧栏刷新等按钮的禁用条件也读取共享 `running`。

**根因**

`running/commandSerial/commandCancel/browseRunning` 同时承担「物理连接命令门禁」和「当前页面任务状态」两种职责。页面只能看到自己页面的任务，却被另一个页面的任务状态阻塞、改变按钮语义或被其取消。

**修复方向**

- 将任务生命周期按归属页拆开：数据浏览使用数据页自己的 running/serial/cancel；查询与 SQL 批量使用查询页自己的 running/serial/cancel；Redis 编辑器、Redis 键空间、会话刷新/终止、导出等各自持有独立请求序号/取消信号/错误。结构页已独立的 `structureSerial/structureRunning/structureCancel` 保持不变。
- 物理连接门禁仍由 `dbclient.Client` 串行保证，但不再复用页面状态字段表达。连接忙时，页面显示自身「等待/执行中」状态或按明确策略排队/等待；不得因为其他页面在运行就禁用本页入口，也不得让本页动作静默取消其他页面任务。
- `cancelCommand` 仅取消调用方所属页面的任务，不得同时取消 SQL 批量、写队列或其他页面任务；跨页取消只允许用户显式操作其正在查看的任务。
- 按钮禁用、状态栏、运行文案和错误只读取当前页面自身的任务状态；共享 `running` 若保留过渡期，必须收敛为「连接层忙」而非任一页面的运行态。

**验收要点**

- 数据页刷新/分页在途时切到查询页：编辑器可输入、Run/Format/Save/Clear 可用，不显示查询的 CancelRun；查询执行/取消只影响 `sqlPage`，不修改 `dataPage` 浏览目标与结果。
- SQL 查询或批量在途时切到数据页：数据页刷新/筛选/排序/列/分页入口不被查询 `running` 禁用；操作只影响数据页，不静默取消查询/批量；若物理连接门禁阻塞，显示数据页自身等待/执行状态。
- 数据页动作不会触发 `sqlBatch` 被取消；查询取消不会清空数据页结果或写队列中的其他页写请求。

### 8.2 侧栏刷新与 Redis 刷新/写入完成会强制切回数据页

**现象与证据**

- 侧栏刷新按钮在 MySQL 各页签均可见；`refreshBrowserSchema` 入口第一行调用 `setBrowserTab(databaseBrowserData)`，随后如果 `w.running && !w.browseRunning` 还会 `cancelCommand()`。用户在查询页或结构页点击侧栏刷新会被强制拉回数据页，并可能中断查询或批量。
- Redis `loadRedisKeyspace`、`inspectRedisKey` 内部调用 `setBrowserTab(databaseBrowserData)`；`loadRedisKeyspace` 在 `w.running` 时先 `cancelCommand()`。
- Redis 写操作 `executeRedisBrowserWrite` 成功后无条件调用 `loadRedisKeyspace("0", true)`；`switchRedisDatabase` 的 `SELECT` 成功回调也调用 `loadRedisKeyspace`。这些回调发生在异步完成时，若用户已切到 Redis 终端/Monitor（或 MySQL 查询/结构页逻辑复用同类刷新），会被强制拉回数据页。

**修复方向**

- 将「加载/刷新数据或目录」与「切换可见页签」分离：刷新目录只更新 schema/键空间数据与侧栏树，不改 `browserTab`；只有用户显式切页或显式进入数据页的动作才允许切页。
- Redis 键空间刷新、键检查、数据库切换、写后刷新只更新数据页槽/`redisBrowser` 状态；当数据页不可见时静默更新，不主动激活数据页，也不取消其他页面任务。
- `refreshBrowserSchema` 按当前页语义只刷新目录（或在当前页为数据页时刷新数据）；在查询页/结构页调用不得改变页签，不得取消查询/批量，不得清空结构状态。

**验收要点**

- 查询页或结构页点击侧栏刷新：页签保持当前页，查询在途不被取消，侧栏目录更新；数据页槽目标不被改写。
- Redis 数据页发起写/切换 db，在请求完成前切到 Redis 终端/Monitor：完成回调只更新数据页数据与键空间，当前页保持终端/Monitor，不回跳、不清空当前页状态。

### 8.3 结构页目标回退仍可能读取查询页共享投影

**现象与证据**

- `ensureBrowserStructure` 与 `showBrowserStructure` 在 `dataBrowseTarget()` 为空时，会回退到 `selectedObjectName()` 与 `w.schemaDatabase`；而 `selectedObjectName()` 读取共享 `w.schemaMode/w.schemaKind/w.result/w.table.Selected()`。
- `syncBrowserTab` 从查询页切到结构页时只把共享投影存回 `sqlPage`，并不清空共享投影；因此共享 `w.result/w.schemaMode` 仍可能是查询页内容。若数据页没有浏览目标，而用户在查询页执行过 `SHOW DATABASES`/`SHOW TABLES` 并选中某行，再切到结构页，结构目标可能从查询结果选中行推导出来，导致加载错误的表或空目标。
- 结构页标题来源在 `declareBrowserStructure` 中于 `structureTable == ""` 时回退读取共享 `w.browseDatabase/w.browseTable`，而不是 `dataBrowseTarget()` 或结构自身字段，可能显示查询页/旧共享投影的库表名。

**根因**

属于上一轮已解耦结构生命周期之外的残留回退链：结构目标回退仍把「共享投影」当作通用全局状态，而共享投影在查询页激活时实际表示查询结果。

**修复方向**

- 收紧结构目标来源：`dataBrowseTarget()`（仅数据页槽）→ 结构自身当前有效目标（仅同一连接/同一 generation）→ 连接默认库；没有表目标时不发起结构查询，显示结构页空态/目标缺失提示。禁止从 `selectedObjectName()` 的共享查询结果或 `w.schemaMode/w.schemaKind` 推导结构页目标。
- 结构页标题、空态、按钮与刷新目标统一使用 `structureDatabase/structureTable` 或 `dataBrowseTarget()`；不得回退共享 `w.browseDatabase/w.browseTable`。
- `syncBrowserTab` 进入结构页时完成旧页槽保存后，不再依赖共享投影做结构推导；若保留「选中对象查看结构」入口（例如查询页工具栏的 ShowCreate），该入口应显式传入目标库表而不是让结构页自动从查询结果回退。

**验收要点**

- 数据页无浏览目标；查询页执行 `SHOW TABLES` 并选中一行后切结构页：结构页不得加载查询页选中的表；若没有可用数据页目标，应显示空态/未选表，且查询页 `sqlPage` 结果与选择保持不变。
- 结构页标题在任何进入路径下都不出现查询页的库表名或查询结果字段名。
- 数据页已有表目标时，查询页执行任意查询后切结构页仍只加载数据页目标表。

### 8.4 会话页操作复用结果页命令路径，会清空查询页槽与共享运行态

**现象与证据**

- `submitSessionKill` 使用通用 `executeWith(statement, ...)` 执行 `KILL`/`CLIENT KILL`，没有指定结果归属页。
- `executeWithCompletion` 入口通过 `resultTab()` 决定目标槽；`resultTab()` 仅在 `browserTab == Data` 时返回 Data，其他页签（Structure、Sessions、Monitor 等）一律返回 SQL。
- 因此在会话页执行「终止会话」会按 SQL 页目标重置 `sqlPage`、清空其浏览标识并写入共享 `running`；而用户切回查询页后原查询结果已被清空。若查询页在后台仍有结果，也会被该操作覆盖/清空。类似地，`canKillSession` 读取共享 `w.running`，会话页 Reconnect 按钮也按共享 `w.running` 禁用。
- 该路径的错误通过共享 `actionError` 显示，可能出现在当前非结果页或下一次切页后的结果页。

**修复方向**

- 会话终止使用会话页自己的异步任务生命周期（独立序号/取消/运行态/错误），或使用显式「不落结果页」的命令执行入口；不得写入 `dataPage/sqlPage`，不得修改共享结果投影与 `schemaMode` 等结果页字段。
- `resultTab()` 只对 Data/SQL 两个结果页有定义；非结果页不得隐式回退 SQL。若其他非结果页需要执行命令，必须显式声明无结果页或专属任务状态。
- 会话页按钮禁用、错误提示、加载状态只读取会话页自身状态；物理连接忙时使用会话页自己的等待/忙提示。

**验收要点**

- 查询页有结果，切会话页执行终止会话：查询页结果、列、错误、浏览标识不被清空；切回查询页结果仍在且内容不变。
- 会话 KILL 在途不使查询页显示「取消运行」或进入共享运行态；KILL 失败只在会话页/对话框显示错误。
- 会话页刷新与 KILL 互不干扰，按钮状态由会话页任务状态决定。

### 8.5 导出异步任务未绑定发起页与源表，直接写共享错误/导出状态

**现象与证据**

- 导出范围选择 `exportScopedResult` 启动异步查询时只捕获客户端、generation 和已生成的 SELECT 语句；完成回调直接调用 `exportResultData(format, result)`。
- `exportResultData` 在 `sql` 格式下重新读取当前共享 `w.browseDatabase/w.browseTable` 生成 INSERT 目标。若导出过程中用户切到查询页（共享 browse 被清空）或切到数据页另一张表，最终 SQL 文件可能缺少目标或写入错误表名。
- 导出成功会清空共享 `w.actionError`，失败调用 `failAction` 写入当前激活页的 `actionError`；异步完成时用户可能已经切页，导致错误显示到不相关页面。
- `exportLoading/exportScope/exportFormat/exportMenu` 为窗口级共享状态；`canScopeExport` 也读取共享 `w.browseTable/resultColumns`。数据页导出在途会禁用查询页导出按钮，或让查询页判断导出范围时使用另一页的上下文。

**修复方向**

- 导出请求在发起时捕获归属页、目标数据库/表、结果列/范围快照（含过滤/排序/当前结果数据）、generation 与请求序号；完成回调只使用快照，不再读取当前共享投影。
- SQL 导出的目标表使用捕获的 `database/table`；当前结果导出使用发起时对应页槽的结果快照，不跟随切页变化。
- 导出运行态与错误按发起页归属：成功/失败只写发起页槽的错误/提示（或明确的全局通知区），不写当前页 `actionError`；查询页与数据页的导出按钮各按自己的导出任务状态禁用，不因另一页导出在途被锁。
- 若导出完成时页面已不可见，仍可完成文件保存与状态记录，但不得修改当前可见页的结果投影；取消/关闭窗口时以请求序号/上下文使旧回调失效。

**验收要点**

- 数据页启动范围导出（尤其 SQL 格式）后切到查询页或切换数据表：导出内容仍对应发起时的库表与数据范围；查询页结果与 `actionError` 不被改写。
- 数据页导出在途时切到查询页：查询页导出入口不被数据页导出状态禁用；查询页自身导出失败只影响查询页。
- 导出成功/失败提示不串页；关闭窗口或取消后旧导出回调不更新新状态。

### 8.6 写操作、批量写入与导入上下文未绑定数据页槽

**现象与证据**

- `databasePendingWrite` 不携带来源页/目标库表；`executePendingWrite` 在确认执行时读取共享 `w.resultColumns` 并调用 `executeWriteWithCompletion`，由当时的 `resultTab()` 决定目标槽。
- MySQL 行编辑/导入写完成回调中，`done` 根据当时 `w.browserTab == Data` 决定写共享 `w.resultColumns` 还是 `w.dataPage.resultColumns`，随后无条件调用 `w.browseMySQLData(false)`。若写入在途时用户切到查询页，数据页刷新会把共享 `w.running/browseRunning` 置真，使查询页出现「取消运行」并禁用编辑器/按钮，造成跨页运行态污染。
- `databaseImportContextSnapshot/Current` 读取并比较多的是共享 `w.browseDatabase/w.browseTable/resultColumns`，且要求 `!w.running`；用户在导入对话框打开后切换页签，判断会基于当前页共享投影而不是数据页槽，可能误报过期或把另一页状态当目标校验。
- `executeDatabaseBatch` 完成后同样无条件 `browseMySQLData(false)` 并写共享 `batchResultError`（再按当前页同步），查询页激活时仍可能触发共享运行态与错误显示串页。

**修复方向**

- `databasePendingWrite` 与导入上下文记录发起目标页（数据页）以及发起时的库表/列快照；校验时与数据页槽的浏览目标/列和相应 serial 比较，不使用当前共享投影，也不因其他页任务运行而误判。
- 写操作固定落到捕获的目标页槽；完成后的数据刷新只在数据页槽内执行，且共享运行态不因后台数据刷新影响当前查询页。若数据页不可见，静默更新数据页槽，等待用户切回。
- 写队列项与错误提示保留归属页；队列清理/失败只写归属页错误或中性通知，不通过共享 `actionError` 变更当前页内容。
- 批量写完成后的 `batchResultError` 与刷新同样归属数据页槽，且查询页激活时不修改共享投影。

**验收要点**

- 数据页发起行编辑/批量/导入写，确认后在完成前切到查询页：查询页不显示 Running/CancelRun、不被禁用；写完成后数据页槽更新，切回数据页可见新数据；查询页结果与错误不被改写。
- 导入对话框打开期间切页再切回：上下文校验仍以发起的数据页库表/列为准，不因查询页清空 browse 或结果变化误报，也不会向错误表写入。
- 写失败/队列清理错误只显示在归属页或对话框，不串到查询页/结构页。

### 8.7 结构派生对话框未与结构目标切换/清理绑定

**现象与证据**

- `loadCompareTable` 在异步完成时使用实时 `w.structureFieldRows/w.structureIndexRows` 作为左表基线，而请求只快照了右表库表；若数据页切表触发 `clearMySQLStructure()` 或结构刷新在途，完成时可能把空/新表的实时字段与旧右表结果比较，产生错误对比。
- `clearMySQLStructure()` 只清空结构字段并递增 `structureSerial`，不会关闭或失效 `compare/designer/relations` 等派生状态/请求。
- 关系、设计器在打开时各自持有结构库表快照，但结构目标切换或清空后仍可能保持打开并使用旧目标，用户可能对旧表目标继续操作。

**修复方向**

- 结构派生对话框（对比、设计器、关系）在打开时记录结构库表与结构快照/结构 serial；异步完成校验目标与快照仍匹配当前结构目标，否则丢弃或提示重新加载。
- 数据页切表或 `clearMySQLStructure` 时明确处理派生状态：要么关闭这些对话框/重置其状态，要么标记失效并要求按新结构目标重新打开；不得让旧对话框在目标变化后静默使用实时结构数据。
- 对比左基线使用打开时的快照（字段/索引副本），不使用完成时的实时 `structureFieldRows/structureIndexRows`。

**验收要点**

- 打开表 A 的对比/设计器/关系后切数据页到表 B（触发结构清理/重载）：旧对话框不显示混合 A/B 数据；完成回调不写入错误对比；重新打开时使用表 B 结构与目标。
- 对比加载在途时结构目标变化：旧结果被丢弃或明确失效，不出现左空右有/左右不同表的错误提示。

### 8.8 切页投影同步仍依赖声明期延迟回调，且 UI 与程序化切页路径不统一

**现象与证据**

- `declareBrowserWindow` 使用 `ui.Tabs(&w.browserTab, ...)` 直接修改 `browserTab`，随后在 `previous != w.browserTab` 时通过 `ui.After(func() { w.syncBrowserTab(previous, current) })` 延迟搬运页槽。
- Viva 的 `After` 会在本次绘制后执行并触发重绘，因此最终状态通常会修正，但本次声明/布局期间仍可能以旧共享投影配合新页签进行声明读取（例如标题回退、按钮禁用、状态栏、导出可用性等），形成一次短暂不一致窗口；若同一帧内多次状态变化，延迟闭包只捕获一次 `previous/current`，也可能漏掉中间状态。
- 目前程序化切页多数已走 `setBrowserTab`，UI 页签路径仍是延迟同步，两个入口语义不完全一致。

**修复方向**

- 所有页签切换统一走一个状态迁移入口：在事件/动作处理路径（非 Paint 语义）完成 `browserTab` 更新与槽投影保存/装载；若受 Viva `ui.Tabs` 声明方式限制必须使用 `After`，则确保切换后的首次渲染声明不读取未同步的共享投影，并在同步完成后重绘完整页面。
- 声明函数只从当前页槽/当前页专属状态读取数据，不把共享投影作为跨页回退来源；同一帧内的多次切换以最终页签和最新槽状态为准，不能依赖单个延迟快照。
- 保留 `Paint` 无副作用约束：状态搬运与异步任务触发放在事件/After 回调层，不在声明期间做 I/O。

**验收要点**

- 从数据页经 UI 页签切到查询页/结构页，事件处理完成后即断言 `browserTab` 与对应槽投影一致；渲染后的标题、按钮禁用、状态栏、导出可用性均来自新页投影，不出现旧页内容闪现（headless 测试覆盖事件派发后的完整状态与绘制）。
- 同一帧内连续切页后最终页签与投影为最后目标页，不出现旧槽被装载或漏同步。

### 8.9 数据页分页变更在声明期直接启动 goroutine，可能并发修改状态并误取消查询

**现象与证据**

- `declareBrowserData` 在 `pagination.View(m.Data, &w.pagination, spec)` 后若 `w.pagination.Changed()` 为真，直接执行 `go func() { w.pagination.Page = page; w.browseMySQLData(true) }()`。
- `browseMySQLData` 不是线程安全的纯入口：它会读取或写入 `browserTab`、`dataPage`、`pagination`、`appliedSorts/sorts`、`running/browseRunning/browseSerial/commandCancel/commandSerial`，调用 `closeDatabaseImport`、`storePageResult`、`loadPageResult`、`invalidate`，并可能在 `w.running` 为真时调用 `cancelCommand()`。
- 这段 goroutine 由页面声明/绘制路径触发，不在宿主事件循环中执行，会与页签切换、选表、查询启动、窗口关闭等事件并发，存在数据竞争与状态交错风险。
- 跨页后果：用户点击分页后立即切到查询页并启动查询，旧的分页 goroutine 稍后运行 `browseMySQLData`，看到 `w.running` 为真会 `cancelCommand()`，可能取消查询、取消 SQL 批量或清空写队列；同时旧的分页页码可能覆盖已切表后的 `w.pagination.Page`，触发错误页或错误表的浏览请求。
- 该问题也会放大现象一、现象二的偶发性：竞态可能把共享投影、`running` 或 `browseTable` 置为中间状态。

**修复方向**

- 删除声明期内直接启动 goroutine 的写法。分页变更通过 `ui.After` 或宿主 `Post` 回到 UI 事件循环处理；声明期只读取并渲染当前分页状态，不启动查询。
- 分页请求绑定发起时的数据页目标（库表）、数据页请求序号与 generation；页码变更只在目标仍匹配、当前仍为数据页任务时应用，不取消查询页任务，也不因查询页 `running` 改写数据页自身状态。
- 分页入口与 `browseMySQLData` 统一走数据页自己的异步调度和序号校验；若物理连接忙，按数据页自身任务状态排队或提示，而不是在后台线程调用会取消其他页面任务的共享入口。

**验收要点**

- 数据页翻页后立即切到查询页并执行查询：数据页翻页请求不会取消查询，查询结果完整；切回数据页时页码与结果对应原表。
- 数据页翻页后立即切到另一张表或另一个页签：旧分页请求被丢弃或按发起时目标校验，不覆盖新表页码或查询投影。
- 在 `go test -race` 下反复翻页、切页、关闭窗口，不出现对 `pagination/browserTab/result` 等字段的并发读写报告。

### 8.10 查询编辑器文本被数据页、结构页和 Redis 数据操作直接覆写

**现象与证据**

- 查询页编辑器只有一份窗口级 `w.query` 文本状态，没有按页或草稿归属；`setQuery` 会替换全部文本并关闭 SQL 补全。
- Redis 数据页路径在后台或数据操作中调用 `setQuery`：`loadRedisKeyspace`（数据页刷新、连接后首次加载、键空间分页、写操作后刷新）、`switchRedisDatabase`（数据页切换 db）、`inspectRedisKey`（数据页检查键）都会把内部 `SCAN`、`SELECT`、`TYPE` 等命令写入 `w.query`。用户在 Redis 终端页输入但尚未执行的命令，会因数据页刷新或后台写完成而被替换。
- MySQL 结构页与数据页派生入口 `generateDesignerSQL`、`generateDuplicateSQL` 直接把生成的 `ALTER TABLE`、`CREATE TABLE` 写入 `w.query` 并切到查询页；`generateAISQL`、查询库加载也会直接替换当前编辑器内容。若查询页已有未执行草稿，会被无提示覆盖。
- `inspectSelectedRedisKey` 同样在检查键时覆盖 `w.query`；即使操作发生在非查询页，也会改变查询页的编辑器状态，违反「数据页、结构页不修改查询页状态」的不变量。

**修复方向**

- 将查询页和 Redis 终端页的编辑器文本、光标、选区、补全状态归入查询页自己的状态（例如查询页槽或独立查询编辑器状态），数据页、结构页和 Redis 数据页操作不得直接写入该文本。
- Redis 键空间与详情等内部命令不再镜像到终端输入框；如需展示，改为只读的「最近执行命令」或历史记录，不改变用户草稿。
- 结构页生成 SQL 或查询库加载需要填入编辑器时，明确区分用户主动加载与后台生成：用户主动点击加载可按现有行为替换或插入；从结构页、数据页生成 SQL 时若草稿非空，先确认覆盖或追加，或保留原草稿并提供插入选项；切页后不自动丢弃原草稿。
- `setQuery` 收紧为查询页专属入口；在数据页、结构页、Redis 数据页路径中禁止调用，改为把待显示语句交给查询页的显式动作，并带用户确认或非覆盖策略。

**验收要点**

- Redis 终端页输入草稿 → 切数据页刷新键空间、检查键、切换 db 或完成写操作 → 切回终端页，草稿仍完整且补全、选区状态未被意外重置。
- 查询页有未执行草稿 → 在结构页打开设计器或复制表生成 SQL 并进入查询页：原草稿不静默丢失（按确认或追加策略处理，结果可预期）。
- 数据页刷新、结构页加载、Redis 键空间加载不改变查询页编辑器文本、光标和选区。

### 8.11 数据页与查询页结果网格共用表格、排序与界面状态，切页会互相带走显示状态

**现象与证据**

- 数据页 `declareBrowserData` 与查询页 `declareResult` 都使用同一个 `&w.table`（`ui.TableState`）、同一个行源 `&w.rows`、同一组命中 ID（`hitDatabaseWindowRows`、`hitDatabaseWindowScrollbar`、`hitDatabaseWindowHorizontalScrollbar`）。
- `databasePageResult` 槽只保存 `resultSelection`、`previewRow/Column/Formatted` 等字段，不保存也不恢复 `w.table` 的 `Scroll`、排序状态、`choice` 锚点与键盘焦点等渲染状态；`loadPageResult`、`rebuildResultColumns` 不重置这些状态，`rebuildResultColumns` 还会 `w.table.Select(-1)` 清掉行选择锚点。
- `w.headerSort` 也是窗口级字段，仅在数据页排序操作时同步；数据页排序后切到查询页，`w.table` 的排序指示仍留在查询结果表头上，查询结果本身并没有按该列排序；`Sortable: w.browseTable != ""` 等判断也依赖共享 `browseTable`。
- `pointer` 在数据页和查询页都会执行 `w.dataPanel = databasePanelNone`，在查询结果上点击单元格会关闭数据页的筛选、排序或列面板；`w.inspectorHidden`、`inspectorSplit` 也为两页共用（共享检查器面板开关是否刻意如此需产品确认，但 `dataPanel` 被另一页点击清除属于无意的跨页状态改写）。
- `w.table.Selection` 在数据页声明时绑定到 `&w.resultSelection`，查询页声明没有重置该绑定，查询结果表也继承了多选 `Selection` 语义。

**修复方向**

- 为数据页和查询页各持独立的结果网格状态（至少独立的 `ui.TableState`、行选择与锚点、滚动位置、表头排序指示与列显示状态）；`databasePageResult` 槽同步保存与恢复这些状态，或在切页时按页重置并只从槽恢复。
- 结果渲染投影（列、显示行、数据源）继续由当前页槽装载，但任何页面专属的界面状态不得放在窗口级共享字段中被另一页读写；`headerSort`、`dataPanel`、`inspectorHidden` 等明确归属页或改为每页独立；检查器若两页共用，需显式保留共同偏好而不承载数据页面板状态。
- 查询页结果表不要继承数据页的多选 `Selection` 与排序指示；返回数据页时恢复其原有的滚动、排序与选择位置。
- 列宽拖动与列视图持久化继续只作用于数据页浏览器结果（当前 `paintDatabaseColumnResize` 已有页签守卫，但共享表格状态仍会互相影响）。

**验收要点**

- 数据页滚动到中部并应用列排序 → 切查询页执行查询：查询结果表不显示数据页排序箭头、不继承滚动位置，选择行为正常；切回数据页恢复原滚动位置、排序指示与选择。
- 查询页点击单元格后切回数据页：数据页已打开的筛选、排序或列面板不被查询页点击关闭。
- 两页结果列数不同时反复切换，不出现列宽、冻结列、选择状态串用或表格行数错位。

### 8.12 数据页命令会无条件重置查询页 SQL 批量状态

**现象与证据**

- `executeDatabaseCommand` 在启动任何命令时都会调用 `w.resetSQLBatch()`，无论目标页 `tab` 是数据页还是查询页。
- 数据页的行编辑、批量写、导入，以及 Redis 数据页键空间刷新等命令都经过该入口；当查询页保留着已完成的 SQL 批量结果（批量标签、选中语句、`batchSelectedStatement`）时，在数据页执行一次写或刷新会取消或清空 `w.sqlBatch`、`sqlBatchChoice`、`batchSelectedStatement` 并递增 `sqlBatchSerial`。
- 虽然 SQL 结果数据本身保存在 `sqlPage` 槽中，但批量上下文被窗口级 `resetSQLBatch` 清除，用户切回查询页后批量结果条消失，无法再切换查看各条语句结果。
- 该行为同样违反「数据页状态不改变查询页状态」，是 `sqlBatch` 尚未按页归属的直接后果；批量运行中被数据页刷新取消的路径另见 8.1。

**修复方向**

- `resetSQLBatch` 只在查询页自己的命令与清理路径（目标页为查询页、`clearQueryResults`、查询页重新运行等）调用；数据页命令、结构页命令、会话页命令不得重置查询页批量状态。
- `sqlBatch` 归属查询页（记录目标页与请求序号），其取消、完成、重置只由查询页生命周期或连接切换、窗口关闭触发；数据页刷新不得改变批量标签、选中语句或错误。
- 写队列重放和后台完成同样校验归属页，避免跨页清空。

**验收要点**

- 查询页执行多条 SQL 得到批量结果条 → 切数据页执行行编辑、批量写或刷新 → 切回查询页：批量结果条、各条语句状态和选中项保持不变。
- 查询页批量运行中切数据页做只读刷新或分页：不取消批量、不重置其进度；连接切换或窗口关闭时按各自生命周期清理。

### 8.13 声明与绘制期仍存在状态写入：检查器 JSON 预览每次声明都递增修订号

**现象与证据**

- `declareBrowserCellInspector` 在声明 JSON 预览时无条件执行 `w.inspectorRevision++`，并在声明中懒创建 `w.inspectorTextView = &textview.View{}`，随后把递增后的修订号传给 `declareJSONTextView`。
- 这是绘制与布局声明路径上的状态写入：每次重绘都改变 `inspectorRevision`，使 `textview.View` 每次声明都按新修订号重新排版，且声明函数不再纯；与 `Paint` 和布局声明无副作用约束冲突。若窗口因其他状态频繁重绘（例如运行态、数据刷新），检查器预览也会反复重建布局，带来性能与状态不稳定。
- 同类问题还包括 `declareExportMenu` 在声明期给 `w.exportFormat`、`w.exportScope` 赋默认值（幂等但仍是声明期写入），建议一并收敛到构造或动作层。

**修复方向**

- 只在真正改变预览内容、格式或选中单元格的动作处递增修订号（例如 `pointer` 切换预览单元格、`hitDatabaseWindowPreviewFormat` 切换格式、清空或切表时重置），并让 `inspectorRevision` 归属当前页槽或在切页时按槽恢复；声明期只读取修订号和文本，不做递增。
- `inspectorTextView` 在窗口初始化或进入检查器时创建，不在声明路径懒建；切页或切表时明确重置或按页缓存预览视图。
- 把默认导出格式与范围初始化移到构造或连接初始化，不在声明函数内写状态。

**验收要点**

- 无交互重绘（例如后台状态刷新）时检查器 JSON 预览的修订号不变化、textview 不重复重排；点击单元格或切换格式时修订号只递增一次并正确刷新。
- 切数据页与查询页后检查器预览内容与各自槽的选中单元格一致，不出现上一页文本残留。

### 8.14 实施落位与补充验收

- **阶段 1/2 扩展**：8.1、8.2、8.4、8.5、8.6、8.8、8.11、8.12 应在建立页槽所有权时一并处理；其中「共享运行态拆分」是 8.1、8.2、8.4、8.5、8.6 的共同前置，建议在阶段 1 明确页面任务状态模型，阶段 2 逐条迁移调用方，避免继续新增依赖 `w.running` 的入口。
- **阶段 1/3 扩展**：8.9、8.10 纳入事件循环与页面状态归属整改；删除声明期直接启动 goroutine 的路径，并把查询编辑器文本从数据页、结构页和 Redis 数据页操作中解耦；8.13 的声明期状态写入纳入阶段 1 的投影入口收紧与阶段 5 巡检。
- **阶段 4 扩展**：8.3、8.7 纳入结构页独立生命周期与目标一致性测试；结构目标回退链必须先按 8.3 收紧，再验证对比、设计器、关系快照绑定。
- **阶段 5 巡检补充**：全局搜索 `w.running`、`resultTab()`、`cancelCommand()`、`setBrowserTab`、`failAction`、`executeWith`、`setQuery`、`resetSQLBatch`、`&w.table`、`go func()` 的所有调用点，确认每个调用都有明确归属页或明确「无结果页」语义；重点审计所有异步完成回调是否使用捕获快照而非实时共享状态，以及声明与绘制路径是否写入状态。
- **补充验收场景**：
  - 数据页后台浏览 → 查询页输入、执行、取消互不显示对方运行态、不互相取消。
  - 查询页或结构页点侧栏刷新保持当前页；Redis 写后刷新不强制回数据页。
  - 无数据页目标时，查询页 `SHOW TABLES` 选中表后切结构页不加载该查询表。
  - 查询页有结果时在会话页 KILL 会话，查询结果保持不变。
  - 数据页范围导出、行编辑、批量写完成前切到查询页，查询页结果、错误、按钮与运行态不受影响，切回数据页可见更新。
  - 表 A 打开结构派生对话框后切表 B，旧对话框不出现 A/B 混合结果。
  - 数据页翻页后立即切查询页执行查询，旧分页请求不取消查询、不覆盖页码。
  - Redis 终端草稿在数据页刷新、检查键、切换 db 后仍保留；查询页草稿不被结构页生成 SQL 静默覆盖。
  - 数据页滚动与排序不带到查询结果；查询页点击单元格不关闭数据页面板；数据页操作不重置查询页 SQL 批量结果条。
  - 无交互重绘时检查器预览修订号与 textview 布局保持稳定。

## 9. 扩展审计（二）：页面隔离之外的问题类型

以下问题是本轮跳出「页面间状态隔离」，对数据库模块的写入安全、Redis 功能正确性、异步生命周期、DDL 生成与导出安全做专项审计后确认的问题，与 8.1–8.13 的页面状态问题相互独立但可能叠加放大。9.14–9.17 是继续对 Redis 详情交互、结构派生对话框生命周期、主机页折叠计数与导出入口一致性补充审计后确认的问题；9.18–9.23 是进一步按「MySQL SQL 解析与安全分类」「Redis 连接会话状态」「确认框与 AI SQL 辅助任务生命周期」「DDL 生成校验」「Redis 编辑器失败状态」补充审计后确认的问题。所有结论均来自静态阅读代码，未执行构建、测试或真实数据库验证。

### 9.1 行编辑、删除与批量写依赖整行全列匹配，重复行会被误改多条且缺少影响行数校验

**问题类型**：数据写入正确性 / 数据安全。

**现象与证据**

- `databaseUpdateStatement`（`internal/workbench/database_edit.go:112-169`）对所有结果列生成 `` `column` <=> ? `` 作为 WHERE，参数来自 `databaseOriginalRowArgs`；`databaseDeleteStatement`（`internal/workbench/database_edit.go:171-186`）同样按全部列匹配，两者都不区分主键/唯一键，也不检查结果集中是否存在相同行。
- 若目标表没有主键/唯一键，或存在完全相同的重复行，对其中任意一行执行编辑或删除，WHERE 会命中的行数 > 1，导致所有相同行被一起修改或删除。
- 单行路径 `submitRowEditor`、`deleteSelectedResult`（`internal/workbench/database_edit.go:400-448`）在构造 SQL 前没有重复行检测，确认弹窗也不展示预计命中行数；执行后 `executePendingWrite`（`internal/workbench/database_edit.go:515-523`）只在 `writeResult.Affected == 0` 时报错，`Affected > 1` 被当作成功静默接受。
- 批量路径 `databaseBuildBatchPlan`（`internal/workbench/database_batch.go:176-215`）用 `databaseBatchIdentity` 统计 `identities` 与 `selectedIdentities`，能发现「选中行存在同内容重复行」，但 `plan.conflicts` 只用于在确认文案追加 `m.BatchConflictWarning`（`internal/workbench/database_batch.go:332-334`、`database_edit.go:422-424`），计划仍照常生成并执行；即使重复行中只勾选了一行，整行 WHERE 也会把未勾选的同内容行一并改掉/删掉。

**修复方向**

- 数据页浏览结果应尽量携带主键/唯一键信息（或允许在结果元数据中标记可定位列）；行编辑、单行删除、批量写优先按主键/唯一键定位，WHERE 只绑定唯一键列。
- 无法获得唯一键时，在构造写计划前检测选中行与当前结果集是否存在重复身份；存在重复时阻断单行编辑/删除与批量写并引导用户改用查询页显式 SQL，或至少在确认前展示「预计命中 N 行」并默认阻断。
- 执行写操作后校验期望影响行数：单行编辑/删除期望为 1，批量每个操作期望 ≤ 1；实际影响行数超出期望时返回明确错误并提示可能发生重复行批量命中，而不是静默成功。
- 批量计划与单行写共用同一套「唯一键定位 + 重复行检测 + 影响行数校验」逻辑，避免两条路径行为不一致。

**验收要点**

- 无主键且存在两条完全相同的表：选择其中一行编辑或删除时不静默影响另一行（阻断并提示，或仅精确命中一行）。
- 有主键的表：编辑/删除/批量写只影响选中行，WHERE 使用主键而非全列匹配；确认文案展示预计影响行数与范围。
- 执行阶段若实际影响行数 > 1，数据页给出错误反馈，不显示为成功。

### 9.2 批量写逐条执行无事务，冲突仅告警不阻断，部分失败后数据处于不一致中间态

**问题类型**：写入原子性 / 错误处理。

**现象与证据**

- `executeDatabaseBatch`（`internal/workbench/database_batch.go:346-391`）在同一个回调里循环调用 `client.ExecParams(ctx, operation.statement, operation.args...)`，没有任何事务包裹（未见 BEGIN/COMMIT/ROLLBACK）。
- 单条失败时只记录到 `failures` 并 `continue` 执行剩余操作；全部结束后把失败拼成 `partialError`（`m.BatchPartialFmt`），只要有一条成功就返回成功结果并在数据页显示部分失败提示（`database_batch.go:371-388`）。用户可能看到「完成」提示，但实际只有一部分行被修改/删除。
- 配合 9.1 的整行 WHERE，某个「单行」操作本身就可能影响多行，进一步放大部分成功下的状态不一致。
- `databaseBuildBatchPlan` 对 `plan.conflicts > 0` 只在确认文案追加警告，不阻断执行（`database_batch.go:332-344`、`database_edit.go:418-434`），用户确认后仍会执行所有冲突操作。
- 批量执行中途取消（`ctx.Err()`）会直接返回错误，此时已执行的操作不会回滚，同样留下部分修改。

**修复方向**

- 明确批量写的原子性策略：优先在单连接事务内逐条执行，任一操作失败或影响行数超出期望时整体回滚；若特定数据库/场景不支持或产品决定允许部分成功，必须在确认弹窗中明示「逐条执行、可能部分成功」，并提供失败清单与「仅重试失败项」的可操作反馈，而不是只显示一条提示。
- 批量冲突（`plan.conflicts > 0`）应作为阻断条件而非仅警告，除非用户明确选择继续且确认文案说明预计影响行数扩大。
- 批量执行期间禁用会改变选中集或结果集的行编辑、删除、翻页、刷新等入口，或在执行前对计划做快照并只执行快照。
- 取消路径与失败路径统一报告已执行条数、失败条数与失败行，确保用户能判断数据库当前状态。

**验收要点**

- 批量写中第 N 条失败：整体回滚（事务策略）或明确展示已成功/失败清单与部分成功语义，不出现「完成」但数据只改一半且无清晰说明的情况。
- 批量执行中途取消：数据页反馈已执行与未执行范围，不留无提示的半完成状态。
- 存在重复行冲突时，批量操作默认被阻断或需显式确认预计影响行数。

### 9.3 Redis 键空间分页累加 keys 但 types/ttls 整页替换，旧页键的类型与 TTL 丢失

**问题类型**：Redis 功能正确性 / 展示数据错误。

**现象与证据**

- `loadRedisKeyspace`（`internal/workbench/database_redis_browser.go:250-343`）在 `reset=false`（翻下一页/加载更多）时不清空 `browser.keys`，完成回调把当前页键追加到 `browser.keys`：
  ```go
  browser.seen[row[1]] = true
  browser.keys = append(browser.keys, row[1])
  ```
- 但 `summaryTypes`、`summaryTTLs` 仅由本次请求的当前页 keys 经 `runRedisKeySummaries(ctx, client, keys)` 计算；完成回调直接整页替换：
  ```go
  if summaryTypes != nil {
      browser.types = summaryTypes
  }
  if summaryTTLs != nil {
      browser.ttls = summaryTTLs
  }
  ```
- `rebuildRedisKeyRows`（`database_redis_browser.go:347-376`）遍历全部 `browser.keys` 渲染表格：旧页键在 `browser.types`/`browser.ttls` 中查不到，类型列显示 `—`，TTL 因 `ok` 为假也显示 `—`。翻页后旧页键的 TYPE 与 TTL 信息丢失，且后续按类型/过期判断、导出、复制等都基于不完整元数据。

**修复方向**

- `browser.types` 与 `browser.ttls` 按 key 累积合并（仅补齐本次获取到的键，保留旧页结果），或在每次翻页后对缺失摘要的 keys 分批补齐 TYPE/PTTL。
- 键被删除或模式重扫（`reset=true`）时清理对应条目；`browser.summaryFail` 区分「部分键摘要失败」与整页失败，避免把缺失摘要误显示为确定值。
- `rebuildRedisKeyRows` 对「尚未汇总」与「已确认无类型/无 TTL」做区分显示（如加载中/未知占位），不混用 `—`。

**验收要点**

- Redis 键数量超过一页：加载第 1 页后翻到第 2 页，第 1 页键的类型与 TTL 仍正确显示，不被替换为 `—`。
- 刷新/重置键空间后旧键摘要被清理，不会残留已删除键的类型或 TTL。
- 摘要查询部分失败时，界面能区分已知值与未知值。

### 9.4 Redis Monitor/PubSub 停止后立即重启，旧流完成回调覆盖新流状态并丢失取消函数

**问题类型**：异步生命周期 / 资源泄漏。

**现象与证据**

- `startRedisMonitor`（`internal/workbench/database_redis_monitor.go:161-227`）每次复用同一个 `monitor` 对象，只把 `cancel` 存入 `monitor.cancel`，没有流会话序号；goroutine 退出后的回调只判断 `if w.redisMonitor != monitor { return }`，随后无条件执行 `monitor.running, monitor.paused, monitor.cancel = false, false, nil`。
- `stopRedisMonitor`（`database_redis_monitor.go:229-240`）立即调用 `cancel()` 并置 `running=false`、`paused=false`、`cancel=nil`，但不等待旧 goroutine 真正退出；`resetRedisMonitor`（`database_redis_monitor.go:242-253`，重连/释放路径使用）同样无序号。
- 停止后立即再次 `startRedisMonitor` 时，新流会设置新的 `running=true` 与新的 `cancel`；随后旧流退出触发的 `w.post` 回调仍满足 `w.redisMonitor == monitor`，会把新流的 `running` 置为 false、`paused` 置为 false、`cancel` 置为 nil。结果：新流实际仍在运行但 UI 显示未运行、停止按钮无法取消（`cancel` 已丢）、用户可再次启动第三个流，旧流也无法通过 Stop 取消，形成流泄漏或重复流。
- 快速切换 Monitor 页签（`syncBrowserTab` 切出时 `stopRedisMonitor`）、切换 monitor/pubsub 模式、连接重连等路径都可能触发「停止后立即启动」的时间窗。
- `monitor.running/paused/error/cancel` 等字段无锁，仅由 UI 回调访问，但旧 goroutine 通过 `post` 投递的回调缺少会话序号校验，无法区分新旧启动。

**修复方向**

- 为 Monitor/PubSub 流引入单调递增的会话序号（或独立 runner token）：`startRedisMonitor` 递增序号并捕获本次序号；`handler` 的刷新回调与退出回调都校验 `w.redisMonitor == monitor && serial == monitor.serial` 才允许修改 `running/paused/cancel/error` 或触发重绘。
- 停止/重置时递增序号使旧流回调失效，仅取消自己的 `cancel`；新启动的流拥有独立 cancel 与状态，旧回调不得覆盖。
- 流的 goroutine 退出路径保证幂等，并考虑在重连/关闭时等待或记录仍在退出的流，避免短时间内堆积多个未退出流。

**验收要点**

- 启动 Monitor → 停止 → 立即再次启动：新流正常运行并可持续输出，UI 运行态正确，点击停止能取消新流；旧流退出不把新流标记为停止。
- 在 Monitor 与 PubSub 模式间快速切换、切出 Monitor 页签再切回：不出现重复流、状态错乱或无法停止的流。
- 连接重连/窗口关闭后旧流回调不再改写新状态，无 goroutine 泄漏（`go test -race` 覆盖 stop/start 密集序列）。

### 9.5 MySQL 表设计器生成的 DDL 对 Extra 与反斜杠/注释转义不完整，可生成非法或语义改变的 ALTER

**问题类型**：DDL 生成正确性 / SQL 转义安全。

**现象与证据**

- `openTableDesigner`（`internal/workbench/database_designer.go:85-119`）从 `SHOW FULL COLUMNS` 读取字段时把 `row[5]`（Extra）原样存入 `field.extra`。
- `databaseDesignerField.definition`（`database_designer.go:189-223`）把 Extra 原样拼接在 `DEFAULT` 之后、`COMMENT` 之前：
  ```go
  if extra := strings.TrimSpace(field.extra); extra != "" {
      if !databaseDesignerExpressionSafe(extra) {
          return "", fmt.Errorf(m.DesignerDefaultInvalid, extra)
      }
      definition += " " + extra
  }
  ```
- MySQL 8 的 `Extra` 常见值包括 `DEFAULT_GENERATED`、`DEFAULT_GENERATED on update CURRENT_TIMESTAMP`、`VIRTUAL GENERATED`、`STORED GENERATED` 等；默认值列本身已包含 `CURRENT_TIMESTAMP` 等表达式时，原样拼接会生成如 `DEFAULT CURRENT_TIMESTAMP DEFAULT_GENERATED on update CURRENT_TIMESTAMP` 的非法 DDL；生成列还会因缺少 `GENERATED ALWAYS AS (表达式)` 而语义不完整或生成失败。
- 注释生成只把单引号替换为 `''`（`definition` 第 220 行），未处理反斜杠；在默认启用反斜杠转义的 MySQL 模式下，注释以 `\` 结尾或包含 `\'` 时会转义闭合引号，导致语法错误或注释内容被改写。
- `databaseDesignerExpressionSafe`（`database_designer.go:179-187`）只拒绝 `;`、反引号、`--`、`/*` 和奇数个单引号，允许反斜杠与 `#` 注释符，含反斜杠的默认值/Extra 或 `#` 可破坏后续 SQL 字面量。
- 设计器生成的 SQL 写入查询页后由用户执行，错误 DDL 或注释转义问题会直接导致执行失败或表结构被意外修改。

**修复方向**

- 将 `SHOW FULL COLUMNS` 的 Extra 解析为受控属性（如 `on update CURRENT_TIMESTAMP`、`auto_increment`、生成列类型），不直接拼接原始 Extra 字符串；`DEFAULT_GENERATED` 等元信息不应回写进 DDL；生成列需保存并输出完整 `GENERATED ALWAYS AS (...)` 表达式，或在无法安全重建时禁止编辑该列并提示改用 SQL。
- 字符串字面量（注释）使用与数据库模式一致的转义：默认按 MySQL 反斜杠转义处理（先转义 `\` 再转义 `'`），或统一用 hex/`CONVERT(0x... USING utf8mb4)` 字面量避免模式差异；`databaseDesignerExpressionSafe` 同步拒绝反斜杠、`#` 等可绕过表达式上下文的字符，或在生成时对合法表达式做更严格白名单校验。
- 为字段定义与索引定义补充单元测试覆盖 `DEFAULT_GENERATED`、`on update CURRENT_TIMESTAMP`、生成列、含 `\` 与 `'` 的注释，验证生成 DDL 可被 MySQL 解析且语义保持。

**验收要点**

- 对含 `TIMESTAMP DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP`、存储生成列的 MySQL 8 表打开设计器，不做修改或做无关修改，生成的 ALTER SQL 合法且不丢失生成列表达式。
- 字段注释含反斜杠、结尾反斜杠、单引号，生成的 DDL 注释值与原始注释一致，不出现语法错误或引号逃逸。
- 默认值/Extra 中含 `\`、`#` 等字符时被拒绝或安全转义，不破坏生成 SQL 结构。

### 9.6 TSV 导出缺少电子表格公式注入防护

**问题类型**：导出安全 / 客户端公式注入。

**现象与证据**

- CSV 导出路径已有防护：`databaseCSVCell`（`internal/workbench/database_library.go:476-487`）对去除前导空白后以 `=`, `+`, `-`, `@`, `\t`, `\r`, `\n` 开头的单元格添加单引号前缀，`databaseResultCSV` 对列名与数据均应用该处理。
- TSV 导出路径 `databaseResultTSVExport`（`database_library.go:547-570`）只调用 `databaseTSVCell`（`database_library.go:574-576`），该函数仅把 `\t`、`\r`、`\n` 替换为 `\t`/`\r`/`\n` 字面量，不检查 `=`, `+`, `-`, `@` 等公式起始字符，也未加单引号前缀。
- 当用户把导出的 TSV 用电子表格软件（Microsoft Excel、WPS、LibreOffice 等）直接打开时，来自数据库字段的恶意内容（例如 `=cmd|' /C calc'!A0`、`@SUM(...)`、前导空白后的 `=...`）会被当作公式执行，存在公式注入风险；CSV 防护与 TSV 防护不一致。
- 复制到剪贴板的 `databaseResultTSV` 若被直接粘贴进电子表格也存在同类风险（需在修复时评估剪贴板 TSV 是否应保留原值还是同步加前缀，避免影响纯文本粘贴）。

**修复方向**

- TSV 导出复用与 CSV 一致的公式起始字符检测与单引号前缀策略（或抽取共享的 `databaseSpreadsheetCell` 辅助函数，明确各格式是否启用保护）。
- 明确区分「写入文件的 TSV 导出」与「复制到剪贴板的纯文本 TSV」：导出文件默认启用公式防护；剪贴板路径至少评估风险并决定是否同步防护或在文档/提示中说明。
- 补充单测覆盖前导空白后以 `=`, `+`, `-`, `@`, `\t`, `\r`, `\n` 开头的值在 CSV 与 TSV 两种导出中均被安全处理。

**验收要点**

- 查询结果包含 `=1+1`、前导空格后 `=1+1`、`@formula`、`+cmd`、`-2+3` 等值：TSV 导出文件在电子表格打开时按文本显示，不作为公式执行；CSV 行为保持不变。
- 正常负数、普通文本值不被多余前缀破坏（或按明确规则一致处理）。

### 9.7 会话页当前连接 ID 跨连接残留且在工作协程中并发读取，可能误判并终止当前连接

**问题类型**：跨连接状态残留 / 数据竞争 / 会话操作安全。

**现象与证据**

- `refreshSessions`（`internal/workbench/database_sessions.go:48-88`）在后台协程内直接读取 UI 字段 `w.sessionConnectionID`（第 61 行），随后仅在本地值为空时调用 `client.ConnectionID(ctx)`（第 62-70 行），完成后在投递回调里写回 `w.sessionConnectionID`（第 81 行）。读取发生在非事件循环协程，写入发生在事件循环，构成无同步的数据竞争。
- 因为只有在 `connectionID == ""` 时才查询当前连接 ID，一旦该字段被上一次连接写入，后续同连接刷新不再更新它；`resetSessionState`（`database_sessions.go:166-172`）只停止刷新并清空结果/行/时间/错误，未清空 `sessionConnectionID`。
- `connect()`（`internal/workbench/database_window.go:675-680`）与连接失败收尾 `pumpConnection`（`database_window.go:898-909`）都会调用 `resetSessionState()`，同样不会清空该字段。切换到另一台服务器后，字段仍保留旧连接 ID：若新连接当前会话 ID 与旧值不同，`canKillSession`（`internal/workbench/database_sessions_kill.go:36-42`）会允许选中并终止当前连接自己的会话；若恰好相同，则可能阻止终止无关会话。
- `openKillSession`（`database_sessions_kill.go:44-53`）先调用 `canKillSession()` 返回后，再判断 `id == w.sessionConnectionID`，该分支已被前置条件排除，属于不可达的重复校验；被拒绝时 `openKillSession` 直接静默返回，用户点击“终止会话”无任何反馈。
- 会话页自动刷新与手动刷新、终止会话后的刷新均会复用该字段，连接切换后旧 ID 残留还会持续影响后续会话页判断。

**修复方向**

- `sessionConnectionID` 归属连接会话状态：连接建立成功或切换客户端时清空并在事件循环中重新获取；`resetSessionState`、`connect`、`pumpConnection` 断开路径统一清理。
- 在 `refreshSessions` 发起前于事件循环捕获当前连接 ID 快照（或与 `loadSessionSnapshot` 同批在后台查询后整体返回），回调中仅按序号/generation 与客户端身份写回；不得在后台协程直接读 UI 字段。
- `canKillSession` 与确认执行都基于刷新时的连接 ID 快照及当前客户端代次校验；当选中会话等于当前连接 ID 时给出明确提示，而不是静默忽略。合并重复校验，保留单一拒绝路径。

**验收要点**

- 连接 A 刷新会话后断开，再连接 B 刷新会话：当前连接 ID 更新为 B 的 ID；在 B 上选中 B 自己的会话时终止入口被禁用并给出提示，选中其他会话可正常确认终止。
- `go test -race` 下并发触发会话刷新、连接切换与会话终止，无数据竞争报告。
- 连接失败或会话刷新失败不会留下上一连接的当前会话 ID。

### 9.8 Redis 连接跟踪器只记录单个活跃连接，Monitor/PubSub 会覆盖它，取消命令可能关闭错误连接

**问题类型**：并发连接管理 / 取消语义 / 资源生命周期。

**现象与证据**

- `connectRedis`（`internal/dbclient/redis.go:22-28`）创建单个 `redisConnectionTracker`，把 `options.Dialer = connections.dial` 安装到 go-redis 选项，并把同一 `options` 指针保存在 `Client.redisOptions`。
- `redisConnectionTracker`（`redis.go:205-233`）只维护一个 `active net.Conn`；每次 `dial` 成功都用新连接覆盖它，且连接正常关闭或被 go-redis 丢弃时没有清除记录。
- 被设为 `options.Dialer` 后，不仅命令连接池会经过该跟踪器，Monitor/PubSub 的独立流连接也会经过它：`openRedisStream`（`internal/dbclient/redis_stream.go:113-121`）直接使用 `c.redisOptions.Dialer`；`Subscribe`（`redis_stream.go:80-111`）通过 `c.redis.Subscribe` 建立 go-redis 订阅连接，同样使用该 Dialer。因此启动 Monitor/PubSub 会把 `active` 改指向流连接。
- 可中断命令执行 `processRedis`（`redis.go:184-203`）在取消时调用 `closeActive()` 企图打断当前命令。当 `active` 已被流连接覆盖时，取消普通查询/写入实际关闭的是 Monitor/PubSub 连接，被阻塞的命令连接不会被关闭，只能等待其上下文超时；同时流被无关操作意外中断。
- 反向场景同样存在：流连接关闭后 `active` 仍指向已关闭连接，后续取消命令只关闭一个已失效连接，无法中断当前命令。TLS 与自定义 `Config.Dial` 包装后的连接同样受此影响。

**修复方向**

- 区分命令连接与流连接：流连接（Monitor/PubSub）使用不经过命令取消跟踪的独立 Dialer；`closeActive` 只能关闭当前命令自己的连接。
- 命令连接的跟踪改为按命令/按上下文绑定（例如每次命令创建独立跟踪器或给连接打上命令标识），登记连接时同时提供注销钩子，连接关闭或归还连接池时移除；不要用单个全局 `active` 槽覆盖。
- 保持并发安全与幂等：重复取消、命令完成、连接被 go-redis 重建、连接关闭并发发生时不得误关其他连接；为 Dial/Close 路径补充 `-race` 覆盖。

**验收要点**

- 启动 Redis Monitor 或订阅后执行一条会被阻塞的慢命令并点击取消：命令立即被中断返回取消错误，Monitor/PubSub 流保持运行不中断。
- 停止 Monitor 后执行并取消慢命令：取消能关闭当前命令连接，不依赖 15 秒超时兜底。
- 并发执行命令、启动/停止流和切换连接时无 panic、无竞态、无连接句柄泄漏。

### 9.9 安全面板无法真正关闭“生产保护”，开关方向与目录行行为不一致

**问题类型**：权限门禁 / 交互状态机。

**现象与证据**

- 安全面板中生产保护开关绑定 `w.securityProductionSwitch`（`internal/workbench/database_security.go:385-388`），关闭方向触发 `toggleSecurityProduction`（`database_security.go:576-604`）。
- 该函数在 `!w.securityProductionSwitch` 时只执行 `w.securityDialog, w.securityAck = "production", false` 并重绘，随后打开 `declareProductionDialog`（`database_security.go:622-662`）。该对话框只有“解锁写入（临时授权）”或“立即锁定（取消临时授权）”操作，没有确认关闭持久生产保护的按钮，也不会把 `w.profile.ProductionProtection` 写为 false 或持久化。
- 结果是面板里关闭生产保护开关永远无法生效：开关值可能暂时显示为关，但 `profile.ProductionProtection` 仍为 true；关闭或取消弹窗后重新打开面板又恢复为开。与此同时目录行路径 `toggleCatalogSecurity` / `applyCatalogSecurity`（`internal/workbench/database.go:546-616`）支持二次确认后真正关闭并持久化，两条入口行为不一致。
- 现有测试 `TestDatabaseSecurityPanelPaintsStateAndToggles`（`internal/workbench/database_security_test.go:478-548`）在第 504-518 行只验证了“关闭方向会弹出 `production` 对话框且取消不改 profile”，没有验证从面板确认关闭的完整路径，因此未暴露该缺陷。

**修复方向**

- 为面板关闭生产保护补齐独立确认流程：确认弹窗需明确说明将移除持久写入门禁，勾选确认后经统一持久化路径关闭 profile、同步其他同 profile 窗口并调用 `lockProductionWrites()`，与目录行 `applyCatalogSecurity` 语义保持一致。
- 取消或关闭确认时恢复开关显示与 `profile.ProductionProtection` 一致，避免开关视觉值与真实门禁状态脱节；同样检查只读开关取消恢复逻辑。
- 复用一个“门禁切换确认”状态结构，避免面板与目录行各自维护一套确认状态。

**验收要点**

- 从安全面板关闭生产保护：弹出确认，取消时 profile 与开关仍为开；确认后 `profile.ProductionProtection` 变为 false、持久化保存、临时解锁窗口被清除、其他同 profile 窗口同步关闭生产保护。
- 关闭后重新打开面板与刷新目录行，生产保护均显示为关；重新开启仍立即生效。
- 新增测试覆盖面板“确认关闭”路径，并同步检查相关文案在所有支持语言中完整。

### 9.10 断开/重连未清理待确认写入与 SQL 批量确认，确认框可在新连接上执行旧语句

**问题类型**：生命周期 / 写入安全 / 跨连接串扰。

**现象与证据**

- `confirmQuery`、`pendingQuery`、`pendingWrite` 是窗口级字段，没有绑定发起时的客户端身份或 generation。`connect()`（`internal/workbench/database_window.go:669-708`）先调用 `cancelCommand()`（第 679 行）和 `resetSQLBatch()`（第 680 行），没有清空 `confirmQuery/pendingQuery/pendingWrite/confirmTitle/confirmMessage`。
- `cancelCommand()`（`database_window.go:1114-1128`）在 SQL 批量未结束时调用 `finishSQLBatch`（`database_sql_batch.go:224-242`）；后者只标记语句状态并设置 `running=false`、`commandCancel=nil`，不清理确认框字段。随后 `resetSQLBatch()`（`database_sql_batch.go:244-251`）把 `w.sqlBatch` 置空，但确认框字段仍在。
- SSH 断线收尾 `pumpConnection`（`database_window.go:898-909`）调用 `cancelCommand()`，只在 Redis 行编辑断开路径通过 `closeRedisEditorOnDisconnect` 清确认框（第 927-929 行）；普通查询写确认、行编辑/批量写确认、导入确认不会被清理，且窗口关闭 `dispose`（第 1935-1979 行）也只在末尾清 `pendingWrite`，未清 `pendingQuery/confirmQuery`。
- 重连成功后确认框仍可能处于打开状态：若 `pendingWrite == nil` 且 `w.sqlBatch` 已被 `resetSQLBatch` 置空，点击确认会进入 `act` 的 `confirmQuery` 分支（`database_window.go:1329-1353`）的 else 路径，直接对新连接执行 `w.execute(oldStatement)`；若是行编辑/批量/导入的 `pendingWrite`，`executePendingWrite` 只检查当前 client 非空与当前权限，不校验发起连接的 generation/client，同样会在新连接上执行旧写语句或旧上下文。
- 该路径在用户“写入确认框弹出后连接断开并重连”时触发，属于跨连接执行旧写入的高风险行为；SQL 批量在写到需确认语句时同样受影响。

**修复方向**

- 抽出统一的“清空待确认状态”方法，在连接切换、连接断开/失败、窗口关闭、导入取消、批量重置等所有生命周期边界调用；`resetSQLBatch` 若承担连接级清理，必须同时清理关联的确认框状态与运行态，或改为显式分层的 `cancelSQLBatch`/`resetSQLBatch` 职责。
- 为 `pendingWrite` 和 SQL 批量待确认语句记录发起时的 generation 与客户端身份/请求序号；确认执行前校验仍为同一连接与同一发起上下文，失效时关闭确认框并提示需要重新发起，不得静默执行。
- 断开连接时若存在待确认写入或批量确认，主动关闭确认框并给出明确的中断提示；重连后不恢复旧确认。

**验收要点**

- 弹出普通写确认、行编辑确认、批量写确认或 SQL 批量写确认后，模拟断开/重连：旧确认框不残留，不会在新连接上执行旧语句；用户重新发起后正常确认执行。
- 写入确认框弹出时切换连接：确认框关闭并有中断反馈；新连接执行其他操作不受影响。
- 关闭窗口、取消导入、取消 SQL 批量后确认框与运行态字段全部回到初值。

### 9.11 作用域导出不参与命令串行与取消，连接代次失效后导出加载状态永久卡住

**问题类型**：异步任务生命周期 / 状态一致性与界面可用性。

**现象与证据**

- 除 8.5 已记录的“未绑定发起页、源表与共享错误状态”外，`exportScopedResult`（`internal/workbench/database_library.go:657-684`）还存在独立的生命周期缺陷：
  - 启动时设置 `w.exportLoading = true`（第 667 行），随后使用 `w.ctx` 直接启动 goroutine 调用 `runDatabaseCommand`，没有独立取消函数、请求序号或 `w.running` 标记；`cancelCommand()`（`database_window.go:1114-1128`）不会取消它，`running==false` 期间用户仍可执行查询、切表、切页或发起其他数据操作。
  - 完成回调通过 `w.post(generation, update, nil)` 投递（第 671 行），但 `exportLoading = false` 写在 `update` 内部（第 672 行）。`post` 在 generation 不一致或窗口已关闭时只调用 `discard`（为 nil）并跳过 `update`（`database_window.go:848-863`），导致重连/切换连接后 `exportLoading` 永远保持为 true。
  - `connect()`、`pumpConnection` 失败路径及 `cancelCommand()` 均未重置 `exportLoading`。一旦卡住，`canScopeExport()`（`database_library.go:638-640`）持续返回 false，导出菜单项按 `w.running || w.exportLoading` 禁用（`internal/workbench/database_browser_page.go:355`），用户无法再导出，直到新建窗口。
- 作用域导出查询虽然使用只读 SQL，但与用户命令共用同一个单连接客户端且不受命令调度约束；在导出大表期间执行写操作或取消查询，可能出现互相阻塞或取消时机不可控，`exportResultData` 完成时还使用当前 `w.profile.Kind` 与 `w.browseTable` 决定 SQL 目标和提示（与 8.5 对应）。

**修复方向**

- 将作用域导出建模为独立异步任务：发起时捕获页签、库表、过滤/排序列快照、请求序号、generation、取消函数与归属页；完成回调无论页面是否仍可见、代次是否过期，都必须通过显式收尾（可在事件循环中安全清理或由宿主统一清理）复位该任务状态，不得依赖可能被丢弃的 `update`。
- `exportLoading` 按发起页/任务实例归属（或改成计数/任务表），连接切换、断开、关闭窗口时统一取消并复位；`connect/cancelCommand` 不应遗留不可恢复的加载态。
- 明确导出与普通命令的调度策略：要么经统一命令队列并展示可取消状态，要么在只读导出期间阻挡同连接写入并允许取消；取消导出时关闭查询上下文并确保连接可恢复。

**验收要点**

- 数据页发起作用域导出（可用大数据集延迟完成结果）过程中重连或切换连接：新连接下导出菜单可用，不出现永久禁用；旧导出结果不覆盖新页状态并给出中断提示。
- 导出在途时窗口关闭/重新连接无 goroutine 泄漏、无状态残留、无后续回调访问已关闭对象。
- 导出在途时执行查询或取消操作，行为符合明确调度策略，不产生互锁或连接不可用。

### 9.12 CSV/TSV 导出与导入对 NULL、空字符串与控制字符的表示不可逆

**问题类型**：导出导入数据保真 / 编解码约定。

**现象与证据**

- CSV 导出 `databaseResultCSV`（`internal/workbench/database_library.go:489-516`）把 NULL 单元格写为空字符串（第 502-504 行），空字符串同样写为空单元格；TSV 导出 `databaseResultTSVExport`（`database_library.go:547-570`）与 Markdown 导出也把 NULL 写为空单元（注释明确“NULL is written as an empty cell by the caller”）。导出后无法区分 NULL 与 `""`。
- 分隔文本导入 `parseDatabaseDelimitedImport`（`internal/workbench/database_edit.go:628-670`）把空字符串字段一律转为 `nil`（第 662-664 行），非空值按字面保存；因此把含空字符串的 CSV/TSV 导出再导入，`""` 会变成 NULL，而无法表达空字符串；导出提示只说明 CSV 的 NULL 写法，没有给出可逆方案。
- TSV 导出用 `databaseTSVCell`（`database_library.go:574-576`）把制表符/回车/换行替换为字面两字符 `\t`/`\r`/`\n`，但 `parseDatabaseDelimitedImport` 使用标准 CSV Reader 解析 TSV，不做反斜杠反转义；导出再导入会把真实制表符/换行变成字面 `\t`/`\n` 文本，字段内容被改写。
- CSV 公式注入防护给以 `= + - @` 等开头的值加前导单引号（`databaseCSVCell`，`database_library.go:476-487`）；再次导入时该前缀不会被移除，值会变成带 `'` 的文本，防护与可逆性需要明确区分。
- 相比之下 JSON/JSONL 导出保留 `Nulls` 矩阵或 `null`/`""` 差异（`databaseResultJSON`/`databaseResultJSONL`，`database_library.go:518-545`），导入也能区分 `null` 与字符串，分隔文本格式缺少同等保真能力。

**修复方向**

- 明确分隔文本的往返约定并提供可逆编码：例如导出时使用显式 NULL 标记或提供“NULL 表示/空字符串表示”选项，导入时对称解码；或为需要保真的场景引导使用 JSON/JSONL。
- TSV 改为与 CSV 对称的标准引号转义（使用 `encoding/csv` 的制表符 Writer/Reader），或为 `\t`/`\r`/`\n` 字面转义实现严格对称解码，禁止导出转义与导入解析规则不一致。
- 明确公式防护前缀的归属：文件中防护前缀不应静默污染再导入数据，可在导入或导出设置中提供“保留/去除电子表格防护前缀”的明确规则，并在导出提示中说明。
- 为导出导入往返补充表驱动测试，覆盖 NULL、空字符串、含制表符/换行、含公式起始字符、含引号与逗号的字段。

**验收要点**

- 构造同时含 NULL、空字符串、制表符、换行、公式起始字符的结果，经 CSV 与 TSV 导出再导入后，各字段语义保持一致（或按界面明确选择的约定一致），不出现空字符串变 NULL、控制字符变字面转义。
- TSV 含换行的字段在导出文件中不破坏行结构，再导入恢复原换行内容。
- 公式防护不导致数据静默改变，相关提示与导入预览能反映实际写入值。

### 9.13 实施落位与补充验收（页面隔离之外的问题类型）

- **阶段 3/4 扩展**：9.1、9.2、9.9、9.10 属于写入安全、确认门禁与批量/生命周期整改，应在页面状态归属稳定后实施；9.1、9.2 共享重复行检测与影响行数校验，建议同批落地并同步更新确认弹窗文案（所有支持语言）；9.10 的确认状态清理应纳入连接生命周期的统一清理入口，与 8.5、8.6 的上下文绑定一起完成。
- **阶段 3 扩展**：9.3、9.4、9.7、9.8 属于 Redis 与数据库会话连接管理整改，应纳入页面任务序号与资源释放检查；9.4 的流会话序号应与页面任务序号模型保持一致风格；9.8 的连接跟踪改造需要覆盖命令、Monitor/PubSub 与连接池重连路径。
- **阶段 2/5 扩展**：9.11 与 8.5 是同一导出任务在生命周期与状态归属上的缺陷，应与 8.5 合并设计导出任务结构，不再单独修补；9.12 纳入导出/导入编解码约定与单元测试。
- **阶段 3/4/5 扩展（本轮新增）**：9.14 的 Redis 键选中与详情提交应与页面请求序号、槽归属一起整改，`pendingEdit` 等点击意图从声明期移出（与 8.13 一致）；9.15 的对比/关系查询应与 9.11、8.5 共用同一套“辅助只读任务”生命周期模型（发起即记录 generation/serial/cancel、关闭/切表/重连必须取消并复位 loading、断开时先取消再关闭客户端），不再为对话框单独打补丁；9.16、9.17 属于低严重度界面一致性，分别并入主机页侧栏计数与导出入口统一改造。
- **阶段 2/3/4/5 扩展（再补审计）**：9.18 属于 SQL 解析与安全分类基础缺陷，纳入阶段 5 的静态巡检与单元测试，并同步修正 `internal/dbclient` 中按“PostgreSQL 美元引号”写死的既有测试；9.19、9.20、9.21 属于 Redis 连接会话状态与对话框/辅助任务生命周期，纳入 9.10、9.15 共用的统一清理入口与辅助任务模型（重连/断开统一取消并复位对话框状态、校验请求代次与目标会话）；9.22 并入 9.5 的结构设计器 DDL 生成校验；9.23 纳入 Redis 编辑器错误态与定向测试，与 9.14 的提交态/失败态规则一起实现。
- **阶段 5 扩展**：9.5、9.6、9.12 属于 SQL 生成与导出/导入安全与保真，纳入静态巡检与单元测试；同时补充检查其他导出口径（SQL 导出、JSON/JSONL、Markdown）是否受同类字面量/转义/公式注入问题影响，且所有导出与剪贴板路径不得输出密码、令牌等凭据。
- **补充验收场景**：
  - 无主键重复行表上的单行编辑、删除、批量写被阻断或精确命中一行，影响行数超过预期时明确报错。
  - 批量写中途一条失败或取消时，事务回滚或清晰展示部分成功范围与失败清单。
  - Redis 键空间翻页后旧页键的类型/TTL 保持正确；Monitor 停止后立即重启，旧流回调不覆盖新流状态，新流可正常停止；Monitor/PubSub 运行期间取消普通命令只中断该命令，不关闭流连接。
  - Redis 键 A 检查成功后点击键 B 且 B 检查失败或恰逢命令忙碌：详情面板保持 A 的完整旧内容或显示 B 的错误态，不出现 B 键名配 A 的值/类型/TTL；失败后重试 B 能正常恢复；双击 B 失败后再单击 C 不会自动打开编辑器。
  - 结构对比/关系对话框加载中关闭、切换对比表或断开重连：旧查询被取消或安全丢弃，对话框不永久停在加载态，主界面不因客户端关闭等待查询而卡顿，新连接下可正常重新加载。
  - 表设计器对 MySQL 8 `DEFAULT_GENERATED`、`ON UPDATE CURRENT_TIMESTAMP`、生成列和含反斜杠/单引号的注释生成合法 DDL。
  - 含公式起始字符的数据在 TSV 导出中按文本处理，与 CSV 防护一致。
  - 连接 A 刷新会话后重连 B 并选中 B 的当前会话：当前连接保护正确生效，终止入口给出明确提示；`-race` 下会话刷新与重连无竞态。
  - 安全面板可经确认真正关闭生产保护并持久化，取消时开关与状态恢复一致。
  - 写确认或 SQL 批量确认弹出后断开并重连：旧确认不残留、不在新连接执行；作用域导出在途时重连后导出入口恢复可用。
  - NULL、空字符串、制表符/换行、公式起始字符经 CSV/TSV 导出再导入后语义一致或符合明确约定。
  - 主机页数据库分组展开与折叠时计数一致且等于实际配置数，并与侧栏搜索/范围过滤后的数量一致；数据页导出下拉菜单与工具栏格式列表在 MySQL/Redis 下保持同一可用集合（含 JSONL，MySQL 有表目标时含 SQL）。
  - MySQL 语句中出现合法的 `$` 标识符（如 `$a$`、`$$`）时，`SELECT ... INTO OUTFILE` 等写操作仍被识别为需确认/受只读保护，`SplitMySQLStatements` 正确分出多条语句，格式化与补全不再把两个标识符之间当作字符串。
  - Redis 查询页执行 `SELECT`/`AUTH`/`HELLO`/`QUIT` 等会话命令时，要么被阻断并要求走受控入口，要么同步更新界面当前库并重新加载键空间；键详情、编辑与删除始终与界面显示的库一致，切换数据库不覆盖查询页草稿。
  - 打开终止会话确认框后断开并重连到另一连接：旧确认框自动关闭或在提交时被代次/连接校验拒绝，不会在新连接执行过期目标；终止前目标会话不存在或当前连接保护提示准确。
  - AI SQL 生成过程中断开/重连或关闭窗口：流请求被取消，旧代次结果不写入新界面，对话框不会永久停在生成中，重新打开可正常生成。
  - 表设计器在类型/默认值/额外属性中输入顶层逗号或注入子句时被拒绝或按单列合法定义处理，生成结果只包含用户意图内的列变更；合法类型（如 `decimal(10,2)`、`enum('a','b')`）仍可正常生成。
  - Redis 编辑器提交写失败或写后详情加载失败时，错误提示可见，编辑器恢复可重试状态或明确引导重载，而不是所有输入与按钮永久禁用直至取消重开。

### 9.14 Redis 键详情在检查成功前先切换状态，失败或忙碌时显示旧键值并残留双击编辑意图

**问题类型**：Redis 状态一致性 / 声明期副作用 / 交互意图残留。

**现象与证据**

- `inspectRedisKey`（`internal/workbench/database_redis_browser.go:498-545`）在发出查询前就执行 `browser.selected, browser.selectedSet = key, true` 与 `browser.detailKey, browser.detailSet = key, true`（第 507-509 行），但真正的 `detailResult`、`detailCount`、`detailView` 只在 `executeWith` 的 `done` 回调里更新（第 524-544 行）。
- `executeWith`（`internal/workbench/database_window.go:965-971`）只在 `err == nil` 时调用 `done`；当检查失败（键在点击后过期/被删、网络错误）或在 `w.running` 忙碌期间 `executeDatabaseCommand` 对非写命令直接返回 `false`（`database_window.go:1026-1029`）时，`done` 永远不会执行。此时 `detailKey / detailSet` 已经指向新键，而 `detailResult/detailCount` 仍是上一个键的旧内容。
- `declareRedisDetail`（`internal/workbench/database_redis_detail.go:65-133`）分别用 `browser.types[browser.detailKey]`、`ttls[browser.detailKey]`、`redisDetailLengthText()` 和 `redisDetailValue()` 拼接头部与正文，没有校验详情结果是否属于 `detailKey`。因此会出现“新键名/新键类型或 TTL 元数据 + 旧键值/旧长度”的混合展示；`selectedObjectName()`（`database_window.go:1619-1623`）只检查 `selectedSet`，所以 TTL、复制键名、重命名等按钮会对新键可用，而面板正文仍是旧键值，容易让用户误读或误操作。`canEditResult` 等路径会通过 `selectedRedisInspection` 校验结果首列键名，可能暂时禁用编辑/删除，但不能阻止错误详情显示，也不能阻止复制值等读取旧内容。
- 双击编辑意图同样不可靠：`declareRedisDataPage`（`database_redis_browser.go:846-853`）在声明/事件扫描阶段检测 `info.Clicks >= 2` 就直接写入 `browser.pendingEdit = true`，再通过 `ui.After` 调用 `inspectRedisKey`；而 `pendingEdit` 只在检查成功回调中清零（第 540-543 行）。若这次双击触发的检查失败或被忙碌拒绝，`pendingEdit` 会残留到下一次任意键检查成功时，导致用户单击另一个键却自动弹出编辑器；这同时违反了声明期不写状态的原则（与 8.13 同类）。

**修复方向**

- 把“选中的键”和“已提交的详情快照”作为一次原子提交：点击时只记录待检查键或立即清空旧详情显示加载/占位，成功回调中一次性提交 `selected/detailKey/detailResult/detailCount/detailView/类型/TTL` 等；失败或忙碌时保留旧键的完整详情并给出明确错误/忙碌提示，禁止将新键名与旧结果拼接展示。
- `selectedObjectName`、TTL/重命名/编辑/删除/复制值等入口都基于已提交的详情快照判断可用性和目标键，避免只有部分按钮跟随“待选键”。
- 将 `pendingEdit` 改为与本次检查请求绑定（记录请求序号与目标键），在新点击、取消、切页、连接切换、检查失败时清理；双击意图不在声明/绘制阶段写入，改由指针事件或动作层传递单次检查动作参数。

**验收要点**

- 先成功检查键 A，再点击键 B 且 B 检查失败（例如刚过期）：面板显示 A 的完整详情或 B 的错误状态，不出现 B 的键名/TTL/类型配 A 的值；重试 B 成功后详情一致。
- 在已有命令运行期间点击键 B：不提前把 B 标成已展示详情，不把 A 的值挂到 B 下；命令结束后重试正常。
- 双击 B 触发检查失败或忙碌退出后，再单击键 C：不会自动打开编辑器；双击 B 且检查成功时只打开一次编辑器。

### 9.15 结构对比与关系对话框查询绕过命令生命周期，关闭/重连后不取消并可能永久停在加载态

**问题类型**：异步任务生命周期 / 资源释放 / 加载状态卡死。

**现象与证据**

- `loadCompareTable`（`internal/workbench/database_compare.go:116-156`）与 `loadRelations`（`internal/workbench/database_relations.go:63-94`）都直接用 `w.ctx` 启动 goroutine 调用 `runDatabaseCommand`，没有写入 `w.running`、没有 `commandCancel`，也没有进入 `commandSerial` 体系。`closeCompareTable`（`database_compare.go:110-114`）与 `closeRelations`（`database_relations.go:57-61`）仅递增 serial 并清空对话框结构，并不取消在途查询。
- 结果：(1) 关闭对话框、重复打开或切换对比表后，旧查询仍占用唯一客户端的 `commandGate` 串行队列，产生无意义的 `SHOW FULL COLUMNS/SHOW INDEX/information_schema.KEY_COLUMN_USAGE` 排队与等待；(2) 断开连接时 `pumpConnection`（`database_window.go:898-907`）只调用 `w.cancelCommand()`，而 `cancelCommand`（`database_window.go:1114-1128`）只取消当前 `commandCancel`，不会取消这些旁路 goroutine；随后在主线程同步执行 `client.Close()` 需要等待命令门禁释放，可能被在途对比/关系查询拖到查询自身完成或客户端命令超时，表现为断线时界面卡顿。
- 两个完成回调都以 `w.post(generation, update, nil)` 投递（`database_compare.go:142-154`、`database_relations.go:80-92`）。`post` 在窗口已关闭或 generation 变化时会跳过 `update` 且只调用 `discard`（`database_window.go:848-863`）；这里 `discard` 为 nil，而 `compare.loading = false` / `relations.loading = false` 写在 `update` 内部。断开/重连触发 `invalidateConnectAttempt()` 递增 generation 后，回调被整体丢弃，两个对话框的 `loading` 永远保持 true，界面停留在 Running；`connect()`、`pumpConnection` 失败路径也没有复位它们。`loadCompareTable` 在 `w.client == nil` 时直接提前返回（`database_compare.go:118-120`），也不会清除加载态；关系对话框没有重新加载按钮，用户只能关闭后重新打开。
- 另外，对比回调用的是完成时刻的 `w.structureFieldRows` / `w.structureIndexRows` 作为左侧基准（`database_compare.go:150-151`），而不是发起请求时的结构快照；如果对话框打开期间结构状态被其他路径更新，差异结果可能与打开的 `database.compare.table` 不一致。该路径与 8.7 的结构派生快照缺失同源但发生在对比对话框的异步回调阶段。

**修复方向**

- 将对比与关系查询纳入统一的辅助只读任务管理：发起时捕获 generation、请求 serial、取消上下文、左侧结构快照及归属对话框；每次切换目标、关闭对话框、切表、重连、关闭窗口都取消旧任务，且不能依赖可能被丢弃的 `update` 复位加载态（提供 discard/收尾路径或把 loading 归属任务实例并在取消时同步清理）。
- 切换目标或关闭时递增 serial 并取消旧上下文；重连/断开路径先取消这些任务再调用 `client.Close()`，避免在 UI 线程等待命令门禁。若 dialog 在断开时仍打开，应显示中断/错误并允许重新加载，而不是永久 Running。
- 对比左侧基准使用发起时捕获的结构字段/索引快照；右侧目标表也在发起时固定，回调不再读取实时共享结构字段。

**验收要点**

- 打开结构对比或关系对话框后在查询完成前关闭/切换对比表：旧查询被取消或至少不阻塞后续交互，不出现旧结果覆盖新目标；重复操作不会累积排队查询。
- 加载中模拟断开连接并重连：`client.Close()` 不因旁路查询长时间阻塞主线程，对话框退出加载态并给出中断提示，新连接下重试/重新打开正常加载。
- 对比请求在途时结构状态变化：结果按发起时快照对比，不出现左右表数据混合；窗口关闭后无 goroutine 泄漏或后续访问已关闭对象。

### 9.16 主机页数据库分组折叠时按可见行计算计数，折叠后计数错误显示为 0

**问题类型**：界面状态一致性。

**现象与证据**

- `appendDatabaseHostPageRows`（`internal/workbench/database_host_page.go:46-84`）在分组折叠（`!page.expanded`）且存在匹配配置时，直接返回只含分组行和宿主行的 `rows`，不会把匹配的配置行写入 `page.rows`（第 76-78 行）。
- 分组行声明 `declareDatabaseHostPageRow`（`database_host_page.go:171-182`）却通过遍历 `page.rows` 统计 `r.profile >= 0` 的行数作为分组计数。折叠状态下 `page.rows` 只有分组行，计数结果恒为 0，即使实际存在若干数据库配置；同时 `state.database.sidebar` 在 `appendDatabaseHostsPanelRows`（`database_hosts_panel.go:298-315`）中是在提前返回前就用 `indexes` 计算了正确数量并在侧栏显示（第 408-413 行），导致同一批配置在侧栏显示 N、主机页分组显示 0。
- 该问题不影响配置读取和连接，但属于折叠交互下的可见状态错误，且计数来源依赖当前可见行而非匹配配置总数，后续若增加虚拟化/分页仍会复现。

**修复方向**

- `databaseHostPage` 保存本次构建的匹配配置数量（在排序与折叠提前返回之前计算），分组行直接读取该计数；不需要向共享 `hostsPanel`/`hostTreeRow` 追加字段。或者 `page.rows` 始终包含隐藏的匹配项并在声明时区分可见性，但更推荐独立计数字段以保持行语义清晰。

**验收要点**

- 存在多个数据库配置时，展开与折叠主机页数据库分组，分组计数在两种状态下一致且等于实际匹配数量；搜索无匹配时显示 0 且空态正常。
- 侧栏与主机页对同一搜索/范围过滤显示相同的数据库配置数量；折叠状态下计数不随时间或重绘变化。

### 9.17 数据页导出菜单缺少 JSONL 与 SQL，格式能力与工具栏不一致

**问题类型**：功能入口一致性（低严重度）。

**现象与证据**

- `declareExportMenu`（`internal/workbench/database_browser_page.go:365-371`）的格式菜单只迭代 `csv`、`json`、`tsv`、`markdown` 四种。
- 而工具栏 `declareToolbar`（`database_window_page.go:127-138`）的格式选择在 `csv/json/jsonl/tsv/markdown` 基础上，MySQL 还追加 `sql`；实际导出实现 `exportResultData`（`internal/workbench/database_library.go:724-741`）已支持 `jsonl` 与 `sql`（后者在 MySQL 且存在浏览表时）。用户在数据页使用导出下拉菜单时无法选到工具栏支持的 JSONL 与 SQL，两个入口的可用格式集合不一致。
- 菜单中的格式项也未随 `w.exportLoading` 禁用（作用域项与工具栏右下箭头禁用，但格式项仍可切换）；虽然导出在途时格式捕获以发起时参数为准，界面状态仍会看起来可操作并产生困惑。

**修复方向**

- 抽出统一的导出格式可用性函数，按配置类型与当前是否具备表目标返回同一格式列表；工具栏与导出菜单都从该函数取格式，保证同一上下文下格式集合一致，并对导出加载中的格式项同样禁用或明确允许切换但不影响在途任务。

**验收要点**

- MySQL 数据页与 Redis 数据页分别检查工具栏格式选择与导出下拉菜单：同一配置/上下文下列出的格式一致；MySQL 有表目标时可通过菜单导出 SQL，所有配置可通过菜单导出 JSONL，且导出文件内容与工具栏路径一致。
- 导出进行中菜单格式项与作用域项一致受加载态约束或在文案上明确提示不影响进行中的导出。

### 9.18 MySQL 将 `$` 标识符误当 PostgreSQL 美元引号，写确认、语句拆分与编辑辅助可被绕过

**问题类型**：SQL 安全分类 / 解析正确性（高严重度）。

**现象与证据**

- MySQL 不存在 PostgreSQL 的 `$tag$...$tag$` 美元引号语法，`$` 是合法的未加引号标识符字符（`isMySQLIdentifierByte`，`internal/dbclient/mysql_split.go:123-125`）。但 `mysqlDollarDelimiter`（`mysql_split.go:105-121`）把 `$...$`、`$$` 当成分隔符，`mysqlSQLKeywords`（`internal/dbclient/safety.go:86-93`）、`SplitMySQLStatements`（`mysql_split.go:43-49`）、MySQL 格式器（`internal/dbclient/sql_format.go:243-250`）与补全扫描/安全位置（`internal/dbclient/sql_completion.go:283-290,339-345`）都用它把两个 `$` 之间的内容整段当作字面量跳过或吞掉。
- `StatementMayWrite`（`safety.go:23-28`）依赖 `mysqlKeywordsNeedConfirmation` 扫描关键词；例如 `SELECT $$ INTO OUTFILE '/tmp/x' FROM t AS $$`（表中存在名为 `$$` 的列时是合法 MySQL 语句）或 `SELECT $a$ FROM t; DELETE FROM u WHERE id = $a$` 中，`INTO OUTFILE` / `DELETE` 落在两个 `$` 标识符之间被整体跳过，结果被判定为只读查询：不弹写确认、不受只读/生产保护（`internal/workbench/database_window.go:943-955,975-980`），并通过查询路径 `run() → execute() → executeDatabaseCommand() → queryMySQL` 直接发送到服务器（`internal/dbclient/mysql.go:172-191`）。批量执行与 Monitor 等入口同样复用该分类函数。
- 同时 `SplitMySQLStatements` 会把分号与后续写语句一并吞进“字面量”，导致 SQL 批量把多条语句当成一条、语句计数与逐条确认错误；格式化和补全也会跳过或误判合法 `$` 标识符区域。
- 现有测试把这一错误行为固化为预期：`internal/dbclient/safety_test.go:59-61`（`SELECT $$DELETE FROM users$$` 期望 `false`）、`mysql_split_test.go:21-22,41`、`sql_format_test.go:42-43,65`、`sql_completion_test.go:81`，修复时必须同步更正这些断言。

**修复方向**

- 移除 MySQL 路径对 PostgreSQL 美元引号的特殊处理（`mysqlDollarDelimiter` 及相关分支），按 MySQL 词法把 `$` 当作普通未加引号标识符字节：标识符可包含或以 `$` 开头、可用反引号引用；只有单/双引号字符串、反引号标识符、`#`/`--`/`/* */` 注释需要跳过。
- 写确认、只读/生产保护继续以词法扫描得到的关键词为准，补充 `SELECT ... INTO OUTFILE/DUMPFILE`、`LOAD DATA`、`HANDLER` 等写路径检测；`SELECT` 语句中出现 `INTO` 关键字时应触发确认或只读拦截。
- 同步修正语句拆分、格式化、补全三处词法逻辑并共用 `$` 标识符规则；更新上述既有测试，补充包含 `$`、`$$`、`$a$` 标识符的合法读写语句、跨分号拆分与格式化/补全用例。

**验收要点**

- `SELECT $$ INTO OUTFILE '/tmp/x' FROM t AS $$`（表含 `$$` 列）在只读/生产保护开启时被拒绝，普通模式下弹出写确认；`SELECT $a$ FROM t; DELETE FROM u WHERE id = $a$` 拆分为两条语句且 DELETE 需要确认并受保护。
- 含 `$`/`$a$`/`$$` 标识符的 SELECT/UPDATE/DELETE/DDL 拆分结果、格式化输出与补全上下文正确，不再把标识符区间当字符串。
- `internal/dbclient` 相关测试全部更新并通过，不再保留把 MySQL `$` 标识符当美元引号保护的断言。

### 9.19 Redis 会话类命令在免确认白名单中，自由查询可改变共享连接库/协议且界面键空间状态不同步

**问题类型**：Redis 连接会话状态一致性 / 跨库串扰（中高）。

**现象与证据**

- `redisCommandNeedsConfirmation`（`internal/dbclient/safety.go:30-51`）把 `AUTH`、`HELLO`、`ECHO`、`PING`、`QUIT`、`SELECT` 列为不需要确认（第 36 行）；`StatementMayWrite` 仅按命令名判断是否需要确认。
- Redis 客户端固定 `PoolSize: 1`、`DB: database`（`internal/dbclient/redis.go:51-64`），查询编辑器、键空间浏览、键详情、编辑/删除与 Monitor 共用同一条服务器连接。
- 查询页执行 `SELECT n` 时经 `run() → execute() → executeDatabaseCommand() → runDatabaseCommand()`（`internal/workbench/database_window.go:938-980,1019-1112`）走 `client.Query`，确实切换服务器连接所在库，但不更新 `w.redisBrowser.database`（只有受控的 `switchRedisDatabase` 在成功回调中更新，`internal/workbench/database_redis_browser.go:413-441`）。此后 SCAN、键详情、编辑、删除与 `DBSIZE` 都作用在 n 号库，界面却仍显示旧库；受控切换的 `number == browser.database` 早退条件（第 416 行）还会吞掉用户切回旧库的请求，使界面与服务器库长期不一致。
- `switchRedisDatabase` 在第 420 行调用 `w.setQuery("SELECT n")`，会把查询页草稿替换为 SELECT 语句，属于额外的跨页状态写入。
- `AUTH` 会改变共享连接认证状态；`HELLO 3` 把连接协议切换为 RESP3，而自定义 `redisReplyParser` 按 RESP2 解析，后续回复解析可能异常；`QUIT` 会关闭共享连接，使键浏览/编辑/Monitor 同时受影响；自由查询的 `SELECT` 也不校验库号范围或服务器实际数据库数量。

**修复方向**

- 将 `AUTH`、`HELLO`、`QUIT` 从免确认列表移除，在自由查询、历史重放与批量执行中默认阻断（或明确提示不支持），不让查询改写共享连接的协议与认证状态；`SELECT` 不走自由查询直接改动共享连接。
- 若保留查询页 `SELECT`，必须统一走受控切库入口：校验库号范围与服务器限制，执行成功后同步 `redisBrowser.database`、清空选中/详情/键列表并重新加载键空间，失败时恢复界面与连接状态；否则在自由查询中拒绝 `SELECT` 并提示使用库切换器。
- 受控切库不写查询页草稿，`number == browser.database` 基于连接实际所在库判断，避免实际库与显示库偏离时无法切回；`DBSIZE` 与键表标签以同一实际库来源为准；重连后按配置库重建界面状态。
- 补充单连接下查询、切库、键浏览与编辑共享连接的状态同步测试。

**验收要点**

- 查询页执行 `SELECT 2`：要么被明确拒绝并提示使用库切换器，要么界面当前库同步变为 2、清空旧键详情并重新加载 2 号库键空间；后续 SCAN/键详情/编辑/删除与显示库一致，切回原库可控且不覆盖查询页草稿。
- 普通或只读模式下执行 `AUTH`/`HELLO`/`QUIT` 被阻断或提示不支持，不会导致后续回复解析失败或让键浏览连接被关闭。
- 切换库再重连后，界面显示的库、连接实际所在库与键空间一致，`DBSIZE` 与 SCAN 统计一致。

### 9.20 终止会话确认框不绑定连接代次，断开重连后可对过期目标执行 KILL

**问题类型**：异步确认生命周期 / 连接代次一致性（中）。

**现象与证据**

- `openKillSession`（`internal/workbench/database_sessions_kill.go:44-69`）只从当前选中行取 id/user/host 等写入 `w.sessionKill` 并置 `open`，不记录 generation、client 标识、当前连接 ID 或会话快照版本。
- `connect()`（`internal/workbench/database_window.go:669-749`）调用 `invalidateConnectAttempt()`（generation 递增）与 `resetSessionState()`，但 `resetSessionState`（`internal/workbench/database_sessions.go:166-172`）只清会话列表/状态结果，不清 `sessionKill`；`connect()` 与 `pumpConnection` 失败路径（`database_window.go:898-909`）也不调用 `closeSessionKill()`。
- `submitSessionKill`（`database_sessions_kill.go:82-91`）只检查 `kill.open` 与 `w.client == nil`，不校验 generation、连接身份或目标会话是否仍存在，直接构造 `KILL id` 或 `CLIENT KILL ID id` 并 `executeWith`。断开后对话框仍挂在界面上（点击因 `client == nil` 无反应）；一旦重连成功，再次点击会在新连接执行按旧 ID 的 KILL，可能终止新连接上恰好复用该 ID 的其他会话，也可能与 `sessionConnectionID` 的当前会话保护失配。

**修复方向**

- `databaseSessionKill` 记录发起时的 generation、连接标识（如 client 实例/连接 ID）与目标会话 ID 及会话快照；打开时再次校验目标不是当前连接。
- 断开、重连、刷新会话列表与窗口关闭时统一关闭 `sessionKill`；或在提交时校验 generation、当前 client 与发起时一致、目标 ID 仍在当前会话列表且非当前连接，否则拒绝并提示确认已过期需重新发起。
- 将 `sessionKill` 纳入与 9.10、9.15 相同的对话框/辅助任务统一清理入口，避免新连接继承旧确认。

**验收要点**

- 打开终止会话确认框后断开连接：确认框自动关闭或标记失效，重连后不保留可点击的旧确认。
- 打开确认框后重连并刷新会话：点击确认时若代次或目标会话不匹配则拒绝并提示，不执行旧 ID 的 KILL；目标为当前会话或已不存在时提示准确。
- 正常路径下确认框显示的目标、连接与最终执行的 KILL 语句一致，只读与生产保护仍生效。

### 9.21 AI SQL 生成在重连或代次变化后丢弃回调，对话框永久停在生成中

**问题类型**：辅助任务生命周期 / 加载状态卡死（中）。

**现象与证据**

- `generateAISQL`（`internal/workbench/database_ai_sql.go:69-168`）在 93-99 行基于 `w.ctx` 创建可取消上下文（`w.ctx` 只在窗口关闭时取消），置 `dialog.running = true` 并保存 cancel；流式 goroutine 中错误、文本更新与结束回调（第 107-114、122-132、141-166 行）都以 `w.post(generation, update, nil)` 投递。
- `post`（`internal/workbench/database_window.go:848-873`）在 generation 变化或窗口关闭时跳过 `update` 且只执行非空 `discard`，这里 `discard` 为 nil。因此用户重连（`connect()` → `invalidateConnectAttempt()` 递增 generation）或 SSH 断开（`pumpConnection` 失败同样递增）后，流结束回调被丢弃，`w.aiSQL.running` 留在 true，生成按钮持续禁用、预览停在“生成中”。
- `connect()`（669-749 行）与 pump 失败路径（898-909 行）都不调用 `closeAISQL()`，也不取消 `w.aiSQL.cancel`；旧流 goroutine 继续运行到模型返回或窗口关闭，产生无意义请求与上下文占用。`serial` 只有在被丢弃的 update 内才会比较，无法复位状态。

**修复方向**

- 将 AI SQL 生成纳入统一辅助任务模型：发起时记录 generation、serial、取消上下文与归属对话框；重连、断开、关闭对话框与窗口关闭时先取消在途请求，再同步复位 `running/cancel` 与预览提示，不依赖可能被丢弃的 post update。
- `post` 的 discard 路径负责清理该任务状态（校验 serial 与对话框实例后复位 running），或把加载态归属独立任务对象并在取消/代次失效时丢弃；新发起前确认旧任务已取消。
- 返回结果校验 generation、serial 与对话框对象身份，避免旧结果写入新会话或新对话框；补充断开、重连、取消期间生成的测试。

**验收要点**

- AI SQL 生成中出现断开并重连：旧生成请求被取消，旧回调不写入新状态，对话框不永久停在生成中，重新点击生成可正常工作。
- 生成中关闭对话框、切换连接或关闭窗口：无后台流继续写状态，重新打开对话框可再次生成。
- 生成失败、用户取消、模型返回空内容等路径都能退出 running 状态并给出对应提示。

### 9.22 结构设计器类型/默认值允许逗号，可生成额外 ALTER 子句偏离用户意图

**问题类型**：DDL 生成校验 / SQL 注入面（中低）。

**现象与证据**

- 类型校验 `databaseDesignerType = ^[A-Za-z0-9_(),'" ]+$`（`internal/workbench/database_designer.go:19-22`）允许逗号、空格和引号；表达式校验 `databaseDesignerExpressionSafe`（179-187 行）只拒绝 `;`、反引号、`--`、`/*` 和奇数个单引号，允许逗号、`#` 与反斜杠。
- `definition()`（189-223 行）直接把 `kind` 原样拼在列名后，再拼 `NULL/NOT NULL`、`DEFAULT def`、`extra` 与 `COMMENT '...'`；`tableDesignerSQL`（225-261 行）再用 `",\n  "` 连接各子句。用户在类型或默认值中输入带顶层逗号的文本（例如类型 `int, DROP COLUMN other, ADD COLUMN evil int` 或默认值 `1, DROP COLUMN other, ADD COLUMN evil int`）也能通过校验，生成的 `ALTER TABLE` 会把一项列定义拆成多个额外子句。
- 设计器只把 SQL 写入查询页（263-273 行），真正执行仍需写确认与只读/生产保护，因此不会无确认直接落库；但生成结果与界面显示的“修改某列”不一致，用户确认时容易把未预期的 DROP/ADD 一起执行，与 9.5 共同构成 DDL 生成校验缺口。注释和额外属性中的反斜杠、`#` 等也未按 MySQL 字面量规则完整校验。

**修复方向**

- 类型校验改为结构化校验：允许合法类型名及括号内参数（如 `decimal(10,2)`、`varchar(255)`、`enum('a','b')`），顶层不允许逗号、空白拼接子句或额外关键词；`extra`（如 `AUTO_INCREMENT`、`ON UPDATE CURRENT_TIMESTAMP`、`DEFAULT_GENERATED`）改为白名单或结构化选项，而非自由文本。
- 默认值与额外属性在顶层禁止逗号（括号/函数参数内由专门解析器验证），按 MySQL 规则校验引号、反斜杠与注释起始符；无法安全解析时拒绝并给出明确错误。
- 与 9.5 共用同一套 DDL 生成与校验函数并补表驱动测试，确保每项列定义只生成一个 ALTER 子句。

**验收要点**

- 类型或默认值含顶层逗号/注入子句（如 `int, DROP COLUMN x`）时设计器拒绝生成并提示错误，不再输出额外子句。
- 合法类型 `decimal(10,2)`、`varchar(255)`、`enum('a','b')` 及合法默认值/额外属性仍能正常生成，含引号与反斜杠的注释生成合法 DDL。
- 生成结果经确认执行时，影响的列变更与设计器界面中的改动集合一致。

### 9.23 Redis 编辑器写失败或写后加载失败后基线永久失效，编辑对话框持续禁用

**问题类型**：Redis 错误态 / 状态恢复（中低）。

**现象与证据**

- `executeRedisEditorWrite`（`internal/workbench/database_redis_edit.go:568-655`）发起前在第 586 行把 `editor.baselineValid = false` 并置 loading，防止写期间提交；成功且详情加载成功时通过第 642 行 `editor.apply(detail)` 重建基线并恢复可编辑。
- 但写命令返回错误时（`writeErr != nil`，619-627 行）只设置错误文案并返回，没有恢复 `baselineValid`；写成功但详情加载失败且键仍存在时（`detailErr != nil`，634-640 行）同样只设置错误文案，没有恢复或重新加载基线。`discard` 路径（606-609 行）也只复位 running/loading，不动 `baselineValid`。
- 对话框输入框与按钮都以 `w.running || !editor.baselineValid` 禁用（706-722 行、744 行），因此任一写失败或写后详情加载失败后，hash/list/set/zset 编辑器所有输入、保存、删除、Push/Add 全部永久禁用，用户只能取消重开对话框；键已不存在分支会关闭编辑器（635-638 行），但网络、权限、校验等可重试错误与“基线失效”被混为一类。

**修复方向**

- 区分“写请求在途（running/loading）”与“基线无效”：写失败时保留或恢复写前基线（若写可能部分生效则标记需重新加载），提供明确的重试或“重新加载”入口；写后详情加载失败时保留写成功提示并允许重新加载详情重建基线，而不是禁用整个编辑器。
- discard/取消路径根据是否已发起写决定恢复原基线或进入受控重载，不能让界面卡在不可编辑且无重载入口的状态；键不存在时继续明确关闭并提示。
- 补充写失败、详情加载失败、取消后在途结果丢弃的定向测试与状态复位断言。

**验收要点**

- Redis 编辑器保存时服务器返回错误：错误文案显示，编辑器恢复可再次编辑/保存（或提供重新加载按钮），不需要取消重开。
- 写成功但随后详情加载失败：数据已写入的提示保留，用户可重新加载当前键并继续编辑，按钮不永久禁用。
- 写过程中取消或断线重连：旧回调不恢复或覆盖新状态，重新打开编辑器可正常加载并编辑。

