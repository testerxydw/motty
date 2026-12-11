# P5a 复验记录（第二轮，deb 18ae683a）

> 执行人：严过关（Yan）· QA Engineer
> 目的：在**含 D1/D1b/D4/D2/F-05/F-06 修复**的新 deb 上复验首轮暴露的缺陷是否消失，并回归首轮通过项。
> 纪律：只做安装后验收；未本地构建/单测（`go build` / `go test` / `go vet` / `make check` / `tools/test-deb.sh` 均未执行）；未修改业务代码；未触碰前台 `DISPLAY=:0` 与真实 `~/.config`。

---

## 1. 产物与校验

| 项 | 值 |
| --- | --- |
| Workflow / Run | `Test deb` / `46597559820`（结论 success） |
| 提交 | `18ae683aa4e0d861be23212ee40b46d644553495`（`18ae683a`） |
| Artifact | `motty-test-deb`，18 673 272 B（zip） |
| deb | `motty_0.4.47~test.20261201T072047Z.18ae683aa4e0_amd64.deb`，18 720 088 B |
| deb SHA256 | `6bdd316b337cab4a019e200f86ff34eb61da19dd3dda0562d1d944a91b0aa92d`（`sha256sum -c SHA256SUMS` → 成功） |
| 二进制 | `./usr/bin/motty` 60 432 613 B，sha256 `a526cd9f03083764b72e5c85815c6dcd4fd67c3c48df32455251ceccb3aebf23` |
| BUILD-INFO | `motty_revision=18ae683a…`、`motty_dirty=false`、`viva_revision=db30adab…`、`go1.26.11`、`CGO_ENABLED=0`、`trimpath=true`、`vcs.modified=false`、`built_at=2026-12-01T07:21:25Z` |

**关于分支后续提交**：复验期间分支已前进到 `b90973b9`（= `18ae683a` + 本仓库文档/测试注释改动）与 `c9b6dfc9`（toolbar dock 分配优化 + AGENTS.md）。`git diff --stat 18ae683a c9b6dfc9` 只含 `AGENTS.md`、`toolbar_dock*.go`、本验收文档与 `database_p5a_test.go` 的注释，**无数据库行为改动**，因此本记录对 `18ae683a` 的结论对最新代码同样成立。

安装方式与首轮一致（`sudo dpkg -i` 仍被 `no new privileges` 拦截）：`dpkg-deb -x` 到 `/tmp/p5a2-root` 直跑；`Xvfb :78`（1440x900x24）+ 全新 `HOME/XDG_*/MOTTY_DATA_DIR=/tmp/p5a2-data` + `VIVA_SOFTWARE_RENDERING=1`。

## 2. 复验结果总表

| 编号 | 首轮结论 | 本轮 | 证据 |
| --- | --- | --- | --- |
| D1 同名编辑保存报「已存在同名的数据库连接」 | FAIL | **PASS** | 编辑 `p5a-a` 改名 `p5a-b` 保存成功，无红字、对话框关闭（`p5a-r2-06`） |
| D1b 编辑改名=追加新记录 | FAIL | **PASS** | `sqlite3`: 记录数恒为 1，ID 始终 `database_e8164cfa10bb73ca`，name 由 `p5a-a` → `p5a-b`（原地更新） |
| D4 保存后旧标签不关闭 | FAIL | **PASS** | 保存后标签栏为空，原 `p5a-a — 数据库` 标签已关（`p5a-r2-06`） |
| D2 测试连接「死按钮」 | FAIL | **PASS** | 见 §3.1：立刻「正在测试…」+「取消测试」，`ss` 抓到 SYN-SENT，5 s 硬超时，红字「测试超过 5 秒，已超时」 |
| D2b 取消后立即「已取消」且不自行变化 | FAIL | **PASS** | 取消后 +0.36 s 即「测试已取消」，+0.55 s / +2.74 s 复查仍为已取消（`p5a-r2-04`） |
| F-06 无密码连接显示「已保存」+移除按钮 | FAIL | **PASS** | 未保存过密码：密码框空、**无**「移除已保存密码」（`p5a-r2-07`）；保存过密码：占位「已保存，留空不修改」+「移除已保存密码」均在（`p5a-r2-08`） |
| F-05 状态位常驻「已连接」 | FAIL | **PASS（状态位）** | 打开不可达连接：2 s 时「正在连接…」→ 约 7 s「**连接失败**」（danger 红），不再常驻「已连接」（`p5a-r2-05`） |
| F-05 残留：正文回显原始错误 | FAIL | **仍存在 → 裁定移入 P5b** | 正文 `dbclient: ping MySQL: 10.255.255.1:3306: dial tcp 10.255.255.1:3306: i/o timeout` |
| FN-01 连接失败有分类文案、不泄露凭据 | PASS | **PASS** | 测试连接超时分类为「测试超过 5 秒，已超时」；标签页失败态可见；全程无密码/用户名出现 |
| FN-03 自定义端口切换类型后保留 | PASS | **PASS** | 13306 在 MySQL→REDIS 后仍为 13306（`p5a-r2-09`） |
| FN-05 规划中类型只读 | PASS | **PASS** | 类型上下文条仍显示「规划中的类型：MARIADB / POSTGRESQL / SQLSERVER / MONGODB」，选择器只有 MySQL/REDIS |
| UI-09/UI-11 字段顺序、主机/端口并排、3306 默认 | PASS | **PASS** | 名称→数据库类型→主机地址/端口→用户名→密码→数据库→传输方式；主机 `127.0.0.1`、端口 `3306`（`p5a-r2-01`） |
| UI-12 测试按钮状态 | FAIL | **PASS** | 测试中按钮变「取消测试」且「保存连接」置灰（`p5a-r2-02`） |
| UI-20 三开关默认关 / 警告 | PASS | **PASS** | 只读、生产保护、保存后打开连接默认关；黄色只读/TLS 警告仍在 |
| epoch 31 落库 | PASS | **PASS** | `meta.format=31`、`writer=Motty 0.4.47`；记录 payload 为 `host`/`port` 分裂字段 |
| vault 无孤儿密钥 | 待验证 | **PASS** | 密码从无到有时 `vault.json` 记录数 0 → 1，保存后仍为 1（键名加密不可读，仅按条数判断） |

## 3. 关键过程数据

### 3.1 D2：测试连接（不填书签名称，主机 `10.255.255.1:3306`）

`ss -tan` 采样（与截图同步，时间以点击为 0）：

| 时刻 | TCP 状态 | 界面 |
| --- | --- | --- |
| 0.53 s | `SYN-SENT 20.20.31.193:50356 → 10.255.255.1:3306` | 顶部「正在测试…」，页脚「取消测试」，「保存连接」置灰 |
| 0.87 / 1.52 / 2.27 / 3.30 / 4.47 s | 同上，持续 SYN-SENT | 同「正在测试…」 |
| 5.48 s | 无连接（已被硬超时关闭） | — |
| 6.25 s | — | 红字「测试超过 5 秒，已超时」，按钮回到「测试连接」，「保存连接」恢复 |

结论：请求真实发出（首轮是零 SYN-SENT），5 s 硬超时生效，分类文案正确，不填名称也能测试。

### 3.2 D2b：取消

| 时刻（相对点击「取消测试」） | 界面 |
| --- | --- |
| +0.36 s | 「测试已取消」（muted） |
| +0.55 s | 仍「测试已取消」 |
| +2.74 s | 仍「测试已取消」，未自行变化 |

取消 UI 响应上界 0.36 s（采样分辨率所限，无法判定是否 ≤300 ms）。

### 3.3 D1/D1b/D4：改名保存

| 步骤 | 观察 |
| --- | --- |
| 保存前 | 1 行 `p5a-a`（mysql · 10.255.255.1:3306）；标签 `p5a-a — 数据库` 打开 |
| 打开编辑 | 名称回填 `p5a-a`，类型为纯文本 `MYSQL`，密码框为空 |
| 改名 `p5a-b` 保存 | 无重复名错误；列表仍 1 行 `p5a-b`；标签栏清空（旧标签已关） |
| 库内核对 | `select id,name`: `database_e8164cfa10bb73ca|p5a-b`（ID 未变、无新增行） |

### 3.4 F-05：标签页连接状态

`打开` 一个不可达连接：2 s →「正在连接…」；约 7 s（dial 5 s 超时 + 渲染）→「连接失败」（danger），正文显示原始 `i/o timeout` 文本。

## 4. 新发现（本轮，均为轻微）

1. **结果块出现会整体下移表单**：状态块（测试结果/保存错误）只在 `testing || testResult != None || dialogError != ""` 时声明，出现时表单整体下移约 40 px。复验中两次按旧坐标点击「名称」都落到状态块上（需按新位置重点一次）。建议给状态块预留固定高度或让表单区独立滚动，避免用户输入过程中控件位移。
2. **正文错误文本多一个冒号**：`dbclient: ping MySQL: 10.255.255.1:3306: …`（`MySQL:` 后直接接地址），可读性小瑕疵；与 F-05 残留属同一处文案。
3. **不可达连接无「取消连接」入口**：连接过程中只能等 5 s 超时或点「重新连接」，属体验问题非阻塞。

## 5. CI 侧观察（供 team-lead / engineer 参考）

- `Go tests` run `46597614886`（`18ae683a`）与 `46598023454`（`b90973b9`）均被后续提交 **cancelled**，因此本轮 3 条新用例（`TestDatabaseEditSaveKeepsIdentityAndClosesItsTabs`、`TestDatabaseTestButtonDispatchesOncePerClick`、`TestDatabaseTestConnectionNeedsNoBookmarkName`）**尚未拿到一次完整的绿色结论**。
- `46598023454` 的失败详情里有一条与本切片无关但会红整包的问题：`--- FAIL: TestDebugPagePaintDoesNotAllocateOnceWarm (0.06s)`（`internal/workbench`，`-tags dev` 的 Development components 作业）。当前分支最新提交 `c9b6dfc9 perf(workbench): 减少工具栏dock局部数组逃逸…` 看起来正是针对它；`Go tests` run `46599651331`（`c9b6dfc9`）仍在跑，需等其结论。
- 建议：把「Development components」作业与主 `Go tests` 分开判读，避免 dev-only 分配测试红掉整包时掩盖数据库用例的真实结果。

## 6. 未覆盖（与首轮相同的原因）

真实 MySQL（`192.168.115.67:13306`，环境无路由且禁止落盘凭据）、FN-02/FN-04/FN-07/FN-15/FN-23-24、包管理器与桌面集成、PERF 内存与取消耗时精度。

## 7. team-lead 裁定（2026-12-01，已并入本记录）

| 事项 | 裁定 | 对本记录的影响 |
| --- | --- | --- |
| F-05 残留：正文回显原始 `dbclient: ping …` | **纳入 P5b，不阻塞本轮** | 本记录 §2 中该行保持「仍存在（不阻塞）」，不参与 P5a 判定 |
| `dialogWarning` 位于折叠线以下（需滚动可见） | **接受「滚到底可见」的验收口径**，P5b 再做常驻可见优化 | 该项由「待优化」改为**通过（附说明）**，不计缺陷 |

## 8. 复验中新增的两条观察（待工程师确认，不阻塞）

1. **「打开连接」失败态延迟 7–11 s**：两次打开同一不可达连接，标签页状态分别约 7 s / 11 s 才从「正在连接…」变为「连接失败」；而「测试连接」的硬超时在 5.5 s 内即生效。若窗口连接路径与测试连接共用 5 s 硬超时口径，这里存在不一致，需工程师确认是否另有 ping/重试预算。
2. **未定位到 `ConnectionState`（「连接状态」）行**：失败态下切到「会话」子标签，页面只显示红色「连接失败」+「会话详情」（名称 `p5a-b` / 数据库类型 `mysql` / 地址 `10.255.255.1:3306` / 数据库 `-` / 端口 `-`）+ 客户端行/服务器状态行，**没有**形如「连接状态: 连接失败」的行。工程师提到的第四个渲染点可能被条件隐藏或不在该页，请确认；若该行确应存在，则属于第四处渲染点未覆盖。

## 9. 结论

首轮 6 项阻塞点（D1、D1b、D4、D2、F-06、F-05 状态位）在本轮**全部复验通过**；D1/D1b/D4 在库层面可验证为原地更新（ID 不变、行数不变、旧标签关闭），D2 从「零请求的死按钮」变为「立刻进入测试中 + 真实 SYN-SENT + 5 s 硬超时 + 可取消」。首轮通过项（FN-01/03/05、UI-09/11/12/20、epoch 31）无回归。`dialogWarning` 按 team-lead 裁定记为通过（P5b 优化常驻可见），F-05 残留文案按裁定移入 P5b。

**路由：NoOne（阻塞项清零）。** 余下 §8 两条观察待工程师确认，均不阻塞 P5a 验收。

## 10. CI 复核与整改（2026-12-01 17:20，team-lead 代 QA 补记）

本轮 QA 与工程师均因框架网络超时中断（`PacRpcClient request timed out after 5000ms`），定位与修复由 team-lead 直接完成。§5 提到的「3 条新用例尚未拿到完整绿色结论」在此闭环。

### 10.1 归因校准（先确认失败算谁的）

`GET /repos/.../compare/ac38c121...main` 显示 main（`8fffcea`）是分支祖先（落后 253 提交），因此 PR 的 `pull/1/merge` 检出内容≈分支头，失败必须归因本分支，不是上游漂移。

### 10.2 三次运行的判定（失败用例与基线 `a85761f9` 做差集，只查差集）

| 运行 | 提交 | Go tests | Test deb | 差集结果 |
| --- | --- | --- | --- | --- |
| [46601411201](https://github.com/testerxydw/motty/actions/runs/46601411201) | `ac38c121` | failure | [46601404106](https://github.com/testerxydw/motty/actions/runs/46601404106) success | 6 项数据库回归 |
| [46608463532](https://github.com/testerxydw/motty/actions/runs/46608463532) | `a96186f1` | failure | [46608454013](https://github.com/testerxydw/motty/actions/runs/46608454013) success | 6 项清零；同时复现 sftp 崩溃 |
| [46612538044](https://github.com/testerxydw/motty/actions/runs/46612538044) | `893a288c` | failure | [46612526753](https://github.com/testerxydw/motty/actions/runs/46612526753) success | **0 项新增**（见 10.4） |

`Format and vet`、`Development components`、`Unit and integration tests`、`Race (other packages)`、`Race (heavy packages)` 在 `893a288c` 均为 success。

### 10.3 本轮修复（均已推送）

| 提交 | 问题 | 根因 |
| --- | --- | --- |
| `20f190ad` | 状态块出现导致表单下移 ~40 px（§4 第 1 条） | 状态块声明在 `ui.Scroll` 之前；移到 `Body` 末尾后滚动区顶边不再移动 |
| `6733d222` | `TestDatabaseHostReferencesBlockDeletion...` 失败：失效 SSH 主机被静默改写为直连 | `databaseHostID` 对不可解析主机返回空串，引用被抹掉；改为用 `ErrorHostUnavailable` 拒绝草稿 |
| `8051247b` | `.../redis_negative_index` 失败：Redis 库号校验被整段跳过 | 校验读 `profile.Kind`，而该字段在函数末尾才赋值；改读 `draft.Capability.Kind` |
| `8849c61d` | 3 条用例 race：Post 替身内联执行在连接 goroutine 上；vault 失败用例在 Windows 假绿 | 替身改为队列 + 由测试 goroutine 执行；失败注入改为不可用密钥库（`os.Chmod` 在 Windows 是空操作） |
| `a96186f1` | 结果投递与 teardown 竞争（读 `client.closed`） | 客户端/隧道原先用 defer 关闭、结果却已先 Post；改为先算结果→释放探针→再投递 |
| `893a288c` | `panic: nil pointer @ sftp.go:371`（两次，每次带走整个分片剩余用例） | 重接管的文件面板 `openFiles` 闭包每次调用都读 `session.files`，teardown 会置 nil；改为闭包持有 `files` |

### 10.4 `893a288c` 的残留失败（严格比对结论）

对 `893a288c` 的 13 个失败作业、53 条失败用例与基线 `a85761f9` 的失败集合做**根用例**比对：**没有一条是本轮新出现的**。基线的 54 条根用例中有 24 条（多为 `*PaintDoesNotAllocate*`）已在此期间转绿，本轮剩余 30 条全部为基线既有：

- 布局/命中：`TestChromeHasOnlyTheControlsThatDoSomething`、`TestDialogButtonsFitTheirLabelsAndSitAtTheRightEdge`（3 子例）、`TestPressingTheWordsOfAControlFocusesOrFlipsIt`、`TestHostGroupToolbarSelectionKeepsFiltersAndAddsOnlyOneRow`、`TestHostGroupToolbarNativeSelectionAndExpansion`（8 子例）、`TestHostGroupToolbarNativeOverflowAndKeyboard`、`TestToolbarDockCancelMenuAndOverflow`、`TestSFTPWindowFilterLayoutVariants`（2 子例）
- 分配：`TestChangedDesktopIdentityPaintDoesNotAllocate`、`TestLocalPaneSteadyPaintDoesNotAllocate`、`TestPaintingTheConnectionPageAllocatesNothingOnceWarm` 等 17 条（本地剖析热点指向 `toolbar_dock_ui.go:693 paintToolbarDockSide`，与并行会话在查的逃逸问题同源）
- 数据库相关仅 1 条且为基线既有：`TestDatabaseBrowserNativeDataPanelsHandleInputsAtMinimumSize`（`database_browser_test.go:558` `remote window operation did not settle`，基线 `Workbench (Windows, autocrlf, 2/5)` 同样失败）

### 10.5 §8 两条观察的答复

1. **「打开连接」7–11 s vs 「测试连接」5 s**：两条路径的超时预算本就不同，不是同一个口径。测试连接为 `database_test_connection.go:17` 的 `databaseTestTimeout = 5 * time.Second`，并同时用 `context.WithTimeout` 给 ctx 加死线；打开连接在 `database_window.go:597` 固定 `Timeout: 15 * time.Second`，ctx 无自身死线。7–11 s 是操作系统层拨号失败先于 15 s 上限落地（SYN 重传退避）造成，不是 ping/重试预算。结论：**无缺陷，口径不一致**，可在 P5b 让窗口连接复用同一连接级上限并在等待期给出可取消入口（与 §4 第 3 条合并处理）。
2. **`ConnectionState`（「连接状态」）行**：该行在 `database_sessions_page.go:29` 的概览行集合中**无条件渲染**，不在任何条件分支内，失败态只是把值渲染成 danger 文案，不会移除该行。现场未见最可能是可见性问题（概览行位于「会话详情」块之后，需滚动），非第四处渲染点缺失。转 P5b 做常驻可见优化，不计 P5a 缺陷。

### 10.6 结论修订

P5a 的数据库侧在 `893a288c` 上**无新增失败**，6 项阻塞点与首轮通过项状态不变；`Go tests` 整体仍红，原因全部为基线既有的布局/分配类失败与一条 Windows 平台用例，与本切片无关。**路由：P5a 收口；基线残留失败另开单（P5b/独立技术债），不在本切片内消化。**
