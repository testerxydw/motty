# 数据库易用性批次 5 · 虚拟屏幕实机验证

Spec: [docs/specs/006-database-browser/usability-batch5/spec.md](../../../docs/specs/006-database-browser/usability-batch5/spec.md)
Captured: 2026-12-04（Asia/Shanghai）。

在 Xvfb 虚拟屏幕中用 CI 构建安装后的 `/usr/bin/motty` 连接本机保存的数据库配置（真实 MySQL/Redis），
只读浏览，不做写入。页签条含地址的顶部区域已打码，无凭据、真实 IP 入库。

| File | State |
| --- | --- |
| [04-data-page-1440x900.png](04-data-page-1440x900.png) | 数据页（a80fa283 包）：面包屑 `` `tgfsom`.`tgfsom_alarms` `` + 右侧独立统计、动作行分组、行号列、表头漏斗、真实 10 行 |
| [05-redis-value-pane-1440x900.png](05-redis-value-pane-1440x900.png) | Redis 键页 db1（41 键，a80fa283 包）：键/类型/TTL 三列、删除入口合并「删除选中 (1)」、值面板联动、空态文案 |
| [06-header-funnel-applied-1440x900.png](06-header-funnel-applied-1440x900.png) | 表头漏斗修复后（d83f98dc 包）：逐列条件预填 alarm_name contains，Enter 应用后 chip「alarm_name contains Mdt ×」、筛选 (1)、统计 10→9 |
| [07-tab-brand-title-1440x900.png](07-tab-brand-title-1440x900.png) | 页签标题修复后（d83f98dc 包）：显示 `113.46 — MySQL`（大写品牌名） |
| [08-upstream-0.4.63-merged-1440x900.png](08-upstream-0.4.63-merged-1440x900.png) | 合并上游 0.4.63 后（9f06c338 包）：数据库目录/窗口/动作行分组/漏斗预填均正常 |
| [09-query-result-preview-1440x900.png](09-query-result-preview-1440x900.png) | 查询结果页点击预览（3b650d82 包）：点 SQL 结果单元格后下方出现单元格检查器，工具栏含「显示或隐藏单元格检查器」 |

## Verification

两轮 CI 包：
- `47317238019`：deb `motty_0.4.60~test.20261204T103505Z.a80fa283e632`（04/05 证据）
- `47389875758`：deb `motty_0.4.60~test.20261204T174246Z.d83f98dcb826`（06/07 证据）
- `47593671497`：deb `motty_0.4.63~test.20261206T013333Z.9f06c3382025`（08 证据，合并上游 0.4.63 后）

两包均 `sha256sum -c SHA256SUMS` 通过，BUILD-INFO `viva_revision=0e48832`。
环境：Xvfb `:118` 1440x900x24，CPU 软件渲染。连接：本机保存的 profile，MySQL `192.168.113.46`（tgfsom）
与 Redis `192.168.113.47`，只读浏览。

## 观察与结论

| # | 项 | 结果 | 证据 |
| --- | --- | --- | --- |
| U1 | 动作行分组 | PASS | 04/05：视图｜行｜导出（Redis 视图｜键｜过滤）竖线分隔 |
| U3 | Redis 空态文案 | PASS | 05：值面板空态「点击键名查看值 · 双击直接编辑」 |
| U5 | 统计不截断 | PASS | 04：面包屑居左可省略，统计居右独立显示 |
| U7 | Redis 删除合并 | PASS | 05：未勾选「删除键」，勾选后「删除选中 (1)」，无并列第二按钮 |
| U8 | F5 刷新 | PASS | 数据页按 F5 查询重跑、数据保留 |
| U9 | 值面板联动 | PASS | 05：点键名显示 `audit_log_output · string · 无` 与 Key/Type/TTL/Value 行 |
| U2 | 表头漏斗预填列 + Enter 应用 | PASS（d83f98dc） | 06：逐列条件预填 alarm_name，Enter 后 chip 生效、统计 10→9 |
| U4 | 页签标题品牌名 | PASS（d83f98dc） | 07：`113.46 — MySQL` |

U2/U4 在 a80fa283 实机验证中为 FAIL（快速筛选无预填 / 标题小写），修复于 `d83f98dc`
（`database_view_page.go` 补 `filterMode=columns`；`database_tabs.go` 按 Kind 映射品牌名），
d83f98dc 包复验通过。

未覆盖：破坏性写入门禁、生产解除计时、SSH 隧道、极窄窗口横向滚动（headless 单测覆盖，实机未演练）。

