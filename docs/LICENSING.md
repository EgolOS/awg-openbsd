# Licensing

One licence covers every file this tree ships: the ISC licence.

The terms are the permission text in the top-level [`LICENSE`](../LICENSE),
which also carries the copyright lines the licence covers — the fork's own
lines first (two identities of the same maintainer — `Aigeus`, at the address
`LICENSE` gives, and the GitHub account `EgolOS` at its noreply address), then
the upstream contributors whose files this tree modifies (`Jason A. Donenfeld` and `Matt Dunwoodie`). Nothing in this
tree is licensed under a second licence, and no file is carved out of the ISC
terms.

## Files that carry their own notice

These name their licence in the file itself — the full ISC permission text, or
the SPDX identifier — so the notice travels with the file:

- `cmd/*` and `internal/*` Go sources (each carries `// SPDX-License-Identifier: ISC` in its header)
- `sbin/awgctl/awgctl.c`, `sbin/awgctl/awgctl.8`
- `src/awg_noise.c`, `src/awg_noise.h`
- `src/if_awg.c`, `src/if_awg.h`
- `src/kern_pledge.c`, `src/kern_pledge.c.orig` (the OpenBSD file this tree
  modifies; it keeps OpenBSD's own ISC notice and copyright lines)
- `awg-openbsd.patch` (the generated patch, which carries the notices of the
  files it produces)

## Files with no per-file header

Most of the tree carries no per-file header. For example, `install.sh` and the
POSIX shell gates under `tools/` open with a shebang and a description, not with
a licence header:

```
install.sh:1                    #!/bin/sh
tools/check-goldens.sh:1        #!/bin/sh
```

They are covered by the top-level `LICENSE`, like the rest of the tree that has
no header of its own. The Go sources carry `// SPDX-License-Identifier: ISC`.
No Python file ships in this tree: the three shipped tools are the Go binaries
under `cmd/`, and the Python parity oracle (`sbin/awg-quick`, `sbin/awg-setup`,
`tools/awg-config-gen`) lives only in the private development repository. It is
not installed and is not part of the exported public tree (`PROVENANCE.md`).

## The upstream-attribution rule

The kernel and `ifconfig(8)` work here descends from OpenBSD, and OpenBSD's
files are ISC. Where this tree copies or modifies an OpenBSD file, the file
keeps its original copyright line and notice: the licence is unchanged, and the
attribution stays with the code. `PROVENANCE.md` records, fact by fact, which
files the patch adds or modifies and what each fact rests on. This rule is about
attribution inside one licence — it is not a second licence and it does not
carve anything out of the ISC terms.

## The tunnel tool: what changed in v0.5.0

Until this release `sbin/awg-quick` was a GPL-2.0 derivative of
`amneziawg-tools`' `wg-quick` (`src/wg-quick/openbsd.bash`, upstream commit
`ee0f0a9aa34ff0a0da4b3433b9512781cfe02843`, tag `v3.1.20260812`), and the tree
shipped the GPL-2.0 text at `LICENSES/GPL-2.0.txt` to discharge that
obligation. In v0.5.0 the tool was rewritten: [`docs/AWG-QUICK-SPEC.md`](AWG-QUICK-SPEC.md)
is the source of truth for the rewrite — the specification was written without
reading the GPL file, and the implementation follows the specification — and the
replacement is original work under the ISC terms above. No GPL code ships in
this tree any more, so the GPL text no longer ships either: there is nothing
left for it to license. `PROVENANCE.md` records the same fact from the
provenance side.
