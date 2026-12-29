# #4504 AI 目标列表工作区行悬浮显示完整说明

Issue: https://github.com/t8y2/motty/issues/4504
PR: https://github.com/t8y2/motty/pull/4512（已合并，merge commit `9a55c682`）
Captured: 2026-12-29。

验证对象：AI 助手「目标连接」下拉列表中，代表整个分屏标签页的工作区行
（“工作区名 · whole tab (2)”）在标签过长被省略号截断时，悬浮显示完整说明。
修复提交 `a21e8077`（fix(ai): show full workspace names in target list tooltips），
为工作区分组行补上与连接行一致的 `Hint`，并为脱离窗口补画每窗口自己的
`HoverTooltip`。

本批截图为 **headless 真实渲染**（`go test -tags vivahead`，Viva headless
line protocol 驱动真实 `state.Paint`），非 Xvfb 实机窗口；无应用窗口打开，
主机均为测试占位数据，无凭据入图。

| 文件 | 状态 |
| --- | --- |
| [01-assistant-panel-open-1400x900.png](01-assistant-panel-open-1400x900.png) | AI 助手面板打开，composer 就绪 |
| [02-target-list-open-1400x900.png](02-target-list-open-1400x900.png) | 点击目标选择器后列表展开：No connection 行、Production 分屏工作区行（`1:Production · whole tab (2)`）、两个连接行 |
| [03-workspace-row-hover-tooltip-1400x900.png](03-workspace-row-hover-tooltip-1400x900.png) | 指针悬浮工作区行：行下方弹出 tooltip 浮层（diff 区域 (997,630)-(1298,765)，283×135，含多行浅色文字），完整说明可读 |

## Verification

- Motty revision：`a21e8077bc0de535a8a4c91185c23e5da8965d9a`
  （`fix/ai-target-workspace-hint`，即已合并的 #4512 头，工作区干净）；
  Viva revision：`50b84aaff389d1cf88a6fb5026cc619cc677966e`（本地 main）。
- headless 渲染：`MOTTY_4504_SHOT_DIR=… go test -tags vivahead
  ./internal/workbench -run TestIssue4504TooltipScreenshot -count=1`
  （临时测试文件，验证后已删除，未入库）；Go 1.26.12，`GOCACHE`/`GOMODCACHE`
  走 `tools/go-guard.sh` 同级隔离目录。
- 测试构造：`panelState` 既有会话（Production，连接日志假连接）+ 第二个会话
  `addSessionWithoutTab` 绑定到 `deck.Split` 出的新 pane，构成 2 pane 分屏
  标签页；`hitAITarget` 点击展开列表，`view.Move` 到工作区行中心，`view.Frame`
  后 `Session.Screenshot` 写 PNG（scale=1，1400x900）。
- 逐图观察：02 图列表行完整渲染；03 图与 02 图逐像素差异仅在 tooltip 浮层
  （`PIL.ImageChops.difference` bbox (997,630)-(1298,765)），浮层内 828 个
  文字像素，说明悬浮提示确实绘制；行文字经 `Snapshot().Texts` 核对为
  `1:Production · whole tab (2)`，与 `Label`/`Hint` 期望一致。
- 未覆盖项（如实记录）：超长名称被省略号截断的场景在本批截图中未单独构造
  （测试名称长度未超过列表 320px 上限），截断时悬浮显示全名的行为由
  `TestAITargetWorkspaceRowHintKeepsFullLabel` 断言 `Hint` 与 `Label` 同值
  覆盖；脱离助手窗口（detached window）的悬浮截图未单独采集，其 tooltip
  绘制由 `panel_detached_window.go` 的每窗口 `HoverTooltip` 代码路径保证；
  Xvfb 实机窗口截图未采集（headless 截图已足够呈现列表与 tooltip 状态）。
  未验证平台：Windows/macOS。
