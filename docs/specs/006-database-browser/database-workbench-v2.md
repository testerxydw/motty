# 数据库工作台设计规格 v2（参考 electerm）

> 草图：[database-workbench-v2.html](./database-workbench-v2.html)
> 参考实现：`/media/dp25/DATA/deb/fcitx5-deb/github/electerm`（数据库模块）
> 现有实现：`motty/internal/workbench/database_*.go`

## 1. 目标与原则

1. **一个窗口一个连接**：连接与风险状态常驻顶栏，任务用页签切换。
2. **动作靠左、状态靠右**：筛选/排序/列/运行等一级入口固定左上；分页、行数、耗时固定右下。
3. **状态即操作**：筛选、排序以 chip 呈现；排序 chip 点按切换升降序，× 立即移除并重查。
4. **写操作双层护栏**：只读解锁 + 影响清单勾选确认；生产连接再叠加 PROD 提示。
5. **设计器只生成 SQL**：任何结构变更都不直接执行，统一落到查询页由用户运行。
6. **密度优先**：行高 30、工具条 38、页签 40、状态行 26；圆角 4–6px，不堆阴影。

## 2. 信息架构

```text
标题栏：连接名 · 地址 · 引擎 · 连接点 · PROD/只读徽标 · 重连/刷新
页签：  数据 | 查询 | 结构 | 会话        [MySQL]
        键空间 | 控制台 | 监控           [Redis]         右侧：查询库
主体：  左侧对象树（搜索/库/表/视图/行内动作）
        主区：工具条 → 内容 → 检查器（下，可拖动）→ 状态行
```

## 3. 能力矩阵（electerm → motty）

| 能力 | electerm 参考 | motty 现状 | 计划 |
| --- | --- | --- | --- |
| 数据源 | MySQL/Redis/PostgreSQL/TiDB/OceanBase/SQLite/Kingbase | MySQL、Redis | 保持，先不扩引擎 |
| 连接表单 | host/port/user/password/db/file/SSH/只读/生产/SSL | 已具备两列 + TLS + SSH + 只读/生产 | 完成 |
| 连接目录 | 书签体系 + 工作区主页 | 目录页（搜索/类型/分组/最近打开/空态） | 完成 |
| 对象树 | 库/表/视图/关系组/系统库过滤 | 库/表/列，搜索、展开、选择 | 补行内动作（浏览/查询/结构/复制名） |
| 数据网格 | 虚拟滚动、分页、排序、列显隐/宽度、冻结、行编辑、单元格预览、复制、导出 | 分页、排序、筛选、列面板、行编辑、批量、导入、导出、检查器 | 基本完成；补状态行摘要 |
| SQL 编辑器 | 高亮/补全/格式化/历史/收藏/危险确认 | 高亮/补全/格式化/历史/收藏/查询库/批量确认 | 补多结果集页签 |
| 查询结果 | 多结果集、独立分页/筛选/导出/Markdown | 单结果集，CSV/JSON/JSONL/SQL 导出 | 多结果集 + 补 TSV/Markdown |
| 结构 | 字段/索引/DDL、设计器、复制表、字典、对比、ER | 字段/索引/DDL | 设计器（生成 SQL）、复制表入口、字典导出 |
| Redis | 键空间/SCAN/大 Key/类型编辑/TTL/控制台/监控 | 键空间、类型编辑、TTL、删除、命令输入 | 控制台历史与白名单、MONITOR/Profiler/PubSub |
| 会话 | 客户端/服务状态、自动刷新 | 客户端/服务状态、自动刷新、解锁 | 终止会话（确认后执行） |
| 导入导出 | CSV/JSON/TSV/JSONL/Markdown/SQL、映射向导 | CSV/TSV/JSON 导入；CSV/JSON/JSONL/SQL 导出 | 导入三步向导、导出范围与格式补全 |
| AI | 生成/修复 SQL，写入编辑器 | 无数据库入口 | 生成 SQL（只写编辑器） |
| 备份/传输 | 无整库备份；跨库连接切换 | 无 | 暂不做，先记录为远期 |

## 4. 关键交互规格

### 4.1 工具条

- 顺序固定：`筛选(n)` `排序(n)` `列` `|` 上下文操作 `|` 右侧：行数/分页/刷新。
- 面板从工具条下方展开，与内容共享剩余高度；同一时间仅一个；`Esc` 关闭。
- 按钮与 chip 均可键盘聚焦；chip 的 `×` 与主体是两个独立命中区。

### 4.2 筛选

- 快速筛选：一个输入框，匹配整行文本；应用后成为 chip。
- 列条件：字段 + 运算符 + 值 + AND/OR；支持多条件；应用后逐条 chip，可单条移除并重查。
- 筛选计数显示在按钮上；清除全部使用面板内“重置”。

### 4.3 排序

- 表头点击 = 单列排序，替换草稿排序；再次点击切换降序。
- 排序 chip：`列名 ↑/↓`，点主体切换方向，点 `×` 移除；两者都立即重查。
- 排序面板：序号 + 列选择 + 升序/降序分段 + 删除；应用后同步表头箭头。
- 表头状态按“变化”应用，禁止每帧重复触发查询。

### 4.4 结构设计器

- 草稿模型：新增/修改/删除字段与索引；实时汇总变更数与 DDL。
- 主按钮“生成 SQL（不执行）”只把语句写入查询编辑器并切到查询页。
- 只读连接、生产连接禁用直接执行入口；查询页仍需危险确认。

### 4.5 会话与 Redis

- 会话终止：勾选确认 + 影响清单；生产连接需先解锁。
- Redis 控制台：命令白名单，历史可复制；MONITOR/Profiler/PubSub 使用 5,000 行环形缓冲，支持暂停/清空/复制。

### 4.6 导入导出

- 导入三步：选择文件 → 字段映射 → 预览与执行；预览展示前 20 行与语句；生产额外确认。
- 导出：范围（当前结果/整表/筛选后）、格式（CSV/JSON/JSONL/TSV/SQL/Markdown）、是否仅可见列；流式写入。

## 5. 实施分期

| 期 | 范围 | 主要落点 |
| --- | --- | --- |
| Phase 1 | 工具条靠左、面板上移、表头排序修复、chip 升降序、状态行摘要 | `database_browser_page.go`、`database_browser.go`、`database_view_page.go` |
| Phase 2 | 表设计器（字段/索引草稿、变更清单、生成 SQL）、复制表入口 | `database_structure_*`（新增）、`database_browser_page.go` |
| Phase 3 | 多结果集页签、消息/错误页、TSV/Markdown 导出 | `database_window_page.go`、`database_browser.go` |
| Phase 4 | Redis 控制台历史/白名单、MONITOR/Profiler/PubSub | `database_redis_*.go` |
| Phase 5 | 会话终止、导入三步向导、导出范围 | `database_sessions_page.go`、导入相关文件 |
| Phase 6 | 结构对比、ER、AI 生成 SQL | 新增模块，AI 只写编辑器 |

## 6. 验收

- 每个 Phase 结束：`gofmt`、`go vet ./internal/workbench`、`go test ./internal/workbench -run 'TestDatabase' -count=1` 全绿。
- 布局类改动必须在最小窗口尺寸下通过 `headless.CheckLayout`（无 spill/clipped/offscreen）。
- UI 交付前用 CI 打出的 deb 在 Xvfb 中截图核对；截图存 `self-test/<批次>-shots/`。
- 报告区分“已验证”和“未验证”，不得把静态检查写成实机验证。

## 7. 实施明细（P2 收尾 · P3–P6，decision-complete）

> 本节的每一项都对应具体文件、函数与验证方式；未列出的行为不改。
> 已确认的现有能力：`sqlBatch` 已按语句保存结果；`dbclient` 无流式接口；
> 仓库已有 `internal/ai/llm`（`Provider.Stream`）与 `State.aiModel/aiProvider`。

### 7.1 Phase 2 收尾：索引草稿 + 复制表

**新增 `internal/workbench/database_designer_index.go`**

- `databaseDesignerIndex{original, name, columns, kind string; unique, primary, removed bool; ...原值快照; nameText/columnsText text.Editor}`。
- `newDesignerIndex(...)`、`changed()`；`openTableDesigner` 从 `structureIndexRows`
  （Key_name, Unique(Yes/No), Columns("a, b"), Index_type, Comment）装载，`Key_name == "PRIMARY"` 标记 `primary`。
- `addDesignerIndex()`（默认 `idx_name`、升序唯一关）、`removeDesignerIndex(index)`、
  `restoreDesignerIndex(index)`；`PRIMARY` 禁止删除/改名，UI 显示锁定说明。
- `indexDefinition()`：列清单按逗号拆分，每项匹配 `^[A-Za-z0-9_]+(\([0-9]{1,5}\))?$`；
  名称匹配 `^[A-Za-z0-9_]+$`；生成 `ADD [UNIQUE|FULLTEXT|SPATIAL] INDEX \`name\` (\`a\`, \`b\`)`。
- `declareDesignerIndexes(c)`：在字段列表后追加分隔线、标题、每行
  （名称输入、列输入、唯一 Switch、类型文本只读、删除/恢复），底部“添加索引”。

**修改 `internal/workbench/database_designer.go`**

- `databaseTableDesigner` 增加 `indexes []*databaseDesignerIndex`。
- `tableDesignerSQL` 在字段子句后追加索引子句：新增 → `ADD ...`；
  删除 → `DROP INDEX \`name\``；改名/改列/改唯一 → `DROP INDEX \`old\`, ADD ...`（PRIMARY 只允许列变更时 `DROP PRIMARY KEY, ADD PRIMARY KEY (...)`）。
- `designerChangeCounts` 把索引计入新增/修改/删除；无字段但有索引变更也允许生成。
- `declareTableDesigner` 在“添加字段”按钮后调用 `w.declareDesignerIndexes(c)`。

**新增 `internal/workbench/database_duplicate.go`**

- `databaseDuplicateTable{open bool; database, table, name string; withData bool; error string}`。
- `openDuplicateTable()`（默认名 `table_copy`）、`closeDuplicateTable()`、
  `duplicateTableSQL()`、`generateDuplicateSQL()`（写入 `setQuery`，切查询页，不执行）。
- SQL：`CREATE TABLE \`db\`.\`new\` LIKE \`db\`.\`src\`;`，勾选数据再追加
  `INSERT INTO \`db\`.\`new\` SELECT * FROM \`db\`.\`src\`;`；名称白名单校验且不得与源表相同。
- `declareDuplicateTable(c)`：名称输入 + “复制数据” Switch + 提示 + 生成按钮。

**修改**

- `database_browser_page.go`：结构页工具栏新增“复制表”按钮（`hitDatabaseWindowDuplicate`，无表/执行中/只读仍可生成但需表已加载）；`declareBrowserWindow` 在 `designer` 之后声明 `duplicate` 对话框。
- `database_window.go`：新增 hits `hitDatabaseWindowDesignerIndexAdd/Name/Columns/Unique/Remove`、
  `hitDatabaseWindowDuplicate/Close/Generate/Name/Data`；`act` 分发到对应方法。
- `internal/i18n/database.go`：新增 `DesignerIndexes/DesignerAddIndex/DesignerIndexName/
  DesignerIndexColumns/DesignerIndexUnique/DesignerIndexPrimary/DesignerIndexNameInvalid/
  DesignerIndexColumnsInvalid/DuplicateTable/DuplicateTableHint/DuplicateTableName/
  DuplicateTableInvalid/DuplicateTableWithData`，英/简/繁三处同步。
- 测试：`database_designer_test.go` 增加索引生成、PRIMARY 保护、注入拒绝；
  新增 `TestDatabaseDuplicateTableSQL`（含/不含数据、非法名称）。

### 7.2 Phase 3：多结果集页签 + 消息页 + TSV/Markdown

**修改 `internal/workbench/database_sql_batch.go`**

- `declareSQLBatchResults`：语句数 `<= 10` 用 `ui.Tabs(c, &w.sqlBatchChoice, ids, label)`（`ui.Tabs` 支持 `[]string`），
  `> 10` 保留现有 `ui.Select` 作为溢出回退；`label` 用 `#n · 状态`，不再拼接 32 字语句。
- 选中语句后 `showSQLBatchResult` 已安装 `w.result`/`w.resultError`；补
  `w.batchSelectedStatement`（仅用于消息页展示的原语句，取自 `sqlBatch.statements[index].statement`）。

**修改 `internal/workbench/database_window_page.go`**

- `declareResult` 消息分支：当 `w.sqlBatch != nil` 且当前语句无列时，展示该语句文本、
  状态（成功/影响行数/失败原因），不再只显示“空结果”。
- 结果工具条导出格式：`csv/json/jsonl/tsv/markdown`（MySQL 另加 `sql`），与数据页一致。

**修改 `internal/workbench/database_library.go`**

- 新增 `databaseResultTSV`（制表符，`\t\r\n` 转义为 `\\t/\\r/\\n`，NULL 空串）与
  `databaseResultMarkdown`（表头分隔行、`|` 转义、换行 `<br>`、NULL 空）。
- `exportResult` 增加 `tsv`、`markdown` 分支；`DefaultExtension` 与过滤器同步。

**修改 `internal/workbench/database_browser_page.go`**

- `declareBrowserToolbar` 的格式 `Choice` 改为 `csv/json/tsv/markdown`。

**测试**

- `database_library_test.go`：TSV/Markdown 精确断言（含 NULL、竖线、换行）。
- `database_sql_batch_test.go`：原 `hitDatabaseWindowSQLResults` 断言在 Tabs 下仍成立；
  增加“消息页展示失败语句”用例。

### 7.3 Phase 4：Redis 控制台历史/白名单 + 监控

**修改 `internal/dbclient/dbclient.go` + 新增 `internal/dbclient/redis_stream.go`**

- `connectRedis` 把 `redisOptions(cfg)` 存入 `Client.redisOptions`（新增字段）。
- `func (c *Client) Monitor(ctx context.Context, handler func(line string) bool) error`：
  独立 `net.Conn`（复用 options 的 Dialer/TLS），发送 `MONITOR\r\n`，`bufio.Reader.ReadString('\n')`
  去前缀 `+` 逐行回调；`handler` 返回 false、ctx 结束或读错误时关闭连接返回。
- `func (c *Client) Subscribe(ctx context.Context, channel string, handler func(line string) bool) error`：
  `c.redis.Subscribe` + `ReceiveMessage`，回调 `channel: payload`。
- 单测：用现有 fake/`net.Pipe` 验证 MONITOR 行解析、ctx 取消关闭连接；不连真实 Redis。

**新增 `internal/workbench/database_redis_monitor.go`**

- `databaseRedisMonitor{lines []string; mode string("monitor"/"pubsub"); channel string; running, paused, error; cancel func(); lastPost time.Time; mu sync.Mutex}`；
  `append(line)` 加锁、上限 5000（超出丢最旧）、最多每 250ms `w.post` 一次刷新。
- `startRedisMonitor()`/`stopRedisMonitor()`/`toggleRedisMonitorPause()`/`clearRedisMonitor()`/
  `copyRedisMonitor()`（写剪贴板，复用现有复制通道）。
- `declareRedisMonitor(c)`：模式分段（Monitor/PubSub）、频道输入（PubSub）、开始/停止/暂停/清空/复制、
  只读日志区（`ui.Scroll` + Paragraph，每帧最多渲染尾部 500 行）。

**修改 `internal/workbench/database_window.go` / `database_browser_page.go`**

- Redis 页签集合改为 `键空间 | 控制台 | 监控`（`browserTabs()` 按 `profile.Kind` 返回；MySQL 保持 `数据|查询|结构|会话`）。
  为避免与现有 `databaseBrowserTab` 常量冲突：新增 `databaseBrowserConsole`、`databaseBrowserMonitor`，
  Redis 的 Data 页签语义保持键空间，SQL 页签语义改为控制台，Monitor 为新增页。
- `declareRedisConsole(c)`：在现有 Redis 查询编辑器下方增加历史 chip 列表（最近 50 条，点击回填、
  “清空”按钮），并显示命令分类：`dbclient.StatementNeedsConfirmation(Redis, cmd)` 为 false → “只读”，
  否则 “需确认”（沿用现有危险确认，不新增旁路）。
- `act` 新增 Monitor 相关 hits：`hitDatabaseWindowRedisMonitorStart/Stop/Pause/Clear/Copy/Mode/Channel`。

### 7.4 Phase 5：会话终止 + 导入三步 + 导出范围

**修改 `internal/workbench/database_sessions_page.go` / `database_sessions.go`**

- 会话表启用行选择（`sessionProcessTable.Selected()`）；工具栏新增“终止会话”按钮，
  选中行且非当前连接时可用。
- `terminateSession()`：取行 `Id`（MySQL）或 `id`（Redis），构造 `KILL <id>` / `CLIENT KILL ID <id>`；
  走 `run()` 现有写入护栏（只读拒绝、生产确认、危险确认），成功后 `refreshSessions()`。
- 确认对话框列出 Id/User/Host/db/Command 五项影响清单；当前连接自身禁止终止。
- 新增 i18n：`KillSession/KillSessionTitle/KillSessionMessage/KillSessionCurrent/SelectSessionHint`。

**修改 `internal/workbench/database_import.go`**

- `databaseImportDialog` 增加 `step int`（2=映射，3=预览执行）与 `productionAck bool`。
- 第 2 步（当前映射 + 5 行预览）→ “下一步”；第 3 步：前 20 行预览 + 生成的 INSERT 语句前 400 字 +
  “上一步/执行”；生产连接第 3 步要求勾选 `productionAck` 才能执行。
- `submitDatabaseImport` 改为仅在第 3 步执行；执行仍走 `confirmWrite`（不新增写入旁路）。
- i18n：`ImportStepFmt/ImportBack/ImportPreviewSQL/ImportProductionAck`。

**修改 `database_library.go` / `database_browser_page.go`**

- 数据页导出增加范围选择 `current/table/filtered`（仅 MySQL 且已浏览表时可选后两者）：
  - `current`：现有行为；
  - `filtered`：用当前 `appliedConditions`/`appliedSorts` 构造 `SELECT * ... LIMIT n` 异步查询后导出；
  - `table`：无筛选无排序的整表查询后导出。
- 导出前仍在只读连接上禁止写，纯读查询；结果超过 `databaseResultLimit` 时提示截断并只导出已取部分。

### 7.5 Phase 6：结构对比 / ER / AI 生成 SQL

**新增 `internal/workbench/database_compare.go`**

- 对话框：左表默认当前表，右表名输入；两侧 `SHOW FULL COLUMNS` + `SHOW INDEX` 并发加载。
- 只读差异：字段缺失/新增/类型或可空或默认值变化、索引缺失/新增/列差异；
  结果用文本表展示，不生成 ALTER、不执行。
- 入口：结构页工具栏“对比”。

**新增 `internal/workbench/database_relations.go`**

- 查询 `information_schema.KEY_COLUMN_USAGE`：
  `WHERE TABLE_SCHEMA = ? AND REFERENCED_TABLE_NAME IS NOT NULL`，参数化数据库名。
- 只读表：`TABLE_NAME, COLUMN_NAME, REFERENCED_TABLE_NAME, REFERENCED_COLUMN_NAME, CONSTRAINT_NAME`；
  无外键显示空态。入口：结构页工具栏“关系”。

**新增 `internal/workbench/database_ai_sql.go`**

- 对话框：需求输入 + 上下文摘要（当前数据库/表/字段，取自 `structureFieldRows`，最多 60 字段）
  + “生成”按钮；无可用模型时禁用并提示去设置。
- `generateDatabaseSQL()`：`state.aiModel()` + `state.aiProvider()`，
  `llm.Provider.Stream(ctx, llm.Request{Model, System, Messages: []llm.Message{{Role: llm.RoleUser, Text: prompt}}, MaxTokens: 1024})`；
  收集 `EventText`，`EventDone` 后剥离 ```sql 围栏，`setQuery` 写入编辑器并切查询页；
  取消/错误在对话框内显示。**只写编辑器，不执行**。
- 入口：查询页工具条“AI 生成 SQL”。

### 7.6 验证与交付

每个 Phase 完成后依次执行（同一命令，不跳步）：

```bash
/home/dp25/.local/opt/go1.26.11/bin/gofmt -l internal/workbench internal/i18n internal/dbclient
/home/dp25/.local/opt/go1.26.11/bin/go vet -modfile=/tmp/motty-verify/go.mod ./internal/workbench ./internal/i18n ./internal/dbclient
/home/dp25/.local/opt/go1.26.11/bin/go test -modfile=/tmp/motty-verify/go.mod ./internal/workbench -run 'TestDatabase' -count=1
/home/dp25/.local/opt/go1.26.11/bin/go test -modfile=/tmp/motty-verify/go.mod ./internal/i18n ./internal/dbclient -count=1
```

- 验证 worktree 固定 CI 记录的 viva `68f33d79`，用完删除；不改共享 `../viva`。
- 布局改动追加最小尺寸用例（`headless.CheckLayout`），P4 监控页、P5 会话终止按钮、P6 三个对话框各一条。
- 每期结束更新 `pages-redesign/tasks.md` 的勾选与“已验证/未验证”。
- 实机验证：CI 出包后在 Xvfb/隔离 HOME 打开数据库窗口，仅验证界面与只读路径；
  MONITOR/PubSub、KILL、导入、AI 需真实服务与授权，未验证前如实标注。

### 7.7 风险与明确不做

- `dbclient` 流式 MONITOR/PubSub 是新增网络路径，只做只读；不做命令注入旁路，命令仍走 `tokenize`/白名单。
- 多结果集 Tabs 超过 10 条回退 Select，避免最小窗口下标签不可读。
- 结构对比/ER 只读，不生成迁移脚本；不做跨连接对比。
- AI 仅在用户点击后调用，密钥/提示不出日志；生成结果不自动执行。
- 不做整库备份、跨库传输（远期）。

### 7.8 审批

本规格覆盖 P2 收尾至 P6，共 5 组改动；批准后按 7.1→7.5 顺序实施，
每组完成后跑 7.6 的验证并更新任务清单，再进入下一组。
