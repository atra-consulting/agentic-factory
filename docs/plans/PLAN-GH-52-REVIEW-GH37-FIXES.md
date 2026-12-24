# Implementation Plan: GH-52-REVIEW-GH37-FIXES

## Business Summary
The connection code once leaked an access token to a look-alike web address. The fix was never checked by a second, independent reviewer. This work does that check, fixes what it finds, and writes down the result.

## Technical Summary
Independent review of commits after the GH-37 review: `internal/httpclient/` and the host compare in `internal/adapters/githubhost.go`. Adversarial probing of host allowlist, redirects and `Link: rel="next"`, against Go and the Python reference. Every finding gets a failing test first, then a fix. Main risk: a fix that changes behavior or trust rules needs an ADR (ADR-0036); then it blocks instead of being built.

## Test Command
`scripts/check.sh`

## Tasks
### 1. Independent Security Review
**Agent:** security-reviewer
**Model:** opus — token and host trust rules

- [ ] Review the seven GH-37 fixes (`docs/reviews/REVIEW-gh-37-go-connections.md`) as merged on `main`.
- [ ] Probe look-alike hosts on base URL, redirects and next links: non-ASCII, percent-encoding, trailing dot, userinfo, ports, backslash, control bytes, IPv6 brackets, mixed case, scheme case.
- [ ] Probe that what `checkURL` parses is what the real transport connects to.

### 2. Parity Review
**Agent:** parity-reviewer
**Model:** opus — subtle parser differences between `urllib` and `net/url`

- [ ] Compare the fixed paths with `factory/http.py` on the same inputs.

### 3. Fix Findings, Test First
**Agent:** direct
**Model:** n/a

- [ ] For each finding: add a failing test, see it fail, fix, see it pass.
- [ ] Shared behavior: change Python and Go alike; prefer outside-in tests in `tests/blackbox/test_connections.py`.
- [ ] Known, recorded differences (`docs/notes/go-port-choices.md`) stay, unless a reviewer shows a risk.

### 4. Record and Re-Review
**Agent:** security-reviewer
**Model:** opus — "Done when" needs a clean independent report

- [ ] Write `docs/reviews/REVIEW-gh-37-second-review.md`: inputs tried, findings, fixes, final verdict.
- [ ] Re-review the fixes until no finding is open.

### 5. Verification
**Agent:** direct
**Model:** n/a

- [ ] `scripts/check.sh` passes.

## Tests
### Unit Tests / Integration Tests / Edge Cases
- [ ] One failing-first test per finding.
- [ ] Refused look-alike inputs stay refused in both programs, and no request carries the token to another host.
