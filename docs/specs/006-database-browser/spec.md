# 数据库浏览器设计说明书（数据库页草稿、交互、业务逻辑与实现规划）

> 编号：006-database-browser
> 状态：设计草案，待审批
> 日期：2026-11-27
> 范围：Motty 仓库 + 本地依赖 `../viva`，Go 1.26.11 原生桌面应用。
> 目标连接（用于验证，测试数据）：MySQL `192.168.115.67:13306`、Redis `192.168.115.67`。
> 参照：本地 Electerm 的 MySQL/Redis 数据页体验；实现于 Motty 既有架构内，不以原生独立窗口承载数据库浏览。

本文档为**设计草案**，包含页面草图、交互流程、业务逻辑与实现规划四份分册的索引与总体约定。审批通过后再按 `implementation-plan.md` 编码。

## 1. 目标与范围

### 1.1 目标

在 Motty 共享顶栏中，把数据库连接从独立原生窗口改为**共享标签页（tab）**，并在数据库页内实现 Electerm 风格的浏览体验：

- 左侧：数据库 / 表 两级树（含搜索、刷新、展开/收起）。
- 右侧：`数据 / SQL / 结构 / 会话` 四个标签页。
  - 数据页：结果表格、跨列筛选、分页、排序、单元格预览、结果操作（导出、复制单元格）。
  - SQL 页：SQL/Redis 命令编辑器、运行/取消、历史、收藏、结果区。
  - 结构页：`SHOW CREATE TABLE` 展示。
  - 会话页：连接信息与重连/关闭。
- MySQL 与 Redis 共用同一浏览框架，按类型切换细节（库/表树 vs Keyspace + SCAN；表编辑器 vs Redis 键编辑器）。

### 1.2 已实现范围（设计基于现状，非从零）

以下能力已存在并有测试，属**既有交付**，本设计仅在其上扩展与加固：

| 能力 | 关键符号 / 文件 |
| --- | --- |
| 共享顶栏数据库标签页 | `database_tabs.go`：`openDatabaseTab`、`databaseWindowByID`、`activateDatabaseTab`、`declareDatabaseTab` |
| 数据库连接生命周期 | `database_window.go`：`connect`、`pumpConnection`、`post`、`invalidate`、代次/序号防陈旧 |
| 库/表两级树模型 | `database_browser.go`：`databaseSchemaRow`、`rebuildBrowserSchemaRows`、`initBrowserSchemaTree`、`schemaTree` |
| 数据浏览 | `browseMySQLData`：COUNT + LIMIT/OFFSET、跨列 `LIKE` 筛选、已知列排序、`resultTotal` |
| 标签切换/分页 | `ui/pagination`、`pagination.State`、`pageJump` |
| 单元格预览 | `selectedPreviewCell`、`copyPreviewCell`、`declareBrowserCellPreview` |
| 结构 | `showMySQLStructure`、`SHOW CREATE TABLE` |
| 会话页 | `declareBrowserSessions` |
| SQL 页 | `declareQuery`、`declareResult`（历史/收藏/确认框在 `database_window_page.go`） |
| MySQL/Redis 客户端 | `internal/dbclient/{mysql,redis}.go`，统一 `Result`，安全引用 `safety.go` |
| Redis 浏览 | `redisCursor` + `SCAN`、`InspectKey`、键编辑器 `databaseRedisEditor` |

### 1.3 本设计新增/加固内容（待审批的核心）

1. **补全数据库页设计文档**（本文档 + 四份分册）。
2. **树可见性回归加固**：确保库/表两级树在浅色/深色主题下均可见可交互（对齐 `AGENTS.md` 验证纪律，用 headless 截图 + 可见像素断言，而非仅文本快照）。
3. **状态一致性与并发纪律**：schema 加载、浏览、SQL、结构共用同一套 `serial/代次 + Post` 投递规则，杜绝旧结果覆盖新状态。
4. **Redis/MySQL 复用同一浏览框架**的边界与差异点固化到文档，避免两套实现漂移。

## 2. 范围之外（不做）

- 不改数据库协议线格式、连接凭据加密存储方案、配置 epoch 迁移（无持久化字段新增）。
- 不做跨平台原生多窗口；浏览器仍以共享顶栏标签页呈现。
- 不改 Viva 框架本身的树绘制 API（若发现框架缺陷，走最小 patch 并记录证据）。
- 不实现前台真机自动化；所有实机界面验证仅走 `AGENTS.md` 规定的后台虚拟屏幕（Xvfb + `VIVA_SOFTWARE_RENDERING=1`）或 headless。

## 3. 关键设计约束（来自 AGENTS.md，编码前必须满足）

- `Paint` 声明无副作用；连接/查询/读写不发生在绘制过程中。
- 跨 goroutine 界面更新一律经 `Post` 投递；关闭/切换/取消后旧结果不得落地。
- 数据库标识符按各数据库规则引用；筛选值参数绑定或安全编码，不拼接用户输入。
- 密码/令牌/完整凭据不写入日志、测试输出、截图或提交。
- 版本号唯一来源 `viva.toml [app].version`；文案同步中英文。

## 4. 分册清单

| 分册 | 文件 | 内容 |
| --- | --- | --- |
| 页面草图 | `wireframes.md` | 顶栏标签、数据库页布局、四个子页、两主题、Redis 差异 |
| 交互流程 | `interaction.md` | 打开→连接→浏览、选择库/表、筛选/分页/排序、SQL、结构、会话、Redis、关闭标签 |
| 业务逻辑 | `business-logic.md` | 状态机、schema 加载、浏览查询构造、筛选编码、结构/会话、Redis SCAN、安全 |
| 实现规划 | `implementation-plan.md` | 任务拆分、涉及文件、顺序、验证层级、回归风险 |

## 5. 审批要点

请重点确认：

1. 数据页的筛选语义为「跨全部列的子串匹配」（如 Electerm 一样），排序仅限当前已知列，是否正确。
2. Redis 键浏览使用 `SCAN cursor COUNT 200` 游标分页 + `InspectKey` 查看值，是否符合预期。
3. 单元格预览区固定置于表格下方（可拖动分隔条调整高度），是否采用。
4. 结构页当前以纯文本展示 `SHOW CREATE TABLE`，是否满足，或需要列式「字段/类型/键」表格。

审批通过后，将删除 `internal/workbench/database_sidebar_repro_test.go`（诊断临时文件）并按实现规划编码。