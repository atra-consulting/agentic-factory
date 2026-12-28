"""The throwaway export of the input commit (6.7), and Git without config.

Used by the agent step (baseline and patch) and the check step (does the
patch apply to a fresh export).
"""

from __future__ import annotations

import os
import re
import subprocess
import tarfile
from typing import Sequence
from pathlib import Path, PurePosixPath

from factory.exits import Exit, FactoryExit

MAX_EXPORT_BYTES = 2_000_000_000
MAX_EXPORT_FILES = 200_000


def _fail(code: Exit, message: str) -> FactoryExit:
    return FactoryExit(code, message)


# --- Git folders (ADR-0045) --------------------------------------------------------

HFS_IGNORED = re.compile("[\u200c-\u200f\u202a-\u202e\u206a-\u206f\ufeff]")


def is_git_name(part: str) -> bool:
    """A name that is `.git` on Linux, macOS or Windows. Git would read its config."""
    name = HFS_IGNORED.sub("", part).split(":", 1)[0].rstrip(". ")
    return name.isascii() and name.lower() in (".git", "git~1")


def check_no_git(root: Path) -> None:
    """Refuse a Git entry anywhere below `root`. A folder we cannot read fails."""
    def stop(exc: OSError) -> None:
        raise _fail(Exit.CHECK_FAILED, "export: cannot read a folder") from None

    # Git follows a link here, and the walk must search what Git reads.
    if root.is_symlink() or not root.is_dir():
        raise _fail(Exit.CHECK_FAILED, "export: not a folder")

    hits = []
    for folder, dirs, files in os.walk(root, onerror=stop):  # does not follow links
        hits += [os.path.relpath(os.path.join(folder, n), root) for n in dirs + files if is_git_name(n)]
    if hits:
        raise _fail(Exit.CHECK_FAILED, f"export: Git folder {min(hits)!r}")


# --- unpack ------------------------------------------------------------------------

def unpack(tar_path: Path, dest: Path) -> int:
    """Unpack a GitHub tarball, dropping its one top folder. Returns the file count.

    Refuses absolute paths, `..`, links that leave the export, device files and
    anything outside the top folder (tarfile's `data` filter plus own checks).
    """
    count = 0
    total = 0
    top: str | None = None
    try:
        with tarfile.open(tar_path, "r:") as tar:
            members = []
            for m in tar:
                if m.type == tarfile.XGLTYPE or m.name == "pax_global_header":
                    continue
                parts = PurePosixPath(m.name).parts
                if not parts or m.name.startswith("/") or ".." in parts:
                    raise _fail(Exit.CHECK_FAILED, f"in/base.tar: bad path {m.name!r}")
                if top is None:
                    top = parts[0]
                if parts[0] != top:
                    raise _fail(Exit.CHECK_FAILED, "in/base.tar: more than one top folder")
                if len(parts) == 1:
                    continue  # the top folder itself
                if any(is_git_name(p) for p in parts[1:]):
                    raise _fail(Exit.CHECK_FAILED, f"in/base.tar: Git folder {m.name!r}")
                if not (m.isfile() or m.isdir() or m.issym()):
                    raise _fail(Exit.CHECK_FAILED, f"in/base.tar: unsupported entry {m.name!r}")
                count += 1
                total += max(m.size, 0)
                if count > MAX_EXPORT_FILES or total > MAX_EXPORT_BYTES:
                    raise _fail(Exit.CHECK_FAILED, "in/base.tar: too large")
                m.name = "/".join(parts[1:])
                members.append(m)
            # Own checks, not only the `data` filter (it had bypasses before 3.12.11):
            # no entry may sit below a symlink, so nothing is written through one.
            links = {m.name for m in members if m.issym()}
            for m in members:
                below = PurePosixPath(m.name).parents
                if any(str(p) in links for p in below if str(p) != "."):
                    raise _fail(Exit.CHECK_FAILED, f"in/base.tar: {m.name!r} sits below a symlink")
            tar.extractall(dest, members=members, filter="data")
            # Every link must resolve inside the export, so nothing reads through one.
            root = os.path.realpath(dest)
            for name in sorted(links):
                real = os.path.realpath(os.path.join(dest, name))
                if real != root and not real.startswith(root + os.sep):
                    raise _fail(Exit.CHECK_FAILED, f"in/base.tar: link {name!r} leaves the export")
    except tarfile.TarError as exc:
        raise _fail(Exit.CHECK_FAILED, f"in/base.tar: {exc}") from None
    return count


# --- baseline and patch ------------------------------------------------------------

class Git:
    """Git with an outside Git folder and no user, system or repo config."""

    def __init__(self, gitdir: Path, worktree: Path, home: Path, path_env: str, runner=subprocess.run):
        self.env = {"PATH": path_env, "HOME": str(home), "GIT_DIR": str(gitdir), "GIT_WORK_TREE": str(worktree),
                    "GIT_CONFIG_NOSYSTEM": "1", "GIT_CONFIG_GLOBAL": os.devnull, "LC_ALL": "C"}
        self.worktree = worktree
        self.runner = runner

    def __call__(self, *args: str, input_bytes: bytes | None = None) -> bytes:
        cmd = ["git", "-c", f"core.hooksPath={os.devnull}", "-c", "core.autocrlf=false", "-c", "core.fsmonitor=false",
               "-c", f"core.excludesFile={os.devnull}", "-c", "core.quotepath=false", *args]
        proc = self.runner(cmd, cwd=self.worktree, env=self.env, input=input_bytes, capture_output=True, check=False)
        if proc.returncode != 0:
            raise _fail(Exit.CRASH, f"git {args[0]} failed: {proc.stderr.decode('utf-8', 'replace').strip()[:300]}")
        return proc.stdout

    def baseline(self) -> str:
        self("init", "-q")
        self("add", "-A", "--force")  # every exported file is tracked, ignored or not
        return self("write-tree").decode().strip()

    def patch(self, tree: str) -> bytes:
        self("add", "-A")  # new files follow the repo's .gitignore, as a commit would
        return self("diff", "--cached", "--binary", "--full-index", "--no-renames", "--no-ext-diff",
                    "--no-textconv", tree)


    def apply(self, patch_path: Path) -> str | None:
        """Apply the patch to the worktree and index. None on success; else Git's reason."""
        cmd = ["git", "-c", f"core.hooksPath={os.devnull}", "-c", "core.autocrlf=false",
               "apply", "--index", "--whitespace=nowarn", str(patch_path)]
        proc = self.runner(cmd, cwd=self.worktree, env=self.env, capture_output=True, check=False)
        if proc.returncode == 0:
            return None
        return proc.stderr.decode("utf-8", "replace").strip()[:300] or f"exit {proc.returncode}"


def batch_request(rev: str, paths: Sequence[str]) -> bytes:
    """Input of `git cat-file --batch`. A path holds no newline: the parser refuses it."""
    return "".join(f"{rev}:{p}\n" for p in paths).encode("utf-8")


def batch_blobs(out: bytes, paths: Sequence[str]) -> dict[str, bytes]:
    """The answer of `git cat-file --batch`: each file, or nothing if it is missing."""
    blobs, pos = {}, 0
    for path in paths:
        end = out.index(b"\n", pos)
        head, pos = out[pos:end], end + 1
        if head.endswith(b" missing"):
            blobs[path] = b""
            continue
        _, kind, size_text = head.rsplit(b" ", 2)
        if kind not in (b"blob", b"tree"):
            raise _fail(Exit.CRASH, "git cat-file returned an unknown line")
        size = int(size_text)
        # A folder under this name is no file: the patch turns one into the other.
        blobs[path], pos = out[pos:pos + size] if kind == b"blob" else b"", pos + size + 1
    return blobs


def skipped_names(tar_path: Path, max_file: int = 1_000_000) -> tuple[str, ...]:
    """Names `read_files` leaves out, top folder dropped: links and other
    non-files, and files over `max_file`. A rule that reads file content
    must fail these, never pass them."""
    out = []
    with tarfile.open(tar_path, "r:") as tar:
        for m in tar:
            parts = PurePosixPath(m.name).parts
            if len(parts) >= 2 and not m.isdir() and (not m.isfile() or m.size > max_file):
                out.append("/".join(parts[1:]))
    return tuple(sorted(out))


def linked_names(tar_path: Path) -> tuple[str, ...]:
    """Names of the links in a tarball, top folder dropped."""
    out = []
    with tarfile.open(tar_path, "r:") as tar:
        for m in tar:
            parts = PurePosixPath(m.name).parts
            if len(parts) >= 2 and (m.issym() or m.islnk()):
                out.append("/".join(parts[1:]))
    return tuple(sorted(out))


def read_files(tar_path: Path, max_file: int = 1_000_000) -> dict[str, bytes]:
    """Regular files of a GitHub tarball, top folder dropped, each up to `max_file` bytes."""
    out: dict[str, bytes] = {}
    with tarfile.open(tar_path, "r:") as tar:
        for m in tar:
            parts = PurePosixPath(m.name).parts
            if len(parts) < 2 or not m.isfile() or m.size > max_file:
                continue
            fh = tar.extractfile(m)
            if fh is not None:
                out["/".join(parts[1:])] = fh.read()
    return out
