# Release notes — v0.4.0

**Identifiers.** Commit identifiers in this document name commits in the private
preparation repository the release was built in. That history was not published,
so they do not resolve here: they are recorded as provenance, not as current
evidence, and `make check-citations` reports them as such.

Baseline: the v0.3.0 tree, plus everything below. The v0.3.0 notes stay where
they are, unchanged — `docs/RELEASE-NOTES.md` — because the traceability matrix
anchors line numbers in them.

## What this release adds

### A first-party configuration generator

`tools/awg-config-gen` produces the server and client halves of a working pair
without a third-party script:

- legacy AmneziaWG and 3.1 profiles, with or without a pre-shared key;
- MTU derived from the outer transport rather than guessed (the single most
  common cause of "it connects and then stalls" — KI-06);
- `new`, `peer` and `check` subcommands, plus `--dual-stack` for v4+v6 tunnels;
- secrets never printed: keys are written to the files you name and the tool
  refuses to overwrite them silently.

77 tests cover the generator, including the second-peer regressions found during
review (forked server key, the `<set, not printed>` marker leaking into output,
a peer rewriting a manifest it does not own). Usage: `docs/AWG-CONFIG-GEN.md`.

### Live field evidence, and one more thing that does not work

The 2026-12-03 pass on a netcup OpenBSD 8.0 VPS records what actually ran:
legacy tunnels, legacy with PSK, an AWG 3.1 tunnel, bidirectional traffic over
each, IPv4 and IPv6 egress, and a single DNS resolver with the `:53` pass in the
right place. The sanitised report and the digests are under
`docs/evidence/2026-12-03-netcup/`.

The same pass settled KI-08 with a controlled A/B: **a client file that carries
a `Version` key is refused by the official client** — it will not even import as
a tunnel — while the same file with that key removed connects. Do not put
`Version` in a client config.

### A real bug in `awgctl show`

Writing the isolation tests turned one up: `show_interface()` wiped and freed
the GET buffer while the slot stayed registered, so `cleanup_active_cfg()` —
which runs on every exit path — wiped and freed the same block a second time.
It now releases through `secret_free()` like the rest of the file.

### The gate is green, and it means something

`make check` now passes end to end on a Linux host and in CI:

```
Ran 488 tests
OK (skipped=2)
repository checks: OK
```

Getting there was six root causes, not one: an installer sandbox that used one
directory as both the repository mirror and the install root; a `make` shim that
ignored `OBJDIR`; a port probe that treated `TIME_WAIT` as free; a name-bound
test pinned to the second of two refusals; 11 traceability anchors pointing at
re-flowed lines; and one allocation-trace expectation. Two were only visible in
CI: the `dd` shim printed ELF magic with bash's `\x7f`, which `/bin/sh` on the
runner (dash) printed literally, and the install shim copied onto a destination
an earlier step had already installed read-only.

The secret/personal-path scan is clean for the first time since v0.3.0: the
fixtures are marked with the scanner's own pinned-shape mechanism, and the
`10.231.x` subnet the field test used no longer appears in published examples.

## What this release does not claim

- **It has not been built or run on OpenBSD 8.0 from this tree.** The v0.3.0
  source shipped without `sbin/awgctl` and did not build; that is fixed here, and
  the host suite exercises the same code paths, but a native build and a boot on
  the target OS is `NOT RUN` for this tag. Treat the first install as a lab step.
- **AWG 3.1 is proven to carry traffic, not to be fast.** Throughput, latency,
  concurrent clients and rekey behaviour under load on 3.1 are `NOT RUN`.
- **No soak, leak-freedom or long-run stability run.** The peer list is still
  replaced non-atomically (an accepted limitation, AWG-020 family).
- **OpenBSD 7.9 remains compile-only**, as it was in v0.3.0.

Known issues, unchanged where they are unchanged and updated where this release
moved them: `docs/KNOWN-ISSUES.md`.
