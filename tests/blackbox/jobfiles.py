"""Files of the `check`, `run-tests` and `publish` jobs: `in/base.tar` and `out/patch`."""

import io
import os
import shutil
import subprocess
import tarfile
import tempfile
from pathlib import Path

BASE = {"src/app.py": "print('hi')\n", "README.md": "# App\n", "run.sh": "echo\n"}
TOOLS = {
    "plan": ["Read", "Glob", "Grep", "Edit", "Write",
             *[f"Bash(openspec instructions {name} --change 7 --json)"
               for name in ("proposal", "specs", "design", "tasks")],
             "Bash(openspec status --change 7 --json)", "Bash(openspec validate 7)"],
    "build": ["Read", "Glob", "Grep", "Edit", "Write"],
}


def git(cwd, home, *args) -> bytes:
    env = {"PATH": os.environ.get("PATH", os.defpath), "HOME": str(home), "GIT_CONFIG_NOSYSTEM": "1",
           "GIT_CONFIG_GLOBAL": os.devnull, "GIT_AUTHOR_NAME": "t", "GIT_AUTHOR_EMAIL": "t@example.invalid",
           "GIT_COMMITTER_NAME": "t", "GIT_COMMITTER_EMAIL": "t@example.invalid", "LC_ALL": "C"}
    return subprocess.run(["git", "-c", "commit.gpgsign=false", "-c", "core.autocrlf=false",
                           "-c", "core.quotepath=false", *args], cwd=cwd, env=env, check=True,
                          capture_output=True).stdout


def write(root: Path, rel: str, text) -> None:
    path = root / rel
    path.parent.mkdir(parents=True, exist_ok=True)
    path.write_bytes(text if isinstance(text, bytes) else text.encode("utf-8"))


def make_patch(edit, base=None) -> bytes:
    """The patch `factory agent` would write for `edit` on the files `base`."""
    tmp = Path(tempfile.mkdtemp())
    try:
        root = tmp / "tree"
        root.mkdir()
        for name, text in (BASE if base is None else base).items():
            write(root, name, text)
        git(root, tmp, "init", "-q")
        git(root, tmp, "add", "-A", "--force")
        git(root, tmp, "commit", "-q", "--allow-empty", "-m", "base")
        edit(root)
        git(root, tmp, "add", "-A")
        return git(root, tmp, "diff", "--cached", "--binary", "--full-index", "--no-renames")
    finally:
        shutil.rmtree(tmp)


def adds(files: dict) -> bytes:
    """A patch that writes these files."""
    def edit(root):
        for name, text in files.items():
            write(root, name, text)
    return make_patch(edit)


def make_tar(path: Path, files=None, links=(), top="example-org-example-repo-abc1234") -> None:
    with tarfile.open(path, "w") as tar:
        for name, text in (BASE if files is None else files).items():
            data = text if isinstance(text, bytes) else text.encode("utf-8")
            info = tarfile.TarInfo(f"{top}/{name}")
            info.size = len(data)
            tar.addfile(info, io.BytesIO(data))
        for name, target in links:
            info = tarfile.TarInfo(f"{top}/{name}")
            info.type, info.linkname = tarfile.SYMTYPE, target
            tar.addfile(info)
