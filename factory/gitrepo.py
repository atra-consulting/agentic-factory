"""A local bare mirror of the project repo, for guard and publish (6.7, 7.5).

Reads: commits, parents, added and changed files, file hashes, ancestry.
Writes (publish only): a commit built from a validated patch on a temporary
index, and a push with a lease to `factory/*` only.

Git runs with no system, global or repo hooks and config. The token never
appears in argv: it goes in through GIT_CONFIG_* variables as an HTTP
header for the host only.
"""

from __future__ import annotations

import base64
import os
import re
import subprocess
import tempfile
from pathlib import Path
from typing import Sequence

from factory import export, markers
from factory.exits import Exit, FactoryExit
from factory.guard import Commit

SHA = re.compile(r"[0-9a-f]{40}")
FACTORY_BRANCH = re.compile(r"factory/[A-Za-z0-9][A-Za-z0-9._-]{0,99}")
BOT_NAME = "atra factory"
BOT_EMAIL = "factory@users.noreply.github.com"


class GitError(FactoryExit):
    def __init__(self, message: str):
        super().__init__(Exit.TRANSPORT, message)


class GitRepo:
    def __init__(self, path: Path, remote: str, token: str | None = None, *, allow_file: bool = False,
                 path_env: str | None = None, runner=subprocess.run):
        if not (remote.startswith("https://") or (allow_file and remote.startswith("file://"))):
            raise GitError("the remote must be an https URL")
        self.path = path
        self.remote = remote
        self.runner = runner
        home = path.parent / f".{path.name}-home"
        home.mkdir(parents=True, exist_ok=True)
        self.env = {"PATH": path_env or os.environ.get("PATH", os.defpath), "HOME": str(home),
                    "GIT_DIR": str(path), "GIT_CONFIG_NOSYSTEM": "1", "GIT_CONFIG_GLOBAL": os.devnull,
                    "GIT_TERMINAL_PROMPT": "0", "LC_ALL": "C"}
        config = [("core.hooksPath", os.devnull), ("core.symlinks", "false"), ("core.autocrlf", "false"),
                  ("core.fsmonitor", "false"), ("protocol.allow", "never"), ("protocol.https.allow", "always"),
                  ("credential.helper", ""), ("http.followRedirects", "false")]
        if allow_file:
            config.append(("protocol.file.allow", "always"))
        if token:
            host = re.match(r"https://([^/]+)/", remote)
            if not host:
                raise GitError("cannot read the host from the remote URL")
            basic = base64.b64encode(f"x-access-token:{token}".encode()).decode()
            config.append((f"http.https://{host.group(1)}/.extraHeader", f"Authorization: Basic {basic}"))
        self.env["GIT_CONFIG_COUNT"] = str(len(config))
        for i, (k, v) in enumerate(config):
            self.env[f"GIT_CONFIG_KEY_{i}"] = k
            self.env[f"GIT_CONFIG_VALUE_{i}"] = v
        if not (path / "HEAD").exists():
            self._git("init", "-q", "--bare", str(path))

    def _git(self, *args: str, env_extra: dict | None = None, input_bytes: bytes | None = None,
             ok_codes: Sequence[int] = (0,)) -> bytes:
        env = self.env | (env_extra or {})
        proc = self.runner(["git", *args], env=env, input=input_bytes, capture_output=True, check=False)
        if proc.returncode not in ok_codes:
            msg = proc.stderr.decode("utf-8", "replace").strip()
            raise GitError(f"git {args[0]} failed: {msg[:300]}")
        self.last_code = proc.returncode
        return proc.stdout

    # --- reads -----------------------------------------------------------------------

    def fetch(self, *refspecs: str) -> None:
        self._git("fetch", "-q", "--no-tags", "--no-recurse-submodules", self.remote, *refspecs)

    def resolve(self, ref: str) -> str | None:
        out = self._git("rev-parse", "-q", "--verify", f"{ref}^{{commit}}", ok_codes=(0, 1))
        sha = out.decode().strip()
        return sha if SHA.fullmatch(sha) else None

    def commit(self, sha: str) -> Commit:
        if not SHA.fullmatch(sha):
            raise ValueError(sha)
        parents = tuple(self._git("rev-list", "--parents", "-n", "1", sha).decode().split()[1:])
        added: list[str] = []
        changed: list[str] = []
        if len(parents) == 1:
            out = self._git("diff-tree", "-r", "-z", "--no-commit-id", "--no-renames", "--name-status",
                            parents[0], sha).decode("utf-8", "surrogateescape")
            parts = out.split("\0")
            for status, path in zip(parts[0::2], parts[1::2]):
                (added if status == "A" else changed).append(path)
        return Commit(sha, parents, tuple(added), tuple(changed))

    def changes(self, sha: str) -> set[tuple[str, str, str, str]]:
        """(status letter, old mode, new mode, path) of each file a one-parent commit changes."""
        if not SHA.fullmatch(sha):
            raise ValueError(sha)
        out = self._git("diff-tree", "-r", "-z", "--no-commit-id", "--no-renames", "--raw",
                        f"{sha}^", sha).decode("utf-8", "surrogateescape")
        parts = out.split("\0")
        rows = set()
        for head, path in zip(parts[0::2], parts[1::2]):
            old_mode, new_mode, _, _, status = head.removeprefix(":").split(" ")
            rows.add((status, old_mode, new_mode, path))
        return rows

    def blobs(self, sha: str, paths: Sequence[str]) -> dict[str, bytes]:
        """Each file at `sha`, or nothing if the commit has no such file."""
        if not SHA.fullmatch(sha):
            raise ValueError(sha)
        out = self._git("cat-file", "--batch", input_bytes=export.batch_request(sha, paths))
        return export.batch_blobs(out, paths)

    def files_hash(self, sha: str, paths: Sequence[str]) -> str | None:
        """markers.files_hash over `paths` at `sha`. None if any is not a regular file."""
        rows = []
        for p in paths:
            out = self._git("ls-tree", "-z", sha, "--", p).decode("utf-8", "surrogateescape")
            m = re.fullmatch(r"(\d{6}) blob ([0-9a-f]{40})\t(.*)\0", out, re.DOTALL)
            if not m or m.group(3) != p or m.group(1) not in ("100644", "100755"):
                return None
            rows.append((p, m.group(1), self._git("cat-file", "blob", m.group(2))))
        try:
            return markers.files_hash(rows)
        except ValueError:
            return None

    def read_file(self, sha: str, path: str, max_bytes: int = 1_000_000) -> bytes | None:
        """A regular file at `sha`, or None if it is missing, not a file or too large."""
        if not SHA.fullmatch(sha):
            raise ValueError(sha)
        out = self._git("ls-tree", "-z", "-l", sha, "--", path).decode("utf-8", "surrogateescape")
        m = re.fullmatch(r"(100644|100755) blob ([0-9a-f]{40}) +(\d+)\t(.*)\0", out, re.DOTALL)
        if not m or m.group(4) != path or int(m.group(3)) > max_bytes:
            return None
        return self._git("cat-file", "blob", m.group(2))

    def is_ancestor(self, older: str, newer: str) -> bool:
        self._git("merge-base", "--is-ancestor", older, newer, ok_codes=(0, 1))
        return self.last_code == 0

    # --- writes (publish) -------------------------------------------------------------

    def commit_patch(self, parent: str, patch: bytes, message: str, at: int) -> str:
        """Apply a validated patch to `parent` on a temporary index; return the new commit."""
        if not SHA.fullmatch(parent):
            raise ValueError(parent)
        with tempfile.TemporaryDirectory(dir=self.path.parent) as tmp:
            idx = {"GIT_INDEX_FILE": str(Path(tmp) / "index")}
            self._git("read-tree", parent, env_extra=idx)
            if patch:
                self._git("apply", "--cached", "--whitespace=nowarn", "-", env_extra=idx, input_bytes=patch)
            tree = self._git("write-tree", env_extra=idx).decode().strip()
        who = {"GIT_AUTHOR_NAME": BOT_NAME, "GIT_AUTHOR_EMAIL": BOT_EMAIL, "GIT_COMMITTER_NAME": BOT_NAME,
               "GIT_COMMITTER_EMAIL": BOT_EMAIL, "GIT_AUTHOR_DATE": f"@{at} +0000",
               "GIT_COMMITTER_DATE": f"@{at} +0000"}
        sha = self._git("commit-tree", tree, "-p", parent, "-F", "-", env_extra=who,
                        input_bytes=message.encode("utf-8")).decode().strip()
        if not SHA.fullmatch(sha):
            raise GitError("commit-tree returned no commit")
        return sha

    def push(self, branch: str, sha: str, expected: str | None) -> None:
        """Push `sha` to `branch` only if the remote branch is still `expected` (None: absent)."""
        if not FACTORY_BRANCH.fullmatch(branch):
            raise FactoryExit(Exit.CRASH, f"refusing to push {branch!r}: only factory/* branches")
        lease = f"--force-with-lease=refs/heads/{branch}:{expected or ''}"
        self._git("push", "-q", "--no-verify", lease, self.remote, f"{sha}:refs/heads/{branch}")
