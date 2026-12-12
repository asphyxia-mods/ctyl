# GitLab CI

`.gitlab-ci.yml` runs the same release process as `.github/workflows/`, built
from the same scripts. The ctyl jobs run on a self-hosted runner, not on
GitLab.com's shared runners.

| GitHub Actions | GitLab CI |
|---|---|
| `ci.yml` (PRs, branch pushes) | `ci` mode: merge requests and pushes to branches other than `main` |
| `watch.yml` (schedules, dispatch, `main` pushes) | `watch` mode: schedules, **Run pipeline**, trigger/API calls and `main` pushes that change image inputs, all on `main` only |
| `pipeline.yml` (reusable, matrix per line) | a child pipeline generated per run by `scripts/gitlab-pipeline.sh` from the templates in `ci/gitlab/release.yml` |
| `ghcr.io/<owner>/<repo>` | `$CI_REGISTRY_IMAGE` (`registry.gitlab.com/<namespace>/<project>`) |
| keyless signing with GitHub OIDC | keyless signing with GitLab OIDC (`id_tokens: SIGSTORE_ID_TOKEN`) |
| `GITHUB_TOKEN` pushes and issues | `CTYL_GITLAB_TOKEN` (see below) |
| native arm64 runners | arm64 under qemu emulation on the same runner; arm64 Minecraft tests cover vanilla and Paper only |
| `actions/attest-build-provenance` | not available. Signature, SBOM and gate attestations are produced as on GitHub |

The GitHub workflows stay in the repository. The two systems don't share
state: each one has its own registry, signer identity and `release-state`
branch.

## Runner

One VM (`ctyl-runner`, an Incus VM on ra1n) runs gitlab-runner with two
registrations:

* **shell executor**, tag `ctyl`, untagged jobs off. Runs every ctyl job. It
  needs Docker, bubblewrap with unprivileged user namespaces, qemu-user
  binfmt (registered with the fix-binary flag), a JDK (`javac`), jq,
  shellcheck, skopeo, gcc, git and curl. The jobs install Go, apko, melange,
  cosign and grype themselves from `scripts/tool-versions.env`.
* **docker executor**, untagged. Runs GitLab's SAST and Secret Detection
  jobs, so they don't use GitLab.com compute minutes either.

`concurrent = 1`: jobs run one at a time, and lines are still independent of
each other in the job graph. Build jobs hand image archives and packages to
the test and publish jobs through `/var/lib/ctyl-ci/pipelines/<pipeline id>`
(`scripts/ci-candidate.sh`). Only reports and pass markers are uploaded as
GitLab artifacts. Each job's `TMPDIR` is there too, because image tests leave
files owned by container users that only root can delete. A tmpfiles rule
deletes pipeline directories after 3 days,
and a daily timer prunes Docker images older than 48 hours. Minecraft server
downloads are cached in `/var/lib/ctyl-ci/minecraft`. Every job must run on
this one runner.

## One-time project setup

1. **Settings → CI/CD → Runners**: register the two runners above, and turn
   off **instance runners** for the project so untagged jobs go to the
   docker runner.
2. **Settings → CI/CD → General pipelines → Timeout**: at least **3h** (test
   jobs ask for 3h, and GitLab caps job timeouts at the project setting).
3. **Settings → CI/CD → Variables**: add `CTYL_GITLAB_TOKEN`, masked and
   protected. It must hold a token with the `api` and `write_repository`
   scopes from a user who may push to `main`: a personal access token, or a
   project access token on Premium/Ultimate. It's used to commit to
   `release-state` and `main` (README status) as `ctyl-bot`, and to open,
   update and close the alert issues. Without it, planning and building
   still work, but nothing is recorded.
   Optional: `GITHUB_TOKEN` (any read-only token) raises the GitHub API rate
   limit for upstream OpenJDK tag lookups.
4. **Build → Pipeline schedules**, both on `main`:
   * hourly, e.g. `17 * * * *`, with no variables;
   * daily, e.g. `43 4 * * *`, with `CTYL_FORCE` = `true` (full rebuild,
     re-test and re-gate).
5. **Settings → General → Visibility → Container registry**: *Everyone with
   access*, so that panels can pull anonymously from the public project.
6. If `main` is protected, the token's user must be allowed to push to it.
   `release-state` is created by the first recorded publication.

## Running and triggering

* **Build → Pipelines → Run pipeline** on `main` shows the `watch` inputs:
  `CTYL_LINES` (e.g. `17,21`, empty = all), `CTYL_FORCE`,
  `CTYL_PREFER_FRESH` (emergency) and `CTYL_REASON`.
* External trigger (a vendor release webhook relay), with a pipeline trigger
  token from **Settings → CI/CD → Pipeline trigger tokens**:

  ```sh
  curl -X POST --fail -F token=$TRIGGER_TOKEN -F ref=main -F 'variables[CTYL_LINES]=17' \
    https://gitlab.com/api/v4/projects/<project id>/trigger/pipeline
  ```

* Watch runs are serialized (`resource_group: watch`), as are publications
  per line and writes to `release-state`. A queued run waits rather than
  cancelling the running one.
* The README status commits that the pipeline pushes to `main` don't start
  pipelines.

## Verifying GitLab-published images

```sh
cosign verify registry.gitlab.com/<namespace>/<project>:java_21 \
  --certificate-identity-regexp '^https://gitlab.com/<namespace>/<project>//' \
  --certificate-oidc-issuer https://gitlab.com
```

The security gate attestation type is
`https://gitlab.com/<namespace>/<project>/attestations/security-gate/v1`.
`ctyl-deploy` takes the issuer with `--verify-issuer https://gitlab.com`, and
the state URL is
`https://gitlab.com/<namespace>/<project>/-/raw/release-state/state`.
