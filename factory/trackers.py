"""Which tracker adapter, and how a ticket key reads on it. Design 6.2.

GitHub Issues keys are issue numbers (`123`). YouTrack keys carry the
project (`AH-12`). Each key passes its tracker's fixed shape and the
config's `key_pattern` before any use: branch names come from it (12.8).
"""

from __future__ import annotations

import re

from factory.exits import Exit, FactoryExit

KEY_SHAPE = {
    "github-issues": re.compile(r"[1-9][0-9]{0,9}"),
    "youtrack": re.compile(r"[A-Z][A-Z0-9_]{0,19}-[1-9][0-9]{0,9}"),
}
BUILT = tuple(KEY_SHAPE)
DEFAULT_STATE_FIELD = "Factory"


def require_built(cfg: dict) -> str:
    ttype = cfg["tracker"]["type"]
    if ttype not in BUILT:
        raise FactoryExit(Exit.CONFIG_INVALID, f"tracker type {ttype} is not built yet ({', '.join(BUILT)} are)")
    return ttype


def key_ok(cfg: dict, key: str) -> bool:
    shape = KEY_SHAPE.get(cfg["tracker"]["type"])
    return bool(shape and isinstance(key, str) and shape.fullmatch(key) and re.fullmatch(cfg["key_pattern"], key))


def check_key(cfg: dict, key: str) -> str:
    require_built(cfg)
    if not key_ok(cfg, key):
        raise FactoryExit(Exit.REFUSED, f"key {key!r} does not match key_pattern")
    return key


def ref(cfg: dict, key: str):
    """What the adapter takes: the number on GitHub Issues, the key on YouTrack."""
    return int(key) if cfg["tracker"]["type"] == "github-issues" else key


def make(cfg: dict, token: str | None, log=None):
    """The adapter. API URLs come from the fixed GitHub URL or the reviewed
    config, never from a runner variable: nothing can redirect the token (12.4)."""
    from factory.http import HttpClient
    ttype = require_built(cfg)
    if not token:
        raise FactoryExit(Exit.CRASH, "FACTORY_TRACKER_TOKEN must be set")
    t = cfg["tracker"]
    if ttype == "github-issues":
        from factory.adapters.github_tracker import GitHubTracker
        return GitHubTracker(HttpClient("https://api.github.com", token, log=log), t["repo"])
    from factory.adapters.youtrack_tracker import YouTrackTracker
    bot = t.get("bot_account_id")
    return YouTrackTracker(HttpClient(t["site"], token, log=log, github=False),
                           t.get("state_field") or DEFAULT_STATE_FIELD, str(bot) if bot is not None else None)
