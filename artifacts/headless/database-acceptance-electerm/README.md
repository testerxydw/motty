# 数据库页 electerm 对齐（批次 4）

Spec: [docs/specs/006-database-browser/electerm-parity/spec.md](../../../docs/specs/006-database-browser/electerm-parity/spec.md)
Captured: 2026-12-03.

这些 PNG 由 Viva `headless.Open` 渲染真实 workbench 代码路径，数据来自测试内确定性假客户端
（MySQL 与 Redis 均不连接真实实例）。不启动应用窗口，不使用安装后的用户配置与真实连接串。

| File | State |
| --- | --- |
| [01-database-data-1400x900.png](01-database-data-1400x900.png) | 数据页：面包屑 + 统计、表格上方左对齐动作行、筛选 chip、行号列、表头漏斗、单元格检查器 |
| [02-database-structure-fields-1400x900.png](02-database-structure-fields-1400x900.png) | 结构页字段视图 |
| [03-database-structure-indexes-1400x900.png](03-database-structure-indexes-1400x900.png) | 结构页索引视图（含前缀索引 `Sub_part`） |
| [04-database-structure-ddl-1400x900.png](04-database-structure-ddl-1400x900.png) | 结构页 DDL 视图 |
| [05-database-query-1400x900.png](05-database-query-1400x900.png) | SQL 查询页：结果同样带行号列与动作行 |
| [06-database-data-960x600.png](06-database-data-960x600.png) | 960x600 窄窗口：动作行自动换行、不溢出 |
| [07-database-data-dark-1400x900.png](07-database-data-dark-1400x900.png) | 暗色主题数据页 |
| [08-database-redis-keys-1400x900.png](08-database-redis-keys-1400x900.png) | Redis 键页：侧栏 db0–db15、键/类型/TTL 三列、选中键与值面板 |
| [09-database-redis-value-1400x900.png](09-database-redis-value-1400x900.png) | Redis 选中 `queue:jobs`（set）的值面板：`Key/Type/TTL/Value` 四列 |

## Verification

Motty base: `25792cba`（分支 `fix/database-tabs-schema`，工作区含本批次未提交改动）。
Viva sibling dependency: `c2a8373`（未改动）。
本地环境：`go1.26.11 linux/amd64`，headless CPU 光栅，逻辑视口 1400x900 与 960x600，渲染缩放 1。

2026-12-03 复跑：修正 Redis 值面板列来源（改用检查结果列）与键表列宽（首列固定宽度，
否则弹性列吃掉全部宽度导致类型/TTL 不可见）；`queue:jobs` 夹具改为 set 以覆盖非字符串值。

| Command | Result |
| --- | --- |
| `gofmt -l internal/workbench internal/i18n` | 无输出 |
| `go vet ./internal/workbench ./internal/i18n` | PASS |
| `go test ./internal/workbench -run 'TestDatabase' -count=1` | PASS（`ok motty/internal/workbench 3.880s`） |
| `MOTTY_DATABASE_ACCEPTANCE_DIR=$PWD/artifacts/headless/database-acceptance-electerm go test ./internal/workbench -run TestDatabaseAcceptanceShots -count=1` | PASS（9 张 PNG） |

逐图观察：01 动作行在表格上方靠左、面包屑与统计在左、分页在右；05 查询结果页同样有行号列；
06 动作行换行后无截断；08/09 键表三列与值面板列头均正确，选中键在侧栏高亮。
未覆盖：真实 Redis/MariaDB 的本批次界面截图；类型彩色徽标、行内编辑铅笔、全屏、表大小统计
为 spec §6 明确不做项。本目录不包含凭据，假客户端地址为文档保留地址。
