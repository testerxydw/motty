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

---

# 生产保护 / 只读重设计：CI 构建产物在隔离虚拟屏幕的验证

Issue/PR：重设计数据库连接安全状态、安全面板与双门禁两步解锁（`fix/database-tabs-schema`，commit `5f67463a08c8`）。
Captured：2026-12-11。

CI 构建并校验的 deb（`motty_0.4.73~test.20261211T121845Z.5f67463a08c8_amd64.deb`）安装到
`/usr/bin/motty`，在隔离 Xvfb `:115`（1600x1000x24）运行。数据目录为脱敏副本
（`MOTTY_DATA_DIR=/tmp/motty-security-redesign/data`），数据库指向本机一次性 MariaDB
`127.0.0.1:13307`（`--skip-grant-tables`，`demo` 库 2 行数据），凭据记录清空。

| 文件 | 状态 |
| --- | --- |
| [01-security-status-locked-1600x1000.png](01-security-status-locked-1600x1000.png) | 双门禁开启：状态条为「当前写入 / 写入已锁定」，原因“只读与生产保护同时开启，写入被双重拦截”，主操作为“申请临时写入（两步确认）”。 |
| [02-apply-step1-readonly-1600x1000.png](02-apply-step1-readonly-1600x1000.png) | 两步申请第 1 步：临时允许只读连接写入 5 分钟；未勾选时确认禁用并显示“勾选后可继续”。 |
| [03-apply-step2-production-1600x1000.png](03-apply-step2-production-1600x1000.png) | 第 2 步：临时允许生产库写入 5 分钟；背景状态已变为生产未临时解锁，说明第 1 步已生效。 |
| [04-temporary-write-unlocked-1600x1000.png](04-temporary-write-unlocked-1600x1000.png) | 两步完成后状态条显示“生产库已临时解锁 · N 秒后自动锁定”，绿色 badge + “可写入 · 每次仍需确认”。 |
| [05-security-panel-unlocked-1600x1000.png](05-security-panel-unlocked-1600x1000.png) | 点生产徽章打开“连接安全”：当前写入卡片置顶，持久设置与临时授权分区，生产/只读分别显示剩余秒数。 |

## Verification

- Motty revision：`5f67463a08c8c47b2adad4be1ba7b668dc9e6d27`；Viva revision：`100a0037b153ecc0f7bc6cab1434f6a4ba5fb57c`（CI pin）。
- CI 运行：`Test deb` / run `48781122983`，结论 success；deb `SHA256SUMS` 校验通过，`motty_dirty=false`。
- 步骤：启动已安装 deb → 状态条“申请临时写入” → 第 1 步勾选并解锁只读 → 第 2 步勾选并解锁生产 → 检查解锁状态 → 点生产徽章打开安全面板 → “立即锁定全部”恢复双门禁。
- 关键观察：页签徽章不再只写“PROD”，而是本地化“生产保护 / 只读模式”；只读开启不再用绿色；状态条、徽章、面板同源；未见“写入已锁定 + 可写入”矛盾；两项临时授权分别按秒刷新；未执行真实写入或终止会话。
- 本地回归：`go vet ./internal/workbench ./internal/i18n` 通过；定向 `go test ./internal/workbench ./internal/ai/gate ./internal/ai/mcp ./internal/ai/cli -run '...'` 通过。全量 `go test ./internal/workbench -count=1` 的分配计数、主机分组、RDP 超时失败已在未修改基线复现，与本改动无关。

## 脱敏

- 顶部非演示会话标签已遮罩；未截取任何凭据，数据库地址仅为本机测试实例。
