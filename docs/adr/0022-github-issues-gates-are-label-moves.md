# ADR-0022: GitHub Issues Gates Are Label Moves

- **Status:** Proposed
- **Date:** 2026-12-18
- **Design source:** `docs/factory/02a-slice-lifecycle.md`, sections 6.2, 7.2, 7.3; `docs/factory/02b-slice-runtime.md`, section 12.7 (Almanach repo)
- **First slice:** yes

## Context

Gates 1 to 4 are ticket moves. Jira and YouTrack have statuses. GitHub Issues has labels. `status_changed` exists only in public preview and may change [S-7492]. `labeled` events exist [S-7492]. The design is still open on who may add labels and how the guard checks them.

## Decision

We map factory states to labels on GitHub Issues. The guard decides whether a move counts.

- **Labels:** `tracker.states` maps each state to a label, for example `factory:spec` and `factory:stopped`. Backlog is no factory label. Done is a closed issue (8.6).
- **Gate 1:** the `factory:intent` label. The guard reads history and checks that the actor is a person, not the bot, and is in `gate1_actors` (7.2).
- **Gates 2 to 4:** one `labeled` event that adds the target label, by an approver, while the source label is the only other factory label. The guard then removes the source label. Any other mix of factory labels stops the ticket (7.3). Attack test 37 covers it.
- **Approvers:** `users:` lists in the slice. `group:` (a GitHub team) is later.
- **What an approval binds to:** the files of the latest unedited bot marker, with the branch head equal to its commit. A label names no version (OQ 1).
- **Triggers are hints:** the guard re-reads actor and state from the API. A move by anyone else stops the ticket.
- `parse_event` and `verify_delivery` stay unused. If a receiver comes later, GitHub signs with `X-Hub-Signature-256`, SHA-256 recommended [S-7490]. The factory requires a secret and takes the algorithm from config (12.7).

## Consequences

- No dependence on a preview feature.
- Labels carry no version. Residual risk: a person approves an older link after a revision (OQ 1).
- Approvers need triage access to add labels. The design takes that from general GitHub knowledge, not from records. Treat it as unchecked until the spike (OQ 36).
- Builders must run a spike on label permissions before step 5 of the build order (ADR-0020).
- Event retries and redelivery are not in records.

## Open Questions

Much is open here.

- OQ 36: who may add the labels, how the guard checks the actor's permission, and which token scope lists team members. Not in records.
- OQ 1: should an approver confirm a commit, for example `approve <hash>`?
- OQ 4: business approvers need read access to the repo.
- OQ 15: webhook retry and redelivery semantics.
- OQ 33: who may comment on and read factory tickets.
- OQ 63: how to name the pusher of a commit on GitHub.
