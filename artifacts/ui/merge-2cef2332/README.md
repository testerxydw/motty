# 上游 2cef2332 合并后的安装冒烟验收

Captured：2026-12-22。

CI 构建并校验后安装的 deb 程序在 Xvfb 虚拟屏幕中启动，未触碰前台桌面，
使用一次性 `HOME`/`XDG_*`/`MOTTY_DATA_DIR`。合并提交 `3bb9a0ac`
（upstream/main `6928c66e..2cef2332` 共 20 提交，零冲突），Viva 引脚
`59d14dee` 与上游一致，无需改动。

| 文件 | 状态 |
| --- | --- |
| [01-launch-hosts-page-1440x900.png](01-launch-hosts-page-1440x900.png) | 主窗口 1440x900 启动成功：左侧导航含「数据库」入口（设置上方），主机页含「数据库 0」分组与空态「还没有数据库连接」，主区域为「添加你的主机」引导页；合并 20 提交后数据库入口与空分组渲染正常 |

## Verification

- Motty revision：`3bb9a0ac91c07b82b2e0b590ceb568790673d072`；Viva revision：
  `59d14dee82c28256de3196435203a30e0841ba5d`（tests.yml 与 test-deb.yml 同值）。
- deb：`motty 0.5.0~test.20261222T132103Z.3bb9a0ac91c0`，安装到 `/usr/bin/motty`。
  CI `Test deb` run [51067901630](https://github.com/testerxydw/motty/actions/runs/51067901630)
  success；`BUILD-INFO.txt` 的 motty/viva revision 与推送一致、`motty_dirty=false`；
  `SHA256SUMS` 核验通过，deb SHA256
  `3f802b4bf136a959071d42017639a9c15d7a6bb279beff4240b9d77984270606`。
- 屏幕：Xvfb 自动分配 `:99`，1440x900x24，`VIVA_SOFTWARE_RENDERING=1`（CPU 光栅）。
- 命令：`xvfb-run -a -s "-screen 0 1440x900x24 -nolisten tcp" sh -c '...'` 中导出一次性
  `HOME`/`XDG_CONFIG_HOME`/`XDG_DATA_HOME`/`XDG_CACHE_HOME`/`MOTTY_DATA_DIR`
  （`build/virtual-home-2cef2332/`）后启动 `/usr/bin/motty`，12 秒后只读查询
  `xwininfo -root -tree` 并用 `import -window root` 截图，随后终止该测试进程。
- 窗口：`0x200000 "Motty" 1400x900+0+0`；启动日志 `motty: started`，无 error/panic。
- 本地放行层：`gofmt -l`、`git diff --check`、`go vet ./internal/workbench ./cmd/motty`、
  `go test ./internal/workbench -run TestDatabase -count=1` 全绿；数据库去耦合自检无输出。
- CI 巡检：`tests.yml` 仅在 `main` push / PR 触发，本次分支 push 无对应 `Go tests` run。
- 观察：仅启动冒烟，未连接真实主机或数据库；未覆盖 Vulkan/硬件 GPU 渲染、前台真机。
  按 AGENTS.md「后台虚拟屏幕验证」纪律，未用 `xdotool`/CDP 向虚拟屏幕发送桌面输入，
  侧栏数据库分组交互、右键菜单、scope 过滤与「+」新建连接弹框的交互证据见
  `artifacts/headless/` 与数据库验收批次。
