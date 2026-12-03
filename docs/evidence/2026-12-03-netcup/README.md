# 2026-12-03 — netcup VPS field test, and the local rehearsal that preceded it

Sanitized English summary of the AWG pass that ended with a real mobile client
handshaking with a real netcup VPS. This file is a **summary, not a transcript**:
raw logs, provider console records and host-specific paths are deliberately not
published (§1).

Two things must never be read as one thing:

| Part | Where it ran | What it proves |
|---|---|---|
| **A — local rehearsal** | disposable QEMU guests on a lab workstation, host-loopback underlay only | the revision builds, installs, boots, forwards, and rolls back on OpenBSD 8.0 |
| **B — netcup VPS** | one production-shaped VPS at the provider, one mobile peer | the same revision installs and boots on the target, and a phone on a carrier network tunnels through it |

Nothing in Part A touched the provider network. Nothing in Part B was re-proven
that was only proven locally, and vice versa.

## 0. Verdict

| # | Claim | Result |
|---|---|---|
| N-1 | The exact revision under test is identified by an immutable commit and a content digest, and is **not** the published tag | **STATED** (§2) |
| N-2 | Local: the revision builds natively on OpenBSD 8.0 on two independent guests and installs kernel + `ifconfig` + header + `awgctl` | **PASS** (local only) |
| N-3 | Local: two separate endpoints handshaked and forwarded benign payloads both ways with matching digests; stock rollback restored the guest byte-for-byte and SSH kept working with the original host key | **PASS** (local only) |
| N-4 | Local: the management-CLI defect found during the data-plane pass is diagnosed and repaired in the tested revision, and 64/64 benign `awgctl show`/`show -j` calls returned `rc=0` with no abort | **PASS** (local only, bounded — see §3.5) |
| N-5 | netcup: native install from source, then a separately approved reboot into the AWG kernel, with the management path unchanged | **PASS** |
| N-6 | netcup: normal OpenSSH reachable **only** over the tailnet from the tested vantage; public TCP/22 refused | **PASS** (one vantage) |
| N-7 | netcup: a mobile client on a carrier network completed an AWG **legacy** handshake and fetched two HTTP resources through the tunnel, including a 1 048 576-byte file whose SHA-256 matched the server copy | **PASS** |
| N-8 | netcup: the upload direction was exercised — a 418 413-byte PDF sent from the phone was received by the test server at exactly 418 413 bytes with a recorded SHA-256, HTTP 200 | **PASS** (bounded: server-side measurement only, §4.4) |
| N-9 | netcup: the AWG **3.1** profile with the full AmneziaWG parameter set ran on the official client on the same VPS — browsing, DNS and IPv4/IPv6 egress through the tunnel | **PASS** (bounded: one client, one profile, one session, §4.5) |
| N-10 | netcup: a client matrix, production failover/rollback, soak or throughput figures | **NOT RUN** (§6) |

## 1. Sanitisation applied

Removed from every published line, at the class level rather than by editing
individual strings:

- IPv4/IPv6 addresses of the VPS, the tunnel and the peer, including addresses
  that are technically public;
- provider account identifiers, server/instance names, console session
  identifiers and the snapshot name;
- device identifiers and every key or PSK — including public peer keys, which
  are safe in principle but are not this document's subject;
- working-directory and home paths on the operator's machines (standard OpenBSD
  system paths such as `/bsd`, `/sbin/ifconfig`, `/etc/pf.conf` are kept, since
  they identify the OS and not the host);
- raw command transcripts. Each step below is reported as *step → command shape →
  outcome*, and the digests quoted are the ones that pin the artifacts.

No crash trigger, fault-injection recipe or exploitability analysis is published
here; §3.5 describes the management-CLI defect only at the level needed to
explain why the tested revision differs from the tag.

## 2. The revision under test — read this before quoting any digest

| Handle | Value | Status |
|---|---|---|
| Published tag / `main` | `deab108a600f0b5ce24fb741a6502af3590b42a4` (`v0.3.0`) | public |
| Intermediate local commit | `34ad54d1a41a2d1158f2f10892e97cdaf392dbf8` | **local only** |
| **Tested revision** | `ad9f0c6e3b487b45badbf1fc950a7f2aff8cce23` (tree `5f3b40053c6f7d5539989ae733d4e6ae29d0351c`) | **local only** |
| Source archive of the tested revision | SHA-256 `6ab6dad0190b111b80ea7a874a24d5cbd6495b6e9882557305f96d3cfe668109` — reproduce it with the command below, **not** with a bare `git archive` | local handle |
| `sbin/awgctl/awgctl.c` at the tested revision | git blob `d28702c9f480a4c705351f2dc9fca67ed5625247`, file SHA-256 `29b4e224b63aae8377564fa69e172daa0cef426ab73db461cb7a862a45564644` | local handle |

The archive digest is prefix-sensitive. It is reproduced exactly by:

```sh
git archive --format=tar --prefix=awg-candidate/ ad9f0c6 | gzip -n | sha256sum
```

A bare `git archive ad9f0c6 | gzip -n` hashes to `4d89315d…` and will **not**
match, because the `--prefix` is part of the packaged content. Anyone
re-deriving the pin must use the prefixed form.

Three consequences that must travel with any citation of this pass:

1. **The published `v0.3.0` is not the tested revision.** `v0.3.0` peels to
   `deab108a` (verify with `git ls-remote origin refs/tags/v0.3.0` and
   `git rev-parse 'v0.3.0^{commit}'`), and the tested revision is two local
   commits on top of it.
2. **`v0.3.0` as committed does not build on its own target OS.** Two defects in
   the released tree stop `install.sh --all` on OpenBSD 8.0: `sbin/awgctl/awgctl.c`
   fails the project's own `-Wall -Wextra -Werror` build (a misleading-indentation
   warning; the code semantics are correct, the indentation lies), and the
   installer's `awgctl` step assumes `bsd.prog.mk` honours `OBJDIR`, which a
   standalone OpenBSD 8.0 build does not, so the installer aborts with "produced
   no binary". The released tree also tracks build output
   (`sbin/awgctl/obj/bsd`, `sbin/awgctl/obj/ifconfig`), which hijacks `.OBJDIR`
   when present. Those are the reasons a local revision exists at all.
3. **The repair described in §3.5 is not published.** No tag moved, nothing was
   pushed, no release was made or updated as part of this pass. The tested
   revision is fetchable only out of band, together with the archive digest above.

`git diff --name-status deab108a ad9f0c6` is four paths: `install.sh` (modified),
`sbin/awgctl/awgctl.c` (modified), and the two tracked `sbin/awgctl/obj/*`
artifacts (deleted). The kernel and `ifconfig` sources are byte-identical to the
tag.

## 3. Part A — local rehearsal (QEMU, no provider network)

All local guests were disposable OpenBSD 8.0 amd64 images installed from the
signed 8.0 install media, whose `signify` signature was verified against the
release's own published base-key digest. The build tree was a verified errata
snapshot of the 8.0 sources: a source manifest of 116 224 entries (SHA-256
`0b87b48650449168f7940a70d659c4db7bcda93d7db97dfe0d75087185bd534a`) was checked
over the extracted tree in the guest with `sha256 -c`, `rc=0`. Underlay was a
host-loopback point-to-point segment and the management NIC was restricted; no
guest had outbound connectivity, so every "network" line in the local logs is an
offline DNS failure.

### 3.1 Why a local revision was needed

The published tag failed to build natively (§2, point 2). The first local
revision fixed exactly those build/install defects and nothing else; it was then
built, installed, booted and rolled back on a fresh guest with `install.sh --all`
returning `rc=0`, the kernel publishing as `AWG.MP#0`, and `install.sh --rollback`
restoring the stock kernel, `ifconfig` and header byte-for-byte, after which a
fresh SSH connection worked with the original host key.

### 3.2 Two-endpoint data plane

Two separate guests — separate QEMU processes, disks, kernels, host keys and
AWG keypairs — on a point-to-point emulated link, `awg(4)` to `awg(4)`,
`awgversion legacy` with the AmneziaWG obfuscation profile
(`Jc 4`, `Jmin 10`, `Jmax 50`, `S1 26`, `S2 33`, `H1`–`H4`) and a PSK:

- handshake reached `awgstate up` on both sides with the PSK and full profile
  present;
- the route to the peer tunnel address resolved to the AWG interface on both
  sides, and the peer tunnel address was not a local address on either side, so
  same-host local delivery was excluded;
- ICMP crossed the tunnel in both directions with 0 % loss;
- benign payloads sent independently in **each direction** hashed identically at
  source and destination;
- the underlay capture contained no cleartext payload marker and no cleartext TCP
  (the capture-loss bound is disclosed in the local report, not hidden here);
- negative controls: tearing the tunnel or the peer down broke delivery.

### 3.3 The management-CLI defect found here

During the data-plane pass the candidate's own `awgctl show` aborted
(`SIGABRT`, `rc=134`) once per run on the guests, while the tunnel kept
forwarding correctly through and after it. It is a defect in the userland
management CLI, not in forwarding. Per the disclosure policy in §1, no trigger
condition, allocator detail or reproduction recipe is published.

### 3.4 The repair in the tested revision

A single statement in the `show` path of `sbin/awgctl/awgctl.c` was changed so
the buffer is released through the one owner that wipes it. Functional output
(text and JSON) is unchanged; the local test suite's failing set shrank by
exactly the one test that covers this path and gained nothing.

### 3.5 Native validation of the tested revision

Two more fresh guests, built from the archive digest in §2:

| Check | Result |
|---|---|
| `install.sh --all` natively on both guests | `rc=0` both, `awgctl` built clean under `-Werror` |
| boot identity | `OpenBSD 8.0 AWG.MP#0` on both |
| benign `awgctl show` / `show -j` census with the tunnel up | **64/64 calls `rc=0`, zero aborts** |
| isolated tunnel smoke (handshake, route proof, ICMP both ways, 1 MiB payload both ways with matching digests, teardown) | PASS |
| paired stock rollback + fresh SSH with the original host key | PASS |

Honest bound on the census row: 64 clean calls is statistical weight against the
earlier abort rate, not a proof that no other cause existed. No core dump was
retained and deliberate reproduction was out of scope.

### 3.6 Local project gates

`make check` was **red at both the tag and the first local revision** on the
Linux host. Both runs executed 405 tests and exited `rc=2`:
`failures=15, errors=6, skipped=1` at the tag and `failures=12, errors=7,
skipped=1` at the first local revision. Two named tests left the failing set
(`test_installer_awgctl_build_uses_per_run_objdir`,
`test_all_mode_stages_header_and_installs_awgctl_manpage`) and one error
appeared that is a host port collision rather than an effect of the diff
(`test_ephemeral_bind_is_live_and_reserved`, `OSError: [Errno 98] Address already
in use`). The suite was not run to green on the target OS. Any claim that it
passes is false at every revision in this pass.

## 4. Part B — the netcup VPS

### 4.1 Target and preconditions

| Item | Value |
|---|---|
| Provider | netcup, one VPS (identifiers withheld, §1) |
| OS before any change | OpenBSD 8.0 amd64, `uname -v` = `GENERIC.MP#21`, 31 syspatches installed |
| Management path | normal OpenSSH, reachable only over the tailnet; public IPv4 TCP/22 refused |
| Provider-side snapshot | taken before any guest change; its **name** refers to an earlier intended revision, not to the contents that were eventually installed |
| Revision installed | `ad9f0c6e3b487b45badbf1fc950a7f2aff8cce23` (§2) |
| VPS resource shape (vCPU/RAM/disk) | not recorded in the verified evidence — do not quote a figure |

Each live step below was separately approved by the owner before it ran
(install, reboot, and the temporary tunnel window are three distinct approvals),
and stock copies of `/bsd`, `/sbin/ifconfig` and `/var/db/kernel.SHA256` were
backed up and compared byte-for-byte before anything was written.

### 4.2 Install and boot

| Step | Command shape | Outcome |
|---|---|---|
| stage + verify inputs | three staged inputs hashed and compared to the local pins (tested archive, source snapshot, source manifest) | all three matched |
| stock backups | copy `/bsd`, `/sbin/ifconfig`, `/var/db/kernel.SHA256`, `cmp` each | byte-identical |
| source manifest | `sha256 -c -q` over the extracted `/usr/src` snapshot | `rc=0` |
| install | `sh install.sh --all` (native build of kernel, `ifconfig`, header, `awgctl`) | `rc=0`; pre-reboot checks OK |
| pre-reboot state | `uname -v`, `rcctl check sshd`, `rcctl check tailscaled` | still `GENERIC.MP#21`; both daemons OK — no reboot had happened yet |
| reboot (separate approval) | `reboot` | console reached the login prompt; SSH recovered |
| post-boot identity | `uname -v` | `AWG.MP#0` |
| post-boot health | `rcctl check sshd`, `rcctl check tailscaled`, DNS resolution, HTTPS fetch of the OpenBSD CDN | all OK (HTTP 200) |
| management exposure | connect to public IPv4 TCP/22 from the tested vantage | refused, as before |
| installed binaries | digests of installed `ifconfig` and `awgctl` | equal to the pre-boot values |

Installed on-disk `/bsd` at install time: SHA-256
`03313550038e403488fb2b6e14ad42f0cd9fcbbf753236acb9b061f9b1cd9dee`.

**Kernel identity, stated the way KARL requires.** `uname -v` moved from
`GENERIC.MP#21` to `AWG.MP#0` across the reboot. Do **not** expect `/bsd` to hash
the same across boots: `/etc/rc` hard-links `/bsd` to `/bsd.booted` early in boot
and then runs the kernel-address-reorder relink in the background at the end of
`rc`, which rewrites the on-disk `/bsd` during the *same* boot that loaded it
(this behaviour was observed and timed on the local guests). The post-boot
on-disk kernel/KARL integrity check on the VPS needs a privileged console and was
**not completed** at the time of writing — it is an open item, not a pass.

### 4.3 The temporary mobile window

A dedicated AWG interface was brought up for a bounded window with a single
owner-supplied peer:

- protocol profile: **legacy** (`awgversion legacy`) with the AmneziaWG
  obfuscation parameters `Jc 4`, `Jmin 10`, `Jmax 50`, `S1 26`, `S2 33`,
  `H1`–`H4`;
- peer: one mobile device on a carrier network, running an AmneziaWG client.
  **The exact client build/version was not recorded** — treat the peer as
  "one mobile AmneziaWG client", nothing more specific;
- packet filter: temporary rules loaded into the runtime only, scoped to that
  interface and that peer (UDP/51820 to the AWG interface; TCP/8080 from the peer
  to the tunnel address only). `/etc/pf.conf` was left byte-identical, the
  runtime rule set was read back and diffed against the pre-change rule set, and
  no existing management rule was disabled;
- window opened at `2026-12-03T08:37:40Z` with a four-hour automatic cleanup
  timer armed **before** the temporary rules were loaded. The operator later
  removed that timer, before it fired (recorded `2026-12-03T10:27:56Z`), so the
  window did **not** close by itself and teardown became a manual step that had
  not happened when this was written (§6).

### 4.4 Observed result

Times are UTC; the guest clock ran on a different zone and the offset was
cross-checked against UTC before these timestamps were recorded.

| Observation | Value |
|---|---|
| owner's report of the client side | success, `08:42:00Z`–`08:44:00Z` window |
| `GET /` through the tunnel | HTTP **200** at `08:44:03Z` |
| `GET /1m.bin` through the tunnel | HTTP **200** at `08:44:29Z` |
| AWG peer state at the console check | fresh handshake, counters `tx 1134746` / `rx 42408` |
| file fetched by the phone | 1 048 576 bytes, SHA-256 `30e14955ebf1352266dc2ff8067e68104607e750abb9d3b36582b8af909fcb58` |
| server copy of the same file | 1 048 576 bytes, same SHA-256 — **match** |
| upload through the tunnel (peer → server) | a 418 413-byte PDF sent by the phone; the test server received exactly 418 413 bytes, SHA-256 `533d55f146c4f6adcc420580560268144600c8f56afffb1ecf9ba836412bf0cc`, HTTP **200** |
| server-side handling of that upload | `0.5 s` for the one request — an elapsed time for a single request, **not** a throughput figure |
| management path during the window | tailnet SSH healthy; public IPv4 TCP/22 still refused |

What this does establish: a mobile client on a carrier network completed an AWG
legacy handshake with the VPS, and application data crossed the tunnel in both
directions (both AWG counters are non-zero) with an end-to-end integrity check on
a 1 MiB object. The peer → server direction is no longer untested: the server
received the phone's 418 413-byte document at exactly that length and hashed it.

The two directions are **not equally instrumented**, and the difference matters.
For the download both ends hashed the object, so the phone's copy is proven equal
to the server's copy. For the upload only the server hashed: the claim is exactly
that the server received 418 413 bytes whose SHA-256 is
`533d55f146c4f6adcc420580560268144600c8f56afffb1ecf9ba836412bf0cc` — not a
client-verified end-to-end digest. The file the server wrote is root-only on the
guest; a reviewer who wants the on-disk digest must read it from the guest, since
it is not part of this document's artifacts. The figures supplied for the upload
carry no timestamp, so none is quoted here.

What it does not establish: see §6.

### 4.5 The 3.1 profile on the same VPS

A later window on the same host exercised the **3.1** profile with the full
AmneziaWG parameter set. Like the upload row in §4.4, everything in this
subsection is operator-recorded: it is one observed session, not a matrix, and
it carries no per-request timestamps, so none is quoted.

| Item | Value |
|---|---|
| Revision | the same tested revision as §4.1–§4.2 — no rebuild, no reinstall, no change to the installed candidate; the 3.1 parameters and the MTU were runtime-only settings of that session |
| Profile | `awgversion 3.1` with `Jc 4`, `Jmin 10`, `Jmax 50`, `S1 26`, `S2 33`, `S3 18`, `S4 24`, `H1`–`H4` as ranges, a `HeaderProtectionKey`, `ContentPaddingAddition 0-32` and random trailers enabled |
| Client | one device running the **official** AmneziaWG client, full-tunnel `AllowedIPs` (default route for IPv4 and IPv6) |
| DNS | a single shared tunnel resolver address — the same address in every generated client config, not a per-subnet address |
| Session window | recorded by the operator inside `13:20`–`14:05` local (`+03`), i.e. `10:20Z`–`11:05Z` |
| Observed through the tunnel | normal browsing, name resolution through the shared resolver, and IPv4 **and** IPv6 egress for that client |
| Server interface counters at check time | ≈175 MB in / ≈555 MB out — cumulative counters at the moment of the check, **not** a throughput figure |

Import check on the same client: two generated files that differed only in the `Version` line — same peer, same keys, `MTU 1200`, same resolver address — were offered to the official client; the one carrying `Version = 3.1` was refused and could not be added as a tunnel at all, the one without it was added and connected. That isolates the refusal to the `Version` line rather than to the resolver value that changed alongside it, and it is an import test only: no second handshake, no traffic and no timing are claimed here.

Two operational traps came out of this session and both are worth stating,
because a user will hit them:

1. **The profile's padding is added outside the tunnel MTU.** With `S4 24` and
   `ContentPaddingAddition 0-32` the wire datagram can reach roughly
   1 336 bytes (1280 + 24 + 32), which the mobile path dropped: at MTU 1280 the
   tunnel handshook and answered pings, but pages stalled. Lowering the tunnel
   MTU to **1200** (server interface 1200, TCP MSS clamp 1160, client `MTU =
   1200`) fixed it. The working MTU is a property of the profile's padding
   budget, not a defect introduced by the tested revision.
2. **Packet-filter rule order decides whether DNS works.** With a shared
   resolver address, the `:53` pass rule must be evaluated **before** the
   per-peer RFC1918 block; otherwise the `quick` block matches first and drops
   every query while the tunnel still looks healthy.

Bounds on this subsection: one client, one profile, one session, and a
runtime-only configuration that was never made persistent. It says nothing about
throughput, a second client, soak, client-side digests, an MTU matrix, roaming
or rekey timings, and the IPv6 observation is this one client on this one
configuration — not a claim that IPv6 egress is a tested, persistent feature of
the candidate.

## 5. Historical results preserved

Nothing in this pass re-states or replaces the earlier evidence in this
repository. `docs/evidence/2026-11-07/`, `docs/evidence/2026-11-08/`,
`evidence/2026-11-09/` and the historical rows in `docs/TESTING.md` and the
README `Tested` table keep their original scope and their own caveats. Only the
rows where this pass actually lands new evidence were touched, and they point
here.

## 6. Explicitly not tested, not claimed

| Item | Status |
|---|---|
| AWG **3.1** profile on the VPS | **BOUNDED PASS (§4.5)** — one client, one profile, one session: browsing, DNS and IPv4/IPv6 egress. Not covered: throughput, a second client, soak, client-side digests, an MTU matrix |
| client matrix (second OS, desktop client, second carrier) | **NOT RUN** — one device, one network path |
| upload beyond one object (peer → server) | **NOT RUN** — a single 418 413-byte upload was verified on the server only (§4.4): no phone-side hash, no sustained or bulk transfer, no second client |
| production failover / rollback on the VPS | **NOT RUN** — rollback is proven on local guests only |
| soak / long-running tunnel | **NOT RUN** |
| throughput / benchmark | **NOT RUN** — the 1 MiB fetch and the single-request upload time are functional checks and must not be quoted as figures |
| post-expiry automatic cleanup of the temporary window | **NOT VERIFIED** — the timer was armed before the temporary rules and then removed by the operator before it fired; the interfaces stayed up, and the manual teardown had not happened when this was written (§4.3) |
| post-boot on-disk kernel/KARL integrity on the VPS | **NOT VERIFIED** — needs a privileged console |
| `make check` green on the target OS | **NOT RUN** (and red on the host at every revision, §3.6) |
| wire capture on the VPS | **NOT RUN** — ciphertext-on-wire rests on the local pass |
| published fix | **NONE** — no push, tag or release moved |

## 7. What a reviewer can check independently

From the public repository alone:

```sh
git ls-remote origin refs/heads/main refs/tags/v0.3.0
git rev-parse 'v0.3.0^{commit}'      # must equal deab108a600f0b5ce24fb741a6502af3590b42a4
```

The tested revision and its archive are **not** on the public remote by design.
A reviewer who needs to re-run the local part must be given, out of band, the
source archive plus the digests recorded in §2: the archive digest `6ab6dad0…`
— reproduced with the prefixed `git archive` command given there, not a bare one
— and `sbin/awgctl/awgctl.c`, blob `d28702c9…` / file SHA-256 `29b4e224…`. With
those the reviewer can re-derive everything in §3 from a fresh OpenBSD 8.0
guest. The live part can only be re-run against the provider, which
requires the owner's own approval per step.
