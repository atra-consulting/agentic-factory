"""A strict parser for the patches `factory agent` writes (6.7, 12.8).

Format: `git diff --cached --binary --full-index --no-renames`. Anything this
parser does not expect is a parse error, and the check fails. It never
guesses.
"""

from __future__ import annotations

import re
import unicodedata
from dataclasses import dataclass, field

HEX40 = r"[0-9a-f]{40}"
MODE = r"[0-7]{6}"
# ASCII digits only: Git ends the file section at any other digit (ADR-0050).
HUNK = re.compile(r"@@ -([0-9]+)(?:,([0-9]+))? \+([0-9]+)(?:,([0-9]+))? @@.*")
NO_NEWLINE = "\\ No newline at end of file"
INDEX = re.compile(rf"index ({HEX40})\.\.({HEX40})(?: ({MODE}))?")
ZERO = "0" * 40


class PatchError(ValueError):
    pass


@dataclass
class FileChange:
    path: str
    status: str                  # added, modified, deleted
    old_mode: str | None
    new_mode: str | None
    binary: bool = False
    added: list[str] = field(default_factory=list)    # added lines, without "+"
    removed: list[str] = field(default_factory=list)  # removed lines, without "-"


def _path_from_header(line: str) -> str:
    rest = line[len("diff --git "):]
    # Git reads a `"` as the start of a second, quoted name (ADR-0050).
    if '"' in rest:
        raise PatchError(f"quoted path in {line!r}: unusual characters are refused")
    # No renames, so `a/<p> b/<p>` holds the same path twice.
    n = len(rest) - len("a/ b/")
    if n <= 0 or n % 2:
        raise PatchError(f"bad diff header {line!r}")
    p = rest[2:2 + n // 2]
    if rest != f"a/{p} b/{p}":
        raise PatchError(f"diff header names two paths: {line!r}")
    # Git ends a name at a TAB or CR: it would change another file than the one checked (ADR-0049).
    if any(unicodedata.category(c) == "Cc" for c in p):
        raise PatchError(f"control character in path {p!r}")
    return p


def parse(data: bytes) -> list[FileChange]:
    try:
        text = data.decode("utf-8")
    except UnicodeDecodeError:
        raise PatchError("the patch is not UTF-8") from None
    if not text:
        return []
    if not text.endswith("\n"):
        raise PatchError("the patch does not end with a newline")
    lines = text[:-1].split("\n")
    out: list[FileChange] = []
    seen: set[str] = set()
    i = 0
    while i < len(lines):
        line = lines[i]
        if not line.startswith("diff --git "):
            raise PatchError(f"line {i + 1}: expected a diff header")
        path = _path_from_header(line)
        if path in seen:
            raise PatchError(f"{path}: changed twice")
        seen.add(path)
        i += 1
        ch = FileChange(path, "modified", None, None)
        # Extended header lines.
        while i < len(lines) and not lines[i].startswith(("diff --git ", "--- ", "@@ ", "GIT binary patch",
                                                           "Binary files ")):
            h = lines[i]
            if m := re.fullmatch(rf"new file mode ({MODE})", h):
                ch.status, ch.new_mode = "added", m.group(1)
            elif m := re.fullmatch(rf"deleted file mode ({MODE})", h):
                ch.status, ch.old_mode = "deleted", m.group(1)
            elif m := re.fullmatch(rf"old mode ({MODE})", h):
                ch.old_mode = m.group(1)
            elif m := re.fullmatch(rf"new mode ({MODE})", h):
                ch.new_mode = m.group(1)
            elif m := INDEX.fullmatch(h):
                if m.group(3):
                    ch.old_mode = ch.old_mode or m.group(3)
                    ch.new_mode = ch.new_mode or m.group(3)
                if (ch.status == "added") != (m.group(1) == ZERO) or (ch.status == "deleted") != (m.group(2) == ZERO):
                    raise PatchError(f"{path}: index line does not fit the change")
            else:
                raise PatchError(f"{path}: unexpected header line {h!r}")
            i += 1
        if ch.status == "modified" and ch.old_mode is None:
            raise PatchError(f"{path}: no mode for a changed file")
        if i < len(lines) and lines[i].startswith(("GIT binary patch", "Binary files ")):
            ch.binary = True
            i += 1
            while i < len(lines) and not lines[i].startswith("diff --git "):
                i += 1
            out.append(ch)
            continue
        if i < len(lines) and lines[i].startswith("--- "):
            want_old = "--- /dev/null" if ch.status == "added" else f"--- a/{path}"
            want_new = "+++ /dev/null" if ch.status == "deleted" else f"+++ b/{path}"
            # Git ends these lines with a tab when the path holds a space.
            tab = "\t" if " " in path else ""
            ok_old = lines[i] == want_old + ("" if want_old.endswith("/dev/null") else tab)
            ok_new = i + 1 < len(lines) and lines[i + 1] == want_new + ("" if want_new.endswith("/dev/null") else tab)
            if not (ok_old and ok_new):
                raise PatchError(f"{path}: file lines do not match the header")
            i += 2
            if i >= len(lines) or not lines[i].startswith("@@ "):
                raise PatchError(f"{path}: no hunk")
            ended = False  # a side of the file has had its last line
            while i < len(lines) and lines[i].startswith("@@ "):
                if ended:
                    raise PatchError(f"{path}: a hunk after the end of the file")
                m = HUNK.fullmatch(lines[i])
                if not m:
                    raise PatchError(f"{path}: bad hunk header")
                old_n = int(m.group(2) if m.group(2) is not None else 1)
                new_n = int(m.group(4) if m.group(4) is not None else 1)
                i += 1
                while old_n > 0 or new_n > 0:
                    if i >= len(lines):
                        raise PatchError(f"{path}: hunk ends early")
                    body = lines[i]
                    tag, rest = body[:1], body[1:]
                    if tag == " ":
                        old_n -= 1
                        new_n -= 1
                    elif tag == "-":
                        old_n -= 1
                        ch.removed.append(rest)
                    elif tag == "+":
                        new_n -= 1
                        ch.added.append(rest)
                    else:
                        raise PatchError(f"{path}: bad hunk line")
                    if old_n < 0 or new_n < 0:
                        raise PatchError(f"{path}: hunk counts do not match")
                    i += 1
                    # Git joins lines around this mark anywhere else (ADR-0050).
                    if i < len(lines) and lines[i] == NO_NEWLINE:
                        if (tag != "+" and old_n) or (tag != "-" and new_n):
                            raise PatchError(f"{path}: a line without a newline is not the last one")
                        ended = True
                        i += 1
        elif ch.status == "modified" and ch.old_mode == ch.new_mode:
            raise PatchError(f"{path}: a change with no content")
        out.append(ch)
    return out
