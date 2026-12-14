#!/usr/bin/env bash
# Moves the floating tag (e.g. java_21) to a published, signed, attested and
# verified digest. Only candidates that passed the security gate reach this
# point; the copy preserves the digest and is verified afterwards.
#
# The tag only moves forward: if it points at an image last evaluated by a
# run that is not older than this candidate's run (a newer run promoted it
# while this one waited, or this is a re-run of an older run), nothing changes
# and the step fails so that no release state is recorded for this run.
# Runs are ordered by their CI run ID (see lib.sh), which a re-run keeps; evaluation
# times are not used because a re-run evaluates again. A candidate gated under
# a policy other than the one on the default branch now is never promoted.
# Usage: scripts/promote.sh <selected.env> <registry-repo> <index-digest>
source "$(dirname "${BASH_SOURCE[0]}")/lib.sh"
# shellcheck disable=SC1090
source "${1:?selected.env}"
repo=${2:?repo} digest=${3:?digest}
out=$step_output
gate=$(dirname "$IMAGE")/gate.json
[[ $(jq -r .promotable "$gate") == true ]] || { echo "gate report is not promotable" >&2; exit 3; }
[[ $(jq -r .tag "$gate") == "$TAG" ]] || { echo "gate report does not match $TAG" >&2; exit 3; }
[[ $(jq -r .index_digest "$gate") == "$digest" ]] || { echo "gate report is for $(jq -r .index_digest "$gate"), not $digest" >&2; exit 3; }

ensure_ctyl
# Only a confirmed missing tag counts as "no current release"; any other
# registry failure stops the promotion.
current=$(ctyl digest --repo "$repo" --tag "$TAG")
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
checks=(--root "$work" --report "$gate")
if [[ $current != "$digest" ]]; then
  gate_report_attested "$repo@$digest" "$gate" || {
    echo "$repo@$digest carries no verified attestation of this run's gate report; not promoting" >&2; exit 1; }
  if [[ -n $current ]]; then
    verified_gate_reports "$repo@$current" | jq -se --arg digest "$current" \
      'map(select(.index_digest == $digest)) | max_by(.run_id // 0)' > "$work/current.json" || {
      echo "$repo:$TAG has no verified gate report for $current; not promoting" >&2; exit 1; }
    checks+=(--current-report "$work/current.json")
  fi
fi

git fetch -q origin "${CTYL_POLICY_BRANCH:-main}"
git archive FETCH_HEAD policy | tar -x -C "$work"
ctyl check-promotion "${checks[@]}"

if [[ $current == "$digest" ]]; then
  log "$repo:$TAG already points at $digest"
  echo "promoted=true" >> "$out"
  exit 0
fi

# Re-upload the exact manifest bytes under the tag (a copy tool may convert
# the manifest type, which would change the digest).
ctyl retag --repo "$repo" --digest "$digest" --tag "$TAG"
now=$(skopeo inspect "${skopeo_tls[@]}" --raw "docker://$repo:$TAG" | sha256sum | cut -d' ' -f1)
[[ "sha256:$now" == "$digest" ]] || { echo "promotion verification failed: $repo:$TAG is sha256:$now" >&2; exit 1; }
log "promoted $repo:$TAG -> $digest (previously $current)"
echo "promoted=true" >> "$out"
