#!/usr/bin/env bash
set -euo pipefail

cd "$(dirname "$0")/../.."
image=$(<ci/tools/image)
[[ $image =~ ^ghcr\.io/[a-z0-9._/-]+@sha256:[a-f0-9]{64}$ ]] || {
  echo "ci/tools/image must pin a GHCR image by digest" >&2
  exit 1
}

exec docker run --rm --user "$(id -u):$(id -g)" --env HOME=/tmp --env GITHUB_TOKEN \
  --volume "$PWD:/workspace" --workdir /workspace "$image" bash -ec '
    for file in install-tools.sh tool-versions.env; do
      cmp "scripts/$file" "/opt/ctyl/scripts/$file" || {
        echo "Rebuild the ci-tools image and update ci/tools/image for scripts/$file" >&2
        exit 1
      }
    done
    exec "$@"
  ' bash "$@"
