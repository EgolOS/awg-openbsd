# AmneziaWG for OpenBSD v0.6.2

**A hardening and fix release on the `v0.6.1` tree.** The OpenBSD 8.0 amd64
target, the `awg(4)` driver, the patched `ifconfig(8)`, `awgctl`, the three Go
tools and the installer are carried forward. This release hardens the driver's
AIP lookup and index freelist, makes `SIOCSAWG` commit atomically, completes the
Go `awg-quick` route monitor and exclusive DNS backup, tightens generator and
installer validation, adds `awg-setup --version`, and brings the operator
documentation and known-issues status up to this tree.

## What changed

- **Driver AIP lookup and index freelist hardening.** `awg_aip_lookup()` takes
  `sc_aip_lock` read and enters an SMR read section across the `a_peer`
  dereference; the five call sites pass the softc and address-specific art
  tree. `awg_index_set()` pops and hashes under `sc_index_mtx`, and
  `awg_index_drop()` is a no-op when the index is absent instead of
  dereferencing a freed entry. The staged `peer_io` is heap-allocated. The
  local divergence from the stock 8.0 tree is recorded in
  [`UPSTREAM-TRACKING.md`](UPSTREAM-TRACKING.md).
- **Effective timing margins are validated.** Kernel `awg_ioctl_check()`
  validates the post-clamp effective values, not only the requested ranges:
  the rekey/reject margin boundary and stored-sequence values are enforced, and
  the native timing matrix covers both directions, merge boundaries and
  explicit rejection.
- **Hostname endpoints and atomic `SIOCSAWG`.** `awgctl` resolves a hostname
  endpoint before `unveil` (so `/etc/hosts` and resolver reads are permitted),
  and applies private key / listen port updates through the two-phase atomic
  ioctl path: a busy port returns exit 3 and leaves the previous key and port
  intact. `awgctl up` accepts versionless 3.1 configurations by inferring
  `Version = 3.1` from the 3.1 parameters, while an explicit
  `Version = legacy` with 3.1 keys is still refused (KI-15). The man page and
  CLI contract tests cover both cases.
- **`awg-quick` route monitor and exclusive DNS backup.** The Go port now
  starts the detached `__route-monitor` child that writes
  `/var/run/awg-quick-monitor.<iface>.pid`, reads `route -n monitor`, and
  re-installs an endpoint-direct host route when the route table moves; `down`
  validates the pid through `ps` and stops it with `SIGTERM`. Both the Go port
  and the Python parity oracle match the whole multi-line `route(8)` record
  (the `RTM_*` header plus the sockaddrs destination line), since OpenBSD prints
  them on separate lines. The DNS resolver backup is created with `O_EXCL`
  through the facade, so a backup cannot be overwritten even between the §7
  preflight and write (E-02, E-04, E-08).
- **`awg-quick` review fixes.** Non-root invocations retry a permission refusal
  through `doas(1)`; `down` removes hostname endpoint routes; endpoint-direct
  routes are planned against the union of all `AllowedIPs`; IPv6 addresses and
  prefixes are canonicalised; host probes gain a bounded timeout; and the
  command-line path keeps the oracle's refusals and trace shape.
- **Generator safety and output.** `awg-config-gen` refuses unsafe names,
  output paths and overwrites, duplicate peers, invalid profiles and
  inconsistent check fields, preserves peer options, and validates tunnel
  families. The manifest JSON emits alphabetically sorted keys with
  Python-compatible ASCII escaping. A single resolver is still intentionally
  written twice on the client `DNS` line for the AmneziaWG importer's regex;
  this is documented in [`AWG-CONFIG-GEN.md`](AWG-CONFIG-GEN.md) and pinned by
  tests (KI-17). `--path-mtu` now defaults to 1480 (3.1-full derives 1280),
  dual-stack MTU warnings are explicit, and the PF MSS clamp is derived as
  `MTU − 60` for dual-stack (IPv4-only stays `MTU − 40`). Android Private DNS
  (DoT, TCP 853) works by default; `--block-dot` restores the strict
  `{ 53, 853 }` block. `--nat6` requires a global IPv6 address and emits the
  explicit `nat-to` rule only when passed.
- **`awg-setup` and installer.** `awg-setup` gains `--version` with the same
  exit-0 banner convention as the other Go tools, and its state writes use the
  lock, durable-publish and interrupted-publish protections (exit 15/16) with
  staging cleanup and previous-state preservation. `install.sh` preserves
  user configs on `--uninstall` (and removes them only with
  `--purge-configs`), refuses trust-before-write/symlink violations, generates
  a real unified `sys/conf/files` diff, and prints a rollback banner that names
  whether the stock `GENERIC.MP` baseline or a prior `AWG.MP` generation was
  restored (KI-05).
- **Documentation and public tree.** [`KNOWN-ISSUES.md`](KNOWN-ISSUES.md)
  records the current status of every finding, including the fixed residuals
  (KI-05, KI-07, KI-15, KI-17, E-02, E-04, E-08, `awg-setup --version` and the
  manifest key order). [`DEPLOY-vps.md`](DEPLOY-vps.md) §5 now carries the
  resolver `:53` pass and the ordering rule above per-peer `block quick`
  rules (KI-07). The exported public tree also ships the three curated public
  Go test files and a fail-closed public CI workflow; the release manifest
  verifies every exported file.

## What was verified

| Claim | Evidence |
|---|---|
| Development gates | `make check` rc=0 on the candidate tree (`repository checks: OK`), including gofmt, vet, Go tests, generator golden, export golden, matrix, citations, manifest and repository checks |
| Exported public tree gates | `sh -n` on the shell gates; `sh generate-patch.sh --check`; `make go-build` builds openbsd/amd64; `make check` rc=0; `MANIFEST.sha256` verifies; relative links resolve |
| Native OpenBSD 8.0 VM | Disposable OpenBSD 8.0 amd64 VM, clean snapshot: full `install.sh --all` including KARL relink objects (2,486 objects, 677 MB); boot `AWG.MP#0` with boot-time `reorder_kernel` relink; native timing matrix (Y-16), hostname/atomic `awgctl` tests (Y-17), versionless 3.1 `awgctl up` (KI-15), and route-monitor restore/cleanup (E-02) all pass; `--rollback` prints the stock banner and boots `GENERIC.MP#84`; all three `--version` flags exit 0 |
| Generator golden (91 invocations) and plan parity | Generator golden reproduces 91 invocations; the Go/Python route-monitor record matching agrees |

## What this release does not claim

- Nothing here claims throughput, soak, roaming, a multi-client matrix or a
  native test-suite run on OpenBSD; the limits in
  [`KNOWN-ISSUES.md`](KNOWN-ISSUES.md) remain, and "not run" is not a pass.
- The full native install/rollback cycle above ran on a disposable VM with the
  relink directory staged on the object filesystem; a production VPS with a
  small `/usr` filesystem still needs the documented free-space budget.
- OpenBSD 9.0 is not supported or tested by this release.
- No upstream OpenBSD report is part of this release; the 8.0 driver
  divergence remains documented in [`UPSTREAM-TRACKING.md`](UPSTREAM-TRACKING.md).

## Acceptance pins

- **Tag:** `v0.6.2` → commit `944e930d6d567cef976ea12687d008aae9ed670e`, tree
  `1e05124490a372e58faa7c18e3d9f44d95ad3b46`.
- **Archive:** sha256
  `0bb4048e90db3f264f799880feedd1e98f0e257102577792eff13b96a900b005`
  (5 061 218 bytes), built from the tagged tree by
  `tools/create-release-archive.sh`; every staged tool reports
  `ELF 64-bit LSB executable, x86-64, version 1 (OpenBSD)`.
- **Manifest:** `MANIFEST.sha256` inside it lists 100 files (the 97 source rows
  at the tag plus the three `build/` binaries).
- **Recorded in:** [`RELEASE-PINS.md`](RELEASE-PINS.md), by the commit after the
  tag — the archive is built from the tagged tree, so the row cannot be inside
  the archive it describes.

## Install

```sh
git clone --branch v0.6.2 https://github.com/EgolOS/awg-openbsd
cd awg-openbsd
sha256sum -c MANIFEST.sha256
make go-build            # cross-builds openbsd/amd64 on any host with Go
doas sh install.sh --check
doas sh install.sh --all
```
