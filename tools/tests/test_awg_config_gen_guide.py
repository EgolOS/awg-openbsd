"""The generator guide's quick-start block, executed instead of re-typed.

`make check-tests` discovers this file. It deliberately does not restate the
commands it tests: it reads them out of `docs/AWG-CONFIG-GEN.md` between the
`awg-gen-example` markers and runs exactly the bytes a reader would paste, so
the documented path and the tested path cannot drift apart. A guide that stops
working, or is quietly rewritten into something that does not run, fails here.

Run on its own:

    python3 -B tools/tests/test_awg_config_gen_guide.py

Nothing in this file prints key material: comparisons are made on digests and
failure messages are scrubbed, because a test log is not a place for a private
key that happens to be deterministic under a fixed seed.
"""
import hashlib
import json
import os
from pathlib import Path
import subprocess
import tempfile
import unittest

ROOT = Path(__file__).resolve().parents[2]
GUIDE = ROOT / "docs" / "AWG-CONFIG-GEN.md"

MARK_BEGIN = "<!-- awg-gen-example:quick-start -->"
MARK_END = "<!-- /awg-gen-example:quick-start -->"

SECRET_KEYS = ("PrivateKey", "PresharedKey", "HeaderProtectionKey")


def marked_block(path=GUIDE, begin=MARK_BEGIN, end=MARK_END):
    """The lines inside the marked ```sh fence, exactly as the page prints them."""
    lines = path.read_text().splitlines()
    try:
        first = lines.index(begin)
        last = lines.index(end, first + 1)
    except ValueError:
        raise AssertionError("%s lost its %s / %s markers" % (path.name, begin, end))
    body = lines[first + 1:last]
    if not body or not body[0].startswith("```sh"):
        raise AssertionError("the marked block in %s is not a ```sh fence" % path.name)
    if body[-1].strip() != "```":
        raise AssertionError("the marked block in %s is not closed" % path.name)
    return body[1:-1]


def shell_commands(body):
    """The block as whole commands: comments and blanks dropped, `\\' joined."""
    commands, buf = [], []
    for line in body:
        stripped = line.strip()
        if not buf and (not stripped or stripped.startswith("#")):
            continue
        buf.append(line)
        if stripped.endswith("\\"):
            continue
        commands.append("\n".join(buf))
        buf = []
    if buf:
        commands.append("\n".join(buf))
    return commands


def run_shell(command, home):
    """Run one extracted command from the repo root, as an ordinary user."""
    env = dict(os.environ)
    env["HOME"] = str(home)
    env.pop("AWG_UPDATE_GOLDEN", None)
    return subprocess.run(["/bin/sh", "-c", command], cwd=str(ROOT), env=env,
                          capture_output=True, text=True, timeout=180)


def secret_values(path):
    """The secret values one config file carries, for absence checks only.

    Anything shorter than a real key, or obviously a marker, is dropped: this
    list is fed into `X in output' assertions and a trivially-short value would
    make them fire for the wrong reason.
    """
    if not path.is_file():
        return []
    found = []
    for line in path.read_text().splitlines():
        name = line.split("=", 1)[0].strip()
        if name in SECRET_KEYS and "=" in line:
            value = line.split("=", 1)[1].strip()
            if len(value) >= 16 and "PLACEHOLDER" not in value:
                found.append(value)
    return found


def all_secrets(outdir):
    secrets = []
    if Path(outdir).is_dir():
        for path in sorted(Path(outdir).iterdir()):
            if path.suffix == ".conf":
                secrets.extend(secret_values(path))
    return secrets


def scrub(text, outdir):
    """Blank every secret before a message can reach a test log."""
    for secret in all_secrets(outdir):
        text = text.replace(secret, "<secret>")
    return text


def digest(text):
    return hashlib.sha256(text.encode()).hexdigest()


class QuickStartBlock(unittest.TestCase):
    """The four marked commands, run the way a reader runs them."""

    @classmethod
    def setUpClass(cls):
        cls.body = marked_block()
        cls.commands = shell_commands(cls.body)

    def setUp(self):
        tmp = tempfile.TemporaryDirectory(prefix="awg-guide-")
        self.addCleanup(tmp.cleanup)
        self.home = Path(tmp.name)
        self.out = self.home / "awg"

    def run_command(self, index):
        proc = run_shell(self.commands[index], self.home)
        self.assertEqual(
            proc.returncode, 0,
            "guide command %d (%s) failed: %s"
            % (index + 1, self.commands[index].splitlines()[0],
               scrub(proc.stderr[-2000:], self.out)))
        return proc

    def test_the_guide_marks_four_generator_commands(self):
        self.assertEqual(len(self.commands), 4,
                         "the marked block is %d commands, not 4:\n%s"
                         % (len(self.commands), "\n".join(self.commands)))
        for command in self.commands:
            self.assertTrue(command.startswith("tools/awg-config-gen"),
                            "unexpected command shape: %r" % command)
        joined = "\n".join(self.commands)
        self.assertNotIn("/root/", joined,
                         "the normal-user example still writes to a root-only path")
        self.assertIn('"$HOME/awg"', joined,
                      "the example no longer writes into an unprivileged directory")

    def test_the_block_runs_verbatim_as_one_paste(self):
        """All four commands, in one shell, exactly as copied off the page."""
        proc = run_shell("\n".join(self.commands), self.home)
        self.assertEqual(proc.returncode, 0,
                         "the marked block failed as a paste: %s"
                         % scrub(proc.stderr[-2000:], self.out))
        for name in ("awg0.server.conf", "awg0.server-commands.sh", "awg0.pf.conf",
                     "awg0.phone.conf", "awg0.laptop.conf", "awg0.manifest.json"):
            self.assertTrue((self.out / name).is_file(), "%s was not written" % name)

    def test_new_then_peer_then_both_manifest_checks(self):
        for index in range(len(self.commands)):
            self.run_command(index)

    def test_first_peer_and_server_key_survive_the_second_peer(self):
        """`peer' appends; it may not re-key what it did not create."""
        self.run_command(0)                       # new
        phone_before = digest((self.out / "awg0.phone.conf").read_text())
        server_key_before = digest(secret_values(self.out / "awg0.server.conf")[0])
        manifest_before = json.loads((self.out / "awg0.manifest.json").read_text())
        peer0_before = manifest_before["peers"][0]
        self.assertTrue(secret_values(self.out / "awg0.phone.conf"),
                        "the first client file carried no private key to preserve")

        self.run_command(1)                       # peer

        self.assertEqual(digest((self.out / "awg0.phone.conf").read_text()),
                         phone_before,
                         "`peer' rewrote the first client file: its bytes changed")
        self.assertEqual(digest(secret_values(self.out / "awg0.server.conf")[0]),
                         server_key_before,
                         "`peer' changed the server private key")
        manifest = json.loads((self.out / "awg0.manifest.json").read_text())
        self.assertEqual(len(manifest["peers"]), 2, "the second peer was not recorded")
        peer0 = manifest["peers"][0]
        self.assertEqual(peer0["public_key"], peer0_before["public_key"],
                         "the first peer's public key changed under `peer'")
        self.assertEqual(peer0["address"], peer0_before["address"],
                         "the first peer's address changed under `peer'")
        self.assertNotEqual(manifest["peers"][1]["address"], peer0["address"],
                            "the second peer took an address already in use")

    def test_no_secret_reaches_stdout_or_stderr(self):
        for index in range(len(self.commands)):
            proc = self.run_command(index)
            secrets = all_secrets(self.out)
            self.assertTrue(secrets, "no key material to check against")
            for secret in secrets:
                self.assertFalse(secret in proc.stdout,
                                 "a key reached stdout in guide command %d" % (index + 1))
                self.assertFalse(secret in proc.stderr,
                                 "a key reached stderr in guide command %d" % (index + 1))
            body = (self.out / "awg0.manifest.json").read_text()
            for secret in secrets:
                self.assertFalse(secret in body, "a key reached the manifest")

    def test_output_directory_is_private(self):
        self.run_command(0)
        self.assertEqual(self.out.stat().st_mode & 0o777, 0o700,
                         "the output directory is group-readable")
        for path in sorted(self.out.iterdir()):
            mode = path.stat().st_mode & 0o777
            expected = 0o700 if path.name.endswith(".sh") else 0o600
            self.assertEqual(mode, expected, "%s is %o" % (path.name, mode))

    def test_the_guide_says_what_a_slash30_actually_does(self):
        """The prose promise behind the `/24, not a /30' bullet."""
        home = self.home / "narrow"
        home.mkdir()
        narrow = self.commands[0].replace("10.8.0.0/24", "10.8.0.0/30")
        proc = run_shell(narrow, home)
        self.assertEqual(proc.returncode, 0,
                         "step 1 on a /30 should still work: %s"
                         % scrub(proc.stderr[-2000:], home / "awg"))
        proc = run_shell(self.commands[1], home)
        self.assertNotEqual(proc.returncode, 0,
                            "a /30 accepted a second peer; the guide is wrong")
        self.assertIn("no free address left in the IPv4 tunnel subnet", proc.stderr)


if __name__ == "__main__":
    unittest.main(verbosity=2)
