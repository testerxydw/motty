# #4383 工作区标签双击复制的 CI deb 安装冒烟与 UI 验收

Captured：2026-12-28。

CI 构建并校验后的 deb **解包产物**（非本地编译、未安装进系统）在 Xvfb 虚拟屏幕中启动，
未触碰前台桌面，使用一次性 `HOME`/`MOTTY_DATA_DIR`（`/tmp/opencode/motty4383/`）。
验证对象为 issue #4383「工作区内标签支持双击复制（复用 设置→通用→双击标签页 设置）」
的实现提交 `4d528c3b`（feat(workbench): let a workspace tab answer the double click，
分支 `fix/database-tabs-schema`，随 `f2b274af`/`ef608941` 一同构建）：

- 双击 tabbed 工作区标签条上的标签 / 最大化 pane 顶部的 focus 标签：按设置复制会话到
  **同一工作区**内源 pane 旁的新 pane（或重命名/关闭/无动作）；
- terminal 复制借源连接（`pendingSplitFrom`），复制后保留目录；
- 最大化 pane 复制后恢复标签条显示两个标签。

| 文件 | 状态 |
| --- | --- |
| [01-launch-local-shell-1400x900.png](01-launch-local-shell-1400x900.png) | deb 解包产物启动成功：窗口 2097152 “Motty” 1400x900，本地 shell 会话就绪 |
| [02-ls-in-local-terminal-1400x900.png](02-ls-in-local-terminal-1400x900.png) | 终端可用：键入 `ls` 输出目录列表（标题 “ls - Motty”） |
| [03-pane-infobar-menu-open-1400x900.png](03-pane-infobar-menu-open-1400x900.png) | 右键 pane 信息条 (690,232) 弹出上下文菜单（分屏等项） |
| [04-split-into-two-panes-1400x900.png](04-split-into-two-panes-1400x900.png) | 菜单分屏后同一工作区出现两个 `tcotes:22` pane（分屏机制工作正常） |
| [05-ctrl-t-new-terminal-tab-1400x900.png](05-ctrl-t-new-terminal-tab-1400x900.png) | Ctrl+T 新建本地终端 tab 成功（窗口栏多出标签） |
| [06-windowbar-plus-clicked-1400x900.png](06-windowbar-plus-clicked-1400x900.png) | 窗口栏 “+” 按钮点击后新开终端 tab（“+” 开新终端 tab 而非连接选择器，为现状行为记录） |
| [07-command-palette-open-1400x900.png](07-command-palette-open-1400x900.png) | Ctrl+Shift+P 命令面板打开：深色对话框（414..984），输入行 + 白色选中行 |
| [08-command-palette-scrolled-1400x900.png](08-command-palette-scrolled-1400x900.png) | 面板内 Down 键后列表滚动，选中行移动 |
| [09-session-state-check-1400x900.png](09-session-state-check-1400x900.png) | 会话状态检查点：终端内容与 04 一致（应用未因合成输入失联） |
| [10-app-alive-check-1400x900.png](10-app-alive-check-1400x900.png) | 收尾存活检查：窗口仍正常渲染 |

## Verification

- 功能验证主力：`internal/workbench/pane_tab_double_click_test.go` 6 个测试
  （TestPaneTabDoubleClickCopy / Choices / SinglePaneWorkspace / GuardedPaths、
  TestMaximizedFocusTabDoubleClick、TestCopySessionToPaneKeepsDirectory），
  本地与上游 PR CI 均通过；本批 UI 记录为 deb 产物冒烟 + 交互路径确认。
- Motty revision：`ef60894167ca02503e18a22ff1950eee5d67a6aa`
  （`fix/database-tabs-schema` 头，含 #4383 主体 `4d528c3b`，`motty_dirty=false`）；
  Viva revision：`e70e5fefeab3f651e0bcaedfaaa441556314c7e2`（BUILD-INFO 与
  test-deb.yml 钉子同值）；go1.26.12。
- CI 运行：Test deb run [`52301185401`](https://github.com/testerxydw/motty/actions/runs/52301185401)
  （fork testerxydw/motty，push `ef608941`），结论 success；
  artifact `motty-test-deb` 下载至 `/tmp/opencode/dl4383/20261228T130647Z-ef60894167ca/`。
- deb：`motty_0.5.15~test.20261228T130647Z.ef60894167ca_amd64.deb`，
  SHA256 `be4e7c9cefe61fd580aaa3689f98316172a7749e9b6975b75eed3522029825a3`
  （与 `SHA256SUMS` 一致）；`BUILD-INFO.txt` 确认 revision/viva/go 版本如上；
  解包至 `/tmp/opencode/motty4383/pkg`，运行 `pkg/usr/bin/motty`。
- 屏幕：Xvfb（`:100`，`xvfb-run -a`），1400x900x24，`VIVA_SOFTWARE_RENDERING=1`
  （CPU 光栅，非 Vulkan/硬件 GPU）；`XAUTHORITY` 取 `xvfb-run` 分配的
  `/tmp/xvfb-run.*/Xauthority`。
- 命令：一次性 `HOME`/`MOTTY_DATA_DIR` 后启动解包产物，`xdotool mousemove … click /
  key` 向窗口 2097152 输入，`import -window root` 截图；截图由会话模型直接读图确认
  状态（dark 主题、菜单、命令面板），个别深色小字辅以 tesseract OCR。
- 已确认交互路径：启动 → 本地 shell → `ls` → 右键 pane 信息条菜单 → 分屏成两 pane →
  Ctrl+T 新终端 tab → 窗口栏 “+” → Ctrl+Shift+P 命令面板及列表滚动。
- 未覆盖项（如实记录）：**双击复制动作本身未在虚拟屏幕中走完 UI 级操作**——
  默认临时工作区不显示 workspace header（`workspaceManaged` 需要
  `managedWorkspaceLayouts[id]`），未能切到 tabbed 工作区布局；且合成带修饰键的
  chord（如 Ctrl+Shift+D）在该环境下会卡住修饰键导致应用失联（需杀进程重启，
  见验证过程记录）。该行为以 6 个单元测试（含双击命中、设置分支、最大化 focus 标签、
  复制保留目录）与上游 PR CI（run 52324237616）为准。
- 关闭路径：验收结束后 `pkill` 仅清理本次 motty 与 Xvfb `:100` 进程，确认无残留，
  未触碰用户原有 motty/桌面。

## 脱敏

- 一次性空配置数据目录；截图中仅出现本地 shell 与占位主机名 `tcotes:22`
  （应用默认示例），无密码、令牌、私钥、真实主机名、IP 或个人信息入图。
