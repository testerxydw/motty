#!/usr/bin/env bash
# 一次性脚本：本地静态校验 -> 提交 -> 推送触发 CI -> 下载 deb -> 校验 -> 安装。
# 只做 CI 产物链路，不在本地编译（遵守 motty/AGENTS.md 的构建纪律）。
# 用法：bash ci-test-deb.sh
# 免交互安装：sudo 需要密码时，用 SUDO_PASSWORD=<密码> bash ci-test-deb.sh；
# 已配置 sudo NOPASSWD 或以 root 运行时无需设置。
# 下载纪律：aria2c 分片 + 加速镜像，优先 gh-proxy.com，回落 ghfast.top / 官方签名直连。
set -euo pipefail

# go.mod 要求 Go 1.26.11，补齐 go/gofmt 所在路径（本地静态检查与定向测试需要）
export PATH="/home/dp25/.local/opt/go1.26.11/bin:$PATH"

REPO_DIR="/media/dp25/DATA/deb/fcitx5-deb/github/motty-gys/motty"
FORK="testerxydw/motty"
BRANCH="fix/database-tabs-schema"
WORKFLOW="test-deb.yml"
ARTIFACT="motty-test-deb"
DEST="$REPO_DIR/build/test-debs"

cd "$REPO_DIR"

# 本地 Go 命令必须走缓存隔离入口，防止持久分区上的 go-build / pkg/mod 继续膨胀。
GO_GUARD="$REPO_DIR/tools/go-guard.sh"

echo "== 1/7 工作树现状 =="
git status --short
echo "-- 分支：$(git branch --show-current)  HEAD：$(git rev-parse --short HEAD)"

echo "== 2/7 解耦自检（期望无输出） =="
grep -n 'state\.database\.\|messages\.Database' internal/workbench/hosts_panel.go || true
grep -n 'DatabaseIndex\|hostTreeDatabase' internal/workbench/host_catalog.go || true

echo "== 3/7 静态检查与定向测试（本地放行层级） =="
test -z "$(gofmt -l internal/workbench internal/i18n)" || { gofmt -l internal/workbench internal/i18n; exit 1; }
git diff --check
"$GO_GUARD" go vet ./internal/workbench
"$GO_GUARD" go test ./internal/workbench -run 'TestDatabase|TestHostsPanel|TestNewConnection' -count=1

echo "== 4/7 提交并推送 =="
git add -A internal docs AGENTS.md .github
if git diff --cached --quiet; then
  echo "-- 无待提交改动，直接推送已有提交"
else
git commit -F - <<'MSG'
feat(workbench): 会话管理侧栏显示数据库配置并统一「新建连接」入口

- 侧栏主机分组后新增数据库分组：分组行计数、配置行双击/Enter 打开、右键菜单、
  scope 切换与搜索过滤，状态灯复用 connectionStatus 四态。
- 「+」由直接开主机弹框改为「新建连接」选择面板，分主机协议与数据库配置两段，
  复用现有 openHostDialog / openDatabaseProfileDialog，并提供「新建数据库配置…」。
- 上游解耦：host_catalog.go 保持上游原样；hostTreeDatabase 常量、行索引映射、
  侧栏视图状态全部收敛到 database_hosts_panel.go 与 databaseState.sidebar，
  hosts_panel.go 只留一行一处的分发调用（详见 AGENTS.md「解耦落地判定与自检」）。
MSG
fi

git push origin "$BRANCH"

HEAD_SHA="$(git rev-parse HEAD)"
echo "== 5/7 等待 CI（$WORKFLOW @ ${HEAD_SHA:0:12}） =="
sleep 10
RUN_ID=""
for _ in $(seq 1 30); do
  RUN_ID="$(gh run list -R "$FORK" --workflow "$WORKFLOW" --limit 20 \
    --json databaseId,headSha \
    --jq ".[] | select(.headSha==\"$HEAD_SHA\") | .databaseId" | head -n1)"
  if [ -n "$RUN_ID" ]; then break; fi
  sleep 10
done
[ -n "$RUN_ID" ] || { echo "未找到本次提交对应的 CI 运行，检查 gh auth 与分支触发条件"; exit 1; }
echo "run: https://github.com/$FORK/actions/runs/$RUN_ID"

gh run watch "$RUN_ID" -R "$FORK" --exit-status --interval 20

echo "== 6/7 下载并校验 deb（aria2c 分片 + 加速镜像） =="
rm -rf "$DEST"
mkdir -p "$DEST"

# CI 产物是带签名的临时直链：先用 gh 取得 artifact id 与该直链，再交给分片工具。
ART_ID="$(gh api "repos/$FORK/actions/runs/$RUN_ID/artifacts" \
  --jq ".artifacts[] | select(.name==\"$ARTIFACT\") | .id" | head -n1)"
[ -n "$ART_ID" ] || { echo "未找到 artifact: $ARTIFACT"; exit 1; }
SIGNED_URL="$(curl -sSI -H "Authorization: token $(gh auth token)" \
  -H "Accept: application/vnd.github+json" \
  "https://api.github.com/repos/$FORK/actions/artifacts/$ART_ID/zip" |
  tr -d '\r' | awk 'tolower($1)=="location:" {sub(/^[^:]+:[[:space:]]*/,""); print; exit}')"
[ -n "$SIGNED_URL" ] || { echo "未取得产物签名直链，检查 gh auth"; exit 1; }

# 下载纪律：aria2c -x16 -s16 -k1M 分片；优先 gh-proxy.com 镜像，
# 回落 ghfast.top，最后回落官方签名直连（ghfast.top 对该 Azure blob 签名链接返回 403）。
ZIP="$DEST/$ARTIFACT.zip"
DOWNLOAD_OK=0
for BASE in "https://gh-proxy.com" "https://ghfast.top" ""; do
  rm -f "$ZIP" "$ZIP.aria2"
  URL="${BASE:+$BASE/}$SIGNED_URL"
  if aria2c -x16 -s16 -k1M -c --file-allocation=none --console-log-level=warn \
       -d "$DEST" -o "$ARTIFACT.zip" "$URL"; then
    DOWNLOAD_OK=1
    echo "-- 下载源：${BASE:-官方签名直连}"
    break
  fi
done
[ "$DOWNLOAD_OK" -eq 1 ] || { echo "分片下载失败：镜像与官方直连均不可用"; exit 1; }
unzip -q -o "$ZIP" -d "$DEST"

DEB="$(find "$DEST" -name '*.deb' -print -quit)"
[ -n "$DEB" ] || { echo "artifact 内没有 deb"; exit 1; }
echo "-- 包：$DEB"
if [ -f "$(dirname "$DEB")/BUILD-INFO.txt" ]; then cat "$(dirname "$DEB")/BUILD-INFO.txt"; fi
if [ -f "$(dirname "$DEB")/SHA256SUMS" ]; then
  ( cd "$(dirname "$DEB")" && sha256sum -c SHA256SUMS )
fi
dpkg-deb --info "$DEB" | sed -n '1,15p'

echo "== 7/7 安装（免交互） =="
if [ "$(id -u)" -eq 0 ]; then
  DEBIAN_FRONTEND=noninteractive apt install -y "$DEB"
elif [ -n "${SUDO_PASSWORD:-}" ]; then
  printf '%s\n' "$SUDO_PASSWORD" | sudo -S -p '' env DEBIAN_FRONTEND=noninteractive apt install -y "$DEB"
elif sudo -n true 2>/dev/null; then
  sudo -n env DEBIAN_FRONTEND=noninteractive apt install -y "$DEB"
else
  echo "无法免交互安装：sudo 需要密码。请设置 SUDO_PASSWORD 或为本机配置 sudo NOPASSWD。" >&2
  exit 1
fi
dpkg-query -W -f='${Package} ${Version}\n' motty || true
command -v motty

cat <<'NEXT'

安装完成。以下两步需人工在虚拟屏幕内完成（不得触碰前台 DISPLAY）：
1) 启动：xvfb-run -a -s "-screen 0 1440x900x24 -nolisten tcp" env VIVA_SOFTWARE_RENDERING=1 \
     HOME=$PWD/build/virtual-home XDG_CONFIG_HOME=$PWD/build/virtual-home/config \
     MOTTY_DATA_DIR=$PWD/build/virtual-home/motty-test motty
2) 验收侧栏数据库分组、双击/Enter 打开、右键菜单、scope 过滤与「+」新建连接弹框，
   截图按 artifacts/ui/<主题>/NN-<页面>-<状态>-<宽x高>.png 入库，并补该目录 README。
NEXT
