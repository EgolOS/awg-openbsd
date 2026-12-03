# Installing AmneziaWG for OpenBSD — first tunnel and recovery

This is the onboarding path for a normal OpenBSD 8.0 amd64 machine: what to
install, what the installer should print, how to bring up one tunnel, how to
make it a full tunnel if you want one, and how to get the machine back when
something goes wrong.

It is written for a **disposable or console-reachable** system. The project is
not production-approved, and the published tag has not been built or booted on
OpenBSD by the release process itself.

## 0. What this page is pinned to

| Thing | Value |
|---|---|
| Documentation pin | public tag `v0.4.0`, commit `95573ed79893728fa089c0cbc38886eff59fd075` |
| Target OS | OpenBSD 8.0 amd64 (7.9 is compile-only history, not installer/runtime support) |
| Installer | `install.sh` in the repository root |
| Tunnel tools | `awg-quick` (script), patched `ifconfig(8)`, optional `awgctl` |

Two different things are easy to confuse, and the difference decides what you
may believe:

- **Published `v0.4.0`** — the tree you get from the tag. This page describes
  the commands that tag actually accepts.
- **The historical field revision** — an unpublished revision on which the
  installer's one-shot mode (`install.sh --all`) was run end to end on a VPS and
  on two disposable guests, with a mobile client tunnelling through it. That
  evidence is real, and it is recorded in
  [`evidence/2026-12-03-netcup/README.md`](evidence/2026-12-03-netcup/README.md),
  but it is **not** the published tag.

Consequences you must carry with you:

1. **`install.sh --all` is not a supported command on the published tag.** The
   published documentation still lists the `awgctl` build defects that stop
   that mode ([KI-01, KI-02](KNOWN-ISSUES.md)); the repair lives only in the
   unpublished revision. The one-shot form was proven there, not here. Do not
   run `--all` on a machine you cannot rebuild.
2. The supported install at this tag is the **two-mode subset** —
   `--tools-only` then `--kernel-only` — which skips `awgctl` entirely because
   `awg-quick` does not need it.
3. The two-mode subset is the **documented** route at this tag. It has not been
   measured at this tag, so treat your first install as a lab step and keep the
   console and the backup from §1.
4. Nothing here claims throughput, soak behaviour, a second concurrent client,
   or a native test-suite run. Those are listed as not run in
   [`KNOWN-ISSUES.md`](KNOWN-ISSUES.md).

## 1. Before you start: console, disk, backup

### 1.1 Keep a way in

Do not start on a host whose only access is the network you are about to
change. On a VPS, open the provider console or serial console; on a VM, attach
the console (`vmctl console <vm>` on a `vmm(4)` host, or the provider's console
link). On a physical machine, have a keyboard and screen, or a serial line.

If you have remote SSH only, fix that first — the recovery path in §9 assumes
you can watch the machine boot.

### 1.2 Disk and build account

The kernel build needs room for the object tree and for the KARL relink set
that boot-time `reorder_kernel(8)` uses. Measured on OpenBSD 8.0/amd64 with the
`AWG.MP` config:

| What | Size |
|---|---|
| Kernel object directory | ~700 MB – 1 GB |
| Relink set `/usr/share/relink/kernel/AWG.MP` | ~677 MB (2486 objects) |
| Previous relink set kept until the next generation commits | the same again |

Budget roughly **2.2 GB free** on the filesystem holding `/usr`, plus the same
order on the object filesystem. The installer checks free space before it
compiles and refuses to publish a relink set that does not fit.

Create the unprivileged account that compiles (root fetches and installs, this
account runs `config`/`make`):

```sh
doas useradd -s /sbin/nologin _awgbuild
```

The installer does not change permissions to make the build fit: it adds this
account to the group that owns `/usr/obj` (`wobj` on stock 8.0) and, if that is
still not enough, pre-creates only `/usr/obj/sys/arch/amd64/compile` and hands
that subtree to the builder. You can point the build elsewhere with
`BSDOBJDIR=<dir>`.

`bash` is the only package the tunnel tools need (`awg-quick` is a bash
script); the installer runs `pkg_add bash` if it is missing. Kernel and
`ifconfig` sources are downloaded from the OpenBSD CDN and verified against the
release's signed `SHA256` list with `signify(1)` — no manual source setup.

### 1.3 Back up the boot pair before anything is replaced

The installer stages and verifies its artifacts, and keeps its own
generation-stamped backups under `/bsd.awg-prev.<gen>`,
`/sbin/ifconfig.awg-prev.<gen>` and `/var/db/awg-install/manifest`. Take your
own copy as well, so recovery does not depend on the installer having finished:

```sh
doas mkdir -p /root/kernels
doas cp /bsd /root/kernels/bsd-stock-$(uname -r)
doas cp /sbin/ifconfig /root/kernels/ifconfig-stock-$(uname -r)
doas sha256 -q /bsd > /root/kernels/bsd-stock-$(uname -r).sha256
```

> **Never run `sha256 -h /bsd`.** `-h` names the *output* file, so that command
> overwrites `/bsd` with a hash line and leaves the machine unbootable. To read
> a hash use `sha256 -q /bsd`, or verify against the kernel database with
> `sha256 -C /var/db/kernel.SHA256 /bsd`.

Do not store tunnel configs (private keys, PSKs) in git or in an unencrypted
backup. Keep them in a password manager or an encrypted store.

## 2. Preflight: a read-only check

The preflight changes nothing on the kernel, `/sbin/ifconfig` or the firewall.
It does create `/var/db/awg-install/` (the lock lives there) and it needs root:

```sh
doas sh install.sh --check
```

A first run on a machine without kernel sources looks like this (values vary):

```text
──── Pre-flight check ────
os            : OpenBSD 8.0 (amd64)
signify key   : /etc/signify/openbsd-80-base.pub
kernel source : not present, would be downloaded to /usr/src/sys
ifconfig src  : not present, would be downloaded
running kernel: GENERIC.MP#...
manifest      : no /var/db/awg-install/manifest yet (nothing installed by this installer)
ifconfig awg  : no awgversion support (--tools-only adds it)
rollback      : none yet (the first install keeps the current pair)
build user    : _awgbuild
src trust     : untrusted: /usr/src/sys does not exist (/usr/src/sys)
disk free     : 39.0G

plan: fetch+verify sources as root, hand the verified tree to the build user,
      config AWG.MP + make as that user, verify the artifact, stage it,
      back up /bsd + /sbin/ifconfig as a pair, install, reboot.

result: a precondition above would fail — fix it before running --kernel-only
```

Read the lines, not only the exit status. On a fresh machine the source tree
does not exist yet, so `src trust` is reported as untrusted and the exit status
is 1 — the installer is about to create that tree, so this is expected before
the first build. What must be clean on a first run:

- `os` reports `OpenBSD 8.0 (amd64)`; another architecture is refused.
- `signify key` names an existing `/etc/signify/openbsd-80-base.pub`. If it is
  `MISSING`, source verification cannot work and the build will refuse.
- `build user` names the account you created in §1. If `_awgbuild` does not
  exist, the preflight stops with `ERROR: build user _awgbuild does not exist`
  before printing the plan.
- `disk free` is in the range from §1.2.

On later runs — after an install, or before an upgrade — the same command
reports the manifest, the installed/backup pair and the relink state, and ends
with `result: ready` when every precondition passes. `rollback: pair present`
is the line that tells you §9 is available; a `PARTIAL` line means only one
half of the pair exists.

## 3. Install at this tag: two modes, in this order

Run both from the repository checkout, as root. There is no need to reboot
between them; the reboot is after the kernel mode.

```sh
doas pkg_add git
git clone https://github.com/EgolOS/awg-openbsd
cd awg-openbsd
```

### 3.1 Tools first (fast, no reboot)

```sh
doas sh install.sh --tools-only
```

This builds and installs the patched `/sbin/ifconfig` (the `awg*` parameters),
the driver header `/usr/include/net/if_awg.h`, and `/usr/local/sbin/awg-quick`.
It builds no kernel and no `awgctl`, so it cannot hit the `awgctl` defect. It
takes a few minutes plus the `ifconfig` build.

Expected shape of the output: a `──── System packages ────` step (installs
`bash` if missing), an `ifconfig` build, the patched binary and header recorded
with the backup pair, then a final `AmneziaWG install complete` banner followed
by:

```text
Tools installed. Place your config:
  /etc/amnezia/amneziawg/<name>.conf

Then: awg-quick up <name>
```

The run also prints the MSS suggestion and leaves `/etc/pf.conf` untouched
unless you pass `--pf` (§7). If it stops, read the `ERROR:` line; the full log
path is printed at the end of every run.

### 3.2 Kernel second (reboot required)

```sh
doas sh install.sh --kernel-only
```

This fetches and signature-verifies the 8.0 kernel sources, builds the `AWG.MP`
kernel as `_awgbuild`, verifies the artifact, stages it, backs up `/bsd` and
`/sbin/ifconfig` as a pair, then publishes the kernel, the header and the KARL
relink objects. It builds no `awgctl`.

Expect **35–50 minutes on a 1 vCPU VPS**, about 15 minutes on a fast machine.
The run ends with:

```text
REBOOT REQUIRED to load the AWG kernel.
```

If it refuses on disk space, the numbers it prints are the relink set plus
100 MB; a host that genuinely cannot meet that can pass
`--skip-relink-objects`, but then boot-time relinking fails and `/bsd` is never
relinked, so prefer making room.

### 3.3 The one-shot form (`--all`) — not at this tag

`install.sh --all` is the complete transaction: kernel + patched `ifconfig` +
header + `awgctl` (+ `awgctl.8`) + `awg-quick`. It is what the historical field
revision proved. At the published tag the `awgctl` step is still a known dead
end ([KI-01, KI-02](KNOWN-ISSUES.md)), so on `v0.4.0` do not run it and do not
build instructions on top of it. Use §3.1 + §3.2.

`awgctl` is not required for any tunnel in this guide: `awg-quick` configures
the interface entirely through `ifconfig(8)`.

## 4. Verify the install before touching a config

```sh
doas reboot
```

After the machine comes back:

```sh
uname -v                             # must name AWG.MP, not GENERIC.MP
ifconfig awg0 create && ifconfig awg0 destroy
strings /sbin/ifconfig | grep -c awgkey   # 3
ls -l /usr/local/sbin/awg-quick
```

What each result means:

| Check | Expected | If not |
|---|---|---|
| `uname -v` | `OpenBSD 8.0 ... AWG.MP#<n>` | the kernel was not published or the bootloader loaded another kernel — §9 |
| `ifconfig awg0 create` | succeeds; `destroy` succeeds | the kernel has no `awg(4)` pseudo-device, or the old kernel is still running |
| `grep -c awgkey` | `3` | the patched `ifconfig` did not land; without it, no AWG parameter can be set |
| `awg-quick` | present and executable in `/usr/local/sbin` | the tools mode did not complete |

On the two-mode path `awgctl` is expected to be **absent** from
`/usr/local/sbin`. That is not a failure; see §5.

## 5. The three tools, and which one you are using

| Tool | What it is | What it is for here |
|---|---|---|
| `ifconfig(8)` (patched) | the OS tool, extended with `awgkey`, `awgpeer`, `awgjc`, … | the actual configuration surface. Every AWG parameter is an `ifconfig` parameter. |
| `awg-quick` | bash script in `/usr/local/sbin` | reads `/etc/amnezia/amneziawg/<name>.conf`, allocates the interface, sets keys/peers/routes/MTU/DNS, and tears it down. It calls `ifconfig` and `route`; it does not implement the protocol. |
| `awgctl` | optional management CLI, built only by `--all` | an alternative admin path (`up`/`down`/`show`/`set`). Not needed for the `awg-quick` path, and not installed by the two supported modes at this tag. |

Use `awg-quick` for the normal lifecycle and `ifconfig awgN` for inspection.
Both read the same kernel state; `awg-quick show` is a formatted view of
`ifconfig awgN`.

`awg-quick` re-executes itself through `doas` if it is not root, so a `doas`
rule for your admin account is enough. The config file itself must be
root-owned `0600` (or `0400`), its directory `0700`, and every ancestor
root-owned without group/other write — the script treats a config as a root
program because `PreUp`/`PostUp` hooks run as root.

## 6. First tunnel: legacy, IPv4, split tunnel

This is the smallest useful tunnel: one server, one client, a private
`10.8.0.0/24` link, and only that subnet routed through the tunnel. Public
traffic and the system resolver stay where they are, which is what makes it a
good first test — if browsing breaks, the tunnel is not the cause.

Addresses below are placeholders. Replace `vpn.example.com` with your
endpoint, and `203.0.113.10` with your server's public address if you need one
in a firewall rule. Never paste real keys into a ticket or a document.

### 6.1 Generate a matching pair on the server

`tools/gen-config.sh` is shell-only, uses base-system tools, and asks the
kernel for the public halves — so it must run **on the installed host**, after
§4, with `awg(4)` available:

```sh
doas sh tools/gen-config.sh \
    --endpoint vpn.example.com:51820 \
    --net 10.8.0.1/24 \
    --client 10.8.0.2/32 \
    --output /root/pair.conf
```

It writes an exclusive `0600` file and refuses to overwrite an existing one.
The file contains **two configs in one file** — a server block introduced by
`# server:` and a client block introduced by `# client` — which must be split
before either can be used. On the server:

```sh
doas mkdir -p /etc/amnezia/amneziawg
doas chmod 700 /etc/amnezia/amneziawg
doas awk '/^# server:/{s=1;next} /^# client/{s=0} s' /root/pair.conf \
    > /etc/amnezia/amneziawg/vpn.conf
doas awk '/^# client/{s=1;next} s' /root/pair.conf > /root/phone.conf
doas chown root:wheel /etc/amnezia/amneziawg/vpn.conf /root/phone.conf
doas chmod 600 /etc/amnezia/amneziawg/vpn.conf /root/phone.conf
```

`vpn.conf` is the server half. `phone.conf` is the client half and holds a
private key: move it to the device over a channel you trust, then remove it
from the server.

### 6.2 Make the client file a split-tunnel file

The generator writes full-tunnel client routing by default. For the first
test, change only the client's `AllowedIPs` line:

```sh
doas sed -i '' 's|^AllowedIPs = 0.0.0.0/0$|AllowedIPs = 10.8.0.0/24|' /root/phone.conf
```

Leave the server's `AllowedIPs = 10.8.0.2/32` alone — that is the peer address,
not a route. Do **not** add a `DNS` line yet: split tunnel keeps the existing
resolver, and a resolver change is the most common way to make a working
tunnel look broken.

### 6.3 Import the client file

In the AmneziaWG app, import `phone.conf` as a new tunnel. Two rules that come
from the field record:

- **Do not add `Version` to the client file.** A controlled A/B on 2026-12-03
  showed the official client refuses a file that carries the key — it cannot
  even be added as a tunnel — while the same file without it connects. The
  generator never writes it; do not add it by hand.
- The obfuscation values (`Jc`, `Jmin`, `Jmax`, `S1`, `S2`, `H1`–`H4`) must
  match the server exactly. They come from the same generated pair; do not mix
  halves from two runs.

### 6.4 Bring it up and verify

On the server:

```sh
doas awg-quick up vpn
```

It prints every privileged command it runs, prefixed `[#]`, then
`[+] Backgrounding route monitor`, and returns to the prompt. Then:

```sh
doas awg-quick show vpn
```

```text
interface: awg0
  listening port: 51820
  public key: <server public key>
  version: legacy
  jc: 4  jmin: 10  jmax: 50
  s1: 26  s2: 33
  h1: ...  h2: ...  h3: ...  h4: ...
peer: <client public key>
  preshared key: (hidden)
  endpoint: 203.0.113.10:51820
  allowed ips: 10.8.0.2/32
```

Before a client connects there is no `latest handshake` and no transfer line —
that is normal. Connect the client, then check again. A working handshake shows
a `latest handshake` in seconds and non-zero `received`/`sent`:

```sh
doas ifconfig awg0
doas netstat -in -I awg0
```

From the client, `ping 10.8.0.1` should answer. From the server,
`ping 10.8.0.2` should answer once the client is connected. In split tunnel,
public browsing and DNS should be unchanged; nothing outside `10.8.0.0/24`
enters the tunnel.

### 6.5 Teardown

```sh
doas awg-quick down vpn
```

This removes the routes and the interface and restores `/etc/resolv.conf` if
`awg-quick` had changed it. Remove `/etc/rc.local` autostart if you added it in
§7.4.

## 7. Optional: full tunnel

A full tunnel routes the client's default traffic through the server. That
needs three things the split tunnel did not: IP forwarding on the server, a
firewall/NAT policy, and an explicit resolver decision. Do them in that order,
and load the firewall with a syntax check before applying it.

### 7.1 Forwarding

```sh
doas sysctl net.inet.ip.forwarding=1
echo 'net.inet.ip.forwarding=1' | doas tee -a /etc/sysctl.conf
```

Add the IPv6 line only if you deliberately built a dual-stack tunnel:

```sh
doas sysctl net.inet6.ip6.forwarding=1
echo 'net.inet6.ip6.forwarding=1' | doas tee -a /etc/sysctl.conf
```

### 7.2 Firewall: merge, never replace

`install.sh` prints `match on awg scrub (max-mss 1380)` and leaves
`/etc/pf.conf` alone. A minimal full-tunnel fragment, to be **merged into your
existing reviewed policy**:

```text
set skip on lo
scrub in all

match on awg scrub (max-mss 1380)

block return log
pass in on egress proto udp to (egress) port 51820
pass in on egress proto tcp to (egress) port 22
pass out on egress inet from (awg:network) to any nat-to (egress)
```

- Keep your management access (`22` here) reachable, and keep the tunnel's UDP
  port open on the outside.
- `match on awg scrub (max-mss 1380)` assumes a legacy tunnel MTU of 1420.
  A 3.1 profile with `S4` and content padding carries more per packet and needs
  a lower MTU first, then an MSS derived from it; `1380` is too large there.
- Never overwrite `/etc/pf.conf` with this fragment. If the host has no policy
  yet, write a complete policy, check it, and keep a copy.

Check, then apply, in one session and over the console if you are changing the
management path:

```sh
doas pfctl -nf /etc/pf.conf && doas pfctl -f /etc/pf.conf
doas rcctl enable pf
```

If `pfctl -nf` reports an error, stop: the live ruleset has not changed.

### 7.3 DNS, explicitly

WireGuard does not push DNS. With a full tunnel the client's resolver must be
an address that is actually reachable **through** the tunnel, or name
resolution dies while ping still works.

Choose one, and write it into the client config:

- a resolver on the tunnel network (for example `10.8.0.1`, if you run one
  there), or
- a public resolver reachable through the server's NAT (for example
  `203.0.113.53` as a placeholder for the address you actually use).

Client side, in `[Interface]`:

```text
DNS = 203.0.113.53
```

and route the default:

```text
AllowedIPs = 0.0.0.0/0
```

On OpenBSD clients, `awg-quick` applies `DNS` through `resolvd(8)` and backs up
`/etc/resolv.conf` before changing it. If `unwind(8)` is running it warns that
DNS will leak; if `resolvd` is not running it says DNS will not be configured.
Both messages mean the tunnel itself is fine and the resolver is not.

If the server also filters the tunnel subnet, any `pass in quick … port 53`
rule must come **before** a `block … quick` for the tunnel interface: `quick`
ends the search at the first match, and the wrong order produces the classic
"handshake works, ping works, every page fails" state.

### 7.4 Start at boot

After the manual test works, add the tunnel to `/etc/rc.local`:

```sh
echo 'awg-quick up vpn' >> /etc/rc.local
```

Alternatively use `/etc/hostname.awg0` with the same parameters; both configure
the same interface through `ifconfig`. Keep the config file `0600` either way.

## 8. Symptom → check

| Symptom | First check | Usual cause / action |
|---|---|---|
| `install.sh --check` ends `result: a precondition above would fail` on a fresh host | the `src trust` line | `/usr/src/sys` does not exist yet; expected before the first build if arch, signify key, build user and disk are clean |
| Preflight stops with `build user _awgbuild does not exist` | `id _awgbuild` | create it (§1.2); the installer refuses to compile as root without `--allow-root-build` |
| `uname -v` still says `GENERIC.MP` after reboot | bootloader output, `/bsd` timestamp | the kernel was not published or another kernel booted; see §9 |
| `ifconfig awg0 create` → `bad value` / no `awg` device | `uname -v`, `strings /sbin/ifconfig \| grep -c awgkey` | wrong kernel or unpatched `ifconfig`; reinstall the missing half — they are a pair |
| No handshake (`latest handshake` never appears) | server `awg-quick show vpn`, client config | obfuscation values differ, endpoint/port wrong, or UDP blocked on the path |
| Handshake appears, no transfer | `netstat -in -I awg0`, `ifconfig awg0`, routes | wrong `AllowedIPs`/peer address, missing return route, or NAT absent on a full tunnel |
| Ping works, DNS fails | client `resolv.conf`, resolver reachability, PF order | resolver not reachable through the tunnel, or the `:53` pass sits below a `quick` block |
| Ping and DNS work, large transfers stall | MSS rule, tunnel MTU | MSS clamping missing or too high for the profile's padding; lower MTU and derive MSS from it |
| `awg-quick show` prints nothing / `no active awg interfaces` | `ifconfig -a \| grep awg` | tunnel is down, or the config file name does not match the interface |
| Machine does not come back after a change | console | boot the previous kernel and roll back the pair — §9 |

## 9. Paired recovery

The kernel, `/sbin/ifconfig`, `/usr/include/net/if_awg.h`, the optional
`awgctl` and `/var/db/kernel.SHA256` are installed and rolled back as one
generation-stamped pair. Restore them together; restoring only `/bsd` leaves a
kernel and a management tool that may not match.

### 9.1 Normal rollback (machine boots)

```sh
doas sh install.sh --rollback
doas reboot
```

After the reboot:

```sh
uname -v        # must now report GENERIC.MP, not AWG.MP
```

> The rollback path prints two wrong messages (KI-05): an empty value in the
> relink warning, and a final `REBOOT REQUIRED to load the AWG kernel` banner
> that belongs to an install. The action is correct; verify the result with
> `uname -v`, not with the banner.

Check the pair afterwards with `doas sh install.sh --check`: the manifest and
the `rollback` line should describe the stock baseline, not a partial pair.

### 9.2 The machine does not boot

Use the console. At the OpenBSD boot prompt, boot the kernel the installer kept
as `/bsd.awg-prev.<generation>` (the generation is recorded in
`/var/db/awg-install/manifest`):

```text
boot> boot bsd.awg-prev.1
```

Substitute the generation that exists. That gets you a shell on the previous
kernel; then run the paired rollback from that boot and reboot normally. Do not
copy single binaries around by hand — the pair matters.

If the previous kernel is also unusable, boot the ramdisk kernel (`/obsd`,
always present on OpenBSD) and restore your own copies from §1.3:

```sh
cp /root/kernels/bsd-stock-8.0 /bsd
cp /root/kernels/ifconfig-stock-8.0 /sbin/ifconfig
```

### 9.3 Removing the install

`install.sh --uninstall` restores the stock baseline through the same paired
machinery, then removes `awg-quick`, `awgctl.8`, the `.awg-prev` generations,
the config directory and the install DB record. It preserves user configs by
default and fails closed if the stock baseline cannot be authenticated.
A full install → upgrade → uninstall round trip has **not** been run on the
published tag (see `KNOWN-ISSUES.md`), so rehearse it on a disposable system
first. `--purge-configs` also deletes the config directory and must be a
deliberate decision.

## 10. Where to go next

- Every open defect and its workaround: [`KNOWN-ISSUES.md`](KNOWN-ISSUES.md).
- VPS-specific capacity, console and sysupgrade notes:
  [`DEPLOY-vps.md`](DEPLOY-vps.md) and [`RUNBOOK-sysupgrade.md`](RUNBOOK-sysupgrade.md).
- The full parameter reference and manual `ifconfig` form: [`../README.md`](../README.md).
- Server and client examples: [`../examples/server.conf.example`](../examples/server.conf.example),
  [`../examples/client.conf.example`](../examples/client.conf.example).
- The richer generator (server config, PF snippet, one client file per peer,
  derived MTU; requires `python3`): [`AWG-CONFIG-GEN.md`](AWG-CONFIG-GEN.md).
- Field evidence and its exact bounds:
  [`evidence/2026-12-03-netcup/README.md`](evidence/2026-12-03-netcup/README.md).
- What was run and what was not: [`TESTING.md`](TESTING.md) and
  [`RELEASE-NOTES-v0.4.0.md`](RELEASE-NOTES-v0.4.0.md).
