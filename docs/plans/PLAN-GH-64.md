# Implementation Plan: GH-64

## Business Summary
Both programs refuse two kinds of rule that they would read differently. A person must approve this first.

## Technical Summary
Tighten the `$` scan and add a class-range check in `factory/regexsubset.py` and `internal/pattern`. **Blocked until ADR-0043 is approved.** Risk: rejecting a shipped pattern.

## Test Command
`scripts/check.sh`

## Tasks
### 1. Approval
**Agent:** a person
**Model:** n/a

- [ ] Approve or change ADR-0043. Record name and date. Add `Changed by` to the header of ADR-0038.

### 2. Rule in Both Programs
**Agent:** direct
**Model:** n/a

- [ ] `$`: after `$`, skip `)` and the rest of an enclosing group; any repeat, atom or anchor later rejects. Same reason text as today.
- [ ] Ranges: in the class scan, read each `lo-hi` (literal or escape) and reject when it holds U+0130 or U+0131. New reason text, same in both.
- [ ] If approved: the three additions under Open Questions in ADR-0043, each with a failing test first.
- [ ] Update `docs/notes/go-port-choices.md`.

### 3. Verification
**Agent:** direct
**Model:** n/a

- [ ] `scripts/check.sh`, parity and security review.

## Tests
### Unit Tests / Integration Tests / Edge Cases
- [ ] Every row of issue #64 is rejected by both programs.
- [ ] `a$|b`, `(a$)`, `(a$|b)`, `((a$))|b`, `[ıx]`, `[a-z]` and all shipped patterns stay accepted.
- [ ] `(a$|b)+`, `(a$|b)c`, `[^Ā-ſ]`, `[\x41-ʒ]`.
