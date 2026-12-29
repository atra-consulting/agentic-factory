"""scripts/check.sh: every step runs, and any failing step fails the script.

Stub `python3`, `go` and `gofmt` log their calls. No real check runs here.
"""

import os
import re
import shlex
import subprocess
import sys
import tempfile
import unittest
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]
SCRIPT = ROOT / "scripts" / "check.sh"

STUB = """#!/bin/sh
tool=${0##*/}
call="$tool $*"
[ "$tool" = python3 ] && call="$call under=${FACTORY_UNDER_TEST:+set} probe=${FACTORY_PROBE:+set}"
echo "$call" >> "$STUB_LOG"
if [ "$tool" = gofmt ] && [ -n "$STUB_UNFORMATTED" ]; then echo "$STUB_UNFORMATTED"; fi
if [ -n "$STUB_FAIL" ]; then
  case "$call" in *"$STUB_FAIL"*) exit 1 ;; esac
fi
exit 0
"""


@unittest.skipIf(sys.platform == "win32", "needs a POSIX shell")
class CheckScript(unittest.TestCase):
    def run_script(self, *args, fail="", unformatted=""):
        with tempfile.TemporaryDirectory() as tmp:
            for name in ("python3", "go", "gofmt"):
                stub = Path(tmp) / name
                stub.write_text(STUB)
                stub.chmod(0o755)
            log = Path(tmp) / "calls"
            log.touch()
            env = {
                "PATH": f"{tmp}{os.pathsep}/usr/bin{os.pathsep}/bin",
                "STUB_LOG": str(log),
                "STUB_FAIL": fail,
                "STUB_UNFORMATTED": unformatted,
                "FACTORY_UNDER_TEST": "leftover",
                "FACTORY_PROBE": "leftover",
            }
            done = subprocess.run([str(SCRIPT), *args], cwd=tmp, env=env,
                                  capture_output=True, text=True, timeout=60)
            return done.returncode, log.read_text().splitlines()

    def test_all_runs_every_step(self):
        code, calls = self.run_script()
        self.assertEqual(code, 0)
        text = "\n".join(calls)
        for step in ("gofmt -l .", "go vet ./...", "go test -count=1 ./...", "./cmd/factory\n",
                     "./cmd/factory-probe", "-p test_parity.py under=set probe=set"):
            self.assertIn(step, text)
        # The Python program's own run sees no leftover variable.
        self.assertEqual(calls[0], "python3 -I -m unittest discover -s tests -t . under= probe=")

    def test_every_listed_module_runs(self):
        listed = re.search(r"^GO_MODULES=\((.*)\)$", SCRIPT.read_text(), re.MULTILINE)
        modules = shlex.split(listed.group(1))
        # A floor, not a second copy of the list: ports only add modules.
        self.assertGreaterEqual(len(set(modules)), 6)
        _, calls = self.run_script("go")
        ran = [call.split(" -p ")[1].split(".py ")[0] for call in calls if " -p " in call]
        self.assertEqual(ran, modules)

    def test_modes_run_only_their_steps(self):
        code, calls = self.run_script("python")
        self.assertEqual((code, len(calls)), (0, 1))
        code, calls = self.run_script("go")
        self.assertEqual(code, 0)
        self.assertNotIn("discover -s tests -t . under=", "\n".join(calls))

    def test_each_failing_step_fails_the_script(self):
        for step in ("-t . under= ", "gofmt -l", "go vet", "go test", "./cmd/factory-probe",
                     "-p test_version.py", "-p test_connections.py"):
            with self.subTest(step=step):
                code, calls = self.run_script(fail=step)
                self.assertNotEqual(code, 0)
                self.assertIn(step, calls[-1])  # nothing runs after the failure

    def test_unformatted_go_file_fails(self):
        code, calls = self.run_script("go", unformatted="internal/x.go")
        self.assertEqual(code, 1)
        self.assertEqual(calls, ["gofmt -l ."])

    def test_unknown_argument_runs_nothing(self):
        for args in (["pyhton"], [""], ["go", "python"]):
            with self.subTest(args=args):
                code, calls = self.run_script(*args)
                self.assertEqual((code, calls), (1, []))

    def test_ci_uses_the_script_and_holds_no_module_list(self):
        workflow = (ROOT / ".github" / "workflows" / "test.yml").read_text()
        self.assertIn("run: scripts/check.sh python", workflow)
        self.assertIn("run: scripts/check.sh go", workflow)
        self.assertNotIn("FACTORY_UNDER_TEST", workflow)


if __name__ == "__main__":
    unittest.main()
