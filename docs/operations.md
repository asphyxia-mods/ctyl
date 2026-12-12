# Maintainer operations

This page describes the GitHub Actions setup. For GitLab CI on the
self-hosted runner, see [gitlab-ci.md](gitlab-ci.md).

## One-time repository setup

Done for `asphyxia-mods/ctyl`. To set up a fork, follow the same steps:

1. The image name is `ghcr.io/<owner>/<repo>`, derived from
   `github.repository`.
2. **Organization settings → Packages → Package creation** must allow
   **public** packages. With only private allowed, the first push fails with
   `DENIED` on the manifest PUT.
3. After the first publication, set the GHCR package visibility to
   **public** (Package settings → Change visibility) so panels can pull
   anonymously.
4. The workflows commit to `release-state` (state records) and to `main`
   (the README status section) as `github-actions[bot]` using
   `GITHUB_TOKEN`. If you protect these branches, allow that.
5. Optional: an external webhook relay can trigger `repository_dispatch` with
   `event_type=upstream-release` (`client_payload.lines`, e.g. `"17,21"`).

No other secrets are needed. Registry pushes use `GITHUB_TOKEN` and signing
uses keyless OIDC.

## Routine

* **Hourly** (`watch.yml`): fresh Wolfi resolution and upstream GA check
  for every line. A changed inputs digest, policy digest, non-verified
  status, upstream lag or registry mismatch triggers the pipeline for that
  line.
* **Daily** (04:43 UTC): forced rebuild, re-test and re-gate of every line.
  Unchanged inputs reproduce the same digest, which is then not re-published;
  only the status is refreshed.
* **Push to `main`** touching image inputs, policy or tooling runs the same
  planner.
* After every recorded publication or status change, the pipeline
  regenerates the image table in `README.md` (between the
  `ctyl:status` markers) and commits it to `main` if it changed.
* Re-running a run (or a failed job) is safe. Promotion orders releases by
  GitHub run ID, which a re-run keeps. It refuses to move a floating tag to an
  image from an older run than the current one, or to an image gated under a
  policy other than the one on `main` now. The record job keeps a newer run's
  state record. It also skips a record when the live tag points at a
  different digest. A re-run executes its original commit's workflows and
  scripts, so do not re-run runs started before these checks existed.
* Alerts go to two issues: **"Security status alerts"** (updated in place,
  closed automatically when clear) and **"Release pipeline failure"** (one
  comment per failed run).

The README separates the runtime's `JAVA_VERSION_DATE`, container build time,
and image publication time. The runtime date is the Java release date embedded
by its distributor; it is not proof of when Wolfi published an APK. The state
also retains `upstream_latest_ga_date` as the latest upstream GA tag date, which
can refer to a release newer than the bundled runtime.

`rebuild_reasons` compares the new image with its previous published state:
Java version/source or distribution changes, Java package revisions, non-Java
Wolfi package versions, and image/launcher sources. Multiple changes are listed
together. Unclassified changes are labelled as other image inputs. These are
observed changes, not guesses based on a workflow trigger. Identical digests
retain their original publication details and rebuild reasons. Older state
records have unknown release dates and unrecorded reasons until new evidence
is recorded.

## Emergency security release

1. If a fix is public but no advisory exists yet: add
   `policy/advisories/<id>.yaml`, or an expiring `baseline` override with the
   fix commit (`policy/overrides/README.md`).
2. Run **Actions → watch → Run workflow** with `lines` set (e.g. `17,21`),
   `force` on, and, if Wolfi lags a vendor, `prefer_fresh` on.
3. Follow the run summary: gate tables per candidate, then tests, publish,
   signature verification and promotion.
4. If no fixed build exists anywhere, the line is marked `vulnerable` and
   alerted. A maintainer may accept a declared JVM mitigation with an
   expiring `accept-mitigated` override. That is a visible, reviewed
   decision, and the status stays `vulnerable`.
5. Notify operators to run `ctyl-deploy` (`deployment.md`).

## Measuring latency

`release-state/state/latency.jsonl` holds one record per publication with
`upstream_latest_ga_date`, `published_at` and `latency_hours`. Example:

```sh
git show origin/release-state:state/latency.jsonl | jq -s 'map(select(.latency_hours)) | group_by(.tag) | map({tag: .[0].tag, worst: (map(.latency_hours) | max), last: .[-1].latency_hours})'
```

The planner raises an alert when an upstream GA is older than
`publication_target_hours` (`policy/gate.yaml`) and still not published.

## Retiring a line

When `security_support_until` passes, the line stops being rebuilt and
promoted, and the planner alerts. The watch workflow then records the line as
`unsupported` on the `release-state` branch and refreshes the README.
`ctyl-deploy` refuses to roll servers onto it. Announce it,
then move the line to `unsupported:` in `java-lines.yaml` with a reason. Do
**not** retag it to another major version.

## Updating the toolchain

Update a version and **all** of its sha256 values in
`scripts/tool-versions.env` together. Prefer releases older than 7 days. Pin
new or updated actions by commit SHA, with the tag in a comment.

## Local development

```sh
scripts/install-tools.sh                 # pinned Go/apko/melange/cosign/grype in .tools/
make test                                # unit tests, fuzz smoke, shellcheck
make image LINE=21 ARCHS=x86_64          # build + hygiene + gate
make image-test LINE=21                  # Wings/Calagopus-profile runtime tests (Docker)
make minecraft LINE=21                   # real servers (downloads ~1 GB, accepts the EULA for test servers)
tests/security/regression.sh             # Java4Shell gate regression with real artifacts
```
