# Motty 编码与验证规范

本规范适用于 Motty 仓库及其本地依赖 `../viva`。目标是以最小、可验证的改动维护 Go 1.26.11 原生桌面应用，并保证界面调研不影响用户正在使用的前台桌面。

## 编码规范

- 优先修改现有文件，保持改动范围与需求一致；不为假设中的未来需求引入抽象、兼容层或功能开关。
- 遵循现有包结构、命名和 Viva 组件用法。提交前必须运行 `gofmt`，不得提交格式检查未通过的代码。
- 默认不添加注释。只有约束、原因或不变量不明显时才添加一行简短注释，不描述代码字面行为。
- `Paint` 与布局声明保持同步、无副作用，不在绘制过程中启动连接、查询、文件读写或其他后台任务。
- 界面状态与连接生命周期分离。异步任务必须保留代次或序号检查，窗口关闭、切换连接或取消任务后，旧结果不得更新新状态。
- 所有跨 goroutine 的界面更新必须通过宿主窗口的 `Post`/事件循环投递；不得直接并发修改编辑器、列表、表格、页面或其他 UI 状态。
- 释放连接、goroutine、上下文和页面资源时成对处理；关闭路径必须幂等，并验证没有遗留任务访问已关闭对象。
- 数据库标识符必须按对应数据库规则引用；筛选值使用参数绑定或安全编码，不得拼接用户输入。密码、令牌、私钥和完整连接凭据不得写入日志、测试输出、截图或提交内容。
- 持久化字段变更遵循现有配置 epoch 与兼容性规则。新增可兼容字段不得随意提升 epoch；数组结构或不兼容变更必须先阅读存储兼容性说明。
- 版本号唯一来源为 `viva.toml` 的 `[app].version`。发布标签、测试包和文档不得各自维护另一份版本号。
- 变更文案时同步所有支持语言，保持键名和占位符一致，不得只修改中文或英文单一语言表。

## 上游去耦合与合并纪律

本仓库是支持数据库功能的 fork 分支：数据库是本地扩展，其余功能尽量保持上游状态。目标是每次合上游时冲突面最小、可持续演进。

- 数据库逻辑尽量放在独立文件：`internal/dbclient/*`、`internal/workbench/database*.go`、`i18n/database.go`。不得为了复用把数据库字段塞进上游共享结构体。
- 需要修改上游共享文件时，只做"入口/适配点"的最小改动：一个 `switch` 分支、一次方法调用、一组独立 ID；不把数据库状态字段追加进上游结构体本体。
- 数据库命中 ID 抽到独立文件（如 `database_hits.go`），不与主机/上游 ID 混在同一结构体。新增 ID 不改动上游 `chrome_test.go` 的归属集合。
- 配置序列化：数据库 profile 与数组的读写、key 生成、epoch 校验收敛到独立持久化文件（如 `database_persist.go`）。上游改 `savedState` 时只留一个合并点。
- 绘制：数据库分支收敛到独立绘制文件，共享 `paint.go` 只保留分发入口，不携带数据库布局状态。
- 垂直标签顺序、激活、计数：数据库只通过 `database_tabs.go` 暴露的函数接入共享标签逻辑，不直接改共享 `activateVerticalTabAt` 的分支。
- i18n：数据库文案只在 `i18n/database.go`；共享语言表只登记数据库键的引用入口，不同步大段数据库文案。
- 合上游前执行合并冲突预检：先 `git merge-base HEAD upstream/main` 列出数据库改动触碰的共享文件，若超过准入范围则先重构去耦合，再合并。
- 数据库改动允许触碰的共享文件白名单（`internal/workbench/` 内）固定为：`paint.go`（仅绘制分发入口，不直接读 `state.database.*`）、`persist.go`（仅 schema 字段与快照/恢复调用）、`persist_records.go`（仅一条记录注册）、`workbench.go`（仅编辑器/分发入口，加一个 `State` 字段时须独占一行并保持与相邻字段的注释边界）、`window_tabs.go`、`sftp_tabs.go`、`vertical_tabs.go`、`settings_tab.go`、`settings_search.go`、`backup_ui.go`、`hosts_panel.go`（仅行语义/指针/键盘的分发点，逻辑在 `database_hosts_panel.go`；不向 `hostsPanel` 追加数据库字段，表头「+」「搜索占位符」「scope 下拉」只调用数据库文件暴露的函数）、`newtab_page.go`（仅「+」入口一处方法调用）、`menus_page.go`（仅一条菜单声明）、`tab_hover.go`（仅 `windowTabFromHit` 一处调用 `databaseTabWindowTabFromHit`）、`tab_drag.go`（仅 `popupMenuOpen` 一处调用 `databaseTabMenuOpen`）。其中标签/绘制共享文件（`window_tabs.go`、`sftp_tabs.go`、`vertical_tabs.go`、`settings_tab.go`）只调用 `database_tabs.go` 暴露的计数/激活/取窗口函数，不直接读 `state.database.*`；`paint.go` 的数据库绘制分支同样只走 `database_tabs.go`/`database_paint_tabs.go` 的分发。跨切面的数据库功能逻辑（连接关闭枚举、凭据/主机删除阻断、编辑器分发）允许保留在共享文件的最小接入点，但新增此类访问优先收敛到独立数据库文件。`i18n/i18n.go`、`i18n/terminal_tools.go` 及共享语言表只保留数据库键的引用入口或删除已迁走的键。白名单外的共享文件若被数据库改动触碰，先收敛到独立文件再合并。
- 不向共享结构体追加数据库字段，也不借用共享结构体的字段承载数据库数据：数据库行类型常量、行与配置的对应关系、侧栏视图状态均定义在 `database*.go`（如 `hostTreeDatabase` 在 `database_hosts_panel.go` 取远离 `iota` 的值，`databaseState.sidebar` 持有 scope/展开/选中/计数/菜单）。
- 不得为减少冲突而把数据库行为强塞进上游已冻结的代码路径；优先用独立文件 + 最小适配点。

### 解耦落地判定与自检（强制）

每处改动先归入下表一类再动手，归属不清即视为禁止项。判定顺序：先问"这段逻辑离开上游还能活吗"，能活就进独立文件；只有上游必须在某个分支里"问一句数据库"时才允许碰共享文件。

| 归属 | 判据 | 处置 |
|---|---|---|
| A 独立数据库文件 | 状态、语义、绘制、指针/键盘、菜单、文案组织、索引映射 | 直接写 `internal/workbench/database*.go`、`internal/i18n/database.go`，不受白名单限制 |
| B 上游共享文件的最小适配点 | 上游代码只在一个分支里调用数据库函数 | 允许，整处不超过一个 `case` 或一行调用 |
| C 共享文件承载数据库逻辑 | 向共享结构体加字段、共享文件出现 `state.database.`/`messages.Database`、共享文件里写数据库文案或布局 | 禁止；先抽到 A 再合并 |

硬规则（侧栏改造得出，后续一律沿用）：

1. **共享结构体零数据库字段。** 不向 `hostsPanel`、`hostTreeRow`、`savedState` 等上游结构体追加 `scope`/`expanded`/`selected`/`count`/`menu`/`index` 之类字段；数据库侧栏视图状态全部挂在 `databaseState.sidebar`。
2. **共享 `iota` 枚举零新增。** 不往上游 `hostTreeRowKind` 之类常量块里插值。需要新行类型时在数据库文件里用远离子 `iota` 的显式值（如 `const hostTreeDatabase hostTreeRowKind = 200`），上游将来加常量也不会撞号或让既有值漂移。
3. **行号到数据的映射必须自带校验。** 数据库行是 `panel.rows` 的连续尾巴，由 `appendDatabaseHostsPanelRows` 单点重建；查表用 `databaseSidebarRowAt` 的 `rows[at].at == i` 断言，禁止只靠下标算术推断。
4. **共享文件只出现函数调用，不出现字段路径。** `hosts_panel.go` 里不得出现 `state.database.` 与 `messages.Database`，只允许 `state.databaseSidebarXxx()` 这类入口名。
5. **键空间独立。** 数据库行/命中 ID 从独立基数起步（如 `hostsPanelDatabaseKeyBase = 1 << 20`），不与上游 ID 段重叠，也不改上游 `chrome_test.go` 的归属集合。
6. **新增字段先问 epoch。** 数据库配置新增数组字段要评估 epoch（当前 30，下一版目标 31），旧 writer 必须 `ErrTooNew`。

提交前自检（在 `motty/` 下执行，1–4 应当**无输出**，5 只应列出白名单文件）：

```sh
grep -n 'state\.database\.\|messages\.Database' internal/workbench/hosts_panel.go
grep -n 'DatabaseIndex\|hostTreeDatabase' internal/workbench/host_catalog.go
gofmt -l internal/workbench internal/i18n
go vet ./internal/workbench
git diff --name-only "$(git merge-base HEAD upstream/main)" HEAD -- internal/workbench | grep -v 'database'
```

自检不过说明逻辑还留在共享文件里：先在独立文件补出同名入口（如 `declareDatabaseSidebarRow`、`databaseSidebarPointer`），再把共享文件里的实现体删成一行调用，不要保留两套实现。

### viva 本地依赖纪律（只用不改）

- `../viva` 为只读依赖：适配数据库功能时不得改动 viva 仓库（含 gfx、base、ui、components 等所有目录）。`go.mod` 的 `replace github.com/vivaui/viva => ../viva` 仅用于本地消费，不是修改授权。
- motty 需要 viva 的新 API 或修复时：先 `git fetch` 查 viva 上游 `origin/main`，上游已有则同步上游；上游没有则先在 motty 侧规避或收敛需求，禁止随手在本地 viva 打补丁。
- viva 仓库本地禁止任何改动：`main` 只随上游同步（`git fetch` + 快进/`git pull`），不得出现本地独立提交或未推送补丁；发现本地独立提交一律回退并同步上游。
- 发现 viva 缺陷或缺失 API 时，产出 issue 提交方案交由用户提交：方案须含标题、复现步骤、期望/实际行为、环境信息（版本/平台）、建议修复方向，必要时附最小复现代码或测试；不代为提交，不本地改代码绕过。

## 下载纪律（强制）

下载 GitHub Release、CI artifacts、依赖包或工具链时统一走加速通道，不使用浏览器/单线程默认下载。

- 优先国内镜像或反代地址（如 `https://ghfast.top/`、`https://gh-proxy.com/`、`https://ghproxy.net/` 前缀拼接原始 URL；Go 模块用 `GOPROXY=https://goproxy.cn,direct`，npm 用 `registry.npmmirror.com`，Electron 用 `ELECTRON_MIRROR=https://npmmirror.com/mirrors/electron/`）。镜像失败再回落官方直连，并在记录中写明实际使用的地址。
- 一律使用分片多线程工具 `aria2c`（如 `aria2c -x 16 -s 16 -k 1M -c -d <目录> -o <文件名> <URL>`），禁止用 `curl`/`wget` 单连接拉取 GB 级或大量文件；小文本请求（API、单页 JSON）不受此限。
- 需要认证的私有资源（`gh run download`、私有 Release）镜像不可用时，用 `gh` CLI 下载，下载后仍须核对。
- 下载完成必须核对校验值：Release 的 `SHA256SUMS` 用 `sha256sum -c` 验证；CI artifacts 与 deb 核对版本、`BUILD-INFO.txt` 与包内二进制后再安装。校验失败或体积异常时删除重下，不得带疑点安装。
- 下载产物只放 `build/`、`/tmp` 或缓存目录，不入库；失败重试优先换镜像，不反复重试同一失效地址。

## 验证层级

按改动范围由小到大执行，并在结果中写明实际通过的层级。本地仅放行第 1–3 层（不产生持久构建产物）；第 4 层使用 CI 产物，第 5 层完全交由 CI，见下一节的磁盘占用分级。

1. **静态检查**（本地放行，几乎零磁盘写入）
   - `git diff --check`
   - `test -z "$(gofmt -l .)"`
   - 修改到的包执行 `go vet`。
2. **定向自动化测试**（本地放行，仅写入可清理的构建缓存，不新增持久产物）
   - 先运行与改动直接相关的测试，例如 `go test ./internal/workbench -run 'TestDatabase' -count=1`。
   - 涉及并发、连接或异步投递时，对相关包执行 `go test -race`。
3. **回归验证**
   - 工作区或跨模块改动执行 `go test ./... -count=1`。
4. **界面验证**（不在本地编译）
   - 优先使用现有 `headless` 测试验证布局、命中区域、键盘路由和文本输入；headless 测试为 `go test` 形式，属第 2/3 层，本地放行。
   - 必须运行真实图形程序时，使用 CI 构建并核对校验值后安装的 deb 中的程序，在 Xvfb 虚拟屏幕中运行；不得为界面验证在本地执行 `go build`。
   - 至少覆盖正常路径和一个边界状态，如空数据、连接失败、取消、关闭标签页或窄窗口。
   - 单张截图只能证明当时可见状态，不能单独证明根因；自动化测试通过也不能冒充真机或真实数据库验证。
5. **构建与打包**（仅 CI，本地禁止）
   - 发行构建、Debian 测试包统一由 GitHub Actions 完成；本地禁止 `go build`、`make check`、`tools/test-deb.sh`，也不在本地核对 deb 内部产物——以 CI 产物的 `SHA256SUMS` 与 `BUILD-INFO.txt` 为准。

测试超时、环境缺少依赖或结果不稳定时，不得写成“全部通过”。记录失败命令、错误和已排除原因；修复后重新运行受影响层级。

## 本地动作磁盘占用分级与 CI 构建纪律（强制，优先于上一节）

以本地磁盘占用为界划分动作。遵循「可再生物不落盘、需重复下载留 `/tmp` 且设上限」：Go 构建缓存（GOCACHE）与临时目录只在单次命令期间存在，命令结束即回收；模块缓存（GOMODCACHE）保留在 `/tmp` 复用，超过上限时整目录回收并从远端 `GOPROXY` 重新下载，不再从 HOME 播种副本。本地只保留源码与验收证据，不保留可重建缓存；编译、构建与打包产生的持久产物一律交给 CI。

- **放行**：`gofmt -l`、`git diff --check`、`go vet`、定向 `go test`、`go test ./...`、定向包 `go test -race`。这些动作不产生持久构建产物。
- **Go 缓存强制隔离（不可绕过）**：本机 `/persistent/home/dp25/.cache/go-build`（当前约 4.7G）与 `/persistent/home/dp25/go/pkg/mod`（约 1.3G）所在的持久分区已接近满，禁止任何本地 Go 命令继续写入。所有 `go` 子命令必须通过 `tools/go-guard.sh go ...` 执行；该脚本为每次调用在 `/tmp/motty-go-guard/run.XXXXXX` 建独立目录承载 `GOCACHE`/`GOPATH`/`GOTMPDIR`，结束即回收；`GOMODCACHE` 固定为 `/tmp/motty-go-guard/mod` 复用，按 `MOTTY_GOMODCACHE_MAX_MB`（默认 1536）上限回收，超限时若无其他 guard 命令在运行则清空并从远端重新下载。启动时清理旧固定目录与超过 24 小时的遗留运行目录。依赖固定走远端 `GOPROXY=https://goproxy.cn,direct`，工具链固定为本地 `/home/dp25/.local/opt/go1.26.11/bin` 并设 `GOTOOLCHAIN=local`，不下载 `golang.org/toolchain` 模块。裸跑 `go vet` / `go test` / `go env` 视为违反本节；`ci-test-deb.sh` 也必须走该入口。模块缓存复用使常规测试不必每条命令重新下载；只有超限重置才会重新拉取。
- **禁止**：`go build`（含 `go build -o`）、`make`/`make check`、`tools/test-deb.sh`、为界面验证触发的本地编译等一切产生持久构建产物的动作；其结果不得作为交付证据。
- 推送分支或标签触发 GitHub 工作流，由 CI 完成静态检查、单元测试、竞态检测、发行构建与 Debian 打包。
- 从该工作流的 artifacts 或 Releases 下载构建好的 `.deb`，核对版本、`BUILD-INFO.txt`、包内二进制与 `SHA256SUMS`，再安装到目标机器。
- 安装后本地验证为两类：**功能测试**（按验收清单走通真实业务流程）与 **UI 测试**（Xvfb 虚拟屏幕中运行 CI 产物安装后的程序，观察与截图留证）。
- 本地发现缺陷时回到代码修正并重新触发 CI，不得用本地构建产物替代 CI 产物。
- 交付记录必须写明：CI 运行链接或编号、下载的 deb 版本与校验值、安装路径、本地功能/UI 结果与截图路径。截图必须按 §「验证截图入库」提交到 `artifacts/`，交付时给出仓库内相对路径。

### CI 等待期状态巡检纪律（强制）

在等待 CI 后台任务（`gh run watch`、后台轮询、构建/打包等待）时，必须主动判断每个作业的状态，不得只等最终结论。

- 等待期间按固定间隔巡检一次运行状态（`gh run view <run-id> --json status,conclusion,jobs`），逐作业读取成功/失败/取消，而不是只看整次运行是否结束。
- 出现**任何**预期外的失败（编译、静态检查、格式、单元测试、竞态、打包），必须在该次巡检内开始定位：取失败作业日志（`gh run view --log-failed` 或 `gh api repos/<owner>/<repo>/actions/jobs/<job-id>/logs`）、判定根因属代码缺陷、viva 引脚漂移、上游对齐缺失还是环境问题，再决定整改动作。
- 分片作业（如 `Workbench (Linux, N/M)`）与矩阵作业必须逐片核对，不得因为其中一片通过就假定其余通过。
- 已经失败但被其他作业掩盖的运行，视为"未通过"，不得在等待结束时笼统汇报"CI 还在跑"。
- 整改后重新触发 CI，并在结论中写明：失败作业与步骤、失败测试/错误原文、根因判断、所改文件、重跑链接；未定位清楚的失败必须如实标注为未解决。
- 不得用本地 `go build` 复现来替代 CI 结论；本地允许 `gofmt -l`、`git diff --check`、`go vet`、定向 `go test` 等不产生持久构建产物的动作辅助定位，禁止 `go build`、`make`、`tools/test-deb.sh`。

## 数据库功能对齐的界面调研纪律

- 需要 Electerm 真实界面作为 UI 对齐参照时，允许读取本机 `~/.config/electerm` 的真实配置，但图形程序仍须在虚拟显示中启动，不得触碰用户前台桌面。
- 用 CDP 截图仅作视觉对齐证据：截图按页面/控件分区标注，不含密码、令牌、完整连接串等凭据；记录 Electerm 版本、CDP 端口、所用配置来源与截取时间。
- CDP 截图是视觉参照，不是功能或真实数据库连接验证；对齐结论需与规格文档 `docs/specs/006-database-browser/` 逐条对照。
- 数据库功能验收（提交推送触发 CI 打包、下载测试包并在虚拟屏幕验证后）允许使用本机 Motty 保存的数据库连接配置连接真实 MySQL/Redis 实例做功能测试；仅限只读浏览与非破坏性写入，破坏性操作仍走一次性测试实例。配置中的密码等凭据不得出现在截图、日志或交付记录中。

## 后台虚拟屏幕验证

### 强制边界

- 不得把 Motty、Electerm、浏览器或其他图形程序启动到用户当前前台 `DISPLAY`。
- 不得使用前台桌面的 `xdotool`、剪贴板、全局快捷键、窗口管理器或屏幕截图来操作应用。
- 不得移动、聚焦、关闭或输入用户已有窗口。即使系统允许访问前台桌面，也不能这样做。
- 虚拟屏幕中的自动化输入只能使用该屏幕的 `DISPLAY` 和明确属于测试应用的窗口 ID。
- 使用一次性配置目录、测试密钥和测试账号。禁止使用生产数据、真实云端同步或未经明确授权的破坏性数据库操作。

### 启动隔离环境

Linux 下使用 Xvfb 创建独立显示，不连接用户桌面。被验证程序使用 CI 构建并核对校验值后安装的 deb 中的可执行文件（如 `/usr/bin/motty`），不在本地编译：

```sh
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

`xvfb-run -a` 必须分配新的显示号。默认 XCB 构建在 Xvfb 中可能因缺少 DRI3 无法创建 Vulkan surface；`VIVA_SOFTWARE_RENDERING=1` 会创建真实 X11 窗口并用 CPU rasterizer 绘制，可用于后台界面验证，但不覆盖 Vulkan 或硬件 GPU。`vivagtk` 同样使用 CPU 绘制，适合验证 GTK/X11/Wayland shell，不应把这两种结果写成硬件图形验证。启动图形程序后、发送输入前，确认进程继承的 `DISPLAY` 与虚拟显示一致，并通过该显示查询窗口。若应用需要 GTK、Vulkan 或输入法，只安装和配置虚拟屏幕所需依赖，不得切换或改写前台桌面会话配置。

### 截图与输入

- 截图只截取虚拟显示根窗口或测试应用窗口，例如 `import -display "$DISPLAY" -window root /tmp/motty-virtual.png`。
- 用 `xwininfo -display "$DISPLAY" -root -tree` 等只读查询确认测试窗口；不得用 shell `xdotool`、CDP、Playwright 或其他绕过 Computer Use Runtime 的路径发送桌面输入。
- 自动化输入必须由明确绑定该虚拟显示和测试窗口的受支持工具执行；无法隔离绑定时改用 headless 测试，不操作前台桌面。
- 每次状态切换后先查看虚拟屏幕截图，再决定下一步输入，避免盲目重放可能产生副作用的操作。
- 测试结束只清理本次启动的测试进程和临时文件，不终止名称相近的用户进程。

### 验证记录

界面调研结果至少记录：

- Motty 与 Viva 的 Git revision、是否包含未提交改动。
- 使用的 `DISPLAY`、屏幕尺寸、构建标签、隔离数据目录。
- 实际执行的启动、输入、测试命令及退出状态。
- 截图路径和对应观察；明确区分代码推断、自动化结果与真实界面观察。
- 未验证项和环境限制。不得把虚拟屏幕结果表述为前台真机验证。

### 验证截图入库（强制）

界面验证与功能验收的截图必须提交进版本库，供直接查看；只留在 `/tmp`、`build/` 或本机个人目录的截图视为未产出。

- 存放位置固定为仓库内 `artifacts/` 下：headless 布局截图沿用 `artifacts/headless/`；安装后的真实图形验收截图放 `artifacts/ui/<主题>/`。截图不得放进 `build/`（已被 `.gitignore` 忽略，等于未入库），也不得只留在 `/tmp` 或本机个人目录。
- 参照类截图（竞品、设计参照，如 `docs/specs/006-database-browser/electerm-ui/`）留在所属规格目录，只作对齐依据，不算验收证据，不得用来支撑功能或 UI 结论。
- 命名：`<两位序号>-<页面或控件>-<状态>-<宽x高>.png`，例如 `01-database-connect-dialog-empty-1400x900.png`；同一结论的多张图按序号连续排列。
- 截图必须与本次验证同批生成，不得复用历史截图或他人截图凑数；同一结论的图必须来自同一次运行。
- 每个截图目录的 `README.md` 按 `artifacts/headless/README.md` 的现成结构写：验证对象与 Issue/PR 链接、Captured 日期、逐图状态表（表格内用相对链接指向 PNG）、Verification 块（Motty 与 Viva revision、`DISPLAY`/屏幕尺寸/渲染缩放、构建来源为 CI 运行编号或 deb 版本与校验值、逐图一句话观察、未覆盖项与未验证平台）。
- 交付回复必须给出仓库内相对路径（`artifacts/...`）与分支/提交号，便于直接打开查看；CI artifacts 里的截图在验收后同样要回存入库，不能只贴临时链接。
- 入库前逐张核对脱敏：不得出现密码、令牌、私钥、完整连接串、真实主机名或 IP、个人信息；连真实数据库的截图须使用测试实例或打码。
- 单图超过 2 MB 先压缩再提交；不提交录屏 GIF，动效拆成分帧 PNG 或按状态各一张。
- 截图属于验证证据，不得为“看起来更好”而修改、拼接或补拍后覆盖原图；重测产生新结论时新增一组目录，保留旧图。
