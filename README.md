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
| ~2.2 GB free on the filesystem holding `/usr`, plus the same order on the object filesystem | kernel objects (~700 MB–1 GB) and the KARL relink set (~677 MB), with the previous set kept until the next generation commits | `df -h /usr /usr/obj` |
| Outbound HTTPS to `cdn.openbsd.org` | the kernel and `ifconfig` sources are fetched and signature-verified from the release | `ftp -o /dev/null -V https://cdn.openbsd.org/pub/OpenBSD/8.0/SHA256.sig` |

**`--all` does not work on the public default branch.** The repair it needs
(`awgctl` does not compile under `-Werror` on 8.0) is not on `main` and not in
the `v0.4.0` tag. Use one of the two blocks below; each names a revision that
carries the repair.

Both blocks read the `awg-maint/first-install` branch of this repository, so
they work only once that branch on GitHub carries
`299263bac0c3eeab72917bc85adf147ca11dfeae` — the last commit that changes
`install.sh`. Until it does, the checks below print `WRONG REVISION — stop
here`, and a tree that prints that must not be run at `--all`.

Install from the candidate branch:

```sh
doas pkg_add git
git clone -b awg-maint/first-install --single-branch \
    https://github.com/EgolOS/awg-openbsd.git
cd awg-openbsd
# one commit carries the installer repair; check the script you are about to run
[ "$(git log -1 --format=%H -- install.sh)" = 299263bac0c3eeab72917bc85adf147ca11dfeae ] \
  && echo "repaired installer OK" || echo "WRONG REVISION — stop here"
doas sh install.sh --all
```

Or pin the exact tested revision. `299263bac0c3eeab72917bc85adf147ca11dfeae` is
the last commit that changes `install.sh`; this page is documentation-only on
top of it, so both trees build the same artifacts:

```sh
doas pkg_add git
git clone https://github.com/EgolOS/awg-openbsd.git
cd awg-openbsd
git -c advice.detachedHead=false checkout --detach 299263bac0c3eeab72917bc85adf147ca11dfeae
[ "$(git rev-parse HEAD)" = 299263bac0c3eeab72917bc85adf147ca11dfeae ] \
  && echo "pinned tree OK" || echo "WRONG COMMIT — stop here"
doas sh install.sh --all
```

One run does the rest: it creates the `_awgbuild` account if the host has none,
fetches `sys.tar.gz` and `src.tar.gz` from the release CDN and verifies them with
`signify(1)`, compiles the kernel, `ifconfig`, `awgctl` and `awg-quick` as that
unprivileged account, backs up `/bsd` and `/sbin/ifconfig` as a pair, and
publishes everything as one transaction. It ends with `REBOOT REQUIRED` and
waits for you: **the installer does not reboot automatically.** The command
above leaves your PF configuration unchanged; `--pf` explicitly opts in to edits.
After the reboot, `uname -v` names `AWG.MP` and `ifconfig awg0 create` works.
What each step prints, and what to do when one of them does not, is in
[the installation guide](docs/INSTALL.md).

> [!WARNING]
> **Do not run `install.sh --all` from the published `v0.4.0` tag.** The
> `awgctl` build fails before the kernel and `ifconfig` are replaced. The
> [installation guide](docs/INSTALL.md) describes that tag's two-step path
> (`--tools-only` then `--kernel-only`); that path has not been verified on the
> tag itself.

## Start here

1. **[Install and bring up your first tunnel](docs/INSTALL.md).** Use a VM or a
   host you can recover. Installation replaces the kernel and `ifconfig`;
   have console access and backups before starting.
2. **[Generate a server and client config](docs/AWG-CONFIG-GEN.md).** Use
   `awg-quick` to load generated profiles; use `awgctl show` to inspect status.
3. **[Troubleshoot or recover](docs/INSTALL.md#9-recovery-previous-generation-stock-baseline-boot-media).** If install
   or pre-reboot checks fail, stop before rebooting.

## What has been verified

The first-install maintenance candidate (`476af82`) passed native installation,
two-way tunnel traffic and paired rollback in OpenBSD 8.0 amd64 VMs. An
already-patched VPS was also upgraded and ran an isolated legacy tunnel test.
These results apply to the candidate, not to the `v0.4.0` tag, and do not verify
mobile or public-internet client access for this revision.

The `--all` repairs on top of that candidate (KI-01/KI-02/KI-03, and the
first-install usability repairs KI-13/KI-14/KI-21) are covered by the host test
suite until the next native acceptance run says otherwise.

[Tests and evidence](docs/TESTING.md) · [Known issues](docs/KNOWN-ISSUES.md) ·
[Releases](https://github.com/EgolOS/awg-openbsd/releases)

## Documentation

**[Browse the documentation](docs/README.md)** for VPS setup, configuration,
upgrades, recovery, architecture and contributor checks. Report security issues
through the private channel in [the security policy](SECURITY.md).

This repository is a maintained fork of
[TrueBad0ur/awg-openbsd-kernel](https://github.com/TrueBad0ur/awg-openbsd-kernel).
See [LICENSE](LICENSE) for licensing terms.
