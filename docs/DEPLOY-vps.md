# Deploying on a VPS (openbsd.amsterdam)

Target used for the numbers in this document: 1 vCPU / 1 GB RAM / 50 GB disk,
OpenBSD 8.0-release with errata, GENERIC.MP, serial console through `vmctl(8)`.

Treat provider capacity and driver overhead as unmeasured until a reproducible
benchmark is run. The current lab is 2 vCPU / 1 GB per VM, not this target profile.

**Deployment gate:** the installer's AWG-014/AWG-029 fixes are in this tree
(`SECURITY-AUDIT.md`), but passing checks is not production approval. Do not
replace a remote production kernel without independent console/rescue access, a
verified backup pair and the rehearsals listed in `RUNBOOK-sysupgrade.md`; see
that runbook for stop conditions.

**Installer walkthrough:** this page covers only what is specific to a VPS.
Dependencies, the pinned checkout, preflight, the install modes, the first
tunnel, the full-tunnel firewall/DNS work and recovery are in
[`INSTALL.md`](INSTALL.md). Read that first; older guides for the `v0.4.0` tag
(where `--all` stops in the `awgctl` build, KI-01/KI-02) are out of date for
this tag.

## 0. Before you start

- A local build is much faster than building on a 1 vCPU VPS. If you can,
  build once per release on a faster machine and copy `/bsd` over (see
  `RUNBOOK-sysupgrade.md`), or accept a 35–50 minute build on the VPS.
- 120 MB of free space in `/usr` is not enough. The installer's own figures are
  about 1 GB for the kernel objects plus ~677 MB for the KARL relink set, with
  the previous relink set kept until the next generation commits: budget roughly
  2.2 GB under `/usr`, and the same order on the object filesystem. Either grow
  the disk or build in a home directory such as `/home/build`.

## 1. First boot

```
vmctl console <vm>          # from the host, or the provider's console link
```

Log in as `root` (or the provider account), then:

```sh
# a normal user with doas beats root ssh (root ssh needs a password here)
user=alice                  # replace with the account name you want
useradd -m -G wheel "$user"
passwd "$user"

# key-based ssh only
mkdir -p "/home/$user/.ssh" && chmod 700 "/home/$user/.ssh"
echo '<your public key>' > "/home/$user/.ssh/authorized_keys"
chown -R "$user:$user" "/home/$user/.ssh"
chmod 600 "/home/$user/.ssh/authorized_keys"

echo 'permit persist :wheel' > /etc/doas.conf
chmod 600 /etc/doas.conf

# sshd: no root, keys only
sed -i '' 's/^#PermitRootLogin.*/PermitRootLogin no/' /etc/ssh/sshd_config
sed -i '' 's/^#PasswordAuthentication.*/PasswordAuthentication no/' /etc/ssh/sshd_config
rcctl restart sshd
```

Check that you can log in as the new user **before** closing the console.

## 2. Keep the stock kernel

`sysupgrade` will overwrite `/bsd`, so keep a copy of what the provider shipped
before the first install. Use the block in [`INSTALL.md`](INSTALL.md) §1.3: it
creates `/root/kernels` at `0700`, refuses to overwrite existing copies, and
saves `/bsd`, `/sbin/ifconfig` and `/var/db/kernel.SHA256` together with the
kernel hash.

To read a kernel hash use `sha256 -q /bsd`; to verify the **on-disk** kernel
against the kernel database use `sha256 -C /var/db/kernel.SHA256 /bsd`. That
does not prove which kernel the bootloader loaded — `uname -v` reports the
running kernel and is a separate check.

## 3. Build and install

Follow [`INSTALL.md`](INSTALL.md) §1.4 for the pinned `v0.6.4` checkout, then
§2–§4: create the `_awgbuild` account, run `doas sh install.sh --check`, then
`--tools-only` followed by `--kernel-only`, and reboot. `git` is the only package
you install by hand. Older pins had their own behaviour and are kept here as
context: at `v0.4.0` the installer also ran `pkg_add bash` and printed
`Packages OK` even when that failed, and at `v0.5.0` the same step fetched
`python%3` for the Python `awg-quick`. From this tree forward the installer
installs **no package at all** — the tools it publishes are Go binaries and need
no interpreter — so there is no `System packages` step to watch, and a host that
never had `bash` or `python3` works unchanged. You still need `git` to get the
tree, and the kernel sources are fetched and verified by the installer itself.

The two-mode subset is the documented route at older pins because the `awgctl`
build is a known dead end there. What this release's pins measured end to end —
and what they did not — is stated in [`INSTALL.md`](INSTALL.md) §0.1; do not
carry an older page's verdict onto this tree. A disposable VPS is still a VPS:
keep the provider console open across the reboot.

From this tree forward the tools are Go binaries. `--tools-only` and `--all`
install `awg-quick`, `awg-setup` and `awg-config-gen` from `build/`, which
`make go-build` produces on the build host; the VPS itself needs no Go toolchain
and no `python3` package for them, and a run that finds `build/` empty refuses
before it changes anything. `install.sh --go-tools` is now only a deprecated alias
for that same install — like the preview it replaces, it touches no kernel, no
`ifconfig`, no `/etc` and no install manifest, so it stays safe to run on a VPS you
are still installing. At the published `v0.4.0`/`v0.5.0` pins above the Python
tools are still the installed ones.

## 4. Firmware / panic behaviour

```sh
# a panic should reboot, not drop to the debugger nobody is watching
printf 'ddb.panic=0\n' | doas tee -a /etc/sysctl.conf
doas sysctl ddb.panic=0
```

Keep the console reachable: with `ddb.panic=1` a panic leaves the machine in
`ddb`, which looks exactly like a dead VPS from the outside.

## 5. Firewall

`install.sh` prints the MSS rule derived from the tunnel `MTU` it reads out of
`/etc/amnezia/amneziawg/*.conf` (`max-mss = MTU - 40` for IPv4-only; `MTU - 60`
when an `Address` line carries IPv6, smallest MTU when there are several) and
leaves `/etc/pf.conf` alone. A minimal policy fragment for a VPN endpoint (merge
into the existing reviewed policy; do not overwrite administrator rules or
management access) — here for a dual-stack 3.1-full tunnel with MTU 1280:

```
set skip on lo
scrub in all

# Clamp TCP MSS to awg MTU (1280 - 60 = 1220)
match on awg scrub (max-mss 1220)

# DNS: pass the resolver the client was given through the tunnel. Under
# `quick', keep this rule ABOVE every per-peer `block ... quick' for the
# same interface; otherwise the block wins and DNS dies while ping works.
# Substitute the resolver address from the client's `DNS =` line.
pass in quick on awg inet proto { tcp udp } from (awg:network) to 10.8.0.1 port 53

block return log
pass in on egress proto udp to (egress) port 51820
pass in on egress proto tcp to (egress) port 22
pass out on egress inet from (awg:network) to any nat-to (egress)
```

```sh
doas pfctl -nf /etc/pf.conf && doas pfctl -f /etc/pf.conf
doas rcctl enable pf
```

Adjust the port to what the tunnel uses and keep `22` reachable; if you move
ssh to another port, change both the rule and `sshd_config` in one session over
the console, not over ssh. `1380` is only the legacy 1420-MTU assumption and is
too high for a padded 3.1 profile — derive the clamp from the generated
config's MTU (1200 → 1160, 1080 → 1040, 1012 → 972). The resolver pass and its
ordering rule, and the MTU caveat for 3.1 profiles, are in
[`INSTALL.md`](INSTALL.md) §7.2–§7.3. If the server also adds per-peer
`block ... quick` rules for the tunnel subnet, every resolver `pass ... port 53`
rule must appear **above** those blocks for the same interface: `quick` ends
the search at the first match, so a block placed first drops every DNS query
even though the handshake and ping succeed.

## 6. Tunnel

The first-tunnel walkthrough, including key generation, the split-tunnel
variant and the client file rules (never add `Version` to a client config), is
[`INSTALL.md`](INSTALL.md) §6. On the server the config goes in
`/etc/amnezia/amneziawg/<name>.conf` with mode `0600` and directory `0700`, and
`awg-quick` lives in `/usr/local/sbin`.

Enable at boot only after the manual test works, by editing the file as root
(`doas vi /etc/rc.local`) and adding this line before any `exit 0`:

```text
awg-quick up vpn
```

(or a small rc.d script). This page does not add it for you; it is a persistent
change, so remove the line to stop starting the tunnel at boot.

## 7. Client side

Use the client half of a pair generated on the server; the obfuscation values
for S1–S4, H1–H4 and HeaderProtectionKey must match the receiver, and the
handshake trailer acceptance must accommodate the sender. Junk and I1–I5 are
sender-local, not matching keys. See the source-qualified matrix in
`ENGINEERING-REPORT.md`. The generator writes a new 0600 pair file by default,
with explicit `--stdout` for deliberate plaintext export
([`INSTALL.md`](INSTALL.md) §6, [`AWG-CONFIG-GEN.md`](AWG-CONFIG-GEN.md)).

## 8. What to watch

| Symptom | Usual cause |
|---|---|
| `ping` works, large transfers stall | MSS clamping missing (`match on awg scrub`) |
| handshake never completes | parameters differ between the ends, or the UDP port is blocked |
| works for a while, then drops every packet | timing values set so `RejectAfterTime` is too small — the driver now rejects those |
| `ifconfig: SIOCSAWG: Invalid argument` on one `S` value | header protection needs all four `S` values in one command |
| machine disappears after a config change | old kernel without the bounds: reinstall from a current tree |

The full symptom-to-check table, including DNS-only failures and installer
preflight failures, is [`INSTALL.md`](INSTALL.md) §8.

## 9. Backup and rollback

- Before the first install keep the stock pair (`/bsd`, `/sbin/ifconfig`,
  `/var/db/kernel.SHA256`) in `/root/kernels` as [`INSTALL.md`](INSTALL.md) §1.3
  shows. Those copies are for checking what you have, not for hand-copying a
  single binary back — the kernel and `ifconfig` are a pair.
- Keep `/etc/amnezia/amneziawg/*.conf` in your password manager or an
  encrypted store, not in git.
- `doas sh install.sh --rollback && doas reboot` returns to the **previous
  generation**; the reboot runs only when the restore exited 0. After
  `--tools-only` then `--kernel-only` that means the stock kernel with the
  patched `ifconfig` — the machine boots but has no `awg(4)` device. It is not
  the stock baseline.
- For the stock baseline run `doas sh install.sh --uninstall && doas reboot`
  (again, the reboot is gated on a zero exit), then verify both
  `/var/db/kernel.SHA256` and `uname -v`
  ([`INSTALL.md`](INSTALL.md) §9).
- On a VPS that does not boot, use the provider console and boot
  `/bsd.awg-prev.<generation>` (recorded in
  `/var/db/awg-install/manifest`), then run `--rollback`. `/obsd` is the
  bootloader's fallback kernel, not a ramdisk; the ramdisk for a rescue boot is
  `/bsd.rd` from the release media.
