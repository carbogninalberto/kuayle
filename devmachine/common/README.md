# npm security backports in development images

`install-agent-clis.sh` is the single pin list for the seven interactive agent
CLIs. It maps Docker's `amd64` and `arm64` values to the release archive names,
checks each release SHA-256 before extraction, installs binaries into
`/usr/local/bin`, and runs every CLI's version check. The single machine image
(`devmachine/headless`) runs it; Crush, the eighth CLI, is built and pinned in
that image's Dockerfile.

`check-agent-cli-flags.sh` holds the flags and fixed values Kuayle passes each
built-in CLI and fails when a CLI's help no longer lists one. The machine image
runs it while building, and its smoke test runs it again. `TestAgentCLIFlagContractMatchesTheAdapters` keeps its list equal to the
adapters in `BE/internal/agent/providers.go`.

`patch-npm-security.cjs` replaces pinned dependencies bundled by npm. Run it after
installing npm and the agent providers. npm 12.2.3 still expects tar 7's Node
streams. The script adapts npm, pacote, node-gyp and libnpmdiff to tar 8's byte
inputs and web streams, then packs and installs a local executable offline.
Review those callers whenever npm changes. Remove the adapter when npm ships
tar 8 support. Optional directory arguments locate and patch additional
`http-cache-semantics` copies in other installation trees.

Upstream `http-cache-semantics@4.3.0` still contains
[CVE-2026-93748](https://github.com/advisories/GHSA-ch52-4w7c-c8xp).
The local backport prevents `max-stale` from reusing responses prohibited by
`no-cache`, `no-store`, shared `private`, shared `proxy-revalidate`, or shared
`Set-Cookie` without an explicit cache opt-in. It returns the normal revalidation
result before either stale-serving path. Ordinary expiration and explicit
`public`/`immutable` opt-ins retain their existing behavior. The guard also
applies to policies restored from serialized cache entries.

The upstream [security report](https://github.com/kornelski/http-cache-semantics/issues/56)
provides the rationale. The package manifest retains the actual upstream version;
the source patch is explicit, and no scanner suppressions are added.

Every patched copy runs `test-http-cache-semantics.cjs` during the image build.
The patch fails closed if its expected source anchor changes. When changing the
pins, review the source and dependency compatibility, build the machine image,
run its version checks, and scan at HIGH/CRITICAL severity. Remove
the local guard only after an upstream fix passes the negative and positive cache
regressions; updating the package version alone is insufficient.

## Keeping OS package layers fresh

Build and security workflows pull their base images and pass a UTC-day
`SECURITY_REFRESH` build argument. Dockerfiles declare it immediately before OS
package updates, so changing the day refreshes those cached package layers while
retaining unrelated build caches. Local builds can request the same refresh with
`--pull --build-arg SECURITY_REFRESH=$(date -u +%F)`. Version and checksum pins
remain explicit: dependency updates must still pass runtime smoke checks and the
HIGH/CRITICAL vulnerability and secret scan gates.

Development images build on native amd64 and ARM64 GitHub runners. This avoids
QEMU-only installer failures while running version checks, the machine image
smoke test and HIGH/CRITICAL vulnerability and secret scans on both supported architectures.
