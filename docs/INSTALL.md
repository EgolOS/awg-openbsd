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
| Repairs beyond this tag | `--all` completion (KI-01/KI-02/KI-03) and the first-install usability repairs (KI-13/KI-14/KI-21) live on the `awg-maint/first-install` branch, not on `v0.4.0` — §3.3 |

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

1. **`install.sh --all` does not complete on the published tag.** It stops in
   the `awgctl` build with
   `awgctl.c:2780: error: misleading indentation; statement is not part of the
   previous 'for' [-Werror,-Wmisleading-indentation]` and exits 1 before
   anything is published ([KI-01, KI-02](KNOWN-ISSUES.md)). That was measured
   on a clean OpenBSD 8.0 amd64 guest built from this exact commit, with
   `_awgbuild` present and the sources already in place: `/bsd`,
   `/sbin/ifconfig`, `/bsd.booted` and `/var/db/kernel.SHA256` were unchanged
   afterwards and no AWG binary, header or config directory existed. The repair
   lives only in an unpublished revision, so do not run `--all` on a machine
   you cannot rebuild.
2. The route this page documents at the tag is the **two-mode subset** —
   `--tools-only` then `--kernel-only` — which skips `awgctl` entirely because
   `awg-quick` does not need it.
3. That subset is **documented, not measured, at this tag.** No installer mode
   has completed end to end from `v0.4.0` on OpenBSD, so treat your first install
   as a lab step, keep the console (§1.1) and the backup (§1.3), and do not read
   this page as a validation report. A later, unpublished candidate did pass a
   clean-install acceptance on disposable guests
   ([record](evidence/2026-12-04-native-acceptance/README.md)); that result
   belongs to that revision and says nothing about this tag.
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
order on the object filesystem. The installer prints the free space before it
compiles, and refuses to publish a relink set when its filesystem cannot hold
the set plus 100 MB.

A normal install (`--tools-only`, `--kernel-only`, `--build-only`, `--all`)
creates the unprivileged account that compiles when the host has none — root
fetches and installs, that account runs `config`/`make`. It is created with the
same command you can run by hand:

```sh
doas useradd -s /sbin/nologin _awgbuild
```

Nothing else is created. A custom `AWG_BUILD_USER` is never invented: if the
name you set does not exist the run stops and says so. `--check` never creates
an account (it reports the missing one and exits 1), and `--allow-root-build`
— the recovery mode — compiles as root instead of adding anything. The account
survives the install and `--uninstall`; remove it with
`doas userdel _awgbuild` if you want it gone.

The installer does not change permissions to make the build fit: it adds this
account to the group that owns `/usr/obj` (`wobj` on stock 8.0) and, if that is
still not enough, pre-creates only `/usr/obj/sys/arch/amd64/compile` and hands
that subtree to the builder. You can point the build elsewhere with
`BSDOBJDIR=<dir>`.

`bash` is the only package the tunnel tools need (`awg-quick` is a bash
script); the installer runs `pkg_add bash` if it is missing and then verifies
the interpreter — it must exist, be executable, and parse the `awg-quick` this
run ships. A `pkg_add` that fails, or that exits 0 without delivering a usable
bash, stops the run **before** any backup or publish, so there is nothing to
undo. `Packages OK` therefore does mean bash works. Kernel and `ifconfig`
sources are downloaded from the OpenBSD CDN and verified against the release's
signed `SHA256` list with `signify(1)` — no manual source setup.

### 1.2.1 Source directory trust (read before the first build)

The installer verifies that the source parent and the build tree are not
group- or other-writable: that check is what stops a local user from editing
`ifconfig.c` between the signature check and the build, so do not disable it.

Stock OpenBSD 8.0 ships `/usr/src` as `drwxrwxr-x root:wsrc`, and that one
layout is the single exception the check makes — accepted only while it still
matches the shipped triple exactly (path `/usr/src`, owner `root`, group
`wsrc`, mode `0775`). The write bit is answered by the group there: only root
and members of `wsrc`, the source group the release creates for that purpose,
can write. Nothing is chmod'ed to make it fit, and the run says which rule
passed:

```text
==> note: /usr/src accepted as the stock source parent (root:wsrc 0775) — nothing was chmod'ed
```

On a stock install `wsrc` has no members besides root, so in practice this
exception is root-only. The residual is the group membership itself: an account
added to `wsrc` can replace or rename an entry at the top of `/usr/src` — `sys`,
for instance — between the signature check and the build, and nothing here
prevents that. Keep `wsrc` empty.

Any other group-writable or other-writable component — a redirected `SRCDIR`
parent, `/usr/src` owned by someone else, group `wheel` instead of `wsrc`, or
mode `0777` — is still rejected, and the fix is to change the directory, never
the check. On the 2026-12-04 acceptance both guests hit this as
`untrusted source tree: untrusted: /usr/src owner root mode drwxrwxr-x
(group/other writable)` and needed `doas chmod 755 /usr/src`; that manual step
is what the exception replaces.

### 1.3 Back up the boot pair before anything is replaced

The installer stages and verifies its artifacts, and keeps its own
generation-stamped backups under `/bsd.awg-prev.<gen>`,
`/sbin/ifconfig.awg-prev.<gen>`, `/usr/include/net/if_awg.h.awg-prev.<gen>`,
`/var/db/kernel.SHA256.awg-prev.<gen>` and `/var/db/awg-install/manifest`. Take
your own copy as well, so recovery does not depend on the installer having
finished. One root shell does the whole set: the directory is `0700`, an
existing destination is refused rather than overwritten, and the checksum is
written with noclobber (`set -C`):

```sh
doas sh -c 'set -eu; umask 077
  d=/root/kernels; mkdir -p "$d"; chmod 700 "$d"
  r=$(uname -r)
  keep() { if [ -e "$2" ]; then echo "refusing to overwrite $2" >&2; exit 1; fi; cp -p "$1" "$2"; }
  keep /bsd "$d/bsd-stock-$r"
  keep /sbin/ifconfig "$d/ifconfig-stock-$r"
  keep /var/db/kernel.SHA256 "$d/kernel.SHA256-stock-$r"
  set -C
  sha256 -q /bsd > "$d/bsd-stock-$r.sha256"'
```

`/var/db/kernel.SHA256` is the integrity record that boot-time relinking and
`syspatch(8)` check, so a recovery copy that omits it can report a mismatch
later. To read a kernel hash use `sha256 -q /bsd`; to verify the **on-disk**
`/bsd` against the database use `sha256 -C /var/db/kernel.SHA256 /bsd`.
`sha256 -C` compares the file on disk with the checksum list — it does not
prove which kernel the bootloader actually loaded; the loaded kernel is what
`uname -v` reports.

Do not store tunnel configs (private keys, PSKs) in git or in an unencrypted
backup. Keep them in a password manager or an encrypted store.

### 1.4 Get the pinned tree

Everything after this point runs from a checkout of the pinned commit, not from
the default branch. `git` is not in the base system:

```sh
doas pkg_add git
git clone https://github.com/EgolOS/awg-openbsd
cd awg-openbsd
git -c advice.detachedHead=false checkout --detach v0.4.0
[ "$(git rev-parse HEAD)" = 95573ed79893728fa089c0cbc38886eff59fd075 ] \
  && echo "pinned tree OK" || echo "WRONG COMMIT — stop here"
```

The tag must resolve to `95573ed79893728fa089c0cbc38886eff59fd075`. If the last
line prints anything other than `pinned tree OK`, stop: you are on whatever the
tag or the default branch points at now, and no command below has been checked
against that tree. (`--detach` pins you to the commit instead of a branch that
can move under you.) Stay in this directory for §2–§9.

## 2. Preflight: what `--check` does and does not change

The preflight changes nothing on the kernel, `/sbin/ifconfig` or the firewall.
It does create `/var/db/awg-install/` (the lock lives there), it takes the
install lock while it runs, and it records/allocates the next generation number
there — on the 2026-12-04 acceptance the counter advanced on every `--check`
(1 → 9 across the run). Read-only in the sense of "nothing installed", not in
the sense of "no writes". It needs root. Run it from the checkout made in §1.4:

```sh
doas sh install.sh --check
```

There are four first-install outcomes; only the last prints `ready`:

| Situation | What it prints | Exit |
|---|---|---|
| `_awgbuild` does not exist | the header lines, then `ERROR: build user _awgbuild does not exist — create it first: useradd -s /sbin/nologin _awgbuild`; no plan | 1 |
| account exists, `/usr/src/sys` absent (a stock host) | the header, `build user : _awgbuild`, then `readlink: /usr/src/sys: No such file or directory`; no `src trust` line and no plan | 1 |
| sources present, `/usr/src` group- or other-writable in any way other than the stock triple | `src trust: untrusted: /usr/src owner root mode drwxrwxr-x (group/other writable)`; no plan | 1 |
| `/usr/src/sys` present and trusted | `build user`, `src trust`, `ifconfig trust`, `disk free`, the plan, then `result: ready` | 0 |

The middle row is the normal fresh-host result: `--check` cannot evaluate tree
trust before the tree exists, so it exits 1 instead of printing a plan. That is
not a blocker for the install — `--tools-only` fetches its own `ifconfig`
sources and `--kernel-only` fetches and verifies the kernel sources itself.
The first row is not a blocker either: `--check` deliberately never creates the
account, while a normal install creates the default one when it is absent (a
custom `AWG_BUILD_USER` is still never invented). Act on it only if you are
using a custom name. A `MISSING` signify key or a non-amd64 machine is a
genuine stop. The third row is a directory that is writable by more than it
should be — fix the directory, never the check; the stock `root:wsrc 0775`
`/usr/src` from §1.2.1 is already accepted and prints `trusted`.

A completed run ends like this (the disk figure is from a small guest):

```text
build user    : _awgbuild
src trust     : trusted (/usr/src/sys)
ifconfig trust: trusted (/usr/src/sbin/ifconfig)
disk free     : 806M

plan: fetch+verify sources as root, hand the verified tree to the build user,
      config AWG.MP + make as that user, verify the artifact, stage it,
      back up /bsd + /sbin/ifconfig as a pair, install, reboot.

result: ready
```

`disk free` is `df -h /` — the root filesystem, human units — and it is
**informational**. `--check` does not compare it with the ~2.2 GB budget and can
print `result: ready` below that figure; the budget is enforced later, when the
kernel mode runs and sizes the relink set (§1.2, §3.2). Also note that the
`running kernel` line is still `GENERIC.MP` at this point.

Later runs — after an install, or before an upgrade — add `manifest`,
`kernel sha256`, `relink objects` and `ifconfig sha` lines. `rollback: pair
present` says §9 has a pair to return to; a `PARTIAL` line means only one half
exists and `--rollback` would need `--rollback-kernel-only`, which is not a
paired restore.

## 3. Install at this tag: two modes, in this order

Run both from the tag checkout you made in §1.4 (`pwd` should be the
`awg-openbsd` directory), as root. There is no need to reboot between them; the
reboot is after the kernel mode.

### 3.1 Tools first (fast, no reboot)

```sh
doas sh install.sh --tools-only
```

This builds and installs the patched `/sbin/ifconfig` (the `awg*` parameters),
the driver header `/usr/include/net/if_awg.h`, and `/usr/local/sbin/awg-quick`.
It builds no kernel and no `awgctl`, so it cannot hit the `awgctl` defect. It
takes a few minutes plus the `ifconfig` build.

Expected shape of the output: a `──── System packages ────` step (it attempts
`pkg_add bash` if bash is missing, and prints `Packages OK` even when that
attempt failed — check `pkg_info -e bash` yourself, §1.2), an `ifconfig` build,
the patched binary and header recorded with the backup pair, then a final
`AmneziaWG install complete` banner followed by:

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

### 3.3 The one-shot form (`--all`)

`install.sh --all` is the complete transaction: kernel + patched `ifconfig` +
header + `awgctl` (+ `awgctl.8`) + `awg-quick`. It is what the historical field
revision proved, and it is the form the README documents.

At the published `v0.4.0` tag the `awgctl` step is still a known dead end
([KI-01, KI-02](KNOWN-ISSUES.md)), so on that tag do not run it and do not build
instructions on top of it — use §3.1 + §3.2. The repair, and the three usability
repairs below ([KI-13, KI-14, KI-21](KNOWN-ISSUES.md)), are on the
`awg-maint/first-install` branch; the README's Installation block names the
exact revision.

On a tree that carries them, `--all` needs nothing you prepare by hand. It
creates the build account when the host has none (§1.2), accepts the stock
`root:wsrc 0775` `/usr/src` (§1.2.1), creates the source parent when the host
has no `src` sets at all, and builds `awgctl` from a copy of its
four source files in a directory the installer owns — so the checkout no longer
has to be readable by `_awgbuild`. Each copy is byte-compared with the checkout
before the build starts and the stage is removed once the binary exists; the
comparison happens before `_awgbuild` is handed the stage, so it attests to what
was copied, not to what the compiler read. Nothing in your tree is chown'ed or
chmod'ed. Objects still go to `$AWGCTL_OBJDIR`, as in §3.1.

`awgctl` is not required for any tunnel in this guide: `awg-quick` configures
the interface entirely through `ifconfig(8)`.

## 4. Verify the install before touching a config

Reboot only after a kernel mode that ended with `REBOOT REQUIRED`, and only when
the run itself reported success. Tools mode does not need a reboot, and a failed
run must not be followed by a blind one (§9.4):

```sh
doas reboot
```

After the machine comes back, as your normal account:

```sh
uname -v                                        # must name AWG.MP, not GENERIC.MP
doas sh -c 'ifconfig awg0 create && ifconfig awg0 destroy'
strings /sbin/ifconfig | grep -c awgkey         # 4 on a build from this tree
ls -l /usr/local/sbin/awg-quick
doas sh install.sh --check                      # result: ready, sha lines match
```

The interface test creates an `awg0` device and immediately destroys it. It
needs root, so both halves run inside one `doas sh -c`; if `create` succeeds and
`destroy` fails, the device is left behind with no configuration — remove it
with `doas ifconfig awg0 destroy` before continuing.

What each result means:

| Check | Expected | If not |
|---|---|---|
| `uname -v` | `OpenBSD 8.0 ... AWG.MP#<n>` | the kernel was not published or the bootloader loaded another kernel — §9 |
| `ifconfig awg0 create` | succeeds; `destroy` succeeds | the kernel has no `awg(4)` pseudo-device, or the old kernel is still running |
| `grep -c awgkey` | non-zero — `4` on the 2026-12-04 candidate build, earlier text said `3`, so do not treat the exact number as a contract | the patched `ifconfig` did not land; without it, no AWG parameter can be set |
| `awg-quick` | present and executable in `/usr/local/sbin` | the tools mode did not complete |
| `install.sh --check` | `kernel sha256` and `ifconfig sha` match, `rollback: pair present` | the live pair and the manifest disagree — do not start a tunnel; §9 |

On the two-mode path `awgctl` is expected to be **absent** from
`/usr/local/sbin`. That is not a failure; see §5.

## 5. The three tools, and which one you are using

| Tool | What it is | What it is for here |
|---|---|---|
| `ifconfig(8)` (patched) | the OS tool, extended with `awgkey`, `awgpeer`, `awgjc`, … | the actual configuration surface. Every AWG parameter is an `ifconfig` parameter. |
| `awg-quick` | bash script in `/usr/local/sbin` | reads `/etc/amnezia/amneziawg/<name>.conf`, allocates the interface, sets keys/peers/routes/MTU/DNS, and tears it down. It calls `ifconfig` and `route`; it does not implement the protocol. |
| `awgctl` | optional management CLI, built only by `--all` | an alternative admin path (`up`/`down`/`show`/`set`). Not needed for the `awg-quick` path, and not installed by either mode this page uses. |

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
before either can be used. The directory, the split and the file modes come from
one root shell: `umask 077` makes both new files `0600`, and both destinations
are checked before either is written, so a split can never leave one new half
next to an existing file from an older run:

```sh
doas sh -c 'set -eu; umask 077
  d=/etc/amnezia/amneziawg
  mkdir -p "$d"; chmod 700 "$d"
  for f in "$d/vpn.conf" /root/phone.conf; do
    if [ -e "$f" ] || [ -L "$f" ]; then
      echo "refusing: $f already exists" >&2; exit 1
    fi
  done
  set -C
  awk "/^# server:/{s=1;next} /^# client/{s=0} s" /root/pair.conf > "$d/vpn.conf"
  awk "/^# client/{s=1;next} s" /root/pair.conf > /root/phone.conf'
```

Both destinations are checked — including a symlink at either path — before
either write. If one exists, the block prints `refusing: …` and exits nonzero
with **nothing written**: the existing file is left untouched and no new
unmatched half is created. `set -eu` stops the block on the first failed write,
and `set -C` keeps the no-clobber guarantee at the redirect itself. Move an old
file aside deliberately rather than letting a split overwrite live keys.

This is not a concurrency guarantee: two copies of the block running at the same
instant are outside it. `set -C` only refuses a destination that already exists
at the moment of the redirect, so do not run the split twice in parallel.

`vpn.conf` is the server half. `phone.conf` is the client half and holds a
private key: keep it in `/root` (0700) until it is imported (§6.3).
`/root/pair.conf` contains both private keys.

### 6.2 Make the client file a split-tunnel file

The generator writes full-tunnel client routing by default. For the first
test, change only the client's `AllowedIPs` line:

```sh
doas sed -i '' 's|^AllowedIPs = 0.0.0.0/0$|AllowedIPs = 10.8.0.0/24|' /root/phone.conf
doas chmod 600 /root/phone.conf
```

(`sed -i` rewrites the file, so the mode is set again explicitly.)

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

Once the profile is imported and the client has the file, remove the server's
copies — `/root/pair.conf` holds both private keys:

```sh
doas rm -f /root/phone.conf /root/pair.conf
```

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

This is optional, and this page does not switch it on for you. After the manual
test works, add the tunnel to `/etc/rc.local` deliberately — edit the file as
root (`doas vi /etc/rc.local`), put this line before any `exit 0`, and keep the
config file `0600`:

```text
awg-quick up vpn
```

Alternatively use `/etc/hostname.awg0` with the same parameters; both configure
the same interface through `ifconfig`, and `ifconfig awg0 down` then stops it.
Whichever you choose, it is a persistent change: remove the line (or the
hostname file) to stop starting the tunnel at boot.

## 8. Symptom → check

| Symptom | First check | Usual cause / action |
|---|---|---|
| `install.sh --check` exits 1 on a fresh host with `readlink: /usr/src/sys: No such file or directory` | the `kernel source` and `src trust` context (§2) | `/usr/src/sys` does not exist yet; expected before the first build — the installer fetches its own sources, so this is not a blocker |
| Preflight stops with `build user _awgbuild does not exist` | `id _awgbuild` | create it (§1.2); the installer refuses to compile as root without `--allow-root-build` |
| `awg-quick: bash: not found` (or similar) | `pkg_info -e bash` | `pkg_add` failed silently with `Packages OK`; install bash from a reachable mirror before using `awg-quick` |
| `uname -v` still says `GENERIC.MP` after reboot | bootloader output, `/bsd` timestamp | the kernel was not published or another kernel booted; see §9 |
| `ifconfig awg0 create` → `bad value` / no `awg` device | `uname -v`, `strings /sbin/ifconfig \| grep -c awgkey` | wrong kernel or unpatched `ifconfig`; reinstall the missing half — they are a pair |
| No handshake (`latest handshake` never appears) | server `awg-quick show vpn`, client config | obfuscation values differ, endpoint/port wrong, or UDP blocked on the path |
| Handshake appears, no transfer | `netstat -in -I awg0`, `ifconfig awg0`, routes | wrong `AllowedIPs`/peer address, missing return route, or NAT absent on a full tunnel |
| Ping works, DNS fails | client `resolv.conf`, resolver reachability, PF order | resolver not reachable through the tunnel, or the `:53` pass sits below a `quick` block |
| Ping and DNS work, large transfers stall | MSS rule, tunnel MTU | MSS clamping missing or too high for the profile's padding; lower MTU and derive MSS from it |
| `awg-quick show` prints nothing / `no active awg interfaces` | `ifconfig -a \| grep awg` | tunnel is down, or the config file name does not match the interface |
| Machine does not come back after a change | console | boot the previous kernel and roll back the pair — §9 |

## 9. Recovery: previous generation, stock baseline, boot media

Three different recoveries are easy to conflate. Pick by what you need:

| Goal | Route |
|---|---|
| Undo the **last** publishing mode | `install.sh --rollback` (§9.1) |
| Return to the **pre-install stock baseline** | `install.sh --uninstall` (§9.3) |
| The machine does not boot at all | console; previous kernel or install media (§9.2) |

The unit of recovery is one **generation**: `/bsd`, `/sbin/ifconfig`,
`/usr/include/net/if_awg.h`, `/usr/local/sbin/awgctl` (when present),
`/var/db/kernel.SHA256`, and the KARL relink objects. Every publishing mode
takes its own generation *before* it changes anything, so the two-mode install
is **two generations**: after `--tools-only` then `--kernel-only`, generation 1
is the stock pair and generation 2 is the state before the kernel mode — a stock
`/bsd` **and the already-patched `/sbin/ifconfig`**.

### 9.1 Roll back the last transaction (machine boots)

```sh
# reboot only if the restore command exited 0
doas sh install.sh --rollback && doas reboot
```

The `&&` is deliberate: a failed restore stops the chain and leaves the machine
running, so §9.4 applies instead of a reboot over a half-applied generation.

`--rollback` restores exactly the generation recorded as `backup_generation` in
the manifest, as a set, plus its relink objects, and rewrites the
installed-pair record. It does not walk back further and it does not rebuild a
stock tool. After the reboot, verify:

```sh
uname -v                                   # GENERIC.MP after a kernel rollback
doas sha256 -C /var/db/kernel.SHA256 /bsd  # on-disk /bsd matches the database
doas sh install.sh --check                 # kernel sha / ifconfig sha match, pair present
```

What you get depends on what you are undoing:

- after a single `--tools-only`, the previous generation is the stock pair;
- after `--tools-only` then `--kernel-only`, it is the stock `/bsd` with the
  **patched** `/sbin/ifconfig`. The machine boots and `/sbin/ifconfig` works,
  but the tunnel does not: the running kernel has no `awg(4)` device. That is a
  return to the previous generation, not to stock — for stock, use §9.3.

`--rollback` restores the generation set; it does not sweep files the generation
never contained. `/usr/local/sbin/awg-quick` (and any config you left in
`/etc/amnezia/amneziawg/`) stays where it is after a rollback, even though the
running kernel can no longer create `awg(0)`. That is expected, not a failed
restore: remove the script and configs yourself, or use `--uninstall` (§9.3).

> KI-05: the rollback path prints an empty value in its relink warning and a
> final `REBOOT REQUIRED to load the AWG kernel` banner that belongs to an
> install. The action itself is correct; judge it by `uname -v`, `sha256 -C` and
> `install.sh --check`, not by the banner.

### 9.2 If the machine does not boot

Use the console. When the kernel publish completed, the installer printed the
exact fallback line; at the boot prompt use the same shape:

```text
boot> boot /bsd.awg-prev.<generation>
```

The generation is `backup_generation=` in `/var/db/awg-install/manifest`. That
boots the kernel kept for the transaction; from there, `--rollback` (§9.1)
restores the matching pair.

`/obsd` is not a rescue ramdisk. It is the bootloader's fallback kernel. On this
install path the kernel publish hard-links it to the generation backup
(`ln -f … /obsd`, creating it if it is missing), and `--uninstall` removes it
again if it was not there before the install. The ramdisk is `/bsd.rd`, on the
install media — use that, not `/obsd`, when nothing else boots.

If no previous kernel works, boot `bsd.rd` from the signed installation media.
That ramdisk is the recovery **entry point**, not the installed system: it gives
you the installer/console environment to repair or reinstall, or to mount the
root disk and boot the installed system from it. Run `--uninstall` (§9.3) from
the pinned checkout (§1.4) on that booted installed system — never from the
ramdisk itself, which has no checkout and is not the system you are restoring.
Do not hand-copy single binaries
into `/bsd` or `/sbin/ifconfig`: a kernel restored without its
`/var/db/kernel.SHA256` entry and a matching `ifconfig` is exactly the
half-pair state this section exists to avoid. The copies from §1.3 are for
authenticating what you have (`sha256 -q` against the saved hash), not for an
ad-hoc copy that bypasses the pair.

### 9.3 Restore the stock baseline

```sh
# reboot only if the restore command exited 0
doas sh install.sh --uninstall && doas reboot
```

A failed `--uninstall` exits nonzero, keeps the recovery data it could not
authenticate, and does not reach the reboot; fix the cause first (§9.4).

`--uninstall` authenticates generation 1 against the pre-install inventory it
recorded before the first change (kernel, `ifconfig` and `kernel.SHA256`
hashes), restores that generation as a set, and fails closed — preserving the
recovery data — if the baseline is missing or does not match. It then removes
`awg-quick`, `awgctl.8`, the `.awg-prev` generations and the install DB record,
and restores `/obsd` (or removes it if it was not there before the install).
User configs are preserved unless you pass `--purge-configs`, which deletes
`/etc/amnezia/amneziawg` and must be a deliberate choice.

A full install → upgrade → uninstall round trip has **not** been run on the
published tag (see [`KNOWN-ISSUES.md`](KNOWN-ISSUES.md)), so rehearse it on a
disposable system first.

### 9.4 When a recovery command fails

Do not reboot on a failed recovery. The installer restores a generation as a
set or reports that it did not; its error line names the state (`state: nothing
written`, or the member that was applied). Stay on the running system or the
console, capture the output and the `Log:` path the run prints at the end, and
fix the cause first. A reboot after a half-applied restore is how a bootable
machine turns into a console-only one.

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
- The unpublished candidate's clean-install acceptance, which is **not** a
  `v0.4.0` result: [`evidence/2026-12-04-native-acceptance/README.md`](evidence/2026-12-04-native-acceptance/README.md).
- What was run and what was not: [`TESTING.md`](TESTING.md) and
  [`RELEASE-NOTES-v0.4.0.md`](RELEASE-NOTES-v0.4.0.md).
