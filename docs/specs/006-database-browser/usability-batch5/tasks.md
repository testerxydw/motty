# 易用性批次 5 · 实施任务清单

> 对应 `spec.md`；状态：`[ ]` 待办 / `[~]` 进行中 / `[x]` 完成
> 每个任务完成后必须：`gofmt -l` 无输出 → `go vet ./internal/workbench ./internal/i18n` → `go test ./internal/workbench -run 'TestDatabase' -count=1`

## T0 审批

- [ ] 用户确认 U1 分组方式、U6 游标收敛、U7 删除合并、U8 F5 快捷键

## T1 B5-1 文案与标题

- [x] 文件：`internal/i18n/database.go`
  - `RedisSelectKeyHint` 中文/繁体改为「点击键名查看值 · 双击直接编辑」；英文同步为「Click a key to view its value · double-click to edit」
  - 新增 `KindMySQL` / `KindRedis`（三语同值）与 `RedisCursorHint`（三语）
- [x] 文件：`internal/workbench/database_window.go`、`database_browser_page.go`
  - 新增 `kindLabel()`：`profile.Kind` 映射品牌名；`WindowTitle` 格式串不变，两处拼接改用 `kindLabel()`
- 验证：`go test ./internal/i18n -count=1`；`TestDatabaseKindLabelUsesBrandNames`

## T2 B5-2 数据页

- [x] 动作行分组（U1）：`declareBrowserActions` 按页签渲染分组；`declareBrowserDataActions` 视图/行/导出三段间 `databaseActionGroupSeparator`（`ui.Divider` 在 Flow 内即竖线，高 18）；查询/结构/会话页同步加组分隔；连接级动作（编辑配置/解锁）并入各分组尾部
- [x] `declareExportActions` 从 `declareResultActions` 拆出（`database_edit.go`），导出移入独立组；hit ID 无新增
- [x] 面包屑/统计拆分（U5）：Row A 两个 `ui.Text`，面包屑 Grow(1) 可省略，统计 `Shrink(0)` 不截断
- [x] 漏斗增强（U2）：`headerFilterFocus` 字段记录漏斗预填列；`declareFilterConditions` 值框 `RequestFocus` 落焦 + `Submitted()`（Enter）触发 `hitDatabaseWindowFilterApply`
- [x] 空态重试（U10 前半）：`declareBrowserEmpty` 错误态（connect/batch/action/result error）显示「刷新」按钮（复用 `hitDatabaseWindowDataRefresh`）
- [x] 新增测试：`TestDatabaseBrowserActionsGrouping`、`TestDatabaseHeaderFilterEnterApplies`

## T3 B5-3 Redis

- [x] 游标收敛（U6）：Row A 移除常驻游标框，改「游标 ▾」按钮（`hitDatabaseWindowRedisJump`）+ `redisJumpPanel` 就地面板（游标框 Enter/应用/关闭 + `RedisCursorHint` 说明）；跳转后自动收起
- [x] 删除合并（U7）：单入口 `hitDatabaseWindowDelete`，`redisDeleteActionBatch()`（selectedKeys 与当前键表有交集）时显示 `redisDeleteActionLabel()`＝「删除选中 (N)」并走批量，否则单键；`hitDatabaseWindowRedisDeleteSelected` act 分支保留为直达批量路径
- [x] 选择按名保留（U9）：`selectedKeys map[string]bool` 为真源；`rebuildRedisKeyRows` 剔除已消失键、`sortRedisKeyRows` 不再清空改为 `syncRedisKeySelection()` 按行序重灌；表格勾选变化按行号同步回 selectedKeys；`resetRedisBrowser`/`loadRedisKeyspace(reset)`/`switchRedisDatabase` 清空选择
- [x] Redis 动作行分组（U1）：视图（刷新/MONITOR）｜键（新增/复制/查看/TTL/重命名/删除）｜过滤（MATCH/应用/重置）三组
- [x] 新增测试：`TestDatabaseRedisSelectionSurvivesRebuildAndSort`（替换原 Clears 语义测试）、`TestDatabaseRedisDeleteEntryFollowsSelection`；更新 `TestDatabaseRedisDeleteSelectedKeys` 夹具（按名选择）

## T4 B5-4 全局

- [x] F5 刷新（U8）：`shortcut()` 增加 `gfx.KeyF5` 分支 → `refreshCurrentTab()`：数据页重查（MySQL `browseMySQLData` / Redis `loadRedisKeyspace`）、结构页 `showMySQLStructure`、会话页 `refreshSessions`；SQL/MONITOR 页与无连接时不处理
- [x] 新增测试：`TestDatabaseWindowF5RefreshesDataTab`、`TestDatabaseWindowF5KeyEventRoutesToShortcut`

## T5 截图与验收

- [ ] `artifacts/headless/database-usability-batch5/`：数据页 1400x900、960x600、Redis 键页、暗色共 4-5 张，README 按 artifacts 结构
- [ ] 更新本文档状态勾选；界面观感验证走 CI deb + Xvfb，交付记录写明 CI run、deb 校验值、截图仓库路径

## 已验证层级（2026-12-04）

- `gofmt -l internal/workbench internal/i18n`：无输出
- `go vet ./internal/workbench ./internal/i18n`：通过
- `go test ./internal/workbench -run 'TestDatabase' -count=1`：ok 3.3s
- `go test ./internal/workbench -run 'TestDatabase' -race -count=1`：ok 29.5s
- `go test ./internal/i18n ./internal/dbclient -count=1`：ok
- 未验证：headless 截图（T5 待做）、CI 全量、真实实例与 UI 观感（走 CI deb）
