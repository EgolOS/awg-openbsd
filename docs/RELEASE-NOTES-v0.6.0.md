# AmneziaWG for OpenBSD v0.6.0

**The target host runs Go binaries.** `awg-quick`, `awg-config-gen` and
`awg-setup` are Go programs now, and `install.sh` installs them: an OpenBSD 8.0
host needs no Python to bring a tunnel up. The Python sources stay in the tree as
the parity oracle, not as the shipped path — deleting them is a later card that
has to retire the suites in the same commit.

## What this release measured

Everything below was run on this tree; nothing here is inferred from the port
plan.

| Claim | Evidence |
|---|---|
| The three tools behave like the originals | `tests/parity/`: 23 recorded cases, comparing stdout, stderr, exit code and the argv the `ifconfig`/`route`/`sysctl` stand-ins saw; 23/23 |
| Interface detection agrees | `tests/parity/plan-cases/`: six plans, byte-identical; 6/6 |
| The generator agrees field by field | `internal/configgen/testdata/oracle-golden.json`: 74 invocations, regenerating the golden from the oracle reproduces the file byte for byte |
| The Go half is gated | `make check` runs `check-go` (gofmt, vet, test); 10 packages pass |
| The archive is built for the target | `tools/create-release-archive.sh` runs `file` on every staged tool and refuses a non-OpenBSD ELF; this archive's binaries report `ELF 64-bit LSB executable, x86-64, version 1 (OpenBSD)` |
| The tree carries no lab identity | `tools/publish-scan.py`: clean, tree and history |

## What changed

- **The port itself.** `cmd/awg-quick`, `cmd/awg-config-gen`, `cmd/awg-setup` and
  the `internal/` packages behind them, with `docs/GO-PORT.md` as the contract:
  no third-party modules, no cgo, every external effect through `internal/awgsys`.
- **`install.sh` installs binaries.** It dies naming the missing tools when
  `build/` is empty, checks each is executable, and runs `--help` on the host that
  will run it — `--help` because it is the one probe all three accept, exit 0,
  with no TTY and no host access. `awg-setup` has no `--version`: the oracle has
  none either and exits 2 on it, and the port keeps that surface.
- **`make check` runs `check-go`**, which prints
  `go: no toolchain (go not found) — skipping go-fmt and go-test` and exits 0
  where Go is absent, so a target host without a compiler is not failed by
  `install.sh`. `go-build` and `go-repro` stay outside `make check`: they produce
  artefacts rather than judge the tree.
- **Two oracle divergences were found by porting the tests** and fixed rather than
  encoded: a `PlanError` is exit 6 with the prefix `unsupported routing domain: `,
  and a private endpoint such as `10.66.0.2` is accepted (only unspecified,
  loopback, multicast, link-local and 240/4 are refused).
- **`tools/publish-scan.py` knows about CGNAT** (`100.64.0.0/10`): a lab host
  reached over a tailnet was outside the scan before.
- **`tools/check-citations.py` resolves a cited commit only when it is reachable
  from `HEAD`.** It used to accept any object present in the checkout, so a report
  citing a `go/*` branch passed on the machine that still had the branch and failed
  in CI and in every fresh clone. `docs/EXTERNAL-REFS.md` carries the commits whose
  branches were never published.

## What this release did not do

- **The Python suites still run.** The retirement card has to port or justify each
  one; `t_f2871e10` continues the `awg-setup` slice (the apply half and the oracle
  differential).
- **`src/*.c` and `install.sh`'s kernel path are unchanged** from `v0.5.1`.
- **The VPS deployment runbook is unchanged.** Nothing in it was re-measured for
  this release.

## Acceptance pins

- **Tag:** `v0.6.0` → commit `b485422916f62a18f95989fbb291adb25aa46b09`, tree
  `d036f31a6c1d4b52171710ed5732cd46d77bcbec`.
- **Archive:** sha256
  `51d0ba29c31a8416be1af2dd25fc2992a6200aeb6b71ad754729d1ba19071dee`
  (5 713 626 bytes), built from the tagged tree by
  `tools/create-release-archive.sh`; every staged tool reports
  `ELF 64-bit LSB executable, x86-64, version 1 (OpenBSD)`.
- **Manifest:** `MANIFEST.sha256` inside it lists 82 files.
- **Recorded in:** [`RELEASE-PINS.md`](RELEASE-PINS.md), by the commit after the
  tag — the archive is built from the tagged tree, so the row cannot be inside
  the archive it describes.

## Install

```
git clone --branch v0.6.0 https://github.com/EgolOS/awg-openbsd
cd awg-openbsd
sha256sum -c MANIFEST.sha256
make go-build            # cross-builds openbsd/amd64 on any host with Go
doas sh install.sh --check
doas sh install.sh --all
```

`make go-build` is the step that replaces "the host has Python": the target gets
binaries, and it never needs a compiler or an interpreter.
