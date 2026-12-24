# ADR-0037: The Go Core Uses `golang.org/x/text`

- **Status:** Proposed
- **Date:** 2026-12-24
- **Design source:** `docs/factory/ext-compiled-core.md`, section 17.1
- **First slice:** yes
- **Changes:** [ADR-0035](0035-core-language-is-go-full-switch-now.md): "standard library only"
- **Approved by:** Karsten Silz, 2026-12-24

## Context

ADR-0035 allows the standard library only. Path checks normalize with Unicode NFKC, and Go's standard library has no NFKC (OQ 53). Config validation also needs Unicode case folding, as Python's `str.casefold` does. Ticket #36 named this library as the one allowed exception.

## Decision

We use `golang.org/x/text` in the Go core, and no other dependency.

- Only two packages: `unicode/norm` (NFKC) and `cases` (folding).
- `go.sum` pins the version. A new dependency needs a new ADR.

## Consequences

- The release build has one outside module to trust and update. The Go project maintains it.
- Python 3.12 and 3.13 use Unicode 15, the Go core uses Unicode 17. Results can differ only for newer characters.
- Rejected: a different rule for non-ASCII paths. It would change behavior that projects already see.

## Open Questions

`OQ 53`: the NFKC part closes with this ADR. The design text in 17.1 and `04-open-questions.md` needs the update after approval.
