# ctyl

Minimal, shell-free, signed Java container images for running Minecraft servers on Pterodactyl, Calagopus, or plain Docker.

Everything is built directly in this repo from [Wolfi](https://github.com/wolfi-dev/os) packages using [apko](https://github.com/chainguard-dev/apko), along with a small static launcher built with [melange](https://github.com/chainguard-dev/melange). There is no dependency on third-party yolks, SDKMAN, or Docker Hub base images.

How it works:

* **No shell or extra tools:** There is no shell, package manager, or network tooling inside the image. The static launcher (`ctyl-launch`) expands panel startup commands on its own and execs Java directly as PID 1.
* **Verified security updates:** Before publishing, the release gate checks the JDK's embedded source commit against upstream OpenJDK git history for every known advisory. Vulnerable builds don't get promoted. If Wolfi is behind on a fix, the pipeline falls back to a signature-verified Amazon Corretto or Eclipse Temurin build.
* **Fast turnaround:** Upstream Java releases and Wolfi packages are checked every 15 minutes, every Java line is rebuilt and re-tested daily, and emergency releases can be triggered by hand.
* **Signed and reproducible:** Every release is rebuilt bit-for-bit from locked inputs before signing, and ships with a keyless Cosign signature (GitLab OIDC), SPDX SBOMs, and a signed security-gate report.

## Images

Multi-arch images (`linux/amd64` and `linux/arm64`) are published to `registry.gitlab.com/asphyxiamywife/ctyl`.

### Choosing a tag

| Tag | Minecraft versions | Security support until |
|---|---|---|
| `java_8` | Minecraft ≤ 1.16.5, Forge 1.12.2 modpacks | 2030-12-31 |
| `java_11` | 1.16.5 | 2027-10-31 |
| `java_17` | 1.18 – 1.20.4 | 2027-10-31 |
| `java_21` | 1.20.5 – 1.21.11 | 2029-12-31 |
| `java_25` | 26.x | 2031-09-30 |
| `java_27` | 26.x (non-LTS) | 2027-03-31 |

Java 22, 23, 24, and 26 are end of life and aren't built. Tags never change to a different Java major version.

### Release status

<!-- ctyl:status:begin -->
_Generated from the [`release-state`](https://gitlab.com/asphyxiamywife/ctyl/-/tree/release-state) branch by the release pipeline. Last publication: 2026-12-18 00:02 UTC._

| Image | Java (release date) | Status | Change since previous image | Container built | Image published | Digest |
|---|---|---|---|---|---|---|
| `registry.gitlab.com/asphyxiamywife/ctyl:java_8` | 1.8.0_514 (wolfi 8.514-r1)<br>unknown | ✅ verified | Wolfi dependencies updated; Java runtime/source unchanged | 2026-12-17 21:12 UTC | [2026-12-17 23:37 UTC](https://gitlab.com/asphyxiamywife/ctyl/-/pipelines/3215181190) | `sha256:b9001100c9a5` |
| `registry.gitlab.com/asphyxiamywife/ctyl:java_11` | 11.0.33.1 (wolfi 11.0.33.1-r1)<br>2026-11-17 | ✅ verified | Wolfi dependencies updated; Java runtime/source unchanged | 2026-12-17 21:15 UTC | [2026-12-17 23:42 UTC](https://gitlab.com/asphyxiamywife/ctyl/-/pipelines/3215181190) | `sha256:01f80022a9a2` |
| `registry.gitlab.com/asphyxiamywife/ctyl:java_17` | 17.0.21.1 (wolfi 17.0.21.1-r3)<br>2026-11-17 | ✅ verified | Wolfi dependencies updated; Java runtime/source unchanged | 2026-12-17 21:19 UTC | [2026-12-17 23:47 UTC](https://gitlab.com/asphyxiamywife/ctyl/-/pipelines/3215181190) | `sha256:1df04eeb04e3` |
| `registry.gitlab.com/asphyxiamywife/ctyl:java_21` | 21.0.13.1 (wolfi 21.0.13.1-r2)<br>2026-11-17 | ✅ verified | Wolfi dependencies updated; Java runtime/source unchanged | 2026-12-17 21:22 UTC | [2026-12-17 23:52 UTC](https://gitlab.com/asphyxiamywife/ctyl/-/pipelines/3215181190) | `sha256:c8f2f9c03fd0` |
| `registry.gitlab.com/asphyxiamywife/ctyl:java_25` | 25.0.5.1 (wolfi 25.0.5.1-r3)<br>2026-11-17 | ✅ verified | Wolfi dependencies updated; Java runtime/source unchanged | 2026-12-17 21:25 UTC | [2026-12-17 23:57 UTC](https://gitlab.com/asphyxiamywife/ctyl/-/pipelines/3215181190) | `sha256:ff76c13da0e5` |
| `registry.gitlab.com/asphyxiamywife/ctyl:java_27` | 27.0.1.1 (wolfi 27.0.1.1-r2)<br>2026-11-17 | ✅ verified | Wolfi dependencies updated; Java runtime/source unchanged | 2026-12-17 21:29 UTC | [2026-12-18 00:02 UTC](https://gitlab.com/asphyxiamywife/ctyl/-/pipelines/3215181190) | `sha256:ff710bdc79e7` |

<details><summary>Changelog (last 5 image changes per tag)</summary>

**`java_8`**

- [2026-12-17 23:37 UTC](https://gitlab.com/asphyxiamywife/ctyl/-/pipelines/3215181190) `sha256:b9001100c9a5`: glibc-2.44 2.44-r35 → 2.44-r37; openssl 3.6.5-r9 → 3.6.5-r10; openssl-4.0 4.0.4-r5 → 4.0.4-r6
- [2026-12-16 16:39 UTC](https://gitlab.com/asphyxiamywife/ctyl/-/pipelines/3207993046) `sha256:4f189f6008b5`: added PQC-MLDSA 1-r0; added PQC-MLKEM 1-r0; added PQC-RFC-10024 1-r0; added PQC-SLHDSA 1-r0; openssl 3.6.5-r8 → 3.6.5-r9; openssl-4.0 4.0.4-r4 → 4.0.4-r5
- [2026-12-15 13:34 UTC](https://gitlab.com/asphyxiamywife/ctyl/-/pipelines/3201491030) `sha256:e63ede70135f`: image/launcher sources changed (66bbc0243e84 → 5ab4c2ecd592)
- [2026-12-15 02:38 UTC](https://gitlab.com/asphyxiamywife/ctyl/-/pipelines/3199397702) `sha256:5148c124e07c`: image/launcher sources changed (d90753933302 → 66bbc0243e84)
- [2026-12-14 21:54 UTC](https://gitlab.com/asphyxiamywife/ctyl/-/pipelines/3198261016) `sha256:b27161298947`: image/launcher sources changed (9b1176745c61 → d90753933302)

**`java_11`**

- [2026-12-17 23:42 UTC](https://gitlab.com/asphyxiamywife/ctyl/-/pipelines/3215181190) `sha256:01f80022a9a2`: glibc-2.44 2.44-r35 → 2.44-r37; openssl 3.6.5-r9 → 3.6.5-r10; openssl-4.0 4.0.4-r5 → 4.0.4-r6
- [2026-12-16 16:44 UTC](https://gitlab.com/asphyxiamywife/ctyl/-/pipelines/3207993046) `sha256:5aefd6b74821`: added PQC-MLDSA 1-r0; added PQC-MLKEM 1-r0; added PQC-RFC-10024 1-r0; added PQC-SLHDSA 1-r0; openssl 3.6.5-r8 → 3.6.5-r9; openssl-4.0 4.0.4-r4 → 4.0.4-r5
- [2026-12-15 13:38 UTC](https://gitlab.com/asphyxiamywife/ctyl/-/pipelines/3201491030) `sha256:99d485b9ec60`: image/launcher sources changed (66bbc0243e84 → 5ab4c2ecd592)
- [2026-12-15 02:42 UTC](https://gitlab.com/asphyxiamywife/ctyl/-/pipelines/3199397702) `sha256:08ca334a7f3f`: image/launcher sources changed (d90753933302 → 66bbc0243e84)
- [2026-12-14 21:59 UTC](https://gitlab.com/asphyxiamywife/ctyl/-/pipelines/3198261016) `sha256:8581c314c803`: image/launcher sources changed (9b1176745c61 → d90753933302)

**`java_17`**

- [2026-12-17 23:47 UTC](https://gitlab.com/asphyxiamywife/ctyl/-/pipelines/3215181190) `sha256:1df04eeb04e3`: glibc-2.44 2.44-r35 → 2.44-r37; openssl 3.6.5-r9 → 3.6.5-r10; openssl-4.0 4.0.4-r5 → 4.0.4-r6
- [2026-12-16 16:49 UTC](https://gitlab.com/asphyxiamywife/ctyl/-/pipelines/3207993046) `sha256:62be0c3f2537`: added PQC-MLDSA 1-r0; added PQC-MLKEM 1-r0; added PQC-RFC-10024 1-r0; added PQC-SLHDSA 1-r0; openssl 3.6.5-r8 → 3.6.5-r9; openssl-4.0 4.0.4-r4 → 4.0.4-r5
- [2026-12-15 13:43 UTC](https://gitlab.com/asphyxiamywife/ctyl/-/pipelines/3201491030) `sha256:f98f0ae3eb19`: image/launcher sources changed (66bbc0243e84 → 5ab4c2ecd592)
- [2026-12-15 02:47 UTC](https://gitlab.com/asphyxiamywife/ctyl/-/pipelines/3199397702) `sha256:4519b4795f25`: image/launcher sources changed (d90753933302 → 66bbc0243e84)
- [2026-12-14 22:04 UTC](https://gitlab.com/asphyxiamywife/ctyl/-/pipelines/3198261016) `sha256:3d8f10f06089`: image/launcher sources changed (9b1176745c61 → d90753933302)

**`java_21`**

- [2026-12-17 23:52 UTC](https://gitlab.com/asphyxiamywife/ctyl/-/pipelines/3215181190) `sha256:c8f2f9c03fd0`: glibc-2.44 2.44-r35 → 2.44-r37; openssl 3.6.5-r9 → 3.6.5-r10; openssl-4.0 4.0.4-r5 → 4.0.4-r6
- [2026-12-16 16:54 UTC](https://gitlab.com/asphyxiamywife/ctyl/-/pipelines/3207993046) `sha256:52bb39835695`: added PQC-MLDSA 1-r0; added PQC-MLKEM 1-r0; added PQC-RFC-10024 1-r0; added PQC-SLHDSA 1-r0; openssl 3.6.5-r8 → 3.6.5-r9; openssl-4.0 4.0.4-r4 → 4.0.4-r5
- [2026-12-15 13:48 UTC](https://gitlab.com/asphyxiamywife/ctyl/-/pipelines/3201491030) `sha256:10cfa1284969`: image/launcher sources changed (66bbc0243e84 → 5ab4c2ecd592)
- [2026-12-15 02:52 UTC](https://gitlab.com/asphyxiamywife/ctyl/-/pipelines/3199397702) `sha256:15e0f9538410`: image/launcher sources changed (d90753933302 → 66bbc0243e84)
- [2026-12-14 22:09 UTC](https://gitlab.com/asphyxiamywife/ctyl/-/pipelines/3198261016) `sha256:46fea9de6bc7`: image/launcher sources changed (9b1176745c61 → d90753933302)

**`java_25`**

- [2026-12-17 23:57 UTC](https://gitlab.com/asphyxiamywife/ctyl/-/pipelines/3215181190) `sha256:ff76c13da0e5`: glibc-2.44 2.44-r35 → 2.44-r37; openssl 3.6.5-r9 → 3.6.5-r10; openssl-4.0 4.0.4-r5 → 4.0.4-r6
- [2026-12-16 16:59 UTC](https://gitlab.com/asphyxiamywife/ctyl/-/pipelines/3207993046) `sha256:37975d2a788a`: added PQC-MLDSA 1-r0; added PQC-MLKEM 1-r0; added PQC-RFC-10024 1-r0; added PQC-SLHDSA 1-r0; openssl 3.6.5-r8 → 3.6.5-r9; openssl-4.0 4.0.4-r4 → 4.0.4-r5
- [2026-12-15 13:53 UTC](https://gitlab.com/asphyxiamywife/ctyl/-/pipelines/3201491030) `sha256:a15f567b7435`: image/launcher sources changed (66bbc0243e84 → 5ab4c2ecd592)
- [2026-12-15 02:57 UTC](https://gitlab.com/asphyxiamywife/ctyl/-/pipelines/3199397702) `sha256:937d20f3b00b`: image/launcher sources changed (d90753933302 → 66bbc0243e84)
- [2026-12-14 22:14 UTC](https://gitlab.com/asphyxiamywife/ctyl/-/pipelines/3198261016) `sha256:b28d024a2e73`: image/launcher sources changed (9b1176745c61 → d90753933302)

**`java_27`**

- [2026-12-18 00:02 UTC](https://gitlab.com/asphyxiamywife/ctyl/-/pipelines/3215181190) `sha256:ff710bdc79e7`: glibc-2.44 2.44-r35 → 2.44-r37; openssl 3.6.5-r9 → 3.6.5-r10; openssl-4.0 4.0.4-r5 → 4.0.4-r6
- [2026-12-16 17:03 UTC](https://gitlab.com/asphyxiamywife/ctyl/-/pipelines/3207993046) `sha256:32ae69d6a3a1`: added PQC-MLDSA 1-r0; added PQC-MLKEM 1-r0; added PQC-RFC-10024 1-r0; added PQC-SLHDSA 1-r0; openssl 3.6.5-r8 → 3.6.5-r9; openssl-4.0 4.0.4-r4 → 4.0.4-r5
- [2026-12-15 13:57 UTC](https://gitlab.com/asphyxiamywife/ctyl/-/pipelines/3201491030) `sha256:bb4d05249b1c`: image/launcher sources changed (66bbc0243e84 → 5ab4c2ecd592)
- [2026-12-15 03:02 UTC](https://gitlab.com/asphyxiamywife/ctyl/-/pipelines/3199397702) `sha256:7f44e4ee79e9`: image/launcher sources changed (d90753933302 → 66bbc0243e84)
- [2026-12-14 22:19 UTC](https://gitlab.com/asphyxiamywife/ctyl/-/pipelines/3198261016) `sha256:02d4e3fa3f7b`: image/launcher sources changed (9b1176745c61 → d90753933302)

</details>

Java release date is JAVA_VERSION_DATE reported by the bundled runtime, not the Wolfi package or container publication date. Unknown dates and unrecorded changes are not inferred from build times. Changes compare published image inputs; a Wolfi package rebuild can keep the same Java source. Identical daily rebuilds keep the original container build and publication times.

<details><summary>Pinned references (exact digests)</summary>

```
registry.gitlab.com/asphyxiamywife/ctyl:java_8@sha256:b9001100c9a5afe494ec2b016a1434ae1de4a9f457a2ab2fd434b3d19e7e3671
registry.gitlab.com/asphyxiamywife/ctyl:java_11@sha256:01f80022a9a25dfe949f5798622bb86fafc257063d82ab60403fc388fef58425
registry.gitlab.com/asphyxiamywife/ctyl:java_17@sha256:1df04eeb04e3c9ef596b138f49a71a5cb3a32397564a261d3163b1bae1db6acf
registry.gitlab.com/asphyxiamywife/ctyl:java_21@sha256:c8f2f9c03fd03c4479da1f00ba83d83c87188a71ed4fcd62d547a086a2ed5c1d
registry.gitlab.com/asphyxiamywife/ctyl:java_25@sha256:ff76c13da0e57404f87d3bce125c0dc8a3eb084f976456c052eb892d704238f7
registry.gitlab.com/asphyxiamywife/ctyl:java_27@sha256:ff710bdc79e77275e44e4b753d9c90e6816dfbeef1c1f412d13e641f5820d006
```

</details>
<!-- ctyl:status:end -->

What the statuses mean (see [docs/security-policy.md](docs/security-policy.md) for details):

* ✅ **verified:** Every known advisory is fixed or doesn't apply to this line.
* ⏳ **awaiting verification:** Advisory status is still being checked.
* ❌ **vulnerable:** No fixed build is available yet, so the tag stays on the last published image and an alert issue is open.
* ⛔ **unsupported:** Past its security support date and no longer updated.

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

You can also set an image on a single server under **Startup → Docker Image** (Pterodactyl's custom image field or Calagopus's image selector).

Standard startup commands work without changes:

* `{{VARIABLES}}`, quoting, and `-jar forge-*.jar` globs are supported directly.
* The Forge/NeoForge `$( [[ ! -f unix_args.txt ]] && printf %s "-jar {{SERVER_JARFILE}}" || printf %s "@unix_args.txt" )` check is evaluated by the launcher without invoking a shell.
* Shell operators like `;`, `|`, and `>` are rejected with an error message ([docs/launcher.md](docs/launcher.md)).
* Egg install scripts still run in the egg's own installer image.

### Plain Docker

```sh
docker run -d --name mc -it -p 25565:25565 -v /srv/mc:/home/container \
  --read-only --tmpfs /tmp:rw,exec,nosuid,size=256m --cap-drop ALL --security-opt no-new-privileges \
  -e 'STARTUP=java -Xms128M -XX:MaxRAMPercentage=95.0 -jar {{SERVER_JARFILE}}' -e SERVER_JARFILE=server.jar \
  registry.gitlab.com/asphyxiamywife/ctyl:java_21
```

### Updating servers

Publishing a new image won't restart running servers. A server picks up the new tag the next time it starts (Calagopus caches pulls for 5 minutes by default).

If you want automated rollouts, `ctyl-deploy` finds servers running old digests, pre-pulls and verifies the new digest, restarts each server gracefully, confirms the new digest is running, and rolls back if something goes wrong. See [docs/deployment.md](docs/deployment.md) and [docs/gitlab-ci.md](docs/gitlab-ci.md) (pass `--verify-issuer https://gitlab.com` and state URL `https://gitlab.com/asphyxiamywife/ctyl/-/raw/release-state/state`).

## Verifying Images

You can verify an image's Cosign signature before using it:

```sh
cosign verify registry.gitlab.com/asphyxiamywife/ctyl:java_21 \
  --certificate-identity-regexp '^https://gitlab\.com/asphyxiamywife/ctyl//[^@]+@refs/heads/main$' \
  --certificate-oidc-issuer https://gitlab.com
```

To check the signed security-gate report:

```sh
cosign verify-attestation registry.gitlab.com/asphyxiamywife/ctyl:java_21 \
  --type https://gitlab.com/asphyxiamywife/ctyl/attestations/security-gate/v1 \
  --certificate-identity-regexp '^https://gitlab\.com/asphyxiamywife/ctyl//[^@]+@refs/heads/main$' \
  --certificate-oidc-issuer https://gitlab.com
```

Every published digest also has signed SPDX SBOM attestations (`--type spdxjson`). See [docs/reproducibility.md](docs/reproducibility.md) and [docs/gitlab-ci.md](docs/gitlab-ci.md) for more details.

## What's Inside

The image includes `glibc`, the Wolfi OpenJDK JRE (all runtime modules plus fonts for headless AWT), CA certificates, OpenSSL 3 / `libstdc++` shared libraries for plugin native code, and `ctyl-launch`. Containers run as `container` (`988:988`) in `/home/container` with a read-only root filesystem.

There is no shell, BusyBox, package manager, `curl`/`wget`/`git`, SSH, compiler, or debugger. Network-service binaries that come with JRE packages (`rmiregistry`, `jwebserver`, ALSA's `aserver`, etc.) have their execute permissions stripped.

See [docs/java-distributions.md](docs/java-distributions.md) for the full package list and JRE vs. JDK trade-offs (`jdk.attach` isn't included, while `-javaagent` works fine).

## Testing

Every release runs the test suite on GitLab CI (using a self-hosted runner with native `amd64` and QEMU-emulated `arm64`), and you can run the same tests locally:

* **Runtime and hardening probes:** Runs on every Java line using the exact container settings from Pterodactyl Wings and Calagopus Wings. Checks TLS (accepts valid certs, rejects expired ones), DNS, fonts and image encoding, crypto, process spawning, modules, Unicode filenames, time zones, PID 1, no extra processes or listening sockets, no capabilities, `--cap-drop ALL`, `--network none`, `noexec /tmp`, arbitrary UIDs, `-javaagent`, memory limits, `SIGTERM`/`SIGINT`, console input, refusing to run as root, and confirming no shell exists.
* **Real Minecraft servers:** Boots each server, sends console commands and `stop`, checks that data persists, restarts under the other daemon's settings, and verifies that `SIGTERM` saves the world ([docs/compatibility.md](docs/compatibility.md)):
  * **Java 8:** Forge 1.12.2, vanilla 1.16.5
  * **Java 11:** vanilla 1.16.5
  * **Java 17:** Paper 1.20.4, Forge 1.20.1
  * **Java 21:** Paper 1.21.11, Fabric 1.21.11 (+ Fabric API, Lithium, spark), NeoForge 21.1.267
  * **Java 25:** vanilla, Paper, Fabric 26.3
  * **Java 27:** vanilla, Paper 26.3
  * (`arm64` runs the vanilla and Paper subset.)
* **Security-gate regression (`tests/security/regression.sh`):** Uses real packages to confirm that Wolfi's pre-Java4Shell-fix `openjdk-17 17.0.21.0.3-r1` gets rejected, and that verified Corretto `17.0.21.1.2` is picked up when Wolfi is behind.

Note: `ctyl-deploy` has been tested against simulated Pterodactyl and Calagopus APIs, not yet against a live panel.

## Building Locally

Building locally requires Linux with Docker, `bubblewrap` (for `melange`), and `qemu-user` binfmt (for cross-arch package builds).

```sh
scripts/install-tools.sh          # install pinned, checksum-verified toolchain into .tools/
make test                         # run Go unit tests
make image LINE=21 ARCHS=x86_64   # output: build/java_21/<dist>/image.tar, gate.json, SBOMs
make image-test LINE=21           # run container runtime probes
```

## Documentation

| Document | Topic |
|---|---|
| [docs/architecture.md](docs/architecture.md) | Components and release pipeline |
| [docs/gitlab-ci.md](docs/gitlab-ci.md) | GitLab CI pipeline, self-hosted runner setup, and verification |
| [docs/launcher.md](docs/launcher.md) | Startup command parsing and variable substitution |
| [docs/security-policy.md](docs/security-policy.md) | Evidence, statuses, release gate, overrides, and Java4Shell |
| [docs/threat-model.md](docs/threat-model.md) | Clients, server software, plugins, container escapes, and supply chain |
| [docs/java-distributions.md](docs/java-distributions.md) | Vendor evaluation, Java lines, and image contents |
| [docs/compatibility.md](docs/compatibility.md) | Egg patterns, test results, and limitations |
| [docs/deployment.md](docs/deployment.md) | Update lifecycle, `ctyl-deploy`, and hardening settings |
| [docs/reproducibility.md](docs/reproducibility.md) | Reproducibility, provenance, and verification |
| [docs/operations.md](docs/operations.md) | Setup, emergency releases, latency, and retiring lines |

## Repository Layout

| Path | Description |
|---|---|
| `cmd/ctyl-launch` | Container entrypoint (shell-free startup launcher) |
| `cmd/ctyl` | Release CLI (`render`, `gate`, `plan`, `status`, `metadata`, …) |
| `cmd/ctyl-deploy` | Panel-aware rolling update tool |
| `internal/` | Core Go packages |
| `images/` | Shared `apko` image config |
| `melange/` | Launcher package recipe |
| `policy/` | Java lines, distributions, advisories, overrides, and gate rules |
| `keys/` | Pinned Wolfi, Corretto, and Adoptium signing keys |
| `scripts/` | Build, publish, attest, promote, and state-recording scripts |
| `tests/` | Image probes, Minecraft server tests, security regression, and Docker harness |
| `.gitlab-ci.yml`, `ci/gitlab/` | GitLab CI pipelines (self-hosted runner) |
| `.github/` | GitHub Actions counterpart (`watch`, `pipeline`, `ci`) |

## License

Apache-2.0 for this repository. The built images contain OpenJDK (GPL-2.0-with-classpath-exception) and other Wolfi packages under their own licenses, which are listed in each image's SBOM.
