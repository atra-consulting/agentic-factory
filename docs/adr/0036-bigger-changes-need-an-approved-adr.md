# ADR-0036: Bigger Changes Need an Approved ADR First

- **Status:** Proposed
- **Date:** 2026-12-24
- **Design source:** none (project rule)
- **First slice:** yes
- **Changes:** adds to [ADR-0001](0001-record-decisions-as-adrs.md)
- **Approved by:** Karsten Silz, 2026-12-24

## Context

Several decisions reached the code without an ADR, or against one. Agents write much of the code. A person must see a big decision before it is built.

## Decision

We require an ADR for a bigger ticket. A person reviews and approves it before the implementation starts.

- **Bigger** means the ticket changes the application a lot: architecture, job boundaries, tokens or trust rules; a gate, check or guard decision; a contract (CLI, exit codes, markers, file or config schemas); a new dependency, adapter, language or outside service; or anything against or beyond an existing ADR or the design. In doubt, it is bigger.
- The author writes the ADR with status `Proposed` and `Approved by: not yet`.
- A person approves. They, or the author on their explicit word, record name and date in `Approved by`.
- An agent never approves. Silence, or approval of a plan or a ticket, is not ADR approval.
- `Accepted` still means built and checked (ADR-0001). Approval does not change the status.
- An older ADR that a new one changes gets one header line, `Changed by`. Its text stays.

## Consequences

- Bigger work waits for a person before it starts.
- ADR-0037 to ADR-0040 come after their code. They record what exists. A rejection means changing the code.
- ADR-0002 to ADR-0035 were written before this rule. They have no `Approved by` line.
- Nothing enforces the rule in CI.

## Open Questions

None.
