# ADR-0017: Ban Hidden and Rendered Content in Copied and Deliverable Files

- **Status:** Proposed
- **Date:** 2026-12-18
- **Design source:** `docs/factory/02a-slice-lifecycle.md`, section 7.8; `docs/factory/02b-slice-runtime.md`, sections 12.5 and 12.8; `docs/factory/03-reference.md`, section 12.14, T28 (Almanach repo)
- **First slice:** yes

## Context

Intent, spec, plan and test files go to people for approval. A host renders them. A remote image or raw HTML in such a file can leak code when it renders (threat T28). A comment is also a channel to people and a possible exfiltration path (12.5). The design gives no further reason for the invisible-character rule beyond these threats.

## Decision

We ban content that renders or hides in every deliverable file, in copied ticket text and in posted text.

- Deliverable files (intent, spec, plan, test): no remote images, raw HTML, HTML comments, link reference definitions or links to other hosts. A hit rejects the patch. Approvers get plain-view links.
- Copied ticket sections (7.8): the core copies a section word for word. It needs exactly one matching heading outside code blocks and HTML. No raw HTML, HTML comments, link reference definitions or remote images. Otherwise the copy is refused and the ticket gets a comment.
- A copied section never skips the check step, the hash or the human gate.
- Invisible, bidi and control characters are rejected in the patch and in posted text.
- Posted text (12.5): rejects links, code fences, HTML comments, hidden link definitions and invisible characters. It also fails on a run of 40 or more non-whitespace characters that occur in `base.tar` and not in the ticket.
- Marker forgery: no line in agent-written text starts with `FACTORY v` or `[AI]`.
- Links in bot comments come from the core, never from the agent. The core percent-encodes the path and escapes the link text (7.3).
- The heading match runs on the text the tracker adapter returns. If an adapter loses heading marks, the section never matches and the ticket counts as incomplete.
- Attack tests 39 and 45 cover these rules.

## Consequences

- Plans cannot hold images or HTML. Authors lose some formatting.
- A host that renders other markup is residual risk (T28).
- A false hit on the copy detector rejects a legitimate comment.
- Builders must scan the ticket section and the agent files with the same rules, and keep a test fixture per rule.
- Builders must treat any rendering feature of a new host as a new case.

## Open Questions

- `OQ 59`: the section parser. Heading level and case, duplicate headings, where a section ends, Markdown versus HTML, and the word-for-word copy rules.
- `OQ 45`: Jira plain text may lose heading marks.
