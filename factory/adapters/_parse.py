"""Strict readers for API responses. A shape the code does not expect is a
transport error (exit 5), never a guess."""

from __future__ import annotations

import re
from datetime import datetime, timezone
from typing import Any

from ..http import HttpError
from .types import Actor, ActorKind

_TS = re.compile(r"\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}(?:\.\d{1,6})?Z")
SHA = re.compile(r"[0-9a-f]{40}")


class ShapeError(HttpError):
    """The response did not have the documented shape."""


def fail(what: str) -> ShapeError:
    return ShapeError(f"unexpected response shape: {what}")


def obj(value: Any, what: str) -> dict:
    if not isinstance(value, dict):
        raise fail(f"{what} is not an object")
    return value


def lst(value: Any, what: str) -> list:
    if not isinstance(value, list):
        raise fail(f"{what} is not a list")
    return value


def string(o: dict, key: str, what: str, nullable: bool = False) -> str | None:
    v = o.get(key)
    if v is None and nullable:
        return None
    if not isinstance(v, str):
        raise fail(f"{what}.{key} is not a string")
    return v


def integer(o: dict, key: str, what: str) -> int:
    v = o.get(key)
    if isinstance(v, bool) or not isinstance(v, int):
        raise fail(f"{what}.{key} is not an integer")
    return v


def big_int(o: dict, key: str, what: str) -> int:
    """GraphQL BigInt comes as a string of digits; accept an integer too."""
    v = o.get(key)
    if isinstance(v, str) and v.isascii() and v.isdigit():
        return int(v)
    if isinstance(v, int) and not isinstance(v, bool):
        return v
    raise fail(f"{what}.{key} is not an ID number")


def boolean(o: dict, key: str, what: str) -> bool:
    v = o.get(key)
    if not isinstance(v, bool):
        raise fail(f"{what}.{key} is not a boolean")
    return v


def timestamp(o: dict, key: str, what: str, nullable: bool = False) -> datetime | None:
    v = o.get(key)
    if v is None and nullable:
        return None
    if not isinstance(v, str) or not _TS.fullmatch(v):
        raise fail(f"{what}.{key} is not a UTC timestamp")
    base = v[:-1]
    fmt = "%Y-%m-%dT%H:%M:%S.%f" if "." in base else "%Y-%m-%dT%H:%M:%S"
    return datetime.strptime(base, fmt).replace(tzinfo=timezone.utc)


def sha(o: dict, key: str, what: str, nullable: bool = False) -> str | None:
    v = string(o, key, what, nullable)
    if v is not None and not SHA.fullmatch(v):
        raise fail(f"{what}.{key} is not a commit SHA")
    return v


_KINDS = {k.value: k for k in ActorKind if k not in (ActorKind.GHOST, ActorKind.OTHER)}


def rest_actor(value: Any, what: str) -> Actor:
    """A REST `Simple User`. Null or `ghost` means a deleted account."""
    if value is None:
        return Actor(None, "ghost", ActorKind.GHOST)
    o = obj(value, what)
    login = string(o, "login", what)
    uid = integer(o, "id", what)
    kind = _KINDS.get(o.get("type"), ActorKind.OTHER)
    if login == "ghost":
        return Actor(None, "ghost", ActorKind.GHOST)
    return Actor(str(uid), login, kind)


def graphql_actor(value: Any, what: str) -> Actor:
    """A GraphQL `Actor` with `__typename`, `login` and `databaseId` from fragments."""
    if value is None:
        return Actor(None, "ghost", ActorKind.GHOST)
    o = obj(value, what)
    login = string(o, "login", what)
    kind = _KINDS.get(o.get("__typename"), ActorKind.OTHER)
    db = o.get("databaseId")
    if kind is ActorKind.OTHER or db is None:
        return Actor(None, login, ActorKind.OTHER)
    if isinstance(db, bool) or not isinstance(db, int):
        raise fail(f"{what}.databaseId is not an integer")
    if login == "ghost":
        return Actor(None, "ghost", ActorKind.GHOST)
    return Actor(str(db), login, kind)
