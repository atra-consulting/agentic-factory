"""Approver specs. Design 7.3, 8.6.

Grammar (provisional, see docs/notes/step-1-choices.md):

    spec  = "group:" name / "users:" id *( "," id )
    name  = 1*( ALPHA / DIGIT / "." / "_" / "-" / "/" )
    id    = 1*( ALPHA / DIGIT / "." / "_" / "-" / ":" / "@" )
"""

import re
from dataclasses import dataclass

_GROUP = re.compile(r"group:([A-Za-z0-9._/-]+)")
_USERS = re.compile(r"users:([A-Za-z0-9._:@-]+(?:,[A-Za-z0-9._:@-]+)*)")


@dataclass(frozen=True)
class ApproverSpec:
    kind: str            # "group" or "users"
    group: str | None
    users: tuple[str, ...]


def parse(value: str) -> ApproverSpec:
    if not isinstance(value, str):
        raise ValueError("must be a string")
    m = _GROUP.fullmatch(value)
    if m:
        return ApproverSpec("group", m.group(1), ())
    m = _USERS.fullmatch(value)
    if m:
        users = tuple(m.group(1).split(","))
        if len(set(users)) != len(users):
            raise ValueError("lists a user twice")
        return ApproverSpec("users", None, users)
    raise ValueError("must be `group:<name>` or `users:<id>,<id>`, with no spaces")
