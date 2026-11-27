#!/usr/bin/env bash
# Build an unsigned Debian test package from the current Motty and Viva worktrees.
set -euo pipefail

here=$(cd "$(dirname "$0")/.." && pwd)
viva_repo=$(cd "$here/../viva" && pwd)
arch=amd64
out_root="$here/build/test-debs"

usage() {
	printf 'usage: %s [--arch amd64|arm64] [--out DIR]\n' "$0"
	printf '%s\n' '--out DIR is the parent of a new timestamped package directory.'
}

while [ $# -gt 0 ]; do
	case "$1" in
	--arch)
		[ $# -ge 2 ] || { usage >&2; exit 2; }
		arch=$2
		shift 2
		;;
	--out)
		[ $# -ge 2 ] || { usage >&2; exit 2; }
		out_root=$2
		shift 2
		;;
	-h|--help)
		usage
		exit 0
		;;
	*)
		printf 'unknown argument: %s\n' "$1" >&2
		usage >&2
		exit 2
		;;
	esac
done

case "$arch" in amd64|arm64) ;; *) printf 'unsupported architecture: %s\n' "$arch" >&2; exit 2 ;; esac
for command in go git dpkg-deb cmp sha256sum; do
	command -v "$command" >/dev/null 2>&1 || { printf '%s is required\n' "$command" >&2; exit 1; }
done

base_version=$(sed -n 's/^version *= *"\([^"]*\)".*/\1/p' "$here/viva.toml" | head -1)
[[ "$base_version" =~ ^[0-9]+(\.[0-9]+){0,2}$ ]] || { printf 'no numeric [app] version in viva.toml\n' >&2; exit 1; }
revision=$(git -C "$here" rev-parse HEAD)
short=$(git -C "$here" rev-parse --short=12 HEAD)
viva_revision=$(git -C "$viva_repo" rev-parse HEAD)
dirty=false
[ -z "$(git -C "$here" status --porcelain)" ] || dirty=true
stamp=$(date -u +%Y%m%dT%H%M%SZ)
test_version="$base_version~test.$stamp.$short"

mkdir -p "$out_root"
out_root=$(cd "$out_root" && pwd)
out="$out_root/$stamp-$short"
mkdir "$out"
work=$(mktemp -d "${TMPDIR:-/tmp}/motty-test-deb.XXXXXX")
cleanup() { rm -rf "$work"; }
trap cleanup EXIT

printf '== building test package from %s (%s, dirty=%s)\n' "$short" "$arch" "$dirty"
git -C "$here" diff --check HEAD
(cd "$viva_repo" && go build -o "$work/viva-cli" ./cmd/viva)
"$work/viva-cli" build -C "$here" --target linux --arch "$arch" -o "$work/motty"
"$work/viva-cli" package -C "$here" --target linux --arch "$arch" --format deb \
	--program "$work/motty" -o "$work/package"

source_deb="$work/package/motty_${base_version}_${arch}.deb"
[ -f "$source_deb" ] || { printf 'Viva did not produce %s\n' "$source_deb" >&2; exit 1; }
raw="$work/deb"
dpkg-deb --raw-extract "$source_deb" "$raw"
control="$raw/DEBIAN/control"
sed -i -E "s/^Version: .*/Version: $test_version/" "$control"
final="$out/motty_${test_version}_${arch}.deb"
dpkg-deb --root-owner-group --build "$raw" "$final"
[ "$(dpkg-deb -f "$final" Version)" = "$test_version" ] || { printf 'failed to set the test package version\n' >&2; exit 1; }

dpkg-deb --info "$final"
dpkg-deb --contents "$final" >"$out/CONTENTS.txt"
cmp "$work/motty" "$raw/usr/bin/motty"
{
	printf 'package_version=%s\n' "$test_version"
	printf 'motty_revision=%s\n' "$revision"
	printf 'motty_dirty=%s\n' "$dirty"
	printf 'viva_revision=%s\n' "$viva_revision"
	printf 'built_at=%s\n' "$(date -u +%Y-%m-%dT%H:%M:%SZ)"
	printf 'source_worktree=%s\n' "$here"
	printf '\n'
	go version -m "$work/motty"
} >"$out/BUILD-INFO.txt"
(cd "$out" && sha256sum "$(basename "$final")" >SHA256SUMS)

printf '== test package: %s\n' "$final"
printf '   checksum: %s/SHA256SUMS\n' "$out"
printf '   contents: %s/CONTENTS.txt\n' "$out"
printf '   build:    %s/BUILD-INFO.txt\n' "$out"
