# Java distributions, versions, and image contents

## Distribution evaluation (November 2026)

| Distribution | License | Security cadence | Verification evidence | Wolfi/glibc fit | Role |
|---|---|---|---|---|---|
| **Wolfi `openjdk-N`** | GPLv2+CPE (redistributable) | Built from OpenJDK GA tags, usually within hours (Java4Shell x.1 builds landed on CPU day, 2026-11-17 ~21:50 UTC) | Signed APKINDEX, package hashes, `release` file `SOURCE` = upstream commit | Native | Default |
| **Amazon Corretto** | GPLv2+CPE (redistributable) | Same-day CPU releases (`17.0.21.1.2` on 2026-11-17) | OpenPGP-signed archives, SHA-256 in release notes, `SOURCE` in `corretto/corretto-N` (merges upstream history) | glibc builds, repackaged with `melange` | First fallback |
| **Eclipse Temurin** | GPLv2+CPE (redistributable) | Usually within a few days of a CPU (no Java4Shell fix by 2026-11-18) | OpenPGP-signed, SHA-256 via Adoptium API, `SOURCE` + `SOURCE_REPO` | glibc JRE archives | Second fallback |
| Azul Zulu | GPLv2+CPE (community builds) | Fast | SHA-256 via API; signatures are less consistent | glibc | Not configured (could be added as a new `kind`) |
| GraalVM CE | GPLv2+CPE | Follows Oracle's GraalVM schedule, lagging OpenJDK CPUs (Java4Shell fix unconfirmed for GraalVM) | SHA-256 | glibc | Not used; no proven Minecraft benefit worth a slower security path |
| Oracle JDK / Oracle GraalVM | NFTC/GFTC terms restrict redistribution in public images | Fast | Signed | glibc | Excluded without separate license review |

A line published from a vendor build is rebuilt when that vendor ships a newer release, so the next plan tries Wolfi first again. The release probe ([operations.md](operations.md#release-probe)) starts that plan as soon as the release appears.

To add another vendor, implement a new `kind` in `internal/vendor` and add its pinned key fingerprint to `policy/distributions.yaml`.

## Java lines

| Tag | Status | Security support until* | Notes |
|---|---|---|---|
| `java_8` | Supported | 2030-12-31 | OpenJDK 8u is maintained by the Red Hat-led updates project (Temurin/Corretto roadmaps). Needed for Minecraft ≤ 1.16 and Forge 1.12.2 modpacks. |
| `java_11` | Supported | 2027-10-31 | OpenJDK 11u is maintained; mainly used for 1.16.5. |
| `java_17` | Supported | 2027-10-31 | Minecraft 1.18–1.20.4. |
| `java_21` | Supported | 2029-12-31 | Minecraft 1.20.5–1.21.x. |
| `java_25` | Supported | 2031-09-30 | Minecraft 26.x requires Java 25. |
| `java_27` | Supported (non-LTS) | 2027-03-31 | Runs 26.x. Receives the October and January CPUs, then becomes unsupported when Java 28 releases. |
| 22, 23, 24, 26 | Not built | — | Non-LTS and end of life; no maintained security updates. |

\*Support dates reflect the earliest public end-of-support commitment across maintained OpenJDK update projects (see `support_evidence` in `policy/java-lines.yaml`). Once that date passes, the line stops being promoted and switches to `unsupported`. Extending a date requires a reviewed PR citing an updated roadmap. Tags never silently switch to a newer major version.

## Why JRE instead of JDK (and no `jlink`)

The images ship Wolfi's `openjdk-N-jre`, which includes the full Java SE module set plus runtime `jdk.*` modules (`jdk.unsupported`, `jdk.zipfs`, `jdk.management`, `jdk.jfr`, `jdk.crypto.*`, `jdk.localedata`, `jdk.incubator.vector`, and `jdk.jdwp.agent` if you explicitly attach a debugger). Stripping modules with `jlink` would only save a few dozen MB and risks quietly breaking mods, so we keep the full JRE.

Compared to a full JDK, a few things are intentionally left out:

* **`jdk.attach`:** Libraries that self-attach an agent at runtime (`ByteBuddyAgent.install()`, some profilers) won't work. Agents passed with `-javaagent:` work normally (and are tested). spark's profiler uses its bundled async-profiler and works fine (Fabric + spark is in the test matrix, and Paper bundles spark).
* **`jdk.compiler`, `jdk.jshell`, and JDK CLI tools** (`javac`, `jcmd`, `jstack`, `jmap`, `jhsdb`, `jstatd`, etc.): Debugging and compiler tools are omitted. You can still capture heap dumps with `-XX:+HeapDumpOnOutOfMemoryError -XX:HeapDumpPath=/home/container`.

If a popular mod genuinely needs `jdk.attach`, we can add a `-jdk` variant using Wolfi's `openjdk-N` package with a single config entry rather than shipping JDK tools everywhere by default.

## Package contents

A typical image contains 44–53 packages (52 for Java 21 on `amd64`): `wolfi-baselayout`, `glibc`, `glibc-locale-posix`, `ld-linux`, `libgcc`, `libstdc++`, OpenSSL 3 shared libraries (`libssl3`, `libcrypto3`), `ca-certificates(-bundle)`, `java-cacerts` (with `p11-kit` and `libtasn1` pulled in by the CA tooling), `openjdk-21-jre`, `openjdk-21-default-jvm`, `java-common-jre`, the font stack (`fontconfig`, `freetype`, `ttf-dejavu`, `libpng`, `brotli`, `bzip2`, `expat`), image libraries (`libjpeg-turbo`, `giflib`, `lcms2`), X11/ALSA client libraries (`libx11` and friends, `alsa-lib`), `zlib`, and `ctyl-launch`. Exact package versions and hashes are in each image's SBOM and lockfile.

* **Fonts and headless AWT:** Included for plugins that render maps, tiles, or text (Dynmap, BlueMap, `ImageIO`). The runtime probe draws text and encodes a PNG on every Java line. Because Wolfi's `openjdk-8-jre` doesn't depend on fontconfig or fonts, `java_8` adds `libfontconfig1` and `ttf-dejavu` explicitly.
* **OpenSSL 3 and `libstdc++`:** Included for native libraries bundled by plugins and mods rather than Java itself. For example, Geyser's NetherNet transport extracts a WebRTC library (`libdatachannel`) linked against `libssl.so.3`, `libcrypto.so.3`, and `libstdc++.so.6`. Only the shared libraries and OpenSSL config are installed (no `openssl` CLI binary). Wolfi's `libcrypto3` also includes the OpenSSL legacy provider module, which stays disabled unless `CHAINGUARD_LEGACY_ALLOWED` is set. The probe checks these libraries on every line, and `tests/minecraft` verifies Velocity + Geyser with NetherNet.
* **X11 and ALSA client libraries:** Pulled in as dependencies of Wolfi's JRE package and never loaded in headless mode. Repackaging the JRE just to strip them would lag behind Wolfi updates, which isn't worth the delay on security patches.
* **Disabled executables:** `aserver` (ALSA's network sound server), `rmiregistry`, `rmid`, `jrunscript`, `jjs`, `jwebserver`, `orbd`, `tnameserv`, `servertool`, `policytool`, and `jaotc` come with the upstream packages, so `apko` sets their permissions to `0000`. `ctyl hygiene` verifies this on every build.
* **Excluded tools:** No shell, BusyBox, `apk-tools`, `curl`, `wget`, `git`, `jq`, SSH, compilers, debuggers, Python, Perl, cron, syslog, init systems, or setuid binaries. `ctyl hygiene` fails the build if any of these show up.
