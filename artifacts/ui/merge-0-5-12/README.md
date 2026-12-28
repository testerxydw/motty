# 0.5.12 上游合并 + 数据库标签关闭持久化修复的安装冒烟与功能验收

Captured：2026-12-28。

CI 构建并校验后安装的 deb 程序在 Xvfb 虚拟屏幕中启动，未触碰前台桌面，使用一次性
`HOME`/`XDG_*`/`MOTTY_DATA_DIR`（`build/vh-merge-0-5-12/`，空配置冒烟）。
验证对象为合并 `upstream/main` `978b7e91..7152d547`（v0.5.12，41 提交，合并提交
`feb41e4f`）之后，再叠加两个修复提交的安装包：

- `6da43538` fix(database): persist closing the last database tab——修复「关闭最后一个
  数据库标签后 `config.db` 仍保留该标签，重启即恢复并重连」的缺陷；
- `3d3cffa4` fix(i18n): add the Russian database catalog and Chinese punctuation——补齐
  合并后 `i18n` 回归（俄语数据库文案目录、中文目录去中点分隔符、主机树测试适配数据库尾巴行）。

| 文件 | 状态 |
| --- | --- |
| [01-launch-hosts-page-1440x900.png](01-launch-hosts-page-1440x900.png) | 空配置启动成功：窗口 `0x200000 "Motty"` 1400x900，主机页含「数据库 0」展开分组与空态 |
| [02-database-group-collapsed-1440x900.png](02-database-group-collapsed-1440x900.png) | 单击「数据库 0」分组行折叠分组（与 01 像素差异 2.4e8，状态确有切换） |
| [03-database-group-expanded-1440x900.png](03-database-group-expanded-1440x900.png) | 双击同一分组行恢复展开态（与 02 差异回落到 1.7e6 量级，即 chevron/空态行级别的差异） |
| [04-database-group-add-picker-1440x900.png](04-database-group-add-picker-1440x900.png) | 点击分组右侧「+」打开「新建连接」选择器（13 项主机协议 +「数据库配置」+「+ 新建数据库配置…」） |
| [05-add-database-dialog-1440x900.png](05-add-database-dialog-1440x900.png) | 进入「添加数据库」表单（MYSQL 默认，`127.0.0.1:3306`） |
| [06-redis-dialog-1440x900.png](06-redis-dialog-1440x900.png) | 切换到 REDIS，端口自动 `6379` |
| [07-redis-test-connection-1440x900.png](07-redis-test-connection-1440x900.png) | 点击「测试连接」后出现结果提示行（本机回环 `redis-cli ping`=`PONG`，真实连通；表单其余区域不变） |
| [08-database-profile-saved-1440x900.png](08-database-profile-saved-1440x900.png) | 命名 `smoke-redis` 并保存回到主机页；`config.db` `records` 出现 `database-profile` 记录（name=`smoke-redis`，address=`127.0.0.1:6379`） |
| [09-redis-database-tab-connected-1440x900.png](09-redis-database-tab-connected-1440x900.png) | 双击 `smoke-redis` 行打开 Redis 数据库标签并连接（与 08 差异 1.8e9，页面切换明显） |
| [10-database-tab-closed-back-to-hosts-1440x900.png](10-database-tab-closed-back-to-hosts-1440x900.png) | 关闭该标签回到主机页；**`config.db` `state` 中 `database_open_tabs` 与 `database_active_tab` 均不再出现（缺陷修复的关键断言，修复前此处保留 `["database_redis"]`）** |
| [11-relaunch-closed-tab-stays-closed-1440x900.png](11-relaunch-closed-tab-stays-closed-1440x900.png) | 重启应用后回到主机页，已关闭的数据库标签未被恢复、未自动重连 |

## Verification

- Motty revision：`3d3cffa49b6df1a5f5464f44fa4848149c29fec0`（`fix/database-tabs-schema`，
  含合并提交 `feb41e4f` 与修复 `6da43538`/`3d3cffa4`，工作区干净 `motty_dirty=false`）；
  Viva revision：`365e47f65a5ab3bdb2228294636be5cd3b243724`（BUILD-INFO 与
  tests.yml/test-deb.yml 同值；本地 `../viva` HEAD `56aef1e0` 包含该引脚）。
- CI 运行：`Test deb` run [`52208389256`](https://github.com/testerxydw/motty/actions/runs/52208389256)
  （push `6da43538..3d3cffa4`），结论 success，作业 `Build Debian test package` 逐步核对通过。
- deb：`motty 0.5.12~test.20261228T021802Z.3d3cffa49b6d`，`apt install` 安装到
  `/usr/bin/motty`（替换上一轮 `0.5.12~test.20261228T014637Z.6da43538cc94`）；
  `SHA256SUMS` 核验通过，deb SHA256
  `cae58069a3fad7f9367d5b0bc8c1079b02f62e9b1df92515cb49718c3bbbfc82`；包内与安装后
  二进制 SHA256 均为
  `2f465f25d109f1b32da7e4e6bf2d54b074640a0d572c0abe4a9ab917c8524b16`；
  `BUILD-INFO.txt`：`motty_revision=3d3cffa49b6d…`、`motty_dirty=false`、
  `viva_revision=365e47f6…`、go1.26.12；`dpkg -V motty` 无输出。
- 本地放行层（提交 `3d3cffa4` 前，Go 1.26.11 + 临时 `-modfile` 降版本，经
  `tools/go-guard.sh`）：`gofmt -l` 无输出、`git diff --check` 通过、
  `go vet ./internal/i18n ./internal/workbench` 通过、
  `go test ./... -count=1` 全部 ok（含 `internal/i18n` 与 `internal/workbench`，
  修复前两者分别有 `TestRussianCatalog`/中点检查与
  `TestNestedHostGroupsKeepIndependentViews` 失败）。上一提交 `6da43538` 针对缺陷的
  回归测试 `TestClosedDatabaseTabStaysClosedAfterReload` 在修复前失败、修复后通过。
- 屏幕：Xvfb（`:100`，`xvfb-run -a` 自动分配），1440x900x24，
  `VIVA_SOFTWARE_RENDERING=1`（CPU 光栅，非 Vulkan/硬件 GPU）。
- 命令：一次性 `HOME`/`XDG_CONFIG_HOME`/`XDG_DATA_HOME`/`XDG_CACHE_HOME`/
  `MOTTY_DATA_DIR` 后启动 `/usr/bin/motty`，固定 `XAUTHORITY` 绑定虚拟显示；
  `xwininfo -root -tree` 查窗，`xdotool mousemove … click`（窗口 `0x200000`）输入，
  `import -window root` 截图。
- 截图核对方式说明：本批截图生成时使用的会话模型不支持读取图片内容，逐图改为程序化
  校验——相邻截图用 `compare -metric AE` 做像素差异确认状态确实切换（差异值已列于
  状态表），持久化断言直接读 `config.db`（SQLite）完成；坐标序列沿用上一批
  （`6da43538` 包）在同一 1400x900 窗口逐张目视确认过的同一组操作。操作序列与上一批
  完全一致，且关键结论（关闭标签后 `database_open_tabs` 缺失、重启不恢复）以数据库
  状态与重启行为为准，不依赖视觉判断。
- 关闭路径：验收结束后 `SIGTERM` 仅清理本次测试进程（`3571770`、`3572929`）与
  Xvfb `:100`（`xvfb-run` 父 `3571741`），确认无残留进程，未触碰用户原有 motty/桌面。
- 缺陷修复验证：`database_close_test.go` 回归测试 + 截图 10/11 + `config.db` 断言
  三层一致——关闭最后一个数据库标签后立即持久化，重启不再恢复已关闭标签。
- 观察/限制：本批为空配置冒烟 + 本机回环 Redis 只读连通性验证；未连接真实 MySQL 或
  远端 SSH 主机；未覆盖未关闭标签重启恢复（仅验证"已关闭不恢复"方向）、查询页数据
  流、窄窗口、Vulkan/硬件 GPU 渲染与前台真机。

## 脱敏

- 空配置一次性数据目录；截图中仅出现回环地址 `127.0.0.1` 与测试 profile 名
  `smoke-redis`，无密码、令牌、私钥、真实主机名、IP 或个人信息入图。
