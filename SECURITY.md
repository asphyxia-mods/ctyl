# Security policy

## Reporting a vulnerability

If you find a security issue in the launcher, build pipeline, release gate, or published images, please report it privately using [GitHub private vulnerability reporting](https://github.com/asphyxia-mods/ctyl/security/advisories/new). Please don't open a public issue.

Vulnerabilities in the JDK itself, Wolfi packages, Minecraft server software, or the hosting panels should be reported upstream, though feel free to let us know too so we can add an advisory to `policy/advisories/`.

## Release guarantees

* Floating tags only move to images that passed the security gate ([docs/security-policy.md](docs/security-policy.md)), rebuilt bit-for-bit, and were signed and attested.
* Known vulnerable or unverified builds are marked as such on the `release-state` branch (`STATUS.md`) and are never labeled verified.
* We aim to detect upstream releases within about an hour and publish a verified fix the same day when one exists. These are targets tracked in `release-state/state/latency.jsonl`, not hard SLAs.

## Supported versions

See [docs/java-distributions.md](docs/java-distributions.md#java-lines).
