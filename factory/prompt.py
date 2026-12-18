"""Prompt building (10.3, 12.2). Pure.

Ticket text enters a prompt only as the `{ticket_block}` placeholder. The
block is JSON with `<`, `>` and `&` escaped, so ticket text can never write
the template's closing marker (for example `TICKET>>>`). Plan and build runs
get no ticket text (12.2): only the comments since the last approval.
"""

from __future__ import annotations

import json
from typing import Any

from factory.exits import Exit, FactoryExit

# Phases whose prompt may see the ticket title and description (12.2).
TICKET_TEXT_PHASES = ("refine", "intent", "spec")


def _escape(text: str) -> str:
    return text.replace("&", "\\u0026").replace("<", "\\u003c").replace(">", "\\u003e")


def ticket_block(ticket: dict, comments: dict, phase: str, caps: dict) -> str:
    """The data block. Over a cap: exit 3, never a cut (12.2)."""
    chars = len(ticket["title"]) + len(ticket["body"])
    if chars > caps["max_ticket_chars"]:
        raise FactoryExit(Exit.CHECK_FAILED, f"ticket text has {chars} characters; the cap is {caps['max_ticket_chars']}")
    for c in comments["comments"]:
        if len(c["text"]) > caps["max_comment_chars"]:
            raise FactoryExit(Exit.CHECK_FAILED,
                              f"comment {c['id']} has {len(c['text'])} characters; the cap is {caps['max_comment_chars']}")
    data: dict[str, Any] = {"key": ticket["key"]}
    if phase in TICKET_TEXT_PHASES:
        data["title"] = ticket["title"]
        data["description"] = ticket["body"]
    data["comments"] = [{"from": c["from"], "at": c["at"], "text": c["text"]} for c in comments["comments"]]
    return _escape(json.dumps(data, ensure_ascii=False, indent=1))


def render(template: str, block: str, change: str) -> str:
    """Replace exactly `{ticket_block}` and `{change}`. No other expansion (10.3).

    `{change}` goes first, so a `{change}` inside ticket text stays as written.
    """
    return template.replace("{change}", change).replace("{ticket_block}", block)


# Structured result (8.9) per phase: which kinds the model may return.
PHASE_KINDS = {
    "spec": ("spec", "questions"),
    "plan": ("plan", "questions"),
    "build": ("build", "questions"),
}

RESULT_INSTRUCTION = (
    "\n\nWhen you are done, answer only with the structured result. "
    "Use kind \"{done}\" when the files are written. Use kind \"questions\" only when you cannot "
    "go on without an answer; then write no files. List each assumption you made."
)


def result_schema(phase: str, max_question_chars: int) -> dict:
    kinds = list(PHASE_KINDS[phase])
    item_id = {"type": "string", "pattern": "^[A-Za-z0-9_-]{1,32}$"}
    return {
        "type": "object",
        "additionalProperties": False,
        "required": ["kind", "assumptions"],
        "properties": {
            "kind": {"type": "string", "enum": kinds},
            "questions": {"type": "array", "items": {
                "type": "object", "additionalProperties": False,
                "required": ["id", "text", "suggested", "blocks"],
                "properties": {"id": item_id,
                               "text": {"type": "string", "minLength": 1, "maxLength": max_question_chars},
                               "suggested": {"type": ["string", "null"]},
                               "blocks": {"type": ["string", "null"]}}}},
            "assumptions": {"type": "array", "items": {
                "type": "object", "additionalProperties": False, "required": ["id", "text"],
                "properties": {"id": item_id, "text": {"type": "string", "minLength": 1}}}},
        },
    }


def result_doc(structured: Any, phase: str, change: str) -> dict:
    """Turn the model's structured output into `out/result.json` fields.

    The core sets `version` and `change`; the model never names the change.
    Shape problems are left to `runfiles.validate_result` in the check step.
    """
    if not isinstance(structured, dict):
        raise FactoryExit(Exit.CHECK_FAILED, "the harness returned no structured result")
    doc = {"version": 1, **{k: v for k, v in structured.items() if k in ("kind", "questions", "assumptions")}}
    if doc.get("kind") in ("spec", "plan"):
        doc["change"] = change
    if doc.get("kind") != "questions":
        doc.pop("questions", None)
    return doc
