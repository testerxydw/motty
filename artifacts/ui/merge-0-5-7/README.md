# 0.5.7 上游合并后的安装冒烟与功能验收

Captured：2026-12-25。

CI 构建并校验后安装的 deb 程序在 Xvfb 虚拟屏幕中启动，未触碰前台桌面，使用一次性
`HOME`/`XDG_*`/`MOTTY_DATA_DIR`（`build/vh-merge057/`，空配置冒烟）。
验证对象为合并 `upstream/main` `978b7e91..83501f58`（v0.5.7，29 提交，四处适配冲突，
合并提交 `8770b5b2`）后的安装包。

| 文件 | 状态 |
| --- | --- |
| [01-launch-hosts-page-1440x900.png](01-launch-hosts-page-1440x900.png) | 空配置启动成功：窗口 `0x200000 "Motty"` 1400x900，主机页含「数据库 0」展开分组与空态「还没有数据库连接」 |
| [02-database-group-collapsed-1440x900.png](02-database-group-collapsed-1440x900.png) | 单击「数据库 0」分组行后 chevron 由 `∨` 变为 `>`，数据库分支行切换生效 |
| [03-database-group-double-click-1440x900.png](03-database-group-double-click-1440x900.png) | 双击同一分组行后 chevron 恢复 `∨`（展开态），验证上游 `treeClickOnce` 双击只折叠一次且与数据库行适配正确 |
| [04-database-group-add-1440x900.png](04-database-group-add-1440x900.png) | 点击分组右侧「+」打开数据库分支的「新建连接」选择器：13 项主机协议 +「数据库配置」+「+ 新建数据库配置…」 |
| [05-add-database-dialog-1440x900.png](05-add-database-dialog-1440x900.png) | 从选择器进入「添加数据库」表单（MYSQL 默认，主机 `127.0.0.1`、端口 `3306`），含规划中类型提示与「取消/测试连接/保存连接」 |
| [06-redis-test-connection-1440x900.png](06-redis-test-connection-1440x900.png) | 切换到 REDIS 后端口自动为 `6379`，点击「测试连接」显示「REDIS 可连接 · 2 毫秒」（绿色），本机回环实例真实连通，无凭据回显 |
| [07-cancel-back-to-hosts-1440x900.png](07-cancel-back-to-hosts-1440x900.png) | 点击「取消」回到主机页，无残留遮罩，与 01 视觉一致（SHA256 不同，差异来自分组行交互后的选中/光标状态） |

## Verification

- Motty revision：`8770b5b27905e5c00442323e717aba51aabc4295`（merge upstream/main
  至 `83501f58`）；Viva revision：
  `3fcc9476fb545444c6b5dd4683cfc8b576fd13f8`（BUILD-INFO 与 tests.yml/test-deb.yml
  同值；本地 `../viva` 为 `9c296872`，包含该引脚；上游另有 `6b28f1fd` 两提交，
  因 CI 引脚未变且无新 API 需求，本轮未快进）。
- CI 运行：`Test deb` run `51752196777`（push 到 `fix/database-tabs-schema`），结论
  success，作业 `Build Debian test package` 逐步核对通过；`tests.yml` 仅对 main/PR
  触发，本次分支 push 无对应 `Go tests` run。
- deb：`motty 0.5.7~test.20261225T080452Z.8770b5b27905`，`dpkg -i` 安装到
  `/usr/bin/motty`；`SHA256SUMS` 核验通过，deb SHA256
  `7c688a7721421b74d02146f15291cbdc47cd5eef7dc5a2976872b0f58c7e7e8d`；包内与安装后
  二进制 SHA256 均为
  `63d7a09706997c229be3b51f9a6d0536abd5c09de5b000d287b3b9665aa76561`；
  `BUILD-INFO.txt`：`motty_dirty=false`，go1.26.11，`vcs.revision` 与被测提交一致；
  `dpkg -V` 无输出；安装替换旧版 `0.5.6~test.20261224T192858Z.efc117c2b607`。
- 下载来源：官方 `upstream` fetch 出现 TLS 异常终止，经 `gh-proxy.com` 反代拉取成功；
  artifact 经 `ghfast.top` 反代失败后回落官方 Azure blob 直链，`aria2c -x16 -s16`
  分片下载，23,724,398 bytes 与 artifact 元数据一致。
- 屏幕：Xvfb（`:100`，`xvfb-run -a` 自动分配），1440x900x24，
  `VIVA_SOFTWARE_RENDERING=1`（CPU 光栅，非 Vulkan/硬件 GPU）。
- 命令：导出一次性 `HOME`/`XDG_CONFIG_HOME`/`XDG_DATA_HOME`/`XDG_CACHE_HOME`/
  `MOTTY_DATA_DIR` 后启动 `/usr/bin/motty`，通过固定 `XAUTHORITY` 绑定该虚拟显示，
  使用 `xwininfo -root -tree`、`xdotool mousemove ... click 1` 与
  `import -display "$DISPLAY" -window root` 查窗、输入与截图；截图前逐张查看确认。
- 关闭路径：验收结束后 `SIGTERM` 仅清理本次测试进程 `2697205` 与 Xvfb `:100`，
  无残留进程。
- 本地放行层：`gofmt -l .`、`git diff --check`、`go vet ./...`、
  `go test ./... -count=1` 全绿（Go 1.26.11，`GOPROXY=https://goproxy.cn,direct`）。
- 冲突解决：`host_tree.go` 与 `hosts_panel.go` 在 `treeClickOnce` 双击折叠保护内保留
  数据库行的 Toggled/Chosen 分支；`shortcuts.go` 同时保留 `DatabaseTabInput` 与上游
  `RemoteToolPanelInput`；`workbench.go` 同时保留 `database databaseState` 与上游新增
  远程面板字段。截图 02/03/04 分别验证数据库行折叠、双击保护与分支选择器入口。
- 观察：本批为空配置冒烟 + 本机回环 Redis 只读连通性验证；未连接真实 MySQL 或远端
  SSH 主机，未做保存连接/查询标签流。未覆盖 Vulkan/硬件 GPU 渲染、前台真机。

## 脱敏

- 空配置一次性数据目录；截图中仅出现回环地址 `127.0.0.1`，无密码、令牌、私钥、
  真实主机名、IP 或个人信息入图。
