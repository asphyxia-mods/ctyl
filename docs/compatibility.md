# Compatibility

## Egg startup patterns

These patterns come from surveying all Java eggs in `pelican-eggs/minecraft` and the eggs shipped with Pterodactyl Panel (109 egg files, 32 distinct Java startup commands).

| Pattern (example) | Supported | Notes |
|---|---|---|
| `java -Xms128M -XX:MaxRAMPercentage=95.0 -Dterminal.jline=false -Dterminal.ansi=true -jar {{SERVER_JARFILE}}` (Paper, Vanilla, Purpur…) | Yes | |
| `java -Xms128M -Xmx{{SERVER_MEMORY}}M -jar {{SERVER_JARFILE}}` | Yes | Variable embedded inside a word |
| `… --add-modules=jdk.incubator.vector -jar …` | Yes | Tested with Paper 1.21.11 |
| `… -jar forge-*.jar`, `FTBserver-*.jar` (Technic, FTB) | Yes | Requires a single match; zero matches stay literal |
| `$( [[ ! -f unix_args.txt ]] && printf %s "-jar {{SERVER_JARFILE}}" \|\| printf %s "@unix_args.txt" )` (Forge) | Yes | Evaluated by the launcher without a shell |
| `java $([[ -f user_jvm_args.txt ]] && printf %s "@user_jvm_args.txt") … $([[ ! -f unix_args.txt ]] && printf %s "-jar \`cat .serverjar\`" \|\| …)` (Forge Enhanced) | Yes | Supports nested `` `cat` `` inside `printf` |
| `java … @unix_args.txt` (NeoForge) | Yes | Egg symlinks `unix_args.txt` |
| `java -Xms$(({{SERVER_MEMORY}}*80/100))M -Xmx$(({{SERVER_MEMORY}}*80/100))M …` (common custom setup) | Yes | Supports integer `+ - * / %`; variable values must be plain integers |
| `java -javaagent:log4jfix/Log4jPatcher-1.0.0.jar …` | Yes | Tested with Java agents |
| `java --add-opens … -p modules -m gomint.server/…` | Yes | Passed through as normal arguments |
| Shell scripts (`;`, `&&` chains, pipes, redirects, `cd x && java`, `if`…) | No | Rejected with an error message; none of the surveyed Minecraft Java eggs use them |
| Non-Java servers (e.g. `./bedrock_server`) | Out of scope | A binary in the server folder can be executed, but the image only ships Java runtime libraries plus OpenSSL 3 and `libstdc++` |

## Real server test matrix

Each Minecraft CI job requires successful server results for the image it loaded. A Docker inspection error, missing selected image, or empty result file fails the job. Unfiltered local runs can skip missing images when no results file is requested.

Tested on 2026-11-18 (`amd64`, 4 vCPU, 15 GB RAM, run one server at a time). The first boot used Pterodactyl Wings container settings and the restarts used Calagopus settings:

* **Boot 1:** Starts the server, waits for the ready marker (`)! For help, type `), sends `say`, `list`, and `tick query` over stdin, and stops with `stop`. Checks for exit code 0, a save log line, `world/level.dat`, a single running process, and only port 25565 listening.
* **Boot 2:** Restarts on the same world directory, adds a scoreboard objective, stops the container with `SIGTERM`, and verifies the objective was saved to disk.
* **Boot 3:** Boots again to make sure the world loads cleanly after `SIGTERM`, then runs `stop`.

| Java | Server | First ready (s) | Restart ready (s) | RSS (MB) | Avg tick (idle) | Save logged on SIGTERM | World saved on SIGTERM |
|---|---|---|---|---|---|---|---|
| 8 | Forge 1.12.2 (14.23.5.2859), `forge-*.jar` glob | 11.0 | 6.9 | 976 | n/a | No | Yes |
| 8 | Vanilla 1.16.5 | 22.7 | 13.6 | 702 | n/a | No | Yes |
| 11 | Vanilla 1.16.5 | 24.6 | 13.6 | 730 | n/a | No | Yes |
| 17 | Paper 1.20.4 | 19.7 | 7.1 | 658 | 1.5 ms | Yes | Yes |
| 17 | Forge 1.20.1 (47.4.28), `unix_args.txt` idiom | 33.2 | 14.7 | 1905 | n/a | Yes | Yes |
| 21 | Paper 1.21.11 + `--add-modules=jdk.incubator.vector` | 21.2 | 8.8 | 1303 | 0.2 ms | Yes | Yes |
| 21 | Fabric 1.21.11 + Fabric API, Lithium, spark | 20.0 | 9.0 | 731 | 0.2 ms | No | Yes |
| 21 | NeoForge 21.1.267 (1.21.1), `@unix_args.txt` | 15.5 | 10.9 | 745 | 0.3 ms | No | Yes |
| 25 | Vanilla 26.3 | 9.0 | 6.6 | 624 | 0.2 ms | Yes | Yes |
| 25 | Paper 26.3 | 14.9 | 7.9 | 993 | 0.2 ms | Yes | Yes |
| 25 | Fabric 26.3 + Fabric API | 14.2 | 10.1 | 694 | 0.2 ms | Yes | Yes |
| 27 | Vanilla 26.3 | 9.9 | 7.0 | 1399 | 0.1 ms | Yes | Yes |
| 27 | Paper 26.3 | 15.8 | 8.2 | 1325 | 0.2 ms | Yes | Yes |

Proxies are tested separately in `TestVelocityGeyser`, which runs Velocity 4.3.1 with the latest Geyser on Java 25 and 27 under Calagopus settings and fails if Geyser's NetherNet can't load its native WebRTC library. It passed on 2026-11-18 (`amd64`).

"First ready" includes initial world generation. RSS mostly reflects heap sizing (`MaxRAMPercentage=95` on a 1.5–3 GB limit) rather than image overhead, and tick times are from an empty server, so these numbers are smoke tests rather than benchmarks. Forge and NeoForge installers were run inside the same images, and all downloaded jars were checksum-verified against Mojang, PaperMC, Modrinth, and Maven.

The server tests ran as UID 1000 (which has no `/etc/passwd` entry in the image) under the daemons' read-only/tmpfs/capability settings. `tests/imagetest` also tests the default UID (`988`), UID `4242`, `--cap-drop ALL`, `--network none`, `noexec /tmp`, and a 128-process limit.

## Known quirks and limitations

* **`SIGTERM` saves the world, even when some servers don't log it:** When `docker stop` or a host shutdown sends `SIGTERM`, the JVM shutdown hook saves the world on every tested server (verified via the scoreboard check). Vanilla ≤ 1.16, Fabric 1.21.11, and NeoForge 1.21.1 just drop the final log lines because log4j shuts down at the same time. Both panels and `ctyl-deploy` normally stop servers with the `stop` console command anyway.
* **Custom UIDs on Java 17 and older:** Without an `/etc/passwd` entry for the running UID, Java 17 and older report `user.home=?` and `user.name=?` (Java 19+ falls back to `$HOME`). The default image user is `988` (matching Wings). If you use a different UID, enable Wings' `system.passwd` option; `ctyl-launch` also prints a note if the UID has no passwd entry.
* **No `jdk.attach` or `jdk.compiler`:** Because the images ship a JRE rather than a full JDK, runtime self-attach and in-process compilation aren't available (see [java-distributions.md](java-distributions.md)).
* **Mods with native libraries on `noexec /tmp`:** Wings and Calagopus mount `/tmp` with `exec` by default. If you switch `/tmp` to `noexec`, mods that unpack `.so` libraries there (such as spark's async-profiler) will need `-Djava.io.tmpdir=/home/container/.tmp`.
* **No shell for debugging:** `docker exec … sh` won't work. Use the panel console, `ctyl-launch --print-plan`, or `docker cp` instead.
* **Java 8 fonts:** Wolfi's `openjdk-8-jre` doesn't depend on fontconfig or fonts, which caused headless text rendering to throw an NPE. `java_8` explicitly adds `libfontconfig1` and `ttf-dejavu` via `extra_packages` in `policy/java-lines.yaml`.
* **`arm64` testing:** On GitLab CI, `arm64` images run the full runtime probe suite plus the vanilla and Paper Minecraft tests under `qemu-user` emulation on the self-hosted runner. (The retained GitHub Actions config uses `ubuntu-24.04-arm`.)
