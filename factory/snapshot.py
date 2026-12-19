"""Build the guard's snapshot from the tracker, the host and the local mirror.

Reads only. The guard (pure) decides on the result. Publish builds a fresh
snapshot the same way and re-runs the guard (6.7).

Slice limits (4.4): approvers are `users:` lists. `group:` entries resolve
by team membership, per account, bound to the account ID. `codeowners`
lists individual `@login` owners from CODEOWNERS on the default branch;
team owners and e-mail owners match nobody (fail closed, OQ 36).
"""

from __future__ import annotations

import re
from dataclasses import dataclass
from datetime import datetime
from typing import Any

from factory import approvers, guard, trackers
from factory.adapters.types import ActorKind, LabelAction

MAX_CHAIN = 20
CODEOWNERS_PATHS = (".github/CODEOWNERS", "CODEOWNERS", "docs/CODEOWNERS")


def _ts(at: datetime | None) -> int | None:
    return int(at.timestamp()) if at is not None else None


def branch_name(key: str) -> str:
    return f"factory/{key}"


@dataclass
class Sources:
    """The adapters and the mirror one snapshot reads from."""
    tracker: Any        # GitHubTracker-like
    host: Any           # GitHubHost-like
    repo: Any           # gitrepo.GitRepo-like


def codeowner_logins(text: str) -> frozenset[str]:
    """Individual `@login` owners. Team (`@org/team`) and e-mail owners are left out."""
    out = set()
    for line in text.splitlines():
        line = line.split("#", 1)[0].strip()
        if not line:
            continue
        for owner in line.split()[1:]:
            if re.fullmatch(r"@[A-Za-z0-9](?:[A-Za-z0-9-]{0,38})", owner):
                out.add(owner[1:].lower())
    return frozenset(out)


def _group_specs(cfg: dict) -> set[str]:
    specs = [cfg["tracker"]["gate1_actors"], cfg["tracker"].get("reporters", "gate1_actors"),
             cfg["gates"]["intent_approvers"], cfg["gates"]["spec_approvers"], cfg["gates"]["plan_approvers"],
             *[e for e in cfg["tracker"]["comment_authors"] if e.startswith("group:")]]
    out = set()
    for spec in specs:
        if spec.startswith("group:"):
            out.add(approvers.parse(spec).group)
    return out


def _members(cfg: dict, src: Sources, actors: dict[str, str], default_head: str) -> dict[str, frozenset[str]]:
    """Resolve groups and codeowners over the accounts seen on the ticket.

    `actors` maps account ID to login, from the events themselves.
    """
    out: dict[str, frozenset[str]] = {}
    for group in _group_specs(cfg):
        org, _, team = group.partition("/")
        yes = set()
        for uid, login in actors.items():
            m = src.tracker.team_membership(org, team, login, expect_id=uid)
            if m.answer.value == "yes":
                yes.add(uid)
        out[f"group:{group}"] = frozenset(yes)
    # CODEOWNERS names GitHub logins. On another tracker the same login may be
    # someone else, so codeowners match nobody there (config refuses it too).
    if "codeowners" in cfg["tracker"]["comment_authors"] and cfg["tracker"]["type"] == "github-issues":
        owners: frozenset[str] = frozenset()
        for path in CODEOWNERS_PATHS:
            data = src.repo.read_file(default_head, path)
            if data is not None:
                owners = codeowner_logins(data.decode("utf-8", "replace"))
                break
        out["codeowners"] = frozenset(uid for uid, login in actors.items() if login.lower() in owners)
    return out


def _chain(src: Sources, head: str | None, default_head: str) -> tuple[dict, frozenset, dict]:
    """Commits from the branch head back to the default branch (first parents)."""
    commits: dict[str, guard.Commit] = {}
    on_default: set[str] = set()
    hashes: dict[str, str] = {}
    sha = head
    for _ in range(MAX_CHAIN):
        if sha is None or sha in commits:
            break
        if src.repo.is_ancestor(sha, default_head):
            on_default.add(sha)
            break
        c = src.repo.commit(sha)
        commits[sha] = c
        if c.added and not c.changed:
            h = src.repo.files_hash(sha, c.added)
            if h is not None:
                hashes[sha] = h
        sha = c.parents[0] if c.parents else None
    return commits, frozenset(on_default), hashes


def build(cfg: dict, key: str, run_id: str, ref: str, now: int, src: Sources,
          phase_hint: str | None = None, framework_hint: str | None = None) -> guard.Snapshot:
    number = trackers.ref(cfg, key)
    issue = src.tracker.get_issue(number)
    events = src.tracker.list_label_events(number)
    comments = src.tracker.list_comments(number)

    default_head = src.host.default_branch_head().sha
    branch = branch_name(key)
    head = src.host.branch_head(branch)
    refspecs = [f"+{default_head}:refs/factory/default"]
    if head is not None:
        refspecs.append(f"+refs/heads/{branch}:refs/remotes/origin/{branch}")
    src.repo.fetch(*refspecs)
    head_sha = head.sha if head is not None else None
    commits, on_default, hashes = _chain(src, head_sha, default_head)

    actors: dict[str, str] = {}
    for e in events:
        if e.actor.id is not None and e.actor.kind is ActorKind.USER:
            actors[e.actor.id] = e.actor.login
    for c in comments:
        if c.author.id is not None and c.author.kind is ActorKind.USER:
            actors[c.author.id] = c.author.login
    members = _members(cfg, src, actors, default_head)

    pr = None
    pulls = src.host.list_pulls_for_head(branch)
    if pulls:
        p = sorted(pulls, key=lambda x: x.number)[-1]
        pr = guard.PullRequest(p.number, p.state.value == "open", p.merged)

    return guard.Snapshot(
        key=key, run_id=run_id, ref=ref, now=now, config=cfg,
        title=issue.title, body=issue.body, reporter=issue.author.id or "",
        issue_open=issue.state.value == "open", labels=frozenset(issue.labels),
        body_edited_at=_ts(issue.last_edited_at),
        label_events=tuple(guard.LabelEvent(str(e.id), e.actor.id or "", e.actor.kind is ActorKind.BOT, e.label,
                                            e.action is LabelAction.LABELED, int(e.created_at.timestamp()))
                           for e in events),
        comments=tuple(guard.Comment(str(c.id), c.author.id or "", c.author.kind is ActorKind.BOT, c.body,
                                     int(c.created_at.timestamp()), c.edited,
                                     edited_at=_ts(c.last_edited_at) or (_ts(c.updated_at) if c.edited else None))
                       for c in comments),
        group_members=members, branch_head=head_sha, commits=commits, on_default_branch=on_default,
        files_hashes=hashes, pr=pr, default_head=default_head,
        phase_hint=phase_hint, framework_hint=framework_hint,
    )


def authors_doc(members: dict[str, frozenset[str]]) -> dict:
    """`in/authors.json` for fetch (step 4 choice 11)."""
    out = {}
    for name, ids in sorted(members.items()):
        out[name] = sorted(ids, key=lambda x: (len(x), x))
    return {"version": 1, "members": out}
