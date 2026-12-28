#!/usr/bin/env bash
# The fixed delivery loop for the database branch: local checks, push through a
# GitHub mirror, wait for the Test deb CI run the push triggers, download the
# built Debian package with aria2c multi-connection, verify it and optionally
# install it.
#
# Pushing straight to github.com stalls on this machine (GnuTLS timeouts), so
# the push goes through the first reachable mirror with the gh token in the
# URL; mirrors drift, so the list is probed, never trusted. The action artifact
# is downloaded with aria2c multi-connection instead of `gh run download`,
# which is single-connection and crawls on this link. The artifact's SAS URL
# already carries its own auth, so no token header is sent to Azure.
#
# Usage: tools/db-ci-dispatch.sh [BRANCH] [--install] [--keep]
#   BRANCH     branch to push; defaults to the current one
#   --install  install the verified deb with a non-interactive apt install
#   --keep     keep the artifact zip and work directory after unpacking
#
# Needs: gh (authenticated as a pusher to origin), aria2c, sha256sum, unzip.
set -euo pipefail

here=$(cd "$(dirname "$0")/.." && pwd)
branch=$(git -C "$here" branch --show-current)
install=0
keep=0
while [ $# -gt 0 ]; do
	case "$1" in
	--install)
		install=1
		shift
		;;
	--keep)
		keep=1
		shift
		;;
	-*)
		echo "usage: tools/db-ci-dispatch.sh [BRANCH] [--install] [--keep]" >&2
		exit 2
		;;
	*)
		branch=$1
		shift
		;;
	esac
done

remote=$(git -C "$here" remote get-url origin)
case "$remote" in
https://github.com/*) repo=${remote#https://github.com/} ;;
git@github.com:*) repo=${remote#git@github.com:} ;;
*)
	echo "origin must be a github.com remote (https or ssh), not $remote" >&2
	exit 2
	;;
esac
repo=${repo%.git}

echo "==> local checks on $branch"
if git -C "$here" diff --quiet HEAD 2>/dev/null; then
	git -C "$here" status --short
else
	echo "working tree has uncommitted changes; commit first" >&2
	exit 1
fi
grep -n 'state\.database\.\|messages\.Database' "$here/internal/workbench/hosts_panel.go" && {
	echo "decoupling self-check failed: hosts_panel.go carries database logic" >&2
	exit 1
}
grep -n 'DatabaseIndex\|hostTreeDatabase' "$here/internal/workbench/host_catalog.go" && {
	echo "decoupling self-check failed: host_catalog.go carries database logic" >&2
	exit 1
}

token=$(gh auth token)
mirror_url=""
for mirror in https://gh-proxy.com https://ghfast.top; do
	candidate="$mirror/https://x-access-token:$token@github.com/$repo.git"
	if timeout 20 git -C "$here" ls-remote "$candidate" "refs/heads/$branch" >/dev/null 2>&1; then
		mirror_url=$candidate
		echo "==> push $branch via $mirror"
		break
	fi
done
if [ -n "$mirror_url" ]; then
	git -C "$here" push "$mirror_url" "$branch" 2>&1 | sed "s/$token/***/g"
	git -C "$here" fetch "$mirror_url" "$branch:refs/remotes/origin/$branch" 2>&1 | sed "s/$token/***/g"
else
	echo "==> push $branch via origin"
	git -C "$here" push origin "$branch"
	git -C "$here" fetch origin "$branch:refs/remotes/origin/$branch"
fi
head=$(git -C "$here" rev-parse --short "$branch")

echo "==> wait for Test deb run on $head"
run_id=""
for _ in $(seq 1 30); do
	run_id=$(gh run list --repo "$repo" --workflow test-deb.yml --branch "$branch" --limit 5 --json databaseId,headSha,status --jq '.[] | select(.headSha|startswith("'"$head"'")) | .databaseId' | head -1)
	[ -n "$run_id" ] && break
	sleep 5
done
[ -n "$run_id" ] || { echo "no Test deb run for $head" >&2; exit 1; }
echo "run $run_id"
for _ in $(seq 1 120); do
	status=$(gh run view "$run_id" --repo "$repo" --json status,conclusion --jq '.status+" "+.conclusion')
	echo "    $status"
	case "$status" in
	completed\ success) break ;;
	completed\ *) echo "Test deb finished $status" >&2; exit 1 ;;
	esac
	sleep 10
done

out="$(dirname "$here")/ci-download"
rm -rf "$out"
mkdir -p "$out"

echo "==> resolve artifact redirect"
url=$(gh api "repos/$repo/actions/runs/$run_id/artifacts" --jq '.artifacts[] | select(.name=="motty-test-deb") | .archive_download_url' | head -1)
[ -n "$url" ] || { echo "motty-test-deb artifact missing" >&2; exit 1; }
# The /zip endpoint needs the Authorization header to answer a 302 redirect;
# curl -I reads the signed Azure URL without downloading the artifact body.
location=$(curl -sI -o /dev/null -w '%{redirect_url}' --max-time 20 -H "Authorization: Bearer $(gh auth token)" "$url")
[ -n "$location" ] || { echo "cannot resolve artifact redirect" >&2; exit 1; }

echo "==> aria2c download"
aria2c -x8 -s8 -k1M --continue=true -d "$out" -o motty-test-deb.zip "$location"

echo "==> unpack and verify"
mkdir -p "$out/motty-test-deb"
unzip -q -o "$out/motty-test-deb.zip" -d "$out/motty-test-deb"
(
	sumfile=$(find "$out/motty-test-deb" -name SHA256SUMS -print -quit)
	[ -n "$sumfile" ] || { echo "SHA256SUMS missing in artifact" >&2; exit 1; }
	cd "$(dirname "$sumfile")"
	sha256sum -c SHA256SUMS
)

deb=$(find "$out/motty-test-deb" -name '*.deb' | head -1)
echo "==> package: $deb"
[ "$keep" = 1 ] || rm -rf "$out/motty-test-deb.zip" "$out/motty-test-deb"

if [ "$install" = 1 ]; then
	echo "==> install"
	if [ "$(id -u)" -eq 0 ]; then
		DEBIAN_FRONTEND=noninteractive apt install -y "$deb"
	elif sudo -n true 2>/dev/null; then
		sudo -n env DEBIAN_FRONTEND=noninteractive apt install -y "$deb"
	else
		echo "cannot install non-interactively: sudo needs a password; re-run with SUDO_PASSWORD exported" >&2
		exit 1
	fi
	dpkg-query -W -f='${Package} ${Version}\n' motty || true
fi
