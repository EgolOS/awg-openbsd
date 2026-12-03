# Known issues and limitations

The consolidated public list of open defects, documentation gaps and untested
areas, as of 2026-12-03. Each entry states what was observed, how much it hurts,
whether a workaround exists, and what would close it.

This page is not a security advisory. Memory-safety bugs, panics and remote
denial of service go through the private channel in [`SECURITY.md`](../SECURITY.md)
and appear here only as an observable symptom plus an operator workaround — never
as a trigger, a reproduction recipe or an internal mechanism.

**Two revisions are in play, and the difference matters.** The published tag is
`v0.3.0` (`deab108a`), which is `main`. The 2026-12-03 field pass ran a locally
prepared revision that carries the build repairs and one `awgctl` fix; it is
identified in [`docs/evidence/2026-12-03-netcup/`](evidence/2026-12-03-netcup/README.md)
§2 and is **not published**. Where a row says *fixed locally*, the fix exists only
in that unpublished revision and `v0.3.0` is still broken.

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
| **open** | present in the published `v0.3.0`, no published fix |
| **fixed locally** | repaired in the unpublished revision above; still broken in `v0.3.0` |
| **not run** | no evidence either way — a coverage gap, not a pass |

## Summary

| ID | Sev | Status | One line |
|---|---|---|---|
| [KI-01](#ki-01) | medium | fixed locally | `awgctl` does not compile under the project's own `-Werror` on OpenBSD 8.0, so `v0.3.0` does not build on its target OS |
| [KI-02](#ki-02) | medium | fixed locally | `install.sh` cannot find the `awgctl` binary it just built |
| [KI-03](#ki-03) | low | fixed locally | Build artifacts are tracked in the release and hijack the object directory |
| [KI-04](#ki-04) | medium | fixed locally | `awgctl show` on a configured interface can terminate abnormally |
| [KI-05](#ki-05) | low | open | `install.sh --rollback` prints an empty warning and the wrong banner |
| [KI-06](#ki-06) | low | open (docs) | The published README's MTU formula omits the content-padding term: a tunnel connects and then stalls |
| [KI-07](#ki-07) | low | open (docs) | A shared resolver needs its `:53` pass **above** the per-peer block, or DNS is silently dropped |
| [KI-08](#ki-08) | low | documented | A client file carrying `Version` is refused by the client |
| [KI-09](#ki-09) | low | open (docs) | The v0.3.0 release notes understate what ships |
| [KI-10](#ki-10) | low | open (docs) | The v0.3.0 release notes overstate the scope of the green `make check` run |
| [KI-11](#ki-11) | low | fixed (#7) | 11 traceability-matrix anchors pointed at release-note lines they no longer described |
| [KI-12](#ki-12) | medium | fixed (#10) | The citation gate failed on identifiers from the preparation repository |
| — | — | not run | Everything under [Not run](#not-run) below |

## Open defects

### KI-01

**`awgctl` does not compile on OpenBSD 8.0 under the project's own warning flags.**
**Severity:** medium · **Status:** fixed locally, open in `v0.3.0`

`sbin/awgctl/Makefile` sets `CFLAGS += -Wall -Wextra -Werror`. On the OpenBSD 8.0
compiler, `sbin/awgctl/awgctl.c` fails `-Wmisleading-indentation` at the
`SIOCSAWG` error-handling block in `cmd_up()`. The code is semantically correct;
the indentation misrepresents the block. `install.sh --all` stops here, so the
published release cannot be built on the platform it targets.

*Workaround:* **none for the release as a whole.** There is no supported way to
build the published tag end to end on OpenBSD 8.0; the repair is an indentation
fix and it is carried only in the locally prepared revision. `--tools-only`
followed by `--kernel-only` never reaches this step — `awgctl` is built only in
the `--all` path — and leaves a working `awg-quick` tunnel, but that routes around
the missing tool rather than building the release, and it has not been executed at
the published tag.
*What would close it:* publish the repair and re-run `install.sh --all` from the
published tag on a fresh disposable OpenBSD 8.0 guest.

### KI-02

**`install.sh` cannot find the `awgctl` binary it just built.**
**Severity:** medium · **Status:** fixed locally, open in `v0.3.0`

The `awgctl` step passes `OBJDIR=` and then requires `$AWGCTL_OBJDIR/awgctl` to
exist. `bsd.prog.mk` does not honour `OBJDIR=` for a standalone program build on
OpenBSD 8.0, so the program is left in the source directory and the installer
dies with `awgctl build produced no binary in <objdir>`. This is reached as soon
as KI-01 is worked around, which is why the two are usually seen together.

*Workaround:* **none that is documented.** This is reached as soon as KI-01 is
worked around, so the published tag cannot be installed in full (`--all`) on
OpenBSD 8.0 by any published route; the two-mode subset under KI-01 skips the
step instead of fixing it. The locally prepared revision relocates the artifact
before the installer's own existence check.
*What would close it:* the cleaner root fix is the `MAKEOBJDIR=` environment form
in the build helper rather than an `OBJDIR=` argument; publish it and re-run.

### KI-03

**Build artifacts are tracked in the release.**
**Severity:** low · **Status:** fixed locally, open in `v0.3.0`

`sbin/awgctl/obj/bsd` and `sbin/awgctl/obj/ifconfig` are tracked at the tag. When
present they hijack `.OBJDIR` for the standalone build, and build output left in
the tree can be swept into a later commit.

*Workaround:* moot until KI-01 and KI-02 are published; the tracked objects are
removed in the locally prepared revision.
*What would close it:* keep them untracked and add `make awgctl check
check-gitclean` to the release gate, so a dirty tree fails the build instead of
being committed.

### KI-04

**`awgctl show` against a configured interface can terminate abnormally.**
**Severity:** medium · **Status:** fixed locally, open in `v0.3.0`; reported
through the private channel per [`SECURITY.md`](../SECURITY.md)

Observed on a live tunnel during a data-plane pass: the management CLI terminated
abnormally instead of printing status. **The tunnel and its forwarding state were
unaffected**, the next invocation succeeded, and `ifconfig awg0` and
`netstat -in -I awg0` returned correct counters throughout. On the locally
prepared revision, 64 consecutive benign status calls returned success with no
abnormal termination — that is weight against the earlier rate, not a proof that
no other cause exists. No trigger, internal mechanism or reproduction is
published here.

*Workaround:* read interface and peer state with `ifconfig awg0` and
`netstat -in -I awg0` — both returned correct counters throughout the
observations, and the tunnel kept forwarding through and after the failure.
*What would close it:* publish the repair and re-run the status path from the
published tag.

### KI-05

**`install.sh --rollback` prints two wrong messages.**
**Severity:** low · **Status:** open (also present in the locally prepared revision)

Behaviour is correct in both cases; only the output is wrong.

1. The relink warning interpolates an empty value:
   `WARNING: generation 1 recorded relink objects but  is missing —`. The action
   itself is right — the now-mismatched relink objects are removed.
2. After a successful rollback to the stock kernel the script still prints
   `REBOOT REQUIRED to load the AWG kernel` and tells you to verify an `AWG.MP`
   kernel. After a rollback you should verify the **stock** kernel.

*Workaround:* after a rollback, check `uname -v` — it should report
`GENERIC.MP`, not `AWG.MP`.
*What would close it:* fix the two messages.

## Documentation gaps that bite real users

These are not code defects. They are published instructions that lead a careful
operator into a failure that looks like something else.

### KI-06

**The published MTU guidance omits the content-padding term.**
**Severity:** low · **Status:** open (documentation) — the corrected formula is in
this tree's README; the published tag's README and the deployment walkthrough
still carry the incomplete form

The README at the published tag states the rule correctly — `S4` and content
padding are added *outside* the tunnel MTU, so the datagram leaving the host is
`mtu + S4 + padding` bytes — but the worked formula it gives is
`MTU = 1420 − S4`, which drops the padding term, and the deployment walkthrough
hard-codes `match on awg scrub (max-mss 1380)`, derived from MTU 1420 with no 3.1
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
*What would close it:* the corrected formula is in this tree's README; the
deployment walkthrough's MSS fragment and troubleshooting table still need the
same note.

### KI-07

**A shared resolver needs its `:53` pass rule evaluated before the per-peer block.**
**Severity:** low · **Status:** open (documentation)

If the host blocks the tunnel's private ranges with a `quick` rule and the
resolver is reachable on one shared address, the resolver's `:53` pass must be
evaluated **before** that block: under `quick`, the ordering decides. Observed on
a real host — the block matched first and dropped every DNS query while the
handshake completed and pings answered. That looks exactly like "the VPN connects
but nothing loads". The published firewall fragment carries no resolver rule and
no ordering note.

*Workaround:* put the resolver `pass` rules directly after the `scrub` lines and
above every per-interface `block quick`.
*What would close it:* add the resolver pass and the ordering note to the
deployment walkthrough's fragment, and the symptom to its troubleshooting table.

### KI-08

**A client file carrying `Version` is refused by the client.**
**Severity:** low · **Status:** cause confirmed, documented

`Version` in `[Interface]` is this project's own key for `awg-quick`; it is not
part of the AmneziaWG client file format, and `tools/gen-config.sh` does not emit
it, so only hand-written and doc-following configs carry it. One third-party
AmneziaWG client refused to import a 3.1 file that carried `Version = 3.1`. A
controlled A/B settles the cause: two files differing **only** by that line —
same peer, same keys, same MTU, same resolver address — with the line the file
could not be added as a tunnel at all, without it the file was added and the
tunnel came up. That A/B is an import and connection test; it claims no traffic,
throughput or timing.

*Workaround:* never put `Version` in a file you hand to a client app. It is a
server-side `awg-quick` key, and it is optional there — `awg-quick` selects the
protocol from the fields present.
*What would close it:* nothing to fix in code; keep the README and the deployment
walkthrough explicit about it.

### KI-09

**The v0.3.0 release notes understate what ships.**
**Severity:** low · **Status:** open (documentation)

The "Known risks and untested areas" table in `docs/RELEASE-NOTES.md` says the
ship-list consistency check and the reproducible-archive tooling "exist only on
`e2/hygiene-r5`", that the Makefile "has no `check-repro`", and that
`check-gitclean` "is likewise not a target". All of that was true of the earlier
integration pin and was carried forward in error: at the release pin
`docs/SHIP-LIST.md`, `tools/tests/test_ship_list.py`,
`tools/{create,verify}-release-archive.sh`, `tools/test-reproducible-archive.sh`,
`docs/REPRODUCIBLE-RELEASE.md`, the `check-repro` target and the `check-gitclean`
target are all present. Understating what ships is also a defect.

*Workaround:* read the gate list in the README's *Development checks* table
rather than those two rows.
*What would close it:* correct the two rows in `docs/RELEASE-NOTES.md`.

### KI-10

**The green `make check` run is scoped to a different pin and a different OS.**
**Severity:** low · **Status:** open (documentation)

`docs/RELEASE-NOTES.md` states that `make check` passes on the Linux host the
candidate was prepared on. The green run (138 tests, 1 skipped) is recorded at
the earlier integration pin in its original environment, so the claim is scoped
to a different pin and a different environment than the one a reader reproduces.
At this tag the suite was red on a Linux host — 405 tests, 15 failures, 7 errors,
1 skipped — and the failing set was identical at the locally prepared revision,
so it was never a regression from the release work. Those failures are now fixed
at root cause (installer sandbox roots, the `make` shim's `OBJDIR`, the port
probe, the name-bound wording, the stale matrix anchors, and a real double free
in `awgctl show`): the suite is **488 tests, 0 failures, 0 errors, 2 skipped**.
**The suite has still never been executed on OpenBSD**, the OS it targets, and
`make check` is green as of v0.4.0, including the citation gate (KI-12).

*Workaround:* treat the host gate as a repo-consistency gate, not as target-OS
validation.
*What would close it:* run the suite on a native OpenBSD guest with `python3`
staged offline, and add the scope qualifier to the release notes.

### KI-11

**The traceability matrix's line anchors into the release notes are stale.**
**Severity:** low · **Status:** fixed (#7)

`make check-matrix` reports 11 problems at the published tag. Rows L-1 to L-10
and X-4 anchor individual lines of `docs/RELEASE-NOTES.md` (lines 58-67) and not
one of those lines shares a subject word with the row citing it, so every one of
the 11 anchors points at text it no longer describes. The same 11 problems surface
as four failures in `tools/tests/test_check_matrix.py`. Line-number anchors break
whenever the cited file is re-flowed, which is what a release-notes rewrite does.

*Workaround:* read the requirement rows themselves rather than the release-note
line numbers they cite.
*What would close it:* re-point the 11 anchors at the current lines, or stop
anchoring by line number so they cannot drift again.
*Closed:* all 11 anchors re-pointed at the lines they mean, and the three
negative controls in `tools/tests/test_check_matrix.py` now fail for the reason
they name.

### KI-12

**`make check` fails its citation gate against the published history.**
**Severity:** medium · **Status:** fixed (#10)

`tools/check-citations.py` reported 188 problems at the tag, then 83 once it was
measured on a complete clone: citations to commits that exist only in the private
preparation repository the release was made in, 8 citations to `reports/t_*.md`
that exist nowhere, and one `EXTERNAL-REFS.md` registry inconsistency. The
checker was right — a reader here cannot resolve those anchors — but two of the
three counts were measurement artifacts: a working copy with a broken object and
a CI checkout at depth 1, both of which make `git rev-parse` fail for commits
that do exist.

*Closed by:* four documents written in the preparation repository
(`RELEASE-NOTES.md`, `SECURITY-AUDIT.md`, `ENGINEERING-REPORT.md`,
`TRACEABILITY.md`) are declared in `docs/EXTERNAL-REFS.md` under
**Historical-provenance documents**. Their unresolvable citations are reported by
name as `h` and are never counted as current evidence; the declaration is
rejected unless the document itself says its identifiers come from the
preparation repository. Deleting the identifiers was tried and rejected: 92 of
those mentions name commits that *do* resolve here, so a mechanical pass would
have deleted the audit trail it was supposed to protect. CI now checks out full
history for this gate, and refuses to run it in a shallow clone.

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
| MTU matrix | **not run** | Two data points exist (1280 stalls under that profile, 1200 works); build the matrix around the KI-06 formula |
| Roaming, NAT rebinding, rekey timing, loss and reordering | **not run** | A lab matrix covering each dimension at the final pin |
| `make check` on OpenBSD | **not run** | Stage `python3` offline on a native guest and run the suite |
| `make check-vm` negative gates at the final pin | **not run** | Re-run the four scripted gates (smoke, wire, matrix, stress) on the final-pin guest; the last captures are from an older lab build |
| Native `--uninstall` round trip | **not run** | install → upgrade → uninstall → stock boot with a fresh SSH session |
| Native `awgctl` pledge and unveil behaviour | **not run** | Run `awgctl` under its real pledge set on the installed kernel and record the refusals |
| Native install → rollback on the published tag | **not run** | Proven on a disposable guest at the locally prepared revision; on the real host stock backups were taken and byte-verified but rollback was not exercised |
| Post-boot on-disk kernel integrity on the VPS | **not verified** | Needs a privileged console |
| `pfctl -nf` against the generated packet-filter text on the target host | **not run** | The PF text is generated and reviewed, never applied |
| Hostname endpoint following the first tunnel `Address` family | **not run** | Pair a hostname endpoint with an opposite-family tunnel address and verify the resolved endpoint and traffic |
| `amneziawg-go` at this pin | **not re-run** | A historical narrow pass is on record in `docs/ENGINEERING-REPORT.md` §11.3; re-run the pinned Go endpoint against the final pin |

## How to report

Open a private security advisory for anything that panics the kernel, corrupts
data, or is reachable from the network without authentication — see
[`SECURITY.md`](../SECURITY.md). Ordinary functional and documentation defects
are welcome as public issues; quote the KI id from this page so the receiver
knows whether the finding is already tracked.
