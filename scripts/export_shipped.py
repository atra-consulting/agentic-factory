"""Write the Go core's copy of what the Python core ships: the lists
(`internal/shipped/shipped.json`), and the workflow templates and
definition-of-done files (`internal/shipped/files/`).

Run: python3 -I scripts/export_shipped.py
`tests/test_go_shipped.py` fails when a copy is out of date.
"""

import json
import sys
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
OUT = ROOT / "internal" / "shipped" / "shipped.json"
FILES = ROOT / "internal" / "shipped" / "files"
# Folder under FILES -> the folder it copies.
SOURCES = {"workflows": ROOT / "factory" / "templates" / "github", "dod": ROOT / "factory" / "defaults" / "dod"}
sys.path.insert(0, str(ROOT))

from factory import envcheck, shipped  # noqa: E402

NAMES = (
    "STATES", "GITHUB_UNMAPPED_STATES", "TRACKER_TYPES", "HOST_TYPES", "HARNESS_TYPES", "FRAMEWORKS", "PHASES",
    "QUESTION_PHASES", "EAGERNESS", "COMMENT_AUTHOR_NAMES", "ATTACH_MODES", "DOD_FILES",
    "SHIPPED_PROTECTED_PATHS", "SHIPPED_FORBIDDEN_FLAGS", "SHIPPED_FORBIDDEN_ENV", "CAP_DEFAULTS",
    "DEFAULT_COMMENT_AUTHORS", "PREFIX_REFUSED", "FRAMEWORK_PROGRAMS", "PREFIX_REFUSED_STEMS",
    "PROMPT_PLACEHOLDERS", "SHIPPED_FRAMEWORK_BLOCKS", "FRAMEWORK_MARKER_DIRS", "CORE_HARNESS_PATHS",
)


def render() -> str:
    lists = {name: getattr(shipped, name) for name in NAMES}
    lists["GITHUB_RUNNER_VARS"] = envcheck.GITHUB_RUNNER_VARS
    return json.dumps(lists, indent=1, ensure_ascii=False) + "\n"


def copies() -> dict[str, bytes]:
    """Path under FILES -> content, for every shipped file."""
    return {f"{folder}/{path.name}": path.read_bytes()
            for folder, source in SOURCES.items() for path in sorted(source.iterdir()) if path.is_file()}


def refuse_links(paths: list[Path]) -> None:
    """The script reads, writes and deletes these paths and what is below them.
    A link there, or in a parent folder, could lead out of the repo. ROOT is resolved."""
    for top in paths:
        for path in [top, *(top.rglob("*") if top.is_dir() else [])]:
            if path.resolve() != path:
                sys.exit(f"export_shipped: {path} is or is inside a symlink; nothing written")


def current() -> dict[str, bytes]:
    return {path.relative_to(FILES).as_posix(): path.read_bytes()
            for path in sorted(FILES.rglob("*")) if path.is_file()}


if __name__ == "__main__":
    refuse_links([OUT, FILES, *SOURCES.values()])
    OUT.parent.mkdir(parents=True, exist_ok=True)
    OUT.write_text(render(), encoding="utf-8")
    wanted = copies()
    for rel in current().keys() - wanted.keys():
        (FILES / rel).unlink()
    for rel, content in wanted.items():
        (FILES / rel).parent.mkdir(parents=True, exist_ok=True)
        (FILES / rel).write_bytes(content)
