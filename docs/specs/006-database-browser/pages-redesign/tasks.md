# 第二批任务清单

> 规格：`spec.md`；完成后逐项勾选并记录验证结果。

## 任务

1. [x] i18n：`DatabaseMessages` 新增键，英/简/繁三表同步。
2. [x] 数据页：删除底部分栏预览与 `browserPreview` 字段，测试字面量同步。
3. [x] 数据页：右侧 292px 检查器 + 状态行切换按钮 + 关闭/复制/编辑行。
4. [x] 数据页：检查器列/行/长度/值元信息与空态。
5. [x] 查询页：Tabs 行末查询库入口。
6. [x] 查询页：编辑器卡片（head/body/foot）+ `querySplit` 分隔。
7. [x] 查询页：删除历史/收藏下拉与清空历史按钮，清理 `historyChoice`/`favoriteChoice` 死字段。
8. [x] 查询库：840 宽，文件夹栏 + 列表 + 预览 + 底部提示/动作。
9. [x] 查询库：行结构扩展（Badge/Snippet/Meta/Statement），历史模式隐藏文件夹栏。
10. [x] 测试：更新 `database_library_test.go` 最小尺寸 hit 断言。
11. [x] 验证：`gofmt`、`go vet`、`go test ./internal/workbench -run 'TestDatabase' -count=1` 通过。
12. [x] 汇报：变更、已验证项、未验证项（检查器类型列、实机外观）。

## 结果

- `go test ./internal/workbench -run 'TestDatabase' -count=1` → ok（2.94s）。
- `go vet ./internal/workbench ./internal/i18n` → 通过；`gofmt -l` 无输出。
- 全量 `go test ./internal/workbench` 在 600s 超时，卡在与本批无关的 `notes_window_edit_test.go` / `background_test.go`，不作为回归结论。
- 未验证：真实 CI deb 上的检查器/查询页/查询库外观与交互；检查器“类型”因 `dbclient.Result` 无列类型元数据而未显示。

## 记录

- 起始日期：2026-12-02
- 代码基线：第一批未提交改动之上继续。

---

# 第三批任务清单

> 规格：`spec.md` 第 8-17 节；完成后逐项勾选并记录验证结果。

## 任务

1. [x] i18n：新增第三批键（目录统计/相对时间/清除筛选/计数/会话/收藏说明/删除影响），三语同步。
2. [x] 目录页：类型筛选改三段式按钮 + 右侧 `显示 X / 共 Y`。
3. [x] 目录页：命名分组头显示数量。
4. [x] 目录页：`LastOpenedAt` 相对时间（打开窗口时写入，0 不显示）。
5. [x] 目录页：无连接空态加添加入口；无匹配空态加“清除筛选 + 添加数据库”。
6. [x] 数据页：panelbar 筛选/排序 chip + 单条 × 移除（新增两个移除方法）。
7. [x] 数据页：状态行追加表名与筛选/排序计数。
8. [x] 结构页：状态行追加已加载的字段/索引计数。
9. [x] 会话页：工具栏（自动刷新 10 秒 + 上次成功）+ 7 项摘要 + 双表并排。
10. [x] 收藏对话框：480 宽 + 说明 + 名称/文件夹/SQL 标签。
11. [x] 删除连接对话框：四项影响清单 + 勾选后确认可用（`deleteAck`）。
12. [x] 测试：无需改断言；两处最小尺寸布局冲突按最小改动修正（收藏对话框去固定高度、会话工具栏拆行 / Switch 改图标型）。
13. [x] 验证：`gofmt`、`go vet`、`go test ./internal/workbench -run 'TestDatabase' -count=1` 通过。
14. [x] 汇报：变更、已验证项、未验证项（实机外观、结构页 engine/charset、结果头复制/导出未重复）。

## 结果

- `go vet ./internal/workbench ./internal/i18n` → 通过；`gofmt -l internal/workbench internal/i18n` 无输出。
- `go test ./internal/workbench -run 'TestDatabase' -count=1` → ok（4.27s）。
- `go test ./internal/i18n -count=1` → ok。
- 布局回归修正：`TestDatabaseNativeWindowPaintsLibraryControlsAtMinimumSize`（收藏对话框去固定高度）与 `TestDatabaseSessionsNativeMinimumWindow`（会话工具栏拆为两行、Switch 改图标型避免标签重叠）均通过。
- 未验证：真实 CI deb 上的目录页/数据页/结构页/会话页外观与交互；结构页未显示 engine/charset（`dbclient` 无元数据）；查询结果头复制/导出按规格不重复添加（现有操作行/工具栏已有同 hit）。

---

# 第四批任务清单（反馈迭代：预览面板与标签宽度）

> 来源：真实界面反馈截图（数据页标签栏、右侧检查器、查询结果留白）。本批修正第三批的右侧检查器布局。

## 任务

1. [x] 标签栏：去掉 `Tabs` 的 `Grow(1)`，标签按内容宽度排列；右侧用 `Spacer` 把查询库按钮推到行末。
2. [x] 数据页：单元格检查器从右侧 292px 固定列移到表格下方，占满整行宽；高度由新增 `inspectorSplit` 分隔条调整（默认约 68% 给表格）。
3. [x] 检查器内容：列 / 行 / 长度合并为头部一行元信息，复制值、编辑行、关闭并入头部，值区占剩余高度。
4. [x] 数据页：点击单元格自动展开下方面板；新建窗口默认隐藏，状态行的显示/隐藏按钮保留。
5. [x] 查询页：结果表支持点击单元格查看（`pointer` 处理扩展到查询页），检查器同样位于结果表下方；结果状态行增加显示/隐藏按钮。
6. [x] 查询结果列宽：不超过 16 列时按表格实际宽度均分（`Width: 0` 走 viva 的均分布局），消除右侧留白；更宽结果保留固定列宽与横向滚动。
7. [x] 移除按工作区宽度估算的 `stretchResultColumns`：该估算在最小窗口下会把表格撑出边界，已由第 6 条替代。
8. [x] 结构页：字段 / 索引 / DDL 子标签去掉 `FillWidth`，改为按内容宽度排列，不再把三个标签均分整行。

## 结果

- `gofmt -l internal/workbench internal/i18n` 无输出；`go vet ./internal/workbench` 通过。
- `go test ./internal/workbench -run 'TestDatabase' -count=1` → ok（3.49s），含 `TestDatabaseBrowserNativeDataPanelsHandleInputsAtMinimumSize`；结构页子标签修正后复跑 ok（4.25s）。
- 未验证：真实 CI deb 上的外观与拖拽手感；数据页列宽仍通过“列”面板的滑杆调整（viva `Table` 没有拖动列宽 API）；超过 16 列的查询结果仍为固定列宽 + 横向滚动。

---

# 第五批任务清单（数据页工具栏、筛选与排序）

> 来源：真实界面反馈（顶部菜单/设置分散在右侧；筛选疑似无效；排序不可用）。

## 任务

1. [x] 数据页工具栏靠左：筛选 / 排序 / 列三个入口排在最前，已应用的条件与排序 chip 紧随其后，不再用 `Spacer` 推到右侧。
2. [x] 筛选面板移到工具栏正下方（表格上方），打开即可见；面板与表格按剩余高度分配，不再挤在表格下方只剩一条缝。
3. [x] 筛选按钮显示已启用条件数；快速筛选显示为可移除 chip；条件 chip 仍可单条移除并重新查询。
4. [x] 修复表头排序重复触发：`ui.TableState.Sort` 每帧都返回已选列，旧代码每次重绘都会再次应用排序并重新查询；改为记录上次表头状态，只在变化时应用。
5. [x] 表头点击改为单列排序（升 / 降），替换草稿排序；工具栏排序 chip 显示方向，点击切换升降序，× 移除并立即重查。
6. [x] 排序面板重排：序号 + 自适应列选择 + 升序/降序分段按钮 + 删除；顶部“添加排序 / 重置 / 应用”靠左；应用后同步表头箭头。
7. [x] 排序清空、面板应用、chip 移除后都调用 `syncHeaderSortState`，保证表头箭头与实际 `ORDER BY` 一致。

## 结果

- `gofmt -l internal/workbench` 无输出；`go vet ./internal/workbench` 通过。
- `go test ./internal/workbench -run 'TestDatabase' -count=1` → ok（3.21s），含最小尺寸面板输入测试（滚动坐标改为跟随面板位置）。
- 未验证：真实 CI deb 上的筛选/排序交互手感；筛选仍只对表浏览生效，查询结果不走该面板。

---

# 第六批任务清单（表设计器 · Phase 2）

> 来源：`database-workbench-v2.md` Phase 2。设计器只生成 SQL，不执行。

## 任务

1. [x] 结构页工具栏新增“设计器”入口；字段信息未加载、正在执行或没有表时禁用。
2. [x] 设计器对话框：从 `SHOW FULL COLUMNS` 快照生成草稿，逐字段编辑名称、类型、可空、默认值、注释。
3. [x] 新增字段、修改字段（含重命名）、删除字段（可恢复）；底部实时显示新增 / 修改 / 删除计数。
4. [x] 生成 `ALTER TABLE`：`ADD COLUMN` / `MODIFY COLUMN` / `CHANGE COLUMN` / `DROP COLUMN`；标识符反引号转义，注释单引号转义。
5. [x] 输入校验：字段名白名单、类型字符集；默认值与 extra 拒绝分号、反引号、注释符和未闭合引号。
6. [x] “生成 SQL（不执行）”写入查询编辑器并切到查询页，随后关闭设计器；不直接执行任何语句。
7. [ ] 索引草稿（新增 / 删除索引）与“复制表”入口留待下一批。

## 结果

- `gofmt -l internal/workbench internal/i18n` 无输出；`go vet ./internal/workbench` 通过。
- `go test ./internal/workbench -run 'TestDatabase' -count=1` → ok（4.70s），新增 4 个设计器单测（SQL 生成、注入拒绝、写入编辑器、无变更）。
- `go test ./internal/i18n -count=1` → ok。
- 说明：共享 `../viva` 工作区已前进到含破坏性 API 变更的提交（`TableSpec.Checked` 被 `Selection`/`Checkboxes` 取代），motty 尚未迁移；本地验证使用临时 worktree 固定在 CI 记录的 `68f33d79`，未改动共享 viva 工作区。
- 未验证：真实 CI deb 上的对话框外观、输入焦点顺序与滚动手感；索引编辑尚未实现。

---

# 第七批任务清单（P2 收尾 · P3–P6）

> 规格：`../database-workbench-v2.md` 第 7 节（decision-complete，含文件与函数）。
> 每组完成后运行规格 7.6 的验证命令并在此勾选，再进入下一组。

## P2 收尾：索引草稿 + 复制表

1. [x] `database_designer_index.go`：索引草稿模型（新增/删除/恢复/改名/唯一/列）、`ADD/DROP INDEX` 生成、PRIMARY 保护。
2. [x] `database_designer.go`：索引计入变更计数与 SQL；对话框追加索引区。
3. [x] `database_duplicate.go`：复制表对话框、`CREATE TABLE ... LIKE`（可选 `INSERT ... SELECT`）、名称校验。
4. [x] 结构页“复制表”入口、hits 与 `act` 分发。
5. [x] i18n 索引/复制表键三语同步。
6. [x] 测试：索引 SQL、PRIMARY、注入拒绝、复制表 SQL/非法名。
7. [x] 验证：gofmt、vet、`TestDatabase`、i18n。

## P2 结果

- `go vet` 通过；`gofmt -l` 无输出。
- `go test ./internal/workbench -run 'TestDatabase' -count=1` → ok（3.92s）；`./internal/i18n` → ok。
- 未验证：真实 deb 上的设计器索引区与复制表对话框外观、焦点顺序。

## P3：多结果集页签 + 消息页 + TSV/Markdown

8. [x] `declareSQLBatchResults`：≤10 条用 Tabs，>10 回退 Select；短标签 `#n · 状态`。
9. [x] 消息/错误页：无列结果展示原语句、成功影响行数或失败原因。
10. [x] 导出 `tsv` / `markdown` 实现与格式选择同步（数据页与结果页）。
11. [x] 测试：TSV/Markdown 断言、批处理失败语句展示、原 hit 断言仍成立。
12. [x] 验证：同 7.6。

## P3 结果

- `go vet` 通过；`gofmt -l` 无输出。
- `go test ./internal/workbench -run 'TestDatabase' -count=1` → ok（5.41s）。
- 实现说明：≤10 条语句用 `ui.Tabs`（外层 Row 保留 `hitDatabaseWindowSQLResults`，标签为 `#n · 状态`），>10 条仍用 `ui.Select`；批处理无列结果展示原语句与成功/影响行数/失败原因；新增 `databaseResultTSVExport`/`databaseResultMarkdownExport`（TSV 制表符与换行转义、Markdown 竖线转义与 `<br>`）。
- 布局修正：数据页格式选择由 2 项改为 4 项后，`Choice` 等分宽度导致标签溢出，宽度调到 288 后最小窗口布局通过。
- 未验证：真实 deb 上的多结果页签外观与切换手感、TSV/Markdown 文件在外部工具中的呈现。

## P4：Redis 控制台历史/白名单 + MONITOR/PubSub

13. [x] `dbclient`：`Client.redisOptions`、`Monitor`、`Subscribe` 流式接口与单测。
14. [x] Redis 页签：`键空间 | 控制台 | 监控`；MySQL 页签不变。
15. [x] 控制台历史（最近 50 条、回填、清空）与“只读/需确认”分类提示。
16. [x] 监控页：模式/频道、开始/停止/暂停/清空/复制、5000 行环形缓冲、250ms 合并刷新。
17. [x] 验证：gofmt、vet、`TestDatabase`、`dbclient` 单测；真实 Redis 未验证前标注。

## P4 结果

- `go vet` 通过；`gofmt -l` 无输出。
- `go test ./internal/workbench -run 'TestDatabase' -count=1` → ok（4.65s）；`./internal/i18n` → ok；`./internal/dbclient` → ok（6.14s）。
- 实现说明：`dbclient.Client` 保存 `redisOptions`，`Monitor` 用独立连接（含 AUTH 握手）逐行回调，`Subscribe` 走 go-redis PubSub；workbench 新增 `database_redis_monitor.go`（5000 行环形缓冲、250ms 合并刷新、暂停/清空/复制）与 Redis 控制台历史（最近 50 条 chip、回填、清空、“只读/需确认”分类）。
- 未验证：真实 Redis 的 MONITOR/PubSub 输出、认证实例、真实 deb 上的监控页与控制台历史外观。

## P5：会话终止 + 导入三步 + 导出范围

18. [x] 会话表行选择 + “终止会话”确认（影响清单、当前连接禁用、只读/生产护栏）。
19. [x] 导入对话框改为第 2 步映射、第 3 步 20 行预览 + 语句预览 + 生产勾选，执行仍走 `confirmWrite`。
20. [x] 导出范围 `current/filtered/table`（仅 MySQL 浏览表时开放，只读查询，截断提示）。
21. [x] i18n 会话/导入/导出范围键三语同步。
22. [x] 验证：同 7.6，另加最小尺寸用例。

## P5 结果

- `go vet` 通过；`gofmt -l` 无输出。
- `go test ./internal/workbench -run 'TestDatabase' -count=1` → ok（5.60s）。
- 实现说明：会话页工具栏新增“终止会话”，选中行且非当前连接时可用；确认框列出 Id/User/Host/db/Command 五项，走现有只读/生产/写护栏（`executeWith`）。导入改为两步：映射（5 行预览）→ 预览与执行（20 行 + INSERT 前 400 字 + 生产勾选），执行仍走 `confirmWrite`。导出新增范围 `当前结果/筛选后/整表`（仅 MySQL 浏览表时显示），按范围执行只读 SELECT 并复用导出逻辑。
- 布局修正：新增范围与格式选择后，最小窗口工具条溢出；范围标签改为 `Current/Filtered/Table`、格式标签用 `MD`，宽度 174/156 后通过。
- 未验证：真实 deb 上的终止会话 / 导入预览 / 范围导出交互；真实服务器 KILL 权限与 MySQL/Redis 行为。

## P6：结构对比 / ER / AI 生成 SQL

23. [x] `database_compare.go`：双表字段/索引只读差异对话框与入口。
24. [x] `database_relations.go`：`information_schema` 外键只读列表与入口。
25. [x] `database_ai_sql.go`：需求 + 字段上下文，调用 `llm.Provider.Stream`，仅写入查询编辑器。
26. [x] i18n 对比/关系/AI 键三语同步。
27. [x] 验证：同 7.6；AI 无模型时禁用提示可见。
28. [x] 汇报：五组变更、已验证项、未验证项（真实 Redis/KILL/导入/AI、实机外观）。

## P6 结果

- `go vet` 通过；`gofmt -l` 无输出。
- `go test ./internal/workbench -run 'TestDatabase' -count=1` → ok（5.40s）；`./internal/i18n` → ok；`./internal/dbclient` → ok（6.14s）。
- 实现说明：结构页新增“对比”（同库另一表字段/索引差异，`SHOW FULL COLUMNS`/`SHOW INDEX` 只读加载）与“关系”（`information_schema.KEY_COLUMN_USAGE` 出/入外键，字符串标识符转义）；查询页新增“AI”（需求写入编辑器，`llm.Provider.Stream` 流式生成，完成后仅写入查询编辑器，不执行；无模型时打开即显示提示）。
- 新增单测：`databaseCompareRows` 三种差异、`databaseRelationsStatement` 转义、入/出关系行交换、AI 代码围栏剥离。
- 未验证：真实 deb 上的对比/关系/AI 对话框外观；真实 MySQL 的 information_schema 权限与 AI 流式输出。
