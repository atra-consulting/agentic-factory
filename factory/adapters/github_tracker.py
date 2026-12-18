"""GitHub Issues tracker adapter. Design 6.2, 7.2, 7.3; ADR-0022.

Reads use GraphQL where REST lacks a field (edit times), and REST elsewhere.
Writes are add label, remove label and post comment. Nothing else is edited.
The adapter translates. The guard decides (ADR-0019).

The shapes follow GitHub's docs. Spike S3 records real responses and checks
them (docs/spikes/s3-github-gate-actors.md).
"""

from __future__ import annotations

import re
import urllib.parse
from typing import Any

from ..http import AccessDenied, HttpClient, NotFound
from . import _parse as p
from .types import (Answer, Comment, Issue, IssueState, LabelAction, LabelEvent, RepoPermission,
                    TeamMembership)

REPO = re.compile(r"([A-Za-z0-9_.-]+)/([A-Za-z0-9_.-]+)")
LOGIN = re.compile(r"[A-Za-z0-9](?:[A-Za-z0-9-]{0,38})(?:\[bot\])?")
SLUG = re.compile(r"[A-Za-z0-9_.-]+")
LABEL_MAX = 50   # GitHub's label name limit

_ACTOR = ("author { __typename login ... on User { databaseId } ... on Bot { databaseId } "
          "... on Mannequin { databaseId } ... on Organization { databaseId } }")

ISSUE_QUERY = (
    "query($owner: String!, $name: String!, $number: Int!) { repository(owner: $owner, name: $name) { "
    "issue(number: $number) { id number title body state createdAt updatedAt lastEditedAt "
    f"{_ACTOR} "
    "labels(first: 100) { totalCount pageInfo { hasNextPage } nodes { name } } "
    "userContentEdits(first: 1) { totalCount } } } }"
)

COMMENTS_QUERY = (
    "query($owner: String!, $name: String!, $number: Int!, $after: String) { "
    "repository(owner: $owner, name: $name) { issue(number: $number) { "
    "comments(first: 100, after: $after) { pageInfo { hasNextPage endCursor } "
    f"nodes {{ id fullDatabaseId body createdAt updatedAt lastEditedAt {_ACTOR} }} }} }} }} }}"
)


def split_repo(repo: str) -> tuple[str, str]:
    m = REPO.fullmatch(repo or "")
    if not m or m.group(2) in (".", ".."):
        raise ValueError("repo must be `owner/name`")
    return m.group(1), m.group(2)


def _number(value: int) -> int:
    if isinstance(value, bool) or not isinstance(value, int) or value < 1:
        raise ValueError("an issue number is a positive integer")
    return value


def _label(name: str) -> str:
    if not isinstance(name, str) or not name or len(name) > LABEL_MAX or any(ord(c) < 32 or c == "\x7f" for c in name):
        raise ValueError("a label name is 1 to 50 printable characters")
    return name


def _login(login: str) -> str:
    if not isinstance(login, str) or not LOGIN.fullmatch(login):
        raise ValueError("not a GitHub login")
    return login


def _seg(value: str) -> str:
    return urllib.parse.quote(value, safe="")


class GitHubTracker:
    """Tracker adapter for one repository's issues."""

    def __init__(self, client: HttpClient, repo: str, max_pages: int = 20):
        self.client = client
        self.owner, self.name = split_repo(repo)
        self.max_pages = max_pages

    @property
    def _base(self) -> str:
        return f"/repos/{_seg(self.owner)}/{_seg(self.name)}"

    # --- Reads ---

    def get_issue(self, number: int) -> Issue:
        """The issue with its raw Markdown body and the body's last edit time.

        REST has no edit time for an issue body, so this is one GraphQL query.
        A pull request number gives NotFound: GraphQL `issue()` resolves issues only.
        """
        n = _number(number)
        data = self.client.graphql(ISSUE_QUERY, {"owner": self.owner, "name": self.name, "number": n})
        repo = data.get("repository")
        if repo is None:
            raise NotFound("POST /graphql: repository not found")
        issue = p.obj(repo, "repository").get("issue")
        if issue is None:
            raise NotFound(f"POST /graphql: issue {n} not found")
        o = p.obj(issue, "issue")
        labels = p.obj(o.get("labels"), "issue.labels")
        if p.boolean(p.obj(labels.get("pageInfo"), "labels.pageInfo"), "hasNextPage", "labels.pageInfo"):
            raise p.fail("issue has more than 100 labels")
        names = tuple(p.string(p.obj(x, "label"), "name", "label") for x in p.lst(labels.get("nodes"), "labels.nodes"))
        edits = p.obj(o.get("userContentEdits"), "issue.userContentEdits")
        state = p.string(o, "state", "issue")
        if state not in ("OPEN", "CLOSED"):
            raise p.fail("issue.state is neither OPEN nor CLOSED")
        got = p.integer(o, "number", "issue")
        if got != n:
            raise p.fail("issue.number differs from the number asked for")
        return Issue(
            number=got,
            node_id=p.string(o, "id", "issue"),
            title=p.string(o, "title", "issue"),
            body=p.string(o, "body", "issue"),
            labels=names,
            state=IssueState(state.lower()),
            author=p.graphql_actor(o.get("author"), "issue.author"),
            created_at=p.timestamp(o, "createdAt", "issue"),
            updated_at=p.timestamp(o, "updatedAt", "issue"),
            last_edited_at=p.timestamp(o, "lastEditedAt", "issue", nullable=True),
            edit_count=p.integer(edits, "totalCount", "userContentEdits"),
        )

    def list_comments(self, number: int) -> tuple[Comment, ...]:
        """All comments, oldest first, with GraphQL `lastEditedAt`.

        IDs are REST numeric IDs (`fullDatabaseId`), since `databaseId` is a
        32-bit Int and comment IDs outgrew it.
        """
        n = _number(number)
        out: list[Comment] = []
        after: str | None = None
        for _ in range(self.max_pages):
            data = self.client.graphql(COMMENTS_QUERY, {"owner": self.owner, "name": self.name, "number": n,
                                                        "after": after})
            repo = data.get("repository")
            issue = p.obj(repo, "repository").get("issue") if repo is not None else None
            if issue is None:
                raise NotFound(f"POST /graphql: issue {n} not found")
            conn = p.obj(p.obj(issue, "issue").get("comments"), "issue.comments")
            for node in p.lst(conn.get("nodes"), "comments.nodes"):
                out.append(_graphql_comment(node))
            page = p.obj(conn.get("pageInfo"), "comments.pageInfo")
            if not p.boolean(page, "hasNextPage", "pageInfo"):
                return tuple(out)
            after = p.string(page, "endCursor", "pageInfo")
        raise p.fail(f"more than {self.max_pages} pages of comments")

    def list_label_events(self, number: int) -> tuple[LabelEvent, ...]:
        """`labeled` and `unlabeled` events from the issue timeline, oldest first.

        This is what the guard re-reads to learn who moved a gate. Webhook
        payloads are hints only (7.3). Sorted by (created_at, id), a stable order
        even if the API's order were not (spike S3, step 6).
        """
        n = _number(number)
        items = self.client.paginate(f"{self._base}/issues/{n}/timeline", max_pages=self.max_pages)
        events: list[LabelEvent] = []
        for item in items:
            o = p.obj(item, "timeline event")
            kind = o.get("event")
            if kind not in ("labeled", "unlabeled"):
                continue
            app = o.get("performed_via_github_app")
            via = p.string(p.obj(app, "performed_via_github_app"), "slug", "app") if app is not None else None
            events.append(LabelEvent(
                id=p.integer(o, "id", "event"),
                node_id=p.string(o, "node_id", "event"),
                action=LabelAction(kind),
                label=p.string(p.obj(o.get("label"), "event.label"), "name", "event.label"),
                actor=p.rest_actor(o.get("actor"), "event.actor"),
                created_at=p.timestamp(o, "created_at", "event"),
                via_app=via,
            ))
        events.sort(key=lambda e: (e.created_at, e.id))
        return tuple(events)

    def team_membership(self, org: str, team: str, login: str,
                        expect_id: str | None = None) -> TeamMembership:
        """Is `login` an active member of `org/team`? Child-team members count (GitHub docs).

        The membership call answers 404 both for "not a member" and for "team not
        visible". So the team is read first: if that fails, the answer is
        CANNOT_TELL, never NO.

        Logins can be renamed and reused. With `expect_id` (the account ID the
        guard saw on the event), an active membership counts only if the login
        still names that account; otherwise CANNOT_TELL. The guard always
        passes it.
        """
        if not SLUG.fullmatch(org or "") or not SLUG.fullmatch(team or ""):
            raise ValueError("org and team must be slugs")
        _login(login)
        base = f"/orgs/{_seg(org)}/teams/{_seg(team)}"
        try:
            self.client.get(base)
        except (NotFound, AccessDenied) as exc:
            return TeamMembership(org, team, login, Answer.CANNOT_TELL, None,
                                  f"cannot read team {org}/{team} (status {exc.status})")
        try:
            data = p.obj(self.client.get(f"{base}/memberships/{_seg(login)}"), "membership")
        except NotFound:
            return TeamMembership(org, team, login, Answer.NO, None, "no membership")
        except AccessDenied:
            return TeamMembership(org, team, login, Answer.CANNOT_TELL, None, "access denied (status 403)")
        state = p.string(data, "state", "membership")
        if state == "active":
            if expect_id is not None:
                try:
                    uid = p.rest_actor(self.client.get(f"/users/{_seg(login)}"), "user").id
                except (NotFound, AccessDenied) as exc:
                    return TeamMembership(org, team, login, Answer.CANNOT_TELL, state,
                                          f"cannot read user {login} (status {exc.status})")
                if uid != expect_id:
                    return TeamMembership(org, team, login, Answer.CANNOT_TELL, state,
                                          "the login names another account than expected")
            return TeamMembership(org, team, login, Answer.YES, state, "active member")
        if state == "pending":
            return TeamMembership(org, team, login, Answer.NO, state, "invitation pending")
        return TeamMembership(org, team, login, Answer.CANNOT_TELL, state, "unknown membership state")

    def user_permission(self, login: str, expect_id: str | None = None) -> RepoPermission:
        """Does `login` hold triage or more on the repo?

        Uses `role_name`, since the legacy `permission` maps triage to read.
        A custom role whose legacy permission is `read` may be based on read or
        triage, so that is CANNOT_TELL. With `expect_id`, a login that now names
        another account is CANNOT_TELL too.
        """
        _login(login)
        try:
            data = p.obj(self.client.get(f"{self._base}/collaborators/{_seg(login)}/permission"), "permission")
        except (NotFound, AccessDenied) as exc:
            return RepoPermission(login, None, None, None, Answer.CANNOT_TELL, f"status {exc.status}")
        role = p.string(data, "role_name", "permission")
        legacy = p.string(data, "permission", "permission")
        user = data.get("user")
        uid = p.rest_actor(user, "permission.user").id if user is not None else None
        if expect_id is not None and uid != expect_id:
            return RepoPermission(login, uid, role, legacy, Answer.CANNOT_TELL,
                                  "the login names another account than expected")
        if role in ("triage", "write", "maintain", "admin"):
            answer, detail = Answer.YES, f"role {role}"
        elif role in ("read", "none", ""):
            answer, detail = Answer.NO, f"role {role or 'none'}"
        elif legacy in ("write", "admin"):
            answer, detail = Answer.YES, f"custom role {role} on {legacy}"
        elif legacy in ("read", "none"):
            answer, detail = (Answer.NO, f"custom role {role} with no access") if legacy == "none" else \
                (Answer.CANNOT_TELL, f"custom role {role}: read or triage")
        else:
            answer, detail = Answer.CANNOT_TELL, f"unknown permission {legacy}"
        return RepoPermission(login, uid, role, legacy, answer, detail)

    # --- Writes (guard, publish and failure job only, 6.1) ---

    def add_label(self, number: int, label: str) -> tuple[str, ...]:
        """Add one label. Returns the issue's labels after the call.

        GitHub creates a repo label that does not exist yet. `init` creates
        the factory labels, so this should not happen.
        """
        n = _number(number)
        data = self.client.request_json("POST", f"{self._base}/issues/{n}/labels",
                                        body={"labels": [_label(label)]}, idempotent=True).data
        return _label_names(data)

    def remove_label(self, number: int, label: str) -> tuple[str, ...]:
        """Remove one label. Returns the labels left. NotFound if the issue lacks it."""
        n = _number(number)
        data = self.client.request_json("DELETE", f"{self._base}/issues/{n}/labels/{_seg(_label(label))}").data
        return _label_names(data)

    def add_comment(self, number: int, body: str) -> Comment:
        """Post a comment. Never retried after a server error: a retry could post twice."""
        n = _number(number)
        if not isinstance(body, str) or not body:
            raise ValueError("a comment needs a body")
        data = self.client.request_json("POST", f"{self._base}/issues/{n}/comments", body={"body": body}).data
        return rest_comment(data)


def _label_names(data: Any) -> tuple[str, ...]:
    return tuple(p.string(p.obj(x, "label"), "name", "label") for x in p.lst(data, "labels"))


def _graphql_comment(node: Any) -> Comment:
    o = p.obj(node, "comment")
    return Comment(
        id=p.big_int(o, "fullDatabaseId", "comment"),
        node_id=p.string(o, "id", "comment"),
        author=p.graphql_actor(o.get("author"), "comment.author"),
        body=p.string(o, "body", "comment"),
        created_at=p.timestamp(o, "createdAt", "comment"),
        updated_at=p.timestamp(o, "updatedAt", "comment"),
        last_edited_at=p.timestamp(o, "lastEditedAt", "comment", nullable=True),
    )


def rest_comment(data: Any) -> Comment:
    """A REST issue comment. REST has no edit time, so `last_edited_at` is None."""
    o = p.obj(data, "comment")
    return Comment(
        id=p.integer(o, "id", "comment"),
        node_id=p.string(o, "node_id", "comment"),
        author=p.rest_actor(o.get("user"), "comment.user"),
        body=p.string(o, "body", "comment"),
        created_at=p.timestamp(o, "created_at", "comment"),
        updated_at=p.timestamp(o, "updated_at", "comment"),
        last_edited_at=None,
    )
