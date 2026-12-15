# Security policy and release gate

Every candidate image is checked directly from the built `apko` tarball against the rules in `policy/`. A floating tag like `java_21` only moves to a digest that passed the gate, passed the test suite, rebuilt bit-for-bit from locked inputs, and was signed and verified.

## JDK sources

`policy/distributions.yaml` lists where JDKs come from, in priority order:

1. **Wolfi** `openjdk-N-jre` packages, verified by `apko` against the pinned Wolfi signing key (`keys/wolfi-signing.rsa.pub`) and locked with `apko lock` on every build.
2. **Amazon Corretto** archives, verified against the pinned Corretto OpenPGP key (`6DC3 636D AE53 4049 C8B9 4623 A122 542A B04F 24E3`).
3. **Eclipse Temurin** JRE archives, verified against the pinned Adoptium OpenPGP key (`3B04 D753 C905 0D9A 5D34 3F39 843C 48A5 65F8 F04B`) and Adoptium's SHA-256 checksum.

Vendor archives are repackaged with `melange` (`ctyl vendor-fetch` renders the recipe and re-verifies the SHA-256 inside the build sandbox). All JDK modules are kept, while CLI tools other than `java`, `keytool`, and `jfr` are removed. A `melange` test checks that every shared library in the JDK resolves cleanly against Wolfi.

The build tries vendor archives when Wolfi fails the gate. With `--prefer-fresh`, it also tries them if Wolfi lacks confirmed ancestry from the latest upstream GA release. Unverified mirrors, SDKMAN and Docker Hub base images are excluded. Oracle JDK and Oracle GraalVM are excluded due to licensing (see [java-distributions.md](java-distributions.md)).

CI uses the published Java release as the minimum for each candidate. The comparison includes patch components and Java 8 update numbers, and ignores vendor build and packaging suffixes. For example, a switch from Corretto `17.0.21.1+2-LTS` to Wolfi `17.0.21.1+0-wolfi-r1` keeps the same Java release. A switch to `17.0.21+11` is blocked.

Before moving a floating tag, promotion checks the candidate against the latest signed gate report for the live digest. It also reloads the default branch's policy and checks the support date. If an override for the line expired since evaluation, the candidate must pass the gate again.

## How advisories are verified

Version strings alone aren't enough because vendors use different numbering schemes and backport fixes independently. For each advisory affecting a Java line, the gate checks evidence in this order:

1. **Manual verification override (`kind: verify`):** A reviewed override must match the distribution and `JAVA_RUNTIME_VERSION` (or `JAVA_VERSION` if absent). Java 8 and any build without `JAVA_RUNTIME_VERSION` also require an exact `distribution_version` match, including the Wolfi package revision for Wolfi builds.
2. **Git commit ancestry:** The JDK's `release` file records the commit it was built from (for example, `SOURCE=".:git:10ebaa9a96d1+"`). The gate fetches treeless clones of the distribution's source repo and runs `git merge-base --is-ancestor` to verify that every fix commit listed in the advisory is included.
   * Present: marked **fixed**. A trailing `+` indicates downstream patches on top of that commit, which gets noted in the report.
   * Missing in the fix commit's own upstream repo: confirmed **vulnerable**.
   * Missing in a vendor fork: treated as inconclusive (the vendor may have applied the fix under a different commit hash), so it falls through to step 3.
3. **Vendor version rules:** `fixed_versions` (version >= fixed) and `affected_through` (version <= affected) in the advisory YAML, backed by cited vendor release notes.
4. **Fallback:** If none of the above gives a clear answer, marked **awaiting verification**.

Lines can also be marked `not-affected` with a documented reason (for example, Java4Shell doesn't affect Java 8 or 11 because those releases don't have the Base64 decode intrinsic).

Use lowercase `critical`, `high`, `medium` or `low` for blocking severities. Version rules must name a configured distribution and supply a version that starts with a number. A mitigation requires nonempty `jdk_java_options`, and the gate checks for complete options in the image.

## Release statuses

| Status | Meaning |
|---|---|
| `verified` | Every applicable advisory is confirmed fixed or not affected |
| `awaiting-verification` | Potentially affected, with no conclusive proof of a fix yet |
| `vulnerable` | Evidence shows a required fix is missing |
| `unsupported` | Past `security_support_until` in `policy/java-lines.yaml` |

Any `vulnerable` or `awaiting-verification` finding at a blocking severity (`critical` or `high` by default) blocks promotion, as does an unsupported line or a mismatch between `amd64` and `arm64` JDK builds. Adding a new advisory without fix data therefore holds back releases until proof of a fix is available.

The gate also checks whether the build includes the latest upstream GA tag (`behind_upstream`). Since every OpenJDK update release is a Critical Patch Update, the planner prefers a fresher vendor build once lag exceeds `upstream_lag_fallback_hours`, and opens an alert once it passes `publication_target_hours`.

## When a candidate is rejected

If the gate rejects the published digest and a selected replacement fails testing or publication, the recorder applies the rejection to the published digest. A rejection of a different digest does not change the recorded status when a replacement was selected.

If no distribution passes the gate, nothing is published or promoted. The floating tag stays on the last published digest, while the line's status on `release-state` (`STATUS.md`) is updated to reflect the problem (such as `vulnerable`), and the **"Release pipeline failure"** or **"Security status alerts"** issue is opened or updated. Because a non-verified status triggers a rebuild, the scheduled watch pipeline keeps retrying automatically until a fixed build appears.

## Overrides (`policy/overrides/`)

Overrides are reviewed YAML files with an expiration date. Every override must include `reason`, `evidence` URLs, `approved_by`, and `expires`, or policy loading fails. Expired overrides are ignored and flagged in the gate output.

* `baseline`: Requires builds on a line to include `require_commit`. Useful when a fix commit is public before a CVE advisory has been written.
* `verify`: Vouches for one specific build when automatic ancestry/version checks can't confirm it (for instance, if a distro backported a patch without carrying the upstream commit).
* `accept-mitigated`: Temporarily allows promoting an unfixed build when an advisory defines a JVM flag mitigation. The mitigation flag is baked into the image via `JDK_JAVA_OPTIONS`, the gate confirms it's present, and the finding stays `vulnerable` with `NOT FIXED` in its evidence. Without an active override, mitigations aren't applied automatically, so workarounds can't silently become permanent.

## Adding a new advisory

1. Add `policy/advisories/<CVE>.yaml` with `severity`, `references`, and per-line entries (`status: affected` plus 40-character `fix_commits` from the line's `upstream_repo`, found by comparing GA tags). Add vendor `fixed_versions` / `affected_through` entries if available; for unfixed lines, just set `status: affected`.
2. Merge to `main`. Changing the policy changes the policy digest, so the watch pipeline automatically rebuilds and re-gates every line. Unfixed lines are flagged and alerted, while already-fixed lines are re-promoted (keeping the same digest if nothing else changed).

## Java4Shell (CVE-2026-114938) regression test

* **Fix:** JDK-8393212 ("Base64 optimization improvements", a 4-line fix in `src/hotspot/cpu/x86/stubGenerator_x86_64.cpp`), shipped in `jdk-17.0.21.1-ga` (`8ea73158afc9`), `jdk-21.0.13.1-ga` (`8e115fb5c7c5`), `jdk-25.0.5.1-ga` (`25bb7d35dcc1`), and `jdk-27.0.1.1-ga` (`564fc7de7eff`).
* **Real-world snapshot (2026-11-18):** Wolfi published `openjdk-{17,21,25,27}` x.1 builds on 2026-11-17 whose `release` files recorded `10ebaa9a96d1`, `7a7090bd432d`, `d748fac9683a`, and `03d8fb0da157` (the commits of those GA tags), so git ancestry verified them even while Wolfi's public `wolfi-dev/os` recipe repo still showed `17.0.21.0.3`. Corretto `17.0.21.1.2` verified via `corretto/corretto-17`, while Temurin `17.0.21+9` was confirmed vulnerable via `affected_through`.
* **Automated regression (`tests/security/regression.sh`):** Builds Wolfi's actual pre-fix `openjdk-17 17.0.21.0.3-r1` package and checks that the gate rejects it (source `b84391a2df6c` doesn't contain `8ea73158afc9`) and refuses to publish. With that Wolfi version pinned to simulate a lagging repo, the pipeline must fall back to verified Corretto `17.0.21.1.2`.
* **Unit tests (`internal/evaluate`):** Cover edge cases using captured `release` files, including misleading version strings, unknown commits, malformed `SOURCE` fields, vendor forks, overrides, expirations, mitigations, and EOL lines.
