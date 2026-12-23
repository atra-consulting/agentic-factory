"""`factory fetch` (6.1, 11.4): read the ticket and authorized comments.

Writes `in/ticket.json` and `in/comments.json` for the agent. Holds only a
tracker read token. The ticket text and comments are untrusted data (12.2):
this step copies them, it never acts on them.

`build()` is pure: tests feed it adapter objects. `run()` does the I/O.
"""

from __future__ import annotations

import os
from dataclasses import dataclass
from datetime import datetime, timezone
from pathlib import Path
from typing import Any, Callable, Mapping

from factory import config, envcheck, jsonio, markers, roles, runfiles, trackers
from factory.adapters.types import ActorKind, Comment, Issue, IssueState
from factory.exits import Exit, FactoryExit

# Which gate marker is "the last approval" for each phase (6.1), and which
# guard.json field its commit must match.
APPROVAL = {"plan": ("gate3", "spec"), "build": ("gate4", "plan"), "test": ("gate4", "plan")}

# Hard limits, so a flooded ticket cannot blow up the prompt. Over a limit,
# fetch fails (exit 3); it never drops comments silently.
MAX_COMMENTS = 500
MAX_TOTAL_CHARS = 1_000_000


@dataclass(frozen=True)
class FetchResult:
    ticket: dict
    comments: dict


def _iso(at: datetime) -> str:
    return at.astimezone(timezone.utc).strftime("%Y-%m-%dT%H:%M:%SZ")


def _fail(message: str) -> FactoryExit:
    return FactoryExit(Exit.CHECK_FAILED, message)


def _is_bot(c: Comment, bot_id: str) -> bool:
    return c.author.kind is ActorKind.BOT and c.author.id == bot_id


def _marker(c: Comment) -> markers.Marker | None:
    try:
        return markers.extract(c.body)
    except markers.MarkerError:
        return None


def _strip_marker(body: str) -> str:
    """Drop the marker line from a bot comment: the agent needs the text only."""
    lines = body.replace("\r\n", "\n").replace("\r", "\n").split("\n")
    kept = [ln for ln in lines if not ln.startswith(markers.PREFIX)]
    return "\n".join(kept).rstrip("\n")


def _effective_at(c: Comment) -> datetime:
    """Same rule as the snapshot: an edited comment counts at its edit time."""
    edited = c.last_edited_at or (c.updated_at if c.edited else None)
    return max(c.created_at, edited) if edited else c.created_at


def load_authors(path: Path) -> dict[str, frozenset[str]]:
    """`in/authors.json` from the guard: resolved `codeowners`, `write` and
    `group:` members. Missing means none: those entries then match nobody."""
    if not path.exists():
        return {}
    try:
        doc = jsonio.load_file(path)
    except jsonio.StrictJSONError as exc:
        raise _fail(f"in/authors.json: {exc}") from None
    problems = runfiles.validate_authors(doc)
    if problems:
        raise _fail("in/authors.json: " + "; ".join(problems))
    # Same keys as the guard's snapshot: `codeowners`, `write`, `group:<name>`.
    return {name: frozenset(ids) for name, ids in doc["members"].items()}


def build(guard: Mapping[str, Any], cfg: dict, issue: Issue, comments: tuple[Comment, ...],
          group_members: Mapping[str, frozenset[str]]) -> FetchResult:
    """Pure: check the ticket against the guard's view, select comments."""
    key, phase = guard["key"], guard["phase"]
    if issue.ticket_key != key:
        raise _fail(f"issue {issue.ticket_key} is not ticket {key}")
    if issue.state is not IssueState.OPEN:
        raise _fail("the ticket was closed after the guard ran")
    if markers.ticket_hash(issue.title, issue.body) != guard["tickethash"]:
        raise _fail("ticket_changed: title or description changed after the guard ran")

    bot_id = str(cfg["tracker"]["bot_account_id"])
    since: datetime | None = None
    if phase in APPROVAL:
        kind, field = APPROVAL[phase]
        approvals = [c for c in comments if _is_bot(c, bot_id) and not c.edited
                     and (m := _marker(c)) is not None and m.kind == kind
                     and m.get("key") == key and m.get("commit") == guard[field]]
        if not approvals:
            raise _fail(f"no unedited {kind} marker for commit {guard[field]}")
        since = approvals[-1].created_at

    out = []
    total = 0
    for c in comments:
        if since is not None and _effective_at(c) <= since:
            continue  # an edit after the approval is new input, as in the guard (7.5)
        if _is_bot(c, bot_id):
            if c.edited:
                continue  # an edited bot comment is not the factory's text
            entry = {"id": str(c.id), "from": "factory", "author": bot_id, "at": _iso(c.created_at),
                     "edited": False, "text": _strip_marker(c.body)}
        elif c.author.is_person and roles.is_comment_author(cfg, c.author.id, group_members):
            entry = {"id": str(c.id), "from": "person", "author": c.author.id, "at": _iso(c.created_at),
                     "edited": c.edited, "text": c.body}
        else:
            continue  # other commenters never reach the agent (8.2)
        total += len(entry["text"])
        out.append(entry)
    if len(out) > MAX_COMMENTS or total + len(issue.body) > MAX_TOTAL_CHARS:
        raise _fail(f"ticket too long for one run: {len(out)} comments, {total + len(issue.body)} characters")

    ticket = {"version": 1, "key": key, "title": issue.title, "body": issue.body,
              "tickethash": guard["tickethash"]}
    comments_doc = {"version": 1, "key": key, "phase": phase,
                    "since": _iso(since) if since else None, "comments": out}
    for name, doc, check in (("ticket", ticket, runfiles.validate_ticket),
                             ("comments", comments_doc, runfiles.validate_comments)):
        problems = check(doc)
        if problems:  # a bug here, not bad input
            raise FactoryExit(Exit.CRASH, f"in/{name}.json would be invalid: " + "; ".join(problems))
    return FetchResult(ticket, comments_doc)


def run(cfg_raw: Any, repo: Path, workdir: Path, environ: Mapping[str, str],
        make_tracker: Callable[[dict, str], Any]) -> Exit:
    """Check the env, guard.json and the config, call the tracker, write files."""
    problems = envcheck.check_job_env("fetch", environ)
    if problems:
        more = f"; and {len(problems) - 5} more" if len(problems) > 5 else ""
        raise FactoryExit(Exit.CRASH, "environment refused: " + "; ".join(problems[:5]) + more)
    token = environ.get("FACTORY_TRACKER_TOKEN")
    if not token:
        raise FactoryExit(Exit.CRASH, "FACTORY_TRACKER_TOKEN is not set")

    report = config.validate(cfg_raw, repo)
    if report.problems:
        raise FactoryExit(Exit.CONFIG_INVALID, f"config invalid: {len(report.problems)} problem(s)")
    cfg, _ = config.effective(cfg_raw)

    indir = workdir / "in"
    try:
        guard = jsonio.load_file(indir / "guard.json")
    except (OSError, jsonio.StrictJSONError) as exc:
        raise FactoryExit(Exit.CRASH, f"in/guard.json: {exc}") from None
    problems = runfiles.validate_guard(guard)
    if problems:
        raise FactoryExit(Exit.CRASH, "in/guard.json: " + "; ".join(problems))
    if guard["phase"] == "refine" or not trackers.key_ok(cfg, guard["key"]):
        raise FactoryExit(Exit.CRASH, f"fetch does not serve {guard['phase']} runs of key {guard['key']}")
    group_members = load_authors(indir / "authors.json")

    tracker = make_tracker(cfg, token)
    number = trackers.ref(cfg, guard["key"])
    issue = tracker.get_issue(number)
    comments = tracker.list_comments(number)
    result = build(guard, cfg, issue, comments, group_members)

    for name, doc in (("ticket.json", result.ticket), ("comments.json", result.comments)):
        tmp = indir / f".{name}.tmp"
        with open(tmp, "w", encoding="utf-8", newline="\n") as fh:
            fh.write(jsonio.dumps(doc))
        os.replace(tmp, indir / name)
    return Exit.OK
