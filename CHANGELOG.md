# Changelog

Notable changes to `awg(4)` and its tooling. Format follows
[Keep a Changelog](https://keepachangelog.com/); the project does not use
semantic versioning in a strict sense — a tag marks a tree that was built and
tested as a unit.

Findings are numbered (`AWG-0xx`) and tracked with state and regression test in
[`docs/SECURITY-AUDIT.md`](docs/SECURITY-AUDIT.md).

## [v0.6.5] — 2026-12-31

Fix release on the `v0.6.4` tree. Release notes are in
[`docs/RELEASE-NOTES-v0.6.5.md`](docs/RELEASE-NOTES-v0.6.5.md).

- **Kernel ring-full tag publication and handshake admission lock
  (`src/if_awg.c`, `awg-openbsd.patch`).** Ring-full RX/TX drops publish
  `t_drop` then `t_done` under the serial queue mutex (`serial->q_mtx`), so a
  concurrent deliver can never see `t_done` with a stale `t_drop` and no tag
  store lands after dequeue and free (closing a use-after-free write); the
  cookie-less handshake token bucket is serialised by `sc_hs_mtx` because the
  handshake taskqueue runs two MPSAFE threads. Ring-gate drop counting is
  unchanged.
- **`awg-setup` root generator trust (`cmd/awg-setup/generator.go`).** Root
  verifies `AWG_CONFIG_GEN` and each fallback candidate through a full trust
  walk (absolute cleaned path, Lstat per component, root-owned non-writable
  directories, `O_NOFOLLOW`/fstat on the file and a `SameFile` re-check before
  start, verified descriptor held until then); an untrusted explicit override
  is refused instead of falling through, and an unverified generator is never
  executed as root.
- **Installer fail-closed Go pins and environment hardening (`install.sh`).**
  Root installs require all three `build/` Go binaries to be pinned in
  `MANIFEST.sha256` and hash-match; a missing manifest, a missing or partial
  pin, or a mismatch stops the run before the first write (explicit root-only
  `--allow-unpinned-tools` for a source checkout built with `make go-build`,
  never read from the environment). `AWG_BUILD_USER` is ignored in favour of
  `--build-user NAME` (an existing, valid, non-root account); `AWG_FSYNC_HELPER`
  is ignored, the helper is fixed at `$INSTALL_DB/awg-fsync`, and a pre-existing
  helper is used only when it is a regular root-owned file that is not a symlink
  and not group/other-writable.
- **`awg-config-gen` manifest decoding, MTU/endpoint checks and timing rules
  (`internal/configgen/`).** Manifest JSON is decoded through the typed
  decoder with path-specific refusals (including `mtu`, `mtu.tunnel`, `endpoint`,
  `server` and peer fields) and exit 1 instead of a panic; a manifest
  `mtu.tunnel` is bounded to `576..9000` in both the explicit and the derived
  branch with `MaxMSS`, cost and derivation kept consistent with it; dead peer
  endpoint rendering (which split on the first colon and would have mangled an
  IPv6 endpoint) is removed; `check` applies the kernel timing rules.
- **Timing validation in `awgctl`, `awgconf` and `awg-config-gen`
  (`sbin/awgctl/awgctl.c`, `internal/awgconf/validate.go`,
  `internal/configgen/`).** All three mirror the kernel's three rules — a range
  with low end 0 and a non-zero high end is refused, the effective reject low
  end must exceed keepalive + rekey, and the effective rekey high must be below
  the reject high — with the kernel defaults (reject 180, rekey 120, keepalive
  10, rekey timeout 5) for an absent or 0-0 field.
- **Public gates, archive verification and tests.** The public `Makefile` adds
  `check-manifest-coverage` (POSIX `mktemp` files; works in a linked git
  worktree, NOTICE in a plain export dir); public CI runs `make go-build` before
  `make check`; `tools/verify-release-archive.sh` selects `sha256sum` or
  `sha256` portably; curated public Go tests ship in `cmd/awg-setup/public_test.go`
  and `internal/*/public_test.go` (four files), with new public-review tests for
  manifest hardening, generator trust and timing rules; installer pin and
  environment trust is covered by the development-only `tests/install` suite.
- **Docs corrections.** `PROVENANCE.md` patch-header table and README/`install.sh`
  line references; `SECURITY.md` and `docs/SECURITY-AUDIT.md` manual checks, the
  register tally (fixed 33 / accepted 5 / rejected 2 of 40) and the publish-scan
  scope note; `docs/INSTALL.md` MTU values for both path-MTU cases and the new
  installer flag/environment rules; `docs/MAINTENANCE.md` public-vs-development
  gates; `v0.6.4` errata.
- **Public history reset.** The public repository history was reset at this tag
  to a single new root commit; earlier tags `v0.6.1`–`v0.6.4` and their GitHub
  releases were removed, and the older notes and pin rows are kept as history.

## [v0.6.4] — 2026-12-31

Fix release on the `v0.6.3` tree. Release notes are in
[`docs/RELEASE-NOTES-v0.6.4.md`](docs/RELEASE-NOTES-v0.6.4.md).

- **Ring-full peer wedge and drop accounting (`src/if_awg.c`).** A packet
  dropped because the shared RX/TX ring is full is marked `t_done` + `t_drop`
  and schedules the peer's deliver task, so the serial queue keeps draining
  instead of wedging the peer until reset. Ring-gate drops are counted once at
  the enqueue site (RX `ifc_iqdrops`, TX `ifc_oqdrops`); `awg_deliver_in/out`
  no longer count them again as `ifc_ierrors`/`ifc_oerrors`.
  `docs/ARCHITECTURE.md` updated.
- **Timing-range validation (`src/if_awg.c`).** `awg_ioctl_check` refuses a
  zero-low/non-zero-high range and compares the effective high ends
  (`rekey_hi < reject_hi`); the old low-end check let a rekey draw land at or
  past the reject threshold.
- **`awg-quick`.** `Table = off` plans no endpoint route lookup, host routes
  or route monitor and `down` removes none; a rolled-back run exits `6`
  instead of the refused step's `5`.
- **`awg-config-gen`.** MTU bounded to `576..9000`, negative
  `--trailer-budget` refused, manifest peer fields (canonical public key,
  address/allowed_ip prefixes) validated and shell-quoted when rendered, an
  existing `--output` directory keeps its mode, `--seed` help text warns it is
  visible in `ps`, and the example uses `RandomTrailers = on`.
- **`awg-setup` and `install.sh`.** Root honours `AWG_CONFIG_GEN` only for a
  root-owned non-group/other-writable regular file; `verify_go_tools` applies
  `tree_trust` to the artefact directory.
- **Docs and identity scrub.** `SECURITY.md` regression-test claim aligned
  with the register; shipped docs drop private host/provider/path and
  review-process references.

## [v0.6.3] — 2026-12-26

Hardening and fix release on the `v0.6.2.1` tree. Release notes are in
[`docs/RELEASE-NOTES-v0.6.3.md`](docs/RELEASE-NOTES-v0.6.3.md).

- **Installer root-execution hardening (H-03, E-09, E-10, E-12, E-13, E-17,
  E-18).** Root no longer executes a binary from a directory an untrusted
  account can write. `verify_go_tools()` applies the `tree_trust` rule (owner
  root or `$BUILD_USER`, not group/other-writable) to the artefact directory;
  an untrusted directory is probed only through `builder_run` as `_awgbuild`
  after an absolute-path traversal check, and the non-root `--go-tools` path
  probes directly as the caller. `builder_can_write()` and `check_plan()` use
  the same absolute-path traversal and owner+mode checks; `check_plan()` marks
  untrusted installed tools `(untrusted)` and skips them instead of executing
  them as root. `resolve_build_user` runs only as root, and `AWG_CHECK_PATH`
  reaches the `su -m` child. Install-sh-created `WORK` dirs are cleaned on
  every exit (the `--go-tools` path and `finish()`), and `WORK` honours
  `AWG_SRC_PARENT` (F-01), so `--check` and failed runs leave no work dirs.
- **Host-validated probe trust matrix.** The five probe cases (root-owned 755,
  root-owned 777, builder-owned 755, untrusted dir under a 0700 parent, and a
  third-party 0700 dir) were exercised on OpenBSD 8.0 as root, the non-root
  `--go-tools` path was exercised without `_awgbuild`, and the new
  root-optional H-08 regression test (`tests/install/probe-trust-root.sh`)
  passed with zero work-dir or log debris.
- **CI hardening (H-02, H-07).** The development workflow pins
  `actions/setup-go` to the release SHA with `go-version-file: go.mod` in
  every Go-running job, and a guard test refuses a mangled token expression or
  an unpinned setup-go step in `ci.yml`.
- **Fixture routes (E-01).** `awgctl-fixture-test.sh` scopes its route file to
  the per-run work dir instead of a fixed `/tmp` path.
- **Documentation fixes (N-03, N-04, E-19, F-05).** `SECURITY.md` names the
  real config path (`/etc/amnezia/amneziawg/*.conf`), stops calling accepted
  register rows open, documents the builder account's root-code-supplier role,
  and the register tally now matches the audited entries (AWG-020 is
  `accepted`; fixed 33 / accepted 5 / rejected 2). The 24 empty `.tmp.retire`
  files are removed and `.gitignore` ignores the pattern.
- **8.0 errata 036-043 review and custom-kernel `syspatch` hazard.** Added the
  `UPSTREAM-TRACKING.md` errata register (none of 036-043 touches the driver
  manifest or `src/` sources), the `RUNBOOK-security-updates.md` procedure for
  folding kernel errata into the source tree before building AWG.MP while
  handling userland errata separately, and KI-28 recording that `syspatch -l`
  can report kernel errata as installed on a custom-kernel host.

## [v0.6.2.1] — 2026-12-22

Patch release on the `v0.6.2` tree. Release notes are in
[`docs/RELEASE-NOTES-v0.6.2.1.md`](docs/RELEASE-NOTES-v0.6.2.1.md).

- **KI-25 opt-in public IPv4 endpoint detection.** `awg-setup --detect-public-ip`
  lets an empty endpoint answer fall back to one fixed HTTPS echo
  (`https://api4.ipify.org/`) only when the egress interface's single IPv4
  address is not globally routable. The request is IPv4-only, certificate
  verified, has a 2-second total limit, and never follows redirects, uses a
  proxy, retries or falls back; failure exits 2 before any write and points at
  `--endpoint`. The flag is never the default; explicit endpoints and local
  global addresses make no call. Go tests are in `cmd/awg-setup/public_ip_test.go`
  and `cmd/awg-setup/ki25_test.go`; the Python oracle mirrors the flag and
  usage.
- **Public export carries the new helper.** The export keeps `cmd/*/*.go`
  (tests stripped), so `cmd/awg-setup/public_ip.go` ships and `make go-build`
  rebuilds all three tools from the public tree; the patch release notes are
  included in the exported tree and manifest.

## [v0.6.2] — 2026-12-22

Hardening and fix release on the `v0.6.1` tree. Release notes are in
[`docs/RELEASE-NOTES-v0.6.2.md`](docs/RELEASE-NOTES-v0.6.2.md).

- **Driver and `awgctl` hardening.** `awg_aip_lookup()` takes `sc_aip_lock`
  read and an SMR read section across `a_peer`; the index freelist and hash
  insert are protected by `sc_index_mtx`, and a missing `awg_index_drop()` is a
  no-op. Effective rekey/reject timing margins are validated after clamping.
  `awgctl` resolves hostname endpoints before `unveil`, commits `SIOCSAWG`
  atomically (a busy port preserves the old key/port), and infers `Version =
  3.1` for versionless 3.1 configs while still refusing explicit
  `Version = legacy` with 3.1 keys.
- **Go `awg-quick` and generator review fixes.** The detached route monitor,
  multi-line `route -n monitor` record matching, exclusive DNS backup,
  `doas(1)` re-exec, hostname route teardown, endpoint-direct route union and
  IPv6 canonicalisation are implemented and pinned by tests. The generator
  refuses unsafe names/overwrites/duplicate peers, validates profiles and
  families, sorts manifest keys like the Python oracle, and documents the
  intentional single-resolver `DNS` duplication. `awg-setup --version` and the
  state publish/durability fixes ship; the installer rollback banner now names
  the restored kernel and `--uninstall` preserves configs unless
  `--purge-configs` is passed.
- **IPv6-safe MTU defaults.** `--path-mtu` now defaults to 1480 instead of 1280,
  so `3.1-full` derives tunnel MTU 1280 — the IPv6 minimum; below 1280 Android's
  `VpnService` refuses an IPv6 address with `Cannot set address` and IPv6 paths
  do not fit. A dual-stack tunnel whose MTU is still below 1280 (for example
  `--path-mtu 1280 --dual-stack` or `max`) now carries a warning pointing at
  `--path-mtu`/padding. Dual-stack PF snippets and `install.sh` clamp MSS to
  `MTU − 60` (IPv6 + TCP headers) instead of `MTU − 40`; IPv4-only stays at
  `MTU − 40`, and `install.sh` picks `− 60` when an `Address` line contains
  IPv6.
- **Android Private DNS (DoT) works out of the box.** The default per-peer PF
  block now blocks only port 53 to non-resolver addresses; port 853 stays open
  through the tunnel so a named Private DNS provider (DoT) works with the setting
  left on, while DNS still exits via the VPN. Pass `--block-dot` to restore the
  strict `{ 53, 853 }` block; the choice is recorded in the manifest as
  `block_dot` so `peer` preserves it. Port-53 resolver passes and ordering are
  unchanged; Android's *Automatic* Private DNS mode still needs a DoT listener
  on the tunnel resolver and is documented as such.

## [v0.6.1] — 2026-12-15

Fix release on the `v0.6.0` tree. The kernel, patched `ifconfig`, `awgctl` and
the installer transaction are unchanged; route setup, config generation, the
PF MSS derivation and the operator documentation are fixed.

- **`awg-quick` routes an IPv4 `/32` peer as a host route.** OpenBSD `route(8)`
  rejects `-net <addr>/32 -link -iface` with `route: netmask missing`; the tool
  now emits `route add -host <addr> -link -iface <iface>` and the mirrored
  delete. Other prefixes and the endpoint host route are unchanged; IPv6 `/128`
  keeps its existing form, which native `route(8)` accepts.
- **Client keepalive is a scalar.** `3.1-full` and `max` client files now carry
  `PersistentKeepalive = 25` (the lower bound of the profile range), because
  `awg-quick` and the official client refuse `25-35` in a client file. The 3.1
  server command list keeps `awgpka 25-35`, and a malformed `--keepalive` value
  is still refused.
- **Dual-stack peers are complete.** `server.conf` `[Peer] AllowedIPs` now
  carries both the v4 and v6 CIDR, and the manifest peer records `address6` and
  `allowed_ip6` (omitted for single-stack peers, so those manifests stay
  byte-identical). `peer` claims an existing peer's v6 address, preserves its
  v6 fields, and allocates the next free v6 address to the new peer instead of
  reusing `::2`.
- **NAT66 is explicit.** `awg-config-gen new` accepts `--nat6 <global-ipv6>`
  and emits `match out on egress inet6 ... nat-to <address>`. Without the flag
  no active inet6 `nat-to` rule is emitted, because OpenBSD resolves
  `(egress:0)` to the link-local address; the PF snippet explains the flag.
  `--nat6` refuses IPv4, IPv4-mapped, zoned, link-local, ULA, site-local,
  loopback, multicast and unspecified addresses, and a v6 tunnel subnet is
  required. Go and the Python parity oracle agree.
- **Per-family DNS protection.** In resolver mode the PF snippet emits the
  per-peer `{ 53, 853 }` block for every peer family, even when the resolver
  list has only one family's address (`--dns none` is unchanged).
- **The PF MSS clamp follows the tunnel MTU.** `install.sh` derives
  `max-mss = MTU - 40` from the smallest `MTU =` in
  `/etc/amnezia/amneziawg/*.conf` (3.1-full 1080 → 1040, 1200 → 1160) and
  recognises existing directional or numbered awg clamps instead of adding a
  second one. `PF_CONF_FILE` is honoured for reads and writes.
- **Documentation.** The generator guide calls the public `build/awg-config-gen`
  path (built by `make go-build`) and uses the installer path for the host
  binary; `INSTALL.md` and `DEPLOY-vps.md` show the derived MSS rule; KI-06 is
  closed; `docs/RELEASE-PINS.md` is exported so the release-pin references in
  the shipped docs resolve. Release notes for `v0.6.1` are in
  [`docs/RELEASE-NOTES-v0.6.1.md`](docs/RELEASE-NOTES-v0.6.1.md).

## [v0.6.0] — 2026-12-10

The three commands the target host runs — `awg-quick`, `awg-config-gen` and
`awg-setup` — are Go programs now, and `install.sh` installs those binaries. An
OpenBSD 8.0 host needs no Python to bring a tunnel up: the tools call no
interpreter, import no module and ship no `__pycache__`. The Python sources stay
in the tree as the parity oracle, not as the shipped path.

- **The port is measured against the oracle, not asserted.** `tests/parity/`
  runs the Go binary and the Python original side by side on 23 recorded cases
  (stdout, stderr, exit code and the argv the `ifconfig`/`route`/`sysctl` stand-ins
  saw, with one allowed normalisation: a trailing ` (go)` on the version banner),
  and `tests/parity/plan-cases/` does the same for six interface-detection
  plans. `internal/configgen/testdata/oracle-golden.json` replays 74 generator
  invocations field by field; the golden is produced by running the oracle, and
  regenerating it reproduces the file byte for byte.
- **`make check` runs `check-go`** (gofmt, vet, test). It prints
  `go: no toolchain (go not found) — skipping go-fmt and go-test` and exits 0
  where Go is absent, so `install.sh` stays usable on a target host; CI's
  `ubuntu-latest` ships Go, so the gate is real there. `go-build` and `go-repro`
  stay outside `make check`: they produce artefacts rather than judge the tree.
- **`install.sh` refuses a build it cannot run.** It dies naming the missing
  binaries when `build/` is empty, checks each binary is executable, and runs
  `--help` on the host that will run it — `--help` because it is the one probe all
  three commands accept, exit 0, with no TTY and no host access. `awg-setup` has
  no `--version`: the oracle has none either and exits 2 on it, and the port keeps
  that surface rather than inventing one.
- **The release archive cannot carry a binary that will not execute.**
  `tools/create-release-archive.sh` runs `file` on every staged tool and rejects a
  non-OpenBSD ELF, so a Linux build fails the archive instead of the operator's
  first `awg-quick up` — the pin comparison alone could not see this, because the
  manifest it checks against is generated from the same files.
- **`tools/publish-scan.py` knows about CGNAT.** Tailscale lives in
  `100.64.0.0/10`, which the RFC1918 rule never matched; a lab host reached over a
  tailnet was therefore outside the scan.
- **Parity fixtures are synthesised, never captured.** The six plan cases carry
  documentation ranges and invented MACs; a real capture is not pasted into the
  tree, and `docs/TESTING.md` states the rule with the reason.
- **`tools/check-citations.py` resolves a cited commit only when it is reachable
  from `HEAD`.** It used to accept any object present in the checkout, so a report
  citing a `go/*` branch passed on the machine that still had the branch and
  failed in CI and in every fresh clone. The registry in
  `docs/EXTERNAL-REFS.md` carries the commits whose branches were never published.

## [v0.5.1] — 2026-12-09

Documentation only: `install.sh`, `sbin/`, `src/`, `tools/` and the `Makefile`
are the `v0.5.0` bytes, and no measurement or caveat moves.

- **The front page describes this release instead of the previous one.** The
  `v0.5.0` tree said `install.sh --all` could not work (its own notes measure
  it returning 0), sent the reader to the `awg-maint/first-install` branch —
  deleted before publication — and pinned `7910662f` as the last commit touching
  `install.sh`, which it was not.
- **`docs/INSTALL.md`** is pinned to `v0.5.1`, states what this release
  measured and what it did not, and no longer routes §3.3 to a branch.
- **`docs/KNOWN-ISSUES.md`** drops the three-revision table to two and the
  wording "repaired in the candidate", because the repairs are in the tagged
  tree.
- **`make update-manifest` refuses to write** when a file on disk is untracked:
  it would have described a tree that omits a document the next commit adds,
  and the row count did not say so.

## [v0.5.0] — 2026-12-08

- **F-P3-3** — `sbin/awg-setup` detects the endpoint and the egress device when
  the operator presses Enter at either prompt (the egress interface's single
  globally routable IPv4 address, and the single interface the IPv4 default
  route leaves through), prints both values with their provenance, makes no
  network call, runs no new command, adds no flag, argument, exit code or state
  key, and leaves every accepted refusal at its old bytes and exit code.
- **F-P3-2** — an absent wizard state tree is answered as a first-device host by
  a decided contract, now pinned by tests rather than inferred from the stock
  shape.
- **F-P3-5** — the endpoint/egress prompt order on a stock host is decided and
  documented: the prompts stay, because a typed value must be validated before
  any probe and classification cannot precede the prompts without dropping that
  property.
- **KI-25** — narrowed to the NAT case and measured natively: a private or CGNAT
  egress refuses with exit 2 and names `--endpoint`; a public control address in
  the same boot is detected and declined with `n` (exit 1), nothing is written,
  and the codes match the unit contract.
- **KI-26, KI-27** — KI-26 records the prompt order; KI-27 records that a
  `!awg-quick up` line in a `hostname.if` file brings the tunnel up on the next
  free interface (`awg1` for `hostname.awg0`) because `awg-quick` never adopts
  an unmarked interface, that an existing `hostname.if` file also defeats an
  `/etc/rc.local` line for that interface, and which forms do work
  (`docs/INSTALL.md` §7.4).
- **Publish scan** — the ten fixture false positives are pinned by the sha1 of
  the exact matched text instead of by a blanket marker, so the detection rule
  is unchanged and a same-rule match of any other shape is still reported.
- **Licence and provenance** — `LICENSE` names the fork's own copyright ahead of
  the upstream lines, and `PROVENANCE.md` records, file and line by file and
  line, what the tree descends from and which upstream files the patch adds or
  modifies.
- **`awg-quick` rewritten, and one licence for the tree** — `sbin/awg-quick` is
  now an independent Python 3 program written from
  [`docs/AWG-QUICK-SPEC.md`](docs/AWG-QUICK-SPEC.md) and licensed ISC; the bash
  tool it replaces was a GPL-2.0 derivative of `amneziawg-tools`' `wg-quick`
  and shipped up to v0.4.0. The command line is unchanged apart from `help`
  (an unknown subcommand now, exit 1); the config grammar is
  stricter (unknown keys, duplicate scalars, empty values and wrong-section keys
  are now refusals) and behaviour is not preserved unchanged; the full list is in
  [the release notes](https://github.com/EgolOS/awg-openbsd/releases/tag/v0.5.0).
  Differences that can break an existing deployment: `DNS` search domains are
  refused (exit 3) instead of becoming `search` lines; an IPv6 `AllowedIPs`
  entry without an IPv6 `Address` is a refusal and `AWG_ALLOW_IPV6_BYPASS` no
  longer exists; a missing endpoint gateway is a refusal (5) instead of a
  blackhole route plus continue; an unmarked existing `awgN` is never adopted
  (a `!awg-quick` line in `hostname.if` therefore lands on `awg1`); `PreUp`
  runs before the interface exists; and with no `MTU` the value is derived from
  the first peer's underlay (floor 1280) rather than the maximum across peers.
  Cosmetic or low-risk: the `[#]` trace prints step descriptions instead of
  the argv; the DNS backup name is `.awg-quick-backup.` (not the retired
  `.wg-quick-backup.`); the marker is `awg-quick:` with the legacy `wg-quick:`
  honoured for `down`/`show`; the monitor prints no backgrounding line; and
  failure classes return distinct exit codes 1–7. The private key already
  travelled on `stdin` in rc2 and still does.
  `LICENSES/GPL-2.0.txt` no longer ships because no GPL code does, and
  `docs/LICENSING.md` states the single ISC licence that covers every file.
- **Release pin index** — `docs/RELEASE-PINS.md` indexes the pinned artifacts
  one row per tag; a published row is never rewritten.
- **Security reporting** — the dead maintainer mail address is gone from
  `SECURITY.md`; the private security advisory is the only security channel.
- **KI-01, KI-02, KI-03** — `install.sh --all` completes on OpenBSD 8.0: the
  compiler, object-directory and tracked-build-artifact defects that stopped
  `--all` at `v0.4.0` are repaired, and the whole privileged lifecycle is
  measured from the `v0.5.0-rc2` archive `d1318148…`, the archive the
  acceptance pins in `docs/RELEASE-NOTES-v0.5.0.md` name.

Native AmneziaWG for OpenBSD 8.0 amd64 — `awg(4)` kernel driver plus the
patched `ifconfig(8)`, `awgctl` and `awg-quick` — shipped as an experimental
release, not a production release. Verified on a two-VM
OpenBSD↔OpenBSD pair (kernel `AWG.MP#11`): legacy 2.0 handshake, dual-stack
ICMP and a 4 MiB bulk transfer with matching receiver byte count and sha256;
3.1 with `S3`/`S4` and a shared header-protection key, dual stack, 4 MiB in
each direction; recovery after a failed `up` puts the interface back to the
pre-run snapshot of the address list, the MTU and the link up/down flag
(`tools/tests/test_awgctl_r9_restore.py`). The evidence set (conformance
ledger and run logs) ships separately in the development repository;
`make check` passes on a Linux host.
Not verified: soak and leak measurement (R4-12), atomic peer-list
replacement (R4-05), client interoperability (`amneziawg-go`, Android,
Windows, Linux module), native suite portability (the OpenBSD laptop
`make check-tests` run did not complete), live `awgctl` ioctl behaviour beyond
the host fixtures, and a 1-vCPU performance baseline; the conformance ledger
marks 7 of its 10 feature rows VERIFIED, the rest NOT RUN. Full notes:
[docs/RELEASE-NOTES-v0.5.0.md](https://github.com/EgolOS/awg-openbsd/releases/tag/v0.5.0).

### Security

- `AWG-007` (cookie-less handshake flood): an interface with `DisableCookies`
  set now admits at most `AWG_HS_ADMIT_RATE` handshake datagrams per second
  (burst `AWG_HS_ADMIT_BURST`) before the X25519, counting the rest as input
  errors. Wire format unchanged; interfaces with cookies enabled are untouched.
  Rationale and measurements are in `docs/SECURITY-AUDIT.md` (AWG-007).

### Fixed

- `sbin/awg-setup` no longer offers, allocates or publishes a device on a host
  the installer reports as stock. After `install.sh --rollback` the managed
  state (`/var/db/awg-setup/first-device`) deliberately survives, and the add
  path used to trust it: the wizard answered exit 2 for an `--endpoint`/
  `--device` invocation and offered a device with no arguments, for a tunnel
  that host cannot serve. The add path now runs the same read-only installer
  classification as the no-state flow before anything is offered, answers
  exit 3 with the classification line(s) plus one line naming the state tree,
  and leaves the tree untouched — no prompt, lock, allocation or generator
  call (`tools/tests/test_awg_setup.py`, `StaleStateContract`). Installed and
  staged-pair hosts still add a device, and Phase 1 output for a host with no
  state is byte-identical.
- `sbin/awg-setup` reports the authenticated stock baseline again when KARL
  relinked the restored stock kernel at boot. After `install.sh --rollback` the
  next boot's `/usr/libexec/reorder_kernel` rewrites `/bsd` and
  `/var/db/kernel.SHA256`, so the live kernel matches the integrity DB while the
  manifest still names the artifact the installer restored; the planner used to
  refuse that shape as inconsistent state (exit 5). It now classifies it as
  stock (exit 3) only when the manifest records the authenticated stock pair
  with no AmneziaWG member, the on-disk image's own version record is stock,
  `/usr/include/net/if_awg.h` is absent and the live `/bsd` still equals the
  integrity DB entry. Every other shape keeps its exact refusal
  (`tools/tests/test_awg_setup.py`, `StockRelinkContract`).
- `install.sh --rollback` names the relink backup it cannot use: an empty
  `relink_backup_path` now prints `… but the manifest names no relink_backup_path —`
  instead of `… but  is missing —`, and a recorded-but-absent path is named
  (`docs/KNOWN-ISSUES.md` KI-05 item 1,
  `tools/tests/test_installer_r9_findings.py`).

### Added

- `sbin/awg-setup`: an empty answer at `Endpoint IPv4 address:` or `Egress device:` now detects that value from the host (the egress interface's single globally routable IPv4, and the single IPv4 default-route interface) and prints its provenance in the plan; a private/CGNAT egress still asks for `--endpoint`, no network call or new command is added, and a non-interactive run stays exit 2 with zero probes (`tools/tests/test_awg_setup.py`, `AutoDetectContract`).

## [0.2.0] — 2026-11-07

Security hardening, a real test gate, install rollback, and the documentation
that says what is and is not verified. Baseline: OpenBSD 8.0 amd64,
`tools/upstream/8.0.sha256`.

### Security

Fixed, with the surface each one needed to reach:

- kernel panics from configuration: `S1`–`S4` were accepted up to 65535 and the
  next handshake died in `m_clget` (`AWG-002`); `Jmin > Jmax` produced junk that
  the peer never expected (`AWG-016`); a jumbo MTU plus `S4` crossed
  `MAXMCLBYTES` on transmit (`AWG-002`).
- kernel panic from a plain `ifconfig` command: `awgversion legacy` on a 3.1
  interface freed an uninitialised stack array (`AWG-030`, `panic: free:
  non-malloced addr ... type devbuf`).
- root command execution from a provider-supplied config: numeric fields reached
  a bash arithmetic context (`AWG-003`).
- private key disclosure: the key travelled on the `ifconfig` argument vector
  and into the log (`AWG-005`); config file modes were assumed, not enforced
  (`AWG-010`).
- supply chain: `install.sh` built root-owned kernel sources and a base
  `ifconfig` from unverified downloads (`AWG-006`); fixed `/tmp` paths were
  followed as root (`AWG-009`).
- silent VPN leak: `AllowedIPs = ::/0` with an IPv4-only `Address` skipped the
  IPv6 routes and exited 0 (`AWG-011`). Now fails closed;
  `AWG_ALLOW_IPV6_BYPASS=1` restores the old behaviour.
- installer could report success for a kernel it never built, because
  `make | tee` returns tee's status (`AWG-031`).
- publish gate: the WireGuard-key rule could never match, so the leak scanner
  said "clean" unconditionally (`AWG-012`).
- kernel correctness: 16-bit receive-rekey margin (`AWG-017`), NULL iterator in
  `awg_index_drop()` (`AWG-019`), timings not cross-checked across separate
  ioctls (`AWG-008`), `awgversion legacy` resurrecting the previous I-packet
  (`AWG-028`), one static underload timer shared by every interface
  (`AWG-015`), ispec leak on an error path (`AWG-022`), and `sync-check.py`
  exiting 0 when upstream added or removed a function (`AWG-024`).

Accepted with reasoning rather than patched: `PreUp`/`PostUp` hooks are a root
program by design (`AWG-004`), `DisableCookies` removes the pre-handshake gate
(`AWG-007`), padding is not charged against `if_mtu` (`AWG-018`), the `Jc` burst
is bounded at 96 KB per handshake (`AWG-021`), obfuscation fields are read
lock-free on the packet path (`AWG-020`), and legacy `H1`–`H4` collisions are
not rejected (`docs/LOCKING.md` §5, because classification is length-first).

### Added

- `tools/lab/` gates behind `make check-vm`: `smoke-test` (lifecycle,
  handshake, malformed input), `wire-test` (zero-length to 65 000-byte
  datagrams), `matrix-test` (every parameter at its bound and the
  interdependent rules), `stress-test` (200 version switches and peer churn
  under traffic).
- `tools/lab/interop-test.sh` and `make check-interop`: two VMs, real link,
  3.1 handshake, ICMP through the tunnel, 8 MiB transfer, counters.
- `Makefile`: `check`, `check-vm`, `check-interop`, `baseline`, `manifest`.
- `tools/upstream-diff.py` + `tools/upstream/8.0.sha256`: function-level
  divergence against a recorded stock tree (40 identical / 37 modified /
  24 AWG-only in `if_awg.c`; 36 / 5 / 4 in `awg_noise.c`).
- `tools/release-manifest.py` (kernel, patch and tool hashes with test results)
  and `.github/workflows/ci.yml` (host checks on every push; kernel build on a
  self-hosted OpenBSD runner when `OPENBSD_RUNNER=true`).
- Documentation: `ARCHITECTURE.md`, `UPSTREAM-TRACKING.md`, `SECURITY-AUDIT.md`,
  `LOCKING.md`, `RUNBOOK-security-updates.md`, `ADMIN-INTERFACE.md`.

### Changed

- `install.sh`: `--check` (report, change nothing), `--build-only` (verified
  artifact, `/bsd` untouched), `--kernel-only` (staged swap, the replaced kernel
  kept as `/bsd.awg-prev` and `/obsd`), `--rollback` (restores the pair, parks
  the failed kernel as `/bsd.failed.<timestamp>`).
- `awg-quick`: numeric validation for every parameter, `awgkey -` so the
  private key never reaches `argv`, redacting `cmd()`, `0600` config
  requirement, IPv6 fail-closed.
- `conf/files` registration attaches `wg_cookie.c` and the crypto helpers to the
  `awg` attribute, so a kernel with `awg` but without `wg` links.
- README and test docs distinguish what this fork verified from what the
  upstream fork reported.

### Known limitations

- Lock-free obfuscation reads: a reconfiguration can drop packets mid-update;
  no memory-safety consequence (`docs/LOCKING.md` §2-§4, snapshot refactor
  planned).
- No long-run soak, no fuzzing, no throughput measurement with `iperf3` in this
  repository; the two-VM lab has no third machine, so client interoperability
  (Android/Windows, `amneziawg-go`, Linux module) is inherited, not re-run.
- 7.9 compiles but has no kernel build or runtime test.

### Verification

- OpenBSD 8.0 amd64 KVM: `install.sh --all` from scratch, kernel `AWG.MP#5`,
  `make check-vm` all four gates pass, `make check-interop` passes against a
  second VM, `--rollback` booted the previous kernel and was verified by
  `uname -v`.
- `make check` on a clean checkout: shell syntax, Python compile, publish scan,
  generated patch current.

## Older releases

`v0.1.0` … `v0.1.5` predate the changelog; see the git tags. `v0.1.5` was the
three-way sync check.
