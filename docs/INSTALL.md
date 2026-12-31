# Installing AmneziaWG for OpenBSD — first tunnel and recovery

This is the onboarding path for a normal OpenBSD 8.0 amd64 machine: what to
install, what the installer should print, how to bring up one tunnel, how to
make it a full tunnel if you want one, and how to get the machine back when
something goes wrong.

It is written for a **disposable or console-reachable** system. The project is
not production-approved: the release is measured on disposable guests and one
test VPS, and every limit is listed in [`KNOWN-ISSUES.md`](KNOWN-ISSUES.md).

## 0. What this page is pinned to

| Thing | Value |
|---|---|
| Documentation pin | public tag `v0.6.5` (fix release on the `v0.6.4` tree; the last native host install/boot and shipped-tool validation was at `v0.6.4`, 2026-12-31; native lab measurements 2026-12-22 carried from `v0.6.2.1`, installer root-probe host validation 2026-12-26 carried from `v0.6.3`; the earlier field measurements came from `v0.5.0`, `21554c6`; §0.1 says what was re-measured) |
| Target OS | OpenBSD 8.0 amd64 (7.9 is compile-only history, not installer/runtime support) |
| Installer | `install.sh` in the repository root |
| Tunnel tools | `awg-quick`, `awg-config-gen`, `awg-setup` — Go binaries from `make go-build`; patched `ifconfig(8)`, optional `awgctl` |
| What this tag repairs | `--all` completes (KI-01/KI-02/KI-03), the kernel and `awgctl` hardening, the Go tool parity gaps and the installer/documentation residuals listed in [`KNOWN-ISSUES.md`](KNOWN-ISSUES.md); `v0.6.2.1` adds the opt-in `awg-setup --detect-public-ip` public-address echo (KI-25); `v0.6.3` hardens the installer's root-execution probes, cleans the work dir on every exit and corrects the security documentation; `v0.6.4` repairs the ring-full peer wedge, tightens timing-range validation, fixes `Table = off` and rollback status in `awg-quick`, bounds generator inputs, validates manifest peer fields and hardens root trust (`tree_trust` on the artefact dir, `AWG_CONFIG_GEN`); `v0.6.5` closes the kernel ring-full drop race, locks the handshake admission bucket, hardens the root `AWG_CONFIG_GEN` trust walk, makes the installer fail closed on unpinned Go binaries, and validates manifest MTU/endpoints and the kernel timing rules in the tools |

### 0.1 What changed in the measurements on this page

The earlier field record was made at `v0.5.0`; the tunnel tools became Go
binaries at `v0.6.0`; `v0.6.1` fixed IPv4 `/32` route syntax, dual-stack/NAT66
and DNS rendering, and the derived PF MSS value. `v0.6.2` adds the AIP-lookup
and index-freelist hardening, effective timing-margin validation, hostname
endpoint resolution before `unveil`, atomic `SIOCSAWG`, the Go route monitor
and exclusive DNS backup, generator safety/validation fixes, `awg-setup
--version`, the installer rollback banner fix and the resolver-pass ordering
note. `v0.6.2.1` is a small patch on that tree: `awg-setup --detect-public-ip`
offers an opt-in fixed HTTPS echo for a NAT host whose only egress IPv4
address is not global, and the exported tree carries its new helper. See
[`RELEASE-NOTES-v0.6.2.1.md`](RELEASE-NOTES-v0.6.2.1.md) and
[`RELEASE-NOTES-v0.6.2.md`](RELEASE-NOTES-v0.6.2.md) for the complete lists.
`v0.6.3` is a hardening and fix release on that tree: the driver, `ifconfig`,
`awgctl` and the three shipped Go tools are unchanged, while the installer's
root-execution probes are hardened (root never executes an artefact from a
directory an untrusted account can write; `--check` labels untrusted installed
tools `(untrusted)` and skips them; work dirs are cleaned on every exit). Its
host validation on OpenBSD 8.0 (2026-12-26) covered the five probe cases, the
non-root `--go-tools` path and the H-08 regression probe with zero work-dir or
log debris. See [`RELEASE-NOTES-v0.6.3.md`](RELEASE-NOTES-v0.6.3.md).
`v0.6.4` is a fix release on that tree: the kernel driver repairs the
ring-full peer wedge and compares the effective high ends of the rekey and
reject timing ranges; `awg-quick` plans no endpoint route work under
`Table = off` and exits 6 after a rollback; `awg-config-gen` bounds MTU and
trailer inputs and validates manifest peer fields; `install.sh` applies
`tree_trust` to the artefact directory for root and `awg-setup` restricts the
root `AWG_CONFIG_GEN` override. Its native OpenBSD 8.0 host pass (2026-12-31)
installed and booted kernel generation 4 (`AWG.MP#4`) with `awg0` at MTU 1280
and installed the three cross-built Go tools. See
[`RELEASE-NOTES-v0.6.4.md`](RELEASE-NOTES-v0.6.4.md).
`v0.6.5` is a fix release on that tree: the kernel driver publishes the
ring-full drop tags under the serial queue mutex and serialises the handshake
admission bucket; `awg-setup` verifies the generator through a full trust walk;
`install.sh` fails closed for root on unpinned Go binaries, ignores
`AWG_BUILD_USER` and `AWG_FSYNC_HELPER` in favour of `--build-user NAME` and a
fixed helper path; `awg-config-gen`, `awgconf` and `awgctl` refuse malformed
manifests and the timing ranges the kernel refuses. **No native OpenBSD 8.0
host pass was run for `v0.6.5`:** it was verified by the development `make
check` on the merged fix commit, `GOOS=openbsd GOARCH=amd64` builds of the
three tools, and `make go-build && make check` on the exported public tree; the
`v0.6.4` host pass above is the last one on record. See
[`RELEASE-NOTES-v0.6.5.md`](RELEASE-NOTES-v0.6.5.md).

So, at this tag:

- **Measured in the 2026-12-22 native lab cycle:** a clean disposable OpenBSD
  8.0 amd64 VM completed a full `install.sh --all` including KARL relink objects
  (2,486 objects, 677 MB), booted `AWG.MP#0` with boot-time relink, passed the
  native timing matrix, hostname/atomic `awgctl` tests, versionless 3.1
  `awgctl up`, and the route-monitor restore/cleanup checks; `--rollback`
  printed the stock banner and the rebooted kernel was `GENERIC.MP#84`; all
  three `--version` flags exited 0. A same-day follow-up on that guest measured
  `awg-setup --detect-public-ip` on the NAT egress: the plan named the echo
  source and the live public address, declined with exit 1 and left the state
  root absent; flag off refused with exit 2; an outbound TCP/443 PF block
  failed with exit 2 before any write.
- **Measured earlier and still relevant:** the kernel/`ifconfig`/`awgctl`
  transaction, reboot, `--uninstall` and rollback pair were exercised end to
  end on a real host at `v0.5.0`; `make check`, the generator golden (91
  invocations) and the exported public tree gates are green at this candidate.
- **Not measured at this tag:** a real-host rollback from a shipped archive,
  `make check` on OpenBSD, live `pfctl -f` reload, IPv6 tunnel traffic beyond
  the historical bounded pass, throughput, soak or a multi-client matrix. For
  `v0.6.5` no native OpenBSD install or handshake was re-run either — the last
  native pass on record is the `v0.6.4` one — and the kernel ring-full race fix
  is statically reviewed only.  Those are listed as not run in
  [`KNOWN-ISSUES.md`](KNOWN-ISSUES.md).

Two things about this release are easy to confuse, and the difference decides
what you may believe:

- **What was measured end to end:** `install.sh --all` on a disposable OpenBSD
  8.0 VM from this candidate, including KARL relink object publication and
  boot-time relinking, plus `--rollback` to the stock kernel. The earlier
  `v0.5.0` record covers the real-host end-to-end transaction up to
  `--uninstall`; `v0.6.0` changed tunnel-tool packaging and `v0.6.1`/`v0.6.2`
  changed generated configs, PF values, the kernel and `awgctl`, so read the
  release-specific table above rather than treating the older record as a
  measurement of every current byte.
- **What was not:** a real-host rollback from a shipped archive, the suite on
  OpenBSD, and the performance/stability claims listed below. Those are *not
  run*, which is not a pass.

Consequences you must carry with you:

1. **`install.sh --all` is the supported one-shot path at this tag.** It builds
   `awgctl` from a private copy of its four sources, so the checkout does not
   have to be readable by `_awgbuild`, and it publishes kernel, `ifconfig`,
   header, `awgctl`, `awg-quick` and the KARL relink objects as one generation.
2. **Your first install has not been run on your hardware.** Treat it as a lab
   step: keep the console (§1.1) and the backup (§1.3), and do not read this
   page as a validation report for your machine.
3. **Use the pinned tag.** Verify the tree before you run anything: on the
   pinned tag (`git checkout --detach v0.6.5`, §1.4), `git rev-parse HEAD` must
   equal the release commit in the `v0.6.5` row of
   [`RELEASE-PINS.md`](RELEASE-PINS.md), and `sha256 -C MANIFEST.sha256` must
   print every line `OK`. If you are on `main` instead, `main` carries
   documentation and pin commits after the tag: compare
   `git rev-parse v0.6.5^{commit}` with that row and check that
   `git diff --stat v0.6.5` touches only those docs/pins, because the release
   artifacts and their digests describe the tagged tree. A checkout that fails
   either check is not this release.
4. **The archive on the release page** carries the same sources plus the three
   prebuilt `build/` tools; its `MANIFEST.sha256` lists the SHA256 of the
   regular source files at the tag plus the three binaries (it excludes
   `MANIFEST.sha256` itself and the `src/net` symlink), and the binaries are
   pinned in the same manifest. The archive is built from the tagged tree, so
   the pin row in `RELEASE-PINS.md` is added by the post-tag commit on `main`.
5. Nothing here claims throughput, soak behaviour, a second concurrent client,
   or a native test-suite run. Those are listed as not run in
   [`KNOWN-ISSUES.md`](KNOWN-ISSUES.md).

Where a command below prints a pin, it is this page's pin: if it prints anything
else, stop — no command here has been checked against that tree.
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

Nothing else is created. A custom build account is selected with
`--build-user NAME` and must already exist: if the name does not exist, has a
non-numeric or zero uid, or is `root`, the run stops and says so. The
environment variable `AWG_BUILD_USER` is ignored (the installer prints a
NOTICE). `--check` never creates an account (it reports the missing one and
exits 1), and `--allow-root-build` — the recovery mode — compiles as root
instead of adding anything. The account survives the install and `--uninstall`;
remove it with `doas userdel _awgbuild` if you want it gone.

The installer does not change permissions to make the build fit: it adds this
account to the group that owns `/usr/obj` (`wobj` on stock 8.0) and, if that is
still not enough, pre-creates only `/usr/obj/sys/arch/amd64/compile` and hands
that subtree to the builder. You can point the build elsewhere with
`BSDOBJDIR=<dir>`.

The tunnel tools need **no package at all**: `awg-quick`, `awg-setup` and
`awg-config-gen` are Go binaries, installed from `build/` (`make go-build` on the
build host — the target has no Go toolchain and needs none). Before any backup or
publish the installer runs each artefact with `--help` on the host that will run
it, so a missing, partial, non-executable or non-running set stops the run **before**
anything changes and there is nothing to undo; the refusal names `make go-build`.
A **root install** additionally requires all three `build/` binaries to be
pinned in `MANIFEST.sha256` and to hash-match those rows; a missing manifest, a
missing or partial pin, or a hash mismatch stops the run. Install from the
signed release archive (its `MANIFEST.sha256` carries those pins), or — for a
source checkout whose binaries you built locally with `make go-build` — pass
the explicit root-only `--allow-unpinned-tools` flag. `AWG_FSYNC_HELPER` in the
environment is ignored; the durability helper is fixed at
`$INSTALL_DB/awg-fsync`.
Kernel and `ifconfig` sources are downloaded from the
OpenBSD CDN and verified against the signed `SHA256` list with `signify(1)`.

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
git -c advice.detachedHead=false checkout --detach v0.6.5
```

The tag's commit object and the archive's `sha256` are recorded in
[`RELEASE-PINS.md`](RELEASE-PINS.md), which is the table this page is checked
against: on this detached tag, compare `git rev-parse HEAD` with the `v0.6.5`
release commit in that row. The row was added by the post-tag commit on `main`
(the archive is built from the tagged tree, so its row cannot be inside it;
`MAINTENANCE.md` §4 step 5), so `main`'s own HEAD may be that later docs/pin
commit — the pin check applies to the tag, not to `main` HEAD. `--detach`
pins you to the commit instead of a branch that can move under you. Stay in this
directory for §2–§9.

## 2. Preflight: what `--check` does and does not change

The preflight changes nothing on the kernel, `/sbin/ifconfig` or the firewall.
It does create `/var/db/awg-install/` (the lock lives there), it takes the
install lock while it runs, and it records/allocates the next generation number
there — on the 2026-12-04 acceptance the counter advanced on every `--check`
(1 → 9 across the run). Read-only in the sense of "nothing installed", not in
the sense of "no writes". It also **runs** whatever sits at
`/usr/local/sbin/awg-{quick,setup,config-gen}` with `--help`, to tell a working
set from a broken one — so it executes operator-owned files with the caller's
(root) credentials. It needs root. Run it from the checkout made in §1.4:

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
custom account named with `--build-user NAME` is still never invented; the
`AWG_BUILD_USER` environment variable is ignored). Act on it only if you are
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

On the build host, build the three Go tools into `build/` first (the target
has no Go toolchain). From a source checkout, a root install of locally built
binaries needs the explicit root-only `--allow-unpinned-tools` flag; from the
signed release archive the `build/` binaries are already pinned in
`MANIFEST.sha256` and no flag is needed.

```sh
make go-build                                  # on the build host
doas sh install.sh --tools-only --allow-unpinned-tools
```

This builds and installs the patched `/sbin/ifconfig` (the `awg*` parameters),
the driver header `/usr/include/net/if_awg.h`, and `/usr/local/sbin/awg-quick`.
It builds no kernel and no `awgctl`, so it cannot hit the `awgctl` defect. It
takes a few minutes plus the `ifconfig` build.

Expected shape of the output: a `──── Tools ────` step (it resolves the three Go
artefacts, runs each with `--help`, and stops the run if the set is missing,
partial or unable to run — §1.2), an
`ifconfig` build, the patched binary and header recorded with the backup pair,
then a final `AmneziaWG install complete` banner followed by:

```text
Tools installed. Place your config:
  /etc/amnezia/amneziawg/<name>.conf

Then: awg-quick up <name>
```

The run also prints the MSS suggestion — derived from the tunnel `MTU` in the
configs it finds — and leaves `/etc/pf.conf` untouched unless you pass `--pf`
(§7). If it stops, read the `ERROR:` line; the full log path is printed at the
end of every run.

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
header + `awgctl` (+ `awgctl.8`) + `awg-quick`. It is the form the README
documents: `--all` completed on a disposable OpenBSD 8.0 amd64 VM at the
`v0.6.2.1` tree, and the real-host end-to-end transaction was measured at
`v0.5.0`. No `--all` run has been repeated for `v0.6.4` or `v0.6.5`. From a
source checkout whose Go binaries were built locally with `make go-build`, a
root install needs `--allow-unpinned-tools` (the signed release archive carries
the pins in `MANIFEST.sha256` and needs no flag).

The `awgctl` repair (KI-01/KI-02) and the first-install usability repairs
(KI-13/KI-14/KI-21) are in this tag. If you are on `v0.4.0`, they are not:
that tag stops in the `awgctl` build, and §3.1 + §3.2 remain the only path
there. Nothing in this tag needs a branch, a patch or a manual preparation
step — the README's Installation block is the whole sequence, and it pins the
commit it was written against.

On this tag, `--all` needs nothing you prepare by hand. It creates the build
account when the host has none (§1.2), accepts the stock `root:wsrc 0775`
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
| `awg-quick` | Go binary in `/usr/local/sbin` | reads `/etc/amnezia/amneziawg/<name>.conf`, allocates the interface, sets keys/peers/routes/MTU/DNS, and tears it down. It calls `ifconfig` and `route`; it does not implement the protocol. |
| `awgctl` | optional management CLI, built only by `--all` | an alternative admin path (`up`/`down`/`show`/`set`). Not needed for the `awg-quick` path, and not installed by either mode this page uses. |

Use `awg-quick` for the normal lifecycle and `ifconfig awgN` for inspection.
Both read the same kernel state; `awg-quick show` is a formatted view of
`ifconfig awgN`.

`awg-quick` re-executes itself through `doas` if it is not root, so a `doas`
rule for your admin account is enough. The config file itself must be
root-owned `0600` (or `0400`), its directory `0700`, and every ancestor
root-owned without group/other write — the tool treats a config as a root
program because `PreUp`/`PostUp` hooks run as root.

**Upgrading with a live tunnel.** An interface created by the retired bash tool
carries the marker `wg-quick: <name>`. This tool recognises that marker for
`down` and `show`, so a tunnel left up by ≤rc2 can be taken down or inspected
normally after the upgrade. A second `up` of a config whose tunnel is already
live — under either marker — refuses with `<name> already exists as <iface>`
(exit 5) rather than building a second tunnel. A new tunnel is marked
`awg-quick: <name>`.

### 5.1 The Go tools, and where their artefacts come from

All three tools above are Go binaries; the contract and the stage plan are in
`GO-PORT.md`. Every mode that publishes userland (`--all`,
`--tools-only`) installs them under their shipped names — `awg-quick`,
`awg-setup`, `awg-config-gen` — into `$AWG_LOCAL_SBIN` (default
`/usr/local/sbin`) at `0755 root:wheel`; `--kernel-only` and `--build-only`
install no tool. The installer no longer writes the side-by-side
`-go` preview names this page used to document, and it does not delete copies an
earlier preview left behind: they are named in the run's output and are yours to
remove (`rm /usr/local/sbin/awg-*-go`) once you have checked them.

| Artefact | Installed as | Mode | Where it comes from |
|---|---|---|---|
| `awg-quick` | `$AWG_LOCAL_SBIN/awg-quick` | 0755 | `make go-build` → `$REPODIR/build/awg-quick`, or `$AWG_GO_BINARIES/awg-quick` |
| `awg-setup` | `$AWG_LOCAL_SBIN/awg-setup` | 0755 | as above |
| `awg-config-gen` | `$AWG_LOCAL_SBIN/awg-config-gen` | 0755 | as above |

```sh
# build the tools first — on the build host, where Go is
make go-build

# from the signed release archive (its MANIFEST.sha256 pins the three tools):
# the root install verifies each binary against its pinned row
doas sh install.sh --tools-only

# from a source checkout built with make go-build: no release pin exists yet,
# so a root install needs the explicit root-only escape hatch
doas sh install.sh --tools-only --allow-unpinned-tools

# or install a directory of prebuilt binaries
AWG_GO_BINARIES=/path/to/prebuilt doas sh install.sh --tools-only --allow-unpinned-tools

# or install somewhere you can write without root (lab host, container, $HOME/bin)
# (non-root --go-tools needs no manifest pin)
AWG_LOCAL_SBIN="$HOME/bin" sh install.sh --go-tools

# what landed
for t in awg-quick awg-setup awg-config-gen; do "$t" --help >/dev/null && echo "$t ok"; done
```

`AWG_GO_BINARIES` wins when it is set: the installer copies `awg-quick`,
`awg-setup` and `awg-config-gen` out of that directory. Without it the artefacts
come from `$REPODIR/build`. **The installer never runs a build** — the OpenBSD
target has no Go toolchain — so a tree whose `build/` is missing or partial
refuses with one sentence naming `make go-build`, before it changes anything.
Every artefact is then verified by running it with `--help` on the host that
will run it; a non-executable or non-running artefact is a fatal error. For a
**root install** the three binaries must also all be pinned in
`$REPODIR/MANIFEST.sha256` and hash-match those rows: a missing manifest, a
missing or partial pin, or a mismatch stops the run (install from the signed
release archive, or pass `--allow-unpinned-tools` only for a checkout you built
locally with `make go-build`). A non-root `--go-tools` install needs no pin.
The resolution and the checks cover all three before the first file is written,
so a set that cannot be resolved stops the run before the first write. The
three installs themselves are sequential: each tool is copied in turn, so a
write that fails on the second or the third stops the run with the earlier
tool already replaced.

**The Python reference tools live in the development repository, and are no longer
installed.** `sbin/awg-quick`, `sbin/awg-setup` and `tools/awg-config-gen` are the
reference the Go ports are measured against: the development repository's
`tests/parity/`, `tests/install`, `tests/awgctl`, `tests/vectors` and its goldens
all drive them (`GO-PORT.md` §9). This release tree carries the Go builds of the
three tools and not the reference, the installer copies no interpreter, and the
target installs no `python3` package.

`--go-tools` still works: it is a deprecated alias for the tool install above and
prints that it is deprecated. Like the preview mode it replaces it needs neither
root nor the install lock, because the only thing it writes is `$AWG_LOCAL_SBIN` —
no kernel, no `ifconfig`, no `/etc`, no install manifest, no file in the source
tree.

Where a Go tool and the Python oracle disagree, the difference is a defect: in
the development repository, run `sh tests/parity/run-parity.sh` and report the
case (the parity harness is not part of the exported public tree).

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

It prints one `[#]` line per step, describing the step rather than the command
line (secret values never appear), then
`[+] vpn up on awg0`, and returns to the prompt. Then:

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

This removes the routes and the interface, stops the route monitor, and restores
the `/etc/resolv.conf` backup `awg-quick` took. Remove `/etc/rc.local` autostart
if you added it in §7.4.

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

`install.sh` reads the tunnel `MTU` from the `[Interface]` section of the
configs in `/etc/amnezia/amneziawg/*.conf` and prints the MSS clamp derived
from the smallest of them — `max-mss = MTU - 40` for IPv4-only tunnels, or
`max-mss = MTU - 60` when an `Address` line carries an IPv6 address (dual-stack,
where the IPv6+TCP headers are 60 bytes) — leaving `/etc/pf.conf` alone. On a
host whose only config is a dual-stack 3.1-full tunnel generated at the default
`--path-mtu 1480` (tunnel MTU 1280) it prints:

```text
match on awg scrub (max-mss 1220)
```

A minimal full-tunnel fragment, to be **merged into your existing reviewed
policy**:

```text
set skip on lo
scrub in all

# Clamp TCP MSS to awg MTU (dual-stack 3.1-full at --path-mtu 1480:
# tunnel 1280 - 60 = 1220)
match on awg scrub (max-mss 1220)

block return log
pass in on egress proto udp to (egress) port 51820
pass in on egress proto tcp to (egress) port 22
pass out on egress inet from (awg:network) to any nat-to (egress)
```

- Keep your management access (`22` here) reachable, and keep the tunnel's UDP
  port open on the outside.
- The clamp is derived, not fixed. `awg-config-gen new --profile P --seed t
  --path-mtu N` gives these tunnel MTUs (recomputed from the tree with that
  command): at the default **`--path-mtu 1480`**, `minimal`/`legacy` 1400,
  `3.1-core` 1376, `3.1-full` 1280, `max` 1212; at **`--path-mtu 1280`**,
  `minimal`/`legacy` 1200, `3.1-core` 1176, `3.1-full` 1080, `max` 1012.
  IPv4-only clamps are MTU - 40 (1360, 1336, 1240, 1172; and 1160, 1136, 1040,
  972); a dual-stack tunnel uses MTU - 60 (1220 for `3.1-full` at `--path-mtu
  1480`, 1020 at `--path-mtu 1280`). With several configs the **smallest** MTU
  wins, because the rule matches every `awg` interface.
- `1380` is only the legacy 1420-MTU assumption. It is too high for every
  padded profile and leaves the PMTU problem in place, so do not copy it from
  an old guide: generate the tunnel config first, then derive the clamp.
- `--pf` inserts the derived rule (with its arithmetic in a comment) into
  `${PF_CONF_FILE:-/etc/pf.conf}` after `set skip`, backs the file up to
  `.awg.bak`, and rolls back if `pfctl -nf` rejects it. If no config with an
  MTU exists yet it writes nothing and says so — rerun once the config is in
  place. An existing awg `max-mss` rule is never duplicated.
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

On OpenBSD clients, `awg-quick` backs up `/etc/resolv.conf` to
`/etc/resolv.conf.awg-quick-backup.<iface>` and then hands the resolvers to
`resolvd(8)` with `route nameserver <iface> <ip…>`. `resolvd` owns the file and
rewrites it from the interfaces' proposals; the tool does not edit it directly.
`down` copies the backup back. It warns when `unwind(8)` runs (DNS will leak) or
`resolvd` does not (DNS unconfigured), and a failing `route nameserver` rolls the
run back.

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

**Do not put a `!awg-quick up` line in a `hostname.if` file.** `/etc/netstart`
creates the interface for every cloneable `hostname.if` before it runs that
file's commands. That interface carries no ownership marker, and `awg-quick`
never adopts an interface it did not create — it takes the lowest free `awgN`.
With `hostname.awg0` present, `!awg-quick up vpn` therefore brings the tunnel up
on **awg1**, not `awg0`, and your pf rules, `ifconfig awg0 down`, and anything
else naming `awg0` point at the wrong interface. If a `hostname.if` file for the
interface already exists, delete it or reduce it to plain `ifconfig` parameters,
then start the tunnel from `/etc/rc.local` as above — the boot trap is recorded
as [KI-27](KNOWN-ISSUES.md#ki-27).

Alternatively use `/etc/hostname.awg0` with the same parameters; both configure
the same interface through `ifconfig`, and `ifconfig awg0 down` then stops it.
Whichever you choose, it is a persistent change: remove the line (or the
hostname file) to stop starting the tunnel at boot.

## 8. Symptom → check

| Symptom | First check | Usual cause / action |
|---|---|---|
| `install.sh --check` exits 1 on a fresh host with `readlink: /usr/src/sys: No such file or directory` | the `kernel source` and `src trust` context (§2) | `/usr/src/sys` does not exist yet; expected before the first build — the installer fetches its own sources, so this is not a blocker |
| Preflight stops with `build user _awgbuild does not exist` | `id _awgbuild` | create it (§1.2); the installer refuses to compile as root without `--allow-root-build`. A custom account is chosen with `--build-user NAME` (must already exist, non-root); `AWG_BUILD_USER` is ignored |
| Root install stops with `root refuses to install unpinned Go binaries` | the `MANIFEST.sha256` rows for `build/awg-quick`, `build/awg-setup`, `build/awg-config-gen` | install from the signed release archive (it pins the three binaries), or for a source checkout built with `make go-build` pass the root-only `--allow-unpinned-tools` flag (§5.1) |
| `awg-quick: not found` or `Permission denied` | `ls -l /usr/local/sbin/awg-quick` | the tools were never installed, or `build/` was empty at install time — run `make go-build` in the checkout, then rerun the installer (§5.1) |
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

The three shipped tools are **not** members of the generation: no generation
copies `awg-quick`, `awg-setup` or `awg-config-gen`, and `--rollback` does not
touch them. A rollback taken after a tool upgrade therefore restores an older
kernel, `ifconfig`, header and `awgctl` over the newer tool set. If the tools
have to move back as well, reinstall the matching release's binaries, or use
`--uninstall` (§9.3), which removes each tool that was not present before the
install.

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

> KI-05 is fixed: the rollback banner now names what was restored (stock
> `GENERIC.MP` for generation 1, or the restored AWG.MP generation), so
> `uname -v`, `sha256 -C` and `install.sh --check` agree with the message.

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
recovery data — if the baseline is missing or does not match. Because that file
is what makes the host recoverable, `--all` and `--tools-only` refuse to start
on a host that carries a manifest without it: installing there would produce a
machine that can never be uninstalled. It then removes
the three tools — `awg-quick`, `awg-setup` and `awg-config-gen` — `awgctl.8`,
the `.awg-prev` generations and the install DB record, and restores `/obsd`
(or removes it if it was not there before the install). A tool that was already
present before the install is left in place, with a NOTICE that its recorded
content cannot be restored from a hash alone.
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
  derived MTU; a Go binary, so no interpreter is needed): [`AWG-CONFIG-GEN.md`](AWG-CONFIG-GEN.md).
- Field-evidence notes and their exact bounds are kept in the development
  repository (not shipped).
- The unpublished candidate's clean-install acceptance, which is **not** a
  `v0.4.0` result, is recorded in the development repository (not shipped).
- What was run and what was not: `TESTING.md` and
  [`RELEASE-NOTES-v0.4.0.md`](https://github.com/EgolOS/awg-openbsd/releases/tag/v0.4.0).
