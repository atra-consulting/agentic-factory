"""Write `internal/shipped/shipped.json`, the Go core's copy of the shipped lists.

Run: python3 -I scripts/export_shipped.py
`tests/test_go_shipped.py` fails when the file is out of date.
"""

import json
import sys
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
OUT = ROOT / "internal" / "shipped" / "shipped.json"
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


if __name__ == "__main__":
    OUT.parent.mkdir(parents=True, exist_ok=True)
    OUT.write_text(render(), encoding="utf-8")
