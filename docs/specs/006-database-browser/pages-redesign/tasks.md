# 第二批任务清单

> 规格：`spec.md`；完成后逐项勾选并记录验证结果。

## 任务

1. [x] i18n：`DatabaseMessages` 新增键，英/简/繁三表同步。
2. [x] 数据页：删除底部分栏预览与 `browserPreview` 字段，测试字面量同步。
3. [x] 数据页：右侧 292px 检查器 + 状态行切换按钮 + 关闭/复制/编辑行。
4. [x] 数据页：检查器列/行/长度/值元信息与空态。
5. [x] 查询页：Tabs 行末查询库入口。
6. [x] 查询页：编辑器卡片（head/body/foot）+ `querySplit` 分隔。
7. [x] 查询页：删除历史/收藏下拉与清空历史按钮，清理 `historyChoice`/`favoriteChoice` 死字段。
8. [x] 查询库：840 宽，文件夹栏 + 列表 + 预览 + 底部提示/动作。
9. [x] 查询库：行结构扩展（Badge/Snippet/Meta/Statement），历史模式隐藏文件夹栏。
10. [x] 测试：更新 `database_library_test.go` 最小尺寸 hit 断言。
11. [x] 验证：`gofmt`、`go vet`、`go test ./internal/workbench -run 'TestDatabase' -count=1` 通过。
12. [x] 汇报：变更、已验证项、未验证项（检查器类型列、实机外观）。

## 结果

- `go test ./internal/workbench -run 'TestDatabase' -count=1` → ok（2.94s）。
- `go vet ./internal/workbench ./internal/i18n` → 通过；`gofmt -l` 无输出。
- 全量 `go test ./internal/workbench` 在 600s 超时，卡在与本批无关的 `notes_window_edit_test.go` / `background_test.go`，不作为回归结论。
- 未验证：真实 CI deb 上的检查器/查询页/查询库外观与交互；检查器“类型”因 `dbclient.Result` 无列类型元数据而未显示。

## 记录

- 起始日期：2026-12-02
- 代码基线：第一批未提交改动之上继续。

---

# 第三批任务清单

> 规格：`spec.md` 第 8-17 节；完成后逐项勾选并记录验证结果。

## 任务

1. [x] i18n：新增第三批键（目录统计/相对时间/清除筛选/计数/会话/收藏说明/删除影响），三语同步。
2. [x] 目录页：类型筛选改三段式按钮 + 右侧 `显示 X / 共 Y`。
3. [x] 目录页：命名分组头显示数量。
4. [x] 目录页：`LastOpenedAt` 相对时间（打开窗口时写入，0 不显示）。
5. [x] 目录页：无连接空态加添加入口；无匹配空态加“清除筛选 + 添加数据库”。
6. [x] 数据页：panelbar 筛选/排序 chip + 单条 × 移除（新增两个移除方法）。
7. [x] 数据页：状态行追加表名与筛选/排序计数。
8. [x] 结构页：状态行追加已加载的字段/索引计数。
9. [x] 会话页：工具栏（自动刷新 10 秒 + 上次成功）+ 7 项摘要 + 双表并排。
10. [x] 收藏对话框：480 宽 + 说明 + 名称/文件夹/SQL 标签。
11. [x] 删除连接对话框：四项影响清单 + 勾选后确认可用（`deleteAck`）。
12. [x] 测试：无需改断言；两处最小尺寸布局冲突按最小改动修正（收藏对话框去固定高度、会话工具栏拆行 / Switch 改图标型）。
13. [x] 验证：`gofmt`、`go vet`、`go test ./internal/workbench -run 'TestDatabase' -count=1` 通过。
14. [x] 汇报：变更、已验证项、未验证项（实机外观、结构页 engine/charset、结果头复制/导出未重复）。

## 结果

- `go vet ./internal/workbench ./internal/i18n` → 通过；`gofmt -l internal/workbench internal/i18n` 无输出。
- `go test ./internal/workbench -run 'TestDatabase' -count=1` → ok（4.27s）。
- `go test ./internal/i18n -count=1` → ok。
- 布局回归修正：`TestDatabaseNativeWindowPaintsLibraryControlsAtMinimumSize`（收藏对话框去固定高度）与 `TestDatabaseSessionsNativeMinimumWindow`（会话工具栏拆为两行、Switch 改图标型避免标签重叠）均通过。
- 未验证：真实 CI deb 上的目录页/数据页/结构页/会话页外观与交互；结构页未显示 engine/charset（`dbclient` 无元数据）；查询结果头复制/导出按规格不重复添加（现有操作行/工具栏已有同 hit）。
