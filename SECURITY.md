# Security policy

## Reporting

Open a private security advisory on this repository
(<https://github.com/EgolOS/awg-openbsd/security/advisories/new>). Please do not open a public issue for a
kernel panic, memory-safety bug or remote DoS. We aim to answer within seven
days.

## Threat model

`awg(4)` is a kernel driver. Anyone who can send UDP packets to the interface
port reaches the entire code path that parses packets, so the parsing code is
written to the same rules as `if_wg.c`: every field is bounds-checked before
use, and only packets that authenticate are allowed to touch per-peer state.

What the driver does **not** protect against:

- **A peer with a valid session key** can influence padding sizes (see below).
  Treat peer keys as trusted input.
- **Anyone who can write the interface configuration** (`doas ifconfig`,
  root-owned `/etc/amnezia/amneziawg/*.conf`) can influence allocation sizes. Every
  config value is now validated, but a hostile root is out of scope.
- **`DisableCookies = on` removes the pre-handshake gate.** With cookies
  enabled, a sender must answer a cookie challenge and is rate limited per
  address *before* the X25519 in `consume_initiation`. With it off — the
  behaviour all AmneziaWG implementations share (`amneziawg-go` #188, Linux
  module `receive.c`) — nothing else bounds that work, and one X25519 costs
  ~43 us on a current core, so roughly 20-30 Mbit/s of initiation-shaped
  datagrams is a core. This driver therefore caps the cookie-less handshake
  path at `AWG_HS_ADMIT_RATE` datagrams per second (burst
  `AWG_HS_ADMIT_BURST`) and counts the excess as input errors. Under a flood
  legitimate handshakes can still be delayed; leave cookies on unless the peer
  implementation requires otherwise.
- **Traffic analysis.** Obfuscation changes the wire format, not the timing
  or volume of traffic.

## Current status and scope

AWG-014 (privileged builds from writable trees) and AWG-029 (ifconfig backup and
paired rollback) are fixed in the current tree: the installer compiles through
an unprivileged builder account, `tree_trust` refuses a source tree a third
party can write, root only verifies and installs, and `--rollback` restores
`/bsd` and `/sbin/ifconfig` as a verified pair (a kernel-only restore requires
the explicitly unsafe `--rollback-kernel-only`). The register and its evidence
status are in [`docs/SECURITY-AUDIT.md`](docs/SECURITY-AUDIT.md).

Passing a host check is not production approval: a real host still needs
independent console access, a verified recovery pair and the rehearsals listed
in [`docs/KNOWN-ISSUES.md`](docs/KNOWN-ISSUES.md) and
[`docs/RUNBOOK-sysupgrade.md`](docs/RUNBOOK-sysupgrade.md). GitHub CI uses
hosted checks only, not a privileged runner.

## The builder account is a root-code supplier

AWG-014's remediation splits the installer: root fetches, verifies, backs up
and publishes, and an unprivileged account (`_awgbuild` by default) compiles.
That limits what a writable *source tree* can make root do, but it does not
turn the builder into an unprivileged account relative to the installed
system. `hand_tree_to_builder` hands the build tree to `$BUILD_USER`,
`builder_make` compiles the kernel and the patched `ifconfig` as that
account, and root then installs those outputs as `/bsd` and `/sbin/ifconfig`.
So `_awgbuild` supplies code that root executes, by design:

- a probe directory that is **root- or `$BUILD_USER`-owned and not
  group/other-writable** is trusted when root runs the `--help` probe
  (`verify_go_tools` in `install.sh`, and the installed-tool check in
  `--check`); anything else is probed as `_awgbuild` or refused, never run
  as root;
- anything `_awgbuild` can write to under the build tree or under
  `/usr/obj` is reachable from the kernel it compiles;
- `--allow-root-build` is the documented recovery escape hatch and compiles
  as root instead, widening that surface;
- a custom build account chosen with `--build-user NAME` is the operator's
  responsibility — the installer never creates it, and `AWG_BUILD_USER` in the
  environment is ignored.

Treat the `_awgbuild` account and its directories like root-owned files: no
group/other write, no shared login shell (`useradd -s /sbin/nologin
_awgbuild`), and no other account allowed to write into them.

## Known limitations

| Limitation | Impact | State |
|---|---|---|
| S1–S4 were accepted up to 65535 | `panic: m_clget` on the next handshake — kernel DoS from a config value | **Fixed**: capped at 1280 (`AWG_MAX_PADDING`), `EINVAL` above |
| `awg_send_buf` ignored a failed cluster allocation | `m_align` assertion panic under memory pressure | **Fixed**: `M_EXT` check + `MAXMCLBYTES` guard |
| Peer-inflated UDP window | Padding up to 64 KB, one datagram per packet | **Fixed**: clamped to 1500 |
| `I1`–`I5` were sent regardless of MTU | Fragmented signature packets | **Fixed**: packets above `if_mtu` are skipped |
| `conf/files` attached shared crypto to `wg` only | `awg`-without-`wg` config links with undefined symbols | **Fixed**: entries are `wg \| awg` |
| H1–H4 collisions in legacy mode are not rejected | A peer's response can be classified as an initiation | Accepted by design: classification is length-first, the handshake structs differ in size, and the Linux module behaves the same — `docs/LOCKING.md` §5 |
| `Jmax` above 1500 was silently ignored | The driver sent no junk packets at all, so the fingerprint differed from the Linux peers | **Fixed**: rejected with `EINVAL` |
| Timings were not cross-checked | `RejectAfterTime` ≤ keepalive + rekey made every packet rekey | **Fixed**: merged-state lower bounds checked across separate calls |
| Obfuscation fields are read without a lock | A reconfiguration can drop packets mid-update; no memory-safety consequence | Accepted, analysed in `docs/LOCKING.md` §2-§3; change parameters with the interface down |
| A jumbo MTU plus `S4` plus the padding window could exceed `MAXMCLBYTES` | `panic: m_clget` on transmit (and a NULL pool without DIAGNOSTIC) | **Fixed**: `awg_encap()` drops the packet instead |
| `awg-quick` put the private key on the `ifconfig` command line | Key readable via `ps(1)`, in core dumps and in stderr logs | **Fixed**: `awgkey -` reads it from stdin; `cmd()` redacts key arguments |
| Numeric config values reached a shell arithmetic context | `S1 = x[$(cmd)]` executed as root while parsing the config | **Fixed**: every numeric field is validated before use |
| Config file and directory modes were assumed, not enforced | A `0644` config exposes the long-term private key | **Fixed**: `awg-quick` refuses a config that is not `0600`/`0400` and walks every ancestor, requiring root ownership and no group/other write |
| IPv6 `::/0` with an IPv4-only `Address` silently bypassed the tunnel | IPv6 traffic left unencrypted while `up` exited 0 | **Fixed**: fails closed, now as a validation refusal before any change. The `AWG_ALLOW_IPV6_BYPASS=1` opt-out existed only in the bash `awg-quick` and was removed with it in v0.5.0; the Python tool has no such variable |
| `install.sh` built root-owned kernel sources and a base `ifconfig` from unverified downloads | Supply chain: whoever controls the download controls `/bsd` | **Fixed**: `SHA256.sig` verified with `signify(1)` before extraction |
| `install.sh` wrote fixed paths under `/tmp` as root | A planted symlink could truncate or overwrite a root-owned file | **Fixed**: `mktemp` for the log and work directory |
| `tools/publish-scan.py` WireGuard-key rule could never match | The development-repository publish gate reported "clean" for a leaked 44-character key | **Fixed**: lookahead instead of `\b`, `git ls-files -z`, unscanned files reported (development-repository gate; not shipped in the public tree) |

## Userspace: config files are root programs

`awg-quick` runs `PreUp`/`PostUp`/`PreDown`/`PostDown` hooks as root through
`/bin/sh -c` — the documented `wg-quick` behaviour. Combined with the fact that
config content usually arrives from a VPN provider, this means: **a config file
is a root program.** Files and all canonical ancestors now require root ownership
and no group/other write permission; this is not content sandboxing. Only copy
configs you trust; the private-key, arithmetic
and permission fixes above close the accidental paths, not the deliberate one.

## Hardening checklist for deployments

1. `sysctl kern.version` after `sysupgrade`: a new kernel replaces `bsd`, so
   the patched kernel must be reinstalled (see `docs/RUNBOOK-sysupgrade.md`).
2. Keep `/etc/amnezia/amneziawg/*.conf` mode `0600` — it holds private keys.
3. Prefer `Jc` ≤ 12 and `S1`–`S4` ≤ 1280; the driver now rejects anything
   above, but the values are also capped by the client implementation.
4. Run `pf(4)` with a default-deny policy and allow only the AWG UDP port.
5. Enable `ddb.panic=0` on production hosts so a panic reboots instead of
   dropping to the debugger, and make sure the console is reachable.

## Where the findings went

Every entry in the table above has an id and a state in
[`docs/SECURITY-AUDIT.md`](docs/SECURITY-AUDIT.md); most name a regression
test, and the rows marked `no automated test` name the manual check an
operator runs instead. `tools/publish-scan.py` / `build/awg-dev scan` is a
development-repository gate, not a public one: the public tree's gates are what
its `make check` (Go fmt/vet/test, shell syntax, generated patch, manifest and
manifest coverage) and CI (`make go-build` plus those checks) run. The register's summary
tally records no `open` rows; two rows the table marks **accepted** — the
lock-free obfuscation reads and the legacy `H1`–`H4` collision policy — are
analysed in [`docs/LOCKING.md`](docs/LOCKING.md). Rebuilding after a security
update — the step operators get wrong — is in
[`docs/RUNBOOK-security-updates.md`](docs/RUNBOOK-security-updates.md).
