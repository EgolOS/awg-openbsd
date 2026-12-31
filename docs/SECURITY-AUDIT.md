# Security audit — findings register

**Audit date:** 2026-11-07 · **Source ref:** `90147e3` (OpenBSD 8.0 amd64 baseline; the audit
started at `38bf37c` and the fixes landed in `90147e3`, same tree for `src/if_awg.c`).
**Method:** independent reviews of the kernel packet path, handshake and ioctl; the data path;
the noise/crypto layer and config surface; and userspace, installer and supply chain — with
every claim re-checked against the source and, where the answer depended on kernel internals,
against the OpenBSD 8.0 kernel tree. Test bed: one OpenBSD 8.0
amd64 VM (KVM, custom `AWG.MP` kernel), kernel built with `install.sh --all`, incremental
rebuilds `AWG.MP#1..#4`, `tools/lab/smoke-test.sh` as the PASS/FAIL gate.

**Second pass (same day, after `90147e3`):** the lab grew three more gates —
`tools/lab/wire-test.sh` (receive path against malformed datagrams), `matrix-test.sh`
(every parameter at its bound) and `stress-test.sh` (200 version switches with traffic).
The first run of `wire-test.sh` panicked the kernel in `awg_reset_3_1()` and produced
`AWG-030`; the fix is in the working tree after `90147e3`.

**Not covered in that pass:** two-VM interoperability with `amneziawg-go`/Android/Linux clients (only the
loopback handshake in `smoke-test.sh` and one client bring-up were exercised); throughput
measurement at 1 vCPU; long-run stress (hour-scale rekey/flood soak, memory growth over time);
fuzzing of the packet parser beyond the fixed negative cases. Nothing in this register claims
coverage of those four.

Evidence paths are relative to the development repository's audit directory unless they name a
repo file; records under that directory are not shipped in this tree.

## The audited `awg-quick` was replaced in v0.5.0

Every `awg-quick` finding below is a finding about the retired bash tool
(shipped up to v0.4.0), not about the tool this tree ships today. In v0.5.0 that
file was replaced by an independent Python 3 program, ISC, written from
`docs/AWG-QUICK-SPEC.md`. Each finding below is therefore either **structurally
absent** in the replacement — there is no `eval` and no shell string built from
config data, the private key and the PSK go in on `stdin` and never into `argv`,
a `stat` precedes the read, and an IPv6 `AllowedIPs` that cannot be honoured is
refused rather than warned about — or it is tracked in `docs/KNOWN-ISSUES.md`
where it still applies. The contract the replacement must meet is
`docs/AWG-QUICK-SPEC.md` §4 (validation and preparation before any mutation,
rollback on failure) and §8 (hooks run through `/bin/sh -c`, never `eval`). The
findings themselves are left exactly as they were recorded: this register is the
record of what the audited file did, and it is not rewritten to match its
replacement.

## Current revalidation (E1 integration + E2 wave, 2026-11-10)

`eng/integration-e1` at `a1393fc` integrates the accepted E1 parents and the
accepted E2 work; `make check` re-ran green there (rc=0, 138 tests, 1 skipped
— a development-repository log; the integration report records the earlier
`0e557e1` run at 130 tests). Register states moved in this cycle:
**AWG-020** accepted (junk-triple snapshot + 1500 bound, `083e0d9`; native runtime not tested — the lock-free read remains, so this is an accepted limitation, not a fix), **AWG-037** rejected (scalar/ABI claim; native ABI not
tested), **AWG-039** fixed-unverified (`su -m`; native `su(1)` not tested),
**AWG-041** fixed-verified on Linux (in-run takeover refused; native lock
paths not tested). **AWG-014/029** were carried as deferred release blockers at
that point (installer-txn `b4dc032` reviewed; the release gate was not run); both
are recorded as fixed and rehearsed in Open items below. The native
install, interop, stress and performance gates remain NOT TESTED for this
integrated tree.

## Current revalidation (local series, 2026-11-07)

Starting HEAD `dd734427e13e5f75d193ae0f058a42754729fe81`; details and exact gates in
`docs/ENGINEERING-REPORT.md`. New fixes are **local commits, not deployed/pushed**.
The historical audit below is retained; its line numbers and “not covered” list
are not current coverage claims. AWG-014 and AWG-029 were explicit release
blockers at that point, not waived risks; both are fixed and rehearsed as
recorded in Open items below. Existing AWG.MP#5 VM gates were re-executed;
no new kernel build/boot, official-client interop, full recovery rehearsal, long
soak, coverage-guided fuzzing or performance result is claimed.

## Summary

| Severity | fixed | open | accepted | rejected | total |
|---|---|---|---|---|---|
| critical | 0 | 0 | 0 | 0 | 0 |
| high | 7 | 0 | 1 | 1 | 9 |
| medium | 12 | 0 | 0 | 0 | 12 |
| low | 12 | 0 | 3 | 1 | 16 |
| info | 2 | 0 | 1 | 0 | 3 |
| **total** | **33** | **0** | **5** | **2** | **40** |

Totals are the register entries AWG-001..041 (40 entries; AWG-036 is a family
reference cited from AWG-037, not an entry of its own). The fixed column
normalises the register's `fixed-verified` and `fixed-unverified` states
(AWG-041, AWG-039) together with `fixed`, so the column sums to the total row
(33 + 0 + 5 + 2 = 40); this table is a verbatim copy of the tally tool output
(`evidence/e2-docs/r4-parse-register.py`, `evidence/e2-docs/r4-register-tally.txt`).
The 2026-11-07 pass counted 36 findings; the
2026-11-10 revalidation above moved AWG-020/037/039/041 and carried AWG-014/029
as deferred blockers at that time; both are fixed in Open items below.

## Register

### AWG-001 — Transport decrypt reads past the mbuf cluster for datagrams above one cluster
- Severity: high · State: rejected · Confidence: confirmed by the hunter, refuted by parent verification
- Surface: remote, unauthenticated (any UDP datagram to the port)
- Affected: all commits before `90147e3` (behaviour unchanged by the audit)
- Root cause (claimed): `src/if_awg.c:2822` `m_pullup(m, m->m_pkthdr.len)` was assumed to
  guarantee only one cluster (2048 B), so `awg_decap` (`:2300-2305`) would size the
  ChaCha20-Poly1305 AEAD from `m_pkthdr.len` and read ~63 KB out of a 2 KB cluster.
- Remediation: not fixed — nothing to fix. See "Rejected claims" R-1; the datagram is contiguous.
- Regression test: `sent truncated and oversized datagrams, kernel alive` (32 KB datagrams to the
  port, `smoke-test.sh` §4) — passes in the VM with the kernel healthy.
- Evidence: `run-1 finding record` (F-A1), `run-1 report`

### AWG-002 — Jumbo MTU + `S4` + padding exceeds `MAXMCLBYTES` → `m_clget` panic
- Severity: high · State: fixed · Confidence: confirmed (threshold corrected to 64 KiB)
- Surface: local root config (`MTU` 1..9000, `S4` ≤ 1280); any peer datagram triggers it
- Affected: all commits before `90147e3`
- Root cause: `src/if_awg.c:2197-2210` computes `out_len = s4 + 48 + payload + authtag` with no
  `if_mtu` term; `m_clget` panics above `MAXMCLBYTES`, and the `S1`–`S4` cap is checked in
  isolation (`:3072-3074`), never against the MTU.
- Remediation: `awg_encap()` drops the packet and logs instead of panicking; the check uses the
  real `MAXMCLBYTES` (64 KiB in 8.0), not 9216.
- Regression test: `awgs1 65535 rejected` and `awgs1 1281 rejected (AWG_MAX_PADDING)`
  (`smoke-test.sh` §2); the jumbo-MTU reproduction recipe in `docs/TESTING.md` is manual.
- Evidence: `run-1 finding record` (F-A2), `run-1 report`

### AWG-003 — Config value reaches a bash arithmetic context (root command execution)
- Severity: high · State: fixed · Confidence: confirmed (reproduced in bash)
- Surface: userspace root (provider-supplied `[Interface]` config)
- Affected: all commits before `90147e3`
- Root cause: the retired bash `awg-quick` (shipped up to v0.4.0) — `(( ${S1:-0} < 12 || ... ))` re-parses the expanded config
  text, and an array subscript inside arithmetic undergoes full expansion, so
  `S1 = x[$(cmd)]` executes `cmd` as root during `parse_options`, before any `ifconfig` call.
- Remediation: every numeric field goes through `need_uint`/`need_range` validation first, and
  the arithmetic uses the validated locals.
- Regression test: manual — `awg-quick up` with `S1 = x[$(touch ...)]` is refused before
  `ifconfig` (run-1 VM run). No automated test in `smoke-test.sh`.
- Evidence: `run-1 finding record` (F-C1), `run-1 report`

### AWG-004 — `PreUp`/`PostUp`/`PreDown`/`PostDown` are `eval`ed as root
- Severity: high · State: accepted · Confidence: confirmed
- Surface: userspace root (config content, normally supplied by a VPN provider)
- Affected: all commits through `90147e3`
- Root cause: the retired bash `awg-quick` (shipped up to v0.4.0) runs the hook with `eval`, at four call sites;
  `%i`/`%I` substitution happens first and `$VAR` inside the hook expands from root's environment.
- Remediation: not fixed — documented `wg-quick` behaviour. `SECURITY.md` now states plainly that
  a config file is a root program (new "Userspace: config files are root programs" section).
- Regression test: none for the accepted risk itself — hooks running as root is documented, not
  tested. What is tested is the mechanism: `tools/tests/test_awg_quick_unit.py`
  (`test_s8_hooks_run_through_sh_with_iface_in_env`) asserts a hook is handed to `/bin/sh -c`
  with the interface exported in the environment as `AWG_IFACE`. `%i`/`%I` substitution is a
  different mechanism and is pinned separately, by `tools/tests/test_awg_quick_exec.py`
  (`test_s8_i_is_the_interface_and_I_is_the_config_name`, `test_s8_substitution_is_one_pass`).
- Evidence: `run-1 finding record` (F-C2), `run-1 report`

### AWG-005 — Private key (and PSK/HPK) on the `ifconfig` argument vector and in stderr
- Severity: high · State: fixed · Confidence: confirmed
- Surface: local (any local user via `ps(1)`, core dumps, ktrace, stderr log sinks)
- Affected: all commits before `90147e3`
- Root cause: the retired bash `awg-quick` (shipped up to v0.4.0) builds `args+=( awgkey "$PRIVATE_KEY" )` and `cmd()`
  echoes the whole argv to fd 3 before running it, so every `up` writes the base64 key
  twice. Upstream `wg-quick` uses setconf-on-stdin; the removal of the helper reintroduced it.
- Remediation: the ifconfig patch gains `awgkey -` (key read from stdin) and `cmd()` redacts key
  arguments (`awgkey <redacted>` in the echoed command).
- Regression test: `awg0 key from stdin (awgkey -)` (`smoke-test.sh` §1); the redaction in the
  `awg-quick` log is manual.
- Evidence: `run-1 finding record` (F-C3), `run-1 report`
- Historical revalidation (retired bash tool, `b56bd4f` plus `9d4c7a4`): all three keys moved
  to `AWG_LOAD_KEY` stdin in argument order and shell xtrace was disabled before reading
  configuration; the native `all-keys-native.log` and
  `test_all_secret_keys_use_stdin_in_argument_order` belong to that program.
- Revalidation for the shipped v0.5.0 tool: the Python `awg-quick` never puts a key in an argv
  element — each secret is written to the child's stdin (`input=` on a `shell=False` call), which
  is asserted per secret by `tools/tests/test_awg_quick_unit.py`
  (`test_s6_step6_private_key_only_on_stdin`, `…_header_protection_key_on_stdin`,
  `test_s6_step7_psk_on_stdin_not_argv`) and end to end by
  `tools/tests/test_awg_quick_exec.py` (`test_s6_the_private_key_only_ever_appears_on_stdin`).
  There is no shell to trace and no `[#]` line carries a value. Manual ifconfig argv forms still
  exist; root tracing/core/ktrace and deliberately secret-bearing hooks remain out of scope.

### AWG-006 — Kernel and userland sources built from unverified downloads
- Severity: high · State: fixed · Confidence: confirmed
- Surface: network (MITM / compromised CDN path) plus local root
- Affected: all commits before `90147e3`
- Root cause: `install.sh:47-53,79-83` fetch `sys.tar.gz`/`src.tar.gz` with `ftp … 2>/dev/null`
  and extract into `/usr/src` with no `SHA256.sig`/signify check, so the download decides the
  content of `/bsd` and `/sbin/ifconfig`. `docs/MAINTENANCE.md` does verify by hand.
- Remediation: `SHA256.sig` is fetched and verified with `signify(1)` before extraction; the
  installer refuses to build when verification is impossible.
- Regression test: no automated test — manual `install.sh --all` in a fresh OpenBSD 8.0 VM.
- Evidence: `run-1 finding record` (F-C4), `run-1 report`

### AWG-007 — `DisableCookies = on` removes the only pre-handshake gate
- Severity: medium · State: fixed (admission cap) · Confidence: confirmed against `sys/net/wg_cookie.c`
- Surface: remote, unauthenticated (any host that knows the public key)
- Affected: all commits through `90147e3`
- Root cause: `src/if_awg.c:1974-1985` forces `underload = 0` when the flag is set, so
  `cookie_checker_validate_macs()` returns after `mac1` — no cookie, no per-address ratelimit —
  and every queued initiation costs one X25519 (`awg_noise.c:305`) before anything rejects it.
- Upstream status (checked 2026-11-08): this is a **deliberate upstream decision**, not a porting
  slip. `amneziawg-go` PR #188 ("fix: disable the whole underload if DisableCookies is on") was
  merged to do exactly this, and the review comment states the trade-off: it "shifts the
  vulnerability from a trivial DoS with a short packet spike to a full-blown computational DoS
  needing at least a 20 Mbit/s per CPU Core". `amneziawg-linux-kernel-module` `src/receive.c:194`
  computes `under_load = !wg->disable_cookies && ...`, and `wg_cookie_validate_packet()` only
  reaches its ratelimiter when `check_cookie` is true — same outcome. Our port matches all of them.
  The public documentation is the part that is now **stale**: it still says `DisableCookies`
  "disables only the sending of Handshake Cookie Reply messages" and that "other cookie-related
  mechanisms continue to work the same way".
- Measured cost on the project lab (OpenBSD 8.0, `curve25519()` from `sys/crypto/curve25519.c`,
  single core of a x86-64 CPU): **43 µs per X25519**, 23 000 ops/s, i.e. one core's worth of
  work per ~23 000 spoofed 148-byte initiations (~27 Mbit/s) — consistent with the 20 Mbit/s/core
  figure in the upstream review.
- Fix (2026-11-08): the cookie-less path is capped at `AWG_HS_ADMIT_RATE` (100) handshake datagrams
  per second with a `AWG_HS_ADMIT_BURST` (200) burst, applied in `awg_handshake_worker()` before the
  packet reaches `awg_handshake()`; the excess is freed immediately and counted in `if_ierrors`.
  The wire format is unchanged and interfaces with cookies enabled (the default) never consult the
  bucket, so nothing about interoperability or ordinary behaviour moves. A legitimate peer needs a
  handful of handshakes per rekey interval; at most ~0.5% of a core is spent when the cap binds.
- Validation: `tools/lab/awg007-admission.sh` on a disposable OpenBSD 8.0 guest (3.1 profile,
  `awgdisablecookies 1`): handshake completes, then 20 000 initiation-shaped datagrams at ~1000/s
  produce 18 271 counted drops while the tunnel survives and a fresh handshake is admitted
  afterwards. The default-mode suite (`make check-vm`, four gates, 102 PASS) still passes on the
  same kernel.
- Residual: this is a per-interface limit, not per-source; a flood can still delay a legitimate
  handshake, and it does not restore return-routability. Raising the rate is a one-line change for
  deployments with many peers.
- Regression test: `tools/lab/awg007-admission.sh` (manual, disposable lab).
- Evidence: `run-1 finding record` (F-K1), `run-1 report`;
  upstream `amneziawg-go` #188, `amneziawg-linux-kernel-module` `src/receive.c:194`,
  `src/cookie.c` `wg_cookie_validate_packet()`; microbenchmark numbers above.

### AWG-008 — Timing cross-check uses `r_hi` and is skipped across separate ioctls
- Severity: medium · State: fixed · Confidence: confirmed
- Surface: local root config; every peer data packet then triggers a handshake
- Affected: all commits before `90147e3`
- Root cause: `src/if_awg.c:3076-3081` compares `reject.r_hi` against `keepalive.r_hi +
  rekey.r_hi` while `awg_noise_rekey_after_time_recv()` (`awg_noise.c:1008-1020`) draws in
  `[lo,hi]` and subtracts the margin, so a reject near `lo` yields 0; the gate at `:3072-3075`
  also requires both `HAS_*` bits in the same `SIOCSAWG`, so a later single-field update merges
  unvalidated (`:3354-3365`).
- Remediation: the ranges are merged first and the check requires
  `reject.lo > keepalive.lo + rekey.lo`.
- Regression test: `reject-after <= keepalive + rekey rejected` (`smoke-test.sh` §5).
- Evidence: `run-1 finding record` (F-B1, F-B2), `run-1 report`

### AWG-009 — Fixed `/tmp` paths written as root follow planted symlinks
- Severity: medium · State: fixed · Confidence: confirmed
- Surface: local (any local user, sticky `/tmp`)
- Affected: all commits before `90147e3`
- Root cause: `install.sh:16,18,50,53,285` — `LOGFILE=/tmp/awg-install.log` is truncated then
  appended, and `ftp -o /tmp/sys.tar.gz` writes through the same class of fixed name, so a
  pre-created symlink (`/etc/pf.conf`) is truncated/corrupted by root.
- Remediation: `mktemp` for the log and the work directory; the work dir prefers `/usr/src`.
- Regression test: no automated test — manual check: inspect the `mktemp` use
  (`grep -n 'mktemp' install.sh`) and on a disposable OpenBSD 8.0 VM plant a
  symlink at `/tmp/awg-install.log`, run `install.sh --check`, and confirm the
  symlink target is untouched and the printed `Log:` path is a fresh
  `awg-install-log.XXXXXX` file; no fixed `/tmp/sys.tar.gz` is created.
- Evidence: `run-1 finding record` (F-C5), `run-1 report`

### AWG-010 — Config file and directory modes assumed, not enforced
- Severity: medium · State: fixed · Confidence: confirmed
- Surface: local userspace (a `0644` config in a `0755` directory is readable by all users)
- Affected: all commits before `90147e3`
- Root cause: the retired bash `awg-quick` (shipped up to v0.4.0) stats nothing before reading the config; `install.sh:198-204`
  chmods the config directory only when it creates it, so a pre-existing `0755` stays `0755`.
  `README.md` states mode `0600` as an assurance the code never establishes.
- Remediation: `awg-quick` refuses a config that is not `0600`/`0400` and warns on a non-`0700`
  directory; the installer chmods the directory unconditionally.
- Regression test: manual — a `0644` config is refused, a `0600` one comes up (run-1 VM).
- Evidence: `run-1 finding record` (F-C6), `run-1 report`

### AWG-011 — IPv6 `::/0` with an IPv4-only `Address` bypasses the tunnel
- Severity: medium · State: fixed · Confidence: confirmed
- Surface: local root config (the common "full tunnel" provider config)
- Affected: all commits before `90147e3`
- Root cause: the retired bash `awg-quick` (shipped up to v0.4.0) prints a warning and returns success for an IPv6 AIP when
  no IPv6 address is configured, so IPv6 keeps the physical default route and real source address
  while `up` exits 0.
- Remediation: fails closed; the `AWG_ALLOW_IPV6_BYPASS=1` opt-out existed only in the retired bash tool. The Python replacement removed it in v0.5.0 and refuses at validation time, before any mutation.
- Regression test: manual — `::/0` without an IPv6 address fails closed and tears the interface
  down (run-1 VM). No automated test in `smoke-test.sh`.
- Evidence: `run-1 finding record` (F-C7), `run-1 report`

### AWG-012 — Publish gate's WireGuard-key rule never matches; quoted filenames skipped
- Severity: medium · State: fixed · Confidence: confirmed (mechanism test run in a scratch repo)
- Surface: local (the publish gate that guards a public repository)
- Affected: all commits before `90147e3`
- Root cause: `tools/publish-scan.py:13` ended the 44-char base64 pattern with `=\b`, and `=` is a
  non-word character, so a key followed by whitespace/EOL never matched; `:43,46-48` split
  `git ls-files` output, which C-quotes non-ASCII names, so those files were reported as scanned
  but never opened (`except OSError: continue`).
- Remediation: lookahead `(?![A-Za-z0-9+/=])` replaces `\b`; `git ls-files -z` with
  `.split("\0")`; unreadable files are reported as findings.
- Regression test: `tools/publish-scan.py --self-test` (fixture-driven guard, plus
  `scan:allow-fixture` markers for the lab keys). `tools/publish-scan.py` /
  `build/awg-dev scan` is a development-repository gate and is not part of the
  public tree; the public tree's gates are what its `make check` and CI run
  (`go-fmt`/`go-vet`/`go-test`, shell syntax, generated patch, `MANIFEST.sha256`
  and manifest coverage; CI also runs `make go-build`).
- Evidence: `run-1 finding record` (F-C8, F-C9), `run-1 report`

### AWG-013 — Arbitrary config path accepted, then loaded as root through `doas`
- Severity: medium · State: fixed · Confidence: unit and exec tests in this tree, **not native** (the native lab run below was made against the retired tool)
- Surface: local unprivileged user (when `doas` permits `awg-quick` without argument restrictions)
- Affected: all commits through `90147e3`
- Root cause: the retired bash `awg-quick` (shipped up to v0.4.0) rewrites only bare names into `/etc/amnezia/amneziawg/`; any
  other argument is used as-is provided it ends in `NAME.conf`, and `auto_su` re-execs
  with the original `ARGS`, so the path survives the privilege transition.
- Original proposed remediation (superseded below): restrict to `/etc/amnezia/amneziawg/*.conf` after `readlink -f`.
- Regression test: `tools/tests/test_awg_quick_unit.py` class `AncestorWalk`
  (five cases, pure) and `tools/tests/test_awg_quick_exec.py` class
  `AncestorWalkExec` (two cases, through `down` and `show`). No test drives `up`
  under a writable ancestor; the refusal is the same check reached earlier.
- Evidence: `run-1 finding record` (F-C10), `run-1 report`
- Fixed twice. In the retired bash tool (`b56bd4f`) by `trusted_config_path()`, whose
  native OpenBSD evidence is `docs/evidence/2026-11-07/native-checks.log` and
  `tools/tests/test_quick_parser.py` — both now retired with that tool. In the
  shipped v0.5.0 Python tool by `check_config_ancestors()` (`sbin/awg-quick:863`):
  the real parent chain of the `realpath` is walked to `/`, `lstat`ed at every
  level, and each ancestor must be UID 0 with `(mode & 0o022) == 0`; the 0600/0400
  file checks remain. Arbitrary **trusted root-owned** paths are preserved, not
  globally banned.
- Confidence for the shipped file: **unit and exec tests in this tree, not native.**
  `check_config_ancestors()` walks the **resolved** chain to `/`, so a writable
  parent or grandparent is refused, and so is a symlink whose target resolves into
  such a chain — the link's own directory is not part of the chain, because
  `realpath` is resolved first and the walk starts at its `dirname`. The tests
  cover the parent, the resolved target chain, `/etc/…` under a root-owned chain,
  the walk's end at `/`, and `down`/`show` refusing the same config; a substituted
  grandparent is exercised by the loop rather than by a test of its own. The native
  lab run above was made against the program this one replaced, so it is historical
  provenance here, not evidence for v0.5.0, and the rewrite's native run has not
  covered this case (`docs/KNOWN-ISSUES.md`, "Not run").
  Residual: hooks are intentional root programs; no claim that untrusted provider
  content becomes safe. Narrow doas policy matrices have not all been rehearsed.

### AWG-014 — Build and install run as root inside a group-writable source tree
- Severity: medium · State: fixed · Confidence: confirmed
- Surface: local (any account that can write a file root will compile)
- Affected: all commits through `96bc196`
- Root cause: `install.sh` ran `make` in `/usr/src/sbin/ifconfig` and
  `/usr/src/sys/arch/amd64/compile/AWG.MP` as root; stock `/usr/src` is `root:wsrc 0775`, so
  whatever is in those makefiles executes as root at the next `--all`.
- Fix: root now only fetches, verifies, stages and installs. `resolve_build_user` picks the
  builder (`--build-user NAME`, default `_awgbuild`; `AWG_BUILD_USER` from the
  environment is ignored; a missing account is an error, never a silent
  root fallback), `tree_trust` walks every component of the build tree after resolving symlinks
  and refuses one owned by a third party or group/other-writable, and `builder_make` runs
  `config`/`make` through `doas -u <builder>`. `--allow-root-build` exists for recovery only and
  prints a warning. The 2026-11-09 re-verification (E2-INSTALLER-B) closed two residual
  root-execution paths: the `.OBJDIR` query that locates the built ifconfig now goes through the
  same `builder_run` path (it previously ran `make -V` as root inside the builder-owned tree),
  and the fsync commit helper is compiled once into the root-owned `$INSTALL_DB` so a
  builder-planted executable cannot be the binary root executes.
- Validation: `tools/tests/test_installer_transaction.py` (17 tests) plus the disposable-guest
  rehearsal `tools/lab/installer-recovery-test.sh` scenario e (a group-writable tree is refused
  with the path, owner and mode). The unprivileged build was proven end to end on OpenBSD 8.0:
  `config AWG.MP` + `make -j2` as `awgbuild` produced a 33.5 MB kernel with
  `awg_encap`/`awg_decap`/`awg_ioctl_set` linked, and that kernel booted (`AWG.MP#0`,
  `awgbuild@…:<sys>/sys/…`).
- Residual: the builder still compiles code that root installs; the integrity boundary is
  `verify_kernel_artifact` plus the manifest, not the compiler. A compromised builder can produce
  a kernel that passes an ELF/symbol check — the same trust any package build carries.
- Evidence: the development-repository finding record (historical run; synthetic logs removed per R2-1)

### AWG-015 — `awg_last_underload` is one static shared by every `awg` interface
- Severity: low · State: fixed · Confidence: confirmed
- Surface: remote, unauthenticated (a flood against interface A)
- Affected: all commits before `90147e3`
- Root cause: `src/if_awg.c:1971` declares the ratecheck timestamp at file scope, so interface B's
  handshakes are judged against A's load for up to `UNDERLOAD_TIMEOUT` (1 s) and drop otherwise
  valid initiations.
- Remediation: the field moved into `struct awg_softc` (`sc_awg_last_underload`).
- Regression test: no automated test — manual check: on a disposable OpenBSD
  8.0 guest bring up two `awg` interfaces (`tools/lab/smoke-test.sh` creates
  `awg0`/`awg1`), flood interface A with initiation-shaped datagrams using
  `tools/lab/hsflood` (the tool `tools/lab/awg007-admission.sh` uses), and
  confirm interface B still completes a handshake and its own error counters
  do not move (`ifconfig awg1`).
- Evidence: `run-1 finding record` (F-K2), `run-1 report`

### AWG-016 — `Jmin` unvalidated; `Jmin > Jmax` accepted and junk packets silently disabled
- Severity: low · State: fixed · Confidence: confirmed
- Surface: local root config
- Affected: all commits before `90147e3`
- Root cause: `src/if_awg.c:3075-3080` range-checks `i_jc`/`i_jmax` only, so
  `awgjc 8 awgjmin 2000 awgjmax 1500` is accepted and `awg_send_junk` (`:1759-1762`) returns
  early — no junk at all, the fingerprint divergence the `Jmax` row claims to fix.
- Remediation: `EINVAL` on `jmin == 0`, `jmin > jmax`, `jmin > 1500` while junk is enabled.
- Regression test: no automated test for the `jmin > jmax` pair; `smoke-test.sh` §2 covers
  `awgjc 65535`, `awgjc 65` and `awgjmax 1501`.
- Evidence: `run-1 finding record` (F-K3), `run-1 finding record`
  (F-B3), `run-1 report`

### AWG-017 — Receive-rekey margin truncated to 16 bits
- Severity: low · State: fixed · Confidence: confirmed
- Surface: local root config (`KeepaliveTimeout` + `RekeyTimeout` summing above 65535)
- Affected: all commits before `90147e3`
- Root cause: `src/if_awg.c:1147-1151` passes `(ka.r_lo) + (rt.r_lo)` to a `uint16_t` parameter
  (`src/awg_noise.h:137`, setter `awg_noise.c:104-113`), so 40000+40000 wraps to 14464 and the
  initiator keeps transmitting on a keypair past the configured receiving rekey point.
- Remediation: the margin widened to `uint32_t`.
- Regression test: no automated test for a sum above 65535; `awg1 timing ranges`
  (`smoke-test.sh` §5) covers the ordinary range pair.
- Evidence: `run-1 finding record` (F-K4), `run-1 report`

### AWG-018 — Padding is not accounted against `if_mtu`
- Severity: low · State: accepted · Confidence: confirmed
- Surface: remote authenticated peer (datagram size) plus local root config (`S4`, CPA, trailers)
- Affected: all commits through `90147e3`
- Root cause: `src/if_awg.c:2197-2212` sizes the transmit packet as `s4 + 16 + payload + padding +
  16` with no `if_mtu` term (`t_mtu` at `:2995` is written, never read), so with `S4` up to 1280
  a 1420-byte transport packet leaves the host fragmented; a 148-byte initiation is answered with
  up to `s2 + 92 + trailer`.
- Remediation: not fixed — README now says to lower `MTU` by `S4`.
- Regression test: manual (fragmentation observed on the wire); `awg1 S1-S4 + header protection
  key` (`smoke-test.sh` §5) exercises the parameters.
- Evidence: `run-1 finding record` (F-K5), `run-1 report`

### AWG-019 — `awg_index_drop()` dereferences a NULL iterator
- Severity: low · State: fixed · Confidence: confirmed (upstream parity)
- Surface: remote authenticated peer (handshake/cookie packets selecting a keypair index)
- Affected: all commits before `90147e3`
- Root cause: `src/if_awg.c:2707-2718` — when `LIST_FOREACH` finds no entry, `iter` is NULL and
  `CONTAINER_OF(iter->i_value, …)` faults before the `KASSERT` can fire; a double drop (or a
  failed `awg_index_set`) panics.
- Remediation: NULL check added — a double drop is a no-op.
- Regression test: no automated test — manual check: the guarded loop in
  `awg_index_drop()` (`grep -n -A20 '^awg_index_drop' src/if_awg.c`) leaves
  `iter` NULL-safe when no entry matches; on a disposable OpenBSD 8.0 guest
  run `tools/lab/wire-test.sh` (malformed handshake/cookie datagrams) and
  `tools/lab/stress-test.sh` (200 version switches with a peer) and confirm
  the kernel stays up and the interface remains usable.
- Evidence: `run-1 finding record` (F-K6), `run-1 finding record`
  (F-B4), `run-1 report`

### AWG-020 — Obfuscation fields read lock-free: torn 32-bit range, half-old HPK
- Severity: low · State: accepted (2026-11-10, `083e0d9`: junk triple snapshotted once, `pktlen` bounded to `buf[1500]`; native runtime NOT TESTED — lock-free read remains, so this is an accepted limitation) · Confidence: confirmed (worst case quantified)
- Surface: remote, unauthenticated datagram racing a `SIOCSAWG`
- Affected: all commits through `90147e3`
- Root cause: `src/if_awg.c:2726-2739` copies `h1..h4` as two 32-bit words each and the 32-byte
  HPK without a lock, so a reconfiguration can yield `r_lo` from the old and `r_hi` from the new
  range (`awg_range_contains`, `:1079`) or a half-old ChaCha key. `sc_awg_s4` is a single 16-bit
  store, so it never splits.
- Remediation: not fixed — an SMR-published snapshot struct is the fix; see "Open items".
- Regression test: no automated test — manual check: accept it as a
  documented limitation (`SECURITY.md` Known limitations; `docs/LOCKING.md`
  §2–§3); with traffic flowing on a disposable OpenBSD 8.0 guest, repeatedly
  change `S1`–`S4`/`H1`–`H4` with `ifconfig awg0` and confirm the tunnel
  recovers on the next handshake/rekey and the kernel stays up.
- Evidence: `run-1 finding record` (F-A3), `run-1 finding record`
  (F-K6/A3), `run-1 report`

### AWG-021 — `Jc` junk burst: up to 64 datagrams (≤96 KB) per handshake
- Severity: low · State: accepted · Confidence: confirmed
- Surface: remote authenticated peer (a rekey); `Jc` comes from config
- Affected: all commits through `90147e3`
- Root cause: `src/if_awg.c:1765` loops `sc_awg_jc` times, each `awg_send_buf` allocating a
  cluster (`len + max_hdr` ≤ 1560) and calling `sosend` on `awg_crypt_taskq`; the cost is queue
  pressure, not overflow.
- Remediation: not fixed — bounded and matches the Linux module.
- Regression test: `awg0/awg1 obfuscation parameters` (`smoke-test.sh` §3, `awgjc 4`); the burst
  itself has no automated test.
- Evidence: `run-1 finding record` (F-A4), `run-1 report`

### AWG-022 — `awg_ispec_parse()` leaks pass-1 allocations on an error path
- Severity: low · State: fixed · Confidence: confirmed
- Surface: local root config (`I1`–`I5` via `SIOCSAWG`)
- Affected: all commits before `90147e3`
- Root cause: `src/if_awg.c:1245-1310` `malloc`s `pkt`/`mods` then `return EINVAL` at
  1253/1274/1277/1297-1310 without freeing; the grammar is deterministic, so the returns are
  unreachable today, each hit leaking up to `AWG_MAX_UDP_PAYLOAD` bytes.
- Remediation: a single `bad:` exit frees them.
- Regression test: no automated test (the path is unreachable with the current grammar);
  `I1 above the UDP payload bound rejected` (`smoke-test.sh` §5) covers the ioctl bound.
- Evidence: `run-1 finding record` (F-A5), `run-1 report`

### AWG-023 — `install.sh` reuses `ifconfig` sources from another release
- Severity: low · State: fixed · Confidence: confirmed
- Surface: local root (installer), a stale `/usr/src/sbin/ifconfig` left by `sysupgrade`
- Affected: all commits through `90147e3`
- Root cause: `install.sh:60-64` checks `conf/newvers.sh` for `$SRCDIR` (sys) only; `:76-86`
  reuses `/usr/src/sbin/ifconfig` on the strength of `[ -f ifconfig.c ]`, so an old release's
  `ifconfig.c` is patched (with offsets) and built against new headers — contrary to `README.md`.
- Original proposed remediation (superseded below): apply the same `newvers`/`$OpenBSD:` ident check and `patch --dry-run`.
  Related: `--tools-only` no longer downloads the kernel tree.
- Regression test: `tools/tests/test_installer_source.py` — pristine/patched/stale source
  identities, run in `make check-tests`. The native stale-file rejection is a transcript, not a
  test.
- Evidence: `run-1 finding record` (F-C12), `run-1 report`
- Current revalidation: fixed locally in `e66d3f5`. `verify_ifconfig_source()` hashes
  pristine `ifconfig.c` (or its retained original) against the release manifest;
  staging applies the current patch with `patch -C -F 0` then `patch -F 0`, and an
  existing patched file must match exactly. Mixed kernel release is fatal, not a
  warning. Native stale-file rejection and unprivileged patched-ifconfig compilation
  passed; unit tests cover pristine/patched/stale identities. Manifest corrected
  against signed 8.0 archives (AWG-035). This did not fix writable-tree races
  AWG-014, which the installer's builder-account and `tree_trust` work fixed
  separately, and it does not establish ABI support for another release.

### AWG-024 — `sync-check.py` exits 0 when upstream added or removed functions
- Severity: low · State: fixed · Confidence: confirmed
- Surface: local (maintainer-facing gate)
- Affected: all commits before `90147e3`
- Root cause: `tools/sync-check.py:75-97,124-126` compute `added`/`removed` but only put
  `conflicts` into the exit status, so a run with unmerged upstream functions reports "all
  mechanical" and exit 0 — `docs/MAINTENANCE.md` treats exit 1 as "there is work to do".
- Remediation: exit 1 whenever anything needs action.
- Regression test: no automated test — manual check: run
  `build/awg-dev sync-check --base <old if_wg.c> --new <new if_wg.c>` (the
  Go port of the former `tools/sync-check.py`, development repository) on a
  pair whose files differ by an added or removed function and confirm exit
  status 1; a clean pair exits 0.
- Evidence: `run-1 finding record` (F-C13), `run-1 report`

### AWG-025 — Glob/split expansion of `Address`, `DNS` and `AllowedIPs`
- Severity: low · State: fixed · Confidence: confirmed
- Surface: local root config
- Affected: all commits through `90147e3`
- Root cause: the retired bash `awg-quick` (shipped up to v0.4.0) expands `${value//,/ }` unquoted, so an
  address/AIP of `*` becomes a directory listing of the directory root ran the script from.
- Original proposed remediation (superseded below): use `IFS=, read -r -a` and quote every use (`set -f` around the parser).
- Regression test: `tools/tests/test_awg_quick_unit.py`
  (`ValidationFields.test_s4_a_glob_in_a_list_value_is_refused_before_any_command`) refuses `*`
  in `Address`, in a comma list, in `AllowedIPs` and in `DNS` before any command is built.
  `test_s6_no_step_ever_uses_a_shell_string` is the weaker companion: it checks each step's
  argv is a list of strings, not that a value never reaches a shell.
- Evidence: `run-1 finding record` (F-C14), `run-1 report`
- Historical revalidation (retired bash tool, `b56bd4f`): `local -; set -f` scoped pathname
  expansion to parsing and ifconfig argv construction, and `test_lists_do_not_expand_filenames`
  covered wildcard `Address`/`AllowedIPs` with a populated cwd. That test retired with the tool.
- Revalidation for the shipped v0.5.0 tool: expansion is not suppressed for these values, it
  cannot occur — their steps are argv lists executed with `shell=False`, and a value carrying a
  glob character is refused by validation before any command exists
  (`tools/tests/test_awg_quick_unit.py::ValidationFields.test_s4_a_glob_in_a_list_value_is_refused_before_any_command`
  refuses `*` in `Address`, in a comma list, in `AllowedIPs` and in `DNS`). Config hooks are the
  documented exception: they are shell programs by design and run through `/bin/sh -c`
  (AWG-004, and `test_s8_hooks_run_through_sh_with_iface_in_env` asserts it). Intentional
  whitespace/comma list separators remain supported; invalid literal network values are left for
  native ifconfig/route validation.

### AWG-026 — `gen-config.sh` prints private keys to stdout by default
- Severity: low · State: fixed · Confidence: confirmed
- Surface: local operator (terminal scrollback, `script(1)` logs, screen shares)
- Affected: all commits through `90147e3`
- Root cause: `tools/gen-config.sh:33,37-48,50-91` emit two private keys and the PSK on stdout and
  pass the server key through `ifconfig awg9 awgkey "$SPRIV"` argv; the script sets no umask and
  creates no file, so the `umask 077` redirect is documented only in its own header.
- Original proposed remediation (superseded below): default to a `umask 077` / `install -m 600` pair file, `--stdout` for
  the current behaviour.
- Regression test: `tools/tests/test_gen_config.py` (the unit contract the revalidation below
  names; it runs in `make check-tests`). The native `sh -x` generation is a transcript, not a test.
- Evidence: `run-1 finding record` (F-C15), `run-1 report`
- Current revalidation: fixed locally in `393b68a`. Default `pair.conf` is created
  exclusively with umask 077, mode 0600; `--output` selects a new file and `--stdout`
  explicitly exports plaintext. Private keys go through `awgkey -`; tracing is off
  before generation. Failed generation removes its incomplete output and its own
  helper interface; pre-existing awg9 is never modified. Endpoint/CIDR checks reject
  config injection, IPv6 endpoints retain brackets, H values are distinct with a
  bounded collision retry. Generation still uses OpenSSL and /dev/random CSPRNGs.
  Unit contract tests and native OpenBSD `sh -x` generation passed. The small legacy
  generator intentionally supports IPv4 tunnel addresses, with IPv4/IPv6 endpoints.
  Evidence: `docs/evidence/2026-11-07/generator-native.log`, `tools/tests/test_gen_config.py`.

### AWG-027 — `awg_send_hs` trailer arithmetic is overflow-free; `MCLGETL` failure handled
- Severity: info · State: accepted · Confidence: confirmed
- Surface: n/a (verification result, no attacker input)
- Affected: all commits through `90147e3`
- Root cause: `src/if_awg.c:1729-1737` computes `total = padding + len + trailer` in `size_t`
  (≤ window + len), and `awg_send_buf` (`:1009-1028`) guards `len + max_hdr > MAXMCLBYTES` and
  checks `M_EXT` after `MCLGETL` before `m_align`.
- Remediation: no change needed.
- Regression test: `awg0/awg1 obfuscation parameters` and the handshake case (`smoke-test.sh` §3).
- Evidence: `run-1 finding record` (F-A6)

### AWG-028 — `awgversion legacy` with `awgiN` resurrects the previous I-packet
- Severity: info · State: fixed · Confidence: confirmed
- Surface: local root config
- Affected: all commits before `90147e3`
- Root cause: `src/if_awg.c:3135-3141` (`awg_reset_3_1`) uses the caller's array as scratch — it
  frees the freshly parsed `ispec[i]` and moves the device's old struct into it, so the install
  loop at `:3384-3394` stores the *old* I-string back and the new value is discarded.
- Remediation: the reset path gets its own scratch array.
- Regression test: manual (set `awgversion legacy` with `awgi1` on an interface that had an `I1`);
  `smoke-test.sh` §2 covers `3.1-only parameter rejected on a legacy interface` and
  `I1 rejected on a legacy interface`.
- Evidence: `run-1 finding record` (F-K7), `run-1 report`

### AWG-029 — `/sbin/ifconfig` is overwritten with no backup
- Severity: info · State: fixed · Confidence: confirmed
- Surface: local root (installer)
- Affected: all commits through `96bc196`
- Root cause: `install.sh` installed over `/sbin/ifconfig` with no copy of the stock tool, so a
  bad build replaced the tool used to bring up any interface; `--rollback` restored `/bsd` only.
- Fix: before anything is replaced, `write_backup_pair` records a manifest
  (`/var/db/awg-install/manifest`: release tag, `uname -r`/`-v`, backup and installed sha256 for
  `/bsd`, `/sbin/ifconfig` and `/usr/include/net/if_awg.h`) and copies the pair to
  `/bsd.awg-prev` + `/sbin/ifconfig.awg-prev`; `record_installed_pair` records what was installed.
  `--rollback` restores both, verifying each against the manifest and keeping a safety copy of
  the current pair so a half-failed restore never leaves a mismatched kernel/tool. A missing
  ifconfig backup is refused unless the operator passes `--rollback-kernel-only` (documented as
  unsafe). `--check` reports the pair against the manifest and `/var/db/kernel.SHA256`.
- Validation: `tools/lab/installer-recovery-test.sh` on a disposable OpenBSD 8.0 guest, six
  scenarios all succeeded: paired rollback restores both files byte-identically; a failed ifconfig
  install still leaves a restorable pair; a missing ifconfig backup is refused and
  `--rollback-kernel-only` restores `/bsd` alone; a truncated `/bsd.awg-prev` is refused with
  `/bsd` untouched; a group-writable tree is refused; `--check` prints pair, trust and build user.
- Residual: KARL relinks `/bsd` at boot, so the on-disk hash legitimately differs from the staged
  artifact — `--check` therefore compares `/var/db/kernel.SHA256` for integrity and reports the
  manifest difference as a relink note rather than a failure. The rehearsal swaps a copy of the
  running kernel instead of rebuilding, and does not reboot between scenarios.
- Evidence: `tools/lab/installer-recovery-test.sh` output in `docs/evidence/2026-11-07/`;
  `tools/tests/test_installer_transaction.py`

### AWG-037 — `struct awg_aip_io` declares `addr_bytes` as a single byte
- Severity: low · State: rejected (2026-11-10, scalar/ABI claim; native ABI NOT TESTED) · Confidence: confirmed
- Surface: local privileged (an ioctl consumer other than the bundled ifconfig)
- Affected: `src/if_awg.h:57-64` at `96bc196`
- Root cause: the union member is `uint8_t addr_bytes;` where upstream `if_wg.h` has
  `uint8_t addr_bytes[16];`. Any consumer that reads an IPv6 allowed-ip through `addr_bytes`
  gets one byte of it. The bundled ifconfig is unaffected: it reads `a_af` + `a_ipv6`/`a_ipv4`.
- Not exploitable by itself: the kernel fills the union by address family and the size of the
  enclosing structure is what the ioctl checks, so this is an API inconsistency, not a
  memory-safety bug in the driver.
- Fix: one line (`uint8_t addr_bytes[16];`), but it changes the size of `struct awg_aip_io` and
  therefore the ioctl ABI, so the kernel and the patched ifconfig must be rebuilt and installed
  as a pair, and the staged-ifconfig gate must be re-run. Deferred to the next build cycle rather
  than changing an ABI on a release-candidate tree that has already been exercised.
- Regression test: none yet; the negative test belongs with the ABI probe (`AWG-036` family).
- Evidence: `src/if_awg.h:57-64`; found by the delegated build/ABI worker, verified by the
  maintainer against upstream `sys/net/if_wg.h`.

### AWG-030 — `awgversion legacy` frees an uninitialised stack array (kernel panic)
- Severity: medium · State: fixed · Confidence: confirmed (panicked `AWG.MP#4`, clean on `AWG.MP#5`)
- Surface: local root config. Reachable from `awg-quick` and from a plain
  `ifconfig awg0 awgversion legacy` on any 3.1 interface, no traffic required.
- Affected: every commit from the 3.1 support up to `90147e3` (introduced with the
  ispec-ownership fix in that commit's parent work).
- Root cause: `awg_reset_3_1()` did `awg_ispec_free(&old[i])` before assigning, while the only
  caller hands it an uninitialised `struct awg_ispec dropped[AWG_ISPEC_COUNT]` from the stack
  (`awg_ioctl_set`, `src/if_awg.c:3380`). `free(9)` on whatever the stack held panics:
  `panic: free: non-malloced addr 0xffff80001c8e81b0 type devbuf`, trace
  `free -> awg_reset_3_1 -> awg_ioctl_set -> awg_ioctl -> ifioctl -> sys_ioctl`.
- Remediation: `awg_reset_3_1()` no longer frees the array it fills — it just moves ownership —
  and the caller zeroes `dropped` first, so the ownership transfer has one owner at each step.
- Regression test: `stress-test.sh` §1 (200 `3.1 -> legacy -> 3.1` switches with a peer present)
  and `matrix-test.sh` §7 (three consecutive round trips). Pre-fix, `wire-test.sh`'s version
  switch alone reached it.
- Evidence: `dmesg` capture of the panic in the session log; `show panic` / `trace` at the `ddb>`
  prompt. A follow-up test proposal (development repository, not shipped) proposed the
  concurrency/version-switch layer that found it.

### AWG-031 — The kernel build's exit status is masked, so the installer can report success with no kernel
- Severity: medium · State: fixed · Confidence: confirmed (reproduced on the guest)
- Surface: local root install. Not remotely reachable; the cost is an operator who believes a
  security rebuild happened when it did not.
- Affected: every installer up to `2aa0ec5`.
- Root cause: `make -j"$(sysctl -n hw.ncpu)" 2>&1 | tee -a "$LOGFILE"` reports **tee's** exit
  status. A build that dies (out of disk, compiler error, a tree that does not match the release)
  therefore looks successful, and under `set -e` the script continues to the install step.
  Observed on the second lab VM: `INSTALL_OK seconds=455` was printed with no `bsd` anywhere in
  the compile directory.
- Evidence: `MAKEFLAGS=-bogus make ... | tee -a log; echo $?` prints `0`; the same command
  without the pipe returns non-zero.
- Remediation: the build logs to `$LOGFILE` and its status is checked with `if ! make ...`;
  a failure prints the last 20 lines and stops. The artifact is additionally verified before
  it can reach `/bsd` (ELF, size, `awg_encap` symbol — `--build-only`/`--kernel-only`).
- Regression test: `verify_kernel_artifact()` runs on every `--build-only`/`--kernel-only`;
  the failure branch was checked by hand with a bogus `MAKEFLAGS` (no automated case: forcing a
  real compile failure would need a broken tree).

### AWG-032 — Untrusted PR workflow can reach a persistent privileged runner
- Severity: high · State: fixed · Surface: supply chain, external PR author if a
  self-hosted runner is registered and OPENBSD_RUNNER enabled.
- Evidence at `dd73442`: `.github/workflows/ci.yml` pull_request + kernel job gated
  only by a variable, root-required installer. Read-only GITHUB_TOKEN does not
  contain arbitrary code execution on the runner or protect its persistent state.
- Fix: `e66d3f5` removes the self-hosted job, not merely its PR condition; PRs run
  hosted checks with read-only contents and checkout credentials not persisted.
- Validation: `test_ci_never_schedules_persistent_self_hosted_runner`; GitHub API
  observed zero repository runners and read-only default workflow permissions.
- Residual: local patch not pushed in this session. Do not register a privileged
  runner without out-of-workflow branch/runner-group isolation and disposable VMs;
  a PR can edit its own workflow condition. No production runner is authorized.

### AWG-033 — Broken CI signify output plumbing and masked verifier status
- Severity: low · State: fixed · Surface: release/operational verification gate.
- Evidence at `dd73442`: ci.yml ran signify then a grep with no input; install.sh
  masked signify status with `|| true` and parsed human-readable aggregate output.
  This is a gate-integrity finding, not a demonstrated signature bypass.
- Fix: `e66d3f5`, shared `tools/verify-release.sh`: select exactly one named source
  archive, use stock trusted release key, propagate signify exit status directly.
  Removed CI kernel step is not represented as a successful kernel build.
- Validation: real generated signify signatures: valid selected archive passes
  even with absent unrelated manifest entries; bad/missing signature, wrong key
  and modified archive fail. Native OpenBSD valid/corrupt fixture also exercised.
- Residual: existing source directories are a separate trust boundary (AWG-014).

### AWG-034 — Interop transfer PASS without successful delivery
- Severity: medium · State: fixed · Surface: operational release/test evidence.
- Evidence at `dd73442`: interop-test.sh ignored sender status and discarded receiver
  bytes, reporting PASS from elapsed seconds. Native OpenBSD rejects its `nc -l -p`
  listener syntax; parent reproduced sender failure before correcting the listener.
- Fix: `aff71b9`: require sender success, exactly 8388608 receiver bytes and the
  known SHA256 of the non-secret zero fixture. Use native nc listen syntax and
  track its actual PID, not pkill -f. Opt-in disposable-lab guard, refuse existing
  awg0, leave PF unchanged, pinned known_hosts default.
- Validation: sender failure and receiver corruption regressions; corrected
  two-VM run passed handshake, ICMP, bytes+digest and counters. Earlier failed and
  timed-out attempts are retained; no throughput inference from this test.
- Residual: trusted A_SSH/B_SSH overrides are shell commands. Fixed-port readiness,
  abrupt SSH loss and all path/metacharacter overrides need broader lab tests.

### AWG-035 — Incorrect userland baseline digest and manifest path resolution
- Severity: low · State: fixed · Surface: supply-chain/provenance tooling.
- Evidence: starting manifest ifconfig hash `98badbbbb05c706fd1fc65e0b9b66fe5bdcd0272de974c0fd7dc8b00533d052d`
  did not match `ifconfig.c` from the release-key-verified 8.0 src.tar.gz.
  upstream-diff.py incorrectly resolved sbin/ below sys/ rather than beside it.
- Fix: `e66d3f5`: use verified archive hash
  `6266edbd533c0789383678a50fa22e859693f1f64b37cb42e656e1f02c6e4e34`,
  resolve userland against tree.parent, and record chacha_private.h for HP KAT.
- Validation: signed sys/src archive digests checked, all baseline entries match;
  test_userland_resolves_beside_sys_tree checks both presence and missing failure.
- Residual: base-release identity intentionally rejects unreviewed errata-modified
  ifconfig; update provenance and patch after review, never silently bypass hash.

### AWG-038 — `awgctl` cannot pledge: SIOCSAWG/SIOCGAWG are not in the kernel's PLEDGE_INET group
- Severity: medium · State: fixed · Confidence: confirmed (ktrace + rebuilt kernel + clean-tree install)
- Surface: local privileged management tool (`sbin/awgctl`)
- Affected: OpenBSD 8.0 `sys/kern/kern_pledge.c` (baseline
  `0d73ac5f2e792968f94ebd8de0c3e465c5711072c4cbb0ba9cfec2d07060583d`), ioctl→promise
  switch; `src/if_awg.h:39-40` declares the two numbers.
- Root cause: `sys_ioctl(2)` maps an ioctl request to a promise by a `switch (com)` that
  names neither `SIOCSAWG` (223) nor `SIOCGAWG` (224), so both fall through to
  `pledge_fail(p, EPERM, PLEDGE_TTY)`. A tool that pledges `stdio rpath inet …` is
  SIGABRTed (`Abort trap (core dumped)`, exit 134) on its first `SIOCGAWG`; `ktrace`
  shows `PLDG ioctl, "tty", errno 1` immediately before `PSIG SIGABRT`.
- Fix (maintainer decision: ship it — this project already installs a custom kernel, so
  the base-system change is coherent): `kern_pledge.c` gains the two cases in the
  `PLEDGE_INET` group plus `#include <net/if_awg.h>` for the constants. The hunk is
  generated from `src/kern_pledge.c.orig` → `src/kern_pledge.c` by `generate-patch.sh`,
  so `awg-openbsd.patch` carries it, and `install.sh:install_pledge_hunk` applies it
  before `config AWG.MP` (idempotent, verified against the recorded release baseline).
- Regression test: `tools/lab/awgctl-test.sh` runs `awgctl show`/`up`/`add`/`del` against
  the running kernel; the shipped pledge set is `stdio rpath inet route tty dns proc exec`
  (`route` for `getifaddrs`, `tty` for the two ioctls).
- Evidence: `docs/evidence/2026-11-08/w1-pledge-hunk.log` — VM 2205, kernel `AWG.MP#2`
  built through `install.sh --all` from a tree whose `kern_pledge.c` was the stock 8.0 file,
  `/bsd` sha256 `8770841a…0fc398`; `awgctl show awg0` exits 0 on a legacy interface (the
  pre-fix binary died with `Abort trap (core dumped)`, rc 134).

### AWG-039 — the unprivileged build step assumes a `doas` rule for the build user
- Severity: low · State: fixed-unverified (2026-11-10, `su -m` preferred; native `su(1)` NOT TESTED) · Confidence: confirmed on a lab guest
- Surface: operational / installation (supply-chain adjacent)
- Affected: `install.sh:126` —
  `( cd "$dir" && doas -u "$BUILD_USER" sh -c "$cmd" )`.
- Root cause: the privilege drop to `_awgbuild` is expressed with `doas -u`, which requires
  an explicit `permit … as _awgbuild` rule. A stock OpenBSD host whose `doas.conf` holds only
  `permit nopass <admin> as root` (the shape the runbooks produce) makes every build step
  fail with `doas: Operation not permitted`, so `install.sh --all` stops after
  `==> building as _awgbuild` with `ERROR: ifconfig build failed`.
- Impact: fails closed — no build runs as root, so this is a deployment blocker, not a
  privilege bug. It is still a defect: the runbook does not mention the rule and the failure
  arrives halfway through an install.
- Fix (proposed): when running as root, prefer `su -m "$BUILD_USER" -c "$cmd"` (root needs no
  `doas` rule to change user), and fall back to `doas -u` only when not already root; print
  the exact `doas.conf` line to add when neither works. Document the requirement in
  `docs/DEPLOY-vps.md` either way.
- Validation: reproduce on a disposable guest (`permit … as root` only), apply the change,
  re-run `install.sh --all`, confirm the build runs as `_awgbuild`
  (`ps -o user -p <cc1 pid>`) and the install completes.

### AWG-040 — `awgctl up` could not open any config after `unveil(2)` (regression, fixed)
- Severity: high (feature-breaking) · State: fixed · Confidence: confirmed on a live guest
- Surface: local privileged management tool (`sbin/awgctl up`)
- Root cause: `open_trusted()` opened the config descriptor first — correct — but then walked
  the path's ancestors with `stat(2)` *after* `unveil(NULL, NULL)`. Lookup of a parent outside
  the unveiled subtree returns `ENOENT`, so every `up` (default path and `--config` alike)
  failed with `/etc/amnezia: No such file or directory` while the file was present and
  correctly owned. Introduced by the trust-chain hardening in the same round; that
  hardening commit belongs to an out-of-tree workspace and resolves in no ref of this
  repository, so it is not cited here.
- Fix: the check now matches the confinement the kernel actually enforces — the path must
  begin with `CONF_DIR "/"`, `CONF_DIR` itself is `stat(2)`ed for root ownership and mode, and
  the file is verified through `open(2)`+`fstat(2)` (mode 0600/0400, root-owned, regular). A
  config outside the directory is refused with an explicit message instead of `ENOENT`.
  The fix commit belongs to an out-of-tree workspace and resolves in no ref of this repository, so it is not cited here.
- Regression test: `tools/lab/awgctl-test.sh` case `up --config` (peer count 2 → add 3 →
  del 2 → up again 2) plus the refusal case; evidence in
  `docs/evidence/2026-11-08/w1-pledge-hunk.log`.

### AWG-041 — `install.sh` has no host lock: two concurrent runs truncate `/bsd`
- Severity: high (can leave a host unbootable) · State: fixed-verified on Linux (2026-11-10, `4d47f85`: dead `verify_lock_held` deleted, in-run takeover refused; native lock paths NOT TESTED) · Confidence: observed
- Surface: operational / installation
- Root cause: nothing serialises a second `install.sh` against the first. Observed: the run
  that installed `/bsd` (manifest `installed_bsd_sha256=8770841a…`, `installed_at`
  10:28:02Z) was followed within two minutes by `/bsd` at **0 bytes** with `/bsd.awg-prev`
  and `/bsd.awg-staging` both gone. Two other worker instances and one orchestrator session
  were issuing commands to the same guest in that window; the individual writer was **not
  isolated**, which is the point — without a lock there is no way to attribute or prevent it. The guest kept running (the kernel was already in
  memory) and only a reboot would have exposed the damage.
- Fix (proposed): take an exclusive lock (`flock` on `/var/db/awg-install/lock` or `mkdir`
  based) for the whole run, refuse with a clear message when another instance holds it, and
  never unlink the backup pair before the new `/bsd` is verified and `sync`ed. Validate that
  `/bsd` is a non-empty file with the expected hash before the run exits successfully.
- Evidence this happened: manifest `installed_bsd_sha256=8770841a…` vs `ls -l /bsd` → 0 bytes
  at the next check; repaired from `…/compile/AWG.MP/obj/bsd` and re-verified by rebooting.

## Rejected claims

- **R-1 (from AWG-001) — `m_pullup` reads past one cluster.** Counter-evidence: `m_pullup()` in
  OpenBSD 8.0 `sys/kern/uipc_mbuf.c` allocates `space = adj + len` via `MCLGETL` (up to
  `MAXMCLBYTES`) and memcpy's the whole length into that cluster, so the returned mbuf is
  contiguous for the entire packet; when `space > MAXMCLBYTES` it returns NULL and `awg_input()`
  drops the datagram. Confirmed in the VM: 32 KB datagrams to the port leave the kernel healthy.
- **R-2 (from AWG-002) — the 9216-byte threshold.** `MAXMCLBYTES` is 64 KiB in 8.0
  (`sys/sys/mbuf.h`) and the cluster pools go up to 64 KiB, so the panic is real only above
  ~65 KB of aggregate packet+padding. The fix uses the real constant.
- **R-4 — "`SIOCAIFADDR: File exists` on an awg(4) interface means the driver rejects IPv6".**
  Counter-evidence (2026-11-08, VMs 2203/2204, both `AWG.MP#11`): the address table is global
  and keyed by address, so an address can live on only one ifnet at a time. In one boot,
  `ifconfig awg0 inet6 fd00:77::1/64` returned 0 and installed the address; the same command
  on stock `wg0` then failed with `SIOCAIFADDR: File exists`, while a fresh `fd00:78::1/128`
  was accepted by `wg0`. The refusal therefore tracks the address, not the driver. Earlier
  matrix rows that read as AWG IPv6 failures were harness artefacts (no reciprocal IPv6
  allowed-IPs were installed). Evidence: a matrix-address report in the development repository. The driver's IPv6 data path is still only partially tested — the
  dual-stack traffic test is a separate task.
- **R-3 (from AWG-003) — "no eval needed" applied to all numeric fields.** Only `S1`–`S4` were
  interpolated into `(( ))`; the other numeric fields went to `ifconfig`, which validates them.
  All are validated now, so the distinction is moot.

## Threat model deltas (`SECURITY.md` at `90147e3`)

- New threat-model bullet: **`DisableCookies = on` removes the pre-handshake gate** — with cookies
  on, a sender answers a cookie challenge and is rate limited per address *before* the X25519 in
  `consume_initiation`; with it off, every queued initiation costs one X25519 and only
  `MAX_QUEUED_HANDSHAKES` bounds the work (AWG-007).
- Eight new known-limitation rows: jumbo MTU + `S4` over `MAXMCLBYTES` (AWG-002), `awg-quick` key
  on the command line (AWG-005), numeric config values in an arithmetic context (AWG-003), config
  file/directory modes (AWG-010), IPv6 `::/0` bypass (AWG-011), unverified source downloads
  (AWG-006), fixed `/tmp` paths (AWG-009), publish-gate key rule (AWG-012).
- New section **"Userspace: config files are root programs"** stating that the `eval`ed hooks make
  a config a root program, and that the key/arithmetic/permission fixes close the accidental
  paths, not the deliberate one (AWG-004).
- Pre-existing rows re-checked against the code and confirmed accurate: `S1`–`S4` ≤ 1280,
  `awg_send_buf` `M_EXT`/`MAXMCLBYTES`, UDP window clamp 1500, `I1`–`I5` above `if_mtu`,
  `conf/files` `wg | awg`, `Jmax` > 1500, H1–H4 legacy overlap, lock-free obfuscation fields.
  The "Timings were not cross-checked" row is now qualified: fixed on merged ranges with the lower
  bounds (AWG-008).

## Open items — owner-facing decisions

- **AWG-014 — fixed and validated:** the installer no longer runs `make` as root,
  including the `.OBJDIR` query, which goes through `builder_run` like the builds.
  The builder account compiles, `tree_trust` (symlinks resolved) refuses a tree a
  third party can write, and root only verifies and installs (the fsync helper is
  compiled into the root-owned install DB, not the builder-writable work dir).
  Proven by an unprivileged 8.0 build that booted, and by the refusal scenario in
  the lab rehearsal. See the AWG-014 entry for the residual trust in the builder.
- **AWG-029 — fixed and rehearsed:** the kernel and `/sbin/ifconfig` are backed
  up, recorded and restored as a pair, with a documented kernel-only escape hatch
  and a safety copy on every restore. Six disposable-guest scenarios pass.
- **AWG-020 — existing accepted limitation:** no snapshot/locking refactor here.
  Keep live parameter changes controlled; broader authenticated-traffic soak and
  lifetime/lock-order proof remain outstanding, not silently waived.
- **Legacy H collisions — existing compatibility decision:** retained. Prefixes
  can equalize lengths; do not promise collision configurations always handshake.
  Collision/overlap interop against official clients remains NOT RUN.
- **AWG-013/023/025/026:** local fixes and revalidation are recorded above.
- **Closed in this pass:** clean verified kernel build and boot (OpenBSD 8.0,
  unprivileged compile, `AWG.MP#0`/`#11` booted); official amneziawg-go tunnels in
  both directions for the legacy profile and for 3.1 S3/S4 + header protection,
  8 MiB per direction with matching sha256; paired rollback rehearsal in a
  disposable guest.
- **Still outstanding:** old/new ABI mismatch matrix beyond the size-probe probe;
  Linux kernel module, Android and Windows clients; IPv6 tunnel traffic, roaming,
  rekey/loss/NAT/MTU; fault injection; long soak and a bounded fuzz corpus; a full
  `install.sh --all` run with a real build followed by a reboot; rescue-mode
  recovery; reproducible constrained (1 vCPU/1 GB) benchmarks. These are NOT RUN,
  not PASS and not human-accepted exceptions.

## Process

- **Adding a finding:** append a section to this register with the next free `AWG-` id, ordered by
  severity, with all seven fields filled. Missing fields say "n/a", not blank.
- **Closing a finding:** a finding moves from `open` to `fixed` only with a named regression test —
  a case in `tools/lab/smoke-test.sh` (the PASS/FAIL gate `docs/TESTING.md` refers to),
  `tools/publish-scan.py --self-test` for the development-repository publish
  gate, or an explicitly named manual procedure. A finding with no automated
  test keeps "no automated test" in the register and names the manual check it
  relies on. The public tree does not carry the publish scan, the lab scripts or
  the citation gate; its gates are `make check` and the public CI workflow.
- **A compiling patch is not a closed finding.** `90147e3` is the proof of the rule: the kernel
  built and `AWG.MP#1..#4` booted, and each fix still needed a run in the OpenBSD 8.0 VM
  (`ifconfig awg0 create`, handshake, counters, malformed datagrams) before the finding closed.
- **Verification notes** (not findings, recorded so they are not re-litigated): k1's timing
  arithmetic check — every `arc4random_uniform()` argument is guarded, all range endpoints
  ≤ `UINT16_MAX`, retry work bounded by `t_max_handshake_retries`; h2b's ABI check — the ifconfig
  patch includes `<net/if_awg.h>`, so `awg_data_io`/`awg_interface_io`/`awg_peer_io` layouts are
  shared by construction, `SIOCSAWG`/`SIOCGAWG` are `_IOWR` 223/224.
- **Repo consistency items found while testing** (fixed in `90147e3`, tracked here for the
  record): `awg-openbsd.patch` was stale by 67 lines and `generate-patch.sh --check` now gates
  drift; `tools/lab/install.conf.example` used autoinstall keywords that do not exist, so the
  documented lab install produced no user and no ssh.

---

**Identifiers.** Commit identifiers in this document name commits from the preparation repository's history *before* v0.5.0 was published. That history was rewritten once, before the release, for identity and content hygiene; the commits it names were replaced, so they do not resolve here. They are recorded as provenance, not as current evidence, and `make check-citations` reports them as such rather than failing.
