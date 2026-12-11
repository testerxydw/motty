# 查询结果页单元格预览 · 设计与实现

> 编号：006-database-browser / query-result-preview
> 状态：已实现
> 日期：2026-12-06

## 1. 背景

数据页（MySQL 表浏览）已有「点击单元格 → 下方单元格检查器预览完整值」，查询页（SQL 结果）此前也有共享的
`declareBrowserCellInspector` 面板与全局 `pointer()` 定位，但**动作行没有检查器开关**，用户一旦关闭面板就无法
再打开，只能重跑查询——这是「查询结果也支持点击预览」的体验断点。

## 2. 设计

- 复用既有机制，不新增组件：
  - `pointer()` 已对 `databaseBrowserData` 与 `databaseBrowserSQL` 两页按命中单元格设置 `previewRow/previewColumn`
    并取消 `inspectorHidden`，无需改。
  - 查询结果与数据页共用 `declareBrowserCellInspector`（列/行/长度 + 值 + 复制/编辑），无需改。
- 唯一缺口：查询页动作行缺 `hitDatabaseWindowInspectorToggle` 入口。
  - 在 `declareBrowserQueryActions` 中，结果列非空时渲染「显示或隐藏单元格检查器」按钮，复用数据页同款 hit 与文案
    `m.ToggleInspector`，位于结果动作组之后、导出组之前。

## 3. 行为

| 入口 | 行为 |
| --- | --- |
| 点击结果单元格 | 检查器展开，显示该单元格完整值（数据页/查询页一致） |
| 双击结果单元格 | 可编辑时打开行编辑器（沿用既有） |
| 动作行「显示或隐藏单元格检查器」 | 手动切换检查器；关闭后可从工具栏重开 |

## 4. 实现

文件：`internal/workbench/database_browser_page.go`（`declareBrowserQueryActions`）
测试：`internal/workbench/database_usability_test.go` · `TestDatabaseQueryResultCellClickShowsInspector`
（headless 真机代码路径：点单元格→检查器展开且预览行列正确；关闭后工具栏开关可重开；不依赖复选框 `lead` 偏移列号）

## 5. 验证

- `gofmt -l` 无输出、`go vet ./internal/workbench` 通过
- `go test ./internal/workbench -run TestDatabase -count=1`：ok
- 实机（CI deb + Xvfb + 本地 MySQL 只读）：见 `artifacts/headless/database-usability-batch5-verify/`

## 6. 实机验证（2026-12-06）

CI run `47601103954`，deb `motty_0.4.63~test.20261206T030127Z.3b650d821dd5_amd64.deb`，
`sha256sum -c SHA256SUMS` 通过（revision `3b650d82`，viva `8d1a895`）。Xvfb `:120` + 本地 MySQL 只读：

- 查询页执行 `SELECT ... FROM tgfsom.tgfsom_alarms LIMIT 20` → 10 行；工具栏出现「显示或隐藏单元格检查器」
- 点结果第 1 行 alarm_id 单元格 → 下方检查器显示「列: alarm_id · 第 1 行 · 长度: 6」，值 A10014

截图：`artifacts/headless/database-usability-batch5-verify/09-query-result-preview-1440x900.png`（顶部页签条已打码）。
