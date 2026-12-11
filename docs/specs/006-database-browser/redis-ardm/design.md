# Redis 浏览器 UI 对齐 ARDM —— 增量设计与任务分解

> 架构师：高见远（Bob）
> 输入：`prd.md`（增量 PRD v1）+ ARDM 参考截图
> 范围：P0-1 ~ P0-7 全量落地；P1（正则开关 / 顶部状态栏整合 / TTL 图标化）本期不做
> 已拍板决策（主理人确认）：① 复杂类型「长度」显示元素个数；② 详情头部新增 设置TTL/复制/重命名 三键后，左侧工具栏同名键移除（刷新/删除/查看保留）；③ 正则开关放 P1；④ 顶部栏仅状态展示，不做连接管理入口；⑤ 配色近似取色。

---

## Part A · 系统设计

### 1. 实现方案概述（P0 逐项落地方式）

#### 核心技术事实（已核实代码）

| 事实 | 来源 | 对设计的影响 |
|---|---|---|
| `viva/ui/textview` 子包提供只读文本视图：`Spec.Spans` 回调按行返回 `Span{From,To,Color,…}`，支持 wrap / 滚动 / 选中复制，`View.Declare(c, spec) ui.Box` 挂载 | `viva/ui/textview/view.go` | JSON 语法高亮的现成原语，viva 只读不改 |
| `ui.Wrap(c, value)` 只接整段字符串，`ui.Row` 内多个 `ui.Text` 各自成盒、不会跨盒回流换行 | `viva/ui/facade.go` | 「按 token 拆 ui.Text 数组」方案不可行，见决策 D1 |
| `TableState.CellRect(row, column)` 返回上次绘制中单元格的窗口矩形，注释明确「给调用方在单元格上放东西（overlay）」用 | `viva/base/tablecell.go` | 类型徽标 overlay 的官方支持路径 |
| `ui.Box.DrawOver(func(*ui.DrawContext))` 在元素背景与子元素之后绘制（先例：`ai_import_paint.go` 的 list 滚动条覆盖） | viva ui doc.go | 徽标绘制挂在 Table 盒的 DrawOver 上，不改树结构 |
| `components.TableColumn` / `TableSource.Cell(row,col) string` 无任何颜色 hook | `viva/base/table.go`、`viva/style/moved_types.go` | 表内着色只能走 overlay，或改 viva（禁止） |
| `ui.Slot(c).Draw(func(*ui.DrawContext))`、`canvas.Label/RoundedBorder/Fill` 等画布原语在 motty 已有先例 | `ai_panel_paint.go`、`dock_plan.go` 等 | 自定义绘制均为既有模式，不算新原语引入 |
| 命中 ID `hitDatabaseWindowRedis*` 全部定义在 `database_window.go`（数据库专属文件，A 类归属，非上游共享白名单文件） | `database_window.go` | 新增 hit ID 跟随现状放同文件，不做迁移（迁移扩大 diff） |
| `runRedisKeyInspection` 把集合元素打包进一个 value 字符串，元素个数无法从它可靠反推（元素可含换行） | `database_library.go:713` | 复杂类型元素数需单独 count 命令 |

#### 决策 D1（关键）：JSON 语法高亮实现路径 = viva `ui/textview` 子包

**候选方案对比：**

| 方案 | 做法 | 结论 |
|---|---|---|
| A. 分段 `ui.Text` 数组 | 把 JSON 按 token 切成 `ui.Text(...).Color(...)` 串进 `ui.Row` | ❌ 不可行：Row 不做跨盒换行，长行溢出；且丢失选中/复制 |
| B. **`ui/textview` 子包** | browser 持有 `*textview.View` 状态，值区 `Declare(c, spec)`，`Spec.Spans` 回调里对行文本做 JSON token 着色 | ✅ 选定：wrap、滚动、选中、复制全部现成；mono 字体网格与值区现状一致；`Spans` 只对屏幕内行回调，大 JSON 无性能问题 |
| C. 自绘 canvas | `ui.Slot(...).Draw` + `canvas.WrapLines/MonoCellSize` 逐 run 着色 | ❌ 备而不用：需重造 wrap/选中/复制/滚动，代码量与缺陷面远超收益 |

**冲突面评估（最高目标）：**
- 方案 B 的全部改动 = 一个新文件 `database_redis_highlight.go`（tokenizer + 着色映射 + spec 组装）+ `database_redis_detail.go` 一处挂载 + browser 结构体一个字段。不触碰任何上游共享文件，不改 viva（AGENTS.md「viva 只用不改」）。
- 风险与回退：`textview` 子包目前在 motty/viva 中尚无调用方（新 API）。若 headless 集成受阻，回退方案是值区维持现有 `ui.Wrap` 纯文本 + 三态切换照常交付（高亮降级），同时按 AGENTS.md 产出 viva issue 方案提交用户。
- tokenizer 限定为「`json.Unmarshal` + `MarshalIndent` 成功后的规范化输出」（即现有 `redisDetailJSON` 的产物），输入形态确定、无嵌套转义歧义，手写单遍扫描器即可，约 100 行，纯函数可单测。

**P0 着色方案细节（ARDM 近似取色，拍板⑤）：**

| Token | 颜色（gfx.RGB，dark/light 主题均取中间亮度保证可读） |
|---|---|
| 对象键名（含引号） | `#E06C75` 红橙 |
| 字符串值 | `#98C379` 绿 |
| 数字 | `#D19A66` 橙 |
| 布尔 / null | `#C678DD` 紫 |
| 标点、其余 | 主题前景色（不着 span） |

颜色常量集中定义在 `database_redis_highlight.go`，命名 `redisJSONColorKey` 等，注释标明「近似 ARDM 取色」。不新增主题色板字段（不在 viva palette 上扩字段）。

#### 其余 P0 落地方式

- **P0-2 三态切换**：`detailFormatted bool` → `detailView uint8`（`redisViewJSON=0 / redisViewLine=1 / redisViewRaw=2`）。详情头部渲染三个 Small Ghost 按钮，用现有 `HitOptions{Checked, Selected}` 二态按钮拼成分段控件样式（motty 既有模式，不引入新组件）。JSON/行 两态仅在 `redisDetailJSON() != ""`（值可解析且未超 `databaseSQLFormatLimit`）时可用；「行」= `json.Marshal`（紧凑单行）；非 JSON 值三态均显示原文。新增 hit ID：`hitDatabaseWindowRedisViewJSON / ViewLine / ViewRaw`，替代 `hitDatabaseWindowRedisFormat`（移除旧 ID 及 act 分支）。
- **P0-3 长度**：详情头部 meta 区展示 `长度: N 字节` / `元素: N`。
  - string / 其他：`len(redisDetailValue())` 字节，纯本地计算。
  - hash/list/set/zset/stream：`inspectRedisKey` 的 `executeWith` 闭包内（已有 ctx+client）追加一条 count 命令（`HLEN`/`LLEN`/`SCARD`/`ZCARD`/`XLEN`），结果存 `browser.detailCount`。一次额外轻量往返，与 TYPE/TTL 汇总同风格。闭包已是只读路径，不进写确认链。
- **P0-4 键路径面包屑**：详情头部键名按 `/` 与 `:` 分段渲染：分隔符用 muted 色、末段亮色加粗、其余中亮色。超过 4 段显示「首段 + … + 末段」压缩（自研 UI 无逐段测量能力，近似策略，宽度自适应交给行内 Ellipsis）。整键复制由详情头部「复制」键承担（复用 `hitDatabaseWindowRedisCopy` → `copyRedisKeyName`），不在分段上做点击命中——每个分段一个 hit 会把头部命中面翻倍，与冲突面最小相悖；验收口径：ARDM 的「点击面包屑复制整键」由复制键等价满足。
- **P0-5 详情头操作按钮组**：详情头部右侧新增 设置TTL（`hitDatabaseWindowRedisTTL` 复用）、复制（`hitDatabaseWindowRedisCopy` 复用，复制键名）、重命名（`hitDatabaseWindowRedisRename` 复用）三键，直接调 `openRedisKeyForm("ttl"/"rename")` / `copyRedisKeyName`（`database_redis_edit.go` 零改动）。左侧工具栏 `declareRedisActions` 同步移除 复制键名 / TTL / 重命名 三键；保留 刷新 / 监控 / 新建键 / 查看 / 删除（拍板②）。头部保留既有 复制值 / 编辑。
- **P0-6 类型彩色徽标**：`ui.Table(...)` 盒上挂 `DrawOver`，闭包内遍历 `browser.rows`，`browser.table.CellRect(row, 1)`（类型列）命中可见行时绘制圆角胶囊：胶囊底色=类型色（alpha 填充+同色描边），居中 `canvas.Label` 绘制类型文字（白/浅色），完全覆盖原单元格文本。类型→颜色映射：string=绿 `#7EBA68`、hash=蓝 `#5B9BD5`、list=橙 `#E0913D`、set=紫 `#9B72D0`、zset=青 `#3FB8C4`、stream=红 `#D95C5C`、其他=灰 `pal.muted`。绘制函数与映射放 `database_redis_highlight.go`（视觉类逻辑集中一处）。不碰 TableSpec、不改 viva。
- **P0-7 独立搜索栏**：键表上方新增一行（Row，位于 Row A 分页行与键表之间）：`ui.TextField`（复用 `w.redisMatchField` 与 `hitDatabaseWindowRedisMatchApply`）+ 应用 + 按需重置按钮，沿用 `loadRedisKeyspace("0", true)` 与 `resetRedisKeyspaceMatch()`。`declareRedisActions` 删除 MATCH 组。正则开关按拍板③不进本期。

### 2. 文件清单

**新增文件**

| 文件 | 内容 |
|---|---|
| `internal/workbench/database_redis_detail.go` | 详情面板整体迁出浏览器主文件：`declareRedisDetail`（新头部：面包屑 + 类型徽标 meta + 长度/元素数 + TTL + 三态分段控件 + TTL/复制/重命名/复制值/编辑按钮组）、`redisDetailValue`、`redisDetailJSON`（迁入）、`redisDetailCompactJSON`（新增，行视图）、`redisBreadcrumbSegments`（新增）、`redisDetailLengthText`（新增）。原 `database_redis_browser.go` 中对应实现整体删除（删行为主，diff 面可控） |
| `internal/workbench/database_redis_highlight.go` | ① JSON tokenizer：`redisJSONTokens(line string) []redisJSONSpan`（纯函数，按规范化 JSON 行文本产 token 区间）；② 着色常量与 `redisJSONSpans`（对接 `textview.Spec.Spans` 签名）；③ `redisTypeBadgeColor(kind string, pal) gfx.Color` 类型→色映射；④ `paintRedisTypeBadges(d *ui.DrawContext, rows [][]string, table *ui.TableState, typeColumn int)` DrawOver 绘制函数 |
| `internal/workbench/database_redis_highlight_test.go` | tokenizer 单测（对象/数组/嵌套字符串转义/数字/布尔/null/越界）；类型色映射全类型覆盖测试 |
| `internal/workbench/database_redis_detail_test.go` | 详情头部 headless 测试：三态切换命中与禁用态、面包屑分段、长度/元素数展示、TTL/复制/重命名按钮打开既有表单 |

**修改文件**

| 文件 | 改动点 | 归属 |
|---|---|---|
| `internal/workbench/database_redis_browser.go` | ① 结构体：`detailFormatted bool` → `detailView uint8`；新增 `detailCount int64`、`detailCountValid bool`、`detailTextView *textview.View`；`resetRedisBrowser` 重置对应字段；② `inspectRedisKey` 闭包内追加 count 命令（`redisCountStatement` 新增于本文件）；③ `declareRedisDataPage`：加独立搜索栏行、Table 盒挂 `DrawOver(paintRedisTypeBadges)`、详情调用改为新文件版本；④ `declareRedisActions`：移除 复制键名/TTL/重命名/MATCH组，保留 刷新/监控/新建键/查看/删除；⑤ 删除 `declareRedisDetail/redisDetailValue/redisDetailJSON/copyRedisKeyValue 中的旧详情实现`（迁出） | A 类数据库文件 |
| `internal/workbench/database_window.go` | 新增 hit ID `hitDatabaseWindowRedisViewJSON/ViewLine/ViewRaw`（跟随现有 `hitDatabaseWindowRedis*` 常量块），`act` 分支：三个视图切换 + 移除 `hitDatabaseWindowRedisFormat` 分支 | A 类数据库文件（命中 ID 现状所在） |
| `internal/i18n/database.go` | 新增键（en/zh/zh-Hant 三份同步，见 §3） | A 类 |
| `internal/workbench/database_redis_browser_test.go` | `hitDatabaseWindowRedisFormat` 相关断言改三态；新增选中键后 `detailCount` 断言 | 测试 |

**显式不触碰**：上游共享白名单文件（paint.go / persist.go / workbench.go / hosts_panel.go 等）零改动；`viva` 仓库零改动；`database_redis_edit.go`、`database_redis_monitor.go`、`database_paint_tabs.go`、`database_browser.go` 零改动。

### 3. 数据结构变更

```go
// database_redis_browser.go（增量）
type databaseRedisBrowser struct {
    // …既有字段不变…
    // detailFormatted bool          ← 删除
    detailView      uint8          // redisViewJSON / redisViewLine / redisViewRaw
    detailCount     int64          // 复杂类型的元素个数（HLEN/LLEN/SCARD/ZCARD/XLEN）
    detailCountValid bool          // count 命令成功才置位
    detailTextView  *textview.View // JSON 高亮视图状态（懒建，回退路径下不使用）
}

const (
    redisViewJSON uint8 = iota // 美化 + 语法高亮
    redisViewLine              // 紧凑单行 JSON；非 JSON 值等同原文
    redisViewRaw               // 原文
)
```

`databaseWindow` / 共享结构体：零新增字段（全部状态挂 `redisBrowser`）。

**i18n 新增键（`internal/i18n/database.go`，三语言同步）**

| 键 | en | zh | zh-Hant |
|---|---|---|---|
| `RedisViewJSON` | `JSON` | `JSON` | `JSON` |
| `RedisViewLine` | `Line` | `行` | `行` |
| `RedisViewRaw` | `Raw` | `原文` | `原文` |
| `RedisLengthFmt` | `Length: %d bytes` | `长度: %d 字节` | `長度: %d 位元組` |
| `RedisElementsFmt` | `%d elements` | `元素: %d` | `元素: %d` |

复用既有键（不新增）：`RedisTTL`、`RedisCopyKey`（详情头「复制」）、`RedisRename`、`RedisCopyValue`、`Edit`、`RedisNoExpiry`。

### 4. 程序调用流（关键序列）

```mermaid
sequenceDiagram
    participant U as 用户
    participant DP as declareRedisDataPage
    participant CT as declareRedisSearchBar(新)
    participant IK as inspectRedisKey
    participant EX as executeWith 闭包
    participant DT as declareRedisDetail(新文件)
    participant HL as redisJSONSpans/tokenizer

    U->>DP: 点击键行
    DP->>IK: inspectRedisKey(key)
    IK->>EX: TYPE/TTL/GET(既有) + HLEN/LLEN/SCARD…(新增 count)
    EX-->>IK: detailResult + detailCount
    IK->>DP: invalidate
    DP->>CT: 绘制独立搜索栏(MATCH 输入)
    CT->>IK: loadRedisKeyspace("0", true)
    U->>DT: 查看详情头部
    DT->>DT: redisBreadcrumbSegments(key) 分段渲染
    DT->>DT: 长度=string字节 / 元素=detailCount
    U->>DT: 点 行/JSON/原文 三态按钮(hit ID 新增)
    DT->>HL: JSON 视图: textview.Declare(Spec.Spans=redisJSONSpans)
    HL-->>DT: 按行 token 着色(仅屏幕内行回调)
    U->>DT: 点 设置TTL/复制/重命名(详情头)
    DT->>DT: openRedisKeyForm("ttl"/"rename") / copyRedisKeyName
```

类结构（新增/变更部分）：

```mermaid
classDiagram
    class databaseRedisBrowser {
        +detailView uint8
        +detailCount int64
        +detailCountValid bool
        +detailTextView *textview.View
        -detailFormatted 已删除
    }
    class database_redis_detail_go {
        +declareRedisDetail(c)
        +redisDetailValue() string
        +redisDetailJSON() string
        +redisDetailCompactJSON() string
        +redisBreadcrumbSegments(key) []segment
        +redisDetailLengthText() string
    }
    class database_redis_highlight_go {
        +redisJSONTokens(line) []span
        +redisJSONSpans(n, text, dst) []Span
        +redisTypeBadgeColor(kind, pal) Color
        +paintRedisTypeBadges(d, rows, table, col)
        +redisJSONColorKey/Str/Num/Bool Color
    }
    class database_redis_browser_go {
        +declareRedisDataPage(c)
        +declareRedisActions(c) 收敛后
        +redisCountStatement(kind, key) string
        +inspectRedisKey(key) 补 count
    }
    database_redis_detail_go --> databaseRedisBrowser : 读状态
    database_redis_highlight_go --> database_redis_detail_go : Spans 回调
    database_redis_browser_go --> database_redis_highlight_go : DrawOver 挂载
    database_redis_browser_go --> database_redis_detail_go : 调用
```

### 5. Anything UNCLEAR（待明确事项）

1. **textview 子包风险**：`viva/ui/textview` 目前无任何调用方（新 API）。集成以 headless 测试先行验证；受阻即回退「ui.Wrap 纯文本 + 三态照常」，并产出 viva issue 方案（AGENTS.md 规定路径），不阻塞 P0-2~7 交付。
2. **明暗主题下的固定徽标色**：近似取色为中间亮度值，浅色主题可读性需 UI 验收（Xvfb 截图）确认；不达标仅调 `database_redis_highlight.go` 内常量，改动面不变。
3. **面包屑压缩阈值**：>4 段显示 首+…+末；如验收觉得突兀可调常量，不属结构性变更。
4. **行视图对非 JSON 值**：等同原文显示（ARDM 语义如此），i18n 上不区分。
5. **count 命令失败**（如 EVAL 受限/无权限场景对称）：`detailCountValid=false` 时长度区只显示类型与 TTL，不显示元素数，不弹错误（与既有 `RedisSummaryUnavailable` 的降级风格一致）。

---

## Part B · 任务分解

### 6. Required Packages

零新增第三方依赖。新增 import：`github.com/vivaui/viva/ui/textview`（viva 本地 replace，只读消费，符合 AGENTS.md）。

### 7. 任务列表（按依赖排序）

| Task ID | 任务名 | Source Files | 依赖 | 优先级 | 复杂度 | 本地验证命令 |
|---|---|---|---|---|---|---|
| T01 | 详情面板重构：三态切换 + 面包屑 + 长度 + 详情头动作组（P0-2/3/4/5 右半） | `database_redis_detail.go`(新)、`database_redis_browser.go`、`database_window.go`、`internal/i18n/database.go`、`database_redis_detail_test.go`(新) | — | P0 | 高 | `gofmt -l internal/workbench internal/i18n`、`go vet ./internal/workbench`、`go test ./internal/workbench -run 'TestDatabaseRedis' -count=1` |
| T02 | JSON 语法高亮（P0-1）：tokenizer + textview 接入 | `database_redis_highlight.go`(新)、`database_redis_highlight_test.go`(新)、`database_redis_detail.go`、`database_redis_browser.go`(字段) | T01 | P0 | 中高 | 同上 + tokenizer 单测 `-run 'TestRedisJSON'` |
| T03 | 键表类型彩色徽标 overlay（P0-6） | `database_redis_highlight.go`（色映射+绘制）、`database_redis_browser.go`（DrawOver 挂载）、`database_redis_highlight_test.go`（映射测试） | T01 | P0 | 中 | 同上 |
| T04 | 独立搜索栏迁移 + 左侧工具栏收敛（P0-7 + P0-5 左半） | `database_redis_browser.go`、`database_window.go`（hit 分支清理）、`database_redis_browser_test.go` | T01 | P0 | 中 | 同上 |
| T05 | 回归收尾：测试补齐与全量验证 | `database_redis_browser_test.go`、`database_redis_detail_test.go`、`docs/specs/006-database-browser/redis-ardm/`（验收清单勾选） | T01–T04 | P0 | 低 | `gofmt -l internal/workbench internal/i18n`、`git diff --check`、`go vet ./internal/workbench`、`go test ./internal/workbench -run 'TestDatabase' -count=1`、自检五连（AGENTS.md §解耦自检） |

说明：T02/T03/T04 理论可并行，但共享 `database_redis_browser.go`，为避免合并噪音按序串行执行；每任务独立可编译可测，T01 先行保证结构落位。

### 8. Shared Knowledge（共享约定）

- **命名**：新函数前缀 `redisDetail*`（详情）、`redisJSON*`（高亮）、`redisTypeBadge*`（徽标）、`redisCountStatement`（count 命令）；常量 `redisView*`、`redisJSONColor*`。
- **命中 ID**：统一 `hitDatabaseWindowRedis` 前缀，跟随现状定义在 `database_window.go` 常量块（A 类文件，不迁往新文件、不碰上游 chrome_test 归属集合）。
- **色板用法**：主题相关颜色继续走 `w.owner.pal`（muted/warning/line/danger/success）；本次 ARDM 近似色为固定 `gfx.RGB` 常量，仅允许出现在 `database_redis_highlight.go`，带注释「近似 ARDM 取色」；禁止向 viva palette / 主题结构体加字段。
- **i18n**：数据库文案只进 `internal/i18n/database.go`，三语言同步、占位符一致；禁止在 workbench 文件里写死文案。
- **viva 纪律**：`ui/textview`、`TableState.CellRect`、`Box.DrawOver` 均为只读消费；发现缺陷产 issue 方案，不本地补丁。
- **自检五连**（提交前，AGENTS.md）：`grep hosts_panel.go 数据字段`、`grep host_catalog.go 数据库行类型`、`gofmt -l`、`go vet`、`git diff --name-only merge-base -- internal/workbench | grep -v database` 应无输出/仅白名单。
- **禁止**：本地 `go build`/`make`；界面验证走 headless 测试（第 2/3 层），真机验收走 CI deb + Xvfb 并按「验证截图入库」纪律提交 `artifacts/`。

### 9. 任务依赖图

```mermaid
graph TD
    T01[T01 详情面板重构<br/>三态/面包屑/长度/头部动作组]
    T02[T02 JSON 语法高亮<br/>textview + tokenizer]
    T03[T03 类型彩色徽标<br/>CellRect DrawOver]
    T04[T04 搜索栏迁移<br/>+ 左侧工具栏收敛]
    T05[T05 回归收尾<br/>测试补齐与全量验证]
    T01 --> T02
    T01 --> T03
    T01 --> T04
    T02 --> T05
    T03 --> T05
    T04 --> T05
```
