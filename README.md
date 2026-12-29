# ctyl

Minimal, shell-free, signed Java container images for running Minecraft servers on Pterodactyl, Calagopus, or plain Docker.

Everything is built directly in this repo from [Wolfi](https://github.com/wolfi-dev/os) packages using [apko](https://github.com/chainguard-dev/apko), along with a small static launcher built with [melange](https://github.com/chainguard-dev/melange). There is no dependency on third-party yolks, SDKMAN, or Docker Hub base images.

How it works:

* **No shell or extra tools:** There is no shell, package manager, or network tooling inside the image. The static launcher (`ctyl-launch`) expands panel startup commands on its own and execs Java directly as PID 1.
* **Verified security updates:** Before publishing, the release gate checks the JDK's embedded source commit against upstream OpenJDK git history for every known advisory. Vulnerable builds don't get promoted. If Wolfi is behind on a fix, the pipeline falls back to a signature-verified Amazon Corretto or Eclipse Temurin build.
* **Fast turnaround:** A [timer](docs/operations.md#release-probe) requests upstream Java and Wolfi checks every 15 minutes. Every Java line is rebuilt and re-tested daily, and maintainers can trigger emergency releases by hand.
* **Signed and reproducible:** Every release is rebuilt bit-for-bit from locked inputs before signing, and ships with a keyless Cosign signature (GitHub Actions OIDC), SPDX SBOMs, a signed security-gate report, and GitHub build provenance.

## Images

Multi-arch images (`linux/amd64` and `linux/arm64`) are published to `ghcr.io/asphyxia-mods/ctyl`.

If your panel still uses the GitLab registry, change the image repository to `ghcr.io/asphyxia-mods/ctyl` and keep the Java tag. For pinned images, use the matching GHCR digest below.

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
_Generated from the [`release-state`](https://github.com/asphyxia-mods/ctyl/tree/release-state) branch by the release pipeline. Last publication: 2026-12-29 21:13 UTC._

| Image | Java (release date) | Status | Change since previous image | Container built | Image published | Digest |
|---|---|---|---|---|---|---|
| `ghcr.io/asphyxia-mods/ctyl:java_8` | 1.8.0_514 (wolfi 8.514-r1)<br>unknown | ✅ verified | Wolfi dependencies updated; Java runtime/source unchanged | 2026-12-29 20:58 UTC | [2026-12-29 21:11 UTC](https://github.com/asphyxia-mods/ctyl/actions/runs/52611738822) | `sha256:31925f963eaa` |
| `ghcr.io/asphyxia-mods/ctyl:java_11` | 11.0.33.1 (wolfi 11.0.33.1-r1)<br>2026-11-17 | ✅ verified | Wolfi dependencies updated; Java runtime/source unchanged | 2026-12-29 20:58 UTC | [2026-12-29 21:12 UTC](https://github.com/asphyxia-mods/ctyl/actions/runs/52611738822) | `sha256:6444d405f916` |
| `ghcr.io/asphyxia-mods/ctyl:java_17` | 17.0.21.1 (wolfi 17.0.21.1-r4)<br>2026-11-17 | ✅ verified | Wolfi dependencies updated; Java runtime/source unchanged | 2026-12-29 20:59 UTC | [2026-12-29 21:12 UTC](https://github.com/asphyxia-mods/ctyl/actions/runs/52611738822) | `sha256:ddac402b020a` |
| `ghcr.io/asphyxia-mods/ctyl:java_21` | 21.0.13.1 (wolfi 21.0.13.1-r3)<br>2026-11-17 | ✅ verified | Wolfi dependencies updated; Java runtime/source unchanged | 2026-12-29 21:00 UTC | [2026-12-29 21:12 UTC](https://github.com/asphyxia-mods/ctyl/actions/runs/52611738822) | `sha256:c0ed363e363d` |
| `ghcr.io/asphyxia-mods/ctyl:java_25` | 25.0.5.1 (wolfi 25.0.5.1-r4)<br>2026-11-17 | ✅ verified | Wolfi dependencies updated; Java runtime/source unchanged | 2026-12-29 20:59 UTC | [2026-12-29 21:11 UTC](https://github.com/asphyxia-mods/ctyl/actions/runs/52611738822) | `sha256:7bc6e5d40eae` |
| `ghcr.io/asphyxia-mods/ctyl:java_27` | 27.0.1.1 (wolfi 27.0.1.1-r3)<br>2026-11-17 | ✅ verified | Wolfi dependencies updated; Java runtime/source unchanged | 2026-12-29 21:00 UTC | [2026-12-29 21:13 UTC](https://github.com/asphyxia-mods/ctyl/actions/runs/52611738822) | `sha256:3cc2f62aa5e4` |

<details><summary>Changelog (last 5 image changes per tag)</summary>

**`java_8`**

- [2026-12-29 21:11 UTC](https://github.com/asphyxia-mods/ctyl/actions/runs/52611738822) `sha256:31925f963eaa`: glibc-2.44 2.44-r40 → 2.44-r41
- [2026-12-29 08:28 UTC](https://github.com/asphyxia-mods/ctyl/actions/runs/52478929070) `sha256:23c82470d6d4`: glibc-2.44 2.44-r39 → 2.44-r40
- [2026-12-29 06:20 UTC](https://github.com/asphyxia-mods/ctyl/actions/runs/52460051070) `sha256:3a0669d4932b`: fontconfig 2.18.4-r0 → 2.19.0-r0
- [2026-12-29 02:27 UTC](https://github.com/asphyxia-mods/ctyl/actions/runs/52430831392) `sha256:039c4b131a1c`: openssl-4.0 4.0.5_git20261222-r0 → 4.0.5_git20261229-r0
- [2026-12-22 19:12 UTC](https://github.com/asphyxia-mods/ctyl/actions/runs/51141877057) `sha256:12723fc79eec`: openssl-4.0 4.0.4-r6 → 4.0.5_git20261222-r0

**`java_11`**

- [2026-12-29 21:12 UTC](https://github.com/asphyxia-mods/ctyl/actions/runs/52611738822) `sha256:6444d405f916`: glibc-2.44 2.44-r40 → 2.44-r41
- [2026-12-29 08:25 UTC](https://github.com/asphyxia-mods/ctyl/actions/runs/52478929070) `sha256:d567e9b7e065`: glibc-2.44 2.44-r39 → 2.44-r40
- [2026-12-29 06:19 UTC](https://github.com/asphyxia-mods/ctyl/actions/runs/52460051070) `sha256:d7434fe3aefd`: fontconfig 2.18.4-r0 → 2.19.0-r0
- [2026-12-29 02:25 UTC](https://github.com/asphyxia-mods/ctyl/actions/runs/52430831392) `sha256:a58bc6fc2076`: openssl-4.0 4.0.5_git20261222-r0 → 4.0.5_git20261229-r0
- [2026-12-22 19:13 UTC](https://github.com/asphyxia-mods/ctyl/actions/runs/51141877057) `sha256:a89fd10371f9`: openssl-4.0 4.0.4-r6 → 4.0.5_git20261222-r0

**`java_17`**

- [2026-12-29 21:12 UTC](https://github.com/asphyxia-mods/ctyl/actions/runs/52611738822) `sha256:ddac402b020a`: glibc-2.44 2.44-r40 → 2.44-r41
- [2026-12-29 08:25 UTC](https://github.com/asphyxia-mods/ctyl/actions/runs/52478929070) `sha256:9224d613b717`: glibc-2.44 2.44-r39 → 2.44-r40
- [2026-12-29 06:19 UTC](https://github.com/asphyxia-mods/ctyl/actions/runs/52460051070) `sha256:38169a509df7`: fontconfig 2.18.4-r0 → 2.19.0-r0
- [2026-12-29 02:26 UTC](https://github.com/asphyxia-mods/ctyl/actions/runs/52430831392) `sha256:efee554574b9`: openssl-4.0 4.0.5_git20261222-r0 → 4.0.5_git20261229-r0
- [2026-12-22 19:12 UTC](https://github.com/asphyxia-mods/ctyl/actions/runs/51141877057) `sha256:761f64eba8ec`: openssl-4.0 4.0.4-r6 → 4.0.5_git20261222-r0

**`java_21`**

- [2026-12-29 21:12 UTC](https://github.com/asphyxia-mods/ctyl/actions/runs/52611738822) `sha256:c0ed363e363d`: glibc-2.44 2.44-r40 → 2.44-r41
- [2026-12-29 08:27 UTC](https://github.com/asphyxia-mods/ctyl/actions/runs/52478929070) `sha256:f78f8778a89c`: glibc-2.44 2.44-r39 → 2.44-r40
- [2026-12-29 06:18 UTC](https://github.com/asphyxia-mods/ctyl/actions/runs/52460051070) `sha256:ddedb887b9dd`: fontconfig 2.18.4-r0 → 2.19.0-r0
- [2026-12-29 02:27 UTC](https://github.com/asphyxia-mods/ctyl/actions/runs/52430831392) `sha256:66c5257f378e`: openssl-4.0 4.0.5_git20261222-r0 → 4.0.5_git20261229-r0
- [2026-12-22 19:12 UTC](https://github.com/asphyxia-mods/ctyl/actions/runs/51141877057) `sha256:83d666ef0589`: openssl-4.0 4.0.4-r6 → 4.0.5_git20261222-r0

**`java_25`**

- [2026-12-29 21:11 UTC](https://github.com/asphyxia-mods/ctyl/actions/runs/52611738822) `sha256:7bc6e5d40eae`: glibc-2.44 2.44-r40 → 2.44-r41
- [2026-12-29 08:26 UTC](https://github.com/asphyxia-mods/ctyl/actions/runs/52478929070) `sha256:dd42171314c4`: glibc-2.44 2.44-r39 → 2.44-r40
- [2026-12-29 06:19 UTC](https://github.com/asphyxia-mods/ctyl/actions/runs/52460051070) `sha256:117007bc55c3`: fontconfig 2.18.4-r0 → 2.19.0-r0
- [2026-12-29 02:26 UTC](https://github.com/asphyxia-mods/ctyl/actions/runs/52430831392) `sha256:a8e9b8da448f`: openssl-4.0 4.0.5_git20261222-r0 → 4.0.5_git20261229-r0
- [2026-12-22 19:12 UTC](https://github.com/asphyxia-mods/ctyl/actions/runs/51141877057) `sha256:7925cdf0de44`: openssl-4.0 4.0.4-r6 → 4.0.5_git20261222-r0

**`java_27`**

- [2026-12-29 21:13 UTC](https://github.com/asphyxia-mods/ctyl/actions/runs/52611738822) `sha256:3cc2f62aa5e4`: glibc-2.44 2.44-r40 → 2.44-r41
- [2026-12-29 08:27 UTC](https://github.com/asphyxia-mods/ctyl/actions/runs/52478929070) `sha256:5bbb261f1ca8`: glibc-2.44 2.44-r39 → 2.44-r40
- [2026-12-29 06:19 UTC](https://github.com/asphyxia-mods/ctyl/actions/runs/52460051070) `sha256:dcef1bec070f`: fontconfig 2.18.4-r0 → 2.19.0-r0
- [2026-12-29 02:26 UTC](https://github.com/asphyxia-mods/ctyl/actions/runs/52430831392) `sha256:11039a119b3f`: openssl-4.0 4.0.5_git20261222-r0 → 4.0.5_git20261229-r0
- [2026-12-22 19:13 UTC](https://github.com/asphyxia-mods/ctyl/actions/runs/51141877057) `sha256:510abe0adadd`: openssl-4.0 4.0.4-r6 → 4.0.5_git20261222-r0

</details>

Java release date is JAVA_VERSION_DATE reported by the bundled runtime, not the Wolfi package or container publication date. Unknown dates and unrecorded changes are not inferred from build times. Changes compare published image inputs; a Wolfi package rebuild can keep the same Java source. Identical daily rebuilds keep the original container build and publication times.

<details><summary>Pinned references (exact digests)</summary>

```
ghcr.io/asphyxia-mods/ctyl:java_8@sha256:31925f963eaaa7d361acf34796a9243490277c143c153ef98c37a878885d39c0
ghcr.io/asphyxia-mods/ctyl:java_11@sha256:6444d405f9166a2eb2b62357c4fae9828818383fcd2ab5775682873b9e2debdb
ghcr.io/asphyxia-mods/ctyl:java_17@sha256:ddac402b020a207a6a5987f88d0dc7f1f706ebd3a2eb41a389e7b1a4df806af2
ghcr.io/asphyxia-mods/ctyl:java_21@sha256:c0ed363e363d89fb44afea7a5146624181854f1a5127e61cda390f1bbf7d664b
ghcr.io/asphyxia-mods/ctyl:java_25@sha256:7bc6e5d40eaeabd41e3077904adb30175813624c315a02d44e1fd8a897f94014
ghcr.io/asphyxia-mods/ctyl:java_27@sha256:3cc2f62aa5e4bbe0a848be42fdd9f2952d733fa0d9480225a9f7cfc55da1d8f2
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
  "Java 27": "ghcr.io/asphyxia-mods/ctyl:java_27",
  "Java 25": "ghcr.io/asphyxia-mods/ctyl:java_25",
  "Java 21": "ghcr.io/asphyxia-mods/ctyl:java_21",
  "Java 17": "ghcr.io/asphyxia-mods/ctyl:java_17",
  "Java 11": "ghcr.io/asphyxia-mods/ctyl:java_11",
  "Java 8": "ghcr.io/asphyxia-mods/ctyl:java_8"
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
  ghcr.io/asphyxia-mods/ctyl:java_21
```

### Updating servers

Publishing a new image won't restart running servers. A server picks up the new tag the next time it starts (Calagopus caches pulls for 5 minutes by default).

If you want automated rollouts, `ctyl-deploy` finds servers running old digests, pre-pulls and verifies the new digest, restarts each server gracefully, confirms the new digest is running, and rolls back if something goes wrong. See [docs/deployment.md](docs/deployment.md).

## Verifying Images

You can verify an image's Cosign signature before using it:

```sh
cosign verify ghcr.io/asphyxia-mods/ctyl:java_21 \
  --certificate-identity-regexp '^https://github\.com/asphyxia-mods/ctyl/\.github/workflows/pipeline\.yml@refs/heads/main$' \
  --certificate-oidc-issuer https://token.actions.githubusercontent.com
```

To check the signed security-gate report:

```sh
cosign verify-attestation ghcr.io/asphyxia-mods/ctyl:java_21 \
  --type https://github.com/asphyxia-mods/ctyl/attestations/security-gate/v1 \
  --certificate-identity-regexp '^https://github\.com/asphyxia-mods/ctyl/\.github/workflows/pipeline\.yml@refs/heads/main$' \
  --certificate-oidc-issuer https://token.actions.githubusercontent.com
```

Every published digest also has signed SPDX SBOM attestations (`--type spdxjson`). See [docs/reproducibility.md](docs/reproducibility.md) for more details.

## What's Inside

The image includes `glibc`, the Wolfi OpenJDK JRE (all runtime modules plus fonts for headless AWT), CA certificates, OpenSSL 3 / `libstdc++` shared libraries for plugin native code, and `ctyl-launch`. Containers run as `container` (`988:988`) in `/home/container` with a read-only root filesystem.

There is no shell, BusyBox, package manager, `curl`/`wget`/`git`, SSH, compiler, or debugger. Network-service binaries that come with JRE packages (`rmiregistry`, `jwebserver`, ALSA's `aserver`, etc.) have their execute permissions stripped.

See [docs/java-distributions.md](docs/java-distributions.md) for the full package list and JRE vs. JDK trade-offs (`jdk.attach` isn't included, while `-javaagent` works fine).

## Testing

Every release runs the test suite on GitHub-hosted runners with native `amd64` and `arm64`, and you can run the same tests locally:

* **Runtime and hardening probes:** Runs on every Java line using the exact container settings from Pterodactyl Wings and Calagopus Wings. Checks TLS (accepts valid certs, rejects expired ones), DNS, fonts and image encoding, crypto, process spawning, modules, Unicode filenames, time zones, PID 1, no extra processes or listening sockets, no capabilities, `--cap-drop ALL`, `--network none`, `noexec /tmp`, arbitrary UIDs, `-javaagent`, memory limits, `SIGTERM`/`SIGINT`, console input, refusing to run as root, and confirming no shell exists.
* **Real Minecraft servers:** Boots each server, sends console commands and `stop`, checks that data persists, restarts under the other daemon's settings, and verifies that `SIGTERM` saves the world ([docs/compatibility.md](docs/compatibility.md)):
  * **Java 8:** Forge 1.12.2, vanilla 1.16.5
  * **Java 11:** vanilla 1.16.5
  * **Java 17:** Paper 1.20.4, Forge 1.20.1
  * **Java 21:** Paper 1.21.11, Fabric 1.21.11 (+ Fabric API, Lithium, spark), NeoForge 21.1.267
  * **Java 25:** vanilla, Paper, Fabric 26.4
  * **Java 27:** vanilla, Paper 26.4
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
| `ci/tools/` | [Wolfi CI toolchain](docs/operations.md#updating-the-build-toolchain) and multi-architecture digest pin |
| `.github/` | GitHub Actions workflows (`probe`, `watch`, `validate`, `pipeline`, `ci`, `ci-tools`, `cache-tools`) |

## License

Apache-2.0 for this repository. The built images contain OpenJDK (GPL-2.0-with-classpath-exception) and other Wolfi packages under their own licenses, which are listed in each image's SBOM.
