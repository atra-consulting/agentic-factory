# Code Review: gh-38-go-guard-fetch

Base: `batch/gh-54-to-gh-38`. One round, plus a full test run on the fixes. Reviewers: `parity-reviewer` and `security-reviewer` (opus).

## Summary
No difference on realistic GitHub input. No new weakness in the release program. Both reviewers agree: no new ADR, this is a port under ADR-0035.

## Fixed
| Severity | Finding |
|---|---|
| CRITICAL | Go skipped an environment variable with an empty name (failed open) |
| CRITICAL | Go lower-cased U+0130 to `i`, so a look-alike login could match CODEOWNERS |
| CRITICAL | Times at or before 1970 gave another run key |
| WARNING | A `FACTORY_FRAMEWORK` value that is not UTF-8 was written with replacement characters |
| WARNING | An empty `PATH` fell back to `/bin:/usr/bin` |
| WARNING | The test starters used the real network when the redirect variable was missing |
| SUGGESTION | A parity coverage check failed for some random seeds |

## Listed as Accepted Differences
Message text for bytes that are not UTF-8, tracebacks, an `authors.json` symlink loop. See `docs/notes/go-port-choices.md`.

## Remaining Issues
These are in the Python reference too. Each needs its own ticket. A fix must change both programs.

1. **Editing a `stop` comment to plain text removes the stop.** `factory/guard.py`, `internal/guard/guard.go`. A person who can edit comments and labels can restart a stopped ticket without a Gate 1 reset. It goes against ADR-0040. `reverify` still refuses at publish. The fix changes a guard decision, so it needs an approved ADR.
2. **An existing `mirror.git/config` can take the Git token.** `factory/gitrepo.py`, `internal/gitrepo/gitrepo.go`. The shipped workflow is safe: it passes a fresh `--workdir`. Without `--workdir` the default is `.`, so a `mirror.git` committed to a project repo would be used.
3. A login with `_` crashes `guard` when a `group:` role is set.
4. A `guard` test without the `git` shim on `PATH` would reach GitHub.
