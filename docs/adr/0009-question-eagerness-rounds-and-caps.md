# ADR-0009: Question Eagerness, Rounds and Caps

- **Status:** Proposed
- **Date:** 2026-12-18
- **Design source:** `docs/factory/02a-slice-lifecycle.md`, sections 8.1, 8.2 and 8.5; `docs/factory/03-reference.md`, section 8.6 (Almanach repo)
- **First slice:** yes for spec, plan and build in the ticket. Refine, drafted intent and local Q&A: later.

## Context

An agent that asks too much stalls the ticket. One that asks nothing guesses. The brief asked for a four-level scale per phase, including "none". Cost and ticket noise need hard caps, because the model decides what is unclear. Questions must also reach the right people.

## Decision

We set eagerness per phase in the project config. The level is a prompt instruction. The core enforces the caps.

| Level | Behavior |
|---|---|
| `never` | Ask nothing. Assume. Post assumptions as `[AI]`. |
| `blockers` | Ask only what stops the work. Each question needs a `blocks` reason. Capped at `max_questions`. |
| `unclear` | Ask anything ambiguous. Capped at `max_questions`. |
| `interview` | One topic group per round. Capped at `max_rounds`. Groups come from `topics`, or the built-in list in the readiness file. |

- **Choice, defaults:** eagerness `never`, `max_rounds` 2, `max_questions` 5, `topics` empty (8.6). Cap values are choices, not measured.
- **Choice, rounds:** a round is one bot `questions` comment plus the authorized `[Human]` answers after it, up to the next bot marker.
- **Choice:** the next round asks unanswered IDs once more. Still unanswered, they become assumptions, and publish posts them.
- **Choice:** questions under `never`, or beyond `max_questions`, become assumptions with their suggested answers. The comment notes the conversion.
- **Choice:** after `max_rounds` the run continues with assumptions. A spec or plan run still writes its files. Its one comment lists the open items.
- **Choice, IDs:** `R<round>Q<n>` for questions and `R<round>A<n>` for assumptions, unique per ticket and phase. People answer by ID. "ok" confirms an assumption (8.1).
- **Choice, who answers:** intent questions go to `gates.intent_approvers`. Spec questions go to `spec_approvers`. Plan and build questions go to `plan_approvers`. The test phase asks none. The bot comment names them (8.1).
- **Choice:** `comment_authors` decides whose answers count. A comment by anyone else, or without the `[Human]` prefix, is ignored (8.2).
- A revise-build run asks no questions. It turns them into assumptions (7.6).

## Consequences

- Under `never`, an ambiguous ticket still gets a spec and a plan. Gates 3 and 4 catch wrong assumptions. Pre-test (internal): two runs on the same ticket made different assumptions.
- What counts as a blocker is the model's judgment. Only the caps are deterministic.
- A builder must parse IDs and markers, count rounds from markers, and convert extra questions without a model call.

## Open Questions

None with an `OQ` number. The design does not say whether `max_questions` counts per round or per phase, or how it applies to `interview`. Related: `OQ 32` (what starts a refine run in the cloud) and `OQ 13` (interactive start per harness).
