# 数据库浏览器易用性批次 5 · 分析与落地方案

> 编号：006-database-browser / usability-batch5
> 依据：2026-12-02 至 12-04 提交审查 + UI 专家（涂悦目）评估 + 键盘/文案复核
> 状态：待用户审批；审批前不修改产品代码
> 草图：`sketch.html`（落地后形态，可点击）
> 更新日期：2026-12-04

## 1. 提交审查结论（最近两天，12-02 至 12-04）

范围：`fix/database-tabs-schema` 上 10 个数据库/CI 直接提交 + 3 次上游 merge（0.4.56/0.4.58/0.4.60）。

| 检查项 | 结论 |
| --- | --- |
| 数据库定向测试 | `TestDatabase`+`TestRedis` PASS（本地 2.98s）；`internal/dbclient` PASS（6.1s） |
| CI Go tests（HEAD `14719e55`） | 12 分片失败，**无一 TestDatabase 失败**；全部为 implementation-plan §13.2/13.4 记录的上游基线失败（主机对话框/补全/终端/SFTP 分配类），viva pin 升至 `0e48832` 后范围扩大 |
| i18n 三语键 | english/chinese/traditional 各 232 键完全一致 |
| 去耦合纪律 | merge 冲突收敛（9→4）；数据库逻辑均在 `database*.go` 独立文件；白名单外共享文件改动全部来自上游 merge |
| viva 纪律 | 本地 viva 领先 CI pin 4 个提交，均为 viva 上游提交，无本地补丁 |

提交质量问题（不阻塞，记录在案）：

1. **单 parent 的 "merge" 提交**：`63169a5b`、`240325c0` 标称 Merge upstream/main 但只有 1 个 parent（rebase 式整合）。已核验上游 0.4.56/0.4.59/0.4.60 发布提交均从 HEAD 可达，内容无丢失；后续合上游建议保持真 merge，便于 `git log` 追溯上游边界。
2. **本地 viva 与 CI pin 分叉**：本地跑 `TestDialogButtonsFit…`（按钮宽度度量）失败与 CI 同名失败并非同一原因——本地是 viva `76d44fb` 领先导致，CI 是 `0e48832` 基线。对比两环境结果时需注明各自 viva。

## 2. 易用性发现（批次 5 范围）

严重程度：高 = 影响核心操作效率或造成误操作；中 = 增加学习成本或信息层级不当；低 = 打磨项。

| # | 位置 | 级别 | 发现 | 建议方向 |
| --- | --- | --- | --- | --- |
| U1 | `database_browser_page.go:263-287` + `database_edit.go:1158-1195` | 高 | 数据页动作行约 12 个按钮（刷新/筛选/排序/列/导出/导出▾/新增/复制▾/编辑/删除/导入/检查器），多选时再追加 批量设置/查找替换；900x620 下 Flow 换行占 2-3 行，压缩表格可读高度 | 按语义分组：**视图**（刷新/筛选/排序/列）｜**行**（新增/复制/编辑/删除/导入）｜**导出**；组间竖线分隔；批量两钮仅在 `resultSelection.Len()>0` 时渲染（现已如此，保留） |
| U2 | `database_browser_page.go:484-488` | 高 | 表头漏斗需「点击→面板→应用」三步，且激活态只是列头小图标，可发现性弱；electerm 的表头下输入行回车即筛（viva 能力边界禁用该形态，spec §3） | 激活列漏斗用 accent 色 + 列名 tooltip；点击漏斗打开条件面板后焦点落该行值输入框；值框内 Enter 直接触发「应用并查询」 |
| U3 | `database_redis_browser.go:713-717`、`i18n/database.go:729` | 高 | Redis 值面板编辑入口分叉：值面板「编辑」按钮仅在选中键后出现，双击键行为隐藏路径；且中文空态文案「点击另一个键」在**未选中任何键**时语义错误（英文 "Select a key to view its value" 正确）——ARDM 复跑时改坏了中文 | 中文/繁体空态文案改为「点击键名查看值 · 双击直接编辑」；键表空态同步；值面板编辑按钮与双击行为保持等价 |
| U4 | `database_window.go:556`、`i18n/database.go:329/569/809` | 中 | 窗口/页签标题直接拼 `w.profile.Kind`，显示小写 `mysql`/`redis`，观感随意 | i18n 新增 `KindMySQL`/`KindRedis`（MySQL/Redis 大写品牌名），标题格式串不变 |
| U5 | `database_browser_page.go:425-432` | 中 | 面包屑+统计拼进同一个 `ui.Text` 且 `Ellipsis`：窄窗口先截断右侧统计「总 N」，统计恰是最该保留的信息 | 拆两个 Text：面包屑 `WeightMedium` Grow(1) Shrink(1)，统计 `FontSizeS` Shrink(0)，统计永不截断、面包屑让位 |
| U6 | `database_redis_browser.go:676-684` | 中 | Redis Row A 的 SCAN 游标输入框（92px）+「应用」对用户无意义（游标是协议内部值），却常驻占宽 | 游标输入收敛进「跳页」下拉（点开才见游标框）；Row A 保留 上/下页 + 页码即可 |
| U7 | `database_redis_browser.go:630-634` | 中 | 「删除键」（单选，走 `w.result` 选中）与「删除选中」（复选批量）两个相邻按钮，单/多选语义分叉，易误触 | 合并为单入口「删除」：`keySelection.Len()>0` 时显示「删除选中 (N)」走批量，否则走单键删除；命中 ID 收敛一个 |
| U8 | `database_window.go:1557-1570` | 中 | 数据库窗口快捷键仅 Ctrl+Enter（运行）、Ctrl+Shift+F（格式化，且 `Target` 限定 SQL 编辑器）、关标签 chord；数据页无刷新快捷键，electerm 有 F5/Cmd-R 心智 | `shortcut()` 增加 F5 → 当前页签的刷新动作（数据页重查、结构页重载、会话页重查、Redis 键空间重扫）；i18n 提示行同步 |
| U9 | `database_redis_browser.go:364-381` | 低 | 键表复选框选择是**行号集合**，重建/排序即清空（`keySelection.Clear()`），批量删除意图静默丢失 | 选择改为按键名集合存储（渲染时映射回行号）；行序变化保留选择，键消失时剔除并提示 |
| U10 | `database_browser_page.go:662-682`、`database_redis_browser.go:688-695` | 低 | 加载/错误态均为居中/单行纯文字，无重试入口；数据页空态与 Redis `problemLine` 风格不一 | 错误态追加「重试」小按钮（复用各自刷新 hit）；两页统一用居中图标+文案+重试的空态组件 |

明确延续不做（维持批次 4 结论）：表头下输入行（viva 表格自管 OffsetX，必错位）、行内铅笔图标、类型彩色徽标、全屏、表大小统计。

## 3. 落地方案

### 3.1 分批

| 批次 | 内容 | 文件 |
| --- | --- | --- |
| B5-1（文案与标题） | U3 i18n 修复、U4 Kind 大写化 | `i18n/database.go`、`database_window.go`（1 处调用不变） |
| B5-2（数据页） | U1 动作行分组、U5 面包屑/统计拆分、U2 漏斗增强 | `database_browser_page.go`、`database_edit.go`（`declareResultActions` 加组分隔）、`database_view_page.go`（面板焦点/Enter） |
| B5-3（Redis） | U6 游标收敛、U7 删除入口合并、U9 按名保留选择 | `database_redis_browser.go`、i18n 3 键 |
| B5-4（全局） | U8 F5 快捷键、U10 空态/错误统一 | `database_window.go`、`database_browser_page.go`、`database_redis_browser.go` |

依赖：B5-1 独立可先行；B5-2/B5-3 并行；B5-4 依赖 B5-2 的刷新 hit 复用确认（现成，无新增）。

### 3.2 关键实现口径

- **U1 分组**：`declareBrowserDataActions` 内三段之间插 `ui.Divider`（竖线，`components` 现有）；不改任何 hit ID；`declareBrowserQueryActions`/`StructureActions` 同样加组分隔保持一致。
- **U2 漏斗**：`openHeaderBrowserFilter(column)` 打开面板后 `c.After` 聚焦 `hitDatabaseWindowConditionValue.At(最新行)`；`declareBrowserDataPanel` 的值输入框响应 Enter → 等价点击「应用」（复用 `hitDatabaseWindowBrowserFilterApply` 现有分支）。
- **U6 游标**：`redisJumpField` 从 Row A 移除，改 `hitDatabaseWindowRedisJump` 打开的小面板（含游标框 + 应用 + 说明「游标来自 SCAN，供高级用户」）；上下页/页码保持。
- **U9 按名选择**：`keySelection` 语义改为 `map[string]bool`（键名→勾选）；`sortRedisKeyRows`/`rebuildRedisKeyRows` 不再 Clear，改为按新行序渲染勾选；`deleteSelectedRedisKeys` 按名取行。注意 viva `ui.Selection` 是行号语义，需在渲染处双向映射，不改 viva。
- **U8 F5**：`shortcut()` 在 Ctrl+Enter 之前加 `event.Key == gfx.KeyF5` 分支，按 `browserTab` 分发到既有刷新函数；`embedded` 模式同样生效。

### 3.3 验证口径

1. `gofmt -l` 无输出；`go vet ./internal/workbench ./internal/i18n`。
2. `go test ./internal/workbench -run 'TestDatabase' -count=1` 全绿。
3. 新增测试：`TestDatabaseBrowserActionsGrouping`（组分隔存在、批量按钮仅多选渲染）、`TestDatabaseHeaderFilterEnterApplies`、`TestDatabaseRedisSelectionSurvivesSort`（按键名保留）、`TestDatabaseWindowF5Refreshes`。
4. headless 截图更新 `artifacts/headless/database-usability-batch5/`：数据页 1400x900、960x600、Redis 键页、暗色，README 按 artifacts 结构写。
5. 界面观感验证走 CI deb + Xvfb，不在本地编译。

## 4. 风险

| 风险 | 缓解 |
| --- | --- |
| U9 行号→键名映射与 viva Selection 交互引入回归 | 单测覆盖排序/翻页/键消失三场景；选择集合仅在本页使用 |
| U2 Enter 应用与「仅草稿不查询」既有语义冲突 | 面板头部提示改为「Enter 应用查询」；保留「应用不查询」的按钮路径 |
| U7 合并删除入口改 hit 语义 | 命中 ID 不新增，按 `keySelection.Len()` 分支到既有两个实现 |
| F5 与终端类 F 键冲突 | 仅数据库窗口作用域内处理，`embedded` 分支同样只在本窗口生效 |

## 5. 审批

请确认：U1 分组方式、U6 游标收敛进面板、U7 删除合并、U8 F5。批准后按 `tasks.md` 实施。
