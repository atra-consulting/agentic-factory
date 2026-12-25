"""Probe ops for the guard and fetch (#38). The Go twin is `cmd/factory-probe/guard.go`.

`encode` writes the guard's and fetch's inputs as JSON; the ops read them back.
"""

import dataclasses
from collections.abc import Mapping
from datetime import datetime

from factory import envcheck, effects, fetch, guard, jsonio, snapshot
from factory.adapters.types import Actor, ActorKind, Comment, Issue, IssueState
from factory.exits import FactoryExit


def encode(value):
    if dataclasses.is_dataclass(value):
        return {f.name: encode(getattr(value, f.name)) for f in dataclasses.fields(value)}
    if isinstance(value, (set, frozenset)):
        return sorted(encode(v) for v in value)
    if isinstance(value, Mapping):
        return {k: encode(v) for k, v in value.items()}
    if isinstance(value, (list, tuple)):
        return [encode(v) for v in value]
    if isinstance(value, datetime):
        return value.isoformat()
    return value


def _snapshot(d: dict) -> guard.Snapshot:
    d = dict(d)
    d["labels"] = frozenset(d["labels"])
    d["label_events"] = tuple(guard.LabelEvent(**e) for e in d["label_events"])
    d["comments"] = tuple(guard.Comment(**c) for c in d["comments"])
    d["commits"] = {k: guard.Commit(c["sha"], tuple(c["parents"]), tuple(c["added"]), tuple(c["changed"]))
                    for k, c in d["commits"].items()}
    d["group_members"] = {k: frozenset(v) for k, v in d["group_members"].items()}
    d["on_default_branch"] = frozenset(d["on_default_branch"])
    d["pr"] = guard.PullRequest(**d["pr"]) if d["pr"] else None
    return guard.Snapshot(**d)


def _decide(q):
    d = guard.decide(_snapshot(q["snapshot"]))
    return {"outcome": d.outcome, "exit_code": int(d.exit_code), "reason": d.reason, "phase": d.phase,
            "actions": [{"kind": a.kind, "marker_kind": a.marker_kind, "state": a.state,
                         "fields": None if a.fields is None else [[k, v] for k, v in a.fields.items()]}
                        for a in d.actions],
            "guard_file": None if d.guard_file is None else [[k, v] for k, v in d.guard_file.items()]}


def _at(text):
    return None if text is None else datetime.fromisoformat(text)


def _actor(d):
    return Actor(d["id"], d["login"], ActorKind(d["kind"]))


def _fetch_build(q):
    i = q["issue"]
    issue = Issue(i["number"], i["node_id"], i["title"], i["body"], tuple(i["labels"]), IssueState(i["state"]),
                  _actor(i["author"]), _at(i["created_at"]), _at(i["updated_at"]), _at(i["last_edited_at"]),
                  i["edit_count"], i["key"])
    comments = tuple(Comment(c["id"], c["node_id"], _actor(c["author"]), c["body"], _at(c["created_at"]),
                             _at(c["updated_at"]), _at(c["last_edited_at"])) for c in q["comments"])
    members = {k: frozenset(v) for k, v in q["members"].items()}
    try:
        result = fetch.build(q["guard"], q["cfg"], issue, comments, members)
    except FactoryExit as exc:
        return {"exit": int(exc.code), "message": exc.message}
    return {"ticket": jsonio.dumps(result.ticket), "comments": jsonio.dumps(result.comments)}


OPS = {
    "decide": _decide,
    "reverify": lambda q: guard.reverify(_snapshot(q["snapshot"]), q["doc"]),
    "fetch_build": _fetch_build,
    "job_env": lambda q: envcheck.check_job_env(q["job"], q["env"]),
    "codeowners": lambda q: sorted(snapshot.codeowner_logins(q["text"])),
    "comment_body": lambda q: effects.comment_body(q["kind"], dict(q["fields"]), q["extra"]),
    "change_name": lambda q: guard.change_name(q["key"]),
}
