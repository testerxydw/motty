# P5a 切片 · deb 安装后验收清单

> 对齐对象：`docs/specs/006-database-browser/alignment-plan.md`（E 节 FN-*、F 节 UI-*、D.1 节 PERF-*）。
> 覆盖范围：P5a —— 能力注册表、地址/端口分离、保存协调器、测试连接状态机、configFormat 30→31。
> 维护人：QA（严过关）。每次验收复制本文件为带日期的记录再填写。

## 0. 口径（必读）

- **单张截图只证明当时可见状态**，不能证明根因，也不能替代功能结论。
- **CI 测试通过 ≠ 真机验收**：CI 是 headless 环境的单元/集成测试；本清单是安装真实 deb 后在真实数据库上的验证，两者缺一不可。
- 本轮不做图形自动化断言；截图仅作视觉对齐与留证。
- 凭据纪律：本文档与所有截图、日志、配置导出中**不得出现**密码、令牌、完整 DSN。测试实例凭据从用户配置读取（electerm 参照：`~/.config/electerm`），不写入任何文件。
- CI 已知失败基线不因本次改动改判：Windows workbench 编译失败（`recordingDesktop` 重复声明，上游既有）与 Linux 8 项 workbench 基线失败（见 §1.3）既不算全绿也不算新回归。

## 1. CI 阶段

### 1.1 触发方式

- 分支推送：当前工作分支 `fix/database-tabs-schema` 推送即触发 `Test deb` 工作流（`.github/workflows/test-deb.yml`），产出 artifact `motty-test-deb`。
- 全量测试：`Go tests` 工作流（`tests.yml`）随 PR / push main 触发；PR 可用 `workflow_dispatch` 手动触发 `Test deb`。
- 标签：`db-v*` 标签触发打包（不上游 release 管线）。
- 建议分支命名：`fix/database-p5a-<主题>`（沿用现有 `fix/` 前缀惯例）；若沿用 `fix/database-tabs-schema` 亦可，但请勿与本切片混提交。
- Viva 固定版本：CI 与本地构建必须同一 `VIVA_REF`（当前 `db30adaba6f955b98645d352b45d71643f09ed85`）。

### 1.2 预期通过项

CI 修复 P5a 编译与回滚缺陷之后（见 §1.4），以下测试必须全绿；出现新的失败一律按回归处理，不得引用基线解释：

| 测试（`internal/workbench/database_p5a_test.go`） | 断言要点 |
| --- | --- |
| TestDatabaseCapabilitiesRegisterAvailableAndPlannedKinds | 可用类型恰为 MySQL/Redis；四类规划类型不可用；默认端口 3306/6379；未知类型回落不崩溃 |
| TestDatabaseDraftNormalizationSplitsAndValidatesAddresses | IPv4/裸 IPv6/带方括号 IPv6 规范化为 `host:port`（IPv6 加方括号）；`host:port` 兼容输入与端口字段的优先级；空端口回落默认；非法主机/规划类型/Redis 负编号/超长用户名分别拒绝 |
| TestDatabaseDraftMigratesLegacyHostIDToJumpHost | 旧 `host_id` 在保存时迁移为 `jump_host_id` |
| TestDatabaseAddressHelpersAgreeWithEachOther | `databaseAddressFor`/`databaseSplitAddress`/`validDatabaseAddress` 三者自洽；70000、0、`::1:3306` 等拒绝 |
| TestDatabaseProfileP5aFieldsSurviveTheStore | Host/Port/JumpHostID/Groups/Tags/Color/IconStyle/Favorite/LastOpenedAt 经存储 round-trip 无损；记录载荷含 `jump_host_id`/`groups` 且不含 `password` |
| TestDatabaseProfilesDecodeLegacyAndSplitEntries | 仅 `address` 的旧条目与 Host/Port 新条目、半迁移条目都能解码，派生地址一致 |
| TestDatabaseProfilesUpgradeFromThePreviousFormat | format 30 写入的配置被 31 打开、保存升级；升级后旧 writer（30）读取报 `ErrTooNew`（FN-23/24） |
| TestDatabaseSaveCoordinatorSavesSplitHostPortAndSecret | 保存后 Host/Port/派生 Address 落库、vault 存密、选中态与 lastSaved 同步、密码编辑器清空 |
| TestDatabaseSaveCoordinatorRollsBackWhenTheVaultFails | vault 在 commit 前失败：对话框不关、错误可恢复、既有书签不被误删、草稿保留 |
| TestDatabaseSaveCoordinatorRollsBackWhenTheStoreFails | 配置写失败：内存 profile 与选中态回滚，vault 补偿回旧密文（FN-15） |
| TestDatabaseSaveCoordinatorRemovesThePasswordWhenAsked | 勾选移除密码后 vault 密文删除、profile 本体保留 |
| TestDatabaseTestConnectionReportsSuccessAndNeverEchoesSecrets | 成功状态、会话收尾、客户端关闭；结果文案不含密码与主机地址 |
| TestDatabaseTestConnectionClassifiesTimeoutAsFailure | 超时归类为失败并显示 5 秒超时文案 |
| TestDatabaseTestConnectionCancelIsIdempotent | 取消幂等；旧 goroutine 收尾不得覆盖「已取消」 |
| TestDatabaseTestConnectionMarksChangedDraftStale | 草稿变更后旧结果显示「配置已更改」（FN-07） |
| TestDatabaseTestConnectionDiscardsResultsFromOlderSerials | 旧 serial 结果不覆盖新结果（FN-06） |
| TestDatabaseTestErrorClassificationHidesCredentials | 网络/认证/TLS/SSH/库不存在/取消/超时分类正确；任何分类不回显原始错误文本 |

既有相关测试不得回归：`internal/workbench` 内 `TestDatabase*`、`internal/i18n` 三语完整性（新键由 `TestEveryLanguageFillsEveryMessage`/`TestChineseCatalogIsTranslated`/`TestTraditionalCatalogIsTranslated` 自动覆盖）、`internal/vault`。

### 1.3 已知上游失败基线（不算新回归，也不据此宣称全绿）

- **Windows**：`Workbench (Windows, */5)` 与相关 race 分片因 `recordingDesktop` 在 `ai_desktop_test.go` 与 `desktop_shortcuts_live_test.go` 重复声明而编译失败；上游 `upstream/main` 同样存在。
- **Linux**：`Workbench (Linux, */4)` 中以下 8 项基线失败（详见 `implementation-plan.md` §13.2）：`TestHostGroupToolbarNativeSelectionAndExpansion`、`TestHostDialogNewHostKeyLostOffersForgetAllAndRecovers`、`TestCompletionWaitsForAcceptedTextToEcho`、`TestRDPLegacyTLSIsAnRDPOnlySwitch` 及同族 RDP/主机对话框/补全测试。
- 判读规则：失败用例不在上述名单内 → 新回归，必须修复或路由；在名单内 → 记录即可。

### 1.4 本切片已知待修项（CI 当前必然红，修复后才按 §1.2 判读）

1. `internal/workbench/database.go`：`databaseProfileForm` 缺 `Revision uint64` 字段，`database_test_connection.go` 多处引用 `form.Revision` 编译失败。
2. `internal/workbench/database_hits.go`：`hitDatabases` 定义被删除，但 `sidebar_pages.go:137`、`workbench.go:2330`、`icon_motion.go:594`、`chrome_test.go:178`、`database_tabs_test.go:64` 仍引用，编译失败。
3. `internal/workbench/database_save.go`：`rollback()` 在新 profile 保存、vault 于 commit 前失败时会误删列表末尾的无关书签（`TestDatabaseSaveCoordinatorRollsBackWhenTheVaultFails` 锁定正确行为）。
4. `gofmt`：`database_hits.go`、`internal/i18n/database.go` 未格式化，`Format and vet` 会失败。
5. `internal/workbench/database_ui.go`：类型切换保留自定义端口提示用 `%d` 格式化字符串变量，界面会渲染 `%!d(string=…)`（FN-03）。

## 2. 下载与安装

| 步骤 | 操作 | 期望 |
| --- | --- | --- |
| 2.1 | 在 GitHub Actions 打开本次 `Test deb` 运行，下载 artifact `motty-test-deb` | artifact 含 `.deb`、`BUILD-INFO.txt`、`SHA256SUMS`、`CONTENTS.txt` |
| 2.2 | `cat BUILD-INFO.txt` | `package_version` 与 `viva.toml` 的 `[app].version` + commit 短 SHA 一致；`motty_revision` 为被测提交；`motty_dirty=false`；`viva_revision` = CI 固定值 |
| 2.3 | `sha256sum -c SHA256SUMS` | 校验通过；校验值抄录到 §7 记录模板 |
| 2.4 | `dpkg-deb -c <deb> | grep usr/bin/motty`（或对照 `CONTENTS.txt`） | 包内二进制存在；如需比对，`cmp` 包内二进制与 CI 构建产物一致 |
| 2.5 | `sudo apt install ./motty_<版本>_amd64.deb`（或 `dpkg -i`） | 安装成功，无依赖报错 |
| 2.6 | `which motty && motty --version`（或启动后关于页） | 版本号与 BUILD-INFO 一致 |

## 3. 功能验收（对照 alignment-plan E 节）

参照连接（electerm 同款实例，凭据从 `~/.config/electerm` 读取，不写入文档）：
MySQL `192.168.115.67:13306`，库名 `tgfsom`；Redis 实例如无可临时用 `127.0.0.1:6379`（跳过对应行并在证据栏注明）。局域网 RTT 应 <5 ms，否则 PERF 阈值需重定基线（见 D.1 说明）。

| 编号 | 操作步骤 | 期望结果 | 证据 |
| --- | --- | --- | --- |
| FN-01 | 安装后启动 → 数据库 → 新建 MySQL 书签：主机 `192.168.115.67`、端口留默认 3306 后改为 13306、填库名与密码（不勾选保存后打开） | 保存成功不发起连接；配置导出中 `host`/`port`/派生 `address` 三者一致且分离持久化 | 截图 + 配置脱敏导出 |
| FN-02 | 新建 Redis 书签，库名分别填 `0`、`-1`、`16` | `0` 与 `16` 保存通过（16 由服务端验证）；`-1` 本地拒绝并提示编号不可用 | 截图 + 错误文案 |
| FN-03 | 端口改 `13306` 后切换数据库类型 | 端口保留并出现「已保留自定义端口 13306」提示，不静默覆盖；改回默认端口时提示消失 | 截图 |
| FN-04 | 主机填 `::1`、端口 3306 保存 | 配置导出显示 `[::1]:3306`；对本机实例可连接 | 配置脱敏导出 + 连接截图 |
| FN-05 | 类型下拉逐项查看 | 仅 MySQL/Redis 可选；界面上下文条列出四类规划类型并标注「规划中」，不可保存/连接 | 截图 |
| FN-06 | 用 `192.168.115.67:13306` 走测试连接四路径：成功 / 停掉实例再测（失败）/ 主机改不可达 IP + 防火墙（超时）/ 测试中点取消 | 成功显示可达与毫秒数；失败给分类原因；超时显示 5 秒超时；取消显示已取消。全程不开标签、不写历史、不落盘；旧 serial 结果不覆盖新结果 | 截图序列 + 日志分类 |
| FN-07 | 测试进行中修改任一字段后等待结果 | 显示「配置已更改，请重新测试」 | 截图 |
| FN-08 | 编辑已存密码的书签：密码留空保存；再勾选「移除已保存密码」保存 | 留空保存后 vault 密文不变、表单不回显（占位「已保存，留空不修改」）；移除后 vault 密文删除 | 配置/vault 脱敏核对 |
| FN-09 | 打开 `tgfsom` 连接 → 编辑该连接并保存（不勾选保存后打开） | 保存前提示将关闭 N 个标签；保存后旧标签关闭；勾选「保存后打开连接」才打开新标签 | 标签截图序列 |
| FN-15 | 配置写失败注入：临时把配置目录置只读（或用 CI 故障开关）后保存书签 | 保存失败提示可恢复；vault 无半写密文；旧书签/旧标签保留；恢复权限后重试成功 | 日志 |
| FN-23 | 用 format 30 旧配置文件（预先备份或构造）替换配置后启动，再正常退出 | profile/收藏/文件夹/列视角无丢失；Host/Port/JumpHostID/Groups/Tags 数组保留；文件升级为 31 | 脱敏 fixture 前后 diff |
| FN-24 | 用升级后的 31 文件回给旧构建（或用只读检查确认） | 旧 writer 报 `ErrTooNew` 拒绝，文件未被覆盖 | 日志 |
| FN-26 | 完成上述全部后做泄露扫描：`grep -rniE 'password|13306' <日志与截图目录>` 人工复核；检查配置导出与 vault | 日志/截图/配置/错误文案无密码、令牌、完整 DSN | 脱敏扫描报告 |

## 4. UI 验收（对照 `electerm-ui/12-new-connection-form.png`、`14-db-connection-actions.png`）

| 编号 | 操作步骤 | 比对要点 | 证据 |
| --- | --- | --- | --- |
| UI-09 | 新建连接向导顶部 | 类型上下文条显示「数据库类型」图标与文案；下方一行列出六类类型、规划类型标注「规划中」，与 `12` 布局一致 | `12` ↔ motty 截图 |
| UI-10 | 自上而下核对字段顺序 | 名称 / 类型 / 主机地址+端口（同一行两列）/ 用户名 / 密码 / 库名 / 传输方式（SSH）/ 身份 / 使用 TLS / 证书服务器名 / 只读 / 生产保护 / 保存后打开，顺序与 `12` 对齐 | `12` ↔ motty 截图 |
| UI-11 | 检查警示条与 TLS 联动 | 黄色只读警示与 TLS 警示存在；TLS 关闭时「TLS 服务器名称」字段禁用；密码占位「已保存，留空不修改」（新建时无占位） | `12` ↔ motty 截图 |
| UI-12 | 滚动到表单底部 | 测试连接（次级）/ 保存连接（主级）按钮布局与 `14` 对齐；测试进行中按钮变为「取消测试」且文本字段锁定、保存按钮禁用 | `14` ↔ motty 截图 |
| UI-20 | 测试中取消 / 关闭向导 / 对同一连接重复关闭标签 | 取消显示「测试已取消」；关闭向导无残留会话；重复关闭标签无异常、无重复标签 | 状态截图 + 日志 |

## 5. 性能验收（PERF-01 / PERF-02）

前置：deb + Xvfb 环境（§6），LAN RTT <5 ms（先 `ping -c 5 192.168.115.67` 记录）。每项 10 次，记录 P95。

### PERF-01 测试连接 + 正式打开

1. 打开新建连接对话框，填好 `192.168.115.67:13306` 与凭据。
2. 点击「测试连接」，秒表（或窗口事件日志）计量点击→结果出现的时间；重复 10 次，每次间隔 ≥2 s。
3. 勾选「保存后打开连接」保存，计量保存→对象树可见的时间；重复 10 次。
4. 每轮前后 `ps -o rss= -p <pid>` 记录 RSS。

| 项 | 阈值 | 实测 1 | 实测 2 | … | P95 | 结论 |
| --- | --- | --- | --- | --- | --- | --- |
| 测试连接成功 | ≤ 2000 ms | | | | | |
| 正式打开到对象树可见 | ≤ 2500 ms | | | | | |
| 硬超时 | 5 s（改不可达 IP 验证一次） | | | | | |
| 单次连接 RSS 增量 | ≤ 16 MB | | | | | |

### PERF-02 取消测试连接

1. 主机改为不可达地址（保证连接挂起超过 1 s），点击「测试连接」。
2. 立即点击「取消测试」：计量点击→显示「测试已取消」；重复 10 次。
3. 取消后 1 s 内 `ss -tnp | grep <pid>` 确认无残留 socket；日志无残留 goroutine 报错。

| 项 | 阈值 | 实测记录 | 结论 |
| --- | --- | --- | --- |
| 点击→UI 显示已取消 | ≤ 300 ms | | |
| 客户端关闭 | ≤ 1000 ms | | |
| 旧结果覆盖 | 0 条 | | |
| 残留 socket/连接 | 0 | | |

## 6. Xvfb 虚拟显示验收流程

一次性配置（不要触碰前台桌面）：

```sh
mkdir -p build
xvfb-run -a -s "-screen 0 1440x900x24 -nolisten tcp" sh -c '
  test -n "${DISPLAY:-}"
  export HOME="$PWD/build/virtual-home"
  export XDG_CONFIG_HOME="$HOME/config"
  export XDG_DATA_HOME="$HOME/data"
  export XDG_CACHE_HOME="$HOME/cache"
  export MOTTY_DATA_DIR="$HOME/motty-test"
  export VIVA_SOFTWARE_RENDERING=1
  mkdir -p "$XDG_CONFIG_HOME" "$XDG_DATA_HOME" "$XDG_CACHE_HOME" "$MOTTY_DATA_DIR"
  /usr/bin/motty
'
```

- 启动后先 `xwininfo -display "$DISPLAY" -root -tree` 确认窗口属于本虚拟显示，再输入。
- 截图只截虚拟显示根窗口或测试窗口：`import -display "$DISPLAY" -window root /tmp/p5a-<步骤>.png`。
- 截图脱敏：不得含密码框实文、完整连接串；密码框截图前先清空或遮挡。库表名、主机 IP 允许保留。
- 软件渲染（`VIVA_SOFTWARE_RENDERING=1`）结果只代表 CPU rasterizer，不写成硬件图形验证。
- 结束只清理本次启动的进程与临时目录。

### 记录模板（每次验收填一份）

```markdown
- CI 运行：<链接或 run 编号>（Go tests：通过/基线外失败清单；Test deb：通过）
- deb 版本：<BUILD-INFO package_version>；SHA256：<SHA256SUMS 值>
- 安装路径：/usr/bin/motty；安装命令与退出状态：<…>
- Xvfb：DISPLAY=<:N>，1440x900x24，软件渲染；Motty revision=<…>；dirty=<true/false>
- 功能验收：FN-01…FN-09、FN-15、FN-23/24、FN-26 各项结果（通过/失败/跳过+原因）
- UI 验收：UI-09…UI-12、UI-20 结果
- 性能：PERF-01/02 P95 与 RSS（附表）
- 截图路径：<目录>/p5a-fn01.png 等，逐张对应步骤
- 未验证项与限制：<…>
```
