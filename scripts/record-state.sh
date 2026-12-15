#!/usr/bin/env bash
# Commits new state records to the release-state branch, appends latency
# records, marks lines past their support date unsupported and regenerates
# STATUS.md.
#
# A record is skipped when the branch already holds a record from a newer run,
# or when it says promoted but the registry tag points elsewhere (a retried
# or re-run job must not roll the state back; deployments refuse a state that
# disagrees with the registry).
# Usage: scripts/record-state.sh <dir-with-java_N.json> <registry-repo> [reason]
source "$(dirname "${BASH_SOURCE[0]}")/lib.sh"
new=${1:?directory}
repo=${2:?registry repository, e.g. ghcr.io/owner/ctyl}
reason=${3:-}
ensure_ctyl
work=$(mktemp -d)
# shellcheck disable=SC2317  # invoked via trap
cleanup() { git -C "$repo_root" worktree remove --force "$work" 2>/dev/null || true; rm -rf "$work"; }
trap cleanup EXIT
# The worktree stays detached so nothing is left behind in a reused checkout.
if git ls-remote --exit-code --heads origin release-state >/dev/null 2>&1; then
  git fetch -q origin release-state
  git worktree add -q --detach "$work" FETCH_HEAD
  parent=(-p HEAD)
else
  git worktree add -q --detach "$work"
  git -C "$work" rm -rq . 2>/dev/null || true
  parent=()
fi
mkdir -p "$work/state"
shopt -s nullglob
for f in "$new"/java_*.json; do
  tag=$(basename "$f" .json)
  current="$work/state/$tag.json"
  rc=0
  ctyl accept-state --record "$f" --current "$current" --registry "$repo" || rc=$?
  case $rc in
    0) ;;
    4) log "$tag: keeping the recorded state"; continue ;;
    *) exit "$rc" ;;
  esac
  previous_digest=""
  if [[ -f $current ]]; then
    previous_digest=$(jq -r '.digest // empty' "$current")
  fi
  cp "$f" "$current"
  jq -c --arg previous "$previous_digest" --arg reason "$reason" '
      select(.digest != $previous) |
      {tag, digest, status, promoted, distribution, runtime_version, upstream_latest_ga,
      upstream_latest_ga_date, published_at, latency_hours, reason: $reason}' "$f" >> "$work/state/latency.jsonl"
done
# GitLab keeps the build directory name. GitHub uses the artifact name.
for gates in "$new"/gates/{java_*,gate-java_*}; do
  tag=${gates##*/}
  tag=${tag#gate-}
  [[ $tag =~ ^java_[0-9]+$ && ! -f $new/$tag.json ]] || continue
  current="$work/state/$tag.json"
  digest=""
  if [[ -f $current ]]; then
    digest=$(jq -r '.digest // empty' "$current")
  fi
  # Selection can precede a failed test or publication. Prefer the rejection
  # of the published digest, falling back only when every candidate failed.
  gate=""
  for report in "$gates"/*/gate.json; do
    rejected=$(jq -r --arg tag "$tag" 'select(.tag == $tag and .promotable == false) | .index_digest // empty' "$report")
    [[ -n $rejected ]] || continue
    if [[ $rejected == "$digest" ]]; then
      gate=$report
      break
    fi
    if [[ -z $gate && -f $gates/selected.env ]] && grep -qx 'SELECTED=' "$gates/selected.env"; then
      gate=$report
    fi
  done
  [[ -n $gate ]] || continue
  rc=0
  ctyl mark --report "$gate" --state "$current" || rc=$?
  case $rc in
    0) ;;
    4) log "$tag: keeping the recorded state" ;;
    *) exit "$rc" ;;
  esac
done
ctyl retire --state "$work/state"
ctyl status --state "$work/state" --out "$work/STATUS.md"
cd "$work"
git add -A
if git diff --cached --quiet; then
  log "release state unchanged"
  exit 0
fi
commit=$(git "${bot_git_identity[@]}" commit-tree "$(git write-tree)" "${parent[@]}" -m "release state: ${reason:-update}")
git push -q origin "$commit:refs/heads/release-state"
log "release-state updated"
