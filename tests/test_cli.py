import contextlib
import io
import json
import subprocess
import sys
import tempfile
import unittest
from pathlib import Path

from factory import cli
from factory.exits import Exit
from tests.helpers import ROOT, TempRepo, slice_config


def run(*argv):
    out, err = io.StringIO(), io.StringIO()
    code = None
    with contextlib.redirect_stderr(err):
        try:
            code = cli.run(list(argv), out=out, err=err)
        except SystemExit as exc:
            code = exc.code
    return code, out.getvalue(), err.getvalue()


class ConfigCommandTest(unittest.TestCase):
    def test_validate_ok(self):
        with TempRepo(slice_config()) as repo:
            code, out, _ = run("--repo", str(repo), "config", "validate")
        self.assertEqual(code, Exit.OK)
        self.assertIn("ok:", out)

    def test_validate_problem_names_key_path(self):
        cfg = slice_config()
        cfg["gates"]["plan_approvers"] = "everyone"
        with TempRepo(cfg) as repo:
            code, out, _ = run("--repo", str(repo), "config", "validate")
        self.assertEqual(code, Exit.CONFIG_INVALID)
        self.assertIn("gates.plan_approvers:", out)

    def test_validate_json(self):
        cfg = slice_config()
        cfg["surprise"] = True
        with TempRepo(cfg) as repo:
            code, out, _ = run("--repo", str(repo), "config", "validate", "--json")
        self.assertEqual(code, Exit.CONFIG_INVALID)
        data = json.loads(out)
        self.assertFalse(data["ok"])
        self.assertEqual(data["problems"][0]["path"], "surprise")

    def test_validate_missing_or_broken_file(self):
        with TempRepo(None) as repo:
            self.assertEqual(run("--repo", str(repo), "config", "validate")[0], Exit.CONFIG_INVALID)
        with TempRepo(raw='{"version": 1, "version": 1}') as repo:
            code, _, err = run("--repo", str(repo), "config", "validate")
        self.assertEqual(code, Exit.CONFIG_INVALID)
        self.assertIn("duplicate key", err)

    def test_show_plain_and_json(self):
        with TempRepo(slice_config()) as repo:
            code, out, _ = run("--repo", str(repo), "config", "show")
            self.assertEqual(code, Exit.OK)
            self.assertIn('tracker.type = "github-issues"', out)
            code, out, _ = run("--repo", str(repo), "config", "show", "--json")
            self.assertEqual(json.loads(out), slice_config())

    def test_show_effective_names_sources(self):
        with TempRepo(slice_config()) as repo:
            code, out, _ = run("--repo", str(repo), "config", "show", "--effective", "--json")
        rows = {r["key"]: r for r in json.loads(out)}
        self.assertEqual(rows["artifacts.tag"]["source"], "default")
        self.assertEqual(rows["tracker.type"]["source"], "file")
        self.assertEqual(rows["frameworks.openspec.doc_paths"]["source"], "framework block (shipped)")

    def test_crash_inputs_exit_4_or_7(self):
        cfg = slice_config()
        cfg["forbidden_env"] = ["abc"]
        with TempRepo(cfg) as repo:
            self.assertEqual(run("--repo", str(repo), "config", "show", "--effective")[0], Exit.CONFIG_INVALID)
            self.assertEqual(run("--repo", str(repo), "config", "validate")[0], Exit.CONFIG_INVALID)
        cfg = slice_config()
        cfg["build_paths"] = ["a{4294967296}"]
        with TempRepo(cfg) as repo:
            self.assertEqual(run("--repo", str(repo), "config", "validate")[0], Exit.CONFIG_INVALID)
            code, _, err = run("--repo", str(repo), "guard")
        self.assertEqual(code, Exit.INIT_INCOMPLETE)
        self.assertEqual(len(err.strip().splitlines()), 1)
        with TempRepo(raw='{"\\ud800": 1}') as repo:
            self.assertEqual(run("--repo", str(repo), "config", "validate")[0], Exit.CONFIG_INVALID)
        with TempRepo(slice_config()) as repo:
            (repo / ".factory" / "dod" / "pr.md").write_text("- [auto] max-chars \u00b2\n", encoding="utf-8")
            self.assertEqual(run("--repo", str(repo), "config", "validate")[0], Exit.CONFIG_INVALID)

    def test_show_effective_on_non_object(self):
        with TempRepo(raw="[1, 2]") as repo:
            self.assertEqual(run("--repo", str(repo), "config", "show", "--effective")[0], Exit.CONFIG_INVALID)


class InitGateTest(unittest.TestCase):
    def test_cloud_command_needs_init(self):
        with TempRepo(slice_config(), assessment=False) as repo:
            code, _, err = run("--repo", str(repo), "guard")
        self.assertEqual(code, Exit.INIT_INCOMPLETE)
        self.assertIn("assessment.md", err)

    def test_init_doctor_config_skip_the_check(self):
        with TempRepo(None, dod=False, assessment=False) as repo:
            for argv in (("init", "--scan"), ("doctor",), ("config", "framework", "status")):
                code, _, err = run("--repo", str(repo), *argv)
                self.assertNotEqual(code, Exit.INIT_INCOMPLETE, argv)
                self.assertNotIn("init is not complete", err)

    def test_not_built_after_init(self):
        with TempRepo(slice_config()) as repo:
            code, _, err = run("--repo", str(repo), "publish", "--local")
        self.assertEqual(code, Exit.CRASH)
        self.assertIn("local mode", err)

    def test_every_command_has_an_entry(self):
        built = ("guard", "fetch", "agent", "check", "run-tests", "init", "doctor")
        for name in built:
            self.assertNotIn(name, cli.NOT_BUILT)
        for name in ("publish", "answer", "assess", "refine", "intent", "spec", "plan", "build", "test"):
            self.assertIn(name, cli.NOT_BUILT)


class UsageTest(unittest.TestCase):
    def test_usage_error_exits_1_not_2(self):
        self.assertEqual(run("no-such-command")[0], Exit.CRASH)
        self.assertEqual(run("config")[0], Exit.CRASH)
        self.assertEqual(run("publish", "--local", "--failure")[0], Exit.CRASH)


class PyzTest(unittest.TestCase):
    def test_build_is_reproducible_and_runs(self):
        with tempfile.TemporaryDirectory() as tmp:
            hashes = []
            for i in range(2):
                out = Path(tmp) / f"f{i}.pyz"
                res = subprocess.run([sys.executable, "-I", str(ROOT / "scripts" / "build_pyz.py"),
                                      "--out", str(out)], capture_output=True, text=True, check=True)
                hashes.append(res.stdout.split()[0])
            self.assertEqual(hashes[0], hashes[1])
            with TempRepo(slice_config()) as repo:
                res = subprocess.run([sys.executable, "-I", str(Path(tmp) / "f0.pyz"), "--repo", str(repo),
                                      "config", "validate"], capture_output=True, text=True)
            self.assertEqual(res.returncode, 0, res.stdout + res.stderr)


if __name__ == "__main__":
    unittest.main()
