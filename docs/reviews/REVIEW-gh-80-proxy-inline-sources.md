# Review: GH-80, the Proxy Forwards Only Inline Sources

Reviewers: `security-reviewer` (opus), `parity-reviewer` (sonnet). One round.

No way past the new check was found. No difference in it between the programs. The change adds no crash. Nothing changed after the review.

## Left Open, Older Than This Change

- **Warning:** some inputs crash the Python handler: a list or object as a block `type`, a number as `tools`, very deep nesting, an odd `Content-Length`. The connection drops and nothing is forwarded. Go answers 400 or 403. The port notes list most of these, not the two `Content-Length` values.
- **Suggestion:** other keys of a block are forwarded unchecked, such as `url` next to `source`. ADR-0044 names this as an open question. Whether the model API ignores them is not verified.
