# Specification: Settings, Markers and File Formats in Go (GH-36)

## Business Summary

This is step 2 of 8 of moving the factory to Go. The new program learns to read and check a project's settings, and to read and write the factory's markers and data files. It must give the same answers as the old program. Projects do not change their settings.

## Technical Summary

Port `config`, `markers`, `runfiles`, `paths`, strict JSON and their shipped lists to Go, plus `config show` and `config validate`. Outside-in tests come first and pass on Python. Markers and file formats have no command yet, so a test-only helper exposes them in both languages. Config regexes are limited to what Python and Go read the same way.

## Source

- [Issue #36](https://github.com/atra-consulting/ksilz-atra-agent-factory/issues/36), part 2 of 8 of #2.
- ADR-0035 (core language is Go).
- Design sections 8.6 (settings), 8.8 (markers), 8.9 (data files), 13.9 (`config validate`), 17.1.

## Problem Statement

The Go program answers only "which version are you?". Every later part needs settings, markers and data files. A small difference here changes a hash or an exit code, and then the factory behaves differently.

## Business Requirements

1. Go has both settings commands: show and check.
2. Same input gives the same result in both programs: same exit code, same reported problem places, same markers, same fingerprints (hashes).
3. Projects need no change to their settings.
4. Search patterns in the settings that the two languages read differently are rejected, by both programs, with a clear reason.
5. File names with unusual characters are judged the same way in both programs.
6. The tests for this part exist before the port, and pass on the old program first.
7. The released program gains no test switch.

## Special Instructions

None.

## Implementation Approach

- **Tests first:** outside-in tests for the two commands, many good and bad settings files.
- **Markers and data files:** no command reads them alone today. A small test-only helper takes a request and returns the result. Python and Go each get one. It is never part of a release. Both run the same list of cases.
- **Then the port,** in this order: strict JSON, shipped lists, settings check, effective settings, the two commands, markers, data files.
- **Unit tests:** carry over the matching Python tests.
- **Python stays the reference.** It changes in one place only: it now rejects the search patterns Go cannot read the same way.

## Test Strategy

- Outside-in tests run on Python and on Go.
- Shared cases for markers, hashes and data files, with fixed expected values.
- A side-by-side run of both programs on many generated settings files.
- CI runs everything on every change.

## Non-Functional Requirements

- Go standard library only, plus `golang.org/x/text` (decided 2026-12-23).
- No network in tests.
- Releases stay reproducible.

## Success Criteria

- All outside-in tests for this part pass on both programs.
- All old tests still pass.
- The shipped example settings pass unchanged.

## Left for Later Tickets

- Commands that use markers and data files (`fetch`, `guard`, `publish`): #38 to #40.
- The "setup not finished" stop (exit 7) is wired when the first command needing it is ported.

## Technical Requirements

- "Same result" means: identical exit code, stdout of `config show` (also `--effective` and `--json`), problem paths and messages. Exception: text that quotes a language library's own error (regex, JSON, argument splitting) may differ.
- Key order in `config show` output follows the file, as in Python.
- Strict JSON as today: no duplicate keys, NaN, Infinity, out-of-range numbers, byte order mark, lone surrogates, or nesting over 64 levels. `1.0` is not the integer `1`.
- `shlex` splitting, `str.format` placeholders, `casefold`, `splitlines`, `strip` and percent-encoding need Go equivalents with the same edge cases.
- Regex subset: no lookaround, backreferences or other constructs outside RE2; also reject syntax both compile but read differently (for example `\d`, `\w`, `\s`, `\b` on non-ASCII text). The plan fixes the exact list. Shipped patterns must pass or be rewritten with the same meaning.
- NFKC through `golang.org/x/text`. Python and Go may carry different Unicode versions; record this.
- Test-only helpers live outside the released code (`tests/` for Python, a separate Go main that release builds skip).
