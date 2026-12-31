# AmneziaWG for OpenBSD v0.6.4

**A fix release on the `v0.6.3` tree.** It repairs a peer wedge when the shared
packet ring fills, tightens the kernel's timing-range validation, fixes
`Table = off` and the rollback exit status in `awg-quick`, bounds the config
generator's MTU and trailer inputs, validates manifest-sourced peer fields,
applies the `tree_trust` rule to the installer's artefact directory, and
restricts the root `AWG_CONFIG_GEN` override.

## What changed

- **Kernel driver — ring-full peer wedge and drop accounting (`src/if_awg.c`,
  `awg-openbsd.patch`).** When the shared RX or TX ring is full, the enqueue
  path marks the dropped packet `t_done` and `t_drop` and schedules the peer's
  deliver task, so a serial queue holding ring-full placeholders keeps draining
  instead of wedging the peer until reset. Ring-gate drops are counted once at
  the enqueue site (RX `ifc_iqdrops`, TX `ifc_oqdrops`); `awg_deliver_in` and
  `awg_deliver_out` no longer count the same packet again as `ifc_ierrors` /
  `ifc_oerrors`. `docs/ARCHITECTURE.md` matches the counters again — a
  handshake-queue overflow is logged, not counted.
- **Kernel driver — timing-range validation (`src/if_awg.c`).**
  `awg_ioctl_check` refuses a timing range with a zero low end and a non-zero
  high end, and compares the effective high ends of the rekey and reject
  ranges (`rekey_hi < reject_hi`). The previous check compared only the low
  ends: the documented range `RekeyAfterTime = 100-240` with
  `RejectAfterTime = 180` passed it, while a rekey draw above 180 could place
  the rekey point at or past the reject threshold. The defaults
  (`REKEY_AFTER_TIME`, `REJECT_AFTER_TIME`) are used when a range is unset.
- **`awg-quick` (`internal/quick/`).** `Table = off` now plans no endpoint
  route lookup, no endpoint host routes and no route monitor, and `down`
  removes none. A run that created changes and then rolled them back exits `6`
  instead of the refused step's `5`; a refusal with nothing created still
  exits `5`.
- **`awg-config-gen` (`cmd/awg-config-gen/`, `internal/configgen/`).** `--mtu`
  and a derived MTU are bounded to `576..9000`; a negative `--trailer-budget`
  is refused. Manifest-sourced values that reach generated configs or shell
  scripts are validated — canonical 32-byte base64 public key,
  `address`/`address6`, `allowed_ip`/`allowed_ip6` prefixes — and the public
  key and allowed prefixes are shell-quoted in the generated
  `.server-commands.sh` and `ifconfig` commands. An existing `--output`
  directory keeps its mode (a directory the tool creates is still `0700`;
  files are written `0600`). `--seed` help text now says it is visible in `ps`
  and is for reproducible tests only, and
  `examples/server.conf.example` uses `RandomTrailers = on`, the spelling the
  parser accepts.
- **`awg-setup` (`cmd/awg-setup/`).** Running as root, the `AWG_CONFIG_GEN`
  override is honoured only when it names a root-owned, non-group/other-
  writable regular file (not a symlink); a non-root caller keeps the
  documented override.
- **Installer (`install.sh`).** `verify_go_tools()` applies the `tree_trust`
  rule to `$AWG_ARTIFACT_DIR` for root — the whole path chain, keeping the
  stock `/usr/src` exception — instead of checking only the directory's own
  owner and mode; a writable parent can no longer let root execute a probe
  binary another account can swap.
- **Security documentation (`SECURITY.md`).** The claim that every register
  entry carries a regression test now matches `docs/SECURITY-AUDIT.md`: rows
  marked `no automated test` name the manual check instead.
- **Documentation hygiene.** Shipped documents no longer name private lab
  hosts, provider accounts, real home directories or private review-process
  artefacts; those records stay in the development repository.
- **Regenerated artefacts:** `awg-openbsd.patch` from the updated
  `src/if_awg.c`, and `MANIFEST.sha256`.

## What was verified

| Claim | Evidence |
|---|---|
| Development gates | `make check` rc=0 on the candidate tree (`repository checks: OK`), including gofmt, vet, Go tests, generator/export/parity goldens, citations, manifest and publish scan |
| New unit tests | manifest-injection refusals (Go and the Python oracle), oracle MTU/trailer bounds, generator-override trust, existing-output-directory mode, `Table = off` plan and rollback exit status (`internal/configgen`, `internal/quick`, `cmd/awg-setup`) |
| Native install and boot (OpenBSD 8.0, 2026-12-31) | `install.sh --kernel-only` built generation 4 (previous pair kept at `/bsd.awg-prev.4`), installed `/bsd` and the KARL relink objects, and booted `AWG.MP#4`; `awg0` came up at MTU 1280 with its addresses, traffic counters advanced, both drop counters were 0 and the handshake retry count stayed 0 |
| Native shipped-tool probe (OpenBSD 8.0, 2026-12-31) | `install.sh --go-tools` installed the three cross-built Go binaries; the installed `awg-config-gen` refused a manifest peer with a non-canonical public key and refused `--mtu 575` (`MTU must be 576..9000`) |
| Public tree gates | The exported candidate passes `sh -n install.sh generate-patch.sh tools/gen-config.sh tools/verify-release.sh`, `sh generate-patch.sh --check`, `make go-build && make check`, and `MANIFEST.sha256` verifies |

## What this release does not claim

- No soak, leak, throughput or multi-client measurement was re-run for this
  release; the limits in [`KNOWN-ISSUES.md`](KNOWN-ISSUES.md) stand.
- A full `install.sh --all` from a fresh boot was not re-run; the host
  validation above covered `--kernel-only`, `--go-tools` and a reboot on an
  existing host.
- The timing example above is arithmetic on the validation rule, not a native
  measurement of a live rekey.
- No upstream OpenBSD report is part of this release; the 8.0 driver
  divergence remains documented in [`UPSTREAM-TRACKING.md`](UPSTREAM-TRACKING.md).

## Acceptance pins

- **Tag:** `v0.6.4` → commit `ecf03b6e07946634798fd9a364a82d4a2c5278e2`, tree
  `e7e97dd502c4ea31f42ece7e27548d25d352cc21`.
- **Archive:** sha256
  `7e68756e9b8c2ec226b10882b7f1055f92cf17208a5080eb253324ab44e2bd55`
  (6 576 015 bytes), built from the tagged tree by
  `tools/create-release-archive.sh`; every staged tool reports
  `ELF 64-bit LSB executable, x86-64, version 1 (OpenBSD)`.
- **Manifest:** `MANIFEST.sha256` inside it lists 104 files (the 101 source rows
  at the tag plus the three `build/` binaries).
- **Recorded in:** [`RELEASE-PINS.md`](RELEASE-PINS.md), by the commit after the
  tag — the archive is built from the tagged tree, so the row cannot be inside
  the archive it describes.

## Install

```sh
git clone --branch v0.6.4 https://github.com/EgolOS/awg-openbsd
cd awg-openbsd
sha256sum -c MANIFEST.sha256
make go-build            # cross-builds openbsd/amd64 on any host with Go
doas sh install.sh --check
doas sh install.sh --all
```

## Errata (2026-12-31)

Corrections to claims in the published `v0.6.4` release body that no longer
match the public tree. The published release body and tag are not rewritten;
this erratum is in-tree only.

- **Unit tests.** The unit tests listed under "New unit tests" above were
  private-development tests. The public tree carries four curated Go tests:
  `cmd/awg-setup/public_test.go`, `internal/awgconf/public_test.go`,
  `internal/configgen/public_test.go` and `internal/quick/public_test.go`;
  the full suite and the oracle stay in the development repository.
- **Python oracle.** The Python reference tools (`sbin/awg-quick`,
  `sbin/awg-setup`, `tools/awg-config-gen`) are not public and are not in the
  public tree; it ships only the Go tools.
- **Publish scan.** `tools/publish-scan.py` / `build/awg-dev scan` is a
  development-repository gate, not a public gate. The public tree's gates are
  `make check` (Go fmt/vet/test, shell syntax, generated patch, manifest and
  manifest coverage) and public CI (which also runs `make go-build`).
