# Slice Spec, Part 1: Adapters, Lifecycle and Channels (6 to 8)

Part of the atra Agentic Factory design. Start at the [index](00-index.md).

Scope: GitHub Issues, GitHub, Claude Code and OpenSpec, plus what every setup shares. Other adapters sit in the `ext-` files. Where text moved to another file, a pointer marks the spot. Part 2 is [02b-slice-runtime.md](02b-slice-runtime.md).

## 6. Adapter Contracts

### 6.1 Architecture Overview

```
                 +---------------------------------------------------+
  trigger -----> |  CORE (Go, stdlib only, pinned release)           |
  (key, hints)   |                                                   |
                 |  guard -> fetch -> agent -> check -> [test] -> publish
                 |    |        |        |        |                 | |
                 +----|--------|--------|--------|-----------------|-+
                      v        v        v        v                 v
               tracker adapter |  harness adapter |        tracker + Git host
               (read token)    |  (model token)   |        adapters (write tokens)
                               |        |         |
                               |  SDD framework adapter (config + runner image)
                               v
                          Git host adapter (read)
```

- **Choice:** the core is Go, using only the standard library (17.1). The design owner switched from Python on 2026-12-22. Internal: both prior-art factories used Python 3.9+ with the standard library, and the slice's first core was Python 3.12. It stays as the reference until the Go core passes the contract tests (17.1, OQ 53).
- **Choice:** the core holds all decisions. Adapters translate. An adapter never decides whether a gate passed.
- **Choice:** each step runs in its own runner job, on a separate VM or container, with its own secret. Only named artifacts cross between jobs. Every job re-verifies the core's sha256 (12.12). Internal: factory-base used one Bitbucket deployment environment per step, and an environment allowlist that aborts on unknown variable names.

| Step | Reads | Writes | Secret | Runs in |
|---|---|---|---|---|
| guard | ticket state, history, comments; PR state and reviews; CODEOWNERS and config from the default branch | `in/guard.json`; `in/base.tar` (export of the input commit, 6.7; not in refine or intent); `start`, `gate1`, `gate2`, `gate3`, `gate4` and `stop` markers; the resume moves (intent waiting to intent, spec waiting to spec, plan waiting to plan, build waiting or `build_failed` to build), the moves back from review, unfinished moves, and moves to stopped | tracker read and write, Git read | every run |
| fetch | ticket text, comments by authorized authors | `in/ticket.json`, `in/comments.json` | tracker read | refine, intent, spec, plan, build, test (plan, build and test: only comments made after the last approval) |
| agent | `in/` (refine and intent: no code export) | `out/patch`, `out/result.json` | model token only | every run |
| check | `in/`, `out/` | `out/verdict.json`; posts nothing | none | every run |
| test | `in/base.tar` plus patch | test log | none | build, test |
| publish | `in/`, `out/`, fresh clone, tracker and host state | branch, result markers, file links, PR (build), status; moves to intent waiting, intent review, spec (the Gate 2 auto-pass), spec waiting, spec review, plan waiting, plan review, build waiting, test, code review, stopped | tracker read and write, Git read and write | every run |
| failure job | job results and guard outputs only | one `stop` marker with a fixed `reason` (8.8); move to stopped, or to `build_failed` after test exit 6 | tracker read and write | when an earlier job failed (11.4) |

- **Choice:** check and test hold no token. They work from `in/base.tar`, so they need no checkout. A host checkout step, where used, must not persist credentials (`persist-credentials: false` on GitHub; not in records).
- **Choice:** the guard's tracker write token covers all guard moves and markers above. The guard runs before any agent output exists.
- Internal: the step split follows factory-base (guard, prepare, agent, check, test, publish) and the workshop template (fetch, agent, post).

### 6.2 Tracker Adapter Contract

| Operation | Input | Output | Notes |
|---|---|---|---|
| `get_ticket(key)` | key | summary, description, labels, state, reporter | Description as plain text. |
| `list_comments(key)` | key | id, author id, created, updated, body | Updated differs from created means edited. |
| `get_history(key)` | key | state changes with actor and time | Gate checks, actor checks. |
| `add_comment(key, body)` | key, text | comment id | Guard, publish and failure job only (6.1). |
| `transition(key, from, to)` | key, source, target | ok or refused | Refuses when the current state is not `from`. Guard (resume, back from review, stopped), publish and failure job only (6.1). People make the gate moves. Publish makes the Gate 2 auto-pass move (7.7). |
| `whoami()` | token | account id | Binds the bot identity. |
| `link(key, url, title)` | key, URL | ok | Intent, spec, plan, test and PR links. A comment is the fallback. |
| `attach(key, name, bytes)` | key, file name, content | ok or `unsupported` | Optional (7.11). Publish only. GitHub Issues returns `unsupported`. |
| `parse_event(raw)` | trigger payload | key, event kind, actor id, delivery id, all as hints | Unused in the core set: triggers pass run inputs, not payloads (6.6). |
| `verify_delivery(raw, headers, secret)` | raw body | ok or refused | Unused in the core set (6.6). |

Events the core understands: `entered_factory`, `comment_created`, `state_changed`, `review_submitted`, `pr_closed`, `stopped`. The guard derives them from tracker and host history, never from the trigger. It ignores everything else.

| Contract field | GitHub Issues (core) |
| --- | --- |
| Events | `issues` with `assigned`, `labeled`, `unlabeled` [S-7492]; `status_changed` in public preview [S-7492]. `issue_comment` created, edited, deleted [S-7492]. |
| Trigger into the runner | Native Actions triggers [S-7492]. |
| Auth | `GITHUB_TOKEN` scoped by `permissions:`, or a GitHub App installation token [S-7493]. |
| Author identity | `sender` in most payloads. Deleted actors show as `ghost` [S-7490]. |
| Comment read and write | Host REST API. Endpoint not in records. |
| State transition | **Choice:** labels (`factory:spec`, `factory:stopped`), since `labeled` triggers exist and `status_changed` is in preview [S-7492]. |
| Other | Fork PRs get a read-only `GITHUB_TOKEN` and no secrets [S-7492]. |

*Jira Cloud column and YouTrack: [ext-jira-youtrack.md](ext-jira-youtrack.md#62-jira-cloud-column-tracker-adapter-contract). Later trackers: [ext-later.md](ext-later.md#62-later-trackers-tracker-adapter-contract).*

### 6.3 Git Host Adapter Contract

| Operation | Purpose |
|---|---|
| `read_file(ref, path)` | Read CODEOWNERS and factory config from the default branch. |
| `branch_head(name)` | Bind a gate to a commit. |
| `diff_raw(base, head)` | Check what a commit changes. |
| `push(branch, commit, lease)` | Publish step only. Never the default branch. |
| `open_pr(head, base, title, body)` | The build PR, ready for review. |
| `file_url(commit, path)` | Link to an intent, spec, plan or test file at one commit. The host's URL pattern is not in records. |
| `tag(name, commit)` | Keep a commit reachable after its branch is deleted (7.11). Publish only. Never moves or deletes a tag. |
| `merge_commit(pr)` | The commit a merged PR left on the default branch. For post-merge links (7.11). |
| `request_review(pr, reviewers)` | Users or teams, on the build PR. |
| `list_reviews(pr)` | Approver, state, commit the approval applies to. |
| `set_status(commit, context, state, url)` | Required check for Gate 5. |
| `user_permission(user)` | Write access of a commenter or code owner. |
| `parse_event` / `verify_delivery` | As for trackers. Unused in the core set. |

| Contract field | GitHub (core) |
| --- | --- |
| Runner trigger | `issues`, `issue_comment`, `pull_request`, `workflow_dispatch`; `gh workflow run ... -f k=v` [S-7492]. `workflow_dispatch` and `repository_dispatch` by `GITHUB_TOKEN` create runs [S-7492]. Cron [S-7518]. |
| Review events | `pull_request_review` submitted with `github.event.review.state` [S-7492]. |
| Merge enforcement | Required status checks must be successful, skipped or neutral [S-7519]. Code-owner review can be required [S-7505, S-7519]. |
| Status check | Can be pinned to a specific GitHub App, because anyone with write access can set a status [S-7519]. |
| Auth | GitHub App installation token or PAT [S-7493]. **Choice:** a GitHub App is mandatory. Status pinning needs it [S-7519], and `GITHUB_TOKEN` commits trigger no workflows [S-7518], so project checks would not run. |
| Author identity | `sender` [S-7490]. |
| Tier | Copilot cloud agent needs a paid plan [S-7483]. |

Signatures, retries and dedupe per host: [12.7](02b-slice-runtime.md#127-webhook-signature-verification-per-host). Later: Azure Repos and Azure Pipelines have no record beyond service hooks [S-7501] (OQ 19).

*Bitbucket Cloud and GitLab columns: [ext-bitbucket-gitlab.md](ext-bitbucket-gitlab.md#63-bitbucket-cloud-and-gitlab-columns-git-host-adapter-contract).*

### 6.4 Harness Adapter Contract (Summary)

Full matrix in [9](02b-slice-runtime.md#9-harness-adapters).

| Operation | Purpose |
|---|---|
| `argv(prompt_file, tools, mode)` | Build the headless command. `mode` is `read_only`, `plan` or `build`. `plan` covers spec and plan runs. A drafted-intent run uses `read_only` and a test run uses `build`. Map the factory allowlist to native syntax (9.1). |
| `env(secrets)` | Build a clean environment: model token plus fixed safe variables. |
| `check_forbidden(argv, env, config_files)` | Refuse forbidden flags, variables and permissive config. |
| `parse_events(stream)` | Return usage and final text only. Denied calls go to the log, never into a verdict. With `debug.trace`, the adapter also saves the stream (16.2). |
| `interactive_argv(context_file)` | Local channel only. |
| `version()` | Pin and warn on drift. |
| `instruction_files(tree)` | For `init`: which committed files the factory run loads, their limits and gaps (13.6). |

### 6.5 SDD Framework Adapter Contract (Summary)

Full detail in [10](02b-slice-runtime.md#10-sdd-framework-encapsulation). A framework adapter is data, not code: spec paths, required files, prompts per phase, tool allowlists, environment, and the install command for the runner image.

### 6.6 Where Delivery Verification Applies

- **Choice:** in the core set, no raw webhook reaches the core. GitHub events arrive through Actions. Jira reaches a runner through an Automation web request. The action's example payload carries the full issue [S-7121], so a key-only trigger depends on a custom body (OQ 8). So `parse_event` and `verify_delivery` stay unused in the core set. The core defines and tests them for a later receiver.
- **Choice:** the trigger carries the ticket key plus two optional inputs. `phase_hint` is checked by the guard and never trusted. `framework` is validated against config (10.2). The guard checks the key against `key_pattern` before any use. It computes the event kind from tracker and host history, never from the trigger. It reads every actor from the APIs, never from a payload. Internal: factory-base passed only the key.
- **Choice: gate moves trigger like Gate 1.** A ticket state change starts the next run. Where no automatic trigger exists, a person starts the factory pipeline for the key, with `phase_hint`. The guard verifies the gate either way.
- **Choice:** the core never takes the algorithm from the header name. `X-Hub-Signature` carries sha256 in Jira's examples [S-7487] and "right now" at Bitbucket [S-7494], but SHA-1 at GitHub [S-7490]. The adapter config names the algorithm.
- **Choice:** where a secret is optional [S-7487, S-7490], the factory requires one.

### 6.7 Step Hand-Off and Trust

- **Choice:** steps pass `in/` and `out/` as runner artifacts: Actions artifacts, Bitbucket step artifacts, GitLab job artifacts. Per-host artifact details are not in records.
- **Choice: input commit.** Each run works on one commit. Intent run: the default-branch head (the base). Spec run: the approved intent commit. Plan run: the approved spec commit. Build: the approved plan commit. Revise-build: the last build commit. `in/base.tar` exports it, and the patch is made and applied against it. The history checks of 7.5 still use the base.
- **Choice:** publish trusts only `out/patch` and `out/result.json`, and treats both as data. It re-derives everything else.
- **Choice:** publish re-runs the guard logic and compares these fields with `in/guard.json`: `ref`, `base`, `input`, `intent`, `spec`, `plan`, `framework`, `change` (from the approved marker), `tickethash`, `approver`, `phase`. Any difference stops the run. Not compared: the run key, comments newer than the guard's snapshot, and tracker state (the kill switch check still runs, 12.10). It never trusts `in/guard.json` or `out/verdict.json` alone.
- **Choice:** a new `[Human]` comment during a run does not stop it. Publish posts its result marker. The new comment starts the next run. Reason: each run works on one fixed snapshot.
- **Choice:** publish takes the base, spec and plan commit SHAs from its own guard re-run, never from a branch name. It re-checks the approval right before the push.
- **Choice:** before the push, publish checks that the ticket is still in the source state of the run.
- **Choice: patch format.** `git diff --binary --full-index` against the input commit. Renames and mode changes only inside `build_paths`; new executable bits still fail. Size cap: `caps.max_patch_bytes`.
- **Choice:** publish validates the parsed patch before it applies it: paths, modes, no symlinks, no binary hunks. It applies with hooks off, `core.symlinks=false` and no textconv. Then it re-runs every check in [12.8](02b-slice-runtime.md#128-deterministic-checks). Before the push, it compares the paths and modes of its commit with the parsed patch. A difference fails the check.
- **Choice: publish effect order.** Push the branch with a lease. In build runs, open the PR, or find it by head branch. Post the result marker with the file links. Move the state last. A re-run force-pushes with a lease against the observed head and reuses the PR. A branch or PR without a marker is a hint only.

## 7. Lifecycle and Gates

### 7.1 States and Phases

Five gates, six phases and an optional refine step:

- **Refine** (optional, before Gate 1): clarify the ticket. Comments only. No branch, no files.
- **Intent** (Gate 1 to Gate 2): the goal and why, in one sentence. Deliverable `intent.md`. Copied from the ticket when complete. Drafted with questions when not (7.7).
- **Spec** (Gate 2 to Gate 3): business acceptance criteria. Deliverable `spec.md`. The spec is the business document. Business people approve it.
- **Plan** (Gate 3 to Gate 4): how to build it, with acceptance criteria. Deliverable `plan.md`. The plan is the implementation document. Developers approve it.
- **Build** (Gate 4 to Gate 5): interview if needed, implement, run checks and tests. No approval.
- **Test** (optional, after build): `test.md`, plus tests for each acceptance criterion. Off unless `phases.test.enabled` is true. No approval. Reviewers read it in the pull request.
- **PR** (Gate 5): publish opens one pull request with all deliverables. People review and merge.

```
  BACKLOG  <-- refine runs (optional, comments only)
     |  GATE 1: person moves ticket in
     v
  INTENT  <-- [AI] questions / [Human] answers -->  INTENT WAITING
     |  intent.md on the ticket branch, link in the ticket
     |  complete intent in the ticket: copied, GATE 2 passes by itself, ticket moves to SPEC
     v
  INTENT REVIEW  -- new [Human] comment -->  INTENT
     |  GATE 2: intent approver moves ticket to SPEC
     v
  SPEC  <-- [AI] questions / [Human] answers -->  SPEC WAITING
     |  spec.md on the ticket branch, link in the ticket
     |  complete spec in the ticket: copied, straight to review
     v
  SPEC REVIEW  -- new [Human] comment -->  SPEC
     |  GATE 3: spec approver moves the ticket to PLAN
     v
  PLAN  <-- [AI] questions / [Human] answers -->  PLAN WAITING
     |  plan.md on the same branch, link in the ticket
     v
  PLAN REVIEW  -- new [Human] comment -->  PLAN
     |  GATE 4: plan approver moves the ticket to BUILD
     v
  BUILD  <-- [AI] questions / [Human] answers -->  BUILD WAITING
     |  (tests fail twice --> BUILD_FAILED; a [Human] comment resumes)
     |  guard re-verifies Gates 3 and 4; agent, check, test, publish
     v
  TEST  (optional phase; test.md, tests)
     v
  CODE REVIEW  (pull request with intent, spec, plan, code and test files)
     |  GATE 5: review in the PR, required checks, person merges
     v
  DONE

  any state --(person or factory)--> STOPPED. Only a person leaves STOPPED.
```

[7.6](03-reference.md#76-transition-table) lists every transition.

- **Choice: test retry.** The test job runs the tests at most twice, for flake tolerance. The agent gets no feedback. The test log never enters `in/`.

- **Choice:** tracker state names are project config. Jira and YouTrack use statuses. GitHub Issues uses labels.
- Internal: factory-base used Jira statuses plus a "Factory gestoppt" status that only people could leave.

### 7.2 Gate 1: Into the Factory

- A person moves the ticket into the intent state. On Jira and YouTrack, a status transition. On GitHub Issues, the `factory:intent` label.
- **Choice:** the guard reads the history and checks that the actor is a person, not the bot, and is in `gate1_actors`.
- Internal: factory-base restricted factory transitions by Jira role. Blueprint v1 noted that project admins can change roles *(internal; inference)*, so Gate 1 protects against the agent, not against admins.
- **Choice:** the first guard run after the latest Gate 1 transition in tracker history posts a `gate1` marker with the actor and `tickethash` (8.8). Later runs use the latest unedited bot `gate1` marker with a matching key, posted after that transition. A run past the intent state that finds the transition but no such marker refuses.
- **Choice:** a later change to summary or description stops the run. A person then moves the ticket from stopped to backlog, edits it, and moves it in again. That holds in waiting states too, so a ticket edit costs a stop, a move to backlog and a new Gate 1. People answer readiness questions in comments only. For tickets that were not ready before Gate 1, the lock starts with the first intent run.
- **Choice:** Gate 1 starts the intent phase. The intent check runs first (7.7). A not-ready verdict in an intent run posts reasons and questions and moves the ticket to intent waiting (13.4). Internal: factory-base and the workshop template both ran one read-only readiness call against criteria in `readiness.md`.
- On GitHub, who may add a label, and how the guard checks the actor's permission, is OQ 36.

### 7.3 Gates 3 and 4: Spec and Plan Approval in the Ticket

The intent, the spec and the plan are files in Git. The ticket links to them. People approve them in the ticket. No draft PR exists.

Flow, **Choice** throughout:

1. The spec run's publish step applies the patch to a fresh clone at the approved intent commit.
2. It pushes `factory/<KEY>` with one commit that only adds spec files in one change folder.
3. It posts one `[AI]` comment with links to the files at that commit, the assumptions and a `spec` marker ([8.8](03-reference.md#88-marker-grammar-and-run-keys)). The core writes the links, never the agent. It percent-encodes the URL path and escapes the link text, since the agent chose the file names. It moves the ticket to spec review.
4. A spec approver reads the files and moves the ticket to plan. That move is Gate 3.
5. The guard verifies the move ([7.5](#75-guard-re-verification-at-gates-3-and-4)) and posts a `gate3` marker. The plan run starts.
6. The plan run adds one more commit on the same branch with plan files only. It posts links to spec and plan, and a `plan` marker. It moves the ticket to plan review.
7. A plan approver moves the ticket to build. That move is Gate 4. The guard verifies it and posts a `gate4` marker.

| Gate | Document | Approvers (config) | Ticket move |
|---|---|---|---|
| 3 | Spec (business) | `gates.spec_approvers` | spec review to plan |
| 4 | Plan (implementation) | `gates.plan_approvers` | plan review to build |

Who may approve:

- **Choice: values.** `group:<name>` (a tracker group, or a GitHub team for GitHub Issues) or `users:<ids>` (tracker accounts). How the guard lists members is not in records (OQ 36).
- **Choice:** approvers need read access to the repo. Without it they cannot open the files (OQ 4). On GitHub Issues, approvers and `comment_authors` need triage access: labels need it, and the event job drops comments below it (12.4) (general GitHub knowledge, not in records).
- **Choice:** CODEOWNERS plays no part in Gates 3 and 4. It still guards code review (7.4).
- **Choice:** prefer `users:` in the config, which code owners protect. With `group:`, whoever manages the group controls the gate, and the repo records no change.
- **Choice:** on GitHub Issues, a gate move is one `labeled` event that adds the target label, by an approver, while the source label is the only other factory label. The guard then removes the source label. Any other mix of factory labels stops the ticket.
- A move by anyone else stops the ticket (7.6).

What an approval binds to:

- A status move names no version. **Choice:** it approves the files of the latest unedited bot marker for that phase, posted before the move.
- **Choice:** the branch head must equal the commit of the latest result marker. Any other push voids the approval.
- **Choice:** links point at a commit, not at a branch. So each link keeps showing what it showed.
- Residual risk: a person reads an older link, the factory posts a revision, and the person then moves the ticket. The revision takes the ticket out of review and back, which narrows the window (OQ 1).

Revisions before approval:

- **Choice:** a `[Human]` comment by an authorized author sends the ticket back: spec review to spec, plan review to plan. A comment is how a reviewer asks for changes.
- **Choice:** an authorized `[Human]` comment posted after the latest marker voids a later gate move. The guard moves the ticket back, and the next run handles the comment. So an approver moves the ticket only when no comment is open.
- **Choice:** a revision force-pushes a new commit for that phase, with a lease.
- Internal: the workshop template revised specs from `[Mensch]` comments with a per-framework `revise_prompt`, and kept hand edits to spec files. **Choice:** here the ticket branch belongs to the bot. A hand edit voids the approval, as any push does.
- A developer who finds a fault in an approved spec has one way back today: stop the ticket and start again (OQ 51).
- **Choice:** `factory/*` branches stay outside default-branch protection. Only the bot may force-push there. Per-host support for that restriction is not in records (OQ 40).

### 7.4 Gate 5: Pull Request Approval

- **Choice:** the build adds its commit to `factory/<KEY>`, on top of the approved plan commit. Publish opens one pull request, ready for review. It holds intent, spec, plan, code and, when the test phase ran, `test.md`. Reviewers comment and approve in the pull request, not in the ticket.
- The check step rejects intent, spec and plan changes except task check-offs. Internal: factory-base allowed only the framework's task check-offs in build runs.
- Required checks: the factory status plus the project's own checks. Only publish sets the factory status, after check and test pass. Its description reads "factory checks passed; tests self-reported". On GitHub, pin it to the factory's App [S-7519]. Skipped checks count as passing [S-7519], so project checks must run on `factory/*` ([12.11](02b-slice-runtime.md#1211-branch-protection-and-human-approval-before-merge)).
- A code-owner review for code paths, required in branch protection [S-7505, S-7519]. Whether a ruleset can require it is not in records.
- Branch protection does not bind admins by default [S-7519] (OQ 30).
- **Gate 5 is the last control.** Plausible but wrong code reaches it. Reviewer load grows with run volume. **Choice:** `caps.max_patch_bytes` keeps diffs reviewable.
- People merge. The factory never merges.

### 7.5 Guard Re-Verification at Gates 3 and 4

Internal: factory-base's guard re-verified gate 1 at build time. This design keeps the idea and applies it to each approval. The plan run checks Gate 3. The build run checks Gates 3 and 4. The spec run checks Gate 2 by the rules of 7.7.

The guard aborts a plan or build run unless all of these hold:

| Check | Why |
|---|---|
| Ticket key matches `key_pattern`. Kill switch off. The run's ref is the default branch. | Trigger is a hint. Secrets only on the default branch (12.4). |
| The state fits the run: plan, plan waiting or plan review (plan run, answers, changes, local plan), build (build run), build waiting or `build_failed` (resume), or code review (revise-build, 7.6). | The closed table. |
| The latest `spec` marker, and for a build the latest `plan` marker, is by the bot, unedited and complete (8.8). | Author rule. Internal: the workshop template and factory-base trusted only unedited bot comments. |
| Summary and description match the hash in the `gate1` marker (7.2). | No ticket edits after Gate 1. |
| The branch head equals the commit in the latest bot `spec`, `plan` or `build` marker. The approved commits are in its history. On a crash re-run, the head may also be one unmarked commit whose only parent is the run's input commit (6.7). The run never reads it, and publish replaces it. | Approval binds to a commit. |
| The intent commit is exactly one commit on a base that is on the default branch. It only adds `intent.md` in one change folder. The spec commit is exactly one commit on the approved intent commit. It only adds spec files in the same folder. | Approvers saw only their document. No hidden history. |
| For a build, and for a plan run once a `plan` marker exists: the plan commit is exactly one commit on the approved spec commit. It only adds plan files in the same change folder. | Plan approvers saw only the plan. Neither run may change files that the build would execute. |
| The hash in each marker matches the files at its commit. | The marker names the approved files. |
| After the latest `spec` marker, an actor in `spec_approvers` moved the ticket from spec review to plan. For a build, after the latest `plan` marker, an actor in `plan_approvers` moved it from plan review to build. The review state that the move left was entered after that marker. The actor is not the bot. | Approvals come from tracker history, never from the trigger. |
| For a build, the plan approver differs from the spec approver and from the Gate 1 actor. At either gate, nobody approves a local file that they posted; 8.4 requires the pusher to be the poster. Never use Git author metadata. | Four eyes. **Choice:** `gates.four_eyes: true` by default. |
| No authorized `[Human]` comment sits between the latest marker and the gate move. Local markers do not count. | An objection must not be lost. If one does, the move is void (7.6). |
| The framework in the marker is enabled. A differing manual framework value aborts. Plan and build use the marker's `change`; any other `change` fails. | Internal: factory-base. |

- **Choice:** four eyes does not separate the requester from the spec. One person may start a ticket and approve its spec. The plan approver is the second pair of eyes and reviews spec and plan.
- **Choice: four eyes for small teams.** A team may set `four_eyes: false` with a recorded `risk_acceptance` (who, date, reason). Trade-off: one person can then start a ticket and approve its spec and plan.
- **Choice:** the plan run reads the approved spec, and the build reads the approved spec and plan. Neither works from the ticket description. Internal: factory-base's prepare step fetched ticket text for spec runs only. Fetch runs in plan and build too, but passes only authorized `[Human]` comments made after the last approval, as data blocks.

**7.6 Transition Table.** Moved to [03-reference.md](03-reference.md#76-transition-table).

### 7.7 Gate 2: Intent Approval

- **Intent** is the goal and the reason, in one sentence. Example: "Let customers save a search, so they find it again faster."
- **Choice:** the ticket holds its intent in a section headed `Intent` in the description. The heading text is config (`intake.intent_heading`).
- **Choice:** the intent check follows the intent definition of done (7.9). Two parts:
  - **Deterministic:** the section exists, is not empty and stays within `caps.max_intent_chars`.
  - **Model review:** one read-only call. It may return `not_ready` with questions. It can never make the intent complete on its own. Agents block. People approve.
- **Complete intent.** Both parts pass. The core writes `intent.md` from the ticket section, word for word. The agent writes nothing. Publish commits it to `factory/<KEY>` and posts an `intent` marker with `source=ticket`. The guard posts a `gate2` marker with `auto=1` and the Gate 1 actor as approver. The ticket moves to spec. Nobody makes a second move.
  - **Auto-pass needs all of these:** the Gate 1 actor is in `gates.intent_approvers`. The model returned an explicit `ready` (a timeout, an error or an answer that does not parse counts as not ready). No authorized `[Human]` comment follows the `gate1` marker. The description was not edited after the Gate 1 move (tracker history, or the last-edit time where the tracker gives one; not in records for GitHub). The hash of 7.2 matches.
  - **Why auto-approval is safe:** a person in `intent_approvers` moved the ticket in, and nothing changed after that. The check step runs on the copy (12.8).
- **Incomplete intent.** The intent run asks questions in the ticket, with the level set in `phases.intent` (8.5). With answers, the agent drafts `intent.md`. Publish commits it and posts an `intent` marker with `source=drafted`. The ticket waits in intent review.
- **The approver.** A person in `gates.intent_approvers` (default: `tracker.gate1_actors`) reads the file and moves the ticket to spec. That move is Gate 2. The guard verifies it with the rules of 7.5: an unedited bot marker, branch head equal to its commit, a person who is not the bot, no open `[Human]` comment.
- **Choice:** a drafted-intent run gets no code and writes no file. It returns the intent text in `out/result.json` (kind `intent`). The core writes `intent.md` (10.3, `intent_file`) after the 12.8 checks. A test run may add `test.md` and files under `build_paths`.
- **Choice:** intent text goes into prompts as a data block, like ticket text (12.2).

### 7.8 Intake: Complete Intent or Spec in the Ticket

- **Choice:** a ticket may carry a complete intent, a complete spec, both or neither. The spec lives in a description section headed `Spec` (`intake.spec_heading`).
- **Complete intent:** see 7.7. The factory copies it. Gate 2 passes by itself.
- **Complete spec:** it passes the spec definition of done (7.9) the same two ways. The core copies the section word for word into the spec file that the framework block names (10.3). No agent writes it. Publish commits it, posts a `spec` marker with `source=ticket` and moves the ticket to spec review. Gate 3 stays a human move.
- **Order:** intent first. A ticket with a spec but no intent still runs the intent phase.
- **Plan:** no intake. The plan is always drafted. Gate 4 stays a human move.
- **Incomplete or missing:** the intent and spec phases use the SDD framework's own skills as far as the framework has them (10.3). The prompt passes the definition of done and the ticket as data. When there is no ticket text at all, a local run takes the text from `--text` (8.3).
- **Choice:** a copied section never skips the check step, the hash or the human gate. The one exception is Gate 2, which may pass by itself (7.7). The spec copy needs no explicit model `ready`: Gate 3 stays human, so a model that does not answer does not stop the copy.
- **Choice: what a copied section may hold.** Exactly one matching heading outside code blocks and HTML. No raw HTML, no HTML comments, no link reference definitions, no remote images. Anything else: the copy is refused and the ticket gets a comment. The same ban holds for every deliverable file (12.8).
- **Choice:** the heading match runs on the text the tracker adapter returns (6.2). If an adapter returns plain text that loses heading marks, the section never matches and the ticket counts as incomplete (OQ 45, OQ 59).

### 7.9 Definition-of-Done Files

- **Choice:** one file per phase in `.factory/dod/`: `intent.md`, `spec.md`, `plan.md`, `build.md`, `test.md` and `pr.md`. `init` copies the shipped defaults (13.5). Users edit them in a PR. The files sit under the protected path `.factory/`, so CODEOWNERS review applies and no agent patch can change them.
- **Choice: format.** Markdown. One checklist per file. Each line starts with `[auto]` or `[review]`.
  - `[auto]` lines name a check from a fixed list in the core, with parameters. Examples: file exists, one sentence, at most N characters, has the heading X. An unknown name fails closed.
  - `[review]` lines are free text. A model judges each one. A failed line blocks the phase and sends questions or a revision. It never clears anything.
- **Choice:** the core has a minimum that a file cannot remove: the file exists, the size caps, the marker and invisible-character checks (12.8), and the protected paths. Users add lines. They cannot take the minimum away.
- **Choice:** the bot posts the result with each deliverable: which lines passed, which blocked. Approvers see it.
- **Trust:** the guard reads DoD files from the default branch only. They are config, not ticket data. `doctor` reports every difference from the shipped defaults.
- Shipped defaults, in brief:
  - **Intent:** one sentence. States the goal and the reason. Names no solution.
  - **Spec:** business acceptance criteria in domain words. Each one is testable. No implementation detail.
  - **Plan:** acceptance criteria that tests can check. Tasks. Files and risks named. Each criterion traces to a spec criterion.
  - **Build:** checks and tests pass. Changes stay in `build_paths`. Plan tasks are done.
  - **Test:** each criterion has a test or a named manual step in `test.md`. Results listed.
  - **PR:** links intent, spec, plan and test. Lists assumptions and DoD results.

### 7.10 Business and Technical Acceptance Criteria

Not in records. Source: web search on 2026-12-18, not quote-checked.

- The sources found no formal split of acceptance criteria into business and technical kinds. They agree on a pattern: write criteria in business-readable behavior, in the user's words, and keep technical detail in notes or tasks. Hybrid formats are common. Developers often help write criteria.
- **Choice:** the split is a house convention here, not a standard.
  - **Spec:** a section `Business Acceptance Criteria`. Behavior in domain words. No technology. IDs `BAC-1`, `BAC-2`.
  - **Plan:** a section `Acceptance Criteria`. How to check: tests, interfaces, non-functional limits. IDs `AC-1`, `AC-2`. Each names the `BAC` it covers.
  - **Test:** `test.md` maps each `BAC` and `AC` to a test or a manual step.
- The plan definition of done enforces the trace: every `BAC` has at least one `AC` (7.9).

### 7.11 Links After a Squash Merge, Tags and Attachments

Not in records. Source: web search on 2026-12-18, not quote-checked.

- **Finding, branches and squash:** deleting a branch removes the reference, not the commits. A squash merge leaves the branch's commits unreferenced. A host may collect unreferenced commits later. GitHub's own statement on retention was not found. So a link to a commit SHA on a deleted branch may break.
- **Finding, attachments:** the GitHub REST API has no file upload for issues or comments. The `gh` CLI `--attach` flag uploads images and media only. Jira attaches to an issue, not a comment, with the issue attachments endpoint. YouTrack: not confirmed.
- **Choice: tags.** At each gate marker, publish pushes a tag `factory/<KEY>/<deliverable>/<sha12>` at the approved commit. A tag keeps the commit reachable after the branch is deleted or squashed. Links use the commit SHA. The tag keeps it alive. A tag is never moved or deleted by the bot. If the tag exists at another commit, publish stops with a refusal. Only the bot may create `factory/**` tags: a tag ruleset, which `doctor` checks before go-live (OQ 57). Project workflows that run on tag pushes can start on a bot tag. `doctor` flags them, as it does for `factory/*` branches (12.11).
- **Finding, GitHub refs:** GitHub also keeps a head ref for each pull request (general GitHub knowledge, not in records). Squashed PR commits may stay reachable there. Tags matter most where no such ref exists.
- **Choice: durable links after merge.** The deliverable files are part of the PR. After a merge they sit on the default branch. When `artifacts.post_merge_links` is true, a post-merge job posts one `[AI]` comment with links to the files at the merge commit. It moves no state. A person still sets done. The job runs only for a PR that a person merged. It takes the key from the `pr=` field of the bot's `build` or `test` marker, never from a branch name. It runs from the default branch in its own environment. 12.13 tests it.
- **Choice: attachments are an option.** `artifacts.attach` is `none` (default) or `copy`.
  - `copy`: at each gate marker, publish attaches a snapshot of the file where the tracker has an API (Jira; YouTrack if confirmed). The marker carries its sha256.
  - GitHub Issues has no API. The fallback is the file text in a collapsed comment section within `caps.max_comment_chars`. Otherwise it posts the link only.
  - A snapshot is for humans. The guard never reads it for a decision. The commit is the truth.
  - Attachments need a write scope. They get size and type caps and the 12.8 text checks. Publish is the step that attaches.
  - `copy` is allowed only after `doctor` confirms that every tracker reader is also a repo reader (OQ 33).
  - The file name is `<KEY>-<deliverable>-<sha12>.md`. In the GitHub fallback the text is fenced, so `</details>` in a file cannot break out of the collapsed section.

## 8. Interviews and Channels

### 8.1 Cloud Channel: Ticket Comments

- Factory comments start with `[AI]`. People's comments start with `[Human]`.
- **Choice: who answers.** Intent questions go to `gates.intent_approvers`. Spec questions go to the business side (`spec_approvers`). Plan and build questions go to developers (`plan_approvers`). The test phase asks none. The bot comment names them. `comment_authors` still decides whose answers count (8.2).
- **Choice:** each bot comment has a label line and ends with a marker line ([8.8](03-reference.md#88-marker-grammar-and-run-keys)):

```
[AI] factory plan questions, round 2, ABC-123
R2Q1. Should archived items appear in search? Suggested answer: no.
R2Q2. ...
R2A1. Assumption: sort by date, newest first.
FACTORY v1 kind=questions key=ABC-123 phase=plan run=gh-48213 runkey=3f9c2a71e0b4d815 round=2 asks=R2Q1,R2Q2 assumes=R2A1
```

- People answer by ID: `[Human] R2Q1: yes. R2A1: ok.` **Choice:** IDs are `R<round>Q<n>` and `R<round>A<n>`, unique per ticket and phase.
- Internal: the workshop template numbered questions `1, 2` and assumptions `A1, A2`. "ok" confirmed an assumption. It used `[KI]` and `[Mensch]`.
- Internal: factory-base used machine-readable markers such as `FACTORY-SPEC v1 key= commit= base= framework= change= sha256= run=`, `FACTORY-NOT-READY v1`, `FACTORY-QUESTIONS v1` and `FACTORY-STOP v1`.
- **Choice:** the check step rejects agent-written text with any line that starts with `FACTORY v` or `[AI]`. So the agent cannot forge a marker. Internal: the workshop template rejected `FACTORY-` in posted text.
- **Choice:** a `[Human]` comment is data. "Approve" in a comment never passes a gate. Internal: the workshop template said the same.

### 8.2 The Author Decides

- Only comments whose author is the configured bot account ID count as `[AI]`. A person who types `[AI]` writes a human comment.
- **Choice:** the core stores the bot ID per tracker in config and confirms it with `whoami()` in the guard. A mismatch stops the run.
- **Choice:** a `[Human]` comment counts only if its author is in `comment_authors`. The guard ignores all other comments, including other bots and comments without a prefix.
- **Choice: `identities`.** A one-to-one map from tracker account ID to numeric host user ID, in `.factory/config.json` on the default branch. `comment_authors` entries such as `codeowners` resolve through it. For a local file, the pusher must be the host user that `identities` maps to the poster. Otherwise the guard fails closed. Approvers need no entry.
- **Choice:** `codeowners` in `comment_authors` means every owner listed in CODEOWNERS on the default branch. Team owners need team expansion, which needs an org-read scope (not in records, OQ 36).
- **Choice:** an edited bot comment is not trusted. If the guard relies on it, the run stops, and the `stop` marker names the comment. Recovery: a person fixes the cause and moves the ticket out of stopped. The guard then ignores the older markers (7.6), and the next run posts new ones. Internal: the workshop template and factory-base stopped on edits. On a ticket with a factory label, an edited bot comment with no marker left stops the run too ([ADR-0041](../adr/0041-a-stop-survives-changed-or-deleted-comments.md)).
- Evidence for identity fields: GitHub `sender` [S-7490]. Linear `actor` may be null [S-7502]. Jira and Bitbucket author fields are not in the records (OQ 26).
- One bot account per tracker. Challenged in [18](02b-slice-runtime.md#18-challenge-the-assumptions).

### 8.3 Local Channel: Harness Conversation

- `factory refine|intent|spec|plan|build|test <KEY>` on a developer machine.
- **Choice: cloud needs a ticket.** The ticket is the channel between the factory and people. A cloud run without a key does not start.
- **Choice: a local run may skip the ticket.** `factory <phase> --no-ticket --text <text>` (or `--text @file`) takes the goal from the text.
  - No tracker call, no marker, no gate.
  - Questions and answers stay in the harness conversation.
  - Deliverables go to `factory-local/nt-<slug>` in the dedicated clone. `<slug>` matches `^[a-z0-9-]{1,40}$`. The PR text says "no ticket; Gates 1 to 4 not run". The person pushes them and opens the PR. Gate 5 applies.
  - Gates 1 to 4 do not run. The person's own review stands in. A no-ticket run cannot be promoted (8.4).
- **Choice: a local run with a ticket gets the cloud treatment.** Questions come from the ticket. Answers mirror back after the person confirms (8.4). `factory publish --local` links the files in the ticket.
- **Choice:** local runs use a dedicated clone outside the person's own repo. The core fetches the ticket and comments with the person's tracker token. It writes a context file outside the clone and starts the harness interactively.
- **Choice:** the harness starts with a clean environment: the model token and fixed variables. The tracker token stays in the core process.
- **Choice:** the harness runs under a separate UID or in a dev container. Credential helper, SSH agent and `gh` forwarding stay off. The core and the tokens stay outside. This is required for people in `gate1_actors`, `intent_approvers`, `spec_approvers`, `plan_approvers` or CODEOWNERS, because their credentials can pass gates. For them, the container or UID is the local boundary (11.3, attack test 24). For others it is recommended.
- **Choice:** Claude Desktop is refused for anyone in `gate1_actors`, `intent_approvers`, `spec_approvers`, `plan_approvers` or CODEOWNERS. It runs as the user, loads user-level MCP connectors and has no flags, so it cannot meet the rules above (OQ 54). `doctor` checks this.
- **Choice:** the container or UID exports a patch. The host core applies it with the 6.7 rules to a separate clone that the container cannot write. It pushes only from that clone.
- **Open question:** how each harness takes an initial prompt or context file in interactive mode. Not in records (OQ 13).
- **Choice:** the same tool allowlist, forbidden flags and MCP-off rule apply locally. The person may approve tool calls interactively, since a person is present.
- Internal: the workshop template ran locally without OS isolation. The agent ran as the user. It kept logs and spec copies under `~/.factory-local/<repo>/`, outside the project.
- **Choice:** local runs never push the default branch and never use bot tokens. `factory publish --local` pushes a local spec or plan to `factory-local/<KEY>-spec` or `-plan` with the person's Git credentials. It posts a `[Human]` comment with a `local-spec` or `local-plan` marker under the person's account.
- **Choice:** no local build or test promotion. A local `build` or `test` produces a patch. Intent never promotes: it comes from the ticket or a cloud run. The person pushes it as a normal branch and PR. Gate 5 applies, and the factory check step runs on the PR as a project check.

### 8.4 Switching Between Cloud and Local

Cloud to local:

1. `factory answer <KEY>` (or any local phase command) reads the comments.
2. It finds the latest bot `questions` marker with unanswered IDs.
3. The harness asks those questions in the conversation, with the suggested answers.

Local to cloud:

1. At the end of a local session, the agent writes a Q&A summary file outside the repo (8.9).
2. The core validates its schema and applies the full posted-text rules of 12.5 and 12.8 (tokens, invisible characters, links, marker lines, copied code). Then it shows the result.
3. The person confirms, each time. Nothing posts without confirmation. **Choice.**
4. The core posts one comment under the person's own account:

```
[Human] Answers from a local session (factory local, round 2)
R2Q1: yes.
R2Q2: ...
R2A1: ok.
Local-only question: "Keep the old export?" Answer: no.
FACTORY v1 kind=local-qa key=ABC-123 phase=plan asked_run=gh-48213 answers=R2Q1,R2Q2 confirms=R2A1 localonly=1
```

5. The next cloud run reads it as a `[Human]` comment.

- **Choice:** the mirror posts as `[Human]`, not `[AI]`. Local runs hold no bot token, so they cannot satisfy the author rule. `asked_run=` is the run ID of the latest bot `questions` marker. The mirror quotes questions without a cloud ID in the body and counts them in `localonly=`.
- **Choice: promotion.** The guard accepts `spec` and `plan` markers only from the bot. An unedited `local-spec` or `local-plan` marker starts a CI promote run from the matching waiting or review state: guard, check, publish, with no agent step. A newer local file revises an older one.
  - **Choice:** from a review state, the guard first moves the ticket back to spec or plan. Publish moves it to review again after the new marker. So files never change while the ticket stays in review.
  - The `commit` field must match `^[0-9a-f]{40,64}$`. The guard derives the branch `factory-local/<KEY>-spec` or `-plan` and never reads one from the marker. It fetches that SHA once. The branch head must equal it, and the commit must have exactly one parent: for a spec, on the default branch; for a plan, the approved spec commit. The pusher must be the host user mapped to the poster (8.2). If the host cannot name the pusher, the run fails closed.
  - It uses the `gate1` hash from the first cloud guard run (7.2). A ticket edit between the local session and the promotion fails the run.
  - Publish rebuilds the bot commit from the validated diff with the 6.7 apply rules. It never copies the person's commit. It pushes `factory/<KEY>` as the bot, posts the links and the bot `spec` or `plan` marker, and moves the ticket to review. Only then can the gate pass. The author cannot approve it (7.5).
- Local runs need a tracker token. Which token type, scopes and storage per tracker is OQ 11. Integrity of an agent-written transcript posted as human is OQ 12.
- Internal: the workshop template read credentials only from the environment, never from config files. It trusted only results posted by the account running it, so a handover to a colleague needed a fresh start.

### 8.5 Question Eagerness

Four levels, set per phase in the project config:

| Level | Factory behavior | Deterministic part |
|---|---|---|
| `never` | Ask nothing. Assume, and post assumptions as `[AI]`. | `max_questions` is 0. `max_rounds` has no effect. Assumptions are posted. Run continues. |
| `blockers` | Ask only what stops the work. Assume the rest. | Questions capped at `max_questions`. Each needs a `blocks` reason. |
| `unclear` | Ask anything ambiguous. | Questions capped at `max_questions`. |
| `interview` | Structured walk-through, one topic group per round. | Rounds capped at `max_rounds`. A topic group is a name from `topics`. An empty list means the built-in topic list in the readiness file. |

- **Choice:** a round is one bot `questions` comment plus the authorized `[Human]` answers after it, up to the next bot marker.
- **Choice:** the next round asks unanswered IDs once more. If they stay unanswered, they become assumptions, and publish posts them.
- **Choice:** the level is a prompt instruction plus deterministic caps. What counts as a blocker is the model's judgment. The core enforces the caps.
- **Choice: eagerness violations.** Questions under `never`, or beyond `max_questions`, become assumptions with their suggested answers. The comment notes the conversion.
- **Choice:** after `max_rounds`, the run continues with assumptions. A spec or plan run still writes its files. Its one comment lists the unresolved items with the assumptions. Internal: the workshop template's clarify mode used 3 rounds.
- **Choice:** under `never`, an ambiguous ticket still produces a spec and a plan. Gates 3 and 4 catch wrong assumptions. Pre-test (internal): two runs on the same ticket made different assumptions.

**8.6 Project Config.** Moved to [03-reference.md](03-reference.md#86-project-config).

### 8.7 Concurrency, Idempotency and Loop Prevention

- Deliveries repeat at every host ([12.7](02b-slice-runtime.md#127-webhook-signature-verification-per-host)). GitHub retry behavior is not in records (OQ 15).
- **Choice: idempotency by state, not by delivery ID.** The guard computes the run key (8.8). If a result marker already carries it, or a live `start` holds the lock, the run ends with exit 10. It logs one line and posts nothing.
- **Choice:** the guard posts a `start` marker with the run key before the agent step. Publish re-reads the comments right before posting. A live (unexpired) `start` or any result marker for the same run key from another run stops it. Internal: the workshop template's post step re-read, because the Bitbucket concurrency group ordered steps but did not hold back a second run.
- **Choice:** one run per ticket, through the runner's concurrency feature where one exists. GitHub and GitLab concurrency controls are not in records. The state check plus the `start` marker reduce double runs but do not prevent them (OQ 31). Internal: Bitbucket's `concurrency-group` name took no variables in a lab test, so all runs shared one queue.

Loop prevention:

- **Choice:** bot inputs never start work. The guard reads the author of every comment and state change from the tracker and host APIs at guard time. Run keys use only inputs by people plus the approved commit from the latest gate marker (8.8). So a bot comment, label, state change or push, including the bot's spec and plan commits, creates no new run key.
- GitHub does not trigger workflows on commits made with the default `GITHUB_TOKEN` [S-7518]. Pushes and PRs by a GitHub App token do trigger project workflows (general GitHub behavior, not in records).
- A PR created or updated by a workflow with `GITHUB_TOKEN` creates `pull_request` runs that require approval [S-7492].
- **Choice:** project workflows on `factory/*` and `factory-local/*` follow 12.11.
- Claude's Action rejects bot actors unless listed in `allowed_bots`, "which keeps bots from triggering Claude in a loop" [S-7518]. Shows the pattern.
- GitLab: [ext-bitbucket-gitlab.md](ext-bitbucket-gitlab.md#87-gitlab-loop-rule-concurrency-idempotency-and-loop-prevention).
- Jira Automation, Bitbucket and GitLab actor filters are not in records (OQ 9).

**8.8 Marker Grammar and Run Keys.** Moved to [03-reference.md](03-reference.md#88-marker-grammar-and-run-keys).

**8.9 File Schemas.** Moved to [03-reference.md](03-reference.md#89-file-schemas).
