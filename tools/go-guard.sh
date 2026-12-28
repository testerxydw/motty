#!/usr/bin/env bash
# 本地 Go 命令强制入口：构建缓存单次即弃；模块缓存复用 /tmp 并设上限回收。
# 用法：tools/go-guard.sh go test ./internal/workbench
set -euo pipefail

GUARD_ROOT="${MOTTY_GO_GUARD_ROOT:-/tmp/motty-go-guard}"
MOD_CACHE="$GUARD_ROOT/mod"
MAX_MOD_MB="${MOTTY_GOMODCACHE_MAX_MB:-1536}"

if [ "$#" -eq 0 ]; then
	echo "usage: $0 <command> [args...]" >&2
	exit 2
fi
if [ -z "$GUARD_ROOT" ] || [ "$GUARD_ROOT" = "/" ] || [ "${GUARD_ROOT#/}" = "$GUARD_ROOT" ]; then
	echo "MOTTY_GO_GUARD_ROOT must be an absolute path other than /" >&2
	exit 2
fi

mkdir -p "$GUARD_ROOT"

# 模块缓存目录是只读的，删除前恢复属主写权限。
make_writable() {
	find "$1" -type d -exec chmod u+w {} + 2>/dev/null || true
}

# 旧固定目录与陈旧运行目录都可重建，直接回收；mod 保留复用。
make_writable "$GUARD_ROOT"
for legacy in build gopath tmp gocache gomodcache; do
	rm -rf "$GUARD_ROOT/$legacy" || true
done
find "$GUARD_ROOT" -mindepth 1 -maxdepth 1 -type d -name 'run.*' -mmin +1440 -exec rm -rf {} + || true

# 模块缓存超限时整目录回收，下次从远端重新下载；有其他 guard 命令在跑时推迟到下次。
mkdir -p "$MOD_CACHE"
dir_mb() { du -sm "$1" 2>/dev/null | cut -f1; }
active_run="$(find "$GUARD_ROOT" -mindepth 1 -maxdepth 1 -type d -name 'run.*' -print -quit 2>/dev/null)"
if [ -z "$active_run" ] && [ "$(dir_mb "$MOD_CACHE")" -gt "$MAX_MOD_MB" ]; then
	make_writable "$MOD_CACHE"
	rm -rf "$MOD_CACHE" || true
	mkdir -p "$MOD_CACHE"
fi

RUN_ROOT="$(mktemp -d "$GUARD_ROOT/run.XXXXXX")"
cleanup() {
	make_writable "$RUN_ROOT"
	rm -rf "$RUN_ROOT" || true
}
trap cleanup EXIT

export GOCACHE="$RUN_ROOT/build"
export GOMODCACHE="$MOD_CACHE"
export GOPATH="$RUN_ROOT/gopath"
export GOTMPDIR="$RUN_ROOT/tmp"
mkdir -p "$GOCACHE" "$GOPATH" "$GOTMPDIR"

# 远端是依赖唯一来源；本地不播种 HOME 缓存，也不下载 toolchain 模块。
export GOPROXY="${GOPROXY:-https://goproxy.cn,direct}"
export GOTOOLCHAIN=local
export PATH="${MOTTY_GO_TOOLCHAIN_DIR:-/home/dp25/.local/opt/go1.26.11/bin}:$PATH"

set +e
"$@"
status=$?
set -e
exit "$status"
