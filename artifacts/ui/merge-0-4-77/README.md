# 上游 v0.4.77 合并后的安装冒烟验收

Captured：2026-12-14。

CI 构建并校验后安装的 deb 程序在 Xvfb 虚拟屏幕中启动，未触碰前台桌面，
使用一次性 `HOME`/`XDG_*`/`MOTTY_DATA_DIR`。

| 文件 | 状态 |
| --- | --- |
| [01-launch-1440x900.png](01-launch-1440x900.png) | 主窗口 1400x900 启动成功：合并后的侧栏含「数据库」入口与数据库主机分组（空态「还没有数据库连接」），顶部工具栏与新建主机引导正常渲染 |

## Verification

- Motty revision：`e9226cb6cfa2`（合并提交 `0ae5d23e` + CI pin 修正）；Viva revision：`2ea69403`。
- deb：`motty 0.4.77~test.20261214T074039Z.e9226cb6cfa2`（CI run
  [49237204550](https://github.com/testerxydw/motty/actions/runs/49237204550)，
  `SHA256SUMS` 校验通过，`BUILD-INFO.txt` 的 motty/viva revision 与推送一致）。
- 屏幕：Xvfb 自动分配，1440x900x24，`VIVA_SOFTWARE_RENDERING=1`（CPU 光栅）。
- 命令：`xvfb-run -a -s "-screen 0 1440x900x24 -nolisten tcp" sh -c '...'` 中导出一次性
  `HOME`/`XDG_CONFIG_HOME`/`XDG_DATA_HOME`/`XDG_CACHE_HOME`/`MOTTY_DATA_DIR` 后
  启动 `/usr/bin/motty`，12 秒后 `xwininfo` 确认窗口并以 `import` 截根窗口。
- 观察窗口：仅启动冒烟，未连接真实主机或数据库；未覆盖 Vulkan/硬件 GPU 渲染。
- 本地测试遗留：`TestEverySavedStateFieldIsSharedOrKeptOnThisDevice` 在合并前
  （`f8a3fb13`）同样失败（`hidden_host_fields` 同时登记于本机与共享两类），
  属 fork 遗留缺陷，不在本次合并范围。
