# 数据库浏览器 · 业务逻辑（Business Logic）

> 分册 3/4。描述状态、查询构造、筛选/排序编码、安全与并发纪律。

## 1. 核心状态模型

`databaseWindow` 中的关键状态（见 `database_window.go` 第 116–202 行）：

| 组 | 字段 | 说明 |
| --- | --- | --- |
| 生命周期 | `client/connecting/connectError/generation/closed/ctx/cancel` | 连接与关闭 |
| 代次/防陈旧 | `generation/commandSerial/schemaSerial/browseSerial` | 回调序号，决定是否落地 |
| Schema | `schemaTree/schemaRows/schemaDatabases/schemaTables/schemaExpanded/schemaLoaded/schemaLoading/schemaError/schemaSearch` | 库/表树 |
| 浏览 | `browseDatabase/browseTable/table/columns/rows/result/resultColumns/resultTotal/resultError` | 数据页 |
| 筛选/排序/分页 | `filterOpen/filterText/filterApplied/browseSortColumn/browseSortDescending/pagination/pageJump` | 数据页控件 |
| 预览 | `previewRow/previewColumn` | 单元格预览 |
| 结构 | `structureText/structureError` | 结构页 |
| Redis | `redisCursor/schemaMode/schemaKind/schemaDatabase` | 游标扫描 |

## 2. 并发与异步投递纪律（AGENTS.md 强约束）

- 所有 goroutine 结果回传一律经 `w.post(generation, update, discard)`。
- `update` 内先校验 `w.closed`、`generation == w.generation`、`serial == w.<serial>`，不匹配直接丢弃。
- 不允许在 `Paint`/声明中启动连接、查询、文件 IO。
- 取消用 `context.WithCancel(w.ctx)` + `commandCancel`；关闭路径 `cancel()` 幂等。
- Redis 游标扫描与浏览共用 `running/browseRunning`；SQL/structure/Redis 命令用 `commandSerial`。

## 3. Schema 加载逻辑

```
loadBrowserSchema("")   -> SHOW DATABASES + SHOW TABLES FROM <默认库>
loadBrowserSchema(db)   -> SHOW TABLES FROM <db>
```

- `schemaSerial++` 使每次新加载作废旧加载。
- 默认库优先级：`browseDatabase` > `profile.Database`。
- 部分失败：`err`(库) 与 `tableErr`(表) 独立；`SHOW TABLES` 失败不覆盖 `schemaDatabases`。
- 首个库含表时自动 `selectBrowserTable(默认库, 首表)`（加载完成回调内）。

### 3.1 引用安全

- `quoteMySQLIdentifier(name)` 包裹反引号并转义内部反引号（`safety.go`）。
- `databaseQualifiedMySQLTable(db, table)` = `<db>.<table>`，均安全引用。

## 4. 数据浏览查询构造

### 4.1 计数

```
SELECT COUNT(*) FROM <db>.<table> [WHERE ...]
```

- `result.Rows[0][0]` 解析 total；无行或非数字视为错误。
- 用 total clamp `pagination.Page`（`pages=max((total+pageSize-1)/pageSize,1)`）。

### 4.2 分页取数

```
SELECT * FROM <db>.<table> [WHERE ...] [ORDER ...] LIMIT pageSize+1 OFFSET (page-1)*pageSize
```

- `LIMIT pageSize+1` 探测截断：读满即还有下一页，截去多余行并保留 `result.Total`。
- `offset = max(page-1,0)*pageSize`。

### 4.3 跨列筛选（子串匹配）

```sql
WHERE CONCAT_WS(' ', `col1`, `col2`, ...) LIKE CONCAT('%', CONVERT(0x<hex> USING utf8mb4), '%')
```

- 每个已知列用 `quoteMySQLIdentifier` 引用；空列名跳过。
- 筛选值经 `hex.EncodeToString([]byte(filter))` 编码为 `0x...` 常量，避免拼接用户输入（防注入/SQL 注入）。
- 语义：跨全部列的子串包含匹配（Electerm 风格）。`databaseBrowserFilterWhere`。

### 4.4 排序（已知列）

```sql
ORDER BY `col` ASC|DESC
```

- `databaseBrowserOrder(columns, sortColumn, descending)`；仅对当前已知列生效。

## 5. 结果渲染与截断

- 结果写入 `result/resultColumns`；`rebuildResultColumns()` 生成 `columns []components.TableColumn`。
- `rows *[][]string` 绑定 `result.Rows` 供 `ui.Table` 源。
- 截断处理：`len(result.Rows) > pageSize` → 截断 Rows/Nulls/MatchRows，`Truncated` 标记，并提示「会话重置以停止读取剩余结果」（MySQL 需重置连接读取）。

## 6. 单元格预览逻辑

```
selectedPreviewCell():
   previewRow/previewColumn 有效 -> databaseResultCell(result,row,col)
   NULL -> NullValue
copyPreviewCell():
   SetClipboardText 缺失/失败 -> CellCopyFailed toast；成功 -> CellCopied toast
```

## 7. 结构逻辑

```
showMySQLStructure(db, table):
   SHOW CREATE TABLE <db>.<table>
   取结果第2列（无第2列取第1列）-> structureText
   失败 -> structureError
```

## 8. 会话逻辑

- 只读展示 profile 字段 + `client!=nil` 状态 + transport（直连 / 凭据）。
- 操作仅 重新连接 / 关闭。

## 9. Redis 逻辑

### 9.1 键扫描（SCAN 游标分页）

```
SCAN <cursor> COUNT 200
```

- `redisCursor` 记录返回游标；`"0"` 表示结束。
- `schemaMode=true`；结果渲染为键列表（key/type/ttl）。
- `[下一页]` 仅在 `redisCursor != "0"` 时可用（`hitDatabaseWindowNextPage`）。

### 9.2 键值查看

- `InspectKey` 按键类型加载值/成员/分数到预览（`hitDatabaseWindowInspect`）。
- 键编辑/新增/删除走 `databaseRedisEditor`（field/member/score/TTL），`hitDatabaseWindowRedis*`。

### 9.3 Redis 引用安全

- Redis 命令无 SQL 注入面，但键名/字段/成员为字符串值；编辑与删除按 Redis 协议参数化（`redis.go` / `redis_resp.go`），不拼接 RESP 逃逸。

## 10. SQL 页与命令

- `executeWith(statement, destructive, runDatabaseCommand, record)` 统一分发。
- 破坏性语句（DELETE/UPDATE/INSERT/DROP/ALTER/TRUNCATE/...）先 `confirmQuery=true` → `declareDestructiveDialog` → 确认才执行。
- 结果分两类：有列 → 结果表；仅受影响行 → `AffectedFmt`。
- 历史/收藏由 `recordDatabaseHistory` / `databaseLibrary` 维护，带成功标记。

## 11. 导出

- `exportFormat`（csv/json）选择；`Export` 在 `len(result.Rows)>0` 时可用。
- 导出路径写结果文件；成功 `ExportedFmt`，失败 `ExportFailedFmt`（走文件通知）。

## 12. 安全边界汇总

| 关注点 | 处理 |
| --- | --- |
| SQL 标识符 | `quoteMySQLIdentifier` 反引号转义 |
| 筛选值 | hex 编码为字面量，不拼接用户输入 |
| Redis 值 | RESP 参数化，不拼接协议逃逸 |
| 凭据 | 经 vault 存取；不写日志/测试输出/截图 |
| 破坏性查询 | 二次确认 |
| 异步投递 | serial+generation+Post，防陈旧/并发写 UI |