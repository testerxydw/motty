# 数据库功能对齐方案（motty ← electerm）

> 状态：**用户已于 2026-12-01 按建议拍板 G.1–G.7，批准基线并进入 P5a 实施**。P5a 起按切片推进，每个切片须经 CI 构建打包 + deb 安装后验收（见 F、E 节）。P5e（ER 图/结构对比/数据字典/新建表）按 G.4 决定不纳入本轮，需再次拍板才启动。
> 输入：`spec.md` v6、`interaction.md`、`business-logic.md`、`wireframes.md`、`implementation-plan.md`、`competitive-analysis.md`、`architecture-current.dot`/`architecture-target.dot`、`docs/performance-audit.md`，以及 `electerm-ui/*.png` 14 张虚拟显示 CDP 截图。
> 证据口径：每个结论标注截图文件名、规格章节或 `文件:行号`。截图只证明**当时可见状态与控件形态**，不证明根因、写入行为或全量功能；未截图页面按「推断」处理，不写成已验证。
> 强制纪律：本地不执行 `go build` / `go test` / `make check` / `tools/test-deb.sh`（`AGENTS.md:59-68`）；交付证据只能来自 GitHub Actions 产物 deb 安装后的功能/UI/性能验收。所有数据库逻辑放独立文件，共享文件只做白名单最小适配（`AGENTS.md:19-32`）。

---

## A. 对齐范围与优先级

### A.1 P0 / P1 / P2 范围表

依据 `competitive-analysis.md` §4 差异矩阵（行号见「证据」列）。P0 三项为必须；P1 为重要但可与 P0 并行或随后；P2 为可选/需拍板。

| 优先级 | 编号 | 差异项 | 证据 | 本轮动作 |
| --- | --- | --- | --- | --- |
| **P0** | P0-1 | 书签分组 / 搜索 / 状态徽标（真实 88 条书签） | `competitive-analysis.md:106`；`electerm-ui/05-bookmarks-home.png`；`database_ui.go:46-79`、`database.go:21-34`；`competitive-analysis.md:152` | 分组、标签、收藏、150ms 防抖搜索、运行状态圆点；配置徽标与运行徽标分离 |
| **P0** | P0-2 | 测试连接（草稿临时连接、5s、可取消、分类错误） | `competitive-analysis.md:110`；`electerm-ui/14-db-connection-actions.png`；`spec.md:176-183` US-05、`spec.md:308` CN-08；`internal/i18n/database.go` 无测试文案 | 新增独立测试文件 + 状态机；不保存、不开标签、不写历史 |
| **P0** | P0-3 | SQL 收藏跨连接复用（全局/连接范围标记） | `competitive-analysis.md:119`；`electerm-ui/10-sql-history-favorites.png` 底部「仅存本地 上限 500 条，不包含连接信息」；26 条真实收藏（`competitive-analysis.md:145-146`）；`database_library.go:163-205,209-233` | 增加 `scope` 标记，旧记录默认按连接范围，**不迁移、不丢数据** |
| P1 | P1-1 | 类型标签行与数据库类型下拉 | `competitive-analysis.md:105`；`electerm-ui/12-new-connection-form.png`（Ssh/Sftp…/数据库 标签行） | 表单顶部增加类型上下文条；**不把四步向导改成单页**（见 A.3） |
| P1 | P1-2 | 连接状态标识（标签/主页/列表） | `competitive-analysis.md:107`；`electerm-ui/01-main-tabs-cdp.png`、`03-mysql-tab.png`、`05-bookmarks-home.png` | 复用 `database_tabs.go:10-167` 的标签入口，状态只来自当前进程 |
| P1 | P1-3 | 字段顺序、地址与端口分离、IPv6 规范化 | `competitive-analysis.md:108-109`；`electerm-ui/12-new-connection-form.png`；`database.go:25,44-50,249-282` | 草稿拆 Host/Port，保存 `net.JoinHostPort`；epoch 31 迁移 |
| P1 | P1-4 | 编辑后连接策略 | `competitive-analysis.md:111`；`database.go:337-339`；`interaction.md:127-138` | 保留「关闭旧标签 + 显式打开」；不实现含混自动重连 |
| P1 | P1-5 | 会话/书签入口层级 | `competitive-analysis.md:126`；`electerm-ui/05-bookmarks-home.png` | 在数据库主页加「会话 / 书签 / 访问历史」同级入口；不新增独立原生窗口 |
| P2 | P2-1 | 凭据回显策略 | `competitive-analysis.md:112`；`electerm-ui/12-new-connection-form.png` 空密码框；`database.go:143-149` 当前会回读 | 按 `spec.md:172`、`interaction.md:82` 改为不回显；需确认用户依赖（G.5） |
| P2 | P2-2 | 视图/过程/函数对象树 | `competitive-analysis.md:113`；`electerm-ui/06-object-tree.png` 仅库/表两级 | 不纳入本轮；`spec.md:345` P5e |
| P2 | P2-3 | 分页默认值与视角兼容 | `competitive-analysis.md:115,150`；`electerm-ui/07-data-grid.png` 50/页；`database_browser_page.go:261` 为 25/50/100/200 | 保留 25 出厂默认；新增 20 兼容项并标注视角来源，不重写视角键 |

### A.2 保持项（motty 更优，**禁止对齐时降级**）

| 保持项 | 不可退让的不变量 | 证据 |
| --- | --- | --- |
| 过滤与参数化写入 | 最多 20 条件 AND/OR + NULL/空串区分；全部原列 `<=> ?` 乐观并发；批量仅当前页 200 行；标识符按方言引用 | `database_view.go:82-174`；`database_edit.go:91-334`；`business-logic.md:248,274-277`；`AGENTS.md:14` |
| 导出 | CSV/JSON/JSONL/SQL，NULL 保真、截断拒绝、10000 行/16 MiB 预算 | `database_library.go:391-470`；`spec.md:334` |
| 导入 | 4 MiB/1000 行/64 列/64 KiB，映射 + 5 行预览 + 代次复核，参数化单条 INSERT | `database_import.go:40-206`；`database_edit.go:503-593`；`spec.md:335` |
| 只读 / 生产保护 | 执行层统一拒绝、当前标签 1/5 分钟解锁、生产逐次确认；electerm 的普通开关不能成为放宽理由 | `database_security.go:20-92`；`database.go:32-33`；`competitive-analysis.md:12,127` |
| SQL 多语句门禁 | 选区优先、词法拆分、逐句确认/取消、多结果与部分失败隔离 | `database_sql_batch.go:42-291`；`internal/dbclient/mysql_split.go` |
| 会话只读 | PROCESSLIST/STATUS、CLIENT LIST，single-flight 10s，无 KILL | `database_sessions.go:28-143`；`spec.md:329` |

### A.3 明确**不对齐**的差异及理由

| 差异 | 不对齐理由 | 证据 |
| --- | --- | --- |
| 设置页数据库专项分区 | `13-settings.png` 证明 electerm 自身也无该分区，差异矩阵已取消 | `competitive-analysis.md:130,136`；`electerm-ui/13-settings.png` |
| electerm 暗色主题、品牌图标、颜色 | 只对齐**信息架构、控件层级、交互路径**；视觉沿用 Motty/Viva 令牌与明暗主题 | `wireframes.md:30-48`；`spec.md:283-285` |
| 单页连接向导 / 四按钮（保存并连接、保存并新建、连接、测试连接） | v6 规定类型先行四步向导，保存与连接解耦；只对齐字段顺序与「测试连接」可见性，「保存并连接」语义由「保存后打开」开关承载，是否新增快捷按钮列为 G.3 | `spec.md:163-174,191-192`；`interaction.md:6.1`；`electerm-ui/14-db-connection-actions.png` |
| 只读默认开（electerm）vs 默认关（motty 规格） | 涉及行为变更，本轮不改默认值，仅对齐文案与警示；列为 G.1 拍板 | `electerm-ui/12-new-connection-form.png`；`interaction.md:77` |
| ER 图 / 结构对比 / 表设计 / 导出数据字典 | 属 P5e 对象能力；本轮不渲染假按钮，避免伪造可用入口 | `electerm-ui/09-table-structure.png`；`spec.md:345`；`implementation-plan.md:170-175` |
| Redis 专项键视图、导入弹窗、SQL 多结果切换、会话页 | 截图未获取，结论只能按配置/文档推断，不得写成已验证形态 | `competitive-analysis.md:82,173` |
| 「AI 智能创建书签」、electerm 书签颜色点阵 | 非数据库对齐范围；状态点仅用于连接运行状态 | `electerm-ui/12-new-connection-form.png`；`interaction.md:174-177` |

---

## B. UI 对齐方案（逐截图、逐控件）

通用规则：`electerm-ui/*.png` 用于控件形态与层级；布局令牌取 `wireframes.md:30-48` 与 `host_form_scroll.go:9-100`（滚动、tab ring、reveal、焦点环）。i18n 新增键全部落在 `internal/i18n/database.go` 的 `DatabaseMessages`（三语表位于同文件 `165 / 306 / 447` 行），键名与占位符三语一致（`AGENTS.md:17`）。

### B.1 连接信息条与分区标签（`03-mysql-tab.png`、`07-data-grid.png`）

| electerm 控件形态（截图 + 可见文字/位置） | motty 现状（文件:行号） | 对齐目标 | 布局与状态规格 | 交互与键盘路由 | 文案键（i18n 三语） |
| --- | --- | --- | --- | --- | --- |
| `03`/`07` 顶部第二行 `连接信息:` + `192.168.115.67:13306 · root · 已连接 · 只读模式`；同行右部开关 `系统库`、`索引/序列` 与圆形刷新按钮 | 标签标题由 `database_tabs.go:143` 生成；连接态在 `database_window.go`；无独立信息条 | 在共享标签内增加**只读信息条**，不改顶栏标签结构 | 单行，高 32；左：类型图标 + host:port + 用户名 + 状态文字；安全徽标用图标+文字；右：系统库/索引序列开关 + 刷新。窄窗口换行但不隐藏状态与只读标识 | 开关 Tab 可达；刷新按钮不等同重连；连接中显示 Connecting，不显示假「已连接」 | `ConnectionInfoFmt`、`ShowSystemDB`、`ShowIndexesSequences`、`RefreshMeta` |
| `03`/`07` 分区 `数据 / SQL / 表结构 / 会话 / + 新建表`，当前分区蓝色下划线 | 工作区四分区已实现（`spec.md:246-259`）；`+ 新建表` 未实现 | 保留四分区；`+ 新建表` 本轮**不渲染**（P5e，A.3） | 标签条固定在工作区顶部；激活项 2px 下划线 + 加粗，不只用颜色；规划项不出现 | 左右方向键切换分区；Tab 顺序 = 视觉顺序；切换分区不丢另一分区草稿 | `PartitionData`、`PartitionSQL`、`PartitionStructure`、`PartitionSessions` |
| `03` 空态卡片：`还没有选中表`、`刷新元数据`、`打开 SQL`、`快速打开`、`导入到表 ▾`，下方 `已加载元数据缓存 8 张` + 8 个表快捷 chip | motty 空页 `database_ui.go:36-39` 只有通用空态 | 数据分区未选表时复用该信息架构 | 卡片居中，宽 ≤ 560；动作 4 个固定顺序；最近表按 `LastOpenedAt` 取 8（`database.go` 待新增字段）；权限错误时不显示该空态 | 每个 chip Enter 直接选表；`导入到表` 走已实现导入（`database_import.go:40-206`），不新增假入口 | `NoTableSelected`、`RefreshMeta`、`OpenSQL`、`QuickOpen`、`ImportToTableFmt`、`RecentTablesFmt` |

### B.2 数据网格：工具栏、条件区、列头、分页、单元格编辑（`07-data-grid.png`）

 electerm 实测对象：`tgfsom.tgfsom_alarms`，`本页50行`、`总行数(约) 116`、`精确`；工具栏 `本地化模式`、`暂存变更`、`变更`、`自动提交`、`查找替换`、`导出`、`50/页`、分页 `1/2/3`、`第1页`；条件区 `构建器|SQL`、`配置`、`应用`、`添加条件`、`排序 无`；列头 `alarm_id 告警id`、`alarm_type 告警类型` 等带中文注释与排序箭头；复选框列；底部 `请选择要编辑的单元格`；状态栏 `快捷命令`、tail 日志、`UTF-8`。

| electerm 控件形态（截图 + 可见文字/位置） | motty 现状（文件:行号） | 对齐目标 | 布局与状态规格 | 交互与键盘路由 | 文案键（i18n 三语） |
| --- | --- | --- | --- | --- | --- |
| `07` 表名 + `本页50行` + `总行数(约) 116` + `精确` | `database_browser.go:305-390` COUNT/SELECT 同条件（精确计数）；`database_browser_page.go:261` `ShowTotal: true` | 增加「约/精确」来源标记与每页行数显示 | 表名独占首行；计数区第二行；`约` 只是 electerm 的显示前缀，motty 现有 COUNT 已是同条件精确值，**不把精确结果降级为估算**；「精确」按钮只在需要刷新计数时显示 | 计数刷新跟随查询完成，不用独立 Loading 覆盖表格 | `RowsThisPageFmt`、`RowsTotalApproxFmt`、`Exact` |
| `07` 工具栏 `本地化模式 / 暂存变更 / 变更 / 自动提交 / 查找替换 / 导出` | 25/50/100/200 分页与条件已实现（`database_browser_page.go:261`）；暂存/自动提交为 motty 未实现的写状态 | **已实现控件按截图位置排布**；`暂存变更`/`自动提交` 本轮不实现为可点击按钮，避免虚假原子性（A.3、`spec.md:78`） | 顺序：表名 → 计数 → 过滤输入 → 列设置 → 本地化 → 刷新 → 写状态摘要 → 分页 → 导出；未实现项不渲染为假按钮 | 写状态摘要与执行层门禁联动（`database_security.go:20-92`）；只读态禁用并给出原因，不进入写确认 | `LocalizedFormat`、`StagedChanges`、`PendingChanges`、`AutoCommit`、`FindReplace` |
| `07` `构建器|SQL`、`配置`、`应用`、`添加条件`、`排序 无` | 逐列条件最多 20 条、AND/OR、NULL 区分（`database_view.go:82-174`）；排序最多三列（`database_view.go:178-424`） | 把现有能力按截图**层级**重组：模式切换 + 条件行 + 应用 + 排序摘要 | 条件面板打开不改变已应用结果，只有「应用」触发查询（`interaction.md:226`）；条件行超 20 时禁用新增并提示 | `构建器` 走现有条件编辑器；`SQL` 模式只复用现有安全条件构造，**不新增任意 WHERE 片段入口**（`spec.md:70-78`）；输入法组合期 Enter 不应用 | `FilterBuilder`、`FilterSQL`（复用已有键优先）、`Configure`、`Apply`、`AddCondition`、`SortNone` |
| `07` 列头 `alarm_id 告警id` 等中文注释 + 排序箭头 + 复选框列 | 列视角含显隐/列序/宽度/冻结/格式（`database_persist.go:237-288`），键为 profile+库+表 | 列头第二行显示字段注释（来自 DDL/SHOW FULL COLUMNS），保留排序标记与复选框 | 注释缺失时不占位空白；显示列序永不改变写入列真相（`spec.md:264`）；首列复选框固定 | Shift+列头追加排序，ASC→DESC→移除（`interaction.md:225`）；列宽拖拽沿用现有视角 | `ColumnCommentTip`、`SelectAllRows` |
| `07` 分页 `1 2 3`、`第1页`、`50/页`；真实偏好 20/50（`competitive-analysis.md:150`） | `SizeOptions: []int{25,50,100,200}`（`database_browser_page.go:261`） | 保留 25 出厂默认；**新增 20 兼容项**，50 原样存在；electerm 视角导入 20/50 时标注来源 | 选项顺序 `20 / 25 / 50 / 100 / 200`；视角来源标记只在导入视图显示，不改 `database_persist.go:237-288` 的键 | 页码越界 clamp（`spec.md:247`）；切表回第 1 页并恢复目标表视角 | `PageSizeFmt`、`PageJump`、`ViewSourceImported` |
| `07` 单元格就地编辑（蓝色焦点框）、底部 `请选择要编辑的单元格`、预览气泡 | 单元格预览/编辑/批量已实现（`database_edit.go:91-334`、`database_batch.go`） | 空态文案与焦点提示对齐；不改写入语义 | 未选中单元格时底部固定提示条；选中后显示原值预览，截断值禁止用完整原值编辑（`spec.md:264`） | 双击编辑、Enter 确认、Escape 取消；只读态不进入编辑框，执行层先拒绝 | `SelectCellToEdit`、`CellPreview`、`ValueTruncated` |

### B.3 新建连接表单（`12-new-connection-form.png`、`14-db-connection-actions.png`）

| electerm 控件形态（截图 + 可见文字/位置） | motty 现状（文件:行号） | 对齐目标 | 布局与状态规格 | 交互与键盘路由 | 文案键（i18n 三语） |
| --- | --- | --- | --- | --- | --- |
| `12` 顶部协议标签行 `Ssh/Sftp / Telnet / Serial / 本地 / Vnc / Rdp / Ftp / Web / Spice / 数据库`（数据库选中）；面包屑 `新建 书签` | 单页模态 `database_ui.go:82-161`，对话框 580×500（`database_ui.go:88-91`），无类型标签行 | 在向导顶部加**只读上下文条**显示「数据库」标签与六类类型卡片；不复制到全局协议栈 | 上下文条高度 40；当前类型高亮；规划类型显示「规划中」且不可继续（`spec.md:167`） | 类型卡片方向键导航；切换类型只改默认端口/字段，用户已改端口保留并提示（`interaction.md:56-58`） | `WizardDatabaseTab`、`TypePlannedFmt`、`CustomPortKeptFmt` |
| `12` 左侧书签树：搜索框、`default` 分组、`WindTerm · 未分组`、状态圆点清单 | 主页平铺列表 `database_ui.go:46-79` | 表单左侧提供书签树（新建/编辑同构），复用 B.4 搜索/分组 | 左栏宽 260–300，可折叠；窄窗口隐藏左栏，改由主页进入 | 单击选中，双击打开；搜索不触发连接 | `BookmarkSearchPlaceholder`、`Ungrouped` |
| `12` 字段顺序：书签分类(default) → 标题 → 数据库类型(MySQL) → `*主机地址(127.0.0.1)` → `*端口(3306)` → 用户名(root) → 密码(空+显隐) → 数据库名 → SSH隧道 → 只读模式(开) → 使用 TLS/SSL 连接(关) → 证书校验方式(用系统根证书校验) → CA证书文件 | `database_ui.go:96-146` 顺序为 类型→名称→地址(合端口)→SSH→库名→用户名→凭据→密码→TLS→只读→生产→ServerName；`database.go:25,44-50` 地址单字段 | 在四步向导内按截图顺序排布：类型(步骤1) → 名称/地址/端口/用户名/密码/库名(步骤2) → 分类/标签/SSH/TLS→安全(步骤3)；保留生产保护与 ServerName | 地址与端口并排，端口宽度 96；密码默认空、显隐按钮；编辑态占位「已保存，留空不修改」，**不回读 vault**（`spec.md:172`） | Tab 顺序与视觉一致；Tab 到视口外字段自动 reveal（`host_form_scroll.go:9-100`）；输入法组合期 Enter 不提交 | `BookmarkGroup`、`BookmarkTitle`、`DatabaseType`、`HostAddress`、`Port`、`CertificateVerifyMode`、`CAPath`、`PasswordKeep` |
| `12` 黄色警告条（TLS 生效条件、只读模式仅限制 UI 行为） | 无对应文案 | 保留等价警示：只读不替代数据库权限、TLS 关闭时证书项禁用 | 紧随证书字段，沿用主题 warning 色 + 图标 + 文字，不用纯颜色 | 关闭 TLS 时 ServerName/CA 字段禁用，Tab 跳过 | `ReadOnlyWarning`、`TLSWarning` |
| `14` 下半：`生产连接` 开关 + `生产连接：所有变更语句都需要二次确认并输入表名`；底部两行按钮 `保存并连接 / 保存并新建 / 保存`、`连接 / 测试连接` | 底部仅 `取消 / 保存`（`database_ui.go:150-157`）；生产保护开关已有（`database_ui.go:139-142`） | 确认页展示配置摘要 + 测试连接 + 保存；不默认隐式连接 | 按钮两行：主操作「保存书签」+ 次操作「测试连接」「取消」；`保存后打开连接` 默认关（`interaction.md:120`） | 测试中/保存中禁用重复提交；Escape/遮罩关闭走未保存确认（`interaction.md:92`） | `ProductionWarning`、`SaveBookmark`、`TestConnection`、`OpenAfterSave` |

### B.4 书签主页（`05-bookmarks-home.png`）

| electerm 控件形态（截图 + 可见文字/位置） | motty 现状（文件:行号） | 对齐目标 | 布局与状态规格 | 交互与键盘路由 | 文案键（i18n 三语） |
| --- | --- | --- | --- | --- | --- |
| `05` 左栏顶部 `会话 / 书签 / 访问历史` 三层入口，`书签` 激活 | `database_ui.go:18-43` 只有标题 + 新建按钮 | 数据库主页加同级三段入口，`访问历史` 只展示成功打开记录（`LastOpenedAt`） | 入口高 36，激活下划线；窄窗口收为下拉 | 左右方向键切换；无数据库副作用 | `NavSessions`、`NavBookmarks`、`NavHistory` |
| `05` 搜索框（放大镜）+ 排序按钮；`default` 组、`WindTerm · 未分组` 子组；88 条书签带蓝色状态圆点 | `database_ui.go:46-79` 全量顺序平铺，无搜索/分组/状态 | 增加 150ms 防抖搜索、分组折叠、运行状态圆点 | 卡片宽 320–360；配置徽标（只读/生产/SSH）与运行圆点分区；状态色同时配图标与文字 | 输入防抖 150ms（`spec.md:273`）；Enter 打开/聚焦；Space 选择；方向键导航（`interaction.md:168`） | `SearchBookmarks`、`Ungrouped`、`StatusConnected`、`StatusConnecting`、`StatusFailed`、`StatusClosed` |
| `05` 顶部书签工具栏（新增/分组/编辑/删除等图标） | 卡片内有打开/编辑/删除（`database_ui.go:70-74`） | 工具栏增加「新建、测试、编辑、复制、删除」；删除确认列影响清单（`interaction.md:179-193`） | 危险动作二次确认，初始焦点在取消 | 复制生成新 ID/名称且不复制私有密码（`spec.md:188`） | `Add`、`Test`、`Edit`、`Copy`、`Delete`、`DeleteConfirmFmt` |

### B.5 SQL 编辑器与历史/收藏浮层（`08-sql-editor.png`、`10-sql-history-favorites.png`）

| electerm 控件形态（截图 + 可见文字/位置） | motty 现状（文件:行号） | 对齐目标 | 布局与状态规格 | 交互与键盘路由 | 文案键（i18n 三语） |
| --- | --- | --- | --- | --- | --- |
| `08` 编辑器占位 `SELECT * FROM db.table LIMIT 10 (ctrl/cmd+Enter 执行)`；工具栏 `执行 / 参数 / 历史/收藏 / Aa / 设置` | `database_sql_batch.go:42-291` 执行/多语句；`database_sql_assist.go:144-300` 格式化/补全 | 保留快捷键与工具栏顺序；历史/收藏按钮显示条目数与范围徽标 | Ctrl/Cmd+Enter 执行；格式化 64 KiB 上限（`business-logic.md:309`）；范围徽标显示「全局/当前连接」 | 输入法组合期辅助快捷键不触发（`interaction.md:242`） | `Run`、`Parameters`、`HistoryFavorites`、`Format`、`ScopeGlobal`、`ScopeConnection` |
| `10` 浮层双标签 `SQL 历史(25)` / `收藏(26)`；搜索框、导出/清空图标；左侧条目带时间与 `MySQL` 标注，右侧 SQL 预览；底部 `仅在本地 上限 500 条，不包含连接信息` | 历史按 profile+kind（`database_library.go:128-161`），收藏按 profile+kind（`database_library.go:163-233`）；容量 200/200/768 KiB（`database_library.go:19-28`） | 双标签浮层 + **范围切换**：`当前连接 / 全部连接`；收藏条目可标「全局」；历史保留连接标注 | 浮层宽约 620、高 460；左侧列表可滚动，右侧预览只读；底部固定说明条；管理动作不执行 SQL（`spec.md:331`） | 全局收藏在当前连接执行仍需逐句门禁与只读检查；搜索不触发查询 | `SQLHistory`、`Favorites`、`ScopeAllConnections`、`HistoryLocalNote`、`FavoriteScopeHint` |
| `10` 收藏分组 `123`/`234`（`competitive-analysis.md:146`） | `database_library.go:49-54` 文件夹按 profile+kind | 文件夹随之支持全局范围（与收藏同一 `scope` 语义）；无第二份可写索引 | 分组名按 rune 限长 80；删除分组只解除关联 | 全局文件夹删除不删除收藏条目 | `FolderGlobal` |

### B.6 结构页与 DDL 视图（`09-table-structure.png`、`11-ddl-view.png`）

| electerm 控件形态（截图 + 可见文字/位置） | motty 现状（文件:行号） | 对齐目标 | 布局与状态规格 | 交互与键盘路由 | 文案键（i18n 三语） |
| --- | --- | --- | --- | --- | --- |
| `09` 字段页顶部 `查看 DDL / ER 图 / 结构对比 / 表设计 / 导出数据字典` | 字段/索引/DDL 三视图独立错误（`database_browser.go:539-631`） | 只对齐**已实现**的 `查看 DDL` 入口位置与文案；其余四个本轮不渲染（A.3） | 入口条高度 34；DDL 按钮为主操作，其余不出现；不显示禁用假按钮 | 字段表头 `Field/Type/Null/Key/Default/Extra` 与 motty 三视图一致；错误隔离保持 | `ViewDDL`、`Field`、`Type`、`Null`、`Key`、`Default`、`Extra` |
| `09` 字段表可见列无注释列；`11` DDL 弹窗 `查看 DDL - tgfsom.tgfsom_alarms`，完整 CREATE TABLE 含每字段中文 `COMMENT`，底部 `复制 / 确定` | `database_browser.go:539-631` 用 `SHOW CREATE TABLE` 取 DDL；弹窗结构沿用现有 Dialog | DDL 弹窗文案、复制/确定顺序对齐；保留完整 CREATE TABLE 与中文注释 | 弹窗宽 ≥ 720、可滚动；不截断 DDL；关闭幂等 | `复制` 写剪贴板不写日志；Escape/确定都关闭，重复关闭无副作用 | `DDLTitleFmt`、`Copy`、`OK` |
| `09` 截图注意点：中文注释出现在 DDL（`11`），不在字段表列头 | — | 不把 DDL 注释倒灌进字段表列头，避免声称截图未证明的形态 | 字段表维持现状 | — | — |

### B.7 边界状态 UI 规格（宽窄窗口、空态、连接失败、取消、关闭标签）

| 状态 | 触发与证据 | motty 现状 | 对齐目标 / 布局与状态 | 交互与键盘路由 | 文案键 |
| --- | --- | --- | --- | --- | --- |
| 宽窗口 ≥1200 | `electerm-ui/07` 1600×1000；`wireframes.md:348-356` | 主页卡片、向导单列 | 主页 2–3 列卡片；对象树 260–320 可拖拽调宽（`electerm-ui/06`） | 分隔条可键盘调整 | — |
| 窄窗口 900×620 / 最小高度 660 | `spec.md:277,319`；`wireframes.md:352` | `host_form_scroll.go:9-100` 提供滚动/reveal | 向导单列滚动，底部动作固定；对象树收为抽屉；不压缩表格至不可用宽度 | Tab reveal 到视口外字段；关闭动作始终可命中 | — |
| 空态（无书签/无表/搜索无结果） | `electerm-ui/03`、`05`；`wireframes.md:80-99` | `database_ui.go:36-39` 通用空态 | 三种空态文案不同：无书签→新建；无表→刷新/打开 SQL；搜索无结果→清除搜索 | 「清除搜索/重置筛选」不改变书签 | `EmptyBookmarks`、`NoTableSelected`、`NoSearchResult`、`ClearSearch` |
| 连接失败 / 权限不足 | `electerm-ui/04` 是本地 shell 失败页，**非数据库表单证据**；`interaction.md:255` | `database_window.go` 有 connectError | 书签保留、显示红色状态 + 简短原因 + 重试；详情不含 DSN；权限错误不伪装空数据 | 重试为显式动作；失败不删除书签 | `ConnectFailed`、`PermissionDenied`、`Retry` |
| 测试取消 / 关闭向导 | `interaction.md:112`；`spec.md:308` | 无测试流程 | 测试中显示「可取消」+ 5s 提示；取消后结果区显示「已取消」，草稿保留；关闭向导立即取消测试 | 旧 testSerial 结果丢弃，不覆盖新草稿 | `Testing`、`TestCanceled`、`TestTimeout` |
| 关闭数据库标签 | `interaction.md:208-210`；`database_tabs.go:137-167` | 关闭路径已幂等 | 关闭后临时解锁清零、轮询停止、旧回调丢弃；重复关闭无 panic | 关闭按钮与 Escape 走同一路径 | `Close` |

---

## C. 功能对齐方案

### C.0 领域结构与去耦合边界

```mermaid
classDiagram
    class databaseProfile {
        +string ID
        +string Name
        +dbclient.Kind Kind
        +string Host
        +uint16 Port
        +string Database
        +string Username
        +string CredentialID
        +string JumpHostID
        +bool TLS
        +bool ReadOnly
        +bool ProductionProtection
        +List~string~ Groups
        +List~string~ Tags
        +string Color
        +string IconStyle
        +bool Favorite
        +int64 LastOpenedAt
    }
    class databaseProfileDraft {
        +string ProfileID
        +bool Editing
        +databaseCapability Capability
        +databaseProfile Profile
        +string Password
        +bool PasswordTouched
        +bool OpenAfterSave
        +uint64 Revision
    }
    class databaseCapability {
        +dbclient.Kind Kind
        +uint16 DefaultPort
        +bool Available
        +bool SupportsTLS
        +bool SupportsJump
    }
    class databaseTestSession {
        +uint64 TestSerial
        +uint64 Revision
        +context.Context Ctx
        +context.CancelFunc Cancel
        +databaseTestResult Result
        +cancel() void
    }
    class databaseFavorite {
        +string ID
        +string ProfileID
        +string Kind
        +string Scope
        +string FolderID
        +string Statement
    }
    class databaseSaveCoordinator {
        +prepare(draft databaseProfileDraft) databaseProfile
        +writeVault(backup, value) error
        +writeConfig(profile databaseProfile) error
        +compensate(backup) error
        +closeOldTabs(id string) void
    }
    class dbclient.Client {
        +Connect(ctx, Config) Client
        +Query(ctx, sql, limit) Result
        +ExecParams(ctx, sql, args) Result
        +Close() error
    }

    databaseProfileDraft --> databaseCapability : uses
    databaseProfileDraft --> databaseProfile : normalizes
    databaseSaveCoordinator --> databaseProfile : persists
    databaseSaveCoordinator --> databaseProfileDraft : consumes
    databaseTestSession --> databaseProfileDraft : frozen snapshot
    databaseTestSession --> dbclient.Client : temporary connect
    databaseFavorite --> databaseProfile : connection scope
```

去耦合落点（`AGENTS.md:23-32`）：
- 新增/扩展的独立文件：`internal/workbench/database_capabilities.go`、`database_profile_draft.go`、`database_save.go`、`database_test_connection.go`、`database_bookmarks.go`、`database_library_scope.go`、`database_persist.go`、`database_hits.go`、`database_tabs.go`、`internal/i18n/database.go` 及 `internal/dbclient/*`。
- 白名单最小适配点：`paint.go` 只保留分发；`persist.go:284-292` 增加 schema 字段；`persist_records.go:99` 改 epoch、`:224` 一条记录注册；`workbench.go` 编辑器分发入口；`window_tabs.go`/`sftp_tabs.go`/`vertical_tabs.go`/`settings_tab.go` 只调用 `database_tabs.go` 暴露的函数（`database_tabs.go:10-167`）；`settings_search.go`、`backup_ui.go` 仅关键词/快照入口。
- 命中 ID 新增只放 `database_hits.go`，不动 `chrome_test.go` 归属集合。

### C.1 P0-2 测试连接

| 项 | 方案 |
| --- | --- |
| 实现路径 | `database_test_connection.go` 冻结草稿快照 → 纯函数校验（复用 `database_profile_draft.go`）→ 临时 `dbclient.Connect`（`dbclient.go:38-51,86-94`，`Config.Timeout=5s`，SSH `Dial` 注入沿用 `database_window.go:602-606`）→ 最小化只读身份/默认库探测 → `Close()` → 经宿主 `Post` 检查 `revision`/`testSerial` 后更新结果 |
| 涉及文件 | `internal/workbench/database_test_connection.go`（新）、`database_profile_draft.go`（新）、`database_capabilities.go`（新）、`database_ui.go`（确认页按钮）、`database_hits.go`（新 ID）、`internal/i18n/database.go`（三语文案）、`internal/dbclient/dbclient.go:34-95,102-130`（现有 Connect/Close，不新增协议） |
| 数据结构 | 新增 `databaseTestSession`（C.0）；`databaseProfile` 拆 Host/Port 不影响测试客户端使用 `net.JoinHostPort` 得到的同一快照；不新增持久化字段，**不单独提升 epoch**（epoch 31 已由 P0-1/P1-3 组织字段触发） |
| 去耦合 | 全部逻辑在独立文件；`database_ui.go` 只加一个按钮命中与状态显示；不改共享标签文件 |
| 失败补偿/幂等 | 单一 flight；点击两次只启动一次；取消/关闭向导立即 `cancel()` 并 `Close()`；旧 serial 回调丢弃；`Close()` 幂等（`dbclient.go:102-130`） |
| 安全边界 | 不保存、不开标签、不写历史、不执行写命令；错误信息只分类（地址/DNS/超时/认证/TLS/SSH/协议/权限），不回显 DSN 或密码；测试期间草稿锁定 |

```mermaid
sequenceDiagram
    participant U as 用户
    participant W as Workbench 向导
    participant T as databaseTestSession
    participant C as dbclient.Client
    participant P as 宿主 Post/事件循环
    U->>W: 点击「测试连接」
    W->>W: 校验草稿 + Revision++，冻结快照
    W->>T: StartTest(snapshot, testSerial, 5s ctx)
    T->>C: Connect(ctx, Config{Address, Dial})
    C-->>T: 成功 / 分类错误
    T->>C: Close()（幂等）
    T->>P: Post(结果, revision, testSerial)
    P->>W: 校验代次后显示成功/失败/已取消
    U->>W: 取消 / 关闭向导
    W->>T: cancel()
    T->>P: Post(canceled)；旧结果丢弃
```

### C.2 P0-1 书签分组 / 搜索 / 状态徽标

| 项 | 方案 |
| --- | --- |
| 实现路径 | 新 `database_bookmarks.go`：分组/标签索引由 profiles 派生（不存第二份真相）；搜索在内存构建小写键，150ms 防抖；运行状态从 `databaseWindows` 派生（`interaction.md:175-177`），重启后只显示「未打开」 |
| 涉及文件 | `internal/workbench/database_bookmarks.go`（新）、`database.go:21-34`（profile 增字段）、`database_ui.go:18-79`（列表改为分组卡片）、`database_hits.go`（新 ID）、`internal/i18n/database.go`、`database_tabs.go`（状态读取入口） |
| 数据结构 | `databaseProfile` 增 `Groups []string`、`Tags []string`、`Color`、`IconStyle`、`Favorite`、`LastOpenedAt`（`spec.md:196-214`）；最多 8 组/32 标签、256 连接；分组索引内存派生 |
| 去耦合 | 状态读取只走 `database_tabs.go` 暴露函数；共享文件不直接读 `state.database.*`；新增命中 ID 只在 `database_hits.go` |
| 失败补偿/幂等 | 分组删除只移到「未分组」，不删书签；搜索/筛选不改变配置；重复打开聚焦已有标签（`spec.md:317`）；关闭幂等 |
| 安全边界 | 摘要永不显示密码/完整 DSN；只读/生产/SSH 为配置徽标，状态圆点为进程徽标，两者不混用 |

### C.3 P0-3 SQL 收藏跨连接复用（不丢数据）

| 项 | 方案 |
| --- | --- |
| 实现路径 | `database_library_scope.go`：在 `databaseFavorite`/`databaseQueryFolder` 增加 `Scope string`（JSON 键 `scope,omitempty`）；取值 `""`（旧记录=连接范围）/`"connection"`/`"global"`。全局条目以哨兵 `ProfileID = "__database_global__"` 保存，沿用现有必填校验（`database_persist.go:191,212`），避免双真相与恢复时被丢弃；历史保持按 profile+kind（`database_library.go:128-161`），UI 只增加「全部连接」聚合只读视图 |
| 涉及文件 | `internal/workbench/database_library.go:30-54,163-233`、`database_persist.go:138-146,160-235`、`database_library_scope.go`（新）、`database_ui.go`/SQL 工作区浮层绘制文件、`internal/i18n/database.go` |
| 数据结构 | **保留**现有 `ProfileID`/`Kind` 与 ID 生成规则（`database_persist.go:143-146`）；全局条目用新 `databaseGlobalFavoriteID(kind, statement)` 生成，**不改写旧 ID**（`restoreDatabaseLibrary` 对收藏 ID 只校验合法性与去重，`database_persist.go:215-226`）；旧记录 `scope` 缺省按连接范围，26 条真实收藏不自动升级（G.2） |
| epoch | 新字段进入 config 记录 → 随 P5a 统一提升到 `configFormat = 31`（`persist_records.go:99`）；30/29 → 31 迁移保留旧收藏/文件夹/列视角；31 → 旧 writer 必须 `ErrTooNew`（`business-logic.md:200-221`） |
| 去耦合 | 序列化/迁移只在 `database_persist.go`；`persist.go:284-292` 只加 schema 字段，`persist_records.go` 只一条记录注册 |
| 失败补偿/幂等 | 删除连接只按 `ProfileID == id` 清理（`database.go:366-368`），全局条目不受影响；容量裁剪按现有 768 KiB/200 上限（`database_library.go:19-28`），裁剪前先保连接范围条目；管理动作不执行 SQL |
| 安全边界 | 全局收藏仍逐句走 `StatementMayWrite` 与只读/生产门禁；范围标记不授予写权限；不保存连接凭据（延续浮层「不包含连接信息」语义） |

### C.4 P1-3 地址/端口分离与 epoch 31 迁移

| 项 | 方案 |
| --- | --- |
| 实现路径 | 草稿用 `Host` + `Port uint16`；切换类型按 `interaction.md:50-63` 规则改默认端口；保存时 `net.JoinHostPort`；读取旧 `address` 用 `net.SplitHostPort`，IPv6 自动方括号 |
| 涉及文件 | `internal/workbench/database.go:44-50,249-282`、`database_profile_draft.go`（新）、`database_persist.go:18-31,82-136`、`persist.go:284-292`、`persist_records.go:99` |
| 数据结构 | `savedDatabaseProfile` 增 `host`/`port`（新键）+ 保留旧 `address` 读取兼容；`HostID` 映射 `JumpHostID`，旧 `host_id` 只读兼容；Groups/Tags 等数组触发 epoch 31 |
| 失败补偿/幂等 | 迁移原子写，失败保留旧文件；拆分失败的记录跳过并计本地诊断数（不打印地址全文）；31→30 writer 拒绝；关闭旧窗口幂等（`database.go:375-381`） |
| 安全边界 | 不把密码写入新字段；配置与 vault 分阶段保存并补偿（`spec.md:225-233`） |

### C.5 保存协调器（P1-4 前置）

当前 `submitDatabaseProfile` 在 vault 写后直接改 profile 并 `state.save()`，无失败补偿（`database.go:311-341`；`business-logic.md:165-167`）。目标状态机：

```mermaid
sequenceDiagram
    participant U as 用户
    participant S as State/向导
    participant SC as databaseSaveCoordinator
    participant V as vault
    participant K as configstore(epoch31)
    participant T as databaseTabs
    U->>S: 保存书签
    S->>SC: prepare(draft) 冻结快照
    SC->>V: 备份旧值 / 写新值（仅私有密码变更）
    V-->>SC: ok / err
    SC->>K: 原子写 config(31)
    alt 配置写失败
        SC->>V: 恢复旧值或删除新值
        SC-->>S: Failed（保留草稿与旧标签）
    else 配置成功
        SC->>T: closeDatabaseWindowsForProfile(id) 幂等
        opt 勾选「保存后打开」
            SC->>T: openDatabaseTab(new snapshot)
        end
        SC-->>S: Committed/Opened
    end
```

检查 `closed/profileRevision/saveSerial`，重复点击不启动第二次保存；连接失败不撤销已保存书签（`business-logic.md:124-156`）。

---

## D. 性能验收（可量化阈值与测量方法）

### D.0 测量口径（强制）

- **环境**：GitHub Actions 产物 `.deb`（记录 CI 链接/编号、版本、`BUILD-INFO.txt`、包内二进制、`SHA256SUMS`）安装后的目标机；Xvfb 1440×900×24 `-nolisten tcp`，`VIVA_SOFTWARE_RENDERING=1`，一次性 HOME/配置目录；真实 MySQL/Redis **授权测试实例**，禁用生产数据。禁止用本地 `go test`/benchmark/CI 单测结果冒充真机性能（`AGENTS.md:59-68`）。
- **方法**：每条场景重复 ≥10 次（分页/搜索 ≥20 次），取 P95（n=20 时取排序后第 19 个值）；起点为受支持输入工具的触发时刻，终点为状态文本首次出现在该虚拟显示截图中的时刻，两端用 `date +%s%3N` 记录；内存用 `ps -o rss=`/`pidstat` 每 5s 采样。日志只写 `elapsed_ms` 与结果分类，不写 DSN、密码、完整 SQL。
- **基线引用**：`performance-audit.md` 实测空闲 RSS 49–50 MB、冷启动 80–103 ms、空闲 CPU <0.01%、60 Hz 帧预算 16 ms。**该审计没有数据库专项基线**，以下均为设计目标，未测量不得写成已达成（`spec.md:281`、`implementation-plan.md:36`）。
- **失败处理**：任一阈值超标即该切片不通过，附原始 CSV、截图路径、CI/deb 版本号；不得写「全部通过」。先定位是网络、服务端还是 UI 线程，再修后重新走 CI → 装包 → 复测。

### D.1 阈值表

| 编号 | 场景与数据量 | 测量环境 | 重复 | 通过阈值（P95，除注明外） | 内存上限 | 失败处理 |
| --- | --- | --- | --- | --- | --- | --- |
| PERF-01 | MySQL 连接建立：测试连接 + 正式打开；Redis 同项；LAN RTT <5 ms | deb + Xvfb + 测试实例 | 各 10 | 测试连接成功 ≤ 2000 ms；正式打开到对象树可见 ≤ 2500 ms；硬超时 5 s（`spec.md:179`） | 单次连接 RSS 增量 ≤ 16 MB | 超时/资源未释放 → 阻断 P0-2 |
| PERF-02 | 测试连接取消：连接中点击取消 | 同上 | 10 | 点击→UI 显示「已取消」≤ 300 ms；客户端关闭 ≤ 1000 ms；旧结果 0 条覆盖 | 无残留 socket/goroutine（关闭后计数回到基线 ±10） | 阻断 P0-2 |
| PERF-03 | 116 行真实表（`tgfsom.tgfsom_alarms`）+ 合成 10000 行表；COUNT 与 SELECT 同条件、每页 50/200 | 同上 | 各 20 | 116 行首屏 ≤ 800 ms、翻页 ≤ 500 ms；10000 行首屏 ≤ 1500 ms、翻页 ≤ 800 ms | 116 行 RSS 增量 ≤ 32 MB；10000 行 ≤ 128 MB | 阻断数据工作流验收 |
| PERF-04 | SQL 多语句：25 条真实历史条目批量执行 + 中途取消 | 同上 | 10 | 每条状态反馈 ≤ 200 ms；取消响应 ≤ 300 ms；取消后新完成语句 ≤ 1 | RSS 增量 ≤ 64 MB | 阻断 P2 门禁回归 |
| PERF-05 | 书签搜索/分组：88 条真实规模 + 合成 1000 条 | 同上 | 20 | 88 条首屏可见 ≤ 250 ms；1000 条搜索计算 ≤ 100 ms（`spec.md:273`）；含 150 ms 防抖的输入→结果 ≤ 300 ms | 1000 条 RSS 增量 ≤ 48 MB | 阻断 P0-1 |
| PERF-06 | 对象树 2000 节点：加载 + 过滤 | 同上 | 10 | 2000 节点加载完成 ≤ 1500 ms；过滤 P95 ≤ 200 ms；首屏可见 ≤ 300 ms | 增量 ≤ 32 MB | 阻断对象树验收 |
| PERF-07 | 导入：5 行预览（1000 行/4 MiB 源）+ 批量 200 行写入 | 同上 | 各 5 | 预览 ≤ 500 ms；200 行写入 ≤ 3000 ms；取消 ≤ 300 ms 且 0 行落库 | 增量 ≤ 64 MB | 阻断 P4b 回归 |
| PERF-08 | 空闲与长稳：1 个数据库标签 + 5 个其他标签，20 次翻页，运行 30 min | deb + Xvfb，后台采样 | 1 轮 30 min | 空闲 RSS ≤ 80 MB（基线 49–50 MB）；30 min RSS 增长 ≤ 64 MB；空闲 CPU ≤ 1% | 见左 | 阻断交付门禁 |

> PERF-01/03/04/07 的绝对数字受测试实例性能影响，验收时先记录实例规格与 RTT；阈值只在「LAN RTT <5 ms」前提下成立，否则须在报告中声明并重定基线，不得静默放宽。

---

## E. 三维度验收清单（可勾选、可复现）

**口径（写在清单最前）**：单张截图只能证明当时可见状态，不能证明根因、写入正确性或全量验证；功能结论必须结合 CI 产物 deb 安装后的真实业务流程，性能结论必须附 D 节测量原始值。每个条目填写证据路径/测量值后才可勾选。

### E.1 UI 验收（对照 `electerm-ui/*.png`，不复制暗色主题）

| # | 操作或输入 | 期望结果 | 证据（截图路径/日志/测量值） | 级别 |
| --- | --- | --- | --- | --- |
| [ ] UI-01 | 打开 MySQL 数据库标签 | 顶部信息条显示 host:port · 用户 · 已连接 · 只读模式；系统库/索引序列开关与刷新可见，对照 `03` | `03-mysql-tab.png` ↔ motty 截图 | P1 |
| [ ] UI-02 | 查看分区标签 | 数据/SQL/表结构/会话四分区与激活下划线；无 `+ 新建表` 假入口，对照 `03`/`07` | `03`、`07` ↔ motty 截图 | P1 |
| [ ] UI-03 | 未选表时空态 | 4 个动作与 8 个最近表 chip，对照 `03` | `03` ↔ motty 截图 | P1 |
| [ ] UI-04 | 打开 116 行网格 | 计数区（约/精确）、过滤/列设置/本地化/刷新/变更摘要/分页/导出顺序与 `07` 一致；暂存变更/自动提交不渲染为假按钮 | `07-data-grid.png` ↔ motty 截图 | P2 |
| [ ] UI-05 | 展开条件区 | 构建器/SQL 切换、配置、应用、添加条件、排序摘要可见；面板打开不改变结果 | `07` ↔ motty 截图 | P2 |
| [ ] UI-06 | 查看列头与复选框列 | 字段中文注释作第二行，排序箭头与复选框保留，对照 `07` | `07` ↔ motty 截图 | P2 |
| [ ] UI-07 | 未选中单元格 | 底部固定提示 `请选择要编辑的单元格`，对照 `07` | `07` ↔ motty 截图 | P2 |
| [ ] UI-08 | 查看分页 | 20/25/50/100/200 与页码跳转，导入视角显示来源标记 | `07` ↔ motty 截图 | P2 |
| [ ] UI-09 | 打开新建连接向导 | 类型上下文条显示数据库与六类类型；规划类型不可继续，对照 `12` | `12-new-connection-form.png` ↔ motty 截图 | P1 |
| [ ] UI-10 | 检查字段顺序 | 分类/标题/类型/地址/端口/用户名/密码/库名/SSH/只读/TLS/证书/CA，对照 `12` | `12` ↔ motty 截图 | P1 |
| [ ] UI-11 | 检查 TLS 与只读警示 | 黄色警示条存在，TLS 关闭时证书字段禁用 | `12` ↔ motty 截图 | P1 |
| [ ] UI-12 | 滚动到表单底部 | 生产连接开关 + 确认提示；保存/测试按钮两行，对照 `14` | `14-db-connection-actions.png` ↔ motty 截图 | P0 |
| [ ] UI-13 | 打开书签主页 | 会话/书签/访问历史三层入口 + 搜索 + 分组 + 状态圆点，对照 `05` | `05-bookmarks-home.png` ↔ motty 截图 | P0 |
| [ ] UI-14 | SQL 编辑器 | 执行/参数/历史收藏/Aa 顺序与占位提示，对照 `08` | `08-sql-editor.png` ↔ motty 截图 | P2 |
| [ ] UI-15 | 打开历史/收藏浮层 | 双标签、计数、搜索、本地上限说明；收藏显示「全局/当前连接」徽标，对照 `10` | `10-sql-history-favorites.png` ↔ motty 截图 | P0 |
| [ ] UI-16 | 打开结构页 | 仅 `查看 DDL` 入口 + Field/Type/Null/Key/Default/Extra 表，对照 `09` | `09-table-structure.png` ↔ motty 截图 | P2 |
| [ ] UI-17 | 打开 DDL 弹窗 | 完整 CREATE TABLE 含中文 COMMENT，底部复制/确定，对照 `11` | `11-ddl-view.png` ↔ motty 截图 | P2 |
| [ ] UI-18 | 900×620 窄窗口走新建→保存 | 单列滚动、底部动作可命中、视口外字段 reveal | 窄窗口截图序列 | P1 |
| [ ] UI-19 | 连接失败与权限不足 | 红色状态 + 简短原因 + 重试，详情无 DSN；不显示假空态 | 失败态截图 + 日志脱敏检查 | P1 |
| [ ] UI-20 | 测试中取消 / 关闭向导 / 重复关闭标签 | 状态为「已取消」；无残留；重复关闭无异常 | 状态截图 + 日志 | P0 |

### E.2 功能验收（CI 产物 deb 安装后，按真实业务流程）

| # | 操作或输入 | 期望结果 | 证据（截图路径/日志/测量值） | 级别 |
| --- | --- | --- | --- | --- |
| [ ] FN-01 | 从 deb 安装启动，新建 MySQL 书签 | 默认端口 3306；保存不连接；地址/端口分离持久化 | 截图 + 配置脱敏导出 | P1 |
| [ ] FN-02 | 新建 Redis，库名填 0/-1/16 | 6379；0 通过，-1 本地拒绝（`database.go:269-274`）；16 由服务端验证，本地不假设 0–15 上限（`spec.md:137`） | 截图 + 错误文案 | P1 |
| [ ] FN-03 | 自定义端口 13306 后切类型 | 端口保留并提示确认，不静默覆盖 | 截图 | P1 |
| [ ] FN-04 | IPv6 `::1` + 端口 | 保存规范化为 `[::1]:3306`，可连接 | 配置脱敏导出 + 连接截图 | P1 |
| [ ] FN-05 | 规划类型（PG/SQL Server/MongoDB） | 显示「规划中」，不可保存/连接，不伪造成功 | 截图 | P1 |
| [ ] FN-06 | 测试连接成功/失败/超时/取消 | 仅临时连接；不保存、不开标签、不写历史；旧 serial 结果不覆盖 | 截图 + 日志分类 | **P0** |
| [ ] FN-07 | 修改草稿后查看测试结果 | 显示「配置已更改，请重新测试」 | 截图 | **P0** |
| [ ] FN-08 | 编辑密码留空保存 | 原 vault 密码不变，表单不回显 | 配置/vault 脱敏核对 | P2 |
| [ ] FN-09 | 编辑已打开连接并保存 | 保存前提示关闭旧标签；保存成功关闭旧标签；仅在勾选时打开新标签 | 标签截图序列 | P1 |
| [ ] FN-10 | 复制书签 | 新 ID/新名称，私有密码不复制，共享凭据引用可保留 | 配置脱敏导出 | P1 |
| [ ] FN-11 | 删除书签取消/确认 | 取消无变化；确认列影响清单，删后全局收藏仍在 | 截图 + 配置核对 | **P0** |
| [ ] FN-12 | 88 条书签搜索/分组/筛选/排序 | 命中正确；搜索不触发连接；清除不改配置 | 截图 + PERF-05 记录 | **P0** |
| [ ] FN-13 | 新建全局收藏并在另一连接打开 | 收藏可见且可执行；仍逐句确认、只读拒绝 | 截图序列 | **P0** |
| [ ] FN-14 | 删除某连接后查看其旧收藏 | 连接范围收藏按所有权清理；全局收藏保留；无幽灵引用 | 配置脱敏导出 | **P0** |
| [ ] FN-15 | config 写失败注入（CI 故障开关） | vault 补偿，旧书签/旧标签保留，可恢复错误 | 日志 | P1 |
| [ ] FN-16 | 只读态执行 INSERT/UPDATE/DDL | 执行层拒绝，不进入写确认；1/5 分钟解锁到期后再次拒绝 | 日志 + 截图 | 保持项 |
| [ ] FN-17 | 生产保护连接写入 | 每次写二次确认并输入表名，无永久跳过 | 截图 | 保持项 |
| [ ] FN-18 | 20 条件 + AND/OR + NULL 与 3 列排序 | 结果正确；切表清空并恢复视角 | 截图 + 结果 CSV | 保持项 |
| [ ] FN-19 | 批量 200 行改值/删除 + 中途取消 | 部分失败逐项报告；取消不刷新、不写入 | 日志 + 结果核对 | 保持项 |
| [ ] FN-20 | 导入 5 行预览 / 取消 / 确认 | 取消 0 写入；确认后参数化 INSERT，代次不符拒绝 | 日志 + 表行计数 | 保持项 |
| [ ] FN-21 | 导出 CSV/JSON/JSONL/SQL | NULL 保真、截断拒绝、编码正确 | 导出文件 + 截图 | 保持项 |
| [ ] FN-22 | SQL 多语句选区执行/取消/部分失败 | 逐句状态正确，旧响应不串页，历史只记完成语句 | 截图 + 日志 | 保持项 |
| [ ] FN-23 | format 30 配置升级到 31 后重启 | profile/收藏/文件夹/列视角无丢失，数组保留 | 脱敏 fixture 报告 | P1 |
| [ ] FN-24 | 用旧 writer 打开 format 31 配置 | `ErrTooNew` 拒绝，文件未被覆盖 | 日志 | P1 |
| [ ] FN-25 | 三语切换检查新增文案 | 英/简/繁键与占位符一致，无缺失 | 三语截图 | P1 |
| [ ] FN-26 | 凭据泄露扫描 | 日志/截图/配置/错误无密码、令牌、完整 DSN | 脱敏扫描报告 | P0 |

### E.3 性能验收（按 D 节方法，附原始值）

| # | 操作或输入 | 期望结果 | 证据（测量值） | 级别 |
| --- | --- | --- | --- | --- |
| [ ] PERF-01 | 10 次测试连接 + 10 次正式打开 | P95 ≤ 2000 / 2500 ms，硬超时 5 s | CSV + CI/deb 版本 | P0 |
| [ ] PERF-02 | 10 次取消测试连接 | UI ≤ 300 ms，释放 ≤ 1000 ms，旧结果 0 覆盖 | CSV + 截图 | P0 |
| [ ] PERF-03 | 116 行与 10000 行各 20 次首屏/翻页 | 阈值见 D.1 PERF-03；内存 ≤ 32/128 MB | CSV + RSS 采样 | P2 |
| [ ] PERF-04 | 25 条多语句执行与取消 | 反馈 ≤ 200 ms，取消 ≤ 300 ms | CSV | 保持项 |
| [ ] PERF-05 | 88/1000 书签搜索与分组 | 首屏 ≤ 250 ms，搜索 ≤ 100 ms，含防抖 ≤ 300 ms | CSV | P0 |
| [ ] PERF-06 | 2000 节点对象树加载与过滤 | 加载 ≤ 1500 ms，过滤 ≤ 200 ms | CSV | P1 |
| [ ] PERF-07 | 5 行预览 + 200 行批量写入 | 预览 ≤ 500 ms，写入 ≤ 3000 ms，取消 0 写入 | CSV + 表计数 | 保持项 |
| [ ] PERF-08 | 30 min 长稳 + 20 次翻页 | 空闲 RSS ≤ 80 MB，增长 ≤ 64 MB，CPU ≤ 1% | pidstat/RSS 曲线 | P1 |

---

## F. 实施切片与依赖

与 `implementation-plan.md` §5–§10 的 P5a–P5f 对齐；本方案把证据驱动的 UI/收藏范围提前，并新增性能门禁切片（差异见 F.2）。**每个切片先由 CI 完成构建/测试/打包，再下载 deb 安装后按 E 节验收**；本轮不本地构建、不本地跑单测。

### F.1 有序任务切片（≤5 个）

| 切片 | 名称 | 依赖 | 文件集 | 可独立验收点 | 优先级 |
| --- | --- | --- | --- | --- | --- |
| **P5a** | 前置去耦 + 能力注册表 + 草稿/地址端口 + 保存协调器 + epoch 31 + 测试连接 | 无（需用户批准本基线） | `database_capabilities.go`、`database_profile_draft.go`、`database_save.go`、`database_test_connection.go`、`database_persist.go`、`persist.go`、`persist_records.go`、`database_ui.go`、`database_hits.go`、`internal/i18n/database.go` | FN-01…FN-09、FN-15、FN-23/24、FN-26、UI-09…UI-12、UI-20、PERF-01/02 | P0 |
| **P5b** | 书签分组/搜索/状态 + 跨连接 SQL 收藏范围 | P5a | `database_bookmarks.go`、`database_library_scope.go`、`database.go`、`database_ui.go`、`database_library.go`、`database_persist.go`、`database_hits.go`、`internal/i18n/database.go` | FN-10…FN-14、UI-13/15、PERF-05 | P0 |
| **P5c** | UI 对齐细化（信息条/分区/网格文案/结构页 DDL/历史浮层） | P5a、P5b | `database_browser_page.go` 附近的绘制文件、`database_browser.go` 绘制分发、`database_ui.go`、`database_sql_*` 浮层绘制、`internal/i18n/database.go` | UI-01…UI-08、UI-14、UI-16/17、UI-18；不引入新写语义 | P1/P2 |
| **P5d** | 分页/视角兼容映射 + 性能达标门禁 | P5c | `database_browser_page.go:261`、`database_persist.go:237-288`（只加映射，不改键）、对象树/搜索绘制文件、测量脚本（不入业务代码） | PERF-03…PERF-08、UI-08、FN-18/19 | P1 |
| **P5e** | 对象能力（ER 图/结构对比/数据字典/新建表）——**默认不启动，需 G.4 拍板** | P5d + 用户批准 | `database_browser*.go`、`database_objects*.go`（新）、`internal/i18n/database.go` | 所有 DDL 二次确认；只读/生产保护生效；结构对比无隐写 | P2 |

`implementation-plan.md` 的 P5f（手动事务/Redis 诊断）保持原计划，不计入本对齐基线。

### F.2 与原实施规划的差异

| 差异 | 原规划 | 本方案 | 原因 |
| --- | --- | --- | --- |
| 跨连接 SQL 收藏 | 未显式排期（历史工作流为按 profile+kind） | 提前到 P5b | `10-sql-history-favorites.png` 明示「不包含连接信息」+ 26 条真实收藏，为 P0 证据（`competitive-analysis.md:119,145-146`） |
| 书签搜索/分组 | P5b | P5b 不变，但与 P0-1 绑定 | 88 条真实书签查找效率（`competitive-analysis.md:152`） |
| UI 对齐 | 隐含在向导/主页实现中 | 独立 P5c | 14 张截图要求逐控件可验收，避免只对齐字段不对齐层级 |
| 性能 | 指标为「设计目标」 | 独立 P5d 门禁，必须给 CI deb 实测值 | `spec.md:281`、`AGENTS.md:59-68` |
| 对象能力 | P5e | 条件启动（G.4） | 截图有入口但未验证功能；避免假按钮 |

---

## G. 风险与未决项（已按建议拍板，2026-12-01）

> **审批记录（2026-12-01）**：用户确认「需要拍板的按建议来」。G.1–G.7 全部采纳上表「建议默认值」：只读默认关（仅对齐警示文案）、26 条旧收藏不自动全局（提供逐条「设为全局」）、不加快捷连接按钮（用「保存后打开」开关承载）、ER 图/结构对比/数据字典留 P5e 不启动、密码按 spec 不回显（占位「已保存，留空不修改」）、分页保持 25（新增 20 兼容项）、历史保持按连接（仅加「全部连接」只读聚合）。据此基线批准，进入 P5a 实施；P5e 需再次拍板。

| # | 问题 | 影响 | 建议默认值 | 证据 |
| --- | --- | --- | --- | --- |
| G.1 | 只读模式默认开（electerm）还是默认关（motty 规格）？ | 切换会改变所有新建连接行为；涉及安全语义 | **保持默认关**，只对齐警示文案；如用户要求改为开，单独切片并回归 P1e | `electerm-ui/12-new-connection-form.png`（只读开关为开）；`interaction.md:77`（默认关闭） |
| G.2 | 26 条既有收藏是否自动升级为「全局」？ | 自动升级可能把业务 SQL 暴露到其他连接；不升级则用户需手动标记 | **不自动升级**，旧记录保持连接范围；UI 提供逐条「设为全局」 | `competitive-analysis.md:145-146`；`database_persist.go:215-226` |
| G.3 | 是否新增「保存并连接 / 保存并新建 / 连接」快捷按钮？ | 与 v6「保存与连接解耦」冲突；增加隐式连接会改变 US-02 | **不新增**，用「保存后打开」开关承载；若用户坚持，作为 P5c 附加项 | `spec.md:191-192`；`interaction.md:120-125`；`electerm-ui/14` |
| G.4 | ER 图 / 结构对比 / 表设计 / 导出数据字典是否纳入本轮？ | 需 DDL 自动提交边界与只读门禁设计；截图仅证明入口存在 | **不纳入**，留 P5e；本轮不渲染假入口 | `electerm-ui/09`；`spec.md:345`；`implementation-plan.md:170-175` |
| G.5 | 密码回显：当前编辑会读 vault 填入表单（`database.go:143-149`），v6 要求不回显（`spec.md:172`） | 修正会影响依赖回显的用户；不修正则违反审批基线 | **按 spec 修正**，占位「已保存，留空不修改」；列为 P2-1 | `database.go:143-149`；`interaction.md:82` |
| G.6 | 分页默认 25 vs electerm 50；是否改默认值？ | 改默认会影响所有表视角与历史偏好 | **保持 25**，新增 20 兼容项；导入视角显示来源标记 | `database_browser_page.go:261`；`competitive-analysis.md:150,158` |
| G.7 | 历史是否也要全局范围？ | 截图底部说明同时覆盖历史/收藏，但条目带连接标注 | **历史保持按连接**，仅增加「全部连接」只读聚合；收藏/文件夹支持全局 | `electerm-ui/10`；`competitive-analysis.md:120` |

### 仍未验证的 UI 细节（不得写成已对齐）

- Redis 专项键视图、导入弹窗、SQL 多结果切换、数据库会话页：14 张截图未覆盖（`competitive-analysis.md:82,173`）。
- 真实写入/取消/导入/导出/连接失败态：electerm 侧仅截图可见数据与连接成功态，未执行写操作（`competitive-analysis.md:174`）。
- 版本口径：安装包 44.11.5、页面自报 5.20.0，未假设等同（`competitive-analysis.md:176`）。
- 上游 CI 基线失败（Windows `recordingDesktop` 重复声明、Linux 8 项 workbench 失败）仍在（`implementation-plan.md:281-285`）；本方案验收不得宣称「全绿」。
- 工作区存在未提交改动，所有 `文件:行号` 以本轮读取版本为准；后续变更须重新核对（`competitive-analysis.md:177`）。
