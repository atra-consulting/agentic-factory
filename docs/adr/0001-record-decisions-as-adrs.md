# ADR-0001: Record Decisions as ADRs

- **Status:** Accepted
- **Date:** 2026-12-18
- **Design source:** none (project rule)
- **First slice:** yes
- **Changed by:** ADR-0036 (proposed): approval before bigger changes

## Context

The design is a long document in another repo. It mixes decisions, research notes, tables and open questions. Builders need the decisions, one at a time, with their reasons. They need to change one decision without editing a long file.

## Decision

Each decision is one file in `docs/adr/`, named `NNNN-short-title.md`. Numbers never change and never get reused.

- **Status:** `Proposed` (from the design, not built or tested), `Accepted` (built and checked), `Superseded by ADR-NNNN`, or `Rejected`.
- **Design source:** the section in the design that holds the decision. Facts there carry labels (`[S-xxxx]`, "Not in records"). The ADR keeps those labels.
- **Sections:** Context, Decision, Consequences, Open Questions.
- A change is a new ADR that supersedes the old one.

## Consequences

- Decisions are easy to find, review and replace.
- The design and the ADRs can drift. The design stays the source until the first slice runs. After that, ADRs win.
- Each ADR repeats a little context. That is on purpose: a reader needs no other file.

## Open Questions

None.
