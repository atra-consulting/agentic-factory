# Code Review - gh-50-reviewer-agents

**Date**: 2026-12-24
**Branch**: gh-50-reviewer-agents
**Base**: main
**Files Reviewed**: 7
**Review Rounds**: 2

## Summary

Developer tooling only: two reviewer agents, `CLAUDE.md`, two README rows. No CRITICAL findings. All findings fixed. No ADR needed, both reviewers agree.

The Agent tool of this session did not know the new types. Two general agents followed the new files as their role. A fresh headless session lists `parity-reviewer` and `security-reviewer`.

## Review Rounds

### Round 1

**Issues found**: 10 | **Fixes applied**: 10

| # | Severity | File | Issue | Found by | Fix | Fixed by |
|---|----------|------|-------|----------|-----|----------|
| 1 | WARNING | `.claude/agents/`, `README.md`, `CLAUDE.md` | "Read-only" is an instruction, not a lock | security-reviewer (opus) | Stated in agents, `CLAUDE.md`, README | direct |
| 2 | WARNING | `parity-reviewer.md` | Branch code ran with the user's environment | security-reviewer (opus) | `run` wrapper for all branch code; read the diff first | direct |
| 3 | WARNING | `parity-reviewer.md` | Fake GitHub variable affects Python only | both (opus) | Said so; no networked Go commands | direct |
| 4 | WARNING | `parity-reviewer.md` | Byte comparison of probe output gives false findings | parity-reviewer (opus) | Compare probes as JSON | direct |
| 5 | WARNING | `parity-reviewer.md` | Accepted differences not listed | parity-reviewer (opus) | Points to `docs/notes/go-port-choices.md` | direct |
| 6 | WARNING | `parity-reviewer.md` | `tmp` and `run` lost between shell calls | both (opus) | Setup repeated per call | direct |
| 7 | SUGGESTION | `CLAUDE.md`, `security-reviewer.md` | Reviewer did not cover its own files | security-reviewer (opus) | Scope adds `.claude/`, `CLAUDE.md`, `AGENTS.md` | direct |
| 8 | SUGGESTION | `security-reviewer.md` | ADR check: old ADRs, self-written approval | security-reviewer (opus) | Both cases described | direct |
| 9 | SUGGESTION | `parity-reviewer.md` | Injected text not reported | security-reviewer (opus) | Added | direct |
| 10 | SUGGESTION | `parity-reviewer.md` | Malformed probe requests, unclear `not built yet` text | parity-reviewer (opus) | Clarified | direct |

### Round 2

**Issues found**: 4 | **Fixes applied**: 4

| # | Severity | File | Issue | Found by | Fix | Fixed by |
|---|----------|------|-------|----------|-----|----------|
| 1 | WARNING | `security-reviewer.md` | Clean environment made Go try a download | parity-reviewer (opus) | Uses the `run` wrapper | direct |
| 2 | SUGGESTION | `parity-reviewer.md` | `go env` could fetch a toolchain | parity-reviewer (opus) | `GOTOOLCHAIN=local` | direct |
| 3 | SUGGESTION | `security-reviewer.md` | ADR range off by one | parity-reviewer (opus) | 0001 to 0035 | direct |
| 4 | SUGGESTION | `parity-reviewer.md` | Crash rule against accepted list | parity-reviewer (opus) | Added the exception | direct |

## Remaining Issues

None in this branch.

Outside this branch:

- A review agent printed user-level permission rules that hold real-looking credentials into its local transcript. Rotate those keys.
- Parity difference on `main`: `test_parity.py` with seed 9150 and 4000 rounds fails. Op `json` with an unclosed string and a lone surrogate gives another error message in Go. Found by the security reviewer. Reproduced: 1 of 132000 inputs differs.

## Project Context Validation

`AGENTS.md`: US English, short sentences, Title Case headings, no copied text in `CLAUDE.md`. No matching PRD (task skipped it).

## Next Steps

- Rotate the exposed keys
- Look at the parity difference

---
Generated with Claude Code - bpf-review v1.10.0
