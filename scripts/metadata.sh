#!/usr/bin/env bash
# Usage: scripts/metadata.sh <selected.env> <digest> <tags> <promoted> <run-url>
source "$(dirname "${BASH_SOURCE[0]}")/lib.sh"
# shellcheck disable=SC1090
source "${1:?selected.env}"
digest=${2:?digest} tags=${3:?tags} promoted=${4:?promoted} run_url=${5:?run URL}

previous=()
branch=$(git ls-remote --heads origin refs/heads/release-state)
if [[ -n $branch ]]; then
  git fetch -q origin refs/heads/release-state
  record=$(git ls-tree --name-only FETCH_HEAD -- "state/$TAG.json")
  if [[ -n $record ]]; then
    file=$(mktemp)
    trap 'rm -f "$file"' EXIT
    git show "FETCH_HEAD:$record" > "$file"
    previous=(--previous "$file")
  fi
fi

ctyl metadata --report "build/$TAG/$SELECTED/gate.json" "${previous[@]}" --inputs-digest "$INPUTS_DIGEST" \
  --default-candidate-inputs "${DEFAULT_CANDIDATE_INPUTS:-}" --revision "$REVISION" \
  --run-url "$run_url" --digest "$digest" --tags "$tags" --promoted="$promoted" --out "state/$TAG.json"
