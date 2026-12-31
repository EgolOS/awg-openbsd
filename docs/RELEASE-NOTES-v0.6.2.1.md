# AmneziaWG for OpenBSD v0.6.2.1

**A small patch release on the `v0.6.2` tree.** All fixes and measurements of
[`v0.6.2`](RELEASE-NOTES-v0.6.2.md) are carried forward unchanged. This patch
adds the opt-in public IPv4 endpoint detection requested for a first-device
wizard behind NAT and makes sure that new source file ships in the exported
public tree.

## What changed

- **Opt-in public IPv4 detection for `awg-setup` (KI-25).** On an empty
  endpoint answer, when the egress interface has a single globally routable
  IPv4 address, nothing changes: detection stays local and makes no network
  call. A host whose only egress IPv4 address is private or CGNAT still refuses
  with exit 2 and asks for `--endpoint` unless the new `--detect-public-ip`
  flag is passed. With that flag, only in that single-address non-global case,
  the wizard makes one HTTPS GET to the fixed host
  `https://api4.ipify.org/`: IPv4-only (`tcp4`), certificate verification
  required, at most 64 response bytes, 2-second total limit, no redirects,
  no proxy, no retry and no fallback. The answer must be one globally routable
  IPv4 address; the plan names its source as
  `detected via HTTPS echo (api4.ipify.org)`. Any failure exits 2 before a
  write and points at `--endpoint`. The flag is off by default, cannot be
  combined with `--endpoint` or `--status`, and is refused on the add-device
  path because managed state fixes the endpoint. Explicit endpoints, local
  global addresses, multiple/no/link-local egress addresses and flag-off runs
  make no echo request. The Python parity oracle mirrors the flag and usage;
  Go tests are in `cmd/awg-setup/public_ip_test.go` and
  `cmd/awg-setup/ki25_test.go`.
- **Public export completeness.** The export keeps `cmd/*/*.go` (with tests
  stripped as before), so the new `cmd/awg-setup/public_ip.go` travels with the
  public tree and `make go-build` rebuilds all three shipped tools. Release
  notes for this patch are included in the exported tree and manifest.

## What was verified

| Claim | Evidence |
|---|---|
| Development gates | `make check` rc=0 on the candidate tree (`repository checks: OK`), including gofmt, vet, Go tests, generator/export/parity goldens, citations, manifest and repository checks; core parity replay is 23/23 |
| Public tree gates | Exported candidate builds `awg-quick`/`awg-setup`/`awg-config-gen` for openbsd/amd64, passes its script syntax, patch, manifest and Go gates, and the public release workflow passes on GitHub Actions |
| Native OpenBSD 8.0 guest | Disposable OpenBSD 8.0 amd64 guest (`AWG.MP#1`) with installed tools matching the build byte-for-byte: on NAT `vio0` (`10.0.2.15`) `--detect-public-ip` reached the read-only plan with the live echo address and `detected via HTTPS echo (api4.ipify.org)`, declined `n` with exit 1 and left the state root absent; flag off refused with exit 2 naming `--endpoint`; outbound TCP/443 blocked by lab PF failed with exit 2 (`connection failed`, state root absent) after 0.96 s |
| Certificate/limits/error tests | Go unit tests cover TLS certificate class matching, redirect refusal, proxy/transport shape, response-size limit, stalled-transport 2-second timeout, non-global/IPv6/malformed answers and every CLI refusal path; Python oracle checks pass |

## What this release does not claim

- It does not change the `v0.6.2` kernel, `ifconfig`, `awgctl`, installer
  transaction or any other shipped tool. The limits and not-run items in
  [`KNOWN-ISSUES.md`](KNOWN-ISSUES.md) still stand.
- The native PF-blocked run observed the connection-failure class; the
  2-second deadline path is covered by the adapter unit test. A post-release
  follow-up on the same guest measured the timeout natively too: a local
  TCP/443 listener that accepts but never answers TLS gave exit 2,
  `failed (request timed out after 2s)` in `time` real 2.52 s, with the
  state root absent (native test record in the development repository, not shipped).
- No upstream OpenBSD report is part of this release; the 8.0 driver
  divergence remains documented in [`UPSTREAM-TRACKING.md`](UPSTREAM-TRACKING.md).

## Acceptance pins

- **Tag:** `v0.6.2.1` → commit `fb9e4d912914ec39c51710dd307593d7d90ad40d`, tree
  `71e4223eeafd8e107a537cc56c0a10da4d7f71ec`.
- **Archive:** sha256
  `646aae2c9f586355342edc52607e17949ce690d60c886befc00db8495e8b08da`
  (6 558 155 bytes), built from the tagged tree by
  `tools/create-release-archive.sh`; every staged tool reports
  `ELF 64-bit LSB executable, x86-64, version 1 (OpenBSD)`.
- **Manifest:** `MANIFEST.sha256` inside it lists 102 files (the 99 source rows
  at the tag plus the three `build/` binaries).
- **Recorded in:** [`RELEASE-PINS.md`](RELEASE-PINS.md), by the commit after the
  tag — the archive is built from the tagged tree, so the row cannot be inside
  the archive it describes.

## Install

```sh
git clone --branch v0.6.2.1 https://github.com/EgolOS/awg-openbsd
cd awg-openbsd
sha256sum -c MANIFEST.sha256
make go-build            # cross-builds openbsd/amd64 on any host with Go
doas sh install.sh --check
doas sh install.sh --all
```
