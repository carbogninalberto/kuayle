# Dev Machines (agentic coding)

Dev Machines are an opt-in multi-container subsystem for self-hosted Kuayle, included in releases since v0.1.13. Machines can be created generically, then attach issue worktrees when work starts. Every machine is the same: a developer terminal on the single machine image beside an egress proxy (and, when the workspace allows it, its own Docker daemon), and eligible autonomous agents can run as processes in that terminal. PostgreSQL-backed operations provide durable reconciliation and authenticated wildcard routing.

> See [`TECHNICAL.md`](../TECHNICAL.md) for the full specification, architecture diagrams, schema, and API reference.

## Architecture

```
You (browser)
  │
  ├─ 0123456789abcdef0123-terminal.kuayle-machines.example.net → native xterm over ttyd.v1
  └─ 0123456789abcdef0123-3000.kuayle-machines.example.net → your app's dev server or a task preview (app ports)
        │
        └── All routed through Machine Gateway auth — no public ports, no port management
```

The implementation:

1. **Run one machine image.** The developer terminal runs ttyd on `7681` (`/workspace`, `HOME`, tools, processes and tmux); eligible autonomous built-in attempts share the terminal, and the egress proxy, custom CLI, check and preview containers run separately on the isolated bridge network. The image is a regular Ubuntu with common tools, a fixed font set, Node.js, Go, Python, every built-in agent CLI and Playwright with Chromium. The Kuayle UI renders `@xterm/xterm` natively and speaks `ttyd.v1`; it does not expose ttyd's web page.
2. **Support multiple agent providers** — Claude Code, Codex, OpenCode, Pi, Qwen Code, Crush, Goose and Kimi, or admin-configured generic CLIs. The machine image includes pinned versions of these eight CLIs, used both in the terminal and for the bounded autonomous runs Kuayle launches and normalizes. Between releases the manager keeps Claude Code, OpenCode, Codex, Pi and Qwen Code current on a shared read-only volume; machines use those only while they fit the installed release (at least its pinned versions, passing its flag check), which the manager checks on every start, so a deploy never leaves an older CLI ahead of the image's. Upgrades replace only CLIs; workspaces, sessions, sign-ins, notebooks and settings stay ([Agent CLI updates](../TECHNICAL.md#sudo-in-machines)).
3. **Let agents set up and check the project.** Agents can install packages with sudo. Packages installed in a shared terminal last until it is recreated. Packages installed in per-run containers last for that container. Agents start the app, exercise it with Playwright and save screenshots with `kuayle-screenshot`, which renders the same way on every machine.
4. **Assign random subdomains** through a separate registrable wildcard domain (`*.kuayle-machines.example.net`) with launch-ticket auth and host-restricted machine session cookies. Use a separate registrable domain for browser site isolation by default. Personal/trusted installations may explicitly enable `DEV_MACHINE_ALLOW_SAME_SITE=true`; see the [same-site setup](self-hosting.md#personal-instances-same-site-machines-and-https-without-dns-api-credentials).
5. **Authenticate** through a dedicated unprivileged Machine Gateway; the privileged Machine Manager is the only Dev Machines runtime component with Docker socket access. The separately optional system updater also mounts the socket when enabled.
6. **Prepare issue worktrees** from issue, project, team, then workspace repository defaults. One machine has affinity to one repository and can hold several independent issue worktrees from that repository; use a separate machine for another repository or concurrent conflicting work.

## Modes

| Mode              | Who                             | What happens                                                              |
| ----------------- | ------------------------------- | ------------------------------------------------------------------------- |
| **Agent-only**    | A user starts a bounded run      | Agent works autonomously, records a normalized result, and optionally pushes a branch or opens a pull request with a repository-scoped GitHub App token |
| **Human + Agent** | Developer opens an issue workspace | Uses the persistent terminal while launching and monitoring bounded agent runs from Kuayle, and opens the app through app ports or task previews |

## Execution targets

Every Dev Machine belongs to the Docker host that holds its workspace volume.
For this release the host is the built-in `local` execution target. Manual spawns,
temporary assistant machines and task machines use it automatically. Their assignment
persists across stops and manager restarts. Existing host CPU, memory and disk settings
still apply. A remote worker can be enrolled for diagnostics.

**Upgrade.** Stop the old machine manager, API and gateway, apply migration 218,
then start the matching binaries. Older binaries read the previous machine schema.
The migration assigns every machine to `local`, including queued machines and
deleted machines retained for task history. It preserves volumes, routes and queued
operations. Before rolling back, drain operations and stop the upgraded binaries.
The down migration removes target configuration and reservations and requires every
machine to be assigned to `local`.

### Worker enrollment preview

Apply migration 219 and run matching API and manager binaries. Set
`KUAYLE_WORKER_CONTROL_ADDR` on the manager to the listener address, for example
`:8443`, and supply its server certificate chain and private key with
`KUAYLE_WORKER_TLS_CERT` and `KUAYLE_WORKER_TLS_KEY`. The worker verifies the
public hostname and server chain. For a private PKI, install the root on the
worker or set `SSL_CERT_FILE`. Use a direct connection or TLS passthrough to the
manager so it can verify the worker's client certificate.

1. In an interactive instance sysadmin session, send
   `POST /api/system/execution-targets` with `{"name":"build-host"}`. The
   response contains `target_id` and `enrollment_token`. The token lasts ten
   minutes and can be consumed once.
2. Build `go build ./cmd/machine-worker` from `BE/`. On the worker host,
   run `./machine-worker -url https://control.example.org:8443` with the token
   on standard input followed by EOF. The process needs access to its local
   Unix Docker socket and the daemon's marker volume mountpoint. The default
   state directory is `/var/lib/kuayle-worker`. Keep it private and persistent.
   Use `-socket`, `-state` and `-data-root` for nonstandard host paths.
   Hard quotas are the default. Hosts configured for monitored quotas use
   `-quota monitored`.
3. Read `GET /api/system/execution-targets` to inspect the fingerprint, marker,
   certificate expiry, session epoch and last server-observed health. The worker
   renews its 24-hour certificate with its current key before expiry. Restart
   the worker with the same state directory and daemon.
4. Use `POST /api/system/execution-targets/<target-id>/revoke` to disable that
   identity and fence its leases. Preserve both the identity directory and
   Docker data during outage recovery. An expired certificate or a missing
   marker needs operator intervention.

Production machines continue to use the local daemon. This preview uses
preloaded runtime images. Worker distribution, workspace grants and browser
access to remote machines have separate rollout steps.

## Configuration

Machines are created without requiring a repository, branch, issue, project, or manual TTL. Friendly random names are case-insensitively unique per creator within a workspace and have an availability API. Opening an issue resolves its repository using issue, project, team, then workspace defaults and creates an isolated Git worktree. Workspace policies control concurrency, per-machine disk size, providers, repositories, and custom CLI access. Machines have no lifetime: a booted machine stays up until its user pauses, stops, tears down or deletes it, and agent tasks reuse their creator's running idle machines before creating new ones.

| Size   | CPU     | Memory | PID basis | Disk (hard quota) |
| ------ | ------- | ------ | --------- | ----------------- |
| Small  | 2 cores | 4 GB   | 512       | 20 GB             |
| Medium | 4 cores | 8 GB   | 512       | 50 GB             |
| Large  | 8 cores | 16 GB  | 512       | 100 GB            |

Per-container PID limits are derived from the profile basis; 512 is not one aggregate machine-wide process limit. Per-machine workspace-volume limits use Docker local-volume project quotas. Self-hosted Dev Machines require Docker's data root on XFS mounted with `pquota` or `prjquota`; the manager fails its startup quota probe instead of running an unbounded workspace when the host does not support this boundary.

## Setup

To enable Dev Machines on a self-hosted instance, see [Enabling Dev Machines](self-hosting.md#enabling-dev-machines). For a personal instance on one domain, see [Personal instances](self-hosting.md#personal-instances-same-site-machines-and-https-without-dns-api-credentials).

## Upgrading to the single machine image

This release removes the code-server IDE, the remote browser service, the activity collector, the provider-specific agent images and Development Environments. Nothing needs to be done by hand; migration 215 and the manager convert existing machines:

- Every machine becomes a terminal machine. A machine that had the IDE keeps its workspace volume; its terminal gets its own container from the single image at the next start (a running machine is converted by the idle image update). The IDE, browser and collector containers are removed then.
- Variables for the IDE apply to the terminal; an existing terminal variable of the same name wins.
- Development Environments, Environment Builders and the environment development default are deleted. The manager removes their snapshot images from the host when it starts. Agents install what a project needs themselves.
- Remove `DEV_MACHINE_IDE_IMAGE`, `DEV_MACHINE_BROWSER_IMAGE`, `DEV_MACHINE_COLLECTOR_IMAGE`, `DEV_MACHINE_CLAUDE_IMAGE`, `DEV_MACHINE_OPENCODE_IMAGE`, `DEV_MACHINE_CODEX_IMAGE` and `DEV_MACHINE_INGEST_URL` from `.env`; they are ignored. Built-in agents use `DEV_MACHINE_HEADLESS_IMAGE`.
- File-change, Git-hook, browser-navigation and shell-command activity events are no longer recorded.

Rolling back the migration restores the schema, not the removed data: machines stay terminal-only and no environment exists.

## Built-in agents in the terminal

A task reuses only its creator's machine. Unattended automations use their owner's identity. Approved automations use the approver's identity. The first member can place an unassigned pipeline root. Later turns share its machine. On a sudo-enabled agent terminal, ten autonomous
built-in attempts can work in ten worktrees on one machine with zero additional
containers. They share its CPU, memory, processes, files and sudo access.
Separate homes and inboxes prevent accidental collisions. An agent can read
or modify the owner's terminal, sibling attempts and their credentials.

The workspace’s “sudo in terminals” setting applies to personal and task machines.
Autonomous built-in runs use an agent terminal only when sudo was enabled at
provisioning and the workspace still allows it. Otherwise they use per-run
containers with agent sudo. Interactive runs also use per-run containers.
Custom CLI providers keep their configured container image.
Checks, approved commands, tools, assistant processes and previews keep their
own containers.

Migration 217 keeps every pre-upgrade run on its container backend. An
existing agent terminal is replaced at its next start or idle image update.
An unfinished exec keeps its machine busy. A terminal with historical foreign or unknown run ownership uses per-run containers for built-in attempts. The sudo-enabled agent terminal ceiling is 90% of machine CPU and memory without a Docker daemon and 55% with one. The optional machine slice bounds all workloads together. Machine metrics include execs. Deploy the updated machine image
with the backend. Before rolling back migration 217, drain the exec runs and stop their machines. The previous manager recreates upgraded terminals on start with its sudo and resource settings.
