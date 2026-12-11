# electerm 对齐 · 实施任务清单

> 对应 `spec.md`；状态：`[ ]` 待办 / `[~]` 进行中 / `[x]` 完成
> 每个任务完成后必须：`gofmt -l` 无输出 → `go build ./...` → `go test ./internal/workbench -run TestDatabase -count=1`

## T0 审批

- [x] 用户以「布局学习 electerm，业务逻辑也照搬 electerm」直接批准并纠正动作区位置（表格上方、靠左）
- 交付：审批记录写入本文件末尾

## T1 i18n 三语

- [x] 文件：`internal/i18n/database.go`
- 改动：新增 §5.6 的 11 个键（zh-Hans/zh-Hant/en 同批；项目无日语）
- 验证：`go vet ./internal/i18n`；`go test ./internal/i18n -count=1`

## T2 行号列（数据页 + SQL 结果页共用）

- [x] 文件：`internal/workbench/database_window.go`
- 改动：
  - `databaseResultSource` 增加 `numbered bool`，`Cell` 合成第 0 列行号（`strconv.Itoa(row+1)`），其余列 `column-1`
  - `rebuildResultColumns` 两分支头部插入 `#` 列（宽 56，不可排序），设置 `w.rows.numbered = true`
- 文件：`internal/workbench/database_browser_page.go`
  - 表头排序：`w.displayColumns[column-1]`；`FrozenColumns: w.frozenDisplayColumns()+1`
- 文件：`internal/workbench/database_window_page.go`
  - 结果区表头排序/预览同样减 1（先 grep `Sort()`、`displayColumns[` 确认全部消费点）
- 验证：
  - 新增测试：`TestDatabaseRowNumberColumn`（首列 1..N、排序映射正确）
  - 900x620 命中测试同步

## T3 主区动作行（表格上方、靠左）

- [x] 文件：`internal/workbench/database_browser_page.go`、`database_window_page.go`、`database_sessions_page.go`
  - `declareBrowserActions(c)`：`ui.Flow` 左对齐、可换行，按页签渲染动作组
  - 数据（刷新/筛选/排序/列/结果动作/检查器）、查询（运行/取消/格式化/结果动作）、
    结构（设计表/复制表/比较/关系/刷新）、会话（刷新/终止）、连接（编辑配置/临时解锁只读）
- [x] 文件：`internal/workbench/database_edit.go`
  - `declareResultActions` 输出为动作行内联按钮，顺序对齐 electerm（导出 → 导出▾ → 新增 → 复制 → 编辑 → 删除 → 导入）
- 验证：900x620 / 960x600 命中测试与截图；动作行自动换行无溢出
- 说明：**不含左侧动作区**，左侧栏只保留对象树与搜索（用户两次纠正后的最终布局）

## T3b 主区工具条收敛

- [x] 文件：`internal/workbench/database_browser_page.go`
- 改动 `declareBrowserData`：
  - Row A 仅保留：面包屑 `库.表` + `m.BrowseStatsFmt` + Spacer + `pagination.View`
  - 表格上方只留 `declareBrowserActions` 动作行，移除重复的「筛选/排序/列/刷新」文字行（hit ID 不变）
  - 移除表格下方分页（只保留 Row A 一处）
- 验证：分页翻页/跳页行为不变；900x620 不溢出

## T3c 只读 / 生产保护配置驱动

- [x] 文件：`internal/workbench/database_persist.go`、`database_ui.go`（只读校验，不新增字段）
- 改动：
  - 确认 `ReadOnly` / `ProductionProtection` 仍由 profile 持久化字段驱动，页面不新增开关
  - 动作行「编辑连接配置」复用连接编辑入口；保存后徽标/门禁即时生效
  - 保留 `unlockProductionWrites`（5 分钟）与 `unlockWrites`（1/5 分钟），均为会话级、不写配置
- 验证：既有 `TestDatabaseReadOnlyTogglePersistsToConnectionProfile`、
  `TestDatabaseProductionUnlockIsPerTabAndExpires`、`TestDatabaseSecurityConfigurationIsOptionalAndPersistent`
  已覆盖「配置改后门禁同步、临时解除不改 profile」，未新增重复测试

## T4 表头筛选

- [x] 文件：`internal/workbench/database_window.go`
  - 数据页列 `Filterable:true`，`Filtered` = 该列存在生效条件
- 文件：`internal/workbench/database_browser_page.go`
  - `area.FilterClicked()` → `openHeaderBrowserFilter(w.displayColumns[column-1])`
- 文件：`internal/workbench/database_view_page.go`
  - 新增 `openHeaderBrowserFilter(column string)`：已有该列条件则仅打开面板，否则追加 `contains` 条件并 `syncFilterConditionValues(true)`
- 验证：新增测试 `TestDatabaseHeaderFilterPrefill`

## T5 Redis 键表三列 + 类型/TTL

- [x] 文件：`internal/workbench/database_redis_browser.go`
  - 结构体新增：`database`、`dbKeys`、`rows`、`types`、`ttls`、`table`、`pageSize`、`detailKey`、`detail`
  - 新增纯函数：
    - `redisTTLLabel(ttlMillis int64) string` → `无过期` / `1d` / `2h30m`
    - `parseRedisKeySummaries(result dbclient.Result) ([]string, []int64, error)` → 配对校验
    - `parseRedisInfoKeyspace(text string) map[int]int`
  - 新增 `runRedisKeySummaries(ctx, client, keys)`：单次 `EVAL`（脚本见 spec §5.4.2），200 键上限
  - `loadRedisKeyspace` 完成回调：排序后生成 `browser.rows`；EVAL 失败降级仅键列 + `m.RedisSummaryUnavailable`
  - `declareBrowserData` Redis 分支：独立 `ui.Table` + `browser.source`，列 键/类型/TTL
  - `RowClicked` → 选中键；双击 → 编辑；`selectedObjectName` 优先 `browser.selected`
- 验证：
  - `TestRedisTTLLabel`、`TestParseRedisKeySummaries`、`TestParseRedisInfoKeyspace`
  - fake client 测试 EVAL 请求参数与降级路径

## T6 Redis 值面板

- [x] 文件：`internal/workbench/database_redis_browser.go`
- 改动：
  - `inspectRedisKey` 完成后记录 `browser.detailKey`，结果用独立只读表渲染（`Splitter` 下方，默认 0.62）
  - 列取检查结果 `w.result.Columns`（键/类型/TTL/值），宽度 240/100/100 + 末列弹性
  - 面板头：键 · 类型 · TTL + 编辑按钮；空态 `m.RedisSelectKeyHint`
  - 键表与值表各自 `TableState`
- 验证：`TestDatabaseRedisDetailPaneSelection`

## T7 Redis 侧栏 db0–db15 + 切换库

- [x] 文件：`internal/workbench/database_browser.go`
  - `rebuildRedisTreeRows`：16 行 dbN（键数）+ 当前库键
  - `chooseBrowserSchemaRow` 识别 dbN → `switchRedisDatabase(n)`
- 文件：`internal/workbench/database_redis_browser.go`
  - `switchRedisDatabase(n)`：`cancelCommand()` → `Exec("SELECT n")` → 成功重置 cursor/keys/types 并重扫；失败保留当前库并报错
  - `loadRedisInfoKeyspace()`：`INFO keyspace` 解析进 `dbKeys`
- 验证：`TestDatabaseRedisDatabaseSwitch`（fake client）

## T8 Redis 动作收进表格上方动作行

- [x] 文件：`internal/workbench/database_redis_browser.go`、`database_browser_page.go`
- 改动：
  - `declareRedisActions`（表格上方动作行，Redis）：刷新/新增键/复制键名/删除键/查看数据/TTL/重命名/MONITOR + MATCH 输入与应用 + 安全（编辑连接配置/临时解锁只读）
  - 主区工具条只留 `db{N}` 面包屑、Spacer、分页与 `200/页`
  - `deleteRedisKey()`：`confirmWrite` + `DEL`，走只读/生产门禁
  - 复制键名：`copyDatabaseText`
  - Redis 页签「控制台」→「终端」（`browserTabLabel`）
- 验证：`TestDatabaseRedisDeleteGuard`（只读时拒绝、生产需确认）；MATCH 过滤生效

## T9 测试与命中同步

- [x] 文件：`internal/workbench/database_library_test.go`、`database_browser_test.go`、`database_edit_test.go`、`database_electerm_parity_test.go`
- 改动：
  - 同步 900x620 最小窗口 hit 列表（动作行控件 ID 迁移）
  - 行号列断言、表头筛选断言、Redis 三列/值面板断言、EVAL 汇总/降级断言
- 验证：`go test ./internal/workbench -run TestDatabase -count=1`

## T10 全量验证与提交

- [x] 验证命令（本地禁止 `go build`，以 `go vet` + 定向测试 + 截图代替）：
  ```sh
  /home/dp25/.local/opt/go1.26.11/bin/gofmt -l internal/workbench internal/i18n
  /home/dp25/.local/opt/go1.26.11/bin/go vet ./internal/workbench ./internal/i18n
  /home/dp25/.local/opt/go1.26.11/bin/go test ./internal/workbench -run TestDatabase -count=1
  MOTTY_DATABASE_ACCEPTANCE_DIR=$PWD/artifacts/headless/database-acceptance-electerm \
    /home/dp25/.local/opt/go1.26.11/bin/go test ./internal/workbench -run TestDatabaseAcceptanceShots -count=1
  ```
- [ ] 提交：按批次 `git commit <文件>`；未获指示不推送、不打 tag
- 交付说明：逐条对照 spec §7 验收标准与截图，列出未做项（§6）

## 审批记录

- 2026-12-03：用户以截图纠正动作区应在主区表格上方、靠左（非左侧边栏）；
  随后以 electerm 数据页截图指示「布局学习 electerm，业务逻辑也照搬 electerm」，
  §4 决策与 §5.1 布局按此执行（表头筛选、徽标降级为文本、表大小暂不做三项保留）。
