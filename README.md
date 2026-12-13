# ctyl

Hardened, shell-free, signed Java container images for Minecraft servers on **Pterodactyl**, **Calagopus**, or plain **Docker**.

Built entirely in this repository from upstream sources using [Wolfi](https://github.com/wolfi-dev/os) packages assembled with [apko](https://github.com/chainguard-dev/apko) and a static launcher packaged with [melange](https://github.com/chainguard-dev/melange) — with no dependency on third-party yolks, SDKMAN, or Docker Hub base images.

### Highlights

* **Minimal & shell-free** — No shell, package manager, or network tools. A small static launcher (`ctyl-launch`) expands panel startup commands without a shell and executes Java directly as PID 1.
* **Evidence-based security gate** — Before publishing, the release gate verifies the JDK's embedded source commit against upstream OpenJDK history for every known advisory. Vulnerable builds are never promoted; if Wolfi lags behind a fix, a signature-verified Amazon Corretto or Eclipse Temurin build is substituted automatically.
* **Fast automated updates** — Upstream Java releases and Wolfi packages are checked hourly, every line is rebuilt and re-tested daily, and emergency releases can be triggered manually.
* **Signed & reproducible** — Every release is rebuilt bit-for-bit from locked inputs before signing, and ships with a keyless Sigstore/Cosign signature (GitLab OIDC), SPDX SBOMs, and a signed security-gate report.

---

## Images

Multi-arch images (`linux/amd64` and `linux/arm64`) are published to the GitLab Container Registry at `registry.gitlab.com/asphyxiamywife/ctyl`.

### Choosing a tag

| Tag | Minecraft versions | Security support until |
|---|---|---|
| `java_8` | Minecraft ≤ 1.16.5, Forge 1.12.2 modpacks | 2030-12-31 |
| `java_11` | 1.16.5 | 2027-10-31 |
| `java_17` | 1.18 – 1.20.4 | 2027-10-31 |
| `java_21` | 1.20.5 – 1.21.11 | 2029-12-31 |
| `java_25` | 26.x | 2031-09-30 |
| `java_27` | 26.x (non-LTS) | 2027-03-31 |

> Java 22, 23, 24, and 26 are end of life and not built. A tag never moves to a different Java major version.

### Release status

<!-- ctyl:status:begin -->
_Generated from the [`release-state`](https://gitlab.com/asphyxiamywife/ctyl/-/tree/release-state) branch by the release pipeline. Last publication: 2026-12-13 01:25 UTC._

| Image | Java (release date) | Status | Change since previous image | Container built | Image published | Digest |
|---|---|---|---|---|---|---|
| `registry.gitlab.com/asphyxiamywife/ctyl:java_8` | 1.8.0_514 (wolfi 8.514-r1)<br>unknown | ✅ verified | first recorded publication | 2026-12-12 22:34 UTC | [2026-12-13 01:07 UTC](https://gitlab.com/asphyxiamywife/ctyl/-/pipelines/3190744274) | `sha256:2f29452cbc98` |
| `registry.gitlab.com/asphyxiamywife/ctyl:java_11` | 11.0.33.1 (wolfi 11.0.33.1-r1)<br>2026-11-17 | ✅ verified | first recorded publication | 2026-12-12 22:37 UTC | [2026-12-13 01:12 UTC](https://gitlab.com/asphyxiamywife/ctyl/-/pipelines/3190744274) | `sha256:3de64c7f82f8` |
| `registry.gitlab.com/asphyxiamywife/ctyl:java_17` | 17.0.21.1 (wolfi 17.0.21.1-r3)<br>2026-11-17 | ✅ verified | first recorded publication | 2026-12-12 22:40 UTC | [2026-12-13 01:17 UTC](https://gitlab.com/asphyxiamywife/ctyl/-/pipelines/3190744274) | `sha256:0d88de04793f` |
| `registry.gitlab.com/asphyxiamywife/ctyl:java_21` | 21 | not published yet | — | — | — | — |
| `registry.gitlab.com/asphyxiamywife/ctyl:java_25` | 25.0.5.1 (wolfi 25.0.5.1-r3)<br>2026-11-17 | ✅ verified | first recorded publication | 2026-12-12 22:48 UTC | [2026-12-13 01:20 UTC](https://gitlab.com/asphyxiamywife/ctyl/-/pipelines/3190744274) | `sha256:1287405aa1cf` |
| `registry.gitlab.com/asphyxiamywife/ctyl:java_27` | 27.0.1.1 (wolfi 27.0.1.1-r2)<br>2026-11-17 | ✅ verified | first recorded publication | 2026-12-12 22:51 UTC | [2026-12-13 01:25 UTC](https://gitlab.com/asphyxiamywife/ctyl/-/pipelines/3190744274) | `sha256:f754af79d2bc` |

Java release date is JAVA_VERSION_DATE reported by the bundled runtime, not the Wolfi package or container publication date. Unknown dates and unrecorded changes are not inferred from build times. Changes compare published image inputs; a Wolfi package rebuild can keep the same Java source. Identical daily rebuilds keep the original container build and publication times.

<details><summary>Pinned references (exact digests)</summary>

```
registry.gitlab.com/asphyxiamywife/ctyl:java_8@sha256:2f29452cbc989775e08d6fd79a6264d5642c2e7fcd1eaf92e937e1216773f219
registry.gitlab.com/asphyxiamywife/ctyl:java_11@sha256:3de64c7f82f8f3de9aae35071736a9830603e210c7d39001edfa9e2094cbc984
registry.gitlab.com/asphyxiamywife/ctyl:java_17@sha256:0d88de04793f614925d79c76b056be160f62de378d50034d6993042b7f29c994
registry.gitlab.com/asphyxiamywife/ctyl:java_25@sha256:1287405aa1cfe5528928703516382c914c543eafbb437f2492947a596f9e3a9c
registry.gitlab.com/asphyxiamywife/ctyl:java_27@sha256:f754af79d2bce1914c443cd626ccd961162dd640a50a1a62e51c190b0f5a0c3f
```

</details>
<!-- ctyl:status:end -->

**Status legend** ([security policy](docs/security-policy.md)):
* ✅ **verified** — Every known advisory is verified fixed or not applicable.
* ⏳ **awaiting verification** — Advisory status is still being evaluated.
* ❌ **vulnerable** — No fixed build exists yet; the tag stays on the last published image and an alert issue is open.
* ⛔ **unsupported** — Past its security support date and no longer promoted.

---

## Quick Start

### Pterodactyl & Calagopus

Add the images to your egg's `docker_images` list:

```json
"docker_images": {
  "Java 27": "registry.gitlab.com/asphyxiamywife/ctyl:java_27",
  "Java 25": "registry.gitlab.com/asphyxiamywife/ctyl:java_25",
  "Java 21": "registry.gitlab.com/asphyxiamywife/ctyl:java_21",
  "Java 17": "registry.gitlab.com/asphyxiamywife/ctyl:java_17",
  "Java 11": "registry.gitlab.com/asphyxiamywife/ctyl:java_11",
  "Java 8": "registry.gitlab.com/asphyxiamywife/ctyl:java_8"
}
```

Alternatively, set one per server under **Startup → Docker Image** (Pterodactyl's custom image field or Calagopus's image selector).

Existing startup commands work unchanged:
* `{{VARIABLES}}`, quoting, and `-jar forge-*.jar` globs are handled directly.
* The Forge/NeoForge `$( [[ ! -f unix_args.txt ]] && printf %s "-jar {{SERVER_JARFILE}}" || printf %s "@unix_args.txt" )` idiom is evaluated without a shell.
* Shell operators such as `;`, `|`, and `>` are rejected with a clear error ([docs/launcher.md](docs/launcher.md)).
* Egg install scripts continue running in the egg's own installer image.

### Plain Docker

```sh
docker run -d --name mc -it -p 25565:25565 -v /srv/mc:/home/container \
  --read-only --tmpfs /tmp:rw,exec,nosuid,size=256m --cap-drop ALL --security-opt no-new-privileges \
  -e 'STARTUP=java -Xms128M -XX:MaxRAMPercentage=95.0 -jar {{SERVER_JARFILE}}' -e SERVER_JARFILE=server.jar \
  registry.gitlab.com/asphyxiamywife/ctyl:java_21
```

### Updating servers

Publishing a new image does not restart running servers. Servers pick up the latest tag on their next start (note that Calagopus may reuse a pull from the last 5 minutes).

For automated rollouts, `ctyl-deploy` detects servers running outdated digests, pre-pulls and verifies the new digest, stops and restarts each server gracefully, verifies the running digest, and rolls back on failure. See [docs/deployment.md](docs/deployment.md) and [docs/gitlab-ci.md](docs/gitlab-ci.md) (use `--verify-issuer https://gitlab.com` and state URL `https://gitlab.com/asphyxiamywife/ctyl/-/raw/release-state/state`).

---

## Verifying Images

Verify an image's keyless Cosign signature before trusting it:

```sh
cosign verify registry.gitlab.com/asphyxiamywife/ctyl:java_21 \
  --certificate-identity-regexp '^https://gitlab.com/asphyxiamywife/ctyl//' \
  --certificate-oidc-issuer https://gitlab.com
```

Verify the signed security-gate attestation:

```sh
cosign verify-attestation registry.gitlab.com/asphyxiamywife/ctyl:java_21 \
  --type https://gitlab.com/asphyxiamywife/ctyl/attestations/security-gate/v1 \
  --certificate-identity-regexp '^https://gitlab.com/asphyxiamywife/ctyl//' \
  --certificate-oidc-issuer https://gitlab.com
```

Each published digest also carries signed SPDX SBOM attestations (`--type spdxjson`). See [docs/reproducibility.md](docs/reproducibility.md) and [docs/gitlab-ci.md](docs/gitlab-ci.md) for details.

---

## What's Inside

* **Included:** `glibc`, Wolfi OpenJDK JRE (all runtime modules plus fonts for headless AWT), CA certificates, and `ctyl-launch`. Runs as `container` (`988:988`) in `/home/container` with a read-only root filesystem.
* **Excluded:** Any shell, BusyBox, package manager, `curl`/`wget`/`git`, SSH, compilers, and debuggers.
* **Hardened:** Network-service binaries shipped by JRE packages (`rmiregistry`, `jwebserver`, ALSA's `aserver`, etc.) have their execute bits removed.

See [docs/java-distributions.md](docs/java-distributions.md) for the complete package inventory and JRE-vs-JDK trade-offs (`jdk.attach` is absent, while `-javaagent` works).

---

## Testing

Every release runs the full test suite on GitLab CI (self-hosted runner: native `amd64` and QEMU-emulated `arm64`), and can also be run locally:

* **Runtime & hardening probes** — Verified on every Java line under the exact container settings of Pterodactyl Wings and Calagopus Wings: TLS (valid certificates accepted, expired rejected), DNS, fonts and image encoding, crypto, process spawning, modules, Unicode file names, time zones, PID 1, no extra processes, no listening sockets, no capabilities, `--cap-drop ALL`, `--network none`, `noexec /tmp`, arbitrary UIDs, `-javaagent`, memory limits, `SIGTERM`/`SIGINT`, console input, root refusal, and absence of any shell.
* **Real Minecraft servers** — Starts servers, sends console input and `stop`, checks persistence, restarts under the other daemon's settings, and verifies `SIGTERM` saves the world ([docs/compatibility.md](docs/compatibility.md)):
  * **Java 8:** Forge 1.12.2, vanilla 1.16.5
  * **Java 11:** vanilla 1.16.5
  * **Java 17:** Paper 1.20.4, Forge 1.20.1
  * **Java 21:** Paper 1.21.11, Fabric 1.21.11 (+ Fabric API, Lithium, spark), NeoForge 21.1.267
  * **Java 25:** vanilla, Paper, Fabric 26.3
  * **Java 27:** vanilla, Paper 26.3
  * _(`arm64` runs the vanilla and Paper subset.)_
* **Security-gate regression** (`tests/security/regression.sh`) — Tests with real artifacts: rejects Wolfi's pre-Java4Shell-fix `openjdk-17 17.0.21.0.3-r1` and substitutes verified Corretto `17.0.21.1.2` when Wolfi lags.

> **Note:** `ctyl-deploy` is tested against simulated Pterodactyl and Calagopus APIs; a rollout against a live panel has not yet been exercised.

---

## Building Locally

Requires Linux with Docker, `bubblewrap` (for `melange`), and `qemu-user` binfmt (for cross-arch package builds).

```sh
scripts/install-tools.sh          # install pinned, checksum-verified toolchain into .tools/
make test                         # run Go unit tests
make image LINE=21 ARCHS=x86_64   # output: build/java_21/<dist>/image.tar, gate.json, SBOMs
make image-test LINE=21           # run container runtime probes
```

---

## Documentation

| Document | Topic |
|---|---|
| [docs/architecture.md](docs/architecture.md) | Components and release pipeline |
| [docs/gitlab-ci.md](docs/gitlab-ci.md) | GitLab CI pipeline, self-hosted runner setup, and verification |
| [docs/launcher.md](docs/launcher.md) | Startup command parsing and substitution semantics |
| [docs/security-policy.md](docs/security-policy.md) | Evidence, statuses, release gate, overrides, and Java4Shell |
| [docs/threat-model.md](docs/threat-model.md) | Clients, server software, plugins, container escapes, and supply chain |
| [docs/java-distributions.md](docs/java-distributions.md) | Vendor evaluation, Java lines, and image contents |
| [docs/compatibility.md](docs/compatibility.md) | Egg patterns, test results, and limitations |
| [docs/deployment.md](docs/deployment.md) | Update lifecycle, `ctyl-deploy`, and hardening settings |
| [docs/reproducibility.md](docs/reproducibility.md) | Reproducibility, provenance, and verification |
| [docs/operations.md](docs/operations.md) | Setup, emergency releases, latency, and retiring lines |

---

## Repository Layout

| Path | Description |
|---|---|
| `cmd/ctyl-launch` | Container entrypoint (shell-free startup launcher) |
| `cmd/ctyl` | Release CLI (`render`, `gate`, `plan`, `status`, `metadata`, …) |
| `cmd/ctyl-deploy` | Panel-aware rolling update tool |
| `internal/` | Core implementation packages |
| `images/` | Shared `apko` image definition |
| `melange/` | Launcher package recipe |
| `policy/` | Java lines, distributions, advisories, overrides, and gate rules |
| `keys/` | Pinned Wolfi, Corretto, and Adoptium signing keys |
| `scripts/` | Build, publish, attest, promote, and state-recording scripts |
| `tests/` | Image probes, Minecraft server tests, security regression, and Docker harness |
| `.gitlab-ci.yml`, `ci/gitlab/` | GitLab CI pipelines (self-hosted runner) |
| `.github/` | GitHub Actions counterpart (`watch`, `pipeline`, `ci`) |

---

## License

Apache-2.0 for this repository. The built images contain OpenJDK (GPL-2.0-with-classpath-exception) and other Wolfi packages under their own licenses, all listed in each image's SBOM.
