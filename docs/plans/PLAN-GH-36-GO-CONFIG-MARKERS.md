# Implementation Plan: GH-36-GO-CONFIG-MARKERS

## Business Summary
The Go program learns to read and check project settings, and to handle the factory's markers and data files. Tests written first hold it to the old program's answers. Projects change nothing.

## Technical Summary
Tests first, on Python: outside-in cases for `config show|validate`, plus shared JSON cases run through a test-only probe (Python script, Go main). Then port strict JSON, shipped data, validation, effective config, CLI, markers and run files into `internal/`. Main risk: silent differences between Python and Go in regex, JSON, string handling and key order. A regex subset check and a side-by-side fuzz run cover it.

## Test Command
`python3 -I -m unittest discover -s tests -t .` and `go test ./...`

## Decisions
- **Regex subset** (both cores, settings regexes incl. `key_pattern`). Allowed: literals, `.` `^` `$` `|`, `(` `(?:`, `*` `+` `?` `{n}` `{n,}` `{n,m}` (lazy too), classes, escaped ASCII punctuation, `\n \r \t \f \v \xHH`. Rejected: `\d \w \s \b` and uppercase forms, `\A \Z`, back-references, lookaround, named groups, inline flags, atomic and possessive forms, `{,n}`, bare `{`, `[[:`, `[` `&&` `--` `~~` `||` inside classes, repeat counts whose nested product exceeds 1000. No live project uses the factory yet, so no config breaks.
- **One exception:** the shipped `^openspec/changes/(?!archive/)` prefix stays. Go checks it in code (prefix, not `archive/`, then the rest). `--effective` output and copied configs stay unchanged. Lookahead anywhere else is rejected.
- **Go matching:** search form turns `$` into `(?:\n?\z)`; full-match form does not. Case-insensitive path match maps `İ` and `ı` to `i`, as Python does.
- **Own JSON reader in Go.** `encoding/json` loses key order, hides duplicate keys and replaces bad surrogates.
- **Exit 7 gate comes now.** The #36 test `publish --local` needs it (the spec had it later).
- **Error text:** may differ where Python quotes a library error or an exception type name. Exit code and problem path may not.

## Tasks
### 1. Tests First (Python)
**Agent:** direct
**Model:** n/a

- [ ] `tests/blackbox/test_config_rules.py`: table of bad and good configs per section, with exact expected `path: message` lines and exit codes; DoD file cases.
- [ ] `tests/blackbox/test_config_show.py`: stdout for plain, `--json`, `--effective`, both; key order; non-ASCII; expected files in `tests/blackbox/expected/`.
- [ ] `tests/blackbox/probe.py` and `test_formats.py`; cases in `tests/blackbox/cases/*.json`: markers format and extract, run key, ticket hash, files hash, run file validators, path match. `FACTORY_PROBE=<path>` picks the Go probe.
- [ ] Extend `test_usage.py`: exit 7, option prefixes (`--eff`), `--repo=x`.
- [ ] Regex rejection cases; they fail until task 2.

### 2. Python Regex Subset
**Agent:** direct
**Model:** n/a

- [ ] `factory/regexsubset.py`, used by `_regex` and `key_pattern` in `factory/config.py`; unit tests. Shipped and fixture patterns pass.

### 3. Go Port
**Agent:** direct
**Model:** n/a

- [ ] `internal/strictjson`: ordered values, int vs float text, depth 64, BOM, NaN, surrogates; writer matching `json.dumps` (indent, `ensure_ascii` both ways, float repr).
- [ ] `internal/pycompat`: `shlex.split`, format-field parser, casefold (`x/text/cases`), `splitlines`, `strip`, Python whitespace, `repr`, percent quoting.
- [ ] `internal/shipped` (byte-equal data; a test compares it with `factory/shipped.py`), `approvers`, `dod`, `envrules`, `paths` (NFKC), `pattern` (subset and compile).
- [ ] `internal/config`: validate, effective, flatten, init problems.
- [ ] `cmd/factory`: parser with Python's `argparse` behavior that matters (usage to stderr, exit 1, `-h` exit 0, option prefixes), `config show|validate`, exit 7 for unbuilt commands.
- [ ] `internal/markers`, `internal/runfiles`, `cmd/factory-probe`.
- [ ] `go.mod`: add `golang.org/x/text`, `go.sum`.

### 4. Unit Tests in Go
**Agent:** direct
**Model:** n/a

- [ ] Carry over `test_config.py`, `test_markers.py` and the run file and DoD parts of `test_runfiles_env_dod.py`.

### 5. Parity, CI, Documents
**Agent:** direct
**Model:** n/a

- [ ] `tests/blackbox/test_parity.py`: seeded mutations of the fixture config (a few hundred) and of markers; compare Python and Go. Skips without `FACTORY_UNDER_TEST`.
- [ ] `.github/workflows/test.yml`: run `test_version`, `test_config*`, `test_usage`, `test_formats`, `test_parity` against Go; build the probe only for tests.
- [ ] `README.md` layout and commands; `docs/notes/go-port-choices.md`: decisions above and Unicode versions of Python and `x/text`.

### 6. Verification
**Agent:** direct
**Model:** n/a

- [ ] Both test commands, `gofmt`, `go vet`, four cross-builds.
- [ ] All #36 outside-in tests green on Python and Go.
- [ ] Break one expected value per new module once; it must fail.

## Tests
### Outside-In Tests
- [ ] Exit 0, 1, 4, 7; every settings section; both output forms.

### Unit Tests
- [ ] Each `pycompat` function against expected values taken from Python.

### Edge Cases
- [ ] Duplicate key, lone surrogate, `1.0` for `1`, huge integer, 64 levels, BOM, non-object root.
- [ ] Full-width and dotless-i path names; trailing newline with `$`.
- [ ] Wrong types that crash a Python check still exit 4 in Go.
