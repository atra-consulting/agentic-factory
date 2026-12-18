"""Strict JSON reading. Duplicate keys, NaN and Infinity fail."""

import json
from typing import Any


class StrictJSONError(ValueError):
    pass


def _no_duplicates(pairs):
    out = {}
    for key, value in pairs:
        if key in out:
            raise StrictJSONError(f"duplicate key {key!r}")
        out[key] = value
    return out


def _no_constant(name):
    raise StrictJSONError(f"{name} is not allowed")


def loads(text: str) -> Any:
    try:
        return json.loads(text, object_pairs_hook=_no_duplicates, parse_constant=_no_constant)
    except json.JSONDecodeError as exc:
        raise StrictJSONError(f"not valid JSON: {exc.msg} at line {exc.lineno}, column {exc.colno}") from None


def load_file(path) -> Any:
    try:
        with open(path, "rb") as fh:
            raw = fh.read()
    except OSError as exc:
        raise StrictJSONError(f"cannot read {path}: {exc.strerror}") from None
    try:
        text = raw.decode("utf-8")
    except UnicodeDecodeError:
        raise StrictJSONError(f"{path} is not UTF-8") from None
    if text.startswith("\ufeff"):
        raise StrictJSONError(f"{path} starts with a byte order mark")
    return loads(text)


def dumps(value: Any) -> str:
    """Stable output: sorted keys are not used, so file order stays."""
    return json.dumps(value, indent=2, ensure_ascii=False) + "\n"
