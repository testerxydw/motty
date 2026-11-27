# 数据库浏览器 · 实现规划（Implementation Plan）

> 分册 4/4。任务按依赖顺序拆分，标注涉及文件、验证层级与回归风险。审批通过后执行。
> 分支：`fix/database-tabs-schema`；交付目标：合并回 `main` 并推送 `https://github.com/testerxydw/motty`（推送需用户另行明确授权）。

## 0. 前置动作

- 备份/保留当前工作树脏改动；不擅自提交或推送。
- 删除诊断临时文件 `internal/workbench/database_sidebar_repro_test.go`（或转换为正式回归测试，见任务 1）。

## 1. 树可见性回归加固（核心）

**文件**：`internal/workbench/database_browser_test.go`、`internal/workbench/database_browser_page.go`、`../viva/ui/tree_paint.go`（如需）、`../viva/components/tree.go`（如需）。

- 目标：库/表两级树在浅色/深色主题下文字与 chevron 均可见、可交互。
- 用 headless 渲染嵌入数据库标签（合成 schema 行），断言：
  - `snapshot.Texts` 含 `app/users` 等标签；
  - **可见像素断言**：对应文字区域存在非背景色像素（对比度），而非仅文本存在。
  - 树行命中 ID 在可见几何内（已存在几何断言）。
- 若发现框架 `Tree` 主题缺陷（如浅色下 `Accent` 选中文字不可读），走最小 patch 到 `tree_paint.go` / `components/tree.go`，并记录证据。
- 验证：`go test -tags vivahead ./internal/workbench -run 'TestDatabase.*Schema|TestDatabaseSidebar' -count=1 -v`；`go vet`；`gofmt`。

## 2. 状态一致性与并发纪律审计

**文件**：`internal/workbench/database_browser.go`、`database_window.go`。

- 审查 `schemaSerial/browseSerial/commandSerial/generation` 覆盖所有异步回传路径；补遗漏的序号校验。
- 确认取消后旧回调不落地（新增断言测试）。
- 验证：`go test -tags vivahead -race ./internal/workbench -run 'TestDatabase' -count=1`。

## 3. Redis/MySQL 浏览框架一致性

**文件**：`database_browser_page.go`、`database_browser.go`、`database_redis_edit.go`。

- 确保 Redis 键列表、`SCAN` 游标、`InspectKey`、键编辑器与 MySQL 数据页共用工具栏/状态/预览/分页区域。
- 补 Redis 差异用例：空游标结束、`下一页` 禁用态、键值预览。
- 验证：`go test -tags vivahead ./internal/workbench -run 'TestDatabase.*Redis|TestDatabaseRedis' -count=1`。

## 4. 结构页与预览细节

- 按审批确认结构页形态（纯文本 `SHOW CREATE TABLE`，或加列式「字段/类型/键/默认」）。
- 若加列式：新增 `SHOW FULL COLUMNS FROM <db>.<table>` 或解析 `SHOW CREATE`，渲染为只读表格。
- 验证：定向 + 回归。

## 5. 回归与全套验证（按 AGENTS.md 层级）

1. 静态：`git diff --check`、`test -z "$(gofmt -l .)"`、`go vet`。
2. 定向：上述各任务定向测试。
3. 回归：`go test -tags vivahead ./... -count=1`；`make check`（如可跑）。
4. 界面：headless 截图（浅/深两主题）+ 可见像素断言；必要时 Xvfb + `VIVA_SOFTWARE_RENDERING=1` 后台虚拟屏幕，隔离环境，绝不操作用户前台桌面。
5. 构建：`go build -tags vivahead ./cmd/motty`；`tools/test-deb.sh` 打测试包，核对 `BUILD-INFO.txt`、包内二进制与 `SHA256SUMS`。

## 6. 已知回归风险（不得写成全部通过）

- `TestTheSectionToolbarsCondenseIntoIcons`、`TestSettingsEntriesOpenARealWorkspace`、全套 `go test ./...` 超时（D-Bus `PreventSleep` / 配置持久化清理）为既有不稳定项，非本次改动引入；出现时记录命令/错误/已排除原因。
- 模块代理 `proxy.golang.org` 在部分环境超时 → 使用本地模块缓存 / 配置 `GOPROXY=off` 或 vendor；不当作代码失败。
- 全量 `make check` 耗时长，可分段；耗时类项单独记录。

## 7. 交付清单

- 设计文档四份（本文档 + wireframes/interaction/business-logic）落 `docs/specs/006-database-browser/`。
- 树可见性回归测试 +（如需要）Viva 最小 patch。
- 并发/Redis/结构 相关加固与测试。
- 新测试包 `.deb`，版本遵循 `viva.toml`，元数据含 `BUILD-INFO.txt`、`SHA256SUMS`。
- 实机界面验证仅用隔离虚拟界面，并区分 代码推断 / 自动化结果 / 虚拟界面观察 三类证据。

## 8. 审批后的执行顺序建议

```
任务1（树可见性）→ 任务2（并发）→ 任务3（Redis一致）→ 任务4（结构页）→ 任务5（回归打包）
```

每完成一个任务先跑定向测试与静态检查，再进入下一个；全部完成后统一做回归与打包。