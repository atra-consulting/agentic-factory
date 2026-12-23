"""Port ticket #38: `fetch` against the fake tracker, exit codes 0, 1, 3, 5."""

from .harness import BlackBoxTest, slice_config

TOKEN = "ghs_FAKEtoken0123456789"
# The hash of the fixture issue's title and body (8.8). Literal on purpose:
# the Go program must reach the same value.
TICKET_HASH = "6ad5d8470848ab8f1d99eb7a6e3cc7bf433d651b438df7cc802c18ca6269c170"


def guard_doc(**changes) -> dict:
    doc = {"version": 1, "key": "7", "phase": "intent", "run": "r1", "runkey": "0123456789abcdef",
           "ref": "main", "base": "0" * 40, "input": "0" * 40, "intent": None, "spec": None, "plan": None,
           "framework": "openspec", "change": "7", "tickethash": TICKET_HASH, "approver": None}
    return doc | changes


class FetchTest(BlackBoxTest):
    def setUp(self):
        super().setUp()
        self.project(slice_config())
        self.put("in/guard.json", guard_doc())

    def serve_issue(self):
        fake = self.github()
        fake.route("graphql issue", "issue-graphql.json")
        fake.route("graphql comments", "comments-graphql-page2.json")
        return fake

    def fetch(self, **env):
        return self.factory("--repo", str(self.repo), "fetch", "--workdir", str(self.work),
                            env={"FACTORY_TRACKER_TOKEN": TOKEN, **env})

    def test_writes_ticket_and_comments(self):
        fake = self.serve_issue()
        self.assertExit(self.fetch(), 0)
        ticket = self.get("in/ticket.json")
        self.assertEqual((ticket["key"], ticket["title"], ticket["tickethash"]), ("7", "Save a search", TICKET_HASH))
        comments = self.get("in/comments.json")["comments"]
        self.assertEqual([(c["id"], c["from"], c["author"]) for c in comments], [("2500000003", "person", "1002")])
        self.assertEqual({s.authorization for s in fake.seen}, {f"Bearer {TOKEN}"})

    def test_changed_ticket_fails_the_check(self):
        self.serve_issue()
        self.put("in/guard.json", guard_doc(tickethash="f" * 64))
        result = self.fetch()
        self.assertExit(result, 3)
        self.assertIn("ticket_changed", result.err)
        self.assertFalse((self.work / "in" / "ticket.json").exists())

    def test_tracker_error_is_a_transport_error(self):
        fake = self.github()
        fake.route("graphql issue", "error-not-found.json", status=404)
        result = self.fetch()
        self.assertExit(result, 5)
        self.assertNotIn(TOKEN, result.out + result.err)

    def test_redirect_is_not_followed(self):
        fake = self.github()
        fake.route("graphql issue", "issue-graphql.json", status=302, headers={"Location": fake.url + "/elsewhere"})
        self.assertExit(self.fetch(), 5)
        self.assertEqual([s.route for s in fake.seen], ["graphql issue"])

    def test_unexpected_secret_aborts_before_any_call(self):
        fake = self.serve_issue()
        result = self.fetch(SOME_OTHER_TOKEN="x")
        self.assertExit(result, 1)
        self.assertIn("SOME_OTHER_TOKEN", result.err)
        self.assertEqual(fake.seen, [])
