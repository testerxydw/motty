# 新标签页数据库行编辑 + 主机页数据库分组 · 设计与实现

> 编号：006-database-browser / host-page-database-group
> 状态：已实现
> 补充：方案 A 已落地——主机页列表尾部追加「数据库」虚拟分组，分组下为配置行（编辑铅笔 + 状态灯）；左侧分组树未动以最小化上游冲突，如需左侧树同步可另立规格。grid 视图当前不显示数据库分组，列表视图为主。
> 日期：2026-12-10

## 1. 背景

用户提出两个关联需求（见附图）：

1. **新标签页的数据库标签支持点击编辑按钮跳转到配置中进行编辑**。
2. **数据库的配置和编辑与主机配置和编辑放在一起**：单独展示为 1 个数据库分组，保存仍与主机分开保存；展示和编辑等功能都在主机页；新建也统一到一起。

用户拍板：功能 1 按「铅笔 → 打开数据库编辑弹框（`modalDatabaseProfile`）」实现（与主机铅笔行为一致）；功能 2 按方案 A 实现：主机页列表尾部追加「数据库」虚拟分组，分组下为配置行，配置行提供编辑铅笔，分组行折叠/展开。

## 2. 设计

### 2.1 新标签页数据库行（功能 1）

`newtab_page.go` 的空白页在主机行后追加数据库配置行，行结构复用主机行（28px 徽标槽 + 名称 + 地址 + 铅笔）：

```
连接到
[本机]        [系统徽标]
[主机行…]      [主机徽标]  名称   地址   ✏️(编辑)
[数据库行…]   [MY/RE 徽标] 名称  地址·库  ✏️(编辑)
[+ 添加主机] [+ 新建数据库配置…] [全部主机]
```

- 行数上限：`newTabMaxHosts`（8）不变，主机和数据库共享行数；主机优先。
- 铅笔点击 → `openDatabaseProfileDialog(profile.ID)`，即编辑弹框（复用 `databaseProfileForm`）。
- 行点击 → `openDatabaseProfileByID(profile.ID)`，打开数据库连接。
- 新按钮 → `openDatabaseProfileDialog("")`。
- 徽标：数据库行用 `databaseKindGlyph`（MY/RE）绘制，不显示主机徽标。
- 新 hit ID 全部在 `database_hits.go`（`hitNewTabDatabaseList/Edit/New`），不进共享 ID 集。

### 2.2 主机页数据库分组（功能 2，方案 A）

主机页（`sectionHosts`）的右侧主机列表（`hostTreeRows`）在主机行之后追加数据库虚拟分组：

- 分组行：文件夹图标 + 「数据库」 + 配置数；点击折叠/展开（`databaseHostPage.expanded`）。
- 配置行：`[MY/RE] 名称 [· PROD] [· 只读]` + 状态灯 + 编辑铅笔；行点击打开连接，铅笔打开编辑弹框。
- 空态：无配置时分组下显示「还没有数据库连接」（复用 `Database.SidebarEmpty`）。
- 状态灯：复用 `databaseProfileBadge` 四态（未打开/连接中/失败/已打开 N 标签）。
- 搜索联动：主机页搜索框同时过滤配置（复用 `databaseSidebarMatches`）。
- 右键分组行 → 打开数据库页（`sectionDatabases`）；右键配置行 → 复用侧栏菜单（打开/编辑配置/测试连接）。

### 2.3 数据模型与保存

**数据库配置与主机配置完全分离保存**（用户确认）：
- 数据库写 `savedState.DatabaseProfiles`（`database_persist.go`），主机写 `savedState.Hosts`；各自独立 vault 凭据。
- **不把 `databaseProfile` 合并进 `Host`**，不提升 `configFormat`。
- 主机页分组只是视图层，不新增持久化字段。

### 2.4 上游解耦（白名单纪律）

所有数据库逻辑收敛到独立文件，共享文件只留一行分发：

| 共享文件 | 改动 |
|---|---|
| `host_catalog.go` | `rebuildHostTreeRows` 末尾 1 行：`state.appendDatabaseHostPageRows(...)` |
| `host_tree.go` | `hostListKey/Node/Label/RowFromHit/Pointer/Changes` 各 1 个 `case hostTreeDatabase` 分支，调用 `databaseHostPageXxx` |
| `paint.go` | `declareHostListRowContent`/`paintHostListRow`/`hostListHeight` 各 1 个 `case` 分支 |
| `workbench.go` | 1 个 `case tree.Within(hitHostDatabaseEdit)` 分发 |
| `newtab_page.go` | 数据库行渲染 + 2 个事件处理（均在独立文件外的页面文件内，未触共享状态） |

新增独立文件：
- `database_host_page.go`：`databaseHostPage` 状态 + 行构建/节点/标签/内容/绘制/点击/菜单/编辑。
- `database_host_page_test.go`：主机页分组、铅笔、折叠、新标签页数据库行的测试。

### 2.5 i18n

全部复用已有键（`Database.SidebarGroup/SidebarEmpty/Edit/PickerNewDatabase`），三语同步无需新增。

## 3. 测试

| 测试 | 覆盖 |
|---|---|
| `TestHostPageListsTheDatabaseGroupAfterTheHosts` | 分组行在主机后、配置行排列、铅笔存在 |
| `TestHostPageDatabaseEditPencilOpensTheProfileForm` | 铅笔打开对应编辑弹框 |
| `TestHostPageDatabaseGroupFoldsItsProfiles` | 折叠隐藏配置行、保留分组行 |
| `TestNewTabDatabaseRowsOfferEditAndNew` | 新标签页行/铅笔/新建按钮行为 |
| `TestHostListTabOrderFollowsThePageDeclaration`（更新） | Tab 顺序经数据库行后到搜索框 |

定向组 + 全量 `internal/workbench` 测试通过；`gofmt`/`vet` 干净。

## 4. 待确认

- 主机页分组是否同时出现在左侧分组树（`host_side.go`）？当前只做右侧列表尾部分组（方案 A 落点），左侧树未动以避免触碰共享热点；如需左侧树同步，另立规格。
- 「+ 数据库」按钮在主机页工具栏是否也加？当前仅新标签页有独立入口，主机页工具栏的「+」已统一走「新建连接」弹框（含数据库配置段），如需在工具栏再加独立按钮可后续补。
