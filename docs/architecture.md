# Architecture

```
                 ┌──────────────── discovery (.gitlab-ci.yml watch: hourly + daily + push + trigger) ───────┐
                 │  apko lock (fresh Wolfi index, no cache)   git ls-remote/fetch OpenJDK GA tags            │
                 │  release-state/state/java_N.json           registry digest cross-check                    │
                 │                     └──────────── ctyl plan ────────────┘ → lines to rebuild + alerts     │
                 └──────────────────────────────────────────────────────────────────────────────────────────┘
                                                     │
┌──────────────────────────────── ci/gitlab/release.yml (per line) ──────────────────────────────────────────┐
│ build:   melange ctyl-launch ─┐                                                                             │
│          for dist in wolfi, corretto, temurin:                                                              │
│            [vendor-fetch: download + OpenPGP verify + melange repackage + ld.so check]                      │
│            ctyl render → apko lock → apko build (tarball, SBOMs) → ctyl hygiene → ctyl gate ─ pass? → select│
│          grype (fixable criticals block)                                                                     │
│ test:    amd64 (native) + arm64 (qemu): image tests under Wings/Calagopus settings, real Minecraft servers  │
│ publish: rebuild packages (byte-identical?) → apko publish (digest == tested?) → cosign sign →             │
│          attest SBOMs + gate report → verify → promote floating tag                                         │
│ record:  release-state branch (state, latency, STATUS.md) + README status   alert: issue on any failure     │
└────────────────────────────────────────────────────────────────────────────────────────────────────────────┘
                                                     │
                        ctyl-deploy (operator): status → prefetch → graceful stop → start → verify → rollback
```

## Components

| Area | Code | Notes |
|---|---|---|
| Runtime launcher | `cmd/ctyl-launch`, `internal/startup`, `internal/launch` | Standard library only, statically linked, packaged by `melange/ctyl-launch.yaml` |
| Image definition | `images/runtime-base.apko.yaml` + `internal/render` | Shared base config; per-line configs are rendered from `policy/java-lines.yaml` |
| Java release checks | `internal/gitcache`, `internal/evaluate`, `internal/vendor` | Checks upstream GA tags, git commit ancestry, and vendor archive signatures |
| Wolfi package resolution | `apko lock` in `scripts/plan.sh` and `scripts/build-line.sh` | Produces a lockfile recording exact package versions and hashes |
| Security policy | `policy/`, `internal/policy` | Java lines, distributions, advisories, overrides, and gate rules |
| Gate and hygiene | `cmd/ctyl gate`, `cmd/ctyl hygiene`, `internal/ociimage` | Inspects the built image tarball directly without needing Docker |
| CI orchestration | `scripts/*.sh`, `.gitlab-ci.yml` + `ci/gitlab/*` (plus `.github/workflows/*`) | Runs build → test → publish → record |
| Tests | `internal/**/*_test.go`, `tests/imagetest`, `tests/minecraft`, `tests/security` | `tests/harness` talks to the Docker API the same way Wings does |
| Deployment | `cmd/ctyl-deploy`, `internal/deploy` | Talks to Pterodactyl/Calagopus client APIs and the node's Docker daemon |

## Key design choices

* **Wolfi and apko instead of Dockerfiles:** Each image is declared as a package set with no `RUN` commands or install scripts executed during builds. Because nothing needs a shell at build time, removing the shell doesn't complicate updates; updating is just resolving a new lockfile.
* **Checking the built artifact:** Version strings and packaging recipes can be out of sync or misleading, so the gate reads the JDK `release` file straight out of the built tarball and verifies its source commit against upstream OpenJDK git history.
* **Conservative vendor fallbacks:** Corretto and Temurin builds are only used when Wolfi fails the gate (or when `--prefer-fresh` is set). They still have to pass the same gate, hygiene checks, and runtime tests.
* **Git-backed release state:** The planner compares fresh package resolutions against the `release-state` branch, so every published image and status change is tracked as a commit in git history.
* **Shared base across all Java lines:** All lines share one launcher, one base config, and one test suite. Line-specific details live in `policy/java-lines.yaml`.
* **No background services:** The container doesn't include any daemons, management endpoints, or telemetry. Release metadata lives in OCI annotations, Cosign attestations, and the `release-state` branch.
