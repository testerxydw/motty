# 数据库功能验收报告（隔离虚拟屏幕 + 真实实例）

日期：2026-12-03
分支/提交：`fix/database-tabs-schema`，`25792cba`
安装包：`motty 0.4.51~test.20261203T033640Z.25792cbae3f6`（CI 构建，`/usr/bin/motty`
SHA256 `3e6852c2…fb1d6b57`）
Viva：`c2a8373`（`../viva`，工作区干净）

## 1. 结论

| 功能域 | 证据 | 结论 |
| --- | --- | --- |
| MySQL 连接 / 浏览 / 计数分页 | 真实 MariaDB 11.8.1 + 测试 | PASS |
| MySQL 结构页（字段 / 索引前缀 / DDL） | 真实 MariaDB + headless 截图 | PASS |
| MySQL 写入（参数绑定、NULL 安全比较、受影响行数） | 真实 MariaDB | PASS |
| MySQL 错误与取消（缺表、写拒绝、context cancel） | 真实 MariaDB | PASS |
| MySQL 只读档位 | 只读账号真实拒绝 + 单测 | PASS（见 §5 限制） |
| Redis 连接 / 键空间 / 读写 / TTL / 错误 | 真实 Redis 8.0.2（6380） | PASS |
| Redis 只读档位 | 只读 ACL 用户真实拒绝 | PASS |
| Redis 组合类型、流、控制台、监控 | 门控集成测试 + 单测 | PASS |
| 数据页交互（筛选 / 排序 / 列视图 / 单元格检查 / 行编辑 / 删除确认） | `TestDatabase*` headless 单测 | PASS |
| 导入导出（CSV/TSV/JSON/JSONL、范围、截断拒绝） | 单测 | PASS |
| 表设计器 / 复制表 / 对比 / 关系 | 单测 + headless 截图（入口可见） | PASS（无真实库 DDL 演练） |
| 会话页 / 测试连接 / SSH 隧道 | 单测 | PASS（SSH 隧道无真实 sshd） |
| 生产保护 / 只读来源 / 配置持久化 | 单测 | PASS |
| 安装后真实程序在隔离屏幕启动 | Xvfb `:117` 实拍 | PASS |
| 真实程序内的数据库点击路径 | 受 AGENTS.md 输入限制 | 未覆盖（§5） |

发现并修复 1 处缺陷：`25792cba` 新增 `Sub_part` 严格校验后漏改一个测试夹具，
导致 `TestDatabaseBrowserStructurePaintsViewsAtMinimumSize` 在 HEAD 上失败。
修复仅改测试夹具（补 `Sub_part` 列与取值），产品代码未动。

## 2. 隔离方式

- 图形：`xvfb-run -a -s "-screen 0 1440x900x24 -nolisten tcp"`，本次分到 `:117`；
  一次性 `HOME`/`XDG_CONFIG_HOME`/`XDG_DATA_HOME`/`XDG_CACHE_HOME`/`MOTTY_DATA_DIR`
  位于 `build/db-accept/virtual-home`。未启动到 `DISPLAY=:0`，未使用 `xdotool`/CDP/
  Playwright，未读写用户真实 `~/.config/motty`。
- 数据库：MariaDB 11.8.1（`mariadb-install-db` 初始化的一次性 datadir，`127.0.0.1:3307`，
  socket 在 `build/db-accept/mysql/`）；Redis 8.0.2（`127.0.0.1:6380`，`--save ''`、
  无 AOF，目录 `build/db-accept/redis/`）。未触碰系统 Redis `6379`。
- 测试库：`motty_acc`（`users` 3 行含 NULL/中文/二进制、前缀索引 `idx_name_prefix(name(8))`、
  `orders` 外键），只读账号 `motty_ro` / 只读 Redis ACL 用户 `motty_ro`，密码均为一次性测试值。
- 纯 headless 截图不启动任何图形程序，CPU 光栅，`Scale: 1`。

## 3. 真实实例探测（43 项断言）

程序：`build/db-accept/mysqlcheck`（一次性，位于 gitignore 的 `build/`，不入库），
命令：

```sh
ACC_MYSQL_ADDR=127.0.0.1:3307 ACC_REDIS_ADDR=127.0.0.1:6380 go run ./build/db-accept/mysqlcheck
```

结果 `EXIT=0`，覆盖：

- MySQL：连接、`SELECT` 列/行/NULL/中文/二进制、`SHOW FULL COLUMNS` 列契约、
  `SHOW INDEX` 含 `Sub_part` 且前缀索引回传 `8`、`SHOW CREATE TABLE`、参数化插入与回查、
  `<=> ?` 的 NULL 安全更新（命中 1 行 / 过期条件 0 行）、删除、缺表报错、只读账号写入被拒。
- Redis：`SET`/`GET`、`EVAL`+`PEXPIRE` 的 TTL 写法、`PTTL`、`LPUSH`/`LRANGE`、
  `HSET`/`HGETALL`、`DEL`、缺失键渲染为 `NULL`、非法命令报错、只读 ACL 写入 `NOPERM`。

## 4. 自动化测试

| 命令 | 结果 |
| --- | --- |
| `go test ./internal/dbclient -count=1` | PASS（`ok 6.109s`） |
| `go test ./internal/workbench -run 'TestDatabase' -count=1` | PASS，221 个用例（修复夹具后） |
| `MOTTY_TEST_REDIS_ADDR=127.0.0.1:6380 go test ./internal/workbench -run 'TestDatabase' -count=1` | PASS，真实 Redis 集成测试实际执行（`TestDatabaseRedisIntegrationEditsPreserveTTLAndRejectUnsafeWrites`、`…EditsCompositeTypes` 非 SKIP） |
| `go vet ./internal/workbench ./internal/dbclient` | PASS |
| `gofmt -l internal/workbench internal/dbclient` | 无输出 |
| `git diff --check` | PASS |

说明：一次并发执行 `go test ./...` 时 workbench 包在 600s 触发超时并连带 10 余个
与数据库无关的用例失败（含 `TestDatabaseTestConnectionDiscardsResultsFromOlderSerials`
5.06s 超时）；单独重跑该用例 0.02s 通过，判定为并发争用而非产品缺陷。全量回归结果见 §6。

## 5. 界面证据

- headless（真实代码路径 + 确定性假客户端）：`artifacts/headless/database-acceptance/`
  —— 数据页、结构字段/索引/DDL、Query 页、960x600 最小尺寸、暗色主题、Redis Keyspace。
- 安装后真实程序（Xvfb）：`artifacts/ui/database-acceptance/`
  —— 主窗口 1400x900 启动，左侧导航含「数据库」。

限制：release 构建不含 headless 输入协议，AGENTS.md 又禁止 `xdotool`/CDP/Playwright
向前台或虚拟屏幕发送桌面输入，因此无法在真实程序里点开数据库窗口；数据库页面的
交互结论全部来自 headless 自动化，截图只证明对应状态可正确渲染。

## 6. 全量回归

`go test ./internal/workbench -count=1 -timeout 30m` 单独运行 20 分钟仍未结束（测试
二进制持续占用约 9 核，系统负载 22），按用户新指令中止，**未取得该包的全量结论**。
并发跑过的 `go test ./...` 在 600s 超时并报出 10 余个失败，均为超时/争用型断言
（如 `TestDatabaseTestConnectionDiscardsResultsFromOlderSerials` 并发时 5.06s 失败、
单独重跑 0.02s 通过），未发现可复现的产品缺陷。

因此本报告只对第 1–2 层（静态检查、定向测试）和第 4 层（隔离屏幕启动）负责：
`TestDatabase*` 全绿、`internal/dbclient` 全绿、真实 MariaDB/Redis 探测全绿。
workbench 全量包的回归结论需在 CI 或空闲机器上补跑。

## 7. 复现

```sh
# Redis
redis-server --port 6380 --bind 127.0.0.1 --save '' --appendonly no --daemonize yes

# MariaDB（需要本机已安装 mariadb-server；系统服务用一次性 datadir，勿用 3306）
mariadb-install-db --no-defaults --datadir=$PWD/build/db-accept/mysql/data \
  --auth-root-authentication-method=normal --skip-test-db
mariadbd --no-defaults --datadir=$PWD/build/db-accept/mysql/data --port=3307 \
  --bind-address=127.0.0.1 --socket=$PWD/build/db-accept/mysql/mysql.sock &

# 功能
go test ./internal/dbclient -count=1
go test ./internal/workbench -run 'TestDatabase' -count=1
MOTTY_TEST_REDIS_ADDR=127.0.0.1:6380 go test ./internal/workbench -run 'TestDatabase' -count=1

# 截图
MOTTY_DATABASE_ACCEPTANCE_DIR=$PWD/artifacts/headless/database-acceptance \
  go test ./internal/workbench -run TestDatabaseAcceptanceShots -count=1
```

## 8. 环境副作用与清理

- 为本次验收安装了 `mariadb-server`（`1:11.8.1-4deepin1`）及其依赖；安装后立即
  `systemctl stop/disable mariadb`，系统 3306 未被占用，未保留系统服务。
- 本次启动的 Xvfb、motty、mariadbd、redis(6380) 进程与一次性目录在验收结束后清理；
  未终止名称相近的用户进程。

## 9. electerm 对齐批次（批次 4）验收

规范：`docs/specs/006-database-browser/electerm-parity/spec.md` §7。
代码：分支 `fix/database-tabs-schema` 工作区改动（未提交），viva `../viva` 未改动。
截图：`artifacts/headless/database-acceptance-electerm/`（headless 真实代码路径 + 确定性假客户端）。

| # | 验收标准 | 结果 | 证据 |
| --- | --- | --- | --- |
| 1 | 数据页 `库.表` 面包屑 + 统计文案 | PASS | `01-database-data-1400x900.png`：`` `motty_acc`.`users` `` + `Rows: 3 Total: 3 Editable: 3x` |
| 2 | 数据页与 SQL 结果页首列行号 1..N，排序映射正确 | PASS | `01`、`05-database-query-1400x900.png` 首列 1/2/3；`TestDatabaseRowNumberColumn`、`TestDatabaseBrowserNativeDataPanelsHandleInputsAtMinimumSize` |
| 3 | 表头漏斗；点击未筛选列打开条件面板并预填 | PASS | `01` 每列表头漏斗；`TestDatabaseHeaderFilterPrefill`；应用后 `Filtered` 由 `browserConditionApplied` 驱动 |
| 4 | 分页只在工具条右侧一处 | PASS | `01` 顶部 `‹ Previous page / 1 / Next page › / Go to page`，表格下方无分页 |
| 5 | Redis 侧栏 db0–db15，非空显示键数，点击切换 | PASS | `08/09` 左侧 db0（6）…db15；`TestDatabaseRedisDatabaseSwitch` |
| 6 | Redis 键表 键/类型/TTL，TTL 格式化，EVAL 被禁降级 | PASS | `08-database-redis-keys-1400x900.png` 三列（`zset/set/string/hash/list`，`No expiry/9s/1d`）；`TestRedisTTLLabel`、`TestParseRedisKeySummaries`、`TestParseRedisInfoKeyspace` |
| 7 | 值面板显示键值/类型/TTL，编辑入口可用，删除键走门禁 | PASS | `09-database-redis-value-1400x900.png` 表头 `Key/Type/TTL/Value`，行为 `queue:jobs / set / -1 / job:1 job:2`；`TestDatabaseRedisDetailPaneSelection`、`TestDatabaseRedisDeleteGuard` |
| 8 | 900x620 不溢出；gofmt/vet/定向测试全绿 | PASS | `06-database-data-960x600.png`（动作行自动换行）；`gofmt -l` 无输出、`go vet` 通过、`go test ./internal/workbench -run TestDatabase -count=1` ok |
| 9 | 只读/生产徽标完全由连接配置驱动，页面无开关 | PASS | `TestDatabaseReadOnlyTogglePersistsToConnectionProfile`、`TestDatabaseSecurityConfigurationIsOptionalAndPersistent` |
| 10 | 生产保护临时解除 5 分钟、只读临时解锁 1/5 分钟，均会话级 | PASS | `TestDatabaseProductionUnlockIsPerTabAndExpires`、`TestDatabaseReadOnlyRejectsEveryWriteEntryPoint` |
| 11 | 动作组在主区表格上方一行、靠左；左侧只留对象树 | PASS | `01/05/08`：动作行位于面包屑下方、表格上方左对齐；960x600 下换行不溢出 |

未覆盖 / 明确不做（spec §6）：类型彩色徽标、行内编辑铅笔、表头下筛选输入行、全屏、
批量 Tar 导出/Pub-Sub/Profiler、表大小 `(20.0KB)`。真实 MariaDB/Redis 的 Redis 三列与值面板
渲染本批次只用确定性假客户端截图验证；真实实例的读写/只读结论见 §1–§3，两者不互相替代。

