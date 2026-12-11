# Host Page Database Group — Headless Screenshots

Issue/PR: 新标签页数据库行编辑 + 主机页数据库分组
Captured: 2026-12-10.

These PNGs render the real workbench through Viva `headless.Open`, built with
`vivahead` and run with `VIVA_HEADLESS=1`. No application window was opened.
The hosts and database profiles are test fixtures; installed application data
and live connections were not used.

| File | State |
| --- | --- |
| [01-host-page-db-group-light-1400x900.png](01-host-page-db-group-light-1400x900.png) | Hosts page list with the database group after the host rows (light) |
| [01-host-page-db-group-dark-1400x900.png](01-host-page-db-group-dark-1400x900.png) | Same in the dark appearance |
| [02-host-page-db-edit-dialog-light-1400x900.png](02-host-page-db-edit-dialog-light-1400x900.png) | The edit dialog the first profile row's pencil opens (light) |
| [02-host-page-db-edit-dialog-dark-1400x900.png](02-host-page-db-edit-dialog-dark-1400x900.png) | Same in the dark appearance |
| [03-newtab-database-rows-light-1400x900.png](03-newtab-database-rows-light-1400x900.png) | The empty pane's database rows after the hosts (light) |
| [03-newtab-database-rows-dark-1400x900.png](03-newtab-database-rows-dark-1400x900.png) | Same in the dark appearance |

Verification: Motty `fix/database-tabs-schema`（未提交改动）, Viva local `../viva` HEAD.
DISPLAY: none (headless), logical viewport 1400x900, rendering scale 1.25.
Build source: local `go test -tags vivahead`（headless 截图，非 CI deb）.
Observations: 数据库分组显示在主机列表尾部，配置行带 MY/RE 徽标、状态灯与编辑铅笔；编辑弹框复用
`databaseProfileForm`；新标签页在主机行后列出数据库行，行尾铅笔打开同一编辑弹框。
Not covered: 主机页左侧分组树未显示数据库分组（避免触碰共享热点）；grid 视图不显示数据库分组。
