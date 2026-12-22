"""YouTrack tracker adapter (REST). Design 6.2, ext-jira-youtrack.md; OQ 55.

The factory state lives in one single-value enum field of its own (default
`Factory`), not in `State`: a person adds the field and its values to the
project. Its history stands in for GitHub's label events: a change from A to
B reads as "A removed" then "B added". An empty field means "not in the
factory" (backlog or done).

Shapes follow JetBrains' REST docs, not records. The first live run checks
them (docs/setup/youtrack.md). Enum values are read by `name`, never by
`localizedName`: the UI shows translated names (spike: "Done" shows as
"Erledigt").

Identity: account IDs are YouTrack user IDs such as `1-5`. A change made by
a workflow rule carries the person whose action fired it, so the factory
field must have no workflow rules (T27, OQ 55). The adapter cannot see that.
"""

from __future__ import annotations

import re
import urllib.parse
from datetime import datetime, timezone
from typing import Any

from ..http import HttpClient, NotFound
from . import _parse as p
from .types import (Actor, ActorKind, Answer, Comment, Issue, IssueState, LabelAction, LabelEvent, RepoPermission,
                    TeamMembership)

KEY = re.compile(r"[A-Z][A-Z0-9_]{0,19}-[1-9][0-9]{0,9}")
VALUE_MAX = 100
PAGE = 100

_USER = "id,login,ringId,$type"
ISSUE_FIELDS = (f"id,idReadable,summary,description,created,updated,resolved,reporter({_USER}),"
                "customFields(name,$type,value(name,$type))")
COMMENT_FIELDS = f"id,text,created,updated,deleted,author({_USER})"
FIELD_ACTIVITY = (f"id,timestamp,author({_USER}),field(name,presentation,customField(name)),"
                  "added(name,$type),removed(name,$type)")
EDIT_ACTIVITY = f"id,timestamp,author({_USER})"


def _key(value: str) -> str:
    if not isinstance(value, str) or not KEY.fullmatch(value):
        raise ValueError("a YouTrack key looks like AH-12")
    return value


def _value(name: str) -> str:
    if not isinstance(name, str) or not name or len(name) > VALUE_MAX or any(ord(c) < 32 or c == "\x7f" for c in name):
        raise ValueError("a field value is 1 to 100 printable characters")
    return name


def _ms(o: dict, key: str, what: str, nullable: bool = False) -> datetime | None:
    v = o.get(key)
    if v is None and nullable:
        return None
    if isinstance(v, bool) or not isinstance(v, int) or v < 0:
        raise p.fail(f"{what}.{key} is not a time in milliseconds")
    return datetime.fromtimestamp(v / 1000, tz=timezone.utc)


class YouTrackTracker:
    """Tracker adapter for one YouTrack site. Keys carry the project (`AH-12`)."""

    def __init__(self, client: HttpClient, state_field: str, bot_id: str | None, max_pages: int = 20):
        self.client = client
        self.state_field = _value(state_field)
        self.bot_id = bot_id
        self.max_pages = max_pages

    def _actor(self, value: Any, what: str) -> Actor:
        if value is None:
            return Actor(None, "deleted", ActorKind.GHOST)
        o = p.obj(value, what)
        uid = o.get("id")
        login = o.get("login") if isinstance(o.get("login"), str) else ""
        if not isinstance(uid, str) or not re.fullmatch(r"[0-9]{1,20}-[0-9]{1,20}", uid):
            return Actor(None, login or "unknown", ActorKind.OTHER)
        kind = ActorKind.BOT if self.bot_id is not None and uid == self.bot_id else ActorKind.USER
        return Actor(uid, login, kind)

    def _pages(self, path: str, fields: str, extra: dict | None = None) -> list:
        out: list = []
        for page in range(self.max_pages):
            params = {"fields": fields, **(extra or {}), "$skip": page * PAGE, "$top": PAGE}
            items = p.lst(self.client.get(path, params), path)
            out += items
            if len(items) < PAGE:
                return out
        raise p.fail(f"more than {self.max_pages} pages from {path}")

    def _path(self, key: str, tail: str = "") -> str:
        return f"/api/issues/{urllib.parse.quote(_key(key), safe='')}{tail}"

    # --- Reads ---

    def get_issue(self, key: str) -> Issue:
        o = p.obj(self.client.get(self._path(key), {"fields": ISSUE_FIELDS}), "issue")
        got = p.string(o, "idReadable", "issue")
        if got != key:
            raise p.fail("issue.idReadable differs from the key asked for")
        labels: tuple[str, ...] = ()
        found = False
        for f in p.lst(o.get("customFields"), "issue.customFields"):
            f = p.obj(f, "customField")
            if f.get("name") != self.state_field:
                continue
            found = True
            v = f.get("value")
            if isinstance(v, list):
                raise p.fail(f"field {self.state_field} holds more than one value: it must be a single enum")
            if v is not None:
                labels = (p.string(p.obj(v, "value"), "name", "value"),)
        if not found:
            raise p.fail(f"the project has no field {self.state_field!r}, or the token cannot see it")
        edits = self._pages(self._path(key, "/activities"), EDIT_ACTIVITY,
                            {"categories": "SummaryCategory,DescriptionCategory"})
        times = [_ms(p.obj(a, "activity"), "timestamp", "activity") for a in edits]
        return Issue(
            number=int(key.rsplit("-", 1)[1]),
            node_id=p.string(o, "id", "issue"),
            title=p.string(o, "summary", "issue"),
            body=p.string(o, "description", "issue", nullable=True) or "",
            labels=labels,
            state=IssueState.CLOSED if o.get("resolved") is not None else IssueState.OPEN,
            author=self._actor(o.get("reporter"), "issue.reporter"),
            created_at=_ms(o, "created", "issue"),
            updated_at=_ms(o, "updated", "issue"),
            last_edited_at=max(times) if times else None,
            edit_count=len(times),
            key=got,
        )

    def list_comments(self, key: str) -> tuple[Comment, ...]:
        """All comments, oldest first. Deleted ones are left out. A comment the
        token cannot see is not here at all: the bot must see every visibility."""
        out = []
        for item in self._pages(self._path(key, "/comments"), COMMENT_FIELDS):
            o = p.obj(item, "comment")
            if o.get("deleted") is True:
                continue
            created = _ms(o, "created", "comment")
            updated = _ms(o, "updated", "comment", nullable=True)
            cid = p.string(o, "id", "comment")
            out.append(Comment(id=cid, node_id=cid, author=self._actor(o.get("author"), "comment.author"),
                               body=p.string(o, "text", "comment", nullable=True) or "", created_at=created,
                               updated_at=updated or created, last_edited_at=updated))
        out.sort(key=lambda c: c.created_at)
        return tuple(out)

    def list_label_events(self, key: str) -> tuple[LabelEvent, ...]:
        """Changes of the factory field, oldest first. Within one change the
        removal comes before the addition."""
        events: list[LabelEvent] = []
        for item in self._pages(self._path(key, "/activities"), FIELD_ACTIVITY, {"categories": "CustomFieldCategory"}):
            o = p.obj(item, "activity")
            field = o.get("field") if isinstance(o.get("field"), dict) else {}
            custom = field.get("customField") if isinstance(field.get("customField"), dict) else {}
            if self.state_field not in (field.get("name"), field.get("presentation"), custom.get("name")):
                continue
            aid = p.string(o, "id", "activity")
            at = _ms(o, "timestamp", "activity")
            actor = self._actor(o.get("author"), "activity.author")
            for action, name in ((LabelAction.UNLABELED, "removed"), (LabelAction.LABELED, "added")):
                vals = o.get(name)
                vals = [] if vals is None else (vals if isinstance(vals, list) else [vals])
                for v in vals:
                    events.append(LabelEvent(id=f"{aid}/{name}", node_id=aid, action=action,
                                             label=p.string(p.obj(v, "value"), "name", "value"),
                                             actor=actor, created_at=at, via_app=None))
        events.sort(key=lambda e: e.created_at)  # stable: keeps removal before addition
        return tuple(events)

    def team_membership(self, org: str, team: str, login: str, expect_id: str | None = None) -> TeamMembership:
        """`group:` approvers are GitHub teams. Never true on YouTrack (fail closed)."""
        return TeamMembership(org, team, login, Answer.CANNOT_TELL, None, "YouTrack has no GitHub teams")

    def user_permission(self, login: str, expect_id: str | None = None) -> RepoPermission:
        return RepoPermission(login, None, None, None, Answer.CANNOT_TELL, "YouTrack users hold no repo role")

    # --- Writes (guard, publish and failure job only, 6.1) ---

    def _set(self, key: str, value: str | None) -> tuple[str, ...]:
        body = {"customFields": [{"name": self.state_field, "$type": "SingleEnumIssueCustomField",
                                  "value": None if value is None else {"name": _value(value)}}]}
        self.client.request_json("POST", self._path(key), params={"fields": "id"}, body=body, idempotent=True)
        return self.get_issue(key).labels

    def add_label(self, key: str, label: str) -> tuple[str, ...]:
        """Set the factory field. Returns its value after the call."""
        return self._set(key, label)

    def remove_label(self, key: str, label: str) -> tuple[str, ...]:
        """Clear the field if it holds `label`. NotFound otherwise, as on GitHub."""
        if label not in self.get_issue(key).labels:
            raise NotFound(f"{key} does not hold {label}", 404)
        return self._set(key, None)

    def add_comment(self, key: str, body: str) -> Comment:
        """Post a comment. Never retried after a server error: a retry could post twice."""
        if not isinstance(body, str) or not body:
            raise ValueError("a comment needs a body")
        o = p.obj(self.client.request_json("POST", self._path(key, "/comments"), params={"fields": COMMENT_FIELDS},
                                           body={"text": body}).data, "comment")
        created = _ms(o, "created", "comment")
        cid = p.string(o, "id", "comment")
        return Comment(id=cid, node_id=cid, author=self._actor(o.get("author"), "comment.author"),
                       body=p.string(o, "text", "comment", nullable=True) or "", created_at=created,
                       updated_at=_ms(o, "updated", "comment", nullable=True) or created, last_edited_at=None)
