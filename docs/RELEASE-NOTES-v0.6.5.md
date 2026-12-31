# AmneziaWG for OpenBSD v0.6.5

**A fix release on the `v0.6.4` tree.** It closes a use-after-free write race in
the kernel's ring-full drop path and serialises the cookie-less handshake
admission bucket, makes the installer fail closed on unpinned Go binaries,
hardens the root `AWG_CONFIG_GEN` generator trust walk, and makes the
configuration tools refuse the malformed manifests and the timing ranges the
kernel refuses. The public repository history was reset at this tag.

## What changed since v0.6.4

- **Kernel driver — ring-full tag publication (`src/if_awg.c`,
  `awg-openbsd.patch`).** When the shared RX or TX ring is full, the enqueue
  path marks the packet dropped after it is already on the serial queue, while
  a concurrent `awg_deliver_in()` / `awg_deliver_out()` can be dequeuing and
  freeing that mbuf. Writing the tag after dequeue is a use-after-free write,
  and a deliver reading `t_done` with a stale `t_drop` could hand on a packet
  the queue already counts as dropped. The drop is now published under the same
  `serial->q_mtx` the dequeue path tests `t_done` under, `t_drop` first and
  `t_done` second, on both the RX and the TX path. Ring-gate drop accounting is
  unchanged: counted once at the enqueue site (RX `ifc_iqdrops`, TX
  `ifc_oqdrops`).
- **Kernel driver — handshake admission lock (`src/if_awg.c`).** The
  cookie-less handshake token bucket (`awg_hs_admit()`) was documented as
  serialised by its taskqueue, but the `awg_handshake` taskqueue runs two MPSAFE
  threads, so two `awg_handshake_worker()` instances can read and write the
  bucket at once. A new `sc_hs_mtx` mutex serialises the bucket
  read/modify/write, and wraps the bucket resets in the ioctl path and in
  `awg_reset_3_1()`.
- **`awg-setup` — root generator trust (`cmd/awg-setup/generator.go`).** Running
  as root, the `AWG_CONFIG_GEN` override and every fallback candidate (the
  binary's directory, one level up in `bin/`, and `PATH`) must pass a full trust
  walk: the path is resolved to an absolute cleaned path; every component from
  `/` down is `lstat`ed and must be a directory, root-owned and neither group-
  nor other-writable (a symlink never passes, because `lstat` does not follow
  it); the target is opened `O_RDONLY|O_NOFOLLOW|O_CLOEXEC` and `fstat`ed — a
  regular file, root-owned, `mode & 022 == 0` — and the initial `lstat` and the
  `fstat` result are compared with `os.SameFile` before the process is started,
  with the verified descriptor held until then. An explicit override that fails
  the walk is refused rather than silently falling through to another candidate,
  and an unverified generator is never executed as root. A non-root caller keeps
  the documented override.
- **Installer — fail-closed Go pins (`install.sh`).** A root install of the three
  Go tools requires all three `build/` binaries to be pinned in
  `MANIFEST.sha256` and to hash-match those rows. A missing manifest, a manifest
  with no row for any shipped tool, a partial pin (rows for some tools, not all
  three) or a hash mismatch stops the run before the first write. The single
  escape hatch is the explicit, root-only `--allow-unpinned-tools` flag, for a
  source checkout whose binaries were built locally with `make go-build`; it is
  never read from the environment. A non-root `--go-tools` install needs no pin.
- **Installer — build account and durability helper (`install.sh`).**
  `AWG_BUILD_USER` in the environment is ignored (the run prints a NOTICE and
  uses the default). A custom account is chosen with `--build-user NAME`, which
  must already exist (the installer never creates a custom account), be a valid
  login name of at most 32 characters starting with a letter or underscore, have
  a numeric non-zero uid, and not be `root`. `AWG_FSYNC_HELPER` in the
  environment is ignored; the durability helper path is fixed at
  `$INSTALL_DB/awg-fsync`, and in root mode a pre-existing entry is used only
  when it is a regular root-owned file that neither group nor other can write
  and not a symlink.
- **`awg-config-gen` — manifest decoding, MTU and endpoints
  (`internal/configgen/`).** Manifest JSON is decoded through a typed decoder:
  a malformed value is refused with a path-specific error (`mtu`, `mtu.tunnel`,
  `endpoint`, `path_mtu`, `server`, `peers`, `files`, `fields`, …) and exit 1
  instead of a panic or a type assertion. A manifest `mtu.tunnel` is applied
  through the same `576..9000` window as `--mtu`, in the explicit and the
  derived branch, with `MaxMSS`, cost and the derivation sentence recomputed to
  match the resulting tunnel MTU. The dead peer-endpoint branch in
  `ServerCommands()` is removed: it split the endpoint on the first colon — which
  would have mangled an IPv6 endpoint — and no generated peer map carries that
  key; the manifest's top-level endpoint is rendered as before.
- **Timing validation in `awg-config-gen check`, the generator params,
  `awgconf` and `awgctl`.** All mirror the three timing refusals of
  `awg_ioctl_check()`: a range whose low end is 0 and whose high end is not 0 is
  not the 0-0 unset sentinel and is refused; the effective reject low end must
  exceed keepalive + rekey; and the effective high ends must satisfy
  `rekey_hi < reject_hi`. An absent or 0-0 field takes the kernel defaults —
  reject 180, rekey 120, keepalive 10, rekey timeout 5. `awg-config-gen check`
  applies the field-level rules and so refuses what `up` refuses; the
  generator's parameter validation applies the kernel margin and high-end rules
  after its oracle-compatible checks (the frozen oracle goldens pin the oracle's
  refusal text, so those stay); `awgconf` and `awgctl` refuse the same ranges
  before any change or ioctl.
- **Public tree gates, CI and tests.** Curated public Go tests bind the fixes in
  `cmd/awg-setup/public_test.go`, `internal/awgconf/public_test.go`,
  `internal/configgen/public_test.go` and `internal/quick/public_test.go` (four
  files); the installer pin and environment-trust tests are in the
  development-only `tests/install` suite. The public `Makefile`'s `make check`
  adds `check-manifest-coverage`: `MANIFEST.sha256` must list exactly the tracked
  regular source files (excluding itself and the `src/net` symlink); it works in
  a linked git worktree, uses POSIX `mktemp` files, and in a plain export
  directory prints a NOTICE and succeeds. Public CI runs `make go-build` before
  `make check`. `tools/verify-release-archive.sh` selects `sha256sum` or
  `sha256` portably.
- **Documentation corrections.** `PROVENANCE.md` patch-header table and
  README/`install.sh` line references; `SECURITY.md` and `docs/SECURITY-AUDIT.md`
  manual checks, the register tally (fixed 33 / accepted 5 / rejected 2 of 40)
  and the note that the publish scan is a development-repository gate;
  `docs/INSTALL.md` MTU values for both path-MTU cases and the installer
  flag/environment rules; `docs/MAINTENANCE.md` public-vs-development gates; and
  the `v0.6.4` errata (unit-test scope, Python oracle, publish scan).
- **Regenerated artefacts:** `awg-openbsd.patch` from the updated
  `src/if_awg.c`, and `MANIFEST.sha256`.

## Verified

| Claim | Evidence |
|---|---|
| Development gates | `make check` rc=0 on the merged fix commit in the development repository — gofmt, vet, Go tests, goldens, citations, manifest and publish scan |
| Cross-builds | `GOOS=openbsd GOARCH=amd64` builds of `awg-quick`, `awg-setup` and `awg-config-gen` (`make go-build`) |
| Public tree gates | the exported public tree passes `make go-build && make check` — Go fmt/vet/test, shell syntax, generated patch, manifest and manifest coverage |
| Identity and publish scan | clean on the merged tree |
| Independent review | the round's independent review and its three findings (timing-margin parity, manifest-coverage portability, doc wording) fixed before merge |

## Not run for this release

- **No fresh OpenBSD 8.0 install and handshake on a host.** None was run for
  `v0.6.5`; the last native host pass on record is the `v0.6.4` one (see
  [`RELEASE-NOTES-v0.6.4.md`](RELEASE-NOTES-v0.6.4.md)).
- **The kernel race fix was not reproduced at runtime.** Both driver changes are
  statically reviewed only; neither the ring-full race nor the handshake bucket
  was exercised under load on a native kernel.
- **Release archive verification is post-tag.** The archive is built from the
  tagged tree; its sha256, size and the manifest counts are recorded in
  [`RELEASE-PINS.md`](RELEASE-PINS.md) by the commit after the tag.
- **No soak, leak, throughput or multi-client measurement was re-run**; the
  limits in [`KNOWN-ISSUES.md`](KNOWN-ISSUES.md) stand.

## Upgrade and installer notes

- **Kernel change.** Both driver fixes are in `/bsd`: upgrading from `v0.6.4`
  needs `install.sh --kernel-only` or `install.sh --all`, then a reboot. A
  tools-only run does not update the kernel.
- **Unpinned Go binaries are refused for root.** A root install from a git
  checkout whose `build/` binaries were built locally with `make go-build` needs
  `--allow-unpinned-tools` on `--tools-only` or `--all`. The signed release
  archive pins the three binaries in its `MANIFEST.sha256` and needs no flag.
- **Environment variables.** `AWG_BUILD_USER` and `AWG_FSYNC_HELPER` are ignored
  (the run prints a NOTICE). Use `--build-user NAME` to compile as an existing
  non-root account; the durability helper is fixed at `$INSTALL_DB/awg-fsync`.
- **Stricter validation on purpose.** Timing ranges, manifest MTUs and malformed
  manifest fields the kernel would refuse are now refused by `awg-config-gen`,
  `awgconf`, `awgctl` and the generator parameter check. A configuration that
  `v0.6.4` accepted but that hits one of these rules is one the kernel refuses.

## Public history reset

The public repository's history was reset at `v0.6.5` to a single new root
commit, to remove retained personal identifiers from the earlier history. The
earlier tags `v0.6.1`–`v0.6.4` and their GitHub releases were removed; `v0.6.5`
is the published tag. Older release notes and the older rows in
[`RELEASE-PINS.md`](RELEASE-PINS.md) and [`KNOWN-ISSUES.md`](KNOWN-ISSUES.md) are
kept as history and are not check-out-able.

## Acceptance pins

- **Tag:** `v0.6.5` → commit
  `f70102e63faffc22de12ae8f461bcf7a78d815d3`, tree
  `4640b93536a3597945c01766f0a0ea1ef66a30ef` (root commit after the public
  history reset).
- **Archive:** sha256
  `b0f168b8d47911fca199f8cc1202ee8a37c11c8e31b1908d3b709cb8df915511`
  (6 614 323 bytes), built from the tagged tree by
  `tools/create-release-archive.sh`; two builds are byte-identical; every
  staged tool reports `ELF 64-bit LSB executable, x86-64, version 1 (OpenBSD)`.
- **Manifest:** `MANIFEST.sha256` in the tag lists 103 source files;
  the archive manifest lists 106 files (those 103 rows plus the three
  `build/` binaries).
- **Recorded in:** [`RELEASE-PINS.md`](RELEASE-PINS.md), by the post-tag commit
  — the archive is built from the tagged tree, so the row cannot be inside the
  archive it describes.

## Install

```sh
git clone --branch v0.6.5 https://github.com/EgolOS/awg-openbsd
cd awg-openbsd
sha256sum -c MANIFEST.sha256
make go-build            # cross-builds openbsd/amd64 on any host with Go
doas sh install.sh --check
doas sh install.sh --all --allow-unpinned-tools
```

`--allow-unpinned-tools` is the explicit, root-only escape hatch for this source
checkout: `make go-build` built the three binaries here, so the checkout's
`MANIFEST.sha256` holds no release pin for them. From the signed release archive
— whose `MANIFEST.sha256` pins the three `build/` binaries — run
`doas sh install.sh --all` without the flag.
