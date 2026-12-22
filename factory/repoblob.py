"""Read a repo's committed files as Git blobs (13.5: the repo is hostile input).

Git runs in a temporary bare Git folder that borrows the repo's objects
through `alternates`. So the repo's config, hooks and attributes never load,
and system and global config are off. HEAD and refs are read as data.
Symlinks and submodules are listed, never followed. Only plumbing runs.
"""

from __future__ import annotations

import os
import re
import shutil
import subprocess
import tempfile
from dataclasses import dataclass
from pathlib import Path

from factory.exits import Exit, FactoryExit

HEX40 = re.compile(r"[0-9a-f]{40}")
MAX_BLOB = 1_000_000


@dataclass(frozen=True)
class Entry:
    path: str
    mode: str       # 100644, 100755, 120000 (symlink), 160000 (submodule)
    sha: str
    size: int


def _fail(msg: str) -> FactoryExit:
    return FactoryExit(Exit.CRASH, f"repo: {msg}")


def git_dir(repo: Path) -> Path:
    gd = repo / ".git"
    if gd.is_symlink() or not gd.is_dir():
        raise _fail(".git must be a folder (worktrees and .git files are not read)")
    return gd


def head_commit(repo: Path) -> str:
    """HEAD as data: a detached SHA, or a branch ref from loose refs or packed-refs."""
    gd = git_dir(repo)
    head = (gd / "HEAD").read_text(encoding="ascii", errors="replace").strip()
    if HEX40.fullmatch(head):
        return head
    m = re.fullmatch(r"ref: (refs/heads/[A-Za-z0-9._/-]{1,200})", head)
    if not m or ".." in m.group(1):
        raise _fail("HEAD is neither a commit nor a branch ref")
    ref = m.group(1)
    loose = gd / ref
    if loose.is_file() and not loose.is_symlink():
        sha = loose.read_text(encoding="ascii", errors="replace").strip()
        if HEX40.fullmatch(sha):
            return sha
    packed = gd / "packed-refs"
    if packed.is_file():
        for line in packed.read_text(encoding="ascii", errors="replace").splitlines():
            parts = line.split(" ")
            if len(parts) == 2 and parts[1] == ref and HEX40.fullmatch(parts[0]):
                return parts[0]
    raise _fail(f"{ref} has no commit yet")


def remote_repo(repo: Path) -> str | None:
    """`owner/repo` of the `origin` remote, read from .git/config as data. Never credentials."""
    cfg = git_dir(repo) / "config"
    if not cfg.is_file():
        return None
    section, url = None, None
    for line in cfg.read_text(encoding="utf-8", errors="replace").splitlines():
        s = line.strip()
        if s.startswith("["):
            section = s
        elif section == '[remote "origin"]' and re.match(r"url\s*=", s):
            url = s.split("=", 1)[1].strip()
    if not url:
        return None
    m = re.search(r"github\.com[:/]([A-Za-z0-9_.-]+)/([A-Za-z0-9_.-]+?)(?:\.git)?/?$", url)
    return f"{m.group(1)}/{m.group(2)}" if m else None


class Blobs:
    """A temporary, isolated view of one commit. Use as a context manager."""

    def __init__(self, repo: Path, commit: str | None = None, runner=subprocess.run):
        self.repo = repo
        self.commit = commit or head_commit(repo)
        if not HEX40.fullmatch(self.commit):
            raise _fail("bad commit")
        self.runner = runner
        self.tmp = Path(tempfile.mkdtemp(prefix="factory-blobs-"))
        self.env = {"PATH": os.environ.get("PATH", os.defpath), "HOME": str(self.tmp), "GIT_DIR": str(self.tmp / "g"),
                    "GIT_CONFIG_NOSYSTEM": "1", "GIT_CONFIG_GLOBAL": os.devnull, "LC_ALL": "C",
                    "GIT_ATTR_NOSYSTEM": "1", "GIT_NO_REPLACE_OBJECTS": "1"}
        self._git("init", "-q", "--bare", str(self.tmp / "g"))
        objects = (git_dir(repo) / "objects").resolve()
        (self.tmp / "g" / "objects" / "info" / "alternates").write_text(f"{objects}\n", encoding="utf-8")
        self.entries = self._ls_tree()

    def __enter__(self) -> "Blobs":
        return self

    def __exit__(self, *exc) -> None:
        shutil.rmtree(self.tmp, ignore_errors=True)

    def _git(self, *args: str, data: bytes | None = None) -> bytes:
        cmd = ["git", "-c", f"core.hooksPath={os.devnull}", "-c", "core.fsmonitor=false", *args]
        proc = self.runner(cmd, env=self.env, cwd=self.tmp, input=data, capture_output=True, check=False)
        if proc.returncode != 0:
            raise _fail(f"git {args[0]} failed: {proc.stderr.decode('utf-8', 'replace').strip()[:200]}")
        return proc.stdout

    def _ls_tree(self) -> list[Entry]:
        out = []
        raw = self._git("ls-tree", "-r", "-z", "--long", self.commit)
        for rec in raw.split(b"\0"):
            if not rec:
                continue
            meta, _, path = rec.partition(b"\t")
            mode, kind, sha, size = meta.split()
            out.append(Entry(path.decode("utf-8", "surrogateescape"), mode.decode(), sha.decode(),
                             int(size) if size.isdigit() else 0))
        return out

    def files(self) -> list[Entry]:
        """Regular files only."""
        return [e for e in self.entries if e.mode in ("100644", "100755")]

    def read(self, path: str, max_bytes: int = MAX_BLOB) -> bytes | None:
        for e in self.entries:
            if e.path == path and e.mode in ("100644", "100755"):
                if e.size > max_bytes:
                    return None
                return self._git("cat-file", "blob", e.sha)
        return None

    def read_text(self, path: str, max_bytes: int = MAX_BLOB) -> str | None:
        data = self.read(path, max_bytes)
        if data is None:
            return None
        try:
            return data.decode("utf-8")
        except UnicodeDecodeError:
            return None
