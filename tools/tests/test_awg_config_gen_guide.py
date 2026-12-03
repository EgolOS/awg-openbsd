"""The generator guide's quick-start block, run instead of re-typed.

`make check-tests` discovers this file. It deliberately does not restate the
commands it tests: it reads them out of `docs/AWG-CONFIG-GEN.md` between the
`awg-gen-example` markers, so the documented path and the tested path cannot
drift apart. A guide that stops working, or is quietly rewritten into something
that does not run, fails here.

The page is data, never a script. Each marked command is tokenised and checked
against the grammar below before anything runs: exactly `new`, `peer`, `check`,
`check`, in that order, only the flags the page prints, only literal values and
`"$HOME/..."` paths. All four are accepted in `setUpClass`, so no test method
can execute bytes that the grammar would refuse. A command that passes is
handed to the repository generator as an argv list through `sys.executable`
with a small allowlisted environment — no shell, no `sh -c`, no `eval`, and
none of the caller's credentials, proxies or agent sockets. `SPAWN_LOG` records
every child this file actually invoked, which is how the refusal tests prove
that a rejected command spawned nothing.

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
import re
import shlex
import subprocess
import sys
import tempfile
import unittest

ROOT = Path(__file__).resolve().parents[2]
GUIDE = ROOT / "docs" / "AWG-CONFIG-GEN.md"
PROGRAM = "tools/awg-config-gen"
GENERATOR = (ROOT / PROGRAM).resolve()

MARK_BEGIN = "<!-- awg-gen-example:quick-start -->"
MARK_END = "<!-- /awg-gen-example:quick-start -->"

SECRET_KEYS = ("PrivateKey", "PresharedKey", "HeaderProtectionKey")

# --- the documented grammar -------------------------------------------------
#
# The quick start is four generator commands and nothing else. A flag belongs
# here only if the page prints it: widening this table is an edit to the
# grammar, reviewed with the page, not something a test run discovers.
# `literal' is a plain word (a name, an address, a CIDR, a port); `home' is a
# path under the scratch `$HOME' and nothing else.
SUBCOMMANDS = {
    "new": {"--profile": "literal", "--name": "literal",
            "--peer-name": "literal", "--subnet": "literal",
            "--dns": "literal", "--endpoint": "literal",
            "--port": "literal", "--output": "home"},
    "peer": {"--manifest": "home", "--peer-name": "literal"},
    "check": {"--manifest": "home"},
}
EXPECTED_SEQUENCE = ("new", "peer", "check", "check")
POSITIONALS = {"new": 0, "peer": 0, "check": 1}

# A literal value is an ordinary word: no leading `-` (so a value can never
# masquerade as a flag), no leading `/` or `.` (so it is never a path), and no
# character a shell, a glob or a variable would give a second meaning to.
LITERAL_VALUE = re.compile(r"\A[A-Za-z0-9][A-Za-z0-9_.:/-]*\Z")
# A path the page may name: `$HOME' and plain segments below it, nothing else.
HOME_VALUE = re.compile(r"\A\$HOME/[A-Za-z0-9_.-]+(?:/[A-Za-z0-9_.-]+)*\Z")

# The complete environment a child is given. Anything the caller exported —
# credentials, proxies, an SSH agent, AWG_UPDATE_GOLDEN — is simply not here.
EXPECTED_ENV_KEYS = ("HOME", "LANG", "LC_ALL", "PATH", "PYTHONIOENCODING", "TMPDIR")

# Every child this file handed to subprocess.run, as {"argv": [...], "env": {...}}.
# A refusal must leave it untouched: that is the proof nothing was invoked.
SPAWN_LOG = []


class DocumentedCommandError(AssertionError):
    """A marked-block line is not one of the commands the page documents."""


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


def documented_commands(body):
    """The block as whole commands: comments and blanks dropped, `\\' joined."""
    commands, buf = [], []
    for line in body:
        stripped = line.strip()
        if not buf and (not stripped or stripped.startswith("#")):
            continue
        if stripped.endswith("\\"):
            buf.append(stripped[:-1].rstrip())
            continue
        buf.append(stripped)
        commands.append(" ".join(buf))
        buf = []
    if buf:
        commands.append(" ".join(buf))
    return commands


def check_value(kind, value, label):
    """One argument, still exactly as the page wrote it, against its kind."""
    if ".." in value.split("/"):
        raise DocumentedCommandError("%s: %r walks outside its own path" % (label, value))
    rx = HOME_VALUE if kind == "home" else LITERAL_VALUE
    if not rx.match(value):
        raise DocumentedCommandError(
            "%s: %r is not a documented %s argument" % (label, value, kind))


def parse_documented_command(text, position):
    """One marked-block command -> (subcommand, [(flag, kind, value), ...]).

    `flag' is None for the single positional `check' takes. Values are the
    page's own text; `$HOME' is bound later, by `argv_for', to the scratch home
    this run owns. Nothing here executes anything.
    """
    label = "guide command %d" % (position + 1)
    if "\n" in text:
        raise DocumentedCommandError("%s is not one command line: %r" % (label, text))
    try:
        tokens = shlex.split(text, posix=True)
    except ValueError as exc:
        raise DocumentedCommandError("%s is not a well-formed command line: %s" % (label, exc))
    if not tokens or tokens[0] != PROGRAM:
        raise DocumentedCommandError("%s does not start with %s: %r" % (label, PROGRAM, text))
    if len(tokens) < 2 or tokens[1] not in SUBCOMMANDS:
        raise DocumentedCommandError("%s is not a documented subcommand: %r"
                                     % (label, tokens[1:2]))
    sub = tokens[1]
    if EXPECTED_SEQUENCE[position] != sub:
        raise DocumentedCommandError("%s is `%s'; the page has `%s' there"
                                     % (label, sub, EXPECTED_SEQUENCE[position]))
    flags = SUBCOMMANDS[sub]
    args, positional = [], POSITIONALS[sub]
    rest = list(tokens[2:])
    while rest:
        token = rest.pop(0)
        if token.startswith("-"):
            kind = flags.get(token)
            if kind is None:
                raise DocumentedCommandError(
                    "%s uses a flag the page does not print: %s" % (label, token))
            if not rest:
                raise DocumentedCommandError("%s ends with %s and no value" % (label, token))
            value = rest.pop(0)
            check_value(kind, value, "%s %s" % (label, token))
            args.append((token, kind, value))
        else:
            if positional <= 0:
                raise DocumentedCommandError(
                    "%s has an argument the grammar has no place for: %r" % (label, token))
            positional -= 1
            check_value("home", token, "%s positional" % label)
            args.append((None, "home", token))
    return sub, args


def with_literal(parsed, flag, value):
    """A parsed command with one literal flag value replaced, still validated."""
    sub, args = parsed
    replaced, seen = [], False
    for item_flag, kind, item_value in args:
        if item_flag == flag:
            check_value(kind, value, "guide %s" % flag)
            replaced.append((item_flag, kind, value))
            seen = True
        else:
            replaced.append((item_flag, kind, item_value))
    if not seen:
        raise AssertionError("the guide's `%s' command does not carry %s" % (sub, flag))
    return sub, replaced


def _under(path, parent):
    try:
        Path(path).relative_to(parent)
    except ValueError:
        return False
    return True


def argv_for(parsed, home):
    """The validated command as an argv list, with `$HOME' bound to `home'."""
    sub, args = parsed
    argv = [PROGRAM, sub]
    for flag, kind, value in args:
        if flag is not None:
            argv.append(flag)
        if kind != "home":
            argv.append(value)
            continue
        check_value(kind, value, "guide path")
        expanded = str(home) + value[len("$HOME"):]
        if not _under(Path(expanded).resolve(), Path(home).resolve()):
            raise DocumentedCommandError("guide path %s escapes the scratch home" % value)
        argv.append(expanded)
    return argv


def child_environment(home):
    """The whole environment the generator is allowed to see — nothing else."""
    return {"PATH": os.environ.get("PATH", "/usr/bin:/bin"),
            "HOME": str(home),
            "TMPDIR": str(home),
            "LANG": "C.UTF-8",
            "LC_ALL": "C.UTF-8",
            "PYTHONIOENCODING": "utf-8"}


def spawn(argv, home):
    """Run one validated argv directly. There is no shell in this call."""
    program = (ROOT / argv[0]).resolve()
    if program != GENERATOR:
        raise DocumentedCommandError("refusing to run %s; only %s is trusted"
                                     % (argv[0], GENERATOR))
    env = child_environment(home)
    child = [sys.executable, str(program)] + list(argv[1:])
    SPAWN_LOG.append({"argv": child, "env": env})
    return subprocess.run(child, cwd=str(ROOT), env=env,
                          capture_output=True, text=True, timeout=180)


def run_parsed(parsed, home):
    """Expand `$HOME' for this scratch home and run the command."""
    return spawn(argv_for(parsed, home), home)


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
        cls.commands = documented_commands(cls.body)
        if len(cls.commands) != len(EXPECTED_SEQUENCE):
            raise DocumentedCommandError(
                "the marked block is %d commands; the page documents %d:\n%s"
                % (len(cls.commands), len(EXPECTED_SEQUENCE), "\n".join(cls.commands)))
        # The gate is here, before any test method runs and before anything is
        # spawned: all four commands are accepted, or nothing is executed.
        cls.parsed = [parse_documented_command(command, index)
                      for index, command in enumerate(cls.commands)]

    def setUp(self):
        tmp = tempfile.TemporaryDirectory(prefix="awg-guide-")
        self.addCleanup(tmp.cleanup)
        self.home = Path(tmp.name)
        self.out = self.home / "awg"
        del SPAWN_LOG[:]

    def run_command(self, index):
        proc = run_parsed(self.parsed[index], self.home)
        self.assertEqual(
            proc.returncode, 0,
            "guide command %d (%s) failed: %s"
            % (index + 1, self.commands[index].splitlines()[0],
               scrub(proc.stderr[-2000:], self.out)))
        return proc

    def attempt(self, text, position):
        """Parse and run one line of page text, as a doc edit would be run."""
        return run_parsed(parse_documented_command(text, position), self.home)

    def test_the_guide_marks_four_generator_commands(self):
        self.assertEqual(len(self.commands), len(EXPECTED_SEQUENCE),
                         "the marked block is %d commands, not %d:\n%s"
                         % (len(self.commands), len(EXPECTED_SEQUENCE),
                            "\n".join(self.commands)))
        self.assertEqual([sub for sub, _ in self.parsed], list(EXPECTED_SEQUENCE),
                         "the marked block is no longer new, peer, check, check")
        for command in self.commands:
            self.assertTrue(command.startswith(PROGRAM + " "),
                            "unexpected command shape: %r" % command)
        joined = "\n".join(self.commands)
        self.assertNotIn("/root/", joined,
                         "the normal-user example still writes to a root-only path")
        self.assertIn('"$HOME/awg"', joined,
                      "the example no longer writes into an unprivileged directory")
        for shape in (";", "&&", "||", "|", "`", "$(", ">", "<", "~"):
            self.assertNotIn(shape, joined,
                             "the marked block contains shell syntax %r" % shape)

    def test_the_block_runs_in_order_into_one_scratch_home(self):
        """All four commands, in order, each from its own validated argv."""
        for index in range(len(self.parsed)):
            self.run_command(index)
        for name in ("awg0.server.conf", "awg0.server-commands.sh", "awg0.pf.conf",
                     "awg0.phone.conf", "awg0.laptop.conf", "awg0.manifest.json"):
            self.assertTrue((self.out / name).is_file(), "%s was not written" % name)

    def test_new_then_peer_then_both_manifest_checks(self):
        for index in range(len(self.parsed)):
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
        for index in range(len(self.parsed)):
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
        narrow = with_literal(self.parsed[0], "--subnet", "10.8.0.0/30")
        proc = run_parsed(narrow, home)
        self.assertEqual(proc.returncode, 0,
                         "step 1 on a /30 should still work: %s"
                         % scrub(proc.stderr[-2000:], home / "awg"))
        proc = run_parsed(self.parsed[1], home)
        self.assertNotEqual(proc.returncode, 0,
                            "a /30 accepted a second peer; the guide is wrong")
        self.assertIn("no free address left in the IPv4 tunnel subnet", proc.stderr)

    def test_the_grammar_refuses_anything_else_before_running(self):
        """A doc edit outside the grammar is refused, and nothing is spawned."""
        good = self.commands[0]
        self.attempt(good, 0)                     # the same path does run a real command
        self.assertEqual(len(SPAWN_LOG), 1, "a valid command did not spawn a child")
        refused = [
            (good + " --seed 1", 0, "a flag the page does not print"),
            (good + " spare", 0, "an extra positional"),
            (good + " ; pwd", 0, "a second command on the same line"),
            (good.replace('"$HOME/awg"', "/root/awg"), 0, "an absolute path outside $HOME"),
            (good.replace('"$HOME/awg"', "awg"), 0, "a path that is not under $HOME"),
            (good.replace('"$HOME/awg"', '"$HOME/../awg"'), 0,
             "a path that walks out of $HOME"),
            (PROGRAM + ' destroy "$HOME/awg"', 0, "a command the page does not document"),
            ("pwd", 0, "a line that is not the generator"),
            (PROGRAM + " new --name awg0", 1, "the wrong command for the second slot"),
        ]
        for text, position, why in refused:
            with self.subTest(case=why, text=text):
                with self.assertRaises(DocumentedCommandError):
                    self.attempt(text, position)
                self.assertEqual(len(SPAWN_LOG), 1,
                                 "%s was refused only after a child was spawned" % why)

    def test_the_child_gets_only_the_allowlisted_environment(self):
        self.run_command(0)
        self.assertTrue(SPAWN_LOG, "nothing was run to inspect")
        for entry in SPAWN_LOG:
            self.assertEqual(sorted(entry["env"]), list(EXPECTED_ENV_KEYS),
                             "the child environment is not the allowlist")
            self.assertEqual(entry["env"]["HOME"], str(self.home))
            self.assertEqual(entry["env"]["TMPDIR"], str(self.home))
            for key in entry["env"]:
                self.assertFalse(key.startswith(("SSH_", "AWS_", "GIT_", "HTTP", "NO_PROXY")),
                                 "a caller's %s reached the child" % key)

    def test_every_child_is_the_repository_generator(self):
        for index in range(len(self.parsed)):
            self.run_command(index)
        self.assertEqual(len(SPAWN_LOG), len(self.parsed))
        for entry, (sub, _) in zip(SPAWN_LOG, self.parsed):
            self.assertEqual(entry["argv"][0], sys.executable,
                             "the child was not started through this interpreter")
            self.assertEqual(entry["argv"][1], str(GENERATOR),
                             "the child was not the repository generator")
            self.assertEqual(entry["argv"][2], sub)


if __name__ == "__main__":
    unittest.main(verbosity=2)
