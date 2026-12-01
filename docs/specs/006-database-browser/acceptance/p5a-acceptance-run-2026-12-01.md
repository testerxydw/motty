# P5a 真机验收执行记录（2026-12-01）

> 执行人：严过关（Yan）· QA Engineer
> 任务：`p5a-checklist.md` 首次真实执行——用**已成功打包**的 CI 产物做下载/安装/功能/UI/性能验收，重点是暴露 6 项 CI 失败在用户层面的表现。
> 纪律：本地未执行 `go build` / `go test` / `go vet` / `make check` / `tools/test-deb.sh`；未触碰前台桌面 `DISPLAY=:0` 与真实 `~/.config`；未修改任何业务代码。

---

## 1. 产物来源与校验

| 项 | 值 |
| --- | --- |
| Workflow / Run | `Test deb` / `46585060499`（结论 success） |
| 仓库 | `testerxydw/motty` |
| Head commit | `136611a69df4294fec3cfe01c6517bed938f2107`（`136611a6`） |
| Artifact | `motty-test-deb`，18 670 694 B（zip） |
| deb 文件 | `motty_0.4.47~test.20261201T054400Z.136611a69df4_amd64.deb`，18 715 992 B |
| deb SHA256 | `e342f5296de3d95c881bc824a797fdfdb2de2dfa46ab3d09b15041176cdfc4ac`（`sha256sum -c SHA256SUMS` → 成功） |
| 包元数据 | `Package: motty`，`Version: 0.4.47~test.20261201T054400Z.136611a69df4`，`amd64` |
| 主二进制 | `./usr/bin/motty`，60 432 613 B；解包后 `sha256 = 64fd778cd4dfcc2bcd1ed3e486c731a83ebd273bce324d3b9e849025b99d3c9a` |
| BUILD-INFO | `motty_revision=136611a6…`、`motty_dirty=false`、`viva_revision=db30adab…`、`go1.26.11`、`CGO_ENABLED=0`、`trimpath`、`built_at=2026-12-01T05:44:50Z` |

结论：**下载产物与验收目标 commit 一致**，校验和通过，`BUILD-INFO.txt` 与 `SHA256SUMS` 内容自洽。

### 1.1 下载过程（如实记录）

- `gh run download` 首次失败：`productionresultssa9.blob.core.windows.net` 返回 **Bad Gateway**；重试后卡死（rc 124 / SIGTERM 137，代理 `127.0.0.1:44931` 下大文件不稳定）。
- 降级方案：`curl -L -C -` 断点续传 `https://api.github.com/repos/testerxydw/motty/actions/artifacts/15457146975/zip`（`Authorization: Bearer $(gh auth token)`），多轮 resume 至 18 670 694 B 后解压成功。

## 2. 安装方式（降级路径）

| 尝试 | 结果 |
| --- | --- |
| `sudo dpkg -i` / `apt install ./x.deb` | **不可用**：`sudo: 无法设置 no new privileges 标志`（`/etc/sudo.conf` 属主异常 uid 65534） |
| `dpkg-deb -x <deb> /tmp/p5a-root` | **采用**；解包过程报 `无法 utime`（tar 警告，非致命），`usr/bin/motty` 完整 |

因此本次为**解包直跑（degraded）**，未走包管理器注册、未走 desktop 文件/图标安装流程；`motty --version` 与桌面集成类检查未覆盖。

运行环境（一次性、隔离）：

```
Xvfb :77 -screen 0 1440x900x24 -nolisten tcp
HOME=/tmp/p5a-home
XDG_CONFIG_HOME=/tmp/p5a-home/config
XDG_DATA_HOME=/tmp/p5a-home/data
XDG_CACHE_HOME=/tmp/p5a-home/cache
MOTTY_DATA_DIR=/tmp/p5a-data
VIVA_SOFTWARE_RENDERING=1
DISPLAY=:77
/tmp/p5a-root/usr/bin/motty
```

窗口 `0x200000 "Motty" 1400x900`，全程 `import -display :77 -window root` 截图，未触碰 `:0`。

## 3. 逐项验收结果

状态说明：`PASS` 通过 / `FAIL` 不通过 / `BLOCKED` 被上游缺陷阻断 / `UNTESTED` 未覆盖（附原因）。

### 3.1 功能项

| 编号 | 验收点 | 结果 | 实测证据 |
| --- | --- | --- | --- |
| FN-01 | 新建 MySQL 连接保存成功，列表显示 `类型 · 主机:端口` | **PASS（保存）/ FAIL（打开状态文案，待复验）** | 新建 `p5a-a`（127.0.0.1:3306）保存成功，列表行显示 `mysql · 127.0.0.1:3306`；打开后标签页正文出现 `dbclient: ping MySQL 127.0.0.1:3306: dial tcp 127.0.0.1:3306: connect: connection refused`（分类错误，未泄露凭据）；但同一标签页左上角同时常驻 `已连接` → 状态与事实矛盾（见 F-05，状态位已由 `0995e8a4` 修，待新 deb 复验） |
| FN-02 | Redis 库号 0 / -1 / 16 的边界校验 | **UNTESTED** | 需要「新建 Redis 连接 + 逐值保存」的稳定坐标路径；本轮因测试连接缺陷与编辑缺陷占满时间窗，未执行 |
| FN-03 | 自定义端口在切换类型后保留 | **PASS** | 添加对话框端口填 `13306` → 切到 `REDIS` → 端口仍为 `13306`（截图 `p5a-08`）；未触发 `CustomPortKeptFmt` 提示行（该行在对话框可视区之外，未取得渲染证据） |
| FN-04 | `::1` 归一化为 `[::1]:3306` | **UNTESTED** | 需新建→保存→重开校验落库值；本轮未执行 |
| FN-05 | 规划中类型（MariaDB/PostgreSQL/SQLServer/MongoDB）拒绝保存 | **PASS（只读展示）** | 类型上下文条稳定显示「规划中的类型：MARIADB / POSTGRESQL / SQLSERVER / MONGODB」，且分段选择器只提供 MySQL/REDIS，规划类型不可选；「选中后报错」路径未构造 |
| FN-06 | 测试连接：成功/失败/超时/取消，且不产生标签、历史、落库副作用 | **FAIL / BLOCKED** | 见 §4 缺陷 D2：点击「测试连接」无任何可见状态变化，`ss` 采样（0.4 s 间隔 × 14 次）期间**无任何指向目标的 TCP 连接**（无 SYN-SENT），结果行停留在上一次的「测试已取消」 |
| FN-07 | 修改表单后旧测试结果标记过期 | **BLOCKED** | 依赖 FN-06 可用 |
| FN-08 | 密码留空不改动、可移除已保存密码 | **部分 PASS** | 编辑态密码框为空 + 占位「已保存，留空不修改」+ 「移除已保存密码」按钮存在；移除后是否真正删除 vault 密钥未验证（需重启后重开确认）；另见 F-06（无密码连接也显示「已保存」） |
| FN-09 | 保存前提示关闭旧标签、保存后关闭、仅勾选时开新标签 | **FAIL** | 提示正确：「保存后将关闭此连接的 1 个标签页，需要时请显式重新打开。」；保存后标签 `p5a-a2 — 数据库` **仍然存在**（见 D4）；「保存后打开连接」勾选后确实新开标签 ✅ |
| FN-15 | 配置写入失败时回滚且不丢草稿 | **UNTESTED** | 需注入磁盘只读/额度故障，本轮仅解包直跑，无权限构造 |
| FN-23/24 | format 30 → 31 升级；旧写者 `ErrTooNew` | **部分 PASS** | 运行期 `config.db` `meta.format = 31`、`writer = Motty 0.4.47`，记录 payload 含分裂字段 `"host":"127.0.0.1","port":3306`（截图/SQL 证据见 §5）；老二进制打开 31 库未验证 |
| FN-26 | 日志/截图/配置无凭据泄露 | **PASS** | 截图与 `config.db` 记录中只有 主机/端口/名称，无密码字段；错误文案只含类型/主机/端口 |

### 3.2 UI 项（对照 `electerm-ui/12-new-connection-form.png`、`14-db-connection-actions.png`）

| 编号 | 验收点 | 结果 | 说明 |
| --- | --- | --- | --- |
| UI-09 | 类型上下文条 + 字段顺序 | **PASS** | 顺序实测：名称 → 数据库类型 → 主机地址/端口（并排，端口窄）→ 用户名 → 密码（含眼睛、「移除已保存密码」）→ 数据库 → 传输方式 → 身份 → 使用 TLS → TLS 服务器名称 → 警告 → 只读 → 生产保护 → 保存后打开连接 → 结果行 → 页脚 |
| UI-10 | 类型选择控件 | **PASS（有偏差）** | 新增时为 MySQL/REDIS **分段按钮**（参考图为下拉）；编辑时为纯文本 `MYSQL`（不可改类型）——与设计「编辑不改类型」一致，记录为设计差异非缺陷 |
| UI-11 | 主机/端口并排与 3306 默认 | **PASS** | 主机 `127.0.0.1`、端口 `3306` 默认；端口宽约 96 px |
| UI-12 | 测试按钮与取消测试状态 | **FAIL** | 页脚 `取消 / 测试连接 / 保存连接` 存在，`保存连接` 为 Default 样式；但「测试连接」点击后按钮**不**变为「取消测试」，无进行中状态（见 D2） |
| UI-20 | 只读/TLS 警告与开关默认值 | **PASS（有 1 处文案问题）** | 黄色双行警告「只读模式不能替代数据库权限设置，仅对此连接的界面与执行门槛生效。仅在开启 TLS 时才会使用 TLS 服务器名称与证书选项。」；只读/生产保护/保存后打开连接三个开关默认关（G.1 ✅）；但「密码」占位符在**从未保存过密码**的连接上也显示「已保存，留空不修改」（F-06） |

### 3.3 G 系列点检

| 项 | 结果 | 证据 |
| --- | --- | --- |
| G.1 只读默认关 | PASS | 编辑/新建对话框三个开关均为关态 |
| G.5 编辑不回填密码、占位「已保存，留空不修改」 | PASS（附 F-06 文案问题） | 密码框为空、占位文字与设计一致 |

### 3.4 性能（PERF-01/02）

| 指标 | 目标 | 实测 | 结论 |
| --- | --- | --- | --- |
| 打开连接（点击 → 标签渲染） | ≤ 2500 ms | **< 300 ms**（0.3 s 处首帧已见新标签与内容区） | PASS（连接失败路径，未含真实鉴权与元数据拉取） |
| 测试连接出结果 | ≤ 2000 ms，硬超时 5 s | 无请求发出 | **BLOCKED**（D2） |
| 取消后 UI 响应 | ≤ 300 ms | 采样分辨率 0.25–0.4 s，无法给出 ≤300 ms 结论 | UNTESTED（采样精度不足） |
| 取消后进程内存释放 | ≤ 1000 ms | — | UNTESTED |
| 常驻内存增量 | ≤ 16 MB | — | UNTESTED：本机沙箱 PID 命名空间看不到被测进程，`/usr/bin/time -v` 需在同一前台会话启动，本轮不可得 |

限制说明：Xvfb 软件渲染（`VIVA_SOFTWARE_RENDERING=1`）、无 GPU、无真实数据库，性能数字仅供量级参考，不能替代真机 GPU 结论。

## 4. 缺陷观察（用户层）

### D1（对应既有 CI 失败 1）编辑同名连接保存 → 红字「已存在同名的数据库连接」，无法保存

复现：数据库页 → `p5a-a` 行 → 铅笔 → 不改任何字段 → 「保存连接」。
实际：对话框内出现红色 `已存在同名的数据库连接。`，对话框不关闭，记录未变。
预期：保存成功（同名但同一记录应更新）。

根因（`136611a6`）：

- `internal/workbench/database.go:252-253` 只把当前编辑对象写进 `draft.ProfileID` / `draft.Editing`；
- `internal/workbench/database_profile_draft.go` 中 `ProfileID` 仅 :14 处声明，**全包无任何地方把 `ProfileID` 赋给 `draft.Profile.ID`**；
- `internal/workbench/database.go:303` 于是认为 `draft.Profile.ID == ""`，生成新 ID；
- `internal/workbench/database_save.go:31-36` 用 `entry.ID == draft.Profile.ID` 找不到旧记录（`previousIndex = -1`）；
- `internal/workbench/database_save.go:48-52` 的重名检查以空 ID 参与比较，把自己判定为「另一个同名连接」。

已修复情况：工作区 HEAD `50641041 fix(database): resolve P5a CI test regressions` 新增
`internal/workbench/database_profile_draft.go:114-117`（`profile.ID = draft.ProfileID`），与本根因吻合。**需要在重新打包的 deb 上复验。**

### D1b（同一根因的新增用户层后果）编辑改名保存 → 追加一条新记录，不更新旧记录

复现：`p5a-a` 改名 `p5a-a2` 保存（成功）；再次把 `p5a-a2` 改名 `p5a-a3` 保存（成功）。
实际：列表从 2 行变 3 行、再变 4 行；`/tmp/p5a-data/config.db` 出现 **三个不同 ID** 的记录：

```
database_ebd09f10b4e422c3 → p5a-a
database_7a6aacf3c15714a9 → p5a-a2
database_78358a4d20dfe12c → p5a-a3
```

用户视角：每编辑一次就多一条重复连接，旧连接永远存在（截图 `p5a-01`、`p5a-05`）。
次生影响：vault 密钥名基于新 ID（`databaseSecretName(profile.ID)`），旧密码密钥成为孤儿；`closeDatabaseWindowsForProfile` 用的也是新 ID，因此旧标签永不命中（见 D4）。

### D2（对应既有 CI 失败 2）测试连接：点击无任何反馈，且测试请求未发出

复现（新建与编辑对话框各一次）：填 名称 `p5a-t`、主机 `10.255.255.1`、端口 `3306` → 点「测试连接」。

实测：

1. 0.45 s / 1.0 s / 1.5 s / 2.3 s / 3.3 s / 4.5 s / 5.3 s / 5.9 s / 6.7 s 连续抓帧：页脚按钮**始终**是「测试连接」，没有「取消测试」，没有「正在测试…」，没有任何新结果行；
2. 同期间 `ss -tan` 采样 14 次（0.4 s 间隔，共 5.6 s）：**没有任何指向 `10.255.255.1:3306` 的连接**（连 SYN-SENT 都没有），说明测试请求根本没发起；
3. 结果行停留在**上一次会话**的「测试已取消」——即使关闭对话框（取消）后重新打开同一连接，该行依旧残留（对话框打开时未重置结果状态）。

用户结论：「测试连接」按钮是死的——点了没反应，也没有「正在测试/取消测试」可点。
（对照：同一页脚的「取消」「保存连接」点击均正常生效，排除整体鼠标事件失灵。）
成因（见 §8）：「一次点击被投递两遍」，第二遍立刻取消了自己；「重开对话框仍显示测试已取消」同样是复验时又点了一次按钮所致，不属表单状态未重置。

### D4（对应既有 CI 失败 4）保存编辑后旧标签页不关闭

复现：保持 `p5a-a2 — 数据库` 标签打开 → 编辑该连接 → 保存。
实际：保存成功（生成 `p5a-a3` 新记录），标签 `p5a-a2 — 数据库` **仍然存在**且未被替换/关闭。
提示侧是正确 的：「保存后将关闭此连接的 1 个标签页，需要时请显式重新打开。」（截图 `p5a-04`）
根因同上：`closeDatabaseWindowsForProfile(draft.Profile.ID)` 传入的是新 ID，旧标签所属 ID 不同。

### F-05 标签页状态文案与事实矛盾（状态位部分已修，正文回显仍待定）

实际（首轮 deb）：两个数据库标签页左上角都常驻「已连接」，而正文中央同时显示
`dbclient: ping MySQL 127.0.0.1:3306: dial tcp 127.0.0.1:3306: connect: connection refused`
（本机 `ss -tlnp` 确认无 3306 监听）。用户会误判为连接成功。
修复（`0995e8a4`）：三处渲染点统一到 `connectionStatus()`（连接中 → 连接失败（`connectError` 优先，danger）→ 已连接 → 未连接），失败分支显式清空 `w.client`，概览页行标题改为「连接状态」。
残留（一条）：失败时正文仍回显原始 `dbclient: ping …` 文本，与「只给分类、不回显原文」的口径不一致；改动牵动 `database_test.go` 对 `connectError` 的断言，范围由 team-lead 定（见 §8）。

### F-06 密码占位符误导：从未保存过密码的连接也显示「已保存，留空不修改」

`p5a-t` 保存时密码为空，重开编辑仍显示「已保存，留空不修改」+「移除已保存密码」。
建议：按 `profile.CredentialID == "" && vault 无该密钥` 切换为「未保存密码」类占位，并隐藏移除按钮。

### F-07 `Ctrl+W` 不关闭标签，而是把窗口隐藏到状态区（**已澄清，非缺陷**）

现象：在数据库标签页上按 `Ctrl+W`，窗口整块变黑（`Map State: IsViewable`，进程仍在），约 30 s 后一次鼠标点击又恢复显示；标签未被关闭。
澄清：应用自身日志给出解释——

```
2026/12/01 14:58:15 motty: window hidden to the status area; the program keeps running
```

即 `Ctrl+W` 触发的是「隐藏到状态区」的既有行为，黑屏是隐藏窗口的空表面，点击后重新显示，**不是渲染卡顿或主循环停摆**，本轮不计为缺陷。
遗留待确认（非本切片阻塞）：`Ctrl+W` 在「有标签页 + 有编辑器焦点」的上下文中究竟应「关标签」还是「隐藏窗口」，属全局快捷键约定问题；与之相对，标签页「×」在当前构建里命中区偏小（见 F-08），用户实际更可能依赖快捷键关标签，建议产品侧确认优先级。

### F-08 标签关闭按钮「×」命中区域过小

多次按视觉中心点击 `×` 只弹出标签 tooltip，未关闭标签（需精确到 1–2 px）。可用性风险。

## 5. 证据文件

截图目录：`docs/specs/006-database-browser/acceptance/screenshots/`（脱敏：仅 127.0.0.1 / 10.255.255.1 与连接名称，无凭据）

| 文件 | 内容 |
| --- | --- |
| `p5a-01-library-duplicate-rows.png` | 库页 4 行：`p5a-a` / `p5a-a2` / `p5a-a3` / `p5a-t`（D1b 重复记录） |
| `p5a-02-add-form.png` | 添加数据库完整表单（类型上下文条、分段类型、主机/端口并排） |
| `p5a-03-edit-dialog-top.png` | 编辑态顶部（类型纯文本、密码占位、移除已保存密码） |
| `p5a-04-edit-bottom-warning-tabs.png` | 编辑态底部（三开关默认关、黄色警告、关闭 1 个标签页提示） |
| `p5a-05-save-created-duplicate.png` | 改名保存后：新增 `p5a-a3` 行，旧 `p5a-a2` 仍在，标签未关闭（D4） |
| `p5a-06-db-tab-connect-refused.png` | 标签页连接失败文案（FN-01） |
| `p5a-07-test-result-line-canceled.png` | 结果行残留「测试已取消」（D2） |
| `p5a-08-port-kept-after-kind-switch.png` | 13306 端口在 MySQL→Redis 切换后保留（FN-03） |
| `p5a-09-tab-open-before-edit.png` | 「有打开标签时编辑」的初始现场 |

运行期配置证据（只读 SQL 抽查，未修改）：

```
meta:            format = 31 | writer = Motty 0.4.47
database-profile: database_ebd09f10b4e422c3 {"name":"p5a-a","host":"127.0.0.1","port":3306}
database-profile: database_7a6aacf3c15714a9 {"name":"p5a-a2", ...}
database-profile: database_78358a4d20dfe12c {"name":"p5a-a3", ...}
```

## 6. 未覆盖项与原因

| 项目 | 原因 |
| --- | --- |
| 真实 MySQL 连接（`192.168.115.67:13306 / tgfsom`） | 本轮环境无外网/无该实例路由，且禁止把凭据写入文件；只做了本机 127.0.0.1 失败路径 |
| FN-02 / FN-04 / FN-07 / FN-15 / FN-23-24 升级与 ErrTooNew | 时间窗与故障注入条件不具备（`sudo` 不可用、需老二进制、需磁盘故障） |
| PERF 内存与取消耗时 | 沙箱 PID 命名空间看不到被测进程；采样精度 0.25 s 不足以判定 300 ms |
| 桌面集成（desktop 文件、图标、`motty --version`） | 未走 `dpkg -i`，解包直跑 |
| UI-20 深色对比度像素级评估 | 仅做人工视觉判断 |

## 7. 结论与建议

1. **本产物（`136611a6`）不能作为 P5a 可交付版本**：编辑保存链路（D1/D1b/D4）与测试连接（D2）在用户层均不可用，其中 D1b 会产生重复连接数据。
2. D1/D1b/D4 为**同一根因**（`draft.Profile.ID` 未从 `form.editing` 传递），HEAD `50641041` 已包含对应修复（`database_profile_draft.go:117`）。建议先合入该修复并重新打 deb，再用本记录第 3 节的同一套步骤复验。
3. D2 需要对「启动测试」路径单独复验：修复后应能看到「正在测试…」→ 可点「取消测试」，且有真实 TCP 连接尝试（可用 `ss` 观测 SYN-SENT）。
4. F-06（密码占位）已由 `4b64725c` 修复、F-05 的状态位已由 `0995e8a4` 修复，两者待新 deb 复验；F-05 残留的「正文回显原始错误」是否纳入本轮由 team-lead 定范围。
5. F-07 已由应用日志澄清为「`Ctrl+W` 隐藏到状态区」的既有行为（非缺陷），只需产品确认快捷键语义；F-08（标签「×」命中区偏小）建议单独建可用性单。

**路由：ENGINEER**（阻塞项 D1/D1b/D4/D2 已有对应修复待打包复验；F-06 与 F-05 状态位已修，仅余「正文回显原始错误」待定范围）。

---

## 8. 复验状态（与工程师并行，2026-12-01 晚）

工程师已给出四处提交，**均只在本地、尚未 push 到 CI**，因此本轮无法产出对应 deb 做真机复验：

| 提交 | 内容 | 覆盖本记录的哪些结论 |
| --- | --- | --- |
| `50641041` | `database_profile_draft.go:114-117` 补 `profile.ID = draft.ProfileID` | D1、D1b、D4（同一根因） |
| `4b64725c` | 测试按钮改为单次派发（命中分发 + `requireName=false` + 顶部固定结果块 + `requestDatabaseFormRepaint()`）；密码占位改为查 `vault.Names()` | D2、F-06 |
| `e567ca91` | 本记录的验收文档与 3 条回归用例入库（`database_p5a_test.go` +175 行） | 固化上述结论的 CI 防线 |
| `0995e8a4` | 三处渲染点统一到 `(*databaseWindow).connectionStatus()`；连接失败分支显式 `w.client = nil`；概览页行标题由「已连接」改为新三语键 `ConnectionState`（Connection / 连接状态 / 連線狀態） | F-05 的**状态位部分**（正文回显原始错误仍在，见下） |

**状态块位置确认**（供复验对位）：测试结果 + 保存错误所在的 Column 位于 `dialog.Body` 最上方、**滚动区之外**，仅当 `form.testing || testResult != None || dialogError != ""` 时声明，因此「编辑带标签但未测试」的对话框布局与首轮 deb 一致；`dialogWarning`（关闭标签黄字）位置未动，仍在滚动列底部、`OpenAfterSave` 之后（仍在折叠线以下，需要滚动可见）。

**F-05 收窄为一条**：状态位已由 `0995e8a4` 修复，剩余问题仅「正文仍回显原始 `dbclient: ping …` 文本」，与 P5a「只给分类、不回显原文」口径不一致；因 `database_test.go:74-78` 断言 `painted.Value == w.connectError`，改动需同步测试断言，是否纳入 P5b 由 team-lead 定。
复验判读变化：概览页该行标题现在是「连接状态」，失败时应读作「连接状态: 连接失败」——**不要按旧的「已连接: …」判读**，截图 diff 出现这处变化属预期。

D2 的成因经工程师复核后**修正**为：一次点击被投递两遍（`.Hit(...)` 的分发 + `.Clicked()` 的 `c.After`），第二遍直接 `cancelDatabaseTest()`，所以既看不到「正在测试…」也抓不到 SYN-SENT，结果行留下「测试已取消」。这也解释了本记录中「关闭对话框再打开仍显示测试已取消」——不是表单未重置，而是复验时又点了一次按钮、再次生成了取消结果；原判断已撤回。

已按分工把回归用例落到 `internal/workbench/database_p5a_test.go`（未运行，交由 CI）：

- `TestDatabaseEditSaveKeepsIdentityAndClosesItsTabs`：编辑改名保存后 `len(profiles)` 不变、ID 与顺序不变、旧标签数归 0、vault 中数据库密钥仍为 1 条且挂在原 ID 上；
- `TestDatabaseTestButtonDispatchesOncePerClick`：一次点击=开始（`testing` 真、`Running`、且请求了重绘），二次点击=取消，三次点击=重新开始并最终成功——直接钉住「双投递」回归；
- `TestDatabaseTestConnectionNeedsNoBookmarkName`：无名称时「测试连接」仍可执行，保存仍要求名称。

复验前置：`git push` → 重跑 `Test deb` → 用第 2 节同一套环境（全新 `MOTTY_DATA_DIR`）执行：

1. 新建对话框**不填名称**、只填 `10.255.255.1:3306` → 点「测试连接」：按钮立刻变「取消测试」、顶部出现「正在测试…」，且 `ss -tan | grep 10.255.255.1` 能看到 `SYN-SENT`；
2. 再点一次（此时是「取消测试」）→ 结果行「测试已取消」、按钮回到「测试连接」，之后不再自己变回去；
3. 编辑既有连接连点页脚中间按钮两次 → 应为「开→关」，不再静默；
4. 留空密码保存后重开编辑 → 无「已保存，留空不修改」与「移除已保存密码」；有密码的则两者都在；
5. 编辑带打开标签的连接保存 → 标签数归 0、列表不新增行、旧 ID 原位；
6. 打开一个连不上的连接 → 标签页状态位应为 danger 的「连接失败」，概览页该行为「连接状态: 连接失败」（`0995e8a4` 的预期变化）；正文是否仍回显原始 `dbclient: ping …` 文本，按 `0995e8a4` 之后的口径记录（当前仍是回显）。
