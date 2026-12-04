"""Direct first install on a stock OpenBSD guest (PR #12).

Four things stop `doas sh install.sh --all` on a machine that was installed
from the release media and nothing else:

  * the build account `_awgbuild` does not exist, and `resolve_build_user`
    stops with "create it first" (the guide's manual step);
  * stock 8.0 ships `/usr/src` as `drwxrwxr-x root:wsrc` and `tree_trust`
    rejects any group-writable component, so root refuses to stage the signed
    sources it just verified (KI-13, measured on the 2026-12-04 guests);
  * `awgctl` is compiled inside the operator's checkout, so a checkout the
    build user cannot traverse — anywhere under `/root` — dies with
    `make: getcwd: Permission denied` (KI-14), and the installer also chowns
    that checkout to the builder as a side effect.
  * the directory the sources are extracted into may not exist yet — on a host
    installed without the src sets `/usr/src` itself is absent — and the trust
    note probed that path with a command that fails on a missing component,
    which ended the run under `set -e` before the parent was created (KI-21).

Each test below states the *installation-usability* requirement and, where the
requirement is a restriction, the fail-closed half that must stay true: a
custom account is never invented, `--check` never writes, recovery mode never
creates an account, a group-writable directory that is not the stock source
parent stays untrusted, and a Bash that cannot be installed aborts before
anything is published.

The suite runs the real install.sh against a sandboxed root with PATH shims,
like the other installer suites; nothing here touches the host.
"""
import os
import re
import shutil
import subprocess
import tarfile
import tempfile
import unittest
from pathlib import Path

ROOT = Path(__file__).resolve().parents[2]
INSTALL = ROOT / 'install.sh'
SHIMS = Path(__file__).resolve().parent / 'shims'
UPSTREAM_MANIFEST = (ROOT / 'tools' / 'upstream' / '8.0.sha256').read_text()
BSD_BYTES = b'kernel-bytes\n'
IFCFG_BYTES = b'ifconfig-bytes\n'


def upstream_digest(relpath):
    for line in UPSTREAM_MANIFEST.splitlines():
        if line.startswith('#') or not line.strip():
            continue
        digest, _, path = line.partition('  ')
        if path.strip() == relpath:
            return digest.strip()
    raise KeyError(relpath)


def sha256_file(path):
    import hashlib
    h = hashlib.sha256()
    with open(path, 'rb') as f:
        for chunk in iter(lambda: f.read(65536), b''):
            h.update(chunk)
    return h.hexdigest()


class DirectFirstInstallBase(unittest.TestCase):
    """Sandbox, environment and record helpers shared by the three groups."""

    def sandbox(self, w, src_parent_row=None):
        (w / 'ifcfg').mkdir(exist_ok=True)
        (w / 'ifcfg' / 'ifconfig.c').write_bytes(b'pristine\n')
        (w / 'bsd').write_bytes(BSD_BYTES)
        (w / 'ifconfig').write_bytes(IFCFG_BYTES)
        (w / 'obj').mkdir()
        (w / 'db').mkdir()
        (w / 'usr' / 'include' / 'net').mkdir(parents=True)
        (w / 'usr' / 'local' / 'sbin').mkdir(parents=True)
        (w / 'usr' / 'share' / 'man' / 'man8').mkdir(parents=True)
        (w / 'etc').mkdir()
        repo = w / 'repo'
        (repo / 'src').mkdir(parents=True)
        (repo / 'sbin' / 'awgctl').mkdir(parents=True)
        (repo / 'sbin' / 'ifconfig').mkdir(parents=True)
        (repo / 'tools' / 'upstream').mkdir(parents=True)
        for rel in ('src/if_awg.h', 'src/if_awg.c', 'src/awg_noise.h',
                    'src/awg_noise.c', 'src/AWG.MP', 'src/kern_pledge.c.orig',
                    'sbin/awgctl/Makefile', 'sbin/awgctl/awgctl.c',
                    'sbin/awgctl/awgctl.8', 'sbin/ifconfig/ifconfig_awg.patch',
                    'sbin/awg-quick', 'tools/verify-release.sh',
                    'awg-openbsd.patch'):
            shutil.copy2(ROOT / rel, repo / rel)
        shutil.copy2(ROOT / 'tools' / 'upstream' / '8.0.sha256',
                     repo / 'tools' / 'upstream' / '8.0.sha256')
        # tree_trust answers owner/group/mode from this table. The default row
        # is the safe stock shape; a test that models the stock source parent
        # adds a 5-field row for the directory that holds the source trees.
        rows = ['*\troot\tdrwxr-xr-x\t10485760\n']
        if src_parent_row:
            rows.append(src_parent_row)
        (w / 'table').write_text(''.join(rows))
        (w / 'sha256.table').write_text(
            '%s\t%s\n%s\t%s\n' % (
                w / 'ifcfg' / 'ifconfig.c', upstream_digest('sbin/ifconfig/ifconfig.c'),
                w / 'sys' / 'kern' / 'kern_pledge.c', upstream_digest('kern/kern_pledge.c.awg')))
        (w / 'etc' / 'signify').mkdir()
        (w / 'etc' / 'signify' / 'openbsd-80-base.pub').write_text('untrusted\tcomment\n')
        with tarfile.open(w / 'src.tar', 'w') as tf:
            tf.add(w / 'ifcfg' / 'ifconfig.c', arcname='sbin/ifconfig/ifconfig.c')
        digest = sha256_file(w / 'src.tar')
        (w / 'SHA256.sig').write_text('src.tar.gz\t%s\nsys.tar.gz\t%s\n' % (digest, digest))

    def tree(self, w):
        (w / 'sys').mkdir(exist_ok=True)
        (w / 'sys' / 'net').mkdir(exist_ok=True)
        (w / 'sys' / 'net' / 'if_wg.c').write_text('/* wg */\n')
        (w / 'sys' / 'dev' / 'rasops').mkdir(parents=True)
        (w / 'sys' / 'dev' / 'rasops' / 'files.rasops').write_text('OpenBSD\n')
        (w / 'sys' / 'kern').mkdir(exist_ok=True)
        (w / 'sys' / 'kern' / 'kern_pledge.c').write_text(
            '#include "net/if_awg.h"\n\tcase SIOCSAWG:\n\tcase SIOCGAWG:\n')
        (w / 'sys' / 'arch' / 'amd64' / 'conf').mkdir(parents=True)
        (w / 'sys' / 'conf').mkdir(exist_ok=True)
        (w / 'sys' / 'conf' / 'newvers.sh').write_text('osr="8.0"\n')
        (w / 'sys' / 'conf' / 'files').write_text(
            'pseudo-device wg: ifnet\nfile net/if_wg.c\t\t\twg\n'
            'file net/wg_cookie.c\t\t\twg\nfile crypto/blake2s.c\t\twg\n'
            'file crypto/curve25519.c\t\twg\nfile crypto/chachapoly.c\t\twg\n')
        (w / 'ifcfg').mkdir(exist_ok=True)
        (w / 'ifcfg' / 'ifconfig.c').write_text('pristine\n')

    def env(self, w, extra=None):
        e = {'AWG_LOCK_FILE': str(w / 'lock'),
             'BSD_FILE': str(w / 'bsd'),
             'IFCFG_FILE': str(w / 'ifconfig'),
             'IFAWG_HEADER': str(w / 'usr' / 'include' / 'net' / 'if_awg.h'),
             'AWGCTL_FILE': str(w / 'usr' / 'local' / 'sbin' / 'awgctl'),
             'AWG_QUICK_FILE': str(w / 'usr' / 'local' / 'sbin' / 'awg-quick'),
             'AWG_CONF_DIR': str(w / 'etc' / 'amnezia' / 'amneziawg'),
             'AWGCTL_MAN_DIR': str(w / 'usr' / 'share' / 'man' / 'man8'),
             'INSTALL_DB': str(w / 'db'),
             'MANIFEST': str(w / 'db' / 'manifest'),
             'BSD_BACKUP_BASE': str(w / 'bsd.awg-prev'),
             'IFCFG_BACKUP_BASE': str(w / 'ifconfig.awg-prev'),
             'IFAWG_BACKUP_BASE': str(w / 'usr' / 'include' / 'net' / 'if_awg.h.awg-prev'),
             'AWGCTL_BACKUP_BASE': str(w / 'usr' / 'local' / 'sbin' / 'awgctl.awg-prev'),
             'KERNEL_SHA256': str(w / 'kernel.SHA256'),
             'BSD_STAGING': str(w / 'bsd.staging'),
             'SHA256_TABLE': str(w / 'sha256.table'),
             'SRCDIR': str(w / 'sys'),
             'IFCFG_SRC': str(w / 'ifcfg'),
             'STAT_TABLE': str(w / 'table'),
             'OBJDIR': str(w / 'obj'),
             'BSDOBJDIR': str(w / 'obj'),
             'RELINK_KERNEL_DIR': str(w / 'usr' / 'share' / 'relink' / 'kernel'),
             'KERNEL_IDENT': 'AWG.MP',
             'CMDFILE': str(w / 'cmdfile'),
             'SRC_TARBALL': str(w / 'src.tar'),
             'SRC_SIG': str(w / 'SHA256.sig'),
             'SIGNIFY_KEY': str(w / 'etc' / 'signify' / 'openbsd-80-base.pub'),
             'REPODIR': str(w / 'repo'),
             'USERS_DIR': str(w / 'users'),
             'PATH': str(SHIMS) + ':' + os.environ['PATH'],
             'TMPDIR': str(w)}
        if extra:
            e.update(extra)
        return e

    def run_install(self, w, args, env):
        (w / 'cmdfile').write_text('')
        return subprocess.run(['sh', str(INSTALL)] + args, env=env,
                              capture_output=True, text=True, cwd=str(w))

    def cmds(self, w):
        return (w / 'cmdfile').read_text()

    def assert_pair_intact(self, w):
        """The live pair is byte-identical. A run that fails after it has
        taken its own backup pair still has to put both members back, so this
        is the assertion for every failure, whenever it happens."""
        self.assertEqual((w / 'bsd').read_bytes(), BSD_BYTES,
                         '/bsd was replaced by a run that must not publish')
        self.assertEqual((w / 'ifconfig').read_bytes(), IFCFG_BYTES,
                         '/sbin/ifconfig was replaced by a run that must not publish')

    def assert_nothing_published(self, w):
        """Stricter: the run must not even have entered the publish phase, so
        no generation backup and no manifest may exist. This is what a
        prerequisite discovered *before* the transaction is worth."""
        self.assert_pair_intact(w)
        self.assertEqual(list(w.glob('bsd.awg-prev*')), [],
                         'a backup pair was written by a run that must not publish')
        self.assertFalse((w / 'db' / 'manifest').exists(),
                         'the install manifest was written by a run that must not publish')


# ── A. the default build account ─────────────────────────────────────────────

class DefaultBuildAccount(DirectFirstInstallBase):
    """A stock host has no `_awgbuild`; a normal install creates exactly that
    account and nothing else."""

    def test_absent_default_builder_is_created_on_normal_install(self):
        with tempfile.TemporaryDirectory() as d:
            w = Path(d)
            self.sandbox(w)
            self.tree(w)
            r = self.run_install(w, ['--tools-only'],
                                 self.env(w, {'ID_MISSING_USERS': '_awgbuild'}))
            self.assertEqual(r.returncode, 0, r.stdout + r.stderr)
            cmd = self.cmds(w)
            self.assertIn('useradd -s /sbin/nologin _awgbuild', cmd,
                          'the installer must create the missing default '
                          'account with the documented command: %s' % cmd)
            self.assertIn('Building as _awgbuild', r.stdout)

    def test_existing_builder_is_not_recreated(self):
        with tempfile.TemporaryDirectory() as d:
            w = Path(d)
            self.sandbox(w)
            self.tree(w)
            r = self.run_install(w, ['--tools-only'], self.env(w))
            self.assertEqual(r.returncode, 0, r.stdout + r.stderr)
            self.assertNotIn('useradd', self.cmds(w),
                             'an existing account must be used as it is')

    def test_custom_missing_account_is_never_invented(self):
        """AWG_BUILD_USER names an account the operator owns: a missing one is
        an operator action item, not something the installer may guess."""
        with tempfile.TemporaryDirectory() as d:
            w = Path(d)
            self.sandbox(w)
            self.tree(w)
            r = self.run_install(w, ['--tools-only'], self.env(w, {
                'AWG_BUILD_USER': 'mybuilder',
                'ID_MISSING_USERS': 'mybuilder'}))
            self.assertNotEqual(r.returncode, 0, 'a missing custom account must stop the run')
            self.assertIn('mybuilder', r.stdout + r.stderr)
            self.assertNotIn('useradd', self.cmds(w),
                             'the installer must not create a custom account')
            self.assert_nothing_published(w)

    def test_check_never_creates_the_account(self):
        """--check is the read-only preflight: it reports, it does not write."""
        with tempfile.TemporaryDirectory() as d:
            w = Path(d)
            self.sandbox(w)
            self.tree(w)
            r = self.run_install(w, ['--check'],
                                 self.env(w, {'ID_MISSING_USERS': '_awgbuild'}))
            self.assertNotEqual(r.returncode, 0)
            self.assertNotIn('useradd', self.cmds(w),
                             '--check must not create an account')

    def test_recovery_root_build_does_not_create_the_account(self):
        """--allow-root-build is the recovery path: it compiles as root and has
        no business adding accounts."""
        with tempfile.TemporaryDirectory() as d:
            w = Path(d)
            self.sandbox(w)
            self.tree(w)
            r = self.run_install(w, ['--tools-only', '--allow-root-build'],
                                 self.env(w, {'ID_MISSING_USERS': '_awgbuild'}))
            self.assertEqual(r.returncode, 0, r.stdout + r.stderr)
            self.assertNotIn('useradd', self.cmds(w),
                             'recovery mode must not create an account')

    def test_rollback_never_creates_the_account(self):
        with tempfile.TemporaryDirectory() as d:
            w = Path(d)
            self.sandbox(w)
            r = self.run_install(w, ['--rollback'],
                                 self.env(w, {'ID_MISSING_USERS': '_awgbuild'}))
            self.assertNotIn('useradd', self.cmds(w),
                             '--rollback must not create an account')
            self.assert_pair_intact(w)

    def test_useradd_failure_aborts_before_publication(self):
        with tempfile.TemporaryDirectory() as d:
            w = Path(d)
            self.sandbox(w)
            self.tree(w)
            r = self.run_install(w, ['--tools-only'], self.env(w, {
                'ID_MISSING_USERS': '_awgbuild', 'USERADD_RC': '1'}))
            self.assertNotEqual(r.returncode, 0, 'a failed useradd must stop the run')
            self.assertIn('useradd', r.stdout + r.stderr)
            self.assert_nothing_published(w)


# ── B. the stock source parent (KI-13) ───────────────────────────────────────

class StockSourceParent(DirectFirstInstallBase):
    """The one group-writable directory the trust check may accept is the stock
    source parent, exactly as the release ships it: root:wsrc 0775."""

    def run_with_parent(self, w, owner, group, mode):
        row = '%s\t%s\t%s\t%s\t4096\n' % (w, owner, group, mode)
        self.sandbox(w, src_parent_row=row)
        self.tree(w)
        return self.run_install(w, ['--tools-only'],
                                self.env(w, {'AWG_SRC_PARENT': str(w)}))

    def test_stock_source_parent_is_accepted(self):
        with tempfile.TemporaryDirectory() as d:
            w = Path(d)
            r = self.run_with_parent(w, 'root', 'wsrc', 'drwxrwxr-x')
            self.assertEqual(r.returncode, 0, r.stdout + r.stderr)
            self.assertNotIn('untrusted', r.stdout)
            self.assertIn('stock', r.stdout.lower(),
                          'the run must say it accepted the stock layout')

    def test_wrong_group_stays_untrusted(self):
        with tempfile.TemporaryDirectory() as d:
            w = Path(d)
            r = self.run_with_parent(w, 'root', 'wheel', 'drwxrwxr-x')
            self.assertNotEqual(r.returncode, 0)
            self.assertIn('untrusted', r.stdout + r.stderr)
            self.assert_pair_intact(w)

    def test_non_root_owner_stays_untrusted(self):
        with tempfile.TemporaryDirectory() as d:
            w = Path(d)
            r = self.run_with_parent(w, 'mallory', 'wsrc', 'drwxrwxr-x')
            self.assertNotEqual(r.returncode, 0)
            self.assertIn('untrusted', r.stdout + r.stderr)
            self.assert_pair_intact(w)

    def test_other_writable_stays_untrusted(self):
        with tempfile.TemporaryDirectory() as d:
            w = Path(d)
            r = self.run_with_parent(w, 'root', 'wsrc', 'drwxrwxrwx')
            self.assertNotEqual(r.returncode, 0)
            self.assertIn('untrusted', r.stdout + r.stderr)
            self.assert_pair_intact(w)

    def test_unnamed_group_writable_parent_stays_untrusted(self):
        """A group-writable directory that is not the declared source parent is
        rejected even when it is root:wsrc 0775."""
        with tempfile.TemporaryDirectory() as d:
            w = Path(d)
            self.sandbox(w, src_parent_row='%s\troot\twsrc\tdrwxrwxr-x\t4096\n' % w)
            self.tree(w)
            r = self.run_install(w, ['--tools-only'], self.env(w))  # no AWG_SRC_PARENT
            self.assertNotEqual(r.returncode, 0)
            self.assertIn('untrusted', r.stdout + r.stderr)


# ── C. Bash: the package fetch and the interpreter ───────────────────────────

class BashPackageAndInterpreter(DirectFirstInstallBase):
    """`awg-quick` is a bash script, so bash is the one package the install
    depends on. A failed or ineffective `pkg_add` must stop the run before
    anything is published, and "bash is on PATH" is not the check — the
    interpreter that ships the script is."""

    def nobash_bin(self, w):
        """A PATH directory with every host executable except bash.

        The ccache masquerade directory is skipped: its `cc` is ccache itself,
        and a mirror that shadows the real compiler with ccache leaves ccache
        no compiler to find, which would fail the run for a reason that has
        nothing to do with bash.
        """
        b = w / 'bin'
        b.mkdir()
        for entry in os.environ['PATH'].split(os.pathsep):
            d = Path(entry)
            if not d.is_dir():
                continue
            for f in d.iterdir():
                if f.name == 'bash' or (b / f.name).exists():
                    continue
                try:
                    if os.path.basename(os.path.realpath(str(f))) == 'ccache':
                        continue
                    if f.is_file() and os.access(str(f), os.X_OK):
                        os.symlink(str(f), str(b / f.name))
                except OSError:
                    pass
        self.assertTrue((b / 'sh').exists(), 'the sandbox PATH needs sh')
        self.assertFalse((b / 'bash').exists(), 'the sandbox PATH must have no bash')
        return b

    def real_bash(self):
        for entry in os.environ['PATH'].split(os.pathsep):
            cand = Path(entry) / 'bash'
            if cand.is_file() and os.access(str(cand), os.X_OK):
                return str(cand)
        self.skipTest('no bash on the host to model the installed package with')

    def test_pkg_add_failure_aborts_before_publication(self):
        with tempfile.TemporaryDirectory() as d:
            w = Path(d)
            self.sandbox(w)
            self.tree(w)
            env = self.env(w, {'PATH': str(SHIMS) + ':' + str(self.nobash_bin(w)),
                               'PKG_ADD_RC': '1'})
            r = self.run_install(w, ['--tools-only'], env)
            self.assertNotEqual(r.returncode, 0,
                                'a failed pkg_add bash must stop the install')
            self.assertIn('pkg_add', self.cmds(w))
            self.assertNotIn('Packages OK', r.stdout,
                             'the run must not claim the packages are fine')
            self.assert_nothing_published(w)
            self.assertNotIn('ifconfig installed', r.stdout)

    def test_pkg_add_success_without_usable_bash_still_aborts(self):
        """pkg_add exits 0 and bash is still not there (no package, wrong
        arch, interrupted fetch): the interpreter check, not the exit status,
        is what has to stop the run."""
        with tempfile.TemporaryDirectory() as d:
            w = Path(d)
            self.sandbox(w)
            self.tree(w)
            env = self.env(w, {'PATH': str(SHIMS) + ':' + str(self.nobash_bin(w))})
            r = self.run_install(w, ['--tools-only'], env)
            self.assertNotEqual(r.returncode, 0,
                                'bash must be verified, not assumed from pkg_add rc')
            self.assertIn('bash', (r.stdout + r.stderr).lower())
            self.assertNotIn('Packages OK', r.stdout)
            self.assert_nothing_published(w)

    def test_pkg_add_that_delivers_bash_completes(self):
        with tempfile.TemporaryDirectory() as d:
            w = Path(d)
            self.sandbox(w)
            self.tree(w)
            binb = self.nobash_bin(w)
            env = self.env(w, {'PATH': str(SHIMS) + ':' + str(binb),
                               'PKG_ADD_MKBASH': str(binb / 'bash'),
                               'REAL_BASH': self.real_bash()})
            r = self.run_install(w, ['--tools-only'], env)
            self.assertEqual(r.returncode, 0, r.stdout + r.stderr)
            self.assertIn('Packages OK', r.stdout)
            self.assertTrue((w / 'usr' / 'local' / 'sbin' / 'awg-quick').exists())

    def test_unusable_bash_is_rejected_before_the_script_ships(self):
        """A bash that cannot parse the script it is about to install is not an
        interpreter: the run must stop instead of shipping awg-quick."""
        with tempfile.TemporaryDirectory() as d:
            w = Path(d)
            self.sandbox(w)
            self.tree(w)
            binb = self.nobash_bin(w)
            # pkg_add "succeeds" and delivers a bash that only fails: present
            # on PATH, useless as an interpreter.
            (binb / 'bash').write_text('#!/bin/sh\nexit 1\n')
            (binb / 'bash').chmod(0o755)
            env = self.env(w, {'PATH': str(SHIMS) + ':' + str(binb)})
            r = self.run_install(w, ['--tools-only'], env)
            self.assertNotEqual(r.returncode, 0,
                                'a bash that cannot parse awg-quick must stop the run')
            self.assert_nothing_published(w)


# ── D. the awgctl build must not depend on the checkout (KI-14) ─────────────

class AwgctlSourceStaging(DirectFirstInstallBase):
    """The management tool is compiled from a stage the installer owns, so the
    operator's checkout is neither written to nor required to be traversable
    by the build user."""

    def test_awgctl_builds_from_an_installer_owned_stage(self):
        with tempfile.TemporaryDirectory() as d:
            w = Path(d)
            self.sandbox(w)
            self.tree(w)
            r = self.run_install(w, ['--all'], self.env(w))
            self.assertEqual(r.returncode, 0, r.stdout + r.stderr)
            m = re.search(r'Staged awgctl sources for the build in (\S+)', r.stdout)
            if m is None:
                self.fail('the run must announce where it staged the '
                          'awgctl sources: %s' % r.stdout)
            stage = m.group(1)
            self.assertTrue(stage.startswith(str(w)),
                            'the stage must be in the run area %s: %s' % (w, stage))
            self.assertNotIn(str(w / 'repo'), stage,
                             'the stage must not be inside the checkout')
            self.assertTrue((w / 'usr' / 'local' / 'sbin' / 'awgctl').exists(),
                            'awgctl must still be published')

    def test_the_checkout_is_never_handed_to_the_builder(self):
        with tempfile.TemporaryDirectory() as d:
            w = Path(d)
            self.sandbox(w)
            self.tree(w)
            r = self.run_install(w, ['--all'], self.env(w))
            self.assertEqual(r.returncode, 0, r.stdout + r.stderr)
            for line in self.cmds(w).splitlines():
                if line.startswith('chown') and str(w / 'repo') in line:
                    self.fail('the installer must not change ownership inside '
                              'the operator checkout: %s' % line)


# ── E. the extraction parent may not exist yet (KI-21) ───────────────────────

class MissingExtractionParent(DirectFirstInstallBase):
    """`fetch_sys_sources` extracts into a directory a first install does not
    have yet. Two shapes: a redirected `SRCDIR` whose parent is missing, and
    the stock case — a host installed without the src sets, where the source
    parent itself is absent. The trust note runs *before* the parent is
    created, so a probe that cannot resolve the path must stay silent; under
    `set -e` a failing one ended the whole install with no diagnostic."""

    # A tar that honours -C DIR. The shared shim extracts into the caller's
    # cwd, so the archive would "arrive" no matter where -C pointed; honouring
    # -C is what makes the assertion below about the new parent meaningful.
    SHIM_TAR = ('#!/usr/bin/env python3\n'
                'import subprocess, sys\n'
                'a = sys.argv[1:]\n'
                'dest = "."\n'
                'if "-C" in a:\n'
                '    i = a.index("-C")\n'
                '    dest = a[i + 1]\n'
                '    del a[i:i + 2]\n'
                'if a and a[0] == "-xzf":\n'
                '    a = ["-xf", a[1]]\n'
                'sys.exit(subprocess.call(["/usr/bin/tar", "-C", dest] + a))\n')

    # OpenBSD's readlink(1) is realpath(3) (usr.bin/readlink/readlink.c
    # rev 1.28): *every* component must exist, so a missing last component
    # fails too. GNU readlink -f tolerates a missing last component, which is
    # why the stock-host leg below needs this shim to fail on a Linux runner
    # the way it fails on the target — the redirected leg fails on both,
    # because there an intermediate is missing. Plain `readlink` keeps the BSD
    # meaning (print the link target, fail if it is not a link), since the
    # install lock slots read their own link text.
    SHIM_READLINK = ('#!/usr/bin/env python3\n'
                     'import os, sys\n'
                     'a = sys.argv[1:]\n'
                     'if a and a[0] == "-f":\n'
                     '    for p in a[1:]:\n'
                     '        try:\n'
                     '            print(os.path.realpath(p, strict=True))\n'
                     '        except OSError:\n'
                     '            sys.exit(1)\n'
                     'else:\n'
                     '    for p in a:\n'
                     '        try:\n'
                     '            print(os.readlink(p))\n'
                     '        except OSError:\n'
                     '            sys.exit(1)\n')

    def release_archive(self, w):
        """An archive that really carries the sys tree, with the signature that
        matches it, so extracting it into a fresh parent produces $SRCDIR."""
        with tarfile.open(w / 'sys.tar', 'w') as tf:
            tf.add(w / 'sys', arcname='sys')
        digest = sha256_file(w / 'sys.tar')
        (w / 'SHA256.sig').write_text('src.tar.gz\t%s\nsys.tar.gz\t%s\n'
                                      % (digest, digest))

    def path_shims(self, w):
        """A PATH directory in front of the shared shims: a tar that honours
        -C and a readlink that behaves like OpenBSD's."""
        d = w / 'e2eshims'
        d.mkdir()
        for name, text in (('tar', self.SHIM_TAR), ('readlink', self.SHIM_READLINK)):
            p = d / name
            p.write_text(text)
            p.chmod(0o755)
        return d

    def run_into_missing_parent(self, w, parent, extra=None):
        self.sandbox(w)
        self.tree(w)                       # the tree the archive carries
        self.release_archive(w)
        self.assertFalse(parent.exists(),
                         'the case is a parent that does not exist yet')
        # The redirected tree is a different path, so the recorded identity of
        # its kern_pledge.c is the one the run will look up.
        with open(w / 'sha256.table', 'a') as f:
            f.write('%s\t%s\n' % (parent / 'sys' / 'kern' / 'kern_pledge.c',
                                  upstream_digest('kern/kern_pledge.c.awg')))
        env = self.env(w, {'SRCDIR': str(parent / 'sys'),
                           'SRC_TARBALL': str(w / 'sys.tar')})
        env['PATH'] = str(self.path_shims(w)) + ':' + env['PATH']
        if extra:
            env.update(extra)
        return self.run_install(w, ['--all'], env)

    def assert_extracted_into(self, r, w, parent):
        out = r.stdout + r.stderr
        self.assertEqual(r.returncode, 0, out)
        self.assertIn('Creating source parent %s' % parent, r.stdout,
                      'the run must say it is creating the missing parent')
        self.assertIn('Fetching kernel sources from', r.stdout,
                      'the archive must be fetched into the new parent')
        self.assertIn('Kernel sources installed to %s' % (parent / 'sys'), r.stdout)
        self.assertTrue((parent / 'sys' / 'net' / 'if_wg.c').is_file(),
                        'the verified archive must be extracted under the '
                        'parent the run just created')
        self.assertIn('install complete', out)

    def test_redirected_parent_is_created_before_the_archive_is_extracted(self):
        """F4 through the real installer: SRCDIR outside the stock parent, with
        no parent yet. Before the guard, the run died right after the
        `Kernel sources` heading and the parent was never created."""
        with tempfile.TemporaryDirectory() as d:
            w = Path(d)
            parent = w / 'build' / 'src'
            r = self.run_into_missing_parent(w, parent)
            self.assert_extracted_into(r, w, parent)

    def test_absent_stock_source_parent_does_not_stop_the_run(self):
        """The README's default path on a host installed *without* the src
        sets: `$AWG_SRC_PARENT` itself is absent, so the note cannot resolve
        it and must say nothing rather than abort."""
        with tempfile.TemporaryDirectory() as d:
            w = Path(d)
            parent = w / 'usr' / 'src'
            r = self.run_into_missing_parent(w, parent,
                                             {'AWG_SRC_PARENT': str(parent)})
            self.assert_extracted_into(r, w, parent)
            self.assertNotIn('accepted as the stock source parent', r.stdout,
                             'a parent that is not there cannot be noted')

    def test_a_run_that_still_cannot_trust_the_parent_fails_closed(self):
        """The guard must not turn the trust check into a no-op: an untrusted
        ancestor of the missing parent still stops the run before the fetch."""
        with tempfile.TemporaryDirectory() as d:
            w = Path(d)
            parent = w / 'build' / 'src'
            # The default table row is what makes the sandbox trusted; the
            # nearest *existing* ancestor of the missing parent is the sandbox
            # root itself, and a row that makes it group-writable and not the
            # stock parent must still be refused.
            self.sandbox(w)
            self.tree(w)
            self.release_archive(w)
            with open(w / 'table', 'a') as f:
                f.write('%s\tmallory\twheel\tdrwxrwxrwx\t4096\n' % w)
            env = self.env(w, {'SRCDIR': str(parent / 'sys'),
                               'SRC_TARBALL': str(w / 'sys.tar')})
            env['PATH'] = str(self.path_shims(w)) + ':' + env['PATH']
            r = self.run_install(w, ['--all'], env)
            self.assertNotEqual(r.returncode, 0,
                                'an untrusted pending path must still stop the run')
            self.assertIn('untrusted path', r.stdout + r.stderr)
            self.assertFalse(parent.exists(),
                             'nothing may be created under an untrusted ancestor')
            self.assert_nothing_published(w)


if __name__ == '__main__':
    unittest.main()
