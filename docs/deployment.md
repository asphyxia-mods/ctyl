# Deployment and update lifecycle

## Using the images in an egg

Point the egg's `docker_images` list at the image tags (both Pterodactyl and Calagopus use the same format):

```json
"docker_images": {
  "Java 27": "registry.gitlab.com/asphyxiamywife/ctyl:java_27",
  "Java 25": "registry.gitlab.com/asphyxiamywife/ctyl:java_25",
  "Java 21": "registry.gitlab.com/asphyxiamywife/ctyl:java_21",
  "Java 17": "registry.gitlab.com/asphyxiamywife/ctyl:java_17",
  "Java 11": "registry.gitlab.com/asphyxiamywife/ctyl:java_11",
  "Java 8":  "registry.gitlab.com/asphyxiamywife/ctyl:java_8"
}
```

None of the startup patterns listed in [compatibility.md](compatibility.md) need any other egg changes. Install scripts keep using the egg's installer image (such as `ghcr.io/pelican-eggs/installers:debian`) because they need `curl` and a shell, which the runtime images don't have.

You can reference images in two ways:

* **Floating tags** (`:java_21`): Servers pick up updates the next time they restart. Easy to manage, though you have to inspect the node to see which exact digest is running.
* **Pinned digests** (`:java_21@sha256:…`): Exact and easy to audit or roll back, though each release requires adding the new digest to the egg's image list. `ctyl-deploy` can switch servers between pinned entries that the egg exposes.

## Tracking update latency

| Stage | Where it's recorded |
|---|---|
| 1. Upstream patch available | `upstream_latest_ga_date` (OpenJDK GA tag time) in `release-state/state/java_N.json`; Wolfi package build time in the lockfile |
| 2. Verified image published | `published_at` and `latency_hours` in the state file and `state/latency.jsonl` |
| 3. Running servers updated | `ctyl-deploy rollout --report results.json` (`finished_at`, deployed digest) |

## How Wings and Calagopus pull images

Based on their source code:

* **Pterodactyl Wings** removes and recreates the container on every start (`OnBeforeStart`) and pulls the image first. If the pull fails and a local image with that tag already exists, it quietly reuses the stale local image (`ensureImageExists`). Prefixing an image name with `~` disables pulling.
* **Calagopus Wings** also recreates containers on start, but caches pulls for `docker.registry_image_fetch_cache.duration` (300 seconds by default). Adding a trailing `~` disables pulling.
* Neither daemon restarts a running server when a tag updates.

Because of this, publishing a new image doesn't update running servers, and restarting within 5 minutes on Calagopus (or hitting a transient pull error on either daemon) can leave a server on the old image. `ctyl-deploy` handles this by pre-pulling the verified digest on the node and checking the digest of the recreated container.

## Using `ctyl-deploy`

Build the tool with `go build ./cmd/ctyl-deploy`. It talks to the panels' client APIs (`/api/client`) using a client API key. On Pterodactyl, `rollout` queries `?type=admin-all` by default (which requires a root-admin client key); pass `--own-servers` to list only servers owned by a non-admin key. Store the key in a file or in `CTYL_PANEL_TOKEN` rather than passing it on the command line.

```sh
STATE=https://gitlab.com/asphyxiamywife/ctyl/-/raw/release-state/state

# On a node: list containers running outdated digests and why they're outdated
ctyl-deploy status --repo registry.gitlab.com/asphyxiamywife/ctyl --state-url $STATE

# On a node: pre-pull and verify digests ahead of a maintenance window
ctyl-deploy prefetch --repo registry.gitlab.com/asphyxiamywife/ctyl --state-url $STATE \
    --verify-identity '^https://gitlab\.com/asphyxiamywife/ctyl//[^@]+@refs/heads/main$' \
    --verify-issuer https://gitlab.com

# Roll out updates (prompts for confirmation, updates one server at a time, stops on first failure)
ctyl-deploy rollout --panel pterodactyl --url https://panel.example.com \
    --token-file /etc/ctyl/panel.key --repo registry.gitlab.com/asphyxiamywife/ctyl --state-url $STATE \
    --verify-identity '^https://gitlab\.com/asphyxiamywife/ctyl//[^@]+@refs/heads/main$' \
    --verify-issuer https://gitlab.com \
    --node --backup --window "Sat,Sun 04:00-06:00" --timezone Europe/Berlin
```

Use `--servers one,two` to limit the rollout to specific names or identifiers. Omitting `--servers` includes all eligible servers. The tool rejects empty names and unexpected positional arguments. Write boolean flags as `--yes` or `--yes=true`. A separate `true` argument causes a usage error.

For each server using an image from the repository, `rollout` follows these steps.

1. **Plan.** With `--node`, the tool tracks the running Docker digest and the panel pin separately. Without node access it uses the pin. Updates are categorized as `java-security` (different OpenJDK release), `security` (unverified or unrecorded digest, or missing Java version), or `maintenance` (package or launcher changes). Passing `--only-security` skips maintenance updates. The tool skips servers marked `current`, `unknown`, `other-node`, or `blocked`. A target needs a digest, promotion and `verified` status to qualify as current or eligible for rollout.
2. **Validate.** The tool checks the registry against release state and verifies signatures when requested. It skips servers whose identity, name or image has changed since planning, and servers outside the `running` state. With `--node`, the local container must be running the planned digest. If the running image is current and the panel pin is stale, the tool corrects just the pin and finishes without a restart.
3. **Pre-pull:** Pulls `repo@digest` on the node and updates the local tag (`--node`).
4. **Back up:** Triggers a panel backup (`--backup`, Pterodactyl only; on Calagopus, rely on scheduled backups).
5. **Recheck before shutdown.** After a pull or backup, the tool checks the panel configuration, running state and local digest again. It skips the server if any have changed or the maintenance window has closed.
6. **Stop gracefully:** Sends the panel's stop action (which runs Minecraft's `stop` command) and waits for `offline`. If the server hasn't stopped within `--stop-timeout`, the rollout aborts instead of force-killing it so worlds aren't corrupted mid-save.
7. **Start:** Updates the pinned image reference if applicable, starts the server, and waits for `running` (which both daemons report once the server prints its startup-complete line).
8. **Verify:** Confirms the new container is running the target digest (`--node`).
9. **Roll back on failure.** For pinned servers, the tool restores the digest that was running before the update when `--node` is set, or the previous pin otherwise. In tag mode it uses `--rollback-image`. It stops the server gracefully before switching images, then starts it and waits for readiness. If no rollback image is configured, the rollout leaves the server stopped for inspection.

By default `rollout` asks for confirmation. If you want unattended security rollouts, opt in with `--yes`:

```cron
# Apply security updates only during the maintenance window, without prompting
*/30 * * * * ctyl-deploy rollout --yes --only-security --window "04:00-06:00" ... >> /var/log/ctyl-deploy.log 2>&1
```

**Testing status:** Planning, rollback, never-kill behavior, and maintenance windows are tested against a simulated panel (`internal/deploy/rollout_test.go`), and both panel HTTP clients are tested against mock servers built from their source code and docs. Node discovery, pre-pulling, and digest checks were tested against a real Docker daemon and local registry. A rollout hasn't been run against a live Pterodactyl or Calagopus installation yet, so try `ctyl-deploy status` and a single-server `rollout --servers NAME` on a staging server before automating it.

## Container hardening settings

Both daemons already run server containers with a read-only root filesystem, `/tmp` mounted as `tmpfs rw,exec,nosuid,size=<tmpfs_size>`, `no-new-privileges`, a dropped set of capabilities (`setpcap mknod audit_write net_raw dac_override fowner fsetid net_bind_service sys_chroot setfcap`, plus `sys_ptrace` on Calagopus), a PID limit (Wings defaults to 512), memory limits, a TTY with stdin, and a non-root user (default `988:988`).

The images also work with stricter settings, all covered by `tests/imagetest`:

| Setting | Wings (`config.yml`) | Calagopus (`config.yml`) | Plain Docker |
|---|---|---|---|
| User | `system.user` (default `pterodactyl`, 988) | `system.user` | `--user 988:988` (image default) |
| Rootless | `system.user.rootless` (container UID 0 in a user namespace is allowed) | Same | Rootless Docker |
| Generated `/etc/passwd` | `system.passwd.enabled: true` (adds a passwd entry for custom UIDs) | — | — |
| Capabilities | Default list above | Default list above | `--cap-drop ALL` (tested) |
| Seccomp | Docker default | `docker.container_apply_seccomp` + per-server overrides | Default or stricter |
| AppArmor/SELinux | Docker default profile | `docker.container_apparmor_profile` | `--security-opt apparmor=…` |
| `/tmp` | `docker.tmpfs_size` (MB) | Same | `--tmpfs /tmp:rw,noexec,nosuid,nodev,size=256m` (Java works with `noexec`; some native-library mods extract `.so` files to `/tmp` and need `exec`) |
| PIDs | `docker.container_pid_limit` | Per-server limits | `--pids-limit 256` |
| Network | `docker.network` (`pterodactyl0` bridge) | Same | Publish only the game port |
| User namespaces | `docker.userns_mode` | `docker.userns_mode` | `--userns-remap` on the daemon |

A plain Docker command matching the test setup:

```sh
docker run -d --name mc --read-only --tmpfs /tmp:rw,exec,nosuid,size=256m \
  --cap-drop ALL --security-opt no-new-privileges --pids-limit 512 \
  --memory 4g -p 25565:25565 -v /srv/mc:/home/container -it \
  -e 'STARTUP=java -Xms128M -XX:MaxRAMPercentage=95.0 -jar {{SERVER_JARFILE}}' \
  -e SERVER_JARFILE=server.jar registry.gitlab.com/asphyxiamywife/ctyl:java_21@sha256:…
docker stop -t 120 mc   # SIGTERM triggers the JVM shutdown hook, which saves the world
```

If you want to restrict outbound network access, keep in mind that online-mode Minecraft needs HTTPS access to `sessionserver.mojang.com` and `api.minecraftservices.com` (for auth and profiles), plus whatever endpoints your plugins talk to. Calagopus Wings has a per-server firewall; on Pterodactyl Wings, you can filter egress with host `iptables`/`nftables` on `pterodactyl0`. Blocking all outbound traffic will break online mode.

## What operators still need to manage

* Host OS, kernel, and microcode patches (container escapes come from kernel or runtime bugs).
* Docker, containerd, and runc updates, plus daemon hardening (seccomp, AppArmor/SELinux, userns-remap, log size limits).
* Keeping Wings, Calagopus Wings, and the panel updated, with proper TLS and API key management.
* Updating Minecraft server jars, plugins, and mods (the container image never touches them).
* Restarting servers to pick up new container images (via `ctyl-deploy` or the panel).
* Maintaining real backups, since stopping a server gracefully doesn't protect against corruption or accidental deletion.
