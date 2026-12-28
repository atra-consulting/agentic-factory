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
        self.assertEqual(rows[OWNERS], (False, f".factory/config.json, .factory/dod/build.md, {FACTORY_YML}, "
                                               f"{EVENTS_YML}, .github/CODEOWNERS"))
        self.assertFalse(rows[f"workflow {FACTORY_YML}"][0])
        first = next(n for n, x in enumerate(rendered("factory.yml").split("\n"), 1) if CHECKOUT in x)
        self.assertTrue(rows[f"workflow {FACTORY_YML}"][1].startswith(
            f"line {first} differs from the shipped template; line "))
        self.assertIn("action not pinned by commit SHA: actions/checkout@v7", rows[f"workflow {FACTORY_YML}"][1])
        out = self.doctor().out
        self.assertIn(f"FAIL  workflow {EVENTS_YML}: line 1 differs from the shipped template\n", out)
        self.assertIn(f"ok    workflow {EVENTS_YML}: warning: pull_request_target runs with secrets on outside code\n",
                      out)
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
        repos.make(self.repo, {**repos.HEALTHY, CONFIG: '{"build_paths": ["("]}'})
        self.assertCrash(self.doctor())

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

    def test_youtrack_checks_an_events_workflow_that_is_there(self):
        self.ready(repos.yt_config(slice_config()), **{EVENTS_YML: rendered("factory-events.yml") + "# own\n"})
        self.assertIn(f"FAIL  workflow {EVENTS_YML}: line ", self.doctor().out)

    def assertDiffers(self, path, text, line):
        repos.commit(self.repo, {path: text})
        self.assertIn(f"FAIL  workflow {path}: line {line} differs from the shipped template", self.doctor().out)

    def test_every_edit_of_a_factory_workflow_fails(self):
        self.ready()
        good = rendered("factory.yml")
        lines = good.split("\n")
        at = lambda start: next(n for n, line in enumerate(lines) if line.startswith(start))
        jobs, guard, top = at("jobs:"), at("  guard:"), at("permissions:")

        def edit(n, *new):
            return "\n".join(lines[:n] + list(new) + lines[n + 1:]), n + 1 + (new[0] == lines[n])

        for name, (text, line) in {
                "comment after jobs": edit(jobs, "jobs: # x"),
                "anchor": edit(guard, "  guard: &g"),
                "space before the colon": edit(guard, "  guard :"),
                "write-all": edit(top, "permissions: write-all"),
                "form feed": edit(guard, lines[guard] + "\f"),
                "trailing space": edit(guard, lines[guard] + " "),
                "local action": edit(guard, lines[guard], "    uses: ./x"),
                "secret": edit(guard, lines[guard], "    env: { X: ${{ Secrets.X }} }"),
                "added line": edit(guard, lines[guard], ""),
                "lone CR": edit(guard, lines[guard] + "\r    run : x"),
                "line separator": edit(guard, lines[guard] + "\u2028    x: 1"),
                "another checksum": edit(at("          echo '"), lines[at("          echo '")].replace("b" * 64,
                                                                                                        "c" * 64)),
                "another job limit": edit(at("    timeout-minutes:"), "    timeout-minutes: 26")}.items():
            with self.subTest(name):
                if name == "another checksum":  # the first use sets the value, the second differs
                    line = [n for n, x in enumerate(lines, 1) if "b" * 64 in x][1]
                self.assertDiffers(FACTORY_YML, text, line)
        self.assertDiffers(FACTORY_YML, good + "\n", len(lines) + 1)
        self.assertDiffers(FACTORY_YML, good.removesuffix("\n"), len(lines))
        repos.commit(self.repo, {FACTORY_YML: good.replace("\n", "\r\n")})
        self.assertEqual(self.rows()[f"workflow {FACTORY_YML}"], (True, ""))

    def test_a_secret_in_the_events_workflow_fails(self):
        self.ready()
        text = rendered("factory-events.yml").replace("          ACTOR:", "          T: ${{ secrets.X }}\n          ACTOR:")
        line = next(n for n, x in enumerate(text.split("\n"), 1) if "secrets.X" in x)
        self.assertDiffers(EVENTS_YML, text, line)

    def test_the_job_limit_follows_the_config(self):
        cfg = slice_config()
        cfg["caps"] = {"step_minutes": 30}
        self.ready(cfg)
        self.assertIn("differs from the shipped template", self.rows()[f"workflow {FACTORY_YML}"][1])
        longer = rendered("factory.yml").replace("timeout-minutes: 25", "timeout-minutes: 35")
        repos.commit(self.repo, {FACTORY_YML: longer})
        self.assertEqual(self.rows()[f"workflow {FACTORY_YML}"], (True, ""))

    def test_the_factory_workflow_needs_a_config(self):
        cfg = slice_config()
        cfg["surprise"] = 1
        self.ready(cfg)
        rows = self.rows()
        self.assertEqual(rows[f"workflow {FACTORY_YML}"],
                         (False, "the job limit needs a config that passes the schema"))
        self.assertEqual(rows[f"workflow {EVENTS_YML}"], (True, ""))

    def test_codeowners(self):
        self.ready(**{".github/CODEOWNERS": None})
        self.assertEqual(self.rows()["CODEOWNERS"], (False, "no CODEOWNERS file"))
        repos.commit(self.repo, {"docs/CODEOWNERS": "* @o\n"})
        self.assertEqual(self.rows()[OWNERS], (True, ""))
        repos.commit(self.repo, {".github/CODEOWNERS": ""})  # an empty file still wins
        self.assertEqual(self.rows()[OWNERS][0], False)

    def test_an_unreadable_codeowners_does_not_fall_through(self):
        big = "* @o\n" + "# x\n" * 250_000
        for name, path, content in (("latin", ".github/CODEOWNERS", b"\xff @o\n"),
                                    ("big", ".github/CODEOWNERS", big),
                                    ("folder", ".github/CODEOWNERS/x", "* @o\n")):
            with self.subTest(name):
                repo = self.tmp / name
                files = {**repos.HEALTHY, CONFIG: json.dumps(slice_config()), "CODEOWNERS": "* @o\n"}
                del files[".github/CODEOWNERS"]
                repos.make(repo, {**files, path: content})
                self.assertIn(f"FAIL  {OWNERS}: .github/CODEOWNERS is not a UTF-8 file of at most 1000000 bytes\n",
                              self.doctor(repo).out)

    def test_a_linked_codeowners_does_not_fall_through(self):
        self.ready(**{".github/CODEOWNERS": None, "CODEOWNERS": "* @o\n"})
        os.symlink("../CODEOWNERS", self.repo / ".github" / "CODEOWNERS")
        repos.commit(self.repo)
        self.assertEqual(self.rows()[OWNERS][0], False)

    def test_an_unsupported_codeowners_line(self):
        self.ready(**{".github/CODEOWNERS": "* @o\n# [x] !y \\ \u2028\n\r\n[Docs] @o\n"})
        self.assertEqual(self.rows()[OWNERS], (False, ".github/CODEOWNERS: line 4 is not supported"))

    def test_codeowners_needs_committed_files(self):
        self.ready(**{".github/CODEOWNERS": "/src/*.txt @o\n/src/a/ @o\n/.factory/config.json @o\n"
                                            "/.factory/dod/build.md @o\n/.github/workflows/factory*.yml @o\n"
                                            "/.github/CODEOWNERS @o\n",
                      "tests/test_x.py": "x\n", ".github/workflows/ci.yml": "on: push\n", "other/x": "x\n"})
        self.assertEqual(self.rows()[OWNERS], (False, ".factory/assessment.md, .factory/dod/intent.md, "
                                                      ".factory/dod/plan.md, .factory/dod/pr.md, "
                                                      ".factory/dod/spec.md"))
        repos.commit(self.repo, {".github/CODEOWNERS": "* @o\n/.factory/\n/.factory/* @o\n"})
        self.assertEqual(self.rows()[OWNERS], (False, ".factory/dod/build.md, .factory/dod/intent.md, "
                                                      ".factory/dod/plan.md, .factory/dod/pr.md, "
                                                      ".factory/dod/spec.md"))
        repos.commit(self.repo, {".github/CODEOWNERS": "* @o\n/tests/\n/.github/workflows/ci.yml\n"})
        self.assertEqual(self.rows()[OWNERS], (False, ".github/workflows/ci.yml, tests/test_app.py, tests/test_x.py"))

    def test_codeowners_and_invalid_build_paths(self):
        cfg = slice_config()
        cfg["build_paths"] = ["^src/(?=x)"]  # Python reads it, the shared subset does not
        self.ready(cfg, **{".github/CODEOWNERS": "* @o\n"})
        self.assertIn(f"FAIL  {OWNERS}: build_paths is not valid\n", self.doctor().out)

    def test_a_build_path_is_matched_in_its_normalized_form(self):
        owners = "/src/ @o\n/tests/ @o\n/.factory/ @o\n/.github/ @o\n"
        self.ready(**{".github/CODEOWNERS": owners})
        self.assertEqual(self.rows()[OWNERS], (True, ""))
        repos.add_entry(self.repo, "\uff33rc/x.py".encode())  # NFKC gives Src/x.py
        self.assertEqual(self.rows()[OWNERS], (False, "\uff33rc/x.py"))

    def test_a_youtrack_comment_authors_of_the_wrong_type(self):
        self.ready()
        for value in (5, True):
            with self.subTest(value):
                cfg = repos.yt_config(slice_config())
                cfg["tracker"]["comment_authors"] = value
                repos.commit(self.repo, {CONFIG: json.dumps(cfg)})
                self.assertIn("comment_authors", self.rows()["config schema"][1])

    def test_codeowners_work_limit(self):
        def deep(number):  # one walk of a rule costs a step for each part
            repos.add_entry(self.repo, b".factory/%d/" % number + b"a/" * 1500 + b"f")

        self.ready(**{".github/CODEOWNERS": "* @o\n" + "/b @o\n" * 100_000})
        for number in range(3):
            deep(number)
        self.assertEqual(self.rows()[OWNERS], (True, ""))
        deep(3)
        self.assertEqual(self.rows()[OWNERS],
                         (False, ".github/CODEOWNERS: more than 500000000 matching steps"))

    def test_a_config_that_is_no_object(self):
        self.ready()
        for text in ("[]", "[1]", "5", '"init"', "false", "null"):
            with self.subTest(text):
                repos.commit(self.repo, {CONFIG: text})
                rows = self.rows()
                self.assertEqual(rows["config"], (False, "not a JSON object"))
                self.assertEqual(rows["init completed (13.8)"], (False, "init block"))

    def test_a_config_section_of_the_wrong_type(self):
        self.ready()
        for key, value in (("tracker", "youtrack"), ("tracker", [{}]), ("git_host", 5), ("harness", "x"),
                           ("build_paths", 5), ("tracker", {"comment_authors": 5})):
            with self.subTest(key=key, value=value):
                repos.commit(self.repo, {CONFIG: json.dumps({**slice_config(), key: value})})
                self.assertFalse(self.rows()["config schema"][0])

    def test_blank_lines_do_not_slow_the_lint(self):
        text = rendered("factory.yml").replace("  guard:\n", "  guard:\n" + "\n" * 200_000)
        self.ready(**{FACTORY_YML: text})
        passed, detail = self.rows()[f"workflow {FACTORY_YML}"]  # the harness timeout bounds the run
        self.assertFalse(passed)
        self.assertNotIn("environment", detail)

    def test_an_empty_definition_of_done(self):
        self.ready(**{".factory/dod/pr.md": ""})
        self.assertFalse(self.rows()["definition-of-done files"][0])


class CodeownersTest(unittest.TestCase):
    PATHS = [".factory/config.json", "src/x.py", "src/a/b.py", "docs/x.md", "a/docs/y/z.md", "apps/w", "x/logs/1"]

    def test_matching(self):
        no, yes = False, True
        cases = {
            "* @all\n/docs/ @docs\n.factory/ @ops\n": [yes] * 7,
            "* @a\n.factory/\n": [no, yes, yes, yes, yes, yes, yes],
            "/src/ @a\n": [no, yes, yes, no, no, no, no],
            "src/* @a\n": [no, yes, no, no, no, no, no],
            "docs/* @a\n": [no, no, no, yes, no, no, no],
            "docs/ @a\n": [no, no, no, yes, yes, no, no],
            "docs @a\n": [no, no, no, yes, yes, no, no],
            "/docs @a\n": [no, no, no, yes, no, no, no],
            "apps/ @a\n": [no, no, no, no, no, yes, no],
            "**/logs @a\n": [no, no, no, no, no, no, yes],
            "a/**/z.md @a\n": [no, no, no, no, yes, no, no],
            "src/**/x.py @a\n": [no, yes, no, no, no, no, no],
            "src/** @a\n": [no, yes, yes, no, no, no, no],
            "*.py @a # @b\n": [no, yes, yes, no, no, no, no],
            "src/?.py @a\n": [no, yes, no, no, no, no, no],
            "s?? @a\n": [no] * 7,  # a wildcard names a file only
            "* @a\ns??\n": [yes, no, no, yes, yes, yes, yes],  # without owner it names folders too
            "* @a\n*.py nobody\n": [yes, no, no, yes, yes, yes, yes],
            "* @a b@c.example\n": [yes] * 7,
            "* @org/team-1.x @u_x\r\n": [yes] * 7,
            "* @a owner\n": [no] * 7,
            "* owner\n": [no] * 7,
            "* @\n": [no] * 7,
            "*\t@a\n": [yes] * 7,
            "**" + "/*" * 40 + "/nothing @a\n" + "a*" * 2000 + "b @a\n": [no] * 7,  # no backtracking
        }
        answers = probe([{"op": "codeowners_cover", "text": t, "paths": self.PATHS} for t in cases])
        for (text, want), answer in zip(cases.items(), answers):
            with self.subTest(text[:60]):
                self.assertEqual(answer.get("ok"), want, answer)

    def test_unsupported(self):
        cases = ["!x @a", "[x] @a", "a\\ b @a", "a**/x @a", "x** @a", "/ @a", "a//b @a", "x\u00a0@a",
                 "x @a\u2028* @b", "x @a\fy", "x\r\r\n", "x\x00 @a"]
        answers = probe([{"op": "codeowners_cover", "text": "* @o\n" + t, "paths": ["x"]} for t in cases])
        for text, answer in zip(cases, answers):
            with self.subTest(text):
                self.assertEqual(answer, {"error": "line 2 is not supported"})


if __name__ == "__main__":
    unittest.main()
