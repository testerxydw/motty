#!/usr/bin/env bash
# motty batch6 CI 验证一键脚本（分阶段：push / watch / fetch / install / shots）
# 用法: ./runbook.sh <stage> [参数]
#   push            提交并推送本批改动，触发 CI
#   watch           巡检 CI 运行（逐作业，失败自动取日志尾部）
#   fetch <run-id>  从 CI 下载 deb（gh 优先，镜像+aria2c 兜底）并校验
#   install         安装 /tmp/motty-batch6 下的 deb
#   shots           Xvfb 启动应用（截图需人工操作 UI 后再手动截，见 runbook §6）
# 纪律: 镜像分片下载、SHA256 校验、Xvfb 独立显示、无凭据截图、禁止 go build/make。
set -euo pipefail

REPO="testerxydw/motty"
BRANCH="$(git rev-parse --abbrev-ref HEAD)"
WORK=/tmp/motty-batch6
REPO_DIR="/media/dp25/DATA/deb/fcitx5-deb/github/motty-gys/motty"
DEST="$REPO_DIR/artifacts/ui/dark"
MIRROR="https://ghfast.top"
ARIA_OPTS="-x16 -s16 -k1M -c"

cd "$REPO_DIR"

stage_push() {
  echo "== 推送前自检（应无输出）=="
  grep -n 'state\.database\.\|messages\.Database' internal/workbench/paint.go internal/workbench/vertical_tabs.go || true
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
  git commit -m "db: batch6 cell-level copy/edit, write queue, tab badges" \
             -m "- rebuildResultColumns keeps preview across filter reloads (candidate B)
- row menu: copy-cell/edit-cell (MySQL), row item relabeled EditRow
- databaseUpdateStatement cell mode (single-column SET, full-row WHERE)
- confirmed writes queue in flight; confirm clears on acceptance only
- post discard resets running idempotently; Affected==0 explicit error
- tab badges via neutral badgeSpec; controlled icon/color presets, epoch unchanged"
  git push origin "$BRANCH"
  echo "已推送 $BRANCH，开始巡检: gh run list -R $REPO --branch $BRANCH --limit 1"
}

stage_watch() {
  RUN_ID="$(gh run list -R "$REPO" --branch "$BRANCH" --limit 1 --json databaseId -q '.[0].databaseId')"
  echo "== 巡检 run $RUN_ID =="
  gh run watch "$RUN_ID" -R "$REPO" --exit-status || {
    echo "== 预期外失败，取失败日志尾部判根因 =="
    gh run view "$RUN_ID" -R "$REPO" --log-failed | tail -100
    exit 1
  }
  echo "CI 通过。run id: $RUN_ID（fetch 阶段要用）"
}

stage_fetch() {
  local RUN_ID="${1:?用法: ./runbook.sh fetch <run-id>}"
  mkdir -p "$WORK"
  rm -rf "${WORK:?}/"artifacts
  gh run download "$RUN_ID" -R "$REPO" -D "$WORK"
  echo "== 产物清单 =="
  find "$WORK" -type f -name '*.deb' -o -type f -name 'SHA256SUMS' -o -type f -name 'BUILD-INFO.txt' | sort
  DEB="$(find "$WORK" -type f -name '*.deb' | head -1)"
  [ -n "$DEB" ] || { echo "未找到 deb，尝试 Release 镜像分片下载"; exit 1; }
  SUMS="$(find "$WORK" -type f -name 'SHA256SUMS' | head -1)"
  if [ -n "$SUMS" ]; then
    (cd "$(dirname "$SUMS")" && sha256sum -c "$(basename "$SUMS")")
  else
    echo "警告: 无 SHA256SUMS，请人工与 BUILD-INFO/Release 页核对校验值"
  fi
  echo "版本: $(dpkg-deb -f "$DEB" Version)"
}

stage_install() {
  local DEB
  DEB="$(find "$WORK" -type f -name '*.deb' | head -1)"
  [ -n "$DEB" ] || { echo "先执行 fetch"; exit 1; }
  sudo apt install -y "$DEB"
  command -v motty
  echo "安装完成: $DEB"
}

stage_shots() {
  mkdir -p "$WORK/cfg" "$DEST"
  export XDG_CONFIG_HOME="$WORK/cfg"
  Xvfb :99 -screen 0 1920x1080x24 &
  sleep 1
  DISPLAY=:99 motty &
  sleep 6
  echo "应用已在 Xvfb :99 运行。按 runbook §6 清单操作 UI 并截图："
  echo "  DISPLAY=:99 import -window root $WORK/S1_tab_badges.png"
  echo "截图后脱敏、压缩、重名加 -batch6 后缀再复制入 $DEST/，并补 README 条目。"
}

case "${1:-}" in
  push)    stage_push ;;
  watch)   stage_watch ;;
  fetch)   stage_fetch "${2:-}" ;;
  install) stage_install ;;
  shots)   stage_shots ;;
  *) echo "用法: ./runbook.sh push|watch|fetch <run-id>|install|shots"; exit 2 ;;
esac
