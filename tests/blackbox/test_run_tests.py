"""Port ticket #40: `factory run-tests`, exit codes 0, 1, 3, 4, 6, 7.

`test_command` is `make test`. A `make` script on PATH stands in for it. The
timeout needs a minute per attempt pair, so unit tests cover it.
"""

import shutil
import sys
import unittest

from . import jobfiles
from .harness import BlackBoxTest, slice_config
from .test_check import guard

FAKE = """#!/bin/sh
echo "args: $*"
env | sort | sed -n 's/^\\([A-Z_]*\\)=.*/env \\1/p'
{body}
"""


@unittest.skipUnless(shutil.which("git") and sys.platform != "win32", "git is needed")
class RunTestsTest(BlackBoxTest):
    def setUp(self):
        super().setUp()
        self.project(slice_config())
        self.bin = self.tmp / "bin"
        self.bin.mkdir()
        self.make("grep -q SAVED src/app.py")
        self.put("in/guard.json", guard("build"))
        jobfiles.make_tar(self.work / "in" / "base.tar")
        self.patch(jobfiles.adds({"src/app.py": "SAVED = 1\n"}))

    def make(self, body: str) -> None:
        script = self.bin / "make"
        script.write_text(FAKE.format(body=body))
        script.chmod(0o755)

    def patch(self, data: bytes) -> None:
        (self.work / "out" / "patch").write_bytes(data)

    def run_tests(self, *args, env=None):
        full = {"PATH": f"{self.bin}:/usr/bin:/bin"} | (env or {})
        return self.factory("--repo", str(self.repo), "run-tests", "--workdir", str(self.work), *args, env=full)

    def log(self) -> str:
        return (self.work / "out" / "test.log").read_text(errors="replace")

    def test_the_patch_makes_the_tests_pass(self):
        result = self.run_tests()
        self.assertExit(result, 0)
        self.assertEqual(result.err, "factory run-tests: attempt 1: exit 0\n")
        log = self.log()
        self.assertTrue(log.startswith("factory: attempt 1: make test\nargs: test\n"), log)
        self.assertIn("env CI\n", log)
        self.assertIn("env HOME\n", log)
        self.assertNotIn("env FACTORY_", log)

    def test_the_child_gets_no_runner_variables(self):
        self.assertExit(self.run_tests(env={"GITHUB_RUN_ID": "1", "RUNNER_TEMP": "/tmp"}), 0)
        self.assertNotIn("env GITHUB_", self.log())
        self.assertNotIn("env RUNNER_", self.log())

    def test_failing_twice_is_exit_6(self):
        self.patch(jobfiles.adds({"src/app.py": "nothing\n"}))
        result = self.run_tests()
        self.assertExit(result, 6)
        self.assertEqual(result.err, "factory run-tests: attempt 1: exit 1\nfactory run-tests: attempt 2: exit 1\n")
        self.assertEqual(self.log().count("factory: attempt "), 2)

    def test_a_flaky_test_passes_on_retry(self):
        self.make(f"test -f '{self.tmp}/ran' && exit 0; touch '{self.tmp}/ran'; exit 2")
        result = self.run_tests()
        self.assertExit(result, 0)
        self.assertIn("attempt 2: exit 0", result.err)

    def test_an_old_log_is_replaced(self):
        (self.work / "out" / "test.log").write_text("old\n")
        self.assertExit(self.run_tests(), 0)
        self.assertNotIn("old", self.log())

    def test_the_log_is_cut(self):
        self.make("head -c 2100000 /dev/zero | tr '\\000' a")
        self.assertExit(self.run_tests(), 0)
        data = (self.work / "out" / "test.log").read_bytes()
        self.assertEqual(len(data), 2_000_000 + len(b"\nfactory: log cut at the size cap\n"))
        self.assertTrue(data.endswith(b"a\nfactory: log cut at the size cap\n"))

    def test_an_empty_patch_has_nothing_to_test(self):
        self.patch(b"")
        result = self.run_tests()
        self.assertExit(result, 0)
        self.assertIn("empty patch (a questions result): nothing to test", result.err)
        self.assertFalse((self.work / "out" / "test.log").exists())

    def test_a_missing_or_broken_patch_fails_the_check(self):
        (self.work / "out" / "patch").unlink()
        result = self.run_tests()
        self.assertExit(result, 3)
        self.assertIn("out/patch is missing", result.err)
        self.patch(b"nonsense\n")
        result = self.run_tests()
        self.assertExit(result, 3)
        self.assertIn("the patch does not apply: ", result.err)
        self.assertEqual([p.name for p in self.work.iterdir() if p.name.startswith("factory-test-")], [])

    def test_a_missing_program_is_127(self):
        (self.bin / "make").unlink()
        result = self.run_tests(env={"PATH": str(self.tmp / "none") + ":" + self.git_only()})
        self.assertExit(result, 6)
        self.assertIn("attempt 2: exit 127", result.err)
        self.assertIn("factory: cannot start make: ", self.log())

    def git_only(self) -> str:
        """A folder with git and nothing else, so `make` is not found."""
        folder = self.tmp / "git-only"
        folder.mkdir()
        (folder / "git").symlink_to(shutil.which("git"))
        return str(folder)

    def test_trial_runs_the_repo_without_a_patch(self):
        (self.repo / "src").mkdir()
        (self.repo / "src" / "app.py").write_text("SAVED\n")
        (self.work / "out" / "patch").unlink()
        self.assertExit(self.run_tests("--trial"), 0)
        (self.repo / "src" / "app.py").write_text("no\n")
        self.assertExit(self.run_tests("--trial"), 6)

    def test_gates_of_the_command(self):
        result = self.run_tests(env={"FACTORY_GIT_TOKEN": "x"})
        self.assertExit(result, 1)
        self.assertIn("FACTORY_GIT_TOKEN must not be present in the test job", result.err)
        self.put("in/guard.json", guard("spec"))
        result = self.run_tests()
        self.assertExit(result, 1)
        self.assertIn("run-tests runs for build and test, not spec", result.err)
        self.put("in/guard.json", {"version": 1})
        result = self.run_tests()
        self.assertExit(result, 1)
        self.assertIn("in/guard.json is not valid", result.err)
        (self.work / "in" / "guard.json").unlink()
        self.assertExit(self.run_tests(), 1)
        (self.repo / ".factory" / "assessment.md").unlink()
        self.assertExit(self.run_tests(), 7)
