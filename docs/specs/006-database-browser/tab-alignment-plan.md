# 数据库标签页对齐计划（上游解耦落地策略）

> 状态：已实施（2026-12-21），本地第 1–3 层验证通过。
> 输入：`tab_drag.go`、`tab_hover.go`、`tab_menu.go`、`tab_strip.go`、`window_tabs.go`、`tab_close.go`、`context_menu_rows.go`、`vertical_tabs.go`、`paint.go`、`workbench.go`、`database_tabs.go`、`database_hits.go`、`database_paint_tabs.go`、`AGENTS.md`。
> 证据口径：行号来自本文写作时的仓库状态，仅用于定位；实施时以 `git merge-base HEAD upstream/main` 后的实际行号为准，函数名为准。
> 约束：本仓库是带数据库分支的 fork，数据库是本地扩展。所有设计以「合上游冲突面最小」为第一优先级（`AGENTS.md`「上游去耦合与合并纪律」）。

---

## 1. 目标与范围

### 1.1 目标

让数据库标签（`windowTabDatabase` 段）与 SSH/工作区标签在**通用标签行为**上对齐：

1. 修复两个现状断链（`windowTabFromHit` 缺数据库映射导致悬停延迟切换失效、溢出选择器当前标签不高亮）。
2. 数据库标签可在标题栏内拖动排序（仅数据库段内）。
3. 数据库标签右键菜单（最小集：重新连接、关闭标签页、关闭其他数据库标签页、关闭右侧数据库标签页）。
4. 双击行为跟随 `tabDoubleClick` 设置；Hint 走 `tabHintAllowed` 空格子守卫。

已天然对齐、不重复设计：数字快捷键与编号（`windowTabIndex`/`entry.number`）、中键关闭（`tab_close.go` 已有 `databaseTabList` 分支）、键盘 Tab 漫游、滚轮/箭头滚动、溢出选择器条目列举。

### 1.2 范围外（含后续触发条件）

| 项 | 结论 | 触发条件 |
|---|---|---|
| 拖出成独立窗口 / 停靠分屏 | P2，不排期 | 独立切片，需先验证非 embedded 窗口的指针/键盘/焦点闭环与持久化语义 |
| 垂直标签模式下顶栏拖动 | P2，不排期 | 需给 `horizontalTabSlot` 做按条带几何的纯函数版本（见 §3.6） |
| 标签内联重命名（F2 / 菜单项） | P3，不排期 | 需要自定义标题持久化结构（`DatabaseOpenTabs` 当前是 `[]string`，结构变更需升 epoch），收益不抵兼容成本 |
| 标签颜色、锁定、复制密码/主机、定位主机、保存工作区、桌面控制 | 不做 | 语义不适用：颜色由 profile 徽标自带；写保护是数据库独立的安全概念；其余依赖主机/终端会话 |
| 跨 kind 排序（工作区↔数据库↔文档） | 不做 | `windowTabAt` 固定段序是上游布局模型，跨段会破坏共享槽位计算与设置锚点语义 |

---

## 2. 上游解耦落地策略（核心）

### 2.1 判定先行：A / B / C 归属

按 `AGENTS.md` 判定表执行：**离开上游还能活的逻辑进独立文件（A）；上游分支里必须"问一句数据库"才允许碰共享文件（B，一处 ≤ 一个 `case` 或一行调用）；共享结构体加字段 / 共享文件出现 `state.database.` 或数据库文案属 C，禁止。**

本次所有新状态、交互、绘制、菜单、文案均属 A；共享文件只留下表列出的 B 类调用点。

### 2.2 优先挂白名单入口，而不是改上游实现体

关键策略：**数据库标签的指针、绘制叠加、取消、菜单打开，全部从调用方（白名单文件）串入，不修改 `tab_drag.go` 的拖动实现体。** 已核实的可选挂点：

| 上游能力 | 上游调用点 | 是否白名单 | 数据库接入方式 |
|---|---|---|---|
| 拖动指针处理 | `workbench.go:3919` 调用 `tabDragPointer(event)` | 是 | 在该调用**前**加一行 `databaseTabDragPointer(event)` 分发；数据库拖动命中即返回，不再进入上游拖动 |
| 拖动叠加绘制（ghost / 缩进线） | `paint.go:1137` 调用 `declareTabDragOverlays()` | 是 | 紧随其后一行 `declareDatabaseTabDragOverlays()`，数据库自绘 |
| 拖动取消（对话框/菜单打开时） | `paint.go:256` 调用 `reconcileDragHosts()` | 是 | 该处旁一行 `databaseTabDragReconcile()`，由数据库文件内判断 `modal`/菜单/焦点变化 |
| 标签右键菜单打开 | `vertical_tabs.go:768` 在 `paintWorkspaceTabParts` 的标签循环里调用 `openTabMenuOn` | 是 | 同循环加一行 `openDatabaseTabMenuOn(canvas, tab.id, tab.closeID)`；数据库文件内用 `tab.id.Scope() == databaseTabList` 判定是否数据库标签，非数据库命中零开销返回 |
| 右键菜单声明 | `paint.go` 中 `declareTabMenu()` 的调用点 | 是 | 旁加一行 `declareDatabaseTabMenu()` |
| 选中/激活状态读取 | `window_tabs.go` / `vertical_tabs.go` 已只调用 `database_tabs.go` 暴露的函数 | 是 | 不新增共享访问 |
| 菜单打开期间的全局互斥 | `tab_drag.go:816` `popupMenuOpen()` | **否** | 见 §2.3，必须增补一个白名单外的单行调用 |

结论：**拖动主体与绘制不需要改 `tab_drag.go` 任何实现逻辑**；唯二无法绕开的非白名单共享文件见下节。

### 2.3 非白名单共享文件：仅 2 处，登记后增补白名单

`tab_drag.go` 与 `tab_hover.go` 不在现行白名单内。经核查，它们各只有一处**无法从白名单入口绕过**的最小分歧点：

| # | 文件 | 位置 | 改动形态（精确一行） | 为什么绕不开 | 增补白名单条目 |
|---|---|---|---|---|---|
| N1 | `tab_hover.go` | `windowTabFromHit`（`tab_hover.go:34`） | 在 `switch` 后加一行：`if tab, ok := databaseTabWindowTabFromHit(id); ok { return tab }` | 悬停延迟切换（`trackTabSwitch`）与溢出选择器 `Chosen` 都消费该映射；调用方全在共享逻辑深处 | `tab_hover.go`（仅 `windowTabFromHit` 一处调用） |
| N2 | `tab_drag.go` | `popupMenuOpen`（`tab_drag.go:816`） | `return` 表达式追加 `|| state.databaseTabMenuOpen()` | `dialogOrMenuOpen` → 拖动让位、`tabHoverAllowed`、弹层互斥都汇于该谓词，从别处无法覆盖全部判定 | `tab_drag.go`（仅 `popupMenuOpen` 一处调用） |

> 这两条是**白名单增补提案**，实施 S0 前需用户确认写入 `AGENTS.md`（白名单固定列表 + 两行条目）。若不同意增补，替代方案是放弃悬停切换/选择器高亮修复（N1）并接受右键菜单打开期间悬停切换与拖动判定不完全互斥（N2），不推荐。

**明确不改的非白名单共享文件及理由**：

| 文件/位置 | 现象 | 决策 |
|---|---|---|
| `tab_close.go:139` 中键关闭被 `state.tabMenu.open` 阻断 | 数据库菜单打开时中键关闭未被阻断 | 从 `workbench.go` 的指针分发处用 `state.databaseTabMenuOpen()` 门控 `tabMiddlePointer` 调用（白名单），不改 `tab_close.go` |
| `vertical_tabs.go:330,422`、`window_bar_scrollbar.go:250` 的 `tabMenu.open` 判定 | 数据库菜单打开时滚动条悬停显隐可能残留 | 属视觉边角；S3 验收时在 headless 测试确认实际表现，若确有可见残留再登记 N3 单行增补，否则记录为已知差异不碰 |
| `tab_menu.go` 的 `openTabMenuOn`（workspace 专用签名） | 不复用 | 数据库菜单自有 `openDatabaseTabMenuOn` 与 `databaseTabMenu` 状态，不往 `tabMenu` 加字段 |
| `i18n/i18n.go` 及共享语言表 | 新文案 | 全部落 `internal/i18n/database.go` 的 `DatabaseMessages` 及同文件三语表，共享文件零触碰 |

### 2.4 适配点总登记表

实施时任何共享文件改动必须落在本表内；新增表外接触先在本文登记并复核归属。

| 切片 | 文件 | 挂点 | 形态 | 白名单 |
|---|---|---|---|---|
| S0 | `tab_hover.go` | `windowTabFromHit` | 1 行调用 `databaseTabWindowTabFromHit` | 增补 N1 |
| S0/S2 | `workbench.go` | 指针分发（`tabDragPointer` 调用点前） | 1 行 `databaseTabDragPointer(event)` | 现有 |
| S2 | `paint.go` | `declareTabDragOverlays()` 旁 | 1 行 `declareDatabaseTabDragOverlays()` | 现有 |
| S2 | `paint.go` | `reconcileDragHosts()` 旁 | 1 行 `databaseTabDragReconcile()` | 现有 |
| S2 | `workbench.go` | 键盘 Escape 分发（取消拖动处） | 1 行 `databaseTabDragKey(event)` | 现有 |
| S3 | `vertical_tabs.go` | `paintWorkspaceTabParts` 标签循环（`openTabMenuOn` 旁） | 1 行 `openDatabaseTabMenuOn(canvas, tab.id, tab.closeID)` | 现有 |
| S3 | `paint.go` | `declareTabMenu()` 调用点旁 | 1 行 `declareDatabaseTabMenu()` | 现有 |
| S3 | `tab_drag.go` | `popupMenuOpen` | `|| state.databaseTabMenuOpen()` | 增补 N2 |
| S3 | `workbench.go` | 中键关闭分发 | `state.databaseTabMenuOpen()` 一处门控 | 现有 |
| S4 | `database_paint_tabs.go` | Hint 守卫 `tabHintAllowed` | 仅数据库文件内，无共享改动 | — |

共享文件内出现的标识符只能是 `database*` 前缀的函数/判定（B 类），不得出现 `state.database.`、`messages.Database`、数据库文案或布局常量（C 类）。

### 2.5 状态与结构体隔离

- 共享结构体零数据库字段：不向 `tabDrag`、`barTab`、`tabMenu`、`windowTab` 追加字段。数据库拖动状态 `databaseTabDrag`、菜单状态 `databaseTabMenu` 定义在数据库文件并挂在现有 `databaseState` 下（`State` 已有该字段，`workbench.go` 无需新增字段）。
- 不复用 `settings`/`documentTab` 字段承载数据库状态（借用共享字段同属禁止项）。
- 不新增共享 `iota`；菜单命中 ID 用独立 `tree.Feature("database-tab-menu")` 定义在 `database_hits.go`，按钮的选中/关闭回调全部由数据库文件的 `chooseDatabaseTabMenu` 承接，不进入上游 ID 集合，不触碰 `chrome_test.go` 归属。

### 2.6 持久化与兼容

- 排序真相源是 `databaseState.windows` 切片顺序：`snapshotDatabaseTabs` 按切片序写出，恢复按序追加，`moveDatabaseTab` 只移动切片元素并 `save()`。**无 schema 字段、无 epoch 变更（保持 30）。**
- 不新增配置 key；不改 `database_persist.go` 的写出/校验逻辑。

### 2.7 合并冲突预检与提交自检

每切片合入前执行：

```sh
grep -n 'state\.database\.\|messages\.Database' internal/workbench/hosts_panel.go internal/workbench/tab_hover.go internal/workbench/tab_drag.go internal/workbench/paint.go internal/workbench/workbench.go
gofmt -l internal/workbench internal/i18n
tools/go-guard.sh go vet ./internal/workbench
git diff --name-only "$(git merge-base HEAD upstream/main)" HEAD -- internal/workbench | grep -v 'database'
```

- 前两条应无输出（`paint.go`/`workbench.go` 仅允许函数调用）。
- 最后一条只应列出 §2.4 登记表中的共享文件；出现表外文件即返工。
- 合并上游前先 `git merge-base HEAD upstream/main` 复核挂点是否被上游移动/重命名；单行调用点冲突按"保留上游 + 重插调用"处理。

---

## 3. 设计摘要（实现逻辑）

### 3.1 映射修复（S0）

`databaseTabWindowTabFromHit(id gfx.ID) (windowTab, bool)` 定义于 `database_tabs.go`：`id.Scope() == databaseTabList` 时返回 `windowTab{kind: windowTabDatabase, id: uint32(item(id))}`。一处修复同时恢复悬停延迟切换与溢出选择器高亮。

### 3.2 排序原语（S1）

- `moveDatabaseTab(id uint32, target int)`：在可见内嵌窗口序列中拔出 `id` 项并插入 `target`（目标下标按"段内计数"解析），`save()`，`rebuildTabOptions()`。
- 顺序语义只影响 `state.database.windows` 中可见内嵌窗口的相对次序；非内嵌/已关闭窗口原位不动。
- 设置标签锚定某数据库标签之后时随锚点移动，与锚定工作区标签的既有语义一致，不特殊处理。

### 3.3 拖动交互（S2）

- 状态：`databaseState.tabDrag`，字段：`pressed`、`dragging`、`windowID`、起点 `gfx.Point`、落点槽、缩进线矩形。起拖阈值复用共享 `tabDragThreshold`。
- `databaseTabDragPointer(event)`：
  - 仅处理主键、`event.Target.Scope() == databaseTabList`、`state.modal == modalNone`、无其他菜单打开，且 `state.tabOrientation != tabsVertical`（见 §3.6）。
  - `PointerDown`：记录起点与窗口 id；`ClickCount == 2` 走 §3.5 双击逻辑并消费。
  - `PointerMove`：过阈值进入拖动，用 `windowBarStrip()` 所在条带几何计算槽位并更新 `databaseTabDropAt`。
  - `PointerUp`：落点在数据库段内则 `moveDatabaseTab`；段外取消。
  - `Escape`：取消（`databaseTabDragKey`）。
  - 指针处理期间若 `databaseTabMenuOpen()` / `state.modal != modalNone` / 其他弹出菜单打开：取消拖动。
- `databaseTabDropAt(at gfx.Point)`：遍历 `windowTabAt` 槽位，只接受数据库段 `[dbStart, dbEnd]` 内的间隙；`settings` 标签在计数中忽略（其锚点随所锚定标签移动）。给出插入下标与缩进线矩形（供 ghost 绘制与落点判定一致）。
- 绘制：`declareDatabaseTabDragOverlays()` 自绘 ghost（数据库徽标图标、profile 颜色底、标签标题）与缩进线；不调用也不修改上游 `drawTabDragGhost` 签名。
- 互斥：拖动期间数据库标签不触发悬停切换（`popupMenuOpen` 不含拖动，但 `tabHoverAllowed` 依赖的共享 `tabDrag.pressed` 为 false——故在 `databaseTabDragReconcile` 与指针处理内保证进入拖动前关闭 `state.tabHover`；S2 测试覆盖）。

### 3.4 右键菜单（S3）

- 状态：`databaseState.tabMenu = databaseTabMenu{open bool; windowID uint32; at gfx.Point}`。
- 打开：`openDatabaseTabMenuOn` 在绘制标签时通过 `canvas.PointerOn(tab)` / `canvas.PointerOn(closeButton)` 识别次键 `PointerDown`，校验 modal 与窗口存在后置位并 `canvas.Consume()`（模式同 `tab_menu.go:93`）。`tab.id` 的 item 即窗口 id。
- 声明：`declareDatabaseTabMenu` 每次先校验 `windowID` 仍在可见窗口集合，否则关闭；用 `declareRowsMenu`（`context_menu_rows.go:273`）+ `menuRows` + `components.ContextMenuItem`；每次菜单关闭/重绘后同步 `databaseTabMenuOpen`。
- 菜单项与禁用条件：
  1. 重新连接（文案复用 `messages.Database.Reconnect`；禁用条件与工具栏 Reconnect 按钮一致）
  2. 分隔线
  3. 关闭标签页（走现有 `requestCloseDatabaseTab` 路径）
  4. 关闭其他数据库标签页（仅数据库段，数量 < 2 禁用）
  5. 关闭右侧数据库标签页（仅数据库段内位于该标签之后的项，为空禁用）
- 新文案键（关闭其他/关闭右侧/关闭标签页如无现成复用）加入 `internal/i18n/database.go` 的 `DatabaseMessages` 及同文件三种语言表，键名与占位符三语一致。
- 菜单位置与键盘行为由 `declareRowsMenu` 现成组件保证；不处理颜色行（无此语义）。
- 菜单打开期间 `databaseTabKey` 不把键盘事件交给数据库窗口，避免 Escape 除关闭菜单外还触发窗口自身的关闭路径。

### 3.5 双击与 Hint（S4）

- 双击在 `databaseTabDragPointer` 的 `PointerDown` 里识别 `ClickCount == 2`：`tabDoubleClick == close` → 走关闭确认/关闭；`none` → 无动作；`duplicate` 类（终端复制/普通复制）在数据库无对应语义 → 无动作。消费事件避免双击后误触拖动。
- `database_paint_tabs.go` 的 `HitWith` 的 `Hint` 前加 `tabHintAllowed(id)` 守卫（与设置标签一致），避免 tooltip 空格子时与数字编号重叠；不加富文本 hint（保持最小）。

### 3.6 垂直模式边界

垂直标签模式下数据库标签仍渲染在顶栏（已有测试 `TestDatabaseTabRemainsReachableInVerticalTabs` 固定），而 `state.tabStrip` 指向侧栏竖排条带，槽位几何不成立。**P1 垂直模式下禁用起拖**（在 `databaseTabDragPointer` 入口以 `state.tabOrientation == tabsVertical` 返回），滚轮/箭头/中键/右键不受影响。P2 再抽出按条带几何的 `horizontalTabSlotIn(strip, ...)` 支持顶栏拖动。

---

## 4. 切片实施计划

依赖关系：S0 → S1 → S2；S3 依赖 S0、可与 S1/S2 并行（菜单与拖动共用互斥判定，建议 S2 后合入）；S4 最后收尾。

| 切片 | 内容 | 新建/修改文件 | 退出条件 |
|---|---|---|---|
| **S0** | 白名单增补确认（N1/N2 写入 `AGENTS.md`）；`databaseTabWindowTabFromHit` + `windowTabFromHit` 一行接入；修复悬停切换与选择器高亮 | A：`database_tabs.go`；B：`tab_hover.go`；文档：`AGENTS.md` | 悬停切换与选择器高亮 headless 测试通过；`git diff` 共享文件仅 1 行 |
| **S1** | 排序原语：`moveDatabaseTab`、段内下标解析、持久化顺序回读 | A：`database_tabs.go`、`database_persist` 相关测试文件 | 纯数据单测：左移/右移/首尾夹紧/保存恢复一致；无 UI 改动 |
| **S2** | 数据库标签拖动：状态、指针、槽位、ghost/缩进线、取消、垂直模式守卫、与悬停/菜单互斥 | A：`database_tab_drag.go`、`database_paint_tabs.go`；B：`workbench.go` 两处、`paint.go` 两处（均单行） | 拖动排序 headless 测试通过；工作区拖动不可落入数据库段；Escape 取消；垂直模式不响应 |
| **S3** | 右键菜单：打开/声明/选择、ID、三语文案、`popupMenuOpen` 单行接入、中键门控 | A：`database_tab_menu.go`、`database_hits.go`、`i18n/database.go`；B：`vertical_tabs.go` 1 行、`paint.go` 1 行、`tab_drag.go` 1 行（N2）、`workbench.go` 1 处门控 | 菜单项/禁用条件/关闭其他与右侧只影响数据库段/重连调用/窗口消失自动关闭 的 headless 测试通过 |
| **S4** | 双击分发、Hint 空格子守卫、全量回归测试与文档勾填 | A：`database_tab_drag.go`、`database_paint_tabs.go`、测试文件 | 双击与 Hint 测试通过；`go test ./...` 通过 |

每切片独立提交，提交信息写明切片号与触碰的共享文件清单；上一片未过退出条件不进入下一片。

---

## 5. 测试与验证计划

### 5.1 headless 测试清单（`TestDatabase*` 命名，沿用现有 headless 夹具）

| 切片 | 用例 |
|---|---|
| S0 | `windowTabFromHit` 数据库映射；悬停延迟跨到数据库标签触发切换；溢出选择器数据库标签高亮为当前 |
| S1 | `moveDatabaseTab` 前后移动、首尾夹紧、与设置标签锚点共存的顺序；`save()` 后恢复顺序一致；非内嵌/关闭窗口不受影响 |
| S2 | 按下-过阈值-移动-抬起完成排序；拖到段外取消；工作区拖动槽位仍夹紧在工作区前缀；Escape 取消；拖动中弹菜单/对话框取消；垂直模式下起拖不生效；设置锚点随移动标签移动 |
| S3 | 右键打开菜单位于指针处；各禁用条件；关闭其他/右侧只枚举数据库段；重连调用与禁用；菜单打开期间窗口关闭后菜单自动关闭；菜单打开期间中键关闭被阻断 |
| S4 | 双击 close/none/duplicate 退化；Hint 空格子守卫 |

### 5.2 验证层级与纪律

- 本地只跑第 1–3 层：`gofmt -l`、`git diff --check`、`tools/go-guard.sh go vet ./internal/workbench`、`tools/go-guard.sh go test ./internal/workbench -run 'TestDatabase' -count=1`、`tools/go-guard.sh go test ./... -count=1`。
- 禁止本地 `go build` / `make` / `tools/test-deb.sh`；界面验证经 CI 打包 deb 后在虚拟屏幕执行（`AGENTS.md` 相关章节）。
- 全部 Go 命令必须经 `tools/go-guard.sh`。
- 结果记录写明实际通过层级与命令；自动化通过不等于真机/真库验证。

### 5.3 实施验证记录

2026-12-21 在 `motty/` 下执行并通过：

- 第 1 层：`gofmt -l internal/workbench internal/i18n`（无输出）、`git diff --check`（无输出）、`tools/go-guard.sh go vet ./internal/workbench ./internal/i18n`。
- 第 2 层：`tools/go-guard.sh go test ./internal/workbench -run 'Test(Database|MoveDatabaseTab|WorkspaceDragStays)' -count=1 -timeout 300s`。
- 第 3 层：`tools/go-guard.sh go test ./... -count=1 -timeout 600s`（`internal/workbench` 约 86s，全通过）。
- 解耦自检：共享文件 `grep` 无 `state.database.` / `messages.Database`；相对 HEAD 的非数据库改动仅白名单文件 `paint.go`、`tab_drag.go`、`tab_hover.go`、`vertical_tabs.go`、`workbench.go`。
- 第 4 层界面验证未在本地执行（按纪律需 CI 打包 deb 后于虚拟屏幕验证）；以上仅为 headless 自动化结果，不等同真机或真实数据库验证。

---

## 6. 风险与应对

| 风险 | 应对 |
|---|---|
| 上游重命名/移动挂点函数导致调用点冲突 | 所有挂点按 §2.4 登记并只保留单行调用；合上游前预检，冲突按保留上游重插调用 |
| 上游在 `tab_hover.go`/`tab_drag.go` 改动同一函数 | 单行调用冲突面最小；白名单增补在 `AGENTS.md` 中明确标注"仅此一处"，防止扩散 |
| 设置标签锚定数据库标签后的移动语义被质疑 | 与工作区锚定语义一致，写测试固化；不新增规则 |
| 数据库菜单与上游 `tabMenu` 同时打开 | 打开前互斥清理（打开数据库菜单时若 `state.tabMenu.open` 则先关闭，反之由上游 modal 检查自然阻止）；测试覆盖 |
| 拖动状态泄漏（窗口关闭/切换主题/重绘中断） | 每次指针处理校验目标窗口仍存在；`databaseTabDragReconcile` 在每帧绘制前收敛状态为无拖动 |
| 垂直模式误起拖 | 入口按 `tabOrientation` 硬守卫，测试覆盖 |

---

## 7. 待确认决策点（附默认建议）

1. **白名单增补 N1/N2**（`AGENTS.md` 增加 `tab_hover.go`、`tab_drag.go` 各一处单行调用条目）——建议批准，否则 S0 悬停/选择器修复与菜单互斥需降级。
2. **P1 菜单最小集**（重连 + 关闭三件套）——建议按此；复制连接信息若确认无凭据风险再作为独立项评估。
3. **P2/P3 不排期**（拖出独立窗口、垂直顶栏拖动、内联重命名）——建议保持，按 §1.2 触发条件另行立项。
