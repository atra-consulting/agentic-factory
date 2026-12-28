"""Read a repo's committed files as Git blobs (13.5: the repo is hostile input).

Git runs in a temporary bare Git folder that borrows the repo's objects
through `alternates`. So the repo's config, hooks and attributes never load,
and system and global config are off. HEAD and refs are read as data.
Symlinks and submodules are listed, never followed. Only plumbing runs.
The listing has limits (ADR-0058).
"""

from __future__ import annotations

import os
import re
import shutil
import signal
import subprocess
import tempfile
import threading
import time
from dataclasses import dataclass
from pathlib import Path
from typing import Any, Callable

from factory import jsonio
from factory.exits import Exit, FactoryExit
from factory.paths import folded

HEX40 = re.compile(r"[0-9a-f]{40}")
MAX_BLOB = 1_000_000
# Limits of the listing (ADR-0058). A record is one file or folder.
MAX_RECORDS = 200_000
MAX_LISTING = 32_000_000
LIST_SECONDS = 60
BUILD_SECONDS = 10  # all `build_paths` matching of one run (ADR-0055)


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


def _check_limits(chunk: bytes, size: int, records: int) -> None:
    """Fail at the first limit that `chunk` crosses, in stream order."""
    over_bytes = MAX_LISTING - size  # the index of the first byte too many
    over_records = -1
    if records + chunk.count(b"\0") > MAX_RECORDS:
        for _ in range(MAX_RECORDS + 1 - records):
            over_records = chunk.index(b"\0", over_records + 1)
    if over_bytes < len(chunk) and (over_records < 0 or over_bytes <= over_records):
        raise _fail(f"the commit lists more than {MAX_LISTING} bytes")
    if over_records >= 0:
        raise _fail(f"the commit lists more than {MAX_RECORDS} records")


class Blobs:
    """A temporary, isolated view of one commit. Use as a context manager."""

    def __init__(self, repo: Path, commit: str | None = None, runner=subprocess.run):
        self.repo = repo
        self.commit = commit or head_commit(repo)
        if not HEX40.fullmatch(self.commit):
            raise _fail("bad commit")
        self.runner = runner
        self.build_seconds = float(BUILD_SECONDS)
        self.tmp = Path(tempfile.mkdtemp(prefix="factory-blobs-"))
        try:  # `__exit__` does not run when the constructor fails
            self.env = {"PATH": os.environ.get("PATH", os.defpath), "HOME": str(self.tmp), "GIT_DIR": str(self.tmp / "g"),
                        "GIT_CONFIG_NOSYSTEM": "1", "GIT_CONFIG_GLOBAL": os.devnull, "LC_ALL": "C",
                        "GIT_ATTR_NOSYSTEM": "1", "GIT_NO_REPLACE_OBJECTS": "1"}
            self._git("init", "-q", "--bare", str(self.tmp / "g"))
            objects = (git_dir(repo) / "objects").resolve()
            (self.tmp / "g" / "objects" / "info" / "alternates").write_text(f"{objects}\n", encoding="utf-8")
            #: Every path of the commit, folders included (mode 040000).
            self.index: dict[str, Entry] = {}
            #: Every path but the folders, in Git's order.
            self.entries = self._ls_tree()
        except BaseException:
            shutil.rmtree(self.tmp, ignore_errors=True)
            raise

    def build_matches(self, names: list[str], matches: Callable[[str], bool]) -> set[str]:
        """The names that `matches` takes, for `build_paths` patterns. Python's `re` can
        backtrack for hours, so all calls of one run share a time limit. Main
        thread only: the limit is an alarm signal."""
        def late(*_):
            raise FactoryExit(Exit.CRASH, f"build_paths: matching takes more than {BUILD_SECONDS} seconds")

        previous = signal.signal(signal.SIGALRM, late)
        start = time.monotonic()
        try:
            signal.setitimer(signal.ITIMER_REAL, max(self.build_seconds, 0.001))
            return {n for n in names if matches(n)}
        finally:
            signal.setitimer(signal.ITIMER_REAL, 0)
            signal.signal(signal.SIGALRM, previous or signal.SIG_DFL)
            self.build_seconds -= time.monotonic() - start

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

    def _listing(self) -> bytes:
        """The output of `ls-tree`, read until a limit. Git is killed then."""
        cmd = ["git", "-c", f"core.hooksPath={os.devnull}", "-c", "core.fsmonitor=false",
               "ls-tree", "-r", "-t", "-z", "--long", self.commit]
        with tempfile.TemporaryFile() as errors:  # not a pipe: Git could block on it
            proc = subprocess.Popen(cmd, env=self.env, cwd=self.tmp, stdin=subprocess.DEVNULL,
                                    stdout=subprocess.PIPE, stderr=errors)
            late = threading.Event()

            def stop() -> None:
                late.set()
                proc.kill()

            timer = threading.Timer(LIST_SECONDS, stop)
            timer.start()
            try:
                chunks, size, records = [], 0, 0
                while chunk := proc.stdout.read(65536):
                    _check_limits(chunk, size, records)
                    size += len(chunk)
                    records += chunk.count(b"\0")
                    chunks.append(chunk)
                code = proc.wait()
            finally:
                timer.cancel()
                proc.kill()
                proc.wait()
                proc.stdout.close()
            if late.is_set():
                raise _fail(f"listing the commit took more than {LIST_SECONDS} seconds")
            if code != 0:
                errors.seek(0)
                raise _fail(f"git ls-tree failed: {errors.read().decode('utf-8', 'replace').strip()[:200]}")
        return b"".join(chunks)

    def _ls_tree(self) -> list[Entry]:
        out = []
        for rec in self._listing().split(b"\0"):
            if not rec:
                continue
            meta, _, path = rec.partition(b"\t")
            mode, kind, sha, size = meta.split()
            entry = Entry(path.decode("utf-8", "surrogateescape"), mode.decode(), sha.decode(),
                          int(size) if size.isdigit() else 0)
            if entry.path in self.index:
                raise _fail("a path is listed twice")
            self.index[entry.path] = entry
            if kind != b"tree":
                out.append(entry)
        return out

    def committed_json(self, rel: str) -> tuple[bool, Any, str | None]:
        """(found, value, refusal) of a config file in a folder (ADR-0053).
        A file that is there and cannot be read safely is refused, never absent."""
        folder = rel.split("/")[0]
        for path in self.index:
            name = folded(path)
            if name in (folder, rel) and path != name:
                return False, None, f"a committed path differs from {rel} only in how its name is written"
        if folder in self.index and self.index[folder].mode != "040000":
            return False, None, f"{folder} is not a folder"
        entry = self.index.get(rel)
        if entry is None:
            return False, None, None
        if entry.mode not in ("100644", "100755"):
            return False, None, "the committed config is a link or not a file"
        if entry.size > MAX_BLOB:
            return False, None, f"the committed config is over {MAX_BLOB} bytes"
        try:
            text = self._git("cat-file", "blob", entry.sha).decode("utf-8")
        except UnicodeDecodeError:
            return False, None, "the committed config is not UTF-8"
        try:
            return True, jsonio.loads(text), None
        except jsonio.StrictJSONError:
            return False, None, "the committed config is not JSON"

    def files(self) -> list[Entry]:
        """Regular files only."""
        return [e for e in self.entries if e.mode in ("100644", "100755")]

    def read(self, path: str, max_bytes: int = MAX_BLOB) -> bytes | None:
        e = self.index.get(path)
        if e is None or e.mode not in ("100644", "100755") or e.size > max_bytes:
            return None
        return self._git("cat-file", "blob", e.sha)

    def read_text(self, path: str, max_bytes: int = MAX_BLOB) -> str | None:
        data = self.read(path, max_bytes)
        if data is None:
            return None
        try:
            return data.decode("utf-8")
        except UnicodeDecodeError:
            return None
