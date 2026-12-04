# AmneziaWG for OpenBSD

Run an AmneziaWG VPN on **OpenBSD 8.0 amd64**. This project adds the native
`awg(4)` driver alongside OpenBSD's WireGuard driver. It supports legacy and
AmneziaWG 3.1 profiles and includes tools to generate matching server and client
configs and bring tunnels up with `awg-quick`.

## Start here

1. **[Install and bring up your first tunnel](docs/INSTALL.md).** Use a VM or a
   host you can recover. Installation replaces the kernel and `ifconfig`;
   have console access and backups before starting.
2. **[Generate a server and client config](docs/AWG-CONFIG-GEN.md).** Use
   `awg-quick` to load generated profiles; use `awgctl show` to inspect status.
3. **[Troubleshoot or recover](docs/INSTALL.md#9-recovery-previous-generation-stock-baseline-boot-media).** If install
   or pre-reboot checks fail, stop before rebooting.

> [!WARNING]
> **Do not run `install.sh --all` from the published `v0.4.0` tag.** The
> `awgctl` build fails before the kernel and `ifconfig` are replaced. The
> [installation guide](docs/INSTALL.md) describes the tag's two-step path;
> that path has not been verified on the tag itself.

## What has been verified

The first-install maintenance candidate (`476af82`) passed native installation,
two-way tunnel traffic and paired rollback in OpenBSD 8.0 amd64 VMs. An
already-patched VPS was also upgraded and ran an isolated legacy tunnel test.
These results apply to the candidate, not to the `v0.4.0` tag, and do not verify
mobile or public-internet client access for this revision.

[Tests and evidence](docs/TESTING.md) · [Known issues](docs/KNOWN-ISSUES.md) ·
[Releases](https://github.com/EgolOS/awg-openbsd/releases)

## Documentation

**[Browse the documentation](docs/README.md)** for VPS setup, configuration,
upgrades, recovery, architecture and contributor checks. Report security issues
through the private channel in [the security policy](SECURITY.md).

This repository is a maintained fork of
[TrueBad0ur/awg-openbsd-kernel](https://github.com/TrueBad0ur/awg-openbsd-kernel).
See [LICENSE](LICENSE) for licensing terms.
