"""Definition-of-done files. Design 7.9.

The grammar is open (OQ 60). This is a provisional, strict version:

    file    = *( blank / heading / item )
    heading = "#" ...                       ; ignored
    item    = "- [auto] " check *( " " arg ) / "- [review] " text

Any other non-blank line fails. `[auto]` checks come from AUTO_CHECKS.
An unknown check name fails closed.
"""

import re
import shlex
from dataclasses import dataclass

# name -> number of arguments
AUTO_CHECKS = {
    "file-exists": 1,
    "one-sentence": 0,
    "max-chars": 1,
    "has-heading": 1,
}


@dataclass(frozen=True)
class DodLine:
    lineno: int
    kind: str          # "auto" or "review"
    check: str | None  # auto only
    args: tuple[str, ...]
    text: str          # review only


class DodError(ValueError):
    def __init__(self, lineno: int, message: str):
        super().__init__(f"line {lineno}: {message}")
        self.lineno = lineno


def parse(text: str) -> list[DodLine]:
    out: list[DodLine] = []
    for lineno, raw in enumerate(text.splitlines(), start=1):
        line = raw.rstrip()
        if not line or line.startswith("#"):
            continue
        if line.startswith("- [auto] "):
            rest = line[len("- [auto] "):]
            try:
                parts = shlex.split(rest)
            except ValueError as exc:
                raise DodError(lineno, f"cannot split arguments: {exc}") from None
            if not parts:
                raise DodError(lineno, "an [auto] line names no check")
            name, args = parts[0], tuple(parts[1:])
            if name not in AUTO_CHECKS:
                raise DodError(lineno, f"unknown check {name!r}")
            if len(args) != AUTO_CHECKS[name]:
                raise DodError(lineno, f"{name} takes {AUTO_CHECKS[name]} argument(s), got {len(args)}")
            if name == "max-chars" and not re.fullmatch(r"[1-9][0-9]{0,6}", args[0]):
                raise DodError(lineno, "max-chars needs a positive whole number")
            out.append(DodLine(lineno, "auto", name, args, ""))
        elif line.startswith("- [review] "):
            text_part = line[len("- [review] "):].strip()
            if not text_part:
                raise DodError(lineno, "a [review] line has no text")
            out.append(DodLine(lineno, "review", None, (), text_part))
        else:
            raise DodError(lineno, "must start with `- [auto] `, `- [review] ` or `#`")
    if not out:
        raise DodError(0, "has no [auto] or [review] line")
    return out


SENTENCE_END = re.compile(r"(?<=[.!?])\s+(?=\S)")


def evaluate_auto(lines: list[DodLine], text: str, files: frozenset[str] | set[str]) -> list[str]:
    """Run the `[auto]` lines on one deliverable. `text` is the main file's
    text; `files` the names present. Returns the failed lines as text.
    `[review]` lines are not run here (a model judges them, and can only block)."""
    failed = []
    body = text.strip()
    for ln in lines:
        if ln.kind != "auto":
            continue
        ok = True
        if ln.check == "file-exists":
            ok = ln.args[0] in files
        elif ln.check == "one-sentence":
            flat = " ".join(body.split())
            ok = bool(flat) and "\n\n" not in body and not SENTENCE_END.search(flat) and flat[-1] in ".!?"
        elif ln.check == "max-chars":
            ok = len(body) <= int(ln.args[0])
        elif ln.check == "has-heading":
            ok = any(re.fullmatch(r"#{1,6}\s+" + re.escape(ln.args[0]) + r"\s*#*\s*", x.strip())
                     for x in body.splitlines())
        else:  # parse() refuses unknown names; fail closed anyway
            ok = False
        if not ok:
            failed.append(f"line {ln.lineno}: {ln.check} {' '.join(ln.args)}".rstrip())
    return failed

