# 数据库浏览器 · 页面草图（Wireframes）

> 分册 1/4。绘制采用 ASCII + 明确控件/命中 ID 标注，映射到现有声明函数，便于编码时一一对应。
> 主题：默认按浅色绘制；深色在「色板」节单独说明。所有命中 ID 均来自 `database_window.go` 的 `hitDatabaseWindow*` 常量。

## 1. 共享顶栏 · 数据库标签

数据库连接作为共享顶栏的一个标签（与 工作区 / 文件·SFTP / 设置 并列）。同一连接已在标签列表时，再次打开聚焦到既有标签，不重复创建。

```
┌──────────────────────────────────────────────────────────────────────────┐
│ [工作区] [文件·SFTP] [● 115.67 — 数据库] [设置]        ─  ┌ □  ┐ ×        │  ← 共享顶栏 windowTab
└──────────────────────────────────────────────────────────────────────────┘
```

- 承载逻辑：`database_tabs.go` `declareDatabaseTab` / `openDatabaseTab` / `activateDatabaseTab`。
- 标题：`fmt.Sprintf(m.WindowTitle, w.profile.Name)`，例「115.67 — 数据库」。
- 顶栏下即数据库页正文区（见下节）。

## 2. 数据库页 · 总布局

```
┌───────────────────────────────────────────────────────────────────────────────┐
│ 状态行: ●已连接   [重新连接]  [查看键] [下一页]  [CSV▾]  [导出]        ← 工具栏 42px
├────────────────┬──────────────────────────────────────────────────────────────┤
│ 数据库对象(标题) │ [数据] [SQL] [结构] [会话]   ← 二级标签 (.Line)                  │
│ [搜索框]        ├──────────────────────────────────────────────────────────────┤
│ [刷新]          │                                                              │
│ ──────────      │       按二级标签切换的内容区                                  │
│ ▸ app          │   → 数据页/ SQL页/ 结构页/ 会话页（见各节）                     │
│   ▸ users      │                                                              │
│   ▸ orders     │                                                              │
│ ▾ audit        │                                                              │
│   ▸ logs       │                                                              │
│ ──────────      │                                                              │
│ 192.168.115.67 │                                                              │
│ :13306 (地址)   │                                                              │
└────────────────┴──────────────────────────────────────────────────────────────┘
   └ 侧栏宽= browserSidebar.Pos(默认224) ┘  └ 分隔条(Mins 180,420) ┘
```

- 声明入口：`database_browser_page.go` `declareBrowserWindow`。
- 顶栏：无标题栏（embedded），直接是 `ui.Row{Grow(1).Shrink(1)}` 左「侧栏 + Splitter」右「工具栏 + 二级标签 + 内容区」。
- 侧栏 `ui.Column{Width(browserSidebar.Pos).Shrink(0)}`；右侧 `ui.Column{Grow(1).Shrink(1)}`。
- 二级标签：`ui.Tabs(&w.browserTab, databaseBrowserTabs, w.browserTabLabel).FillWidth().Line().PadSides(16,0,0,0)`。

## 3. 侧栏（Schema 树）

```
┌────────────────────┐
│ 数据库对象          │  ← Text(m.Title) FontSizeM Medium
│ [ 搜索库和表      ] │  ← TextField(hitDatabaseWindowBrowserSearch)
│ (↻) 刷新            │  ← Button(hitDatabaseWindowBrowserRefresh)
│ ─────────────────── │
│ ▸ app              │  ← 库行（Branch）
│   ▸ users          │  ← 表行（depth 1）
│   ▸ orders         │
│ ▾ audit            │  ← 已展开库（expanded）
│   ▸ logs           │
│   ▸ metrics        │
│ ─────────────────── │
│ 192.168.115.67:13306│  ← Text(profile.Address) muted Ellipsis
└────────────────────┘
```

- 声明：`declareBrowserSidebar`。
- 树模型：`database_browser.go` `initBrowserSchemaTree`（`RowHeight=28, Indent=16`）；`Node`/`Label` 回调读 `schemaRows`。
- 展开/收起：`schemaTree.Toggled()` → `toggleBrowserSchemaRow`；选择：`schemaTree.Chosen()` → `chooseBrowserSchemaRow`。
- 空态：`len(schemaRows)==0` 时 `Scroll + Paragraph` 显示 正在连接/无结果/schemaError。
- 可见性回归点：树行文字与 chevron 颜色取自 `theme.MutedForeground` / `theme.Accent`，须在两主题下均可见（见 7 节色板）。

## 4. 数据页（主标签）

```
┌──────────────────────────────────────────────────────────────┐
│ (⚲)筛选  [筛选全部列… ] [应用] [重置]     ← filterOpen 时      │  34px
│            或 已应用: xxx (accent 文本)                        │
│ 状态: app · 总计 1234 · 耗时 12ms                    [警告]    │  26px
│ [导出CSV▾] [编辑] [删除] [导入] ← 结果操作（有选中行时）         │
├──────────────────────────────────────────────────────────────┤
│  id │ name  │ email        │ ...                              │  ← Table(hitDatabaseWindowRows)
│─────┼───────┼──────────────┼─────                             │
│  1  │ Alice │ a@b.c        │ ...                              │   可排序列头
│  2  │ Bob   │ b@c.d        │ ...                              │
│  ...│       │              │                                  │
│  (滚动条 hitDatabaseWindowScrollbar)                            │
├──────────────────────────────────────────────────────────────┤
│ 单元格预览 | name                     [⧉复制单元格]             │  ← 预览头 30px
│  Alice                                    ...                 │  ← 预览体 Scroll
└──────────────────────────────────────────────────────────────┘
┌──────────────────────────────────────────────────────────────┐
│ ◀ 1 / 25 ▸   每页[50▾]  共1234条   [跳页:__]                    │  ← pagination.View
└──────────────────────────────────────────────────────────────┘
```

- 声明：`declareBrowserData`。
- 筛选行：`Button(hitDatabaseWindowBrowserFilter)` 切换 `filterOpen`；`TextField(hitDatabaseWindowFilterText)` + `[应用 hitDatabaseWindowFilterApply]` `[重置 hitDatabaseWindowFilterReset]`。
- 状态行：`declareBrowserResultStatus`（连接/运行/成功/失败/受影响 行数 + 耗时 + 截断警告）。
- 结果表格：`ui.Table(&w.table, Rows:hitDatabaseWindowRows, Columns:w.columns, Source:&w.rows, Striped:true)`；排序经 `table.Sort()` → `browseSortColumn/Descending` → `browseMySQLData()`。
- 预览：`browserPreview.Pos`(默认330) 高，`Splitter.Mins(120,96)`；`declareBrowserCellPreview` 显示 `selectedPreviewCell()`，`[复制单元格 hitDatabaseWindowCopyCell]`。
- 分页：`pagination.View`（SizeOptions 25/50/100/200，Jumper `hitDatabaseWindowPageJump`）；`pagination.Changed()` → `browseMySQLData()`。

## 5. SQL 页

```
┌──────────────────────────────────────────────────────────────┐
│ 查询历史(▾)  收藏(★)                                          │
│ ┌──────────────────────────────────────────────────────────┐ │
│ │ SELECT * FROM app.users WHERE ...                    (▶运行 │ │  ← Query 编辑器 + Run/Cancel
│ └──────────────────────────────────────────────────────────┘ │
│  结果区（同数据页状态行 + 结果表格，无分页，可截断）                │
└──────────────────────────────────────────────────────────────┘
```

- 声明：`declareBrowserWindow` SQL 分支 → `declareQuery` + `declareResult`（在 `database_window_page.go`）。
- 命中：`hitDatabaseWindowRun/Cancel`、`hitDatabaseWindowHistoryClear`、`hitDatabaseWindowFavorite/Favorites/FavSave/FavTitle/FavDelete`、`hitDatabaseWindowSchema/ShowDatabases/ShowTables`。
- 破坏性查询（DELETE/UPDATE/DROP/INSERT…）走 `hitDatabaseWindowConfirm` 确认框 `confirmQuery` → `declareDestructiveDialog`。

## 6. 结构页

```
┌──────────────────────────────────────────────────────────────┐
│ 表结构  app.users                        [显示建表语句]        │
│ ─────────────────────────────────────────────────────────── │
│ CREATE TABLE `users` (                                       │
│   `id` int NOT NULL AUTO_INCREMENT,                          │
│   ...                                                        │
│ ) ENGINE=InnoDB ...                                          │
└──────────────────────────────────────────────────────────────┘
```

- 声明：`declareBrowserStructure`；`Button(hitDatabaseWindowStructureOpen)` → `showBrowserStructure` → `SHOW CREATE TABLE`。
- 展示：纯文本 `Scroll + Paragraph`（structureText / structureError / SelectTableHint）。
- 交互点（待审批）：是否需要列式「字段/类型/键/默认」表格。

## 7. 会话页

```
┌──────────────────────────────────────────────────────────────┐
│ 会话详情                                                      │
│ 名称          MyDB                                          │
│ 数据库类型    mysql                                          │
│ 地址          192.168.115.67:13306                          │
│ 数据库        app                                            │
│ 用户名        root                                          │
│ 传输方式      直连                                           │
│ 使用TLS       否                                             │
│ 状态          已连接                                         │
│                          [重新连接]  [关闭]                  │
└──────────────────────────────────────────────────────────────┘
```

- 声明：`declareBrowserSessions`；`[重新连接 hitDatabaseWindowReconnect]`、`[关闭 hitDatabaseWindowClose]`。

## 8. Redis 差异（浏览框架复用）

Redis 打开时侧栏只显示一个 Keyspace 分支，右侧数据页以键列表 + 值视图呈现：

```
侧栏                     数据页(Redis)
┌───────────────────┐   ┌────────────────────────────────────────┐
│ ▸ Keyspace        │   │ (⚲)筛选  [扫描所有列…] [应用][重置]        │
│   <key 扫描区>    │   │ 状态: scan 0 · 已显示 200                 │
│ ────────────────── │   ├────────────────────────────────────────┤
│ 192.168.115.67    │   │  key            │ type  │ ttl            │  ← Redis 键表
└───────────────────┘   │  users          │ hash  │ 3600           │
                        │  session:1      │ string│ -1            │
                        ├────────────────────────────────────────┤
                        │ 键详情 | InspectKey  [查看键]            │
                        │ (所选键值/成员/分数)                      │
                        └────────────────────────────────────────┘
                        [◀ 上一页 ▸]  ← hitDatabaseWindowNextPage(游标)
```

- 侧栏：`rebuildBrowserSchemaRows` Redis 分支只追加 Keyspace 行。
- 数据：`SCAN cursor COUNT 200`；`redisCursor` 记录游标；`[下一页 hitDatabaseWindowNextPage]` 继续扫描。
- `[查看键 hitDatabaseWindowInspect]` 加载键值/成员/分数到预览区。
- 键编辑/新增/删除走 `databaseRedisEditor`（`hitDatabaseWindowRedis*`）。
- `exportFormat`/导出在 Redis 上同样可用（CSV/JSON）。

## 9. 色板与两主题可见性

| 语义 | 浅色取值来源 | 深色取值来源 | 用途 |
| --- | --- | --- | --- |
| 正文 | `theme.Foreground` | `theme.Foreground` | 树行文字、表头、预览 |
| 次要 | `theme.MutedForeground` | `theme.MutedForeground` | chevron、提示、地址 |
| 强调 | `theme.Accent` | `theme.Accent` | 已选中行背景/文字、状态连接 |
| 成功 | `pal.success` | `pal.success` | 已连接状态 |
| 警示 | `pal.warning` | `pal.warning` | 截断/警告 |
| 危险 | `pal.danger` | `pal.danger` | 连接失败/错误 |
| 分隔线 | `pal.line` | `pal.line` | Divider |

可见性回归（重点）：树行选中背景用 `theme.Accent`，其上的文字必须保证对比度。若浅色下 `Accent` 与选中文字同色系导致不可读，属框架 `Tree` 绘制主题缺陷，需最小 patch 到 `../viva/ui/tree_paint.go` / `components/tree.go`，并记录证据（headless 截图 + 可见像素断言）。

## 10. 命中 ID 全表（编码对照）

| 命中 ID | 所在区域 |
| --- | --- |
| `hitDatabaseWindowBrowserSearch` / `BrowserRefresh` | 侧栏搜索框 / 刷新 |
| `hitDatabaseWindowBrowserFilter` / `FilterApply` / `FilterReset` / `FilterText` | 数据页筛选 |
| `hitDatabaseWindowRows` / `Scrollbar` | 结果表格 / 滚动条 |
| `hitDatabaseWindowCopyCell` | 单元格预览复制 |
| `hitDatabaseWindowPageJump` | 分页跳页 |
| `hitDatabaseWindowStructureOpen` | 结构页按钮 |
| `hitDatabaseWindowReconnect` / `Close` | 工具栏/会话页 |
| `hitDatabaseWindowRun` / `Cancel` | SQL 运行/取消 |
| `hitDatabaseWindowExport` | 导出 |
| `hitDatabaseWindowInspect` / `NextPage` | Redis 查看键 / 下一页 |
| `hitDatabaseWindowConfirm` | 破坏性查询确认 |
| `hitDatabaseWindowRedis*` | Redis 键编辑器 |