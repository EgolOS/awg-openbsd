"""KI-01 regression: the SIOCSAWG error block in cmd_up() must not be
misleadingly indented under the preceding for-loop.

Native OpenBSD 8.0 clang fails awgctl.c with -Werror,-Wmisleading-indentation
at this block (native read-back 56-build.txt B3/B4 and 60-all.txt:186-195:
`awgctl.c:2780:3: error: misleading indentation; statement is not part of the
previous 'for'`, note at the `for (i = 0; i < c.c_n_addrs; i++)`), so the
published release cannot compile on its target OS. The repair is whitespace
only; this fixture keeps it that way.

Two gates, because compilers differ on the comment case:
  * the portable text-shape rule (always runs): the first statement after the
    for body — skipping blanks and comment lines — must not be indented deeper
    than the `for` keyword itself. This is exactly what the v0.4.0 block
    violated (if at two tabs, for at one).
  * the compiler probe (skipped where the local compiler does not enforce the
    warning): the live region, extracted by content markers and wrapped in
    typed stubs, compiled with -Wmisleading-indentation -Werror. gcc 16.2.1
    was verified locally to *miss* this exact block when a comment line sits
    between the body and the statement (native clang does not), so the text
    rule is the gate and the probe is the corroboration — never the reverse.
A known-bad shape is compiled first so the probe can only pass on a compiler
that actually enforces the warning; a silent skip cannot masquerade as green.
"""
import os
import re
import subprocess
import tempfile
import unittest
from pathlib import Path

ROOT = Path(__file__).resolve().parents[2]
AWGCTL_C = ROOT / "sbin" / "awgctl" / "awgctl.c"
CC = os.environ.get("CC", "cc")

# The exact defect shape: a single-statement for body, then a statement
# indented deeper than the `for` keyword (as the v0.4.0 SIOCSAWG block was).
BAD_SHAPE = (
    "int f(int n, int *a) {\n"
    "\tfor (int i = 0; i < n; i++)\n"
    "\t\ta[i] = 0;\n"
    "\n"
    "\t\tif (n) {\n"
    "\t\t\ta[0] = 1;\n"
    "\t\t}\n"
    "\treturn a[0];\n"
    "}\n"
)

# Declarations only; the probe is compiled -fsyntax-only, so the region's
# identifiers need types but no definitions.
STUB_HEADER = """\
#define EX_IOCTL 70
#define SIOCSAWG 0x80217301UL
struct cfg { int c_n_addrs; const char *c_addrs[4]; } c;
struct prev_s { int x; } prev;
struct d_s { char *awgd_interface; int awgd_size; char awgd_name[16]; } d;
int s, i;
const char *ifname;
void install_address(int, const char *, const char *, struct prev_s *);
void restore_state(int, struct prev_s *);
void secret_free(void *, int);
void state_free(struct prev_s *);
void err(int, const char *, ...);
int ioctl(int, unsigned long, void *);
int probe(void) {
"""
STUB_FOOTER = "\n\treturn 0;\n}\n"

FOR_LINE = "\tfor (i = 0; i < c.c_n_addrs; i++)"
IOCTL_LINE = "if (ioctl(s, SIOCSAWG, &d) == -1) {"


def extract_region(src_lines):
    """The for-loop through the closing brace of the SIOCSAWG if-block."""
    start = None
    for n, line in enumerate(src_lines):
        if line.rstrip() == FOR_LINE:
            start = n
            break
    if start is None:
        raise AssertionError("the c_n_addrs for-loop is gone; update the fixture")
    ioctl_at = None
    for n in range(start, len(src_lines)):
        if IOCTL_LINE in src_lines[n]:
            ioctl_at = n
            break
    if ioctl_at is None:
        raise AssertionError("the SIOCSAWG ioctl block is gone; update the fixture")
    for n in range(ioctl_at + 1, len(src_lines)):
        if src_lines[n].rstrip() in ("\t}", "\t\t}"):
            return src_lines[start:n + 1]
    raise AssertionError("unterminated SIOCSAWG block; update the fixture")


def _is_filler(line):
    s = line.strip()
    return (not s) or s.startswith("/*") or s.startswith("*") or s.startswith("*/")


def leading_tabs(line):
    return len(line) - len(line.lstrip("\t"))


def first_statement_after_body(region):
    """(line_no, indent) of the first non-blank non-comment statement after
    the single-statement body of the region's leading for-loop."""
    # region[0] is the for line; region[1] its guarded body.
    for n in range(2, len(region)):
        if not _is_filler(region[n]):
            return n, leading_tabs(region[n])
    raise AssertionError("no statement follows the for body in the region")


class AwgctlMisleadingIndentation(unittest.TestCase):

    def compile_probe(self, text):
        with tempfile.TemporaryDirectory() as d:
            p = Path(d) / "probe.c"
            p.write_text(text)
            return subprocess.run(
                [CC, "-Wmisleading-indentation", "-Werror", "-fsyntax-only", str(p)],
                capture_output=True, text=True)

    def require_enforcing_compiler(self):
        r = self.compile_probe(BAD_SHAPE)
        if r.returncode == 0:
            self.skipTest("%s does not enforce -Wmisleading-indentation; "
                          "native clang evidence covers the target" % CC)
        self.assertIn("misleading-indentation", r.stdout + r.stderr,
                      "the probe must fail on the bad shape for the right "
                      "reason (the warning), not a generic compile error")

    def test_extracted_region_keeps_its_semantics(self):
        """The extraction still covers the statements the fix must preserve."""
        region = "\n".join(extract_region(AWGCTL_C.read_text().splitlines()))
        for call in (FOR_LINE.strip(),
                     "install_address(s, ifname, c.c_addrs[i], &prev);",
                     IOCTL_LINE,
                     "restore_state(s, &prev);",
                     "secret_free(d.awgd_interface, d.awgd_size);",
                     "state_free(&prev);",
                     'err(EX_IOCTL, "%s: SIOCSAWG", d.awgd_name);'):
            self.assertIn(call, region)

    def test_siocsawg_block_is_not_indented_under_the_for(self):
        """KI-01 text gate: the statement after the for body must not sit
        deeper than the `for` keyword — the exact v0.4.0 defect."""
        region = extract_region(AWGCTL_C.read_text().splitlines())
        for_indent = leading_tabs(region[0])
        n, indent = first_statement_after_body(region)
        self.assertLessEqual(
            indent, for_indent,
            "KI-01: line %r is indented %d tab(s) > the for keyword (%d): it "
            "reads as part of the loop but is not — native clang fails the "
            "build here with -Werror,-Wmisleading-indentation"
            % (region[n].strip(), indent, for_indent))

    def test_bad_shape_fails_the_probe(self):
        """Negative control: the probe rejects the v0.4.0 defect shape."""
        self.require_enforcing_compiler()
        r = self.compile_probe(BAD_SHAPE)
        self.assertNotEqual(r.returncode, 0,
                            "the known-bad shape must not compile clean")

    def test_awgctl_siocsawg_block_compiles_clean(self):
        """Corroboration on an enforcing compiler (native clang does; gcc 16
        misses the comment-separated shape, hence the text gate above)."""
        self.require_enforcing_compiler()
        region = "\n".join(extract_region(AWGCTL_C.read_text().splitlines()))
        r = self.compile_probe(STUB_HEADER + region + STUB_FOOTER)
        self.assertEqual(r.returncode, 0,
                         "KI-01: the SIOCSAWG block is misleadingly indented "
                         "under the for-loop:\n%s" % (r.stdout + r.stderr))


if __name__ == "__main__":
    unittest.main()
