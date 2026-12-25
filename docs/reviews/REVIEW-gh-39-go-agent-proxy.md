# Review: Go Port of the Agent Step and the Model Proxy (GH-39)

Branch `gh-39-go-agent-proxy` against `batch/gh-39-to-gh-64`. One round. Reviewers: `security-reviewer` (opus), `parity-reviewer` (opus). The fixes were not reviewed again.

## Summary

| Severity | Found | Fixed | Documented | Open |
|---|---|---|---|---|
| Critical | 2 | 2 | 0 | 0 |
| Warning | 11 | 4 | 4 | 3 |

The two reviews overlap on some points. A background security check also reported the two open items on the proxy and the intake.

## Fixed

- An empty `in/base.tar` reached the model (fail open).
- A background child of the harness could outlive the run and change the export during `git diff`.
- A framework that the config lacks passed the intent run.
- A killed harness recorded exit code -1, not the signal.
- A symlink loop inside the export was refused.
- A global PAX header with more than a comment was ignored; Python applies it. Go now refuses it.
- `OPTIONS *` got 200 from the Go HTTP server.
- `out/` was created before the caps were checked.
- Refusal text for a `type` that is a number.

## Documented

Stricter or cosmetic differences: see `docs/notes/go-port-choices.md`, section "Agent and Model Proxy".

## Remaining Issues

All three exist in Python too. Each fix changes a check, so it needs an ADR that a person approves (ADR-0036).

1. **The proxy forwards `url` and `file` sources** (`factory/proxy.py` `_blocks`, `internal/proxy/proxy.go` `blocks`). Code in the closed container can put data into a URL that the model API fetches. This goes around the egress rule in design 12.5. Fix: allow only inline sources, also inside nested content.
2. **A `.git` folder in `base.tar` can run a Git filter and empty the patch** (`factory/export.py`, `internal/export`). A GitHub archive should hold none. Fix: refuse any `.git` path part, and its file system aliases.
3. **The remote image check misses some forms**, such as nested brackets in the alt text or an entity in the URL (`REMOTE_IMAGE` in `factory/check.py`, `internal/intake`). Fix: refuse every image in a copied section.

One related defect: `forbidden_flags` reaches the adapter as harness names, not as flags. The shipped flags still apply. Both programs need a fix.

## Not Tested

Linux, the real `claude` program, the live model API.
