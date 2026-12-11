#!/usr/bin/env bash
# 本地 Go 命令强制入口：把构建缓存与模块缓存放在 /tmp 受控目录，禁止写入
# HOME 下已膨胀的 go-build / go/pkg/mod，并按上限回收，防止持久分区被写满。
# 用法：tools/go-guard.sh go test ./internal/workbench
set -euo pipefail

GUARD_ROOT="${MOTTY_GO_GUARD_ROOT:-/tmp/motty-go-guard}"
BUILD_CACHE="$GUARD_ROOT/build"
MOD_CACHE="$GUARD_ROOT/mod"
GOPATH_DIR="$GUARD_ROOT/gopath"
MAX_BUILD_MB="${MOTTY_GOCACHE_MAX_MB:-1024}"
MAX_MOD_MB="${MOTTY_GOMODCACHE_MAX_MB:-1536}"

if [ "$#" -eq 0 ]; then
	echo "usage: $0 <command> [args...]" >&2
	exit 2
fi

mkdir -p "$BUILD_CACHE" "$MOD_CACHE" "$GOPATH_DIR"

# 模块缓存从本机已有副本只读播种一次；之后所有写入都落在 /tmp，
# 持久目录只被读取，不再增长。tmpfs 重启后清空则重新播种。
SEED_MOD="${MOTTY_GO_SEED_MOD:-/home/dp25/go/pkg/mod}"
if [ ! -f "$MOD_CACHE/.seeded" ] && [ -d "$SEED_MOD/cache/download" ]; then
	cp -a "$SEED_MOD/." "$MOD_CACHE/"
	touch "$MOD_CACHE/.seeded"
fi

# 缓存可重建；超限时整目录回收，优先保住持久分区。
dir_mb() { du -sm "$1" 2>/dev/null | cut -f1; }
for entry in "$BUILD_CACHE:$MAX_BUILD_MB" "$MOD_CACHE:$MAX_MOD_MB"; do
	dir="${entry%%:*}"
	limit="${entry##*:}"
	if [ "$(dir_mb "$dir")" -gt "$limit" ]; then
		find "$dir" -mindepth 1 -maxdepth 1 -exec rm -rf {} +
	fi
done

export GOCACHE="$BUILD_CACHE"
export GOMODCACHE="$MOD_CACHE"
export GOPATH="$GOPATH_DIR"
export GOTMPDIR="$GUARD_ROOT/tmp"
mkdir -p "$GOTMPDIR"

# 调用方未带 Go 在 PATH 时，补上本机已安装的工具链。
if ! command -v "$1" >/dev/null 2>&1 && [ -x /home/dp25/.local/opt/go1.26.11/bin/"$1" ]; then
	export PATH="/home/dp25/.local/opt/go1.26.11/bin:$PATH"
fi

exec "$@"
