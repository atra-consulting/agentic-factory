"""YouTrack end to end: the real adapter over an in-memory YouTrack, the real
guard, fetch and publish, and a local bare Git remote. Gate 1, the intent
copy, then Gate 2 passing by itself (7.7)."""

import io
import json
import subprocess
import urllib.parse

from factory import cli, markers
from factory.adapters.youtrack_tracker import YouTrackTracker
from factory.exits import Exit, FactoryExit
from factory.http import HttpClient
from factory.snapshot import Sources
from tests.github_fake import FakeResponse
from tests.helpers import TempRepo
from tests.test_publish import ArchiveHost
from tests.test_snapshot import RemoteFixture
from tests.test_youtrack_tracker import BOT, SITE, TOKEN, yt_config

PERSON = {"id": "1-2", "login": "alice", "ringId": "r", "$type": "User"}
BOTUSER = {"id": BOT, "login": "factory-bot", "ringId": "b", "$type": "User"}
BODY = "Health check.\n\n## Intent\n\nLet ops see the service health, so the load balancer can route around failures."


class FakeYouTrack:
    """One issue, AH-12. Writes come from the token's user, the bot."""

    def __init__(self, clock):
        self.clock = clock          # seconds, from the test
        self.tick = 0
        self.value = None
        self.comments, self.changes = [], []

    def now_ms(self):
        self.tick += 1
        return self.clock() * 1000 + self.tick

    def move(self, value, who):
        self.changes.append({"id": f"a{len(self.changes)}", "timestamp": self.now_ms(), "author": who,
                             "field": {"presentation": "Factory"},
                             "removed": [{"name": self.value}] if self.value else [],
                             "added": [{"name": value}] if value else []})
        self.value = value

    def issue(self):
        return {"id": "2-77", "idReadable": "AH-12", "summary": "Health", "description": BODY, "created": 1,
                "updated": 2, "resolved": None, "reporter": PERSON,
                "customFields": [{"name": "Factory", "$type": "SingleEnumIssueCustomField",
                                  "value": {"name": self.value} if self.value else None}]}

    def send(self, request):
        parts = urllib.parse.urlsplit(request.url)
        q = dict(urllib.parse.parse_qsl(parts.query))
        assert request.header("Authorization") == f"Bearer {TOKEN}"
        body = json.loads(request.body) if request.body else None
        path, m = parts.path, request.method
        skip = int(q.get("$skip", 0))
        if (m, path) == ("GET", "/api/issues/AH-12"):
            doc = self.issue()
        elif (m, path) == ("GET", "/api/issues/AH-12/activities"):
            doc = (self.changes if q["categories"] == "CustomFieldCategory" else [])[skip:skip + 100]
        elif (m, path) == ("GET", "/api/issues/AH-12/comments"):
            doc = self.comments[skip:skip + 100]
        elif (m, path) == ("POST", "/api/issues/AH-12"):
            v = body["customFields"][0]["value"]
            self.move(v["name"] if v else None, BOTUSER)
            doc = {"id": "2-77"}
        elif (m, path) == ("POST", "/api/issues/AH-12/comments"):
            doc = {"id": f"4-{len(self.comments) + 1}", "text": body["text"], "created": self.now_ms(),
                   "updated": None, "deleted": False, "author": BOTUSER}
            self.comments.append(doc)
        else:
            raise AssertionError(f"unexpected {m} {request.url}")
        return FakeResponse(200, json.dumps(doc).encode())


class YouTrackEndToEndTest(RemoteFixture):
    def setUp(self):
        super().setUp()
        self.remote = self.tmp / "remote.git"
        self.wd = self.tmp / "wd"
        self.clock = 1_800_000_000
        self.yt = FakeYouTrack(lambda: self.clock)
        self.host = ArchiveHost(self.remote, self.base)

    def tracker(self):
        return YouTrackTracker(HttpClient(SITE, TOKEN, self.yt, github=False, sleep=lambda s: None), "Factory", BOT)

    def env(self, **extra):
        return {"FACTORY_KEY": "AH-12", "FACTORY_TRACKER_TOKEN": TOKEN, "FACTORY_GIT_TOKEN": "git-secret-22",
                "PATH": "/usr/bin:/bin", "GITHUB_REF_NAME": "main", "GITHUB_RUN_ID": "77"} | extra

    def call(self, cmd, env, **kw):
        err = io.StringIO()
        with TempRepo(yt_config()) as repo:
            try:
                code = cmd(repo, str(self.wd), env, err, **kw)
            except FactoryExit as exc:
                code = exc.code
                err.write(str(exc))
        return code, err.getvalue()

    def sources(self, **kw):
        return dict(now=lambda: self.clock, make_sources=lambda cfg, environ, wd: Sources(self.tracker(), self.host,
                                                                                           self.repo))

    def kinds(self):
        return [markers.extract(c["text"]).kind for c in self.yt.comments]

    def test_gate1_copy_gate2(self):
        self.yt.move("factory:intent", PERSON)
        self.clock += 60
        code, log = self.call(cli.cmd_guard, self.env(), **self.sources())
        self.assertEqual(code, Exit.OK, log)
        self.assertEqual(self.kinds(), ["gate1", "start"])
        gate1 = markers.extract(self.yt.comments[0]["text"])
        self.assertEqual((gate1.get("key"), gate1.get("actor")), ("AH-12", "1-2"))
        guard_doc = json.loads((self.wd / "in" / "guard.json").read_text())
        self.assertEqual((guard_doc["phase"], guard_doc["change"]), ("intent", "ah-12"))

        # fetch reads the ticket with the tracker token only.
        code, log = self.call(cli.cmd_fetch, {k: v for k, v in self.env().items() if k != "FACTORY_GIT_TOKEN"},
                              make_tracker=lambda cfg, token: self.tracker())
        self.assertEqual(code, Exit.OK, log)
        ticket = json.loads((self.wd / "in" / "ticket.json").read_text())
        self.assertEqual((ticket["key"], ticket["body"]), ("AH-12", BODY))

        out = self.wd / "out"
        out.mkdir()
        (out / "patch").write_bytes(b"")
        (out / "result.json").write_text(json.dumps({"version": 1, "kind": "assess", "verdict": "ready",
                                                     "reasons": [], "reason_ids": []}))
        (out / "harness.json").write_text(json.dumps({"version": 1, "mode": "read_only", "tools": [], "calls": [
            {"exit_code": 0, "is_error": False, "cost_usd": 0.01, "turns": 1, "denials": 0,
             "terminal_reason": "completed"}]}))
        self.clock += 60
        code, log = self.call(cli.cmd_publish, self.env(), **self.sources())
        self.assertEqual(code, Exit.OK, log)
        self.assertEqual(self.kinds(), ["gate1", "start", "assess", "intent"])
        self.assertEqual(self.yt.value, "factory:spec")
        head = subprocess.run(["git", "-C", str(self.remote), "rev-parse", "refs/heads/factory/AH-12"],
                              capture_output=True, text=True, check=True).stdout.strip()
        text = subprocess.run(["git", "-C", str(self.remote), "show", f"{head}:openspec/changes/ah-12/intent.md"],
                              capture_output=True, text=True, check=True).stdout
        self.assertEqual(text, "Let ops see the service health, so the load balancer can route around failures.\n")

        # Started by hand again (no events workflow on YouTrack): Gate 2 passes by itself.
        self.clock += 60
        code, log = self.call(cli.cmd_guard, self.env(GITHUB_RUN_ID="78"), **self.sources())
        self.assertEqual(code, Exit.OK, log)
        gate2 = markers.extract(self.yt.comments[-2]["text"])
        self.assertEqual((gate2.kind, gate2.get("auto"), gate2.get("approver")), ("gate2", "1", "1-2"))
        self.assertEqual(self.kinds()[-1], "start")
        self.assertEqual(self.host.tarballs, [head])

    def test_a_person_other_than_gate1_actors_is_refused(self):
        self.yt.move("factory:intent", {"id": "1-7", "login": "mallory", "ringId": "m", "$type": "User"})
        self.clock += 60
        code, log = self.call(cli.cmd_guard, self.env(), **self.sources())
        self.assertEqual(code, Exit.REFUSED, log)
        stop = markers.extract(self.yt.comments[-1]["text"])
        self.assertEqual((stop.kind, stop.get("reason")), ("stop", "actor_not_allowed"))
        self.assertEqual(self.yt.value, "factory:stopped")

    def test_the_bot_cannot_pass_gate1(self):
        self.yt.move("factory:intent", BOTUSER)
        self.clock += 60
        code, _ = self.call(cli.cmd_guard, self.env(), **self.sources())
        self.assertEqual(code, Exit.REFUSED)

    def test_wrong_project_key_is_refused_before_any_call(self):
        code, _ = self.call(cli.cmd_guard, self.env(FACTORY_KEY="XY-1"), **self.sources())
        self.assertEqual(code, Exit.REFUSED)
        self.assertEqual(self.yt.tick, 0)
