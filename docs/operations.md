# Maintainer operations

GitHub Actions builds and publishes `ghcr.io/asphyxia-mods/ctyl`. Pull requests and pushes to development branches run `ci.yml` without publication. CI and the release pipeline share `validate.yml`. It builds on Ubuntu 26.04 x64 with QEMU for cross-architecture packaging, then tests on native Ubuntu 26.04 x64 and Arm64 runners. Only `pipeline.yml` publishes the validated images. Separate jobs download candidates and digest markers from the same workflow run. Candidates expire after three days. Rebuild if they have expired.

## One-time repository setup

1. Enable GitHub Actions, Issues, CodeQL default setup, secret scanning and private vulnerability reporting. Allow the pinned actions under `.github/`.
2. Give this repository Actions access to its GHCR package. Publication uses `ghcr.io/<owner>/<repo>`. Make the package public so panels can pull anonymously.
3. Allow `github-actions[bot]` to update `release-state` and the status block on `main`. The first recorded publication creates `release-state`.
4. Run **Actions → watch → Run workflow** on `main` with **force** checked for the initial build. Run **probe** after recording the first release to establish a baseline.

Jobs request scoped `GITHUB_TOKEN` permissions for the registry, repository, workflow dispatch and issues. Signing uses keyless GitHub OIDC. The external timer needs separate permission to dispatch the probe.

## Release probe

The `ctyl-probe-dispatch.timer` systemd user timer requests a run of `probe.yml` on `main` every 15 minutes at :09, :24, :39 and :54 UTC. GitHub lists these runs as `workflow_dispatch`. The timer host invokes an authenticated GitHub CLI in an Incus guest. Both the guest and its CLI login must stay available. The probe itself runs on GitHub-hosted Ubuntu 26.04.

To set up an equivalent timer, run the following command from a oneshot service with GitHub Actions write permission on the target repository. Use `OnCalendar=*-*-* *:09/15:00 UTC`, `AccuracySec=1s` and `Persistent=true` in the timer. Enable lingering for a user timer that must run after logout.

```sh
gh workflow run probe.yml --repo OWNER/REPO --ref main
```

Check the next dispatch with `systemctl --user list-timers ctyl-probe-dispatch.timer` and inspect dispatch errors with `journalctl --user -u ctyl-probe-dispatch.service`. A successful dispatch means GitHub accepted the request. Check **Actions → probe** for the result. The service retries failed requests after one minute, up to three attempts in ten minutes.

The probe checks the Wolfi indexes for packages in published images, upstream OpenJDK GA tags, and relevant Corretto and Temurin releases. It stores observations in the Actions cache. The first run after cache eviction establishes a new baseline. A change dispatches `watch.yml` on `main`. A failed fetch, probe or dispatch leaves the last successful baseline in place for retry.

## Routine operation

* Every six hours `watch.yml` resolves fresh Wolfi packages and checks policy, verification status, upstream lag, vendor releases and live registry digests against `release-state`. This also catches updates missed by a delayed probe or cache eviction.
* The daily run at 03:47 UTC forces a rebuild, test and security evaluation for every supported line.
* An external webhook can send `repository_dispatch` with `event_type=upstream-release` and optional `client_payload.lines` such as `"17,21"`.
* **Pushes to `main`:** Any push touching image inputs, policy, or release tooling triggers the same planner.
* **README updates:** After every recorded publication or status change, the pipeline regenerates the image table in `README.md` (between the `ctyl:status` markers) and commits it to `main` if anything changed.
* **Upstream checks.** When an upstream GA is known, missing or invalid source metadata on a published build triggers the same alert and `prefer_fresh` rebuild as a failed Git ancestry check. Rebuilds of vendor releases also use `prefer_fresh` so they can pick up a newer vendor release while Wolfi is behind.
* **Safe retries.** Promotion orders builds by `GITHUB_RUN_ID`, which retries preserve. A tag change requires a newer run and a Java release at least as recent as the live one. If policy changed, support ended or an override expired, review the [promotion checks](security-policy.md#jdk-sources) before retrying. The record job skips writing state if the live tag already moved on. Retries run scripts from the original commit, so avoid retrying pipelines from before these safeguards were added.
* **Issue alerts:** Problems are tracked in two issues: **"Security status alerts"** (updated in place and closed automatically once clear) and **"Release pipeline failure"** (a comment is added for each failed run).

### Reading status dates and rebuild reasons

The README separates three dates: the runtime's `JAVA_VERSION_DATE` (the Java release date embedded by the distributor, not when Wolfi packaged it), the container build time, and the image publication time. The state files also store `upstream_latest_ga_date`, which can be newer than the bundled runtime if Wolfi hasn't caught up yet.

The `rebuild_reasons` field compares each new image directly against the previous published state (Java version/source or distribution changes, Java package revisions, non-Java Wolfi package updates, and image/launcher changes). Anything else is listed as other image inputs. These reflect actual input diffs rather than guessing from what triggered the run. Identical digests keep their original build/publish times and reasons; older records without those fields simply show unknown/unrecorded until updated.

Each state record also keeps a short `changelog`: one entry per newly published digest, newest first, rotated to the last five. An entry lists the concrete differences from the previous image: Java version, distribution, or package revision moves, and non-Java Wolfi package bumps grouped by source package (for example `glibc 2.44-r35 → 2.44-r36`). Additions and removals are listed too, as are changes seen on only one architecture, and long lists are capped. When nothing else explains a new digest, the image source revisions are shown. Identical daily rebuilds don't add entries. The changelog is rendered in `STATUS.md` on `release-state` and in a collapsed section of the README status.

The publish job uses `scripts/metadata.sh` to look up the previous record. A missing branch or new tag starts a fresh history. If Git fails or the previous record is invalid, the publish job fails without replacing the history.

### Recovering a GHCR publication after a metadata failure

The floating tag can move before the publish job writes its state artifact. Once the error is resolved, re-run the failed `publish java_<N>` job in the same Actions run. If the tag already points at the tested digest, promotion leaves it in place and the job regenerates the artifact from the previous history. If the original attempt never wrote metadata, the publication time reflects the successful retry.

Check that `record` runs with the new artifact. Retry it if it already ran without that artifact. Only this job commits `release-state` and refreshes the README. It checks the live tag and run ID before accepting the record. Recording the same digest again preserves the changelog and adds no duplicate latency entry.

## Emergency security release

1. If a fix is out before an official advisory exists, add `policy/advisories/<id>.yaml` or create an expiring `baseline` override pointing to the fix commit (see `policy/overrides/README.md`).
2. Go to **Actions → watch → Run workflow** on `main`. Set `lines` (e.g. `17,21`), enable `force`, and enter a `reason`. Enable `prefer_fresh` if Wolfi is behind Corretto or Temurin.
3. Follow the job summaries and `gate-java_<N>` artifacts through the gate, tests, publication, signature checks and promotion.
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

The dedicated Wolfi image in `ci/tools/image` contains Go, apko, Melange, Cosign, Grype and actionlint. The planner runs inside it. Other jobs extract the native tools to `.tools/` so Docker, Bubblewrap, QEMU and signing run on the GitHub host. The 15-minute probe keeps its smaller Go-only cache.

The **cache-tools** workflow primes the x64 and Arm64 Actions caches on `main` when the pin or setup changes. Each cache holds the raw image index, platform manifest and the last two compressed layers of the Dockerfile (installer files and tool binaries). Keep these layers last when editing the recipe. Each job verifies the digest chain from `ci/tools/image` before extracting anything. A missing or corrupt entry triggers a fresh fetch from GHCR. To replace a corrupt Actions cache, delete its `wolfi-tools-v1-` entry and run **cache-tools** on `main`.

Run a tool locally from the pinned image with `ci/tools/run.sh apko version`. The wrapper mounts the checkout read-write and runs as the calling user. For a local rebuild, use `docker build -f ci/tools/Dockerfile -t ctyl-tools .`.

When bumping a tool in `scripts/tool-versions.env`, update its version and all of its SHA-256 checksums together. Prefer releases that have been out for at least 7 days. If updating GitHub Actions workflows, pin actions by full commit SHA with the version tag in a comment.

The **ci-tools** workflow runs on changes to the image recipe, installer, version pins or workflow on `main`. Run it manually to refresh Wolfi packages. Each platform gets a native smoke test before publication. The workflow signs the combined index and verifies build provenance. It publishes to `ghcr.io/<owner>/<repo>:ci-tools-<run-id>` without moving any Java tag.

Review the verified digest in the job summary and commit the full `ghcr.io/<owner>/<repo>@sha256:…` reference in `ci/tools/image`. Until the pin matches the installer and version file, the wrapper rejects the stale tools. Keep the referenced image in GHCR. To roll back, restore the matching pin, installer and version file together.

## Local development

```sh
scripts/install-tools.sh                 # install pinned Go/apko/melange/cosign/grype in .tools/
make test                                # unit tests, fuzz smoke test, shellcheck
make image LINE=21 ARCHS=x86_64          # build + hygiene check + security gate
make image-test LINE=21                  # Wings/Calagopus-profile runtime tests (Docker)
make minecraft LINE=21                   # real server tests (downloads ~1 GB, accepts EULA for test servers)
tests/security/regression.sh             # Java4Shell gate regression with real packages
```
