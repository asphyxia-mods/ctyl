#!/usr/bin/env bash
# Regenerates the README's image status section from the release-state branch
# with the ctyl built from main, and commits it to main when it changed.
# Usage: scripts/update-readme.sh <image-repository>   (e.g. ghcr.io/owner/ctyl)
source "$(dirname "${BASH_SOURCE[0]}")/lib.sh"
image=${1:?image repository}
work=$(mktemp -d)
# shellcheck disable=SC2317  # invoked via trap
cleanup() { rm -rf "$work"; git -C "$repo_root" worktree prune 2>/dev/null || true; }
trap cleanup EXIT

git fetch -q origin release-state
git worktree add -q --detach "$work/state" FETCH_HEAD

for attempt in 1 2 3; do
  git fetch -q origin main
  tree=$work/main-$attempt
  git worktree add -q --detach "$tree" FETCH_HEAD
  go -C "$tree" build -trimpath -o "$work/ctyl-from-main" ./cmd/ctyl
  "$work/ctyl-from-main" status --state "$work/state/state" --readme "$tree/README.md" --image "$image"
  if git -C "$tree" diff --quiet -- README.md; then
    log "README status already current"
    exit 0
  fi
  git -C "$tree" "${bot_git_identity[@]}" \
    commit -q -m "docs(readme): refresh image status" -- README.md
  if git -C "$tree" push -q origin HEAD:main; then
    log "README status updated on main"
    exit 0
  fi
  log "main moved; retrying ($attempt)"
done
echo "could not update README after 3 attempts" >&2
exit 1
