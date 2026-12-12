#!/usr/bin/env bash
# Hands a line's build outputs (image archives, packages, probe) from its build
# job to the test and publish jobs of the same pipeline through a directory on
# the self-hosted runner, instead of uploading them to GitLab as artifacts.
# The runner deletes pipeline directories after a few days.
# Usage: scripts/ci-candidate.sh save|restore <major>
set -euo pipefail
action=${1:?save|restore}
major=${2:?major}
store="${CTYL_CI_STORE:?}/pipelines/${CI_PIPELINE_ID:?}/java_$major"

case $action in
  save)
    rm -rf "$store"
    mkdir -p "$store"
    cp -a build/. "$store/"
    ;;
  restore)
    [[ -d $store ]] || {
      echo "no saved build of java_$major for pipeline $CI_PIPELINE_ID in $store (all jobs must run on the same runner)" >&2
      exit 1
    }
    mkdir -p build
    cp -a "$store/." build/
    ;;
  *) echo "unknown action $action" >&2; exit 2 ;;
esac
