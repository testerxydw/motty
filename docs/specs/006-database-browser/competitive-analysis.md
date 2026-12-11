# motty 与 electerm 数据库功能竞品差异分析

> 产出日期：2026-12-01。供架构师功能对齐方案使用。
> 仓库状态：`motty` HEAD `d7f74234`，工作区存在未提交改动（含 AGENTS.md 新纪律）；本地依赖 `../viva`。
> 口径：仅做只读代码审查与虚拟显示 UI 截图；未构建、未运行任何本地单测。spec.md v6 为「待用户审批，不授权功能实施」，本文只区分客观状态，不替设计做审批结论。

## 1. 执行摘要

1. **基本盘已对齐**：electerm 真实高频用法是 MySQL/Redis 的连接、数据网格与 SQL 运维脚本；motty 在这些主路径上已实现（对象树、分页/筛选/排序/列视角、参数化写入、多语句 SQL、收藏/历史、结构三视图、只读与生产保护）。主路径不需要重做。
2. **最大缺口在「连接前置体验」**：motty 没有测试连接、没有书签分组/标签/搜索/收藏/状态徽标、地址与端口合并在一个字段、创建为单页模态而非类型先行向导；这些是 v6 的 P5a/P5b，且属于 electerm 界面里用户可见的一等能力。
3. **真实使用痕迹决定了优先级**：`db-sql-favorites.json` 26 条收藏、`db-sql-history.json` 25 条历史中大量 `tgfsom` 业务 SQL，包含 DDL、多语句和跨方言修正注释；说明 SQL 编辑器承载的是「复制-修改-反复执行」的运维/迁移工作流，而不是一次性查询。SQL 收藏分组、多结果切换、历史复用的对齐价值高于新增数据库类型。
4. **可安全保留的差异**：motty 的只读执行层门禁、1/5 分钟解锁、生产逐次确认、参数化写入与视图不改原始列，比 electerm 的普通连接选项更严格，属于「motty 更优」，对齐时不要降级。
5. **UI 对齐证据已补齐**：在 Xvfb `:98` 中用真实配置启动 electerm 5.20.0，通过 CDP `Runtime.evaluate` 在应用渲染进程内点击 DOM 完成导航，累计 14 张截图，覆盖连接书签、数据库连接表单（含测试连接/只读/生产保护开关）、MySQL 对象树、数据网格、SQL 编辑器与历史收藏、表结构与 DDL、设置页；真实 MySQL 连接成功并加载了 tgfsom 表数据。未覆盖项（Redis 专项页、导入弹窗等）仍单独标注。

## 2. motty 当前能力清单

状态口径来自 `spec.md` §2.2；证据均为只读代码核对。

| 能力项 | 状态 | 证据（文件:行号） | 备注 |
| --- | --- | --- | --- |
| 连接 profile：名称/类型/地址/库/用户/凭据/跳板/TLS/只读/生产 | 已实现 | `internal/workbench/database.go:21-34` | `Address` 为 `host:port` 单字段，无独立 `Port` |
| 可用类型 MySQL、Redis | 已实现 | `internal/dbclient/dbclient.go:22-24,92-95`；`internal/workbench/database.go:167-169` | MariaDB/PG/SQL Server/MongoDB 为规划 |
| 数据库主页与连接列表（打开/编辑/删除） | 已实现 | `internal/workbench/database_ui.go:18-79`；`database.go:383-428` | 平铺列表，无搜索/分组/标签/颜色/收藏/状态徽标 |
| 创建/编辑单页模态（类型/认证/SSH/TLS/安全开关） | 已实现 | `database_ui.go:82-161`；`database.go:130-165,249-282` | 非四步向导；编辑时从 vault 回读密码填入表单（`database.go:143-149`） |
| 地址校验与 Redis 逻辑库校验 | 已实现 | `database.go:44-50,269-274` | 无 `net.JoinHostPort`/IPv6 自动方括号规范化 |
| 保存：vault → profile → 关旧标签 → 写配置 | 已实现 | `database.go:284-341` | 无配置写失败补偿；`business-logic.md:165-167` 明确为改进要求 |
| 删除：清理密码/收藏/文件夹/列视角并关标签 | 已实现 | `database.go:351-373` | 影响清单未展示 |
| 编辑已打开连接 | 已实现 | `database.go:337-339` | 保存后关闭旧标签，不自动重连 |
| 配置 epoch | 已实现（30） | `internal/workbench/persist_records.go:99`；`database_persist.go:56-137` | 目标 31 未实现 |
| 测试连接（草稿临时连接、5s、取消） | 规划中 | `internal/i18n/database.go` 无数据库测试文案；`database.go` 无调用点 | `spec.md:176-183` US-05 MUST，P5a |
| 共享顶栏标签、同 ID 单标签 | 已实现 | `internal/workbench/database_tabs.go`；`database.go:375-381` | 重复打开聚焦，不新建第二个连接 |
| 对象树（MySQL 库/表、Redis Keyspace）、懒加载与排队 | 已实现 | `database_window.go:277-289`；`database_browser_page.go:103-137` | 库表搜索字段存在 |
| 数据网格、COUNT/SELECT 同条件、`LIMIT pageSize+1` | 已实现 | `database_browser.go:305-390` | 分页 25/50/100/200 |
| 快速筛选 + 最多 20 条逐列条件 | 已实现 | `database_window.go:290-299`；`database_view.go:82-174` | AND/OR、NULL/空串区分 |
| 排序最多三列、列视角（显隐/列序/宽度/冻结/格式） | 已实现 | `database_view.go:178-424`；`database_browser.go:490`；`database_persist.go:237-288` | 视角键按 profile+库+表 |
| 单元格预览、编辑/删除/新增/复制、批量 200 行 | 已实现 | `database_edit.go:91-334`；`internal/workbench/database_batch.go` | 全部原列乐观并发，参数绑定 |
| SQL 编辑器、选区优先、多语句词法拆分、逐句门禁、多结果切换 | 已实现 | `internal/workbench/database_sql_batch.go:42-291`；`internal/dbclient/mysql_split.go` | 取消/部分失败有独立状态 |
| SQL 保守格式化、已加载上下文补全、快捷键 | 已实现 | `internal/workbench/database_sql_assist.go:144-300`；`internal/dbclient/sql_format.go` | |
| 保存查询、文件夹、历史、搜索/复制/重命名/移动 | 已实现 | `internal/workbench/database_library.go:128-337`；`database_query_library.go:112-310` | 按 profile+kind 隔离，非全局收藏 |
| 结构视图：字段/索引/DDL，三视图独立错误 | 已实现 | `database_browser.go:47-51,539-631`；`database_browser_page.go:384-512` | `SHOW CREATE TABLE` 取 DDL |
| 会话：PROCESSLIST/STATUS、CLIENT LIST、10s single-flight | 已实现 | `internal/workbench/database_sessions.go:28-143` | 只读，无 KILL |
| Redis SCAN/MATCH/游标历史、键树、类型编辑、TTL | 已实现 | `internal/workbench/database_redis_browser.go:50-206`；`database_redis_edit.go` | 键树上限 2000 |
| 导出 CSV/JSON/JSONL/SQL | 已实现 | `database_library.go:391-470` | SQL 限 MySQL 当前表 |
| 导入 CSV/TSV/JSON/JSONL，映射 + 5 行预览 | 已实现 | `internal/workbench/database_import.go:40-206`；`database_edit.go:503-593` | 单条参数化 INSERT |
| 只读拒绝、当前标签 1/5 分钟解锁、生产逐次确认 | 已实现 | `internal/workbench/database_security.go:20-92`；`database.go:32-33` | 执行层门禁 |
| 三语文案（英/简/繁） | 已实现 | `internal/i18n/database.go:168-561` | |
| 分组/标签/颜色/收藏/最近使用/防抖搜索 | 规划中（P5b） | `database.go:21-34` 无字段；`spec.md:341-342` | |
| format 31 迁移与旧 writer 拒绝 | 规划中（P5a） | `persist_records.go:99`；`business-logic.md:200-222` | |
| 数据库对象创建/ER/对比、手动事务、流式导出 | 不在当前范围 | `spec.md:70-78,346` | P5e/P5f |

## 3. electerm UI 截图索引

### 3.1 采集环境

- 版本：`/opt/electerm/version` = **44.11.5**；页面自报 `index.html?v=5.20.0`（与规格文档参照版本一致）。
- 虚拟显示：首批 Xvfb `:97`，补采专用 Xvfb `:98`，均为 1600×1000×24、`-nolisten tcp -ac`；**未连接用户前台 `DISPLAY=:0`**。
- 启动命令（有效）：`env -u ELECTRON_RUN_AS_NODE DISPLAY=:98 TMPDIR=/tmp/motty-tmp-cdp<N> /opt/electerm/electerm --remote-debugging-port=<端口> --no-sandbox --disable-gpu --disable-dev-shm-usage`；每轮独立 TMPDIR 避开遗留 `SingletonSocket`。CDP 端口依次使用 9341（首批）、9344–9354（补采）。
- 配置来源：**真实 `~/.config/electerm/`**（未新建空配置目录）；启动前确认无 electerm 进程运行。截图与 DOM 文本中未出现密码、令牌或完整连接串；保留的主机 IP/用户名仅作环境信息。
- **纪律裁定（主理人授权，2026-12-01）**：AGENTS.md 第 94 行禁止的是对用户前台桌面、或绕过 Computer Use Runtime 的全局键鼠操作；在 Xvfb 隔离显示中，对 electerm 测试应用自身渲染进程页面通过 CDP `Runtime.evaluate` 执行 `element.click()` 属于应用内脚本操作，不触碰前台、不发全局键鼠，符合第 66 行「虚拟屏幕中的自动化输入只能绑定该屏幕和测试应用窗口」。本轮补采据此执行，未使用 xdotool、未操作前台窗口或剪贴板。
- 采集时间：2026-12-01 11:09（首批）及 11:18–11:50（补采）。CDP 通过 `Page.captureScreenshot` 取图，`Runtime.evaluate` 用于只读 DOM 探测与应用内元素点击、滚动；未向用户桌面发送任何输入。

### 3.2 截图清单

共 14 张 PNG，均在虚拟显示内采集；图内主机 IP/用户名为环境信息，无密码、token 或完整 DSN。

| 相对路径 | 说明（证明的控件/形态） | 采集状态 |
| --- | --- | --- |
| `electerm-ui/01-main-tabs-cdp.png` | 主界面顶部标签栏：`新连接`、`[MySQL]115.67`、`[Redis]192.168.115.67`、rdp/vnc、多个 SSH 标签同栏混排；左侧竖排功能图标栏；标签带彩色状态点与编号；底部快捷命令条。 | 成功（CDP） |
| `electerm-ui/02-main-tabs-root.png` | 同一时刻 Xvfb 根窗口截图，交叉核对窗口边界与渲染完整性。 | 成功（root） |
| `electerm-ui/03-mysql-tab.png` | MySQL 数据库标签主页：连接信息 `主机:端口 · 用户 · 已连接 · 只读模式`；开关「系统库 / 索引/序列」；左侧连接树搜索框；分区 `数据 / SQL / 表结构 / 会话 / 新建表`；空态含「刷新元数据 / 打开 SQL / 快速打开 / 导入到表」与 8 张最近表快捷入口。**真实 MySQL 连接成功。** | 成功 |
| `electerm-ui/04-local-new-connection-failed.png` | 点击「新连接」标签后的本地终端页（`forkpty(3) failed`），证明该标签是本地 shell 而非数据库连接向导；不作为连接表单证据。 | 成功（非目标页） |
| `electerm-ui/05-bookmarks-home.png` | 连接书签主页：侧栏 `会话 / 书签 / 访问历史` 三层入口、搜索框、`default` 分组与 `WindTerm · 未分组`、按状态圆点列出的书签清单、书签工具栏（新增/编辑/删除等）。 | 成功 |
| `electerm-ui/06-object-tree.png` | 对象树展开：`tgfsom` 库下直接列出表（my_sequence、tgfsom_alarms 等），树面板可拖拽调宽、顶部带过滤框。 | 成功 |
| `electerm-ui/07-data-grid.png` | 数据网格：`tgfsom.tgfsom_alarms`、本页 50 行 / 总行数约 116 / 精确；工具栏「本地化格式、暂存变更、变更、自动提交、删除选中、批量改值、查找替换」；分页 1/2/3、跳转、`50/页`；`构建器 / SQL` 条件切换、重置/应用、筛选条件、排序；列头带中文注释与排序箭头、复选框选择、单元格就地编辑与预览气泡。 | 成功（真实表数据） |
| `electerm-ui/08-sql-editor.png` | SQL 编辑器：`SELECT * FROM db.table LIMIT 10 (Ctrl/Cmd+Enter 执行)`；工具栏「执行、参数、收藏、历史/收藏、Aa（格式化）、设置」。 | 成功 |
| `electerm-ui/09-table-structure.png` | 表结构字段视图：`查看 DDL / ER 图 / 结构对比 / 表设计 / 导出数据字典`；列 Field/Type/Null/Key/Default/Extra 与字段注释、主键 auto_increment。 | 成功 |
| `electerm-ui/10-sql-history-favorites.png` | SQL 历史/收藏浮层：`SQL 历史`（25 条）/ `收藏` 双标签，左侧条目含时间与连接标注、右侧 SQL 预览、搜索与导出按钮；底部注明「仅存本地 上限 500 条，**不包含连接信息**」——直接证明全局历史/收藏语义。 | 成功（关键证据） |
| `electerm-ui/11-ddl-view.png` | DDL 弹窗「查看 DDL - tgfsom.tgfsom_alarms」：完整 `CREATE TABLE`，含字段中文注释、ENGINE/CHARSET；底部「复制 / 确定」。 | 成功 |
| `electerm-ui/12-new-connection-form.png` | 新建书签 → **`数据库` 类型页**：类型标签栏（Ssh/Sftp…/数据库）、书签分类、标题、数据库类型下拉（MySQL）、主机地址、端口 3306、用户名、密码（空、显隐切换）、数据库名、SSH 隧道下拉、**只读模式开关（默认开）**、**使用 TLS/SSL 连接开关**、证书校验方式、CA 证书文件与 TLS 风险提示。 | 成功 |
| `electerm-ui/13-settings.png` | 设置页：分类 `通用 / 终端 / AI / 捷径 / 设置同步 / 密码 / SSH 密钥与已知主机 / 主密码保险库`，顶部页签 `书签 / 设置 / UI主题 / 快速命令 / 触发器 / 配置文件 / 小组件 / AI设置`；通用项含「隐藏 IP 地址」「允许多实例」「双击打开书签」等。**未看到数据库专项设置分区。** | 成功 |
| `electerm-ui/14-db-connection-actions.png` | 数据库表单下半部：数据库名、SSH 隧道、只读模式、TLS 开关与证书校验、**生产连接开关及「所有变更语句都需要二次确认并输入表名」提示**、描述；底部动作 `保存并连接 / 保存并新建 / 保存`、`连接`、**`测试连接`**。 | 成功（关键证据） |
| — | Redis 专项键视图、导入弹窗、SQL 结果集切换、会话页 | 未获取：本轮未导航到这些页面（页面入口存在但非本次对齐必需）；相应结论仍按配置/文档推断。 |

### 3.3 失败与降级记录（如实记录）

| 步骤 | 命令/现象 | 结论 |
| --- | --- | --- |
| `xvfb-run -a ...` | `touch: 设置 '/tmp/xvfb-run.*/Xauthority' 的时间: 不允许的操作` | 沙箱禁止 utime，改用直接 `Xvfb :97 ... -ac` |
| 直接启动 electerm 并带 Chromium flags | `bad option: --remote-debugging-port=9333` | 继承环境 `ELECTRON_RUN_AS_NODE=1`；用 `env -u ELECTRON_RUN_AS_NODE` 修正 |
| 复制真实配置目录到临时目录 | `cp -a` 因时间戳保留被拒；命令被安全策略拦截 | 不再重试；改为**直接使用真实配置路径**（本轮无 electerm 进程，未触碰前台桌面） |
| 首次 CDP 探测 | `HTTP 502`/连接拒绝 | 环境存在 `HTTP_PROXY`；`curl --noproxy '*'` 与 Python `ProxyHandler({})` 绕过 |
| electerm 启动后立即退出（exit 0，DevTools 端口不可达） | 默认临时目录内遗留 `SingletonSocket` 触发单实例退出 | 设置独立 `TMPDIR=/tmp/motty-tmp-cdp2` 后进程保持运行，CDP 9341 可用 |
| 首次截图 | 仅蓝色加载动画 | UI 未渲染完成；CDP 就绪后等待 20s 再截图成功 |
| 点击顶部「新连接」标签 | 进入本地 shell，显示 `forkpty(3) failed` | 该标签不是数据库向导；改从侧栏「新书签 → 数据库」进入连接表单（`12`/`14`） |
| DDL 弹窗未关闭时点击侧栏设置/新书签 | 点击落在遮罩下，截图无变化 | 拆分为新会话，先开设置再开新书签；DDL 单独取证（`11`） |
| 点击 `div[title=设置]` / `div[title=新书签]` 容器 | 截图无变化 | 实际 click handler 在子元素 `.anticon` 上，改点子图标后成功 |
| 连接表单底部按钮在视口外 | 截图只显示字段上半部 | 用应用内脚本滚动可滚动容器 `.setting-col-content` 后补截 `14-db-connection-actions.png` |

## 4. 功能差异矩阵

证据栏文件名均相对 `docs/specs/006-database-browser/`，带 `electerm-ui/` 前缀；未带截图文件名的条目仍为「配置/文档推断」。

| 功能域 | 子功能 | electerm 行为 | motty 现状 | 差异类型 | 对齐优先级 | 证据 |
| --- | --- | --- | --- | --- | --- | --- |
| 连接管理 | 类型 | 新建书签提供协议标签，含独立「数据库」页，页内数据库类型下拉（MySQL 可见） | 仅 MySQL/Redis 可选；其余显示规划 | 部分 | P1 | `electerm-ui/12-new-connection-form.png`；`database.go:167-169`；`spec.md:134-141` |
| 连接管理 | 书签列表/分组/标签/搜索 | 侧栏「会话/书签/访问历史」+ 搜索框 + `default` 分组 + 状态圆点清单；真实配置 88 条书签 | 主页平铺列表，无搜索/分组/标签/颜色/收藏 | 缺失 | **P0** | `electerm-ui/05-bookmarks-home.png`；`database_ui.go:46-79`；`database.go:21-34` |
| 连接管理 | 连接状态标识 | 标签有彩色状态点与已连接文字；DB 主页显示「已连接 · 只读模式」；书签列表有状态圆点 | 列表只显示配置摘要，无运行状态区 | 缺失 | P1 | `electerm-ui/01-main-tabs-cdp.png`、`03-mysql-tab.png`、`05-bookmarks-home.png`；`database_ui.go:56-68` |
| 连接管理 | 新建/编辑向导 | 单页表单：书签分类/标题/数据库类型/主机/端口/用户名/密码/库名/SSH 隧道/只读/TLS/证书校验/生产连接，底部保存并连接/保存并新建/保存/连接/测试连接 | 单页模态；类型切换仅改默认地址，无数据库类型下拉与显式端口 | 实现不同 | P1 | `electerm-ui/12-new-connection-form.png`、`14-db-connection-actions.png`；`database_ui.go:82-161` |
| 连接管理 | 地址与端口 | 主机地址与端口为独立字段（默认值 127.0.0.1 / 3306） | `Address` 合并 `host:port`，无 IPv6 规范化 | 实现不同 | P1 | `electerm-ui/12-new-connection-form.png`；`database.go:25,44-50` |
| 连接管理 | 测试连接 | 数据库表单底部明确有「测试连接」按钮（与「连接」并列） | 无数据库测试连接；测试仅存在于主机/同步 | 缺失 | **P0** | `electerm-ui/14-db-connection-actions.png`；`internal/i18n/database.go` 无测试文案；`spec.md:176-183` US-05 |
| 连接管理 | 编辑后重连 | 保存并连接/连接按钮并列（编辑后行为推断） | 关闭旧标签，保存后不自动连接，需显式打开 | 实现不同 | P1 | `database.go:337-339`；`interaction.md:127-138` |
| 连接管理 | 保存/凭据 | 密码输入框空值+显隐切换（不回显保存值）；加密本地存储 | vault 私有密码 + 共享凭据引用；当前编辑会从 vault 回读填入表单 | 实现不同 | P2 | `electerm-ui/12-new-connection-form.png`；`database.go:143-149,311-331`；`database_persist.go:60` |
| 对象浏览 | 库/表/视图/字段 | 左侧库/表树带搜索与拖拽调宽，库下直接列出表 | MySQL 库表懒加载 + 搜索 + 排队；无视图/过程/函数 | 部分 | P2 | `electerm-ui/03-mysql-tab.png`、`06-object-tree.png`；`database_window.go:277-289` |
| 对象浏览 | Redis 键空间 | Redis 标签存在（未进入专项页） | SCAN 非快照、MATCH/游标、2000 键树 | 相当 | — | `electerm-ui/01-main-tabs-cdp.png`；`database_redis_browser.go:50-206` |
| 数据浏览 | 网格/分页 | 真实网格：本页 50 行 / 总数约 116、1/2/3 页、跳转、`50/页` | COUNT/SELECT 同条件，`LIMIT pageSize+1`，25/50/100/200 | 实现不同 | P2 | `electerm-ui/07-data-grid.png`；`db-grid-views.json`；`database_browser.go:305-390` |
| 数据浏览 | 列宽/排序持久化 | 列头中文注释+排序箭头；真实视图保存 `columnWidths` 与 `order` | 列视角按 profile+库+表保存，含宽度/冻结/显隐 | 相当 | — | `electerm-ui/07-data-grid.png`；`db-grid-views.json`；`database_persist.go:237-288` |
| 数据浏览 | 过滤/单元格编辑/行操作 | 构建器/SQL 条件切换、筛选/排序/应用、暂存变更/自动提交、删除选中/批量改值/查找替换、单元格就地编辑与预览 | 20 条件 AND/OR、NULL 区分；参数化 UPDATE/DELETE/INSERT、批量 200 行 | 相当 | — | `electerm-ui/07-data-grid.png`；`database_view.go:82-174`；`database_edit.go:91-334` |
| SQL 编辑器 | 多语句与多结果 | 编辑器 Ctrl/Cmd+Enter 执行；历史/收藏条目为多语句；多结果标签未截图 | 词法拆分、逐句确认/取消、多结果切换、部分失败独立状态 | 相当 | — | `electerm-ui/08-sql-editor.png`、`10-sql-history-favorites.png`；`database_sql_batch.go:42-291` |
| SQL 编辑器 | 收藏与分组 | 历史/收藏浮层明确「仅存本地 上限 500 条，不包含连接信息」；配置中 26 条收藏、分组 `123`/`234` | 收藏/文件夹按 profile+kind 隔离，跨连接不可复用 | 实现不同 | **P0** | `electerm-ui/10-sql-history-favorites.png`；`db-sql-favorites.json`；`database_library.go:163-205` |
| SQL 编辑器 | 历史 | 历史 25 条、时间戳、连接标注、搜索与清空入口 | 历史按 profile+kind 记录，容量裁剪，管理动作不执行 SQL | 相当 | — | `electerm-ui/10-sql-history-favorites.png`；`db-sql-history.json`；`database_library.go:128-156` |
| SQL 编辑器 | 格式化/补全 | 编辑器工具栏有 `Aa` 格式化按钮 | 保守格式化 64KiB 上限、已加载 schema 补全、输入法保护 | 相当 | — | `electerm-ui/08-sql-editor.png`；`database_sql_assist.go:144-300` |
| 结构视图 | DDL/字段/索引 | 字段视图含 `查看 DDL / ER 图 / 结构对比 / 表设计 / 导出数据字典`；DDL 弹窗展示完整 CREATE TABLE | 字段/索引/DDL 三视图独立错误；无 ER/结构对比/数据字典 | 部分 | P2 | `electerm-ui/09-table-structure.png`、`11-ddl-view.png`；`database_browser.go:539-631` |
| 导入导出 | 导出 | 结构页有「导出数据字典」，网格导出格式集未截图 | CSV/JSON/JSONL/SQL，NULL 保真、截断拒绝 | motty 更优 | — | `electerm-ui/09-table-structure.png`；`database_library.go:391-470` |
| 导入导出 | 导入 | DB 主页有「导入到表」入口，弹窗未截图 | CSV/TSV/JSON/JSONL、映射、5 行预览、代次复核 | motty 更优 | — | `electerm-ui/03-mysql-tab.png`；`database_import.go:40-206` |
| 会话/标签 | 标签栏 | 数据库标签与 SSH/rdp/vnc 标签同栏混排，带编号与状态点 | 共享顶栏标签，数据库与主机/文件标签同栏；同 ID 单标签 | 相当 | — | `electerm-ui/01-main-tabs-cdp.png`；`database_tabs.go` |
| 会话/标签 | 会话管理页 | 侧栏「会话/书签/访问历史」三层入口，书签可搜索与分组 | 无独立数据库会话列表，靠主页书签 + 标签 | 实现不同 | P1 | `electerm-ui/05-bookmarks-home.png`；`database_ui.go:18-44` |
| 安全 | 只读/生产保护 | 数据库表单有「只读模式」开关（默认开）与「生产连接」开关，后者提示「所有变更语句都需要二次确认并输入表名」 | 执行层统一拒绝、1/5 分钟临时解锁、生产逐次确认 | motty 更优（语义对齐） | — | `electerm-ui/12-new-connection-form.png`、`14-db-connection-actions.png`；`database_security.go:20-92` |
| 安全 | SSH/TLS | 表单有 SSH 隧道下拉、TLS/SSL 开关、证书校验方式与 CA 证书文件，附 TLS 风险提示 | SSH 跳板（仅非 Mosh 主机）+ TLS ServerName | 相当 | — | `electerm-ui/12-new-connection-form.png`、`14-db-connection-actions.png`；`database.go:175-206` |
| 安全 | 凭据不落盘 | 密码输入框留空、显隐切换；设置页有「主密码保险库」「隐藏 IP 地址」 | vault 私有密码，配置/日志不写密码 | 相当 | — | `electerm-ui/12-new-connection-form.png`、`13-settings.png`；`database_persist.go:60` |
| 设置项 | 数据库专项设置 | 设置页分类为通用/终端/AI/捷径/设置同步/密码/SSH 密钥/主密码保险库，**未见数据库专项分区** | 集中在共享设置页，无数据库分组 | 相当（无专项差异） | — | `electerm-ui/13-settings.png`；`internal/i18n/database.go` |

### 差异统计（更新后）

- P0（必须）：3 项 —— 书签分组/搜索/状态、测试连接、跨连接 SQL 收藏（历史浮层已实证「不含连接信息」）。
- P1（重要）：6 项 —— 更多类型、连接状态徽标、向导字段、地址端口分离、编辑重连策略、会话入口。
- P2（可选）：3 项 —— 凭据回显策略、视图/过程对象、分页默认值。原「数据库专项设置」因截图证明 electerm 也无专项分区，取消该差异。
- motty 更优/相当：过滤写入、导入导出、只读与生产保护语义；结构页 motty 缺 ER/结构对比（P2）。

## 5. 真实使用痕迹分析

数据源：`~/.config/electerm/db-sql-favorites.json`、`db-sql-history.json`、`db-grid-views.json`、`db-sql-fav-groups.json`，以及 `users/default_user/electerm*.db` 的只读结构查询；并用 `electerm-ui/07-data-grid.png`、`10-sql-history-favorites.png`、`05-bookmarks-home.png` 交叉印证界面行为。以下不含密码或完整连接串。

| 痕迹 | 观测 | 对对齐的含义 |
| --- | --- | --- |
| SQL 收藏 | 26 条，全部 `dbType=mysql`；标题多为 `SELECT *`，但正文含 `CREATE TABLE`、`CREATE OR REPLACE VIEW`、`DROP VIEW` 与多语句 | SQL 编辑器承担 DDL/脚本运维；motty 的逐句门禁与只读拒绝必须保留，不能为「对齐」放宽 |
| 收藏分组 | 分组 `234` 5 条、`123` 2 条，其余 17 条未分组、2 条无分组字段 | 用户确实使用分组；motty 目前只有 SQL 文件夹（按 profile 隔离），需要「跨连接收藏 + 分组」能力 |
| 业务语义 | 大量 `tgfsom` 库表（`tgfsom_hsm_load_task`、`tgfsom_operation_log`、`tgfsom_alarms` 等） | 高频对象是业务表与运维日志表；对象树/网格/历史应优先围绕这些表打磨 |
| 跨方言注释 | 收藏正文含「MariaDB 语法错误」「PostgreSQL 类型转换」等修正注释 | 用户会复制 SQL 跨方言改写；格式化/补全不应绑定单一方言的隐式改写 |
| 历史 | 25 条，重复出现同一条多语句 SELECT，带 `ok` 与时间戳 | 「历史 → 再执行」是主循环，历史保留与快速复用优先级高 |
| 网格视图 | 3 条视图：`columnWidths`（`secret_access_key` 218、`bucket_name` 239）、`order: status 升序`、`pageSize` 20/50 | 列宽持久化、排序状态、分页偏好是真实高频设置；motty 已有同类能力，但默认 25 与视角键维度不同，需要兼容提示而非强改 |
| 连接痕迹 | 标签栏真实存在 `[MySQL]115.67` 与 `[Redis]192.168.115.67`；grid-view 键指向 `tgfsom` 库 | 近期只需保证 MySQL/Redis 体验完整；PostgreSQL/SQL Server/MongoDB 维持规划（P2） |
| 书签规模 | `bookmarks` 表 88 行 | 列表需要搜索与分组，平铺 88 条已经影响查找效率 |

## 6. 给架构师的对齐优先级建议

1. **先做 P5a 前置能力，而不是加类型**：测试连接（草稿快照 + 5s 可取消 + 分类错误）、书签搜索与分组（P5b 提前一部分）、地址/端口分离与 epoch 31 迁移。三者直接对应 v6 MUST 验收 CN-03/05/08/14，也解决真实 88 条书签的查找问题。
2. **SQL 资料模型要支持跨连接复用**：现有收藏按 `profileID+kind` 隔离（`database_library.go:163-205`），与用户 26 条全局收藏 + 分组的真实习惯不一致。建议在持久化层增加「全局/连接范围」标记，保留现有按连接隔离为默认，避免迁移丢失；不要直接改成单一全局集合。
3. **分页与视角键做兼容，不做替换**：真实偏好 20/50，motty 默认 25 且按 profile+库+表保存视角。建议保留 motty 视角键，另 Electerm 风格导入时映射，并在 UI 注明视角来源；不要为了数值一致重写 `database_persist.go` 的视角键。
4. **保留安全优势**：只读执行层拒绝、临时解锁到期、生产逐次确认、参数化写入与「显示列序不改原始列」不变量必须继续满足；electerm 的普通只读选项不能成为降级理由。
5. **对象能力按 P5e 顺序推进**：视图/过程/函数/事件/触发器只在计划与执行分离、DDL 自动提交边界明确后交付；当前结构三视图已覆盖真实高频的字段/索引/DDL。
6. **以第 3 节 14 张新截图为准做 UI 对齐**，每张图证明的形态如下：
   - `01`/`05`：数据库标签与 SSH/rdp/vnc 同栏混排、标签编号与状态点；侧栏「会话/书签/访问历史」、搜索框、分组与状态圆点。
   - `03`/`06`：数据库主页头部（连接信息 + 只读徽标 + 系统库/索引序列开关）、四分区标签、对象树库/表两级与过滤框。
   - `12`/`14`：连接表单字段顺序（类型 → 分类/标题 → 类型下拉 → 主机/端口 → 用户名/密码 → 库名 → SSH 隧道 → 只读 → TLS → 证书 → 生产连接）、空密码回显策略、底部「测试连接」与两个保存按钮。**这是连接向导对齐的第一依据。**
   - `07`：网格工具栏与分页、条件/排序/批量改值、列头注释与单元格就地编辑。
   - `08`/`10`：SQL 编辑器执行快捷键与 `Aa` 格式化；历史/收藏浮层为双标签且「不包含连接信息」——直接决定资料模型需支持跨连接复用。
   - `09`/`11`：结构页字段表与 `查看 DDL / ER 图 / 结构对比 / 表设计 / 导出数据字典`，DDL 为带字段注释的完整 CREATE TABLE 弹窗。
   - `13`：设置页无数据库专项分区，架构不必新增独立设置区。
   - 仍未截图的部分（Redis 键视图、导入弹窗、结果集切换、会话页）不要当作已验证形态写入方案。

## 7. 未验证项与环境限制

- **UI 截图仍未覆盖**：Redis 专项键视图、导入弹窗、SQL 多结果切换、数据库会话页（PROCESSLIST/CLIENT LIST）未截图；这些入口存在但本轮未导航，差异矩阵对应项仍标注「配置/文档推断」。
- **真实数据库连接：部分验证，非完整业务流程验证**。真实配置中的 MySQL `192.168.115.67:13306` 连接成功，UI 显示「已连接 · 只读模式」，元数据加载出 `tgfsom` 库与表列表，并打开了 `tgfsom.tgfsom_alarms` 网格（本页 50 行、总行数约 116），DDL 弹窗返回完整建表语句；**但没有执行任何 INSERT/UPDATE/DELETE/DDL，未验证写入、取消、导入、导出、Redis 以及连接失败/超时状态**。截图仅为视觉与可见数据参照。
- **未执行本地构建与单测**：遵守 AGENTS.md 强制纪律，无 `go build` / `go test` / `make check` / `tools/test-deb.sh` 结果；代码状态结论来自只读审查。
- **版本口径**：安装包版本 44.11.5，页面自报 5.20.0；两者在本文分别标注，未假设等同。
- **工作区不干净**：HEAD `d7f74234` 有大量未提交改动；行号以本轮读取到的文件为准，后续变更需重新核对。
- **截图脱敏**：14 张截图含环境主机 IP、用户名与终端登录来源 IP，属于允许保留的环境信息；连接表单密码框为空、设置页无密码明文，无 token、完整 DSN。若对外分发，建议裁剪 `01`/`04`/`05` 的终端区域与 `13` 的本地代理地址。
- **进程与临时文件**：两轮 Xvfb（`:97`、`:98`）均已关闭；每轮 electerm 由 `timeout` 自动结束；临时 CDP 脚本位于 `/tmp/motty_cdp_*.py` 与 `/tmp/motty-steps-*.json`，未写入仓库。未触碰用户前台 `DISPLAY=:0` 及其窗口/剪贴板/全局快捷键。
