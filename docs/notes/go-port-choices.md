# Go Port Choices

What the port decided where ADR-0035 and the design are silent. Review these.

The regex rule is ADR-0038. The one library is ADR-0037.

## Config Regexes: One Syntax for Both Programs

Python's `re` and Go's RE2 read some patterns differently. `config validate` in both programs rejects what they do not share. The rule lives in `factory/regexsubset.py` and `internal/pattern`.

- Rejected: `\d`, `\w`, `\s`, `\b` (Unicode in Python, ASCII in Go), look-around, back references, named groups, inline flags, possessive and atomic forms, `{,n}`, a literal `{` without a backslash, repeats over 1000, and set operations inside `[...]`.
- `$` must be last in its pattern, group or branch. Go has to consume the final newline that Python only looks at.
- One exception: the shipped prefix `^openspec/changes/(?!archive/)`. Go checks it in code. It may not be repeated.
- In a search, Go reads `$` as `(?:\n?\z)`. A full match keeps `$`.
- A case-insensitive match maps `İ` and `ı` to `i` first, as Python does.

A project whose config uses a rejected form gets a problem from `config validate` and must rewrite the pattern. The shipped patterns and the fixtures pass.

## Test-Only Probe

No command shows markers, run files or path rules yet. `cmd/factory-probe` and `tests/blackbox/probe.py` answer the same JSON requests, so one set of cases judges both. `tests/blackbox/test_parity.py` sends generated input to both. Neither probe is released.

## Own JSON Reader

`internal/strictjson` replaces `encoding/json`. It keeps key order, rejects duplicate keys, `NaN` and lone surrogates, keeps big integers, and writes JSON as Python's `json.dumps` does.

## Errors

- Exit codes are the same. Messages are the same, except where Python quotes a library error or an exception type: a regex that does not compile, and a config too broken to check. Broken JSON gets the message and position of Python 3.13; Python 3.12 words a trailing comma differently.
- Where the Python core ends in `TypeError` or `AttributeError` on a broken shape, Go exits 4 with the same name.
- A command that Python has built and Go has not prints `not built yet in Go` and exits 1.

## Init Gate Ported Early

`publish --local` must exit 7 when `init` is not complete, and an outside-in test needs it. So the gate is ported now.

## Unicode Versions

| Program | Unicode |
|---|---|
| Python 3.12 | 15.0 |
| Python 3.13 | 15.1 |
| Go 1.27, `golang.org/x/text` v0.45.0 | 17.0 |

NFKC, case folding and "is whitespace" can differ for characters added after Python's version. This affects ticket keys, labels and paths only if they use such a new character.

## Python Core Changes

- `config validate` applies the regex rule above.
- A missing marker field is reported in name order, so the message is stable.
- `config show --effective` rejects a `forbidden_env` that is a list of pairs, like any other broken shape.
