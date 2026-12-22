"""Strict JSON reading. Duplicate keys, NaN and Infinity fail."""

import json
import math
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


def _finite_float(text: str) -> float:
    value = float(text)
    if not math.isfinite(value):
        raise StrictJSONError(f"number {text[:20]} is out of range")
    return value


def _check_strings(value: Any, depth: int = 0) -> None:
    """Refuse lone surrogates: they cannot be printed or written as UTF-8."""
    if depth > 64:
        raise StrictJSONError("nested deeper than 64 levels")
    if isinstance(value, str):
        try:
            value.encode("utf-8")
        except UnicodeEncodeError:
            raise StrictJSONError("holds a lone surrogate (\\ud800 to \\udfff)") from None
    elif isinstance(value, dict):
        for k, v in value.items():
            _check_strings(k, depth + 1)
            _check_strings(v, depth + 1)
    elif isinstance(value, list):
        for v in value:
            _check_strings(v, depth + 1)


def loads(text: str) -> Any:
    try:
        value = json.loads(text, object_pairs_hook=_no_duplicates, parse_constant=_no_constant,
                           parse_float=_finite_float)
    except StrictJSONError:
        raise
    except json.JSONDecodeError as exc:
        raise StrictJSONError(f"not valid JSON: {exc.msg} at line {exc.lineno}, column {exc.colno}") from None
    except (ValueError, RecursionError, MemoryError) as exc:
        raise StrictJSONError(f"not valid JSON: {type(exc).__name__}") from None
    _check_strings(value)
    return value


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
