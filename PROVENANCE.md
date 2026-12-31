# Provenance

Where the code in this tree comes from, sourced to files inside this tree. Each
fact names the evidence it rests on; nothing here is inferred beyond it.

**Two trees.** The project is developed in a private repository that also holds
the test suites, the frozen goldens, the parity harness and the Python reference
tools (`sbin/awg-quick`, `sbin/awg-setup`, `tools/awg-config-gen`). This tree is
the release subset: the driver, the installer, the three Go tools and their
documentation. A section below that names a file this tree does not carry — a
reference tool, a test, a golden — is history and licensing provenance: it says
where the code came from, not what is here. Measurements, run ids and commit ids
quoted anywhere in these documents were taken in the development repository.

1. **Fork lineage.** This tree descends from the `TrueBad0ur/awg-openbsd-kernel`
   fork. `README.md:133-135`, verbatim:

   > This repository is a maintained fork of
   > [TrueBad0ur/awg-openbsd-kernel](https://github.com/TrueBad0ur/awg-openbsd-kernel).
   > See [LICENSE](LICENSE) for licensing terms.

2. **Patch against the OpenBSD 8.0 `src/sys` base.** `awg-openbsd.patch` adds
   four driver files and modifies two files of the OpenBSD 8.0 `src/sys` tree.
   The authority for the table is the command
   `grep -n '^--- \|^+++ ' awg-openbsd.patch` run from the repository root;
   update the table whenever its output changes. Its current output gives:

   | header lines | file | kind |
   |---|---|---|
   | 1-2 | `sys/net/if_awg.h` | added (`--- /dev/null`) |
   | 179-180 | `sys/net/if_awg.c` | added (`--- /dev/null`) |
   | 4552-4553 | `sys/net/awg_noise.h` | added (`--- /dev/null`) |
   | 4771-4772 | `sys/net/awg_noise.c` | added (`--- /dev/null`) |
   | 6180-6181 | `sys/conf/files` | modified (`--- sys/conf/files.orig`) |
   | 6218-6219 | `sys/kern/kern_pledge.c` | modified |

   The two base-file hunks are small and structural: `sys/conf/files` gains the
   `awg` pseudo-device and its objects; `sys/kern/kern_pledge.c` gains the
   `#include <net/if_awg.h>` and the matching pledge handling.

3. **Driver origin.** The driver is a copy of OpenBSD's `net/if_wg.c`.
   `docs/MAINTENANCE.md:3`, verbatim:

   > The driver is a copy of `net/if_wg.c` with an obfuscation layer on top, so it

   (the sentence continues on line 4). The noise core says the same for itself,
   `src/awg_noise.c:21`, verbatim:

   > ` * AmneziaWG copy of wg_noise.c with configurable session timings,`

4. **AmneziaWG is the protocol implemented, not a code source.** `README.md:1`
   and `README.md:3`, verbatim:

   > # AmneziaWG for OpenBSD

   > Run an AmneziaWG VPN on **OpenBSD 8.0 amd64**. This project adds the native

   `README.md:4-6` continues that it adds the `awg(4)` driver alongside OpenBSD's
   WireGuard driver and supports legacy and AmneziaWG 3.1 profiles. AmneziaWG
   names the wire protocol this tree implements; the code it is built from is the
   OpenBSD driver of fact 3, not an AmneziaWG codebase.

## `sbin/awg-quick`

`sbin/awg-quick` lives in the private development repository as the Python parity
oracle — it is not part of the exported public tree — and is original work
written for this project and licensed ISC (the SPDX identifier in its header).
It was written from
[`docs/AWG-QUICK-SPEC.md`](docs/AWG-QUICK-SPEC.md) — the normative contract for
its behaviour — together with this project's own documentation; it is not a
port or a paraphrase of the tool it replaces, and no line of the retired bash
`awg-quick` is in it. That file was a GPL-2.0 derivative of `amneziawg-tools`'
`wg-quick` (`src/wg-quick/openbsd.bash`, upstream commit
`ee0f0a9aa34ff0a0da4b3433b9512781cfe02843`, tag `v3.1.20260812`) and shipped in
this tree up to v0.4.0; it is not in this tree any more, and neither is its
licence text.

The specification was written without access to the retired file: from the
project's documentation and from the requirements of the new tool, and
`docs/AWG-QUICK-SPEC.md` §13 records the owner's decisions where a document
left a question open. The work record is kept in the development repository
(not shipped in this tree). The implementation followed the specification.

That is measurable in one direction. Comparing both files line by line after
collapsing whitespace, and keeping only lines of 40 characters or more, the
replacement and the retired bash tool share **zero** lines. The test is a weak
one — two languages rarely coincide at that length — so it is recorded as
"nothing was pasted", not as proof of independent authorship. The stronger
evidence is the process: a written contract (§1-§12), the owner's decisions
(§13), and an implementation written without opening the file it replaces.

One deviation from that process is recorded here rather than left in a report
that does not ship. Early in the implementation a repo-wide `grep -rn … docs
tools` printed a handful of comment lines and one fixture path string from
two development test files, and the implementation notes say the DNS
backup-filename family "may have been influenced" by what was seen. The grep did not print the retired tool; the
zero-shared-lines measurement above still reproduces. But this section's
load-bearing claim is process, so the deviation is stated, not omitted.

The files copied from OpenBSD keep their own ISC notices. The modified OpenBSD
source this tree is built from is obtainable from `cdn.openbsd.org`
(`install.sh:19`), under the same release terms the installer already verifies
(`README.md:24`). The licence question raised in the release decision record
(§4.4, possible GPL derivation from a non-OpenBSD AmneziaWG codebase) is about
the driver, is recorded separately, and is not asserted here.
