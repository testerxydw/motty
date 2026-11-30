# 数据库浏览器 · 实现规划（Implementation Plan）

> 分册 5/5。状态：执行基线 v3，2026-11-29。
> 分支：`fix/database-tabs-schema`。
> 推送、CI 打包、下载和安装需要用户针对该轮明确授权，不自动继承上一轮授权。

## 0. 执行原则

1. 先完成当前切片的最小可用实现和定向测试，再进入下一切片。
2. 只修改与当前切片有关的文件，不主动重构无关布局、状态或客户端。
3. 不把规划能力提前写成已实现；每个切片记录实际通过的验证层级。
4. 新文案同步英文、简体中文和繁体中文，键名与占位符一致。
5. 版本号唯一来源为 `viva.toml` 的 `[app].version`。
6. 真实数据库与隔离界面验证单独记录，自动化测试和截图不互相替代。

## 1. 已完成基线

- 数据库连接进入共享顶栏标签页。
- 修复树视口高度、库表点击和真实数据绘制。
- schema 请求排队，避免加载中丢弃其他数据库请求。
- 数据运行中显示 Loading 空态。
- 使用隔离配置和真实 MySQL 书签完成只读验证。
- 已提交 `f7dc6f760e143a1c72c9ff9079bfcfb80ec92cd3` 并交付测试包；用户确认可以显示。

## 2. P1a：结构化表结构（已实现）

### 交付

- Fields / Indexes / DDL 三视图。
- 独立表状态、错误和耗时。
- 同一上下文顺序查询，`generation/commandSerial` 保护。
- 数据页结果、筛选、排序、分页和预览隔离。

### 验证

字段/索引/DDL 定向、race、静态检查、构建和原生布局通过。真实 MySQL 与隔离虚拟屏幕复核未在本轮执行。

## 3. P1b：结果操作补全（已实现）

### 交付

- 新增行：结果列生成表单，空表也可新增；默认值/显式值/NULL 三态。
- 复制行/结果集 TSV；复制 INSERT 使用原生结果值与安全字面量。
- 双击行编辑；单击只选择。
- 编辑、删除、导入、新增后保持筛选、排序、页码并刷新当前页。
- 写后自动刷新不写 SQL 历史；写失败不刷新。

### 关键约束

- 新增和写入参数绑定；默认值规则明确。
- 复制结果集只表示当前已加载结果。
- 刷新复用 `browseMySQLData(recordHistory bool)`。
- 所有写路径继续二次确认。

### 验证

已通过 `TestDatabase` 定向与 race、i18n、vet、build、diff/gofmt 和 HTML 预览。真实 MySQL 写路径与 Motty 隔离虚拟屏幕尚未复核。

## 4. P1c：数据视角与条件（已实现）

### 4.1 目标

- 快速筛选之外增加逐列条件、AND/OR、启用/禁用，最多 20 条。
- 单列排序升级为最多三列组合排序。
- 增加列隐藏、列序、手动宽度、自动宽度、冻结和显示格式。
- 列视角按连接＋库＋表持久化；筛选值不持久化。
- 保持原始列、NULL 位图、原生值和写操作列映射不变。

### 4.2 涉及文件

| 文件 | 实际改动 |
| --- | --- |
| `internal/workbench/database_view.go` | 新增条件、排序、列视角、投影、格式化和持久化辅助函数 |
| `internal/workbench/database_view_test.go` | 新增条件/排序/投影/持久化单元测试 |
| `internal/workbench/database_browser.go` | 替换单列排序；COUNT/SELECT 共用条件与组合排序；应用视角 |
| `internal/workbench/database_browser_page.go` | 条件、排序、列视角面板；表格横向滚动与冻结列 |
| `internal/workbench/database_browser_test.go` | 查询快照、取消、写后上下文、UI 路由回归 |
| `internal/workbench/database_window.go` | 新状态、命中 ID、初始化、清理和动作路由 |
| `internal/workbench/database_edit.go` | TSV 使用可见列；INSERT 保持全部原始列 |
| `internal/workbench/database.go` | 视角随连接删除；状态保存/恢复入口 |
| `internal/workbench/persist.go` | 新增可选 `database_column_views` 字段与快照字段 |
| `internal/i18n/database.go` | 三种语言的条件、排序、列视角、格式和错误文案 |
| `internal/workbench/database_library_test.go` | 最小控件命中列表保持完整 |
| `docs/specs/006-database-browser/*` | 同步设计、交互、草图与 HTML 预览 |

### 4.3 实施步骤

#### 步骤 A：纯逻辑与测试

1. 新增条件结构、操作符白名单和最多 20 条校验。
2. 实现快速筛选与逐列条件的互斥状态。
3. 实现安全文本表达式、LIKE 通配符转义和有限数值校验。
4. 实现组合排序：最多三条、去重、已知列校验、显式方向。
5. 实现视角规范化：新增列追加、消失列清理、至少一列可见、宽度 80–360。
6. 实现显示列到原始列的映射，并保持 `resultColumns` 不变。
7. 先写纯单元测试，再接入 UI 与查询。

#### 步骤 B：持久化

1. 在 `savedState` 增加可选视角数组，不改变任何配置版本。
2. 增加结构化 profile/database/table 键，避免分隔符碰撞。
3. 校验 profile 引用、重复列、数量、宽度、格式和更新时间。
4. 每个连接最多 200 个视角，按最近使用淘汰。
5. 删除连接时删除其视角。
6. 增加旧配置、损坏记录、上限和不同表隔离测试。

#### 步骤 C：浏览查询

1. `browseMySQLData` 快照已应用条件、组合排序、页码和视角键。
2. COUNT 与 SELECT 调用同一个 WHERE 构造结果。
3. SELECT 调用同一个 ORDER BY 构造结果。
4. 结果落地后规范化视角并重建显示投影。
5. 保留 `recordHistory` 语义；写后刷新传 `false`。
6. 增加 COUNT 失败、SELECT 失败、旧回调和页越界测试。

#### 步骤 D：显示投影与结果操作

1. `rows.Cell` 通过 `columnIndexes` 读取原始结果。
2. 预览列通过反向映射找到原始列。
3. 行 TSV/结果集 TSV 仅使用可见列。
4. 编辑、删除和复制 INSERT 继续使用全部原始列。
5. 增加隐藏、重排、NULL 和写入不错列测试。

#### 步骤 E：界面

1. 数据页操作栏增加“条件 / 排序 / 列”入口，保持窄窗口可滚动。
2. 条件面板支持添加、删除、启用、AND/OR、字段和操作符。
3. 排序面板支持三条排序与方向；列头点击进入同一模型。
4. 列视角面板支持显隐、上移/下移、宽度输入、自动宽度和重置。
5. 表格启用 `HorizontalScrollbar`；冻结列使用 Viva `FrozenColumns`。
6. 所有查询和保存通过 `c.After` 投递，绘制阶段无 IO。
7. 增加 headless 正常路径与窄窗口边界测试。

### 4.4 P1c 测试清单

| 类别 | 测试 |
| --- | --- |
| 条件 | 单条件、AND、OR、混合括号、禁用、全部禁用、NULL、空串 |
| 条件安全 | 引号、反斜杠、中文、换行、`%`、`_`、`!`、超长值、非法数值 |
| 条件边界 | 0/20/21 条、缺字段、缺操作符、未知列、运行中修改 |
| 排序 | 单列、三列、重复列、第四条、方向、失效列、空列表 |
| 查询 | COUNT/SELECT 同条件、COUNT 失败、SELECT 失败、页 clamp、LIMIT+1 |
| 投影 | 隐藏、重排、新增列、消失列、全部隐藏、预览映射 |
| 写入 | 编辑/删除/新增/导入后保持条件、排序、页码和视角 |
| 复制 | TSV 可见列、INSERT 全部原始列、NULL/二进制不变 |
| 持久化 | 同表恢复、不同表隔离、旧配置、损坏记录、200 视角淘汰、删连接 |
| 生命周期 | 切换表、取消、关闭、重连、旧 COUNT/SELECT 回调 |
| UI | 面板正常路径、键盘、窄窗口、横滚、冻结列、明暗主题 |
| 文案 | 英文、简体、繁体键与占位符一致 |

### 4.5 P1c 验收门禁

```sh
git diff --check
test -z "$(gofmt -l .)"
go vet ./internal/workbench
go test ./internal/workbench -run 'TestDatabase' -count=1
go test -race ./internal/workbench -run 'TestDatabase(Browser|View|Result)' -count=1
go test ./internal/i18n -count=1
go build ./cmd/motty
```

通过后补 HTML 明暗/窄窗口预览和必要的隔离虚拟屏幕验证。真实 MySQL 条件与写路径单独记录。

## 5. P1d：批量行操作（已实现）

- 多选删除、批量同列改值、本页区分大小写/整格查找替换。
- 仅作用于当前页可见行；每项变更保留行标识和原值。
- 执行前列出目标数量、字段、新旧值和冲突风险；二次确认。
- 单批最多 200 行；部分失败报告成功/失败，不静默继续。
- 参数绑定；不使用显示列顺序拼 SQL。

验收：跨页边界、全选/取消、重复值、NULL、大小写、写失败、取消和旧响应保护。

2026-11-29 实施记录：当前页复选框多选、最多 200 行、参数化语句快照、逐行新旧值确认、重复整行冲突提示已实现。查找替换跳过 NULL；整格与大小写选项独立生效。逐条执行并汇总失败行；部分成功保留筛选、排序和分页后刷新，全部失败或取消不刷新。查询开始、翻页、切换表和关闭窗口清空选择；旧序号回调不能覆盖新结果。

已通过：批量逻辑与原生对话框测试、数据库页面定向回归、竞态检测、国际化检查、`go vet`、格式检查和 `go build ./cmd/motty`。尚未完成：隔离虚拟屏幕中的真实 MySQL 读写验证；不得将无头原生测试视为真实数据库验证。

## 6. P1e：连接安全（已实现）

### 6.1 交付

- 连接配置新增可选 `read_only` 与 `production_protection`，均默认 `false`，不提升配置 epoch 或状态格式版本。
- `dbclient.StatementMayWrite` 统一 MySQL/Redis 写入分类；`StatementNeedsConfirmation` 委托同一判定。
- MySQL 未知首语句、不可靠解析、DDL/DML、CTE 写入、锁定读、`INTO`、`KILL/SHUTDOWN/PURGE` 和可执行注释按写入处理。
- Redis 使用显式读命令 allowlist；未知、脚本和存储型命令按写入处理。
- 只读检查位于实际执行入口，覆盖普通 SQL、参数化单行写入、普通 pending write、导入、批量计划和 Redis 类型化编辑器。
- 当前标签支持 1/5 分钟临时解锁，默认 1 分钟；手动重新锁定、显式重连、自动重建客户端、SSH 失败/关闭和 dispose 均清零。
- 生产保护每次写确认使用独立标题和逐次确认说明，不提供永久跳过。
- MySQL 权限错误码和 Redis `NOPERM/NOAUTH` 与本地只读拒绝使用不同提示。

### 6.2 状态与执行边界

```text
databaseProfile.ReadOnly / ProductionProtection  → 持久化配置
databaseWindow.readOnlyUntil                     → 当前标签临时授权
databaseWindow.unlockDialog / unlockChoice       → 解锁对话框状态
```

- 临时解锁不写入共享 `State`，不跨标签、不跨重连、不持久化。
- `executeWithCompletion` 自动把可识别写入送入写保护入口；内部批量、普通 pending write 和 Redis 编辑器显式调用写保护入口。
- `executePendingWrite` 在入口拒绝只读，不依赖待执行摘要是否包含写关键词。
- 写入实际启动前再次检查期限；确认前到期会被拒绝，解锁有效时已启动的写入按启动快照继续。
- 数据库驱动透明重连不清除窗口解锁，但不延长原期限；显式重连和 client 重建路径均清零。
- 客户端门禁不是 SQL 沙箱，存储函数、触发器等间接副作用仍由数据库账号权限约束。

### 6.3 涉及文件

| 文件 | 实施内容 |
| --- | --- |
| `internal/dbclient/safety.go` | 统一写入分类，补齐 MySQL 管理命令与 `INTO` 的 fail-closed 判定 |
| `internal/dbclient/safety_test.go` | 普通读取、写入、多语句管理命令、CTE、注释、Redis allowlist 边界 |
| `internal/dbclient/permission.go` | MySQL/Redis 权限错误识别 |
| `internal/dbclient/permission_test.go` | 权限码、包装错误与误报排除 |
| `internal/workbench/database_security.go` | 解锁对话框、期限检查、生产确认和权限感知错误 |
| `internal/workbench/database_security_test.go` | 全部写入口、标签隔离、到期、重连/关闭、原生控件和最小窗口 |
| `internal/workbench/database.go` | 配置字段、保存/恢复、表单状态和命中 ID |
| `internal/workbench/database_ui.go` | 连接安全开关、卡片摘要和可滚动表单 |
| `internal/workbench/database_window.go` | 执行门禁、写保护包装器、解锁状态和生命周期清理 |
| `internal/workbench/database_window_page.go` | 解锁对话框和生产确认展示 |
| `internal/workbench/database_browser_page.go` | 工具栏/会话页解锁入口与安全状态 |
| `internal/workbench/database_edit.go` | 单行/新增/普通 pending write 的显式门禁 |
| `internal/workbench/database_batch.go` | 批量入口拒绝和显式写保护执行 |
| `internal/workbench/database_redis_edit.go` | Redis 类型化写入门禁与权限错误 |
| `internal/workbench/database_browser.go` | 浏览/结构权限错误和写后刷新历史隔离 |
| `internal/workbench/paint.go` | 数据库连接模态正文滚轮路由 |
| `internal/i18n/database.go` | 英文、简体、繁体安全文案 |
| `docs/specs/006-database-browser/*` | 同步契约、交互、实施记录、草图和 HTML 预览 |

### 6.4 验证记录（2026-11-29）

已通过：

```sh
git diff --check
test -z "$(/tmp/go1.26.11/bin/gofmt -l .)"
PATH=/tmp/go1.26.11/bin:$PATH GOPROXY=off GOFLAGS=-mod=mod \
  go test ./internal/dbclient ./internal/i18n ./internal/workbench \
  -run 'TestDatabase|TestRestoreDatabaseColumnViews|TestStatement|TestMySQL|TestRedis|TestPermission|TestDatabaseMessages' -count=1
PATH=/tmp/go1.26.11/bin:$PATH GOPROXY=off GOFLAGS=-mod=mod \
  go test -race ./internal/workbench \
  -run 'TestDatabase(Security|Batch|Browser|View|Edit|RowWrites|ReadOnly|Unlock|ReconnectAndCloseClearUnlock|PermissionErrors)|TestRestoreDatabaseColumnViews' -count=1
PATH=/tmp/go1.26.11/bin:$PATH GOPROXY=off GOFLAGS=-mod=mod \
  go vet ./internal/dbclient ./internal/workbench ./internal/i18n
PATH=/tmp/go1.26.11/bin:$PATH GOPROXY=off GOFLAGS=-mod=mod \
  go build ./cmd/motty
```

覆盖结果：

- 普通 SQL、结构化写入、导入、批量计划和 Redis 编辑器的只读拒绝。
- 语句摘要不像写入的普通 pending write 也被拒绝。
- 1/5 分钟期限、到期确认、标签隔离、手动锁定、显式重连、自动 client 重建、SSH 中断和关闭清理。
- 生产保护逐次确认，不在解锁后跳过。
- 连接配置默认值、保存/恢复和旧配置兼容。
- 权限错误与本地只读拒绝区分。
- 900×620 下连接表单滚动到原生 Switch 并真实点击；原生解锁对话框选择和布局检查。
- HTML 预览重载后验证会话页安全字段同步、两个解锁入口、默认 1 分钟、5 分钟解锁、手动重锁、只读拒绝、生产逐次确认、取消和权限错误区分；控制台无错误或警告。

尚未完成：

- 全仓库 `go test ./... -count=1`：首次在 10 分钟后整体超时；使用 `-timeout 15m` 复跑退出码 1，既有非数据库测试出现失败，最终再次在 15 分钟超时。数据库持久化回归 `database_column_views` 未列入本机保存字段，已修复并通过定向测试。其余多项非数据库失败在未运行数据库测试时也可独立复现；尚未完成干净 HEAD 的逐项基线比对，因此不表述为全套通过。
- 真实 MySQL/Redis 的写入拒绝、临时解锁和权限错误验证。
- Xvfb 隔离虚拟屏幕中的 P1e 界面复核；无头原生控件测试不能替代该结果。

验收结论：自动化功能、并发、静态和构建层级通过；真实数据库与隔离虚拟屏幕层级未完成，P1e 不表述为全量交付完成。

## 7. P2a：只读会话与状态

### 7.1 固定查询与状态边界

- MySQL 顺序执行 `SHOW FULL PROCESSLIST`、`SHOW GLOBAL STATUS`，两次查询构成一次原子快照。
- Redis 执行 `CLIENT LIST`，将 `key=value` 记录解析为表格；空列表合法，损坏记录报错。
- 最多保留 1000 行，截断时显示提示；查询不进入 SQL 历史，不改变数据页状态。
- 刷新失败保留上一轮成功快照和成功时间，错误单独展示；权限错误沿用 P1e 分类。
- 不提供 MySQL `KILL`、Redis `CLIENT KILL` 或其他终止路径。

### 7.2 文件与符号

| 文件 | 职责 |
| --- | --- |
| `internal/dbclient/redis_clients.go` | Redis 客户端记录解析、固定列顺序、扩展列排序、1000 行上限 |
| `internal/dbclient/redis_clients_test.go` | 正常、多行、空、损坏、扩展字段和截断测试 |
| `internal/workbench/database_sessions.go` | 固定查询、single-flight、取消、序号/代次保护、10 秒轮询、清理 |
| `internal/workbench/database_sessions_page.go` | 连接资料、刷新/自动开关、客户端与状态表格、错误/截断状态 |
| `internal/workbench/database_sessions_test.go` | P2a 正常、失败、权限、原子快照、并发、生命周期和原生最小窗口测试 |
| `internal/workbench/database_window.go` | 会话状态、命中 ID、进入/重连/SSH/dispose 生命周期接入 |
| `internal/workbench/database_browser_page.go` | 标签切换后的会话页同步 |
| `internal/i18n/database.go` | 英文、简体、繁体会话与刷新文案 |

### 7.3 实施步骤与结果

1. 增加 Redis 有界解析器；修复首轮截断测试无法看到第 1001 条的问题，先统计记录数再解析。
2. 增加会话状态机和固定只读查询；响应通过宿主事件循环提交，同时校验代次与刷新序号。
3. 接入进入/离开会话页、自动刷新、重连、SSH 失败和关闭清理。
4. 增加原生 Switch、客户端表和服务器状态表；修复 `gfx.Scope`/`gfx.ID` 参数类型。
5. 原生交互测试发现 Switch 先更新绑定值，回调再取反会立即关闭；改为按控件写入的目标值显式启动/停止。
6. 补齐自动化测试和交互、草图、实施文档。

### 7.4 验证记录（2026-11-29）

已通过：

```sh
git diff --check
test -z "$(/tmp/go1.26.11/bin/gofmt -l internal/dbclient/redis_clients.go internal/dbclient/redis_clients_test.go internal/workbench/database_sessions.go internal/workbench/database_sessions_page.go internal/workbench/database_sessions_test.go internal/workbench/database_window.go internal/workbench/database_browser_page.go internal/i18n/database.go)"
PATH=/tmp/go1.26.11/bin:$PATH GOPROXY=off GOFLAGS=-mod=mod \
  go test ./internal/dbclient ./internal/workbench \
  -run 'TestParseRedisClientList|^TestDatabaseSessions' -count=1 -timeout 3m
PATH=/tmp/go1.26.11/bin:$PATH GOPROXY=off GOFLAGS=-mod=mod \
  go test -race ./internal/dbclient ./internal/workbench \
  -run 'TestParseRedisClientList|^TestDatabaseSessions' -count=1 -timeout 5m
PATH=/tmp/go1.26.11/bin:$PATH GOPROXY=off GOFLAGS=-mod=mod \
  go test ./internal/dbclient ./internal/workbench ./internal/i18n \
  -run 'TestDatabase|TestParseRedisClientList|TestRestoreDatabaseColumnViews|TestEverySavedStateField|TestStatement|TestMySQL|TestRedis|TestPermission' -count=1 -timeout 5m
PATH=/tmp/go1.26.11/bin:$PATH GOPROXY=off GOFLAGS=-mod=mod \
  go vet ./internal/dbclient ./internal/workbench ./internal/i18n
PATH=/tmp/go1.26.11/bin:$PATH GOPROXY=off GOFLAGS=-mod=mod \
  go build ./cmd/motty
```

覆盖：MySQL 查询顺序和状态隔离、Redis 解析/空/损坏、第二条 MySQL 查询失败不提交部分快照、权限与普通失败保留旧数据、single-flight、旧响应和旧定时器丢弃、10 秒轮询、离开页面停止、关闭清理、1000 行截断，以及 900×620 无头原生窗口布局和自动开关真实点击。全仓库 `gofmt` 与 `git diff --check` 通过。

HTML 预览在隔离内置浏览器验证：成功刷新显示客户端/状态行；失败和权限错误保留两份旧数据及原成功时间；截断提示、自动开关和 825px 视口无横向溢出均通过，控制台无错误或警告。预览发现并修复了失败重绘时重新生成“上次成功”时间的问题。

尚未完成：真实 MySQL/Redis 查询和 Xvfb 隔离界面复核；全仓库回归仍受既有非数据库失败和超时影响。不得将当前结果写成全量交付完成。

## 8. P2b：Redis 对齐（核心已实现）

### 8.1 已落地

- 新增独立 `databaseRedisBrowser` 状态，与类型化编辑器游标分离。
- `SCAN cursor [MATCH pattern] COUNT 200`；MATCH 安全编码；逻辑页最多 20 批、200 行、5 秒。
- 游标历史、上一页、前进恢复、非负游标跳转；历史仅保存成功页的进入游标，失败不提交，新分支截断旧前进记录。
- Keyspace → 完整键名两层树；跨页去重、排序、2000 键上限和部分结果标记。冒号前缀自动分组未实现。
- 点击键沿用 TYPE/TTL 和类型化值检查；选中键供重命名和 TTL 使用。
- 新增字符串使用 SET NX [EX]；重命名使用 RENAMENX；TTL 使用 EXPIRE/PERSIST。键名保留首尾空白，新增默认 TTL 0。
- 所有写入复用只读执行层拒绝、逐次生产确认、取消和旧响应保护；仅成功后刷新，PERSIST 的 0 affected 按合法无操作处理。
- 三语文案、工具栏、表单和命中 ID 已接入；扫描中显示非快照提示，达到扫描或键树上限显示部分结果提示。
- 重命名和 TTL 的当前键字段只读；游标归零后下一页不再发起 SCAN。
- 900×620 无头原生窗口覆盖扫描工具栏与新增/取消、重命名/取消表单。

### 8.2 自动化覆盖

- 扫描停止、重复键、稀疏 MATCH 预算、畸形/截断回复。
- MATCH 应用、上一页/下一页、失败导航保留历史、扫描中取消与旧响应隔离。
- 空 keyspace、2000 键缓存上限。
- SET NX、RENAMENX、PERSIST 安全语句、首尾空白键名、只读拒绝和生产确认。
- 写入成功刷新、冲突失败保留错误、PERSIST 无操作成功。
- 900×620 原生布局、新增按钮、默认 TTL、取消表单、源键只读字段和真实点击。
- 数据库定向回归、相关包 race、go vet、go build、git diff --check 和全仓 gofmt 检查通过。
- HTML 预览在独立内置浏览器标签验证 MATCH 之外的下一页、无效游标、新增表单与 SET NX 复核；控制台和网络错误均为 0。

### 8.3 尚未完成

- 真实 Redis 扫描、键写入、TTL 过期和键消失验证；当前测试使用假客户端，不能称为真实数据库验证。
- Xvfb 隔离图形界面复核；无头原生测试不等于硬件 GPU 或前台真机验证。
- Stream 消费组/Pending、按冒号前缀的键树分组、Redis 诊断仍属于 P6。
- 全仓库回归仍受既有非数据库失败和超时影响；不得将当前结果写成全量交付完成。

## 9. P3：SQL 与资料管理

### 9.1 P3a：已保存查询与资料管理（核心已实现）

- 保留旧收藏持久化兼容入口，查询使用独立 ID、文件夹和更新时间。
- 增加历史/已保存查询管理面板、搜索、载入、复制、重命名、移动、单条删除和清空。
- 历史复制写入剪贴板；已保存查询复制创建独立记录，均不执行 SQL 或新增历史。
- 文件夹新建/重命名/删除采用移回根目录语义；不级联删除查询。
- 全局 200 查询、50 文件夹、768 KiB 总容量、16 KiB SQL、80 字符名称上限。
- 管理操作不执行数据库命令，不新增历史；运行中禁用载入编辑器。
- 运行历史清理不淘汰已保存查询或文件夹；恢复时拒绝跨集合重名 ID；关闭标签清除草稿。
- 补三语文案、持久化兼容测试、容量边界、连接隔离和 900×620 原生布局测试。

| 文件 | 职责 |
| --- | --- |
| `internal/workbench/database_library.go` | 查询/文件夹/历史持久化、独立 ID、容量预检、恢复校验与历史清理 |
| `internal/workbench/database_query_library.go` | 保存、搜索、载入、复制、重命名/移动、删除、文件夹和面板布局 |
| `internal/workbench/database_window.go` | SQL 页入口、命中路由和关闭时的草稿清理 |
| `internal/workbench/database_library_test.go` | 兼容、隔离、上限、无副作用、历史复制和原生布局回归 |
| `internal/i18n/database.go` | 英文、简体、繁体查询资料与复制文案 |
| `docs/specs/006-database-browser/*` | 数据/交互契约、验收、草图、可交互预览与验证记录 |

### 9.2 P3b：MySQL 多语句执行（核心已实现并归档）

- MySQL 选区优先、词法安全拆分、逐句门禁与确认、统一 execution ID/取消/进度。
- 多结果切换、默认遇错停止、部分成功/失败/取消/未执行状态；历史只记录已执行语句。
- 重连、关闭和命令代次变化清理旧批次，旧回调不能覆盖新结果。

| 文件 | 职责 |
| --- | --- |
| `internal/dbclient/mysql_split.go` | MySQL 外层词法拆分、注释/引号/Dollar quote 保护、未闭合输入拒绝 |
| `internal/dbclient/mysql_split_test.go` | 空批次、边界、转义、注释、可执行注释和未闭合构造回归 |
| `internal/dbclient/safety.go` | 统一写入分类；跳过 Dollar quote 正文并拒绝未闭合输入 |
| `internal/workbench/database_sql_batch.go` | 选区优先、逐句确认、顺序执行、状态/结果/历史/取消与旧响应保护 |
| `internal/workbench/database_sql_batch_test.go` | 选区、逐句门禁、部分失败、取消、旧响应和原生布局回归 |
| `internal/workbench/database_window.go` | 批次生命周期、命中路由、运行/Ctrl+Enter、确认和取消入口 |
| `internal/workbench/database_window_page.go` | 批次进度、多结果选择器、部分失败/取消状态和结果区域 |
| `internal/i18n/database.go` | 三语批次状态、进度、部分失败、取消和拆分失败文案 |
| `docs/specs/006-database-browser/*` | 已实现契约、交互、验收、草图和验证边界 |

### 9.3 P3c：格式化与补全（核心已实现并归档）

- 保守词法格式化；已加载库表列与固定关键字补全；文本/caret/schema generation 版本快照和 64 KiB/50 条/8 行上限。
- Ctrl+Enter 运行、Ctrl+Shift+F 格式化、Ctrl+Space 打开补全；输入法组合键期间不触发。
- 不引入异步补全查询或 debounce；候选在窗口线程从已加载快照同步生成，旧快照在接受前重新校验。

| 文件 | 职责 |
| --- | --- |
| `internal/dbclient/sql_format.go` | 保守词法 token 化、安全格式化、多字符运算符与未闭合输入拒绝 |
| `internal/dbclient/sql_format_test.go` | 子句、函数、字面量、注释、运算符和错误边界 |
| `internal/dbclient/sql_completion.go` | 上下文识别、已加载 schema 候选、安全标识符、排序去重与 50 条上限 |
| `internal/dbclient/sql_completion_test.go` | 限定名、rune 光标、引号/注释、点号名称、数字前缀和上限 |
| `internal/workbench/database_sql_assist.go` | 列缓存、快照版本、快捷键、候选浮层、格式化与旧候选保护 |
| `internal/workbench/database_sql_assist_test.go` | 输入法、无隐藏查询、旧快照、键盘/点击和 900×620 原生交互 |
| `internal/workbench/database_browser.go` | 仅在数据结果或结构字段成功加载后更新列缓存 |
| `internal/workbench/database_window.go` | 生命周期清理、IME guard、快捷键和命中路由 |
| `internal/workbench/database_window_page.go` | 格式化按钮、TextArea 锚点、候选浮层和辅助提示 |
| `internal/i18n/database.go` | 三语格式化、补全种类、空结果与上限文案 |
| `docs/specs/006-database-browser/*` | 已实现契约、交互、验收、草图和验证边界 |

### 9.4 共同验收

Ctrl+Enter、Esc、输入法/组合键、长语句、选区执行、部分失败、取消、收藏限制、历史失败记录、多结果切换。

### 9.5 P3a 验证记录（2026-11-29）

已通过：

```sh
PATH=/tmp/go1.26.11/bin:$PATH GOPROXY=off GOFLAGS=-mod=mod \
  go test ./internal/workbench ./internal/dbclient ./internal/i18n \
  -run 'TestDatabase|TestRestoreDatabaseColumnViews|TestStatement|TestMySQL|TestRedis|TestPermission' -count=1 -timeout=180s
PATH=/tmp/go1.26.11/bin:$PATH GOPROXY=off GOFLAGS=-mod=mod \
  go test -race ./internal/workbench -run 'TestDatabase' -count=1 -timeout=180s
PATH=/tmp/go1.26.11/bin:$PATH GOPROXY=off GOFLAGS=-mod=mod \
  go test -race ./internal/dbclient -count=1 -timeout=120s
PATH=/tmp/go1.26.11/bin:$PATH GOPROXY=off GOFLAGS=-mod=mod \
  go vet ./internal/workbench ./internal/dbclient ./internal/i18n
PATH=/tmp/go1.26.11/bin:$PATH GOPROXY=off GOFLAGS=-mod=mod \
  go build ./cmd/motty
git diff --check
test -z "$(PATH=/tmp/go1.26.11/bin:$PATH gofmt -l .)"
```

覆盖结果：

- 同一 SQL 的独立保存与复制、文件夹新建/重命名/移动/删除回根目录、旧收藏恢复和连接删除隔离。
- 200 查询、50 文件夹、768 KiB 汇总容量、16 KiB SQL 和 80 字符名称边界；超限预检不修改原数据。
- 历史压力不删除已保存查询或文件夹；损坏恢复不产生跨集合重名 ID；关闭标签清除草稿。
- 搜索、载入、运行中禁用载入、历史复制/单条删除、文件夹操作均不执行 SQL 或新增历史。
- 900×620 无头原生窗口布局与主要控件命中；数据库 workbench 定向回归及 race、dbclient 全包 race 通过。
- 825px 隔离内置浏览器验证保存、搜索无匹配、独立复制、重命名/移动、文件夹删除、历史状态、历史复制、单条删除、Escape 层级、运行中禁用载入和 16385 字节 SQL 拒绝；对话框位于容器内，无横向溢出，控制台错误/警告与 Fetch/XHR 均为 0。

尚未完成与已知限制：

- 真实 MySQL/Redis 资料管理验证；当前使用假客户端和临时状态目录。
- Xvfb 隔离图形界面复核；无头原生布局测试不等于硬件 GPU 或前台真机验证。
- workbench 全包回归没有完整通过结果：`go test -v ./internal/workbench -count=1 -timeout=120s` 出现既有 `TestCreationButtonsFollowEachPagesNeed` 失败，并在 `TestSyncDeletionCancelsLoginWhileLocalProcessIsStarting` 附近停止；该登录测试单独运行 0.68 秒通过。尚未完成干净 HEAD 逐项基线比对，不能把包级超时归因于数据库改动，也不能记为通过。
- 未提交、推送、触发 CI 打包、下载或安装。

### 9.6 P3b 验证记录（2026-11-30）

已通过：

```sh
PATH=/tmp/go1.26.11/bin:$PATH GOPROXY=off GOSUMDB=off \
GOCACHE=/home/dp25/.cache/motty-p3b-go-cache \
GOTMPDIR=/home/dp25/.cache/motty-p3b-go-tmp \
  go test -race -modfile=/tmp/motty-p3b.mod \
  ./internal/dbclient ./internal/workbench \
  -run 'TestSplitMySQL|TestStatementNeedsConfirmation|TestDatabaseSQLBatch' \
  -count=1 -timeout=300s
PATH=/tmp/go1.26.11/bin:$PATH GOPROXY=off GOSUMDB=off \
GOCACHE=/home/dp25/.cache/motty-p3b-go-cache \
GOTMPDIR=/home/dp25/.cache/motty-p3b-go-tmp \
  go test -modfile=/tmp/motty-p3b.mod \
  ./internal/workbench ./internal/dbclient ./internal/i18n \
  -run 'TestDatabase|TestRestoreDatabaseColumnViews|TestStatement|TestSplitMySQL|TestMySQL|TestRedis|TestPermission' \
  -count=1 -timeout=240s
PATH=/tmp/go1.26.11/bin:$PATH GOPROXY=off GOSUMDB=off \
GOCACHE=/home/dp25/.cache/motty-p3b-go-cache \
GOTMPDIR=/home/dp25/.cache/motty-p3b-go-tmp \
  go vet -modfile=/tmp/motty-p3b.mod \
  ./internal/workbench ./internal/dbclient ./internal/i18n
PATH=/tmp/go1.26.11/bin:$PATH GOPROXY=off GOSUMDB=off \
GOCACHE=/home/dp25/.cache/motty-p3b-go-cache \
GOTMPDIR=/home/dp25/.cache/motty-p3b-go-tmp \
  go build -modfile=/tmp/motty-p3b.mod \
  -o /home/dp25/.cache/motty-p3b-validation ./cmd/motty
git diff --check
test -z "$(PATH=/tmp/go1.26.11/bin:$PATH gofmt -l .)"
```

覆盖结果：

- race：dbclient 1.074 秒、workbench 3.441 秒，退出状态 0。
- 数据库定向回归：workbench 5.836 秒、dbclient 6.073 秒通过；i18n 无匹配测试。
- 选区 rune 切片、外层分号、引号/注释/Dollar quote、MariaDB 可执行注释、普通注释标记和未闭合构造。
- 每句独立写入分类与确认、只读确认前和执行前拒绝、生产确认路由、首错停止、后续 skipped、取消保留已完成结果。
- 历史仅记录收到运行器完成响应的非取消语句；旧 execution ID 回调不能覆盖新批次或历史。
- 900×620 无头原生布局显示进度、结果选择器和部分失败状态。
- HTML 预览脚本语法通过；126 个唯一 ID、119 个脚本引用全部解析。预览包含运行全部、选区运行、逐句确认、确认取消、运行取消、部分失败和结果切换。

环境与尚未完成：

- 当前模块元数据不完整，验证使用 `/tmp/motty-p3b.mod` 临时本地 replace 副本及磁盘缓存；仓库 `go.mod`/`go.sum` 未修改。
- 内置浏览器返回 `NATIVE_BROWSER_VIEWPORT_UNAVAILABLE`，因此 HTML 预览未完成真实点击、截图和控制台/网络检查。
- 未执行真实 MySQL 多语句/写入/取消、Xvfb 隔离图形界面、硬件 GPU 或完整工作区回归；不得表述为真实数据库或前台真机验证。
- 未提交、推送、触发 CI、本地打包、下载或安装；后续包测试按用户要求走 GitHub CI。

### 9.7 P3c 验证记录（2026-11-30）

已通过：

```sh
PATH=/tmp/go1.26.11/bin:$PATH GOPROXY=off GOSUMDB=off \
GOCACHE=/home/dp25/.cache/motty-p3b-go-cache \
GOTMPDIR=/home/dp25/.cache/motty-p3b-go-tmp \
  go test -race -modfile=/tmp/motty-p3b.mod ./internal/workbench \
  -run 'TestDatabaseSQL' -count=1
PATH=/tmp/go1.26.11/bin:$PATH GOPROXY=off GOSUMDB=off \
GOCACHE=/home/dp25/.cache/motty-p3b-go-cache \
GOTMPDIR=/home/dp25/.cache/motty-p3b-go-tmp \
  go test -modfile=/tmp/motty-p3b.mod \
  ./internal/dbclient ./internal/workbench \
  -run 'Database|Redis|MySQL|FormatMySQL|CompleteMySQL' -count=1
PATH=/tmp/go1.26.11/bin:$PATH GOPROXY=off GOSUMDB=off \
GOCACHE=/home/dp25/.cache/motty-p3b-go-cache \
GOTMPDIR=/home/dp25/.cache/motty-p3b-go-tmp \
  go vet -modfile=/tmp/motty-p3b.mod \
  ./internal/dbclient ./internal/workbench ./internal/i18n
PATH=/tmp/go1.26.11/bin:$PATH GOPROXY=off GOSUMDB=off \
GOCACHE=/home/dp25/.cache/motty-p3b-go-cache \
GOTMPDIR=/home/dp25/.cache/motty-p3b-go-tmp \
  go build -modfile=/tmp/motty-p3b.mod ./cmd/motty
git diff --check
test -z "$(/tmp/go1.26.11/bin/gofmt -l .)"
```

覆盖结果：

- SQL 辅助定向 race 5.390 秒通过；数据库定向回归中 workbench 15.632 秒、dbclient 6.210 秒通过。
- 格式化覆盖 SELECT/JOIN/UNION、函数、JSON 运算符、字面量/注释、Dollar quote、未闭合输入、`2--1` 和 64 KiB 上限；不调用 Query/Exec。
- 补全覆盖数据库/表/列、限定名、Unicode rune 替换、点号名称、特殊标识符、引号/注释/数字前缀、排序去重和 50 条上限。
- 工作台覆盖 Ctrl+Space、Enter/Tab、方向键、PageUp/PageDown、Home/End、Escape 层级、输入法组合期保护。
- 文本、caret、选区、schema generation、标签、运行和连接变化均拒绝旧候选；点击候选与格式化按钮在 900×620 无头原生窗口真实命中，布局检查通过。
- 数据结果与结构字段缓存不发起隐藏查询；同集合不同顺序不重复递增 schema generation。
- HTML 预览增加补全、键盘导航、Escape、旧快照、格式化、输入法组合、未闭合输入与 64 KiB 边界交互；脚本语法通过，134 个唯一控件 ID 和 171 个 `getElementById` 引用全部解析。
- 隔离内置浏览器完成页面加载与无障碍结构读取，P3c 控件可见；控制台错误/警告与 Fetch/XHR 均为 0。浏览器视口不可用，未执行真实点击或截图。

回归发现与修复：

- `TestRestoreDatabaseLibraryRejectsDamagedEntriesAndBoundsCounts` 初次失败，旧收藏全部缺少 ID 时只恢复一条。修复为缺少或非法 ID 的每条收藏生成独立随机 ID，保留相同 SQL 的独立记录；修复后数据库定向回归通过。

尚未完成与已知限制：

- `go test ./internal/dbclient ./internal/workbench ./internal/i18n -count=1` 未完整通过：dbclient 通过，workbench 出现 `TestCreationButtonsFollowEachPagesNeed`、`TestHeadlessHistoryRowsOpenRenameAndDelete`、`TestAIScrollbarKeyboardAndAccessibleValue`、`TestTheSectionToolbarsCondenseIntoIcons`、`TestHostGroupToolbarNativeSelectionAndExpansion`、`TestHostsToolbarMenusCloseWithEscape` 等失败，并在 10 分钟超时。尚未完成干净 HEAD 逐项基线比对，不能把这些失败直接归因于 SQL 辅助改动，也不能记为全包通过。
- 当前模块元数据不完整，验证使用 `/tmp/motty-p3b.mod` 临时本地 replace 副本及磁盘缓存；仓库 `go.mod`/`go.sum` 未修改。
- 未执行真实 MySQL、Redis、Xvfb 隔离图形界面、硬件 GPU、HTML 浏览器点击/截图或完整工作区回归。
- 未提交、推送、触发 CI、本地打包、下载或安装；包测试按用户要求走 GitHub CI。

### 9.8 P4a 验证记录（2026-11-30）

已通过：

```sh
PATH=/tmp/go1.26.11/bin:$PATH GOPROXY=off GOSUMDB=off \
GOCACHE=/home/dp25/.cache/motty-p3b-go-cache \
GOTMPDIR=/home/dp25/.cache/motty-p3b-go-tmp \
  go test -race -modfile=/tmp/motty-p3b.mod ./internal/workbench \
  -run 'TestDatabase(ResultNullFormats|ResultSQLExport|ExportRejects|NativeWindowExports|JSONImportRejects)' -count=1
PATH=/tmp/go1.26.11/bin:$PATH GOPROXY=off GOSUMDB=off \
GOCACHE=/home/dp25/.cache/motty-p3b-go-cache \
GOTMPDIR=/home/dp25/.cache/motty-p3b-go-tmp \
  go test -modfile=/tmp/motty-p3b.mod \
  ./internal/dbclient ./internal/workbench \
  -run 'Database|Redis|MySQL|FormatMySQL|CompleteMySQL' -count=1
PATH=/tmp/go1.26.11/bin:$PATH GOPROXY=off GOSUMDB=off \
GOCACHE=/home/dp25/.cache/motty-p3b-go-cache \
GOTMPDIR=/home/dp25/.cache/motty-p3b-go-tmp \
  go vet -modfile=/tmp/motty-p3b.mod \
  ./internal/dbclient ./internal/workbench ./internal/i18n
PATH=/tmp/go1.26.11/bin:$PATH GOPROXY=off GOSUMDB=off \
GOCACHE=/home/dp25/.cache/motty-p3b-go-cache \
GOTMPDIR=/home/dp25/.cache/motty-p3b-go-tmp \
  go build -modfile=/tmp/motty-p3b.mod ./cmd/motty
PATH=/tmp/go1.26.11/bin:$PATH GOPROXY=off GOSUMDB=off \
GOCACHE=/home/dp25/.cache/motty-p3b-go-cache \
GOTMPDIR=/home/dp25/.cache/motty-p3b-go-tmp \
  go test -modfile=/tmp/motty-p3b.mod ./internal/dbclient -count=1
git diff --check
test -z "$(/tmp/go1.26.11/bin/gofmt -l .)"
```

覆盖结果：

- P4a 定向 race 3.083 秒通过；数据库定向回归中 workbench 11.935 秒、dbclient 6.091 秒通过；dbclient 全包 6.090 秒通过。
- CSV 的 NULL 写空字段；JSON 的 `nulls` 与 JSONL 的 `null` 保真，JSON 导出后回导恢复相同值；旧无 `nulls` JSON 保持兼容，非法矩阵整体拒绝。
- SQL 使用当前表、安全标识符、原生值、NULL、字符串/二进制十六进制和数值；拒绝截断、空/重复列名、缺失原值、非有限浮点、不支持类型及 10000 行/16 MiB 超限。
- 截断、Redis/无表 SQL、非法 NULL 矩阵在保存框前失败；900×620 无头原生窗口真实点击导出按钮，JSONL/SQL/CSV 文件内容与取消/隐私写入回归通过，未发送 Query/Exec 或新增历史。
- HTML 预览脚本语法通过，138 个唯一控件 ID 和 174 个脚本引用全部解析；隔离内置浏览器读取到 P4a 控件，控制台错误/警告与 Fetch/XHR 均为 0。
- 相关包 `go vet`、`go build ./cmd/motty`、`git diff --check` 和全仓 `gofmt` 通过。

尚未完成与已知限制：

- 内置浏览器视口不可用，未执行 HTML 真实点击、截图或窄视口验证；不以无障碍结构读取代替界面交互验证。
- 未执行真实 MySQL/Redis 文件读写、Xvfb 隔离图形界面、硬件 GPU 或完整工作区回归；此前 workbench 全包失败与超时仍未完成干净 HEAD 基线比对。
- 未提交、推送、触发 CI、本地打包、下载或安装；包测试按用户要求走 GitHub CI。

### 9.9 P4b 验证记录（2026-11-30）

已通过：

```sh
PATH=/tmp/go1.26.11/bin:$PATH GOPROXY=off GOSUMDB=off \
GOCACHE=/home/dp25/.cache/motty-p3b-go-cache \
GOTMPDIR=/home/dp25/.cache/motty-p3b-go-tmp \
  go test -race -modfile=/tmp/motty-p3b.mod ./internal/workbench \
  -run 'TestDatabaseImport|TestDatabaseNativeWindowImports' -count=1 -timeout=300s
PATH=/tmp/go1.26.11/bin:$PATH GOPROXY=off GOSUMDB=off \
GOCACHE=/home/dp25/.cache/motty-p3b-go-cache \
GOTMPDIR=/home/dp25/.cache/motty-p3b-go-tmp \
  go test -modfile=/tmp/motty-p3b.mod \
  ./internal/dbclient ./internal/workbench ./internal/i18n \
  -run 'Database|Redis|MySQL|Statement|Permission' -count=1 -timeout=240s
PATH=/tmp/go1.26.11/bin:$PATH GOPROXY=off GOSUMDB=off \
GOCACHE=/home/dp25/.cache/motty-p3b-go-cache \
GOTMPDIR=/home/dp25/.cache/motty-p3b-go-tmp \
  go vet -modfile=/tmp/motty-p3b.mod \
  ./internal/dbclient ./internal/workbench ./internal/i18n
PATH=/tmp/go1.26.11/bin:$PATH GOPROXY=off GOSUMDB=off \
GOCACHE=/home/dp25/.cache/motty-p3b-go-cache \
GOTMPDIR=/home/dp25/.cache/motty-p3b-go-tmp \
  go build -modfile=/tmp/motty-p3b.mod -o /home/dp25/.cache/motty-p4b-validation ./cmd/motty
git diff --check
test -z "$(/tmp/go1.26.11/bin/gofmt -l .)"
```

覆盖结果：

- 导入定向 race 2.718 秒通过；数据库定向回归中 workbench 12.408 秒、dbclient 6.089 秒通过，i18n 无匹配测试。
- TSV 的 BOM、CRLF、引号内 TAB/换行和空字段 NULL；JSONL 普通对象、自描述记录、后补列、缺失字段 NULL，以及混用、重复列、行宽和空文件拒绝。
- 4 MiB、1000 行、64 列、64 KiB 字段和表头长度边界；超限整体拒绝。
- 同名默认、未知列跳过、重排、无映射、重复目标、未知目标拒绝；预览最多 5 行且长值展示截断不改变写入值。
- generation、browseSerial、commandSerial、库、表和原始列变化后，旧映射与 pending write 均不执行；关闭或运行中也拒绝旧快照。
- 写确认使用安全标识符和参数绑定，SQL 注入样式载荷只出现在参数中；只读、生产确认、取消、写后刷新和清理沿用既有路径。
- 900×620 无头原生窗口覆盖文件选择、映射打开、映射错误、取消、再次打开、下一步、写确认和参数化 INSERT；布局检查通过。
- HTML 预览脚本语法通过，149 个唯一 ID 和 137 个脚本引用全部解析；隔离内置浏览器完成加载、结构读取与 DOM 事件验证，覆盖重复目标、旧快照、确认和取消，控制台错误/警告与 Fetch/XHR 均为 0。

尚未完成与已知限制：

- 内置浏览器返回 `NATIVE_BROWSER_VIEWPORT_UNAVAILABLE`，未执行 HTML 真实指针点击、截图或窄视口验证；DOM 事件检查不等于视觉交互验证。
- 未执行真实 MySQL 文件导入、Xvfb 隔离图形界面、硬件 GPU 或完整工作区回归；此前 workbench 全包失败与超时仍未完成干净 HEAD 基线比对。
- 当前模块元数据不完整，验证使用 `/tmp/motty-p3b.mod` 临时本地 replace 副本及磁盘缓存；仓库 `go.mod`/`go.sum` 未修改。
- 未提交、推送、触发 CI、本地打包、下载或安装；包测试按用户要求走 GitHub CI。

## 10. P4：导入导出与对象

### 10.1 P4a：当前结果安全导出（核心已实现并归档）

范围只覆盖当前已加载结果，不查询整表、不执行生成的 SQL、不新增历史。

| 格式 | 数据契约 | NULL 与安全边界 |
| --- | --- | --- |
| CSV | UTF-8、表头、当前结果全部行列；公式前缀防护 | NULL 与空字符串均写空字段，成功后明确提示这一不可区分性；拒绝 `ValueTruncated` |
| JSON | UTF-8、`columns`、`rows`；存在 NULL 时增加同维度 `nulls` 矩阵 | NULL 单元写 JSON `null` 的等价矩阵语义；旧无 `nulls` 文件仍按非 NULL 读取；拒绝 `ValueTruncated` |
| JSONL | UTF-8，每行一个 `{"columns":[...],"row":[...]}` 记录 | 每行自描述，NULL 写 JSON `null`，允许重复列名；拒绝 `ValueTruncated` |
| SQL | 仅 MySQL 且存在当前浏览表；每行一条 `INSERT INTO <quoted db>.<quoted table>` | 使用原生值、NULL、安全十六进制字符串/二进制字面量；文件首行要求执行前审阅；最多 10000 行/16 MiB，超限整体失败；拒绝截断、空/重复列名、缺失原值、非有限浮点和不支持类型 |

实现约束：

- 文件选择器打开前完成格式、结果结构和截断校验；失败不创建空文件，也不弹出保存框。
- CSV/JSON/JSONL 使用当前结果的显示字符串；SQL 使用 `MatchRows` 中的原生值，缺少原生值时回退显示字符串，NULL 由 `Nulls` 决定。
- JSON `nulls` 仅接受与 `columns/rows` 同维度的布尔矩阵；非法维度拒绝整份导入，不猜测修复。
- SQL 格式只在 MySQL 当前表上下文提供；不把查询结果伪装成 DDL 或可回滚事务。
- 沿用原子私密文件写入、取消不报告成功和统一错误提示；导出不修改结果、筛选、分页或历史。
- 本切片不实现 TSV 文件、列映射、upsert、逐批进度、流式全表、覆盖/备份表或对象管理；这些继续留在 P4b–P4e。

验收：四种格式内容可解析、NULL/特殊字符/重复列边界明确、JSON 导出后可无损回导、截断结果不弹保存框、SQL 仅当前表且不执行、原生格式选择与导出按钮可命中。

### 10.2 P4b：TSV/JSONL 与安全导入映射（核心已实现并归档）

范围：把现有 CSV/JSON 导入统一升级为“解析 → 列映射 → 预览 → 写确认”，新增 TSV 与 JSONL；不混入 P4c 的逐批 Append/upsert。

| 项目 | 可落地契约 |
| --- | --- |
| 文件 | `.csv`、`.tsv`、`.json`、`.jsonl`；未知扩展名拒绝 |
| 预算 | 4 MiB、1000 行、64 列、单字段 64 KiB；超限整体失败 |
| TSV | TAB 分隔、CSV 引号规则、首行表头；空字段为 SQL NULL |
| JSONL | 每行普通对象或自描述 `columns/row`；空行忽略；对象缺失字段为 NULL |
| 映射 | 仅当前表已加载原始列；同名默认、未知默认跳过、允许跳过和重排；至少一列且目标不重复 |
| 预览 | 最多 5 行；展示目标列、NULL 和长值摘要；写入仍使用完整值 |
| 快照 | 文件选择前记录 `generation`、库、表和原始列；提交、确认和执行前复核 |
| 写入 | 一条参数化 INSERT；沿用只读/生产保护/取消；成功后刷新当前页 |
| 非目标 | upsert、逐批进度、部分提交、取消回滚、流式导出、对象操作 |

计划文件职责：

| 文件 | 职责 |
| --- | --- |
| `internal/workbench/database_edit.go` | 四种格式解析、统一预算校验、INSERT 生成与执行前复核 |
| `internal/workbench/database_import.go` | 导入快照、默认映射、映射校验、预览格式化和对话框 |
| `internal/workbench/database_import_test.go` | TSV/JSONL、NULL、预算、映射、预览和旧快照测试 |
| `internal/workbench/database_window.go` | 命中 ID、窗口状态、模态优先级和关闭清理 |
| `internal/workbench/database_window_page.go` | 工具栏格式入口与结果工作区 |
| `internal/workbench/database_browser_page.go` | 导入模态与既有浏览器页面组合 |
| `internal/workbench/database_edit_test.go` | 文件选择、映射错误、取消、确认和 900×620 原生交互 |
| `internal/i18n/database.go` | 三语格式提示、跳过、映射错误、预览和代次失效文案 |
| `docs/specs/006-database-browser/*` | 业务、交互、线框、验收、HTML 预览和验证记录 |

验收：四种格式正常解析；引号 TAB/换行与 JSONL 自描述记录不损坏；NULL 可区分展示；未知列跳过、重复目标拒绝；预览不修改完整值；只读和取消不写入；旧快照不执行；900×620 无头原生窗口可打开映射、显示错误并取消/进入确认。

### 10.3 P4c–P4e：后续独立切片

- P4b 完成后才进入 P4c；P4c 的逐批写入和 P4d 的流式导出各自独立验收，P4e 对象能力单独实施。
- P4c：逐批 Append、进度/取消、部分失败与 upsert；取消不承诺回滚已提交批次。
- P4d：流式全表导出、覆盖/重建预览、备份表清理和 SQL 导出预算。
- P4e：视图、存储过程、函数、事件、触发器、只读 ER、结构对比和数据字典；设计器只生成可审阅脚本。
- 对象能力按下方“对象”规则独立实施，不混入结果导出。

### 导入导出

- 在 CSV/JSON 之外核对并补齐 TSV/JSONL/SQL 等格式。
- 列映射、常量/表达式、追加/覆盖/upsert、进度/取消。
- 流式全表导出与当前结果导出明确区分。
- 明确编码、NULL、事务和部分失败；不静默截断。
- 导入预览/映射/目标列加载使用代次保护；Append 逐批提交时，取消不承诺回滚已提交批次。
- 覆盖/重建先预览并二次确认；备份表全部成功后才清理，失败保留。
- 不提供无确认清表或 rebuild 模式。

### 对象

- MySQL 视图、存储过程、函数、事件、触发器等对象类型。
- 只读 ER、结构对比、数据字典导出。
- 设计器只生成可审阅脚本，不直接执行。
- 对比/设计器将计划与执行分离，预览和执行复用同一不可变语句快照，并校验 revision/fingerprint。
- MySQL DDL 可能自动提交；`FOREIGN_KEY_CHECKS=0/1` 不是事务，界面不得承诺原子回滚。
- 高风险对象操作逐项评估，未授权不实现批量删除。

验收：写操作审阅、确认和回滚路径明确；计划过期、目标变化、权限不足、对象消失、长标识符和宽表可见。

## 11. P5：暂存变更与事务

- 独立暂存模型，不混入普通单行编辑。
- 仅 MySQL；要求非只读、可识别目标表和可靠主键/行标识。
- 多条变更可包事务；失败回滚并保留变更集。
- 手动事务仅当前连接，空闲 10 分钟回滚；无 SAVEPOINT、嵌套或跨标签页。
- 未加载行的批量更新只预览执行前快照，不承诺可靠回滚 SQL。

验收：专门状态机与并发测试，覆盖关闭、重连、取消、冲突、部分提交和回滚失败。

## 12. P6：Redis 诊断与全量交付

- 独立切片核对 INFO、慢日志、大 Key、Profiler、MONITOR、Pub/Sub。
- Stream 消费组/Pending 只读能力按独立生命周期实现。
- 流式/订阅能力可取消、解绑并丢弃旧消息；缓冲有上限。
- 汇总所有切片执行全量回归，按用户授权流程准备 CI 测试包。

## 13. 全量回归与交付

1. 静态：`git diff --check`、`gofmt`、受影响包 `go vet`。
2. 定向：每个切片的正常、边界、失败、取消和并发测试。
3. race：连接、schema、浏览、结构、编辑器相关包。
4. 回归：`go test ./... -count=1`；广泛改动执行 `make check`。
5. 界面：headless 正常与边界；必要时 Xvfb + `VIVA_SOFTWARE_RENDERING=1`。
6. 构建：`go build ./cmd/motty`。
7. CI 测试包：仅在用户授权后提交/推送并触发；核对版本、revision、`BUILD-INFO.txt`、包内二进制和 `SHA256SUMS`。

## 14. 已知环境与回归风险

- 2026-11-29 全仓库 `go test ./... -count=1` 首次在 10 分钟后整体超时；使用 `-timeout 15m` 复跑退出码 1，出现多项非数据库失败并最终在 15 分钟超时。数据库持久化回归 `database_column_views` 未列入本机保存字段，已修复。多个非数据库失败可在未运行数据库测试时独立复现，但尚未完成干净 HEAD 逐项基线比对；数据库定向、race、vet、build 通过不代表全套通过。
- P2a 已通过解析器/会话定向测试、race、数据库相关回归、vet、build、格式检查和隔离内置浏览器 HTML 预览。900×620 无头原生窗口验证了布局与自动开关点击；真实 MySQL/Redis 会话查询和 Xvfb 隔离界面复核尚未执行。
- P1a/P1b 已通过数据库定向、race、i18n、vet、build、格式检查及 HTML 预览；真实 MySQL 读写与 Motty 隔离虚拟屏幕复核尚未在本轮执行。
- P1c HTML 预览已在隔离内置浏览器验证 825px 浅色/深色与 600px iframe 窄视口；修复了窄视口卡片最小宽度溢出。条件 20 条上限、排序 3 列上限、最后一列可见保护和重置均通过交互检查，控制台无错误/警告。该结果不代表 Motty 原生窄窗口或真实数据库验证。
- 跨分册审查后统一了读取条件安全编码、原始列与显示列边界、排序字段来源，并移除 Redis 未实现 MATCH 的可操作假象。HTML 预览补测排序去重、列序、自动宽度、格式与完整重置；实测发现表头误入列模型导致重置报错，改用显式 `thead/tbody` 后，全部可见/自动宽度/原值格式重置、冻结可见前缀和最后一列保护均通过。825px 页面宽度 810，600px iframe 页面宽度 581，控制台无错误/警告。
- 模块代理可能超时；使用本地缓存和 `GOPROXY=off` 时记录实际命令。
- 完整 race 与 `make check` 耗时长，可按包分片并记录。
- 单张截图只证明当时可见状态；自动化测试不冒充真机或真实数据库验证。
- 虚拟屏幕只覆盖 CPU 软件绘制，不覆盖 Vulkan 或硬件 GPU。

## 15. 执行纪律

- 每个切片先落最小实现和定向测试，再进入下一个。
- 不主动重构无关布局、状态或客户端。
- 不把“规划中”能力提前写成已实现。
- 新文案同步所有支持语言。
- 未完成真实数据库或隔离界面验证时，不写成“全部通过”。
