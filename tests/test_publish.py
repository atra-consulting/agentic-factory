"""`factory publish` end to end: guard, then publish, on one ticket over a local bare remote."""

import io
import json
import subprocess
from pathlib import Path
from dataclasses import replace
from datetime import timedelta

from factory import cli, effects, markers
from factory.adapters.types import Actor, ActorKind, Comment, LabelAction, LabelEvent, PullRequest
from factory.exits import Exit, FactoryExit
from factory.snapshot import Sources
from tests.helpers import TempRepo, slice_config
from tests.test_check import TICKET, harness, spec_edit
from tests.test_guard_cmd import TarHost, WritableTracker
from tests.test_snapshot import ALICE, BOT, T, RemoteFixture

LBL = slice_config()["tracker"]["states"]
CH = "openspec/changes/123"


class ArchiveHost(TarHost):
    """Serves real tarballs from the bare remote and remembers PRs and statuses."""

    def __init__(self, remote, default_sha, branch_sha=None):
        super().__init__(default_sha, branch_sha)
        self.remote, self.statuses, self.pulls = remote, [], []

    def download_tarball(self, sha, dest, max_bytes=0):
        self.tarballs.append(sha)
        data = subprocess.run(["git", "-C", str(self.remote), "archive", "--format=tar", f"--prefix=repo-{sha[:7]}/",
                               sha], check=True, capture_output=True).stdout
        Path(dest).write_bytes(data)

    def branch_head(self, name):
        out = subprocess.run(["git", "-C", str(self.remote), "rev-parse", "--verify", "-q", f"refs/heads/{name}"],
                             capture_output=True, text=True)
        from factory.adapters.types import BranchHead
        return BranchHead(name, out.stdout.strip()) if out.returncode == 0 else None

    def set_status(self, sha, state, description, target_url=None):
        self.statuses.append((sha, state))


class PublishTest(RemoteFixture):
    def setUp(self):
        super().setUp()
        self.remote = self.tmp / "remote.git"
        self.wd = self.tmp / "wd"
        self.clock = 1_800_000_000
        intent_key = markers.run_key("123", "intent", None, None)
        intent_hash = markers.files_hash([(f"{CH}/intent.md", "100644", b"# Intent\n")])
        t = T
        bot = lambda kind, at, **f: Comment(f"c{kind}{at.second}", "IC", BOT, effects.comment_body(
            kind, {"key": "123", "phase": "intent", "run": "r1", "runkey": intent_key, **f}), at, at, None)
        self.comments = (
            bot("gate1", t + timedelta(seconds=1), actor="1001", tickethash=TICKET["tickethash"]),
            bot("start", t + timedelta(seconds=2), attempt="1", expires="9999999999"),
            bot("intent", t + timedelta(seconds=3), commit=self.intent, base=self.base, framework="openspec",
                change="123", hash=intent_hash, assumes=[], source="drafted"),
        )
        self.events = (
            LabelEvent(1, "LE1", LabelAction.LABELED, LBL["intent"], ALICE, t, None),
            LabelEvent(2, "LE2", LabelAction.UNLABELED, LBL["intent"], BOT, t + timedelta(seconds=4), None),
            LabelEvent(3, "LE3", LabelAction.LABELED, LBL["intent_review"], BOT, t + timedelta(seconds=4), None),
            LabelEvent(4, "LE4", LabelAction.UNLABELED, LBL["intent_review"], ALICE, t + timedelta(seconds=5), None),
            LabelEvent(5, "LE5", LabelAction.LABELED, LBL["spec"], ALICE, t + timedelta(seconds=5), None),
        )
        issue = replace(self.issue(), body=TICKET["body"], labels=(LBL["spec"],))
        self.tracker = WritableTracker(issue, self.events, self.comments)
        self.host = ArchiveHost(self.remote, self.base)

    def env(self, **extra):
        return {"FACTORY_KEY": "123", "FACTORY_TRACKER_TOKEN": "tracker-secret-1", "FACTORY_GIT_TOKEN": "git-secret-22",
                "PATH": "/usr/bin:/bin", "GITHUB_REF_NAME": "main", "GITHUB_RUN_ID": "77"} | extra

    def call(self, cmd, env):
        err = io.StringIO()
        with TempRepo(slice_config()) as repo:
            try:
                code = cmd(repo, str(self.wd), env, err, now=lambda: self.clock,
                           make_sources=lambda cfg, environ, wd: Sources(self.tracker, self.host, self.repo))
            except FactoryExit as exc:
                code = exc.code
                err.write(str(exc))
        return code, err.getvalue()

    def agent_output(self, edit=spec_edit, result=None):
        """What the agent step would leave: out/patch, out/result.json, out/harness.json."""
        from tests.test_check import make_patch
        base = {f"{CH}/intent.md": "# Intent\n", ".github/CODEOWNERS": "* @olga @org/team owner@example.invalid  # x\n"}
        out = self.wd / "out"
        out.mkdir(parents=True, exist_ok=True)
        (out / "patch").write_bytes(make_patch(edit, base))
        (out / "result.json").write_text(json.dumps(result or {"version": 1, "kind": "spec", "change": "123",
                                                               "assumptions": []}))
        (out / "harness.json").write_text(json.dumps(harness("spec")))
        (self.wd / "in" / "ticket.json").write_text(json.dumps(TICKET))
        (self.wd / "in" / "comments.json").write_text(json.dumps(
            {"version": 1, "key": "123", "phase": "spec", "since": None, "comments": []}))

    def guard_then_agent(self):
        code, log = self.call(cli.cmd_guard, self.env())
        self.assertEqual(code, Exit.OK, log)
        self.assertEqual([markers.extract(b).kind for b in self.tracker.posted], ["gate2", "start"])
        self.assertEqual(self.host.tarballs, [self.intent])
        self.agent_output()
        self.clock += 60

    def test_spec_run_publishes(self):
        self.guard_then_agent()
        code, log = self.call(cli.cmd_publish, self.env())
        self.assertEqual(code, Exit.OK, log)
        posted = markers.extract(self.tracker.posted[-1])
        self.assertEqual(posted.kind, "spec")
        head = subprocess.run(["git", "-C", str(self.remote), "rev-parse", "refs/heads/factory/123"],
                              capture_output=True, text=True, check=True).stdout.strip()
        self.assertEqual(posted.get("commit"), head)
        parent = subprocess.run(["git", "-C", str(self.remote), "rev-parse", f"{head}^"],
                                capture_output=True, text=True, check=True).stdout.strip()
        self.assertEqual(parent, self.intent)
        self.assertEqual(self.tracker.issue.labels, (LBL["spec_review"],))

        # The next guard run sees a valid spec marker in spec_review.
        self.clock += 60
        code, log = self.call(cli.cmd_guard, self.env(GITHUB_RUN_ID="78"))
        self.assertEqual(code, Exit.IGNORED, log)

    def test_ticket_edited_during_run_stops(self):
        self.guard_then_agent()
        self.tracker.issue = replace(self.tracker.issue, body="Something else")
        code, log = self.call(cli.cmd_publish, self.env())
        self.assertEqual(code, Exit.REFUSED, log)
        self.assertEqual(markers.extract(self.tracker.posted[-1]).get("reason"), "ticket_changed")
        self.assertEqual(self.tracker.issue.labels, (LBL["stopped"],))

    def test_check_fails_again_at_publish(self):
        self.guard_then_agent()

        def leak(root):
            spec_edit(root)
            (root / CH / "proposal.md").write_text("# Proposal\n\ntoken git-secret-22\n")
        self.agent_output(edit=leak)
        code, log = self.call(cli.cmd_publish, self.env())
        self.assertEqual(code, Exit.CHECK_FAILED, log)
        self.assertIn("secret_scan", log)
        self.assertEqual([markers.extract(b).kind for b in self.tracker.posted], ["gate2", "start"])

    def test_questions(self):
        self.guard_then_agent()
        (self.wd / "out" / "result.json").write_text(json.dumps({
            "version": 1, "kind": "questions", "assumptions": [],
            "questions": [{"id": "Q1", "text": "Which port should health use?", "suggested": "8080",
                           "blocks": "The spec names the port."}]}))
        (self.wd / "out" / "patch").write_bytes(b"")
        code, log = self.call(cli.cmd_publish, self.env())
        self.assertEqual(code, Exit.OK, log)
        m = markers.extract(self.tracker.posted[-1])
        self.assertEqual((m.kind, m.get("round"), m.get("asks")), ("questions", "1", ["Q1"]))
        self.assertIn("Q1: Which port", self.tracker.posted[-1])
        self.assertEqual(self.tracker.issue.labels, (LBL["spec_waiting"],))

    def test_lease_refuses_a_moved_branch(self):
        self.guard_then_agent()
        # Someone pushes to factory/123 after the guard ran.
        subprocess.run(["git", "-C", str(self.remote), "update-ref", "refs/heads/factory/123", self.base], check=True)
        code, log = self.call(cli.cmd_publish, self.env())
        self.assertNotEqual(code, Exit.OK, log)
        self.assertNotEqual(markers.extract(self.tracker.posted[-1]).kind, "spec")
