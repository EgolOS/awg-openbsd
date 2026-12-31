# Maintenance

The driver is a copy of `net/if_wg.c` with an obfuscation layer on top, so it
has to be re-synced whenever OpenBSD changes that file. In practice that means
the two release windows (May and November) plus any errata that touches `wg(4)`.

**Current baseline: OpenBSD 8.0**, recorded as the file digests in
`tools/upstream/8.0.sha256` (see `docs/UPSTREAM-TRACKING.md` for the full
record). Release tags mark published points; the tree may be ahead of the newest
tag, so the manifest — not the tag — is what says which upstream tree the driver
was compared against. The tags that exist, their commits and their archive
digests are in [`RELEASE-PINS.md`](RELEASE-PINS.md); that table, not this page,
is the authority.

**Tooling scope.** The exported public tree carries the driver, installer,
patch generator, the three Go tools, their curated Go tests, and the public
`Makefile` and CI workflow supplied by the export overrides. In the public
tree `make check` runs `check-go` (`go-fmt`, `go-vet` = `go vet` + `go build`,
`go-test`; fails closed when Go is missing), `check-syntax` (`sh -n` on
`install.sh`, `generate-patch.sh`, `tools/gen-config.sh`,
`tools/verify-release.sh`, `tools/verify-release-archive.sh`), `check-patch`
(`sh generate-patch.sh --check`), `check-manifest` (`sha256sum -c` or
`sha256 -C MANIFEST.sha256`) and `check-manifest-coverage` (the manifest covers
exactly the tracked regular source files, excluding `MANIFEST.sha256` and the
`src/net` symlink). Public CI runs `make go-build`, then `make check`, then
`sh generate-patch.sh --check`.

Development-repository only: `build/awg-dev` (`scan`, `sync-check`,
`upstream-diff`, `export`), `make update-manifest`, `make check-citations`,
the publish scan (`tools/publish-scan.py` / `build/awg-dev scan`), the
matrix/oracle/golden suites and the lab. `make check-manifest` exists in both
trees; `make update-manifest` does not ship publicly. The public tree's gates
are exactly what its `make check` and public CI run.

## 1. Get the new tree and report the delta

In the development repository (the `awg-dev` tool is not in the public tree):

```sh
cd /tmp
curl -O https://cdn.openbsd.org/pub/OpenBSD/8.1/sys.tar.gz
curl -O https://cdn.openbsd.org/pub/OpenBSD/8.1/SHA256.sig
signify -C -p /etc/signify/openbsd-81-base.pub -x SHA256.sig   # verify first
mkdir -p sys81 && tar xzf sys.tar.gz -C sys81

cd /path/to/awg-openbsd
build/awg-dev sync-check --base /tmp/sys80/sys/net/if_wg.c \
                            --new  /tmp/sys81/sys/net/if_wg.c
```

`awg-dev sync-check` (the Go port of the former `sync-check.py`) exits non-zero
when anything needs action — a conflicting function, or one added or removed
upstream — so it can gate a release script.
`awg-dev upstream-diff --tree <sys>` answers the other question: how far the
driver as a whole diverges from the recorded baseline (identical / modified /
AWG-only per function).

The report sorts upstream changes into three piles:

| Mark | Meaning | What to do |
|---|---|---|
| `+` / `-` | function added or removed upstream | copy it in, check the callers |
| `=` | upstream changed a function we never touched | take the upstream body verbatim |
| `!` | we changed that function too | merge by hand — this is the only real work |

Exit status is 1 when there is at least one `!`, or when a function was added
or removed upstream. Run with `--verbose` to get the hunks for the `!` rows.

## 2. The functions we own

Anything in this list needs a human look when it shows up as `!`:

- `awg_ioctl_check` — configuration bounds (S1–S4, Jc, Jmax, timings)
- `awg_send_buf` — cluster allocation and size guards
- `awg_send_hs`, `awg_send_junk`, `awg_send_ispecs` — padding, junk, I1–I5
- `awg_peer_update_udp_window` — padding window clamp
- `awg_ispec_parse`, `awg_classify` — 3.1 parsing and packet classification
- `awg_encap`, `awg_decap`, `awg_input`, `awg_output` — carry the obfuscation

Everything else should be a straight copy.

## 3. Verify before you publish

```sh
doas ./install.sh --all        # must stay -Werror clean
doas reboot
uname -v                       # new ident
```

Then the negative tests from `docs/TESTING.md` — in particular
`ifconfig awg0 awgs1 65535` must return `EINVAL`. If a merge accidentally drops
the bounds, that command panics the machine and the test matrix is what catches
it.

Finally a real tunnel: `awg-quick up`, handshake, `ping 3/3`, both legacy and
3.1 with `HeaderProtectionKey`.

## 4. Releasing

A tag marks a tree that was built and tested as a unit. The order matters,
because the archive is built from the tagged tree and therefore cannot record
its own digest:

1. **Green tree.** In the development repository run
   `make -s update-manifest`, `make -s check`, `make -s check-citations` and
   `build/awg-dev scan`; in the exported public tree run
   `make go-build && make check` and `sh generate-patch.sh --check` (the
   public CI runs the same).
2. **Say what it is.** A `CHANGELOG.md` entry, `docs/RELEASE-NOTES-<tag>.md`, and
   the README/INSTALL pins. Measure the numbers you write: the manifest row count
   (`grep -c '' MANIFEST.sha256`), the parity case count, the golden case count.
   Any example address in prose must be from a documentation range; the
   development-repository publish scan (`tools/publish-scan.py` /
   `build/awg-dev scan`) is what refuses the tree — the public tree does not
   carry it.
3. **Tag and push.** `git tag -a <tag> -m "<one line>"` at the release commit;
   `git push origin main` then `git push origin <tag>`.
4. **Build the archive from the tag.** `make go-build` (the default target is
   openbsd/amd64) and, in the development repository,
   `tools/create-release-archive.sh <out.tgz> <version> <sha> .` — it refuses a
   staged tool that is not an OpenBSD ELF. Record the digest.
5. **Pin after the tag.** Add the `RELEASE-PINS.md` row and the notes'
   "Acceptance pins" section in the commit *after* the tag, and say so: the row
   cannot be inside the archive it describes.
6. **Publish.** `gh release create <tag> <out.tgz> --title … --notes-file
   docs/RELEASE-NOTES-<tag>.md`, then download the asset once and compare its
   `sha256` with the pinned digest.

Pushing, publication and deployment are separate authorised actions. A tag that
exists is not a claim that the tree was installed end to end on a fresh host —
say what was measured, in the notes, and leave the rest as *not run*.

## AmneziaWG protocol updates

When AmneziaWG itself changes (a new obfuscation parameter, a new
`HeaderProtectionKey` scheme), the reference implementations are:

- `amnezia-vpn/amneziawg-linux-kernel-module` — the kernel semantics,
- `amnezia-vpn/amneziawg-go` — the userspace reference,

and the wire behaviour is validated by a tunnel between `awg(4)` and
`amneziawg-go` (see `docs/TESTING.md`). Never adopt a parameter without a
matching client that can talk to it; the driver silently drops what it cannot
classify, which reads as "the tunnel does not work" and costs hours.

## If this repository goes quiet

The patches are upstreamed as they are written; if they land in
`TrueBad0ur/awg-openbsd-kernel`, that tree is the better one to follow. The
build is also reproducible from the stock release: `src/if_awg.c` plus the
`conf/files` change is the whole kernel side, so nothing here is a dead end.
