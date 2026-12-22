# awg-config-gen — first-party config generator

`build/awg-config-gen` turns one set of parameters into a tunnel: a server
config, an installer command list, a packet-filter snippet, one client file per
peer, and a manifest that records what was generated without recording any
secret. It emits every AmneziaWG 3.1 field the protocol defines, uses a
preshared key by default in every profile, and never writes a `Version` key into
a config file.

The point is that a user should not have to hand-assemble a config from a wiki,
and should not have to guess where a rejected file went wrong. Everything this
tool writes is either accepted by an AmneziaWG client or rejected loudly here.

## Quick start

Prerequisites, all of them ordinary: a checkout of this repository, a Go
toolchain on the build host, and a run from the repository root. Build the
tools once with `make go-build`; the commands below call `build/awg-config-gen`
by that relative path. The installer ships the same Go binary as
`/usr/local/sbin/awg-config-gen`, which needs no interpreter and takes the same
arguments (`docs/INSTALL.md` §5.1). Generating a tunnel needs no root and touches
no interface; installing the server half on the OpenBSD host is a separate,
privileged step (`docs/INSTALL.md`).

<!-- awg-gen-example:quick-start -->
```sh
# 1. one tunnel, one client
build/awg-config-gen new --profile 3.1-full \
    --name awg0 --peer-name phone \
    --subnet 10.8.0.0/24 \
    --dns 10.8.0.1 \
    --endpoint vpn.example.org --port 51820 \
    --output "$HOME/awg"

# 2. add a second client later
build/awg-config-gen peer --manifest "$HOME/awg/awg0.manifest.json" --peer-name laptop

# 3. check the first client file against the manifest
build/awg-config-gen check "$HOME/awg/awg0.phone.conf" --manifest "$HOME/awg/awg0.manifest.json"

# 4. and the second one
build/awg-config-gen check "$HOME/awg/awg0.laptop.conf" --manifest "$HOME/awg/awg0.manifest.json"
```
<!-- /awg-gen-example:quick-start -->

The four commands above run in order, verbatim, as an ordinary user. They are
not a transcription of a tested run: `make check-tests` reads this block off
this page, accepts only these four `build/awg-config-gen` command lines —
anything else is refused before anything runs — and starts the generator
itself into a scratch `$HOME`, so the arguments you copy and the arguments
that are tested are the same. Two things the example is
deliberately doing:

- **A `/24`, not a `/30`.** A `/30` has exactly two usable hosts — the server and
  one client — so step 2 would fail with `no free address left in the IPv4
  tunnel subnet`. Size the subnet for the number of clients you intend to add:
  a `/24` is 253 peers, a `/29` is five.
- **One resolver address, chosen here, never invented by the tool.**
  `--dns 10.8.0.1` is the server's own tunnel address — the first host of
  `10.8.0.0/24`, which is what makes it reachable through the tunnel at all —
  so every peer's queries arrive at the server, and the server is where you run
  the resolver or forward from it. The generator never derives a resolver from
  `--subnet`: omit `--dns` and you get this same documented default, pass it and
  every client file carries exactly what you wrote. Note what that placement
  means for the ruleset: `10.8.0.1` is inside the tunnel subnet, so it is also
  inside the `10.0.0.0/8` entry of the per-peer deny list, and the resolver pass
  sitting above the block is the only reason DNS still works. That is the
  ordering the resolver section further down is about.

`new` writes into `--output` (created `0700`, files `0600`). Nothing is written
outside it, and no key is ever printed to stdout.

## Profiles

| profile | what it adds | typical use |
|---|---|---|
| `minimal` | `Jc Jmin Jmax S1 S2 H1–H4` | widest client compatibility, including pre-3.1 clients |
| `legacy` | same field set, named for the pre-3.1 protocol | a real legacy tunnel; PSK is the point |
| `3.1-core` | `S3 S4`, `H1–H4` as ranges, `HeaderProtectionKey` | 3.1 obfuscation with a conservative field count |
| `3.1-full` | the whole 3.1 set: `I1`, content padding, rekey timers, random trailers | the default choice for a 3.1 tunnel |
| `max` | every knob, `I1–I5`, `DisableCookies` | maximum shape; see the MTU cost below |

Values follow the official Amnezia defaults so a third party gets the same
shape the vendor's installer produces. `--add`/`--drop` change the field list,
and every field has an explicit flag (`--S4`, `--ContentPaddingAddition`,
`--RandomTrailers`, …) when you want a value of your own.

`3.1-full` is the recommended default for a 3.1 tunnel. `max` is the honest
extreme and it is slow by construction: `ContentPaddingAddition = 10-100` plus
`RandomTrailers` costs 188 bytes of shape per packet against `3.1-full`'s 120,
so on the default 1480 path `max` derives MTU 1212 where `3.1-full` derives 1280
(on a 1280-byte underlay they derive 1012 and 1080; measured, not estimated).
Pick it when the fingerprint is worth the throughput, not as a starting point.

### Which knobs are load-bearing

The 3.1 fields are not equally optional. They fall into three classes, and the
class decides what breaks when the two ends disagree:

| class | fields | what it changes |
|---|---|---|
| **header format** | `S1`–`S4`, `H1`–`H4`, `I1`–`I5`, `HeaderProtectionKey` | the bytes on the wire. Both ends must agree or nothing handshakes — a mismatch is a tunnel that never comes up. |
| **traffic shape** | `Jc`, `Jmin`, `Jmax`, `ContentPaddingAddition`, `RandomTrailers` | what a passive observer sees: junk packets, padding, trailers. The tunnel keeps working when the two ends do not match exactly, but the fingerprint changes, so these belong to the profile. They are not cosmetics. |
| **local timing / policy** | `RekeyAfterTime`, `RekeyTimeout`, `RejectAfterTime`, `KeepaliveTimeout`, `MaxHandshakeAttempts`, `DisableCookies` | only this endpoint's own behaviour. Safe to differ between peers. |

Two consequences:

- Never hand-edit a header-format field on one side only. Regenerate both halves
  from one parameter set — that is what `peer` is for; it reuses the server
  keypair and the field table already on disk so the two cannot drift.
- Traffic-shape fields are exactly why `max` is slow and why `max` is
  interesting. They are load-bearing against a DPI observer and irrelevant to
  the handshake, so choosing a profile is choosing a fingerprint, not choosing a
  bug. The MTU price is computed and printed either way (next section).

`Jc`, `Jmin` and `Jmax` are shape, but they are also mandatory whenever AWG
parameters are present: the official client refuses a config that carries AWG
fields without them, which is why every profile emits them.

### A client keepalive is a scalar; the server's may be a range

`3.1-full` and `max` default `PersistentKeepalive` to the range `25-35`. That is
the 3.1 kernel/server spelling (`awgpka 25-35` in the generated setup script
stays as it is), but it is not a client spelling: `awg-quick` refuses the file
with `PersistentKeepalive: 25-35: not an integer (expected 0 … 65535)`
(`internal/awgconf/validate.go`, honourable mode) and the official client
import expects a scalar too. The generated client file therefore carries a
single integer — the lower bound of the range (`PersistentKeepalive = 25`,
or the low end of a `--keepalive` value you passed). The manifest and the
server command list keep the range unchanged, and a malformed `--keepalive`
value is still refused up front rather than quietly narrowed.

### The MTU is derived, never copied

```
tunnel MTU = path MTU − 80 (wire framing) − S4 − max padding − trailer budget
```

A 3.1 tunnel with `S4 = 24`, `ContentPaddingAddition = 0-32` and random
trailers carries up to `24 + 32 + 64 = 120` bytes of shape per packet, so the
tunnel MTU must be roughly 120 bytes under the underlay. This is not cosmetic:
in the 2026-12-03 live test a 3.1 tunnel handshook and answered ping at
MTU 1280 while every page load stalled, because padding pushed the datagram
past the tunnel MTU. Lowering it to 1200 fixed it.

`--path-mtu` defaults to **1480**, so `3.1-full` derives the IPv6 minimum tunnel
MTU of **1280** (1480 − 80 − 24 − 32 − 64 = 1280). IPv6 links require at least
1280, and Android's `VpnService.Builder.establish()` rejects an IPv6 address
below it with `Cannot set address`; use `--path-mtu 1280` only for an IPv4-only
tunnel on a 1280-byte underlay. `--mtu` overrides the derived result, and the
derivation is printed into both the client file and the manifest so the number
is never a mystery. Any profile whose derived MTU lands under 1200 carries a
warning — `3.1-full` on a 1280 path as well as `max` — and a dual-stack tunnel
under 1280 carries an IPv6 warning recommending a higher `--path-mtu` or less
padding. The warning appears in two places: `mtu.warning` in the manifest and a
`# WARNING:` comment at the top of the client file. A successful run writes
nothing to stderr; stdout is the manifest JSON and the warning travels inside
it. The wording is profile-neutral on purpose ("this padding set costs N bytes
of MTU; a narrower `--ContentPaddingAddition` or a smaller `--trailer-budget`
buys it back"), because the branch fires from the padding set, not from the
profile name.

The PF MSS clamp follows the same headers: `max-mss = tunnel MTU − 40` for an
IPv4-only tunnel, and `max-mss = tunnel MTU − 60` for dual-stack (40-byte IPv6
header + 20-byte TCP header) so a clamped segment still fits the tunnel MTU.
`install.sh` uses the same rule and selects `− 60` when any `Address` line in
`/etc/amnezia/amneziawg/*.conf` carries an IPv6 address.

### One resolver address, and the rule ordering that makes it work

Every profile emits the same single resolver (`--dns`) in every client file,
repeated on the `DNS` line because the importer's regex needs the second
occurrence to keep even one. Peers never get their own DNS, so a resolver
change is one value in one place.

The PF snippet repeats the consequence: every `pass in quick … port 53` line
must stay **above** every `block drop in quick on <iface>` line. `quick` ends
the rule search at the first match; a block placed first wins, DNS dies, and
the tunnel still looks healthy because handshakes and pings keep working. That
is exactly the failure seen in the live test before the rules were reordered.

The generator cannot prove the snippet itself — it has no pf on the host it
runs on. Load it with `pfctl -nf` first, always.

### Android Private DNS (DoT) is allowed by default

Android's Private DNS setting opens DNS-over-TLS (TCP 853) to the provider
hostname configured on the device, through the active VPN. The generated PF
snippet blocks port 53 to every address except the tunnel resolver, but leaves
port 853 open through the tunnel (`port { 53 }` in the per-peer block), so a
named provider such as `dns.google` works while Private DNS stays on; the DoT
traffic still exits through the VPN server. Pass `--block-dot` to restore the
strict `{ 53, 853 }` per-peer block (appropriate when the resolver is a
mandatory policy/filter). Android's *Automatic* Private DNS mode targets the
tunnel resolver itself on port 853, where this generator installs no DoT
listener, so use a named provider hostname or turn Private DNS off — the port
853 pass alone does not make Automatic mode work.

### Dual-stack is opt-in, and the default is IPv4-only

By default a generated tunnel carries IPv4 only: the client file says
`AllowedIPs = 0.0.0.0/0` and no interface gets an IPv6 address, so every v6
request stays outside the tunnel. That is a leak path, and it is still the
default because the alternative is worse — advertising `::/0` without a v6
tunnel subnet and a v6 egress on the server blackholes every v6 request the
tunnel takes on. Both halves have to be the operator's decision.

`--dual-stack` makes that decision explicit. Each side then gets an IPv6 tunnel
address (`Address = <v4>/<len>, <v6>::x/<len>`, e.g.
`10.8.0.2/30, fd00:dead:beef:1::2/64`) and the client advertises
`AllowedIPs = 0.0.0.0/0, ::/0`; the manifest records `dual_stack: true` and the
server command list gains the matching `ifconfig <iface> inet6 …` line. The v6
prefix is never invented: the flag refuses unless you pass a second
`--subnet <v6-prefix>` (a ULA such as `fd00:dead:beef:1::/64` is the usual
choice), because the prefix is a routing decision the operator has already made
or has not. Both halves of the peer reach the server config: the server
`[Peer]` line carries both CIDRs (`AllowedIPs = 10.8.0.2/32, fd00:dead:beef:1::2/128`)
and the manifest peer entry records `address6` and `allowed_ip6` alongside the
v4 `address` and `allowed_ip`. Those two keys are omitted entirely for a
single-stack peer, so such a manifest is byte-identical to the pre-v6 output.

`--dual-stack` alone does not give the tunnel NAT66 on the server side: that
needs the host's global IPv6 address, and `--nat6` is the flag for it (next
section). Keep the tunnel MTU at 1280 or higher for IPv6 clients (Android
rejects lower with `Cannot set address`); with the default `--path-mtu 1480`
`3.1-full` derives exactly 1280, while `max` derives 1212 and emits a warning —
raise `--path-mtu` or use `3.1-full` for dual-stack.

### NAT66 needs the host's global address, so it is a flag and never a guess

A dual-stack tunnel does **not** get a NAT66 rule by default, and the reason is
a silent failure this generator used to ship: OpenBSD resolves `(egress:0)` in
an inet6 rule to the interface's *first IPv6 address*, which is the link-local
one (`fe80::…`). A `nat-to (egress:0)` inet6 line therefore rewrites the tunnel
subnet to an address nothing can route a reply back to — the tunnel handshakes,
IPv4 NAT works, and every IPv6 flow dies on the way home. The netcup deployment
of 2026-12-15 only worked because the rule had been hand-edited to the host's
global address.

Pass that address explicitly:

```sh
build/awg-config-gen new --profile 3.1-full \
    --subnet 10.8.0.0/24 --subnet fd00:dead:beef:1::/64 --dual-stack \
    --nat6 2001:db8::1 \
    --endpoint vpn.example.org --output "$HOME/awg"
```

which emits

```
match out on egress inet6 from fd00:dead:beef:1::/64 to any nat-to 2001:db8::1
```

Without `--nat6` no active inet6 `nat-to` line is emitted at all: the snippet
carries a comment block that says the above and names the flag (or the
hand-written rule) instead. A snippet with a broken rule is worse than a snippet
with a comment — the broken one loads, looks right, and forwards nothing.

| form | what pf resolves it to | when this tool emits it |
|---|---|---|
| `nat-to (egress:0)` in `inet` | the egress interface's IPv4 address | always, for each v4 tunnel subnet |
| `nat-to (egress:0)` in `inet6` | the interface's first IPv6 address — the link-local | never |
| `nat-to <addr>` in `inet6` | the address as written | only with `--nat6 <global-ipv6>` |

`--nat6` refuses anything that cannot be a return path: a value that does not
parse, an IPv4 address, a zone (`2001:db8::1%eth0`), the link-local range, a ULA
(`fc00::/7`), loopback, multicast and the unspecified address. It also refuses
to run without an IPv6 tunnel subnet, since there would be nothing to rewrite.
The address is recorded as `nat6` in the manifest — omitted entirely when the
flag was not given, so such a manifest stays byte-identical to the pre-NAT66
output — and `peer` reads it back, so adding a client cannot silently drop the
rule. Documentation-range addresses (`2001:db8::/32`) are accepted: the argument
is *the address this host actually carries*, and the tool has no way to check
that against a host it is not running on.

### No `Version` key in any config file

On the server the key is a CLI keyword with two grammars and two answers.
`awg-quick` treats it as optional and infers the protocol from the field set:
no `Version` line plus any 3.1-only field means 3.1 (`docs/AWG-QUICK-SPEC.md`
§3.3: "3.1 if any 3.1-only field is present, otherwise legacy").
`awgctl` is the opposite: with no `Version` it assumes `legacy` and then refuses
every 3.1 field it is given (`sbin/awgctl/awgctl.c:1101-1114`,
"Version = legacy, but AmneziaWG 3.1 parameters are set"), so the generated
command list has to name the version explicitly:

```sh
printf '%s\n' "$AWG_PRIVATE_KEY" "$AWG_HPK" \
    | awgctl set awg0 Version 3.1 PrivateKey - ListenPort 51823 …
```

That is server-side CLI state and nothing to do with the client import path. On
the client the key is worse than useless: in a controlled A/B on 2026-12-03, two
files differing only in that one line — same peer, same keys, same MTU, same
DNS — the file carrying `Version = 3.1` could not even be added as a tunnel in
the official app, while the other connected immediately. The generator therefore
emits no `Version` key in any config file, either side: the client would refuse
it, and the server's `awg-quick` path does not need it.

The three import-bisect variant files asked for on 2026-12-03 were deliberately
not built: the A/B above isolated `Version` as the rejected key, so bisecting
the remaining fields would only answer a question that was already settled.

## Outputs

| file | contents |
|---|---|
| `<name>.server.conf` | server `[Interface]` + one `[Peer]` per client |
| `<name>.server-commands.sh` | `awgctl`/`ifconfig`/`pf` command list for that config |
| `<name>.pf.conf` | packet-filter snippet, dependency-ordered, with the reasons in comments |
| `<name>.<peer>.conf` | one client file per peer |
| `<name>.manifest.json` | what was generated: addresses, fields, derivation, digests — public halves only |

`peer` re-reads the manifest and the server config, checks that they still
agree, reuses the existing server keypair, claims addresses already in use, and
only then appends the new peer. It refuses a manifest whose server public key
does not match the `PrivateKey` on disk, and it never overwrites a client file
whose private key it does not hold.

`check` validates a file on its own (`--manifest` cross-checks the key pair,
`--json` for machines) and reports the reasons in the same words the generator
would use to refuse it.

## Tests

These tests live in the development repository (the exported public tree carries
no tests and no Python files):

```sh
python3 tools/tests/test_awg_config_gen.py
python3 tools/tests/test_awg_config_gen_guide.py
```

83 + 10 tests, both discovered by `make check-tests`. The first file covers
golden bytes per profile, RFC 7748 vectors, allocator and exclusion behaviour,
and negative cases (inverted `H` ranges, 3.1 fields in a legacy profile,
duplicate addresses, tampered keys, `--dual-stack` without a v6 subnet, `--nat6`
values that cannot be a return path (the link-local, a ULA, an IPv4 address, a
zoned address, or any `--nat6` without a v6 subnet), endpoint
with no port). The MTU cases pin both halves of the rule above: the warning is
present in the manifest and the client file, it is absent from stderr, and a
`3.1-full` run under 1200 is never told it is running `max`. The PF cases pin
the ordering rules and one more: every non-comment line of the emitted
`.pf.conf` must start with a PF directive, so a shell command can never be
written into a file `pfctl` has to parse — while the forwarding setting itself
must still appear there, as a comment, because a snippet that silently stops
telling the operator to enable forwarding is its own quiet failure.

The second file does not restate any command. It reads the marked block out of
the Quick start above and runs those four commands — `new`, `peer`, and a
`check` of each client file — into a scratch `$HOME`, refusing any line that is
not one of them before anything starts. It then asserts the first peer's client
file and the server private key are unchanged after the second peer was added.
Comparisons are digests and messages are scrubbed, so the run proves key
preservation without printing a key.

Re-record goldens only with `AWG_UPDATE_GOLDEN=1` after an intended output
change; the golden file masks key material and keeps everything else
byte-exact.

## Not covered

- No throughput or soak measurement: this tool generates configurations, it
  does not benchmark them.
- No per-client matrix. One official mobile client has been exercised with a
  3.1 profile; other clients are untested by this project.
- The PF snippet is generated, not applied, and is only as good as the
  `pfctl -nf` run on the target host.
