# Documentation

Use the [project README](../README.md) for supported systems and the release
warning. Start with the task you want to do:

## Install and connect

| I want to… | Read |
| --- | --- |
| Install on OpenBSD and bring up my first tunnel | [Installation and first tunnel](INSTALL.md) |
| Prepare a VPS with console access and a recovery plan | [VPS deployment](DEPLOY-vps.md) |
| Generate matching server and client profiles | [Config generator](AWG-CONFIG-GEN.md) · [Examples](../examples/) |

## Operate and recover

| I want to… | Read |
| --- | --- |
| Diagnose a failed build, boot or tunnel | [Troubleshooting](INSTALL.md#8-symptom--check) · [Known issues](KNOWN-ISSUES.md) |
| Understand version selection, endpoint routes or packet size | [Tunnel configuration notes](TUNNEL-CONFIG.md) |
| Manage an interface directly with `ifconfig` or `awgctl` | [Administration reference](ADMIN-INTERFACE.md) |
| Upgrade OpenBSD or apply base patches | [System upgrade](RUNBOOK-sysupgrade.md) · [Security updates](RUNBOOK-security-updates.md) |
| Roll back, uninstall or recover from the console | [Installation recovery](INSTALL.md#9-recovery-previous-generation-stock-baseline-boot-media) |
| Report a security issue privately | [Security policy](../SECURITY.md) |

## Understand and maintain

| I want to… | Read |
| --- | --- |
| Understand the driver and its locking | [Architecture](ARCHITECTURE.md) · [Locking](LOCKING.md) |
| Read `awg-quick` as a specification | [`awg-quick` spec](AWG-QUICK-SPEC.md) |
| Maintain the fork against OpenBSD releases | [Maintenance](MAINTENANCE.md) · [Upstream tracking](UPSTREAM-TRACKING.md) |
| Read the security audit and the current release notes | [Security audit](SECURITY-AUDIT.md) · [v0.6.2.1 notes](RELEASE-NOTES-v0.6.2.1.md) · [Changelog](../CHANGELOG.md) |
