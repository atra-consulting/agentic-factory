# Review: GH-82, Exact Image Forms in a Copied Ticket Section

Reviewers: `security-reviewer` (opus), `parity-reviewer` (sonnet). One round. The fix after it was tested, not reviewed again.

No difference between the programs.

## Fixed

- **Critical:** a backtick in the alt text let a remote image through (``![a`](x) `](URL)``). A `$` did the same through math rendering. Alt text may now hold neither. This is stricter than the text of ADR-0046 as approved; the ADR says so.

## Left Open, Older Than This Change

- **Warning:** the heading regex backtracks badly in Python. A heading with thousands of spaces hangs the agent job until it times out.
- **Warning:** HTML with no `>` is copied when the section holds no image.
- **Warning:** a Mermaid fence can name a remote image or style. Whether a viewer loads it is not verified.
- **Suggestion:** an escaped bracket hides a link definition from the check.
