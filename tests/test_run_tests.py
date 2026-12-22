"""`factory run-tests`: base plus patch, two tries, timeouts, a clean env."""

import io
import json
import os
import shutil
import sys
import tempfile
import time
import unittest
from pathlib import Path

from factory import cli, run_tests
from factory.exits import Exit, FactoryExit
from tests.helpers import TempRepo, slice_config
from tests.test_agent import make_tar
from tests.test_check import guard, make_patch, write
from tests.test_gitrepo import HAS_GIT

# A test suite in the repo under test: passes when `flag` says ok.
# On its first try it fails if `flaky` exists, leaving a note, so a retry passes.
SUITE = """import os, sys
if os.path.exists("flaky") and not os.path.exists(os.path.join(os.environ["NOTE_DIR"], "tried")):
    open(os.path.join(os.environ["NOTE_DIR"], "tried"), "w").close()
    sys.exit(1)
print("env:", sorted(k for k in os.environ if k.startswith(("FACTORY", "GITHUB_TOKEN"))))
sys.exit(0 if open("flag").read() == "ok\\n" else 1)
"""
BASE = {"suite.py": SUITE, "flag": "no\n"}


@unittest.skipUnless(HAS_GIT, "git is not installed")
class RunTestsTest(unittest.TestCase):
    def setUp(self):
        self.tmp = Path(tempfile.mkdtemp())
        self.addCleanup(shutil.rmtree, self.tmp)
        self.wd = self.tmp / "wd"
        (self.wd / "in").mkdir(parents=True)
        (self.wd / "out").mkdir()
        (self.wd / "in" / "guard.json").write_text(json.dumps(guard("build")))
        self.notes = self.tmp / "notes"
        self.notes.mkdir()

    def cfg(self):
        cfg = slice_config()
        cfg["test_command"] = f"{sys.executable} -I suite.py"
        return cfg

    def call(self, base=BASE, edit=None, trial=False, env_extra=None):
        make_tar(self.wd / "in" / "base.tar", base)
        (self.wd / "out" / "patch").write_bytes(make_patch(edit or (lambda root: None), base))
        env = {"PATH": os.environ.get("PATH", "/usr/bin:/bin"), "HOME": str(self.tmp)} | (env_extra or {})
        err = io.StringIO()
        with TempRepo(self.cfg()) as repo:
            for name, text in base.items():
                write(repo, name, text)
            real_env = run_tests._env
            run_tests_env = lambda environ: real_env(environ) | {"NOTE_DIR": str(self.notes)}
            run_tests._env = run_tests_env
            try:
                code = cli.cmd_run_tests(repo, str(self.wd), trial, env, err)
            except FactoryExit as exc:
                code = exc.code
                err.write(str(exc))
            finally:
                run_tests._env = real_env
        log = (self.wd / "out" / "test.log").read_text() if (self.wd / "out" / "test.log").exists() else ""
        return code, err.getvalue(), log

    def test_patch_makes_tests_pass(self):
        code, err, log = self.call(edit=lambda root: write(root, "flag", "ok\n"))
        self.assertEqual(code, Exit.OK, err + log)
        self.assertIn("attempt 1: exit 0", err)
        self.assertIn("env: []", log)  # no factory variable reaches the tests

    def test_failing_twice_is_exit_6(self):
        code, err, log = self.call(edit=lambda root: write(root, "notes.txt", "x\n"))
        self.assertEqual(code, Exit.TESTS_FAILED)
        self.assertEqual(log.count("factory: attempt"), 2)

    def test_flaky_passes_on_retry(self):
        code, err, _ = self.call(base=BASE | {"flaky": ""}, edit=lambda root: write(root, "flag", "ok\n"))
        self.assertEqual(code, Exit.OK, err)
        self.assertIn("attempt 2: exit 0", err)

    def test_empty_patch_has_nothing_to_test(self):
        code, err, log = self.call()
        self.assertEqual(code, Exit.OK)
        self.assertIn("nothing to test", err)
        self.assertEqual(log, "")

    def test_trial_runs_the_repo_without_patch(self):
        code, _, _ = self.call(base=BASE | {"flag": "ok\n"}, trial=True)
        self.assertEqual(code, Exit.OK)

    def test_secrets_refused(self):
        code, err, _ = self.call(env_extra={"FACTORY_GIT_TOKEN": "x"})
        self.assertEqual(code, Exit.CRASH)
        self.assertIn("must not be present", err)

    def test_only_build_runs(self):
        (self.wd / "in" / "guard.json").write_text(json.dumps(guard("spec")))
        self.assertEqual(self.call()[0], Exit.CRASH)


class RunOnceTest(unittest.TestCase):
    def test_timeout_kills_the_group(self):
        with tempfile.TemporaryDirectory() as d:
            log = Path(d) / "log"
            started = time.monotonic()
            # The child starts a grandchild; both must die.
            code = run_tests.run_once([sys.executable, "-c",
                                       "import subprocess, sys, time; "
                                       "subprocess.Popen([sys.executable, '-c', 'import time; time.sleep(60)']); "
                                       "time.sleep(60)"],
                                      Path(d), {"PATH": os.environ.get("PATH", "")}, 0.5, log)
            self.assertIsNone(code)
            self.assertLess(time.monotonic() - started, 10)
            self.assertIn("timed out", log.read_text())

    def test_missing_program(self):
        with tempfile.TemporaryDirectory() as d:
            self.assertEqual(run_tests.run_once(["/no/such/program"], Path(d), {}, 5, Path(d) / "log"), 127)


if __name__ == "__main__":
    unittest.main()
