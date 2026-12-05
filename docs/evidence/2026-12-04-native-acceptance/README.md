# 2026-12-04 — native clean-install acceptance of the first-install candidate

Sanitized record of one lab run. This is a **summary, not a transcript**: raw
logs, console captures, guest disks, keys and host paths are kept with the run
and are deliberately not published. Hashes and kernel identities are kept
because they are what pin the artifacts.

Two things must not be read as one thing:

| Part | Revision | What it proves |
|---|---|---|
| This record | the **local candidate**, commit `476af82`, tree `3ce617d` | a clean install, a working tunnel and a paired rollback on two disposable OpenBSD 8.0 amd64 guests |
| The published release | tag `v0.4.0`, commit `95573ed` | nothing from this run. `--all` at that tag stops in the `awgctl` build ([KI-01](../../KNOWN-ISSUES.md)); see the earlier clean-guest baseline |

The candidate is `v0.4.0` plus the three reviewed repairs (KI-01, KI-02, KI-03),
the generator's packet-filter fix and the rewritten install guide. It is **not
published** — there is no public tag, branch or release for it, and this record
is not a promise that one will exist.

## 1. Pin

| Thing | Value |
|---|---|
| Candidate commit | `476af82d991fce9b71af7f8e13b1111572a590a1` |
| Candidate tree | `3ce617d337c270fd402da9beb207648ea943cbcb` |
| Export | `git archive` of `HEAD`, gzip with no timestamp; sha256 `12b5720d77dd7968960df615ef5b53292fae9c1dcc1132de98141a459cf70f17` |
| Members | 236 files + 1 symlink, equal to `git ls-tree -r` |
| Media | OpenBSD 8.0 amd64 install ISO, whole-image `signify -C` verified against the signed release list |
| Sources | `sys.tar.gz` and `src.tar.gz`, `signify -C` verified **inside each guest** against the release key |
| Guests | two fresh disposable OpenBSD 8.0 guests, 48 GiB thin disks, host-loopback underlay, management access over loopback SSH only |

## 2. Gates

| # | Gate | Result |
|---|---|---|
| 1 | `install.sh --check`, first install | the three documented outcomes, in order: rc 1 (no `_awgbuild`), rc 1 (`readlink: /usr/src/sys`), rc 1 (source trust on stock `/usr/src`), then rc 0 `result: ready` after `chmod 755 /usr/src` — see §3.2 |
| 2 | `--tools-only` (b1) | rc 0 — patched `ifconfig`, `net/if_awg.h`, `awg-quick`; no flags weakened |
| 3 | `--kernel-only` (b1) | rc 0 in 3m59s — `AWG.MP` build and relink publish (2486 objects), pair backed up, `REBOOT REQUIRED` |
| 4 | `--all` (b2) | rc 0 in 3m59s — kernel, `ifconfig`, header, `awgctl`, `awg-quick` published as one transaction |
| 5 | Kernel identity | `uname -v` = `AWG.MP#0` on both guests; serial transcripts and the `compile/AWG.MP` banner retained |
| 6 | `awg(4)` reachable | `ifconfig awg0 create` / `destroy` rc 0 on both; `awgversion legacy` |
| 7 | Both endpoints | independent builds produced the same `/sbin/ifconfig` (sha256 `3daeddc4191ffa28af37c0e08105cecbd666d59f4df54e5279c41cdd1fe31433`), and the installed manifest agrees |
| 8 | `awgctl` status | `show awg0`, `show`, `show -j` all rc 0; every field agrees with `ifconfig awg0` |
| 9 | Generated packet filter | the two generated 3.1 files parsed with `pfctl -nf` rc 0 on both guests, hashes unchanged, a deliberately broken copy failed rc 1; **no `pfctl -f`, no reload** |
| 10 | Generator, documented example | the quick-start block run verbatim on the Linux host (no `python3` in OpenBSD base): 4/4 rc 0, both peers `OK`, 20/20 profile fields; output transferred byte-exactly for the native `pfctl -nf` parse |
| 11 | Handshake, before data | client-initiated; last-handshake visible on both ends before any payload; `awgversion 3.1` negotiated |
| 12 | Transfers, both directions | b1→b2 1 146 880 bytes, b2→b1 1 212 416 bytes, receiver sha256 equal to source in both; route to the peer tunnel address resolves to `awg0`, peer address is not local |
| 13 | `--rollback` (b2) | rc 0 — stock `/bsd` and stock `/sbin/ifconfig` restored, `/var/db/kernel.SHA256` restored, `sha256 -C` OK; after reboot `uname -v` = `GENERIC.MP#84`, `ifconfig awg0 create` fails rc 1, 0 `awgkey` strings |
| 14 | Fresh SSH after rollback | empty `known_hosts` refused first, then accepted; fingerprint identical to the pre-reboot host key |

Not weakened anywhere: no `--allow-root-build`, no warning-flag change, no
patched source, no `--skip-relink-objects`, no packaged or shimmed bash.

## 3. Deviations from the guide, each one recorded

1. **Offline source staging.** The guests had no outbound network, so the
   installer's CDN fetch could not run. The signed source tarballs were
   transferred and verified *inside each guest* with `signify`, then extracted
   to `/usr/src` — the guide's documented manual fallback. No unverified byte
   was used.
2. **`chmod 755 /usr/src`.** Stock 8.0 ships `/usr/src` group-writable
   (`drwxrwxr-x root:wsrc`) and the installer's tree-trust check refuses it.
   Setting 0755 and re-running `--check` gave `ready`. The check itself was not
   disabled.
3. **Checkout location.** A first attempt from a directory under `/root`
   (mode `0700`) died at `make: getcwd: Permission denied` in the `awgctl`
   build because the unprivileged build user cannot traverse it. The same tree
   was copied to a builder-traversable directory and `--all` completed; the
   three tracked files hashed equal to the export.
4. **Client half for the tunnel test.** The generator writes full-tunnel
   routing and a `DNS` line. For this test the client half was narrowed to the
   tunnel subnet and the `DNS` line removed, so the management path could not be
   taken down. The server half was unmodified.
5. **`awgctl up` vs. a generated 3.1 config.** `awgctl up` refuses the
   generator's versionless 3.1 file (`Version = legacy, but AmneziaWG 3.1
   parameters are set`, rc 2). Both ends were brought up with `awg-quick` — the
   documented path — and `awgctl` was used for its read-only status surface.
6. **Generator executed on the Linux host.** OpenBSD base has no `python3`. The
   documented example ran as CLI-guide Linux execution; the output files were
   transferred byte-exactly and parsed natively by `pfctl -nf` in the guests.
   This is not a claim of a native Python run.
7. **Guest base reset.** Between one failed early attempt and the recorded run,
   both disks were rolled back to the `postinstall` snapshot, so the SSH host
   keys were regenerated and re-pinned in band. This affects only the lab reset,
   not the installer rollback test, whose host key was unchanged.

## 4. Findings

Each is tracked with a severity and a workaround in
[`docs/KNOWN-ISSUES.md`](../../KNOWN-ISSUES.md): KI-13 (stock `/usr/src` refused as
group-writable), KI-14 (`--all` needs a builder-traversable checkout), KI-15
(`awgctl up` rejects versionless 3.1 configs), KI-16 (`grep -c awgkey` is 4, not
the documented 3), KI-17 (duplicated `DNS` value with a single `--dns`), KI-18
(`--check` takes the lock and allocates a generation), KI-19 (`--rollback`
leaves `awg-quick` in place) and KI-20 (tracked `.tmp.<pid>` files, removed in
this tree).

## 5. What this does not prove

- **NOT RUN:** throughput, soak, packet-size sweeps, an MTU matrix, a second
  concurrent client, the consumer-app matrix (desktop clients, DNS through the
  tunnel from a client, browsing).
- **NOT RUN:** IPv6 or dual-stack tunnel, full-tunnel NAT path, resolver
  behaviour, `pfctl -f` reload of the generated ruleset.
- **NOT RUN:** the test suite on OpenBSD, native kernel-rebuild
  reproducibility, `--uninstall`/`--purge-configs`, sysupgrade.
- **NOT RUN:** any VPS, provider or public-network step, and no result from the
  2026-12-03 field pass is re-used here.
- The tunnel ran over a point-to-point emulated link on the host, not a real
  NIC and not a WAN path.
- `awgctl`'s write path is unverified; only its read-only status surface was
  exercised.
- Two guests, one run, one configuration per endpoint. Nothing here is a matrix.

## 6. Preservation

All writes are inside the run's own scratch area and inside the disposable
guests: logs, staged inputs, generated configs, two qcow2 disks with
`postinstall` / installed / rolled-back snapshots, and a sha256 manifest over the
log set. No live guest, provider, VPS, SSH configuration, host service, profile
or branch was touched; nothing was pushed.
