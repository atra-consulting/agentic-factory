"""YouTrack tracker adapter over a fake transport. Shapes follow JetBrains' REST docs (OQ 55)."""

import json
import unittest
import urllib.parse

from factory import config, trackers
from factory.adapters._parse import ShapeError
from factory.adapters.types import ActorKind, IssueState, LabelAction
from factory.adapters.youtrack_tracker import YouTrackTracker
from factory.exits import Exit, FactoryExit
from factory.http import HttpClient, NotFound

from .github_fake import FakeResponse
from .helpers import slice_config

SITE = "https://yt.example"
TOKEN = "perm:FAKE.token.0123456789"
BOT = "1-9"
MS = 1_800_000_000_000


class YT:
    """Routes by method and path; answers by a function of the query, so pages work."""

    def __init__(self):
        self.routes = {}
        self.requests = []

    def on(self, method, path, fn):
        self.routes[(method, path)] = fn
        return self

    def send(self, request):
        self.requests.append(request)
        parts = urllib.parse.urlsplit(request.url)
        q = dict(urllib.parse.parse_qsl(parts.query))
        fn = self.routes.get((request.method, parts.path))
        if fn is None:
            raise AssertionError(f"unexpected {request.method} {request.url}")
        status, doc = fn(q, json.loads(request.body) if request.body else None)
        return FakeResponse(status, json.dumps(doc).encode())


def user(uid="1-2", login="alice"):
    return {"id": uid, "login": login, "ringId": "r", "$type": "User"}


def issue_doc(value="factory:intent", body="## Intent\n\nGoal, so reason.", resolved=None):
    fields = [{"name": "State", "$type": "StateIssueCustomField", "value": {"name": "To do"}},
              {"name": "Factory", "$type": "SingleEnumIssueCustomField",
               "value": None if value is None else {"name": value, "$type": "EnumBundleElement"}}]
    return {"id": "2-77", "idReadable": "AH-12", "summary": "Health", "description": body, "created": MS,
            "updated": MS + 5000, "resolved": resolved, "reporter": user(), "customFields": fields}


def field_change(aid, at, removed, added, author=None, field="Factory"):
    return {"id": aid, "timestamp": at, "author": author or user(), "field": {"presentation": field},
            "removed": [{"name": n} for n in removed], "added": [{"name": n} for n in added]}


def paged(items):
    def fn(q, _):
        skip, top = int(q.get("$skip", 0)), int(q.get("$top", 100))
        return 200, items[skip:skip + top]
    return fn


def make(t: YT) -> YouTrackTracker:
    return YouTrackTracker(HttpClient(SITE, TOKEN, t, github=False, sleep=lambda s: None), "Factory", BOT)


class ReadTest(unittest.TestCase):
    def setUp(self):
        self.edits = []
        self.t = (YT().on("GET", "/api/issues/AH-12", lambda q, b: (200, issue_doc()))
                  .on("GET", "/api/issues/AH-12/activities",
                      lambda q, b: paged(self.edits if "Summary" in q["categories"] else self.changes)(q, b)))
        self.changes = []

    def test_issue(self):
        self.edits = [{"id": "a1", "timestamp": MS + 1000, "author": user()},
                      {"id": "a2", "timestamp": MS + 3000, "author": user()}]
        i = make(self.t).get_issue("AH-12")
        self.assertEqual((i.ticket_key, i.number, i.title, i.labels), ("AH-12", 12, "Health", ("factory:intent",)))
        self.assertEqual(i.state, IssueState.OPEN)
        self.assertEqual(int(i.last_edited_at.timestamp() * 1000), MS + 3000)
        self.assertEqual((i.author.id, i.author.kind), ("1-2", ActorKind.USER))
        req = self.t.requests[0]
        self.assertEqual(req.header("Accept"), "application/json")
        self.assertIsNone(req.header("X-GitHub-Api-Version"))
        self.assertEqual(req.header("Authorization"), f"Bearer {TOKEN}")

    def test_never_edited_empty_field_and_resolved(self):
        self.t.on("GET", "/api/issues/AH-12", lambda q, b: (200, issue_doc(None, None, resolved=MS)))
        i = make(self.t).get_issue("AH-12")
        self.assertEqual((i.labels, i.body, i.last_edited_at, i.state), ((), "", None, IssueState.CLOSED))

    def test_missing_field_or_other_key_fails(self):
        doc = issue_doc()
        doc["customFields"] = doc["customFields"][:1]
        self.t.on("GET", "/api/issues/AH-12", lambda q, b: (200, doc))
        with self.assertRaises(ShapeError):
            make(self.t).get_issue("AH-12")
        self.t.on("GET", "/api/issues/AH-12", lambda q, b: (200, issue_doc() | {"idReadable": "AH-13"}))
        with self.assertRaises(ShapeError):
            make(self.t).get_issue("AH-12")

    def test_keys_are_checked_before_use(self):
        for bad in ("12", "AH-12/../x", "ah-12", "AH-0", "AH-12 "):
            with self.subTest(bad), self.assertRaises(ValueError):
                make(self.t).get_issue(bad)

    def test_field_history_as_label_events(self):
        self.changes = [field_change("c1", MS + 10, [], ["factory:intent"]),
                        {"id": "x", "timestamp": MS + 11, "author": user(), "field": {"presentation": "State"},
                         "removed": [{"name": "To do"}], "added": [{"name": "In Progress"}]},
                        field_change("c2", MS + 20, ["factory:intent"], ["factory:spec"], author=user(BOT, "bot"))]
        ev = make(self.t).list_label_events("AH-12")
        self.assertEqual([(e.action, e.label) for e in ev],
                         [(LabelAction.LABELED, "factory:intent"), (LabelAction.UNLABELED, "factory:intent"),
                          (LabelAction.LABELED, "factory:spec")])
        self.assertEqual((ev[2].actor.id, ev[2].actor.kind), (BOT, ActorKind.BOT))
        self.assertEqual(ev[0].actor.kind, ActorKind.USER)

    def test_pages(self):
        self.changes = [field_change(f"c{i}", MS + i, [], ["v"]) for i in range(250)]
        self.assertEqual(len(make(self.t).list_label_events("AH-12")), 250)

    def test_comments(self):
        items = [{"id": "4-2", "text": "[Human] ok", "created": MS + 2, "updated": None, "deleted": False,
                  "author": user()},
                 {"id": "4-1", "text": "x", "created": MS + 1, "updated": MS + 9, "deleted": False,
                  "author": user(BOT, "bot")},
                 {"id": "4-3", "text": "gone", "created": MS + 3, "updated": None, "deleted": True, "author": user()},
                 {"id": "4-4", "text": "y", "created": MS + 4, "updated": None, "author": None}]
        self.t.on("GET", "/api/issues/AH-12/comments", paged(items))
        cs = make(self.t).list_comments("AH-12")
        self.assertEqual([c.id for c in cs], ["4-1", "4-2", "4-4"])
        self.assertTrue(cs[0].edited)
        self.assertEqual(cs[0].author.kind, ActorKind.BOT)
        self.assertFalse(cs[1].edited)
        self.assertEqual(cs[2].author.kind, ActorKind.GHOST)

    def test_odd_user_ids_are_no_people(self):
        tr = make(self.t)
        self.assertFalse(tr._actor({"id": "../x", "login": "a"}, "u").is_person)


class WriteTest(unittest.TestCase):
    def setUp(self):
        self.value = "factory:intent"
        self.bodies = []

        def post_issue(q, body):
            self.bodies.append(body)
            v = body["customFields"][0]["value"]
            self.value = None if v is None else v["name"]
            return 200, {"id": "2-77"}

        self.t = (YT().on("GET", "/api/issues/AH-12", lambda q, b: (200, issue_doc(self.value)))
                  .on("GET", "/api/issues/AH-12/activities", paged([]))
                  .on("POST", "/api/issues/AH-12", post_issue))

    def test_set_state_writes_the_field_by_name(self):
        from factory import effects
        cfg, _ = config.effective(yt_config())
        effects.set_state(make(self.t), "AH-12", cfg, "spec", expect_from=("intent",))
        self.assertEqual(self.value, "factory:spec")
        self.assertEqual(self.bodies[0]["customFields"][0],
                         {"name": "Factory", "$type": "SingleEnumIssueCustomField", "value": None})
        self.assertEqual(self.bodies[1]["customFields"][0]["value"], {"name": "factory:spec"})

    def test_remove_a_value_it_does_not_hold(self):
        with self.assertRaises(NotFound):
            make(self.t).remove_label("AH-12", "factory:spec")
        self.assertEqual(self.bodies, [])

    def test_add_comment(self):
        got = []
        self.t.on("POST", "/api/issues/AH-12/comments",
                  lambda q, b: (got.append(b) or 200, {"id": "4-9", "text": b["text"], "created": MS,
                                                        "author": user(BOT, "bot")}))
        c = make(self.t).add_comment("AH-12", "[AI] hi")
        self.assertEqual((got, c.id, c.author.kind), ([{"text": "[AI] hi"}], "4-9", ActorKind.BOT))
        # A POST that may have reached the server is never sent twice.
        self.t.on("POST", "/api/issues/AH-12/comments", lambda q, b: (got.append(b) or 503, {}))
        with self.assertRaises(Exception):
            make(self.t).add_comment("AH-12", "[AI] again")
        self.assertEqual(len(got), 2)


def yt_config():
    cfg = slice_config()
    states = {k: v for k, v in cfg["tracker"]["states"].items()}
    cfg["tracker"] = {"type": "youtrack", "site": SITE, "bot_account_id": BOT, "states": states,
                      "gate1_actors": "users:1-2", "comment_authors": ["gate1_actors", "intent_approvers"],
                      "state_field": "Factory"}
    cfg["key_pattern"] = "^AH-[0-9]+$"
    for k in ("intent_approvers", "spec_approvers", "plan_approvers"):
        cfg["gates"][k] = "users:1-2,1-3"
    return cfg


class ConfigTest(unittest.TestCase):
    def test_valid(self):
        self.assertEqual(config.validate(yt_config()).problems, [])

    def test_refusals(self):
        def problems(change):
            cfg = yt_config()
            change(cfg)
            return [p.path for p in config.validate(cfg).problems]
        self.assertIn("tracker.comment_authors",
                      problems(lambda c: c["tracker"]["comment_authors"].append("codeowners")))
        self.assertIn("gates.spec_approvers", problems(lambda c: c["gates"].update(spec_approvers="group:o/t")))
        self.assertIn("tracker.bot_account_id", problems(lambda c: c["tracker"].update(bot_account_id="bot")))
        self.assertIn("tracker.states.backlog", problems(lambda c: c["tracker"]["states"].update(backlog="b")))
        self.assertIn("tracker.state_field", problems(lambda c: c["tracker"].update(state_field="a{b}")))

    def test_keys(self):
        cfg, _ = config.effective(yt_config())
        self.assertTrue(trackers.key_ok(cfg, "AH-12"))
        for bad in ("12", "XY-12", "AH-12\n", "ah-12"):
            self.assertFalse(trackers.key_ok(cfg, bad), bad)
        self.assertEqual(trackers.ref(cfg, "AH-12"), "AH-12")
        with self.assertRaises(FactoryExit) as e:
            trackers.check_key(cfg, "XY-1")
        self.assertEqual(e.exception.code, Exit.REFUSED)

    def test_make(self):
        cfg, _ = config.effective(yt_config())
        tr = trackers.make(cfg, TOKEN)
        self.assertIsInstance(tr, YouTrackTracker)
        self.assertEqual((tr.client.base_url, tr.client.github, tr.state_field), (SITE, False, "Factory"))


if __name__ == "__main__":
    unittest.main()
