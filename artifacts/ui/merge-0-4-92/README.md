# 上游 v0.4.92 合并 + 查询页三处 UI 改动的实机验收

Captured：2026-12-19。

CI 构建并校验后安装的 deb 在 Xvfb `:121` 虚拟屏幕中运行（1440x900x24，
`VIVA_SOFTWARE_RENDERING=1`，未触碰前台桌面），使用一次性
`HOME`/`XDG_*`/`MOTTY_DATA_DIR`。向注入过的 config.db 写入
`database_open_tabs`/`database_active_tab` 后启动，验证数据库标签页
恢复，再走查询页验证三处 UI 改动。

| 文件 | 状态 |
| --- | --- |
| [01-restore-connecting-1440x900.png](01-restore-connecting-1440x900.png) | 注入保存状态后重启：8 号数据库标签页自动恢复为活动标签，右上角「正在连接…」，数据页空态提示——`restoreDatabaseTabs` 立即拨号 |
| [02-restore-tab-connected-data-1440x900.png](02-restore-tab-connected-data-1440x900.png) | 拨号完成后「已连接」，自动打开上次浏览的 `my_sequence` 表并显示 1 行数据（本页 1 行 · 总 1 行，列头/筛选/分页控件正常） |
| [03-query-page-layout-empty-1440x900.png](03-query-page-layout-empty-1440x900.png) | 需求 ① + ②：空查询页——「运行」「格式化 SQL」显示在 SQL 输入框下方的提示行（与左下 `Ctrl+Enter 运行` 同行、右对齐），「清空」紧跟「格式化 SQL」；上方动作行只剩表格操作按钮，不再并排 |
| [04-query-run-clear-results-button-1440x900.png](04-query-run-clear-results-button-1440x900.png) | 需求 ③：xdotool 输入 `SELECT 1 AS one, 2 AS two` 后点「运行」，`#1 · 成功`、1 行结果出现，动作行即时出现「清空查询结果」按钮（无结果时隐藏） |
| [05-query-results-cleared-1440x900.png](05-query-results-cleared-1440x900.png) | 点击「清空查询结果」后：结果区回到「没有查询结果」，SQL 编辑器文本保留，按钮随之隐藏 |

## Verification

- Motty revision：合并提交 `67249dcb` = upstream `de8100f0`（0.4.92）合并进
  fork；查询页 UI 改动在 CI 构建所含提交 `88eaef95`（VIVA_REF 钉住 4083c244
  与 default-model 滚动修复配对）。Viva revision：`4083c244`（与
  BUILD-INFO.txt 一致）。
- deb：`motty 0.4.92~test.20261219T021839Z.88eaef954d1f_amd64`（CI `Test deb`
  构建产物，经分片下载安装），`SHA256`
  `c6e059506a05f936348ec2a8db9e74c63a5ea216946b55c936244bd53bbce06d`，
  `SHA256SUMS`/`BUILD-INFO.txt` 核验通过（motty_dirty=false，
  vcs.revision=88eaef954d1f…）。
- 数据来源：真实 MySQL（只读模式 profile）自动拨号成功，`my_sequence`
  表可浏览；验证期间写入/删除仅限查询页测试表 `SELECT 1`，无数据变更。
- 隐私处理：五张截图入库前统一对侧栏底部连接地址（真实 IP:端口）与活动
  标签页名打黑码；凭据全程未出现在界面。
- 未覆盖项：Vulkan/硬件 GPU 渲染；清空查询结果后的持久化状态（关闭重开
  查询页）；只读模式外的写入链路。
