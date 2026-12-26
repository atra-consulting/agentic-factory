# Implementation Plan: GH-82

ADR-0046 is the specification.

**Agent:** direct · **Model:** n/a

1. `factory/intake.py`, `internal/intake`: remove the three exact image forms, then refuse any `![` and any HTML. Stop using `REMOTE_IMAGE` for the copy.
2. Change the `intent_bad_content` text in both.
3. Tests: each form, near misses, the bypass forms from the issue.
4. Set ADR-0046 to `Accepted`.
