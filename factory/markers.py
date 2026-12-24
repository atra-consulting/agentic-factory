"""Marker grammar, run keys and hashes. Design 8.8.

    marker = "FACTORY v1" 1*( " " field )
    field  = name "=" value
    name   = 1*( %x61-7A / "_" )
    value  = 1*( ALPHA / DIGIT / "-" / "." / "_" / "~" / "," / pct-encoded )

The marker is the last non-empty line of a comment and starts at column 1.
One marker per comment. Any error stops the run: the parser raises.
"""

from __future__ import annotations

import hashlib
import re
from dataclasses import dataclass
from urllib.parse import quote, unquote_to_bytes

from factory import shipped

PREFIX = "FACTORY"
VERSION = "v1"
EMPTY = "-"

_NAME = re.compile(r"[a-z_]+")
_VALUE = re.compile(r"(?:[A-Za-z0-9\-._~,]|%[0-9A-Fa-f]{2})+")
_LINE_START = re.compile(r"FACTORY(?:\s|$)")


def starts_like_marker(line: str) -> bool:
    """True when `extract` would treat this line as a marker line."""
    return bool(_LINE_START.match(line.lstrip()))

HEX40 = re.compile(r"[0-9a-f]{40}")
HEX64 = re.compile(r"[0-9a-f]{64}")
HEX16 = re.compile(r"[0-9a-f]{16}")

# Fixed stop reasons (8.8). REFUSAL_REASONS are provisional: 7.6 does not
# name its refusals yet (OQ 61). See docs/notes/step-1-choices.md.
STOP_REASONS_FIXED = ("check_failed", "config_invalid", "transport_error", "test_failed", "crash")
REFUSAL_REASONS = (
    "actor_not_allowed", "label_mix", "ticket_changed", "head_changed", "marker_edited",
    "approval_void", "cap_reached", "kill_switch", "bad_transition", "not_enabled",
)
STOP_REASONS = STOP_REASONS_FIXED + REFUSAL_REASONS

COMMON = ("kind", "key", "phase")
BOT_COMMON = ("run", "runkey")

# kind -> (required further fields, optional fields, bot kind?)
KINDS: dict[str, tuple[tuple[str, ...], tuple[str, ...], bool]] = {
    "start": (("attempt", "expires"), (), True),
    "gate1": (("actor", "tickethash"), (), True),
    "assess": (("verdict", "reasons"), (), True),
    "questions": (("round", "asks", "assumes"), (), True),
    "assumptions": (("assumes",), (), True),
    "intent": (("commit", "base", "framework", "change", "hash", "assumes", "source"), (), True),
    "spec": (("commit", "base", "framework", "change", "hash", "assumes", "source"), (), True),
    "plan": (("commit", "base", "framework", "change", "hash", "assumes"), (), True),
    "gate2": (("commit", "approver", "auto"), (), True),
    "gate3": (("commit", "approver"), (), True),
    "gate4": (("commit", "approver"), (), True),
    "build": (("commit", "plan"), ("pr",), True),
    "test": (("commit", "build", "pr", "hash"), (), True),
    "stop": (("reason",), (), True),
    "local-qa": (("asked_run", "answers", "confirms", "localonly"), (), False),
    "local-spec": (("commit",), (), False),
    "local-plan": (("commit",), (), False),
}

# Result markers end a run key's "unprocessed" state (8.8).
RESULT_KINDS = ("assess", "questions", "assumptions", "intent", "spec", "plan", "build", "test", "stop")

# Fields whose value is a comma-separated list.
LIST_FIELDS = frozenset({"reasons", "asks", "assumes", "answers", "confirms", "localonly"})

_FIELD_CHECKS: dict[str, tuple[re.Pattern | tuple[str, ...], str]] = {
    "phase": (shipped.PHASES, "a phase name"),
    "attempt": (re.compile(r"[1-9][0-9]*"), "a positive whole number"),
    "expires": (re.compile(r"[1-9][0-9]*"), "Unix seconds"),
    "round": (re.compile(r"[1-9][0-9]*"), "a positive whole number"),
    "runkey": (HEX16, "16 lowercase hex digits"),
    "tickethash": (HEX64, "64 lowercase hex digits"),
    "hash": (HEX64, "64 lowercase hex digits"),
    "commit": (HEX40, "a 40-digit commit ID"),
    "base": (HEX40, "a 40-digit commit ID"),
    "plan": (HEX40, "a 40-digit commit ID"),
    "build": (HEX40, "a 40-digit commit ID"),
    "verdict": (("ready", "not_ready"), "ready or not_ready"),
    "auto": (("0", "1"), "0 or 1"),
    "source": (("ticket", "drafted"), "ticket or drafted"),
    "framework": (shipped.FRAMEWORKS, "a framework name"),
    "reason": (STOP_REASONS, "a known stop reason"),
    "pr": (re.compile(r"[1-9][0-9]*"), "a pull request number"),
    "key": (re.compile(r"[A-Za-z0-9][A-Za-z0-9._-]{0,63}"), "a ticket key"),
    "change": (re.compile(r"[a-z0-9-]{1,64}"), "a change name ([a-z0-9-]+)"),
    "actor": (re.compile(r"[A-Za-z0-9._:@\[\]-]{1,128}"), "an account ID"),
    "approver": (re.compile(r"[A-Za-z0-9._:@\[\]-]{1,128}"), "an account ID"),
    "run": (re.compile(r"[A-Za-z0-9._-]{1,64}"), "a run ID"),
    "asked_run": (re.compile(r"[A-Za-z0-9._-]{1,64}"), "a run ID"),
}


class MarkerError(ValueError):
    pass


@dataclass(frozen=True)
class Marker:
    kind: str
    fields: dict[str, str | list[str] | None]

    @property
    def is_bot_kind(self) -> bool:
        return KINDS[self.kind][2]

    @property
    def is_result(self) -> bool:
        return self.kind in RESULT_KINDS

    def get(self, name: str):
        return self.fields.get(name)


# --- encoding --------------------------------------------------------------------

def _encode_scalar(value: str) -> str:
    if value == "":
        raise MarkerError("an empty value is written as `-`; pass None")
    if value == EMPTY:
        raise MarkerError("the value `-` is reserved")
    # Unreserved characters stay; everything else, and the comma, is encoded.
    return quote(value, safe="-._~")


def encode_value(value: str | list[str] | None) -> str:
    if value is None:
        return EMPTY
    if isinstance(value, list):
        if not value:
            return EMPTY
        return ",".join(_encode_scalar(v) for v in value)
    return _encode_scalar(value)


def format_marker(kind: str, fields: dict[str, str | list[str] | None]) -> str:
    """Build a marker line. Field order: kind first, then as given.

    Validates the result by parsing it again.
    """
    if "kind" in fields:
        raise MarkerError("pass kind as its own argument")
    parts = [f"{PREFIX} {VERSION}", f"kind={encode_value(kind)}"]
    for name, value in fields.items():
        if not _NAME.fullmatch(name):
            raise MarkerError(f"bad field name {name!r}")
        parts.append(f"{name}={encode_value(value)}")
    line = " ".join(parts)
    parse_line(line)
    return line


# --- parsing ---------------------------------------------------------------------

def _decode(raw: str) -> str:
    """Decode one value. Only the canonical encoding is accepted, so each
    value has exactly one spelling (`%73top` is not `stop`)."""
    try:
        value = unquote_to_bytes(raw).decode("utf-8")
    except UnicodeDecodeError:
        raise MarkerError("a value is not valid UTF-8 after decoding") from None
    if value in ("", EMPTY) or quote(value, safe="-._~") != raw:
        raise MarkerError(f"value {raw[:40]!r} is not in canonical encoding")
    return value


def parse_line(line: str) -> Marker:
    if line != line.strip() or "\t" in line:
        raise MarkerError("the marker line has leading or trailing whitespace")
    tokens = line.split(" ")
    if len(tokens) < 3 or tokens[0] != PREFIX:
        raise MarkerError("not a marker line")
    if tokens[1] != VERSION:
        raise MarkerError(f"unknown marker version {tokens[1]!r}")
    raw: dict[str, str] = {}
    for tok in tokens[2:]:
        if "=" not in tok:
            raise MarkerError(f"field {tok!r} has no `=`")
        name, value = tok.split("=", 1)
        if not _NAME.fullmatch(name):
            raise MarkerError(f"bad field name {name!r}")
        if not _VALUE.fullmatch(value):
            raise MarkerError(f"bad value for {name}")
        if name in raw:
            raise MarkerError(f"duplicate field {name}")
        raw[name] = value

    kind = raw.get("kind")
    if kind is None:
        raise MarkerError("missing field kind")
    kind = _decode(kind)
    if kind not in KINDS:
        raise MarkerError(f"unknown kind {kind!r}")
    required, optional, bot = KINDS[kind]
    expected = set(COMMON) | set(required) | (set(BOT_COMMON) if bot else set())
    allowed = expected | set(optional)
    for name in raw:
        if name not in allowed:
            raise MarkerError(f"unknown field {name} for kind {kind}")
    for name in sorted(expected):     # a fixed order: the Go core reports the same one
        if name not in raw:
            raise MarkerError(f"missing field {name} for kind {kind}")

    fields: dict[str, str | list[str] | None] = {}
    for name, value in raw.items():
        if name == "kind":
            continue
        if value == EMPTY:
            # `-` is an empty list. A scalar field is never empty: leave an
            # optional one out instead (provisional, see step-1-choices.md).
            if name not in LIST_FIELDS:
                raise MarkerError(f"field {name} may not be `-`")
            fields[name] = []
            continue
        if name in LIST_FIELDS:
            items = [_decode(v) for v in value.split(",")]
            if any(i in ("", EMPTY) for i in items):
                raise MarkerError(f"empty or reserved item in list {name}")
            fields[name] = items
            continue
        decoded = _decode(value)
        check = _FIELD_CHECKS.get(name)
        if check:
            rule, what = check
            ok = decoded in rule if isinstance(rule, tuple) else bool(rule.fullmatch(decoded))
            if not ok:
                raise MarkerError(f"field {name} must be {what}")
        fields[name] = decoded

    return Marker(kind, fields)


def extract(comment: str) -> Marker | None:
    """Find the marker in a comment body.

    Returns None when no line looks like a marker. Raises MarkerError when a
    marker is malformed, is not the last non-empty line, or appears twice.
    """
    lines = comment.replace("\r\n", "\n").replace("\r", "\n").split("\n")
    candidates = [i for i, ln in enumerate(lines) if _LINE_START.match(ln.lstrip())]
    if not candidates:
        return None
    if len(candidates) > 1:
        raise MarkerError("more than one marker line")
    idx = candidates[0]
    last = max(i for i, ln in enumerate(lines) if ln.strip())
    if idx != last:
        raise MarkerError("the marker is not the last non-empty line")
    if not lines[idx].startswith(PREFIX):
        raise MarkerError("the marker does not start at column 1")
    return parse_line(lines[idx])


# --- keys and hashes -------------------------------------------------------------

def run_key(key: str, phase: str, input_id: str | None, approved: str | None) -> str:
    """First 16 hex digits of sha256 over `key|phase|input|approved`.

    `input_id` is the newest authorized human input, or None (`-`).
    `approved` is the approved commit, or None before Gate 2 (empty).
    """
    text = f"{key}|{phase}|{input_id or EMPTY}|{approved or ''}"
    return hashlib.sha256(text.encode("utf-8")).hexdigest()[:16]


def normalize_ticket_text(text: str) -> str:
    """Newlines to LF; trailing whitespace stripped from each line. No NFKC."""
    text = text.replace("\r\n", "\n").replace("\r", "\n")
    return "\n".join(line.rstrip() for line in text.split("\n"))


def ticket_hash(summary: str, description: str) -> str:
    text = normalize_ticket_text(summary) + "\n\n" + normalize_ticket_text(description)
    return hashlib.sha256(text.encode("utf-8")).hexdigest()


def files_hash(files: list[tuple[str, str, bytes]]) -> str:
    """sha256 over `path<TAB>mode<TAB>content-sha256<LF>`, sorted by path bytes.

    `files` holds (path, mode, content); mode as Git writes it, e.g. 100644.
    """
    rows = []
    for path, mode, content in files:
        if "\t" in path or "\n" in path:
            raise ValueError(f"path {path!r} holds a tab or newline")
        if not re.fullmatch(r"100644|100755", mode):
            raise ValueError(f"mode {mode!r} is not a regular file mode")
        rows.append((path.encode("utf-8"), f"{path}\t{mode}\t{hashlib.sha256(content).hexdigest()}\n"))
    paths = [r[0] for r in rows]
    if len(set(paths)) != len(paths):
        raise ValueError("a path appears twice")
    rows.sort(key=lambda r: r[0])
    return hashlib.sha256("".join(r[1] for r in rows).encode("utf-8")).hexdigest()
