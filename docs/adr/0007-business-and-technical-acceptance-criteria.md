# ADR-0007: Business and Technical Acceptance Criteria

- **Status:** Proposed
- **Date:** 2026-12-18
- **Design source:** `docs/factory/02a-slice-lifecycle.md`, section 7.10 (Almanach repo)
- **First slice:** yes (`BAC` in spec, `AC` in plan and the trace rule). The `test.md` mapping: later.

## Context

Business people approve the spec. Developers approve the plan. Each group needs criteria in its own words. Business approvers should not read technical detail. Developers need criteria that tests can check. And every business need must reach a technical check.

## Decision

We split acceptance criteria into two kinds. **This is a house convention. It has no formal source.**

Evidence: "Not in records". Source: web search on 2026-12-18, not quote-checked. The sources found no formal split of acceptance criteria into business and technical kinds. They agree on a pattern: write criteria in business-readable behavior, in the user's words, and keep technical detail in notes or tasks. Hybrid formats are common. Developers often help write criteria.

- **Choice, spec:** a section `Business Acceptance Criteria`. Behavior in domain words. No technology. IDs `BAC-1`, `BAC-2`.
- **Choice, plan:** a section `Acceptance Criteria`. How to check: tests, interfaces, non-functional limits. IDs `AC-1`, `AC-2`. Each names the `BAC` it covers.
- **Choice, test:** `test.md` maps each `BAC` and `AC` to a test or a manual step (ADR-0008).
- **Choice, trace rule:** every `BAC` has at least one `AC`. The plan definition of done enforces it (7.9, ADR-0006).
- **Choice:** the factory adds the `BAC-n` and `AC-n` sections beside the framework's own files. This is an exception to "adopt a framework unchanged" (design 5, principle 4).

## Consequences

- Business approvers read behavior only. Developers read checks only. The trace rule links them.
- A builder must enforce the trace in the plan definition of done. The design does not say how (see `OQ 60`).
- The convention is the factory's own. A user may find it differs from their own practice. They can change the definition-of-done files (ADR-0006).
- The mapping from `BAC` and `AC` sections to each framework's files is not settled.
- Because no standard backs the split, do not cite it as a standard in docs or the UI.

## Open Questions

- `OQ 56`: how the `BAC-n` and `AC-n` sections map onto each framework's files, and which skill each framework offers per phase.
- `OQ 60`: the line grammar that the trace check needs.
