# ADR-0046: A Copied Ticket Section Holds No Image

- **Status:** Proposed
- **Date:** 2026-12-25
- **Design source:** `docs/factory/02b-slice-runtime.md`, section 12.8 (rendered content); section 7.7
- **First slice:** yes
- **Approved by:** not yet

## Context

The intent step copies a ticket section word for word into a file that people view. It refuses remote images with one pattern, `REMOTE_IMAGE`. That pattern misses some forms. Tested on the Python program: brackets in the alt text, an escaped `]`, and an entity in the URL are all copied. The checks on agent deliverables refuse these forms with further rules that the copy does not use. See issue #82.

## Decision

We refuse a section that holds `![`.

- The rule covers every Markdown image, local or remote. The reason stays `intent_bad_content`.
- The existing rules stay: raw HTML, comments, link definitions, invisible characters and marker lines.
- It applies where a ticket section is copied. The checks on deliverables and on posted text do not change.
- Both programs change.

## Consequences

- A person removes an image from the section, or puts it outside the section.
- A literal `![` in code is refused too.
- There is no URL parsing, so there is no form to miss.
- Links stay allowed in the section. A link loads nothing until a person follows it.
- Rejected: the deliverable link rules for the copy. They would also refuse plain links to other hosts, such as a link to a ticket.
- Rejected: a Markdown parser. It is a new dependency (ADR-0035).

## Open Questions

- Should the copy also refuse links to other hosts, as deliverables do? Not part of this decision.
