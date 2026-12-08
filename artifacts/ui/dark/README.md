# 数据库标签关窗后恢复：CI 构建产物在隔离虚拟屏幕的验证

Issue/PR：关闭窗口后数据库标签丢失（`fix/database-tabs-schema`，HEAD `3d154ee1`）。
Captured：2026-12-08。

CI 构建并校验的 deb 解包出的程序在隔离 Xvfb 虚拟屏幕中运行，未触碰前台桌面
（`DISPLAY=:0`），使用真实配置的**副本**（`MOTTY_DATA_DIR=/tmp/mtest/data`），
真实 MySQL 192.168.115.68:13306 `tgfsom` 库。

| 文件 | 状态 |
| --- | --- |
| [01-restored-database-tab-connected.png](01-restored-database-tab-connected.png) | 关窗再启动后：数据库标签回到标签栏，页头「已连接」，数据页直接显示 `tgfsom.my_sequence` 行，无需点「重新连接」 |

## Verification

- Motty revision：`3d154ee1c3bd`（`db: keep open tabs in the state a closing window writes`）；Viva revision：`793a9387`（CI pin）。
- CI 运行：`Test deb` / run `48045822633`，结论 success。
- deb：`motty_0.4.68~test.20261208T110301Z.3d154ee1c3bd_amd64.deb`，`SHA256SUMS` 校验通过，`motty_dirty=false`。
- 屏幕：Xvfb `:99`，1920x1080x24；窗口 1658x912，CPU 光栅（Vulkan 只有软件设备）。
- 步骤：复制 `~/.config/motty/config.db`（含 `database_open_tabs`）到一次性数据目录 → 启动 → 窗口关闭请求（`xdotool windowclose`，等价于标题栏关闭按钮）→ 检查状态文件仍含 `database_open_tabs`/`database_active_tab` → 再次启动 → 截图。
- 修复前同一路径可复现：关闭后状态里 `database_open_tabs` 与 `database_active_tab` 两个键消失，重启不恢复任何数据库标签。
- 脱敏：侧栏底部的主机地址已遮罩；未截取任何凭据。
