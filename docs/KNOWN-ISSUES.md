# Known issues and limitations

The consolidated public list of open defects, documentation gaps and untested
areas, as of 2026-12-04. Each entry states what was observed, how much it hurts,
whether a workaround exists, and what would close it.

This page is not a security advisory. Memory-safety bugs, panics and remote
denial of service go through the private channel in [`SECURITY.md`](../SECURITY.md)
and appear here only as an observable symptom plus an operator workaround — never
as a trigger, a reproduction recipe or an internal mechanism.

**Three revisions are in play, and the difference decides what a status means.**

| Handle | Revision | Standing |
|---|---|---|
| Published release | tag `v0.4.0`, commit `95573ed`, `main` | the latest stable tree; **open** below means open here |
| Maintenance candidate | runtime tested at commit `476af82` | `v0.4.0` plus the KI-01/KI-02/KI-03 repairs and the generator/guide work; **not a tagged release**. Clean native installation was verified on this runtime ([record](evidence/2026-12-04-native-acceptance/README.md)) |
| 2026-12-03 field revision | the revision named in [`docs/evidence/2026-12-03-netcup/`](evidence/2026-12-03-netcup/README.md) §2 | built on `v0.3.0` plus local repairs; not published; one mobile client on one VPS |

Where a row says *repaired in the candidate*, the maintenance candidate contains
the fix and `v0.4.0` is still affected. Where it says *fixed in `v0.4.0`*, the
published tag carries the fix.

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
| **open** | present in the published `v0.4.0`, no published fix |
| **fixed in `v0.4.0`** | repaired in the published tag |
| **repaired in the candidate** | repaired in the unpublished local candidate only; still open in `v0.4.0` |
| **documented** | behaviour is intended or accepted; the page now says so |
| **fixed** | closed, with the closing change named |
| **not run** | no evidence either way — a coverage gap, not a pass |

## Summary

| ID | Sev | Status | One line |
|---|---|---|---|
| [KI-01](#ki-01) | medium | repaired in the candidate | `awgctl` does not compile under `-Werror` on OpenBSD 8.0, so `v0.4.0` cannot be installed with `--all` |
| [KI-02](#ki-02) | medium | repaired in the candidate | `install.sh` cannot find the `awgctl` binary it just built |
| [KI-03](#ki-03) | low | repaired in the candidate | Build artifacts are tracked in the release and hijack the object directory |
| [KI-04](#ki-04) | medium | fixed in `v0.4.0` | `awgctl show` on a configured interface could terminate abnormally |
| [KI-05](#ki-05) | low | open | `install.sh --rollback` prints an empty warning and the wrong banner |
| [KI-06](#ki-06) | low | open (docs) | MTU guidance that omits the content-padding term: a tunnel connects and then stalls |
| [KI-07](#ki-07) | low | open (docs) | A shared resolver needs its `:53` pass **above** the per-peer block |
| [KI-08](#ki-08) | low | documented | A client file carrying `Version` is refused by the client |
| [KI-09](#ki-09) | low | fixed | The v0.3.0 release notes understated what ships |
| [KI-10](#ki-10) | low | documented | A green host suite is not target-OS validation |
| [KI-11](#ki-11) | low | fixed (#7) | 11 traceability-matrix anchors pointed at release-note lines they no longer described |
| [KI-12](#ki-12) | medium | fixed (#10) | The citation gate failed on identifiers from the preparation repository |
| [KI-13](#ki-13) | medium | repaired in the candidate | The installer rejected a stock `/usr/src` as group-writable, blocking the manual-source first install |
| [KI-14](#ki-14) | medium | repaired in the candidate | `--all` failed inside the `awgctl` build when the checkout was not traversable by `_awgbuild` |
| [KI-15](#ki-15) | medium | open | `awgctl up` refuses the versionless 3.1 configs the generator writes |
| [KI-16](#ki-16) | low | fixed (docs) | The verification step documented `grep -c awgkey` = 3; the built binary gives 4 |
| [KI-17](#ki-17) | low | open | The generator emits a duplicated `DNS` value for a single `--dns` |
| [KI-18](#ki-18) | low | documented | `--check` is "read-only" for the system but still takes the install lock and allocates a generation |
| [KI-19](#ki-19) | low | documented | `--rollback` leaves `awg-quick` and configs in place |
| [KI-20](#ki-20) | low | fixed | Four tracked `.tmp.<pid>` files shipped since v0.2.1-rc1 |
| [KI-21](#ki-21) | medium | repaired; native fetch/build entry verified | A first install aborted when a redirected or custom extraction parent did not exist yet |
| — | — | not run | Everything under [Not run](#not-run) below |

## Open defects

### KI-01

**`awgctl` does not compile on OpenBSD 8.0 under the project's own warning flags.**
**Severity:** medium · **Status:** repaired in the candidate, open in `v0.4.0`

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
**Severity:** medium · **Status:** repaired in the candidate, open in `v0.4.0`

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
**Severity:** low · **Status:** repaired in the candidate, open in `v0.4.0`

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
**Severity:** low · **Status:** open (`v0.4.0` and the candidate)

Behaviour is correct in both cases; only the output is wrong.

1. The relink warning interpolates an empty value:
   `WARNING: generation 1 recorded relink objects but  is missing —`. The action
   itself is right — the now-mismatched relink objects are removed.
2. After a successful rollback to the stock kernel the script still prints
   `REBOOT REQUIRED to load the AWG kernel` and tells you to verify an `AWG.MP`
   kernel. After a rollback you should verify the **stock** kernel.

*Workaround:* after a rollback, check `uname -v` — it should report
`GENERIC.MP`, not `AWG.MP`. The candidate acceptance saw exactly this banner on a
correct rollback.
*What would close it:* fix the two messages.

## Documentation gaps that bite real users

These are not code defects. They are published instructions that lead a careful
operator into a failure that looks like something else.

### KI-06

**The MTU guidance has to include the content-padding term.**
**Severity:** low · **Status:** open (documentation); the README now derives the
MTU, the deployment walkthrough still hard-codes an MSS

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
*What would close it:* the same note in the deployment walkthrough's MSS
fragment and troubleshooting table.

### KI-07

**A shared resolver needs its `:53` pass rule evaluated before the per-peer block.**
**Severity:** low · **Status:** open (documentation)

If the host blocks the tunnel's private ranges with a `quick` rule and the
resolver is reachable on one shared address, the resolver's `:53` pass must be
evaluated **before** that block: under `quick`, the ordering decides. Observed on
a real host — the block matched first and dropped every DNS query while the
handshake completed and pings answered. That looks exactly like "the VPN connects
but nothing loads". The generated packet-filter snippet orders the resolver pass
first; the deployment walkthrough's fragment still carries no resolver rule.

*Workaround:* put the resolver `pass` rules directly after the `scrub` lines and
above every per-interface `block quick`.
*What would close it:* add the resolver pass and the ordering note to the
deployment walkthrough's fragment.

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

The Linux-host suite is green at `v0.4.0` (488 tests) and at the candidate
(510 tests, 2 skipped), including the citation gate (KI-12) and the publish
scan — and it has **never** been executed on OpenBSD, the OS it targets. An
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

`tools/check-citations.py` reported 188 problems at the tag, then 83 once it was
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
guests ([record](evidence/2026-12-04-native-acceptance/README.md)). They are
against the candidate, not against `v0.4.0`; two of them the candidate shares
with the tag (the trust check and the lock write are unchanged code).

### KI-13

**The installer rejects a stock `/usr/src` as group-writable.**
**Severity:** medium · **Status:** repaired in the candidate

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
**Severity:** medium · **Status:** repaired in the candidate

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
**Severity:** medium · **Status:** open

`tools/awg-config-gen` deliberately never writes `Version` so that third-party
clients accept the client half (KI-08). `awgctl` defaults to
`AWG_VERSION_LEGACY` when the key is absent and then aborts on the 3.1 fields:
`awgctl: Version = legacy, but AmneziaWG 3.1 parameters are set`, rc 2.
`awg-quick` handles the identical file and applies `awgversion 3.1` plus the
parameters. On the acceptance both ends were brought up with `awg-quick`;
`awgctl` was used for its read-only status surface only.

*Workaround:* bring generated configs up with `awg-quick`. Add `Version = 3.1`
only for a server-side file that will never be handed to a client app — and then
keep it away from clients (KI-08).
*What would close it:* infer the version from the presence of 3.1 fields in
`awgctl`, as `awg-quick` does.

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
**Severity:** low · **Status:** open

With one `--dns`, the client file carries `DNS = 10.8.0.1, 10.8.0.1`
(`tools/awg-config-gen`, the `self.dns * 2` expression when exactly one entry is
given). Clients accept it and no test covers it. It is cosmetic in practice, but
it looks like a bug in generated configs and should either be dropped or
documented as intentional.

*Workaround:* none needed; a duplicated value resolves the same way.
*What would close it:* emit the list once, or document why it is doubled, and add
the test.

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
containing `sha256-old  /bsd`, have been in the tree since `ec16a75`
(v0.2.1-rc1) and were present at `v0.4.0` too. They are leftover scratch from a
manual checksum step, not build inputs; nothing in the tree reads them.

*Closed by:* deleting the four files. A tree at `v0.4.0` still contains them.

## Finding from the review of the direct-install candidate (2026-12-04)

This one came from the code review of the candidate, not from the guest run above
— and no guest run on record would have caught it, because the acceptance plan
installs the `src` sets and this path only appears when they are absent.

### KI-21

**A first install stopped before creating the extraction parent, because a log
line probed a path that does not exist yet.**
**Severity:** medium · **Status:** repaired in the candidate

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
*Native verification:* On OpenBSD 8.0 amd64, runtime `299263b` created the
missing redirected parent, fetched and signature-verified `sys.tar.gz`, and
started the unprivileged build. The stock layout was separately verified through
installation, boot and rollback. The redirected run verifies this fix at the
fetch/build boundary, not a second end-to-end installation or a host without
the default `/usr/src` mount.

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
| Throughput / any benchmark | **not run** | Repeated TCP/UDP, latency, loss and CPU measurements on a recorded resource profile. Interface byte counters are totals and a single-request elapsed time is not a rate — neither may be quoted as a figure |
| Soak, leak-freedom, long-run stability, multiple peers | **not run** | One tunnel, both directions, hash-verified transfers in a loop for hours, with counter and memory sampling |
| A second concurrent client, a second OS, a second carrier | **not run** | One more device on any profile; the cheapest widening left |
| Windows client, Linux kernel-module client | **not run** | Endpoints that do not exist in this pass |
| Upload beyond one object | **not run** | One 418 413-byte object was received at exactly that length and hashed **on the server only**; a client-side hash and a sustained transfer are both open |
| Client-side IPv6 egress through the tunnel | **not run** as receipt-backed coverage | The 2026-12-03 session records IPv4 **and** IPv6 egress for that one client on that one runtime-only configuration, bounded in its own text. Nothing shows a second client, or any persistent configuration, obtaining IPv6 through the tunnel — treat IPv6 tunnel traffic as experimental |
| Full-tunnel NAT path and resolver behaviour on the candidate | **not run** | The acceptance client was narrowed to split tunnel with no `DNS` line; a full-tunnel client with a resolver through the tunnel is open |
| MTU matrix | **not run** | Two data points exist (1280 stalls under that profile, 1200 works); build the matrix around the KI-06 formula |
| Roaming, NAT rebinding, rekey timing, loss and reordering | **not run** | A lab matrix covering each dimension at the final pin |
| `make check` on OpenBSD | **not run** | Stage `python3` offline on a native guest and run the suite |
| `make check-vm` negative gates at the final pin | **not run** | Re-run the four scripted gates (smoke, wire, matrix, stress) on the final-pin guest; the last captures are from an older lab build |
| Native `--uninstall` round trip | **not run** | install → upgrade → uninstall → stock boot with a fresh SSH session. `--rollback` is proven on the candidate; `--uninstall` is not exercised anywhere |
| Native install on a custom disk layout with no default `/usr/src` mount or directory | **not run** | KI-21 was verified through signed fetch and build entry with a missing redirected parent; the stock installation separately verified the existing, empty `/usr/src` mount |
| Native `awgctl` pledge and unveil behaviour | **not run** | Run `awgctl` under its real pledge set on the installed kernel and record the refusals |
| `awgctl up` (the write path) | **not run** | Only `show`/`show -j` were exercised; `up` is additionally blocked on 3.1 configs by KI-15 |
| Native install → rollback on the published tag | **not run** | Proven on the local candidate (two disposable guests); `v0.4.0` cannot reach that point until KI-01 is published |
| Post-boot on-disk kernel integrity on the VPS | **not verified** | Needs a privileged console |
| `pfctl -f` reload of the generated packet filter | **not run** | The generated files are parsed with `pfctl -nf` (rc 0 on the candidate) but never loaded; ordering and NAT behaviour under a live ruleset are open |
| Hostname endpoint following the first tunnel `Address` family | **not run** | Pair a hostname endpoint with an opposite-family tunnel address and verify the resolved endpoint and traffic |
| `amneziawg-go` at this pin | **not re-run** | A historical narrow pass is on record in `docs/ENGINEERING-REPORT.md` §11.3; re-run the pinned Go endpoint against the final pin |

## How to report

Open a private security advisory for anything that panics the kernel, corrupts
data, or is reachable from the network without authentication — see
[`SECURITY.md`](../SECURITY.md). Ordinary functional and documentation defects
are welcome as public issues; quote the KI id from this page so the receiver
knows whether the finding is already tracked.
