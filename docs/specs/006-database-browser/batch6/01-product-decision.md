# 数据库浏览器 batch6 — 配置合并决策分析 与 tab 徽标交互设计意图

- 文档状态：待用户拍板
- 作者：产品经理（许清楚）
- 范围：仅产品分析与交互设计意图，不含代码实现；事实依据为当前仓库代码，引用格式为 `路径:行号`
- 对应需求：用户 6 项需求中的第 1 点（配置合并决策）、第 5 点（tab 徽标）

---

## 阅读指引（先厘清一个事实）

用户第 1 点的措辞是"避免数据库单开一个页面"。但代码事实表明：**数据库配置与主机配置的承载形态本来就是对称的**，二者都不是"一个独立页面 vs 一个按钮"的关系：

| 对象 | 承载形态 | 新建入口 | 保存位置 |
|---|---|---|---|
| 主机 | 主机 catalog 侧栏 + 模态弹窗（`declareHostDialog` 宽 680，paint.go:3785） | `openHostDialog`（workbench.go:2952） | `submitHostDialog`（host_management.go:294-523） |
| 数据库 | catalog 页 `sectionDatabases`（workbench.go:479/2489、empty_state.go:51）+ 模态弹窗（`ui.Dialog` 宽 720，database_ui.go:367） | `hitDatabaseAdd` → `openDatabaseProfileDialog("")`（database_ui.go:20/40/183、database.go:488） | `hitDatabaseSubmit`（database_ui.go:481）→ `submitDatabaseProfile`（database.go:342-370）→ `saveCoordinator`（prepare/commit/rollback/run） |

因此用户真正要解决的，大概率不是"少一个页面"——这个页面并不比主机多——而是**操作体验一致性**：入口是否统一、交互范式是否一致、保存反馈是否一致。第 1 节的决策框架正是围绕这一点展开。

---

# A. 第 1 点：配置合并决策分析

## A1. 问题重述与决策框架

**决策命题**：是否把"数据库配置的新增/编辑/保存"合并进主机的创建按钮与保存位置？

**用户真实关切拆解**：

| 关切 | 表述 | 判断 |
|---|---|---|
| 操作体验一致性 | 主机与数据库的新建、编辑、保存"长得一样、位置一样、反馈一样" | 高概率是核心诉求，应优先满足 |
| 少一个页面 | 认为数据库多开了一个页面 | 与代码事实不符（两者形态对称），属可澄清的误判 |

**六个决策维度**（后续方案评估与拍板均以此为标尺）：

| 维度 | 关注点 |
|---|---|
| D1 用户学习成本 | 从"建主机"迁移到"建数据库"是否需要重新学习 |
| D2 功能发现性 | 用户能否在预期位置找到数据库配置入口 |
| D3 与 electerm 对齐 | motty 是 electerm 的 Go fork，偏离上游范式会增加认知与合并成本 |
| D4 代码耦合 / 冲突面 | 触碰多少共享文件，合上游时冲突风险有多大 |
| D5 可维护性 | 表单与保存链路复杂度是否可控 |
| D6 未来扩展 | 规划中的 MariaDB/PostgreSQL/SQLServer/MongoDB（database_capabilities.go:5-10）能否平滑接入 |

## A2. 现状对比表

| 对比项 | 主机配置 | 数据库配置 | 差异性质 |
|---|---|---|---|
| 承载形态 | catalog 侧栏 + 模态弹窗（paint.go:3785） | catalog 页 + 模态弹窗（database_ui.go:367） | 对称，无明显多余页面 |
| 弹窗宽度 | 680（paint.go:3785） | 720（database_ui.go:367） | 表层差异，可对齐 |
| 新增入口数 | `openHostDialog`（workbench.go:2952） | `hitDatabaseAdd` 一处分发、3 个触发点（database_ui.go:20/40/183） | 入口分散在数据库 catalog 内 |
| 统一入口 | `new_connection_picker.go` 已同时列出主机协议、数据库 profile、新建数据库并统一分发（new_connection_picker.go:33-42、173-202） | 同左 | **已存在统一入口，是方案 B 的现成基础** |
| 表单字段 | 由 `hostEditor`（editor.go:22）+ `host_form_scroll.go` + `host_protocol_ui.go`（1294 行）承载 | `databaseProfile` 21 个字段（database.go:22-44）；`databaseProfileForm`（database.go:62-92）含 name/address/port/database/username/password/serverName/groups/tags 文本输入、kind/host/credential 选择、tls/readOnly/productionProtection 开关 | 语义差异大 |
| 保存链路 | `submitHostDialog`（host_management.go:294-523） | `submitDatabaseProfile`（database.go:342-370）→ `saveCoordinator`（database_save.go，139 行，prepare/commit/rollback/run，含连接测试与凭据保存） | 链路完全不同，强行合一风险高 |
| 耦合触点 | modal switch 同挂 `modalNewHost` 与 `modalDatabaseProfile`（paint.go:3698）；共用 `savedState`（persist.go）与 `state.save*` | 同左；`databaseHostChoices()` 只取 SSH 且非 mosh 的主机（database.go:192-203）；`databaseHostDeleteBlocked()` 阻止删除被引用的主机（database.go:389-397，host_management.go:874 调用） | 已有"共用容器 + 独立逻辑"的成熟解耦 |
| 体量（行数） | host_management.go 1306、editor.go 914、host_protocol_ui.go 1294、paint.go 4915、workbench.go 4351 | database*.go 共 63 文件；核心 database.go 550、database_ui.go 567、database_save.go 139、database_persist.go 397、database_profile_draft.go 143、database_tabs.go 286、database_hosts_panel.go 542 | 两侧都已是重型模块 |

## A3. 三个方案对比（供用户拍板）

> 评估列中的"符合去耦合纪律吗"，依据 AGENTS.md:19-33、45-52 的上游去耦合与硬规则。

### 方案 A：完全合并——把数据库配置塞进主机表单

| 收益 | 代价 | 风险 | 对上游冲突面影响 | 符合 AGENTS.md 去耦合纪律吗 |
|---|---|---|---|---|
| 理论上单一入口、单一表单，学习成本最低；字面满足"少一个页面" | 改 `declareHostDialog`（paint.go:3785）、`hostEditor`（editor.go:22）、`host_protocol_ui.go`、保存链路 `submitHostDialog`（host_management.go:294-523）；需把数据库字段并入主机共享结构体，并把两条保存链路合一 | 高：主机表单（host_protocol_ui.go 1294 行）叠加数据库 21 字段与独立保存链路（saveCoordinator）后复杂度失控；数据库独有语义（CredentialID/JumpHostID/TLS/ServerName/ProductionProtection、连接测试、代次检查）在主机表单无对应位置；破坏主机 tab/editor 生命周期 | 极大：触碰 paint.go / workbench.go / editor.go / host_protocol_ui.go / host_management.go 多处，每次合上游冲突面显著扩大 | **否**。违反硬规则 1"共享结构体零数据库字段"（AGENTS.md:47）、AGENTS.md:23/32"不把数据库字段塞进上游结构体"；editor.go、host_protocol_ui.go、host_management.go 均不在共享文件白名单（AGENTS.md:31） |

### 方案 B：部分合并 / 统一入口——保留独立表单，统一入口与交互范式（推荐候选）

| 收益 | 代价 | 风险 | 对上游冲突面影响 | 符合 AGENTS.md 去耦合纪律吗 |
|---|---|---|---|---|
| 满足"体验一致性"核心诉求：以已存在的 `new_connection_picker.go` 为唯一"+"入口（new_connection_picker.go:33-42、173-202），统一 tab/列表交互范式（含第 5 点徽标）、统一保存反馈；保留独立表单避免语义混淆；与"原本就没有多余页面"的事实对齐 | 在 database_ui.go 对齐弹窗宽度/按钮位置/保存反馈文案；在 new_connection_picker.go 微调入口呈现；实现 tab 徽标（database_paint_tabs.go） | 低：均为 database*.go 内部改动 | 小：主要落在独立数据库文件（不受白名单限制）；共享文件仅保留 paint.go:3698 已存在的 modal switch 适配点 | **是**。数据库逻辑留在独立 database*.go，共享文件仅最小分发点（AGENTS.md:23-27、31） |

### 方案 C：保持独立但消除操作差异——仅对齐交互细节

| 收益 | 代价 | 风险 | 对上游冲突面影响 | 符合 AGENTS.md 去耦合纪律吗 |
|---|---|---|---|---|
| 最小改动对齐按钮位置、文案、保存反馈，短期提升一致性观感 | 仅 database_ui.go 与 i18n/database.go 的表层微调 | 极低 | 几乎为零 | **是** |
| **局限**：不解决"入口/心智统一"的更强诉求，只做表面对齐，用户仍需在两个 catalog 之间切换 | — | — | — | — |

## A4. 代码耦合与单独实现代价的定量分析

**若走方案 A，必须触碰的共享文件与违反的硬规则**：

| 触碰文件 | 触碰原因 | 违反的规则 |
|---|---|---|
| internal/workbench/paint.go | 改 `declareHostDialog`（:3785）容纳数据库字段 | 白名单仅允许"绘制分发入口，不直接读 state.database.*"（AGENTS.md:31） |
| internal/workbench/workbench.go | 改 `openHostDialog`（:2952）承载数据库新建 | 白名单仅允许"编辑器/分发入口"最小改动（AGENTS.md:31） |
| internal/workbench/editor.go | 改 `hostEditor`（:22）承载数据库编辑 | **白名单外**共享文件（AGENTS.md:31），且违反"共享结构体零数据库字段"（AGENTS.md:47） |
| internal/workbench/host_protocol_ui.go | 改主机协议表单承载数据库类型 | **白名单外**共享文件（AGENTS.md:31） |
| internal/workbench/host_management.go | 改 `submitHostDialog`（:294-523）合并保存链路 | **白名单外**共享文件（AGENTS.md:31） |
| savedState / persist.go | 把数据库字段并入上游结构体 | 违反"不向 `savedState` 追加数据库字段"（AGENTS.md:47）、AGENTS.md:32 |

结论：方案 A 至少触碰 3 个白名单外共享文件（editor.go / host_protocol_ui.go / host_management.go），并直接违反硬规则 1、AGENTS.md:23/32/33，每一次上游合并都需重新解决冲突，**不符合本仓库 fork 的去耦合底线**。

**若走方案 B 的文件面**：

| 文件 | 改动性质 | 白名单状态 |
|---|---|---|
| internal/workbench/database_ui.go | 弹窗宽度/按钮/保存反馈对齐 | 独立数据库文件，不受限 |
| internal/workbench/new_connection_picker.go | "+"统一入口呈现微调 | 独立数据库文件（非共享文件），不受限 |
| internal/workbench/database_paint_tabs.go | tab 徽标绘制（见 B 节） | 独立数据库文件，不受限 |
| internal/workbench/paint.go | 沿用现有 modal switch（:3698）分发点，不再新增 | 白名单内、仅分发入口，合规 |
| internal/i18n/database.go | 新增文案键 | 合规（AGENTS.md:29） |

**若走方案 C 的文件面**：仅在方案 B 基础上省去 new_connection_picker.go 与 database_paint_tabs.go，改动最小，但收益也最小。

## A5. 明确结论与推荐

**推荐：方案 B（部分合并 / 统一入口）。**

理由：

1. **命中真实诉求**：用户要的是操作体验一致性，而非删除页面；方案 B 通过统一入口与交互范式直接满足，且"少一个页面"本就不是现状问题（A 节阅读指引）。
2. **有现成基础**：`new_connection_picker.go`（:33-42、173-202）已把主机协议、数据库 profile、新建数据库统一分发，方案 B 是顺势强化，不是从零造轮子。
3. **守纪律、低冲突**：改动集中在 database*.go，共享文件仅保留 paint.go:3698 既有适配点，符合 AGENTS.md:19-33/45-52；方案 A 则至少触碰 3 个白名单外文件并违反硬规则 1。
4. **保扩展**：规划中的 MariaDB/PostgreSQL/SQLServer/MongoDB（database_capabilities.go:5-10）在独立表单与统一入口下可平滑接入，方案 A 会把扩展成本转嫁到主机表单。

**需要用户拍板的问题（A 部分，≤5 条）**：

1. 是否确认"操作体验一致性"为核心诉求，而"少一个页面"可接受现状（两者形态本就对称）？
2. 是否同意以 `new_connection_picker.go` 的"+"作为主机与数据库的唯一新建入口，取消数据库 catalog 内分散的新建触发点（database_ui.go:20/40/183）？
3. 保存反馈（成功/失败提示、保存后是否打开连接）是否要求主机与数据库完全一致？
4. 是否接受数据库弹窗宽度从 720（database_ui.go:367）对齐到 680（paint.go:3785）？
5. 若未来新增数据库类型，是否坚持"不进主机表单"的边界（即永久排除方案 A）？

---

# B. 第 5 点：tab 徽标交互设计意图

## B1. 用户价值与场景

**为什么需要徽标**：

| 场景 | 用户痛点 | 徽标价值 |
|---|---|---|
| 多数据库连接并存 | 同时打开 MySQL、Redis 等多个 tab，标题仅为"名称 — 协议"（database_tabs.go:204-211，格式 `%s — %s`），窄窗口下协议副词被省略时难以区分 | 前置徽标提供快速视觉锚点 |
| 与主机 tab 视觉一致 | 主机 tab 已有 20×20 徽标槽（paint.go:1383/1387）并由 `paintWorkspaceTabParts`（vertical_tabs.go:664-701）统一绘制，数据库 tab 视觉上"缺一块" | 补齐徽标槽，统一 tab 栏语言 |

**现状事实**：数据库 tab 已有徽标槽 `entry.badge = ui.Slot(c).Size(20,20)`（database_paint_tabs.go:70），但**从不填绘**——因数据库窗口无 workspace/fileSession，`session == nil`，横向布局为空，纵向回退到 `iconTerminal`。主机侧则由 `paintTabBadge`（agent_tab.go:284）→ `paintHostCatalogIcon`（paint.go:3402）绘制，依据 `host.Icon` 枚举（host_catalog.go:24-44）与系统徽标品牌色（system_badge.go）。

## B2. 两种策略对比与推荐

| 策略 | 做法 | 收益 | 代价 / 限制 | 取舍 |
|---|---|---|---|---|
| (a) 按数据库类型默认显示品牌标志 | 依据 `profile.Kind` 自动显示对应标志（MySQL/Redis 及规划类型） | 零配置、开箱即用；与现有文本字形 `databaseKindGlyph()`（database_ui.go:260-268，返回 "MY"/"RE"）心智一致 | 当前无专用品牌图标：`lucideIcons`（paint.go:3464-3584）只有 `iconDatabase`/`iconHardDrive`/`iconHosts`，无 mysql/postgres/redis 品牌图标；`databaseCapabilities` 每个能力 `Icon` 均为 `iconDatabase`（database_capabilities.go:22-29） | 默认层应采用，但"品牌标志"受图标资源限制，见 B3 |
| (b) 用户新增/编辑时显式选择徽标 | 在 `databaseProfileForm`（database.go:62-92）提供徽标/颜色选择控件 | 满足个性化与多实例区分 | 需活化死字段（见 B4），并在表单增加控件 | 覆盖层应采用 |

**推荐：组合策略——默认按类型 + 用户可覆盖；两层本期均交付。**

- 默认层（本期必做）：`IconStyle` 为空时按 `Kind` 自动映射（策略 a）。
- 覆盖层（本期交付）：用户在新增/编辑弹窗显式选择徽标与颜色（策略 b），写入 `IconStyle`/`Color`。
- 理由：用户原话同时包含"徽标在编辑和添加数据库时可以选择"与"或者对应的数据库默认显示对应数据库的标志"两个诉求，组合策略正好覆盖这个二选一，无需用户二选一；默认层零配置、解决多连接快速区分的核心价值，覆盖层给多实例区分能力，且二者都复用已持久化的死字段、不新增结构、不提升 epoch。

**范围决断（回应架构师第 5 章待拍板 #6）**：默认 Kind 映射必做；用户自定义 Color/IconStyle 表单控件**本期交付**，但形态限定为**受控预设集**（见 B3/B5），不引入任意颜色输入或自定义图片，以控制解析复杂度与表单改动量。

## B3. 徽标候选集设计

**默认映射规则**（基于现有 Kind 与规划类型）：

| Kind | 来源 | 默认徽标候选 | 说明 |
|---|---|---|---|
| MySQL | dbclient.go:20-34 | 文本字形 "MY"（databaseKindGlyph，database_ui.go:260-268）或 `iconDatabase` | 与目录行、主机侧栏行现有字形一致（database_hosts_panel.go:424、new_connection_picker.go:121） |
| Redis | dbclient.go:20-34 | 文本字形 "RE" 或 `iconDatabase` | 同上 |
| MariaDB / PostgreSQL / SQLServer / MongoDB | 规划中，database_capabilities.go:5-10 | 回退 `iconDatabase` 或 Kind 首字母字形 | 依赖 `databaseKindGlyph()` 现有 fallback（database_ui.go:267，`strings.ToUpper(string(kind))`） |

**关于"品牌标志"的边界（必须如实告知用户）**：当前图标表 `lucideIcons`（paint.go:3464-3584）没有 mysql/postgres/redis 专用品牌图标，`databaseCapabilities` 各项 `Icon` 也统一为 `iconDatabase`（database_capabilities.go:22-29）。因此：

- 若"品牌标志"指专用厂商 logo，需引入新图标资源（受 AGENTS.md:66-71 的 viva 只读纪律约束，不可改 viva；图标表在 motty 本地 paint.go:3464，但 lucide 集本身无这些品牌图标）——**列为待拍板问题**。
- 若接受"类型区分标志"，现有文本字形 + `iconDatabase` 已够用，可立即落地。

**是否复用主机已有的 icon/color 选择控件**：**不直接复用主机的任意图标/颜色拾取器**，改用数据库专用的受控预设集，理由如下（与架构师第 5 章 5.3 对齐）：

| 维度 | 主机控件 | 数据库徽标（建议） |
|---|---|---|
| 候选集 | 任意 lucide 图标 + 任意 HEX 色（FieldIcon/FieldColorCustom，i18n.go:677/681、english.go:759/763） | 受控预设：`IconStyle` ∈ {auto, mysql, redis, database}；`Color` 为受控 token 集，不做任意 CSS/HEX 解析 |
| 依据 | 主机 `host_icon_picker.go:29` 面向通用主机图标 | 数据库只需区分类型/少量预设色；受控集避免颜色解析与安全面（AGENTS.md:14 凭据/安全、:31 最小改动），且共享 painter 只画 token 对应的 `gfx.Color` |
| 未知/空值 | — | 回退到 B3 默认映射，旧配置零迁移 |

> 说明：共享键 `FieldIcon`/`FieldColor`/`IconAuto`（i18n.go:677/680/699）可作为**文案复用来源**，但数据库表单控件与键名应保持独立（新键落在 `i18n/database.go`），遵循 AGENTS.md:29"数据库文案只在 i18n/database.go"。

## B4. 与 Color/IconStyle 死字段的关系

**事实**：`databaseProfile` 已有 `Color`（database.go:40）与 `IconStyle`（database.go:41）字段，且已在 `database_persist.go:53-54/158/199/221` 持久化；但——

- 无任何绘制代码读取它们；
- `databaseProfileForm`（database.go:62-92）中没有对应赋值控件。

即"存而不用"的死字段。**建议活化路径**：

1. 在 `databaseProfileForm`（database.go:62-92）增加徽标/颜色**受控预设**选择控件（选项见 B3，本期交付），写入 `IconStyle`/`Color`；不复用主机的任意图标/HEX 拾取器。
2. 在 `submitDatabaseProfile`（database.go:342-370）随其他字段一并保存（走既有 `saveCoordinator`，不新增链路）。
3. 在 `database_paint_tabs.go:70` 的徽标槽按 `IconStyle`/`Color` 绘制，空值时回退到 B3 默认映射。

**关键收益（避免 epoch 提升）**：这两个字段已存在且已持久化，活化它们**不需要新增持久化字段**，因此不触发 epoch 提升（AGENTS.md:15"新增可兼容字段不得随意提升 epoch"、AGENTS.md:52"新增字段先问 epoch"）；当前 epoch 30、下一版目标 31，本方案无需改动。

## B5. i18n 与边界

**需要新增的文案键（全部落在 `i18n/database.go`，三语 en/zh-CN/zh-TW 同步，遵循 AGENTS.md:17/29）**：

| 键（与架构师 5.3/5.4 对齐） | 用途 |
|---|---|
| `TabIcon` | 表单"tab 图标/徽标"控件标签 |
| `TabColor` | 表单"tab 颜色"控件标签 |
| `TabIconAuto` | 预设项"自动/按类型默认" |
| `TabIconStyleHint` | 图标预设说明（引导用户理解 auto 与手动覆盖） |
| `TabColorHint` | 颜色 token 预设说明 |

> 键名采用架构师方案的 `Tab*` 命名以保持一致；数据库专用文案 `i18n/database.go` 当前无 Icon/Color 相关键（仅有 WindowTitle、KindMySQL/KindRedis 等，见 i18n/database.go:76/263），故需新增上述键。共享键 `FieldIcon`/`FieldColor`/`IconAuto`（i18n.go:677/680/699）**不作为数据库表单控件键**直接引用，以保持数据库文案独立（AGENTS.md:29）并支持受控预设语义。

**边界与回退**：

| 边界 | 处理 |
|---|---|
| 窄窗口 | 徽标槽固定 20×20（database_paint_tabs.go:70）；空间不足时沿用现有 `iconTerminal` 纵向回退，不与 tab 数字（database_paint_tabs.go:71-73）争位 |
| 未知类型 | 沿用 `databaseKindGlyph()` 的 `strings.ToUpper` fallback（database_ui.go:267）与 `databaseCapabilityFor` 默认 `iconDatabase`（database_capabilities.go:37） |
| 空 `IconStyle`/`Color` | 按 B3 默认映射，保证旧配置（无徽标）零迁移 |

---

# C. 待用户确认问题清单（汇总）

| 编号 | 来源 | 问题 | 建议默认值 |
|---|---|---|---|
| 1 | A5 | 确认核心诉求是"操作体验一致性"，"少一个页面"可接受现状吗？ | 是 |
| 2 | A5 | 同意以 `new_connection_picker.go` 的"+"为唯一新建入口，取消数据库 catalog 内分散入口（database_ui.go:20/40/183）吗？ | 是 |
| 3 | A5 | 主机与数据库的保存反馈是否要完全一致？ | 是 |
| 4 | A5 | 数据库弹窗宽度 720（database_ui.go:367）是否对齐到 680（paint.go:3785）？ | 是 |
| 5 | A5 | 是否永久坚持"数据库配置不进主机表单"的边界（排除方案 A）？ | 是 |
| 6 | B2 | 徽标采用"默认按类型 + 用户可覆盖"的组合策略吗？ | 是（两层本期均交付，见 #7/#8） |
| 7 | B2/B5 | 本期交付范围：默认 Kind 映射 + 用户自定义 Color/IconStyle 表单控件（受控预设集）是否都做？ | 都做；默认映射必做（对齐架构师待拍板 #6），自定义本期交付但限定受控预设 |
| 8 | B3 | "品牌标志"是否需要专用厂商 logo？若需要，是否接受引入新图标资源（受 viva 只读纪律约束，AGENTS.md:66-71）？ | 否，本期用受控预设（文本字形/`iconDatabase`）；品牌 logo 另议 |
| 9 | B3/B4 | 表单徽标控件是否不用主机任意拾取器、改用数据库专用受控预设集 + 独立 i18n 键（`Tab*`）？ | 是（对齐架构师 5.3/5.4，遵循 AGENTS.md:29） |
| 10 | B4 | 确认通过活化 `Color`/`IconStyle` 死字段（database.go:40-41）实现自定义，不新增持久化字段、不提升 epoch？ | 是 |

---

## 一句话结论

- **第 1 点**：推荐**方案 B**——不动承载形态，以现有 `new_connection_picker.go` 统一入口、统一交互与保存反馈；方案 A 触碰 3 个白名单外共享文件并违反硬规则 1，不建议。
- **第 5 点**：数据库 tab **补齐已有但未填绘的徽标槽**（database_paint_tabs.go:70），采用**默认按类型 + 用户可覆盖**策略且**两层本期均交付**；覆盖层为数据库专用**受控预设集**控件（非主机任意拾取器），复用已持久化的 `Color`/`IconStyle` 死字段（database.go:40-41），**不新增字段、不提升 epoch**；新增独立 `Tab*` 文案键于 `i18n/database.go`；品牌 logo 受图标资源与 viva 只读纪律限制，本期不做。
