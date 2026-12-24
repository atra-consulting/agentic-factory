"""GitHub Git host adapter. Design 6.3, 6.7, 7.4.

Branch heads, the base tarball, pull requests, reviews and the factory
commit status. Push is not here: publish pushes with `git` (build step 7).
The shapes follow GitHub's REST docs.
"""

from __future__ import annotations

import hashlib
import os
import re
import urllib.parse
from typing import Any

from ..http import HttpClient, NotFound
from . import _parse as p
from .github_tracker import _number, _seg, split_repo
from .types import (BranchHead, CommitState, CommitStatus, PullRequest, PullState, Review, ReviewState,
                    Tarball)

BRANCH = re.compile(r"[A-Za-z0-9._-]+(?:/[A-Za-z0-9._-]+)*")
# Hosts a tarball download may be redirected to. Never sent the token.
TARBALL_HOSTS = ("codeload.github.com",)
STATUS_DESCRIPTION_MAX = 140   # GitHub truncates or refuses longer descriptions
DEFAULT_TARBALL_MAX = 200 * 1024 * 1024   # OQ 44: artifact limits per host are open


def _branch(name: str) -> str:
    if (not isinstance(name, str) or not BRANCH.fullmatch(name) or ".." in name or name.endswith(".lock")
            or name.startswith("-") or "/." in name or name.startswith(".")):
        raise ValueError("not a branch name the factory uses")
    return name


def _sha(value: str) -> str:
    if not isinstance(value, str) or not p.SHA.fullmatch(value):
        raise ValueError("a commit is a full 40-digit lower-case SHA")
    return value


def _same_repo(found: str, wanted: str) -> bool:
    """GitHub names are ASCII. lower() turns U+212A into "k", so a look-alike would match."""
    return found.isascii() and found.lower() == wanted.lower()


class GitHubHost:
    """Host adapter for one repository."""

    def __init__(self, client: HttpClient, repo: str, status_context: str = "factory/check",
                 max_pages: int = 20):
        """`status_context` comes from config `git_host.status_context`."""
        self.client = client
        self.owner, self.name = split_repo(repo)
        if not isinstance(status_context, str) or not status_context.strip():
            raise ValueError("status_context must be a non-empty string")
        self.status_context = status_context
        self.max_pages = max_pages

    @property
    def _base(self) -> str:
        return f"/repos/{_seg(self.owner)}/{_seg(self.name)}"

    @property
    def full_name(self) -> str:
        return f"{self.owner}/{self.name}"

    # --- Branches ---

    def branch_head(self, name: str) -> BranchHead | None:
        """The commit a branch points at, or None if the branch does not exist.

        Uses `git/ref`, which matches the exact ref. The branches endpoint
        follows renamed branches, which would hide a rename.
        """
        branch = _branch(name)
        path = "/".join(_seg(s) for s in branch.split("/"))
        try:
            data = p.obj(self.client.get(f"{self._base}/git/ref/heads/{path}"), "ref")
        except NotFound:
            return None
        if p.string(data, "ref", "ref") != f"refs/heads/{branch}":
            raise p.fail("ref names another branch")
        target = p.obj(data.get("object"), "ref.object")
        if p.string(target, "type", "ref.object") != "commit":
            raise p.fail("ref does not point at a commit")
        return BranchHead(branch, p.sha(target, "sha", "ref.object"))

    def default_branch(self) -> str:
        data = p.obj(self.client.get(self._base), "repository")
        return _branch(p.string(data, "default_branch", "repository"))

    def default_branch_head(self) -> BranchHead:
        name = self.default_branch()
        head = self.branch_head(name)
        if head is None:
            raise NotFound(f"default branch {name} has no head")
        return head

    # --- Tarball (in/base.tar) ---

    def download_tarball(self, sha: str, dest: str | os.PathLike, max_bytes: int = DEFAULT_TARBALL_MAX) -> Tarball:
        """Download the commit as a tar file, gunzipped, to `dest`.

        GitHub answers with a redirect to codeload.github.com. The client
        follows it only there and sends no token with it. Both the gzip bytes and
        the unpacked tar are capped at `max_bytes`. A failure removes `dest`.
        """
        commit = _sha(sha)
        received, written = self.client.download(f"{self._base}/tarball/{commit}", dest, max_bytes=max_bytes,
                                                  allowed_hosts=TARBALL_HOSTS, gunzip=True)
        digest = hashlib.sha256()
        with open(dest, "rb") as fh:
            head = fh.read(512)
            digest.update(head)
            for chunk in iter(lambda: fh.read(1024 * 1024), b""):
                digest.update(chunk)
        if len(head) < 512 or head[257:262] != b"ustar":
            os.unlink(dest)
            raise p.fail("the tarball is not a tar file")
        return Tarball(os.fspath(dest), commit, received, written, digest.hexdigest())

    # --- Pull requests ---

    def get_pull(self, number: int) -> PullRequest:
        return _pull(self.client.get(f"{self._base}/pulls/{_number(number)}"))

    def list_pulls_for_head(self, branch: str) -> tuple[PullRequest, ...]:
        """Open and closed PRs whose head is `branch` in this repo, oldest first."""
        b = _branch(branch)
        items = self.client.paginate(f"{self._base}/pulls",
                                     {"head": f"{self.owner}:{b}", "state": "all", "sort": "created",
                                      "direction": "asc"},
                                     max_pages=self.max_pages)
        pulls = [_pull(x) for x in items]
        # Defense in depth: keep only PRs from this repo's branch.
        return tuple(pr for pr in pulls if pr.head_ref == b and _same_repo(pr.head_repo or "", self.full_name))

    def list_reviews(self, number: int) -> tuple[Review, ...]:
        """Reviews in the order GitHub lists them (chronological)."""
        items = self.client.paginate(f"{self._base}/pulls/{_number(number)}/reviews", max_pages=self.max_pages)
        return tuple(_review(x) for x in items)

    def create_pull(self, title: str, body: str, head: str, base: str) -> PullRequest:
        """Open a PR, ready for review (7.4). Never retried after a server error."""
        h, b = _branch(head), _branch(base)
        if h == b:
            raise ValueError("head and base must differ")
        if not isinstance(title, str) or not title.strip() or not isinstance(body, str):
            raise ValueError("a PR needs a title and a body")
        data = self.client.request_json("POST", f"{self._base}/pulls", body={
            "title": title, "body": body, "head": h, "base": b, "draft": False,
            "maintainer_can_modify": False}).data
        return _pull(data)

    # --- Status ---

    def set_status(self, sha: str, state: CommitState | str, description: str,
                   target_url: str | None = None) -> CommitStatus:
        """Set the factory status on a commit, with the configured context."""
        commit = _sha(sha)
        st = CommitState(state)
        if not isinstance(description, str) or len(description) > STATUS_DESCRIPTION_MAX:
            raise ValueError(f"a status description has at most {STATUS_DESCRIPTION_MAX} characters")
        body: dict[str, Any] = {"state": st.value, "description": description, "context": self.status_context}
        if target_url is not None:
            if urllib.parse.urlsplit(target_url).scheme != "https":
                raise ValueError("target_url must be https")
            body["target_url"] = target_url
        # Setting the same status twice is harmless, so retries are safe.
        data = self.client.request_json("POST", f"{self._base}/statuses/{commit}", body=body,
                                        idempotent=True).data
        o = p.obj(data, "status")
        got = p.string(o, "state", "status")
        if got not in {s.value for s in CommitState}:
            raise p.fail("status.state is unknown")
        return CommitStatus(
            id=p.integer(o, "id", "status"),
            state=CommitState(got),
            context=p.string(o, "context", "status"),
            description=p.string(o, "description", "status", nullable=True),
            target_url=p.string(o, "target_url", "status", nullable=True),
            creator=p.rest_actor(o.get("creator"), "status.creator"),
        )

    # --- Open ---

    def commit_pusher(self, branch: str, sha: str):
        """Who pushed `sha` to `branch`. Open question OQ 63.

        Git author data is not trusted (8.2), and the push event's `pusher` is a
        hint, not something the guard can re-read later. Spike S3, step 7,
        looks for a call that names the pusher
        (docs/spikes/s3-github-gate-actors.md). Until then the guard binds
        approvals to the head commit in the bot's marker (7.3).
        """
        raise NotImplementedError("the pusher of a commit is open (OQ 63, spike S3 step 7)")


def _pull(data: Any) -> PullRequest:
    o = p.obj(data, "pull request")
    head = p.obj(o.get("head"), "pull.head")
    base = p.obj(o.get("base"), "pull.base")
    head_repo = head.get("repo")
    state = p.string(o, "state", "pull")
    if state not in ("open", "closed"):
        raise p.fail("pull.state is unknown")
    merged_at = p.timestamp(o, "merged_at", "pull", nullable=True)
    draft = o.get("draft", False)
    if not isinstance(draft, bool):
        raise p.fail("pull.draft is not a boolean")
    if "merged" in o and p.boolean(o, "merged", "pull") != (merged_at is not None):
        raise p.fail("pull.merged and pull.merged_at disagree")
    return PullRequest(
        number=p.integer(o, "number", "pull"),
        title=p.string(o, "title", "pull"),
        state=PullState(state),
        merged=merged_at is not None,
        merged_at=merged_at,
        merge_commit_sha=p.sha(o, "merge_commit_sha", "pull", nullable=True),
        draft=draft,
        head_ref=p.string(head, "ref", "pull.head"),
        head_sha=p.sha(head, "sha", "pull.head"),
        head_repo=p.string(p.obj(head_repo, "pull.head.repo"), "full_name", "pull.head.repo")
        if head_repo is not None else None,
        base_ref=p.string(base, "ref", "pull.base"),
        base_sha=p.sha(base, "sha", "pull.base"),
        author=p.rest_actor(o.get("user"), "pull.user"),
        url=p.string(o, "html_url", "pull"),
    )


def _review(data: Any) -> Review:
    o = p.obj(data, "review")
    state = p.string(o, "state", "review")
    if state not in {s.value for s in ReviewState}:
        raise p.fail("review.state is unknown")
    return Review(
        id=p.integer(o, "id", "review"),
        node_id=p.string(o, "node_id", "review"),
        author=p.rest_actor(o.get("user"), "review.user"),
        state=ReviewState(state),
        commit_id=p.sha(o, "commit_id", "review", nullable=True),
        submitted_at=p.timestamp(o, "submitted_at", "review", nullable=True),
    )
