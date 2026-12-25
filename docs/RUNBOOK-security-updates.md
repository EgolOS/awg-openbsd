# Runbook: security updates with a custom AWG kernel

## What is and is not established

This is a maintenance policy, not a record that errata were installed. No
`syspatch`, `sysupgrade`, production kernel replacement or reboot was executed
for this document. AWG-014 (privileged builds from writable trees) and AWG-029
(ifconfig backup and paired rollback) are fixed in the current installer — see
`SECURITY-AUDIT.md`; consult `RUNBOOK-sysupgrade.md` for the backup pair, stop
conditions and remaining recovery limitations.

A base-system binary update does not prove the custom AWG kernel contains that
fix. A custom build from an old source tree remains old even when `syspatch -l`
lists a newer binary patch. Likewise `uname -v` identifies the running build,
not all of its source/errata contents. Installing a kernel file does not change
the running kernel until reboot.

## Read-only triage

Record `uname -r`, `uname -v`, `sysctl kern.version`, `syspatch -c` (available)
and `syspatch -l` (installed). Read the official errata page for that exact release,
then the authenticated source patch and its release-specific instructions.

Do not use example patch numbers, guessed future release names, or unsigned
`ftp ...patch | patch` recipes. Obtain and verify source patches with the trusted
release key and the **exact commands published by OpenBSD for that erratum**;
keep the verified diff, upstream identifier, hash, applicability decision and
reviewer result. Do not interpret a successful HTTPS fetch as signature verification.

## Assess impact against two independent upstreams

| Change surface | Required review |
|---|---|
| OpenBSD net/if_wg.c, net/wg_noise.c | Function-level comparison and minimal merge into AWG copies |
| wg_cookie, ChaCha/Blake2s/Curve25519 and shared helpers | Shared build dependency and crypto/security delta |
| net/if.c, mbuf, ART/SMR, task queues, sockets, ioctl ABI | Driver lifetime and integration review even if no AWG source file changed |
| sbin/ifconfig or shared AWG header | Rebuild/revalidate the kernel-management compatibility unit |
| Official AmneziaWG Go/Linux or supported client fix | Pin source/client revisions, compare wire semantics and execute affected interop |
| Unrelated subsystem | Document why not applicable; do not infer from filename alone |

In the development repository, run
`build/awg-dev upstream-diff --tree <verified-src>/sys --release 8.0` against
the supported baseline first. It also checks sibling
`sbin/ifconfig/ifconfig.c`. A changed/errata-patched source should report
MISMATCH: review and record the new provenance rather than silently updating a
digest to make a gate green. Use
`build/awg-dev sync-check --base OLD/net/if_wg.c --new NEW/net/if_wg.c` for the
specific upstream delta. Those developer tools are not part of the exported
public tree. Candidate releases do not become supported by compiling.

## Build and acceptance order

1. Verify and record source archives, errata revisions, patch identities and the
   AWG commit in an isolated, clean build VM of the exact supported release.
2. Compile unprivileged where feasible. Privileged installation must not execute
   makefiles from writable/untrusted trees: the installer uses the `_awgbuild`
   account for `config`/`make`, and `tree_trust` refuses a source tree another
   user or group can write (after resolving symlinks). `--build-only` builds
   through that builder account and does not install `/bsd`;
   `--allow-root-build` is the explicit recovery exception that compiles as
   root. Neither mode is an unprivileged sandbox — use an isolated clean build
   VM.
3. Stage and validate the artifact and corresponding patched ifconfig/header.
4. Boot the new kernel in a disposable VM, verify identity, exercise negative
   input/lifecycle/concurrency gates and the relevant real-peer interoperability.
5. Rehearse same-release paired rollback and stock-kernel management recovery.
6. Only after human authorization and proven console access, schedule production
   maintenance; keep PF/network configuration unchanged unless separately approved.
7. After reboot verify build/source provenance, ABI and actual tunnel traffic.
   A source diff, build, boot and handshake are distinct evidence levels.

## Custom kernel and syspatch

`syspatch` describes the binary patch set recorded in `/var/syspatch`, not the
contents of a custom AWG.MP kernel. On the awg-lab-01 OpenBSD 8.0 host, a
custom AWG.MP kernel built from the 8.0 release `sys.tar.gz` had `syspatch -l`
listing patches 001-035 as installed because `/var/syspatch` recorded them
from an earlier GENERIC kernel, while the custom kernel build contained none
of the kernel errata changes and `/usr/src/sys` held the vanilla release
sources. `syspatch -c` listed the unapplied errata. Do not conclude a custom
host is patched from `syspatch -l`, and do not run plain `syspatch` on a
custom-kernel host and treat kernel patches as applied: kernel errata must be
folded into the source tree before building AWG.MP, and userland binary
patches must be handled separately. This subsection is procedure text, not a
record that errata were installed by this document.

Procedure:

1. Obtain the official errata page for the exact release and the
   signify-signed source patches (`.patch.sig`). Verify them with the release
   key; keep the verified diff and its identity in the maintenance record.
2. In the development repository, run
   `awg-dev errata --tree /usr/src --check <dir-with-patch-sig-files>`
   (development tool, private repository only) to classify the patches and
   check the source-tree state.
3. Apply kernel errata only through the documented source-patch route, using
   `signify -Vep ... -m - | (cd /usr/src && patch -p0)` and the exact
   per-patch instructions published by OpenBSD, then rebuild AWG.MP via
   `install.sh` and reboot.
4. Apply userland errata only from signature-verified `syspatch` binary
   tarballs (or source builds). Never treat a plain `syspatch` run on a custom
   kernel host as applying kernel errata.
5. Record the applied errata ids, the errata set folded into the source tree
   at build time, and the host results.

## Source identity after an erratum

The 8.0 manifest pins base-release ifconfig. If an authenticated erratum changes
that source, `install.sh` intentionally refuses the unrecorded digest. Review the
erratum, re-roll/check the AWG patch and record an explicit reviewed source baseline
before extending installer support. Do not suppress the hash check or restore an
unpatched `.orig` simply to install an older vulnerable utility.

## Advisory/backport record

Keep one entry per relevant change in `SECURITY-AUDIT.md` or its linked release
record: upstream ID/revision, affected functions, trust boundary and prerequisites,
applicability, minimal backport scope, disclosure status, actual tests and residual
risk. No speculative CVE or remote-exploit claim. Suspected exploitable defects go
through private disclosure; do not publish an exploit during routine maintenance.

Review official errata and both protocol upstreams during routine maintenance and
before every release. This document installs no background updater or new service.
