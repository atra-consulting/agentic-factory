# ADR-0003: Six Phases With File Deliverables

- **Status:** Proposed
- **Date:** 2026-12-18
- **Design source:** `docs/factory/02a-slice-lifecycle.md`, sections 7.1, 7.3 and 7.4 (Almanach repo)
- **First slice:** yes (test phase: later)

## Context

A ticket must become a pull request in steps that people can review one at a time. Business people read the spec. Developers read the plan. Each step needs a file that stays the same after approval. A ticket comment can be edited. A file at a commit cannot.

## Decision

We run six phases. Each has one deliverable file. An optional refine step runs before Gate 1 and only comments.

| Phase | Deliverable | Approval |
|---|---|---|
| Intent | `intent.md`: the goal and why, in one sentence | Gate 2 (ADR-0004) |
| Spec | `spec.md`: business acceptance criteria | Gate 3, business people |
| Plan | `plan.md`: how to build it, with acceptance criteria | Gate 4, developers |
| Build | The code | None. Checks only. |
| Test (optional) | `test.md` and tests | None (ADR-0008) |
| PR | One pull request with all deliverables | Gate 5 |

- **Choice:** all deliverables live on one branch, `factory/<KEY>`. Each phase adds its own commit (7.3, 7.4). No draft PR exists before the build.
- **Choice:** the ticket links to the files. The core writes the links, never the agent. Links name a commit, not a branch. The core percent-encodes the path and escapes the link text (7.3).
- **Choice:** the intent commit adds only `intent.md`. The spec commit adds only spec files. The plan commit adds only plan files, each in one change folder. The guard checks this (7.5).
- **Choice:** the build commit sits on top of the approved plan commit. The check step rejects intent, spec and plan changes, except task check-offs (7.4).
- **Choice:** a revision before approval force-pushes a new commit for that phase, with a lease. Only the bot may force-push `factory/*` (7.3).
- **Choice:** tracker state names are project config. Jira and YouTrack use statuses. GitHub Issues uses labels (7.1).
- Any state can go to `STOPPED`. Only a person leaves it (7.1, 7.6).

## Consequences

- Approvers read stable files, not edited comments. A push after approval voids the approval.
- A builder must write one commit per phase and reject any commit that adds other files.
- The branch is bot-owned. A hand edit voids the approval, as any push does.
- Per-host support for restricting force-push on `factory/*` is not in records.
- Tags and post-merge links keep these files alive after a squash merge. They are later work (7.11).

## Open Questions

- `OQ 40`: can each host let only the bot force-push `factory/*`, outside default-branch protection? Not in records.
- `OQ 56`: how do `intent.md`, `spec.md`, `plan.md` and `test.md` map onto each framework's own files?
- `OQ 4`: approvers need read access to the repo. Do business people get host accounts?
- `OQ 57`: tag rules and commit retention per host. Not in records.
