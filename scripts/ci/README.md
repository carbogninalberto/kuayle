# Pull-request CI routing

All four PR workflows start and use [CI Impact](../../.github/workflows/ci-impact.yml).
The shared [planner](impact.mjs) is the source of truth for paths, image definitions
and expected jobs. It reads a NUL-delimited, rename-disabled `git diff base...head`
from a full checkout: earlier PR commits, deletions, both rename paths and diffs
larger than GitHub's path-filter limits are included. Base-only changes since the
branch diverged are excluded. Invalid SHAs or a failed comparison select broad
coverage; a failed detection job fails the workflow's result gate. Detection,
workflow-contract validation and result scripts use `github.sha` (the workflow
merge revision on PRs), keeping their catalog aligned with the YAML when main
advances. Product checks and images continue to verify the recorded PR head.

## Impact map

| Changed inputs | PR verification |
| --- | --- |
| Root documentation (`*.md`, `LICENSE`, `NOTICE`), README files anywhere, `BE/docs/`, `docs/`, `assets/`, `selfhosting/*.md`, `AGENTS.md`, `AGENTS/`, `.env.example`, `.gitignore`, and `.github/` files outside `workflows/` and `actions/` (funding, templates, CODEOWNERS) | Agent Harness only, plus lightweight planning/result jobs. Harness runs on every PR because its links reference all repository areas. |
| `BE/` code, migrations, module dependencies | Backend tests and Go security; Docker lifecycle; API and all-in-one readiness on amd64/arm64; gateway/manager builds and scans on both architectures; updater scan. Backend dependencies are conservatively shared across its Go binaries. |
| `BE/migrations/` SQL | Before applying SQL, Backend Tests compares PR additions with the latest fetched base and rejects duplicate versions in the PR head. Locally, fetch the base and run `node scripts/ci/migration-versions.mjs origin/main HEAD`. |
| `BE/cmd/machine-worker/`, `BE/internal/worker/integration_test.go` | Backend build, tests, Go security and Docker lifecycle. The lifecycle job exercises worker control against migrated PostgreSQL and the quota-capable Docker daemon. Worker image packaging is scheduled with operator installation. |
| Backend token/permission definitions | Also Frontend Checks: the UI PAT scope contract test reads both backend files. |
| Room domain files (`BE/internal/domain/task_room*`, `BE/internal/domain/room*`) and the Go turn fixture (`BE/testdata/room-turn/**`) | Also select the task-room browser spec, which runs the Go inbox, wake and turn-prompt code. Browser shards install the project Go toolchain when this spec or the full suite is selected. A fixture-only change skips production images and Docker lifecycle checks. |
| Sanitizer class allowlist (`BE/pkg/sanitize/editor_classes.go` and its `testdata/editor_html_contract.json`) | Also Frontend Checks: the UI sanitizer unit and browser tests read the shared contract. |
| `BE/**/*_test.go` | Backend tests and Go security. Docker lifecycle is also selected for its integration test file; no production image builds for test-only changes. |
| `BE/assistant-tools/` | Backend Tests. Frontend Checks reads the URL tool's script and schema in its activation test. Run the Python URL tool suite directly with `python3 -B -m unittest -v` from `BE/assistant-tools`. |
| `UI/` runtime, translations, assets and dependencies | Frontend type/unit/browser checks and npm audit; web and all-in-one readiness on both architectures. WEB fetches the release manifest from main at runtime, so a PR manifest edit does not select WEB. |
| `UI/tests/`, `UI/playwright*.ts` | Frontend checks and audit; no production container checks. |
| `WEB/` source (including Markdown content), assets and dependencies | Marketing type/build/SEO/responsive checks. WEB is not the UI application image. |
| `BE/scripts/install-codex-login.sh` | API and all-in-one readiness on amd64 and arm64. |
| Root `Dockerfile` | All-in-one readiness. |
| `UI/Dockerfile`, `UI/Caddyfile` | Web-image readiness. |
| `BE/Dockerfile*` | The corresponding API, gateway, manager or updater image. Docker lifecycle uses separate runtime images and is not selected for these Dockerfile-only edits. |
| `devmachine/{headless,egress,docker}/` | That image on both architectures, backend script tests and Docker lifecycle. `headless` is the single machine image (developer terminal and every agent run); `docker` is the per-machine Docker daemon. |
| Shared start helper and service entrypoint (`devmachine/common/start-common.sh`, `kuayle-service-entrypoint`) | Headless and egress images; backend tests and Docker lifecycle. |
| Other `devmachine/common/` inputs (agent runner, machine exec wrapper and CLI installer, CLI flag check, Docker CLI and plugin builds, live inbox hook and Claude managed settings, `kuayle-screenshot`, terminal and shell scripts, npm security patch/cache tests, skills) | Headless image; backend tests and Docker lifecycle. |
| Any other `devmachine/` input | Every runtime image (headless, egress and docker). |
| `devmachine/security/` | Backend and Docker lifecycle checks for host policy; no independent image build. |
| `CLI/` (Rust CLI and SDK, installers, `deny.toml`) | CLI Checks on Linux and Windows (`fmt`, `clippy -D warnings` for source and release features, tests; installer tests on Linux) and CLI Security Scan (`cargo deny`: RustSec advisories, licenses, bans, sources). No image consumes the CLI. `CLI/README.md` follows the documentation rule. |
| `selfhosting/` scripts and configuration | Update-recovery and profile-preflight tests only; no image is built from these files. |
| `selfhosting/image_smoke_test.py` | Also all three application images' readiness, which runs this smoke test. |
| `.github/workflows/`, `.github/actions/`, CI helpers, shared root configuration and unmapped inputs | Broad verification. Workflow/helper edits exercise the routing tests and actionlint as well. |

**Architectures.** PR image jobs (Release Readiness and the dev-machine image
builds) run on amd64 only, unless the diff touches an input that can behave
differently per architecture: any `Dockerfile*`, `BE/go.mod`/`go.sum`,
`UI/package.json`/`package-lock.json`, `devmachine/` (except `devmachine/security/`),
`.trivyignore.yaml`, `.dockerignore` or `selfhosting/image_smoke_test.py`; those, and
broad-coverage changes, add arm64. The planner exposes this as `architectures`.
Automatic releases and pushes default to amd64. Manual `workflow_dispatch` runs
of Build & Push and Release Readiness accept `include_arm64: true` to select both
architectures. Application images use QEMU only for that opt-in multi-platform
build; dev-machine and readiness ARM64 jobs run natively on `ubuntu-24.04-arm`.

Mixed changes take the union. Unknown dev-machine shared files select all runtime
images. New paths must be classified by actual consumers before narrowing their
fallback. Docker context membership alone is not proof of a runtime dependency:
Go test files and README files do not enter the built application.

## Frontend browser coverage

Tests runs Svelte checking, unit tests and the dependency audit once, alongside
six Playwright jobs. Each shard uses two workers and splits by test so large
files such as `page-height.test.ts` can span runners. The **Frontend Checks** job
merges all six blob reports into the seven-day `ui-playwright-report` HTML
artifact, including traces from failed tests. Both **Frontend Checks** and
**Tests CI Result** require the fast job and every selected shard to pass.

On PRs, `frontendSpecs` in the impact summary lists filenames relative to
`UI/tests/e2e/`. The planner takes the union across the complete PR diff.

| Changed UI input | Selected specs |
| --- | --- |
| An individual top-level `*.test.ts` e2e spec with a simple lowercase name | The changed spec |
| Workspace settings leaf page for backups, forges, import, lessons, MCP, push, Slack, Telegram, templates, tokens, voice or webhooks | The dedicated specs and `page-height.test.ts`. Tokens also runs `mcp-settings.test.ts`. |
| Workspace insights page | `insights.test.ts` and `page-height.test.ts` |
| Slack integration callback page | `slack-settings.test.ts` |
| Any other frontend input, missing selected spec, backend contract consumed by UI, or broad CI change | Full browser suite |

The full-suite fallback includes layouts, app shell, components, API clients,
test helpers, Playwright configuration, dependencies and lockfiles. When adding
a mapping, check every spec that visits the route, including cross-page tests.
Main pushes always run the full suite. A PR with `release-integration` in its
head or base branch also runs it. Pushes to those integration branches, nightly
Tests at 02:17 UTC and manual Tests runs select the full frontend suite alone.

Frontend jobs restore npm's download cache by lockfile and installed modules
by exact dependency inputs, Node version and runner platform. Browser jobs
share the Chromium download cache by installed Playwright version and platform.
Each browser runner installs the OS libraries it needs even on a cache hit.

## One verification owner per PR image

- [Release Readiness](../../.github/workflows/release-readiness.yml) owns application
  image builds, packaged-runtime/proxy smoke tests, vulnerability/secret scans,
  and source/image evidence on the planned native architectures. The duplicate PR
  `Build Images` and `Container Security Scan` jobs are intentionally skipped.
- [Build & Push](../../.github/workflows/build.yml) owns selected dev-machine image
  builds and HIGH/CRITICAL scans on the planned architectures, including the
  machine image's smoke test. The shared steps live in the
  [dev-machine-image action](../../.github/actions/dev-machine-image/action.yml).
  [Security Scan](../../.github/workflows/security.yml) retains the updater image;
  the duplicate PR scans of the dev-machine images are omitted there.
- PR Go race tests run in [Tests](../../.github/workflows/test.yml) with database
  coverage. Tests owns the frontend npm audit on PRs and pushes to main, alongside
  type and unit checks. Security Scan runs govulncheck, vet and Go build on PRs.
  Its frontend job builds on main pushes and both audits and builds on tags and
  its own schedule.
- The frontend npm audit runs [npm-audit.mjs](npm-audit.mjs) (not bare
  `npm audit`): it fails on every high or critical advisory except the entries in
  [UI/npm-audit-allowlist.json](../../UI/npm-audit-allowlist.json) (id, package,
  reason, `review_by`). It also fails when an allowlisted advisory is no longer
  reported or its `review_by` date has passed, so exceptions are removed or
  re-reviewed. Only add an advisory with no available fix that is outside the
  shipped app; its tests are in [npm-audit.test.mjs](npm-audit.test.mjs).
- Docker lifecycle uses [Buildx Bake](runtime-integration.hcl) to load the
  headless and egress amd64 images from the checked-out Compose definitions on the quota-capable
  runner. It reads the native image builds' cache scopes and uses the same UTC
  security refresh date. The job allows 90 minutes for cold builds and keeps
  the Go lifecycle test's five-minute timeout.

Pushes to main, security tag/schedule runs and releases keep their existing
full job/image coverage. On a release, `release-source` commits the version bump
and refreshed agent CLIs; `release-context` validates the tag and selects the
source and architecture set; the `build` application-image matrix (all-in-one,
API and web in parallel) and the unbounded `dev-machine-publish` matrix then both
start from that commit in parallel. Application images push only `:<tag>`.
`promote-latest` waits for every application-image leg and
`dev-machine-publish` to succeed, rechecks the current latest release, and copies
the exact `:<tag>` index to `:latest` after verifying the digest is unchanged.
Automatic releases are amd64-only, so `dev-machine-publish` runs the amd64
native build, smoke tests and scan for every
image once, then pushes that scanned image as `kuayle-<service>:<tag>-amd64`;
`dev-machine-manifests` waits for `build` and combines the built architectures
into `:<tag>` and, when the release is still current, `:latest`. With
`include_arm64: true`, the same flow also runs the native arm64 jobs and produces
a two-architecture manifest. Each planner dev image's `package` is that GHCR
repository and must stay `kuayle-` plus its self-hosting Compose service name,
which the release updater pulls (a workflow test checks it). Release
publishing/version updates remain release-only; both `release-source` and image
publishing require change detection to succeed. The new self-hosting and
CI-validation jobs also run with full Tests coverage on main. PR execution uses
read-only contents permission, no persisted checkout credentials, and no
`pull_request_target` or secrets handoff. Only the release jobs
(`release-source`, `build`, `promote-latest`, `dev-machine-publish`,
`dev-machine-manifests`) retain write permissions; `release-context` is
read-only. Release and manual dispatch runs use a per-tag workflow queue, with
additional per-job queues for `release-source`, builds, dev publishes and latest
writers. GitHub keeps one running and one pending job per queue, so a third
overlapping release can cancel the pending one; re-run that workflow. Latest
writers serialize per image across tags and recheck the current release, so an
older tag cannot overwrite a newer `:latest`. If overlapping release bumps
finish out of order, main's UI version can move backwards even though the images
are tagged correctly; avoid overlapping backports or re-run the newer release.
PR runs cancel superseded work. The application-image, readiness and
dev-machine scan matrices have no workflow-level fan-out cap; GitHub queues any
jobs beyond the account's runner concurrency.

## Manual release rebuilds and ARM64 images

Automatic `release.published` runs publish amd64-only application images and
Dev Machines images. To publish both architectures for an existing release, run
Build & Push manually from `main`:

```sh
gh workflow run build.yml --ref main \
  -f release_tag=v0.2.32 \
  -f include_arm64=true
```

`release_tag` must be an existing, published, non-draft server release tag.
The dispatch must run from `main`; that check is an accident guard, not a
security boundary, because anyone with write access can change the workflow.
Use a protected GitHub environment for the release jobs if a stronger boundary
is required.
`include_arm64` defaults to `false`; with `true`, application images are built
for `linux/amd64,linux/arm64` (QEMU is installed only for that step) and
Dev Machines images add the native arm64 jobs. The run locates the release's
`bump(version): <tag>` commit on `main` and builds that source, the same source
the automatic release used. It does **not** run `release-source`: no new version
bump, release-manifest rewrite or agent CLI refresh is committed. The selected
commit already contains those release-time changes.

Manual republishing is tag-safe but mutable:

- `:<tag>` is overwritten with the newly built digests. The `:<tag>-amd64` and,
  when selected, `:<tag>-arm64` Dev Machines tags are overwritten too. Builds
  pull current base images, so the result is not bit-for-bit identical to the
  original run even for the same source commit.
- `:latest` is updated only when `release_tag` is the repository's current latest
  published release; `promote-latest` and `dev-machine-manifests` recheck that
  immediately before promoting. Republishing an older release leaves `:latest`
  alone. Manual runs from any ref other than `main` fail before publishing.
- A manual run with `include_arm64=false` republishes amd64 only and replaces the
  tag manifest with a single-architecture amd64 image, even if that tag
  previously had arm64. Set `include_arm64=true` to keep or add ARM64.
- Releases predating the `bump(version): <tag>` convention, whose bump commit is
  no longer on `main`, or whose release-source found nothing to change (and so
  created no bump commit) cannot be rebuilt; the workflow fails before
  publishing. A partial matrix failure can still leave some per-architecture tags
  updated; inspect the workflow result and registry digests before deploying.
- The selected bump commit already carries the release's agent CLI pins and
  generated release files. There is no new release-source commit, so use a new
  release when those need refreshing.

AMD64-only releases are not directly runnable on ARM64 hosts: pulling the
all-in-one, API and web images fails with no matching manifest, and the updater
falls back to building missing Dev Machines images locally when it can. Run the
manual workflow with `include_arm64=true` before deploying that tag on ARM64.

## Result gates and branch protection

Each workflow ends in an `always()` result job. [check-results.mjs](check-results.mjs)
requires successful detection, successful execution of every selected job, and
no failed/cancelled dependency. An unexpected skip or missing selected job fails;
an intentional omission is permitted. The full job catalog must match the gate's
dependencies; unknown jobs cannot silently skip. Workflow contract tests also
check catalog/needs completeness and planner selectors. Existing fixed job names remain visible
as skipped when not selected; matrix entries appear for selected images and browser shards.
A manual release dispatch keeps `release-source` in the catalog but omits it from
the required jobs, because that run deliberately builds an existing tag.

Main's ruleset ("main: up-to-date and green", KUA-194) requires the four stable
contexts **Tests CI Result**, **Security CI Result**, **Build CI Result**, and
**Readiness CI Result**, never dynamic matrix entries, on a branch that is up to
date with main; it also blocks deletion and force-pushes. Only repository admins
and deploy keys bypass it. The release workflow's version-bump commit is pushed
straight to main, so `release-source` checks out with the write deploy key in the
`RELEASE_BUMP_DEPLOY_KEY` secret; without that secret the push is refused.
Do not introduce workflow-level path filters that leave required checks pending.
See GitHub's [workflow syntax](https://docs.github.com/en/actions/reference/workflows-and-actions/workflow-syntax)
for job conditions, diff limits and skipped workflow behavior.

## Maintain and verify

Run from the root with Node 22, the repository's Go toolchain, jq and Docker
Buildx. The runtime image contract uses `docker buildx bake --print`, which
can resolve the targets without a Docker daemon.

```sh
node --test scripts/ci/*.test.mjs
go run github.com/rhysd/actionlint/cmd/actionlint@v1.7.12 -shellcheck= -pyflakes=
node AGENTS/TOOLS/check-harness.mjs
git diff --check
```

The Node tests create disposable Git histories without changing git identity and
cover docs/harness, BE/UI/WEB, dependencies, shared inputs, workflows, mixed edits,
renames/deletions, earlier commits, base advancement, >300 files, CLI output,
unreachable comparison SHAs, cross-package scope contracts, failed gates, the
amd64 default, the `include_arm64` opt-in, the automatic/manual release result
gates and the mocked release-context scenarios (main guard, draft/missing tags,
bot-authored bump commit, version mismatch and invalid metadata tags).
Workflow contract tests inspect our simple job-block/inline-needs conventions;
actionlint supplies full YAML/expression validation.
Actionlint validates workflow syntax/expressions; it does not run shell or Python
linters. Existing self-hosting tests run via `bash selfhosting/update_test.sh` and
`bash selfhosting/profile_preflight_test.sh` (Docker Compose and jq required).

To inspect a local plan, set `GITHUB_EVENT_NAME=pull_request`, `PR_BASE_SHA` and
`PR_HEAD_SHA` to full commit SHAs and run `node scripts/ci/impact.mjs`. With no
GitHub output variables it only prints JSON. In CI it additionally appends the
plan to `GITHUB_OUTPUT` and the selection to `GITHUB_STEP_SUMMARY`. It needs git,
Node and the complete history; no API token or third-party package is required.
The gate reads `NEEDS_JSON` and a workflow argument (`tests`, `security`, `build`,
`readiness`), printing success or exiting nonzero with failing job names.

For a new shared input, image, job or Docker COPY dependency, update the planner,
its scenario tests and this map together. Inspect the actual PR plans and job
results on the final commit; distinguish intentionally omitted jobs from verified
coverage. A routing change itself selects broad checks so it cannot validate only
its cheapest scenario. Compare heavyweight execution counts separately from the
small planning/gate overhead; scenario estimates are not observed wall-clock wins.

## CLI releases

[CLI Release](../../.github/workflows/cli-release.yml) is separate from the server
release. Pushing a `cli-vX.Y.Z` tag that matches `CLI/Cargo.toml` builds, tests and
packages the CLI for `x86_64`/`aarch64` Linux (musl), `aarch64` macOS and `x86_64`
Windows; the publish job writes `checksums.txt`, re-verifies it with
`sha256sum -c`, runs the installer tests and creates a release marked not
"latest". Running it manually is a dry run that uploads the same files as an
artifact. A `cli-v*` release event selects no jobs in the planner and
`release-source` skips it, so it never bumps the server version or publishes
images. Installers and `kuayle self-update` download only from this repository
and fail closed on a missing or mismatched checksum.

## Release agent CLI refresh

On `release.published`, Build & Push runs `node scripts/ci/upgrade-agent-clis.mjs`
before its existing release commit and image publishing. Node 22 and network
access to npm and GitHub are required; `GH_TOKEN` authenticates only GitHub
metadata requests. The helper picks, for Claude Code, OpenCode (`@opencode/cli`;
`opencode-ai` keeps only the 1.x line), Codex, Pi
(`@earendil-works/pi-coding-agent`, the only scope with its CVE fixes) and Qwen
Code (npm) and for
Crush, Goose and Kimi (GitHub releases), the newest stable
version published at least `DEV_MACHINE_AGENT_CLI_MIN_AGE_HOURS` ago (default 48,
range 0-720, the same setting and default as the runtime refresh), so a
compromised release has time to be withdrawn before it reaches published images.
It updates the shared installer, the Crush pin in `devmachine/headless/Dockerfile`
(every other CLI is pinned in `devmachine/common/install-agent-clis.sh`), and Goose/Kimi
SHA-256 pins for amd64 and arm64 from the chosen release's asset metadata. The
machine image then runs `devmachine/common/check-agent-cli-flags.sh` while building, so a
new version whose help no longer lists a flag or value Kuayle passes it fails
the build before it is published.
Missing assets/digests, invalid versions, HTTP failures or unexpected pin layouts
stop the refresh before any files are written. Run it only when an update is
intended: it writes two tracked runtime files, prints the resolved versions as
JSON on stdout and one line per CLI on stderr saying what it chose and why.

Selection rules:

- npm: the full package document. Candidates are stable `X.Y.Z` versions that
  are not deprecated, not above the `latest` dist-tag (other dist-tags are
  pre-release lines) and whose `time` entry is old enough.
- GitHub: the first 100 entries of the releases list. Drafts, prereleases and
  tags that are not `X.Y.Z` or `vX.Y.Z` are skipped; `published_at` must be old
  enough. A list without any stable release fails the refresh.
- A pin is never lowered. If no newer version is old enough, the pin and its
  checksums stay as they are and the output says so, naming the newer version
  that is still inside the waiting period.
- Setting the variable to 0 for the release step turns the waiting period off;
  an invalid value fails the refresh. The workflow does not set it, so releases
  use 48 hours.

npm CLIs are installed by pinned version; the installer does not yet verify
their tarball integrity hashes (Goose and Kimi archives are checksum-verified).

The existing release commit persists these pins on main. Release dev-machine
builds wait for publishing and check out that exact refreshed commit, so their
native architecture builds/scans validate the updated CLIs. PR builds retain the
PR SHA and run despite the intentionally skipped release job. No result gates
or image selections are removed; workflow/helper edits select broad verification.
This refresh follows the existing main-based release workflow and does not move
the published release tag or change running machines. Tests use isolated fixtures
and mocked metadata (`node --test scripts/ci/upgrade-agent-clis.test.mjs`); they
require no network and cover success, repeated runs, the minimum age, skipped
prereleases, kept pins and failure without edits.

Upstream contracts: [npm registry metadata](https://github.com/npm/registry/blob/main/docs/responses/package-metadata.md)
and [GitHub release assets](https://docs.github.com/en/rest/releases/releases).
