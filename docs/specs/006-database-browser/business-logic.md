# 数据库浏览器 · 业务逻辑（Business Logic）

> 分册 4/5。状态：执行基线 v3，2026-11-29。
> 描述状态、查询构造、结果投影、配置持久化、安全与并发纪律。

## 1. 状态分组

| 组 | 关键字段 | 说明 |
| --- | --- | --- |
| 生命周期 | `client/connecting/connectError/generation/closed/ctx/cancel` | 连接、关闭、重连 |
| 防陈旧 | `generation/commandSerial/schemaSerial/browseSerial` | 所有异步回调的落地条件 |
| Schema | `schemaRows/schemaDatabases/schemaTables/schemaExpanded/schemaLoaded/schemaLoading/schemaPending` | 库/表树与懒加载队列 |
| 原始数据 | `result/resultColumns/resultError/resultTotal` | 数据库顺序的中性结果 |
| 显示投影 | `resultView/displayColumns/columnIndexes/columns/rows` | 隐藏、列序、宽度和预览映射 |
| 条件 | `filterMode/filterText/filterConditions/filterApplied` | 快速筛选与逐列条件互斥 |
| 排序 | `sorts/appliedSorts` | 草稿与已应用分离；最多三条已知列排序 |
| 分页 | `pagination` | 页码与每页行数 |
| 预览 | `previewRow/previewColumn` | 预览始终使用原始列索引 |
| 结构 | `structureView/structureRows/structureColumns/structureIndexes/structureText/*Error` | 字段、索引、DDL 独立状态 |
| 编辑器 | `editDialog/editRow/editFields/redisEditor` | 行与 Redis 类型化编辑 |
| Redis | `redisCursor/schemaMode/schemaKind/schemaDatabase` | 扫描与键查看 |
| 连接安全 | `databaseProfile.ReadOnly/ProductionProtection` | 持久化可选配置，均默认 false |
| 临时解锁 | `databaseWindow.readOnlyUntil/unlockDialog/unlockChoice` | 仅当前标签；1/5 分钟；重连和关闭清零 |

## 2. 异步投递与取消

- 所有 goroutine 结果通过 `w.post(generation, update, discard)` 投递。
- 回调必须同时检查 `closed`、`generation` 和对应 `serial`。
- 取消通过 `context.WithCancel(w.ctx)` 与 `commandCancel`；关闭路径幂等。
- 绘制函数只声明界面和投递用户动作，不启动连接、查询、文件读写或持久化。
- schema 加载使用队列，不用“加载中直接返回”丢弃用户请求。
- 浏览请求可替换；SQL、结构和编辑器写入与浏览互斥，除非明确允许浏览刷新。
- 列视角保存使用宿主现有配置保存路径；UI 动作投递后再保存，不得在 goroutine 中写配置。

## 3. Schema 加载

```text
loadBrowserSchema("") → SHOW DATABASES [+ SHOW TABLES FROM 当前库]
loadBrowserSchema(db) → SHOW TABLES FROM <db>
```

- 默认库优先级：`browseDatabase` > `profile.Database`。
- `SHOW DATABASES` 与 `SHOW TABLES` 的错误独立记录。
- 当前请求完成后消费 `schemaPending`；已加载库的重复请求跳过。
- 数据库名和表名通过 `quoteMySQLIdentifier` 引用。
- P1a/P4 元数据按服务器能力建模；版本不支持某列时可降级查询，读取失败必须显示错误，不能把失败当作“无对象”。
- P4 增加视图、过程、函数、触发器等对象时，对象类型进入独立枚举，不复用表分支。
- 对象树请求使用 generation、目标节点所有权和 single-flight；切换表、关闭或取消后，旧节点回调不得落地。

## 4. 条件模型与 WHERE 构造

### 4.1 条件结构

```go
type databaseFilterCondition struct {
    enabled  bool
    column   string
    operator string
    value    string
    joiner   string // AND / OR；第一条忽略
}
```

约束：

- 条件最多 20 条；字段只能来自当前 `resultColumns`。
- 所有启用条件必须字段、操作符合法；除 NULL 判断外允许空字符串作为显式值，数值比较必须为有限数值。
- 第一条条件的 joiner 固定无意义；界面新增第二条时才显示 AND/OR。
- 表达式按条件顺序构造，并使用括号明确组合，例如：
  ```sql
  WHERE ((`status` = <value> AND `name` LIKE <pattern>) OR `created_at` >= <value>)
  ```
- 全部禁用或条件列表为空时，WHERE 为空。
- 快速筛选与逐列条件通过 `filterMode` 互斥；应用一种模式前清除另一种已应用状态。

### 4.2 安全值表达式

读取条件使用“参数绑定或安全编码”。P1c 采用与现有快速筛选一致的安全编码路径，避免把运行时参数隐式写入现有 SQL 历史：

- 字符串统一转换为 UTF-8 字节，再生成：
  ```sql
  CONVERT(0x<hex> USING utf8mb4)
  ```
- 文本比较使用 `CAST(<quoted column> AS CHAR)`，避免把数字列隐式转成错误类型。
- `contains` / `not contains` 使用 `LIKE` / `NOT LIKE`，模式前缀和后缀固定添加；用户值中的 `%` 与 `_` 使用 `ESCAPE '!'` 并先转义 `!`、`%`、`_`。
- `starts with` / `ends with` 使用对应固定模式，同样处理通配符。
- 数值运算符 `>、>=、<、<=` 使用可解析的有限数值；解析失败不生成 SQL，并在界面提示。
- 日期/时间比较在 P1c 仍按有限数值校验，不生成 SQL；日期只支持等值和文本匹配，不声称具备数据库时区或类型语义。类型元数据增强后可在后续切片支持日期参数。
- NULL 判断只生成 `IS NULL` / `IS NOT NULL`，不生成值表达式。

### 4.3 操作符映射

| 界面操作符 | SQL 语义 |
| --- | --- |
| `=` | `CAST(col AS CHAR) = <safe text>` |
| `!=` | `CAST(col AS CHAR) != <safe text>`；SQL NULL 不匹配 |
| `contains` | `CAST(col AS CHAR) LIKE CONCAT('%', <escaped text>, '%') ESCAPE '!'` |
| `not contains` | `NOT (...)`；SQL NULL 不匹配 |
| `starts with` | `LIKE CONCAT(<escaped text>, '%') ESCAPE '!'` |
| `ends with` | `LIKE CONCAT('%', <escaped text>) ESCAPE '!'` |
| `>、>=、<、<=` | 与安全数值比较；列表达式由数据库转换 |
| `IS NULL` | `col IS NULL` |
| `IS NOT NULL` | `col IS NOT NULL` |

### 4.4 快速筛选

快速筛选继续作为独立模式：

```sql
WHERE CONCAT_WS(' ', `col1`, `col2`, ...)
LIKE CONCAT('%', CONVERT(0x<hex> USING utf8mb4), '%')
```

- 只使用当前已知列；空列名跳过。
- 保留现有子串语义，不增加通配符转义，避免改变用户已依赖行为。
- 原始筛选文本不直接进入 SQL。

## 5. 排序模型

```go
type databaseSortSpec struct {
    column     string
    descending bool
}
```

- 最多三条，按列名去重。
- 只接受当前结果中存在的非空列名；未知列被清理，不生成 ORDER BY。
- 顺序即数组顺序：
  ```sql
  ORDER BY `col1` DESC, `col2` ASC
  ```
- 点击列头：
  - 未排序列追加为 ASC；最多三条时拒绝新增并提示。
  - 已排序列按 ASC → DESC → 移除循环。
  - 多列排序不使用 Viva 的单列排序状态作为真相。
- 切换表清空排序；刷新和写操作后保持排序。

## 6. 列视角与投影

### 6.1 真相与投影

- `w.resultColumns` 始终等于数据库返回的原始列顺序。
- `w.result` 的行、NULL 位图和原生值始终保持原始索引。
- `w.resultView` 保存当前表的显示顺序、显隐、宽度和冻结状态。
- `w.displayColumns` 是原始列名的投影；`w.columnIndexes` 将显示列映射回原始列。
- `w.rows` 只从 `displayColumns` 读取，不修改 `w.result.Rows`。
- 预览和行/结果集 TSV 通过 `columnIndexes[displayColumn]` 读取原始单元格。
- 编辑、删除、新增和 INSERT 复制直接使用 `resultColumns` 与原始行，不使用显示列顺序。

### 6.2 投影规则

1. 视角中存在且结果存在的列按视角顺序显示。
2. 结果中新出现的列按原始顺序追加。
3. 结果中消失的列从视角移除，但原始结果不改变。
4. 隐藏列不进入 `displayColumns`，也不进入行 TSV/结果集 TSV。
5. 不允许隐藏全部列；面板中取消最后一个隐藏动作。
6. 冻结列必须位于可见列前缀；隐藏或移动冻结列后重新计算冻结数量。
7. 复制 INSERT 始终使用全部原始列，不受隐藏或列序影响。

### 6.3 列宽与格式

- 列宽范围 80–360；`0` 表示根据当前已加载内容自动计算。
- 自动宽度只使用当前页可见内容，并有最小/最大上限；不得读取整表。
- 数字格式：原值 / 千分位；日期格式：原值 / ISO-8601。
- P1c 没有完整字段类型元数据，格式只改变显示文本，不改变排序、筛选、编辑或复制原值。
- 无法解析的数字或日期回退到原值，不显示错误。
- NULL 始终显示本地化 `NULL`，不被格式化。

### 6.4 持久化

```go
type savedDatabaseColumnView struct {
    ProfileID string
    Database  string
    Table     string
    Columns   []savedDatabaseColumn
    NumberFormat string
    DateFormat   string
    UpdatedAt int64
}
```

- 状态文件新增可选 `database_column_views` 字段；不改变 `stateFileVersion`、`hostCatalogSchemaVersion` 或 shortcut 版本。
- 每个连接最多 200 个视角，按 `UpdatedAt` 淘汰；每个视角最多 500 列。
- 校验 profile 引用、库表名长度、重复列、宽度范围、格式枚举和更新时间；无效项跳过。
- 删除连接时删除其视角。
- 只保存视角，不保存筛选值、结果值、SQL、密码或完整连接凭据。
- 同步遵循现有状态同步边界；本地新增字段不得导致旧版本无法读取。

## 7. 数据浏览查询

### 7.1 计数与分页

```sql
SELECT COUNT(*) FROM <quoted db>.<quoted table> [WHERE ...]
SELECT * FROM <quoted db>.<quoted table> [WHERE ...] [ORDER ...]
LIMIT <pageSize+1> OFFSET <offset>
```

- COUNT 与 SELECT 必须使用同一个已应用条件和同一个排序列集合。
- 总数来自 COUNT，不来自当前页行数。
- `offset = max(page-1, 0) * pageSize`。
- `LIMIT pageSize+1` 仅用于探测后续页；多出的行被截掉，不向用户展示为当前页数据。
- 总数变化后页码 clamp 到 `[1, max(pages,1)]`。
- COUNT 失败时不执行 SELECT；SELECT 失败时保留错误，不把旧结果显示为新结果。

### 7.2 请求快照

`browseMySQLData(recordHistory bool)` 在 goroutine 启动前快照：

- 数据库、表、页码、每页行数。
- 最近一次成功结果的原始列。
- 已应用条件或快速筛选。
- 组合排序。
- `recordHistory`。

回调落地时重新校验代次与 `browseSerial`，再更新结果、总数、页码和显示投影。

### 7.3 结果渲染

- `result` 保存数据库中性结果；`resultColumns` 是原始列。
- `rebuildResultColumns()` 只负责显示投影、列宽和选择/预览重置，不修改原始结果。
- 结构页使用独立行和表格状态，绝不调用数据页的 `rebuildResultColumns()`。
- 结果刷新后清空失效排序、重新挂载视角并保留筛选/分页上下文。

## 8. MySQL 行编辑、新增与删除

### 8.1 更新与删除

- 编辑使用全部原列 `<=> ?` 作为乐观并发 WHERE，只把实际变化字段放入 SET。
- 编辑器直接按原始 `resultColumns` 生成字段；预览通过显示列反向映射定位原始列。
- 双击行通过表格行点击和点击次数识别；先在绘制结束时打开编辑器。
- 结果值被截断、列名重复/为空或原值缺失时禁止编辑/删除。
- 删除必须二次确认并报告实际 affected 数量。

### 8.2 新增行

- 空表的 `SELECT *` 仍返回列元数据，因此可使用 `resultColumns` 生成表单。
- 每列三态：`default`、`value`、`null`。
- `default` 从 INSERT 省略；`value` 写入编辑框内容，包括空字符串；`null` 写入 SQL NULL。
- 全部列省略时使用 `INSERT INTO <table> () VALUES ()`。
- 所有写值经 `ExecParams` 绑定，并在执行前二次确认。

### 8.3 写后刷新

- 写操作保存原筛选、排序、页码和视角；`executeWith` 完成状态、列和界面更新后再触发刷新。
- 自动刷新调用 `browseMySQLData(false)`；普通浏览调用 `browseMySQLData(true)`。
- 写失败不刷新；旧 `generation/browseSerial/commandSerial` 回调不覆盖新状态。

## 9. 复制、导入与导出

### 9.1 复制

- 复制单元格：当前预览原始值。
- 复制行：当前选中行的可见列 TSV，不含表头。
- 复制结果集：当前已加载结果的可见列 TSV，含表头。
- 复制 INSERT：当前库表的全部原始列，不受列视角影响。
- TSV 不输出末尾换行；NULL 为空字段；TAB、CR、LF 分别替换为空格；阻断电子表格公式前缀。
- 复制 INSERT 优先使用原生值；普通文本使用 `CONVERT(0x<hex> USING utf8mb4)`，二进制使用 `X'<hex>'`。
- 截断结果、缺失原值、重复列名、空列名、非有限浮点数和不支持类型拒绝复制 INSERT。

### 9.2 导入导出

- P1b：CSV/JSON 导入，4 MiB、1000 行、64 列、单字段 64 KiB；值参数绑定。
- P4a 文件导出：仅当前已加载结果，不是整个表；提供 CSV/JSON/JSONL，以及 MySQL 当前表上下文的 SQL。所有格式在打开保存框前拒绝 `ValueTruncated` 和非法行宽。
- CSV 的 NULL 与空字符串都写空字段，成功后明确提示不可区分；JSON 使用可选同维度 `nulls` 矩阵，JSONL 每行使用自描述 `columns/row` 且 NULL 写 JSON `null`。旧 JSON 无 `nulls` 时保持非 NULL 兼容读取，非法矩阵拒绝导入。
- SQL 文件只生成可审阅 INSERT，不执行；优先原生值，文本使用 UTF-8 十六进制转换，二进制使用十六进制字面量，NULL 写 `NULL`。空/重复列名、缺失原值、非有限浮点和不支持类型拒绝导出；最多 10000 行/16 MiB，超限整体失败且不创建文件。
- P4b：CSV/TSV/JSON/JSONL 统一进入列映射与预览；支持跳过源列、重排目标列和选择当前表已加载字段，至少映射一列且目标列不得重复。目标字段只来自当前结果的原始 `resultColumns`，不发起隐藏元数据查询，也不接受自由输入列名。
- TSV 使用 TAB 分隔与 CSV 引号规则；CSV/TSV 空字段继续写入 SQL NULL，JSON/JSONL 的 `null` 写入 SQL NULL，对象记录缺失字段也写入 NULL。JSONL 支持普通对象和 P4a 的自描述 `columns/row` 记录；自描述记录按首次出现顺序建立源列并补齐缺失列，重复源列名拒绝。
- 导入解析继续限制为 4 MiB、1000 行、64 列、单字段 64 KiB；超限、空文件、行宽错误、未知扩展名和非法 NULL 矩阵整体拒绝，不静默截断。
- 映射预览最多显示 5 行；超长值仅截断展示，不修改待写入值。预览、确认和执行都使用同一份不可变导入快照。
- 打开文件选择器时记录连接 `generation`、库、表和原始目标列；提交映射、创建写确认和实际执行前分别复核。切换表、运行新查询、重连或关闭标签后，旧导入快照失效且不得发送 INSERT。
- P4b 只生成一条参数化批量 INSERT，不实现 upsert、逐批 Append、进度、部分提交或回滚承诺；数据库引擎的事务与原子性行为不被界面描述为应用层保证。
- P4c–P4e：逐批 Append、进度/取消、部分失败与 upsert、流式全表导出和数据库对象能力继续作为独立切片实现，不静默截断。
- 导入预览、映射和目标列加载各自保留代次；目标表变化后旧预览不得执行。
- Append 默认逐批提交；取消只停止后续批次，不承诺回滚已提交数据。部分失败逐项报告，不得把“取消”显示成“已回滚”。
- 覆盖/重建必须先预览并二次确认；如采用备份表，全部成功后才清理，失败保留可恢复备份。
- 流式导出、SQL 文件和扫描必须设置字节、行数、时间与迭代预算；达到上限时明确报告“部分结果”并允许取消。

## 10. 结构化表结构（已实现）

### 10.1 查询

```sql
SHOW FULL COLUMNS FROM <quoted db>.<quoted table>
SHOW INDEX FROM <quoted db>.<quoted table>
SHOW CREATE TABLE <quoted db>.<quoted table>
```

- 三次查询在同一受取消上下文中顺序执行。
- 任一步失败不终止其他只读查询；错误按字段、索引、DDL 分开保存。
- `commandSerial/generation` 校验通过后才更新界面。

### 10.2 字段与索引映射

`SHOW FULL COLUMNS` 映射为：Field、Type、Null、Key、Default、Extra、Comment。默认值为 SQL NULL 时显示本地化 `NULL`。

`SHOW INDEX` 按 `Key_name` 聚合：名称、唯一、按 `Seq_in_index` 排列的列、类型、注释。字段表和索引表只读。

### 10.3 数据页隔离

- 结构加载前后不修改 `result/resultColumns/resultError/resultTotal`。
- 不修改数据页条件、排序、分页、视角、表格选择或预览。
- 切换表时结构随表上下文清空。

## 11. Redis

### 11.1 扫描与键树（P2b 已实现）

```text
SCAN <cursor> [MATCH <pattern>] COUNT 200
```

- MATCH 和键名通过 Redis 协议参数传递；界面语句使用安全引号编码，不直接拼接原始 RESP。
- 一个逻辑页最多执行 20 次 SCAN，累计最多 200 行，整个逻辑页超时 5 秒。COUNT 只是服务器 hint，稀疏匹配不会无限循环。
- `redisCursor == "0"` 表示本次逻辑扫描结束；非零且 `Truncated=true` 表示还有游标或预算未完成。
- SCAN 不保证完整快照，可能重复或遗漏；上一页从保存的进入游标重新扫描，不承诺恢复扫描时的旧内容。
- 游标历史保存每页实际请求的进入游标。上一页后若存在前进记录，下一页恢复该记录；新分支截断旧前进记录。失败导航不提交历史。
- 键树当前为 Keyspace → 完整键名两层结构，跨页去重、按名称排序，最多保留 2000 个键；达到上限后显示部分结果并停止继续扩充树。按冒号前缀自动分组仍在后续范围。

### 11.2 状态、取消与旧响应

```go
type databaseRedisBrowser struct {
    pattern, selected, error, form, formError string
    draftPattern, jump, formKey, formValue, formTTL text.Editor
    cursors []string
    page int
    keys []string
    seen map[string]bool
    truncated bool
}
```

- 键空间浏览状态与 HSCAN/SSCAN 等类型化编辑器游标分离，互不覆盖。
- 扫描运行期间再次刷新或应用 MATCH 会取消旧逻辑页并启动新请求；非扫描命令运行期间拒绝启动键空间扫描。
- 所有结果通过宿主事件循环提交，并检查连接代次与 `commandSerial`；取消、重连或关闭后的旧成功/失败均不更新新状态。
- 空 keyspace 是合法成功；截断回复、缺失游标和畸形行视为失败，不静默接受。
- 查看键后保留 `selected`，供重命名和 TTL 操作使用；键消失由后续 TYPE/TTL 或写入结果显示。

### 11.3 键管理写入

| 操作 | 命令 | 冲突与成功语义 |
| --- | --- | --- |
| 新增字符串 | `SET key value NX [EX seconds]` | 目标存在返回 affected=0 并报错，不覆盖。 |
| 重命名 | `RENAMENX old new` | 目标存在或源键不存在返回 affected=0 并报错。 |
| 设置 TTL | `EXPIRE key seconds` | seconds 必须为非负整数；0 转为 PERSIST；键不存在报错。 |
| 清除 TTL | `PERSIST key` | affected=0 按成功无操作处理；当前不区分已持久化与键不存在，成功后刷新展示实际状态。 |

- 键名和字符串值保留首尾空白，只有空键名被拒绝；TTL 输入才裁剪空白并校验整数。
- 新增表单默认 TTL 为 0；重命名和 TTL 表单使用当前选中键，切换表单清空旧值。
- 所有写入复用现有二次确认、只读执行层拒绝和生产保护；确认取消不执行。
- 仅写入成功后从游标 0 刷新键空间；失败保留错误和当前树，不用刷新结果覆盖失败原因。

### 11.4 类型化编辑

- 先 `TYPE`/`TTL`，再按 string/hash/set/list/zset 加载。
- 字符串更新使用 Lua 保留剩余 TTL，并拒绝键不存在或类型改变。
- 字段、成员、分数和键名通过 Redis 协议参数传递，不手工拼接 RESP。
- 写操作统一二次确认，删除报告实际 affected 数量。
- 键管理已覆盖新增、RENAMENX、TTL 设置/清除；Stream 先只读。

## 12. SQL 与破坏性命令

- MySQL 命令由 tokenizer 识别破坏性语句；识别为可能修改数据时先确认。
- 确认框显示完整待执行语句；确认前不执行。
- 参数化写入与普通 SQL 使用不同入口，但共享取消、序号和错误展示。
- 历史记录成功/失败；收藏按连接和类型隔离。
- P3 多语句执行使用选区优先、统一 execution ID、批次进度和取消 token；默认遇错停止，不能把部分结果当作整批成功。
- SQL 文本格式化上限为 64 KiB；补全候选最多 50 条、浮层最多显示 8 条。补全在窗口线程从已加载快照同步生成，不使用隐藏查询或异步 debounce；文本、caret 和 schema generation 组成版本快照，旧候选在接受前重新校验。
- 历史有界并记录终态；SQL 保存使用独立实体和文件夹，不复用运行历史。密码、完整凭据和结果数据不进入保存内容。
- P1e 只读连接保护在执行层拒绝可识别写入，不只依赖按钮禁用。

### 12.1 P3a 已保存查询与资料管理

- 已保存查询沿用旧收藏的兼容持久化入口，但记录身份改为独立 ID；不再以 SQL 哈希作为唯一身份，因此同一 SQL 可以有多个命名副本。
- 查询新增 `FolderID/UpdatedAt`，文件夹按连接与协议隔离。旧记录缺少这两个字段时仍可读取，分别归入根目录并保留零更新时间。
- 全局上限为 200 个查询、50 个文件夹；所有查询、文件夹、历史和旧收藏合计受 768 KiB 限制。超限操作失败并保留原数据。
- 运行历史新增导致超限时只清理历史，不淘汰已保存查询或文件夹；恢复状态时拒绝查询与文件夹使用相同 ID。
- 删除文件夹采用“移回根目录”，不级联删除查询；删除连接删除其查询和文件夹，运行历史按现有规则保留。
- 关闭数据库标签清除查询草稿、资料管理编辑器和未确认的文件夹/保存表单。
- 管理面板的搜索只遍历当前连接与协议的本地资料；载入编辑器不执行 SQL，保存/重命名/复制/删除不产生历史。
- 历史“复制”把选中语句原文写入剪贴板；已保存查询“复制”创建独立记录，两种操作均不执行 SQL 或新增历史。
- SQL 原文最多 16 KiB，名称最多 80 字符；保存超限 SQL 时拒绝，不把截断后的 SQL 当成用户原文。
- P3b 多语句执行与 P3c 格式化/补全均已实现；各子切片按自己的验证边界独立归档。

### 12.2 P3b MySQL 多语句执行

- 输入快照先取选区；选区非空时仅拆分选区，否则拆分完整编辑器。选区按 rune 的半开区间切片，空片段和仅注释片段不进入批次。
- 拆分只识别外层分号；单引号、双引号、反引号、行注释、块注释和 Dollar quote 内的分号保留。未闭合构造在任何命令发送前拒绝。
- `/*! ... */`、`/*M! ... */` 是可执行语句内容，不能作为普通注释丢弃；普通注释中出现的相同标记不改变词法边界。
- 每句顺序执行，分别复用 `runDatabaseCommand` 选择 Query/Exec；不启用客户端 `multiStatements`，不把整批文本一次交给驱动。
- 每句启动前独立调用 `StatementMayWrite` 并重新检查只读状态；写语句逐句确认，生产保护逐句生效，前一句确认不授权后一句。
- 状态固定为 pending/running/succeeded/failed/canceled/skipped。失败或取消后的未执行语句标记 skipped，不伪造失败或成功结果。
- 取消共享整个批次的 context；已经发送的命令不承诺撤销，已完成结果保留。重连、关闭和 `commandSerial` 变化使旧回调失效。
- 只有实际收到运行器完成响应的非取消语句写入历史；未启动、确认前取消和取消后跳过的语句不写历史。
- 当前结果表与批次结果选择器分离：切换已执行语句只恢复其列、行、Notice、错误和耗时，不重新执行 SQL。

### 12.3 P3c SQL 格式化与上下文补全

- 格式化使用保守词法 token 化，只规范固定 SQL 关键字和布局；单引号、双引号、反引号、Dollar quote、行注释与块注释内容原样保留。未闭合构造在任何文本替换前拒绝。
- 格式化全文按 rune 半开区间替换，成功后将 caret 放到末尾；超限、失败和非 MySQL 不修改编辑器，只给出本地化提示。格式化与运行入口严格分离。
- 补全上下文只来自当前编辑器前缀、当前浏览库表和已加载结构缓存。数据结果列与结构字段在对应查询成功后才写入缓存，连接切换清空缓存并递增 generation。
- 数据库与表缓存键使用 NUL 分隔；含点号、空格或反引号的标识符不会破坏限定名链，插入时按 MySQL 规则引用并转义反引号。
- 候选按列、表、数据库、关键字排序，按种类与插入文本去重，最多 50 条；数字前缀、未闭合引号/注释/Dollar quote 内不产生候选。
- 浮层保持 TextArea 焦点。Ctrl+Space 手动打开，Enter/Tab 接受，方向键与 PageUp/PageDown 移动，Home/End 到首尾，Escape 关闭并暂时抑制自动重开。
- 接受候选前同时校验浮层状态、候选版本、MySQL SQL 标签、连接、运行状态、输入法状态、文本/caret、选区、schema generation 和 rune 替换范围；任一条件变化都拒绝旧点击或按键。
- Ctrl+Enter、Ctrl+Shift+F、Ctrl+Space 与运行入口共享输入法组合 guard；组合期间不执行、不格式化、不打开补全。
- 旧收藏恢复时，每条缺少或非法 ID 的记录生成独立随机 ID，避免相同 SQL 被错误合并；已有合法 ID 保持稳定。

## 13. P1e 连接安全（已实现）

### 13.1 配置与状态

```go
type databaseProfile struct {
    // 现有连接字段省略
    ReadOnly             bool `json:"read_only,omitempty"`
    ProductionProtection bool `json:"production_protection,omitempty"`
}

type databaseWindow struct {
    // 现有窗口字段省略
    readOnlyUntil time.Time
    unlockDialog  bool
    unlockChoice  string
}
```

- 两个配置开关默认 `false`；旧文件缺少字段时按 `false` 读取，不提升 epoch 或状态格式版本。
- `readOnlyUntil` 是当前窗口的执行快照，不进入共享 `State`、不持久化、不跨标签。
- `unlockChoice` 只接受 `"1"` 或 `"5"`；对话框默认 `"1"`。

### 13.2 写入分类

`dbclient.StatementMayWrite(kind, statement)` 是统一分类入口，`StatementNeedsConfirmation` 委托给它，避免确认与只读保护采用两套规则。

| 协议 | 按读取处理 | 按写入/危险处理 |
| --- | --- | --- |
| MySQL | 可可靠识别的 SELECT、SHOW、EXPLAIN、DESC/DESCRIBE、HELP，以及不含危险关键词的 CTE SELECT | 其他或未知首语句；DDL/DML；CTE 写入；锁定读；`INTO`；`KILL/SHUTDOWN/PURGE`；可执行注释；未闭合或歧义 SQL |
| Redis | 显式读命令 allowlist，包括 SCAN、GET、HGET、LRANGE、SMEMBERS、ZRANGE、类型/TTL/只读诊断命令 | 非 allowlist、未知、脚本、存储型命令、CONFIG/ACL/DEBUG/MEMORY 等修改命令 |

字符串字面量中的关键词不参与 MySQL 危险词匹配，避免 `SELECT 'DELETE'` 被误判；无法可靠区分时按写入处理。客户端分类不能覆盖存储函数、触发器等间接副作用，数据库账号权限仍是最终边界。

### 13.3 写入入口覆盖

| 用户入口 | 只读检查位置 | 执行入口 |
| --- | --- | --- |
| SQL / Redis 命令页 | `run` 分类后、确认前；实际启动前再次检查 | `executeWithCompletion` → `executeWriteWithCompletion` |
| 单行编辑、删除、新增 | 创建确认前 | `executePendingWrite` → `executeWriteWithCompletion` |
| 普通内部 pending write | `executePendingWrite` 入口，不依赖语句摘要是否像写入 | 显式 `executeWriteWithCompletion` |
| CSV/TSV/JSON/JSONL 导入 | 打开文件选择器前、映射提交前、创建确认前和实际启动前 | 参数化批量写入口；代次与库表列快照复核 |
| 批量删除/设值/替换 | `submitBatchDialog` 入口和确认前 | `executeDatabaseBatch` → `executeWriteWithCompletion` |
| Redis 类型化编辑 | `executeRedisEditorWrite` 入口 | 专用 Redis 写路径 |

按钮禁用只改善交互，不能作为唯一防线。内部写入即使使用表名摘要或未来更换语句生成形式，也必须显式进入写保护执行入口。

### 13.4 临时解锁

- 解锁前要求连接存在且没有运行中的命令；选择 1 或 5 分钟，默认 1 分钟。
- 每次实际写入启动前重新计算 `!ReadOnly || readOnlyUntil.After(now)`；按钮上的剩余秒数在重绘时计算，不作为授权依据。
- 手动锁定、显式 `connect`、`startDatabaseClient` 创建新 client、SSH `Failed/Closed` 和 `dispose` 调用 `lockWrites()`。
- 解锁到期后，新写入被拒绝；已打开但到期后才确认的写入在实际启动前再次拒绝。
- 解锁有效期间已经通过检查并启动的写入按启动时快照继续，不承诺撤销已发送命令。
- 数据库驱动在物理连接失效后的透明重连不会自动清除窗口解锁；产品定义的“重连清零”覆盖显式重连、自动重建 client、SSH 中断和关闭路径。透明驱动重连不延长原期限。

### 13.5 生产确认与错误

- 生产保护为真时，所有写确认使用“确认生产写入”标题，并在原影响说明后附加“每次写入都需要再次确认”。
- 不提供永久跳过、信任本次会话或按表豁免。
- `dbclient.IsPermissionError` 识别 MySQL 1044/1045/1142/1143/1227 和 Redis `NOPERM/NOAUTH`，界面显示“数据库账号被拒绝权限”。
- 本地只读拒绝显示“当前连接为只读，请先临时解锁”，不冒充数据库权限错误。
- 浏览、结构、连接和 Redis 编辑错误均经过同一权限感知格式化；失败不刷新、不伪装空结果。

## 14. 只读会话与诊断边界

### 14.1 P2a 状态模型

```text
databaseWindow.sessionProcessResult / sessionStatusResult  → 上一轮成功快照
databaseWindow.sessionProcessRows / sessionStatusRows      → 表格投影
databaseWindow.sessionRefreshRunning / sessionRefreshCancel → single-flight 与取消
databaseWindow.sessionRefreshSerial / generation            → 旧响应丢弃
databaseWindow.sessionAutoRefresh / sessionRefreshTimer / sessionTimerSerial → 10 秒轮询生命周期与旧定时器隔离
databaseWindow.sessionLastRefresh / sessionRefreshError      → 状态与错误展示
```

- 状态只属于当前数据库标签，不写入共享配置、SQL 历史或结果页状态。
- 刷新成功才替换快照并更新时间；失败只更新错误，不清空已有行。
- 截断以上一轮结果的 `Truncated` 为准，界面显示现有截断提示。
- 重连或 SSH 失败时清空会话快照，避免把旧服务器数据误认为新连接数据。

### 14.2 查询与解析

| 协议 | 顺序 | 语句 | 结果 |
| --- | --- | --- | --- |
| MySQL | 1 | `SHOW FULL PROCESSLIST` | 会话表 |
| MySQL | 2 | `SHOW GLOBAL STATUS` | 状态键值表 |
| Redis | 1 | `CLIENT LIST` | 每行客户端解析为表格 |

- MySQL 任一查询失败时，本轮不提交部分快照；下一轮重新获取完整一组数据。
- Redis `CLIENT LIST` 的空响应是合法空列表；非空行必须能解析为 `key=value`，否则本轮失败并保留旧数据。
- Redis 解析保留常见固定字段顺序，并追加未来版本新增字段；最多 1000 个客户端，超出标记截断。
- 三条语句均为固定只读命令，不接收用户输入，不经过写确认或 SQL 历史路径。

### 14.3 刷新与轮询

```text
手动刷新 / 自动刷新触发
  → 已关闭、无客户端或已有在途请求：直接返回
  → 记录 generation + serial，创建可取消 context
  → goroutine 顺序执行只读查询
  → Post 到宿主事件循环
      ├─ 代次/序号过期或已关闭：丢弃
      ├─ 失败：保留旧快照，显示错误
      └─ 成功：替换快照，清除错误，记录时间，提示截断
```

- 自动刷新开启时立即刷新一次，然后每 10 秒尝试一次；触发时若已有请求则跳过，不排队堆积。
- 关闭开关、离开会话页、重连、SSH 失败/关闭和 dispose 均停止定时器并取消在途 context。
- 驱动透明重连不自动刷新；用户可在当前页手动刷新。显式重连会清空快照并停止轮询。

### 14.4 安全边界

- 只读会话与诊断：MySQL `PROCESSLIST` / `information_schema.PROCESSLIST` 与服务器状态；Redis `CLIENT LIST`。
- 不提供 MySQL KILL、Redis CLIENT KILL 或其他会话终止入口。
- MONITOR、Profiler、Pub/Sub 必须使用专用连接或明确解绑，缓冲有上限，关闭立即可取消。

## 15. 安全边界

| 关注点 | 强制处理 |
| --- | --- |
| MySQL 标识符 | 反引号引用并转义内部反引号 |
| 筛选值 | 安全十六进制文本或参数绑定；LIKE 通配符显式转义 |
| 写入值 | `ExecParams` 参数绑定 |
| Redis 值 | RESP 参数化 |
| 凭据 | vault；不写日志、测试输出、截图或文档 |
| 破坏性操作 | 显示目标和影响，二次确认 |
| 只读/生产保护 | 执行层强制；临时解锁有期限且不可跨连接 |
| 会话与诊断 | 只读；无 KILL；订阅/流式能力可取消并解绑 |
| 异步结果 | generation + serial + Post |
| 配置 | 可选视角与连接安全字段；不提升 epoch；损坏记录局部跳过 |
| 客户端门禁 | 只读拒绝可识别写入；不是 SQL 沙箱，账号权限仍是最终边界 |

## 16. 结果上下文保持原则

“当前浏览上下文”包括：

- 数据库与表。
- 筛选模式、已应用条件或快速筛选。
- 组合排序列与方向。
- 页码与每页行数。
- 当前列视角。
- 当前选择行与预览单元格；结果变化后允许重新选择。

P1b 起，编辑、删除、导入、新增和普通刷新通过同一 `browseMySQLData(recordHistory bool)` 路径保持上下文；普通浏览、筛选、排序和分页传 `true`，写后自动刷新传 `false`。结构页加载则完全不触碰该上下文。
