# 第 6 点：拉上游更新合并 —— 评估与执行预案

> 状态：**本次未能执行合并**（环境限制，详见 §1）。本文档给出已确认的 git 事实、合并前预检步骤、执行预案与冲突处置，供在有命令执行工具的环境下按步骤操作。
> 关联纪律：`motty/AGENTS.md` §「上游去耦合与合并纪律」、§「CI 等待期状态巡检纪律」。

---

## 1. 本次执行受阻的事实（必须如实记录）

当前会话**未暴露任何 shell / 命令执行工具**：已尝试检索 Bash / 终端类工具，工具检索确认不存在。因此下列命令**一条都未执行**：

- `git status --branch` / `git fetch upstream` / `git rev-list --left-right --count HEAD...upstream/main`
- `git merge-base HEAD upstream/main` / `git diff --stat` / `git merge-tree`（预检）
- 任何 `git merge` / `git pull`

为确保不臆造，以下 §2 的 git 事实**仅来自只读文件读取**（`.git/HEAD`、`.git/config`、`.git/refs/`、`packed-refs`、`.git/logs/HEAD`），并已明确标注来源；**任何需要执行命令才能得出的结论都标记为"未确认"**。

---

## 2. 通过只读文件读取确认的 git 事实

| 项目 | 事实 | 来源 |
|---|---|---|
| 当前分支 | `fix/database-tabs-schema` | `.git/HEAD` |
| fork remote（origin） | `https://github.com/testerxydw/motty.git` | `.git/config` |
| 上游 remote（upstream） | `https://github.com/t8y2/motty.git` | `.git/config` |
| upstream HEAD 指向 | `refs/remotes/upstream/main` | `.git/refs/remotes/upstream/HEAD` |
| 本地 `upstream/main` 引用 | **当前不存在**（loose ref 与 packed-refs 均无；packed-refs 仅有 `refs/remotes/origin/main` = `06778e3…`） | `.git/refs/`、`packed-refs` |
| 本地存在分支 | `main`、`feature/database-management`、`feature/database-electerm-ui`、`fix/database-tabs-schema` | `.git/refs/heads/` |
| 备份 ref | `refs/backups/motty-database-pre-upstream-071eb800` | `.git/refs/backups/` |
| 历史 checkout | 曾 checkout 到 `upstream/main`（仅历史记录，不代表当前引用有效） | `.git/logs/HEAD` |

**关键结论**：由于本地 `upstream/main` 引用不存在，任何合并都必须**先 `git fetch upstream`** 才能解析 `upstream/main`。本次未 fetch，故"落后上游多少提交""上游改了哪些文件""是否会冲突"三项**均未确认**。

> 提示：查 fork 的 CI / 分支状态时用 `gh run list -R testerxydw/motty`；`gh` 默认打到 upstream t8y2，必须用 `-R` 显式指定 fork。

---

## 3. 合并前预检（在有命令工具的环境执行，只读）

在 `motty/` 目录逐条执行并记录原始输出：

```sh
# 1) 工作区是否干净（有未提交改动先处理，不要在脏工作区合并）
git status --short --branch

# 2) 拉取上游（唯一写操作，仅更新远程引用，不改工作区）
git fetch upstream

# 3) 本地相对上游的领先/落后提交数（格式：本地领先  上游领先）
git rev-list --left-right --count HEAD...upstream/main

# 4) 合并基线
git merge-base HEAD upstream/main

# 5) 上游自基线改了哪些文件
git diff --stat "$(git merge-base HEAD upstream/main)" upstream/main

# 6) 本地 fork 自基线改了哪些文件
git diff --stat "$(git merge-base HEAD upstream/main)" HEAD

# 7) 冲突预检（不实际合并，观察是否出现 changed in both / conflict 标记）
git merge-tree "$(git merge-base HEAD upstream/main)" HEAD upstream/main | head -80
```

### 3.1 准入判定（对照 AGENTS.md 白名单）

把第 5 步输出中 `internal/workbench/` 下的**共享文件**挑出来，逐个核对是否在白名单内：

白名单（仅这些允许被数据库改动触碰）：
`paint.go`、`persist.go`、`persist_records.go`、`workbench.go`、`window_tabs.go`、`sftp_tabs.go`、`vertical_tabs.go`、`settings_tab.go`、`settings_search.go`、`backup_ui.go`、`hosts_panel.go`、`newtab_page.go`、`menus_page.go`。

- 若上游改动的共享文件**与本地数据库改动重叠**，且重叠处违反硬规则（共享结构体零数据库字段、共享文件只出现函数调用不出现 `state.database.`/`messages.Database`、共享 `iota` 零新增）→ **先按 AGENTS.md §「解耦落地判定与自检」重构去耦合，再合并**。
- 若重叠仅为白名单内的"最小适配点"（一个 `case` 或一行调用）→ 可直接合并，冲突手工取舍时保留两侧入口。
- 硬规则自检（在 `motty/` 执行，1–4 应无输出）：

```sh
grep -n 'state\.database\.\|messages\.Database' internal/workbench/hosts_panel.go
grep -n 'DatabaseIndex\|hostTreeDatabase' internal/workbench/host_catalog.go
gofmt -l internal/workbench internal/i18n
go vet ./internal/workbench
git diff --name-only "$(git merge-base HEAD upstream/main)" HEAD -- internal/workbench | grep -v 'database'
```

---

## 4. 执行预案（预检通过后，在有命令工具的环境执行）

```sh
# A) 合并（推荐 --no-ff 保留 fork 演进轨迹；出现冲突先停下来分析，不要盲目 --abort 或强推）
git merge --no-ff upstream/main

# B) 冲突处置：只修"入口/适配点"，保留数据库独立文件；不得把数据库字段塞进上游结构体
#    逐文件对照 §3.1 白名单与硬规则

# C) 合并后静态检查（本地放行，无持久构建产物）
gofmt -l internal/workbench internal/i18n
git diff --check
go vet ./internal/workbench

# D) 定向/全量测试（本地放行）
go test ./internal/workbench -run 'TestDatabase' -count=1
go test ./... -count=1
go test -race ./internal/workbench   # 涉及并发/异步投递时

# E) 推送触发 CI（构建、Debian 打包交 GitHub Actions；本地禁止 go build / make / test-deb.sh）
git push origin HEAD
```

### 4.1 合并后必须做的 CI 巡检（AGENTS.md 强制）

- 用 `gh run list -R testerxydw/motty` 找到本次推送触发的运行；逐作业/逐分片查看状态，不得只等最终结论。
- 任一预期外失败（编译、格式、单测、竞态、打包）当轮取日志判根因（代码 / viva 引脚漂移 / 上游适配 / 环境），整改重跑；不得笼统汇报"还在跑"。
- 从 CI artifacts / Releases 下载 `.deb`，按 §「下载纪律」走镜像 + `aria2c` 分片 + `sha256sum -c` 核对；按 §「本地动作磁盘占用分级」在安装后做功能/UI 验收，截图入库到 `artifacts/`。

---

## 5. 需要用户确认/执行的事项

1. **本次未合并**：因当前环境无命令执行工具，`git fetch`/`merge` 未执行；合并是否安全尚未确认。
2. **请在有命令工具的环境按 §3 → §4 执行**，或授权在有 shell 的会话中重试；执行时把 §3 的原始输出贴回，以便按 §3.1 做准入判定。
3. **合并时机建议**：本次 6 项改动仍处设计阶段（未实现代码），当前分支 `fix/database-tabs-schema` 上合并上游是较干净的窗口；但需先确认工作区是否干净（§3 第 1 步）。
4. **viva 只读**：上游同步若涉及 `../viva`，只 `git fetch` + 快进，不得本地独立提交或打补丁（见 AGENTS.md §「viva 本地依赖纪律」）。

---

## 6. 待确认项清单（供用户拍板）

- [ ] 是否在本次就执行上游合并（需切换到有 shell 的环境），还是等 6 项设计确认并实现后再合并？
- [ ] 合并策略：`--no-ff` 保留轨迹 vs 快进？推荐 `--no-ff`。
- [ ] 若预检发现共享文件重叠超白名单，是否授权先做去耦合重构再合并？
