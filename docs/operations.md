# Maintainer operations

The release pipeline runs on GitLab CI (`gitlab.com/asphyxiamywife/ctyl`) on a self-hosted runner. See [gitlab-ci.md](gitlab-ci.md) for runner provisioning, CI/CD variables, and schedules.

## One-time repository setup

For GitLab CI setup (runners, job timeouts, `CTYL_GITLAB_TOKEN`, pipeline schedules, and public container registry access), see [gitlab-ci.md](gitlab-ci.md#one-time-project-setup).

<details><summary>Alternative: setting up a fork on GitHub Actions</summary>

The `.github/workflows/` directory runs the same pipeline on GitHub Actions and GHCR:

1. The image name is `ghcr.io/<owner>/<repo>`, taken from `github.repository`.
2. Under **Organization settings → Packages → Package creation**, allow **public** packages. If only private packages are allowed, the first push fails with `DENIED`.
3. After the first release, change the GHCR package visibility to **public** (**Package settings → Change visibility**) so panels can pull anonymously.
4. Workflows push to `release-state` and `main` (for the README status block) as `github-actions[bot]` using `GITHUB_TOKEN`. Allow this if those branches are protected.
5. Optionally, an external webhook can trigger `repository_dispatch` with `event_type=upstream-release` and `client_payload.lines` (for example, `"17,21"`).

No extra secrets are needed on GitHub Actions, since registry pushes use `GITHUB_TOKEN` and signing uses keyless GitHub OIDC.

</details>

## Routine operation

* **Release probe (every 15 minutes, GitLab):** A systemd timer on the runner VM checks the Wolfi index for new versions of packages the published images contain, checks upstream repositories for new OpenJDK GA tags, and checks for vendor releases on lines that depend on one. On a hit it starts a watch pipeline. See [gitlab-ci.md](gitlab-ci.md#release-probe).
* **6-hourly schedule (`watch` pipeline; hourly on GitHub Actions, which has no probe):** Resolves fresh Wolfi packages and checks upstream OpenJDK GA tags for every Java line. If the inputs digest, policy digest, verification status, upstream lag, the published vendor's latest release (for lines on a Corretto or Temurin build), or live registry digest changed, it kicks off the child release pipeline for that line.
* **Daily schedule (`CTYL_FORCE=true`):** Forces a rebuild, re-test, and re-gate for every line. If inputs didn't change, the rebuild produces the same digest, so nothing is re-published and only the status timestamp is updated.
* **Pushes to `main`:** Any push touching image inputs, policy, or release tooling triggers the same planner.
* **README updates:** After every recorded publication or status change, the pipeline regenerates the image table in `README.md` (between the `ctyl:status` markers) and commits it to `main` if anything changed.
* **Upstream checks.** When an upstream GA is known, missing or invalid source metadata on a published build triggers the same alert and `prefer_fresh` rebuild as a failed Git ancestry check. Rebuilds of vendor releases also use `prefer_fresh` so they can pick up a newer vendor release while Wolfi is behind.
* **Safe retries.** Promotion orders builds by CI run ID (`CI_PIPELINE_ID` on GitLab, `GITHUB_RUN_ID` on GitHub), which retries preserve. A tag change requires a newer run and a Java release at least as recent as the live one. If policy changed, support ended or an override expired, review the [promotion checks](security-policy.md#jdk-sources) before retrying. The record job skips writing state if the live tag already moved on. Retries run scripts from the original commit, so avoid retrying pipelines from before these safeguards were added.
* **Issue alerts:** Problems are tracked in two issues: **"Security status alerts"** (updated in place and closed automatically once clear) and **"Release pipeline failure"** (a comment is added for each failed run).

### Reading status dates and rebuild reasons

The README separates three dates: the runtime's `JAVA_VERSION_DATE` (the Java release date embedded by the distributor, not when Wolfi packaged it), the container build time, and the image publication time. The state files also store `upstream_latest_ga_date`, which can be newer than the bundled runtime if Wolfi hasn't caught up yet.

The `rebuild_reasons` field compares each new image directly against the previous published state (Java version/source or distribution changes, Java package revisions, non-Java Wolfi package updates, and image/launcher changes). Anything else is listed as other image inputs. These reflect actual input diffs rather than guessing from what triggered the run. Identical digests keep their original build/publish times and reasons; older records without those fields simply show unknown/unrecorded until updated.

Each state record also keeps a short `changelog`: one entry per newly published digest, newest first, rotated to the last five. An entry lists the concrete differences from the previous image: Java version, distribution, or package revision moves, and non-Java Wolfi package bumps grouped by source package (for example `glibc 2.44-r35 → 2.44-r36`). Additions and removals are listed too, as are changes seen on only one architecture, and long lists are capped. When nothing else explains a new digest, the image source revisions are shown. Identical daily rebuilds don't add entries. The changelog is rendered in `STATUS.md` on `release-state` and in a collapsed section of the README status.

Both CI workflows use `scripts/metadata.sh` to look up the previous record. A missing branch or new tag starts a fresh history. If Git fails or the previous record is invalid, the publish job fails without replacing the history.

### Recovering a GitLab publication after a metadata failure

The floating tag can move before the publish job writes its state artifact. Once the error is resolved, retry `publish:java_<N>` in the same child pipeline. If the tag already points at the tested digest, promotion leaves it in place and the job regenerates the artifact from the previous history. If the original attempt never wrote metadata, the publication time reflects the successful retry.

Check that `record` runs with the new artifact. Retry it if it already ran without that artifact. Only this job commits `release-state` and refreshes the README. It checks the live tag and run ID before accepting the record. Recording the same digest again preserves the changelog and adds no duplicate latency entry.

## Emergency security release

1. If a fix is out before an official advisory exists, add `policy/advisories/<id>.yaml` or create an expiring `baseline` override pointing to the fix commit (see `policy/overrides/README.md`).
2. Go to **Build → Pipelines → Run pipeline** on `main` and set `CTYL_LINES` (e.g. `17,21`), `CTYL_FORCE=true`, and `CTYL_PREFER_FRESH=true` if Wolfi is lagging behind Corretto or Temurin. (On GitHub Actions, run **Actions → watch → Run workflow** with `lines`, `force`, and `prefer_fresh`.)
3. Watch the pipeline jobs and `summary.md` artifacts as each candidate goes through the gate, tests, publish, signature checks, and tag promotion.
4. If no vendor has a fixed build yet, the line is marked `vulnerable` and an alert issue is opened. If the advisory lists a JVM flag mitigation, a maintainer can temporarily allow promotion with an expiring `accept-mitigated` override, though the status stays `vulnerable`.
5. Let server operators know to run `ctyl-deploy` (see [deployment.md](deployment.md)).

## Tracking release latency

`release-state/state/latency.jsonl` records each publication with `upstream_latest_ga_date`, `published_at`, and `latency_hours`. It also records gate rejections and recoveries that change a published digest's status. The latest entry for a digest determines its rollout classification. To inspect the worst and most recent latency per tag:

```sh
git show origin/release-state:state/latency.jsonl | jq -s 'map(select(.latency_hours)) | group_by(.tag) | map({tag: .[0].tag, worst: (map(.latency_hours) | max), last: .[-1].latency_hours})'
```

If an upstream GA release stays unpublished for longer than `publication_target_hours` (configured in `policy/gate.yaml`), the planner raises an alert.

## Retiring a Java line

Once a line passes its `security_support_until` date, the pipeline stops building and promoting it and raises an alert. The `retire` job marks it as `unsupported` on `release-state` and updates `README.md`, and `ctyl-deploy` refuses to roll servers onto it. After announcing the retirement, move the line to the `unsupported:` section in `policy/java-lines.yaml` with a short explanation. Don't retag it to another major version.

## Updating the build toolchain

When bumping a tool in `scripts/tool-versions.env`, update its version and all of its SHA-256 checksums together. Prefer releases that have been out for at least 7 days. If updating retained GitHub Actions workflows, pin actions by full commit SHA with the version tag in a comment.

## Local development

```sh
scripts/install-tools.sh                 # install pinned Go/apko/melange/cosign/grype in .tools/
make test                                # unit tests, fuzz smoke test, shellcheck
make image LINE=21 ARCHS=x86_64          # build + hygiene check + security gate
make image-test LINE=21                  # Wings/Calagopus-profile runtime tests (Docker)
make minecraft LINE=21                   # real server tests (downloads ~1 GB, accepts EULA for test servers)
tests/security/regression.sh             # Java4Shell gate regression with real packages
```
