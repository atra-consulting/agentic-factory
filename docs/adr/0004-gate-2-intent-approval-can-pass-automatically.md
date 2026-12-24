# ADR-0004: Gate 2 Intent Approval Can Pass Automatically

- **Status:** Proposed
- **Date:** 2026-12-18
- **Design source:** `docs/factory/02a-slice-lifecycle.md`, section 7.7; `docs/factory/03-reference.md`, sections 7.6 and 12.14 (threat T22)
- **First slice:** yes (a complete intent in the ticket). Drafted intent: later.
- **Open conflict:** the code differs for a failed auto-pass, see ADR-0040 (proposed)

## Context

Many tickets already state the goal and the reason. Asking a person to approve a sentence that the same person just wrote adds little. But an automatic pass is a gate that opens without a person. It needs hard conditions, so that nothing changes between the person's move and the pass.

## Decision

We let Gate 2 pass by itself when the ticket holds a complete intent. Otherwise a person approves.

- **Complete intent** means two parts pass (7.7, 7.9):
  - Deterministic: the `Intent` section exists, is not empty, and stays within `caps.max_intent_chars`.
  - Model review: one read-only call. It may return `not_ready` with questions. It can never make an intent complete on its own.
- The core copies the section word for word into `intent.md`. The agent writes nothing (ADR-0005).
- Publish commits the file and posts an `intent` marker with `source=ticket`. The guard posts a `gate2` marker with `auto=1` and the Gate 1 actor as approver. The ticket moves to spec.
- **All of these must hold** (7.7, 7.6):
  1. The Gate 1 actor is in `gates.intent_approvers`.
  2. The model returned an explicit `ready`. A timeout, an error or an answer that does not parse counts as not ready.
  3. No authorized `[Human]` comment follows the `gate1` marker.
  4. The description was not edited after the Gate 1 move (tracker history, or last-edit time where the tracker gives one).
  5. The ticket hash of 7.2 matches.
- If any condition fails, the ticket waits in intent review. A person in `intent_approvers` then moves it to spec. The guard checks that move with the rules of 7.5.
- **Choice:** a copied section never skips the check step or the hash (7.8). Gate 2 is the only gate that can pass without a person's move. Gates 3, 4 and 5 stay human.

## Consequences

- Safe because a person in `intent_approvers` moved the ticket in, and nothing changed after that. The check step runs on the copy (12.8).
- Four eyes does not cover intent. One person can start a ticket and pass Gate 2 (7.5).
- Threat T22 lists the risk: an edit after Gate 1, a Gate 1 actor outside `intent_approvers`, a model timeout. Attack test 46 covers one case each. It expects no `gate2` marker with `auto=1`.
- A tracker may lack an edit time. For GitHub this is not in records. A builder must use history, or fail closed.
- A builder must make timeouts fail closed. The model check never approves. It only blocks.

## Open Questions

- `OQ 59`: section parser rules (heading match, section end, "one sentence" test). Test 39 depends on them.
- `OQ 45`: how Jira ADF maps to plain text for heading match and `tickethash`.
- `OQ 50`: the default `.factory/dod/intent.md` text is not written yet.
- No `OQ` number: who posts the `gate2` marker, and when. 6.1 and 7.6 say the guard posts it, but publish makes the move after the guard step.
