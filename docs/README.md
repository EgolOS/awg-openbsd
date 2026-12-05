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

## Develop and verify

| I want to… | Read |
| --- | --- |
| See what was tested and on which revision | [Test matrix](TESTING.md) · [Native install evidence](evidence/2026-12-04-native-acceptance/README.md) · [Historical field evidence](evidence/2026-12-03-netcup/README.md) |
| Run repository checks or a disposable native lab | [Test guide](TESTING.md) · [VM lab](VM-LAB.md) |
| Understand the driver and its locking | [Architecture](ARCHITECTURE.md) · [Locking](LOCKING.md) |
| Maintain the fork and prepare a release | [Maintenance](MAINTENANCE.md) · [Upstream tracking](UPSTREAM-TRACKING.md) · [Reproducible releases](REPRODUCIBLE-RELEASE.md) |
| Read release notes or past engineering work | [Changelog](../CHANGELOG.md) · [v0.4.0 notes](RELEASE-NOTES-v0.4.0.md) · [Engineering report](ENGINEERING-REPORT.md) · [Historical reports](../reports/) |

On a development host, `make check` runs repository checks; it is not a native
OpenBSD installation test. Use a disposable lab for checks that change a host.
