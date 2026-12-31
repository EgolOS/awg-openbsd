# AmneziaWG for OpenBSD

Run an AmneziaWG VPN on **OpenBSD 8.0 amd64**. This project adds the native
`awg(4)` driver alongside OpenBSD's WireGuard driver. It supports legacy and
AmneziaWG 3.1 profiles and includes tools to generate matching server and client
configs and bring tunnels up with `awg-quick`.

## Installation

Use a VM or a host you can recover. Installation replaces the kernel and
`ifconfig`; take the console and backup steps in
[the installation guide](docs/INSTALL.md) before starting.

Check these first — every one of them has stopped an install:

| Prerequisite | Why | Check |
|---|---|---|
| Console, serial, or `vmctl console` access | a kernel you cannot get back to is a reinstall | provider console, or `vmctl console <vm>` |
| A normal account with working `doas` | the installer runs as root and compiles as an unprivileged account it creates | `doas id` prints `uid=0(root)` |
| `git` — not part of the OpenBSD base system | to fetch the tree | `doas pkg_add git` |
| A Go toolchain on the **build host** (Go 1.24 or newer; not needed on the target) | `make go-build` cross-builds the three tools; the target needs neither Go nor Python | `go version` on the host that runs `make go-build` |
| The three tools built into `build/` (`make go-build`) | `install.sh` installs the Go binaries, and the target has no Go toolchain to build them with | `ls build/awg-quick build/awg-setup build/awg-config-gen` |
| ~2.2 GB free on the filesystem holding `/usr`, plus the same order on the object filesystem | kernel objects (~700 MB–1 GB) and the KARL relink set (~677 MB), with the previous set kept until the next generation commits | `df -h /usr /usr/obj` |
| Outbound HTTPS to `cdn.openbsd.org` | the kernel and `ifconfig` sources are fetched and signature-verified from the release | `ftp -o /dev/null -V https://cdn.openbsd.org/pub/OpenBSD/8.0/SHA256.sig` |

## Install v0.6.5

The published release is [`v0.6.5`](https://github.com/EgolOS/awg-openbsd/releases/tag/v0.6.5).
This is a fix release on the `v0.6.4` tree: it closes a use-after-free write race
in the kernel's ring-full drop path and locks the cookie-less handshake
admission bucket, verifies the root `AWG_CONFIG_GEN` generator through a full
trust walk, makes the installer fail closed on unpinned Go binaries, and makes
`awg-config-gen`, `awgconf` and `awgctl` refuse malformed manifests and the
timing ranges the kernel refuses. Release notes are in
[`docs/RELEASE-NOTES-v0.6.5.md`](docs/RELEASE-NOTES-v0.6.5.md).
The pinned archives are on the [releases page](https://github.com/EgolOS/awg-openbsd/releases);
the examples below clone the release tag. `MANIFEST.sha256` in the checkout or
in an archive lists SHA256 of the regular source files (excludes itself and
the `src/net` symlink).

The three tools are Go binaries from this tree forward: **the build host needs a
Go toolchain, the target needs neither Go nor Python.** `make go-build`
cross-builds them for openbsd/amd64, `install.sh` installs them at `0755
root:wheel`, and a run that finds `build/` empty refuses before it changes
anything, naming `make go-build`. A root install also refuses Go binaries that
are not pinned in `MANIFEST.sha256`: the signed release archive pins all three,
while a source checkout built with `make go-build` needs the explicit, root-only
`--allow-unpinned-tools` flag.

```sh
doas pkg_add git
git clone -b v0.6.5 --depth 1 https://github.com/EgolOS/awg-openbsd.git
cd awg-openbsd
sha256 -C MANIFEST.sha256 | grep -c ': OK$'
make go-build                                 # builds the three tools
doas sh install.sh --check    # preflight; installs nothing
doas sh install.sh --all --allow-unpinned-tools   # source checkout: tools built here are unpinned
```

`--allow-unpinned-tools` is only for a source checkout whose three binaries
`make go-build` just built; from the signed release archive (whose
`MANIFEST.sha256` pins the three `build/` binaries) run
`doas sh install.sh --all` without the flag.

The installer does not reboot. It backs up `/bsd` and `/sbin/ifconfig` as a
pair, publishes one generation, and waits. Read
[the installation guide](docs/INSTALL.md) for what each step prints, the
console and backup prerequisites, and the recovery path.

Leaving out `--pf` leaves your PF configuration untouched; `--pf` opts in to
firewall edits.

## Start here

1. **[Install and bring up your first tunnel](docs/INSTALL.md).** Use a VM or a
   host you can recover; installation replaces the kernel and `ifconfig`.
2. **[Generate a server and client config](docs/AWG-CONFIG-GEN.md).** Load the
   profiles with `awg-quick up`, inspect them with `awgctl show`.
3. **[Troubleshoot or recover](docs/INSTALL.md#9-recovery-previous-generation-stock-baseline-boot-media).**
   If install or the pre-reboot checks fail, stop before rebooting.

## What has been verified

- **The installer transaction.** `install.sh --check` → `--all` → reboot →
  `--uninstall` on a real host, from a shipped archive, with the rollback pair
  present throughout.
- **The installer's root-probe trust model (v0.6.3).** On a native OpenBSD 8.0
  host the five probe cases (root-owned 0755, root-owned 0777, builder-owned
  0755, untrusted directory under a 0700 parent, third-party 0700 directory)
  behave as documented, the non-root `--go-tools` path probes directly as the
  caller, and `--check`/`--go-tools` runs leave no work-dir or log debris.
- **The `v0.6.4` native host pass (OpenBSD 8.0, 2026-12-31).**
  `install.sh --kernel-only` built and booted generation 4 (`AWG.MP#4`,
  previous pair at `/bsd.awg-prev.4`), `awg0` came up at MTU 1280 with traffic
  flowing and drop counters at 0, and `install.sh --go-tools` installed the
  three Go binaries; the installed `awg-config-gen` refused a manifest peer
  with a non-canonical key and refused `--mtu 575`.
- **The `v0.6.5` gates (no host pass).** The development `make check` passed on
  the merged fix commit, `GOOS=openbsd GOARCH=amd64` builds of the three tools
  succeeded, and the exported public tree passed `make go-build && make check`.
  No native OpenBSD install or handshake was re-run for `v0.6.5`; the `v0.6.4`
  host pass above is the last one on record, and the kernel race fix is
  statically reviewed only.
- **The tunnel pair.** A two-VM OpenBSD↔OpenBSD lab carried a legacy 2.0
  handshake and a 3.1 tunnel with `S3`/`S4`, dual-stack ICMP and 4 MiB in each
  direction with matching byte counts and `sha256`.
- **The driver and tools against their tests.** The development tree carries the
  test suites, the lab and the round reports; a release is exported here only
  after those gates pass.

## What is not verified

Not measured is not a pass. No soak or leak test, no client matrix beyond the
two-VM pair, no platform other than OpenBSD 8.0 amd64, no IPv6-only operation,
no throughput measurement, and `--rollback` has not been run on a real host from
a shipped archive. The rewritten `awg-quick` has been exercised for one
control-plane cycle on one host — no handshake, no traffic, no second host.

The complete list, with what would close each item, is
[`docs/KNOWN-ISSUES.md`](docs/KNOWN-ISSUES.md). **This is not production
approval.**

## Repository scope

This repository carries the driver sources, the installer, the tools that ship
and the operator documentation — what is needed to build, install and run
`awg(4)`. The test suites, the disposable-lab automation, the round reports and
the engineering evidence live in a private development repository; releases are
exported from it.

Kernel panics, memory-safety bugs and anything reachable from the network
without authentication go through the private advisory in
[`SECURITY.md`](SECURITY.md), not the public tracker.

```sh
make go-build       # cross-build the three tools into build/
doas make install   # runs sh install.sh --all; needs root/doas
# or: doas sh install.sh --all
```

## Documentation

**[Browse the documentation](docs/README.md)** for VPS setup, configuration,
upgrades, recovery and architecture. [Known issues](docs/KNOWN-ISSUES.md) ·
[Releases](https://github.com/EgolOS/awg-openbsd/releases).

This repository is a maintained fork of
[TrueBad0ur/awg-openbsd-kernel](https://github.com/TrueBad0ur/awg-openbsd-kernel).
See [LICENSE](LICENSE) for licensing terms.
