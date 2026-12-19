#!/usr/bin/env bash
set -euo pipefail

cd "$(dirname "$0")/../.."
image=$(<ci/tools/image)
[[ $image =~ ^ghcr\.io/[a-z0-9._/-]+@sha256:[a-f0-9]{64}$ ]] || {
  echo "ci/tools/image must pin a GHCR image by digest" >&2
  exit 1
}
case $(uname -m) in
  x86_64) arch=amd64 ;;
  aarch64|arm64) arch=arm64 ;;
  *) echo "Unsupported architecture" >&2; exit 1 ;;
esac

cache=.cache/ci-tools
verify_digest() {
  local digest=$1 file=$2
  [[ $digest =~ ^sha256:[a-f0-9]{64}$ && -f $file ]] &&
    echo "${digest#sha256:}  $file" | sha256sum --check --status
}

# The final COPY and RUN in the Dockerfile supply the pins and native tools.
verify_layers() {
  local manifest
  verify_digest "${image##*@}" "$cache/index.json" || return 1
  manifest=$(jq -er --arg arch "$arch" '.manifests[] |
    select(.platform.os == "linux" and .platform.architecture == $arch) | .digest' "$cache/index.json") || return 1
  verify_digest "$manifest" "$cache/manifest.json" || return 1
  pins=$(jq -er '.layers[-2].digest' "$cache/manifest.json") || return 1
  tools=$(jq -er '.layers[-1].digest' "$cache/manifest.json") || return 1
  verify_digest "$pins" "$cache/${pins#sha256:}" &&
    verify_digest "$tools" "$cache/${tools#sha256:}"
}

if ! verify_layers; then
  echo "Fetching Wolfi tools for $arch from $image"
  work=$(mktemp -d)
  trap 'rm -rf "$work"' EXIT
  mkdir -p "$cache"
  skopeo inspect --raw "docker://$image" > "$cache/index.json"
  skopeo copy --preserve-digests "docker://$image" "dir:$work"
  cp "$work/manifest.json" "$cache/"
  for digest in $(jq -r '.layers[-2:][].digest' "$work/manifest.json"); do
    mv "$work/${digest#sha256:}" "$cache/"
  done
  verify_layers || { echo "Wolfi tools digest verification failed" >&2; exit 1; }
fi

mkdir -p .tools
tar -xzf "$cache/${pins#sha256:}" -C .tools --strip-components=2 opt/ctyl/scripts
for file in install-tools.sh tool-versions.env; do
  cmp "scripts/$file" ".tools/scripts/$file" || {
    echo "Rebuild the ci-tools image and update ci/tools/image for scripts/$file" >&2
    exit 1
  }
done
tar -xzf "$cache/${tools#sha256:}" -C .tools --strip-components=2 opt/ctyl/bin opt/ctyl/go
