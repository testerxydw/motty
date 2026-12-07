# 会话管理侧栏显示数据库配置 · 设计方案

状态：草案，待拍板后才进入实施。日期：2026-12-07。

## 1. 目标与边界

在终端工作区的「会话管理」侧栏（dock 左侧 `hostsPanel`）里展示已保存的数据库连接配置，让用户在同一个侧栏中打开主机会话或数据库会话，无需切到「数据库」页面。界面落点是用户截图红框位置：主机分组列表下方的空白区域，追加一个固定的「数据库」虚拟分组。同时，「+」新建弹框要能从已保存的数据库配置中选择并打开，而不是只能选 SSH / VNC / RDP 等主机协议。

**范围**：侧栏只读展示 + 双击/回车打开 + 状态反馈 + 搜索/过滤；「+」弹框展示已保存数据库配置并调用现有打开流程；「+」弹框内提供「新建数据库配置」入口，复用数据库表单。侧栏内不直接编辑、删除数据库配置（仍走数据库页面/表单）。

**不做**：
- 不把 `databaseProfile` 塞进 `Host`、不改主机排序/分组/批量逻辑；见 §6「是否要合并到主机配置」的结论。
- 不新增持久化字段；配置 epoch 保持当前 `configFormat = 31`（`persist_records.go:102`），不动 `configstore`。
- 不改 `../viva`；只使用现有 `ui.Tree` / `ui.Badge` / 状态灯 API。
- 不实现拖拽数据库行（数据库配置无排序语义）。

## 2. 现状（代码基线）

| 关注点 | 位置 |
|---|---|
| 侧栏声明（标题/搜索/协议下拉/树） | `internal/workbench/hosts_panel.go:363` `declareHostsPanelBodyAtDock` |
| 侧栏行数据 | `internal/workbench/hosts_panel.go:50` `hostsPanel`；`internal/workbench/host_catalog.go:314` `hostTreeRow`（Kind/GroupIndex/HostIndex/Depth） |
| 行重建 | `internal/workbench/hosts_panel.go:155` `rebuildHostsPanelRows` |
| 行节点/标签/绘制 | `internal/workbench/hosts_panel.go:265` `hostsPanelNode`、`:278` `hostsPanelLabel`、`:292` `hostsPanelDeclareRow`、`:341` `paintHostsPanelRow` |
| 点击/键盘路由 | `internal/workbench/hosts_panel.go:686` `hostsPanelPointer`、`:737` `hostsPanelKeyPress`、`:638` `hostsPanelHostFromHit` |
| 过滤 | `internal/workbench/host_protocol_ui.go:84` `hostConnectionType`；`host_protocol_filter.go:18` `hostTypeSelect`（与会话日志共用） |
| 数据库配置模型 | `internal/workbench/database.go:22` `databaseProfile`（ID/Name/Kind/Address/Database/Groups/Tags/ReadOnly/ProductionProtection/Favorite/LastOpenedAt） |
| 数据库目录行（可复用视觉） | `internal/workbench/database_ui.go:211` `declareDatabaseRow`：MY/RE 徽标、PROD/只读徽标、状态点、最近打开时间 |
| 打开数据库 | `internal/workbench/database_window.go:506` `openDatabaseWindow` |
| 标签对外接口 | `internal/workbench/database_tabs.go`：`databaseOpenTabCountForProfile`、`:21`；`activateDatabaseTab`、`:135` |

**落点澄清**：用户截图红框是 `hostsPanel`（dock 在终端页左侧、标题「会话管理」）中主机树下方的空白区，不是竖排标签侧栏（`vertical_tabs.go`）。后者当前只列 `state.workspaceTabs`（`vertical_tabs.go:481-487`、`:581-584`），SFTP/数据库已打开窗口不在其中；本方案不扩展到竖排标签，避免与「已打开会话列表」混为一谈。若后续要同时改竖排列表，需另立规格，并在 `vertical_tabs.go:520-522` 与 `:481-488` 同步计数与行收集；hit ID 放 `database_hits.go`，不进 `shellHits`。

## 3. UI 设计

### 3.1 信息架构

侧栏从上到下：标题行（会话管理 / + / 新建分组 / 管理主机 / 关闭）→ 搜索框 → 第二行「范围」三态过滤 + 协议过滤 + 展开/折叠 → 树。

树中新增一个固定的虚拟分组「数据库」，排在主机分组之后，始终存在（即使没有配置则显示空提示行）。分组行样式与主机分组一致（文件夹图标 + 名称 + 计数）。其下是数据库配置行，按 `Groups[0]` 文字排序，无分组排最后。

```
会话管理                       [+] [+] [⋯] [×]
[🔍 搜索主机或数据库…                    ]
[全部|主机|数据库] [协议 ▾] [⤢][⤡]
▾ 生产组 (3)
   ▪ web-01
   ▪ db-host-02
▾ 数据库 (4)
   MY prod-orders        ● 已打开 1
   MY staging            PROD 只读
   RE cache-01           ● 未打开
   MY analytics          SSH
```

### 3.2 数据库行结构（单行，行高与主机行一致）

`[类型徽标 MY/RE] [名称] [PROD] [只读] ······ [状态灯]`

- 类型徽标：复用 `databaseKindGlyph`（MY/RE），底色与侧栏 badge 槽一致；不使用图标字体。
- 名称：`profile.Name`，超长省略；`profile.Name` 即无障碍标签。
- 徽标：`ProductionProtection` → `PROD`（warning 色）；`ReadOnly` → 数据库 i18n 的 `ReadOnly`（muted 色）。
- 状态灯（右侧，复用 `paintLight`）。连接态直接复用 `databaseWindow.connectionStatus()`（`database_window_page.go:38`，四态 `Connecting/ConnectFailed/Connected/Disconnected`），不新造状态：
  - 未打开任何标签 → 灰色 idle，tooltip 用 `m.NotOpen`。
  - 已打开且 `Connected` → 绿色常亮，tooltip 显示 `OpenTabsFmt`。
  - 已打开且 `Connecting` → accent 色；`ConnectFailed` → danger 色。
  - 多个同 ID 标签时按 Connecting > ConnectFailed > Connected 取最严重者。
- hover tooltip：`Address · Database`，若 `HostID != ""` 追加 `SSH`；不显示凭据。

### 3.3 范围过滤

新增 `hostsPanel.scope` 枚举（`all` / `hosts` / `databases`），默认 `all`。放在第二行协议下拉左侧，用紧凑 Segmented 或 Select；**不扩展** `hostConnectionType`，因为 `hostTypeSelect` 同时服务会话日志过滤器，加入数据库值会污染协议语义。

- `all`：主机行 + 数据库虚拟分组。
- `hosts`：仅主机行（等价于当前行为）。
- `databases`：仅数据库分组。
- 协议下拉选中非「全部」时，自动把 scope 收窄到 `hosts` 并禁用数据库过滤（协议对数据库无意义）；切回「全部」恢复用户上次 scope。
- 搜索同时过滤主机与数据库配置：主机沿用 `matchesHost`；数据库沿用 `databaseCatalogEntryText`（名称/地址/库/类型/标签/分组），按空格分词 AND 匹配。

### 3.4 交互

| 操作 | 行为 |
|---|---|
| 单击数据库行 | 选中该行（Tree 自身处理），不生效连接 |
| 双击 / Enter | 打开数据库连接：走 `database_tabs.go` 暴露函数，复用已打开窗口（同 `openDatabaseWindow` 去重逻辑） |
| 右键数据库行 | 上下文菜单：打开 / 编辑配置 / 测试连接（编辑与测试复用数据库页对话框入口） |
| 右键「数据库」分组 | 打开数据库页面（等价左侧导航的「数据库」） |
| Ctrl/Cmd+A、Escape | 数据库行不参与主机批量；保持现有主机批量行为不变 |
| 拖拽 | 数据库行 `CanDrop=false`，不参与主机排序/分组 |
| 配置变化 | 配置增删改、窗口打开/关闭、连接状态变化 → `panel.stale = true` 下一帧重建行 |

### 3.5 边界状态

- 无数据库配置：分组仍显示（计数 0），其下显示 `m.Empty`（“还没有数据库连接”）的单行提示。
- 搜索无结果：沿用 `m.NoMatches` 与「清除过滤」按钮。
- 窄侧栏（< 260px）：隐藏 PROD/只读徽标文字，仅保留色点；tooltip 仍完整。
- 侧栏关闭/非终端页/有弹窗：不响应数据库行输入（沿用 `hostsPanelLive` 门禁）。

### 3.6 「+」新建弹框

截图中的「+」当前直接 `openHostDialog()`（`hosts_panel.go:393`），新标签页的 `+` 也直接打开主机表单（`newtab_page.go:80`）。改为弹出「新建连接」选择面板，分两组：

1. **主机协议**：SSH / Mosh / ET / Telnet / Serial / VNC / RDP / WSL / ADB —— 选中后打开现有主机表单并预选协议（`hostConnectionType` → `hostEditor`）。
2. **数据库配置**：已保存配置列表（展示 MY/RE 徽标 + 名称 + 地址），点击/回车直接打开该数据库；底部「新建数据库配置…」调用 `openDatabaseProfileDialog("")`。

约束：
- 数据库配置不混入主机协议 segmented 控件，不把 `dbclient.Kind` 塞进 `hostProtocol`。
- 弹框只做「选择」，不复制数据库表单字段；复用 `openDatabaseWindow` / `openDatabaseProfileDialog`。
- 键盘：↑↓ 选择，Enter 确认，Esc 关闭；与现有 popup 行为一致。
- 若数据库配置为空，该组显示 `m.Empty` 与「新建数据库配置…」。

## 4. 功能实现方案

### 4.1 数据模型（不碰共享结构体）

`host_catalog.go` 保持上游原样：

- `hostTreeDatabase` 作为独立行类型常量定义在 `database_hosts_panel.go`（值 200，远离 `hostTreeRowKind` 的 `iota` 值，上游日后新增类型不会撞号），不修改上游 `const` 块。
- `hostTreeRow` 不增加 `DatabaseIndex`。行与配置的对应关系放在数据库侧 `databaseSidebar.rows`：`at` 为侧栏行号，`profile` 为 `state.database.profiles` 下标，虚拟分组行 `-1`、空态行 `-2`。它与 `panel.rows` 在 `rebuildHostsPanelRows` 同批重建，过滤后下标不会漂移。
- 侧栏视图状态（`scope`、分组展开、选中项、计数、右键菜单）收在 `databaseState.sidebar`，不写进 `hostsPanel`。

**不新增配置字段**，不提升 epoch。

### 4.2 新增暴露函数（database_tabs.go）

按项目纪律，侧栏只通过 `database_tabs.go` 暴露函数访问数据库标签状态：

```go
// database_tabs.go
func (state *State) databaseProfileBadge(id string) (open int, connecting, failed bool)
func (state *State) openDatabaseProfileByID(id string) bool   // 包装 openDatabaseWindow
func (state *State) editDatabaseProfileByID(id string) bool  // 包装 openDatabaseProfileDialog
func (state *State) testDatabaseProfileByID(id string) bool  // 包装测试连接
```

`databaseProfileBadge` 汇总同 ID 的打开窗口状态，不暴露 `databaseWindow` 内部字段给侧栏。

### 4.3 共享文件白名单改动

共享文件只放「一行调用/一个 `case`」的适配点，逻辑全部在 `database*.go`：

| 文件 | 改动 |
|---|---|
| `host_catalog.go` | **不改**（行类型常量与配置下标都在数据库侧） |
| `hosts_panel.go` | `hostsPanelFns` 一行 `state.initDatabaseSidebar()`；`rebuildHostsPanelRows` 一行 scope 判断 + 一行追加数据库行；`hostsPanelEntry/Key/Node/Label/DeclareRow/PaintRow` 各一行转调；`hostsPanelChanges` 两个 `case` 转调；`hostsPanelPointer/KeyPress` 各一行转调；`hostsPanelCanDrop` 一行守卫；表头「+」「搜索占位符」「scope 下拉」三处调用 `database_hosts_panel.go` 的函数 |
| `newtab_page.go` | 「+」入口一行改为 `state.openNewConnectionPicker()` |
| `paint.go` | 一行 `state.declareNewConnectionPicker(c)` |
| `menus_page.go` | 一行 `state.declareDatabaseSidebarMenu(c)` |
| `workbench.go` | `State.newConnection` 一个字段 + 模态点击/键盘两处一行分发 |
| `database_state.go` | `databaseState.sidebar` 一个字段 |
| `database_tabs.go` | 新增 4 个暴露函数 |
| `database_hits.go` | 侧栏与「+」弹框命中 ID（不进共享 ID 集） |
| `internal/i18n/database.go` | 新增侧栏与「+」弹框用数据库文案（见 4.4） |
| 新增 `database_hosts_panel.go` | 行构建、行语义（entry/key/node/label/declare/paint）、指针与键盘路由、右键菜单、scope 与搜索匹配 |
| 新增 `new_connection_picker.go` | 「新建连接」弹框：协议分组 + 数据库配置分组，复用两个现有表单 |


### 4.4 i18n（只在 `internal/i18n/database.go`）

新增键（英/中/繁三语同步）：`SidebarGroup`（数据库）、`SidebarEmpty`、`SidebarScopeAll/Hosts/Databases`、`SidebarOpen`、`SidebarEdit`、`SidebarTest`、`PickerTitle`（新建连接）、`PickerHosts`（主机协议）、`PickerDatabases`（数据库配置）、`PickerNewDatabase`（新建数据库配置…）、`SidebarSearchPlaceholder`（若复用现有 `CatalogSearchPlaceholder` 则不加）。所有数据库文案只在此文件维护，侧栏与弹框通过 `state.messages.Database.*` 读取；协议名沿用现有 i18n 键。

### 4.5 切片

- **S1 只读展示**：行类型 + 行构建 + 徽标/状态灯 + scope 过滤 + 搜索；无配置空态。
- **S2 侧栏交互**：双击/Enter 打开、右键菜单、配置变化刷新。
- **S3 「+」弹框**：新建连接选择面板（主机协议 + 数据库配置）；侧栏与新标签页两个「+」入口共用。
- **S4 打磨**：窄栏、tooltip、i18n 全语言、headless 测试与截图验收。

### 4.6 测试与验收

headless 测试（放行 `go test`，不构建）：
1. 行构建：4 台主机 + 3 条数据库配置 → 树行数、分组计数、顺序正确。
2. 过滤：scope=databases 只含数据库行；scope=hosts 无数据库分组；搜索词命中数据库名称/地址/标签。
3. 命中：数据库行双击触发 `openDatabaseProfileByID`；Enter 同样；主机双击不触发。
4. 状态：打开 1 个标签 → 绿灯 + `OpenTabsFmt`；未打开 → 灰灯；连接中/失败映射正确。
5. 拖拽：数据库行 `CanDrop=false`；批量选择不含数据库行。
6. 边界：无配置空态、窄栏省略徽标、侧栏关闭无输入。
7. 「+」弹框：选择已有数据库配置触发 `openDatabaseProfileByID`；选「新建数据库配置」触发 `openDatabaseProfileDialog("")`；选 SSH/VNC/RDP 仍进 `openHostDialog()`；键盘上下/Enter/Esc 可用。

验收方式：CI 构建 deb → 安装 → Xvfb 独立显示运行 → 截图入库 `artifacts/ui/<主题>/`。本地不编译。

## 5. 是否要合并到「主机」配置集中管理

结论：**不建议合并数据模型**。理由：

| 维度 | 合并进 `Host` | 本方案（并列展示 + 共用入口） |
|---|---|---|
| 功能语义 | 主机协议是连接通道（SSH/VNC/RDP…），数据库是业务连接；混进 `hostProtocol` 会让终端、SFTP、端口转发、代理等主机能力对数据库失真 | 只统一「选择入口」和「侧栏展示」，数据模型各司其职 |
| 持久化 | `Host` 结构变更需提升 `configFormat`（当前 31），旧 reader 无法兼容；`databaseProfile` 已有独立 vault/凭据、只读、生产保护 | 不新增持久化字段，epoch 不变 |
| 改动面 | `Host`、host form、host light、session logs、jump host、proxy、host group、批量操作、SFTP 等大量共享文件 | 新增 2 个文件 + 3 处白名单挂接；数据库逻辑只在 `database_tabs.go` 暴露 |
| 上游冲突 | 直接改主机核心模型，与上游同步冲突面最大 | 与上游主机代码隔离，符合「合上游冲突面最小」纪律 |
| 用户收益 | 只省一次「新建连接弹框」的实现；侧栏仍要区分打开数据库标签，不会减少 | 侧栏与「+」弹框体验一致，配置仍分库管理 |

「集中管理」在 UI 层实现即可，不要求数据层合并：侧栏与「+」弹框都呈现统一列表，主机和数据库各自定义「打开 / 编辑 / 状态」动作。这样只实现一次选择面板，不实现两次表单。

## 6. 待拍板

1. 数据库虚拟分组固定在主机之后（本方案）还是按字母序与主机分组混合？
2. 「+」弹框采用两段式（先选类型再打开配置）还是单列表混排（主机与数据库在同一列表，按类型徽标区分）？
3. 右键菜单是否包含「测试连接」（需要异步结果反馈，可能增加复杂度）？
4. `scope` 用 Segmented 还是 Select（窄栏表现不同）？
5. 状态灯是否显示连接失败（需要汇总窗口状态，可能跨 goroutine 读取）？

预览原型见同目录 `preview.html`。
