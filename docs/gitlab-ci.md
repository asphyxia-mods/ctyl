# GitLab CI

`.gitlab-ci.yml` runs the same release pipeline as `.github/workflows/`, using the same scripts. The ctyl jobs run on a self-hosted runner rather than GitLab.com's shared runners.

| GitHub Actions | GitLab CI |
|---|---|
| `ci.yml` (PRs, branch pushes) | `ci` mode: merge requests and pushes to branches other than `main` |
| `watch.yml` (schedules, dispatch, `main` pushes) | `watch` mode: schedules, **Run pipeline**, trigger/API calls, and `main` pushes that touch image inputs |
| `pipeline.yml` (reusable workflow, matrix per line) | A child pipeline generated per run by `scripts/gitlab-pipeline.sh` from `ci/gitlab/release.yml` |
| `ghcr.io/<owner>/<repo>` | `$CI_REGISTRY_IMAGE` (`registry.gitlab.com/<namespace>/<project>`) |
| Keyless signing with GitHub OIDC | Keyless signing with GitLab OIDC (`id_tokens: SIGSTORE_ID_TOKEN`) |
| `GITHUB_TOKEN` for pushes and issues | `CTYL_GITLAB_TOKEN` (see below) |
| Native arm64 runners | `arm64` under QEMU emulation on the same runner (`arm64` Minecraft tests cover vanilla and Paper only) |
| `actions/attest-build-provenance` | Not available; Cosign signatures, SPDX SBOMs, and gate attestations are still produced |

The GitHub workflows remain in the repository. Both systems are independent and have their own container registry, signing identity, and `release-state` branch.

## Runner setup

A single VM (`ctyl-runner`, an Incus VM on `ra1n`) runs `gitlab-runner` with two registrations:

* **Shell executor** (tagged `ctyl`, untagged jobs disabled): Runs all ctyl jobs. Needs Docker, `bubblewrap` with unprivileged user namespaces, `qemu-user` binfmt (registered with the fix-binary flag), a JDK (`javac`), `jq`, `shellcheck`, `skopeo`, `gcc`, `git`, and `curl`. Jobs install Go, `apko`, `melange`, `cosign`, and `grype` automatically using the versions pinned in `scripts/tool-versions.env`.
* **Docker executor** (untagged): Runs GitLab's SAST and Secret Detection jobs so they don't consume GitLab.com compute minutes either.

The runner is configured with `concurrent = 1`, so jobs execute sequentially while keeping Java lines independent in the pipeline graph. Build jobs pass image tarballs and local packages to test and publish jobs through `/var/lib/ctyl-ci/pipelines/<pipeline id>` (`scripts/ci-candidate.sh`), so only small reports and pass markers are uploaded as GitLab artifacts. Because `ci` and `watch` share this runner and its `.cache/` directory, do not allow untrusted external merge requests to execute on the `ctyl` runner.

Each job also sets `TMPDIR` inside that pipeline directory because container tests leave behind files owned by container UIDs (such as font caches) that only root can delete. A systemd tmpfiles rule clears pipeline directories after 3 days, and a daily timer prunes Docker images older than 48 hours. Minecraft server downloads are cached in `/var/lib/ctyl-ci/minecraft`. Because of this shared local directory, every ctyl job has to run on this runner.

### Release probe

A systemd timer on the same VM runs `scripts/probe.sh` every 15 minutes, outside the single-slot job queue. It checks three release sources.

* **Wolfi packages:** For each architecture, the probe tracks the package names in the published images from `release-state`. It reuses the ETag for `APKINDEX.tar.gz` only while that set of names stays the same. Adding or removing a name forces a fresh download. Newly watched packages get a baseline, while new versions of previously watched packages still trigger a pipeline.
* **Upstream OpenJDK:** It runs `git ls-remote` against each line's upstream repository to find new GA tags.
* **Vendor releases:** For any line that is behind upstream or unverified, the probe checks every fallback vendor, including when the published image already uses Corretto or Temurin. For current, verified lines, it checks just the published vendor and skips vendor checks for Wolfi images. The checks use conditional requests (`If-None-Match`). The Corretto check uses the GitHub API without a token (60 requests per hour per IP, shared with CI jobs on the VM). Set `GITHUB_TOKEN` in `/etc/ctyl-probe/env` if that ever runs short.

When a check finds a new release, the probe starts a watch pipeline with a pipeline trigger token, and that pipeline's `plan` job decides what to rebuild. The Wolfi index changes every few minutes, so most probes download it, about 9 MB per architecture. Removed versions (retention cleanup) and packages outside the images are ignored. If fetching `release-state` or triggering the pipeline fails, the probe keeps its previous memo and retries on the next run.

Setup (as root):

1. Create a trigger token under **Settings → CI/CD → Pipeline trigger tokens** and save it as `/etc/ctyl-probe/trigger-token` (mode `0600`, owned by root; systemd passes it to the service as a credential).
2. Create `/etc/ctyl-probe/env`:

   ```sh
   CTYL_PROBE_REPO=https://gitlab.com/<namespace>/<project>.git
   CTYL_PROBE_TRIGGER_URL=https://gitlab.com/api/v4/projects/<project id>/trigger/pipeline
   ```

3. Install the units and start the timer:

   ```sh
   install -m 0644 ci/systemd/ctyl-probe.service ci/systemd/ctyl-probe.timer /etc/systemd/system/
   systemctl daemon-reload && systemctl enable --now ctyl-probe.timer
   ```

The service clones the repository into `/var/lib/ctyl-probe/src` and fast-forwards it on every run. The probe requires the `release-state` branch created by the first recorded release. The first successful run installs the pinned Go toolchain and records a baseline without triggering a pipeline. Check runs with `journalctl -u ctyl-probe`. Fetch and trigger errors show up as failed units.

If a previously observed release record disappears, the probe reports an error and keeps the previous package index and affected vendor baselines. When the record returns, the next probe can still detect releases published during the gap. A Java line awaiting its first publication can have no record.

## One-time project setup

1. **Settings → CI/CD → Runners:** Register both runners described above and disable **instance runners** so untagged jobs go to the local Docker runner.
2. **Settings → CI/CD → General pipelines → Timeout:** Set to at least **3h** (test jobs request 3h, and GitLab caps jobs at the project timeout).
3. **Settings → CI/CD → Variables:** Add `CTYL_GITLAB_TOKEN` (masked and protected). It needs `api` and `write_repository` scopes from a user allowed to push to `main` (a personal access token, or a project access token on Premium/Ultimate). The pipeline uses it to commit to `release-state` and `main` (README status) as `ctyl-bot`, and to manage alert issues. Planning and building still work without it, but nothing gets recorded. You can also set an optional read-only `GITHUB_TOKEN` to raise GitHub API rate limits during upstream OpenJDK tag checks.
4. **Build → Pipeline schedules** (both targeting `main`):
   * Every 6 hours (e.g. `17 */6 * * *`), no variables. This is the backstop for the [release probe](#release-probe): a full fresh resolution, the registry digest cross-check, retries for non-verified images, and the `prefer_fresh` vendor fallback once upstream lag passes `upstream_lag_fallback_hours`.
   * Daily (e.g. `43 4 * * *`), with `CTYL_FORCE=true` for a full rebuild, re-test, and re-gate.
5. **Settings → General → Visibility → Container registry:** Set to *Everyone with access* so panels can pull images without logging in.
6. If `main` is protected, make sure the token's user can push to it. The `release-state` branch is created automatically on the first recorded publication.

## Running and triggering pipelines

* **Manual runs:** **Build → Pipelines → Run pipeline** on `main` exposes the `watch` variables: `CTYL_LINES` (e.g. `17,21`, leave empty for all), `CTYL_FORCE`, `CTYL_PREFER_FRESH` (for emergencies), and `CTYL_REASON`.
* **External triggers:** You can trigger a run from an external webhook relay using a token from **Settings → CI/CD → Pipeline trigger tokens**:

  ```sh
  curl -X POST --fail -F token=$TRIGGER_TOKEN -F ref=main -F 'variables[CTYL_LINES]=17' \
    https://gitlab.com/api/v4/projects/<project id>/trigger/pipeline
  ```

Watch runs, per-line publications, and writes to `release-state` are serialized with `resource_group`, so queued runs wait their turn instead of cancelling the active one. The automated README status commits pushed to `main` don't trigger new pipelines.

## Verifying GitLab-published images

```sh
cosign verify registry.gitlab.com/asphyxiamywife/ctyl:java_21 \
  --certificate-identity-regexp '^https://gitlab\.com/asphyxiamywife/ctyl//[^@]+@refs/heads/main$' \
  --certificate-oidc-issuer https://gitlab.com
```

The security gate attestation type is `https://gitlab.com/asphyxiamywife/ctyl/attestations/security-gate/v1`. When using `ctyl-deploy`, pass `--verify-issuer https://gitlab.com` and set the state URL to `https://gitlab.com/asphyxiamywife/ctyl/-/raw/release-state/state` (substitute your own `<namespace>/<project>` if running on a fork).
