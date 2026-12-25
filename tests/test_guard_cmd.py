"""`factory guard` end to end with fake tracker and host, and the effects module."""

import io
import json
import unittest
from pathlib import Path
from dataclasses import replace
from datetime import timedelta

from factory import cli, config, effects, markers
from factory.adapters.types import Comment, LabelAction, LabelEvent
from factory.exits import Exit, FactoryExit
from factory.snapshot import Sources
from tests.helpers import TempRepo, slice_config
from tests.test_snapshot import ALICE, BOT, T, FakeHost, FakeTracker, RemoteFixture

LBL = slice_config()["tracker"]["states"]


class WritableTracker(FakeTracker):
    def __init__(self, *a, **kw):
        super().__init__(*a, **kw)
        self.posted, self.label_log = [], []

    def add_comment(self, n, body):
        self.posted.append(body)
        c = Comment(9000 + len(self.posted), "IC", BOT, body, T + timedelta(minutes=10), T + timedelta(minutes=10),
                    None)
        self.comments = (*self.comments, c)
        return c

    def add_label(self, n, label):
        self.label_log.append(("+", label))
        self.issue = replace(self.issue, labels=(*self.issue.labels, label))
        return self.issue.labels

    def remove_label(self, n, label):
        self.label_log.append(("-", label))
        self.issue = replace(self.issue, labels=tuple(x for x in self.issue.labels if x != label))
        return self.issue.labels


class TarHost(FakeHost):
    def __init__(self, *a):
        super().__init__(*a)
        self.tarballs = []

    def download_tarball(self, sha, dest, max_bytes=0):
        self.tarballs.append(sha)
        Path(dest).write_bytes(b"tar")


class GuardCommandTest(RemoteFixture):
    def run_guard(self, tracker, host, env_extra=None):
        out = self.tmp / "gh-output"
        env = {"FACTORY_KEY": "123", "FACTORY_TRACKER_TOKEN": "t", "FACTORY_GIT_TOKEN": "g", "PATH": "/usr/bin",
               "GITHUB_REF_NAME": "main", "GITHUB_RUN_ID": "77", "GITHUB_OUTPUT": str(out)} | (env_extra or {})
        with TempRepo(slice_config()) as repo:
            err = io.StringIO()
            try:
                code = cli.cmd_guard(repo, str(self.tmp / "wd"), env, err,
                                     make_sources=lambda cfg, environ, wd: Sources(tracker, host, self.repo),
                                     now=lambda: 1_800_000_000)
            except FactoryExit as exc:
                code = exc.code
        outputs = out.read_text() if out.exists() else ""
        return code, err.getvalue(), outputs

    def test_gate1_run(self):
        issue = replace(self.issue(), labels=(LBL["intent"],))
        events = (LabelEvent(1, "LE", LabelAction.LABELED, LBL["intent"], ALICE, T, None),)
        tr = WritableTracker(issue, events, ())
        host = TarHost(self.base)
        code, log, outputs = self.run_guard(tr, host)
        self.assertEqual(code, Exit.OK, log)
        kinds = [markers.extract(b).kind for b in tr.posted]
        self.assertEqual(kinds, ["gate1", "start"])
        self.assertTrue(all(b.startswith("[AI] ") for b in tr.posted))
        g = json.loads((self.tmp / "wd" / "in" / "guard.json").read_text())
        self.assertEqual((g["phase"], g["ref"], g["base"], g["run"]), ("intent", "main", self.base, "77-1"))
        self.assertEqual(host.tarballs, [])  # intent runs get no code export
        self.assertIn("proceed=true", outputs)
        self.assertIn(f"runkey={g['runkey']}\nrun_value=77-1\n", outputs)
        self.assertTrue((self.tmp / "wd" / "in" / "authors.json").exists())

    def test_refusal_posts_stop_and_moves(self):
        issue = replace(self.issue(), labels=(LBL["intent"],))
        events = (LabelEvent(1, "LE", LabelAction.LABELED, LBL["intent"], replace(ALICE, id="9999"), T, None),)
        tr = WritableTracker(issue, events, ())
        code, _, outputs = self.run_guard(tr, TarHost(self.base))
        self.assertEqual(code, Exit.REFUSED)
        self.assertEqual(markers.extract(tr.posted[0]).kind, "stop")
        self.assertEqual(tr.issue.labels, (LBL["stopped"],))
        self.assertEqual(tr.label_log[0], ("+", LBL["stopped"]))  # a stop adds first (ADR-0041)
        self.assertIn("proceed=false", outputs)

    def test_bad_key_refused_before_any_read(self):
        tr = WritableTracker(self.issue(), (), ())
        code, _, _ = self.run_guard(tr, TarHost(self.base), {"FACTORY_KEY": "../main"})
        self.assertEqual(code, Exit.REFUSED)
        self.assertEqual(tr.posted, [])

    def test_wrong_job_secret(self):
        tr = WritableTracker(self.issue(), (), ())
        code, _, _ = self.run_guard(tr, TarHost(self.base), {"FACTORY_MODEL_TOKEN": "m"})
        self.assertEqual(code, Exit.CRASH)


class EffectsTest(unittest.TestCase):
    def setUp(self):
        self.cfg, _ = config.effective(slice_config())

    def test_comment_body(self):
        body = effects.comment_body("stop", {"key": "1", "phase": "spec", "run": "r", "runkey": "0123456789abcdef",
                                             "reason": "check_failed"})
        self.assertTrue(body.startswith("[AI] Stopped (check_failed)."))
        self.assertEqual(markers.extract(body).kind, "stop")

    def test_transition_refuses_wrong_source(self):
        issue = replace(RemoteFixture.issue(None), labels=(LBL["spec"],))
        tr = WritableTracker(issue, (), ())
        with self.assertRaises(FactoryExit) as cm:
            effects.set_state(tr, 123, self.cfg, "plan_review", expect_from=("plan",))
        self.assertEqual(cm.exception.code, Exit.REFUSED)
        effects.set_state(tr, 123, self.cfg, "spec_review", expect_from=("spec",))
        self.assertEqual(tr.issue.labels, (LBL["spec_review"],))

    def test_keeps_other_labels(self):
        issue = replace(RemoteFixture.issue(None), labels=("bug", LBL["spec"]))
        tr = WritableTracker(issue, (), ())
        effects.set_state(tr, 123, self.cfg, "spec_review")
        self.assertEqual(tr.issue.labels, ("bug", LBL["spec_review"]))


if __name__ == "__main__":
    unittest.main()
