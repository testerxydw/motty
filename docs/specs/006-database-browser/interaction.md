# 数据库浏览器 · 交互流程（Interaction Flow）

> 分册 2/4。每个流程给出触发、状态迁移、投递边界与失败路径，映射到现有符号。

## 1. 打开数据库标签（工作区 → 数据库）

```
用户: 工作区「数据库」→ 点某个已保存连接「打开」
   └─ openDatabaseWindow(profile)
        ├─ 已在 tab 列表? ── 是 ─> activateDatabaseTab(id)（聚焦既有，不重复连接）
        └─ 否 ─> 新建 databaseWindow{embedded:true, id:seq++}
                initBrowserSchemaTree() 绑定 editor/field
                state.openDatabaseTab(w)  // 追加 + activate + connect()
```

- 边界：同一 profile 重复打开只聚焦；打开后立即异步 `connect()`，不阻塞 Paint。
- 投递：embedded 窗口 `w.window==nil`，`post()` 走 `owner.options.Post`。

## 2. 连接生命周期

```
connect()
   ├─ 清理旧 client/connection/session；重置 result/schema/structure/browse 状态
   ├─ connecting=true
   ├─ HostID=="" ? startDatabaseClient : 先起 SSH 再连（session）
   └─ 成功回调(post): 置 client；重置 schemaTables/Expanded/Loaded
         rebuildBrowserSchemaRows(); loadBrowserSchema("")
reconnect()  = cancelCommand() + connect() 并刷新当前浏览
close()      = 幂等关闭；释放 ctx/cancel/goroutine；标记 closed；选中邻近标签
```

- 失败路径：`connectError` 填充 → 工具栏「连接失败」+ 数据页空态红字；不遗留半开连接。
- 代次/序号：`generation`、`commandSerial`、`schemaSerial`、`browseSerial` 共同防陈旧结果落地。

## 3. 加载库/表树（schema）

```
loadBrowserSchema("")
   ├─ 前置守卫: closed / client==nil / 非MySQL / schemaLoading -> 直接 return
   ├─ schemaSerial++，抓取 client+generation
   ├─ schemaLoading=true；invalidate()
   └─ goroutine:
        SHOW DATABASES (databaseResultLimit)
        + SHOW TABLES FROM <profile.Database 或 browseDatabase>
        → post(): serial 匹配才落地 schemaDatabases/schemaTables
                  rebuildBrowserSchemaRows()
                  默认库有表时 selectBrowserTable(默认库, 首表)
                  invalidate()
```

- 点击库行（未展开/未加载）→ `chooseBrowserSchemaRow`：展开；`!schemaLoaded` 时 `loadBrowserSchema(库名)` 单独拉 `SHOW TABLES`。
- 点击表行 → `selectBrowserTable(库, 表)`：清 filter/sort/structure；`browseMySQLData()`。
- 刷新按钮 → `refreshBrowserSchema`：无浏览则重载 schema；有浏览则 cancel 当前 + 重载 schema + 重查数据。
- 搜索框 → `rebuildBrowserSchemaRows` 过滤库/表（子串，大小写不敏感）；匹配即展开。
- 失败：`SHOW TABLES` 失败不丢弃已成功的 `SHOW DATABASES`（`tableErr` 独立记录）。

## 4. 浏览数据（数据页）

```
选择表 → browseMySQLData()
   ├─ 守卫: closed/client==nil/非MySQL/缺库表
   ├─ running 且非 browseRunning -> 返回；否则 cancelCommand()
   ├─ browseSerial++
   ├─ ctx=WithCancel(w.ctx)；commandCancel/running/browseRunning 置位
   └─ goroutine:
        SELECT COUNT(*) FROM <db>.<table> [WHERE 筛选]
        → 算 total，clamp page
        SELECT * ... [WHERE] [ORDER] LIMIT pageSize+1 OFFSET off
        → post(): serial 匹配才落地 result/resultColumns/resultTotal/pagination.Page
                  recordDatabaseHistory; rebuildResultColumns; invalidate()
```

- 筛选：`applyBrowserFilter` 把 `filterText` → `filterApplied` → `page=1` → `browseMySQLData`。`resetBrowserFilter` 清空重查。
- 排序：`table.Sort()` 变化 → `browseSortColumn/Descending` → `browseMySQLData`。
- 分页：`pagination.Changed()` → `browseMySQLData`；超出页 clamp。
- 取消：`cancelCommand()` 增 `browseSerial`、取消 ctx、清 running。
- LIMIT `pageSize+1` 探测截断：多出 1 行 → 截掉并标记 `Truncated`。

## 5. 单元格预览与复制

```
点表格行/列 → previewRow/PreviewColumn = 选中单元格
预览区显示 selectedPreviewCell()（NULL 显示 NullValue）
[复制单元格] → SetClipboardText(value)
   ├─ SetClipboardText==nil -> CellCopyFailed toast
   ├─ err -> CellCopyFailed(err) toast
   └─ ok -> CellCopied toast
```

## 6. SQL 页

```
输入命令 → [运行]
   ├─ 破坏性语句(DELETE/UPDATE/DROP/INSERT/ALTER...) → confirmQuery=true
   │      → declareDestructiveDialog → [Run anyway] 才执行
   └─ 普通语句 -> executeWith(runDatabaseCommand)
结果: 列存在 -> 结果表; 否则受影响行数/Notice
历史: recordDatabaseHistory；[清空历史 hitDatabaseWindowHistoryClear]
收藏: [收藏 hitDatabaseWindowFavorite] -> 命名 -> FavSave
```

- Redis 命令在 SQL 页同样可跑（`SCAN/SET/GET/...`）。

## 7. 结构页

```
[显示建表语句]（需已选表）→ showBrowserStructure
   → showMySQLStructure(db, table)
   SHOW CREATE TABLE <db>.<table>
   结果第 2 列 -> structureText；失败 -> structureError
```

## 8. 会话页

```
展示 profile 各字段 + 连接状态
[重新连接] = reconnect   [关闭] = close 标签
```

## 9. Redis 浏览

```
打开Redis → 侧栏 Keyspace 展开
refreshBrowserSchema(Redis) -> setQuery("SCAN 0 COUNT 200"); executeWith
   → redisCursor 记录游标；键列表渲染到结果表
[下一页]（redisCursor!="0"）-> SCAN <cursor> COUNT 200
[查看键] -> InspectKey 载入值/成员/分数到预览
键编辑/新增/删除 -> databaseRedisEditor(hitDatabaseWindowRedis*)
```

## 10. 关闭与资源

```
closeDatabaseTab:
   先算 active/相邻 tab，再标记 closed
   释放 ctx.cancel / 连接 / goroutine（幂等）
   数据页从顶栏移除；当前 section 落到相邻标签或回工作区
```

## 11. 键键盘路由

- 顶栏 tab 切换：现有 `window_tabs` / `vertical_tabs` 快捷键。
- 树内上下选择、左右展开：`schemaTree` + `splitKey`（`SplitterState.Key`）。
- 二级标签（数据/SQL/结构/会话）：`Tabs` 内置键盘。

## 12. 边界状态清单（验证必覆盖）

| 状态 | 预期呈现 |
| --- | --- |
| 连接中 | 工具栏 Connecting、侧栏 正在连接 |
| 连接失败 | ConnectFailed + 空态红字 + 可重连 |
| 库枚举失败 | schemaError 提示；不丢表结果 |
| 库枚举成功但 `SHOW TABLES` 失败 | 库仍显示；表区给错误 |
| 空表 / 无结果 | EmptyResult + SelectTableHint |
| 筛选无匹配 | 状态 0 行，表格空 |
| 页越界 | clamp 到有效页 |
| 结果被截断 | Truncated + 重置会话提示 |
| 窄窗口 | 侧栏/预览分隔条 clamp 到 Mins；内容可滚动 |
| 深色主题 | 树行/chevron/预览可见（对比度回归） |