# 上游 v0.4.94 合并 + 选择器无分组环境修复的实机验收

Captured：2026-12-20。

CI 构建并校验后安装的 deb 在 Xvfb `:121` 虚拟屏幕中运行（1440x900x24，
`VIVA_SOFTWARE_RENDERING=1`，未触碰前台桌面），使用一次性
`HOME`/`XDG_*`/`MOTTY_DATA_DIR`。从空环境启动（无主机、无主机组），
验证 0.4.94 合并（提交 `7a6ae483`）与选择器修复（提交 `b1405a73`）：
无命名主机组的新装环境里，保存的数据库资料必须出现在新标签页选择器的
「数据库」组中。

| 文件 | 状态 |
| --- | --- |
| [01-launch-hosts-page-1440x900.png](01-launch-hosts-page-1440x900.png) | 0.4.94 空环境启动：主机页空态、侧栏含「数据库」导航、数据库组计数 0 |
| [02-database-profile-saved-1440x900.png](02-database-profile-saved-1440x900.png) | 通过「添加数据库」表单保存 MySQL profile「验证库」（127.0.0.1:3306），书签列表显示 1/1 |
| [03-newtab-picker-database-group-folded-1440x900.png](03-newtab-picker-database-group-folded-1440x900.png) | Ctrl+T 打开新标签页选择器：「本地终端」下方出现折叠的「数据库」组头（计数 1）——修复前此组整个缺失 |
| [04-picker-search-reaches-folded-group-1440x900.png](04-picker-search-reaches-folded-group-1440x900.png) | 搜索「验证」：折叠组内的行被搜索命中，显示「验证库 · 数据库 · 127.0.0.1:3306」 |
| [05-picker-choice-opens-database-tab-1440x900.png](05-picker-choice-opens-database-tab-1440x900.png) | 点选搜索结果：以嵌入标签页打开「验证库 — MySQL」，连接失败（本机无 MySQL，边界态） |
| [06-connect-refused-boundary-1440x900.png](06-connect-refused-boundary-1440x900.png) | 连接失败边界态：「连接失败」+ 红字 `connection refused`，数据页/侧栏控件完整，可刷新重试 |
| [07-picker-reopen-group-still-folded-1440x900.png](07-picker-reopen-group-still-folded-1440x900.png) | 重开选择器：数据库组保持折叠（折叠状态跨开启保留，与主机组一致） |
| [08-picker-group-expanded-profile-row-1440x900.png](08-picker-group-expanded-profile-row-1440x900.png) | 点组头展开：「验证库」行（depth 1）出现在组头下，右侧地址对齐 |
| [09-picker-escape-back-to-tab-1440x900.png](09-picker-escape-back-to-tab-1440x900.png) | Escape 关闭选择器：回到数据库标签页，失败提示保留 |

## Verification

- Motty revision：合并提交 `7a6ae483`（upstream `00ef69a9` = 0.4.94 合并进
  fork）+ 选择器修复 `b1405a73`。Viva revision：`6b11b034`（tests.yml 与
  test-deb.yml 的 VIVA_REF 同值，与 BUILD-INFO.txt 一致）。
- deb：`motty 0.4.94~test.20261220T020258Z.b1405a7351cb_amd64`（CI `Test deb`
  run 50568112078 构建产物），`SHA256`
  `a056e46a8c4aea90639197832bd5abe5dd2f90166824139d7ce2381efe4a3b56`，
  `SHA256SUMS`/`BUILD-INFO.txt` 核验通过。
- 数据来源：空环境（无真实主机/主机组），profile「验证库」指向
  127.0.0.1:3306（本机无 MySQL），凭据字段留空；无真实数据库连接。
- 隐私处理：截图仅含虚拟机内一次性测试数据（验证库/127.0.0.1:3306），
  无凭据、无真实主机名。
- 未覆盖项：Vulkan/硬件 GPU 渲染；真实 MySQL/Redis 连接链路（此前
  merge-0-4-92 批次已验）；最近登录/工作区两种选择器模式下的数据库组形态。
