# 数据库浏览器 batch6 — 分析与设计交付包（待用户确认）

> 状态：**第 2/3/4/5 点已实现**（用户确认设计后按 02-technical-design.md 落地，QA 复审修复 1 处写队列逻辑错误）；第 1/6 点仍为分析交付，未实施。
> 生成日期：2026-12-08　|　分支：`fix/database-tabs-schema`　|　适用仓库：`motty`（electerm Go fork）

## 本轮覆盖的 6 项需求

| # | 需求 | 产出类型 | 文档 |
|---|---|---|---|
| 1 | 是否把数据库配置合并进主机创建/保存（分析耦合与单独实现代价） | 产品决策分析 + 代码耦合定量分析 | `01-product-decision.md`（A 章） |
| 2 | 筛选时点击单元格出预览框 + 复制 + 编辑 | 技术设计 + HTML 草图 | `02-technical-design.md`（第 2 章）、`sketch-cell-interactions.html`（S1） |
| 3 | 数据表格单元格级编辑与复制（现为整行） | 技术设计 + HTML 草图 | `02-technical-design.md`（第 3 章）、`sketch-cell-interactions.html`（S2/S3） |
| 4 | 编辑保存后数据未入库（分析并解决） | 根因分析 + 修复方案 | `02-technical-design.md`（第 4 章） |
| 5 | 数据库 tab 栏徽标（默认按类型 / 可选） | 交互意图 + 技术实现 + HTML 草图 | `01-product-decision.md`（B 章）、`02-technical-design.md`（第 5 章）、`sketch-config-and-badges.html`（S4） |
| 6 | 拉上游更新合并 | 评估 + 执行预案（**本次未执行**，环境无 shell） | `03-upstream-merge-assessment.md` |

## 文件清单

| 文件 | 内容 |
|---|---|
| `README.md` | 本总览 |
| `01-product-decision.md` | 第 1 点决策分析（三方案对比、推荐 B、耦合代价定量）、第 5 点徽标交互意图、9 条待拍板问题 |
| `02-technical-design.md` | 第 2/3/4/5 点技术设计、代码改动清单、第 4 点根因与修复方案 |
| `03-upstream-merge-assessment.md` | 第 6 点：git 只读事实、合并前预检、执行预案、冲突处置（未执行说明） |
| `sketch-cell-interactions.html` | 单元格交互草图：S1 筛选态预览框 / S2 右键菜单新旧对比 / S3 单元格编辑弹窗 |
| `sketch-config-and-badges.html` | 配置与徽标草图：S1 现状 / S2 方案 A / S3 方案 B（推荐）/ S4 徽标选择与默认映射 |

## 核心结论速览（供快速拍板）

### 第 1 点 — 配置合并：推荐方案 B
- **关键澄清**：代码事实显示主机与数据库配置的承载形态本就对称（都是 catalog + 模态弹窗），"数据库单开一个页面"并不成立；真实诉求是**操作体验一致性**。
- **方案 A（完全合并进主机表单）**：触碰 `editor.go`/`host_protocol_ui.go`/`host_management.go` 三个白名单外共享文件，违反 AGENTS.md 硬规则 1"共享结构体零数据库字段"，合上游冲突面极大 → **不推荐**。
- **方案 B（推荐）**：以已存在的 `new_connection_picker.go:33-42/173-202` 统一"+"入口，保留独立表单，对齐按钮位置/文案/保存反馈，改动集中在 database*.go（不受白名单限制）→ **低风险、符合去耦合纪律**。
- **方案 C**：仅表层对齐，最小改动但收益也最小。

### 第 2/3 点 — 单元格预览/复制/编辑：复用为主
- 单元格预览框**已存在**（`previewRow/previewColumn` + `declareBrowserCellInspector`）；筛选失效疑似因 `rebuildResultColumns()`（database_window.go:1053-1055）把 `previewRow` 重置为 `-1`。
- 复制单元格**已存在**（`copyPreviewCell`，database_browser_page.go:877-884）但只在检查器工具栏；右键菜单（:399-422）需新增 CopyCell 项。
- 编辑当前为**整行**（`openResultEditor`，database_edit.go:232-269）；需新增单元格级模式，与整行编辑并存。
- 追加修复（用户反馈「筛选之后的结果也可以点击单元格预览」）：筛选面板与检查器共用表格下方那块地方，面板开着时点数据单元格，预览状态已更新却看不见。`pointer()` 命中数据列时收起面板（行号/勾选列不动），底部让给检查器；已应用的筛选仍在 chips 上，工具栏按钮可再展开。回归测试 `database_filter_preview_test.go`（无修复必失败）。

### 第 4 点 — 保存未入库：已定位根因（两类故障）
把"保存未入库"拆成两类本质不同的故障，修复方向不同：
- **类别 I：SQL 根本没执行**（无错误提示、无历史记录、`w.resultError` 为空）。首要根因：`executeDatabaseCommand`（database_window.go:929-931）在 `w.running` 为真时**静默 return 丢弃写命令**；确认态在 `act`（:1179-1181）里被先清空，用户无从重试。放大器：`w.post` 的 `discard=nil`（:976），代次/序号不符时直接 return（:955-957）导致 `w.running` 复位（:958）不执行、残留 true → 后续所有保存持续失效。
- **类别 II：执行了但界面没刷新**（有历史记录，重开/刷新后数据已改）。SQL 成功，但 `done` 回调的 `browseMySQLData(false)`（database_edit.go:451）回写被代次检查（database_browser.go:390）丢弃，`w.result` 未更新。
- **现场区分法**：看 SQL 历史有无该 UPDATE（有=II，无=I）；手动刷新是否出现数据；`w.resultError` 是否为空；连续保存是否全部失效（指向放大器 C）。
- **修复方案（治本）**：① `w.running` 时写命令**入队 writeQueue**（绑定 generation/serial，切连接/取消时幂等清空）而非静默丢弃；② 确认态改为"受理后才清空"，`executePendingWrite` 返回 bool；③ 给 `w.post` 与 `browseMySQLData` 补 `discard` 回调复位 running（带 serial 幂等保护）；④ `Affected==0` 明确报错写入 `resultError`；⑤ 主键优先 WHERE 另立 issue，本期只做 ④ 校验。详见 `02-technical-design.md` 第 4 章（含时序图与验证设计）。

### 第 5 点 — tab 徽标：补齐已有空槽
- 数据库 tab 已有 20×20 徽标槽（database_paint_tabs.go:70）但从不填绘（无 session → 横向空、纵向回退 iconTerminal）。
- 策略"默认按类型 + 用户可覆盖"，**两层本期均交付**（PM 与架构师已对齐）：默认层按 Kind 映射必做；自定义层本期也做，但限定为**数据库专用受控预设集**（`IconStyle` ∈ auto/mysql/redis/database；`Color` 为受控 token），不做任意 HEX/自定义图片，独立 i18n 键（`TabIcon/TabColor/TabIconAuto/TabIconStyleHint/TabColorHint`，落 `i18n/database.go` 三语）。
- 活化已持久化但未用的 `Color`/`IconStyle`（database.go:40-41），**不新增字段、不提升 epoch**（当前 30/目标 31）。
- 技术实现（方案 B）：`database_paint_tabs.go` 暴露 `databaseTabBadgeSpec()`，共享 `paint.go` 的 `barTab` 加一个通用中立字段 `badgeSpec` + `vertical_tabs.go` 的 painter 加一个分支（均在白名单，不读 `state.database.*`，与 settings tab 同构）。备选方案 A（仅声明阶段填绘）需验证 viva 空矩形行为，不推荐。
- 边界：lucide 图标表无 mysql/redis 品牌 logo，先用文本字形 MY/RE + `iconDatabase`；**品牌 logo 本期不做**（图标资源 + viva 只读纪律）。

### 改动面汇总（去重后 12 个独立文件，零改 viva）
| 点 | 文件数 | 是否碰共享文件 |
|---|---|---|
| 第2点 筛选后预览/复制/编辑 | 3 | 否（全在 database*.go） |
| 第3点 单元格级编辑/复制 | 5 | 否 |
| 第4点 保存修复 | 4 | 否 |
| 第5点 tab 徽标 | 8（与上重叠） | 是：`paint.go`、`vertical_tabs.go`（白名单内最小适配） |

### 第 6 点 — 上游合并：本次未执行
- 当前会话无 shell/命令执行工具，`git fetch`/`merge` 未执行；本地 `upstream/main` 引用不存在，需先 fetch 才能解析。
- 已在 `03-upstream-merge-assessment.md` 给出完整预检命令、白名单准入判定、执行预案与 CI 巡检要求；请在有命令工具的环境按步骤操作。

## 全局约束（贯穿所有设计）
- 严格遵守 `AGENTS.md` 上游去耦合纪律：数据库逻辑放独立 `database*.go`；共享文件白名单最小适配；标签/绘制只走 `database_tabs.go`/`database_paint_tabs.go` 暴露函数；i18n 数据库文案只在 `internal/i18n/database.go`；`../viva` 只读不改。
- 新增 hit ID 放 `database_hits.go`；新增文案键三语同步（中/英/繁）。
- 验证层级：本地仅放行 gofmt/git diff --check/go vet/定向 go test/go test ./.../定向 -race；构建与 Debian 打包交 GitHub Actions；UI 验证用 CI 产物安装的 deb 在 Xvfb 中运行，不本地编译。

## 待用户拍板清单（汇总）

**产品/交互层（10 条，详见 `01-product-decision.md` §C）**：核心是第 1 点确认"操作体验一致性"诉求并采用方案 B（含唯一新建入口、保存反馈一致、弹窗宽度 720→680、永久排除方案 A）；第 5 点确认"默认按类型+可覆盖"策略、本期两层均交付（受控预设集）、独立 i18n 键、活化 Color/IconStyle 不提 epoch、品牌 logo 本期不做。

**技术层（5 条待拍板 + 1 条已决断，详见 `02-technical-design.md` 结尾 D）**：
1. 第4点①：`w.running` 时"排队"（架构师倾向，治本）vs"拒绝并提示"
2. 第4点⑤：本期是否做主键优先 WHERE（架构师倾向不做，仅做 `Affected=0` 报错；主键策略另立 issue）
3. 第2点：候选 B（不无条件重置预览，架构师倾向）vs 候选 A（保留首行选中）
4. 第3点：双击保持整行编辑（架构师倾向，Electerm 习惯）vs 双击改单元格编辑
5. 第5点：方案 B（通用 badgeSpec 字段+共享分发，架构师倾向）vs 方案 A（仅声明阶段填绘）
6. ~~第5点范围~~ **已决断**：默认 Kind 映射 + 用户自定义 Color/IconStyle 受控预设本期均交付（PM 与架构师已对齐，见产品文档 B2/C#7）。

## 下一步
请逐条确认上述产品/技术决策；确认后再进入实现阶段。第 6 点上游合并请在有命令执行工具的环境按 `03-upstream-merge-assessment.md` 的 §3→§4 执行（本次未执行）。

> 交付纪律提醒：本包仅设计与分析，**未实现代码、未执行任何本地编译**。实现后验证走 headless `go test` 层，构建/Debian 打包交 GitHub Actions，UI 验收用 CI 产物安装的 deb 在 Xvfb 中运行，截图入库 `artifacts/`。
