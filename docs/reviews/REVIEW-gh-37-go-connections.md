# Code Review - gh-37-go-connections

**Date**: 2026-12-24
**Branch**: gh-37-go-connections
**Base**: main
**Review Rounds**: 1

## Summary

The branch ports web requests, both trackers and the GitHub code host to Go. The review found one token leak and six smaller gaps. All are fixed and tested.

## Review Rounds

### Round 1

**Issues found**: 7 | **Fixes applied**: 7

| # | Severity | File | Issue | Found by | Fix | Fixed by |
|---|----------|------|-------|----------|-----|----------|
| 1 | CRITICAL | `internal/httpclient/client.go` | `strings.ToLower` turns U+0130 into `i`. A look-alike host passed the allowlist and got the token | commit security check, general-purpose (opus) | ASCII check before lower-casing, in `New`, redirects and next links | orchestrator |
| 2 | WARNING | `internal/httpclient/client.go` | GraphQL `errors` other than a list was ignored | general-purpose (opus) | Any true value fails | orchestrator |
| 3 | WARNING | `internal/httpclient/client.go` | Pagination stopped early on an empty next URL or non-ASCII white space | general-purpose (opus) | Check empty URLs, use Python's `\s`, read headers as Latin-1 | orchestrator |
| 4 | SUGGESTION | `internal/httpclient/client.go` | Some `Retry-After` date forms were misread | general-purpose (opus) | `httpDate` reads them | orchestrator |
| 5 | SUGGESTION | `internal/httpclient/download.go` | A gzip header with reserved bits was accepted | general-purpose (opus) | Refused | orchestrator |
| 6 | SUGGESTION | `internal/httpclient/download.go` | A failed download could delete an empty directory | general-purpose (opus) | Remove files only | orchestrator |
| 7 | SUGGESTION | `internal/httpclient/client.go` | Printing a `Client` by value showed the token | general-purpose (opus) | Value receivers | orchestrator |

## Remaining Issues

No remaining issues. Known differences to Python are listed under "Web Requests" in `docs/notes/go-port-choices.md`.

## Project Context Validation

No CLAUDE.md. Checked against `AGENTS.md` and `docs/prds/PRD-GH-37-GO-CONNECTIONS.md`. The fixes had no second independent review round.

## Next Steps

- Create and merge the PR.

---
Generated with Claude Code - bpf-review v1.10.0
