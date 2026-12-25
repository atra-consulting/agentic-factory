"""Regex syntax for config that Python `re` and Go RE2 read the same way.

`problem()` reports constructs outside that subset. It does not report
broken patterns: compiling does that. The Go twin is `internal/pattern`.
"""

from __future__ import annotations

import re
import string

# The one lookahead allowed: the shipped OpenSpec patterns use it, and the
# Go core checks it in code. Only as the start of a pattern.
SHIPPED_LOOKAHEAD = "^openspec/changes/(?!archive/)"

MAX_REPEAT = 1000
_PUNCT = frozenset(string.punctuation + " ")
_CONTROL = frozenset("nrtfv")
_HEX = frozenset(string.hexdigits)
_REPEAT = re.compile(r"\{(0|[1-9][0-9]{0,8})(,(0|[1-9][0-9]{0,8})?)?\}")


def _escape(p: str, i: int) -> int | None:
    """Index after the escape at `p[i]`, or None when it is not allowed."""
    c = p[i + 1:i + 2]
    if c in _PUNCT or c in _CONTROL:
        return i + 2
    if c == "x" and len(p) >= i + 4 and p[i + 2] in _HEX and p[i + 3] in _HEX:
        return i + 4
    return None


def _no_escape(p: str, i: int) -> str:
    return f"the escape `{p[i:i + 2]}`"


def _code(p: str, i: int) -> int:
    """The character that the literal or the allowed escape at `p[i]` stands for."""
    if p[i] != "\\":
        return ord(p[i])
    c = p[i + 1]
    if c == "x":
        return int(p[i + 2:i + 4], 16)
    return ord({"n": "\n", "r": "\r", "t": "\t", "f": "\f", "v": "\v"}.get(c, c))


def _class(p: str, i: int) -> tuple[int, str]:
    """Scan the class that opens at `p[i]`. Return (index after it, problem)."""
    i += 1
    if p[i:i + 1] == "^":
        i += 1
    first = True
    low = None              # the member a `-` would start a range at
    while i < len(p):
        c = p[i]
        if c == "]" and not first:
            return i + 1, ""
        first = False
        if c == "-" and low is not None and p[i + 1:i + 2] not in ("", "]", "-", "["):
            end = _escape(p, i + 1) if p[i + 1] == "\\" else i + 2
            if end is None:
                return i + 1, _no_escape(p, i + 1)
            # ADR-0043: Go maps İ and ı to i before a case-insensitive match.
            # A reversed range counts too: after the mapping it can be a valid one.
            bottom, top = sorted((low, _code(p, i + 1)))
            if bottom <= 0x131 and top >= 0x130:
                return i, "a class range that holds İ or ı (write the letters one by one)"
            i, low = end, None
            continue
        if c == "\\":
            end = _escape(p, i)
            if end is None:
                return i, _no_escape(p, i)
            low, i = _code(p, i), end
        elif c == "[":
            return i, "`[` inside a class (write `\\[`)"
        elif p[i:i + 2] in ("&&", "--", "~~", "||"):
            return i, f"`{p[i:i + 2]}` inside a class"
        else:
            low, i = ord(c), i + 1
    return i, ""


def _dollar_is_last(p: str, i: int) -> bool:
    """True when nothing can follow the `$` before `p[i]` (ADR-0043)."""
    while i < len(p):
        if p[i] == ")":
            i += 1
        elif p[i] == "|":   # skip the other branches of this group
            depth = 0
            while i < len(p) and (depth or p[i] != ")"):
                if p[i] == "\\":
                    i += 2
                elif p[i] == "[":
                    i = _class(p, i)[0]
                else:
                    depth += {"(": 1, ")": -1}.get(p[i], 0)
                    i += 1
        else:
            return False
    return True


def _scan(p: str) -> str:
    i = 0
    atom = 0                # repeat weight of the atom a quantifier may follow; 0: none
    groups = [1]            # heaviest repeat weight inside each open group
    while i < len(p):
        c = p[i]
        if c == "\\":
            end = _escape(p, i)
            if end is None:
                return _no_escape(p, i)
            i, atom = end, 1
        elif c == "[":
            i, why = _class(p, i)
            if why:
                return why
            atom = 1
        elif c == "(":
            if p[i + 1:i + 2] == "?":
                if p[i + 2:i + 3] != ":":
                    return f"`{p[i:i + 3]}` (only `(?:` is allowed)"
                i += 3
            else:
                i += 1
            groups.append(1)
            atom = 0
            continue
        elif c == ")":
            atom = groups.pop() if len(groups) > 1 else 1
            i += 1
        elif c in "*+?{":
            count = 1
            if c == "{":
                m = _REPEAT.match(p, i)
                if m is None:
                    return "`{` that is not a repeat such as {2}, {2,} or {2,5} (write `\\{`)"
                count = max(int(m.group(1)), int(m.group(3) or 0), 1)
                i = m.end()
            else:
                i += 1
            if not atom:
                return f"`{c}` with nothing to repeat"
            atom *= count
            if atom > MAX_REPEAT:
                return f"a repeat count over {MAX_REPEAT}"
            if p[i:i + 1] == "?":       # lazy
                i += 1
            elif p[i:i + 1] == "+":
                return "a possessive repeat"
            if p[i:i + 1] in ("*", "+", "?", "{"):
                return "a repeat of a repeat"
            groups[-1] = max(groups[-1], atom)
            atom = 0
            continue
        elif c == "$" and not _dollar_is_last(p, i + 1):
            return "`$` with more after it (write it last in the pattern, group or branch)"
        elif c in "^$|":
            i, atom = i + 1, 0
            continue
        else:
            i, atom = i + 1, 1
        groups[-1] = max(groups[-1], atom)
    return ""


def _has_top_level_bar(p: str) -> bool:
    depth, i = 0, 0
    while i < len(p):
        if p[i] == "\\":
            i += 2
            continue
        if p[i] == "[":
            i = _class(p, i)[0]
            continue
        depth += {"(": 1, ")": -1}.get(p[i], 0)
        if p[i] == "|" and depth == 0:
            return True
        i += 1
    return False


def problem(pattern: str) -> str:
    """Why `pattern` is outside the shared subset, or "" when it is inside."""
    rest = pattern
    if pattern.startswith(SHIPPED_LOOKAHEAD):
        rest = "^openspec/changes/" + pattern[len(SHIPPED_LOOKAHEAD):]
    why = _scan(rest)
    if not why and rest is not pattern and pattern[len(SHIPPED_LOOKAHEAD):][:1] in ("*", "+", "?", "{"):
        why = "a repeat of the archive lookahead"
    if not why and rest is not pattern and _has_top_level_bar(rest):
        why = "`|` outside a group next to the archive lookahead"
    return f"regex uses {why}; Go and Python do not both read it the same way" if why else ""
