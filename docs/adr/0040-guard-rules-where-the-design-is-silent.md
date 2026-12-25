# ADR-0040: Guard Rules Where the Design Is Silent

- **Status:** Proposed
- **Date:** 2026-12-24
- **Design source:** `docs/factory/02a-slice-lifecycle.md`, sections 7.3 to 7.7; OQ 61 and OQ 65
- **First slice:** yes
- **Changes:** adds to [ADR-0010](0010-guard-re-verifies-every-approval.md), [ADR-0011](0011-markers-and-run-keys.md) and [ADR-0022](0022-github-issues-gates-are-label-moves.md)
- **Changed by:** ADR-0041: a second source for a stop, the writes of a stop, and the edit refusal
- **Approved by:** Karsten Silz, 2026-12-24

## Context

The design leaves cases open that the guard must decide. The build notes marked the answers as provisional until a person agrees (`docs/notes/step-3-to-6-choices.md`). They are security decisions.

## Decision

We keep these rules, as the guard has them today.

- **Kill switch:** with `enabled: false`, the guard ignores the trigger (exit 10) and posts nothing.
- **Reset:** only a person in `gate1_actors` resets a ticket, by removing the stopped label. Older bot markers and label moves no longer count.
- **Stop:** every `stop` marker ends the run life of the ticket until a reset, except `test_failed`.
- **Stop reasons:** `check_failed`, `config_invalid`, `transport_error`, `test_failed`, `crash`, `actor_not_allowed`, `label_mix`, `ticket_changed`, `head_changed`, `marker_edited`, `approval_void`, `cap_reached`, `kill_switch`, `bad_transition`, `not_enabled`.
- **Gate move in progress:** two factory labels count as one gate move when the last one added is the next gate state and the other is its review state. Any other pair is `label_mix`.
- **Entry into a working state:** only the bot, or the person whose gate move the guard verified.
- **Comments and edits:** an edited comment counts at its edit time. A comment posted or edited between the document and the gate move voids the move.
- **Re-runs:** the branch head may be the approved document, or this phase's latest output on top of it.
- **State moves:** the factory removes the old label first, then adds the new one.
- **Gate 2 auto-pass:** only our bot's move counts. The guard re-checks every 7.7 condition on it.

## Consequences

- The Go guard must reproduce these rules (ticket #38).
- A stopped ticket needs a Gate 1 actor. Nobody else can restart it.
- The notes hold smaller choices that stay provisional: parser limits, adapter details, approver and definition-of-done grammar.

## Open Questions

- **Conflict with ADR-0004.** ADR-0004 says a failed auto-pass condition leaves the ticket in intent review. The code differs: on a `ready` verdict, `publish` checks only the intent section and its definition of done, then moves the ticket to spec. If another condition fails, for example the Gate 1 actor is not an intent approver, the guard stops the ticket with `approval_void`. Decide: change `publish` to match ADR-0004, or change ADR-0004.
- `OQ 61` (transition table) and `OQ 65` (Gate 2 auto-pass) stay open until a live run.
