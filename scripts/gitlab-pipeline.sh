#!/usr/bin/env bash
# Writes the GitLab child pipeline for a release run from a lines array
# ([{"major": N, "prefer_fresh": bool, "minimum_runtime": version}]): build → test on amd64
# and arm64 → (publish), then one record and one alert job when publishing.
# Lines only depend on their own jobs, so one failing line never blocks the
# others. Job bodies are the templates in ci/gitlab/release.yml. The output
# is JSON, which GitLab reads as YAML.
# Usage: scripts/gitlab-pipeline.sh <lines.json> <publish: true|false> [reason]
set -euo pipefail
lines=${1:?lines.json}
publish=${2:?publish: true|false}
reason=${3:-}
[[ $publish == true || $publish == false ]] || { echo "publish must be true or false" >&2; exit 2; }

jq --argjson publish "$publish" --arg reason "$reason" '
  def build_job: "build:java_\(.major)";
  def test_job($arch): "test:java_\(.major):\($arch)";
  def publish_job: "publish:java_\(.major)";
  def line_vars: {MAJOR: (.major | tostring)};
  # Emulated arm64 runs are slow, so they cover the two most common servers.
  def minecraft_servers($arch): "^java_\(.major)/" + (if $arch == "arm64" then "(vanilla|paper)" else "" end);

  def line_jobs:
    {(build_job): {extends: ".build", variables: (line_vars + {PREFER_FRESH: (.prefer_fresh | tostring), CTYL_MINIMUM_RUNTIME: (.minimum_runtime // "")})}}
    + ([("amd64", "arm64") as $arch
        | {(test_job($arch)): {extends: ".test", needs: [{job: build_job, artifacts: false}],
            variables: (line_vars + {TEST_ARCH: $arch, CTYL_MC_SERVERS: minecraft_servers($arch)})}}] | add)
    + if $publish then
        {(publish_job): {extends: ".publish", resource_group: "publish-java_\(.major)",
          needs: [build_job, test_job("amd64"), test_job("arm64")], variables: line_vars}}
      else {} end;

  . as $lines
  | ([$lines[] | line_jobs] | add // {}) as $jobs
  | {include: [{local: "ci/gitlab/common.yml"}, {local: "ci/gitlab/release.yml"}],
     variables: {CTYL_PUBLISH: ($publish | tostring), CTYL_REASON: {value: $reason, expand: false}}}
    + if ($lines | length) == 0 then {"nothing-to-build": {extends: ".nothing-to-build"}} else $jobs end
    + if $publish and ($lines | length) > 0 then
        {record: {extends: ".record", needs: [$lines[] | build_job, publish_job]},
         alert: {extends: ".alert", needs: (($jobs | keys) + ["record"])}}
      else {} end
' "$lines"
