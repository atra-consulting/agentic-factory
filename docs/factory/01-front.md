# Front: Goal, Scope, Requirements, Principles

Part of the atra Agentic Factory design. Start at the [index](00-index.md).

Read this first. It holds the goal, the scope and the deviations from the brief. The design is in [02a-slice-lifecycle.md](02a-slice-lifecycle.md) and [02b-slice-runtime.md](02b-slice-runtime.md).

## 1. Goal

A reusable, project-neutral factory. It first sets up and assesses the project. Then it takes a ticket and interviews people. It takes the ticket through six phases: intent, spec, plan, build, test (optional) and pull request. A spec-driven development (SDD) framework writes the artifacts. A coding agent writes the code. People sign off at five gates: start (Gate 1), intent (2), spec (3), plan (4) and code (5). The factory never merges.

**What this document is.** A design, not a tested system. Only `[S-xxxx]` statements are checked against records; Choices are designed here, and Internal items come from prior art. No slice of this design has run end to end. **Choice:** build and verify one vertical slice first: GitHub Issues × GitHub × Claude Code × OpenSpec. It is the only tracker-host pair where every trigger event has a record, including dispatch by `GITHUB_TOKEN` [S-7492]. The core set stays as the brief sets it.

**Choice: the slice is done when** `init` completes on the slice repo, all mode-A attack tests pass, manual tests 1 and 21 pass (test 24 passes once local mode is built, 4.4), install time is measured, one ticket runs end to end through all five gates, `doctor` passes, and cost per run is recorded.

**The slice is not go-live.** Go-live gates: all attack tests, including manual tests 2, 5, 17, 20, 22, 24 and 27, a passing `doctor` on the production setup, and the go-live items in 13.1.

Implementer specifications: step hand-off [6.7](02a-slice-lifecycle.md#67-step-hand-off-and-trust), transitions [7.6](03-reference.md#76-transition-table), config schema [8.6](03-reference.md#86-project-config), markers and run keys [8.8](03-reference.md#88-marker-grammar-and-run-keys), file schemas [8.9](03-reference.md#89-file-schemas), CLI [11.4](03-reference.md#114-cli), release [12.12](02b-slice-runtime.md#1212-supply-chain-and-release), tests [12.13](03-reference.md#1213-tests-before-go-live).

## 2. Scope

- **Major feature: project setup and assessment (`factory init`).** It asks for the configuration and assesses how well the project suits agentic development ([13.5](02b-slice-runtime.md#135-init-setup-and-configuration), [13.6](02b-slice-runtime.md#136-project-assessment)). The factory refuses to run until `init` has completed ([13.8](02b-slice-runtime.md#138-no-run-before-init-completes)).
- Five gates: start, intent, spec, plan and code. Six phases, each with a deliverable (7.1). An optional refine step runs before Gate 1. It only comments.

| Phase | Deliverable | Approval |
|---|---|---|
| Intent | `intent.md`: the goal and why, in one sentence | Gate 2. Automatic when the ticket's intent is complete (7.7). |
| Spec | `spec.md`: business acceptance criteria | Gate 3, business people |
| Plan | `plan.md`: how to build it, with acceptance criteria | Gate 4, developers |
| Build | The code | None. Checks only. |
| Test | `test.md`. Optional phase. | None. Reviewed in the pull request. |
| PR | The pull request | Gate 5, code review |

- Every phase has a definition-of-done file in the repo. Users can edit it (7.9).
- `factory config` shows, changes and validates the configuration. It installs a framework that is selected but missing (13.9).
- A ticket that already holds a complete intent or spec skips that drafting step (7.8).
- Cloud runs need a ticket. The factory and people talk through it. Local runs may skip it (8.3).
- The spec is the business document. Business people approve it in the ticket. The plan is the implementation document. Developers approve it in the ticket. Code review happens in the pull request.
- Interviews in the ticket (cloud) or in the agent harness (local), with switching between them.
- A small core plus four adapter types: tracker, Git host, harness, SDD framework.
- Core set: Jira Cloud, GitHub Issues and YouTrack as trackers. GitHub, Bitbucket Cloud and GitLab as Git hosts. Claude Code, Codex and GitHub Copilot CLI as headless harnesses. Claude Desktop as a local, interactive harness (OQ 54). Spec Kit, OpenSpec and BMad as SDD frameworks. The core set is the target. The first slice uses one of each type (4.4).
- Cloud runs on the Git host's native runner. Local runs on a developer machine. A dev container or separate UID is optional, and required for people in `gate1_actors`, `intent_approvers`, `spec_approvers`, `plan_approvers` or CODEOWNERS.
- Guardrails and deterministic checks for an agent step that may be compromised.

## 3. Non-Goals

- No hosted service. No webhook receiver in the core set (see OQ 14).
- No auto-merge. No agent-made approvals.
- No new SDD framework. The factory adopts frameworks unchanged.
- No vendor recommendations beyond the design choices below.
- No Jira Data Center or GitHub Enterprise Server in the core set (OQ 37).
- No AWS AI-DLC. Pre-test (internal): its approvals counted only inside one interactive session, so it did not run unattended past a gate.

## 4. Requirements Traceability

### 4.1 Requirements R1 to R8

| ID | Requirement | Design response | Section |
|---|---|---|---|
| R1 | Encapsulates various SDD frameworks | A framework adapter is a config block plus a runner-image install. The core never imports framework code. OpenSpec has a full block. Spec Kit and BMad blocks are partly open. BMad cannot run until OQ 43 is solved. | [10](02b-slice-runtime.md#10-sdd-framework-encapsulation) |
| R2 | Runs in the cloud and locally | One core, two channels. Cloud on GitHub Actions, Bitbucket Pipelines or GitLab CI. Local CLI with an optional dev container. | [8](02a-slice-lifecycle.md#8-interviews-and-channels), [11](02b-slice-runtime.md#11-cloud-and-local-runtime) |
| R3 | Supports popular harnesses | A lowest-common-denominator harness contract. Six harnesses assessed. Claude Code and Codex have CI records. Copilot CLI is in the core set without a CI record; it ran in CI only in internal prior art. | [9](02b-slice-runtime.md#9-harness-adapters) |
| R4 | Few technical dependencies | Core: one compiled Go file, standard library only, plus `git`. Harnesses and frameworks bring their own runtimes in the runner image. Language and release: 17.1. | [17](02b-slice-runtime.md#17-dependencies) |
| R5 | Many guardrails and deterministic checks | Split reading from acting. One token per step. Secrets only from default-branch definitions. Patch-only hand-off. Check step. Forbidden flags. Default-deny egress. Guard re-verifies gates. Kill switch. Caps. Attack tests. | [12](02b-slice-runtime.md#12-security-and-guardrails) |
| R6 | Least plug-in effort | Nine setup items: five committed files, four outside the repo. Four go-live items on top. Install checklist. `doctor` setup check. `init` that asks for the setup, assesses the project, and later only tightens. | [13](02b-slice-runtime.md#13-plug-in-effort) |
| R7 | Many trackers and Git hosts | Two small adapter contracts. Core set of two trackers and three hosts. Later adapters with their evidence status. | [6](02a-slice-lifecycle.md#6-adapter-contracts) |
| R8 (added after the brief) | Project setup and assessment before first use | `factory init`: configuration questions, project assessment, tighten-only reruns. No run before it completes. | [13](02b-slice-runtime.md#13-plug-in-effort) |

**4.2 Gates, Interview Rules and Decisions From the Brief.** Moved to [03-reference.md](03-reference.md#42-gates-interview-rules-and-decisions-from-the-brief).

### 4.3 Deviations From the Brief

The requester should confirm these.

- **Spec and plan approval moved to the ticket.** The brief named a draft-PR approval with CODEOWNERS. The requester changed this on 2026-12-14. **Choice:** the approval is a ticket state move by a listed approver. The guard binds it to the files in the latest bot marker (7.3).
- **Five gates instead of three.** Intent, spec and plan get separate approvals. Intent approval is automatic when the ticket's intent is complete (7.7).
- **Six phases with deliverables.** Intent, spec, plan, build, test (optional) and pull request (7.1).
- **Definition-of-done files per phase,** copied into the repo and editable (7.9).
- **A complete intent or spec in the ticket skips drafting** (7.8). Gate 3 stays human for a copied spec. Gate 2 passes by itself for a complete intent.
- **YouTrack and Claude Desktop join the core set by name.** Neither has records. OQ 54 and OQ 55.
- **Tickets are required in the cloud and optional locally** (8.3).
- **Tags, post-merge links and ticket attachments keep artifacts alive** (7.11).
- **A `config` command** shows, changes and validates the config, and installs a missing framework (13.9).
- **A status move names no version.** A PR approval would. See 7.3 and OQ 1.
- **Local Q&A mirrors only after the person confirms it, each time** (8.4).
- **People in `gate1_actors`, `intent_approvers`, `spec_approvers`, `plan_approvers` or CODEOWNERS run local sessions only in a dev container or under a separate UID** (8.3).
- **A local spec or plan needs a CI promote run before its gate** (8.4).
- **No local build promotion.** A local build phase works only as a patch the person pushes (8.3).
- **Four eyes by default.** The plan approver differs from the spec approver and the Gate 1 actor (7.5).
- **Ticket edits after Gate 1 stop the run.** A hash locks summary and description (7.2).
- **Readiness check at Gate 1** (7.2). **`reporters`** limits which tickets may start refine or intent (12.5).
- **`comment_authors` decides whose comments count.** The guard ignores other commenters (8.2).
- **A GitHub App is mandatory on GitHub** (6.3).
- **Default-deny egress behind a key-injecting proxy is a go-live requirement** (12.5). Hosted runners may not provide it, and where the proxy runs is open (OQ 25). A self-hosted runner is still the Git host's runner product, so it fits "native runner, no hosted service". It is not the default.
- **Four go-live items beyond the brief** (13.1).
- **Tracker-host pairs:** the design covers Jira Cloud with all three hosts, and GitHub Issues with GitHub. GitHub Issues with Bitbucket or GitLab is not addressed. Jira paths are evidence-limited (OQ 8).
- **Bitbucket and GitLab are core in name only** until attack test 21b passes.
- **One vertical slice first** (Section 1).
- **The project assessment reports findings, not a suitability score** (13.6). No named study in records supports one.
- **Out of scope:** Jira Data Center, GitHub Enterprise Server and AWS AI-DLC (3).

### 4.4 First Slice: Cut and Build Order

**Choice.** The first slice is cloud only. It runs on GitHub Issues, GitHub, Claude Code and OpenSpec. This cut is a proposal. The design below stays complete. Items marked "later" are designed, not built first.

- **In the first slice:** Gates 1 to 5. Phases intent (a complete intent in the ticket is copied), spec, plan and build. `init`, `doctor`, `config show` and `config validate`. Fixed `[auto]` definition-of-done lines. Approvers as `users:` lists.
- **Later:** local mode and promotion (8.3, 8.4). Refine. `--no-ticket`. `config set` and the framework installer. `[review]` definition-of-done lines. Drafted intent. Copying a complete spec. The test phase. Tags, post-merge links and attachments (7.11). `group:` approvers. `four_eyes: false`. Revise-build from a PR comment. Crash recovery by `attempt`. `debug.trace`.

**Build order.**

1. Config schema, markers, file schemas, CLI skeleton and exit codes (03-reference.md: 8.6, 8.8, 8.9, 11.4).
2. GitHub tracker and host adapters, with recorded fixtures.
3. The guard as a pure function, tested against every row of 7.6.
4. `fetch`.
5. Harness adapter and the OpenSpec block.
6. `check` (12.8).
7. `publish`, with apply and PR.
8. The test job and the failure job.
9. The workflow and its environments.
10. `init` and `doctor`. `init` must complete before any run (13.8). Until it exists, write the `init` block by hand.

**Spikes before step 5.** These answer open questions that block the slice: the OpenSpec prompt per phase (OQ 2); whether `--bare` loads framework commands (9.1); who may move a ticket on GitHub (OQ 36); egress and the runner type (OQ 25, OQ 64).

The Gate 2 model check (7.7) is in the first slice. It is one fixed read-only call, not a `[review]` line. Copying a complete spec (7.8) is later.

**Gaps to close before building.** OQ 59 to OQ 66.

## 5. Principles

Reused from Blueprint v1 (internal), adapted to five gates.

1. **Assume the agent step is compromised.** Ticket text and comments can carry prompt injections. The design must hold anyway.
2. **The agent step holds only the model token.** Other steps read the tracker, push, comment and open PRs. They treat the agent's output as data.
3. **The factory judges success itself.** A harness exit code is not a verdict. Pre-test (internal): Copilot CLI 1.0.112 exited 0 after denied tools and after a framework reported `blocked`.
4. **Adopt a framework unchanged, and bind it thinly.** The factory decides which command runs in which phase, and where files may go. Exception: the factory adds `intent.md`, `test.md` and the `BAC-n` and `AC-n` sections beside the framework's own files (7.10, OQ 56).
5. **The factory never merges.** People merge.
6. **Fail closed.** A missing file, an unknown field, a failed check or an unreadable state stops the run. A refusal posts a `stop` marker and pushes nothing. A run that dies without a result leaves a `start` marker that expires (8.8).
7. **The next phase never executes what the previous phase wrote,** unless a person approved it at a gate. Factory code runs from a pinned release, never from the working tree. Internal: factory-base ran its scripts from an image pinned by digest. The workshop template ran from the working tree and named that a risk.
8. **Triggers are hints. The guard decides.** A trigger passes a ticket key and two optional hints (6.6). The guard re-reads the tracker and the host, including who made each change, before anything runs. **Choice.**
9. **The ticket is the conversation record. The repo is the plan record.** Where they disagree on plan content, the approved commit wins. **Choice.**
10. **Everything can be stopped and undone.** A kill switch, revocable tokens, and PRs that can be closed.
