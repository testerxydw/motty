# 0.5.5 上游合并后的安装冒烟与功能验收

Captured：2026-12-24。

CI 构建并校验后安装的 deb 程序在 Xvfb 虚拟屏幕中启动，未触碰前台桌面，使用一次性
`HOME`/`XDG_*`/`MOTTY_DATA_DIR`（`build/vh-merge055/`，空配置冒烟）。
验证对象为合并 `upstream/main` `92c03ab6..7e79ff98`（v0.5.5，26 提交，零冲突，
合并提交 `efad446c`）后的安装包。

| 文件 | 状态 |
| --- | --- |
| [01-launch-hosts-page-1440x900.png](01-launch-hosts-page-1440x900.png) | 空配置启动成功：窗口 `0x200000 "Motty"` 1400x900，主机页含「数据库 0」分组与空态「还没有数据库连接」 |
| [02-new-connection-picker-1440x900.png](02-new-connection-picker-1440x900.png) | 点击顶栏「+」打开「新标签页」选择面板：默认/工作区/最近登录，含「本地终端」入口 |
| [03-database-page-empty-1440x900.png](03-database-page-empty-1440x900.png) | 关闭面板后点击侧栏「数据库」进入空态页：「还没有数据库连接」引导与「添加数据库」按钮 |
| [04-add-database-dialog-1440x900.png](04-add-database-dialog-1440x900.png) | 点击「添加数据库」打开新建连接弹框（MYSQL 默认，主机 `127.0.0.1`、端口 `3306`），含规划中类型提示与「取消/测试连接/保存连接」 |
| [05-database-page-after-cancel-1440x900.png](05-database-page-after-cancel-1440x900.png) | 点击「取消」回到空态数据库页，与 03 逐像素一致（SHA256 相同，无残留遮罩） |
| [06-redis-dialog-1440x900.png](06-redis-dialog-1440x900.png) | 重新打开弹框并切换到 REDIS，端口自动从 `3306` 切为 `6379`，数据库提示变为「Redis 编号 (0-15)」 |
| [07-redis-test-connection-1440x900.png](07-redis-test-connection-1440x900.png) | 点击「测试连接」后显示「REDIS 可连接 · 9 毫秒」（绿色），本机回环实例真实连通，无凭据回显 |

## Verification

- Motty revision：`efad446cce03ddb5172721b0904c72f06383fd7b`（merge upstream/main
  至 `7e79ff98`）；Viva revision：`cd9aa3176439f87c40c750761fbe82dedf08c5d6`
  （BUILD-INFO 与 CI pin 一致；本地 `../viva` 检出 `be758955`，go.mod replace 本地消费）。
- CI 运行：`Test deb` run `51583806248`（push 到 `fix/database-tabs-schema`），结论
  success，作业 `Build Debian test package` 逐步核对通过；`tests.yml` 仅对 main/PR
  触发，本次分支 push 无对应 `Go tests` run。
- deb：`motty 0.5.5~test.20261224T122119Z.efad446cce03`，`dpkg -i` 安装到
  `/usr/bin/motty`；`SHA256SUMS` 核验通过，deb SHA256
  `35c8ec07128c7748726a5d01fad3c5a44af4710cf987c5c0ab1739d81c447443`；包内与安装后
  二进制 SHA256 均为
  `cdd6a3d86a429f761dabb54e7ea01f9c9b155f739f96699dd7b9978071860c8c`；
  `BUILD-INFO.txt`：`motty_dirty=false`，go1.26.11，`vcs.revision` 与合并提交一致；
  `dpkg -V` 无输出；安装替换旧版 `0.5.4~test.20261224T070052Z.2febdcdef07b`。
- 下载来源：`ghfast.top` 反代失败后回落官方 Azure blob 直链，`aria2c -x16 -s16`
  分片下载，23,494,141 bytes 与 artifact 元数据一致。
- 屏幕：Xvfb（`:100`，`xvfb-run -a` 自动分配），1440x900x24，
  `VIVA_SOFTWARE_RENDERING=1`（CPU 光栅，非 Vulkan/硬件 GPU）。
- 命令：导出一次性 `HOME`/`XDG_CONFIG_HOME`/`XDG_DATA_HOME`/`XDG_CACHE_HOME`/
  `MOTTY_DATA_DIR` 后启动 `/usr/bin/motty`，从测试进程环境读取该虚拟显示的
  `XAUTHORITY`；通过该 `DISPLAY` 的 `xwininfo -root -tree`、`xdotool mousemove ... click 1`
  与 `import -display "$DISPLAY" -window root` 查窗、输入与截图；截图前逐张查看确认。
- 关闭路径：点击标题栏「×」记录 `motty: window hidden to the status area; the
  program keeps running`（无窗口管理器的虚拟屏幕中未再恢复）；随后 `SIGTERM` 仅清理
  本次测试进程 `2510321` 与 Xvfb `:100`，无残留进程。
- 本地放行层：`gofmt -l .`、`git diff --check`、`go vet ./...`、
  `go test ./... -count=1` 全绿（Go 1.26.11，`GOPROXY=https://goproxy.cn,direct`）。
- 观察：本批为空配置冒烟 + 本机回环 Redis 只读连通性验证；未连接真实 MySQL 或远端
  SSH 主机，未做保存连接/查询标签流。未覆盖 Vulkan/硬件 GPU 渲染、前台真机。

## 脱敏

- 空配置一次性数据目录；截图中仅出现回环地址 `127.0.0.1`，无密码、令牌、私钥、
  真实主机名、IP 或个人信息入图。
