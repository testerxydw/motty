# 数据库浏览器 · 全量业务逻辑

> 分册 4/5。设计版本 v6，2026-11-30，待审批。> 本册描述目标连接书签领域、既有数据工作流、状态、安全、并发、持久化与迁移。

## 1. 领域边界与术语

| 术语 | 含义 | 不等于 |
| --- | --- | --- |
| 连接配置草稿 | 创建/编辑中、尚未保存的规范化快照 | 已保存书签 |
| 数据库书签 | 持久化连接 profile，含组织与安全元数据 | 服务器中的数据库 |
| 连接标签 | 共享顶栏中的运行窗口 | 独立原生窗口 |
| 已保存查询 | SQL 资料，可命名、归文件夹 | 连接书签或运行历史 |
| 测试连接 | 使用草稿的临时连接 | 保存或打开标签 |
| SSH 跳板 | 可选的 `JumpHostID`，旧字段名 `HostID` | 分组或数据库归属主机 |

“添加数据库”只保存书签，不执行 `CREATE DATABASE`。创建服务器数据库是 P5e 对象能力。

## 2. 当前状态与目标状态

### 2.1 当前已实现

- `databaseProfile` 使用单字段 `Address`（host:port），只支持 MySQL/Redis。
- 默认端口由类型选择提供；当前没有独立 Port 字段。
- 保存先写 vault，再更新 profile、关闭旧窗口、保存配置。
- 删除清理私有密码、收藏、文件夹、列视角并关闭标签。
- 恢复配置发现 profile 变化时关闭旧窗口。
- 配置 epoch 为 30；数据库记录按 ID 归属。

证据：`internal/workbench/database.go:23-137,183-221,302-434`；`internal/workbench/persist_records.go:99,224`。

### 2.2 目标领域模型

```go
type databaseProfile struct {
    ID, Name string
    Kind dbclient.Kind
    Host, Database, Username string
    Port uint16
    CredentialID, JumpHostID string
    TLS, ReadOnly, ProductionProtection bool
    ServerName string
    Groups, Tags []string
    Color, IconStyle string
    Favorite bool
    LastOpenedAt int64
}

type databaseProfileDraft struct {
    ProfileID string
    Editing bool
    Capability databaseCapability
    Profile databaseProfile
    Password string
    PasswordTouched bool
    OpenAfterSave bool
    Revision uint64
}

type databaseSaveResult struct {
    Profile databaseProfile
    Saved bool
    Opened bool
    Warning string
}
```

- `Capability` 只含类型元数据与校验函数，不含活动连接。
- `Revision` 在草稿每次变更时递增；测试、保存、类型切换均校验。
- `PasswordTouched=false` 且为空表示保持旧密码；删除已存密码需要显式动作。
- `Profile` 是唯一保存真相，不另维护 UI 地址与端口的第二份持久化结构。

## 3. 类型能力与规范化

### 3.1 能力描述

```go
type databaseCapability struct {
    Kind dbclient.Kind
    DisplayNameKey string
    DefaultPort uint16
    Icon asset.Icon
    Accent string
    Available bool
    DatabaseField databaseFieldSpec
    AuthFields []databaseFieldSpec
    SupportsTLS bool
    SupportsJump bool
}
```

| 类型 | 端口 | 数据库字段 | 可用性 |
| --- | --- | --- | --- |
| MySQL | 3306 | 默认库，可空 | 当前 |
| Redis | 6379 | 非负逻辑库编号，可空 | 当前 |
| MariaDB | 3306 | 默认库，可空 | P5b |
| PostgreSQL | 5432 | 数据库名 | P5c |
| SQL Server | 1433 | 数据库名 | P5c |
| MongoDB | 27017 | 认证数据库 | P5d |

### 3.2 规范化顺序

1. 去除非语义首尾空白；名称、用户名、数据库名分别按规则处理，密码不裁剪。
2. 类型必须来自注册表且 `Available=true` 才可保存。
3. Host 非空、最长 253；Port 为 1–65535；IPv6 使用方括号规范。
4. 保存地址使用 `net.JoinHostPort(host, port)`，读取旧地址使用 `net.SplitHostPort`。
5. MySQL/MariaDB/PostgreSQL/SQL Server 数据库名最长 255；Redis 必须为非负整数。
6. 用户名最长 255；私有密码最长 4096 字节；TLS ServerName 最长 253。
7. JumpHostID 只能引用现存、支持 SSH 且不是 Mosh 的主机；否则拒绝。
8. Groups 最多 8、Tags 最多 32，按 rune 限长和去重；分组路径与标签均不得含控制字符。
9. Color 只接受既有调色板或 `#RRGGBB`；IconStyle 必须属于当前类型。
10. 名称在同类型书签内 `EqualFold` 去重；ID 使用既有随机 ID 规则。

### 3.3 端口切换规则

- 新草稿切类型：端口为空或等于上一类型默认值时，替换为新默认值。
- 用户已自定义端口：保留，显示“已保留自定义端口，请确认”。
- 编辑已保存连接：类型锁定；改协议通过复制新书签完成。
- 测试连接和保存都使用同一个规范化快照，不能出现“测试 3306、保存 3307”。

## 4. 保存事务与故障补偿

### 4.1 状态机

```text
Draft -> Validating -> Prepared -> VaultWriting -> ConfigWriting -> Committed
                                      │              │
                                      └── Failed ←───┘
Committed -> ClosingOldTabs -> OptionalOpen -> Done
```

- UI 提交先进入 Validating；失败留在草稿并显示字段错误。
- Prepared 冻结快照和密码变更标志；后续输入不再影响本次保存。
- VaultWriting 只在私有密码变更时进入；共享凭据不读取密码。
- ConfigWriting 使用宿主窗口线程与既有原子配置路径。
- Committed 后才允许关闭旧标签和按意图打开；连接失败不撤销已保存书签。
- 所有状态检查 `closed/profileRevision/saveSerial`，重复点击不启动第二次保存。

### 4.2 新建

1. 生成 ID，备份“该值此前不存在”这一事实。
2. 私有密码写入 vault。
3. 写入含新 profile 的配置。
4. 配置失败：删除本次 vault 新值；不修改列表、不关闭窗口。
5. 配置成功：提交 UI 列表，按选择打开连接。
6. 打开失败：书签仍已保存，显示“已保存，连接失败”，不重新写 vault。

### 4.3 编辑

1. 快照旧 profile 与旧 vault 值（存在/不存在及值仅保存在内存）。
2. 写入新 vault 值或删除旧值。
3. 写入新配置。
4. 配置失败：恢复旧 vault 状态，保留旧 profile 和旧标签。
5. 配置成功：替换 profile，关闭该 ID 的全部旧标签，提示重新打开。
6. 勾选打开时以新快照创建标签；不自动复用旧连接。

### 4.4 删除

1. 确认影响：标签数、私有密码、保存查询、文件夹、列视角。
2. 先从配置移除 profile 与所属本地资料。
3. 配置成功后关闭标签，再删除 vault 私有密码。
4. vault 删除失败：显示可重试清理状态；不恢复已删除 profile。
5. 不删除共享凭据本体；运行历史按既有规则保留。
6. 重复删除按 ID 找不到即幂等成功，不重复报告副作用。

### 4.5 当前实现的改进要求

当前 `submitDatabaseProfile` 在 vault 写成功后直接修改 profile 并 `state.save()`，尚无配置失败补偿。目标实现必须先补保存协调器与故障测试，再改 UI，不能只增加字段。

## 5. 书签管理与派生状态

- 分组与标签索引由 profiles 派生；组展开、筛选和搜索是 UI 状态，不持久化为第二份列表。
- 搜索在内存索引执行，输入防抖 150ms；匹配名称、Host、Database、Groups、Tags、Kind。
- 排序可选名称、类型、最近使用；最近使用只在成功打开时更新，失败不更新。
- 收藏、只读、生产、跳板筛选可组合；清除筛选不改变书签。
- 运行状态映射：未打开、连接中、已连接、失败、已关闭；来源为当前 `databaseWindows`，重启后只保留“未打开”。
- 同一 ID 有多个窗口属于不变量破坏：打开前查找并聚焦第一个，不创建第二个。
- 删除分组把书签移到“未分组”；空分组消失；删除标签只移除标签。
- 复制书签使用新 ID、名称加副本标记、`LastOpenedAt=0`，不复制私有密码；共享凭据可保留引用。

## 6. 测试连接协议

```text
StartTest(draft, serial)
  -> validate + freeze snapshot
  -> create cancellable temporary client (5s)
  -> connect
  -> minimal read-only server identity / default database check
  -> close client and SSH resources
  -> Post result if draft revision and test serial still match
```

- 成功：显示服务器类型、版本、延迟；Redis 可显示逻辑库是否可访问。
- 失败：分类为地址/DNS、超时、认证、TLS、SSH、协议、权限；不回显 DSN。
- 取消：标记 canceled，释放资源；旧成功/失败均不得覆盖新草稿。
- 测试不调用保存、不创建标签、不写 SQL 历史、不执行建库或写命令。
- 测试期间锁定草稿，避免端口或凭据变化造成结果与表单不一致。

## 7. 配置迁移与同步

### 7.1 epoch 31

当前合并版本 `configFormat=30` 同时承载 profile 记录与上游 highlight 数组。目标新增 Groups/Tags/IconStyle 等结构化数组，提升到 31。

迁移流程：

1. 读取 format ≤30，保留原快照。
2. 逐条解析旧 `address` 为 Host/Port；拆分失败跳过该条并生成本地可诊断计数，不打印地址全文。
3. `HostID` 映射为 `JumpHostID`；旧键在 v31 写出兼容字段或一次性迁移，不同时保留两个真相。
4. Groups/Tags 为空、Color/IconStyle 使用类型默认、Favorite=false、LastOpenedAt=0。
5. 重新校验 ID、类型、引用、长度和重复项。
6. 通过 `configstore` 以 31 原子写出；失败保留旧文件。
7. format 30 writer 必须得到 `ErrTooNew`，不得静默覆盖新数组。

### 7.2 兼容测试

- 无数据库记录的 30 配置。
- 仅旧 MySQL/Redis 地址、HostID、私有密码和共享凭据。
- format 29 及更早记录升级。
- 空/坏端口、IPv6、Redis 库编号、重复 ID、未知类型。
- 31→30 回退测试：旧 writer 拒绝并保留文件。
- 31→31 往返：组织字段、颜色、图标、排序信息不丢失。
- 配置与 vault 不一致时进入可恢复提示，不自动猜测密码。

### 7.3 同步边界

连接书签、分组、标签、颜色、图标、只读和生产保护沿用数据库同步范围；密码随既有认证同步规则。运行状态、测试结果、未保存草稿、展开状态和临时解锁只属于本机/当前标签。

## 8. 数据浏览状态与查询（既有契约）

| 状态组 | 关键字段 | 所有者 |
| --- | --- | --- |
| 生命周期 | client/connecting/error/generation/closed/ctx/cancel | databaseWindow |
| Schema | databases/tables/expanded/loaded/loading/pending | databaseWindow |
| 原始结果 | result/resultColumns/Nulls/MatchRows/Total | databaseWindow |
| 显示投影 | resultView/displayColumns/columnIndexes/rows | 当前表 |
| 条件 | filterMode/filterText/conditions/applied | 当前表 |
| 排序 | sorts/appliedSorts | 当前表 |
| 分页 | page/pageSize | 当前表 |
| 预览 | previewRow/previewColumn | 原始单元格 |
| 结构 | fields/indexes/DDL 及独立 error | 当前表 |
| 编辑器 | pending write/edit fields/import snapshot | 当前模态 |
| 安全 | profile flags/readOnlyUntil | 配置 / 当前标签 |

### 8.1 MySQL

- COUNT 与 SELECT 共用同一条件构造结果。
- SELECT 使用 `LIMIT pageSize+1 OFFSET offset`；额外行只探测下一页。
- 标识符按 MySQL 反引号规则引用；读取条件使用安全值编码；写入值使用 `ExecParams`。
- 排序只来自已知原始列，最多三条。
- 写后刷新传 `recordHistory=false`；普通浏览传 true。
- 切换表清空筛选/排序、重置页码并恢复目标表视角。

### 8.2 条件与排序

- 条件最多 20 条：enabled/column/operator/value/joiner。
- 支持 `=、!=、>、>=、<、<=、contains、not contains、starts with、ends with、IS NULL、IS NOT NULL`。
- 第一条 joiner 无意义；后续 AND/OR 按顺序生成显式括号。
- NULL 判断无值表达式；空字符串是显式值；数值比较要求有限数值。
- 快速筛选与逐列条件互斥。
- LIKE 模式转义 `!、%、_` 并使用 `ESCAPE '!'`。
- 日期类型元数据不足时，不声称具备数据库时区或日期参数语义。

### 8.3 结果投影

- `resultColumns/Rows/Nulls/MatchRows` 始终保持数据库原始顺序。
- 列视角只影响显示：隐藏、列序、宽度、冻结、数字/日期格式。
- 行 TSV/结果集 TSV 使用可见列；INSERT 复制、编辑、删除使用全部原始列。
- 至少一列可见；宽度 80–360，0 为当前页自动宽度。
- 视角键为 profileID+database+table；最多 200 视角/连接、500 列/视角。
- 筛选值、结果值、SQL、密码不进入视角。

## 9. 写操作、复制与文件（既有契约）

- 编辑 UPDATE 与删除 DELETE 使用全部原列 `<=> ?` 作为乐观并发 WHERE。
- 新增每列三态：default/value/null；全部 default 使用空列 INSERT。
- 批量操作仅当前页最多 200 行；重复整行有歧义时阻止执行；部分失败逐项报告。
- TSV 无末尾换行，NULL 为空字段，控制字符替换，阻断电子表格公式前缀。
- INSERT 复制拒绝截断、缺失原值、空/重复列名、非有限浮点和不支持类型。
- P4a 导出仅当前结果：CSV/JSON/JSONL/SQL；SQL 限 MySQL 当前表、10000 行/16 MiB；截断在保存框前拒绝。
- P4b 导入：CSV/TSV/JSON/JSONL，4 MiB/1000 行/64 列/64 KiB；默认同名、未知跳过、允许重排；至少一列且目标不重复。
- CSV/TSV 空字段、JSON/JSONL null、对象缺字段写 SQL NULL。
- 预览最多 5 行，展示截断不改变写入值。
- 文件选择、映射提交、确认、执行前复核 generation/browseSerial/commandSerial/库/表/原始列。
- 一次导入生成一条参数化 INSERT；不承诺 upsert、逐批进度、部分提交或应用层回滚。

## 10. 安全与生命周期（既有契约）

- `dbclient.StatementMayWrite` 是 MySQL/Redis 统一写分类入口。
- MySQL 未知首语句、未闭合/歧义 SQL、DDL/DML、CTE 写入、锁定读、INTO、KILL/SHUTDOWN/PURGE、可执行注释按写入处理。
- Redis 非读 allowlist、未知、脚本、存储型和管理命令按写入处理。
- 所有 SQL、行写入、批量、导入和 Redis 类型编辑均在实际执行入口检查只读。
- 临时解锁仅当前标签，1/5 分钟、默认 1；手动锁定、显式重连、client 重建、SSH 失败/关闭和 dispose 清零。
- 解锁在确认前到期则再次拒绝；已启动写入不追溯取消。
- 生产保护每次写确认，无永久跳过。
- 客户端分类不是 SQL 沙箱，存储函数和触发器间接副作用仍由数据库账号权限约束。
- 所有跨 goroutine 更新经宿主 `Post`，同时检查 closed、generation 和对应 serial。
- Paint 不执行连接、查询、文件 IO 或保存；动作通过 `c.After` 投递。
- 关闭幂等，取消、释放、回调丢弃成对处理。

## 11. SQL、Redis 与会话（既有契约）

### SQL

- 选区优先；无选区执行全部非空语句；按 rune 半开区间处理。
- 只拆外层分号；字符串、注释、引号标识符、Dollar quote 内分号保留。
- 每句独立分类与确认；统一 execution ID、取消和进度；默认遇错停止。
- 状态 pending/running/succeeded/failed/canceled/skipped；部分结果不冒充整批成功。
- 历史只记录实际得到完成响应的非取消语句。
- 格式化上限 64 KiB；补全最多 50 条、显示 8 行；仅使用已加载上下文。
- 候选接受前检查文本、caret、选区、schema generation、连接、运行和输入法状态。

### Redis

- `SCAN cursor [MATCH pattern] COUNT 200`；逻辑页最多 20 批、200 行、5 秒。
- SCAN 非快照；上一页重新扫描；失败不提交游标历史。
- 键树最多 2000 键，跨页去重排序；冒号前缀分组仍为后续。
- 新增 `SET NX [EX]`、重命名 `RENAMENX`、TTL `EXPIRE/PERSIST`。
- 字符串编辑保留剩余 TTL；Hash/Set/List/ZSet 类型化；Stream 先只读。
- 键名保留首尾空白；只有空键名拒绝。

### 会话

- MySQL 顺序执行 `SHOW FULL PROCESSLIST`、`SHOW GLOBAL STATUS`；两次全成功才提交快照。
- Redis 执行 `CLIENT LIST`；空列表合法，损坏行失败。
- 失败保留上一轮成功数据；截断明确提示；最多 1000 行。
- 自动刷新默认关闭，10 秒 single-flight；离开页面、重连、SSH 中断、关闭停止轮询。
- 不提供 KILL / CLIENT KILL。

## 12. 不变量与失败原则

1. 保存成功不等于连接成功；连接成功不等于测试快照仍有效。
2. 已保存密码永不因“留空”被清空。
3. 配置写失败不得留下新 vault 密码或关闭旧标签。
4. 旧测试、旧保存、旧查询、旧关闭回调不得改变新状态。
5. 显示列序永不改变写入列真相。
6. 截断、权限失败、空结果、取消是不同状态。
7. 删除配置成功后不因 vault 清理失败恢复幽灵书签。
8. 未实现类型不可保存、不可连接、不可显示假成功。
9. 截图与自动化不能替代真实数据库和隔离实机验证。
