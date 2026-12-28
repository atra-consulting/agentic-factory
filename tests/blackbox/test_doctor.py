"""Port ticket #41: `factory doctor` on committed files."""

import json
import os
import subprocess
import unittest

from . import repos
from .harness import ROOT, BlackBoxTest, probe, slice_config
from .test_workflow import CHECKOUT, VALUES

DOD = {f".factory/dod/{p.name}": p.read_text(encoding="utf-8")
       for p in sorted((ROOT / "factory" / "defaults" / "dod").glob("*.md"))}
CANNOT = "cannot verify here: needs the host or tracker API (13.3)"
HOST_ONLY = [
    "Required factory status, project checks and code-owner review on the default branch",
    "No repo or org secrets outside default-branch-only environments; read-only default workflow token",
    "Stale-approval dismissal and approval of the most recent push",
    "Egress from the agent, test and project jobs on factory branches is closed, behind the proxy",
    "Each spec and plan approver has triage access",
    "The bot ID matches the tracker's whoami",
    "Harness and framework versions in the images match the pins",
]
CONFIG = ".factory/config.json"
FACTORY_YML = ".github/workflows/factory.yml"
EVENTS_YML = ".github/workflows/factory-events.yml"
OWNERS = "CODEOWNERS covers code, .factory/, CI files and itself"


def rendered(name):
    return probe([{"op": "workflow_render", "name": name, "values": VALUES}])[0]["ok"]


class DoctorTest(BlackBoxTest):
    def ready(self, cfg=None, **change):
        files = {**repos.HEALTHY, CONFIG: json.dumps(cfg or slice_config()), ".factory/assessment.md": "# A\n",
                 FACTORY_YML: rendered("factory.yml"), EVENTS_YML: rendered("factory-events.yml"), **DOD, **change}
        repos.make(self.repo, {k: v for k, v in files.items() if v is not None})

    def doctor(self, repo=None):
        return self.factory("--repo", str(repo or self.repo), "doctor")

    def rows(self):
        """Check name -> (passed, detail), from the printed lines."""
        result = self.doctor()
        self.assertExit(result, 3)  # the host checks always fail
        self.assertEqual(result.err, "")
        out = {}
        for line in result.out.splitlines()[:-1]:
            check, _, detail = line[6:].partition(": ")
            out[check] = (line.startswith("ok    "), detail)
        return out

    def assertCrash(self, result):
        self.assertExit(result, 1)
        self.assertEqual(result.out, "")
        self.assertTrue(result.err)

    def test_a_ready_project(self):
        self.ready()
        result = self.doctor()
        self.assertExit(result, 3)
        passed = ["config schema", "forbidden lists present", "spec and plan approvers set", "enabled",
                  "init completed (13.8)", "no assessment blocker (13.6)", "definition-of-done files", OWNERS,
                  f"workflow {FACTORY_YML}", f"workflow {EVENTS_YML}"]
        self.assertEqual(result.out, "".join(f"ok    {c}\n" for c in passed) +
                         "".join(f"FAIL  {c}: {CANNOT}\n" for c in HOST_ONLY) + "7 check(s) failed.\n")

    def test_finds_problems(self):
        self.ready(**{".github/CODEOWNERS": "/src/ @owner\n", ".factory/assessment.md": None,
                      FACTORY_YML: rendered("factory.yml").replace(CHECKOUT, "actions/checkout@v7", 1),
                      EVENTS_YML: "on: pull_request_target\n", ".factory/dod/spec.md": "nonsense line\n",
                      ".factory/dod/plan.md": None})
        rows = self.rows()
        self.assertEqual(rows["init completed (13.8)"], (False, ".factory/assessment.md"))
        self.assertEqual(rows[OWNERS], (False, ".factory/config.json, .github/workflows/factory.yml, "
                                               ".github/CODEOWNERS"))
        self.assertFalse(rows[f"workflow {FACTORY_YML}"][0])
        self.assertIn("action not pinned by commit SHA: actions/checkout@v7", rows[f"workflow {FACTORY_YML}"][1])
        self.assertEqual(rows[f"workflow {EVENTS_YML}"],
                         (True, "warning: pull_request_target runs with secrets on outside code"))
        self.assertFalse(rows["definition-of-done files"][0])
        self.assertIn("plan.md missing", rows["definition-of-done files"][1])

    def test_config_rows(self):
        cfg = slice_config()
        cfg["gates"]["spec_approvers"] = cfg["gates"]["plan_approvers"] = None
        cfg["enabled"], cfg["test_command"], cfg["build_paths"] = False, None, None
        cfg["harness"]["model"] = None
        self.ready(cfg)
        rows = self.rows()
        self.assertEqual(rows["spec and plan approvers set"], (False, "spec_approvers, plan_approvers"))
        self.assertEqual(rows["enabled"], (False, "enabled is not true"))
        self.assertEqual(rows["no assessment blocker (13.6)"], (False, "No build paths.; No test command."))
        self.assertIn("null values: ", rows["init completed (13.8)"][1])

    def test_a_schema_problem(self):
        cfg = slice_config()
        cfg["surprise"] = 1
        self.ready(cfg)
        rows = self.rows()
        self.assertFalse(rows["config schema"][0])
        self.assertIn("surprise", rows["config schema"][1])
        self.assertNotIn("forbidden lists present", rows)

    def test_no_config_or_no_json(self):
        self.ready(**{CONFIG: None})
        rows = self.rows()
        self.assertEqual(rows["config"], (False, "no committed .factory/config.json"))
        self.assertEqual(rows["init completed (13.8)"], (False, "init block"))
        repos.commit(self.repo, {CONFIG: "{"})
        self.assertEqual(self.rows()["config"], (False, "not JSON"))

    def test_a_null_config_has_no_config_row(self):
        self.ready(**{CONFIG: "null"})
        rows = self.rows()
        self.assertNotIn("config", rows)
        self.assertNotIn("enabled", rows)
        self.assertNotIn("no assessment blocker (13.6)", rows)
        self.assertEqual(rows["init completed (13.8)"], (False, "init block"))

    def test_a_build_path_outside_the_shared_subset_is_reported(self):
        cfg = slice_config()
        cfg["build_paths"] = ["^src/(?!x)", "^tests/"]
        self.ready(cfg)
        rows = self.rows()
        self.assertFalse(rows["config schema"][0])
        self.assertIn("build_paths", rows["config schema"][1])
        self.assertIn("no assessment blocker (13.6)", rows)

    def test_a_build_path_nobody_can_read_crashes(self):
        cfg = slice_config()
        cfg["build_paths"] = ["src/**"]
        self.ready(cfg)
        self.assertExit(self.doctor(), 1)

    def test_a_lone_surrogate_in_a_key_is_not_json(self):
        cfg = slice_config()
        cfg["\ud800"] = 1
        self.ready(cfg)
        self.assertEqual(self.rows()["config"], (False, "not JSON"))

    def test_repo_text_makes_no_new_line(self):
        cfg = slice_config()
        cfg["x\nok    forged\x1b\u2028"] = 1
        self.ready(cfg)
        result = self.doctor()
        self.assertExit(result, 3)
        self.assertIn("x\\u000aok    forged\\u001b\\u2028", result.out)
        for line in result.out.splitlines()[:-1]:
            self.assertRegex(line, "^(ok  |FAIL)  ")
        self.assertNotIn("\x1b", result.out)

    def test_a_committed_config_that_cannot_be_read(self):
        big = json.dumps(slice_config()) + " " * 1_000_000
        for name, content, detail in (
                ("too-large", big, "the committed config is over 1000000 bytes"),
                ("not-utf8", b"\xff", "the committed config is not UTF-8"),
                ("twice", '{"version": 1, "version": 1}', "not JSON")):
            with self.subTest(name):
                repo = self.tmp / name
                repos.make(repo, {**repos.HEALTHY, CONFIG: content})
                result = self.doctor(repo)
                self.assertExit(result, 3)
                self.assertIn(f"FAIL  config: {detail}\n", result.out)

    def test_a_closed_pipe_is_an_exit_code_not_a_signal(self):
        self.ready()
        command, env = self.command(("--repo", str(self.repo), "doctor"), None)
        read, write = os.pipe()
        os.close(read)
        self.addCleanup(os.close, write)
        done = subprocess.run(command, cwd=self.tmp, env=env, stdin=subprocess.DEVNULL, stdout=write,
                              stderr=subprocess.PIPE, timeout=60, check=False)
        self.assertIn(done.returncode, (1, 120), done.stderr)  # Python fails at its last flush

    def test_shapes_that_crash(self):
        for name, text in (("a list", "[]"), ("a number", "1"), ("tracker text", '{"tracker": "x"}'),
                           ("bad regex", '{"build_paths": ["("]}')):
            with self.subTest(name):
                repo = self.tmp / name.replace(" ", "-")
                repos.make(repo, {**repos.HEALTHY, CONFIG: text})
                self.assertCrash(self.doctor(repo))

    def test_a_folder_that_is_no_repo(self):
        self.assertCrash(self.doctor())

    def test_reads_the_commit_not_the_work_tree(self):
        self.ready()
        (self.repo / CONFIG).write_text("{broken")
        self.assertEqual(self.rows()["config schema"], (True, ""))

    def test_youtrack_needs_no_events_workflow(self):
        self.ready(repos.yt_config(slice_config()), **{EVENTS_YML: None})
        rows = self.rows()
        self.assertEqual(rows["config schema"], (True, ""))
        self.assertNotIn(f"workflow {EVENTS_YML}", rows)
        self.assertTrue(rows[f"workflow {FACTORY_YML}"][0])
        self.assertFalse(any("triage access" in name for name in rows))

    def test_codeowners(self):
        self.ready(**{".github/CODEOWNERS": None})
        self.assertEqual(self.rows()["CODEOWNERS"], (False, "no CODEOWNERS file"))
        repos.commit(self.repo, {"docs/CODEOWNERS": "* @o\n"})
        self.assertEqual(self.rows()[OWNERS], (True, ""))
        repos.commit(self.repo, {".github/CODEOWNERS": ""})  # an empty file still wins
        self.assertEqual(self.rows()[OWNERS][0], False)

    def test_an_unreadable_codeowners_falls_through(self):  # gaps that Python has
        self.ready(**{".github/CODEOWNERS": b"\xff @o\n", "CODEOWNERS": "* @o\n"})
        self.assertEqual(self.rows()[OWNERS], (True, ""))
        (self.repo / ".github" / "CODEOWNERS").unlink()
        os.symlink("../CODEOWNERS", self.repo / ".github" / "CODEOWNERS")
        repos.commit(self.repo)
        self.assertEqual(self.rows()[OWNERS], (True, ""))

    def test_an_empty_definition_of_done(self):
        self.ready(**{".factory/dod/pr.md": ""})
        self.assertFalse(self.rows()["definition-of-done files"][0])


class CodeownersTest(unittest.TestCase):
    def test_matching(self):
        paths = [".factory/config.json", "src/x.py", "src/a/b.py", ".github/workflows/factory.yml", "a/[x]"]
        cases = {
            "* @all\n/docs/ @docs\n.factory/ @ops\n": [True, True, True, True, True],
            "/src/ @a\n": [False, True, True, False, False],
            "* @a\n.factory/\n": [False, True, True, True, True],
            "src/*.py @a\n": [False, True, True, False, False],
            "*.py @a # @b\n": [False, True, True, False, False],
            "a/[x] @a\n": [False, False, False, False, False],
            "a/[[]x] @a\n": [False, False, False, False, True],
            "[!s]* @a\n": [True, True, True, True, True],  # also the base name
            "config.json @a\n": [True, False, False, False, False],
            ".github/ @a\u2028* # x\n": [False] * 5,  # U+2028 ends a line: `*` has no owner
        }
        answers = probe([{"op": "codeowners_cover", "text": t, "paths": paths} for t in cases])
        for (text, want), answer in zip(cases.items(), answers):
            with self.subTest(text):
                self.assertEqual(answer["ok"], want)


if __name__ == "__main__":
    unittest.main()
