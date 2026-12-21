# 上游 v0.4.98 合并的实机验收

Captured：2026-12-21。

CI 构建并校验后安装的 deb 在 Xvfb `:121` 虚拟屏幕中运行（1440x900x24，
`VIVA_SOFTWARE_RENDERING=1`，未触碰前台桌面），使用一次性
`HOME`/`XDG_*`/`MOTTY_DATA_DIR`。合并提交 `5827efa8`
（upstream `36293a5f`，含 v0.4.98 发布点 `1cbdc9d3`，19 个提交）
+ test-deb 引脚同步 `39116818`。本次合并零冲突；数据沿用 0.4.94
批次保存的「验证库」profile，验证 0.4.94→0.4.98 跨版本配置兼容。

| 文件 | 状态 |
| --- | --- |
| [01-launch-database-page-1440x900.png](01-launch-database-page-1440x900.png) | 0.4.98 启动即恢复数据库页：「验证库」profile（127.0.0.1:3306，3 小时前）原样保留，跨版本配置兼容 |
| [02-picker-database-group-folded-1440x900.png](02-picker-database-group-folded-1440x900.png) | Ctrl+T 新标签页选择器：「数据库」组（计数 1）默认折叠，位于「本地终端」下方——fork 适配点在上游新树结构下继续生效 |
| [03-picker-search-hit-1440x900.png](03-picker-search-hit-1440x900.png) | 搜索「验」：命中折叠组内行「验证库 · 数据库 · 127.0.0.1:3306」 |
| [04-database-tab-connect-refused-1440x900.png](04-database-tab-connect-refused-1440x900.png) | 点选后以嵌入标签页打开「验证库 — MySQL」，连接失败（本机无 MySQL，边界态）：红字 `connection refused`，数据/查询/结构/会话页签与「只读模式」完整 |
| [05-escape-back-to-terminal-1440x900.png](05-escape-back-to-terminal-1440x900.png) | Escape 关闭选择器回到本机终端标签页，应用稳定 |
| [06-tabmenu-rightclick-no-crash-1440x900.png](06-tabmenu-rightclick-no-crash-1440x900.png) | 在数据库标签页右键标签（上游 0.4.98 新增「定位主机」菜单项的场景）：无菜单弹出（数据库标签无注册会话）、无崩溃，应用保持稳定 |
| [07-picker-reopen-search-hit-1440x900.png](07-picker-reopen-search-hit-1440x900.png) | 重开选择器再搜「验」：命中依旧，数据库行未被 0.4.98 的选择器改动过滤掉 |
| [08-picker-recent-mode-1440x900.png](08-picker-recent-mode-1440x900.png) | 「最近登录」模式：仅列「本地终端（1 天前）」，数据库 profile 不出现在该模式（符合上游按真实登录记录过滤的设计） |

## Verification

- Motty revision：合并提交 `5827efa8`（两个 parent：`97c7aaf0` ×
  upstream `36293a5f`）+ 引脚同步 `39116818`。Viva revision：
  `972bee17`（tests.yml 与 test-deb.yml 同值，与 BUILD-INFO.txt 一致；
  本地 viva 已快进到 `d505ef27`，包含该 pin）。
- deb：`motty 0.4.98~test.20261221T055132Z.3911681842dd_amd64`
  （CI `Test deb` run 50738346887），`SHA256SUMS` 核验通过，
  `BUILD-INFO.txt` 显示 `motty_revision=3911681842dd`、
  `viva_revision=972bee17`、`motty_dirty=false`。
- 合并内容：19 个上游提交——AI 对话/终端选中内容加入助手输入框
  （上游已实现 QQ 反馈 #3688/#3689 的诉求）、SFTP Windows 另存为覆盖
  确认（viva 新 API `ApplicationHandlesOverwrite`，为此同步 test-deb
  引脚）、从会话标签页定位已存主机、可配置自动换行快捷键、RDP 重连
  尺寸、SQLite 读取/备份期间保持锁、透明终端平台模糊防护、标签栏标题
  空间预留、工作区模板支持 Telnet 主机、SSH 一次性验证码设置归组等；
  无数据库文件改动。fork 适配点（appendDatabaseConnectPickerTree 两个
  出口、host_tree 分发、window_tabs 计数、persist schema 字段）合并后
  逐一核实仍在位。
- 数据来源：沿用本虚拟屏一次性测试数据（验证库/127.0.0.1:3306，凭据留空，
  本机无 MySQL），无真实数据库连接。
- 隐私处理：截图仅含虚拟机内一次性测试数据，无凭据、无真实主机名。
- 未覆盖项：Vulkan/硬件 GPU 渲染；会话切换模式（palette.switching）下
  数据库行的形态；真实 MySQL/Redis 连接链路；SFTP 另存为（Windows
  专属行为，Linux 侧只验证不回归）；AI 选中加入输入框（无 AI 服务配置，
  仅确认菜单/入口不与数据库标签冲突）。
