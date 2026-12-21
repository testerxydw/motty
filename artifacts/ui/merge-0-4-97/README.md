# 上游 v0.4.97 合并的实机验收

Captured：2026-12-21。

CI 构建并校验后安装的 deb 在 Xvfb `:121` 虚拟屏幕中运行（1440x900x24，
`VIVA_SOFTWARE_RENDERING=1`，未触碰前台桌面），使用一次性
`HOME`/`XDG_*`/`MOTTY_DATA_DIR`。合并提交 `c369cf92`
（upstream `2cd1657b` = 0.4.97，45 提交，含 0.4.95/0.4.96 两个发布点）
+ test-deb 引脚同步 `fa2910b9`。本次合并零冲突；数据沿用 0.4.94
批次保存的「验证库」profile，验证跨版本配置兼容与新选择器结构
（上游 b610b66c 为选择器加入会话切换模式）。

| 文件 | 状态 |
| --- | --- |
| [01-launch-database-page-1440x900.png](01-launch-database-page-1440x900.png) | 0.4.97 启动即恢复数据库页：上次保存的「验证库」profile（127.0.0.1:3306）原样保留，跨 0.4.94→0.4.97 配置兼容 |
| [02-picker-database-group-folded-1440x900.png](02-picker-database-group-folded-1440x900.png) | Ctrl+T 新标签页选择器：「数据库」组头（计数 1）默认折叠，位于「本地终端」下方——0.4.94 修复的适配点在 0.4.97 树结构下继续生效 |
| [03-picker-open-profile-tab-1440x900.png](03-picker-open-profile-tab-1440x900.png) | 展开组并点选「验证库」：以嵌入标签页打开，连接失败（本机无 MySQL，边界态），标签页与失败提示正常 |
| [04-picker-search-profile-1440x900.png](04-picker-search-profile-1440x900.png) | 搜索「验证」：命中折叠组内行「验证库 · 数据库 · 127.0.0.1:3306」 |
| [05-escape-back-to-tab-1440x900.png](05-escape-back-to-tab-1440x900.png) | Escape 关闭选择器：回到数据库标签页，应用保持稳定 |

## Verification

- Motty revision：合并提交 `c369cf92`（两个 parent：fork `b1f6f4ad` ×
  upstream `2cd1657b`）+ 引脚同步 `fa2910b9`。Viva revision：
  `122329fd`（tests.yml 与 test-deb.yml 同值，与 BUILD-INFO.txt 一致；
  本地 viva 未同步到该提交，CI 侧按 pin 构建成功）。
- deb：`motty 0.4.97~test.20261221T023448Z.fa2910b98056_amd64`
  （CI `Test deb` run 50715155835），`SHA256`
  `0df36fcc84289422cec96ba7a64235454178eb13108aa6b73f217f9db8e10306`，
  `SHA256SUMS`/`BUILD-INFO.txt` 核验通过。
- 合并内容：45 个上游提交——会话切换选择器（switch_connection.go）、
  SSH/Telnet 自动日志、mRemoteNG 导入、SFTP 传输中心历史管理、
  终端网关输出折叠、AltGr/RDP 修复、界面语言文本整形等；无数据库文件改动，
  fork 适配点（appendDatabaseConnectPickerTree 两个出口、host_tree 分发、
  window_tabs 计数）合并后逐一核实仍在位。
- 数据来源：沿用本虚拟屏一次性测试数据（验证库/127.0.0.1:3306，凭据留空，
  本机无 MySQL），无真实数据库连接。
- 隐私处理：截图仅含虚拟机内一次性测试数据，无凭据、无真实主机名。
- 未覆盖项：Vulkan/硬件 GPU 渲染；会话切换模式（palette.switching）下
  数据库行的形态（该模式按上游设计只列可接管窗格的主机，数据库行
  是否应出现留待真实多标签场景验证）；真实 MySQL/Redis 连接链路；
  mRemoteNG 导入与自动日志等新功能的功能级验证。
