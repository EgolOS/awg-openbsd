# Known issues and limitations

The consolidated public list of open defects, documentation gaps and untested
areas, as of the published `v0.6.5` release (2026-12-31). Each entry states what
was observed, how much it hurts, whether a workaround exists, and what would
close it.

This page is not a security advisory. Memory-safety bugs, panics and remote
denial of service go through the private channel in [`SECURITY.md`](../SECURITY.md)
and appear here only as an observable symptom plus an operator workaround — never
as a trigger, a reproduction recipe or an internal mechanism.

**Several revisions are in play, and the difference decides what a status means.**

| Handle | Revision | Standing |
|---|---|---|
| Published release | tag `v0.6.5`, release commit `f70102e63faffc22de12ae8f461bcf7a78d815d3` (root commit; public history reset), `main` (plus the post-tag pin commit) | the latest stable tree; **open** below means open here |
| `v0.6.4` line — history | tag `v0.6.4`, commit `ecf03b6` — removed in the 2026-12-31 public history reset | history, not check-out-able; its fixes are carried forward in `v0.6.5` |
| `v0.6.3` line — history | tag `v0.6.3`, commit `448a949` — removed in the 2026-12-31 public history reset | history, not check-out-able; its fixes are carried forward in `v0.6.4` and `v0.6.5` |
| `v0.6.2.1` line — history | tag `v0.6.2.1`, commit `fb9e4d9` — removed in the 2026-12-31 public history reset | history, not check-out-able; its fixes are carried forward in `v0.6.3`–`v0.6.5` |
| `v0.6.2` line — history | tag `v0.6.2`, commit `944e930` — removed in the 2026-12-31 public history reset | history, not check-out-able; its fixes are carried forward in `v0.6.2.1`–`v0.6.5` |
| `v0.6.1` line — history | tag `v0.6.1`, commit `817bddc` — removed in the 2026-12-31 public history reset | history, not check-out-able; its fixes are carried forward in `v0.6.2`–`v0.6.5` |
| `v0.5.0` line — history | tag `v0.5.0`, commit `21554c6` — not a tag in this repository | history, not check-out-able; repairs recorded in the 2026-12-04 acceptance build are carried forward |
| 2026-12-04 acceptance runtime | commit `f8103da`, recorded in the development repository (not in this reset public history) | `v0.4.0` plus the KI-01/KI-02/KI-03 repairs; its clean native installation is in the record, and `v0.5.0` carries those repairs |
| 2026-12-03 field revision | recorded in the development repository (not shipped) | built on `v0.3.0` plus local repairs; not published; one mobile client on one VPS |

Where a row says *repaired*, the fix is carried from the `v0.5.0` line (the
2026-12-04 acceptance candidate) and is present in `v0.6.1`, `v0.6.2`,
`v0.6.2.1`, `v0.6.3`, `v0.6.4` and `v0.6.5`; only the older `v0.4.0` tag lacks it. Where it says *fixed in
`v0.4.0`* or *fixed in `v0.6.1`*, that historical tag carries the closing
change and later releases carry it forward.

Statuses below are stated against the published release unless a row says otherwise.
**Nothing here is production approval.** Every observation comes from disposable
systems or from one test VPS.

## Legend

| Severity | Meaning |
|---|---|
| **medium** | the release cannot be built or installed, or a management command fails, with no published fix |
| **low** | cosmetic, or a documentation gap that causes a silent failure for someone following the published docs |
| **high** | data-plane corruption or a remote crash — none open today |

| Status | Meaning |
|---|---|
| **open** | present in the published `v0.6.5`, no published fix |
| **fixed in `v0.6.1`** | repaired in that historical tag; carried forward in `v0.6.2`, `v0.6.2.1`, `v0.6.3`, `v0.6.4` and `v0.6.5` |
| **fixed in `v0.4.0`** | repaired in that historical tag |
| **repaired** | repaired in the `v0.5.0` line (the 2026-12-04 acceptance build) and carried in `v0.6.1`, `v0.6.2`, `v0.6.2.1`, `v0.6.3`, `v0.6.4` and `v0.6.5`; still open in `v0.4.0` |
| **documented** | behaviour is intended or accepted; the page now says so |
| **fixed** | closed, with the closing change named |
| **not run** | no evidence either way — a coverage gap, not a pass |

## Summary

| ID | Sev | Status | One line |
|---|---|---|---|
| [KI-01](#ki-01) | medium | repaired | `awgctl` does not compile under `-Werror` on OpenBSD 8.0, so `v0.4.0` cannot be installed with `--all` |
| [KI-02](#ki-02) | medium | repaired | `install.sh` cannot find the `awgctl` binary it just built |
| [KI-03](#ki-03) | low | repaired | Build artifacts are tracked in the release and hijack the object directory |
| [KI-04](#ki-04) | medium | fixed in `v0.4.0` | `awgctl show` on a configured interface could terminate abnormally |
| [KI-05](#ki-05) | low | fixed | `install.sh --rollback` prints an empty warning and the wrong banner |
| [KI-06](#ki-06) | low | fixed in `v0.6.1` | MTU guidance that omits the content-padding term: a tunnel connects and then stalls |
| [KI-07](#ki-07) | low | fixed (docs) | A shared resolver needs its `:53` pass **above** the per-peer block |
| [KI-08](#ki-08) | low | documented | A client file carrying `Version` is refused by the client |
| [KI-09](#ki-09) | low | fixed | The v0.3.0 release notes understated what ships |
| [KI-10](#ki-10) | low | documented | A green host suite is not target-OS validation |
| [KI-11](#ki-11) | low | fixed (#7) | 11 traceability-matrix anchors pointed at release-note lines they no longer described |
| [KI-12](#ki-12) | medium | fixed (#10) | The citation gate failed on identifiers from the preparation repository |
| [KI-13](#ki-13) | medium | repaired | The installer rejected a stock `/usr/src` as group-writable, blocking the manual-source first install |
| [KI-14](#ki-14) | medium | repaired | `--all` failed inside the `awgctl` build when the checkout was not traversable by `_awgbuild` |
| [KI-15](#ki-15) | medium | fixed | `awgctl up` refuses the versionless 3.1 configs the generator writes |
| [KI-16](#ki-16) | low | fixed (docs) | The verification step documented `grep -c awgkey` = 3; the built binary gives 4 |
| [KI-17](#ki-17) | low | documented (intentional) | The generator emits a duplicated `DNS` value for a single `--dns` |
| [KI-18](#ki-18) | low | documented | `--check` is "read-only" for the system but still takes the install lock and allocates a generation |
| [KI-19](#ki-19) | low | documented | `--rollback` leaves `awg-quick` and configs in place |
| [KI-20](#ki-20) | low | fixed | Four tracked `.tmp.<pid>` files shipped since v0.2.1-rc1 |
| [KI-21](#ki-21) | medium | repaired; native fetch/build entry verified | A first install aborted when a redirected or custom extraction parent did not exist yet |
| [KI-22](#ki-22) | medium | repaired | `awg-setup` refused a KARL-relinked restored stock `/bsd` as inconsistent state |
| [KI-23](#ki-23) | medium | fixed | `awg-setup` offered or planned a device on a rolled-back host whose managed state was still present |
| [KI-24](#ki-24) | low | documented | An absent wizard state tree is answered as a first-device host; the stock shape says only that the installer sees stock |
| [KI-25](#ki-25) | low | fixed | A host behind NAT cannot detect its public IPv4 from its interfaces; the wizard asks for `--endpoint` unless the opt-in `--detect-public-ip` echo is requested |
| [KI-26](#ki-26) | low | documented | `awg-setup` asks for endpoint and egress on a stock host, then refuses without using either answer |
| [KI-27](#ki-27) | low | documented | A `!awg-quick up` line in a `hostname.if` file puts the tunnel on the next free interface (`awg1`), not the one the file names; the file also defeats an `/etc/rc.local` line for that interface |
| [KI-28](#ki-28) | medium | documented; procedure + `awg-dev errata` check | `syspatch -l` can report kernel errata as installed on a custom AWG.MP host although the custom kernel contains none of them |
| — | — | not run | Everything under [Not run](#not-run) below |

## Open defects

### KI-01

**`awgctl` does not compile on OpenBSD 8.0 under the project's own warning flags.**
**Severity:** medium · **Status:** repaired, open in `v0.4.0`

`sbin/awgctl/Makefile` sets `CFLAGS += -Wall -Wextra -Werror`. On the OpenBSD 8.0
compiler, `sbin/awgctl/awgctl.c` fails `-Wmisleading-indentation` at the
`SIOCSAWG` error-handling block in `cmd_up()`. The code is semantically correct;
the indentation misrepresents the block. `install.sh --all` stops here, so the
published release cannot be installed in full on the platform it targets. This
was measured directly on a clean OpenBSD 8.0 guest built from the `v0.4.0` tree:
rc 1 at the compiler error, before any publish, with `/bsd`, `/sbin/ifconfig`,
`/bsd.booted` and `/var/db/kernel.SHA256` unchanged afterwards.

*Workaround:* **none for `--all` at `v0.4.0`.** `--tools-only` followed by
`--kernel-only` never reaches this step — `awgctl` is built only in the `--all`
path — and leaves a working `awg-quick` tunnel. That routes around the missing
tool rather than building the release, and at `v0.4.0` the two-mode route is
documented but **not measured**. On the local candidate the same `--all`
completed rc 0 and the built `awgctl` passed `show`/`show -j`.
*What would close it:* publish the repair and re-run `install.sh --all` from the
published tag on a fresh disposable OpenBSD 8.0 guest.

### KI-02

**`install.sh` cannot find the `awgctl` binary it just built.**
**Severity:** medium · **Status:** repaired, open in `v0.4.0`

The `awgctl` step passes `OBJDIR=` and then requires `$AWGCTL_OBJDIR/awgctl` to
exist. `bsd.prog.mk` does not honour a command-line `OBJDIR=` for a standalone
program build on OpenBSD 8.0, so the program is left in the tracked `obj/`
directory and the installer dies with `awgctl build produced no binary in
<objdir>`. This is reached as soon as KI-01 is worked around, which is why the
two are usually seen together. The object-directory behaviour was confirmed on a
guest independently of the installer: `.OBJDIR` stays `sbin/awgctl/obj` with an
`OBJDIR=` argument and follows `MAKEOBJDIR=` in the environment. At `v0.4.0` the
terminal symptom is masked by KI-01, which stops the build earlier.

*Workaround:* **none that is documented at `v0.4.0`**; the two-mode subset skips
the step instead of fixing it. The candidate directs the object directory with
`MAKEOBJDIR=` in the build helper.
*What would close it:* publish the change and re-run.

### KI-03

**Build artifacts are tracked in the release.**
**Severity:** low · **Status:** repaired, open in `v0.4.0`

`sbin/awgctl/obj/bsd` and `sbin/awgctl/obj/ifconfig` are tracked at the tag. When
present they hijack `.OBJDIR` for the standalone build, and build output left in
the tree can be swept into a later commit.

*Workaround:* moot until KI-01 and KI-02 are published; the tracked objects are
removed in the candidate.
*What would close it:* keep them untracked and add `make awgctl check
check-gitclean` to the release gate, so a dirty tree fails the build instead of
being committed.

### KI-04

**`awgctl show` against a configured interface could terminate abnormally.**
**Severity:** medium · **Status:** fixed in `v0.4.0`; originally reported
through the private channel per [`SECURITY.md`](../SECURITY.md)

Observed on a live tunnel during a 2026-12-03 data-plane pass: the management CLI
terminated abnormally instead of printing status. **The tunnel and its forwarding
state were unaffected** and `ifconfig awg0` / `netstat -in -I awg0` returned
correct counters throughout. The cause was a double wipe/free of the GET buffer
in the `show` path; `v0.4.0` releases it through the single owning helper. On the
2026-12-04 candidate `awgctl show awg0`, `show` and `show -j` all returned rc 0
on an installed system, and the JSON fields agreed with `ifconfig`.

*Workaround:* none needed on `v0.4.0`; if you run an older tree, read interface
and peer state with `ifconfig awg0` and `netstat -in -I awg0`.
*What would close it:* already closed for this path; a wider census (many calls,
many configs) is still **not run**.

### KI-05

**`install.sh --rollback` prints two wrong messages.**
**Severity:** low · **Status:** fixed

Behaviour is correct in both cases; only the output was wrong.

1. **Fixed:** an empty `relink_backup_path` now prints
   `WARNING: generation <n> recorded relink objects but the manifest names no
   relink_backup_path —`, and a recorded-but-absent path is named instead of
   skipped (`RollbackRelinkWarning`). The action — removing the now-mismatched
   relink objects — is unchanged. Still open in `v0.4.0`.
2. **Fixed:** the final banner now describes what was restored: a rollback to
   the stock baseline (generation 1) prints `AmneziaWG rollback complete` and
   `REBOOT REQUIRED to load the stock GENERIC.MP kernel` with `uname -v`;
   a rollback to a prior AWG generation prints `Rolled back to AWG kernel
   generation N` and verifies `AWG.MP`. Covered by
   `tests/install/installer_ki05_banner_test.go`; the stock case was also run
   on the 2026-12-22 lab VM (`--rollback` printed the stock banner and the
   reboot reported `GENERIC.MP#84`).

*What would close it:* closed; verify the running kernel with `uname -v` after
the reboot.

## Documentation gaps that bite real users

These are not code defects. They are published instructions that lead a careful
operator into a failure that looks like something else.

### KI-06

**The MTU guidance has to include the content-padding term.**
**Severity:** low · **Status:** fixed in `v0.6.1` (documentation; the deployment
walkthrough now derives the MSS from the tunnel MTU)

`S4` and content padding are added *outside* the tunnel MTU, so the datagram
leaving the host is `mtu + S4 + padding` bytes. A worked formula of the form
`MTU = 1420 − S4` drops the padding term, and a hard-coded
`match on awg scrub (max-mss 1380)` is derived from MTU 1420 with no 3.1
overhead at all.

Observed on a real mobile path: with `S4 = 24` and `ContentPaddingAddition 0-32`
at a client MTU of 1280 the wire datagram reached roughly 1 336 bytes. The tunnel
handshook and answered pings, and pages stalled — which reads like a routing or
firewall problem and is neither. Lowering both ends to MTU 1200 (server MSS 1160)
fixed it.

*Workaround:* derive the MTU, never copy it:

```text
MTU ≤ path_budget − S4 − max(ContentPaddingAddition)
```

Lower the MSS clamp by the same overhead. Two data points (1280 stalls, 1200
works) are not a matrix — the MTU matrix is *not run* (see below).
*Closed in `v0.6.1`:* `install.sh` derives `max-mss = MTU − 40` from the smallest
`MTU =` in `/etc/amnezia/amneziawg/*.conf`, and `DEPLOY-vps.md` shows the
derived rule; `1380` is named only as the legacy 1420-MTU assumption.

### KI-07

**A shared resolver needs its `:53` pass rule evaluated before the per-peer block.**
**Severity:** low · **Status:** fixed (docs)

If the host blocks the tunnel's private ranges with a `quick` rule and the
resolver is reachable on one shared address, the resolver's `:53` pass must be
evaluated **before** that block: under `quick`, the ordering decides. Observed on
a real host — the block matched first and dropped every DNS query while the
handshake completed and pings answered. That looks exactly like "the VPN connects
but nothing loads". The generated packet-filter snippet orders the resolver pass
first. The deployment walkthrough's fragment now carries the resolver pass and
the ordering note (`docs/DEPLOY-vps.md` §5).

### KI-08

**A client file carrying `Version` is refused by the client.**
**Severity:** low · **Status:** cause confirmed, documented

`Version` in `[Interface]` is this project's own key for `awg-quick`; it is not
part of the AmneziaWG client file format, and neither `tools/gen-config.sh` nor
`tools/awg-config-gen` emits it, so only hand-written and doc-following configs
carry it. One third-party AmneziaWG client refused to import a 3.1 file that
carried `Version = 3.1`. A controlled A/B settles the cause: two files differing
**only** by that line — same peer, same keys, same MTU, same resolver address —
with the line the file could not be added as a tunnel at all, without it the file
was added and the tunnel came up. That A/B is an import and connection test; it
claims no traffic, throughput or timing.

*Workaround:* never put `Version` in a file you hand to a client app. It is a
server-side `awg-quick` key, and it is optional there — `awg-quick` selects the
protocol from the fields present.
*What would close it:* nothing to fix in code; keep the README and the deployment
walkthrough explicit about it.

### KI-09

**The v0.3.0 release notes understated what ships.**
**Severity:** low · **Status:** fixed (closed against v0.3.0 history)

The "Known risks and untested areas" table in `docs/RELEASE-NOTES.md` said the
ship-list consistency check and the reproducible-archive tooling "exist only on
`e2/hygiene-r5`", that the Makefile "has no `check-repro`", and that
`check-gitclean` "is likewise not a target". All of that was true of an earlier
integration pin and was carried forward in error: at that release pin
`docs/SHIP-LIST.md`, `tools/tests/test_ship_list.py`,
`tools/{create,verify}-release-archive.sh`, `tools/test-reproducible-archive.sh`,
`docs/REPRODUCIBLE-RELEASE.md`, the `check-repro` target and the `check-gitclean`
target are all present. The row stays here as history; the current gate list is
the one in the README's *Development checks* section.

### KI-10

**A green `make check` run is a host gate, not target-OS validation.**
**Severity:** low · **Status:** documented

The Linux-host suite is green at `v0.4.0` (488 tests) and at `v0.5.0`
(**1027 tests, 2 skipped**), including the citation gate (KI-12) and
the publish scan — and it has **never** been executed on OpenBSD, the OS it targets. An
earlier green run was also scoped to a different pin, which is why the count
does not travel between revisions.

*Workaround:* treat the host gate as a repo-consistency gate, not as target-OS
validation.
*What would close it:* run the suite on a native OpenBSD guest with `python3`
staged offline.

### KI-11

**The traceability matrix's line anchors into the release notes are stale.**
**Severity:** low · **Status:** fixed (#7)

`make check-matrix` reported 11 problems at the then-published tag: rows L-1 to
L-10 and X-4 anchored individual lines of `docs/RELEASE-NOTES.md` (lines 58-67)
and not one of those lines shared a subject word with the row citing it. Line
anchors break whenever the cited file is re-flowed, which is what a release-notes
rewrite does. All 11 anchors were re-pointed at the lines they mean, and the
three negative controls in `tools/tests/test_check_matrix.py` now fail for the
reason they name.

### KI-12

**`make check` failed its citation gate against the published history.**
**Severity:** medium · **Status:** fixed (#10)

`awg-dev citations` reported 188 problems at the tag, then 83 once it was
measured on a complete clone: citations to commits that exist only in the private
preparation repository the release was made in, 8 citations to `reports/t_*.md`
that exist nowhere, and one `EXTERNAL-REFS.md` registry inconsistency. The
checker was right — a reader here cannot resolve those anchors — but two of the
three counts were measurement artifacts: a working copy with a broken object and
a CI checkout at depth 1.

*Closed by:* four documents written in the preparation repository
(`RELEASE-NOTES.md`, `SECURITY-AUDIT.md`, `ENGINEERING-REPORT.md`,
`TRACEABILITY.md`) are declared in `docs/EXTERNAL-REFS.md` under
**Historical-provenance documents**. Their unresolvable citations are reported by
name and are never counted as current evidence; the declaration is rejected
unless the document itself says its identifiers come from the preparation
repository. CI now checks out full history for this gate, and refuses to run it
in a shallow clone.

## Findings from the 2026-12-04 clean-install acceptance

These come from one run of the local candidate on two disposable OpenBSD 8.0
guests (record). They are
against the candidate, not against `v0.4.0`; two of them the candidate shares
with the tag (the trust check and the lock write are unchanged code).

### KI-13

**The installer rejects a stock `/usr/src` as group-writable.**
**Severity:** medium · **Status:** repaired

Stock OpenBSD 8.0 ships `/usr/src` as `drwxrwxr-x root:wsrc`. The installer's
tree-trust check treated group-write as untrusted and `--check`, `--tools-only`
and `--all` failed with `untrusted source tree: untrusted: /usr/src owner root mode
drwxrwxr-x (group/other writable)`. The CDN fetch path only creates `/usr/src`
when it is absent, so a machine that already has the stock directory hit the
same wall. The check itself is the point — it is what stops a local user editing
`ifconfig.c` between the signature check and the build — so the repair narrows
it rather than weakening it.

*Closing change:* `tree_trust` accepts exactly one group-writable directory,
through `stock_src_parent()`: the path `$AWG_SRC_PARENT` (default `/usr/src`)
after `readlink -f`, owner `root`, group `wsrc`, mode exactly `0775` — the
triple the release ships, and the group that exists to own it. Every other
group- or other-writable component keeps the old verdict, nothing is chmod'ed to
make a tree fit, and the run logs which rule passed.
[`INSTALL.md`](INSTALL.md) §1.2.1 documents the exception and drops the
`chmod 755 /usr/src` step. `tools/tests/test_installer_direct_first_install.py`
pins both halves: the stock triple is accepted, and a different group, a non-root
owner, mode `0777` and an unnamed group-writable parent stay untrusted.
*Still open:* a native re-run. The acceptance that recorded this used the
`chmod` workaround, so the exception itself has host-suite evidence only.

### KI-14

**`--all` fails when the checkout is not traversable by the build user.**
**Severity:** medium · **Status:** repaired

Running `--all` from a directory under `/root` (mode `0700`) died with
`make: getcwd: Permission denied` inside the `awgctl` build, before any publish
and with the pair intact. The installer handed the tree to `_awgbuild` but never
checked that the ancestor chain is traversable. The identical tree copied to a
builder-traversable directory completed.

*Closing change:* `install_awgctl` no longer builds inside the checkout. It
copies the four files that build — `sbin/awgctl/Makefile`, `awgctl.c`,
`awgctl.8` and `src/net/if_awg.h`, in that layout, because the Makefile adds
`-I${.CURDIR}/../../src` — into a `mktemp -d` directory the installer owns and
hands to the builder instead. Each copy is `cmp -s`-checked against the checkout
before the build starts, and the stage is removed once the binary exists. That
comparison runs *before* the stage is handed to `_awgbuild`, so it attests that
the staged bytes were the checkout's bytes at copy time; it is not a proof of
what the compiler finally read, because the builder owns the stage while it
compiles. Objects stay in `$AWGCTL_OBJDIR` through the environment (KI-02's
contract is unchanged), and nothing in the operator's tree is chown'ed or
chmod'ed.
[`INSTALL.md`](INSTALL.md) §3.3 drops the "keep the checkout traversable"
condition. `tools/tests/test_installer_direct_first_install.py` asserts the
builder is never handed the checkout itself and that the build runs from the
stage the run announces.
*Still open:* a native re-run from a checkout under `/root`.

### KI-15

**`awgctl up` refuses the versionless 3.1 configs the generator writes.**
**Severity:** medium · **Status:** fixed

`tools/awg-config-gen` deliberately never writes `Version` so that third-party
clients accept the client half (KI-08). `awgctl` defaulted to
`AWG_VERSION_LEGACY` when the key was absent and aborted on the 3.1 fields:
`awgctl: Version = legacy, but AmneziaWG 3.1 parameters are set`, rc 2.
`awgctl` now infers `3.1` when any 3.1-only field is present and no `Version`
line exists, sends that version to the kernel, and still refuses an explicit
`Version = legacy` with 3.1 fields. Covered by `tests/awgctl/cli_contract_test.go`
and native `awgctl up` verification.

### KI-16

**The verification step documented a `grep -c awgkey` count that does not match
the binary.**
**Severity:** low · **Status:** fixed (documentation)

`docs/INSTALL.md` §4 expected `strings /sbin/ifconfig | grep -c awgkey` = 3; the
binary built from this tree gives **4** on both guests. The count is not a
contract — the signal is non-zero — and the guide now says so, with the measured
value named as a data point rather than a target.

### KI-17

**The generator emits a duplicated `DNS` value for a single `--dns`.**
**Severity:** low · **Status:** documented (intentional)

With one `--dns`, the client file carries `DNS = 10.8.0.1, 10.8.0.1`
(`tools/awg-config-gen`, the `self.dns * 2` expression when exactly one entry is
given). This is intentional: the AmneziaWG importer's DNS regex captures two
IPv4 addresses from the line; with one match it silently records no DNS at all.
The generated resolver list still holds one address, and multiple resolvers are
emitted comma-separated without duplication. The behaviour is documented in
`docs/AWG-CONFIG-GEN.md` §"One resolver address" and pinned by
`internal/configgen/dns_test.go`.

### KI-18

**`--check` is read-only for the system, not for the install database.**
**Severity:** low · **Status:** documented

The preflight changes nothing on the kernel, `/sbin/ifconfig` or the firewall,
but it takes the install lock and records/allocates the next generation number in
`/var/db/awg-install/`; on the acceptance the counter advanced on every run
(1 → 9). Operators comparing snapshots of that directory will see writes from a
"read-only" command.

*Workaround:* none needed — the writes are in the install database, not in the
boot pair. The guide now says this explicitly ([`INSTALL.md`](INSTALL.md) §2).
*What would close it:* a read-only lock in check mode, or keeping the page's
wording (done here).

### KI-19

**`--rollback` leaves `awg-quick` and user configs in place.**
**Severity:** low · **Status:** documented

The generation set is `/bsd`, `ifconfig`, the header, `awgctl` (when present),
`/var/db/kernel.SHA256` and the relink objects. `--rollback` restores exactly that
generation, so `/usr/local/sbin/awg-quick` (and `/etc/amnezia/amneziawg/`) stays
on disk after a kernel rollback. On the acceptance the file was still present
after rollback to `GENERIC.MP#84`, while `ifconfig awg0 create` correctly failed.

*Workaround:* remove the script and configs by hand, or use `--uninstall` for a
full stock restore. The guide now says this ([`INSTALL.md`](INSTALL.md) §9.1).
*What would close it:* either include the tool in the generation set or keep the
documented note (done here).

### KI-20

**Four tracked `.tmp.<pid>` files shipped in the release.**
**Severity:** low · **Status:** fixed (removed from this tree)

`.tmp.3384764`, `.tmp.3384854`, `.tmp.3384944` and `.tmp.3385089`, each 17 bytes
containing `sha256-old  /bsd`, have been in the tree since `9666359`
(v0.2.1-rc1) and were present at `v0.4.0` too. They are leftover scratch from a
manual checksum step, not build inputs; nothing in the tree reads them.

*Closed by:* deleting the four files. A tree at `v0.4.0` still contains them.

*A second batch found on 2026-12-25:* 24 tracked files whose names end in
`.tmp.retire` (`docs/RELEASE-NOTES-v0.5.0.md:194.tmp.retire` and siblings under
`docs/` and `reports/`, all zero bytes, none read by any script or test) were
left by the same kind of editing scratch and were missed because the manifest
excludes `.tmp.` names and this suffix is different. They are deleted, and
`.gitignore` now ignores `*.tmp.retire`.

## Finding from the review of the direct-install candidate (2026-12-04)

This one came from the code review of the candidate, not from the guest run above
— and no guest run on record would have caught it, because the acceptance plan
installs the `src` sets and this path only appears when they are absent.

### KI-21

**A first install stopped before creating the extraction parent, because a log
line probed a path that does not exist yet.**
**Severity:** medium · **Status:** repaired

`fetch_sys_sources` accepts an extraction parent that is not there yet, for
example with a redirected `SRCDIR` or a custom disk layout without `/usr/src`.
The tested stock OpenBSD 8.0 autoinstall layout mounts an empty `/usr/src`
owned by `root:wsrc` with mode `0775`, even without staged sources. It follows
the [KI-13](#ki-13) path instead. The trust note that runs just before the
parent is created resolved the *pending* path with `readlink -f`, and OpenBSD's
`readlink(1)` is `realpath(3)` (`usr.bin/readlink/readlink.c` rev 1.28): every
component must exist, so the command fails on a path that is missing. Under the
script's `set -e` that ended the whole run — exit 1 immediately after the
`Kernel sources` heading, no diagnostic, the parent never created — for both
`--kernel-only` and `--all`. GNU `readlink -f` fails only for a missing
*intermediate* component, so Linux tests use a shim to cover OpenBSD's
behavior when only the final component is missing.

*Closing change:* `note_stock_src_parent()` is a log line and is now written as
one — a path it cannot resolve returns 0 before anything is said, and the two
`stat` probes beside it are guarded the same way. The trust check itself is
untouched: an untrusted pending path still stops the run before the fetch, and a
regression test proves that half.
`tools/tests/test_installer_direct_first_install.py` runs the real installer with
a redirected parent that does not exist and with `$AWG_SRC_PARENT` itself absent
(the second leg behind a `readlink` shim with OpenBSD's semantics, because GNU
`readlink` tolerates a missing last component), and asserts the parent is created,
the verified archive is extracted into it and the run completes. The r9 F3/F4
harness now carries the two helpers `check_pending_trust` calls and runs under
`set -e`, so it fails on the unguarded version instead of swallowing the error.
*Native verification:* On OpenBSD 8.0 amd64, runtime `7910662` created the
missing redirected parent, fetched and signature-verified `sys.tar.gz`, and
started the unprivileged build. The stock layout was separately verified through
installation, boot and rollback. The redirected run verifies this fix at the
fetch/build boundary, not a second end-to-end installation or a host without
the default `/usr/src` mount.

### KI-22

**After a rollback the planner called a KARL-relinked stock kernel inconsistent
installer state and exited 5.**
**Severity:** medium · **Status:** repaired

`install.sh --rollback` restores the stock pair and re-records it, so the
manifest names the artifact the installer restored. The first stock boot then
runs `/usr/libexec/reorder_kernel`, which relinks `/bsd` only when
`sha256 -C /var/db/kernel.SHA256 /bsd` passes and rewrites the DB entry: the
live kernel and `/var/db/kernel.SHA256` agree on the relinked bytes while the
manifest still names the restored digest. That DB-only shape was refused by
`verify_installed_pair()` before `stock_baseline_restored()` could see it, so a
host with nothing installed answered exit 5 (`the live kernel matches
/var/db/kernel.SHA256 but not the staged AWG pair`) instead of the exit-3
"nothing to plan" contract.

*Closing change:* `verify_installed_pair()` returns `PAIR_STAGED`,
`PAIR_AWG_RELINK` or `PAIR_STOCK_RELINK`, and `main()` resolves the DB-only
shape against the authenticated stock baseline plus the on-disk image. Exit 3
requires all of: the token (live == DB != staged, running kernel positively
stock), the manifest recording the stock pair with no AmneziaWG member, the
on-disk image's own version record being stock, no `/usr/include/net/if_awg.h`,
and the live `/bsd` still equal to the DB entry. Every other shape — AWG image
on disk, patched ifconfig recorded, live header, DB mismatch, DB absent, missing
or corrupt `preinstall.inventory`, `mixed` kernel, and the AWG DB-only gate
without a recorded relink — keeps its exact exit-5 message
(`tools/tests/test_awg_setup.py`, `StockRelinkContract`). The installer manifest
is not refreshed on rollback: the divergence is produced by KARL after it, and
`preinstall.inventory` stays the authentication root.
*Closing commit:* `79c7a8a` (branch `fix/stock-relink-exit3`).
*Not verified here:* the case needs a real boot relink. The native gate
(`/usr/libexec/reorder_kernel`, then a boot, then header and byte contradiction
controls) runs as a separate task; no unit test can produce a relinked stock
kernel.

### KI-23

**`awg-setup` offered, allocated or published a device on a rolled-back host
whose managed state was still present.**
**Severity:** medium · **Status:** fixed (closes F-P3-1)

`install.sh --rollback` restores the stock pair but deliberately leaves
`/var/db/awg-setup/first-device` in place, because it holds the operator's keys
and device configs. `main()` dispatched to `add_device()` whenever that state
existed, before `kernel_state()` or `read_installer_manifest()` ran, and the add
path trusts the state record. On the measured host (Phase 3 native acceptance,
`evidence/native-p3/report.md` §7.4) the stock boot therefore answered exit 2
for `--endpoint 203.0.113.9 --device vether0` and offered a device with no
arguments — a client config that could never handshake.

*Closing change:* the installer classification in `main()` (from
`kernel_state()`/`read_installer_manifest()` through the partial-split-install
refusal) is one read-only helper, `classify_installer()`, returning the verdict,
the Phase 1 code and the exact lines Phase 1 prints. The managed-state branch
calls it before `add_device()`: `INSTALLER_REFUSE` prints its lines and exits 5,
`INSTALLER_STOCK` prints its lines plus one line naming `<root>` and the
`first-device` tree and exits 3, `INSTALLER_INSTALLED`/`INSTALLER_STAGED` add a
device exactly as before. The refusal runs before any prompt, lock, allocation,
generator call or state read, and the state is left untouched. Phase 1 output
for a host with no state is byte-identical, the F1 predicate is consumed as-is,
`--status` is unchanged, and `install.sh` is not touched
(`tools/tests/test_awg_setup.py`, `StaleStateContract` A1–A14).
*Closing commit:* `133f001`.
*Not verified here:* the measured shape needs a real rolled-back boot; the
native gate (N0–N7) runs as a separate task.
*Open, deliberately not in this repair:* (i) there is no stale-state cleanup
flag and no destructive repair — deleting the operator's only copy of the keys
and peer configuration needs its own decision (backup, explicit confirmation,
what happens to live peers); until then move `/var/db/awg-setup` aside by hand
if those configs are certainly unwanted. (ii) `--status` does not flag stale
installer state: it reports the managed state and the live interface, so a
rolled-back host still lists its devices with `no such interface`.

### KI-24

**An absent wizard state tree is answered as a first-device host, and the two
shapes behind it cannot be told apart.**
**Severity:** low · **Status:** documented (decided, F-P3-2)

`awg-setup` records device state only under `/var/db/awg-setup` and writes no
marker anywhere else, so "the tree is absent" is the same filesystem shape for
a host that was never provisioned (`install.sh --all`, then the first device —
the documented path) and one whose tree was deleted, lost or moved after
devices were published. The installer manifest records kernel/ifconfig
generations, never a wizard run, so nothing on the host distinguishes them.

*Decided contract (option (a); no behaviour change):* the installer
classification alone decides, and the wizard stays silent about the directory.
Stock — including the KARL-relinked shape — answers exit 3 with its
classification line(s) only: no line about the state directory, nothing
written, locked, offered or generated. Staged and refuse answer 4 and 5. A
verified installed pair is the documented first-device flow: one confirmation
publishes a fresh tree, and the previous devices are unrecoverable because the
deleted tree was their only copy. Changing this needs an installer-side
"wizard has provisioned" marker and its own decision.
*Pinned by:* `StateAbsentStockContract` and `StateAbsentInstalledContract` in
`tools/tests/test_awg_setup.py`.
*Decision:* F-P3-2, `evidence/task-fp32-decision.md`, sha256
`b2210570e7d62ed230d8c57863f5939c4b4b6a505432c4e593f8bfdd8010e4fd`, at base pin
`6b1cba24b415637cc66ed1c41b16268b0d2b6e86` / tree
`8630dfc104d04514d2f7707f8dd3aca3c3653e63`.
*Not natively measured:* measurement M1 in the decision's section 10 —
provision, move the tree to `awg-setup.off`, reinstall, boot the AWG kernel,
then run `awg-setup` with no arguments and confirm the first-device plan and
exit 0 on `y`. The decision does not depend on it.

### KI-25

**A host behind NAT cannot detect its public IPv4 endpoint from its own
interfaces without an opt-in external echo.**
**Severity:** low · **Status:** fixed (unit, CLI and native guest measured)

F-P3-3 lets an empty endpoint answer derive the egress interface's single
globally routable IPv4 address, with no network call. On a host whose egress
address is private or CGNAT (`10.0.2.15` on the lab guest) there is no such
address to derive, so the wizard asks the operator to pass `--endpoint`; it
never offers a private or guessed address. `--detect-public-ip` is now the
explicit, never-default opt-in for that case: only when the only egress IPv4
address is non-global does the wizard make one HTTPS GET to the fixed host
`api4.ipify.org` (IPv4 only, certificate verification, no redirect, no proxy,
no retry or fallback, 2-second total limit, at most 64 response bytes). The
plan names the source as `detected via HTTPS echo (api4.ipify.org)`; any
failure is exit 2 before a write and points at `--endpoint`. A global local
address, an explicit endpoint, multiple/no/link-local egress addresses, or a
missing `--detect-public-ip` make no echo call. The Python oracle mirrors the
flag and the fixture contract; the Go unit tests are in
`cmd/awg-setup/public_ip_test.go` and `cmd/awg-setup/ki25_test.go`. The
opt-in path is now measured natively on an AWG-installed OpenBSD 8.0 guest
(`uname -v` `AWG.MP#1`): on the NAT egress (`vio0`, `10.0.2.15`) an empty
endpoint with `--detect-public-ip` reached the read-only plan with
`endpoint source : detected via HTTPS echo (api4.ipify.org)` and the live
echo address, was declined with `n` (exit **1**), and left
`/var/db/awg-setup` absent; flag off refused with exit **2** naming
`--endpoint`; with outbound TCP/443 blocked by lab PF the echo failed
with `failed (connection failed)` mid-plan and exit **2** before any write
(`evidence/2026-12-22-ki25-native/REPORT.md`). A fourth native run with the
fixed host mapped to `127.0.0.1` and a listener accepting TCP without
answering TLS produced `failed (request timed out after 2s)` in `time`
real 2.52 s, exit **2**, with the state root still absent; the 2-second
deadline is therefore measured natively as well as covered by the adapter
unit test with a stalled transport.
The positive public-address path and the flag-off NAT refusal were already
measured natively at the accepted pins: `evidence/native-fp33-installed/report.md`
M2 recorded
`detected from vether0 (x.x.x.x is the only global IPv4 address on the interface)`
and `detected (single IPv4 default route via vether0)` on an AWG-installed
OpenBSD 8.0 guest; `evidence/native-fp33-e8/report.md` recorded the flag-off
private (`10.9.9.9/24`) and CGNAT (`100.64.0.1/24`) refusals with exit **2**,
the public control detection from `vether0` declined with `n` (exit **1**),
and a byte-identical before/after snapshot of the state root, `/bsd`,
`/var/db/kernel.SHA256`, `/etc/hostname.*`, `/etc/mygate`, `/etc/pf.conf` and
the installer tree. The refusal codes and message family match the unit
contract (`AutoDetectContract.test_d3_private_egress_address_is_a_usage_error_naming_the_remedy`,
`…test_d4_cgnat_and_documentation_ranges_are_not_global`) exactly.
*Decision:* F-P3-3, `evidence/task-fp33-decision.md`, sha256
`6ac8b06982c7293e66b0b22cb503d726f91115e8e6e75ed0232bdeb217c1d588`, at base pin
`d3eaadb3f29a41618cb4aa5bcc05ccc1eaff7e85` / tree
`483dafce9acdff4eb9853a4b7d117112fe42d000`.

### KI-26

**A stock host is asked for endpoint and egress before it is refused.**
**Severity:** low · **Status:** documented (decided, F-P3-5)

With no managed state the wizard prompts for the endpoint and the egress device, validates them, and only
then classifies the installer. On a host where AmneziaWG is not installed it therefore prints the two prompt
labels, consumes both answers, and answers exit 3 with the stock refusal — the answers are not mentioned
because the refusal does not need them. Nothing is written, locked, offered or generated.

*Decided contract (no behaviour change):* the order stays. F-P3-3 §4.1 pins "a typed value is validated
before any probe" as a hard constraint, and a typed value cannot be validated before it is typed, so the
classification cannot precede the prompts without dropping that property. Re-basing `PHASE1_FIXTURES` to
move it is a separate decision with its own native gate; F-P3-3 already declined the same trade for a hint
line. If it is ever taken, the exact order, the re-pin list and the derivation are in F-P3-5 §3.
*Pinned by:* `PHASE1_FIXTURES`, `StateAbsentStockContract.test_g7`, `AutoDetectContract.test_d13`,
`test_hostname_endpoint_refused_without_resolution`, `test_invalid_endpoint_values_refused` and
`test_invalid_device_syntax_refused` in `tools/tests/test_awg_setup.py`.
*Decision:* F-P3-5, `evidence/task-fp35-decision.md`, body sha256 in its §9, at base pin `9d5b824e` /
tree `def9d134`.
*Natively observed:* `evidence/native-fp33/report.md` §3 rows N1–N5 and §5 (`refusal-byte-identity.txt`).

### KI-27

**A `!awg-quick up` line inside `/etc/hostname.<if>` brings the tunnel up on a
different interface than the file names, and an existing hostname file also
defeats an `/etc/rc.local` line for that interface.**
**Severity:** low · **Status:** documented

`/etc/netstart` (v1.236 on the test host) creates the interface named by
*every* cloneable `hostname.if` file before it runs that file's commands:
`vifscreate()` at `netstart:107-128` — "Create interfaces for network
pseudo-devices referred to by hostname.if files" — where `ifcreate` is
`{ ifconfig $_if || ifconfig $_if create; }` (`netstart:96-105`), and the same
`ifcreate` is called again from `ifstart` at `netstart:177`. `awg-quick` never
adopts an existing interface: it refuses only one that already carries **this
config's** ownership marker (`awg-quick: <config>`, or the retired tool's
`wg-quick: <config>`) with `<config> already exists as <iface>` (exit 5), and
otherwise creates the lowest free `awgN`. An interface with no marker is simply
skipped.

So a `!awg-quick up vpn` line does not fail: it meets the unmarked interface
netstart has just created and builds the tunnel on the **next free name**. With
`hostname.awg0` present, the tunnel comes up on **awg1**; the operator's pf
rules, `ifconfig awg0 down`, and anything else naming `awg0` then point at the
wrong interface — the empty one netstart made. Starting the same command from
`/etc/rc.local` lands on `awg1` for the same reason when the hostname file is
present, because netstart has already created `awg0`.

The retired bash tool behaved differently and its `already exists` refusal is
easy to misread: `get_real_interface` treated an interface whose **name** equalled
the config name as an existing instance, and otherwise matched the `wg-quick:`
marker; `add_if` also adopted an interface when `ifconfig <name> create`
answered `File exists`. The refusal in `cmd_up` therefore fired for a second
`up` of the same config — by name or by marker — never as a check of whether
netstart, rather than itself, had created the interface.

Nothing in this tree ships a boot hook: `install.sh` never writes
`/etc/hostname.<if>` (`grep -n 'hostname\.' install.sh` returns nothing), so
the file is operator configuration.

Observed on the test VPS (OpenBSD 8.0 amd64) on 2026-12-08 during
the v0.5.0-rc2 cycle. The host carried `/etc/hostname.awg0` (35 bytes, mode
0600, written 2026-12-04) and the tunnel was down after the reboot: `awg0`
existed but was empty — `mtu 1420`, `awgversion legacy`, no address, no peers —
and `sh /etc/netstart awg0` printed `awg-quick: 'awg0' already exists as
'awg0'`. That line is the retired tool's same-config refusal, reached through
its *name* branch: the config was named `awg0` and an interface named `awg0`
existed, so the tool refused before `add_if`. It does not show a marker on
netstart's interface, and it is not a refusal of an unmarked interface by any
other name. `ifconfig awg0 destroy && awg-quick up awg0` restored the tunnel
(`awgversion 3.1`, an address, two peers) because the instance was gone by then.
The hostname file's own content was **not read** in that session; only
its size, mode and date are recorded, so no line is quoted from it. The raw
transcript of the measurement is in the development repository (§5 of that
pass's report), not shipped in this tree.

*Remedies:* do not put a `!awg-quick` line in a `hostname.if` file. Either
remove the `hostname.if` file and keep only the `/etc/rc.local` line
(`awg-quick up vpn`), or keep `hostname.if` with plain `ifconfig` parameters and
no `!awg-quick` line, which is the form `docs/INSTALL.md` §7.4 describes and
which netstart can drive itself. Bringing the tunnel up after boot, when no
hostname file for it exists, is the third form that works.

*Not claimed:* this does not affect a host with no `hostname.if` file for the
interface; the installer is not involved; and nothing in this tree ships a boot
hook. The finding is a property of the OpenBSD construction meeting this tool's
allocation rule; the rule itself (lowest free `awgN`, never adopt) is
deliberate.

### KI-28

**`syspatch -l` reports kernel errata as installed on a custom AWG.MP host
although the custom kernel does not contain them.**
**Severity:** medium · **Status:** documented; procedure + `awg-dev errata` check

On a test OpenBSD 8.0 host, a custom AWG.MP kernel was built from the
8.0 release `sys.tar.gz`. `syspatch -l` listed patches 001-035 as installed
because `/var/syspatch` recorded them from an earlier GENERIC kernel, while
the custom kernel build contained none of the kernel errata changes and
`/usr/src/sys` held the vanilla release sources. `syspatch -c` listed the
unapplied errata. Reading the installed list as proof that the custom kernel
is patched is therefore wrong; the installer does not apply errata and
`syspatch` is not changed by this entry.

*Why:* `syspatch` records and applies binary patches against the stock
GENERIC system independently of what a custom kernel was built from in
`/usr/src/sys`. A subsequent custom build from an unpatched source tree lacks
the kernel errata even when the record lists them.

*What to do:* do not conclude a custom host is patched from `syspatch -l`.
Fold kernel errata into the source tree before building AWG.MP; apply kernel
errata only through the signature-verified source-patch route, rebuild via
`install.sh` and reboot, and handle userland errata separately from
signature-verified `syspatch` binary tarballs or source builds. Follow the
`Custom kernel and syspatch` procedure in
[`RUNBOOK-security-updates.md`](RUNBOOK-security-updates.md) and record the
applied errata ids and host results.

*What the repo provides:* the 8.0 errata review register in
[`UPSTREAM-TRACKING.md`](UPSTREAM-TRACKING.md) and the procedure above,
including `awg-dev errata --tree /usr/src --check
<dir-with-patch-sig-files>` in the development repository (private). The
installer does not apply errata and `syspatch` is not changed.

## Standing limitations

Carried from the release notes and not resolved by any pass on record:

- Peer-list replacement is **non-atomic**: a failed replacement can destroy the
  previous peers (accepted limitation, `docs/SECURITY-AUDIT.md` AWG-020 family).
- Recovery after a failed `up` is a **bounded snapshot** — address list, MTU and
  link flag. It does not restore the peer list, other routes, or IPv6 address
  flags and lifetimes.
- Config hooks intentionally run **privileged shell code**: treat a config file as
  a root program and only load configs you trust.
- `getline` reallocation and stdio can retain **secret copies** even though the
  live buffer is wiped.
- `/bsd` is rewritten by KARL relinking **during the boot that loaded it**, so an
  on-disk kernel hash is comparable only within one boot — and it can change again
  later in the same boot, so a hash change alone is not evidence of a second boot.
- The installer's `ENV:` build transport is a general shell-string grammar; its
  only call site passes a `mktemp -d` path, and the installer refuses to run as a
  non-root caller, so it is not a privilege boundary today. A future caller with a
  filename-derived value would inherit a quoting hazard.

## Not run

These are coverage gaps, not failures and not passes. Each one is stated as
*not run* wherever the project makes a claim.

| Area | Status | What would close it |
|---|---|---|
| Kernel ring-full drop race fix and handshake admission lock (v0.6.5) | **not run** (static review only) | The `t_drop`/`t_done` publication order under `serial->q_mtx` and the `sc_hs_mtx` bucket lock were reviewed statically; reproduce the ring-full RX/TX race under load on a native OpenBSD 8.0 kernel with the fix and confirm no write into a dequeued mbuf and no stale tag |
| Throughput / any benchmark | **not run** | Repeated TCP/UDP, latency, loss and CPU measurements on a recorded resource profile. Interface byte counters are totals and a single-request elapsed time is not a rate — neither may be quoted as a figure |
| Soak, leak-freedom, long-run stability, multiple peers | **not run** | One tunnel, both directions, hash-verified transfers in a loop for hours, with counter and memory sampling |
| A second concurrent client, a second OS, a second carrier | **not run** | One more device on any profile; the cheapest widening left |
| Windows client, Linux kernel-module client | **not run** | Endpoints that do not exist in this pass |
| Upload beyond one object | **not run** | One 418 413-byte object was received at exactly that length and hashed **on the server only**; a client-side hash and a sustained transfer are both open |
| Client-side IPv6 egress through the tunnel | **not run** as receipt-backed coverage | The 2026-12-03 session records IPv4 **and** IPv6 egress for that one client on that one runtime-only configuration, bounded in its own text. Nothing shows a second client, or any persistent configuration, obtaining IPv6 through the tunnel — treat IPv6 tunnel traffic as experimental |
| Full-tunnel NAT path and resolver behaviour on the candidate | **not run** | The acceptance client was narrowed to split tunnel with no `DNS` line; a full-tunnel client with a resolver through the tunnel is open |
| MTU matrix | **not run** | Two data points exist (1280 stalls under that profile, 1200 works); build the matrix around the KI-06 formula |
| Roaming, NAT rebinding, rekey timing, loss and reordering | **not run** | A lab matrix covering each dimension at the final pin |
| Rewritten `awg-quick` remaining matrix | **not run** | The 2026-12-22 lab VM cycle ran IPv4 with the endpoint inside `AllowedIPs`: the endpoint host route, the route monitor's restore after deletion, and the pid file/process cleanup by `down` were exercised. Still open on a kernel: an IPv6 `Address` with `::/0`, `resolv.conf` compared before/after a `resolvd` pass, and the rollback paths (exit 6/7) |
| The config-path ancestor walk on a real host | **not run** | The walk is covered by unit and exec tests (`AncestorWalk`, `AncestorWalkExec`); the native run that proved it belonged to the retired bash tool (`docs/SECURITY-AUDIT.md` AWG-013), not to this one. Close it by running `up` against a root-owned 0600 config under a group-writable directory as root: expect exit 2 and nothing created |
| The legacy `wg-quick:` marker on a live interface | **not run** | Unit and exec tests cover `show`/`down` against a legacy-marked interface, and `up`'s refusal; no native interface carried the retired tool's marker during the 2026-12-08 cycle, which ran after the swap. Close it by creating `awg3` with `description "wg-quick: <name>"` and running `show` and `down` |
| `make check` on OpenBSD | **not run** | Stage `python3` offline on a native guest and run the suite |
| `make check-vm` negative gates at the final pin | **not run** | Re-run the four scripted gates (smoke, wire, matrix, stress) on the final-pin guest; the last captures are from an older lab build |
| Native `--rollback` round trip on a real host from a shipped archive | **not run** | Rollback itself has been exercised on the local candidate (two disposable guests — see KI-19, where `awg-quick` survived a rollback to `GENERIC.MP#84`), but never on a real host from a shipped archive. In the 2026-12-08 cycle the rollback pair was present and unused throughout: the cycle ran `--uninstall`, not `--rollback`, and that leg returned 0. Close it by running install → `--rollback` → boot into the previous AWG generation with a fresh SSH session on a real host |
| Native install on a custom disk layout with no default `/usr/src` mount or directory | **not run** | KI-21 was verified through signed fetch and build entry with a missing redirected parent; the stock installation separately verified the existing, empty `/usr/src` mount |
| Native `awgctl` pledge and unveil behaviour | **not run** | Run `awgctl` under its real pledge set on the installed kernel and record the refusals |
| Native install → rollback on the published tag | **not run** | No tagged artifact has had its rollback leg exercised on a real host. The 2026-12-22 lab VM cycle ran a fresh full install and `--rollback` to the stock baseline on an unshipped candidate |
| Post-boot on-disk kernel integrity on the VPS | **not verified** | Needs a privileged console |
| `pfctl -f` reload of the generated packet filter | **not run** | The generated files are parsed with `pfctl -nf` (rc 0 on the candidate) but never loaded; ordering and NAT behaviour under a live ruleset are open |
| Hostname endpoint following the first tunnel `Address` family | **not run** | Pair a hostname endpoint with an opposite-family tunnel address and verify the resolved endpoint and traffic |
| `amneziawg-go` at this pin | **not re-run** | A historical narrow pass is on record in `docs/ENGINEERING-REPORT.md` §11.3; re-run the pinned Go endpoint against the final pin |
| Go `awg-config-gen`: key order of the manifest on stdout | **fixed** | The Go port emitted the same JSON values in struct order while the Python oracle emits alphabetically sorted keys (`ensure_ascii=True`). The Go encoder now round-trips through a generic document, sorts object keys and escapes non-ASCII like Python; pinned by `internal/configgen/manifest_order_test.go`. |
| Go port: `awg-quick --version` | **documented divergence** | A Go-only subcommand (`awg-quick (go)`); the Python tool refuses it as an unknown subcommand. `tests/parity/cases/10-quick-version.sh` asserts the difference instead of normalising it. It is no longer what the installer verifies — see the next row |
| Go port: `awg-setup` `--version` | **fixed** | `awg-setup --version` now prints `awg-setup -- first-device wizard for AmneziaWG on OpenBSD (IPv4 split). (go)` and exits 0, matching the other two Go tools; covered by `cmd/awg-setup/main_test.go`. `install.sh` still verifies all tools with `--help`, which remains valid. |

## Go port: the `internal/quick` planning layer (S1a)

`internal/quick` is the Go port of the *decision* half of `sbin/awg-quick`:
config-path resolution, the ownership markers, interface allocation, MTU
derivation, the route set of §6 steps 9 and 10, the ordered plan with its undo
descriptors, and `show`. It performs no I/O and imports no effectful package,
and its plan and `show` output are pinned against the Python file by a
differential golden (`internal/quick/testdata/parity.json`, produced by
`awg-dev golden quick-plan`).

**No behavioural divergence from the oracle is open in the ported surface.** The
rows below are the places where the *specification* and the oracle disagree —
the oracle won, because `docs/GO-PORT.md` §5 makes the Python file the parity
oracle — plus the two inputs on which the Go port is deliberately different.

| # | Where | Observation | Standing |
|---|---|---|---|
| Q-01 | spec §6 step 8 vs `plan_apply` | The spec makes the `route -n get <endpoint>` read an unconditional step. The oracle plans it only when a §6 step 10 host route will need the gateway, so a config whose endpoints are outside `AllowedIPs` never reads the routing table. The port follows the oracle: a passive lookup must not invent a failure path the config does not have. | **documented**; the spec sentence is the item to correct |
| Q-02 | spec §5 vs `resolve_endpoints` | The spec says the chosen address "appears in the `[#]` trace". The oracle records the choice on the peer (`endpoint_note`, "name resolved to ip:port") and never prints it: no plan step carries it, and the trace is built from step descriptions only. The port follows the oracle; the choice is visible in the `awgendpoint <ip> <port>` argv the peer step carries. | **documented**; a trace line would be a spec change, not a port fix |
| Q-03 | spec §9 vs §7 and `_restore_dns` | §9's list of what `down` leaves behind says "the DNS backup (restored and removed with it)", which contradicts itself. §7 and the oracle restore the backup over `/etc/resolv.conf` and remove it, keeping it only when the restore itself fails. The port follows §7. | **documented**; §9's clause is the wording to fix |
| Q-04 | `parse_ifconfig` (port only) | A malformed `ifconfig` block — `awgpka` with no value, an `awgendpoint` with no port — makes the Python parser raise `IndexError` and `show` print a traceback. The Go port ignores that field and prints the rest of the block. `ifconfig(8)` cannot produce the input; the difference is a crash replaced by a shorter block. | **documented**, accepted |
| Q-05 | spec §2 vs `resolve_config_path` (port only, kept) | A bare name always gains the `.conf` suffix, so `awg-quick up awg0.conf` resolves to `/etc/amnezia/amneziawg/awg0.conf.conf` and is refused with exit 2 naming that path. The spec's bare-name row does not say what a name that already carries the suffix does. The port keeps the oracle's behaviour: silently repairing an operator's argument would be a divergence. | **documented**, accepted |

## Go port: `awg-quick` execution and CLI (S1b)

The execution half — `internal/quick`'s host probe and plan runner,
`internal/awgsys`'s `System` as the only effectful package, and the
`cmd/awg-quick` dispatch — now behaves like `sbin/awg-quick` for every case the
differential harness can reach without root: `tests/parity/run-parity.sh`
reports **21 of 21 cases PASS** across the three pairs (10 `awg-quick`, 7
`awg-config-gen`, 4 `awg-setup`), and the one non-pass this page used to record
was E-01 below (a deliberate addition, not a port bug). The rows here are the
behavioural differences that remain, all of them either mandated by this stage's
card or forced by the facade's surface.

| # | Where | Observation | Standing |
|---|---|---|---|
| E-01 | `cmd/awg-quick` `--version` | The Go `awg-quick` accepts `--version` and prints `awg-quick -- independent AmneziaWG tunnel configurator. (go)` with exit 0. The Python file has no such flag and refuses it as an unknown subcommand (exit 1), which is what parity case `10-quick-version` still documents — the case therefore reports `fail-expect` (the harness's own class for "the reference side did not produce the documented exit"), not `fail-diff`. `docs/GO-PORT.md` §5 allows the ` (go)` banner suffix; the flag itself is the stage card's decided addition and is absent from the usage block, so `-h` stays byte-identical. | **documented**; case 10 is the item to update when the cutover card makes `--version` part of the contract |
| E-02 | §13 item 8, the route monitor | The Go port now starts the same detached monitor as the oracle: `up` re-executes the same binary in a hidden mode, writes `/var/run/awg-quick-monitor.<iface>.pid`, and the child reads `route -n monitor`. Both the oracle and the port now match a whole monitor record (the `RTM_*` header and the later sockaddrs line that names `default` or the endpoint), not a single line: OpenBSD prints those on separate lines. The monitor re-installs the step-10 endpoint host route on a default/endpoint route change, exits when the interface disappears, and removes its pid file. `down` stops it through `ps` + `SIGTERM`. Failure to start remains warn-and-continue. | **fixed**; covered by `internal/quick/exec_test.go` (`TestRunRouteMonitorMatchesMultilineRecord`) and native VM execution (host route restored after deletion) |
| E-03 | every `Exec`, `internal/quick/run.go` | Each command the tool itself runs gets a 30-second deadline (`DefaultTimeout`); the oracle waits on `communicate()` with no bound and can hang on a wedged `ifconfig`. A timeout is reported as `127` with `<argv0>: timed out after 30s`, in the same shape the oracle uses for a command it could not start. Config hooks are exempt and keep the oracle's unbounded wait: they are operator code, and a hook that waits on a network the tunnel has not brought up yet must not be killed. | **documented**, accepted (a port that can hang forever is not an improvement) |
| E-04 | §7 DNS backup, `dnsBackup` | The Go port now writes the resolver backup through `CreateExclusive` (`O_CREATE|O_EXCL`) on the `awgsys.System`/`Recording` facade, so an existing backup can never be overwritten, even if another process creates it between the §7 preflight and the backup step. The preflight remains as a friendlier early refusal. | **fixed**; covered by `internal/quick/exec_test.go` (`TestDnsBackupUsesCreateExclusive`) |
| E-05 | §4.1 the private copy, `LoadConfig` | The spec asks for the config to be copied to a `0600` file in a private directory before it is parsed, and the oracle does exactly that (and removes it on every exit path). The port reads the file once into memory and parses that copy: the property the paragraph exists for — the operator's file is never re-opened after acquisition, and nothing in the source tree or `/tmp` is created — holds by construction, and there is no temp file to leak on a signal. | **documented**, deliberate |
| E-06 | §5 endpoint resolution, `Prober.Candidates` | A failed lookup reports the Go resolver's reason. The oracle prints getaddrinfo's `strerror`, which differs between glibc and OpenBSD and which the Go resolver never produces. The two shapes that matter are mapped to the strings getaddrinfo would have printed (`Name or service not known` for "not found", `Temporary failure in name resolution` for a timeout); anything else is reported as Go said it. The refusal's shape — `<file>: <endpoint>: cannot resolve endpoint <host>: <reason>`, exit 4 — is identical. | **documented**, accepted |
| E-07 | the doas re-exec, `MaybeReexec` | Re-executing through `doas(1)` needs the process image replaced, and `internal/awgsys` deliberately has no such call: `syscall.Exec` in `internal/quick/run.go` is the one process-image OS call outside the facade. The route-monitor launch uses the new facade (`StartDetached`, `Terminate`, `OpenStream`); `os.Executable` supplies its path. The argv it execs is the oracle's: `[doas, <this binary>, up\|down, <config>]`, and `AWG_QUICK_NO_REEXEC=1` skips it. | **documented**; a `System.Replace` method would move it behind the facade |
| E-08 | `stop_monitor` on `down` | Fixed with E-02: `down` reads the pid file, checks the command line with `ps`, sends `SIGTERM` and removes the pid file; a stale pid file whose pid names another process is removed without a signal. | **fixed** |
| E-09 | the 4096-byte physical-line gate | The bash `awg-quick` refused a config whose *physical* line exceeded 4096 bytes (`[[ ${#line} -le 4096 ]]`) — a guard against reading a huge file line by line, never a rule in `AWG-QUICK-SPEC.md`. The Python oracle dropped it when bash left at v0.5.0, and neither it nor the port has it, so no behaviour differs *between the two implementations*; the guard simply stopped existing two cuts ago. What the port does bound is the value: a typed field over 4096 bytes is refused and named. Porting `tools/tests/fuzz_config_harness.py` surfaced this — its boundary rows (4095/4096/4097) asserted a rule with no live implementation — and the rows were replaced by the completeness case (one 1 MB `Address` line must still split into every entry). | **documented**; a spec change, not a defect, if the limit is wanted back |

## How to report

Open a private security advisory for anything that panics the kernel, corrupts
data, or is reachable from the network without authentication — see
[`SECURITY.md`](../SECURITY.md). Ordinary functional and documentation defects
are welcome as public issues; quote the KI id from this page so the receiver
knows whether the finding is already tracked.
