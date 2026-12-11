# 数据库内置高亮：字符着色验收（headless）

Issue/PR：数据库内置高亮改为字符着色（`fix/database-tabs-schema`，HEAD `01e9d722`）。
Captured：2026-12-12。

这些图由本机 `go test`（第 2/3 层验证）里的 headless 渲染器生成，窗口内容由真实的
浏览、查询、键空间代码路径驱动，只把网络客户端替换成确定性假客户端；未启动图形
程序，未触碰前台桌面与真实数据库。本轮重点是内置高亮的**字符着色**：关键字紫、
字面量（NULL/true/false）青、数值/日期/邮箱/URL 橙，底色保持表格自己的背景。

| 文件 | 状态 |
| --- | --- |
| [01-database-data-1400x900.png](01-database-data-1400x900.png) | 浅色数据页：id/score/created 数值与日期为深橙字色，NULL 为深青字色，单元格无背景色块 |
| [02-database-structure-fields-1400x900.png](02-database-structure-fields-1400x900.png) | 结构页字段列表（无高亮，确认未波及） |
| [03-database-structure-indexes-1400x900.png](03-database-structure-indexes-1400x900.png) | 结构页索引列表 |
| [04-database-structure-ddl-1400x900.png](04-database-structure-ddl-1400x900.png) | 结构页建表语句 |
| [05-database-query-1400x900.png](05-database-query-1400x900.png) | 查询页：SQL 编辑器中 `SELECT/FROM/WHERE` 为紫色、`NULL` 为青色，结果表沿用同一套字色 |
| [06-database-data-960x600.png](06-database-data-960x600.png) | 最小窗口 960x600 下的数据页 |
| [07-database-data-dark-1400x900.png](07-database-data-dark-1400x900.png) | 深色数据页：同一套规则换成亮档字色，仍无背景色块 |
| [08-database-redis-keys-1400x900.png](08-database-redis-keys-1400x900.png) | Redis 键表：类型徽标与既有的 Redis 详情高亮照旧 |
| [09-database-redis-value-1400x900.png](09-database-redis-value-1400x900.png) | Redis 详情：JSON 高亮（既有的 textview span 字色） |
| [10-database-redis-value-empty-1400x900.png](10-database-redis-value-empty-1400x900.png) | Redis 空值详情 |

## Verification

- Motty revision：`01e9d7227436`（`01e9d722`）；Viva revision：`100a0037`（CI pin）。
- 生成命令：
  `MOTTY_DATABASE_ACCEPTANCE_DIR=$PWD/artifacts/headless/database-highlight tools/go-guard.sh go test ./internal/workbench -run TestDatabaseAcceptanceShots -count=1`
- 渲染：viva headless，`Scale: 1`，CPU 光栅，无 X11/GPU 参与。
- 假客户端数据对齐真实 MariaDB 的列契约（`SHOW INDEX` 含 `Sub_part`，NULL 以空串表示）。
- 未覆盖：真实 MySQL/Redis 连接、硬件 GPU、Vulkan、前台真机。
