# 数据库浏览器 Batch6 技术设计与分析（第 2/3/4/5 点）

> 文档角色：架构师技术设计，**只做设计与分析，不含代码实现**。
> 依据：motty 仓库真实代码（Go 原生 fork of electerm），`internal/workbench/database*.go`、`internal/dbclient/mysql.go`、`internal/i18n/database.go`、`AGENTS.md`。
> 纪律基线：`AGENTS.md` §上游去耦合与合并纪律 / §解耦落地判定与自检 / §viva 本地依赖纪律 / §验证层级。
> 引用约定：`文件:行号` 均为本次探查时的真实位置；viva（`../viva`）为只读依赖，任何方案均不改 viva。

---

## 0. 全局结论速览

| 需求点 | 一句话结论 | 是否触碰共享文件 | 是否碰 viva |
|---|---|---|---|
| 第2点 筛选后单元格预览/复制/编辑 | 预览框已存在，唯一缺陷是 `rebuildResultColumns()` 无条件清空 `previewRow`；修一处即可；复制/编辑已有 hit，接右键菜单即可 | 否（全在 `database*.go`） | 否 |
| 第3点 单元格级复制/编辑 | 复制已有实现仅缺菜单入口；编辑需给 `databaseUpdateStatement` 增加"单元格模式" | 否 | 否 |
| 第4点 保存未入库（重点） | 根因是 `executeDatabaseCommand` 在 `w.running` 时**静默 return** + 确认态被提前清空；配套的代次 `discard=nil` 会残留 `w.running` 造成连锁 | 否 | 否 |
| 第5点 tab 徽标 | 复用 `barTab.badge`，在 `database_paint_tabs.go` 提供徽标 spec，共享 painter 只加一个通用字段 + 一个分支；Color/IconStyle 已持久化，无需提升 epoch | 是（`paint.go`、`vertical_tabs.go`，均在白名单，最小适配） | 否 |

---

## 第2章 第2点技术设计：筛选态下的单元格预览、复制与编辑

### 2.1 概述

设计目标：**复用已存在的单元格预览框与检查器**，仅修复"筛选重载后选中单元格被清空、检查器 disabled"这一缺陷，并把"复制单元格 / 编辑单元格"两个动作从检查器工具栏扩展接入右键菜单。不新增预览 UI，不引入新状态字段。

### 2.2 现状与根因确认（逐点引用）

| 能力 | 真实实现 | 位置 |
|---|---|---|
| 预览状态字段 | `previewRow int`、`previewColumn int`、`previewFormatted bool` | `database_window.go:410-412` |
| 初始状态 | `previewRow: -1, previewColumn: 0` | `database_window.go:530` |
| 点击命中 | `pointer()` 遍历 `w.table.CellRect(row,column)`，命中即设 `previewRow/previewColumn`、`previewFormatted=false`、`inspectorHidden=false`、`invalidate()`；**含右键 `PointerButtonSecondary`** | `database_window.go:1651-1672`（右键判定 `:1657`） |
| 单元格取值 | `selectedPreviewCell()`（处理 `resultFromBrowser` 列映射、NULL 显示为 `NullValue`） | `database_browser_page.go:862-875` |
| 检查器 UI | `declareBrowserCellInspector()`：列名/行号/长度、JSON 格式化、复制单元格、编辑行按钮 | `database_browser_page.go:723-775` |
| 复制单元格 | `copyPreviewCell()` → `copyDatabaseText()` | `database_browser_page.go:877-884`、`database_edit.go:984-994` |
| 右键菜单 | `declareRowMenu()`：Edit（整行）/ CopyRow / CopyInsert（MySQL）/ DeleteRow，**无复制/编辑单元格项** | `database_browser_page.go:399-422` |
| 右键触发 | `PointerIn(hitDatabaseWindowRows)` 且 `PointerButtonSecondary` 时 `w.table.Select(row)` 并记录 `rowMenuAt`；注释明确"预览行列已由 pointer() 按命中单元格定位" | `database_browser_page.go:510-515` |
| 编辑粒度 | `openResultEditor()` 取 `w.table.Selected()` 整行，为**所有列**生成 `editFields` | `database_edit.go:232-269` |
| 双击编辑 | `info.Clicks>=2 && canEditResult()` → `openResultEditor()` | `database_browser_page.go:502-508` |

**根因确认 —— 筛选重载清空预览：**

`rebuildResultColumns()` 是筛选/排序/翻页/刷新后重建表格列与行的统一收尾函数，其末尾无条件执行（真实代码 `database_window.go:1053-1055`）：

```go
w.table.Select(-1)
w.previewRow, w.previewColumn = -1, 0
w.previewFormatted = false
```

筛选数据流：`applyBrowserFilter()`（`database_browser.go:460-483`）→ `browseMySQLData(true)`（`:317-429`，服务端 SQL `WHERE`）→ `w.post` 回调回写 `w.result`（`:389-427`）→ `rebuildResultColumns()`（`:424`）→ 上述清零。因此**只要触发筛选（或排序/翻页/刷新），`previewRow` 即被重置为 -1**，`selectedPreviewCell()` 返回 `false`（`database_browser_page.go:863`），检查器的复制/格式化按钮 `Disabled(!selected)`（`:747`、`:750`）全部失效，编辑行按钮因 `canEditResult()` 依赖 `w.table.Selected()>=0`（`database_edit.go:198`）同样 disabled。

这与"筛选时点击单元格出预览框"的用户诉求直接冲突：用户筛选后点击单元格本可重新命中（`pointer()` 会重置 `previewRow`），但若**筛选重载发生在点击之后**（如筛选条件延迟返回、或点击落在重载窗口内），选中态会被淹没。

### 2.3 修复点、两种候选与推荐

**唯一修复点**：`rebuildResultColumns()` 末尾（`database_window.go:1053-1055`）对预览态的处理。

| 候选 | 做法 | 优点 | 缺点 |
|---|---|---|---|
| 候选 A：筛选后保留首行选中 | 重载后 `previewRow=0, previewColumn=0`，并 `w.table.Select(0)` | 检查器立即有内容 | 伪造了用户未做过的选中；`w.table.Select(0)` 会改变编辑/复制行的目标，语义误导；空结果时仍有越界风险需额外判断 |
| **候选 B（推荐）：不无条件重置，仅在结果为空/越界时清空** | 仅当 `len(w.result.Rows)==0` 或既有 `previewRow>=len(w.result.Rows)` 时置 `previewRow=-1`；否则保留 `previewRow/previewColumn` 并做列夹紧；`previewFormatted` 保留 | 尊重用户真实选择；不制造假选中；空结果/越界仍安全；`w.table.Select(-1)` 可保留（其只影响整行编辑，与预览独立） | 需处理列数变化时的 `previewColumn` 夹紧（复用 `previewColumnIndex()` 的映射逻辑） |

**推荐候选 B**，理由：
1. 符合 `AGENTS.md` "状态与语义一致、不为假设需求引入抽象"——只修"筛选淹没选中"这一个问题，不改变编辑/复制行的目标语义。
2. `previewRow/previewColumn` 与 `w.table.Selected()` 本就是**两套独立状态**（预览由 `pointer()` 驱动、整行编辑由 `Selected()` 驱动，`database_browser_page.go:503-504` 注释已明确二者分工），候选 A 把它们耦合，会引入回归。
3. 空结果边界：`len(w.result.Rows)==0` 时置 `previewRow=-1`，与初始值一致（`database_window.go:530`），无新状态。

拟采用的关键签名（保持函数签名不变，仅改函数体尾部逻辑）：

```go
// database_window.go（现状签名不变）
func (w *databaseWindow) rebuildResultColumns() { /* ... :1053-1055 处改为条件清空 + 列夹紧 */ }
```

### 2.4 「复制单元格 / 编辑单元格」接入右键菜单

现状：两动作已有 hit ID 与 `act()` 分支，**无需新增 hit、无需新增 i18n 键**：

| 动作 | 已存在 hit ID | `act()` 分支 | i18n 文案 |
|---|---|---|---|
| 复制单元格 | `hitDatabaseWindowCopyCell`（`database_window.go:150`） | `database_window.go:1357-1358` → `copyPreviewCell()` | `CopyCell`（`i18n/database.go:165/433/685/932`） |
| 编辑行 | `hitDatabaseWindowInspectorEdit`（`database_window.go:154`） | `database_window.go:1307-1310` → `openResultEditor()` | `InspectorEdit`（`i18n/database.go:168/435/681/928`） |

改造方式（均在 `database_browser_page.go:399-422` 的 `declareRowMenu` 内）：
1. 在 `Edit`（整行）之前插入"复制单元格"菜单项：`menu.Item(m.CopyCell).Disabled(!<预览可用>).Clicked() → c.After(func(){ w.act(hitDatabaseWindowCopyCell) })`。
2. 插入"编辑单元格"菜单项（第3点新增 hit，见第3章）：`menu.Item(m.EditCell).Disabled(!w.canEditResult()) → c.After(func(){ w.act(<新 hit>) })`。
3. 关键前提：**右键命中已由 `pointer()` 完成**（`database_window.go:1655-1666` 含 `PointerButtonSecondary`；`database_browser_page.go:511` 注释佐证），因此菜单弹出时 `previewRow/previewColumn` 已指向右键单元格，`copyPreviewCell()` / 单元格编辑直接复用即可，**无需在右键分支重复命中**。
   - 需引入一个轻量只读判定（建议 `database_browser_page.go` 内私有函数）`hasPreviewCell() bool`（等价于 `_, ok := w.selectedPreviewCell(); return ok`），作为复制单元格菜单项的 `Disabled` 依据；不新增窗口状态字段。

### 2.5 改动清单（第2点）

| 文件:行号 | 改动内容 | 归属 | 白名单内 | 碰 viva |
|---|---|---|---|---|
| `database_window.go:1053-1055` | `rebuildResultColumns()` 尾部改为"仅空结果/越界时清空预览 + 列夹紧" | A 独立数据库文件 | 不适用 | 否 |
| `database_browser_page.go:399-422` | `declareRowMenu()` 增加"复制单元格""编辑单元格"两项 | A | 不适用 | 否 |
| `database_browser_page.go`（新增私有辅助） | `hasPreviewCell() bool` | A | 不适用 | 否 |
| `i18n/database.go` | 新增 `EditCell` 键（三语，供第2/3点共用）；复制项复用 `CopyCell`，无新增 | A | 不适用 | 否 |

> 说明：`database_window.go` 虽承载数据库窗口逻辑，但在 `AGENTS.md` 归属表中属 A 类"独立数据库文件"（数据库逻辑主体），不受白名单限制；白名单约束的是**上游共享文件**。

### 2.6 边界

| 边界 | 处理 |
|---|---|
| 筛选态 | 服务端 SQL `WHERE`（`database_browser.go:331-339`），预览值来自新 `w.result`，列映射走 `previewColumnIndex()`（`database_browser_page.go:840-849`） |
| 空结果 | `len(w.result.Rows)==0` → `previewRow=-1`，检查器显示 `InspectorEmpty`（`:762`） |
| Redis | `pointer()` 命中预览要求 `w.profile.Kind != dbclient.Redis`（`database_window.go:1656`），复制/编辑单元格菜单项对 Redis 不插入（Redis 有独立 `openRedisEditor`，`database_edit.go:244-249`） |
| 只读 | 编辑按钮 `Disabled(!w.canEditResult())`，`confirmWrite()` 内 `rejectReadOnlyWrite()` 二次拦截（`database_security.go:28-39`） |
| 截断值 | `ValueTruncated` 时 `canEditResult()` 返回 false（`database_edit.go:190-199`）；复制单元格不受限（复制显示值合理） |

### 2.7 为何符合去耦合纪律

所有改动落在 `database*.go` 与 `internal/i18n/database.go`；复用已有 hit / `act` 分支 / 检查器，不向共享结构体加字段，不改 viva（`CellRect` 来自 viva `base/tablecell.go:40-53`，只读消费）。

---

## 第3章 第3点技术设计：单元格级编辑与复制

### 3.1 单元格级复制

**结论：无需改复制实现，仅补菜单入口。** `copyPreviewCell()`（`database_browser_page.go:877-884`）已能读取 `selectedPreviewCell()` 并经 `copyDatabaseText()`（`database_edit.go:984-994`）写入剪贴板并 Toast。接入方式见第2.4节——右键弹出前 `pointer()` 已定位单元格，菜单项直接 `act(hitDatabaseWindowCopyCell)`。

### 3.2 单元格级编辑：`databaseUpdateStatement` 单元格模式

**现状**：`databaseUpdateStatement(table, result, row, fields)`（`database_edit.go:109-146`）要求 `len(fields)==len(result.Columns)`（`:110`），对**每个变化列**生成 `SET 列 = ?`（`:134-138`），`WHERE` 用**全部列** `<=> ?`（`:120,139`），参数由 `databaseOriginalRowArgs()`（`:91-107`）优先取 `MatchRows` 原生值、回退显示字符串。这是"整行编辑"模式。

**设计：给现有函数增加"单元格模式"，保持向后兼容。**

推荐签名变更（保持单函数、可选参数，避免为假设需求引入新抽象）：

```go
// database_edit.go（建议签名）
// column >= 0 时进入单元格模式：仅 SET fields[column] 对应的一个字段；
// WHERE 仍用全部列的原始值 <=>（安全策略不变），column < 0 时为整行模式。
func databaseUpdateStatement(
    table string, result dbclient.Result, row int, fields []databaseEditField, column int,
) (statement string, args []any, changed bool, err error)
```

- 兼容性：所有既有调用点（`database_edit.go:330` 等）传 `column=-1` 即为整行模式，行为与现状完全一致（`:110` 的字段数校验仅在整行模式下执行）。
- 单元格模式约束：`column` 必须落在 `[0,len(fields))`，且 `fields[column].column != ""`；只判断该列是否变化（复用 `:134` 的比较逻辑），仅 `SET` 该列；`WHERE` 拼接逻辑（`:120/139`）与参数（`databaseOriginalRowArgs`，`:144`）完全复用。
- 提示文案：单元格模式使用新键 `EditCellMessage`（区别于整行 `EditRowMessage`，后者 `i18n/database.go:400` 明确提示"相同显示值的行会被一起更新"）。单元格模式**仍使用全列 `<=>` WHERE**，故保留等价提示。

**为什么 WHERE 仍用全列 `<=>` 而非主键：** 当前 `Result` 元数据不含主键信息（`database.go:22-44` 的 `databaseProfile`、`:` 的 `dbclient.Result` 均无主键列标记），引入主键策略需要新增 schema 元数据查询（信息_SCHEMA / `SHOW KEYS`）与结果结构字段，超出 Batch6 范围且触碰数据层。全列 `<=>` 配合 `MatchRows` 原生值（`database_edit.go:100-102`）是已验证的安全基线（`AGENTS.md` "参数绑定、不拼接用户输入"）。主键优先列为后续增强，见第4.3⑤与"待拍板"。

### 3.3 「整行编辑」与「单元格编辑」并存的交互设计

| 入口 | 现行为 | 改造后 |
|---|---|---|
| 双击单元格 | `openResultEditor()`（整行）（`database_browser_page.go:506-507`） | **保持不变**：双击 = 整行编辑（ Electerm 习惯，避免改变肌肉记忆） |
| 右键菜单 "Edit"（`m.Edit`） | 整行 `hitDatabaseWindowEdit` | 改标签为 `m.EditRow`（新键，语义澄清），仍整行 |
| 右键菜单 "Edit cell"（新增） | 无 | 新增 hit `hitDatabaseWindowEditCell`（放 `database_hits.go`，遵循 `AGENTS.md:25`），打开**单元格编辑器**：仅一个字段（右键命中的 `previewColumn`），提交时调单元格模式 |
| 检查器 "InspectorEdit" | 整行（`database_window.go:1307-1310`） | 保持不变（标签 `Edit row` 已明确行粒度） |

**单元格编辑器实现要点**（复用现有编辑器基础设施，最小化新增状态）：
- 复用 `w.editDialog / w.editFields / w.editRow`，但新增一个轻量标记 `w.editingCell int`（默认 -1 表示整行）。这是**数据库窗口自有字段**，不碰共享结构体。
- `openCellEditor()`（新增，`database_edit.go`）：取 `w.previewRow` 与 `w.previewColumnIndex()`，仅生成一个 `databaseEditField`。
- `submitRowEditor()`（`database_edit.go:303-343`）内：若 `w.editingCell>=0`，调用 `databaseUpdateStatement(..., column=w.editingCell)`，确认文案用 `EditCellMessage`；否则走原整行分支。Redis 分支不变（单元格编辑仅 MySQL）。
- `closeRowEditor()`（`:294-301`）复位 `editingCell=-1`，保证"关闭路径幂等"（`AGENTS.md` §编码规范）。

### 3.4 改动清单（第3点）

| 文件:行号 | 改动内容 | 归属 | 白名单内 | 碰 viva |
|---|---|---|---|---|
| `database_edit.go:109-146` | `databaseUpdateStatement` 增加 `column` 参数与单元格模式 | A | 不适用 | 否 |
| `database_edit.go:232-269,303-343,294-301` | 新增 `openCellEditor()`；`submitRowEditor`/`closeRowEditor` 兼容单元格模式；新增 `editingCell` 字段（`database_window.go` 的状态区） | A | 不适用 | 否 |
| `database_hits.go`（新增 ID 块） | `hitDatabaseWindowEditCell` | A（独立 hit 文件，符合 `AGENTS.md:25`） | 不适用 | 否 |
| `database_window.go:1072-`（`act`） | 增加 `case hitDatabaseWindowEditCell → openCellEditor()` | A | 不适用 | 否 |
| `database_browser_page.go:399-422` | 右键菜单加"编辑单元格"（复用第2点"复制单元格"项） | A | 不适用 | 否 |
| `i18n/database.go` | 新增 `EditCell`、`EditCellMessage`、`EditRow`（三语同步） | A | 不适用 | 否 |

### 3.5 风险

| 风险 | 说明 | 缓解 |
|---|---|---|
| WHERE 全列 `<=>` 的"同显示值行一起更新" | 单元格模式沿用此 WHERE（`database_edit.go:139`），整行提示文案 `:400` 已承认该风险 | 单元格模式用 `EditCellMessage` 明确提示；第4.3⑤增加 `Affected` 校验 |
| 右键列映射 | `previewColumn` 是**显示列**索引，编辑需真实列索引 | 复用 `previewColumnIndex()`（`database_browser_page.go:840-849`）做映射，禁止直接用 `previewColumn` |
| MatchRows 缺失 | `ValueTruncated` 时 `MatchRows=nil`（`mysql.go:286-289`），`canEditResult` 已拒绝 | 单元格编辑沿用 `canEditResult()` 门槛 |
| 编辑器状态串扰 | 整行/单元格共用 `editFields` | `editingCell` 标记 + `closeRowEditor` 复位，且同一时刻仅一种编辑态 |

---

## 第4章 第4点根因分析与修复方案（重点）

### 4.1 现有保存链路时序图（标注可疑点 A/B/C/D/E）

```mermaid
sequenceDiagram
    autonumber
    actor U as 用户
    participant act as act(hitDatabaseWindowConfirm)<br/>database_window.go:1176-1190
    participant ew as executePendingWrite<br/>database_edit.go:408-461
    participant ecmd as executeDatabaseCommand<br/>database_window.go:928-978
    participant post as w.post 回调<br/>database_window.go:954-976
    participant cli as MySQL ExecParams<br/>mysql.go:320-339

    U->>act: 点"确认"
    Note over act: 先清状态 :1180-1181<br/>pendingQuery/pendingWrite/confirmQuery 清空
    act->>ew: executePendingWrite(*pending) :1182
    Note over ew: B: client==nil 或 只读拒绝<br/>:413-415 静默 return
    ew->>ecmd: executeWriteWithCompletion → executeDatabaseCommand :925
    Note over ecmd: A: if w.closed || w.running || w.client==nil<br/>:929-931 静默 return（写 SQL 丢弃）
    ecmd->>ecmd: commandSerial++ :938, running=true :941
    ecmd->>cli: go func → runner → ExecParams :952-953
    cli-->>post: (result, err) :954
    Note over post: C: 代次/序号不匹配 → return<br/>:955-957 discard=nil（running 残留 true）
    post->>post: running=false :958, result 写入 :960-963
    post->>post: rebuildResultColumns :971
    post->>ew: done(err) :973-975（仅 err==nil 时 ew 的 done 生效 :456-459）
    Note over ew: D: done→browseMySQLData(false) :451<br/>回写有代次检查 database_browser.go:389-391<br/>SQL 已执行但界面未刷新
    Note over ew: E: WHERE 全列 <=> :139<br/>0 行匹配且无 Affected 校验（静默"成功"）
```

可疑点定位汇总：

| 点 | 位置 | 本质 | 触发条件 |
|---|---|---|---|
| **A（最可疑）** | `database_window.go:929-931` | `w.running` 为真时写 SQL **静默丢弃**，无提示、无历史 | 确认瞬间有查询在途（如筛选/翻页/刷新，`browseMySQLData` 在 `database_browser.go:358` 设 `running=true`） |
| B | `database_edit.go:413-415`、`database_security.go:28-39` | `client==nil` / 只读拒绝静默 return | 连接刚断开 / 只读且未解锁 |
| **C** | `database_window.go:954-957`（`discard=nil`） | 代次/序号不匹配直接 return，`w.running` 停在 true（复位在 `:958`，未执行），后续写持续命中 A | 切换连接（`generation++` 于 `database_window.go:702-703`）或 `cancelCommand()`（`commandSerial++` 于 `:987-1000`） |
| D | `database_edit.go:456-459` + `database_browser.go:389-391` | SQL 成功但刷新回写被代次检查丢弃，`w.result` 不更新 | 写回调期间 generation/browseSerial 变化 |
| E | `database_edit.go:139` + `:91-107` + `mysql.go:286-289` | 全列 `<=>` WHERE 可能 0 行匹配且无 `Affected` 校验 | 显示值与原生值不一致、并发修改 |

补充事实：
- `confirmWrite()`（`database_edit.go:395-406`）只登记 `pendingWrite`，不执行 SQL；真正执行在确认按钮 `act`（`database_window.go:1176-1190`）。
- `executeDatabaseCommand` 开头 `:929` 的三条件是**无 else、无提示**的硬返回——这是 A 能"静默"丢写的直接原因。
- 写库无事务，依赖 autocommit（`mysql.go:320-339` 的 `ExecContext`）。
- 历史记录 `recordHistory` 在 `post` 回调 `:967-970`，若 A/C 发生则根本不记录——可作为区分线索。

### 4.2 根因判定：两类现象及其区分

把"保存未入库"拆成两类本质不同的故障，修复方向不同：

| 类别 | 现象 | 用户可见表现 | 机器可观测线索 |
|---|---|---|---|
| **I. SQL 根本没执行**（A/B/C） | `executeDatabaseCommand` 在 `:929` 或 `executePendingWrite` 在 `:413` 直接返回 | 无任何错误提示、数据不变、**无历史记录**、`w.resultError` 为空（因为没走到 `:961-963`） | 日志无 UPDATE；`recordDatabaseHistory` 未触发；`w.running` 残留 true（C 场景） |
| **II. 执行了但界面没刷新**（D） | SQL 成功，`done` 触发的 `browseMySQLData(false)` 回写被 `database_browser.go:390` 丢弃 | 无报错，当前界面数据不变，但**重开/刷新/重连后可见已改**；历史记录存在 | 日志有 UPDATE 且成功；`recordDatabaseHistory` 成功；`w.result` 未更新 |

**如何在现场区分**（无需改代码即可判定）：
1. 看历史记录（SQL 历史面板）是否有该 UPDATE —— 有则类别 II，无则类别 I。
2. 手动刷新当前表：若数据出现 → 类别 II（SQL 已执行）；仍不变 → 类别 I。
3. 看 `w.resultError`：类别 I 通常为空；类别 II 若刷新查询本身失败会有错误文本（`database_window.go:961-963`）。
4. 看连续保存行为：若第一次保存后**后续所有保存都失效**，强烈指向 C（残留 `running=true` 触发 A 连锁）。

**架构判定：A 是首要根因，C 是使 A 持续化的放大器，D 是独立第二类现象。** 三者必须一起修，否则"修了 A 仍会因 C 复发"。

### 4.3 修复方案（治本，符合 `AGENTS.md` 异步代次检查 / 关闭路径幂等）

#### ① `executeDatabaseCommand` 在 `w.running` 时的处理 —— 推荐"排队 + 明确拒绝非法态"

三种候选：

| 候选 | 做法 | 评价 |
|---|---|---|
| 等待 | UI 阻塞直到 `running=false` | 违反异步/不阻塞事件循环，否定 |
| 拒绝并提示 | `:929` 改 `failAction(提示)` 后 return | 最小改动，但用户意图丢失需重试，且未解决"确认态已清空" |
| **排队（推荐）** | `:929` 命中 `w.running` 时，把写命令封装入 `w.writeQueue`（绑定 generation/connection/参数），在 `running` 复位处（`:958` 及各 `done` 收尾）drain；`closed` 或 `client==nil` 仍明确拒绝并提示 | 治本：用户确认不丢；队列与驱动均在 `database_window.go`（A 类），不碰共享文件 |

推荐"排队"并论证：`AGENTS.md` §编码规范要求"异步任务必须保留代次或序号检查，关闭/切换连接后旧结果不得更新新状态"。队列项**天然携带 generation 与 commandSerial**，drain 时复用现有 `w.post` 代次检查即可保持一致；相比"拒绝并提示"，排队不牺牲用户意图。复杂度可控（一个 slice 字段 + 一个 drain 函数，均在数据库文件）。
- 队列字段 `writeQueue []queuedWrite` 加在 `database_window.go` 的数据库窗口状态区（A 类，非共享结构体）。
- `cancelCommand()`（`:987-1000`）与切换连接处（`invalidateConnectAttempt`，`:702-703`）**清空队列**并对被丢弃项提示——满足"关闭路径幂等"。
- 与②配合：即使排队，也应在确认态真正被受理后再清空。

#### ② 确认状态清空时机 —— 改为"受理后清空"

现状 `act`（`database_window.go:1179-1182`）**先清 `pendingWrite/confirmQuery` 再 `executePendingWrite`**，导致 A 发生时确认框已消失、用户无从重试。改为：
- `executePendingWrite` 返回 `bool`（是否已受理入队/执行），仅当返回 `true` 才清 `confirmQuery/pendingWrite/pendingTitle/pendingMessage`。
- 若返回 `false`（非法态），保留确认框并 `failAction` 提示，用户可重试。
- 需要 `confirmWrite` 侧签名与 `act` 分支相应调整；保持 Redis/SQL batch 分支（`:1183-1189`）行为不变。

#### ③ `w.post` 的 `discard` 回调补充复位 `w.running`

现状 `executeDatabaseCommand` 调用 `w.post(generation, update, nil)`（`database_window.go:976`，`discard=nil`），而 `post` 在代次不符时执行 `discard()`（`database_window.go:800-803`）。改为传入 discard：

```go
// 语义：仅当"本命令仍是当前命令"时才复位，避免误清新命令的 running。
discard := func() {
    if !w.closed && serial == w.commandSerial {
        w.running, w.commandCancel = false, nil
    }
}
w.post(generation, update, discard)
```

`serial` 是发起时的 `commandSerial`（`:939`），与 `cancelCommand()` 的 `commandSerial++`（`:988`）配合，保证幂等——这正是 `AGENTS.md` "异步任务代次检查 + 关闭路径幂等"的要求。同理为 `browseMySQLData` 的 `w.post`（`database_browser.go:389-427`）补 discard，防止刷新被丢弃后残留 `browseRunning=true`。

#### ④ `done` 回调增加 `Affected` 行数校验与提示

现状 MySQL runner 直接 `return client.ExecParams(ctx, statement, args...)`（`database_edit.go:454-455`），不检查 `Affected`。改为在 runner 内读取 `writeResult.Affected`：
- `Affected==0` → 返回明确错误（新键 `EditNoRowsAffected`，提示"显示值相同的行可能已被修改，请刷新后重试"），使 `done(err)` 收到 err → 进 `database_window.go:961-963` 写入 `w.resultError`，用户可见。
- `Affected>0` → 正常返回，可把Affected 数写入 `result.Notice` 用于 Toast（复用 `databaseResultCell`/Notice 展示链，不新增 UI）。
- 这样类别 II 的界面不刷新也不再"静默"——至少 `resultError` 有反馈。

#### ⑤ WHERE 主键优先 or `Affected=0` 明确报错

- **本期必做**：④ 的 `Affected==0` 明确报错，消除 E 的静默成功。
- **后续增强（列为待拍板）**：主键/唯一键优先 WHERE。需探查 schema 元数据是否已有主键信息（当前 `Result`/`databaseProfile` 无主键字段），若需新增查询则涉及数据层 `internal/dbclient`，应作为独立 issue，不混入 Batch6。

#### 修复链路 Mermaid（目标态）

```mermaid
sequenceDiagram
    autonumber
    actor U as 用户
    participant act as act(确认)
    participant ecmd as executeDatabaseCommand<br/>带 writeQueue
    participant post as w.post<br/>带 discard

    U->>act: 点"确认"
    act->>ecmd: executePendingWrite → executeDatabaseCommand
    alt w.running（查询在途）
        ecmd->>ecmd: 入队 writeQueue（绑定 generation/serial）
        ecmd-->>act: 返回 accepted=true
        act->>act: 受理后清确认态
        Note over post: running 复位 :958 → drain 队列 → 重放写命令
    else client==nil / closed / 只读
        ecmd-->>act: 返回 accepted=false + failAction 提示
        act->>act: 保留确认框，等待重试
    else 正常
        ecmd->>post: 执行 + w.post(update, discard)
    end
    post->>post: 成功：running=false → Affected 校验 → done→刷新
    post->>post: 代次不符：discard() 复位 running（幂等保护）
```

### 4.4 改动清单（第4点）

| 文件:行号 | 改动内容 | 归属 | 白名单内 | 碰 viva |
|---|---|---|---|---|
| `database_window.go:928-978` | ① `writeQueue` 排队 + 非法态明确拒绝；③ `discard` 复位 `running` | A | 不适用 | 否 |
| `database_window.go:1176-1190` | ② 确认态"受理后清空"，`executePendingWrite` 返回 bool | A | 不适用 | 否 |
| `database_window.go:702-703,987-1000` | ① 切连接/取消时清空 `writeQueue`（幂等） | A | 不适用 | 否 |
| `database_edit.go:408-461` | ② 返回受理态；④ `Affected` 校验与提示 | A | 不适用 | 否 |
| `database_browser.go:389-427` | ③ 刷新 `w.post` 补 discard，复位 `browseRunning` | A | 不适用 | 否 |
| `i18n/database.go` | 新增 `EditNoRowsAffected`、`WriteBusyRetry`（三语） | A | 不适用 | 否 |

### 4.5 验证方案（headless `go test` 层，本地放行；不写 `go build`/`make`）

严格遵循 `AGENTS.md` §验证层级：本地仅放行第 1–3 层；**不执行 `go build`、`make`、`tools/test-deb.sh`**。本设计交付的是测试设计（供实现阶段落地），不产生持久构建产物。

| 测试目标 | 层 | 方法（headless `go test`） |
|---|---|---|
| A：running 时写命令入队而非丢弃 | 定向单测 | 构造 `w.running=true`，调 `executeDatabaseCommand`，断言 `writeQueue` 长度=1、无 SQL 执行；drain 后断言执行 |
| ①队列幂等 | 定向单测 | 模拟 `cancelCommand()` / `generation++`，断言 `writeQueue` 清空且被丢弃项有提示 |
| ②确认态受理后清空 | 定向单测 | `executePendingWrite` 返回 false 时断言 `confirmQuery` 保留 |
| ③discard 复位 running 不误清新命令 | 竞态单测 | 触发代次不符的 `post`，断言旧 `running` 复位；`commandSerial` 已递增时 discard 不改 `running`；`go test -race ./internal/workbench -run TestDatabaseWrite` |
| ④Affected=0 报错 | 定向单测 | 用 fake client 返回 `Affected=0`，断言 runner 返回错误且 `w.resultError` 非空 |
| D：刷新回写代次丢弃可观测 | 定向单测 | 写成功后令 `browseSerial` 变化，断言 `w.result` 未被旧回写覆盖，`resultError`/Notice 有反馈 |
| E：`databaseUpdateStatement` 单元格模式 | 定向单测 | `column>=0` 断言 SET 仅一列、WHERE 仍全列、参数来自 `MatchRows` |
| 回归 | 回归 | `go test ./internal/workbench -run 'TestDatabase' -count=1`；`go test ./... -count=1`（第 3 层） |

> 证据口径：headless 自动化通过 ≠ 真机/真实数据库验证；最终 UI 与真实连接验收交由 CI 产物 + Xvfb（`AGENTS.md` §5/§后台虚拟屏幕验证），本次不宣称真机通过。

---

## 第5章 第5点技术实现方案：tab 徽标（配合 PM 交互意图）

### 5.1 现状（逐点引用）

| 事实 | 位置 |
|---|---|
| 数据库 tab 声明 `declareDatabaseBarTab`，`badge = ui.Slot(c).Size(20,20)` 有槽但不填绘 | `database_paint_tabs.go:34-93`（badge 槽 `:70`） |
| 数据库 tab 标题 `databaseTabTitle` | `database_tabs.go:204-211` |
| 徽标统一绘制 `paintWorkspaceTabParts`：`settings`→iconSettings；`session!=nil`→`paintTabBadge`；否则纵向回退 `iconTerminal` | `vertical_tabs.go:664-701`（badge 分支 `:694-702`） |
| 数据库 tab 未设 workspace/fileSession，`session==nil` → 纵向显示终端图标、横向不显示徽标（**问题所在**） | 同上 + `database_paint_tabs.go:50`（`barTab{id, closeID}` 未设 session） |
| 主机徽标 `paintTabBadge` → `paintHostCatalogIcon`，依据 `host.Icon` 枚举 + 品牌色 | `agent_tab.go:284-299`、`paint.go:3402-3440`、`system_badge.go` |
| `databaseProfile` 已有 `Color`/`IconStyle` 字段且已持久化，**但无表单控件、绘制未使用** | `database.go:40-41`、`database_persist.go:53-54/158/199/221` |
| `databaseKindGlyph()` 提供 "MY"/"RE" 文本字形 | `database_ui.go:260-268` |
| 图标表 `lucideIcons`：`iconDatabase=icons.MitDatabase`、`iconHosts=Server`，无类型专用品牌图标 | `paint.go:3464-3584`（`:3578`、`:3465`） |
| 共享 tab 绘制入口：`paint.go:1195-1206` 调 `state.declareDatabaseBarTab(...)`，`:1510` 调 `paintWorkspaceTabParts` | `paint.go:1195-1206,1510` |

### 5.2 实现路径：如何暴露徽标且不违反硬规则

**硬规则**（`AGENTS.md:31,45-52`）：`vertical_tabs.go`/`paint.go` 等共享文件**只调用 `database_tabs.go` 暴露的计数/激活/取窗口函数，不直接读 `state.database.*`、不写数据库文案**。因此共享 painter 里不能出现 `profile.Kind` 判断、不能读 `state.database.profiles`。

**推荐设计（方案 B：通用 badge spec 字段 + 共享分发）** —— 与 `settings` tab 模式同构（`tab.settings` 是通用字段，由 `settings_tab.go` 设置、共享 painter 分发），可论证为合规：

1. 在 `database_paint_tabs.go` 新增纯数据库函数（A 类，封装所有数据库语义）：

```go
// database_paint_tabs.go（新增）
// databaseTabBadgeSpec 返回该数据库 tab 的徽标图标与颜色。
// 默认按 Kind 映射；若 profile.Color/IconStyle 已由用户设置则覆盖。
func databaseTabBadgeSpec(profile databaseProfile) (icon gfx.Icon, color gfx.Color) { /* ... */ }
```

2. 在共享 `barTab`（`paint.go:511-536`）新增**通用可选字段**（中立命名、非数据库字段）：

```go
// paint.go:511 的 barTab 内新增（通用能力，任何 tab 可用；类比 settings）
badgeSpec *tabBadgeSpec // nil 表示沿用原 badge 绘制分支
```

其中 `tabBadgeSpec`（放 `paint.go` 或通用文件）仅含 `icon gfx.Icon`、`color gfx.Color`，无数据库语义。这是 B 类最小适配点：**一个结构体字段 + painter 一个分支**。

3. `declareDatabaseBarTab`（`database_paint_tabs.go:50,70`）填充：
```go
entry.badgeSpec = &spec // spec := databaseTabBadgeSpec(window.profile)
```

4. `paintWorkspaceTabParts`（`vertical_tabs.go:694-702`）badge 分支最前面加一个分支：
```go
if tab.badgeSpec != nil {
    paintIcon(canvas, tab.badgeSpec.icon, badge, tab.badgeSpec.color) // 或 canvas.DrawIcon 依现有 API
} else if tab.settings { /* 原逻辑不变 */ }
else if session != nil { /* 原逻辑不变 */ }
else if state.tabOrientation == tabsVertical { /* 原逻辑不变 */ }
```

**合规论证**：共享文件只持有"要画什么图标/颜色"的中立数据并做一次分支分发，不出现 `state.database.` / `messages.Database` / `Kind` 判断 / 数据库文案；所有数据库语义（Kind→图标、Color/IconStyle 解析）都在 `database_paint_tabs.go`。满足 `AGENTS.md:24` "只做一个 switch 分支/一次方法调用"与硬规则 4"共享文件只出现函数调用，不出现字段路径"。

**备选方案 A（"在 `declareDatabaseBarTab` 里直接把 badge slot 填绘、完全不改共享 painter"）**——team-lead 提示的方向之一。经探查存在一障碍：`paintWorkspaceTabParts:700-701` 在纵向、无 session 时会往 `badge.Rect()` 画 `iconTerminal`，若在声明阶段填绘数据库图标会与之重叠。该方案需额外验证"不设 badge slot 时 `badge.Rect()` 为空、DrawIcon 为空操作"或让数据库 tab 伪装 session，前者依赖 viva 空矩形行为（只读依赖，需 headless 验证），后者破坏语义。故**不推荐**，列为备选并需 headless 验证后才可行。

### 5.3 默认按 Kind 映射 + 用户自定义（Color/IconStyle 活化）

**默认映射（无需 i18n 键，复用 `KindMySQL`/`KindRedis`）**：

| Kind | 图标 | 颜色 |
|---|---|---|
| MySQL / MariaDB | `lucideIcons[iconDatabase]`（`MitDatabase`，`paint.go:3578`） | `state.pal.accent`（或按 host 品牌色策略） |
| Redis | 可复用 `databaseKindGlyph()` 的 "RE" 文本字形（`database_ui.go:260-268`）或同一 `iconDatabase` | 同上；如需专属品牌色，需新增受控 token（见待拍板） |

**用户自定义（活化已存在的 `Color`/`IconStyle`）**：
- `databaseProfile.Color`/`IconStyle` 已持久化（`database_persist.go:53-54/158/199/221`），但**表单无控件**（`database_ui.go` 表单区 `:290-464` 无相关字段）。需在数据库 profile 表单（`database_ui.go` + 草稿结构 `database_profile_draft.go`）增加两个控件：
  - 颜色选择：`IconStyle` 预设值（如 `auto`/`mysql`/`redis`/`database`）+ `Color` 预设 token（避免任意 CSS 颜色解析，符合 `AGENTS.md` 安全与最小改动）。
  - 新增 hit ID（放 `database_hits.go`）：`hitDatabaseColor`、`hitDatabaseIconStyle`。
- 解析函数 `databaseTabBadgeSpec` 内：`IconStyle` 映射到现有 `lucideIcons` 图标；`Color` 映射到受控 `gfx.Color`（token 表），非法/空值回退默认映射。
- i18n 新增键（**仅 `i18n/database.go`**，三语同步 `en/zh-CN/zh-TW`）：`TabIcon`, `TabColor`, `TabIconAuto`, `TabIconStyleHint`, `TabColorHint`。

### 5.4 改动清单（第5点）

| 文件:行号 | 改动内容 | 归属 | 白名单内 | 碰 viva |
|---|---|---|---|---|
| `database_paint_tabs.go:34-93` | 新增 `databaseTabBadgeSpec()`；`declareDatabaseBarTab` 填充 `badgeSpec` | A | 不适用 | 否 |
| `database_tabs.go`（可选） | 若需按窗口取 spec，可在此加 `state.databaseTabBadgeSpecFor(window)` 入口供共享调用（A 类暴露函数） | A | 不适用 | 否 |
| `paint.go:511-536`（`barTab`） | 新增通用字段 `badgeSpec *tabBadgeSpec`（**仅字段，不写数据库逻辑**） | B 最小适配 | **是**（白名单：仅绘制分发入口） | 否 |
| `vertical_tabs.go:694-702` | badge 分支加一处 `if tab.badgeSpec != nil`（**仅一次分支调用**） | B 最小适配 | **是**（白名单：仅分发） | 否 |
| `database_ui.go` + `database_profile_draft.go` | 表单新增 Color/IconStyle 控件（用户自定义方案） | A | 不适用 | 否 |
| `database_hits.go` | 新增 `hitDatabaseColor`、`hitDatabaseIconStyle` | A（独立 hit 文件） | 不适用 | 否 |
| `i18n/database.go` | 新增 `TabIcon/TabColor/TabIconAuto/TabIconStyleHint/TabColorHint`（三语） | A | 不适用 | 否 |

### 5.5 风险与 epoch 确认

| 风险 | 说明 | 缓解 |
|---|---|---|
| 共享结构体加字段 | `badgeSpec` 是通用中立字段（类比 `settings`），非数据库字段；但需严格只在 painter 加一个分支，防止滑向 C 类（共享文件承载数据库逻辑） | 合上游前执行 `AGENTS.md:30,61` 自检：`git diff ... \| grep -v database` 应只列白名单文件；确认 `vertical_tabs.go`/`paint.go` 无 `state.database.` |
| epoch（**确认无需提升**） | `Color`/`IconStyle` 字段**已存在**于持久化结构（`database_persist.go:53-54`）且已在 158/199/221 读写/比较；本方案只是"活化使用 + 加表单控件"，**不新增字段、不改数组结构、不改序列化格式** | 依 `AGENTS.md:15,52` "新增可兼容字段不得随意提升 epoch"——本方案连新字段都没有，**无需提升 epoch**（当前为 31，系此前 P5a 切片已提升，见 `database_p5a_test.go:24`；本批未触碰 `persist_records.go`/`database_persist.go`，QA 复核确认无提升）；旧 writer/reader 兼容性不变 |
| 空矩形行为（备选方案 A） | 依赖 viva `DrawIcon` 对空 `ui.Box` 的行为 | 不采用备选方案 A；若被迫采用，需 headless 验证，不臆测 |
| 表单控件遗漏语言 | 新键须三语同步 | 只在 `i18n/database.go` 的 en/zh-CN/zh-TW 三处同时加，遵守 `AGENTS.md:17` |

---

## 结尾：跨点共性与约束核对

### A. 新增 hit ID 汇总（均放 `database_hits.go`，符合 `AGENTS.md:25`）

| hit ID | 用途 | 点 |
|---|---|---|
| `hitDatabaseWindowEditCell` | 右键"编辑单元格" | 第2/3点 |
| `hitDatabaseColor`、`hitDatabaseIconStyle` | tab 徽标自定义控件 | 第5点 |
| 复用 `hitDatabaseWindowCopyCell`、`hitDatabaseWindowInspectorEdit` | 复制/编辑（已存在于 `database_window.go:150/154`） | 第2/3点 |

> 注：`database_window.go` 内已有的 `databaseWindowHits` 声明属历史数据库 hit；新增数据库 hit 遵循 `AGENTS.md:25` 收敛到 `database_hits.go`，不混入上游 `chrome_test.go` 归属集合。

### B. 新增 i18n 键汇总（全部仅 `internal/i18n/database.go`，三语同步）

| 键 | 用途 | 点 |
|---|---|---|
| `EditCell` | 右键"编辑单元格"标签 | 第2/3点 |
| `EditCellMessage` | 单元格编辑确认文案（保留"同显示值一起更新"提示） | 第3点 |
| `EditRow` | 右键整行编辑标签（澄清粒度） | 第3点 |
| `EditNoRowsAffected`、`WriteBusyRetry` | 0 行匹配 / 在途拒绝提示 | 第4点 |
| `TabIcon`、`TabColor`、`TabIconAuto`、`TabIconStyleHint`、`TabColorHint` | 徽标自定义表单 | 第5点 |

复用不新增：`CopyCell`/`CellCopied`/`CellCopyFailed`、`InspectorEdit`、`EditRowMessage`、`EditUnchanged`（`i18n/database.go:165/168/400/433/435/685`）。

### C. 共享文件触碰点核对

| 共享文件 | 触碰内容 | 是否白名单 | 归属类别 |
|---|---|---|---|
| `paint.go` | `barTab` 新增通用 `badgeSpec` 字段（仅字段） | 是（`AGENTS.md:31` 绘制分发入口） | B 最小适配 |
| `vertical_tabs.go` | `paintWorkspaceTabParts` badge 分支加一次 `if tab.badgeSpec != nil` | 是（标签/绘制共享文件，仅分发） | B 最小适配 |

第2/3/4点**零共享文件触碰**，全部在 `database*.go` 与 `i18n/database.go`。任何方案**不改 `../viva`**（`CellRect`、`lucideIcons`、`icons.*` 均只读消费）。

合上游自检（`AGENTS.md:54-62`）需在实现后执行，期望：`grep 'state\.database\.\|messages\.Database' vertical_tabs.go paint.go` 无输出；`git diff --name-only $(git merge-base HEAD upstream/main) HEAD -- internal/workbench | grep -v database` 只列白名单文件。

### D. 待用户拍板的技术点

| # | 决策点 | 架构师倾向 | 影响 |
|---|---|---|---|
| 1 | 第4点①：`w.running` 时"排队" vs "拒绝并提示" | **排队**（治本、不丢用户意图，复杂度可控） | 决定 A 的用户体验与实现量 |
| 2 | 第4点⑤：本期是否做主键优先 WHERE | **本期不做**，仅做 `Affected=0` 报错；主键策略另立 issue | 涉及数据层 `internal/dbclient` 与元数据，范围较大 |
| 3 | 第2点根因修复：候选 A（保留首行选中）vs 候选 B（不无条件重置） | **候选 B** | 决定预览/编辑目标语义 |
| 4 | 第3点交互：双击 = 整行编辑 vs 双击 = 单元格编辑 | **双击保持整行**（Electerm 习惯），单元格编辑走右键 | 影响肌肉记忆与交互一致性 |
| 5 | 第5点实现：方案 B（通用 badgeSpec 字段 + 共享分发）vs 方案 A（仅声明阶段填绘） | **方案 B**（与 settings tab 同构、可论证合规） | 决定是否触碰 `paint.go`/`vertical_tabs.go` 白名单文件 |
| 6 | 第5点范围：默认 Kind 映射是否本期就做用户自定义（Color/IconStyle 表单） | **默认映射必做；自定义依 PM 交互意图决定**，字段无需提升 epoch | 决定表单控件与 i18n 键范围 |

> 与上游（PM）接口：第5点交互意图（徽标默认显示形态、自定义控件是否本期交付）以 PM 第1点决策/第5点交互稿为准；本设计已给出两种范围的技术路径，待 PM 意图确认后收敛。
