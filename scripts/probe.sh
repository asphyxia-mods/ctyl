#!/usr/bin/env bash
# Probes for new Wolfi versions of packages in the published images and for
# new upstream OpenJDK GA tags, and starts a watch pipeline through a GitLab
# pipeline trigger when either appears. Runs from the ctyl-probe systemd timer
# (ci/systemd/), outside the single-slot CI runner queue; see
# docs/operations.md.
# Usage: scripts/probe.sh <memo.json>
# Environment:
#   CTYL_PROBE_TRIGGER_URL    https://gitlab.com/api/v4/projects/<id>/trigger/pipeline
#   CTYL_PROBE_TRIGGER_TOKEN  pipeline trigger token; defaults to the systemd
#                             credential "trigger-token"
#   CTYL_PROBE_REF            branch to run the watch pipeline on (default main)
source "$(dirname "${BASH_SOURCE[0]}")/lib.sh"
memo=${1:?memo.json}
trigger_url=${CTYL_PROBE_TRIGGER_URL:?pipeline trigger URL}
ref=${CTYL_PROBE_REF:-main}

work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT

# shellcheck source=tool-versions.env
source scripts/tool-versions.env
[[ "$(.tools/bin/go env GOVERSION 2>/dev/null)" == "go$GO_VERSION" ]] || scripts/install-tools.sh go >/dev/null
ensure_ctyl

mkdir -p "$work/state"
if git fetch -q origin release-state 2>/dev/null; then
  git archive FETCH_HEAD state | tar -x -C "$work"
fi

ctyl probe --state "$work/state" --memo "$memo" --memo-out "$work/memo.json" > "$work/result.json"
jq -c . "$work/result.json"

if jq -e .changed "$work/result.json" >/dev/null; then
  token=${CTYL_PROBE_TRIGGER_TOKEN:-$(cat "${CREDENTIALS_DIRECTORY:?no trigger token}/trigger-token")}
  reason="probe: $(jq -r '.reasons | join(" | ")' "$work/result.json" | cut -c1-300)"
  curl -sSf --retry 3 -o /dev/null -X POST \
    --form-string "token=$token" --form-string "ref=$ref" \
    --form-string "variables[CTYL_REASON]=$reason" "$trigger_url"
  echo "started a watch pipeline on $ref"
fi
# Only now: a failed trigger keeps the old memo, so the next probe retries.
mv "$work/memo.json" "$memo"

if ! jq -e '.errors | length == 0' "$work/result.json" >/dev/null; then
  jq -r '.errors[] | "probe error: \(.)"' "$work/result.json" >&2
  exit 1
fi
