# ADR-0005: Intake Copies a Complete Intent and Spec

- **Status:** Proposed
- **Date:** 2026-12-18
- **Design source:** `docs/factory/02a-slice-lifecycle.md`, section 7.8; `docs/factory/03-reference.md`, section 12.13 (tests 39 and 41) and `docs/factory/02b-slice-runtime.md`, section 12.2 (Almanach repo)
- **First slice:** yes for copying a complete intent. Drafting an incomplete intent: later. The design does not say whether copying a spec is in the first slice (4.4 lists the spec phase, not spec copy).

## Context

Some tickets already hold a good intent or spec. Asking an agent to rewrite them wastes cost and can change the meaning. Ticket text is untrusted, so a copy needs strict limits on what it may hold.

## Decision

We let a ticket carry a complete intent, a complete spec, both or neither. The core copies a complete section word for word.

- **Choice:** the spec lives in a description section headed `Spec` (`intake.spec_heading`). The intent lives under `Intent` (`intake.intent_heading`).
- **Complete intent:** see ADR-0004. Gate 2 passes by itself.
- **Complete spec:** it passes the spec definition of done (ADR-0006) in the same two ways: deterministic checks and one model review. The core writes the section into the spec file that the framework block names (10.3). No agent writes it. Publish commits it, posts a `spec` marker with `source=ticket` and moves the ticket to spec review. Gate 3 stays a human move.
- **Order:** intent first. A ticket with a spec but no intent still runs the intent phase.
- **Plan:** no intake. The plan is always drafted. Gate 4 stays a human move.
- **Incomplete or missing:** the intent and spec phases use the SDD framework's own skills as far as the framework has them (10.3). The prompt passes the definition of done and the ticket as data. With no ticket text, a local run takes `--text` (8.3).
- **Choice: what a copied section may hold.** Exactly one matching heading outside code blocks and HTML. No raw HTML, no HTML comments, no link reference definitions, no remote images. Anything else: the copy is refused and the ticket gets a comment. The same ban holds for every deliverable file (12.8).
- **Choice:** a line that starts with `FACTORY v` or `[AI]`, or an invisible character, also refuses the copy (test 39).
- **Choice:** the heading match runs on the text the tracker adapter returns (6.2). If an adapter returns plain text without heading marks, no section matches and the ticket counts as incomplete.
- **Choice:** a copied section never skips the check step, the hash or the human gate.

## Consequences

- A good ticket costs no agent call for intent. The text stays exactly as the requester wrote it.
- A builder must write the section parser and the copy rules before the first run (OQ 59).
- A person who edits `Spec` after Gate 1 stops the run through the ticket hash (test 41).
- Jira is not live until the ADF to plain text rule is fixed.
- A ticket with a messy section runs the drafting path. That path costs questions and rounds (ADR-0009).

## Open Questions

- `OQ 59`: heading level and case, duplicate headings, section end, Markdown versus HTML, the "one sentence" test, word-for-word rules.
- `OQ 45`: Jira ADF to plain text. Not in records.
- `OQ 56`: which file receives a copied ticket spec, per framework.
