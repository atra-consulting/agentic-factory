# Code Review: gh-74-failure-job-own-run-result

Base: `main`. One round. No fixer agents in this project.

## Summary

No bug found in the code. The findings are test gaps and one stale note. All are fixed.

## Round 1

| Severity | File | Finding | Found by | Fixed by |
|---|---|---|---|---|
| WARNING | `tests/test_failure.py` | Bot-author filter untested (`factory/failure.py`) | security-reviewer (sonnet) | direct |
| WARNING | `tests/test_failure.py` | Edited result and other run key untested | security-reviewer (sonnet) | direct |
| SUGGESTION | `tests/test_failure.py` | Broken marker untested | security-reviewer (sonnet) | direct |
| SUGGESTION | `docs/notes/step-3-to-6-choices.md` | #73 and #74 state the old rule | security-reviewer (sonnet) | direct |
| SUGGESTION | `tests/blackbox/test_guard.py` | No shared case for attempt 2 or unset run variables | parity-reviewer (sonnet) | direct (attempt 2 only) |

Parity: no difference between the Python and Go programs.

## Remaining Issues

- SUGGESTION: no shared test for unset `GITHUB_RUN_ID` and `GITHUB_RUN_ATTEMPT`. Both programs agree today.
- SUGGESTION: no test for a result between two own starts. One guard run posts one `start`.

## Next Steps

- Port the failure job with this rule (#40).
