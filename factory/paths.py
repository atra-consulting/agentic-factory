"""Path regexes. Design 8.6: `re.search`, case-insensitive, after NFKC."""

import re
import unicodedata
from typing import Iterable

from factory.export import HFS_IGNORED


def compile_path_regex(pattern: str) -> re.Pattern:
    return re.compile(pattern, re.IGNORECASE)


def normalize(path: str) -> str:
    return unicodedata.normalize("NFKC", path)


def folded(name: str) -> str:
    """The name as a filesystem that ignores case may read it (ADR-0053)."""
    return unicodedata.normalize("NFKC", HFS_IGNORED.sub("", name)).casefold()


def matches_any(path: str, patterns: Iterable[re.Pattern]) -> bool:
    norm = normalize(path)
    return any(p.search(norm) for p in patterns)


def is_safe_relative(path: str) -> bool:
    """A repo-relative file path with no `..`, no leading slash, no backslash."""
    if not path or path.startswith("/") or "\\" in path or "\x00" in path:
        return False
    parts = path.split("/")
    return all(part not in ("", ".", "..") for part in parts)
