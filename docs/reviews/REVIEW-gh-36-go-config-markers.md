# Code Review - gh-36-go-config-markers

**Date**: 2026-12-24
**Branch**: gh-36-go-config-markers
**Base**: main
**Files Reviewed**: 50
**Review Rounds**: 2

## Summary

Port of config, markers, run files and `config show` / `config validate` to Go. No critical finding. One warning, two suggestions.

This was a self-review with the built-in checklist. The project has no reviewer agents, and the reviewer wrote the code.

Checks run during the review: a command-line comparison of both programs on 24 broken or odd configs and projects, and 27 argument lines (251 runs). All differences are findings 1 and 2, or commands that Go has not ported.

## Review Rounds

### Round 1

**Issues found**: 3 | **Fixes applied**: 3 (after the review, on the user's choice)

| # | Severity | File | Issue | Found by | Fix | Fixed by |
|---|----------|------|-------|----------|-----|----------|
| 1 | WARNING | `internal/strictjson/strictjson.go:118` | Errors for broken JSON have no line and column. Python says `Extra data at line 1, column 4`; Go says `Extra data`. A user has to search the config file. | built-in review | Errors carry Python's message and position. Broken JSON added to the parity test. | built-in |
| 2 | SUGGESTION | `cmd/factory/args.go:135` | An argument such as `-5` is read as an option. Python reads it as a value. Only unported commands take such arguments: Go exits 1, Python exits 7. | built-in review | A negative number is a value, as in Python. | built-in |
| 3 | SUGGESTION | `README.md` | The Layout table does not list `factory/regexsubset.py`. | built-in review | Row added. | built-in |

### Round 2

Re-review of the fix diff only. Clean pass. No issues found.

## Remaining Issues

No remaining issues.

## Project Context Validation

- PRD: the outside-in tests pass on both programs. The one allowed library is used. `config validate` rejects regex syntax the two programs do not share.
- A project that uses a rejected regex form must now change its config. `docs/notes/go-port-choices.md` says so. The shipped patterns and fixtures pass.
- No `CLAUDE.md` in this project.

## Next Steps

- Ensure all tests pass
- Create PR when ready

---
Generated with Claude Code - bpf-review v1.10.0
