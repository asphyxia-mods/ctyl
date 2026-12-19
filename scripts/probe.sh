#!/usr/bin/env bash
source "$(dirname "${BASH_SOURCE[0]}")/lib.sh"
memo=${1:?memo.json}

work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT

git fetch -q origin refs/heads/release-state
git archive FETCH_HEAD state | tar -x -C "$work"

ctyl probe --state "$work/state" --memo "$memo" --memo-out "$work/memo.json" > "$work/result.json"
jq -c . "$work/result.json"

if jq -e .changed "$work/result.json" >/dev/null; then
  reason="probe: $(jq -r '.reasons | join(" | ")' "$work/result.json" | cut -c1-300)"
  gh workflow run watch.yml --ref main -f "reason=$reason"
fi

if ! jq -e '.errors | length == 0' "$work/result.json" >/dev/null; then
  jq -r '.errors[] | "probe error: \(.)"' "$work/result.json" >&2
  exit 1
fi

mkdir -p "$(dirname "$memo")"
mv "$work/memo.json" "$memo"
