"""Who holds which role. Shared by the guard and fetch, so both apply one rule.

`group_members` maps `group:<name>`, `codeowners` or `write` to the account
IDs the adapters resolved. Groups keep their prefix, so a group named
`write` never meets the built-in `write` set. An unknown group is empty:
fail closed.
"""

from __future__ import annotations

from typing import Mapping

from factory import approvers

GATE_ROLES = ("intent_approvers", "spec_approvers", "plan_approvers")


def in_spec(user: str, spec: str, group_members: Mapping[str, frozenset[str]]) -> bool:
    parsed = approvers.parse(spec)
    if parsed.kind == "users":
        return user in parsed.users
    members = group_members.get(f"group:{parsed.group}") if parsed.group else None
    return members is not None and user in members


def in_role(cfg: dict, user: str, role: str, group_members: Mapping[str, frozenset[str]]) -> bool:
    if role == "gate1_actors":
        spec = cfg["tracker"]["gate1_actors"]
    elif role in GATE_ROLES:
        spec = cfg["gates"][role]
    elif role == "reporters":
        spec = cfg["tracker"]["reporters"]
        if spec == "gate1_actors":
            return in_role(cfg, user, "gate1_actors", group_members)
    else:
        raise ValueError(role)
    return in_spec(user, spec, group_members)


def is_comment_author(cfg: dict, user: str, group_members: Mapping[str, frozenset[str]]) -> bool:
    for entry in cfg["tracker"]["comment_authors"]:
        if entry.startswith("group:"):
            if in_spec(user, entry, group_members):
                return True
        elif entry in ("gate1_actors", *GATE_ROLES):
            if in_role(cfg, user, entry, group_members):
                return True
        # `codeowners` and `write` need host data; the caller resolves them
        # into group_members under these names.
        elif user in group_members.get(entry, frozenset()):
            return True
    return False
