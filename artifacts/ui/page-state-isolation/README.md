# 页面状态隔离修复后的安装冒烟验收

Issue/PR：数据库页面状态隔离修复（`fix/database-tabs-schema`，提交 `58f67297`；方案见 `docs/specs/006-database-browser/page-state-isolation-plan.md`）。
Captured：2026-12-23。

CI 构建并校验后安装的 deb 程序在 Xvfb 虚拟屏幕中启动，未触碰前台桌面，使用一次性
`HOME`/`XDG_*`/`MOTTY_DATA_DIR`。

| 文件 | 状态 |
| --- | --- |
| [01-motty-launch-1440x900.png](01-motty-launch-1440x900.png) | 主窗口 1440x900 启动成功：左侧导航含「数据库」入口，主机页含「数据库 0」分组与空态「还没有数据库连接」，主区域为「添加你的主机」引导页 |

## Verification

- Motty revision：`58f67297d578cb238017c5fc5b327da409a305f9`；Viva revision：
  `59d14dee82c28256de3196435203a30e0841ba5d`（`BUILD-INFO.txt`，`motty_dirty=false`）。
- deb：`motty 0.5.0~test.20261222T132428Z.58f67297d578`，安装到 `/usr/bin/motty`。
  CI `Test deb` run [51068637973](https://github.com/testerxydw/motty/actions/runs/51068637973)
  success；`SHA256SUMS` 核验通过，deb SHA256
  `2ecd893381613c1ba682394212e3726255e93f2afc3b289675872282a4e3ca57`；下载源
  `https://gh-proxy.com`（aria2c 分片）。
- 屏幕：Xvfb 自动分配 `:99`，1440x900x24，`VIVA_SOFTWARE_RENDERING=1`（CPU 光栅）。
- 命令：`xvfb-run -a -s "-screen 0 1440x900x24 -nolisten tcp" sh -c '...'` 中导出一次性
  `HOME`/`XDG_CONFIG_HOME`/`XDG_DATA_HOME`/`XDG_CACHE_HOME`/`MOTTY_DATA_DIR`
  （`build/virtual-home-isolation/`）后启动 `/usr/bin/motty`，12 秒后只读查询
  `xwininfo -root -tree` 并用 `import -window root` 截图，随后终止该测试进程。
- 窗口：`0x200000 "Motty" 1400x900+0+0`；启动日志 `motty: started`，无 error/panic。
- 本地放行层：`gofmt -l`、`git diff --check`、`go vet ./internal/workbench`、
  `go test ./internal/workbench -run 'TestDatabase|TestHostsPanel|TestNewConnection' -count=1` 全绿；数据库去耦合自检无输出。
- 观察：仅启动冒烟，未连接真实主机或数据库；未覆盖 Vulkan/硬件 GPU 渲染、前台真机。
  按 AGENTS.md「后台虚拟屏幕验证」纪律，未用 `xdotool`/CDP 向虚拟屏幕发送桌面输入；
  数据/查询/结构页状态隔离的交互与状态证据见 `artifacts/headless/` 及相关 headless 测试。
