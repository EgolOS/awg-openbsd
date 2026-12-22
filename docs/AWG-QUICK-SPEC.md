# Specification: `awg-quick` for OpenBSD 8.0

> **Status at `v0.6.2.1`:** this is the specification the Python implementation
> (`sbin/awg-quick`, which lives only in the private development repository as
> the parity oracle and is not part of the exported public tree) was written to.
> The command the tree ships is the Go port (`cmd/awg-quick`), which is held to
> this document by `tests/parity/` in the development repository and by §8 of
> `GO-PORT.md`. Line citations below still point at the oracle.

Normative specification for an independent implementation of the tunnel
lifecycle tool. It is written from the project's documentation and from the
requirements below, not from any existing implementation: an implementer needs
nothing but this document, the patched `ifconfig(8)`, and `route(8)`.

MUST / MUST NOT / SHOULD are used in the RFC 2119 sense. Statements about
behaviour that already ships in this project carry a `file:line` citation;
statements that are requirements of the new implementation are unmarked.
Where the documents do not settle a question the answer is not invented here —
it is listed in §12.

## 1. Purpose and scope

On OpenBSD 8.0 the tool takes one AmneziaWG configuration file, creates an
`awg(4)` interface, applies keys, peers, addresses, MTU, routes and DNS, and
tears it down again. It is the normal lifecycle path: the installer tells the
operator to place the config in `/etc/amnezia/amneziawg/<name>.conf` and then
run `awg-quick up <name>` (`docs/INSTALL.md:291-296`).

It is a configurator, not a protocol implementation: it calls `ifconfig(8)` and
`route(8)` and never speaks AmneziaWG itself (`docs/INSTALL.md:395`,
`docs/INSTALL.md:349`).

Explicitly out of scope: key generation and config editing, which the generator
and the operator own (`docs/AWG-CONFIG-GEN.md:3-8`); interface configuration
outside a config file, which is `ifconfig awgN` (`docs/INSTALL.md:398-400`);
kernel or `ifconfig` management, which is the installer's job
(`docs/ADMIN-INTERFACE.md:172-176`); autostart at boot, which is the operator's
choice (`docs/INSTALL.md:664-689`); and daemon supervision — there is no
resident component beyond the route monitor of §6 step 11, which `up` starts
only when it installed an endpoint-direct host route, and which `down` stops.
Without such a route the tool prints its trace and exits.

The tool MUST refuse to run as non-root and MUST re-execute itself through
`doas(1)` when it is not root, so a single `doas` rule for the admin account is
enough (`docs/INSTALL.md:402-404`).

## 2. Command line

```
awg-quick up    <config>
awg-quick down  <config>
awg-quick show  [<config>]
awg-quick -h | --help
awg-quick                 (no arguments)
```

Two argument shapes MUST be accepted everywhere `<config>` appears:

| shape | resolution |
|---|---|
| bare name (no `/`) | `/etc/amnezia/amneziawg/<name>.conf` — the directory is fixed by the installer and the guide (`docs/INSTALL.md:291-296`, `install.sh:60-62`) |
| path (contains `/`) | used as given, relative to the current directory if relative |

The directory is mode `0700`, root-owned; the file is `0600` or `0400`,
root-owned, with every ancestor root-owned and not group/other-writable
(`docs/INSTALL.md:404-407`, `docs/DEPLOY-vps.md:134-136`). A config is treated as
a root program (`docs/TUNNEL-CONFIG.md:39-43`).

Per subcommand:

| subcommand | reads | writes | prints | exit |
|---|---|---|---|---|
| `up` | the config file (§3), the live interface list, the routing table, the resolver state | one interface, its addresses/MTU/peers/routes, the resolvd(8) resolver assignment (§7), the hook side effects | one `[#]` line per step (a description of the step, not its argv), then one summary line prefixed `[+]` — the prefix pair the guide shows (`docs/INSTALL.md:523-525`) | 0 on success; §11 otherwise |
| `down` | the same file if present, otherwise the live interface list | removes interface, routes, the route monitor, DNS restore | the same `[#]` trace, one `[+]` summary line | 0 also when nothing was up (§9) |
| `show` with a config | the *kernel* state of the matching interface | nothing | the block of §10 | 0 |
| `show` without a config | the live interface list | nothing | every up interface, or the literal `no active awg interfaces` (`docs/INSTALL.md:704`) | 0 |
| `-h` / `--help` | nothing | nothing | usage, one screen | 0 |
| no arguments | nothing | nothing | usage on **stderr** | non-zero, §11 |

The `[#]` trace and every warning go to stderr. `down` writes its `[+]` summary
to stdout; `up` writes its summary to stderr.

`up` MUST print one `[#]` line per step it runs, describing the step rather
than reproducing its argv, and MUST leave the interface up and the prompt
returned (`docs/INSTALL.md:519-525`). Values that travel on stdin — the private
key, the preshared key, the header-protection key — never appear in the trace.

Missing or wrong file, per shape and subcommand:

| case | `up` | `down` | `show` |
|---|---|---|---|
| no such file (bare name or path) | refuse, name the resolved path, exit per §11 | clean no-op, exit 0 | prints the §10 empty form, exit 0 |
| exists but is not a regular file (directory, device, socket) | refuse, naming the file and the reason | same refusal | same refusal |
| exists, regular, not owned by root | refuse, naming the file and the required owner | same refusal | same refusal |
| exists, root-owned, group/other-accessible | refuse: the mode contract is a precondition, not advice (`docs/INSTALL.md:404-407`) | same | same |
| unreadable (permissions) | refuse with the errno text | same | same |

## 3. Configuration grammar

The file is line-oriented: `Key = value`. Blank lines and lines whose first
non-space character is `#` are ignored; whitespace around key and value is
stripped. Section headers are `[Interface]` and `[Peer]`; the first section MUST
be `[Interface]`, and any number of `[Peer]` sections MAY follow. A key outside
any section, a second `[Interface]`, or an empty section is a syntax error.

### 3.1 `[Interface]`

| key | type | range / form | default | meaning |
|---|---|---|---|---|
| `PrivateKey` | base64, 44 chars, one X25519 key | — | **mandatory** | the local private key; the tool derives the public half for display only |
| `Address` | list of CIDR | IPv4 `a.b.c.d/len`, IPv6 `a:b::c/len`, comma-separated, one line may carry both families | none; **at least one address is required** for `up` | addresses assigned to the interface (`docs/AWG-CONFIG-GEN.md:167-171`) |
| `DNS` | list of literal IPs | comma-separated, v4 and/or v6; no hostnames | none | resolvers handed to `resolvd(8)` by §7 (`docs/INSTALL.md:651-654`) |
| `MTU` | integer | 576 … 9000 | underlay MTU − 80, floored at 1280, when the underlay can be read; 1420 otherwise (§6 step 5) | interface MTU (`docs/INSTALL.md:610-611` gives 1420 as the legacy tunnel MTU; `docs/TUNNEL-CONFIG.md:27-37` explains the 3.1 cost) |
| `ListenPort` | integer | 0 … 65535 | kernel-chosen | local UDP port (`docs/ADMIN-INTERFACE.md:81-86`) |
| `Table` | keyword or integer | `auto`, `off`, or a routing table id | `auto` | route installation policy (§6 step 9) |
| `PreUp`, `PostUp`, `PreDown`, `PostDown` | shell string | any single line | none | hooks, §8; MAY repeat, executed in file order |
| `Version` | keyword | `legacy`, `3.1` | see §3.3 | protocol selector (`docs/TUNNEL-CONFIG.md:9-15`) |
| 3.1 parameters | see §3.4 | | none | obfuscation/timing fields |

### 3.2 `[Peer]` (repeatable)

| key | type | range / form | default | meaning |
|---|---|---|---|---|
| `PublicKey` | base64, 44 chars | — | **mandatory** per peer | the remote static key (`docs/ADMIN-INTERFACE.md:81-86`) |
| `PresharedKey` | base64, 44 chars | — | none | pre-shared key; MUST never be printed (§10) |
| `AllowedIPs` | list of CIDR | v4 and/or v6, comma-separated | none; **at least one is required** for `up` | peer cryptokey routing *and* the route set of §6 step 9 |
| `Endpoint` | `IP:port`, `[v6]:port`, or `host:port` | port 1 … 65535 | none (peer is passive) | where the peer is reached; a hostname is resolved once per run (§5) |
| `PersistentKeepalive` | integer, seconds | 0 … 65535 | `0` (off) | keepalive interval applied by the kernel |

More than one `[Peer]` section MUST be supported; the live host carried two
(`docs/KNOWN-ISSUES.md:734-735`).

### 3.3 `Version`

`Version` is this project's own server-side selector, not part of the client
file format (`docs/KNOWN-ISSUES.md:236-241`). Rules:

- `Version = legacy` → legacy parameters only; any 3.1-only field present is a
  refusal.
- `Version = 3.1` → the 3.1 parameter set is accepted.
- `Version` absent → **3.1 if any 3.1-only field is present, otherwise legacy**
  (`docs/TUNNEL-CONFIG.md:9-13`, `docs/AWG-CONFIG-GEN.md:181-184`).
- Any other value is a refusal.

The generator never writes the key (`docs/AWG-CONFIG-GEN.md:179-201`), and a
client file that carries it may be unimportable (`docs/KNOWN-ISSUES.md:236-249`,
`docs/INSTALL.md:500-503`); the tool MUST therefore not require it and MUST NOT
write it back into any file.

### 3.4 3.1-only parameters

Accepted in `[Interface]`: `Jc`, `Jmin`, `Jmax`, `S1`, `S2`, `S3`, `S4`,
`H1`, `H2`, `H3`, `H4`, `I1`…`I5`, `HeaderProtectionKey`,
`ContentPaddingAddition`, `RandomTrailers`, `DisableCookies`,
`RekeyAfterTime`, `RekeyTimeout`, `RejectAfterTime`, `KeepaliveTimeout`,
`MaxHandshakeAttempts` (`docs/AWG-CONFIG-GEN.md:75-102`). Numeric fields the
generator emits as ranges (`H1`–`H4`, `ContentPaddingAddition`) MUST accept both
`n` and `lo-hi` with `lo <= hi`. `Jc`, `Jmin` and `Jmax` are mandatory whenever
any AWG field is present (`docs/AWG-CONFIG-GEN.md:114-116`). Per-field kernel
ranges are undocumented here and enforced by the driver, so the tool passes
values through and turns a driver refusal into the failure path of §4 (§12).

### 3.5 Refusal table

| situation | required behaviour |
|---|---|
| unknown key | refuse; name the file, the line number and the key |
| key before the first section header | refuse, same form |
| duplicate scalar key in one section | refuse, naming the key and both line numbers |
| duplicate value inside one list (`DNS = 10.8.0.1, 10.8.0.1`) | accept — generated client files intentionally repeat a single resolver for the Amnezia importer regex (`docs/KNOWN-ISSUES.md` KI-17, `docs/AWG-CONFIG-GEN.md`) |
| empty value (`MTU =`) | refuse, naming the key |
| out-of-range value | refuse, naming the key, the value and the range |
| missing `PrivateKey`, `Address`, peer `PublicKey`, peer `AllowedIPs` | refuse, naming the section and the key |
| `[Peer]` present but `[Interface]` absent | refuse |
| 3.1-only field under `Version = legacy` | refuse, naming the field |

Every refusal is a line of the form
`awg-quick: <file>:<line>: <key>: <reason>` on stderr and a non-zero exit (§11).

## 4. Validation before any mutation

Preparation is a separate phase from application, and it MUST NOT touch the
system.

1. Read the file **once** into a private copy (§4.1), parse the whole file,
   validate every field against §3, and resolve every name (§5). Any single
   failure stops the run before the first mutation.
2. Only then create the interface. Nothing before step 2 may create, destroy or
   modify an interface, an MTU, a route or a resolver file.
3. If any step after creation fails, undo in reverse order everything this run
   did — routes, addresses, peers, MTU, and the interface itself if this run
   created it — and exit non-zero. The observable state afterwards MUST equal
   the state before the run: same interface set, same MTUs, same routing table,
   same `/etc/resolv.conf`. A run that cannot restore the state MUST say so,
   naming what was left behind.

### 4.1 The private copy

The config is copied to a `0600` file in a private directory before it is
parsed; the tool MUST NOT re-open the operator's file after that copy, and the
copy is removed on every exit path, including signal-driven ones. A file whose
last line has no trailing newline MUST be accepted as if it ended with one. A
file containing a NUL byte MUST be refused, naming the file and the reason
(`NUL byte at offset <n>`); a last line that appears truncated — it stops
mid-token after a `=`, or ends inside an unterminated quote in a hook — MUST be
refused with `truncated line <n>` rather than parsed as a shorter value.

### 4.2 One negative case per field

Each of these MUST produce its own distinct, operator-readable message — not a
shared "invalid config":

| field | example that must be refused | message must name |
|---|---|---|
| `Address` | `Address = 10.8.0.2` (no prefix length) | the key, the value, "prefix length required" |
| `AllowedIPs` | `AllowedIPs = 0.0.0.0/33` | the key, the value, the valid range |
| `Endpoint` | `Endpoint = vpn.example.org` (no port) | the key, the value, "port required" |
| `MTU` | `MTU = 90000` | the key, the value, `576 … 9000` |
| `DNS` | `DNS = resolver.invalid` (a name, not an address) | the key, the value, "an IP address is required" |
| file | a NUL byte | the file, the offset |
| file | a truncated last line | the file, the line number |

## 5. Endpoint resolution

A hostname `Endpoint` is resolved during preparation, before the first mutation,
and the resolved address set is used for the run. Resolution MUST NOT be cached
across runs: a name that no longer resolves is a refusal, not a partial run.
When a name yields several addresses, the first address of the family matching
the route of §6 step 9 is used and the choice appears in the `[#]` trace. An
unresolvable name names the host and the resolver error and exits per §11.

## 6. Apply order

The order below is normative; each step states why it sits where it does.

1. **PreUp hooks** run first, before any interface exists — a hook that prepares
   an upstream (a dialer, a policy route) must see the pre-tunnel system.
2. **Create the interface**: `ifconfig awgN create`, lowest free `awgN`. The
   tool never adopts an existing interface (§9).
3. **Ownership marker**: set the interface description so later runs recognise
   their own work (`docs/ADMIN-INTERFACE.md:59-65`). It carries the config name,
   which is why `show <name>` and `down <name>` find the interface and why a
   name that does not match shows nothing (`docs/INSTALL.md:704`).
4. **Addresses**: every `Address` entry as `ifconfig awgN inet|inet6 <cidr>`;
   dual-stack files carry both on one line (`docs/AWG-CONFIG-GEN.md:167-171`).
5. **MTU**: a configured `MTU` is authoritative and is applied as given, with
   no lookup. Without one the tunnel MTU is derived from the underlay: the tool
   reads `route -n get <endpoint>` and takes the `interface:` line, reads
   `mtu N` from `ifconfig <that interface>`, and sets
   `max(1280, underlay − 80)` — 80 bytes for the IPv4/IPv6 outer headers. When
   the endpoint is absent or either read fails, it assumes a 1500-byte underlay,
   uses **1420**, and says so on stderr; a successful read states both numbers
   (`underlay mtu <n>, tunnel mtu <m>`). 1280 is the floor because an MTU below
   it cannot carry the protocol's own overhead. A failed `ifconfig … mtu` is an
   apply failure (rollback, §11), not a warning. The derived value is a 3.1
   profile's value, not a copied one (`docs/TUNNEL-CONFIG.md:27-37`).
6. **Protocol parameters**: `ListenPort`/`awgport`, `PrivateKey`/`awgkey` read
   from stdin so the key never appears in `argv` or the process table, the
   obfuscation/timing fields of §3.4, and `Version` as `awgversion legacy|3.1`.
   Only values present in the config are passed; timers not named in the file,
   the public key and the handshake state are computed by the kernel and only
   read back (`docs/KNOWN-ISSUES.md:386-394`, `docs/ADMIN-INTERFACE.md:81-86`).
7. **Peers**: per `[Peer]`, one `awgpeer` command carrying `PublicKey`,
   `PresharedKey`, `AllowedIPs` and the endpoint address set by §5; the
   `PersistentKeepalive` value follows on the same peer.
8. **Read the endpoint's route**: after peers exist but before tunnel routes,
   determine the gateway the endpoint would use *without* the tunnel.
9. **Routes from `AllowedIPs`**: each entry becomes a route through the
   interface. An `AllowedIPs = 0.0.0.0/0` peer MUST become two half-default
   routes (`0.0.0.0/1` and `128.0.0.0/1`) through the interface, not a
   replacement of the system default — a replaced default is unrecoverable if
   the run fails. `::/0` is handled the same way with `::/1` and `8000::/1`.
   `Table = off` suppresses this step; `Table = <id>` places the routes there.
10. **Endpoint-direct rule**: if the peer's outer endpoint falls inside any
    `AllowedIPs` entry, routing the handshake through the tunnel would loop, so
    a more specific host route for the endpoint MUST be installed via the
    gateway read in step 8 (`docs/TUNNEL-CONFIG.md:20-25`). It goes after step 9
    because only then is the loop visible.
11. **Interface up, `PostUp`, route monitor**: `ifconfig awgN up`, then the
    `PostUp` hooks (§8). When step 10 planned at least one endpoint-direct host
    route, the last step is the route monitor: a double-forked, `setsid` child
    whose stdio is `/dev/null`, whose pid is written to
    `/var/run/awg-quick-monitor.<iface>.pid`, and which reads
    `route -n monitor`. OpenBSD prints one record over several lines: match the
    whole record (the `RTM_*` header plus the sockaddrs line that names
    `default` or one of the endpoints), once per record. For such a record it
    re-reads `route -n get <endpoint>`, deletes the old host
    route (a failing delete is tolerated) and re-adds `-host <endpoint>
    <gateway>`; a missing gateway or a failing add is a warning on the monitor's
    stderr, never a crashed or failed run. It exits when `ifconfig <iface>`
    fails or the monitor stream ends. `up` never waits for it: a failed fork is
    a warning, and the line `[+] <name> up on <iface>` is still printed. `down`
    stops the monitor before destroying the interface (§9).

TCP MSS is not adjusted: the tool does not clamp MSS, and the operator gets the
PF rule instead (`docs/TUNNEL-CONFIG.md:33-36`).

## 7. DNS

When `DNS` is present, `up` MUST first copy the **original** `/etc/resolv.conf`
to `/etc/resolv.conf.awg-quick-backup.<iface>`, and MUST refuse, before the
first mutation, to overwrite a backup left by a run that did not restore it
(§13). It then hands the resolvers to `resolvd(8)` — the resolver daemon that
owns `/etc/resolv.conf` — with `route nameserver <iface> <ip…>`, one command
carrying every `DNS` entry. The tool does **not** edit the live file: resolvd
rewrites it from the interfaces' proposals, and a direct append would be
overwritten or would race the daemon. A failing `route nameserver` is a step
failure, so the run rolls back (interface destroyed, backup removed, §4) rather
than leaving a tunnel with no resolver wired to it.

It MUST warn, when `unwind(8)` is running, that DNS will leak, and when
`resolvd(8)` is not running, that DNS will not be configured. Both warnings mean
the tunnel itself is fine and the resolver is not (`docs/INSTALL.md:651-654`);
they are contract, not advice.

`down` copies the backup back over `/etc/resolv.conf` and removes it — "restores
`/etc/resolv.conf` if `awg-quick` had changed it" is the guide's promise
(`docs/INSTALL.md:565-566`). A backup that cannot be restored is kept and named
on stderr. With no `DNS` key the resolver is not touched at all: the split-tunnel
case keeps the system resolver on purpose (`docs/INSTALL.md:490-493`).

## 8. Hooks

`PreUp`, `PostUp`, `PreDown` and `PostDown` run as root through `/bin/sh -c`,
with the interface name exported in the environment so a hook can address it.
Repeated hook keys run in file order.

| phase | position |
|---|---|
| `PreUp` | before the interface exists |
| `PostUp` | after the interface is up (§6 step 11) |
| `PreDown` | before routes are removed |
| `PostDown` | after the interface is gone |

A failing `PreUp` or `PreDown` MUST abort the run before the corresponding
mutation. A failing `PostUp` or `PostDown` MUST be reported as a warning and the
run MUST continue: the hook is operator code, a tunnel that is otherwise
correctly up is not torn down for it, and the exit status stays 0 (§13).

The tool's help and this project's documentation MUST carry the trust statement:
a config is a root program. "Only load configs you trust. `awg-quick` config
hooks run as root." (`docs/TUNNEL-CONFIG.md:39-43`).

## 9. Idempotence and state

- `up` on an interface that already carries **this config's** ownership marker
  MUST be refused with `<name> already exists as <iface>` (exit 5). The marker
  is accepted under either prefix: `awg-quick:` (written by this tool) or the
  retired tool's `wg-quick:`. An interface with no marker, or with a marker
  naming another config, is not adopted and not refused: the tool creates the
  lowest free `awgN` (`docs/INSTALL.md:675-684`). That is the hazard a
  `!awg-quick` line in a `hostname.if` file meets: `/etc/netstart` has already
  created the unmarked interface, so the tunnel comes up on the next free name
  — `awg1` when the file is `hostname.awg0` — and anything naming `awg0` (pf
  rules, `ifconfig awg0 down`) now points at the wrong interface
  (`docs/KNOWN-ISSUES.md:686-752`).
- `down` on an interface that does not exist MUST be a clean no-op: one line of
  explanation, exit 0, nothing removed, nothing created.
- `down` removes: the routes of §6 steps 9 and 10, the addresses, the peers (by
  destroying the interface), the interface itself, the route monitor of §6
  step 11, and the DNS change of §7. It leaves
  the config file, the routing table entries it did not create, and the DNS
  backup (restored and removed with it). Nothing removes `/etc/amnezia/amneziawg/`
  or the installed binary — a rollback leaves both in place by design
  (`docs/KNOWN-ISSUES.md:446-453`).

State is kernel state plus the ownership marker: no database, no lock file, no
state directory. Concurrent `up` runs for different interfaces may proceed; the
create step is the serialisation point.

## 10. `show`

`show` is a formatted view of `ifconfig awgN`, not of the config file: both read
the same kernel state (`docs/INSTALL.md:398-400`). With a config argument it
selects the interface whose ownership marker names that config; without one it
prints every `awgN` that exists. Per interface it prints
(`docs/INSTALL.md:531-543`):

```
interface: awg0
  listening port: 51820
  public key: <public key>
  version: legacy
  jc: 4  jmin: 10  jmax: 50
  s1: 26  s2: 33
  h1: ...  h2: ...  h3: ...  h4: ...
peer: <peer public key>
  preshared key: (hidden)
  endpoint: 203.0.113.10:51820
  allowed ips: 10.8.0.2/32
```

and, once traffic has flowed, `latest handshake` and the `received`/`sent`
counters (`docs/INSTALL.md:545-555`). The private key and the preshared key are
never printed: the PSK is shown as `(hidden)` (`docs/INSTALL.md:540-542`), and
"keep private keys out of logs" is a stated rule (`docs/TUNNEL-CONFIG.md:41-43`).

When nothing is up, `show` prints exactly `no active awg interfaces`
(`docs/INSTALL.md:704`); that string is contract. `show <name>` for a name that
matches no interface prints the same line, because a config name that does not
match the interface is the documented cause of an empty view
(`docs/INSTALL.md:704`).

## 11. Exit status table

Until v0.5.0 the bash `awg-quick` returned `1` for every failure. The
replacement distinguishes the classes below: the owner adopted these values on
2026-12-08 (§13 item 13), no document in this tree pinned the old `1`, and every
failure is still non-zero.

| class | status | source |
|---|---|---|
| success (`up`, `down`, `show`) | 0 | §2 |
| `down` with nothing up | 0 | §9 defines it as a clean no-op |
| `show` with nothing up | 0 | §10 treats it as a normal answer |
| usage error (unknown subcommand, missing/extra argument, no arguments) | 1 | §2 |
| config refused: missing file, not a regular file, wrong owner or mode | 2 | §2, §4 |
| config refused: syntax or validation (§3.5, §4.2) | 3 | §4 |
| endpoint unresolvable | 4 | §5 |
| precondition failed and nothing was mutated | 5 | §9 (interface exists), §4 (a failure before the first change, including a stale DNS backup), §8 (`PreUp`/`PreDown`) |
| apply failed and the run was rolled back | 6 | §4 step 3 |
| apply failed and the rollback was incomplete (state named on stderr) | 7 | §4 |

A failing `PostUp` or `PostDown` has no status of its own: it is a warning, and
the run keeps the status it would otherwise have had (§8). A failure that has
created nothing to undo is `5` even when it happens mid-plan, because the
observable state never changed.

## 12. Questions the documents did not settle

The rows below are the questions this specification could not answer from the
tree's own documents, and each was decided by the owner on 2026-12-08; §13
records the answers. The rows are kept so the reason each question was open
stays visible next to the decision that closed it.

| # | question | why it was open |
|---|---|---|
| 1 | interface allocation when `awg0` is taken | lowest free `awgN` is this spec's choice, matching the one `awg0` case in the guide (`docs/INSTALL.md:675-684`); the existing rule is undocumented |
| 2 | the DNS backup path and format | §7 requires a fixed path; no document names one |
| 3 | the exact `unwind`/`resolvd` warning strings (§7) | the guide promises the warnings and their meaning (`docs/INSTALL.md:651-654`), not their wording |
| 4 | `Table` semantics | `awgrtable` exists as keyword and status token (`docs/ADMIN-INTERFACE.md:70`, `docs/ADMIN-INTERFACE.md:83`); `auto`/`off`/numeric are described nowhere |
| 5 | driver-enforced ranges for 3.1 fields (§3.4) | the tool defers to the kernel, so an out-of-range `S4` is reported by `ifconfig`, not by the tool |
| 6 | duplicate scalar keys (§3.5) | refusing them is this spec's rule, not a documented behaviour |
| 7 | hook failure semantics (§8) | abort versus warn is undocumented |
| 8 | the route monitor of §6 step 11 | the retired tool printed `[+] Backgrounding route monitor` but no shipped document said what the monitor did, when it started, or when it ended; the range once cited here (`docs/INSTALL.md:519-525`) holds the `up` trace, not the monitor |
| 9 | packaging a non-bash tool | the shipped tools are Go binaries, so the installer installs no interpreter package and syntax-checks nothing: it runs each artefact with `--help` on the target before any publish, so an artefact that does not run aborts before publishing (`install.sh`, `go_artifact_source` / `verify_go_tools`), and target, mode and ownership are fixed by `install_tools` |
| 10 | an arbitrary-path config (`AWG-013`, `docs/ADMIN-INTERFACE.md:131-132`) | accepted today and a stated security question; restricting to the config directory changes §2 |
| 11 | `Address` required or optional | §3.1 makes one address mandatory for `up`; no document says what a config with none should do |
| 12 | licence and provenance of the new implementation | it is ISC; the record that states this, and how this spec is cited in it, are the owner's call |

## 13. Decisions

The owner answered the rows of §12 on 2026-12-08; each answer below is one line
with the reason it was taken that way, and the implementation is bound by it.
Items 1, 2, 8, 10 and 14 were corrected or re-affirmed on 2026-12-09, after the
rewrite gate found the code and this document disagreeing; the later text is the
binding one.

1. **Interface allocation** — lowest free `awgN`. The guide has one `awg0` case
   and no rule; lowest free keeps an upgrade from renumbering anything. An
   existing interface is never adopted: one carrying no marker of this config
   is skipped, and one carrying this config's marker is a refusal (`up`, exit 5).
2. **DNS backup path** — `/etc/resolv.conf.awg-quick-backup.<iface>`. This is
   **not** the retired tool's path (`/etc/resolv.conf.wg-quick-backup.<iface>`),
   so a stale backup left by that tool is neither found nor refused, and an
   upgrade does not inherit its name; a stale backup written by *this* tool is
   refused before the first mutation (exit 5), which keeps a failed run visible.
3. **Warning wording** — free, but each warning must state the consequence
   (DNS will leak / will not be configured): the guide promises the meaning,
   not the words.
4. **`Table` vocabulary** — `auto` (default, main table), `off` (no routes
   installed), or a routing table id 1-65535 (routes in that FIB): `awgrtable`
   already exists as a keyword and a status token, these are the three forms
   the tool accepts, and anything else is refused by name.
5. **3.1 field ranges** — the tool validates what this document states and
   leaves per-field kernel ranges to the driver, whose refusal surfaces as an
   apply failure (§4) and not as a second rule the tool has to keep in sync.
6. **Duplicate scalar keys** — refused, exit 3: two `MTU` lines have no defined
   winner, and silently picking one hides the operator's mistake.
7. **Hooks** — `%i` → interface and `%I` → config name are substituted, each is
   echoed as `[#] <hook>`, and each runs through `sh -c`, never `eval`, which is
   the retired tool's own defect (AWG-004). A failing `PreUp`/`PreDown` aborts;
   a failing `PostUp`/`PostDown` warns and the run continues, matching what
   shipped before, so no "hook exit code" was invented for §11.
8. **Route monitor** — started. When step 10 planned an endpoint-direct host
   route, `up` starts a detached child that reads `route -n monitor`,
   re-applies that host route when the default route or the endpoint's own
   route changes, and exits when the interface goes away. It runs only when
   there is a host route to keep, `up` does not wait for it, and `down` stops
   it before destroying the interface. Its purpose is the one the retired tool
   had: a roaming or DHCP-renewed default route must not black-hole the
   handshake. Its pidfile is the only state it keeps.
9. **Packaging** — a Go binary, so there is no interpreter package at all:
   `install.sh` installs `build/awg-quick` (from `make go-build`) at 0755 and
   accepts it by running it with `--help` on the target, in place of the
   `pkg_add python%3` + `py_compile` step the Python tool needed.
10. **Arbitrary-path configs** — still accepted (AWG-013 stays an accepted
    risk), but only when the file is root-owned and not group- or
    world-writable **and every ancestor, from the file's real parent up to `/`,
    is root-owned and not group/other-writable**: a writable ancestor permits
    replacing an otherwise safe file. The walk uses `realpath`, so a symlinked
    config is judged where it really lives. The mode check is the part that
    costs nothing and the accepted behaviour is not changed.
11. **`Address`** — required for `up`: an interface with no address has no
    address state to install. `show` never parses the file (it stats it and
    reads the kernel), so it cannot care. `down` parses the file through the
    same validator, so a config *edited* to drop `Address` is refused by §3.5
    rather than by `down` itself — a divergence from this decision that the
    implementation, not this document, would have to change.
12. **Licence** — ISC for the new file, with this specification as its source of
    truth and the record in `PROVENANCE.md`: one licence then covers the tree.
13. **Exit codes** — the §11 table, 1-7 with the classes distinct, instead of
    the retired tool's `1` for every failure: nothing in the tree or the tests
    pinned the old value, every failure stays non-zero, and a script can tell a
    refused config from a failed rollback.
14. **Ownership marker** — `awg-quick: <config>` is written. The retired tool's
    `wg-quick: <config>` is also recognised, so `down` and `show` can manage a
    tunnel created by ≤rc2 after an upgrade; a second `up` of that config
    refuses with exit 5 instead of building a second tunnel beside the live one.
    The legacy prefix is never written, and a marker naming another config is
    foreign to both subcommands.
