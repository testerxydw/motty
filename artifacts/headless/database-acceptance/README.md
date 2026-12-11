# 数据库功能验收：headless 页面截图

Issue/PR：数据库浏览器验收（`fix/database-tabs-schema`，HEAD `25792cba`）。
Captured：2026-12-03。

这些图由本机 `go test`（第 2/3 层验证）里的 headless 渲染器生成，窗口内容由
真实的浏览、结构、键空间代码路径驱动，只把网络客户端替换成确定性假客户端。
未启动图形程序、未触碰前台桌面与真实数据库。

| 文件 | 状态 |
| --- | --- |
| [01-database-data-1400x900.png](01-database-data-1400x900.png) | MySQL 数据页：左侧库表树、`users · Total 3`、3 行数据、NULL 单元格、`Connected` 与 `Read-only mode` 徽标、单元格检查器、分页 |
| [02-database-structure-fields-1400x900.png](02-database-structure-fields-1400x900.png) | Structure/Fields：7 个字段，主键与索引标记 |
| [03-database-structure-indexes-1400x900.png](03-database-structure-indexes-1400x900.png) | Structure/Indexes：`PRIMARY` 唯一、`idx_name_prefix` 显示前缀 `name(8)`、`idx_email` |
| [04-database-structure-ddl-1400x900.png](04-database-structure-ddl-1400x900.png) | Structure/Create statement：完整 `CREATE TABLE`，含 `KEY idx_name_prefix (name(8))` |
| [05-database-query-1400x900.png](05-database-query-1400x900.png) | Query 页：多行 SQL 编辑器、Run/Clear、3 行结果沿用数据表渲染 |
| [06-database-data-960x600.png](06-database-data-960x600.png) | 最小窗口 960x600：表格与分页仍可用；导入/导出行首标签被截断为 `u…` |
| [07-database-data-dark-1400x900.png](07-database-data-dark-1400x900.png) | 暗色主题数据页：文字对比度与选中行正常 |
| [08-database-redis-keys-1400x900.png](08-database-redis-keys-1400x900.png) | Redis Keyspace：`MATCH session:*`、键树分组、6 行 SCAN 结果、Add/Copy/Delete/Export 控件 |

## Verification

- Motty revision：`25792cbae3f6`（`25792cba`）。工作区含两处仅测试改动：
  `database_browser_test.go` 补上 `Sub_part` 夹具列、本目录截图所用的
  `database_acceptance_shots_test.go`（未提交时生成）。
- Viva revision：`c2a8373`（`../viva`，工作区干净）。
- 生成命令：
  `MOTTY_DATABASE_ACCEPTANCE_DIR=$PWD/artifacts/headless/database-acceptance go test ./internal/workbench -run TestDatabaseAcceptanceShots -count=1`
- 渲染：viva headless，`Scale: 1`，CPU 光栅，无 X11/GPU 参与。
- 假客户端数据对齐真实 MariaDB 11.8.1 的列契约（`SHOW INDEX` 含 `Sub_part`，
  NULL 以空串表示），避免把测试夹具写成产品行为。
- 未覆盖：真实 MySQL/Redis 连接（见 `artifacts/ui/database-acceptance/` 与验收报告）、
  硬件 GPU、Vulkan、前台真机、鼠标悬停/焦点细节。
