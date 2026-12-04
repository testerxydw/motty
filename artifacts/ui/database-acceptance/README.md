# 数据库功能验收：安装后真实程序在隔离虚拟屏幕

Issue/PR：数据库浏览器验收（`fix/database-tabs-schema`，HEAD `25792cba`）。
Captured：2026-12-03。

CI 构建并校验后安装的 deb 程序在 Xvfb 虚拟屏幕中启动，未触碰前台桌面
（`DISPLAY=:0`），使用一次性 `HOME`/`XDG_*`/`MOTTY_DATA_DIR`。

| 文件 | 状态 |
| --- | --- |
| [01-motty-launch-1440x900.png](01-motty-launch-1440x900.png) | 主窗口 1440x900 启动成功，左侧导航含「数据库」入口，主区域为空主机引导页 |

## Verification

- Motty revision：`25792cbae3f6`；Viva revision：`c2a8373`。
- deb：`motty 0.4.51~test.20261203T033640Z.25792cbae3f6`，`/usr/bin/motty`
  SHA256 `3e6852c227d43342024111af876999fee08498138a06fa93125120a7fb1d6b57`。
- 屏幕：Xvfb `:117`，1440x900x24，`VIVA_SOFTWARE_RENDERING=1`（CPU 光栅）。
- 命令：`xvfb-run -a -s "-screen 0 1440x900x24 -nolisten tcp" sh -c '...'` 中导出一次性
  `HOME`/`XDG_CONFIG_HOME`/`XDG_DATA_HOME`/`XDG_CACHE_HOME`/`MOTTY_DATA_DIR` 与
  `VIVA_SOFTWARE_RENDERING=1`，后台启动 `/usr/bin/motty`，8 秒后用 `xwininfo` 只读查询
  窗口树、`import -display "$DISPLAY" -window root` 截图，随后终止该测试进程。
- 窗口：`0x200000 "Motty" 1400x900+0+0`；启动日志 `motty: started`，无 error/panic。
- 限制：release 构建不含 headless 输入协议，按 AGENTS.md 也不得用 `xdotool`/CDP 发送
  桌面输入，因此本组只证明安装后程序在隔离屏幕可启动并渲染；数据库页面交互证据见
  `artifacts/headless/database-acceptance/` 与验收报告。
- 未覆盖：真实 MySQL/Redis 的图形界面点击路径、硬件 GPU、Vulkan、前台真机。
