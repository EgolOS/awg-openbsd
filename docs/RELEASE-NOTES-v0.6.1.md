# AmneziaWG for OpenBSD v0.6.1

**A fix release on the `v0.6.0` tree.** The OpenBSD 8.0 amd64 target, the
`awg(4)` kernel, the patched `ifconfig(8)`, `awgctl` and the installer's
transaction are unchanged. This release repairs route setup, dual-stack config
generation, NAT66 handling, the PF MSS guidance and peer allocation.

## What changed

- **`awg-quick`: IPv4 `/32` peer routes are host routes.** OpenBSD `route(8)`
  refuses `-net <addr>/32 -link -iface` with `route: netmask missing`; the tool
  now emits `route add -host <addr> -link -iface <iface>` (and the mirrored
  delete). Non-host prefixes and the endpoint's host route are unchanged; IPv6
  `/128` keeps `-net`, which native `route(8)` accepts.
- **Client keepalive is a scalar.** `3.1-full` and `max` client files carry
  `PersistentKeepalive = 25` — the lower bound of the profile's range — while
  the 3.1 server command list keeps `awgpka 25-35`. `awg-quick` and the
  official client refuse a range in a client file.
- **Dual-stack configs carry the IPv6 peer half.** `server.conf` peer
  `AllowedIPs` lists both CIDRs (`10.8.0.2/32, fd00:dead:beef:1::2/128`), and
  the manifest records `address6` and `allowed_ip6` (omitted for single-stack
  peers). `peer` claims the existing peer's v6 address, preserves its v6
  fields, and gives the new peer the next free v6 address.
- **NAT66 requires the host's global IPv6 address.** `awg-config-gen new` has
  `--nat6 <global-ipv6>` and emits an explicit `nat-to <address>` rule only
  when it is passed; without it no active inet6 `nat-to` line is written,
  because OpenBSD resolves `(egress:0)` to the interface's link-local address.
  The flag refuses anything that cannot be a return path and requires a v6
  tunnel subnet.
- **Per-family DNS protection in PF.** In resolver mode every peer gets the
  `{ 53, 853 }` block for its family, even if the resolver list carries
  addresses of only one family. `--dns none` is unchanged.
- **The PF MSS clamp is derived from the tunnel MTU.** `install.sh` reads the
  smallest `MTU =` in `/etc/amnezia/amneziawg/*.conf` and suggests
  `max-mss = MTU - 40` (3.1-full MTU 1080 → 1040, 1200 → 1160), detects an
  existing directional or numbered awg clamp, and honours `PF_CONF_FILE`.
- **Documentation.** The generator guide calls `build/awg-config-gen` (built by
  `make go-build`) and names `/usr/local/sbin/awg-config-gen` as the installed
  path; the MSS guidance in `INSTALL.md` and `DEPLOY-vps.md` follows the derived
  value; KI-06 is closed.

## What was verified

| Claim | Evidence |
|---|---|
| Development gates | `make check` rc=0 (`repository checks: OK`); `awg-dev scan` clean; 15 frozen goldens OK; generator golden 91 cases |
| Go/Python parity for the changed generator paths | Dual-stack `new` → `peer`: client, server, PF and server-command files byte-identical; manifest equal after normalising file paths |
| Exported public tree gates | `sh -n` on the shell gates; `sh generate-patch.sh --check`; `make go-build` builds openbsd/amd64; `make check` rc=0; `MANIFEST.sha256` verifies; relative links resolve |
| Real host | netcup `awg-lab-01`, OpenBSD 8.0, `AWG.MP#0`: the new `awg-quick` was installed, `Table = off` removed, `awg-quick up awg0` rc=0; client IPv4, IPv6 and DNS worked |
| Route syntax | Native `route(8)` on OpenBSD 8.0: IPv4 `-host … -link -iface` rc=0, `-net …/32 -link -iface` rc=1 (`netmask missing`), IPv6 `-net …/128 -link -iface` rc=0 |

## What this release does not claim

- No kernel, `ifconfig`, `awgctl` or installer-transaction change; OpenBSD 9.0
  is not supported or tested by this release.
- No throughput, soak, roaming or multi-client matrix was re-run for this
  release; the limits in [`KNOWN-ISSUES.md`](KNOWN-ISSUES.md) remain.
- `KI-07` (resolver pass ordering in the deployment walkthrough fragment) is
  still open; the generated PF snippet already orders the pass first.

## Acceptance pins

- **Tag:** `v0.6.1` → commit `817bddc2f4e8160bc168aed3883b48ea5048b431`, tree
  `225870556b6c29f98247fea6a713225ef7c45217`.
- **Archive:** sha256
  `bc0f8cbfc524fe31d733b607fece6f738f94380ee213e91351683725d8e2cd9c`
  (4 978 603 bytes), built from the tagged tree by
  `tools/create-release-archive.sh`; every staged tool reports
  `ELF 64-bit LSB executable, x86-64, version 1 (OpenBSD)`.
- **Manifest:** `MANIFEST.sha256` inside it lists 87 files (the 84 source rows
  at the tag plus the three `build/` binaries).
- **Recorded in:** [`RELEASE-PINS.md`](RELEASE-PINS.md), by the commit after the
  tag — the archive is built from the tagged tree, so the row cannot be inside
  the archive it describes.

## Install

```sh
git clone --branch v0.6.1 https://github.com/EgolOS/awg-openbsd
cd awg-openbsd
sha256sum -c MANIFEST.sha256
make go-build            # cross-builds openbsd/amd64 on any host with Go
doas sh install.sh --check
doas sh install.sh --all
```
