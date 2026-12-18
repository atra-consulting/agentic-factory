# ADR-0002: People Approve, the Factory Never Merges

- **Status:** Proposed
- **Date:** 2026-12-18
- **Design source:** `docs/factory/01-front.md`, sections 1 and 5; `docs/factory/02a-slice-lifecycle.md`, sections 7.1 to 7.4; `docs/factory/02b-slice-runtime.md`, section 12.11 (Almanach repo)
- **First slice:** yes

## Context

The agent step may be compromised. Ticket text can carry prompt injections. Plausible but wrong code reaches review. So a person must decide at every step that matters, and the factory must not be able to merge by itself. The brief asked for three gates. The requester changed this on 2026-12-14 (design 4.3).

## Decision

We use five gates. People make the gate moves. The factory never merges. No auto-merge. No agent-made approvals.

| Gate | Passes | Who approves | Where |
|---|---|---|---|
| 1 Start | Ticket moves into the intent state | `gate1_actors` (not the bot) | Ticket |
| 2 Intent | Ticket moves from intent review to spec | `gates.intent_approvers` (default: `gate1_actors`). Can pass by itself (ADR-0004). | Ticket |
| 3 Spec | Ticket moves from spec review to plan | `gates.spec_approvers` (business) | Ticket |
| 4 Plan | Ticket moves from plan review to build | `gates.plan_approvers` (developers) | Ticket |
| 5 Code | Review, required checks, human merge | Reviewers and code owners | Pull request |

- **Choice:** the guard never makes a gate move. Publish makes one move only: the Gate 2 auto-pass (7.7). The guard posts a `gate2`, `gate3` or `gate4` marker after it checks the move.
- **Choice:** the approval comes from tracker history, never from the trigger. "Approve" in a comment passes nothing (8.1).
- **Choice:** a status move names no version. It approves the files of the latest unedited bot marker for that phase. The branch head must equal that marker's commit (7.3).
- **Choice:** `gates.four_eyes` is `true` by default. The plan approver differs from the spec approver and the Gate 1 actor (7.5).
- **Choice:** CODEOWNERS plays no part in Gates 3 and 4. It guards code review at Gate 5 (7.3, 7.4).
- **Choice:** only publish sets the factory status check, after check and test pass. On GitHub, pin it to the factory's App [S-7519]. Project checks must run on `factory/*` and are never skipped, because skipped required checks count as passing [S-7519] (12.11).
- **Choice:** the factory never pushes the default branch. It never sets `done` (7.6).
- Code-owner review for code paths is required in branch protection [S-7505, S-7519].

## Consequences

- Gate 5 is the last control. Reviewer load grows with run volume. `caps.max_patch_bytes` keeps diffs reviewable.
- Branch protection does not bind admins by default [S-7519]. Gate 1 protects against the agent, not against admins.
- A builder must test every row of the transition table (7.6) and keep the guard free of any merge call.
- Merge enforcement on Bitbucket and GitLab is not in records. Those hosts are core in name only until attack test 21b passes.
- The factory does not offer auto-merge, even for small changes.

## Open Questions

- `OQ 1`: should the approver confirm a commit, for example `approve <hash>`? A person with an old page can approve a newer file.
- `OQ 3`: required approvals and merge checks on Bitbucket and GitLab are not in records.
- `OQ 30`: should setup require that branch protection includes admins?
- `OQ 36`: who may add GitHub labels, and how does the guard check the actor's permission and list team members?
- `OQ 51`: no way back from plan to spec. Today a developer must stop the ticket and start again.
