# ADR-0025: The Ticket Is the Channel in Cloud and Optional Locally

- **Status:** Proposed
- **Date:** 2026-12-18
- **Design source:** `docs/factory/02a-slice-lifecycle.md`, sections 8.1, 8.3, 8.4 (Almanach repo)
- **First slice:** yes for the cloud rule; later for local mode, mirror, promotion and `--no-ticket`

## Context

People and the factory must talk somewhere that records the talk. In the cloud, no person sits at the terminal. Locally, a developer may want to work without a ticket. Local runs hold no bot token, so they cannot post as the bot.

## Decision

We make the ticket the channel in the cloud. Locally it is optional.

- **Cloud needs a ticket.** A cloud run without a key does not start. Comments are the interview. Bot comments start with `[AI]`, people's with `[Human]`. Each bot comment ends with a marker line (8.1). The author decides who is `[AI]` (8.2).
- **Local with a ticket** gets the cloud treatment. Questions come from the ticket. `factory answer <KEY>` reads open questions. `factory publish --local` links files in the ticket.
- **Local without a ticket:** `factory <phase> --no-ticket --text <text>`. No tracker call, no marker, no gate. Gates 1 to 4 do not run. Deliverables go to `factory-local/nt-<slug>`. The person pushes and opens the PR, which says "no ticket; Gates 1 to 4 not run". Gate 5 applies. A no-ticket run cannot be promoted.
- **Mirror (local to cloud).** The core validates the Q&A summary with the 12.5 and 12.8 text rules. The person confirms, each time. Nothing posts without it. The comment posts as `[Human]`, under the person's account, with a `local-qa` marker.
- **Promote.** An unedited `local-spec` or `local-plan` marker starts a CI promote run (guard, check, publish, no agent). Publish rebuilds the bot commit from the validated diff and posts the bot marker. The author cannot approve it (7.5).
- **No local build promotion.** A local build or test makes a patch. The person pushes it as a normal PR.

## Consequences

- Every cloud conversation has a record. Comments stay data: "approve" in a comment never passes a gate.
- Local work without a ticket skips four gates. The person's review stands in.
- The mirror adds a confirmation step to every local session.
- Builders must define the `local-*` markers, the promote path and the pusher check (8.4).

## Open Questions

- OQ 11: tracker token type, scopes and storage for local runs.
- OQ 12: is a confirmation enough for an agent-written Q&A summary posted as human?
- OQ 13: interactive start per harness.
- OQ 63: which call names the pusher of a commit on GitHub.
- OQ 32: what starts a refine run in the cloud.
