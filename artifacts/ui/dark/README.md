# 数据库标签恢复与筛选结果单元格预览：CI 构建产物在隔离虚拟屏幕的验证

Issue/PR：关闭窗口后数据库标签丢失、筛选结果点单元格看不到预览（`fix/database-tabs-schema`）。
Captured：2026-12-08。

CI 构建并校验的 deb 解包出的程序在隔离 Xvfb 虚拟屏幕中运行，未触碰前台桌面
（`DISPLAY=:0`），使用真实配置的**副本**（`MOTTY_DATA_DIR=/tmp/mtest/data*`），
真实 MySQL `tgfsom` 库。

| 文件 | 状态 |
| --- | --- |
| [01-restored-database-tab-connected.png](01-restored-database-tab-connected.png) | 关窗再启动后：数据库标签回到标签栏，页头「已连接」，数据页直接显示 `tgfsom.my_sequence` 行，无需点「重新连接」 |
| [02-filtered-result-panel-open.png](02-filtered-result-panel-open.png) | 应用列条件筛选（`next_not_cached_value IS NOT NULL`）后：chip 留在工具栏，筛选面板仍占着表格下方，此时没有检查器 |
| [03-filtered-result-cell-preview.png](03-filtered-result-cell-preview.png) | 同一状态下点数据单元格 `maximum_value`：面板收起、底部让给检查器，直接显示 `第1行 · 长度 10 · 1000000000`；筛选 chip 仍在，点工具栏「筛选」可继续调条件 |

## Verification

### 01（关窗恢复）

- Motty revision：`3d154ee1c3bd`（`db: keep open tabs in the state a closing window writes`）；Viva revision：`793a9387`（CI pin）。
- CI 运行：`Test deb` / run `48045822633`，结论 success。
- deb：`motty_0.4.68~test.20261208T110301Z.3d154ee1c3bd_amd64.deb`，`SHA256SUMS` 校验通过，`motty_dirty=false`。
- 屏幕：Xvfb `:99`，1920x1080x24；窗口 1658x912，CPU 光栅（Vulkan 只有软件设备）。
- 步骤：复制 `~/.config/motty/config.db`（含 `database_open_tabs`）到一次性数据目录 → 启动 → 窗口关闭请求（`xdotool windowclose`，等价于标题栏关闭按钮）→ 检查状态文件仍含 `database_open_tabs`/`database_active_tab` → 再次启动 → 截图。
- 修复前同一路径可复现：关闭后状态里 `database_open_tabs` 与 `database_active_tab` 两个键消失，重启不恢复任何数据库标签。

### 02/03（筛选结果单元格预览）

- Motty revision：`8d8d55ea0720`（`db: preview a filtered result cell without closing the panel first`）；Viva revision：`793a9387`（CI pin 未漂移）。
- CI 运行：`Test deb` / run `48050277918`，结论 success。
- deb：`motty_0.4.68~test.20261208T112953Z.8d8d55ea0720_amd64.deb`，`SHA256SUMS` 校验通过，`motty_dirty=false`。
- 步骤：同 01 的解包二进制在 Xvfb 启动 → 表头漏斗打开列条件 → 操作符选 `IS NOT NULL` → 应用（02）→ 点 `maximum_value` 单元格（03）。
- 修复前同一路径：面板不收起，点单元格后预览状态已更新却看不到，必须在底部面板点「关闭」才出现检查器。
- 回归测试：`internal/workbench/database_filter_preview_test.go`，回退 `pointer()` 的收起逻辑必失败。

## 脱敏

- 侧栏底部的主机地址已遮罩；未截取任何凭据。
