# Threat model

## What we are trying to protect

* **Players and server operators:** World saves, player data, and secrets in server configs (RCON passwords, database credentials, plugin API tokens).
* **The host node:** Other game servers on the same machine, the container runtime, and Wings/Calagopus along with its panel credentials.
* **The supply chain:** The images published at `registry.gitlab.com/asphyxiamywife/ctyl:java_N`.

Out of scope for the image itself (covered under residual responsibilities in [deployment.md](deployment.md)): the host OS and kernel, Docker/containerd/runc, the hosting panel and daemon, and the server software or plugins installed by the operator.

## Trust boundaries

```
player client ──(Minecraft protocol)──▶ server JVM (PID 1, uid 988, no caps)
                                         │  reads/writes /home/container (bind mount)
server owner ──(panel: files, console, variables)──▶ same JVM
                                         │
                       container boundary (namespaces, seccomp, cgroups, no-new-privileges)
                                         │
                                 node: Docker + Wings/Calagopus
```

The goal of the container layout is to avoid giving an attacker extra tools if they get code execution inside the JVM: there is no shell, package manager, setuid binary, Linux capability, writable system directory, or download utility to help stage follow-up attacks.

## Threats and mitigations

### Malicious Minecraft clients

*Example: crafted packets hitting deserialization, chat, or Base64 parsing bugs (such as Java4Shell whenever attacker-controlled Base64 reaches `java.util.Base64`).*

* Hourly release checks, commit-ancestry verification, and automatic Corretto/Temurin fallback keep JDK fixes shipping quickly (see [security-policy.md](security-policy.md)).
* We don't modify or strip JDK runtime behavior; code-level patches in Paper, Forge, etc. are up to the server operator.
* If a client compromises the JVM, the attacker gets access to the server's own files, bounded by the container isolation below.

### Vulnerable server software

*Example: an unpatched Paper build or a Forge version with a known RCE.*

* The image doesn't download or update Minecraft server jars, so keeping server software patched is up to the operator.
* Nothing else listens on the network besides the game server. Tests check that only port 25565 is open and the JVM is the only running process. JMX, JDWP, and management agents are off unless explicitly enabled, and JRE network tools (`rmiregistry`, `jwebserver`, `jrunscript`, ALSA's `aserver`) have their execute bits stripped.

### Compromised plugins or mods

*Example: a backdoored jar downloaded from a third-party site or a compromised plugin update channel.*

* Plugins run inside the JVM with full JVM permissions, so an image can't stop malicious Java code directly. Removing the shell and standard CLI utilities breaks common post-exploitation steps: `Runtime.exec("sh -c ...")`, `curl`/`wget` payload downloads, package installation, compilers, and `-XX:OnError` / `OnOutOfMemoryError` shell callbacks all fail.
* Under Wings and Calagopus, the root filesystem is mounted read-only, so a plugin can only write to `/home/container` (which the server owner controls anyway) and `/tmp` (ephemeral tmpfs).
* `ctyl-launch` ignores relative entries in `PATH`, so dropping a fake `/home/container/java` binary can't hijack startup.
* Outbound network access stays open by default because online-mode servers need Mojang auth (`sessionserver.mojang.com`), skins, and plugin APIs. See [deployment.md](deployment.md) for optional egress filtering.

### Container escape

*Example: a Linux kernel or runc bug, or abusing elevated capabilities and host devices.*

* Containers run as non-root (`988:988`), and `ctyl-launch` refuses to run as real UID 0 unless explicitly overridden.
* Images are tested with `--cap-drop ALL`, `no-new-privileges`, a read-only rootfs, `noexec /tmp`, `pids-limit`, and `--network none`. Neither Wings nor Calagopus requires extra capabilities.
* There are no setuid or setgid binaries in the image (enforced by tests).
* Host kernel patches, runc updates, and seccomp/AppArmor profiles are outside the image's control; recommended daemon settings are listed in [deployment.md](deployment.md).

### Malicious startup configuration

*Example: an attacker who can edit an egg variable or startup template.*

* Startup strings are never passed to a shell. `ctyl-launch` tokenizes the template first and substitutes variable values afterward, so values can't inject operators, quotes, command substitutions, or globs.
* Unquoted variables split on whitespace into multiple arguments (matching standard shell eggs). If variable values are untrusted while the JVM is trusted, use Pterodactyl's regex validation (e.g. `regex:/^([\w\d._-]+)(\.jar)$/`) and `CTYL_STRICT_VARIABLES=1`.
* Anyone allowed to edit JVM flags could already upload a custom jar, so JVM argument injection doesn't cross a new privilege boundary.
* Built-in compatibility checks don't spawn external commands, and `cat` only reads small regular files inside the working directory.
* `$((...))` arithmetic only accepts plain decimal integers from variables and never evaluates variable values as expressions, avoiding bash arithmetic injection (`X='a[$(id)]'`). Overflow and division by zero return errors.

### Supply-chain risks

| Risk | Mitigation |
|---|---|
| Tampered Wolfi packages or index | `apko` checks the APKINDEX signature against the pinned Wolfi key and verifies every package hash; locks are saved and exported as SPDX SBOMs. |
| Tampered vendor archive or mirror | Downloaded only from canonical vendor URLs, checked against pinned OpenPGP fingerprints (plus SHA-256 for Temurin), and re-verified inside the `melange` sandbox. |
| Version string claiming a fix that isn't there | Git commit ancestry check against upstream OpenJDK history ([security-policy.md](security-policy.md)). |
| Compromised build tools (`apko`, `melange`, `cosign`, `grype`, Go) | Pinned by version and SHA-256 in `scripts/tool-versions.env`; we avoid picking up releases younger than 7 days. |
| CI pipeline and runner security | GitLab CI runs on a dedicated self-hosted runner VM ([gitlab-ci.md](gitlab-ci.md)) rather than shared runners. Push credentials live only in job env vars, never in git config. Retained GitHub Actions workflows pin actions by commit SHA with minimal `permissions:`. |
| Reproducibility and build tampering | The publish job rebuilds local packages and the image from scratch using the locked inputs and refuses to sign unless the digest matches the tested image bit-for-bit. Keyless Cosign signatures tie digests to the repo's GitLab OIDC identity. |
| Registry tampering or tag swaps | Users can verify Cosign signatures and attestations by digest; `ctyl-deploy` cross-checks `release-state` against the live registry and can enforce `cosign verify`. |
| Long-lived credentials | Registry pushes use the job's short-lived `CI_JOB_TOKEN`, signing uses GitLab OIDC (`SIGSTORE_ID_TOKEN`) with Fulcio/Rekor, and the local `melange` signing key is generated fresh per run. The only stored CI secret is `CTYL_GITLAB_TOKEN` (masked, protected, scoped to `api` and `write_repository`) for pushing `release-state`/README updates and managing alert issues. |
| Malicious `SOURCE` field in a JDK `release` file | Only 7–40 hex commit IDs are accepted, and `git` is called with `--end-of-options`. |

## Remaining risks and assumptions

* We trust Wolfi's signing key and that Wolfi's `SOURCE` metadata accurately reflects what was built. A patched build (`+`) could theoretically revert an upstream fix; Wolfi's patches are public in `wolfi-dev/os`, though the gate doesn't audit them automatically.
* Vendor OpenPGP keys are trusted once pinned; rotating them requires a reviewed commit.
* Wolfi's JRE pulls in X11 and ALSA client libraries. They aren't loaded on headless Minecraft servers, though they still show up in vulnerability scans.
* The self-hosted GitLab runner VM is part of the trusted computing base. Because `ci` (branch/MR), build, test, and publish jobs share the same VM and `.cache/` directory ([gitlab-ci.md](gitlab-ci.md)), untrusted external merge requests must not run on this runner, and the bit-for-bit rebuild check catches nondeterminism and external tampering rather than a persistent compromise of the runner VM itself.
* Upstream release checks run every 15 minutes at best, and the single-slot CI runner can delay the triggered pipeline behind running jobs. If the probe stops (a failed unit on the runner VM), detection falls back to the 6-hourly schedule.
* Running Minecraft servers don't get new images until they restart (see [deployment.md](deployment.md)).
