"""Typed results of the tracker and host adapters. Design 6.2, 6.3.

Adapters translate. They never decide whether a gate passed. So these types
carry what the API said, plus a few plain flags such as `edited`. IDs are
strings, as in the config (`users:1001`), so the guard compares like with like.
"""

from __future__ import annotations

from dataclasses import dataclass
from datetime import datetime
from enum import StrEnum


class ActorKind(StrEnum):
    USER = "User"
    BOT = "Bot"
    ORGANIZATION = "Organization"
    MANNEQUIN = "Mannequin"
    GHOST = "Ghost"      # deleted account: GitHub shows `ghost`, or no author at all
    OTHER = "Other"      # any type this code does not know


@dataclass(frozen=True)
class Actor:
    """An account. `id` is the numeric account ID as a string; None for a ghost.

    Logins differ between REST (`github-actions[bot]`) and GraphQL
    (`github-actions`). Compare IDs, never logins.
    """
    id: str | None
    login: str
    kind: ActorKind

    @property
    def is_person(self) -> bool:
        return self.kind is ActorKind.USER and self.id is not None


class IssueState(StrEnum):
    OPEN = "open"
    CLOSED = "closed"


@dataclass(frozen=True)
class Issue:
    number: int
    node_id: str
    title: str
    body: str                       # raw Markdown, exactly as served; "" when GitHub has none
    labels: tuple[str, ...]         # names as served, in served order
    state: IssueState
    author: Actor
    created_at: datetime
    updated_at: datetime
    last_edited_at: datetime | None  # body or title edit time; None means never edited
    edit_count: int                  # entries in `userContentEdits`, including the created edit
    key: str | None = None           # the ticket key where it is not the number (YouTrack `AH-12`)

    @property
    def ticket_key(self) -> str:
        return self.key if self.key is not None else str(self.number)


@dataclass(frozen=True)
class Comment:
    id: int                          # REST numeric ID (GraphQL `databaseId`)
    node_id: str
    author: Actor
    body: str
    created_at: datetime
    updated_at: datetime
    last_edited_at: datetime | None  # None in REST results, which do not report it

    @property
    def edited(self) -> bool:
        """Fail closed: either signal counts as an edit."""
        return self.last_edited_at is not None or self.updated_at != self.created_at


class LabelAction(StrEnum):
    LABELED = "labeled"
    UNLABELED = "unlabeled"


@dataclass(frozen=True)
class LabelEvent:
    id: int
    node_id: str
    action: LabelAction
    label: str
    actor: Actor
    created_at: datetime
    via_app: str | None              # `performed_via_github_app.slug`, if any


class Answer(StrEnum):
    YES = "yes"
    NO = "no"
    CANNOT_TELL = "cannot_tell"      # the token may not see it (403), or the answer is unclear


@dataclass(frozen=True)
class TeamMembership:
    org: str
    team: str
    login: str
    answer: Answer                   # YES only for an active membership
    state: str | None                # `active`, `pending` or None
    detail: str


# Repository roles from weakest to strongest. Custom roles are not here.
ROLES = ("read", "triage", "write", "maintain", "admin")


@dataclass(frozen=True)
class RepoPermission:
    login: str
    user_id: str | None
    role: str | None                 # `role_name`; may be a custom role
    permission: str | None           # legacy `permission`: admin, write, read or none
    at_least_triage: Answer
    detail: str


# --- Host -------------------------------------------------------------------


@dataclass(frozen=True)
class BranchHead:
    name: str
    sha: str


class PullState(StrEnum):
    OPEN = "open"
    CLOSED = "closed"


@dataclass(frozen=True)
class PullRequest:
    number: int
    title: str
    state: PullState
    merged: bool                     # from `merged_at`, so list and single results agree
    merged_at: datetime | None
    merge_commit_sha: str | None
    draft: bool
    head_ref: str
    head_sha: str
    head_repo: str | None            # `owner/name`; None when the fork was deleted
    base_ref: str
    base_sha: str
    author: Actor
    url: str


class ReviewState(StrEnum):
    APPROVED = "APPROVED"
    CHANGES_REQUESTED = "CHANGES_REQUESTED"
    COMMENTED = "COMMENTED"
    DISMISSED = "DISMISSED"
    PENDING = "PENDING"


@dataclass(frozen=True)
class Review:
    id: int
    node_id: str
    author: Actor
    state: ReviewState
    commit_id: str | None
    submitted_at: datetime | None


class CommitState(StrEnum):
    ERROR = "error"
    FAILURE = "failure"
    PENDING = "pending"
    SUCCESS = "success"


@dataclass(frozen=True)
class CommitStatus:
    id: int
    state: CommitState
    context: str
    description: str | None
    target_url: str | None
    creator: Actor


@dataclass(frozen=True)
class Tarball:
    path: str
    sha: str                         # the commit asked for
    received_bytes: int              # gzip bytes from the server
    tar_bytes: int                   # bytes written, after gunzip
    sha256: str                      # of the written tar
