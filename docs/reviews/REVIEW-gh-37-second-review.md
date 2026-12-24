# Second Review of the GH-37 Review Fixes

**Date**: 2026-12-24
**Ticket**: GitHub issue #52
**Scope**: the seven fixes of `REVIEW-gh-37-go-connections.md`: `internal/httpclient/`, the host compare in `internal/adapters/githubhost.go`, and the Python reference.
**Reviewers**: independent agents (opus) that did not write the fixes. Round 1: security and parity, separately. Rounds 2 and 3: a third agent.

## Result

- The host allowlist holds. No reviewer made a request reach a host outside it, or the token reach a host other than the base host.
- Some of the seven fixes were incomplete (`Retry-After` dates, printing, the redirect row in the porting notes).
- Every finding below is fixed or recorded. One behavior waits for a person: see "Open Decision".

## Look-Alike Hosts Tried

As base URL, redirect and next link: non-ASCII (U+0130, U+0131, U+212A, fullwidth, ideographic dot, zero-width, soft hyphen, NBSP), punycode, percent-encoding in the host, trailing and doubled dots, user info, ports (other, overflow, signs, Arabic digits), backslashes, control bytes and spaces, IPv6 brackets and zones, IP forms (decimal, hex, octal, short), other schemes, scheme-relative and slash-count tricks, `#@` and `?@`, suffix and prefix domains, mixed case, several redirect hops. Round 2 added 450,000 generated locations. All stayed on an allowed host or were refused.

## Findings and Outcome

### Round 1

| Finding | Severity | Outcome |
|---------|----------|---------|
| An error message cut at 200 characters could keep most of the token (both programs) | WARNING | Fixed: redact, then cut |
| A redirect with a non-ASCII path was followed, unlike the porting notes | WARNING | Fixed |
| `Retry-After` dates differed, and depended on the machine's time zone | WARNING | Fixed: Python's parser, ported |
| Some `Link` parameter forms ended pagination early (both) | SUGGESTION | Fixed |
| A fork spelled with U+212A counted as this repository (both) | SUGGESTION | Fixed: ASCII names only |
| GraphQL error `type` that is a list or object crashed Python | WARNING | Fixed in Python; Go already ignored it |
| Invalid UTF-8, a byte order mark and a short non-gzip body gave other messages | SUGGESTION | Fixed |
| `%d`, `%t`, unexported fields and JSON could print the token | SUGGESTION | Fixed; limit below |
| Gzip names over 511 bytes, odd digits, URL and header differences | WARNING, SUGGESTION | Recorded in `docs/notes/go-port-choices.md` |

### Rounds 2 and 3

| Finding | Severity | Outcome |
|---------|----------|---------|
| JSON message differs for an open string ending after `\uXXXX` (code of GH-36) | WARNING | Recorded; CPython versions differ here themselves |
| A malformed `Link` header can still end a list early | SUGGESTION | Comment narrowed; see "Open Decision" |
| Python took quadratic time on many `<` in a `Link` header | SUGGESTION | Fixed in both |
| A `Request` in an unexported field printed the `Authorization` header | SUGGESTION | Fixed |
| The same print still shows the URL, and a codeload URL has a token | SUGGESTION | Recorded as a limit in `transport.go`; no code holds a `Request` so |
| Inexact rows in the porting notes | SUGGESTION | Fixed |
| A redirect with broken brackets gets another message, and Python retries it | SUGGESTION | Recorded |

## Tests

Each fixed behavior has a test that failed before its fix: `tests/blackbox/test_connections.py`, `tests/test_http.py`, `internal/httpclient/client_test.go`. `scripts/check.sh` passes.

Round 2 compared Go with Python on 450,000 generated inputs each for dates, `Link` headers and UTF-8 replacement: no difference. Not tested by any reviewer: Python 3.12, real TLS certificates beyond the existing test, the real GitHub API.

## Open Decision

Should a `Link` header that cannot be read completely fail the call? Today both programs read what they can. A malformed header can then cut a list without an error. No case is known where GitHub sends one. A refusal is new behavior, so it may need an ADR (ADR-0036).

## ADR Check

No ADR. The changes fix bugs inside existing rules. Host and repository checks only got stricter.
