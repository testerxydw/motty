# Batch6 CI 验证执行手册（推送→打包→下载安装→Xvfb 截图标注）

> 配套脚本：`runbook.sh`（同目录，分阶段执行：`./runbook.sh push|watch|fetch|install|shots`）。
> 本会话无 shell 工具，以下命令**均未执行过**；按手册或脚本在有命令工具的环境补跑。
> 纪律基线：AGENTS.md §CI 等待期巡检 / §下载纪律 / §验证截图入库 / §后台虚拟屏幕验证。

## 前置事实（探查确认，非假设）
- 仓库：`/media/dp25/DATA/deb/fcitx5-deb/github/motty-gys/motty`，分支 `fix/database-tabs-schema`
- origin = `testerxydw/motty`（fork，CI 查询必须加 `-R testerxydw/motty`，默认会打到 upstream t8y2）
- upstream = `t8y2/motty`；本地 `upstream/main` 引用不存在（第 6 点合并前需先 fetch，见 `03-upstream-merge-assessment.md`）
- 本批改动：14 个代码文件 + 1 个测试文件（清单见 §1），epoch 未提升，viva 未动

## §1 提交并推送（触发 CI）

```bash
cd /media/dp25/DATA/deb/fcitx5-deb/github/motty-gys/motty
# 推送前最后自检（AGENTS.md:54-62，1-4 应无输出）
grep -n 'state\.database\.\|messages\.Database' internal/workbench/paint.go internal/workbench/vertical_tabs.go
gofmt -l internal/workbench internal/i18n
git diff --check

git add internal/workbench/database_window.go \
        internal/workbench/database_browser_page.go \
        internal/workbench/database_edit.go \
        internal/workbench/database_browser.go \
        internal/workbench/database_batch.go \
        internal/workbench/database_redis_browser.go \
        internal/workbench/database_redis_edit.go \
        internal/workbench/database_hits.go \
        internal/workbench/database_paint_tabs.go \
        internal/workbench/database_profile_draft.go \
        internal/workbench/database.go \
        internal/workbench/database_ui.go \
        internal/workbench/paint.go \
        internal/workbench/vertical_tabs.go \
        internal/workbench/database_edit_test.go \
        internal/i18n/database.go \
        docs/specs/006-database-browser/batch6/

git commit -m "db: batch6 cell-level copy/edit, write queue, tab badges

- rebuildResultColumns keeps preview selection across filter reloads (only
  clears on empty/out-of-range, clamps column)
- row context menu gains copy-cell / edit-cell (MySQL); row item relabeled
- databaseUpdateStatement gains cell mode (single-column SET, full-row WHERE)
- confirmed writes queue while a query is in flight; confirm dialog only
  clears on acceptance; post discard resets running idempotently
- MySQL runner reports EditNoRowsAffected when 0 rows match
- database tabs show kind-mapped badge; profile form gains controlled
  icon/color presets (Color/IconStyle fields activated, epoch unchanged)"

git push origin fix/database-tabs-schema
```

## §2 CI 巡检（等待期逐作业巡检纪律）

```bash
gh run list -R testerxydw/motty --branch fix/database-tabs-schema --limit 3
gh run watch <run-id> -R testerxydw/motty
# 任一作业/分片预期外失败 → 立即取日志判根因（代码 / viva 引脚 / 上游适配 / 环境）：
gh run view <run-id> -R testerxydw/motty --log-failed | tail -100
```

预期外失败根因速查：本批签名变更的调用点若有遗漏会在此暴露（编译错）；`go test ./internal/workbench` 失败重点看 `TestDatabase*`。

## §3 下载 .deb（gh CLI 优先；镜像分片兜底）

```bash
mkdir -p /tmp/motty-batch6 && cd /tmp/motty-batch6

# 首选：gh CLI（私有/认证资源走 gh，符合下载纪律）
gh run download <run-id> -R testerxydw/motty -D /tmp/motty-batch6
# 或 Releases：
gh release download <tag> -R testerxydw/motty -D /tmp/motty-batch6

# 兜底：公开 release 资产用镜像 + aria2c 分片（禁止 curl/wget 单线程）
URL=https://github.com/testerxydw/motty/releases/download/<tag>/<deb文件名>
aria2c -x16 -s16 -k1M -c "https://ghfast.top/$URL" || aria2c -x16 -s16 -k1M -c "$URL"

# 校验（必须）：
sha256sum -c SHA256SUMS     # CI 产物随附；无则与 BUILD-INFO.txt/Release 页核对
dpkg-deb -f <deb文件名> Version   # 核对版本号
```

## §4 安装

```bash
sudo apt install -y /tmp/motty-batch6/<deb文件名>   # 或 sudo dpkg -i && sudo apt -f install
which motty && motty --version 2>/dev/null || true
```

## §5 Xvfb 虚拟桌面启动（不碰前台 DISPLAY）

```bash
# 一次性配置目录，避免污染真实 ~/.config/electerm
export XDG_CONFIG_HOME=/tmp/motty-batch6/cfg && mkdir -p "$XDG_CONFIG_HOME"
Xvfb :99 -screen 0 1920x1080x24 &
sleep 1
DISPLAY=:99 motty &
sleep 6
DISPLAY=:99 xdotool search --name motty getwindowgeometry 2>/dev/null || true
```

## §6 截图清单与标注点（本批 4 点改动对应的必拍页面）

| # | 页面/操作 | 标注点（截图上加框+文字） |
|---|---|---|
| S1 | 主界面数据库 tab 栏（MySQL+Redis 各开一个连接） | **徽标**：tab 前新增 20×20 图标；MySQL=accent 色、Redis=success 色（默认 Kind 映射） |
| S2 | 数据库连接"新增/编辑"弹窗底部 | **TabIcon / TabColor 两个受控预设下拉**（新增控件；选 auto 存空） |
| S3 | 数据浏览页在单元格上**右键** | 新增菜单项 **"复制单元格 / 编辑单元格"**；原整行项标签已改为 **"编辑行"** |
| S4 | 输入筛选条件回车后**点击任一单元格** | 筛选重载后下方**预览框仍可用**（列名/长度/JSON 格式化/复制按钮不再 disabled）——修复点 |
| S5 | 右键 → 编辑单元格 | 弹窗**仅含被点列一个字段**（对照：双击仍是整行编辑） |
| S6 | 编辑后保存 → 确认 | 正常路径：影响行数提示；**WHERE 不匹配时明确报"0 行受影响"**（不再静默） |
| S7 | 制造查询在途（如点击刷新后立即编辑保存确认） | 写命令**排队受理**：确认框消失后查询结束写入仍生效（writeQueue，旧版此处会静默丢写） |

截图方式（任选其一，按在位工具）：

```bash
DISPLAY=:99 import -window root /tmp/motty-batch6/S1_tab_badges.png   # ImageMagick
# 或 DISPLAY=:99 scrot /tmp/.../S1.png ；或 gnome-screenshot
```

## §7 截图入库（强制纪律）

```bash
DEST=/media/dp25/DATA/deb/fcitx5-deb/github/motty-gys/motty/artifacts/ui/dark
mkdir -p "$DEST"
cp /tmp/motty-batch6/S*.png "$DEST/"    # 脱敏：裁掉/遮挡地址、用户名、token；压缩；不得覆盖旧图（重名加 -batch6 后缀）
```

- `artifacts/ui/dark/README.md` 照 `artifacts/headless/README.md` 结构补条目（日期、CI run id、deb 版本与校验值、每图说明）
- 交付回复给 `artifacts/...` 相对路径 + 提交号
- 竞品参照图不算验收证据

## §8 交付记录要素（AGENTS.md 要求）
CI 链接/run 编号、deb 版本与 SHA256、安装路径、每张截图对应的改动点与结果、遗留问题。
