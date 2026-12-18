# S3: Who May Move a Ticket on GitHub

- **Status:** planned
- **Open questions:** OQ 36 (GitHub Issues gates and teams), OQ 63 (identities and the pusher)
- **Blocks:** GitHub tracker adapter (build step 2), guard rows for gate moves (step 3)
- **ADRs to update:** ADR-0022 (gates are label moves), ADR-0010 (guard re-verifies), ADR-0012 (scoped tokens)

## Question

On GitHub Issues, a gate move is a label change. Who can add a label? How does the guard learn who did it, and check that person against `gates.*_approvers`? Which token can list a team's members?

## Why It Matters

- The guard is the only control on Gates 1 to 4 in GitHub Issues. If it trusts the wrong actor, anyone with triage access can approve.
- `group:` approvers need team membership. `users:` approvers need only the actor's login or ID.
- The pusher of a commit matters for "any other push voids the approval" (7.3). Git author data is not trusted (8.2).

## Setup

- A test org with one test repo. Never a project org.
- Three test accounts: `approver` (in team `factory-approvers`), `triager` (triage role, not in the team), `outsider` (read only).
- Factory labels created: `factory:intent`, `factory:spec`, `factory:spec-review`, `factory:plan`, `factory:stopped`.
- Two tokens: the workflow's `GITHUB_TOKEN`, and a GitHub App installation token with `issues: read` and `members: read`.

## Steps

1. **Label rights.** As `outsider`, try to add a label. As `triager`, add one. Record which roles can.
2. **Actor in the event.** Add a label as `approver`. In a workflow on `issues: labeled`, log `github.event.sender.login`, `sender.id` and `label.name`. Record the fields.
3. **Actor from the API.** Read the issue's timeline events. Find the `labeled` event and its `actor`. Check it matches step 2. The guard re-reads (it does not trust the event payload), so this call is what the guard will use.
4. **Team membership.** With each token, check if `approver` is in `factory-approvers`. Record which token scope works. Then check `triager`.
5. **Bot labels.** Add a label from the workflow with `GITHUB_TOKEN`. Record the actor (`github-actions[bot]`). Check that the timeline shows it as a bot.
6. **Edited and deleted.** Remove and re-add a label. Record how the timeline shows each event, and whether the order is stable.
7. **Pusher.** Push a commit to `factory/ABC-1` as `triager`. Find an API call that names the pusher, not the Git author. Candidates: the push event's `sender` and `pusher`, the branch's activity, or the check suite. Record which one the guard can re-read later.
8. **Identities.** Confirm that tracker IDs and host IDs are the same on GitHub Issues. If so, `identities` may be `{}` (OQ 63).

## Pass and Fail

- **Pass:** the guard can re-read the actor of each label change by API, and can check team membership with a token it is allowed to hold.
- **Partial:** `users:` works, `group:` does not (for example, the team call needs org admin). Then the slice supports `users:` only. Design 4.4 already plans this.
- **Fail:** the actor cannot be re-read after the event. Then the guard must trust the event payload, and ADR-0010 must record the weaker control.

## What Each Result Changes

- ADR-0022 records the exact timeline call and the fields the guard uses.
- ADR-0012 records the token and scope for team lookup, or says `group:` waits.
- ADR-0010 records how the pusher is checked, or that the head-commit rule uses something else.
- The GitHub adapter fixtures (build step 2) come from the recorded API responses in this spike.

## Result

Not run yet.
