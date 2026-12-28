"""Project repos for the outside-in tests of `init` and `doctor` (ticket #41).

Names, dates and file contents are fixed, so HEAD and the init hash are the
same in every run. No import of `factory`.
"""

from __future__ import annotations

import json
import os
import subprocess
from pathlib import Path

GIT_ENV = {"GIT_CONFIG_NOSYSTEM": "1", "GIT_CONFIG_GLOBAL": os.devnull,
           "GIT_AUTHOR_NAME": "Test", "GIT_AUTHOR_EMAIL": "test@example.invalid",
           "GIT_COMMITTER_NAME": "Test", "GIT_COMMITTER_EMAIL": "test@example.invalid",
           "GIT_AUTHOR_DATE": "2026-01-01T00:00:00+00:00", "GIT_COMMITTER_DATE": "2026-01-01T00:00:00+00:00"}

ORIGIN = "https://user:secret@github.com/example-org/app.git"

HEALTHY = {
    "Makefile": "test:\n\tpython3 -m unittest\n", "src/app.py": "print(1)\n",
    "tests/test_app.py": "import unittest\n", "pyproject.toml": "[project]\n", "uv.lock": "x\n",
    "ruff.toml": "\n", ".github/workflows/ci.yml": "on: push\n", "README.md": "# App\n",
    ".github/CODEOWNERS": "* @owner\n",
}

# The answers to the questions of a new project, in their order. Empty takes the default.
ANSWERS = ["", "", "41898282", "users:1001,1002", "", "", "2.1.353", "claude-opus-5-5", "", "",
           "users:1001", "users:1001,1003", "users:1002,1004"]


def answers(*replace: tuple[int, str]) -> bytes:
    lines = list(ANSWERS)
    for index, value in replace:
        lines[index] = value
    return "".join(f"{line}\n" for line in lines).encode("utf-8", "surrogateescape")


def git(repo: Path, *args: str, data: bytes | None = None) -> bytes:
    env = {"PATH": os.environ.get("PATH", os.defpath), "HOME": str(repo), **GIT_ENV}
    return subprocess.run(["git", *args], cwd=repo, env=env, input=data, check=True, capture_output=True).stdout


def write(repo: Path, files: dict[str, str | bytes]) -> None:
    for rel, content in files.items():
        path = repo / rel
        path.parent.mkdir(parents=True, exist_ok=True)
        path.write_bytes(content.encode() if isinstance(content, str) else content)


def commit(repo: Path, files: dict[str, str | bytes] | None = None) -> None:
    write(repo, files or {})
    git(repo, "add", "-A")
    git(repo, "commit", "-q", "--allow-empty", "-m", "c")


def make(repo: Path, files: dict[str, str | bytes] | None = None, origin: str | None = ORIGIN) -> None:
    repo.mkdir(parents=True, exist_ok=True)
    git(repo, "init", "-q", "-b", "main")
    if origin:
        git(repo, "remote", "add", "origin", origin)
    commit(repo, HEALTHY if files is None else files)


def add_entry(repo: Path, path: bytes, content: bytes = b"x\n", mode: str = "100644") -> None:
    """Commit a path without a file in the work tree: for names a disk may refuse."""
    sha = content if mode == "160000" else git(repo, "hash-object", "-w", "--stdin", data=content).strip()
    git(repo, "update-index", "-z", "--index-info", data=mode.encode() + b" " + sha + b"\t" + path + b"\0")
    git(repo, "commit", "-q", "--allow-empty", "-m", "entry")


def mktree(repo: Path, entries: list[tuple[str, bytes, str]]) -> bytes:
    """A tree object from (mode, sha, name). Git takes a name twice here."""
    kinds = {"040000": b"tree", "160000": b"commit"}
    lines = [mode.encode() + b" " + kinds.get(mode, b"blob") + b" " + sha + b"\t" + name.encode() + b"\n"
             for mode, sha, name in entries]
    return git(repo, "mktree", "--missing", data=b"".join(lines)).strip()


def set_head(repo: Path, tree: bytes) -> None:
    """Commit `tree` on the current branch. The work tree stays as it is."""
    sha = git(repo, "commit-tree", tree.decode(), "-m", "tree").strip()
    git(repo, "update-ref", "HEAD", sha.decode())


def yt_config(cfg: dict) -> dict:
    """The slice config with a YouTrack tracker."""
    cfg = json.loads(json.dumps(cfg))
    cfg["tracker"] = {"type": "youtrack", "site": "https://example.youtrack.cloud", "bot_account_id": "1-7",
                      "states": cfg["tracker"]["states"], "gate1_actors": "users:1-2",
                      "comment_authors": ["gate1_actors", "intent_approvers"], "state_field": "Factory"}
    cfg["key_pattern"] = "^AH-[0-9]+$"
    for key in ("intent_approvers", "spec_approvers", "plan_approvers"):
        cfg["gates"][key] = "users:1-2,1-3"
    return cfg


def snapshot(folder: Path) -> dict[str, tuple[int, bytes]]:
    """Every file under `folder` with its mode, links as their target."""
    out = {}
    for base, dirs, files in os.walk(folder):
        if ".git" in dirs:
            dirs.remove(".git")
        for name in [*files, *[d for d in dirs if os.path.islink(os.path.join(base, d))]]:
            path = Path(base) / name
            rel = path.relative_to(folder).as_posix()
            if path.is_symlink():
                out[rel] = (-1, os.readlink(path).encode())
            else:
                out[rel] = (path.stat().st_mode & 0o777, path.read_bytes())
    return out
