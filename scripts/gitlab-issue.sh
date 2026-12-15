#!/usr/bin/env bash
# Keeps a GitLab issue, found by its exact title, up to date from CI.
#   report <title> <body>   comment on the open issue, or open one
#   sync <title> [body]     set the open issue's description, or open one;
#                           with an empty body, close the open issue
# Needs CTYL_GITLAB_TOKEN (api scope). Without it, warns and changes nothing.
set -euo pipefail
command=${1:?report|sync}
title=${2:?title}
body=${3:-}

if [[ -z ${CTYL_GITLAB_TOKEN:-} ]]; then
  echo "CTYL_GITLAB_TOKEN is not set; issue \"$title\" not updated" >&2
  exit 0
fi

api="${CI_API_V4_URL:?}/projects/${CI_PROJECT_ID:?}"
gitlab() {
  printf 'header = "PRIVATE-TOKEN: %s"\n' "$CTYL_GITLAB_TOKEN" | curl -sSf --retry 3 --config - "$@"
}
open_issue() {
  gitlab -X POST "$api/issues" --data-urlencode "title=$title" --data-urlencode "description=$body" \
    --data-urlencode "labels=security-release" >/dev/null
}
comment() { gitlab -X POST "$api/issues/$iid/notes" --data-urlencode "body=$1" >/dev/null; }

issue=$(gitlab -G "$api/issues" --data-urlencode state=opened --data-urlencode in=title --data-urlencode "search=$title" |
  jq -c --arg title "$title" 'map(select(.title == $title)) | first // empty')
iid=$(jq -r '.iid // empty' <<< "$issue")

case $command in
  report)
    if [[ -n $iid ]]; then comment "$body"; else open_issue; fi
    ;;
  sync)
    if [[ -z $body ]]; then
      [[ -z $iid ]] && exit 0
      comment "All alerts cleared by ${CI_PIPELINE_URL:-CI}."
      gitlab -X PUT "$api/issues/$iid" --data-urlencode state_event=close >/dev/null
    elif [[ -z $iid ]]; then
      open_issue
    elif [[ $(jq -r '.description // ""' <<< "$issue") != "$body" ]]; then
      gitlab -X PUT "$api/issues/$iid" --data-urlencode "description=$body" >/dev/null
    fi
    ;;
  *) echo "unknown command $command" >&2; exit 2 ;;
esac
