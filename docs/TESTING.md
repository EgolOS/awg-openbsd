# Testing

Every release is expected to pass the matrix below on a quiet machine. The
abbreviated form runs in a container with KVM; no hardware is needed.

## Lab harness

Two OpenBSD VMs on a private L2 segment:

| VM | Role | Resources | Notes |
|---|---|---|---|
| `obsd-a` | server | 1 vCPU / 1 GB | matches the target VPS |
| `obsd-b` | client | 2 vCPU / 1 GB | |

The existing lab currently has **2 vCPU / 1 GB on both guests**, contrary to the
target row above, and both still run the historical `AWG.MP#5` build — that pair
was not rebuilt or rebooted during the 2026-12-03 pass. The 2026-12-03 local
rehearsal ran on **fresh disposable OpenBSD 8.0 guests** that booted `AWG.MP#0`;
see the evidence file below. The valid installer flag is `--build-only`, not `build`.
The client can also
run `amneziawg-go` from the OpenBSD port or a Linux/Android/Windows AmneziaWG
client for interoperability.

## Current executed evidence

The newest pass is [`docs/evidence/2026-12-04-native-acceptance/`](evidence/2026-12-04-native-acceptance/README.md):
the **maintenance candidate** (runtime commit `476af82`, not a tagged release) installed cleanly on two
fresh disposable OpenBSD 8.0 guests — `--check` outcomes, `--tools-only` +
`--kernel-only` on one guest and `--all` on the other, boot to `AWG.MP#0`,
`awgctl show`/`show -j` against the installed interface, generated packet-filter
files parsed with `pfctl -nf`, a handshake followed by hash-verified transfers in
both directions, and a paired `--rollback` to the stock kernel with a fresh
pinned SSH session. It is a sanitized summary, it names its exact revision, and
it does not describe the published tag: `install.sh --all` at `v0.4.0` stops in
the `awgctl` build (KI-01).

Before that, [`docs/evidence/2026-12-03-netcup/`](evidence/2026-12-03-netcup/README.md)
records a local OpenBSD 8.0 rehearsal of a revision built on top of `v0.3.0`,
followed by a native install, a reboot and a real mobile client test on a netcup
VPS. It is also a sanitized summary and its revision is local-only and **not** the
published tag.

Open defects, documentation gaps and every area with no evidence either way are
consolidated in [`KNOWN-ISSUES.md`](KNOWN-ISSUES.md) with a severity, a status and
a workaround where one exists. This file says how things are tested; that file
says what is still wrong and what has never been run.

See `ENGINEERING-REPORT.md` and `evidence/2026-11-07/` for actual commands/results.
`make check` also runs the compiled-C integration gate twice through
`make check-cgate`: once clean (it must report 81 PASS / 0 FAIL) and once with
I2 rewritten by the fixture (it must fail, naming the changed value). The
number is enforced in one place — `tools/lab/gate-records.py` — and quoted
here; the per-case totals moved from 74 to 81 when F14/F15 were added.
mandatory campaign behind that is `python3 tools/lab/gate-controls.py` — one
green case plus 26 negative cases, each required to return a nonzero
`make check-cgate` for its own reason — and `tools/lab/oracle-controls.sh`
(C1–C24) pins the canonical-comparison semantics. A gate that cannot fail is
not a gate, so these controls are part of the release gate, not a side script.
`make check` additionally gates the recorded upstream digest
(`make check-upstream` against `tools/upstream/8.0.sha256`), so a vendored
source drift is caught before release.

`make check` now includes offline `tools/tests/` regressions (real signify fixtures,
not a second parser). Native OpenBSD tests separately exercised ownership via
actual doas, generator tracing/permissions/cleanup, all secret-key stdin ordering,
stale ifconfig rejection and an unprivileged patched-ifconfig build.

The optional `tools/tests/test_hp_vector.py` (planned) consumes a verified OpenBSD 8.0 `sys/` tree:
`OPENBSD_SYS_TREE=/verified/sys make check-tests`. It compiles the real
`awg_hp_init` with the digest-pinned ChaCha header (only its kernel include is
adapted) and compares the keystream with OpenSSL. This is a userspace KAT, not
kernel fuzzing, a sanitizer result, or a Go client interoperability test.

Destructive lab targets require **AWG_LAB_DISPOSABLE=1**. SSH host keys are pinned
by default (`LAB_KNOWN_HOSTS`). Never target a production VPN or general-purpose
host. Interop refuses an existing awg0 and no longer changes PF. Legacy individual
smoke/wire/matrix/stress scripts can still destroy awg0/awg1; do not bypass the
lab boundary by running them directly on a live server.

`interop-test.sh` now verifies sender status plus exactly 8 MiB received and its
SHA256; the earlier timer-only transfer PASS was invalid evidence (AWG-034).
The existing stress script exercises bounded version/config/peer churn and random
loopback datagrams; it does **not** establish bidirectional authenticated traffic
throughout every phase, long-run leak freedom, loss/reordering or a full soak.

## Functional matrix

| Test | Expected |
|---|---|
| legacy 2.0: `awg0` up, ping across tunnel | replies, counters increase |
| 3.1: header protection key + `S3`/`S4` + `I1` | handshake completes |
| 3.1 ↔ `amneziawg-go` client | handshake completes, data flows |
| `awg-quick up/down` with a sample config | interface appears and disappears |
| `ifconfig awg0` | all parameters round-trip |
| `iperf3` (1 vCPU server) | record the number in the release notes |

## Negative tests (must not panic)

Four scripts, all run by `make check-vm` (or individually as root inside the VM).
Each prints PASS/FAIL per case and exits non-zero on the first failing class, so
they are the gate this matrix refers to.

| Script | What it covers |
|---|---|
| `tools/lab/smoke-test.sh` | lifecycle, key handling, one obfuscated handshake, malformed datagrams, 3.1 round-trip |
| `tools/lab/wire-test.sh` | receive path against zero-length, short, oversized (65 000 B) and structurally wrong datagrams; interface must stay usable |
| `tools/lab/matrix-test.sh` | every parameter at its bound, plus the interdependent rules (`jmin>jmax`, `H` range overlap, `S<12` with header protection, `reject <= keepalive+rekey`, `I1` descriptors) |
| `tools/lab/stress-test.sh` | 200 version switches, parameter churn and peer add/remove while traffic flows |
| `tools/lab/interop-test.sh` | **two VMs**: 3.1 handshake over a real link, ICMP through the tunnel, 8 MiB bulk transfer, counters |

`tools/lab/awg007-admission.sh` is a manual gate, not part of `make check-vm`:
it floods a cookie-less 3.1 interface with initiation-shaped datagrams and
asserts that the admission cap counts the excess as input errors, that the
tunnel survives, and that a fresh handshake is still admitted afterwards. It
needs `AWG_LAB_DISPOSABLE=1` and a disposable guest (it builds `hsflood.c` next
to itself); 20 000 datagrams take about 20 s.

`make check-interop` drives the two-VM test from the host (`A_SSH`, `B_SSH`,
`LAN_A`, `LAN_B`). It is not part of `make check-vm`: it needs `obsd-b` running
the AWG kernel and both VMs on the lab LAN (`vio1`, 192.168.99.0/24).

The malformed-input cases are the ones that produced
`panic: m_clget: request for 65807 byte cluster` before the bounds were added,
and a `panic: free: non-malloced addr ... type devbuf` in `awg_reset_3_1()`
(now `AWG-030` in `docs/SECURITY-AUDIT.md`).

| Input | Expected |
|---|---|
| `ifconfig awg0 awgs1 65535` | `EINVAL`, device unaffected |
| `ifconfig awg0 awgs2 65535` (and `S3`, `S4`) | `EINVAL` |
| `ifconfig awg0 awgjc 65535` | `EINVAL` |
| config with `S1=65535`, then a handshake | no panic, handshake dropped |
| `I1 = <r 65507>` | packet skipped, nothing fragmented |
| peer sends a 65 000-byte transport packet | padding clamped, no panic |
| truncated/oversized UDP datagrams to the port | dropped, no crash |
| `awgversion 3.1` … `awgversion legacy` with `I1` set | returns to legacy, no bad free |

Record the console output: booting with a serial console attached
(`tools/lab/start_vm.sh` writes `serial-<name>.log`) is what makes a panic
legible after the fact. A panic leaves the guest at the `ddb>` prompt, where
`show panic` and `trace` name the function that failed.

## Reproducing the panic (fixed)

```
ifconfig awg1 create
ifconfig awg1 awgkey <server-key> awgport 51999 awgversion legacy \
    awgs1 65535 awgs2 0
ifconfig awg1 inet 10.8.9.1/24 up
ifconfig awg1 awgpeer <peer-key> awgaip 10.8.9.2/32 awgendpoint 10.9.0.2 51998
ping -c 1 10.8.9.2      # pre-fix: kernel panics here
```

## Known quirks found while testing

- On a 3.1 interface with `HeaderProtectionKey`, changing one of `S1`/`S2`
  alone is refused (`SIOCSAWG: Invalid argument`) because `ifconfig` zeroes the
  companion field and the driver rejects `S < 12` with header protection on.
  Set all four S values in one command, as `awg-quick` does.
- Root ssh with a locked password is refused even when the key is accepted;
  use a normal user with `doas`.
- A panic drops the machine into `ddb`; hard-killing qemu there can leave the
  filesystem inconsistent. Rebuild the disk if userland starts core dumping.

## Interoperability

| Client | Status |
|---|---|
| `awg(4)` to `awg(4)`, two VMs, 3.1 | **verified here** — handshake, IPv4 ICMP, exact receiver bytes+SHA256; no HPK in this interop profile |
| AmneziaWG for Android/Windows (legacy 2.0) | reported by the upstream fork, not re-run here |
| AmneziaWG mobile client (legacy 2.0 profile), netcup VPS | **verified on the VPS, not in this lab** — one owner device on a carrier network: AWG handshake, HTTP 200 through the tunnel, a 1 048 576-byte download whose SHA-256 matched the server copy, and a 418 413-byte upload received at exactly that length and hashed on the server. One device, one network path, legacy profile only (no 3.1 features in this row); no OS/carrier matrix. See [`docs/evidence/2026-12-03-netcup/`](evidence/2026-12-03-netcup/README.md) |
| AmneziaWG mobile client (3.1 profile), netcup VPS | **bounded pass on the VPS, not in this lab** — one owner device on the official client with `S3`/`S4`, `H1`–`H4` ranges, `HeaderProtectionKey`, `ContentPaddingAddition 0-32` and random trailers, at tunnel MTU 1200: browsing, DNS and IPv4/IPv6 egress through the tunnel. One client, one session; no throughput, no second client, no soak, no client-side digests. See [`docs/evidence/2026-12-03-netcup/`](evidence/2026-12-03-netcup/README.md) |
| `amneziawg-go` (3.1) | **narrow pass** — recorded in `docs/ENGINEERING-REPORT.md` §11.3 (legacy and 3.1 S3/S4+HPK, ICMP both ways, 8 MiB with matching sha256); not re-run at this pin |
| Linux kernel module (3.1) | reported by the upstream fork; not re-run, and not with `HeaderProtectionKey` |

The two-VM lab has no third machine, so the first row is the only client
interoperability run for this candidate; the `amneziawg-go` row above is a
historical narrow pass on record in `docs/ENGINEERING-REPORT.md` §11.3, not
re-run at this pin. The two mobile rows are not lab runs at all: they were made
against a netcup VPS at the local-only pin described in
`docs/evidence/2026-12-03-netcup/`, which is not the published tag. Anything not
in this table is untested — say so in the release notes.

## Configuration tooling

`tools/awg-config-gen` generates the server config, the command list, a
packet-filter snippet and one client file per peer from a single parameter set.
The tunnel MTU is derived from the padding set rather than copied, the resolver
is one shared address in every profile, and no client file carries a `Version`
line. Profiles, flags and the reasoning behind each rule:
[`AWG-CONFIG-GEN.md`](AWG-CONFIG-GEN.md). Its suite runs with
`python3 tools/tests/test_awg_config_gen.py`.
