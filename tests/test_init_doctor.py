"""`factory init`, the assessment, the blob reader, and `factory doctor`, on real temp repos."""

import io
import json
import os
import re
import shutil
import tempfile
import unittest
from pathlib import Path
from unittest import mock

from factory import assess, cli, doctor, init_cmd, repoblob, workflow
from factory.exits import Exit, FactoryExit
from factory.repoblob import Blobs, head_commit, remote_repo
from tests.helpers import DOD_DEFAULTS, slice_config
from tests.test_gitrepo import HAS_GIT, git
from tests.test_workflow import VALUES

ANSWERS = {
    "tickets": "", "keys": "", "bot": "41898282", "Gate 1": "users:1001,1002", "code (owner": "",
    "default branch": "", "Claude Code version": "2.1.353", "model": "claude-opus-5-5", "tests": "",
    "paths may a build": "", "intents": "users:1001", "specs": "users:1001,1003", "plans": "users:1002,1004",
}


def answer(prompt: str) -> str:
    for key, value in ANSWERS.items():
        if key in prompt:
            return value + "\n"
    raise AssertionError(f"unexpected question: {prompt}")


@unittest.skipUnless(HAS_GIT, "git is not installed")
class RepoCase(unittest.TestCase):
    def setUp(self):
        self.tmp = Path(tempfile.mkdtemp())
        self.addCleanup(shutil.rmtree, self.tmp)
        self.repo = self.tmp / "repo"
        self.home = self.tmp / "home"
        self.home.mkdir()
        self.repo.mkdir()
        git(self.repo, "init", "-q", "-b", "main")
        git(self.repo, "remote", "add", "origin", "https://user:secret@github.com/example-org/app.git")
        self.write({"Makefile": "test:\n\tpython3 -m unittest\n", "src/app.py": "print(1)\n",
                    "tests/test_app.py": "import unittest\n", "pyproject.toml": "[project]\n", "uv.lock": "x\n",
                    "ruff.toml": "\n", ".github/workflows/ci.yml": "on: push\n", "README.md": "# App\n",
                    ".github/CODEOWNERS": "* @owner\n"})
        self.commit()

    def write(self, files):
        for rel, text in files.items():
            p = self.repo / rel
            p.parent.mkdir(parents=True, exist_ok=True)
            p.write_text(text)

    def commit(self, msg="c"):
        git(self.repo, "add", "-A")
        git(self.repo, "commit", "-q", "-m", msg)


class BlobsTest(RepoCase):
    def test_reads_committed_files_only(self):
        (self.repo / "untracked.txt").write_text("x")
        os.symlink("/etc/passwd", self.repo / "link")
        self.commit()
        with Blobs(self.repo) as b:
            paths = {e.path for e in b.files()}
            self.assertIn("src/app.py", paths)
            self.assertNotIn("link", paths)  # symlinks are listed, never read as files
            self.assertIn("link", {e.path for e in b.entries if e.mode == "120000"})
            self.assertIsNone(b.read("link"))
            self.assertEqual(b.read_text("README.md"), "# App\n")
        self.assertEqual(remote_repo(self.repo), "example-org/app")  # no credentials kept

    def test_a_stopped_listing_leaves_no_temp_folder(self):
        temp = self.tmp / "temp"
        temp.mkdir()
        with mock.patch.object(tempfile, "tempdir", str(temp)), mock.patch.object(repoblob, "MAX_RECORDS", 1):
            with self.assertRaises(FactoryExit):
                Blobs(self.repo)
        self.assertEqual(list(temp.iterdir()), [])

    def test_repo_config_and_hooks_do_not_load(self):
        hook = self.repo / ".git" / "hooks" / "post-checkout"
        hook.write_text("#!/bin/sh\ntouch " + str(self.tmp / "pwned") + "\n")
        hook.chmod(0o755)
        git(self.repo, "config", "core.fsmonitor", f"touch {self.tmp / 'pwned2'}")
        with Blobs(self.repo) as b:
            b.read("README.md")
        self.assertFalse((self.tmp / "pwned").exists())
        self.assertFalse((self.tmp / "pwned2").exists())

    def test_head_from_packed_refs(self):
        sha = head_commit(self.repo)
        git(self.repo, "pack-refs", "--all")
        self.assertEqual(head_commit(self.repo), sha)


class BuildMatchTest(RepoCase):
    def test_matching_that_backtracks_stops(self):
        git(self.repo, "init", "-q", "-b", "main")
        git(self.repo, "commit", "-q", "--allow-empty", "-m", "c")
        with mock.patch.object(repoblob, "BUILD_SECONDS", 1), Blobs(self.repo) as blobs:
            slow = re.compile("^(a+)+$").search
            self.assertEqual(blobs.build_matches(["a", "b"], slow), {"a"})
            self.assertLess(blobs.build_seconds, 1)  # all calls of one run share the limit
            with self.assertRaises(FactoryExit) as caught:
                blobs.build_matches(["a" * 40 + "!"], slow)
        self.assertEqual(caught.exception.code, Exit.CRASH)
        self.assertEqual(str(caught.exception), "build_paths: matching takes more than 1 seconds")


class AssessTest(RepoCase):
    def findings(self, cfg=None):
        with Blobs(self.repo) as b:
            return assess.assess(b, cfg if cfg is not None else slice_config())

    def test_healthy_repo(self):
        f = self.findings()
        self.assertEqual(assess.blockers(f), [])
        texts = {x.text for x in f if x.level == "gap"}
        self.assertEqual(texts, {"The factory run loads no instruction file: bare mode skips CLAUDE.md (9.3)."})

    def test_rules(self):
        self.write({"AGENTS.md": "rules\n", "CLAUDE.md": "x\n" * 210, ".specify/a": "x", "openspec/changes/1/a.md": "x",
                    "conf/key.txt": "ghp_" + "a" * 36 + "\n",
                    ".claude/settings.json": '{"permissions": {"defaultMode": "bypassPermissions"}}'})
        os.remove(self.repo / "uv.lock")
        self.commit()
        cfg = slice_config()
        cfg["test_command"] = None
        f = self.findings(cfg)
        got = {(x.level, x.path, x.text.split(":")[0].split(";")[0]) for x in f}
        for want in (("blocker", "-", "No test command."), ("blocker", ".claude/settings.json",
                                                             "Harness config that the 12.8 scan rejects"),
                     ("gap", "AGENTS.md", "Claude Code skips it"), ("gap", "CLAUDE.md", "210 lines"),
                     ("gap", ".specify/", "Spec Kit artifacts found"), ("gap", "-", "Build files but no lockfile."),
                     ("gap", "-", "Artifacts of two or more frameworks"), ("gap", "conf/key.txt", "Matches a secret pattern. Value not shown.")):
            self.assertIn(want, got)
        report = assess.report(f)
        self.assertTrue(report.splitlines()[2].startswith("blockers: 2  gaps: "))
        self.assertNotIn("ghp_", report)

    def test_report_is_deterministic(self):
        self.assertEqual(assess.report(self.findings()), assess.report(self.findings()))

    def test_escapes_paths(self):
        self.assertEqual(assess.escape("a\u202eb`c"), "a\\u202eb\\u0060c")


class InitTest(RepoCase):
    def call(self, *argv, ask=answer):
        out, err = io.StringIO(), io.StringIO()
        scan, apply_hash = "--scan" in argv, (argv[argv.index("--apply") + 1] if "--apply" in argv else None)
        try:
            code = cli.cmd_init(self.repo, scan, apply_hash, False, {"HOME": str(self.home)}, out, err, ask=ask)
        except FactoryExit as exc:
            code = exc.code
            err.write(str(exc))
        return code, out.getvalue(), err.getvalue()

    def hash_from(self, text):
        return text.rsplit("factory init --apply ", 1)[1].split()[0]

    def test_scan_asks_nothing(self):
        code, out, _ = self.call("--scan", ask=None)
        self.assertEqual(code, Exit.OK)
        self.assertIn("blockers: 0", out)

    def test_ask_then_apply(self):
        code, out, err = self.call()
        self.assertEqual(code, Exit.OK, err)
        self.assertIn("+++ b/.factory/config.json", out)
        self.assertFalse((self.repo / ".factory").exists())  # nothing written before --apply
        code, out, err = self.call("--apply", self.hash_from(out))
        self.assertEqual(code, Exit.OK, err)
        cfg = json.loads((self.repo / ".factory" / "config.json").read_text())
        self.assertIs(cfg["enabled"], False)
        self.assertEqual(cfg["tracker"]["repo"], "example-org/app")
        self.assertEqual(cfg["test_command"], "make test")
        self.assertEqual(cfg["build_paths"], ["^src/", "^tests/"])
        self.assertIn("init", cfg)
        self.assertEqual(len(list((self.repo / ".factory" / "dod").iterdir())), 6)
        self.assertTrue((self.repo / ".factory" / "assessment.md").is_file())

    def test_unknown_answers_leave_nulls_and_no_init_block(self):
        global ANSWERS
        saved = dict(ANSWERS)
        ANSWERS["bot"] = "?"
        try:
            code, out, _ = self.call()
            self.assertIn("Not known yet (1): tracker.bot_account_id", out)
            self.call("--apply", self.hash_from(out))
        finally:
            ANSWERS.clear()
            ANSWERS.update(saved)
        cfg = json.loads((self.repo / ".factory" / "config.json").read_text())
        self.assertIsNone(cfg["tracker"]["bot_account_id"])
        self.assertNotIn("init", cfg)

    def test_apply_refuses_changes(self):
        _, out, _ = self.call()
        h = self.hash_from(out)
        self.assertEqual(self.call("--apply", "0" * 16)[0], Exit.REFUSED)
        (self.repo / ".factory").mkdir()
        (self.repo / ".factory" / "assessment.md").write_text("edited meanwhile\n")
        self.assertEqual(self.call("--apply", h)[0], Exit.REFUSED)
        (self.repo / ".factory" / "assessment.md").unlink()
        self.write({"new.txt": "x"})
        self.commit()
        self.assertEqual(self.call("--apply", h)[0], Exit.REFUSED)  # HEAD moved

    def test_apply_refuses_a_symlinked_target(self):
        _, out, _ = self.call()
        h = self.hash_from(out)
        os.symlink(self.tmp, self.repo / ".factory")
        self.assertEqual(self.call("--apply", h)[0], Exit.REFUSED)
        self.assertFalse((self.tmp / "config.json").exists())

    def test_apply_writes_through_no_planted_temp_link(self):
        _, out, _ = self.call()
        h = self.hash_from(out)
        (self.repo / ".factory").mkdir()
        victim = self.tmp / "victim.txt"
        victim.write_text("keep\n")
        for name in (".config.json.factory-tmp", ".assessment.md.factory-tmp"):
            os.symlink(victim, self.repo / ".factory" / name)
        self.assertEqual(self.call("--apply", h)[0], Exit.OK)
        self.assertEqual(victim.read_text(), "keep\n")
        self.assertFalse((self.repo / ".factory" / "config.json").is_symlink())

    def test_no_terminal(self):
        code, _, err = self.call(ask=None)
        self.assertEqual(code, Exit.CONFIG_INVALID)

    def test_existing_config_asks_only_nulls(self):
        cfg = slice_config()
        cfg["enabled"] = False
        del cfg["init"]
        cfg["harness"]["model"] = None
        self.write({".factory/config.json": json.dumps(cfg)})
        self.commit()
        asked = []
        code, out, _ = self.call(ask=lambda p: asked.append(p) or "claude-opus-5-5\n")
        self.assertEqual(code, Exit.OK)
        self.assertEqual(len(asked), 1)
        self.assertIn("Which model?", asked[0])

    def test_existing_invalid_config(self):
        self.write({".factory/config.json": '{"version": 99}'})
        self.commit()
        self.assertEqual(self.call("--scan", ask=None)[0], Exit.CONFIG_INVALID)


class DoctorTest(RepoCase):
    def ready(self):
        cfg = slice_config()
        files = {".factory/config.json": json.dumps(cfg), ".factory/assessment.md": "# A\n",
                 ".github/workflows/factory.yml": workflow.render("factory.yml", VALUES),
                 ".github/workflows/factory-events.yml": workflow.render("factory-events.yml", VALUES)}
        for p in DOD_DEFAULTS.iterdir():
            files[f".factory/dod/{p.name}"] = p.read_text()
        self.write(files)
        self.commit()

    def results(self):
        return {r.check: r for r in doctor.checks(self.repo)}

    def test_local_checks_pass_and_host_checks_fail(self):
        self.ready()
        res = self.results()
        local_failures = [r for r in res.values() if not r.ok and "cannot verify" not in r.detail]
        self.assertEqual(local_failures, [])
        self.assertEqual(sum("cannot verify" in r.detail for r in res.values()), len(doctor.HOST_ONLY))
        out = io.StringIO()
        self.assertEqual(doctor.run(self.repo, out), Exit.CHECK_FAILED)

    def test_finds_problems(self):
        self.ready()
        self.write({".github/CODEOWNERS": "/src/ @owner\n",
                    ".github/workflows/factory.yml": workflow.render("factory.yml", VALUES).replace(
                        "actions/checkout@3d3c42e5aac5ba805825da76410c181273ba90b1", "actions/checkout@v7", 1),
                    ".factory/dod/spec.md": "nonsense line\n"})
        os.remove(self.repo / ".factory" / "assessment.md")
        self.commit()
        res = self.results()
        for name in ("CODEOWNERS covers code, .factory/, CI files and itself", "workflow .github/workflows/factory.yml",
                     "definition-of-done files", "init completed (13.8)"):
            self.assertFalse(res[name].ok, name)

    def test_reads_committed_not_working_tree(self):
        self.ready()
        (self.repo / ".factory" / "config.json").write_text("{broken")  # not committed
        self.assertTrue(self.results()["config schema"].ok)

    def test_youtrack_needs_no_events_workflow(self):
        from tests.test_youtrack_tracker import yt_config
        self.ready()
        os.remove(self.repo / ".github" / "workflows" / "factory-events.yml")
        self.write({".factory/config.json": json.dumps(yt_config())})
        self.commit()
        res = self.results()
        self.assertNotIn("workflow .github/workflows/factory-events.yml", res)
        self.assertTrue(res["workflow .github/workflows/factory.yml"].ok)
        self.assertFalse(any("triage access" in name for name in res))

    def test_codeowners_matching(self):
        text = "* @all\n/docs/ @docs\n.factory/ @ops\n"
        self.assertTrue(doctor.codeowners_cover(text, ".factory/config.json"))
        self.assertTrue(doctor.codeowners_cover(text, "src/x.py"))
        self.assertFalse(doctor.codeowners_cover("/src/ @a\n", ".github/CODEOWNERS"))
        self.assertFalse(doctor.codeowners_cover("* @a\n.factory/\n", ".factory/config.json"))  # no owner: uncovered


if __name__ == "__main__":
    unittest.main()
