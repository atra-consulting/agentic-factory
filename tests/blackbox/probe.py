"""Test-only probe: what no command shows yet (markers, run files, path rules).

Reads a JSON list of requests on stdin, writes a JSON list of answers:
`{"ok": value}` or `{"error": message}`. The Go twin is `cmd/factory-probe`.
Never part of a release.
"""

import io
import json
import shlex
import string
import sys
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parents[2]))

from factory import config, dod, jsonio, markers, paths, runfiles  # noqa: E402


def _marker(m):
    return None if m is None else {"kind": m.kind, "fields": m.fields}


def _config(q):
    """Validate and fill defaults, from the config file's text."""
    cfg = jsonio.loads(q["text"])
    report = config.validate(cfg)
    out = {"problems": [str(p) for p in report.problems], "nulls": report.nulls}
    if isinstance(cfg, dict) and not any(p.path == "(root)" for p in report.problems):
        try:
            eff, sources = config.effective(cfg)
            out["effective"] = jsonio.dumps(eff)
            out["sources"] = sources
        except (AttributeError, TypeError, ValueError):
            out["effective"] = None
    return out


OPS = {
    "marker_format": lambda q: markers.format_marker(q["kind"], q["fields"]),
    "marker_parse": lambda q: _marker(markers.parse_line(q["line"])),
    "marker_extract": lambda q: _marker(markers.extract(q["comment"])),
    "marker_like": lambda q: markers.starts_like_marker(q["line"]),
    "run_key": lambda q: markers.run_key(q["key"], q["phase"], q["input"], q["approved"]),
    "ticket_hash": lambda q: markers.ticket_hash(q["summary"], q["description"]),
    "files_hash": lambda q: markers.files_hash([(p, m, c.encode()) for p, m, c in q["files"]]),
    "validate": lambda q: (getattr(runfiles, "validate_" + q["schema"])(q["doc"])
                           if q["schema"] != "result" else
                           runfiles.validate_result(q["doc"], q.get("max_question_chars", 500),
                                                    q.get("require_blocks", False))),
    "path_match": lambda q: [paths.matches_any(p, [paths.compile_path_regex(x) for x in q["patterns"]])
                             for p in q["paths"]],
    "safe_relative": lambda q: [paths.is_safe_relative(p) for p in q["paths"]],
    "dod": lambda q: [[d.lineno, d.kind, d.check, list(d.args), d.text] for d in dod.parse(q["text"])],
    "dod_auto": lambda q: dod.evaluate_auto(dod.parse(q["dod"]), q["text"], set(q["files"])),
    "config": _config,
    "shlex": lambda q: shlex.split(q["text"]),
    "format_fields": lambda q: [[f, s, c] for _, f, s, c in string.Formatter().parse(q["text"]) if f is not None],
}


def answer(q):
    try:
        return {"ok": OPS[q["op"]](q)}
    except ValueError as exc:  # MarkerError, DodError, StrictJSONError, shlex, format
        return {"error": str(exc)}
    except Exception as exc:  # a crash is an answer too: Go must fail here as well
        return {"error": f"crash: {type(exc).__name__}"}


def main() -> int:
    requests = json.load(io.TextIOWrapper(sys.stdin.buffer, encoding="utf-8"))
    sys.stdout.write(json.dumps([answer(q) for q in requests]))
    return 0


if __name__ == "__main__":
    sys.exit(main())
