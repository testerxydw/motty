#!/usr/bin/env bash
# Push the current branch through a GitHub mirror, wait for the Test deb CI run
# it triggers, and download the built Debian package for local testing.
#
# Pushing straight to github.com stalls on this machine (GnuTLS timeouts), so the
# push goes through ghfast.top with the gh token in the URL. The action artifact
# is downloaded with aria2c multi-connection instead of `gh run download`, which
# is single-connection and crawls on this link. The artifact's SAS URL already
# carries its own auth, so no token header is sent to Azure.
#
# Usage: tools/db-ci-dispatch.sh [BRANCH] [--keep]
#   BRANCH   branch to push; defaults to the current one
#   --keep   keep the artifact zip and work directory after unpacking
#
# Needs: gh (authenticated as a pusher to origin), aria2c, sha256sum, unzip.
set -euo pipefail

here=$(cd "$(dirname "$0")/.." && pwd)
branch=$(git -C "$here" branch --show-current)
keep=0
while [ $# -gt 0 ]; do
	case "$1" in
	--keep)
		keep=1
		shift
		;;
	-*)
		echo "usage: tools/db-ci-dispatch.sh [BRANCH] [--keep]" >&2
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
https://github.com/*) ;;
*)
	echo "origin must be an https://github.com/ URL, not $remote" >&2
	exit 2
	;;
esac
repo=${remote#https://github.com/}
repo=${repo%.git}
mirror=https://ghfast.top
probe_url="$mirror/https://github.com/$repo/archive/refs/heads/$branch.tar.gz"
reachable=0
for _ in 1 2 3; do
	if [ "$(curl -sL -o /dev/null -w '%{http_code}' -r 0-0 --connect-timeout 6 --max-time 30 "$probe_url" 2>/dev/null)" = 200 ]; then
		reachable=1
		break
	fi
done
[ "$reachable" = 1 ] || { echo "mirror $mirror not reachable for $repo/$branch" >&2; exit 1; }

token=$(gh auth token)
mirror_url="https://x-access-token:$token@ghfast.top/https://github.com/$repo.git"
echo "==> push $branch via $mirror"
git -C "$here" push "$mirror_url" "$branch"
git -C "$here" fetch "$mirror_url" "$branch:refs/remotes/origin/$branch"
head=$(git -C "$here" rev-parse --short "$branch")

echo "==> wait for Test deb run on $head"
run_id=$(gh run list --repo "$repo" --workflow test-deb.yml --branch "$branch" --limit 1 --json databaseId,headSha,status --jq '.[] | select(.headSha|startswith("'"$head"'")) | .databaseId' | head -1)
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
