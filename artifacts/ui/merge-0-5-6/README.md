# 0.5.6 上游合并后的安装冒烟与功能验收

Captured：2026-12-25。

CI 构建并校验后安装的 deb 程序在 Xvfb 虚拟屏幕中启动，未触碰前台桌面，使用一次性
`HOME`/`XDG_*`/`MOTTY_DATA_DIR`（`build/vh-merge056/`，空配置冒烟）。
验证对象为合并 `upstream/main` `7e79ff98..978b7e91`（v0.5.6，27 提交，两处适配冲突，
合并提交 `c96574b2`，随后 `efc117c2` 同步 CI 的 Viva 引脚）后的安装包。

| 文件 | 状态 |
| --- | --- |
| [01-launch-hosts-page-1440x900.png](01-launch-hosts-page-1440x900.png) | 空配置启动成功：窗口 `0x200000 "Motty"` 1400x900，主机页含「数据库 0」分组与空态「还没有数据库连接」 |
| [02-new-connection-picker-1440x900.png](02-new-connection-picker-1440x900.png) | 点击顶栏「+」打开「新标签页」选择面板：默认/工作区/最近登录，含「本地终端」入口 |
| [03-newtab-new-host-type-chooser-1440x900.png](03-newtab-new-host-type-chooser-1440x900.png) | 点击面板「+ 添加主机」打开上游 0.5.6 的「新建主机」连接类型三列选择页（SSH/Telnet/串口等 11 项），上游新流程正常 |
| [04-database-group-add-hover-1440x900.png](04-database-group-add-hover-1440x900.png) | 首次点击主机页「数据库 0」分组右侧「+」仅显示「添加数据库」提示气泡，未打开弹框（点击未生效，保留原图） |
| [05-database-group-add-picker-1440x900.png](05-database-group-add-picker-1440x900.png) | 重测点击同一「+」打开数据库分支的「新建连接」选择器：「主机协议」13 项 +「数据库配置」+「+ 新建数据库配置…」，证明冲突解决保留了分支入口 |
| [06-add-database-dialog-1440x900.png](06-add-database-dialog-1440x900.png) | 从分支选择器进入「添加数据库」表单（MYSQL 默认，主机 `127.0.0.1`、端口 `3306`），含规划中类型提示与「取消/测试连接/保存连接」 |
| [07-redis-test-connection-1440x900.png](07-redis-test-connection-1440x900.png) | 切换到 REDIS 后端口自动为 `6379`，点击「测试连接」显示「REDIS 可连接 · 2 毫秒」（绿色），本机回环实例真实连通，无凭据回显 |
| [08-cancel-back-to-hosts-1440x900.png](08-cancel-back-to-hosts-1440x900.png) | 点击「取消」回到主机页，与 01 逐像素一致（SHA256 相同，无残留遮罩） |

## Verification

- Motty revision：`efc117c2b60727d65e3b998b3f9603bdd0422927`（合并提交 `c96574b2`
  之后追加 test-deb VIVA_REF 同步提交）；Viva revision：
  `3fcc9476fb545444c6b5dd4683cfc8b576fd13f8`（BUILD-INFO 与 tests.yml/test-deb.yml
  同值；本地 `../viva` 已按上游快进同步至 `9c296872`，包含该引脚，无本地独立提交）。
- CI 运行：`Test deb` run `51652915972`（push 到 `fix/database-tabs-schema`），结论
  success，作业 `Build Debian test package` 逐步核对通过；`tests.yml` 仅对 main/PR
  触发，本次分支 push 无对应 `Go tests` run。
- deb：`motty 0.5.6~test.20261224T192858Z.efc117c2b607`，`dpkg -i` 安装到
  `/usr/bin/motty`；`SHA256SUMS` 核验通过，deb SHA256
  `a71a6de4b5c973e2d601fb5a9bc197362d82f801f8e35201eddb8408a39592a3`；包内与安装后
  二进制 SHA256 均为
  `38ca954bdeb643e6c260926cd02a0593449a10be431eb09619dc07f48fd009d8`；
  `BUILD-INFO.txt`：`motty_dirty=false`，go1.26.11，`vcs.revision` 与被测提交一致；
  `dpkg -V` 无输出；安装替换旧版 `0.5.5~test.20261224T122119Z.efad446cce03`。
- 下载来源：`ghfast.top` 反代失败后回落官方 Azure blob 直链，`aria2c -x16 -s16`
  分片下载，23,553,338 bytes 与 artifact 元数据一致。
- 屏幕：Xvfb（`:100`，`xvfb-run -a` 自动分配），1440x900x24，
  `VIVA_SOFTWARE_RENDERING=1`（CPU 光栅，非 Vulkan/硬件 GPU）。
- 命令：导出一次性 `HOME`/`XDG_CONFIG_HOME`/`XDG_DATA_HOME`/`XDG_CACHE_HOME`/
  `MOTTY_DATA_DIR` 后启动 `/usr/bin/motty`，通过固定 `XAUTHORITY` 绑定该虚拟显示，
  使用 `xwininfo -root -tree`、`xdotool mousemove ... click 1` 与
  `import -display "$DISPLAY" -window root` 查窗、输入与截图；截图前逐张查看确认。
- 关闭路径：验收结束后 `SIGTERM` 仅清理本次测试进程 `2568388` 与 Xvfb `:100`，
  无残留进程。
- 本地放行层：`gofmt -l .`、`git diff --check`、`go vet ./...`、
  `go test ./... -count=1` 全绿（Go 1.26.11，`GOPROXY=https://goproxy.cn,direct`；
  本地 `../viva` 为 `9c296872`，CI 引脚 `3fcc9476` 为其祖先，两者存在少量差异）。
- 冲突解决：`hosts_panel.go` 与 `newtab_page.go` 均保留数据库分支的
  `openNewConnectionPicker` / `databaseNewConnectionLabel` 入口，上游新的
  `openNewHostDialog` 仍由主机侧入口使用；截图 03 与 05 分别验证两条路径。
- 观察：本批为空配置冒烟 + 本机回环 Redis 只读连通性验证；未连接真实 MySQL 或远端
  SSH 主机，未做保存连接/查询标签流。未覆盖 Vulkan/硬件 GPU 渲染、前台真机。

## 脱敏

- 空配置一次性数据目录；截图中仅出现回环地址 `127.0.0.1`，无密码、令牌、私钥、
  真实主机名、IP 或个人信息入图。
