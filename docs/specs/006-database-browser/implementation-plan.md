# 数据库浏览器 · 全量实施规划

> 分册 5/5。设计版本 v6，2026-11-30，待审批。> 本文件是实施与验收基线；当前阶段只合并上游并完成设计，不实施新数据库功能。

## 1. 规划口径

### 1.1 输入基线

- 合并目标：上游 `7db8c8f2` 与数据库分支 `fc7458c0`。
- 合并版兼容格式：`configFormat = 30`，同时保留数据库 profile 与上游 highlight 数组。
- 新数据库书签模型目标：`configFormat = 31`。
- 当前可用数据库类型：MySQL、Redis。
- 当前地址与端口合并为 `Address`；目标草稿与模型拆分为 `Host`、`Port`。
- 当前保存流程缺少配置失败时的 vault 补偿；目标必须先实现保存协调器。

### 1.2 阶段定义

- **P0–P4b**：已有或已设计的数据工作流，必须完整保留其验收，不得被连接创建重设计覆盖。
- **P5a**：连接创建与书签基础重构；本版重设计的首个实施切片。
- **P5b–P5f**：书签组织、更多数据库类型、对象能力与高级工作流，按依赖逐步推进。
- 每个切片完成后独立验证；不得用后续计划为当前未完成功能背书。

## 2. 七维度与横切门禁

| 维度 | 设计要求 | 验证方式 |
| --- | --- | --- |
| 功能 | 类型、端口、CRUD、测试、保存、打开、编辑、复制、删除全部可测 | 无头原生验收、状态机测试 |
| 性能 | 1000 书签搜索 P95 < 100ms；类型切换重绘 P95 < 16ms；搜索防抖 150ms | benchmark、计时测试、profiling；未实测只称目标 |
| 可靠性 | vault/config 协调、取消、乱序回调、幂等关闭、故障补偿 | 故障注入、race、重复提交测试 |
| 安全性 | 密码不回显；参数绑定；最小权限；只读执行层强制 | 安全单测、日志扫描、授权测试账号 |
| 可维护性 | 类型能力注册表；表单与领域分离；单一保存入口 | 包依赖检查、代码审查、静态检查 |
| 可用性 | 与主机交互一致；键盘 reveal；窄窗口；明确空错态 | 无头布局、虚拟屏幕、设计验收 |
| 兼容性 | 读取 30/29；31 拒绝旧 writer；旧资料保留 | 迁移与回退矩阵、历史 fixture |
| 可测试性 | 每个交互状态有 ID；时钟、vault、客户端可注入 | 覆盖报告、确定性测试 |

性能数字是设计目标，不是已经测得的结论。race、虚拟屏幕和真实数据库结果必须分别记录。

## 3. 目标架构与文件职责

### 3.1 逻辑职责

```text
数据库主页 / 主机式向导
        │
        ▼
草稿规范化 + 类型能力注册表 ──► 临时测试连接
        │
        ▼
保存协调器 ──► vault ──► config format 31 ──► 关闭旧标签 ──► 可选打开
        │
        ▼
databaseProfile（唯一书签真相）
        │
        ▼
shared databaseWindow ──► MySQL / Redis 适配器 ──► 数据 / SQL / 结构 / 会话
```

### 3.2 文件职责（目标）

| 职责 | 现有文件 / 计划新增 | 约束 |
| --- | --- | --- |
| profile、CRUD、vault key | `internal/workbench/database.go` | 拆分模型与保存协调，避免继续膨胀 |
| 配置 epoch、记录归属 | `persist.go`、`persist_records.go` | 仅一个 epoch 来源；数组语义变更提升格式 |
| 数据库表单绘制与命中 | 数据库主页/向导相关绘制文件 | 复用 host form 的 scroll、tab ring、reveal |
| 类型能力 | 新增 `database_capabilities.go` | 可用性、端口、字段、图标、能力集中声明 |
| 草稿与校验 | 新增 `database_profile_draft.go` | 纯逻辑，无 UI 副作用 |
| 保存协调 | 新增 `database_save.go` | 唯一写入口；失败补偿；可注入存储 |
| 临时测试 | 新增 `database_test_connection.go` | context、序号、5 秒超时、取消释放 |
| 共享标签与对象树 | `database_window*.go`、`database_tabs*.go` | 同 ID 单标签；关闭幂等 |
| 查询、写入、导入导出 | 现有 database 工作流文件 | 保持参数绑定与只读执行层 |
| i18n | `internal/i18n` 全语言 | 键名与占位符一致，不只改中英文 |
| CI | `.github/workflows/tests.yml`、`test-deb.yml` | 保持 Viva pin 一致；测试包只走 CI |

上述新增文件是规划，不表示已经创建。

## 4. P0–P4b：历史验收保留清单

实施 P5 系列时必须回归，不得删除或弱化：

- **P0**：MySQL/Redis 连接、数据库/表树、数据页、基础分页。
- **P1a**：条件、排序、列视角、参数化查询、视角持久化。
- **P1b**：单元格预览、编辑、删除、新增、复制、只读与生产保护。
- **P2a**：SQL 编辑、运行、格式化、补全、选区与多语句确认。
- **P2b**：保存查询、查询历史、收藏管理、管理动作不执行 SQL。
- **P3a**：MySQL 结构、字段、索引、DDL 与只读会话。
- **P3b**：Redis SCAN、MATCH、游标、类型化值、TTL、SET NX、RENAMENX。
- **P4a**：当前结果导出、编码与大数据边界。
- **P4b**：CSV 导入、映射、5 行预览、确认、代次复核与取消。

验收编号与全量场景以 `spec.md` 为准；本清单用于防止连接重设计造成回归。

## 5. P5a：主机式创建与书签基础

### 5.1 目标

- 工作区与数据库主页均可进入“新建数据库”。
- 先选类型，再自动适配端口、字段、图标和能力。
- 书签管理与当前主机体验一致：名称、分组、标签、图标颜色、高级项、底部动作。
- 保存不隐式打开；测试连接可选且可取消。
- 编辑保存成功关闭旧标签；明确选择后才打开新标签。
- 完成 format 31 迁移与保存故障补偿。

### 5.2 实施顺序

1. **建立能力注册表**
   - MySQL/Redis 可用；MariaDB/PostgreSQL/SQL Server/MongoDB 规划中。
   - 默认端口、数据库字段、认证、TLS、跳板、图标、切片集中定义。
2. **拆分草稿模型**
   - `databaseProfileDraft` 持有 ProfileID、Editing、Capability、Profile、Password、PasswordTouched、OpenAfterSave、Revision。
   - Host/Port 分离；保存时 `net.JoinHostPort`。
3. **纯函数校验与规范化**
   - 名称、地址、端口、IPv6、Redis 逻辑库、用户名、密码、TLS、跳板、分组、标签。
   - 类型切换端口规则独立测试。
4. **实现保存协调器**
   - 新建：vault → config；config 失败补偿 vault。
   - 编辑：按密码策略处理 vault；config 失败恢复旧 vault；成功后关闭旧标签。
   - 删除：config 先提交；再关闭标签与清理；vault 失败可重试。
5. **format 31 迁移**
   - 读取 30/29；拆 address；`HostID` → `JumpHostID`；保留旧序列化键兼容。
   - 拒绝旧 writer 读写 31。
6. **向导与主页 UI**
   - 类型、连接、组织与安全、测试与确认四步。
   - 复用主机滚动、焦点 reveal、Tab 顺序和底部固定动作。
7. **临时测试连接**
   - 冻结草稿快照与序号；context 超时；取消释放；旧回调丢弃。
8. **书签基础管理**
   - 列表、打开/聚焦、编辑、复制、删除确认、收藏与状态展示。
9. **全语言与文档同步**
   - 所有文案键名、占位符、错误分类一致。

### 5.3 P5a 验收

| 编号 | 验收项 | 证据要求 |
| --- | --- | --- |
| P5A-01 | MySQL/Redis 默认端口正确；自定义端口保留并警告 | 纯函数测试 + UI 无头 |
| P5A-02 | 规划类型不可保存、不可伪造连接成功 | 状态测试 + UI 无头 |
| P5A-03 | IPv4/IPv6/域名与 1–65535 端口规范化正确 | 表驱动测试 |
| P5A-04 | 编辑类型锁定，复制可换类型且不复制私有密码 | CRUD 测试 |
| P5A-05 | 密码留空不修改；显式移除；共享凭据切换规则正确 | vault 测试 |
| P5A-06 | 测试 5 秒超时、可取消、旧回调丢弃、无副作用 | 乱序/取消测试 |
| P5A-07 | vault/config 故障不破坏旧书签与旧标签 | 故障注入 |
| P5A-08 | 编辑保存成功后关闭旧标签；仅勾选时打开新标签 | 标签生命周期测试 |
| P5A-09 | 删除影响清单准确；初始焦点取消；不删除服务器数据 | UI + 单测 |
| P5A-10 | 30/29 → 31 迁移完整，31 → 旧 writer 被拒绝 | 历史 fixture |
| P5A-11 | Tab 到视口外字段可 reveal；窄窗口动作可命中 | 无头布局 |
| P5A-12 | P0–P4b 回归无新增失败 | 回归报告 |

## 6. P5b：书签组织与 MariaDB

- 分组路径、拖拽/编辑移动、删除分组移至未分组。
- 标签创建、重命名、移除；最多 32 个。
- 图标样式、调色板、收藏、最近使用、名称/类型排序。
- 150ms 防抖搜索；1000 书签性能目标。
- MariaDB 使用 MySQL 协议适配，验证版本、认证与能力差异。
- 验收：搜索 Unicode 大小写；分组/标签上限；最近使用只在成功打开后更新；性能实测报告。

## 7. P5c：导入可靠性与 PostgreSQL / SQL Server

- 逐批导入/upsert；明确批次、冲突、部分失败与取消边界。
- PostgreSQL：schema、类型、SSL、查询与结构工作流。
- SQL Server：schema、认证、TLS、查询与结构工作流。
- 验收：权限错误不伪装空数据；标识符按数据库规则引用；取消不产生隐藏写入。

## 8. P5d：流式导出与 MongoDB

- 流式全表导出，限制内存；CSV/JSON 编码与取消。
- MongoDB：数据库/集合树、文档筛选、分页、类型化编辑。
- 验收：大结果集内存有界；取消释放游标；文档键与值安全处理。

## 9. P5e：数据库对象与协作能力

- 数据库/对象创建、重命名、删除的独立确认。
- ER 关系、结构对比、数据字典。
- 明确“添加数据库连接”与“在服务器创建数据库”是两个动作。
- 验收：所有 DDL 二次确认、只读/生产保护生效、结构对比无隐写。

## 10. P5f：高级事务与诊断

- 暂存变更、手动事务、提交/回滚、断连处理。
- Redis 诊断、Stream 与更完整类型编辑。
- 验收：事务状态可见；断连不隐式提交；诊断默认只读。

## 11. 迁移与回退矩阵

| 场景 | 期望 |
| --- | --- |
| format 29/30 → 31 | 保留 profile、密码引用、收藏、文件夹、列视角、highlight、命令偏好 |
| 旧 `address` | 拆为 Host/Port；IPv6 正确还原 |
| 旧 `host_id` | 映射 `JumpHostID`；仍可读取旧键 |
| 31 → 30 writer | `ErrTooNew`，拒绝写入 |
| 31 → 更旧 writer | 拒绝写入，避免数组丢失 |
| 迁移中断 | 原子写配置；保留旧文件，不产生半迁移状态 |
| vault 不存在 | 保留 profile；打开时给出可用错误，不删除书签 |
| 配置损坏 | 明确错误与恢复入口，不静默重置 |

迁移测试必须使用脱敏 fixture，不读取或记录用户真实密码。

## 12. 测试策略

### 12.1 静态检查

```sh
git diff --check
test -z "$(/tmp/go1.26.11/bin/gofmt -l .)"
/tmp/go1.26.11/bin/go vet ./internal/workbench
```

### 12.2 定向测试

```sh
/tmp/go1.26.11/bin/go test ./internal/workbench -run 'TestDatabase' -count=1
/tmp/go1.26.11/bin/go test -race ./internal/workbench -run 'TestDatabase' -count=1
```

新增能力、草稿、保存、迁移测试必须先于 UI 完成。故障注入覆盖：vault Prepare/Set/Delete 失败、config 写失败、重复提交、取消、乱序回调、旧标签关闭失败。

### 12.3 回归

```sh
/tmp/go1.26.11/bin/go test ./... -count=1
make check
```

测试超时、环境缺依赖或结果不稳定必须记录实际失败，不得写成“全部通过”。

### 12.4 UI 与真实数据

- 无头原生验收覆盖正常、空、错误、提交中、取消、窄窗口。
- 图形验证只使用 Xvfb 隔离显示与一次性目录；禁止操作用户前台窗口。
- 真实 MySQL/Redis 使用授权测试账号；只读、权限、取消、写保护分别验证。
- 自动化与单张截图不得冒充前台真机、硬件 GPU 或真实数据库全量验证。
- 不在本地打包；Debian 测试包只通过 GitHub CI。

## 13. 当前合并验证记录

### 13.1 已解决合并问题

- 9 个冲突路径已清理，保留数据库能力与上游 v0.4.42–v0.4.44 功能。
- format 29 被双方独立使用，合并版提升到 30；新设计目标 31。
- 统一工作区、数据库、SFTP、设置垂直标签计数与循环顺序。
- 新增数据库与文件标签共享垂直循环回归测试并通过。
- 修正保存字段归属测试；新增数据库数组按本机字段处理。
- 窄屏规则管理测试使用项目声明的最小窗口高度 660。
- CI Viva pin 升级到包含 `app.ErrElevationDeclined` 的最小兼容版本 `d6688ec4`。

### 13.2 已验证层级

- 相关定向测试通过。
- 相关包 race 测试通过（此前结果 `80.599s`）。
- `go vet`、gofmt、diff 检查通过。
- 垂直标签、保存字段、规则管理窄屏定向回归通过。
- 全仓测试未全部通过；8 个 workbench 失败已在上游基线复现，需保留为已知基线问题，不能归因于本次合并或宣称全绿。

### 13.3 未验证与限制

- 真实 MySQL/Redis 全工作区回归尚未完成。
- 硬件 GPU、Vulkan 与前台真机未验证。
- 设计性能指标未实测。
- 本轮不推送、不触发 CI、不下载安装包、不本地打包。

### 13.4 去耦合（DC-01…DC-06）验收与验证记录

本轮完成 DC-01…DC-06，未引入新数据库功能：

- **DC-01 命中 ID**：数据库导航/标签 ID 移入 `database_hits.go`；`hit_ids.go` 与 `chrome_test.go` 不再混入数据库 ID。
- **DC-02 序列化**：数据库 profile/数组/列视角的读写、key 生成、epoch 校验收敛到 `database_persist.go`；`persist.go`/`persist_records.go` 只保留五条 schema 字段与一条记录注册。
- **DC-03 绘制**：数据库标签绘制移入 `database_paint_tabs.go`；`paint.go` 只保留分发（`databaseBeginPaint`、`declareDatabaseTab`、`declareDatabaseBarTab` 调用），不再直接读 `state.database.tabRect`。
- **DC-04 标签接入**：`paint.go`、`window_tabs.go`、`sftp_tabs.go`、`vertical_tabs.go`、`settings_tab.go` 不再直接读 `state.database.*`，统一经 `database_tabs.go` 暴露的 `databaseTabCount`/`databaseActiveTabID`/`databaseWindowIDAt`/`databaseWindowAt`/`activateDatabaseTabAt` 接入。
- **DC-05 i18n**：`NavDatabases`（未使用）删除；`SyncScopeDatabases*` 与 `HostDeleteBlockedDatabaseFmt` 迁入 `DatabaseMessages`（`i18n/database.go`），三语言已同步；调用点改走 `m.Database.*`。
- **DC-06 预检基线**：AGENTS.md 固定共享文件白名单与 `git merge-base HEAD upstream/main` 预检。

已验证层级（诚实记录，不做"全通过"宣称）：

- `git diff --check`：通过。
- `gofmt -l .`（全仓含改动文件）：通过。
- `go vet ./internal/i18n` 与 `go test ./internal/i18n -count=1`：通过（`internal/i18n` 仅依赖本地代码，编译完整）。
- 本地不跑 `internal/workbench` 的编译与测试（用户要求统一走 GitHub 工作流）；以下为 CI 实测。
- **GitHub CI 实测（PR testerxydw/motty#1 + Test deb 工作流，Viva 固定 d6688ec4）**：
  - `Test deb`（Debian 测试包，push 触发）：**通过**。证明解耦后的完整源码（含 `internal/workbench`）编译、链接并打包成功；产物上传 `motty-test-deb`。
  - `Go tests` 中与本次改动直接相关的层全部通过：`Format and vet`（gofmt + `go vet ./...` + appaudit）、`Development components`（dev 标签下 `go test -tags dev ./cmd/motty ./internal/workbench`）、`Unit and integration tests`（除 workbench 外全部包）、`Race (heavy/other packages)`。
  - `Workbench (Linux, */4)` 与 `Workbench (Windows, */5)`、`Race (workbench */4)`：存在失败，但**均与数据库解耦无关**，属于既有上游基线问题：
    - Windows 全部分片：`internal/workbench` 测试包编译失败——`recordingDesktop` 在 `ai_desktop_test.go` 与 `desktop_shortcuts_live_test.go` 重复声明（后者为 `//go:build windows`）。该冲突在上游 `upstream/main` 同样存在，非本分支引入。
    - Linux 部分分片：主机工具栏/主机对话框/补全/RDP 相关测试失败（如 `TestHostGroupToolbarNativeSelectionAndExpansion`、`TestHostDialogNewHostKeyLostOffersForgetAllAndRecovers`、`TestCompletionWaitsForAcceptedTextToEcho`、`TestRDPLegacyTLSIsAnRDPOnlySwitch`），即 §13.2 已记录的 8 个上游基线失败。
  - 本轮 CI 曾暴露并已修复一个**本次去耦引入的回归**：`TestDatabaseTabsShareOrderCyclingAndCloseSelection` 因 `baseTabAt` 在文件标签前未减去数据库标签计数而把文件标签挤出条序；已用最小补丁修复（`window_tabs.go` 增加 `index -= state.databaseTabCount()`），重跑后该数据库标签测试不再失败。
- 后续纳入全绿前，需先修复上游 Windows `recordingDesktop` 重复声明与 §13.2 列出的 Linux 基线失败（属上游缺陷，另行处理）；数据库去耦合本身未新增回归。

### 13.5 上游合并后的第二轮收敛（2026-12-02）

合并上游 `168bbfa5`（0.4.51）后按 AGENTS 白名单复核，白名单外共享文件仍有 6 处直接读写 `state.database.*`，另有 2 处数据库符号写在上游测试/图标表内。本轮只收敛访问路径，不改数据库行为：

- **共享结构体**：`empty_state.go` 的 `sectionBodies.databaseLibrary` 字段移除，改由 `databaseState.catalogUI` 持有；共享结构体不再出现数据库字段。
- **连接与对话框**：`connection.go` 的 `closeModal` 两段直接重置改为一次 `resetDatabaseModal()`；`workbench.go` 的编辑器入口改调 `databaseEditorFor`。
- **删除阻断**：`credentials.go` 与 `host_management.go` 的内联数据库遍历改为 `databaseCredentialDeleteBlocked` / `databaseHostDeleteBlocked`，共享文件只留一次调用。
- **连接枚举**：`sftp_window_connect.go` 的数据库窗口枚举改为 `databaseConnectionSessions(yield)`。
- **同步类别**：`sync_scope.go` 只保留 `syncCategoryDatabases` 常量与数组项；`database-profile` 与 `database:` 前缀映射移入 `database_persist.go`（`databaseRecordSyncCategory` / `databaseSecretSyncCategory`）。
- **命中归属**：`database_hits.go` 的 `hitDatabases` 改挂 `databaseHits` 作用域，撤销 `chrome_test.go` 的数据库豁免；上游归属集合恢复原样。
- **图标动效**：数据库图标与导航行动效改由 `database_hits.go` 的 `databaseIconMotion` / `databasePlaysIconMotion` 提供，`icon_motion.go` 只保留两次 hook 调用，不再把数据库 ID 写进上游 case 列表。

保留且不再收敛的适配点（均有结构或上游约定理由）：

- `window_sizes.go` 最小高度 620→660：上游注释明确“新增侧栏行必须提高最小高度，而不是压缩头部”，数据库页新增一行属该约定。
- `sidebar_pages.go` 的 `navPageDatabases` 枚举、表项与标签分支；`shortcuts.go`、`terminal.go`、`tab_close.go`、`transfer_center_layout.go` 的单行分发：属于跨切面最小接入点。
- 白名单内文件（`paint.go`、`persist.go`、`persist_records.go`、`window_tabs.go`、`sftp_tabs.go`、`vertical_tabs.go`、`settings_tab.go`、`settings_search.go`、`backup_ui.go`）只保留分发/计数/模式字段，不再直接读 `state.database.*`。

验证记录：

- `gofmt -l .`：无输出；`git diff --check`：通过；`go vet ./internal/workbench`：通过。
- `go test ./internal/workbench -run 'TestDatabase|TestEveryPaintedNavigationRowPlaysAMotion|TestIconMotion|TestChromeHasOnlyTheControlsThatDoSomething|TestCatalogEmptyStatesUseSharedVisualMetrics|TestSidebarSettings|TestReferencedHostAndKeyRemovalExplainTheBlock|TestEverySharedRecordKindHasASyncCategory|TestEveryVaultSecretFamilyHasASyncCategory|TestClosedDatabaseCategoryExcludesProfilesAndPasswords|TestPagesShowEveryLineWholeInASmallWindow' -count=1`：ok。
- `go test ./internal/i18n -count=1`：ok。
- 未验证：合并后测试包的真实界面外观；`go test ./...` 中 `internal/workbench` 仍在 10 分钟超时（与合并前同名慢测试一致，需单独定位，未计为通过）。

## 14. 交付门禁

每个实施切片只有同时满足以下条件才可交付：

1. 本切片验收项全部通过，历史场景无新增回归。
2. 静态检查、定向测试、race（涉及并发时）和相应回归通过。
3. 失败与环境限制有记录，不用“全部通过”掩盖基线失败。
4. 密码、令牌、私钥、完整凭据未进入日志、截图、测试输出或提交。
5. UI 改动有无头验证；涉及图形时另有隔离虚拟屏幕记录。
6. 文档、i18n、版本来源与 CI pin 同步。
7. 测试包按用户要求只走 GitHub CI；本地不打包。

## 15. 审批后的第一步

审批后先实施 **P5a 前置去耦合**，再实施 P5a。去耦合不新增数据库功能，只收敛数据库改动到独立文件、收窄共享文件适配点，目标是后续合上游时冲突面最小。

### 15.1 去耦合切片（与 AGENTS.md 纪律一致）

1. **命中 ID**：数据库专属 ID 从 `hit_ids.go` 抽出到 `database_hits.go`，用独立 Feature/ID 声明；`chrome_test.go` 归属集合只登记数据库命中，不再混入主机 ID。
2. **配置序列化**：数据库 profile/数组的读写、key 生成、epoch 校验收敛到 `database_persist.go`；`persist.go`/`persist_records.go` 只保留一个数据库数组字段与一个记录注册入口。
3. **绘制**：数据库分支收敛到 `database_paint*.go`；`paint.go` 只保留分发判断，不携带数据库布局状态。
4. **标签接入**：数据库只经 `database_tabs.go` 暴露的计数/激活函数接入 `vertical_tabs.go`/`sftp_tabs.go`，共享文件不改 `activateVerticalTabAt` 分支。
5. **i18n**：数据库文案只在 `i18n/database.go`；共享语言表只登记键引用入口。
6. **冲突预检基线**：固定 `internal/workbench/` 下"允许携带数据库改动的共享文件白名单"（如 `paint.go`、`persist.go`、`persist_records.go`、`workbench.go` 的入口位置）。合上游前 `git merge-base HEAD upstream/main` 检查白名单是否扩大，扩大则先重构收敛再合并。

### 15.2 去耦合验收

| 编号 | 验收项 | 证据 |
| --- | --- | --- |
| DC-01 | 数据库命中 ID 不在主机/上游 ID 结构体 | 文件归属检查 |
| DC-02 | 数据库序列化读写只在 `database_persist.go` | 包结构检查 |
| DC-03 | `paint.go` 数据库分支仅分发入口 | 代码审查 |
| DC-04 | 共享标签逻辑不直接改 `activateVerticalTabAt` 分支 | 代码审查 + 标签测试回归 |
| DC-05 | i18n 数据库文案只在 `i18n/database.go` | 文件检查 |
| DC-06 | 合上游冲突预检命令进入流程 | `git merge-base` 输出记录 |
| DC-07 | 去耦合后数据库功能与历史验收无回归 | 定向 + 回归测试 |

去耦合完成后才实施 P5a：能力注册表与纯函数测试 → 草稿拆分 → 保存协调器与故障注入 → format 31 迁移 → 向导与主页 → 临时测试 → P0–P4b 回归。完成 P5a 后再决定是否进入 P5b；不一次性铺开全部数据库类型。
