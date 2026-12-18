import unittest
from datetime import datetime, timezone

from factory.adapters import types as t
from factory.adapters._parse import ShapeError
from factory.adapters.github_tracker import COMMENTS_QUERY, ISSUE_QUERY, GitHubTracker
from factory.http import AccessDenied, HttpError, NotFound

from .github_fake import API, BASE, REPO, FakeResponse, FakeTransport, client, error, ok

GQL = f"{API}/graphql"


def tracker(transport: FakeTransport) -> GitHubTracker:
    c, _, _ = client(transport)
    return GitHubTracker(c, REPO)


def ts(text: str) -> datetime:
    return datetime.strptime(text, "%Y-%m-%dT%H:%M:%SZ").replace(tzinfo=timezone.utc)


class IssueTest(unittest.TestCase):
    def test_get_issue(self):
        f = FakeTransport().add("POST", GQL, ok("issue-graphql.json"))
        issue = tracker(f).get_issue(7)
        self.assertEqual(issue.number, 7)
        self.assertEqual(issue.title, "Save a search")
        self.assertTrue(issue.body.startswith("## Intent\n"))
        self.assertEqual(issue.labels, ("enhancement", "factory:intent"))
        self.assertIs(issue.state, t.IssueState.OPEN)
        self.assertEqual(issue.author, t.Actor("1003", "carol", t.ActorKind.USER))
        self.assertIsNone(issue.last_edited_at)
        self.assertEqual(issue.edit_count, 0)
        self.assertEqual(issue.created_at, ts("2026-12-01T09:00:00Z"))
        body = f.bodies()[0]
        self.assertEqual(body["query"], ISSUE_QUERY)
        self.assertEqual(body["variables"], {"owner": "example-org", "name": "example-repo", "number": 7})

    def test_edited_issue_by_deleted_author(self):
        f = FakeTransport().add("POST", GQL, ok("issue-graphql-edited.json"))
        issue = tracker(f).get_issue(7)
        self.assertEqual(issue.last_edited_at, ts("2026-12-03T11:00:00Z"))
        self.assertEqual(issue.edit_count, 2)
        self.assertIs(issue.author.kind, t.ActorKind.GHOST)
        self.assertFalse(issue.author.is_person)

    def test_not_found(self):
        f = FakeTransport().add("POST", GQL, ok("issue-graphql-not-found.json"))
        with self.assertRaises(NotFound):
            tracker(f).get_issue(99)

    def test_number_mismatch_refused(self):
        raw = ok("issue-graphql.json").body.replace(b'"number": 7', b'"number": 8')
        f = FakeTransport().add("POST", GQL, FakeResponse(200, raw))
        with self.assertRaises(ShapeError):
            tracker(f).get_issue(7)

    def test_too_many_labels(self):
        raw = ok("issue-graphql.json").body.replace(b'"hasNextPage": false', b'"hasNextPage": true')
        f = FakeTransport().add("POST", GQL, FakeResponse(200, raw))
        with self.assertRaises(HttpError):
            tracker(f).get_issue(7)

    def test_bad_number(self):
        for bad in (0, -1, True, "7"):
            with self.subTest(bad=bad), self.assertRaises(ValueError):
                tracker(FakeTransport()).get_issue(bad)

    def test_bad_repo(self):
        c, _, _ = client(FakeTransport())
        for bad in ("noslash", "a/b/c", "a/..", "a b/c"):
            with self.subTest(bad=bad), self.assertRaises(ValueError):
                GitHubTracker(c, bad)

    def test_shape_error_is_transport(self):
        f = FakeTransport().add("POST", GQL, FakeResponse(200, b'{"data":{"repository":{"issue":{"number":"7"}}}}'))
        with self.assertRaises(ShapeError) as ctx:
            tracker(f).get_issue(7)
        self.assertEqual(ctx.exception.code, 5)


class CommentTest(unittest.TestCase):
    def setUp(self):
        self.f = (FakeTransport()
                  .add("POST", GQL, ok("comments-graphql-page1.json"), body_has='"after": null')
                  .add("POST", GQL, ok("comments-graphql-page2.json"), body_has='"after": "Y3Vyc29yOnYyOpHOAAAAAQ=="'))

    def test_two_pages_in_order(self):
        comments = tracker(self.f).list_comments(7)
        self.assertEqual([c.id for c in comments], [2500000001, 2500000002, 2500000003, 2500000004])
        self.assertEqual(self.f.bodies()[0]["query"], COMMENTS_QUERY)

    def test_person_bot_edited_ghost(self):
        person, bot, edited, ghost = tracker(self.f).list_comments(7)
        self.assertEqual(person.author, t.Actor("1001", "alice", t.ActorKind.USER))
        self.assertFalse(person.edited)
        self.assertEqual(bot.author, t.Actor("41898282", "github-actions", t.ActorKind.BOT))
        self.assertFalse(bot.author.is_person)
        self.assertIn("FACTORY v1 kind=start", bot.body)
        self.assertTrue(edited.edited)
        self.assertEqual(edited.last_edited_at, ts("2026-12-01T10:30:00Z"))
        self.assertIs(ghost.author.kind, t.ActorKind.GHOST)
        self.assertIsNone(ghost.author.id)

    def test_updated_differs_counts_as_edited(self):
        c = t.Comment(1, "n", t.Actor("1", "a", t.ActorKind.USER), "b", ts("2026-12-01T09:00:00Z"),
                      ts("2026-12-01T09:00:01Z"), None)
        self.assertTrue(c.edited)

    def test_page_cap(self):
        c, _, _ = client(FakeTransport().add("POST", GQL, ok("comments-graphql-page1.json")))
        with self.assertRaises(HttpError):
            GitHubTracker(c, REPO, max_pages=1).list_comments(7)


class LabelEventTest(unittest.TestCase):
    def setUp(self):
        page2 = "https://api.github.com/repositories/123/issues/7/timeline?per_page=100&page=2"
        self.f = (FakeTransport()
                  .add("GET", f"{BASE}/issues/7/timeline?per_page=100",
                       ok("timeline-page1.json", headers={"Link": f'<{page2}>; rel="next"'}))
                  .add("GET", page2, ok("timeline-page2.json")))

    def test_only_label_events_sorted(self):
        events = tracker(self.f).list_label_events(7)
        self.assertEqual([e.id for e in events],
                         [9000000002, 9000000003, 9000000010, 9000000011, 9000000012, 9000000013, 9000000015])

    def test_actors_and_actions(self):
        events = {e.id: e for e in tracker(self.f).list_label_events(7)}
        gate1 = events[9000000003]
        self.assertIs(gate1.action, t.LabelAction.LABELED)
        self.assertEqual(gate1.label, "factory:intent")
        self.assertEqual(gate1.actor, t.Actor("1003", "carol", t.ActorKind.USER))
        self.assertIsNone(gate1.via_app)
        app_move = events[9000000011]
        self.assertIs(app_move.action, t.LabelAction.UNLABELED)
        self.assertEqual(app_move.actor.kind, t.ActorKind.BOT)
        self.assertEqual(app_move.via_app, "atra-factory")
        gate3 = events[9000000012]
        self.assertEqual((gate3.actor.id, gate3.label), ("1002", "factory:plan"))
        gh = events[9000000013]
        self.assertEqual(gh.actor, t.Actor("41898282", "github-actions[bot]", t.ActorKind.BOT))
        self.assertIs(events[9000000015].actor.kind, t.ActorKind.GHOST)

    def test_404(self):
        f = FakeTransport().add("GET", f"{BASE}/issues/99/timeline?per_page=100", error(404))
        with self.assertRaises(NotFound):
            tracker(f).list_label_events(99)


class MembershipTest(unittest.TestCase):
    TEAM = f"{API}/orgs/example-org/teams/factory-approvers"

    def test_active(self):
        f = (FakeTransport().add("GET", self.TEAM, ok("team.json"))
             .add("GET", f"{self.TEAM}/memberships/alice", ok("team-membership-active.json")))
        m = tracker(f).team_membership("example-org", "factory-approvers", "alice")
        self.assertIs(m.answer, t.Answer.YES)
        self.assertEqual(m.state, "active")

    def test_pending_is_no(self):
        f = (FakeTransport().add("GET", self.TEAM, ok("team.json"))
             .add("GET", f"{self.TEAM}/memberships/bob", ok("team-membership-pending.json")))
        self.assertIs(tracker(f).team_membership("example-org", "factory-approvers", "bob").answer, t.Answer.NO)

    def test_404_after_visible_team_is_no(self):
        f = (FakeTransport().add("GET", self.TEAM, ok("team.json"))
             .add("GET", f"{self.TEAM}/memberships/carol", error(404)))
        self.assertIs(tracker(f).team_membership("example-org", "factory-approvers", "carol").answer, t.Answer.NO)

    def test_invisible_team_cannot_tell(self):
        f = FakeTransport().add("GET", self.TEAM, error(404))
        m = tracker(f).team_membership("example-org", "factory-approvers", "carol")
        self.assertIs(m.answer, t.Answer.CANNOT_TELL)
        self.assertEqual(len(f.requests), 1)

    def test_403_cannot_tell(self):
        for team_resp, member_resp in ((error(403, "error-forbidden.json"), None),
                                       (ok("team.json"), error(403, "error-forbidden.json"))):
            f = FakeTransport().add("GET", self.TEAM, team_resp)
            if member_resp is not None:
                f.add("GET", f"{self.TEAM}/memberships/alice", member_resp)
            with self.subTest(member=member_resp is not None):
                m = tracker(f).team_membership("example-org", "factory-approvers", "alice")
                self.assertIs(m.answer, t.Answer.CANNOT_TELL)

    def test_expect_id_matches(self):
        f = (FakeTransport().add("GET", self.TEAM, ok("team.json"))
             .add("GET", f"{self.TEAM}/memberships/alice", ok("team-membership-active.json"))
             .add("GET", f"{API}/users/alice", ok("user.json")))
        m = tracker(f).team_membership("example-org", "factory-approvers", "alice", expect_id="1001")
        self.assertIs(m.answer, t.Answer.YES)

    def test_expect_id_renamed_login_cannot_tell(self):
        f = (FakeTransport().add("GET", self.TEAM, ok("team.json"))
             .add("GET", f"{self.TEAM}/memberships/alice", ok("team-membership-active.json"))
             .add("GET", f"{API}/users/alice", ok("user.json")))
        m = tracker(f).team_membership("example-org", "factory-approvers", "alice", expect_id="424242")
        self.assertIs(m.answer, t.Answer.CANNOT_TELL)

    def test_expect_id_user_gone_cannot_tell(self):
        f = (FakeTransport().add("GET", self.TEAM, ok("team.json"))
             .add("GET", f"{self.TEAM}/memberships/alice", ok("team-membership-active.json"))
             .add("GET", f"{API}/users/alice", error(404)))
        m = tracker(f).team_membership("example-org", "factory-approvers", "alice", expect_id="1001")
        self.assertIs(m.answer, t.Answer.CANNOT_TELL)

    def test_bad_names(self):
        with self.assertRaises(ValueError):
            tracker(FakeTransport()).team_membership("example-org", "a/b", "alice")
        with self.assertRaises(ValueError):
            tracker(FakeTransport()).team_membership("example-org", "team", "../x")


class PermissionTest(unittest.TestCase):
    def _perm(self, login, resp, **kw):
        f = FakeTransport().add("GET", f"{BASE}/collaborators/{login}/permission", resp)
        return tracker(f).user_permission(login, **kw)

    def test_triage_is_yes_although_legacy_says_read(self):
        p = self._perm("alice", ok("permission-triage.json"))
        self.assertIs(p.at_least_triage, t.Answer.YES)
        self.assertEqual((p.role, p.permission, p.user_id), ("triage", "read", "1001"))

    def test_read_is_no(self):
        self.assertIs(self._perm("carol", ok("permission-read.json")).at_least_triage, t.Answer.NO)

    def test_custom_read_cannot_tell(self):
        self.assertIs(self._perm("bob", ok("permission-custom-read.json")).at_least_triage, t.Answer.CANNOT_TELL)

    def test_custom_write_is_yes(self):
        self.assertIs(self._perm("bob", ok("permission-custom-write.json")).at_least_triage, t.Answer.YES)

    def test_403_and_404_cannot_tell(self):
        self.assertIs(self._perm("alice", error(403, "error-forbidden.json")).at_least_triage, t.Answer.CANNOT_TELL)
        self.assertIs(self._perm("alice", error(404)).at_least_triage, t.Answer.CANNOT_TELL)

    def test_renamed_login_cannot_tell(self):
        p = self._perm("alice", ok("permission-triage.json"), expect_id="1002")
        self.assertIs(p.at_least_triage, t.Answer.CANNOT_TELL)
        p = self._perm("alice", ok("permission-triage.json"), expect_id="1001")
        self.assertIs(p.at_least_triage, t.Answer.YES)

    def test_server_error_still_raises(self):
        f = FakeTransport().add("GET", f"{BASE}/collaborators/alice/permission",
                                *[error(502, "error-server.json") for _ in range(4)])
        with self.assertRaises(HttpError):
            tracker(f).user_permission("alice")


class WriteTest(unittest.TestCase):
    def test_add_label(self):
        f = FakeTransport().add("POST", f"{BASE}/issues/7/labels", ok("labels-after-add.json"))
        labels = tracker(f).add_label(7, "factory:spec")
        self.assertEqual(labels, ("enhancement", "factory:intent", "factory:spec"))
        self.assertEqual(f.bodies(), [{"labels": ["factory:spec"]}])

    def test_add_label_retried_on_502(self):
        f = FakeTransport().add("POST", f"{BASE}/issues/7/labels", error(502, "error-server.json"),
                                ok("labels-after-add.json"))
        tracker(f).add_label(7, "factory:spec")
        self.assertEqual(len(f.requests), 2)

    def test_remove_label_encodes_name(self):
        f = FakeTransport().add("DELETE", f"{BASE}/issues/7/labels/factory%3Aintent", ok("labels-after-remove.json"))
        self.assertEqual(tracker(f).remove_label(7, "factory:intent"), ("enhancement", "factory:spec"))

    def test_remove_missing_label(self):
        f = FakeTransport().add("DELETE", f"{BASE}/issues/7/labels/factory%3Aintent", error(404))
        with self.assertRaises(NotFound):
            tracker(f).remove_label(7, "factory:intent")

    def test_label_name_checked(self):
        for bad in ("", "a\nb", "x" * 51, "a\x00"):
            with self.subTest(bad=bad), self.assertRaises(ValueError):
                tracker(FakeTransport()).add_label(7, bad)

    def test_add_comment(self):
        f = FakeTransport().add("POST", f"{BASE}/issues/7/comments", ok("comment-created.json", 201))
        c = tracker(f).add_comment(7, "[AI] Spec ready.\n")
        self.assertEqual(c.id, 2500000099)
        self.assertEqual(c.author, t.Actor("149000001", "atra-factory[bot]", t.ActorKind.BOT))
        self.assertFalse(c.edited)
        self.assertEqual(f.bodies(), [{"body": "[AI] Spec ready.\n"}])

    def test_add_comment_not_retried(self):
        f = FakeTransport().add("POST", f"{BASE}/issues/7/comments", error(502, "error-server.json"))
        with self.assertRaises(HttpError):
            tracker(f).add_comment(7, "x")
        self.assertEqual(len(f.requests), 1)

    def test_add_comment_forbidden(self):
        f = FakeTransport().add("POST", f"{BASE}/issues/7/comments", error(403, "error-forbidden.json"))
        with self.assertRaises(AccessDenied):
            tracker(f).add_comment(7, "x")


if __name__ == "__main__":
    unittest.main()
