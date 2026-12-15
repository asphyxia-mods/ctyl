# Emergency security-baseline overrides

Overrides are reviewed, time-limited exceptions to the automated security gate, with one file per override in this directory. Use them when you need to:

* require a specific fix commit on a Java line before a formal advisory exists (`kind: baseline`),
* manually vouch for a specific build when automatic checks can't verify it (`kind: verify`), or
* temporarily allow an unfixed build to be promoted when a known JVM mitigation flag is applied (`kind: accept-mitigated`).

Every override needs `evidence` (URLs a reviewer can verify), `approved_by`, and an `expires` date. Once an override expires, the gate ignores it and flags it in the report.

For `verify`, copy `runtime_version` and `distribution_version` from the reviewed build's gate report. The distribution version is required for Java 8 and whenever the JDK omits `JAVA_RUNTIME_VERSION`. For example, a Wolfi build with `runtime_version: "1.8.0_514"` and `distribution_version: "8.514-r1"` needs a separate review from `8.514-r0`.

```yaml
# overrides/2026-11-17-java4shell-baseline.yaml
kind: baseline            # baseline | verify | accept-mitigated
advisory: CVE-2026-114938 # baseline: optional label; others: required
line: 17
# baseline: candidate source must contain this commit in the line's upstream repo
require_commit: 8ea73158afc9f2c62f72df68beb8723032bf695e
# verify: the exact build being vouched for
# distribution: temurin
# runtime_version: "17.0.21.1+1"
reason: Oracle CPU 2026-11-17 announced fix before the CVE record was published
evidence:
  - https://github.com/openjdk/jdk17u/commit/8ea73158afc9f2c62f72df68beb8723032bf695e
approved_by: "@maintainer"
expires: 2026-12-31
```
