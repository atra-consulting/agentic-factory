"""Snapshot builder: fake tracker and host, real Git mirror over a local bare remote."""

import shutil
import tempfile
import unittest
from datetime import datetime, timezone
from pathlib import Path

from factory import config, guard, markers, snapshot
from factory.adapters.types import (Actor, ActorKind, Answer, BranchHead, Comment, Issue, IssueState, LabelAction,
                                    LabelEvent, TeamMembership)
from factory.gitrepo import GitRepo
from tests.helpers import slice_config
from tests.test_gitrepo import HAS_GIT, git

T = datetime(2026, 12, 1, 9, 0, tzinfo=timezone.utc)
BOT = Actor("41898282", "github-actions", ActorKind.BOT)
ALICE = Actor("1001", "alice", ActorKind.USER)
OWNER = Actor("2002", "olga", ActorKind.USER)


class FakeTracker:
    def __init__(self, issue, events, comments, teams=None):
        self.issue, self.events, self.comments, self.teams = issue, events, comments, teams or {}
        self.membership_calls = []

    def get_issue(self, n):
        return self.issue

    def list_label_events(self, n):
        return self.events

    def list_comments(self, n):
        return self.comments

    def team_membership(self, org, team, login, expect_id=None):
        self.membership_calls.append((org, team, login, expect_id))
        yes = (org, team, expect_id) in self.teams
        return TeamMembership(org, team, login, Answer.YES if yes else Answer.NO, None, "")


class FakeHost:
    def __init__(self, default_sha, branch_sha=None):
        self.default_sha, self.branch_sha = default_sha, branch_sha

    def default_branch_head(self):
        return BranchHead("main", self.default_sha)

    def branch_head(self, name):
        return BranchHead(name, self.branch_sha) if self.branch_sha else None

    def list_pulls_for_head(self, branch):
        return ()


@unittest.skipUnless(HAS_GIT, "git is not installed")
class RemoteFixture(unittest.TestCase):
    """A local bare remote with main and factory/123 (one intent commit), and a mirror."""

    def setUp(self):
        self.tmp = Path(tempfile.mkdtemp())
        self.addCleanup(shutil.rmtree, self.tmp)
        work = self.tmp / "work"
        work.mkdir()
        git(work, "init", "-q", "-b", "main")
        (work / ".github").mkdir()
        (work / ".github" / "CODEOWNERS").write_text("* @olga @org/team owner@example.invalid  # x\n")
        git(work, "add", "-A")
        git(work, "commit", "-q", "-m", "base")
        self.base = git(work, "rev-parse", "HEAD")
        (work / "openspec" / "changes" / "123").mkdir(parents=True)
        (work / "openspec" / "changes" / "123" / "intent.md").write_text("# Intent\n")
        git(work, "add", "-A")
        git(work, "commit", "-q", "-m", "intent")
        self.intent = git(work, "rev-parse", "HEAD")
        git(self.tmp, "init", "-q", "--bare", "remote.git")
        git(work, "push", "-q", str(self.tmp / "remote.git"), f"{self.base}:refs/heads/main",
            f"{self.intent}:refs/heads/factory/123")
        git(self.tmp / "remote.git", "config", "uploadpack.allowAnySHA1InWant", "true")
        self.repo = GitRepo(self.tmp / "mirror.git", f"file://{self.tmp / 'remote.git'}", allow_file=True)
        self.cfg, _ = config.effective(slice_config())

    def issue(self):
        return Issue(123, "I_1", "Health", "Body", ("factory:intent_review",), IssueState.OPEN, ALICE, T, T, None, 1)


class SnapshotTest(RemoteFixture):

    def test_build(self):
        events = (LabelEvent(1, "LE_1", LabelAction.LABELED, "factory:intent", ALICE, T, None),)
        comments = (Comment(7, "IC_7", OWNER, "[Human] ok", T, T, None),
                    Comment(8, "IC_8", BOT, "[AI] x", T, T, None))
        tr = FakeTracker(self.issue(), events, comments)
        src = snapshot.Sources(tr, FakeHost(self.base, self.intent), self.repo)
        s = snapshot.build(self.cfg, "123", "r1", "main", 1_800_000_000, src)
        self.assertEqual((s.reporter, s.branch_head, s.default_head), ("1001", self.intent, self.base))
        self.assertEqual(s.label_events[0].actor, "1001")
        self.assertTrue(s.comments[1].author_is_bot)
        self.assertEqual(set(s.commits), {self.intent})
        self.assertEqual(s.commits[self.intent].added, ("openspec/changes/123/intent.md",))
        self.assertIn(self.base, s.on_default_branch)
        want = markers.files_hash([("openspec/changes/123/intent.md", "100644", b"# Intent\n")])
        self.assertEqual(s.files_hashes[self.intent], want)
        self.assertEqual(s.group_members["codeowners"], frozenset({"2002"}))  # @olga only; team and mail skipped
        self.assertIsInstance(guard.decide(s), guard.Decision)

    def test_no_branch(self):
        tr = FakeTracker(self.issue(), (), ())
        s = snapshot.build(self.cfg, "123", "r1", "main", 1, snapshot.Sources(tr, FakeHost(self.base), self.repo))
        self.assertIsNone(s.branch_head)
        self.assertEqual(s.commits, {})

    def test_group_resolution_binds_ids(self):
        cfg = slice_config()
        cfg["gates"]["plan_approvers"] = "group:org/approvers"
        cfg, _ = config.effective(cfg)
        events = (LabelEvent(1, "LE_1", LabelAction.LABELED, "factory:intent", ALICE, T, None),)
        tr = FakeTracker(self.issue(), events, (), teams={("org", "approvers", "1001")})
        s = snapshot.build(cfg, "123", "r1", "main", 1, snapshot.Sources(tr, FakeHost(self.base), self.repo))
        self.assertEqual(s.group_members["group:org/approvers"], frozenset({"1001"}))
        self.assertIn(("org", "approvers", "alice", "1001"), tr.membership_calls)

    def test_codeowners_parse(self):
        got = snapshot.codeowner_logins("# c\n*.py @Bob @org/t\n/docs/ x@y.z @carol-2\n@notapath\n")
        self.assertEqual(got, frozenset({"bob", "carol-2"}))

    def test_authors_doc(self):
        doc = snapshot.authors_doc({"codeowners": frozenset({"2002"}), "group:org/approvers": frozenset({"10", "9"})})
        self.assertEqual(doc, {"version": 1, "members": {"codeowners": ["2002"], "group:org/approvers": ["9", "10"]}})


if __name__ == "__main__":
    unittest.main()
