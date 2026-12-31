# AmneziaWG for OpenBSD v0.6.3

**A hardening and fix release on the `v0.6.2.1` tree.** All fixes and
measurements of [`v0.6.2.1`](RELEASE-NOTES-v0.6.2.1.md) are carried forward
unchanged: the driver, `ifconfig(8)`, `awgctl` and the three shipped Go tools are
the same bytes. This release hardens the installer's root-execution probes,
pins the development CI toolchain, and corrects the security documentation.

## What changed

- **Installer root-execution hardening (H-03 and follow-ups E-09, E-10, E-12,
  E-13, E-17, E-18, F-01).** Root no longer executes a binary from a directory
  an untrusted account can write.
  - `verify_go_tools()` applies the `tree_trust` rule to the artefact directory:
    trusted means owner `root` or `$BUILD_USER` and not group/other-writable.
    An untrusted directory is never probed as root: the installer creates the
    build account if missing, proves the build account can traverse the
    directory by absolute path, and then probes `awg-quick`, `awg-setup` and
    `awg-config-gen --help` through `builder_run` as `_awgbuild`. A parent the
    build account cannot traverse fails closed with the distinct diagnostic
    `build user _awgbuild cannot traverse <dir>` and installs nothing; no
    `$WORK`-copy fallback that ends in root execution exists.
  - `builder_can_write()` and `check_plan()` apply the same absolute-path
    traversal and owner+mode checks. `--check` labels untrusted installed tools
    `(untrusted)` and skips them instead of executing them as root.
  - `resolve_build_user` runs only when the caller is root, so the root-free
    `--go-tools` mode probes directly as the calling user on a host without
    `_awgbuild`; `AWG_CHECK_PATH` is propagated through `su -m` to the child
    shell.
  - `install.sh`-created `WORK` directories are removed on every exit (the
    `--go-tools` path and `finish()`), and `WORK` honours `AWG_SRC_PARENT`.
    Successful and failed runs leave no `/usr/src/.awg-install.*` work dir or
    `/tmp/awg-install-log.*` log debris.
- **CI hardening (H-02, H-07).** The development workflow pins
  `actions/setup-go` to the release SHA in `checks` and `secret-scan` with
  `go-version-file: go.mod`, and a guard test refuses a mangled token
  expression or an unpinned setup-go step in `ci.yml`.
- **Documentation fixes (N-03, N-04, E-19, F-05).** [`SECURITY.md`](../SECURITY.md)
  names the real config path `/etc/amnezia/amneziawg/*.conf`, stops calling
  accepted register rows open, and documents the builder account's role as a
  root-code supplier (root installs the kernel and `ifconfig` it compiles; the
  probe trust rule is the same owner+mode rule as `tree_trust`). In
  [`SECURITY-AUDIT.md`](SECURITY-AUDIT.md) AWG-020 is reconciled to `accepted`
  and the register tally matches the audited entries (fixed 33 / accepted 5 /
  rejected 2). The 24 empty `.tmp.retire` files are removed and `.gitignore`
  ignores the pattern. The lab's `awgctl-fixture-test.sh` scopes its routes to
  the per-run work dir instead of a fixed `/tmp` file (E-01).
- **8.0 errata 036-043 review and custom-kernel `syspatch` hazard.** Added the
  [`UPSTREAM-TRACKING.md`](UPSTREAM-TRACKING.md) errata register (none of
  036-043 touches the driver manifest or `src/` sources), the
  [`RUNBOOK-security-updates.md`](RUNBOOK-security-updates.md) procedure for
  folding kernel errata into the source tree before building AWG.MP while
  handling userland errata separately, and KI-28 recording that `syspatch -l`
  can report kernel errata as installed on a custom-kernel host.

## What was verified

| Claim | Evidence |
|---|---|
| Development gates | `make check` rc=0 on the candidate tree (`repository checks: OK`), including gofmt, vet, Go tests, generator/export/parity goldens, citations, manifest and publish scan |
| Host probe matrix (OpenBSD 8.0, root via `doas`) | root-owned 0755 → all three probes run as uid 0, rc=0; root-owned 0777 → probed via `_awgbuild` (uid 1001), never root, rc=0; `_awgbuild`-owned 0755 → probed as root, rc=0; untrusted 0777 under a root-owned 0700 parent → `build user _awgbuild cannot traverse …`, rc=1, no stub executed; third-party 0700 dir → same diagnostic, rc=1 |
| Non-root `--go-tools` | On an unprivileged account (uid 1000) with a nonexistent `AWG_BUILD_USER`, the probe ran directly as the caller (`RAN_AS_1000` x3), rc=0 — no build account required |
| Root-optional regression probe (H-08) | `probe-trust-root.sh` on the OpenBSD 8.0 host: five `PASS:` lines, `H-08 result: rc=0`, zero new `/usr/src/.awg-install.*` dirs, zero new `/tmp/awg-install-log.*` logs |
| Work-dir cleanup (E-17/E-18) | `--go-tools` and `--check` runs on the host left the work-dir/log counts unchanged (13 → 13 work dirs, 0 → 0 logs; the 13 are pre-existing) |
| Public tree gates | Exported candidate passes `sh -n install.sh generate-patch.sh tools/gen-config.sh tools/verify-release.sh`, `sh generate-patch.sh --check`, and `make go-build && make check` |

## What this release does not claim

- It does not change the `v0.6.2.1` kernel, `ifconfig`, `awgctl` or the three
  shipped tools; the measurements and limits in the `v0.6.2.1` notes and
  [`KNOWN-ISSUES.md`](KNOWN-ISSUES.md) still stand.
- A full `install.sh --all` cycle was not re-run on this exact `install.sh`:
  the changed paths are the root-probe, `--check` and `WORK`-cleanup code
  exercised by the host matrix above; the transaction code is unchanged from
  `v0.6.2.1`.
- No upstream OpenBSD report is part of this release; the 8.0 driver
  divergence remains documented in [`UPSTREAM-TRACKING.md`](UPSTREAM-TRACKING.md).

## Acceptance pins

- **Tag:** `v0.6.3` → commit `448a949329408d24523eede872ee4074036c73f0`, tree
  `4a4b382cb24afa9ed796c48068189bb22334f1c6`.
- **Archive:** sha256
  `3d48d99e8c4443341d381b240292c66a730cc4ed0a8a00c188ef5a0c8cdc8499`
  (6 567 420 bytes), built from the tagged tree by
  `tools/create-release-archive.sh`; every staged tool reports
  `ELF 64-bit LSB executable, x86-64, version 1 (OpenBSD)`.
- **Manifest:** `MANIFEST.sha256` inside it lists 103 files (the 100 source rows
  at the tag plus the three `build/` binaries).
- **Recorded in:** [`RELEASE-PINS.md`](RELEASE-PINS.md), by the commit after the
  tag — the archive is built from the tagged tree, so the row cannot be inside
  the archive it describes.

## Install

```sh
git clone --branch v0.6.3 https://github.com/EgolOS/awg-openbsd
cd awg-openbsd
sha256sum -c MANIFEST.sha256
make go-build            # cross-builds openbsd/amd64 on any host with Go
doas sh install.sh --check
doas sh install.sh --all
```
