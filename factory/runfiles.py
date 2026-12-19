"""Run file schemas. Design 8.9: JSON, `"version": 1`, strict.

Unknown fields fail. Each validator returns a list of problems; empty
means valid. Field rules the design leaves open are marked provisional in
docs/notes/step-1-choices.md.
"""

from __future__ import annotations

import re
from typing import Any, Callable

from factory import shipped

Check = Callable[[str, Any, list[str]], None]

HEX40 = r"[0-9a-f]{40}"
HEX64 = r"[0-9a-f]{64}"
HEX16 = r"[0-9a-f]{16}"
CHANGE = r"[a-z0-9-]+"


def _s(pattern: str | None = None, nullable: bool = False, what: str = "") -> Check:
    def check(path: str, v: Any, out: list[str]) -> None:
        if v is None and nullable:
            return
        if not isinstance(v, str) or not v:
            out.append(f"{path}: must be a non-empty string" + (" or null" if nullable else ""))
        elif pattern and not re.fullmatch(pattern, v):
            out.append(f"{path}: must be {what or 'well-formed'}")
    return check


def _enum(values: tuple[str, ...], nullable: bool = False) -> Check:
    def check(path: str, v: Any, out: list[str]) -> None:
        if v is None and nullable:
            return
        if v not in values or not isinstance(v, str):
            out.append(f"{path}: must be one of {', '.join(values)}")
    return check


def _bool(path: str, v: Any, out: list[str]) -> None:
    if not isinstance(v, bool):
        out.append(f"{path}: must be true or false")


def _list(item: Check) -> Check:
    def check(path: str, v: Any, out: list[str]) -> None:
        if not isinstance(v, list):
            out.append(f"{path}: must be a list")
            return
        for i, e in enumerate(v):
            item(f"{path}[{i}]", e, out)
    return check


def _obj(fields: dict[str, tuple[bool, Check]]) -> Check:
    def check(path: str, v: Any, out: list[str]) -> None:
        _check_object(path, v, fields, out)
    return check


def _check_object(path: str, v: Any, fields: dict[str, tuple[bool, Check]], out: list[str]) -> None:
    if not isinstance(v, dict):
        out.append(f"{path or '(root)'}: must be an object")
        return
    for key in v:
        if key not in fields:
            out.append(f"{path + '.' if path else ''}{key}: unknown field")
    for key, (required, check) in fields.items():
        full = f"{path + '.' if path else ''}{key}"
        if key not in v:
            if required:
                out.append(f"{full}: required field is missing")
            continue
        check(full, v[key], out)


def _version(path: str, v: Any, out: list[str]) -> None:
    if not (isinstance(v, int) and not isinstance(v, bool) and v == 1):
        out.append(f"{path}: must be 1")


# --- in/guard.json ----------------------------------------------------------------

GUARD_FIELDS: dict[str, tuple[bool, Check]] = {
    "version": (True, _version),
    "key": (True, _s()),
    "phase": (True, _enum(shipped.PHASES)),
    "run": (True, _s()),
    "runkey": (True, _s(HEX16, what="16 lowercase hex digits")),
    "ref": (True, _s(r"[A-Za-z0-9._/-]+", what="a branch name")),
    "base": (True, _s(HEX40, what="a 40-digit commit ID")),
    "input": (True, _s(nullable=True)),
    "intent": (True, _s(HEX40, nullable=True, what="a 40-digit commit ID")),
    "spec": (True, _s(HEX40, nullable=True, what="a 40-digit commit ID")),
    "plan": (True, _s(HEX40, nullable=True, what="a 40-digit commit ID")),
    "framework": (True, _enum(shipped.FRAMEWORKS, nullable=True)),
    "change": (True, _s(CHANGE, nullable=True, what="a change name ([a-z0-9-]+)")),
    "tickethash": (True, _s(HEX64, what="64 lowercase hex digits")),
    "approver": (True, _s(nullable=True)),
}


def validate_guard(doc: Any) -> list[str]:
    out: list[str] = []
    _check_object("", doc, GUARD_FIELDS, out)
    if out:
        return out
    phase = doc["phase"]
    if phase in ("plan", "build") and doc["approver"] is None:
        out.append(f"approver: required for the {phase} phase")
    if phase not in ("plan", "build") and doc["approver"] is not None:
        out.append(f"approver: only set for the plan and build phases")
    needs = {"spec": ("intent",), "plan": ("intent", "spec"), "build": ("intent", "spec", "plan"),
             "test": ("intent", "spec", "plan")}
    for name in needs.get(phase, ()):
        if doc[name] is None:
            out.append(f"{name}: the {phase} phase needs the approved {name} commit")
    if phase not in ("refine",) and (doc["framework"] is None or doc["change"] is None):
        out.append(f"framework, change: required for the {phase} phase")
    return out


# --- out/result.json --------------------------------------------------------------

RESULT_KINDS = ("assess", "questions", "assumptions", "intent", "spec", "plan", "build", "test")

QUESTION = _obj({
    "id": (True, _s(r"[A-Za-z0-9_-]{1,32}", what="a short ID")),
    "text": (True, _s()),
    "suggested": (True, _s(nullable=True)),
    "blocks": (True, _s(nullable=True)),
})
ASSUMPTION = _obj({
    "id": (True, _s(r"[A-Za-z0-9_-]{1,32}", what="a short ID")),
    "text": (True, _s()),
})

RESULT_FIELDS: dict[str, tuple[bool, Check]] = {
    "version": (True, _version),
    "kind": (True, _enum(RESULT_KINDS)),
    "questions": (False, _list(QUESTION)),
    "assumptions": (False, _list(ASSUMPTION)),
    "verdict": (False, _enum(("ready", "not_ready"))),
    "reasons": (False, _list(_s())),
    "change": (False, _s(CHANGE, what="a change name ([a-z0-9-]+)")),
    "reason_ids": (False, _list(_s(r"[a-z_]{1,32}", what="a reason ID"))),
}

# Provisional: which fields each kind needs and allows.
RESULT_KIND_FIELDS: dict[str, tuple[tuple[str, ...], tuple[str, ...]]] = {
    "assess": (("verdict", "reasons"), ("questions", "reason_ids")),
    "questions": (("questions",), ("assumptions",)),
    "assumptions": (("assumptions",), ()),
    "intent": (("change",), ("assumptions",)),
    "spec": (("change",), ("assumptions",)),
    "plan": (("change",), ("assumptions",)),
    "build": ((), ("assumptions",)),
    "test": ((), ("assumptions",)),
}


def validate_result(doc: Any, max_question_chars: int = 500, require_blocks: bool = False) -> list[str]:
    """`require_blocks`: the phase eagerness is `blockers` (8.9)."""
    out: list[str] = []
    _check_object("", doc, RESULT_FIELDS, out)
    if out:
        return out
    required, optional = RESULT_KIND_FIELDS[doc["kind"]]
    for name in required:
        if name not in doc:
            out.append(f"{name}: required for kind {doc['kind']}")
    for name in doc:
        if name not in ("version", "kind") and name not in required and name not in optional:
            out.append(f"{name}: not allowed for kind {doc['kind']}")
    ids: set[str] = set()
    for i, q in enumerate(doc.get("questions", [])):
        if q["id"] in ids:
            out.append(f"questions[{i}].id: duplicate ID")
        ids.add(q["id"])
        if len(q["text"]) > max_question_chars:
            out.append(f"questions[{i}].text: longer than {max_question_chars} characters")
        if require_blocks and q["blocks"] is None:
            out.append(f"questions[{i}].blocks: required when eagerness is `blockers`")
    if doc["kind"] == "questions" and not doc.get("questions"):
        out.append("questions: must not be empty for kind questions")
    if doc["kind"] == "assess" and doc.get("verdict") == "ready" and (doc.get("questions") or doc.get("reasons")):
        out.append("a ready verdict carries no questions and no reasons")
    for i, a in enumerate(doc.get("assumptions", [])):
        if a["id"] in ids:
            out.append(f"assumptions[{i}].id: duplicate ID")
        ids.add(a["id"])
    return out


# --- out/verdict.json -------------------------------------------------------------

VERDICT_FIELDS: dict[str, tuple[bool, Check]] = {
    "version": (True, _version),
    "ok": (True, _bool),
    "failures": (True, _list(_obj({"check": (True, _s(r"[a-z0-9_.-]+", what="a check name")),
                                   "detail": (True, _s())}))),
}


def validate_verdict(doc: Any) -> list[str]:
    out: list[str] = []
    _check_object("", doc, VERDICT_FIELDS, out)
    if out:
        return out
    if doc["ok"] != (not doc["failures"]):
        out.append("ok: must be true exactly when failures is empty")
    return out


# --- Q&A summary (outside the repo) -----------------------------------------------

QA_FIELDS: dict[str, tuple[bool, Check]] = {
    "version": (True, _version),
    "key": (True, _s()),
    "phase": (True, _enum(shipped.PHASES)),
    "asked_run": (True, _s()),
    "answers": (True, _list(_obj({"id": (True, _s()), "text": (True, _s())}))),
    "confirms": (True, _list(_s())),
    "localonly": (True, _list(_obj({"question": (True, _s()), "answer": (True, _s())}))),
}


def validate_qa(doc: Any) -> list[str]:
    out: list[str] = []
    _check_object("", doc, QA_FIELDS, out)
    return out


VALIDATORS = {
    "guard": validate_guard,
    "result": validate_result,
    "verdict": validate_verdict,
    "qa": validate_qa,
}


# --- in/ticket.json, in/comments.json, in/authors.json (step 4) ------------------
# The design names these files but not their fields; step-4-choices.md does.

TS = r"[0-9]{4}-[0-9]{2}-[0-9]{2}T[0-9]{2}:[0-9]{2}:[0-9]{2}Z"


def _text(path: str, v: Any, out: list[str]) -> None:
    """Any string, empty allowed: ticket text is data."""
    if not isinstance(v, str):
        out.append(f"{path}: must be a string")


def _ids(path: str, v: Any, out: list[str]) -> None:
    if not isinstance(v, list) or any(not isinstance(x, str) or not re.fullmatch(r"[0-9]{1,20}", x) for x in v):
        out.append(f"{path}: must be a list of numeric account IDs")
    elif len(set(v)) != len(v):
        out.append(f"{path}: has duplicates")


TICKET_FIELDS: dict[str, tuple[bool, Check]] = {
    "version": (True, _version),
    "key": (True, _s()),
    "title": (True, _text),
    "body": (True, _text),
    "tickethash": (True, _s(HEX64, what="64 lowercase hex digits")),
}

COMMENT = _obj({
    "id": (True, _s(r"[0-9]{1,20}(-[0-9]{1,20})?", what="a comment ID (GitHub 123, YouTrack 4-56)")),
    "from": (True, _enum(("person", "factory"))),
    "author": (True, _s(r"[0-9]{1,20}(-[0-9]{1,20})?", what="an account ID (GitHub 123, YouTrack 1-5)")),
    "at": (True, _s(TS, what="a UTC time like 2026-12-18T10:00:00Z")),
    "edited": (True, _bool),
    "text": (True, _text),
})

COMMENTS_FIELDS: dict[str, tuple[bool, Check]] = {
    "version": (True, _version),
    "key": (True, _s()),
    "phase": (True, _enum(shipped.PHASES)),
    "since": (True, _s(TS, nullable=True, what="a UTC time")),
    "comments": (True, _list(COMMENT)),
}

def _members(path: str, v: Any, out: list[str]) -> None:
    if not isinstance(v, dict):
        out.append(f"{path}: must be an object")
        return
    for name, ids in v.items():
        if re.fullmatch(r"codeowners|write|group:[A-Za-z0-9._/-]{1,100}", name):
            _ids(f"{path}.{name}", ids, out)
        else:
            out.append(f"{path}.{name}: must be codeowners, write or group:<name>")


AUTHORS_FIELDS: dict[str, tuple[bool, Check]] = {
    "version": (True, _version),
    "members": (True, _members),
}


def validate_ticket(doc: Any) -> list[str]:
    out: list[str] = []
    _check_object("", doc, TICKET_FIELDS, out)
    return out


def validate_comments(doc: Any) -> list[str]:
    out: list[str] = []
    _check_object("", doc, COMMENTS_FIELDS, out)
    return out


def validate_authors(doc: Any) -> list[str]:
    out: list[str] = []
    _check_object("", doc, AUTHORS_FIELDS, out)
    return out
