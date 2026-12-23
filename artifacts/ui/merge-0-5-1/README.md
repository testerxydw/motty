# 0.5.1 上游合并与启动字体锁修复后的安装验收

Captured：2026-12-23。

CI 构建并校验后安装的 deb 程序在 Xvfb 虚拟屏幕中启动，未触碰前台桌面，使用一次性
`HOME`/`XDG_*`/`MOTTY_DATA_DIR`。本批次同时覆盖两件事：

1. 合并 `upstream/main` `2cef2332..6f877a50`（0.5.1 共 11 提交，零冲突）。
2. 修复启动卡顿：`cmd/motty/main.go` 的图标字体 `unregister` 从 setup 回调内
   `defer` 移到 `app.RunApplication` 返回后执行；`internal/workbench/font_picker.go`
   的 `validateTerminalFont` 改读全部已安装字体（`FontFamilies`），不再在启动路径
   触发 `MonoFamilies` 的全量 Pango 测量（`font_picker_test.go` 新增回归测试）。

| 文件 | 状态 |
| --- | --- |
| [01-launch-hosts-page-1440x900.png](01-launch-hosts-page-1440x900.png) | 空配置启动成功：标题 Motty，主机页含「数据库 0」分组与空态「还没有数据库连接」，主区域为「添加你的主机」引导页 |
| [02-new-connection-picker-1440x900.png](02-new-connection-picker-1440x900.png) | 点击顶栏「+」打开「新建连接」选择面板：默认/工作区/最近登录，含「本机」入口 |
| [03-database-page-empty-1440x900.png](03-database-page-empty-1440x900.png) | 左侧导航点击「数据库」后的空态页面：「添加数据库连接」引导与右上「添加数据库」按钮 |
| [04-add-database-dialog-1440x900.png](04-add-database-dialog-1440x900.png) | 点击「添加数据库」打开新建连接弹框（数据库协议页），表单与「确定/取消」可交互 |
| [05-database-page-after-cancel-1440x900.png](05-database-page-after-cancel-1440x900.png) | 按 Esc 取消弹框后回到空态数据库页，与 03 逐像素一致（无残留遮罩） |

## Verification

- Motty revision：`e5e8c51a40256a869cd22b2f67b605d27d5764c9`（合并 `d61be26e`
  之后追加 test-deb 引脚提交）；Viva revision：
  `a6c64266bb2b6653065ed8bc259b6c6d954b6986`（tests.yml 与 test-deb.yml 同值，
  与上游 `b4c3b297` 的引脚一致）。
- deb：`motty 0.5.1~test.20261223T024322Z.e5e8c51a4025`，安装到 `/usr/bin/motty`。
  `SHA256SUMS` 核验通过，deb SHA256
  `1281db82d4a36d3d8f096490090fdfb55364b7a2126c5c93d94c338b9f43b46c`；下载源
  `https://gh-proxy.com`（aria2c 分片）；`BUILD-INFO.txt` `motty_dirty=false`。
- 屏幕：Xvfb `:127`，1440x900x24，`VIVA_SOFTWARE_RENDERING=1`（CPU 光栅）。
- 命令：导出一次性 `HOME`/`XDG_CONFIG_HOME`/`XDG_DATA_HOME`/`XDG_CACHE_HOME`/
  `MOTTY_DATA_DIR`（`build/vh-merge051/`）后启动 `/usr/bin/motty`，用该 DISPLAY 的
  `xdotool`/`import` 与 `xwininfo -root -tree` 截图与查窗；测试结束终止该测试进程。
- 启动卡顿回归（复制本机真实配置、15 个会话 + 2 个数据库标签 +
  `restore_connect=all-tabs` + `terminal_font_family='Noto Mono'`，Xvfb `:126`）：
  - 修复后：窗口出现 0.77-0.78s，窗口出现后立刻点击侧栏开关的首次画面响应
    0.30-0.32s，稳定后 2 秒 CPU 增量 0.000s（无后台字体扫描）。
  - 修复前基线（同配置，`58f67297d578` 构建）：同一点击响应约 6.48s，
    主循环阻塞在 `textEngine.changeFonts` 的 `fontConfigMu.Lock()`，
    `validateTerminalFont` 触发的 `MonoFamilies()` 持读锁逐个 Pango 测量约 7-8s。
- 真实数据库与终端恢复（复制本机配置与 `vault.json`，Xvfb `:126`，结果仅记录不截图，
  避免截到主机名/地址）：2 个恢复的数据库标签均「已连接」，`tgfsom` 表数据可见，
  「查询」页执行 `SELECT 1 AS ok` 返回 1 行；本机终端标签可正常输入 `echo`；
  恢复的 SSH 工作区（多面板）停留在「需要密码/密钥口令」的还原页，未自动连接，
  属预期的边界状态；无凭据出现在截图或日志中。
- 本地放行层：`gofmt -l`、`git diff --check`、`go vet ./...`、`go test ./...`
  全绿（`internal/sshconn` 的 `TestBashIntegrationLeavesHistoryUntouched` 在
  `tools/go-guard.sh` 的 `MOTTY_GO_GUARD_ROOT=/tmp/motty-go-guard` 下因临时目录名
  命中测试断言里的 `motty-` 子串而误报，换 `MOTTY_GO_GUARD_ROOT=/tmp/gguard` 后
  通过；其余包全部通过）。解耦自检无输出。
- CI 巡检：`tests.yml` 仅在 `main` push / PR 触发，本次分支 push 无对应
  `Go tests` run；`Test deb` run 成功并产出上述 deb。
- 观察：本批截图为空配置冒烟，未连接真实主机或数据库；真实连接证据仅以文字记录。
  未覆盖 Vulkan/硬件 GPU 渲染、前台真机。
