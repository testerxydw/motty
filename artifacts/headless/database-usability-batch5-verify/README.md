# 数据库易用性批次 5 · 虚拟屏幕实机验证

Spec: [docs/specs/006-database-browser/usability-batch5/spec.md](../../../docs/specs/006-database-browser/usability-batch5/spec.md)
Captured: 2026-12-04（Asia/Shanghai）。

在 Xvfb 虚拟屏幕中用 CI 构建安装后的 `/usr/bin/motty` 连接本机保存的数据库配置（真实 MySQL/Redis），
只读浏览，不做写入。页签条含地址的顶部区域已打码，无凭据、真实 IP 入库。

| File | State |
| --- | --- |
| [04-data-page-1440x900.png](04-data-page-1440x900.png) | 数据页：面包屑 `` `tgfsom`.`tgfsom_alarms` `` + 右侧独立统计、动作行分组（视图｜行｜导出）、行号列、表头漏斗、真实 10 行 |
| [05-redis-value-pane-1440x900.png](05-redis-value-pane-1440x900.png) | Redis 键页 db1（41 键）：键/类型/TTL 三列、删除入口合并为「删除选中 (1)」、选中键值面板联动、空态文案「点击键名查看值 · 双击直接编辑」 |

## Verification

Motty: CI run `47317238019`「Test deb」，deb `motty_0.4.60~test.20261204T103505Z.a80fa283e632_amd64.deb`，
`sha256sum -c SHA256SUMS` 通过，BUILD-INFO `motty_revision=a80fa283e632`、`viva_revision=0e48832`。
环境：Xvfb `:118` 1440x900x24，CPU 光栅（`VIVA_SOFTWARE_RENDERING` 默认软件渲染）。
连接：本机保存的 4 个数据库 profile，本次用 MySQL `192.168.113.46`（tgfsom）与 Redis `192.168.113.47`，只读浏览。

## 观察与结论

| # | 项 | 结果 | 证据 |
| --- | --- | --- | --- |
| U1 | 动作行分组 | PASS | 04/05：视图｜行｜导出（Redis 视图｜键｜过滤）以竖线分隔 |
| U3 | Redis 空态文案 | PASS | 05：值面板空态「点击键名查看值 · 双击直接编辑」 |
| U5 | 统计不截断 | PASS | 04：面包屑居左可省略，统计居右独立显示 |
| U7 | Redis 删除合并 | PASS | 05：未勾选「删除键」，勾选后变「删除选中 (1)」，无并列第二按钮 |
| U8 | F5 刷新 | PASS | 数据页按 F5 后查询重跑、数据保留 |
| U9 | 值面板联动 | PASS | 05：点键名后下方显示 `audit_log_output · string · 无` 与 Key/Type/TTL/Value 行 |
| U4 | 页签标题品牌名 | **FAIL（本 deb 为修复前版本）** | 页签显示 `113.46 — mysql` 小写；修复 `databaseTabTitle` 后已重新触发 CI |
| U2 | 表头漏斗预填列 | **FAIL（本 deb 为修复前版本）** | 点漏斗打开「快速筛选」模式，未预填列条件；修复 `openHeaderBrowserFilter` 补 `filterMode=columns` 后已重新触发 CI |

U4/U2 在本轮实机验证中发现并已修复（`database_tabs.go`、`database_view_page.go`），
修复后 `go test ./internal/workbench -run TestDatabase` 通过；需下一轮 CI 包复验这两项。

未覆盖：破坏性写入门禁、生产解除计时、SSH 隧道、表格横向滚动极窄窗口（headless 单测覆盖，实机未演练）。
