#!/usr/bin/env bash
# Plans a release run: resolves fresh Wolfi package sets for every supported
# line (no package cache) and compares them, the policy and upstream GA tags
# with the published release state. Prints ctyl's plan JSON.
# Usage: scripts/plan.sh <registry-repo> [lines, e.g. 17,21] [force: true|false]
source "$(dirname "${BASH_SOURCE[0]}")/lib.sh"
repo=${1:?registry repository}
lines=${2:-}
force=${3:-false}
[[ $lines =~ ^[0-9,\ ]*$ ]] || { echo "invalid lines: $lines" >&2; exit 2; }
[[ $force == true ]] || force=false

work=$(mktemp -d)
# shellcheck disable=SC2317  # invoked via trap
cleanup() { git worktree remove --force "$work/state-branch" 2>/dev/null || true; rm -rf "$work"; }
trap cleanup EXIT

branch=$(git ls-remote --heads origin refs/heads/release-state)
if [[ -n $branch ]]; then
  git fetch -q origin refs/heads/release-state
  git worktree add -q --detach "$work/state-branch" FETCH_HEAD
else
  mkdir -p "$work/state-branch/state"
fi

ensure_ctyl
mkdir -p "$work/locks"
for tag_major in $(ctyl lines | jq -r '.[] | "\(.tag):\(.major)"'); do
  tag=${tag_major%%:*} major=${tag_major##*:}
  ctyl render --line "$major" --out "$work/locks/$tag.apko.yaml"
  ctyl render --line "$major" --resolution-only --out "$work/locks/$tag.resolution.yaml"
  apko lock "$work/locks/$tag.resolution.yaml" --cache-dir "$work/apko-cache-$tag" --output "$work/locks/$tag.lock.json" \
    2> "$work/locks/$tag.lock.log" || cat "$work/locks/$tag.lock.log" >&2
done

ctyl plan --state "$work/state-branch/state" --locks "$work/locks" --registry "$repo" --lines "$lines" --force="$force"
