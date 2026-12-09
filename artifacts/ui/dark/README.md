# 数据库标签恢复与筛选结果单元格预览：CI 构建产物在隔离虚拟屏幕的验证

Issue/PR：关闭窗口后数据库标签丢失、筛选结果点单元格看不到预览（`fix/database-tabs-schema`）。
Captured：2026-12-08。

---

# 连接安全面板：CI 构建产物在隔离虚拟屏幕的验证

Issue/PR：每连接安全面板——生产保护/只读门禁、面板开关与危险方向确认（`fix/database-tabs-schema`，commit `d6574154fe15`）。
Captured：2026-12-09。

CI 构建并校验的 deb（`motty_0.4.69~test.20261209T073634Z.d6574154fe15_amd64.deb`）解包出的
程序在隔离 Xvfb `:99`（1600x1000x24）中运行，未触碰前台桌面。数据目录为真实配置的**脱敏副本**
（`MOTTY_DATA_DIR=/tmp/motty-security-panel/data-ui3`）：profile 改名 `DB-DEMO-*`、地址指向
本机一次性 MariaDB `127.0.0.1:13307`（`--skip-grant-tables`，demo 库 2 行数据），凭据记录清空。

| 文件 | 状态 |
| --- | --- |
| [01-security-panel-open-gates-off.png](01-security-panel-open-gates-off.png) | 页头盾牌打开「连接安全」面板：生产保护·关、只读·关、写入状态「可写入」（绿色） |
| [02-security-panel-production-on-locked.png](02-security-panel-production-on-locked.png) | 生产保护开关打开（开方向即时生效）：徽标变「生产保护·开」，写入状态「写入已锁定」，出现「临时解锁 5 分钟」按钮 |
| [03-security-panel-both-on-writes-locked.png](03-security-panel-both-on-writes-locked.png) | 双门禁开启：两开关绿色、徽标「生产保护·开」「只读·开」，底部出现「临时解锁 5 分钟」「恢复只读」 |
| [04-production-unlock-ack-dialog-disabled-confirm.png](04-production-unlock-ack-dialog-disabled-confirm.png) | 关方向（去保护）确认弹窗：「临时解锁生产库写入？」复选框未勾选时确认按钮禁用（灰红）——危险方向必须显式确认 |
| [05-gates-on-banner-badges-browser.png](05-gates-on-banner-badges-browser.png) | 面板外的主界面：页头红色徽标「生产保护」「只读模式」，生产横幅 + 「临时解锁 5 分钟」，工具栏出现「临时解锁写入」，数据浏览（读）不受限 |

## Verification

- Motty revision：`d6574154fe1549bed48d6a060e4da1d4822158de`（`feat(database): add per-connection security panel with catalog-row safety gates`）；Viva revision：`fd8310cc`（CI pin）。
- CI 运行：`Test deb` / run `48253394793`（push 到 `fix/database-tabs-schema`），结论 success；tag `db-v0.4.69.1` 复跑 run `48253922495`。
- deb：`motty_0.4.69~test.20261209T073634Z.d6574154fe15_amd64.deb`，`SHA256SUMS` 校验通过（`0c544746…06230`），`motty_dirty=false`，go1.26.11。
- 步骤：解包 deb 二进制（安装被沙箱 `no_new_privs` 阻止）→ 脱敏数据目录 + 本地 MariaDB → Xvfb 启动 → 点页头盾牌开面板（01）→ 开生产保护（02）→ 开只读（03）→ 关生产保护触发确认弹窗（04）→ 取消回主界面（05）。
- 关键行为与代码对应：开方向即时生效并持久化（`toggleSecurityProduction`/`toggleSecurityReadOnly`）；关方向弹确认、复选框门控确认按钮（`declareProductionDialog` + `securityAck`）；临时解锁 5 分钟到期/重连/关页自动锁定（`productionUntil`）。
- 回归测试：`internal/workbench/database_security_test.go` 12 项（写入拦截、解锁到期与标签隔离、持久化、弹窗最小尺寸、目录行开关确认）本地与 CI 通过。
- 已知边界：连接未建立（`client == nil`）或执行中时盾牌点击静默无效（`openSecurityPanel` 早退），面板仅在连接成功后可用。

## 脱敏

- 顶部标签栏（含真实环境标签名）与侧栏底部地址区域已涂黑；测试数据指向 `127.0.0.1` 一次性 MariaDB，未截取任何凭据。

---

（以下为 2026-12-08 的标签恢复/单元格预览验证记录）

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
