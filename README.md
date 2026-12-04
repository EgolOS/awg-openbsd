# AmneziaWG for OpenBSD

`awg(4)` is a native OpenBSD kernel driver for [AmneziaWG](https://github.com/amnezia-vpn/amneziawg-linux-kernel-module),
the obfuscated WireGuard fork, for OpenBSD 8.0 amd64. OpenBSD ships WireGuard
(`wg(4)`) inside `GENERIC` and has no loadable network drivers, so this project
forks `if_wg.c`, adds the AmneziaWG obfuscation layer used by the Linux and
Windows clients, and builds it as a custom kernel. You get a parallel `awg(4)`
pseudo-device configured through `ifconfig(8)` and `awg-quick` — no userspace
daemon.

Two protocol versions are selectable per interface: **legacy** (AmneziaWG < 3.1,
nine classic parameters) and **3.1** (the full parameter set — `S3`/`S4`, `H`
ranges, `I1`–`I5`, header protection, content padding, session timings). See
[Protocol version](#protocol-version) and [AWG obfuscation parameters](#awg-obfuscation-parameters).

- Every AWG parameter is an `ifconfig awgN` keyword; `awgctl` is an optional
  management CLI, not a requirement.
- `awg-quick` brings a tunnel up/down from a config file using `ifconfig` and
  `route` only.
- `tools/gen-config.sh` and `tools/awg-config-gen` generate matching server and
  client halves, with the tunnel MTU derived from the padding set.

## Read this first: three revisions, three different claims

They are not interchangeable, and no result for one may be quoted for another.

| What | Identity | What it is, and what it proves |
|---|---|---|
| Published release | tag `v0.4.0` (commit `95573ed`) | The latest stable tree on `main`. The Linux-host gate is green and it contains the generator and the `awgctl show` fix. A native install from this tag has **not** been proven: `install.sh --all` stops in the `awgctl` build ([KI-01](docs/KNOWN-ISSUES.md#ki-01)) before anything is published, and the two-mode route is documented but not measured at the tag. |
| Local first-install candidate | commit `476af82`, branch `awg-maint/first-install` | `v0.4.0` plus the reviewed repairs — KI-01/KI-02/KI-03, the generator's packet-filter fix and the rewritten install guide. **Not published, no public branch or tag.** One clean-install acceptance run on two disposable OpenBSD 8.0 guests passed end to end; [record and bounds](docs/evidence/2026-12-04-native-acceptance/README.md). |
| 2026-12-03 field revision | the revision named in [the netcup record](docs/evidence/2026-12-03-netcup/README.md) §2 | Built on `v0.3.0` plus local repairs, also **not published**. One mobile client on a carrier network tunnelled through one netcup VPS: legacy and 3.1 profiles, bounded to one device, one path, one session. Predates `v0.4.0`; do not read it as a `v0.4.0` result. |

The candidate passing its acceptance run does **not** make `v0.4.0` installable,
and nothing here is production approval. Open defects, documentation gaps and
every untested area are in [`docs/KNOWN-ISSUES.md`](docs/KNOWN-ISSUES.md).

## Safe start

Install on a system you can rebuild, with a console you can reach:

- Keep a way in that does not depend on the network you are changing — provider
  console, `vmctl console`, keyboard and screen, or serial.
- Take your own copies of `/bsd`, `/sbin/ifconfig` and `/var/db/kernel.SHA256`
  before the first write ([`docs/INSTALL.md`](docs/INSTALL.md) §1.3).
- Budget ~2.2 GB free on `/usr` for the kernel build and the KARL relink set.
- Read the recovery section before you need it: one-transaction `--rollback`,
  full-stock `--uninstall`, and boot media are three different routes
  ([`docs/INSTALL.md`](docs/INSTALL.md) §9).

Requirements: OpenBSD 8.0 amd64 (7.9 is compile-only history), root, `git`,
`bash` for `awg-quick`, and kernel plus `ifconfig` sources — the installer
fetches and signature-verifies them, or you stage them yourself.

## Install

The walkthrough is [`docs/INSTALL.md`](docs/INSTALL.md). It pins the tree first,
then preflights, then installs. Start from that pinned checkout, not from the
default branch:

```sh
doas pkg_add git bash
git clone https://github.com/EgolOS/awg-openbsd
cd awg-openbsd
git -c advice.detachedHead=false checkout --detach v0.4.0
[ "$(git rev-parse HEAD)" = 95573ed79893728fa089c0cbc38886eff59fd075 ] \
  && echo "pinned tree OK" || echo "WRONG COMMIT - stop"
```

At the published tag the route this page documents is the two-mode subset,
because the one-shot mode has a known dead end:

```sh
doas sh install.sh --tools-only    # patched ifconfig + header + awg-quick; no reboot
doas sh install.sh --kernel-only   # AWG kernel + header; reboot required
doas reboot
uname -v                           # must name AWG.MP
```

> **Do not run `install.sh --all` at `v0.4.0`.** It stops in the `awgctl` build
> with `-Wmisleading-indentation` under `-Werror` (KI-01) and exits 1 before
> publishing; the stock pair stays intact. The repair exists only in the local
> candidate above.
>
> If you build a tree that *does* reach `--all`, two setup facts decide whether
> it can finish: the checkout must be traversable by the unprivileged build user
> `_awgbuild` (a tree under `/root`, mode `0700`, fails with
> `make: getcwd: Permission denied`), and a stock `/usr/src`
> (`drwxrwxr-x root:wsrc`) is refused by the source-trust check until it is
> `chmod 755`. Both are step-by-step in
> [`docs/INSTALL.md`](docs/INSTALL.md) §3.3 and §2.

After `sysupgrade` a stock `/bsd` and stock `ifconfig` come back, so `awg(4)` is
gone until you rebuild; see [`docs/RUNBOOK-sysupgrade.md`](docs/RUNBOOK-sysupgrade.md).

## First tunnel

Put configs in `/etc/amnezia/amneziawg/` (mode `0700`; the config file
root-owned `0600`) and use `awg-quick`:

```sh
doas awg-quick up myvpn
doas awg-quick show myvpn
doas awg-quick down myvpn
```

To generate a pair instead of hand-writing one, `tools/gen-config.sh` writes an
exclusive `0600` file with both halves; the fuller `tools/awg-config-gen` writes
the server config, a command list, an ordered packet-filter snippet and one
client file per peer, with the MTU derived rather than copied
([`docs/AWG-CONFIG-GEN.md`](docs/AWG-CONFIG-GEN.md)). A working first tunnel,
including the partition of the pair file and the DNS decision, is
[`docs/INSTALL.md`](docs/INSTALL.md) §6.

A client file handed to a third-party AmneziaWG app must **not** carry
`Version` — that key is this project's own `awg-quick` selector, and the
official client refuses a file that has it.

## Protocol version

`Version` in `[Interface]` selects the protocol per tunnel:

| `Version` | Protocol | Accepted parameters |
|-----------|----------|---------------------|
| `legacy` | AmneziaWG < 3.1 | `Jc`, `Jmin`, `Jmax`, `S1`, `S2`, `H1`–`H4` (single values) |
| `3.1` | AmneziaWG ≥ 3.1 | all of the above plus the 3.1 parameters, `H1`–`H4` as ranges |

Without `Version`, `awg-quick` picks `3.1` if the config uses any 3.1-only
parameter and `legacy` otherwise. `Version = legacy` together with 3.1
parameters is an error in `awg-quick`.

`awgctl` does not infer the version: it defaults to legacy when the key is
absent and then refuses a versionless 3.1 config
(`Version = legacy, but AmneziaWG 3.1 parameters are set`, rc 2). Use
`awg-quick` for the generated files, and `awgctl show` / `awgctl show -j` for
read-only status.

## AWG obfuscation parameters

| Param | Meaning | Default (= plain WireGuard) |
|-------|---------|---------------------------|
| `Jc` | Number of junk packets sent before handshake | 0 |
| `Jmin` | Min size of each junk packet (bytes) | 0 |
| `Jmax` | Max size of each junk packet (bytes) | 0 |
| `S1` | Random prefix bytes prepended to Initiation packet | 0 |
| `S2` | Random prefix bytes prepended to Response packet | 0 |
| `H1` | Magic type header replacing packet type 1 (Initiation) | 1 |
| `H2` | Magic type header replacing packet type 2 (Response) | 2 |
| `H3` | Magic type header replacing packet type 3 (Cookie) | 3 |
| `H4` | Magic type header replacing packet type 4 (Data) | 4 |

`S1`, `S2` and `H1`–`H4` must match on both endpoints; junk packets (`Jc`,
`Jmin`, `Jmax`) are dropped by the receiver and can differ.

AmneziaWG 3.1 only (`Version = 3.1`):

| Param | Meaning | Default |
|-------|---------|---------|
| `S3` | Random prefix bytes prepended to Cookie reply packet | 0 |
| `S4` | Random prefix bytes prepended to every Data packet | 0 |
| `H1`–`H4` | May be ranges `lo-hi`; each packet uses a random value from the range. Ranges must not overlap | — |
| `I1`–`I5` | Signature packets sent before the junk packets of each handshake. Tags: `<b 0xHEX>` bytes, `<r N>` random bytes, `<rc N>` random letters, `<rd N>` random digits, `<t>` unix time, `<c>` packet counter | none |
| `HeaderProtectionKey` | Encrypts message headers with ChaCha20, nonce from the `S1`–`S4` prefix; requires `S1`–`S4` ≥ 12 | none |
| `ContentPaddingAddition` | Random zero padding (range) inside encrypted Data packets | none |
| `RandomTrailers` | Random tail after handshake packets, random padding in Data packets | off |
| `DisableCookies` | Never send cookie replies and never rate limit handshakes | off |
| `RekeyAfterTime`, `RekeyTimeout`, `RejectAfterTime`, `KeepaliveTimeout`, `MaxHandshakeAttempts` | WireGuard session timings (seconds / count), ranges | WireGuard values |
| `PersistentKeepalive` (peer) | May be a range | — |

`HeaderProtectionKey`, `S1`–`S4`, `H1`–`H4` and `RandomTrailers` must match on
both endpoints; `I1`–`I5`, junk packets, `ContentPaddingAddition` and the
timings are local.

### Manual configuration

AWG is part of `ifconfig`, so a tunnel can be built without `awg-quick` — and
`/etc/hostname.awg0` works natively with the same keywords:

```sh
ifconfig awg0 create
ifconfig awg0 awgkey -              # base64 key on stdin (or: awgkey <base64>)
ifconfig awg0 awgport 51820
ifconfig awg0 awgjc 4 awgjmin 10 awgjmax 50
ifconfig awg0 awgs1 26 awgs2 33
ifconfig awg0 awgh1 1737146616 awgh2 705704376 awgh3 391058102 awgh4 2103979647
ifconfig awg0 awgpeer <peer-pubkey> awgpsk <psk> awgpka 25 \
         awgendpoint vpn.example.com 51820 awgaip 0.0.0.0/0
ifconfig awg0 inet 10.8.0.21/24 up
```

3.1 parameters require `awgversion 3.1` first (`awgs3`, `awgs4`, `awgh1`–`awgh4`
as ranges, `awgi1`–`awgi5`, `awghpk`, `awgcpa`, `awgrandomtrailers`,
`awgdisablecookies`, the timing keywords with ranges); in legacy mode the
kernel rejects them with `EINVAL`, and `awgversion legacy` drops them again.
`ifconfig awg0` prints every parameter, the peer and the counters — that output
is the ground truth `awg-quick show` formats. The ioctl contract and the
receive/transmit paths are in [`docs/ARCHITECTURE.md`](docs/ARCHITECTURE.md).

### The peer endpoint host route

When `AllowedIPs` covers the peer's own endpoint address, sending a handshake
would require the tunnel the handshake is meant to bring up. OpenBSD has no
`fwmark` equivalent, so `awg-quick` installs a `/32` host route for each peer
endpoint via the physical gateway — for every routing configuration, not only
`0.0.0.0/0`. It checks each endpoint with `route get` after installing the
tunnel routes and only adds the host route when the endpoint would otherwise
resolve to the tunnel.

## TCP MSS clamping

`awg-quick` does not clamp TCP MSS. `install.sh` prints the rule but leaves
`/etc/pf.conf` untouched unless you pass `--pf`:

```
match on awg scrub (max-mss 1380)
```

1380 = tunnel MTU 1420 − IP header 20 − TCP header 20. That figure assumes no
3.1 overhead. `S4` and content padding are added *outside* the tunnel MTU, so
the datagram on the wire is `mtu + S4 + max(ContentPaddingAddition)` bytes:
derive the MTU, never copy a number.

```text
MTU ≤ path_budget − S4 − max(ContentPaddingAddition)
```

Then lower the MSS clamp by the same overhead. Getting this wrong fails quietly
— on the 2026-12-03 mobile session, MTU 1280 with `S4 24` and padding `0-32`
handshook and answered pings, and pages stalled; MTU 1200 with MSS 1160 worked.
Two data points are not a matrix: the MTU matrix is **NOT RUN**
([`docs/KNOWN-ISSUES.md`](docs/KNOWN-ISSUES.md)).

## Security

The driver parses packets from the network and is held to the same rules as
`if_wg.c`: nothing is read before it is bounds-checked, and only authenticated
packets touch peer state. Read [`SECURITY.md`](SECURITY.md) for the threat
model, the bounds configuration values are held to, the remaining limitations
and the private reporting channel. Two findings worth knowing: `S1`–`S4` were
once accepted up to 65535 and could panic the kernel during the next handshake
(now capped at 1280 with `EINVAL`), and the installer used to rewrite
`/etc/pf.conf` (it now only prints the MSS rule unless `--pf` is passed).

Config hooks (`PreUp`/`PostUp`) run as root shell by design: treat a config
file as a root program and only load configs you trust. Private keys are fed to
`ifconfig` on stdin, never on a command line.

## What has been run, and what has not

| Environment | Revision | Result |
|---|---|---|
| Two fresh disposable OpenBSD 8.0 guests (KVM, host-loopback underlay) | local candidate `476af82` | **PASS**, with the seven deviations the note records (offline signed sources, `chmod 755 /usr/src`, checkout outside `/root`, split-tunnel client, `awg-quick` instead of `awgctl up`, generator run on the Linux host, guest base reset) — `--check` outcomes, `--tools-only` + `--kernel-only` (b1) and `--all` (b2) rc 0, boot to `AWG.MP#0`, `awgctl show`/`show -j` agreeing with `ifconfig`, generated PF files parsed with `pfctl -nf` (never loaded), handshake then hash-verified transfers in both directions, paired `--rollback` back to `GENERIC.MP#84` with a fresh pinned SSH session ([record](docs/evidence/2026-12-04-native-acceptance/README.md)) |
| Public netcup VPS + one mobile client on a carrier network | 2026-12-03 field revision (not published) | **bounded pass** — legacy and 3.1 profiles, HTTP 200 and a 1 MiB download hashed at both ends, a 418 413-byte upload hashed on the server, DNS and IPv4/IPv6 egress in that one session ([record](docs/evidence/2026-12-03-netcup/README.md)) |
| Two OpenBSD 8.0 lab VMs, historical `AWG.MP#5` | earlier build | **historical pass** — 3.1 handshake, ICMP, 8 MiB transfer with receiver length and SHA-256 verified |
| OpenBSD 7.9 amd64 | `v0.3.0` sources | **compile-only** |
| Repository gates on a Linux host | local candidate | **green** — `make check`, 510 tests, 2 skipped, publish scan and citation gate included; never run on OpenBSD |

**NOT RUN**, for every revision: throughput or any benchmark · soak, leak
freedom and long-run stability · a second concurrent client · Windows and
Linux-module clients · an MTU matrix · roaming, NAT rebinding, rekey timing,
loss and reordering · full-tunnel NAT and resolver behaviour on the candidate ·
client-side IPv6 egress beyond the one 2026-12-03 session · `pfctl -f` reload of
the generated ruleset · the test suite on OpenBSD · `--uninstall`,
`--purge-configs` and sysupgrade round trips · `awgctl up` with any config
(it is not verified; `awgctl`'s read-only status surface is).

Interface byte counters recorded during the field pass are totals, and the
single-request upload time is an elapsed time for one request; neither is a
rate. No reproducible project-owned throughput baseline exists, and earlier
loopback figures and universal "the driver is not the bottleneck" claims are
withdrawn pending logs and repeatable resource profiles.
[`docs/KNOWN-ISSUES.md`](docs/KNOWN-ISSUES.md) lists each gap with what would
close it.

## Troubleshooting

| Symptom | First check |
|---|---|
| `install.sh --check` exits 1 with `readlink: /usr/src/sys` | expected on a fresh host; the installer fetches its own sources |
| Preflight refuses `/usr/src` as `group/other writable` | stock `0775 root:wsrc`; `chmod 755 /usr/src` restores the trust check's own precondition |
| `make: getcwd: Permission denied` during a build | the checkout is not traversable by `_awgbuild`; move it out of `/root` |
| `Packages OK` but `awg-quick: bash: not found` | `pkg_add` failed silently; check `pkg_info -e bash` |
| `uname -v` still `GENERIC.MP` after reboot | the kernel was not published, or another kernel booted |
| `ifconfig awg0 create` fails | wrong kernel, or the unpatched `ifconfig` was restored |
| Handshake never appears | obfuscation values differ, endpoint/port wrong, or UDP blocked |
| Handshake and ping work, pages stall | MSS/MTU too high for the padding profile |
| Ping works, DNS fails | resolver not reachable through the tunnel, or the `:53` pass sits below a `quick` block |
| No boot after a change | console; boot the previous kernel, then roll back the pair |

The full symptom→action table is [`docs/INSTALL.md`](docs/INSTALL.md) §8.

## Development checks

`make check` is a repository-consistency gate that runs anywhere; it is **not**
target-OS validation, and the suite has never been executed on OpenBSD. Run
`make check` for the gates described next, `make check-vm` and
`make check-interop` for the lab VMs, and `make baseline TREE=/usr/src/sys` for
divergence against a stock tree.

`make check` covers shell and Python syntax, the offline installer/security
regressions, the compiled-C integration gate with its fail-closed sensitivity
campaign (one green run plus 26 negative controls and the C1–C24 oracle
controls), the publish scan, generated-patch freshness, upstream digest drift
and the citation gate. Destructive lab targets additionally require
`AWG_LAB_DISPOSABLE=1` and pinned SSH host keys.

Design and maintenance documents:

- [`docs/KNOWN-ISSUES.md`](docs/KNOWN-ISSUES.md) — every open defect, documentation gap and untested area, with severity, status and workaround
- [`docs/INSTALL.md`](docs/INSTALL.md) — first tunnel and recovery, pinned to `v0.4.0`
- [`docs/TESTING.md`](docs/TESTING.md) — matrix, negative tests that must not panic, how to reproduce them
- [`docs/ARCHITECTURE.md`](docs/ARCHITECTURE.md) — receive and transmit paths, locking, peer state, ioctl contract
- [`docs/ADMIN-INTERFACE.md`](docs/ADMIN-INTERFACE.md) — the `ifconfig` patch as the primary surface, `awgctl` alongside it, uninstall
- [`docs/UPSTREAM-TRACKING.md`](docs/UPSTREAM-TRACKING.md) — the 8.0 baseline, which functions diverge, how to move the baseline
- [`docs/SECURITY-AUDIT.md`](docs/SECURITY-AUDIT.md) — findings register: what was found, what is fixed, which test proves it
- [`docs/LOCKING.md`](docs/LOCKING.md) — lock inventory and the H1–H4 decision
- [`docs/AWG-CONFIG-GEN.md`](docs/AWG-CONFIG-GEN.md) — generator profiles, derived MTU, PF ordering
- [`docs/DEPLOY-vps.md`](docs/DEPLOY-vps.md) — VPS capacity, console and deployment notes
- [`docs/RUNBOOK-sysupgrade.md`](docs/RUNBOOK-sysupgrade.md), [`docs/RUNBOOK-security-updates.md`](docs/RUNBOOK-security-updates.md) — what an OS upgrade or `syspatch` does to a custom kernel

## Why a custom kernel

On FreeBSD there is an official loadable `amnezia-kmod`; on OpenBSD there is no
loadable network driver at all, so the only route is a forked `if_wg.c` built
into the kernel — which is what this project is. No exclusivity claim is made.
This repository is a maintained fork of
[`TrueBad0ur/awg-openbsd-kernel`](https://github.com/TrueBad0ur/awg-openbsd-kernel);
fixes are sent upstream as pull requests ([#2](https://github.com/TrueBad0ur/awg-openbsd-kernel/pull/2))
and the fork carries them until they land.
