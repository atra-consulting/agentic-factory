# ADR-0054: The Factory Workflows Must Match the Shipped Templates

- **Status:** Accepted
- **Date:** 2026-12-28
- **Design source:** `docs/factory/02b-slice-runtime.md`, sections 12.11 and 13.3
- **Changed by:** [ADR-0060](0060-the-factory-pins-the-proxy-image.md): `doctor` also compares the image workflow.
- **First slice:** yes
- **Approved by:** Karsten Silz, 2026-12-28

## Context

`doctor` lints the two factory workflows as text, because neither standard library has a YAML parser. Many YAML forms pass the lint: a comment after `jobs:`, `run :`, anchors, a form feed, `permissions: write-all`, a local action, `${{ Secrets.X }}` and any secret in `factory-events.yml` (GH-99). These files decide which job holds which token.

## Decision

We compare each factory workflow with the template that the running program ships.

- `doctor` fails `factory.yml`, and `factory-events.yml` whenever the commit has it, unless the file equals the template. A GitHub Issues project must have both.
- Only the placeholders differ. Each takes exactly the value that the renderer accepts. One name holds one value.
- `job_minutes` is the committed config's effective `caps.step_minutes` plus 5. Without a config that passes the schema, the row fails.
- CRLF becomes LF, then both texts split at LF only. Each line is a full match with one named group per placeholder. Nothing else is ignored: no extra space, comment or line.
- The row says `line N differs from the shipped template`, never the line's text. N is the first line that does not match or gives a name a second value. If only the line count differs, N is the shorter count plus 1.
- The text lint stays. Its failures and warnings are unchanged.

## Consequences

- No YAML form can hide a change from `doctor`.
- Nobody can edit these two files by hand. Own steps belong in own workflow files, or in the test image.
- After a factory update, a project renders the workflows again. `doctor` and the pinned release must be the same version.
- **Not covered:** the project's other workflows (12.11).
- **Not covered:** whether `core_url`, `core_sha256` and the images are the right ones. A person reviews them.
- Rejected: a stated YAML subset. It needs a line grammar in two programs, and each gap in it is a bypass.
- Rejected: a YAML library. It adds a dependency to both programs.

## Open Questions

None.
