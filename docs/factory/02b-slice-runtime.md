# Slice Spec, Part 2: Harness, Frameworks, Runtime, Security and Setup (9 to 18)

Part of the atra Agentic Factory design. Start at the [index](00-index.md).

Scope: GitHub Issues, GitHub, Claude Code and OpenSpec, plus what every setup shares. Other adapters sit in the `ext-` files. Where text moved to another file, a pointer marks the spot. Part 1 is [02a-slice-lifecycle.md](02a-slice-lifecycle.md).

## 9. Harness Adapters

### 9.1 Lowest-Common-Denominator Contract

Every harness adapter must provide:

| Contract item | Requirement |
|---|---|
| Prompt in | Prompt from a file. Ticket text in a delimited data block. |
| Files out | The harness edits files in a throwaway export of the input commit (6.7). The core computes the patch. **Choice.** Internal: factory-base exported the base commit with its own throwaway `.git` and ignored it afterwards. |
| Exit code | Recorded, never trusted alone. Success comes from the check step. |
| No network | Only the model endpoint, where the runner can enforce it. No web fetch, no MCP. |
| No shell unless allowed | Shell only for exact framework commands. Never `test_command` or any command that runs repo code; the test job runs those. |
| No credentials | Only the model token in the environment. |
| Deny by default | The harness denies anything that needs approval when nobody is present. Claude Code: unless a PermissionRequest hook or `--permission-prompt-tool` approves it [S-7463]. Without `--bare`, project hooks could approve calls *(inference)* (9.3, T15). |
| Events | Structured output where available, to find denied calls. |
| Pinned version | The adapter warns when the version differs from the tested one. Internal: the workshop template warned on any Copilot version other than the tested one. |

**Choice: factory allowlist syntax.** One entry per line. `shell(<exact argv>)` allows one exact command. `shell(prefix:<argv prefix>)` allows a prefix. The core refuses prefix entries for interpreters and runners such as `python`, `python3`, `uv`, `node`, `npx`, `bash` and `sh`. It refuses all prefix entries while egress is open (12.5). Other tools go by name: `read`, `edit`, `write`. The adapter maps entries to native syntax and refuses to run on any entry it cannot map.

| Factory entry or mode | Claude Code | Copilot CLI | Codex |
|---|---|---|---|
| `read`, `edit`, `write` | `--allowedTools` names such as `Read`, `Edit` [S-7463] | `--allow-tool` [S-7465]; `--available-tools` restricts the set [S-7464] | no per-tool list in records |
| `shell(<exact argv>)` | `--allowedTools "Bash(<argv>)"`, rule form as in S-7508 | `--allow-tool`, tool syntax internal | no per-command allowlist in records: the adapter refuses (OQ 24) |
| no shell entry | unlisted calls that need approval are denied in Manual `-p` [S-7463] | `--deny-tool` for shell [S-7465] | not mappable |
| mode `read_only` | no edit tools | no edit tools | `codex exec` default read-only [S-7466] |
| mode `plan`, `build` | edit tools for the export | edit tools for the export | `--sandbox workspace-write` [S-7466], `--ask-for-approval never` [S-7471] |

- So Codex cannot run framework commands that need a shell until a mapping exists (OQ 24). Inside its sandbox, Codex can still run shell commands that no factory entry covers. Residual risk.

### 9.2 Matrix

| Harness | Headless command | Unattended default | Forbidden (factory config) | CI integration | Auth | Status |
|---|---|---|---|---|---|---|
| Claude Code | `claude -p`, `--allowedTools`, `--bare`, `--output-format`, `--continue`. Exit 0 on success, non-zero on failure [S-7463]. | `-p` is Manual by default from v2.1.302. Approval-needing calls are denied unless something approves them, such as a PermissionRequest hook or `--permission-prompt-tool` [S-7463]. `dontAsk` denies all prompts, though an installed mod can still approve some calls. `--permission-prompts none` needs v2.1.259+ [S-7463]. Allow rules still run [S-7463]. A plain-text prompt in the Action gets no shell or GitHub API until `--allowedTools` grants it [S-7518]. | `--dangerously-skip-permissions` (refuses root on Linux and macOS [S-7509, S-7510]; skips protected-path checks [S-7508]). `bypassPermissions` [S-7508]. `--permission-prompt-tool` (Choice). | GitHub Actions and GitLab CI/CD through the Agent SDK [S-7463]. S-5049: the GitLab integration is beta, maintained by GitLab. No Bitbucket record. | `ANTHROPIC_API_KEY` [S-7463]. Bare mode never reads OAuth credentials; it uses `ANTHROPIC_API_KEY`, an `apiKeyHelper` in `--settings`, or cloud-provider credentials [S-7463]. `CLAUDE_CODE_OAUTH_TOKEN` [S-7518] is tied to one person's subscription *(inference)* and does not fit bare mode *(inference)*. OIDC federation needs `id-token: write` [S-7518]. | Core |

*Other harnesses (Claude Desktop, Copilot CLI, Codex, Gemini, OpenCode, Cursor): [ext-harnesses.md](ext-harnesses.md#92-other-harnesses-matrix).*

### 9.3 Unresolved Harness Conflicts

- **Cursor `-p`.** S-7481 says `-p` "has access to all tools, including write and shell". S-7477 says print mode rejects non-allowed shell, MCP and web fetch without `--force`. S-7477 is more specific. Unresolved (OQ 22).
- **OpenCode defaults.** S-7475 says no match means `ask`, and also quotes a default allow-all base policy and an allowed `external_directory`. Unresolved (OQ 21).
- **Copilot allowlist exception.** S-7465 says deny rules always win. It also says combining `--available-tools` and `--excluded-tools` applies the allowlist and ignores the denylist. **Choice:** the Copilot adapter never combines the two (OQ 20).
- **Claude Code `--bare`.** It skips auto-discovery of hooks, skills, custom commands, subagents, installed plugins, MCP servers, auto memory and CLAUDE.md [S-7463]. It still reads settings files and their permission rules, so the config scan (12.8) still applies *(inference)*. From an `--add-dir` directory, it loads skills from `.claude/skills/` but not commands or agents [S-7463]. Without `--bare`, `-p` loads everything as an interactive session would, from the working directory or `~/.claude`. It runs a project's `.claude/settings.json` hooks and connects its `.mcp.json` servers, even in an untrusted folder, with no trust dialog or per-server prompt [S-7463]. Such a hook could approve calls that Manual mode would deny *(inference)*. `--bare` is the recommended mode for scripted calls and will become the `-p` default [S-7463]. Other context loads through flags: `--append-system-prompt[-file]`, `--settings`, `--mcp-config`, `--agents`, `--plugin-dir`, `--plugin-url` [S-7463]. Conflict: framework prompts may need skills or commands (OQ 23).
- **Choice: `--bare` rule for the slice.** Try bare mode first, with framework commands through `--plugin-dir` or `--append-system-prompt-file`. If they do not load, run without `--bare`. The config scan then also reads the base export's `.claude/settings.json` and `.mcp.json`. It fails on any MCP server, and on any hook not in `harness.project_config_allow`. The adapter records which mode passed.
- **Choice: project instructions in bare mode.** The adapter passes the root `CLAUDE.md` or `.claude/CLAUDE.md`, or `AGENTS.md` when neither exists, through `--append-system-prompt-file`. The core builds that file. It reads Git blobs, inlines `@` imports only from tracked regular files in the tree (four hops, no cycles, a byte cap that fails the run), and wraps the text in a data block: it may shape the code, never which tools run. A `CLAUDE.md` symlink to a tracked file passes that file. The flag passes no subfolder files or `.claude/rules/`. Whether bare mode loads them later is not in records.

### 9.4 Harness Lessons (Internal)

- Pre-test (internal), Copilot CLI 1.0.112: exit 0 is not success. Credit caps are soft: a run capped at 150 used 169.44. Permission rules matched only the first word for most tools, so `shell(uv:*)` allowed any Python. Naming the exact test command in the prompt helped. Twice the model left the framework workflow. Built-in MCP servers and temp directories needed turning off.
- Internal, workshop template, Copilot CLI 1.0.115: plugin hooks did not run in `-p`, so checks moved to after the call. Copilot ran shell commands it judged read-only even without an allow rule. The template denied the shell tool in calls that need no shell.
- **Choice:** every harness adapter ships with a recorded attack-test run for its pinned version.

## 10. SDD Framework Encapsulation

### 10.1 Runtime Needs

| Framework | License | Runtime | Install | Unattended init | Artifacts |
|---|---|---|---|---|---|
| OpenSpec | MIT, Fission-AI [S-0017] | Standalone install: a single file, no Node.js [S-0024]. Package-manager install: Node.js 22.12.0+ [S-0017, S-0024]. | curl script, PowerShell script or `brew` [S-0017] | Not in records | `proposal.md`, `specs/`, `design.md`, `tasks.md`; built for brownfield [S-0017] |

- Agent reach: Spec Kit lists 41 integrations plus `generic` and `none` [S-0007]. OpenSpec works with 30+ assistants [S-0017, S-0029]. BMad skills work in Claude Code, Cursor, Windsurf, Codex and more [S-0039, S-0043].
- The runtimes differ: Python and `uv` (Spec Kit), none or Node (OpenSpec), Node, Python and `uv` (BMad). So the core treats each framework as an external tool.

*Spec Kit and BMad rows: [ext-frameworks.md](ext-frameworks.md#101-spec-kit-and-bmad-rows-runtime-needs).*

### 10.2 Encapsulation Rules

- **Choice:** the runner image or an install step installs each framework at a pinned version. Never the core. Never the agent step at run time. On a developer machine, `factory config` runs that install (13.9).
- **Choice:** the framework's own setup files (for example `.specify/`, `_bmad/`, `openspec/config.yaml`) are protected paths. A spec or plan run may write only under its framework's `doc_paths`, and only its own files (`spec_files` or `plan_files`). In those runs, `doc_paths` take precedence over `protected_paths` for that framework only, except harness config names (8.6).
- **Choice:** Spec Kit needs a current-spec pointer in unattended runs (pre-test, internal). Its location is not in records (OQ 41). The factory sets the pointer in the export before the agent step and drops any pointer change from the patch.
- **Choice:** one framework per ticket. Order: manual run variable, then one `sdd-<name>` label, then `frameworks.default`. Two labels or an unknown label stop the run. Internal: factory-base used this order.
- **Choice:** plan and build runs take the framework only from the approved `spec` marker.

### 10.3 Per-Framework Config Block

Internal: the workshop template held one block per framework with these fields. This design keeps the shape, adds `doc_paths`, and splits spec from plan. OpenSpec values are internal. Spec Kit and BMad values are not verified; "open" means to be filled from the vertical slice.

| Field | Shape and meaning | OpenSpec |
| --- | --- | --- |
| `spec_change_re` | Regex with one capture group, the change name (`[a-z0-9-]+`). Matches the one change folder a ticket may add. | `^openspec/changes/(?!archive/)([a-z0-9-]+)/` |
| `doc_paths` | Regex list a spec or plan run may write, despite `protected_paths` | `^openspec/changes/(?!archive/)` |
| `spec_files`, `plan_files` | Regex lists, relative to the change folder. Which files are the spec and which the plan. | spec: `^proposal\.md$`, `^specs/`; plan: `^design\.md$`, `^tasks\.md$` |
| `spec_required`, `plan_required` | File names that must exist | `proposal.md`; `tasks.md` |
| `spec_main` | The file that receives a copied ticket spec (7.8) | `proposal.md` |
| `intent_skill`, `spec_skill`, `plan_skill`, `test_skill` | The framework's own skill or command for each phase. The factory calls it wherever the framework has one (7.8). | propose: `/opsx:propose` [S-0017, S-0029]; others open |
| `intent_file`, `test_file` | Factory-owned files in the change folder. The framework has no such files. | `intent.md`, `test.md` |
| `spec_prompts`, `plan_prompts`, `build_prompts`, `revise_prompt` | Ordered prompt templates. Placeholders: `{ticket_block}` (the delimited ticket data block) and `{change}` (the change name). Unknown placeholders fail config. No other expansion. | build: `/openspec-apply-change {change}`; spec and plan open (OQ 2) |
| `plan_tools`, `build_tools` | Tool allowlist, in factory syntax (9.1). `plan_tools` covers spec and plan runs. `build_tools` covers build and test runs. A drafted-intent run uses `read_only` with no tools. `{change}` expands before matching, so each entry is an exact argv. | `shell(openspec <exact args> {change})` |
| `build_writable_spec` | What the build may change in the spec | task check-offs |
| `env`, `forbidden_env` | Fixed variables; must-be rules added to the top level (8.6) | `OPENSPEC_TELEMETRY=0` |
| `install` | Runner-image install: the pinned version only. The argv and sha256 come from the core's table (13.9). | see 10.1 |

- **Choice: change name.** The factory pre-assigns it from the key, as `<key-lower>` (for example `abc-123`), and passes it as `{change}`. The folder that `spec_change_re` captures must equal it. Plan and build runs take it from the approved marker.
- **Choice:** for OpenSpec, `proposal.md` and `specs/` are the spec, and `design.md` and `tasks.md` are the plan. Whether one command can write only the spec files is not in records (OQ 2). Spec Kit has separate `/speckit-specify` and `/speckit-plan` commands [S-0008].
- The example prompts come from the workshop template. The records show different command names: OpenSpec `/opsx:propose` and `/opsx:apply` [S-0017, S-0029], Spec Kit `/speckit-specify` and `/speckit-plan` [S-0008]. **Choice:** each block pins prompts per framework version and tests them.

Pre-test (internal), Nov 15, 2026, one run each on a small sample app:

- OpenSpec 2.0.0 ran unattended. State lives only in repo files.
- Spec Kit 1.4.0 ran unattended if the pipeline set the current-spec pointer. With `SPECKIT_COPILOT_ALLOW_ALL_TOOLS` not set to 0, it added `--yolo` when it called Copilot itself.
- BMad 6.12.4 ran with conditions. It needed `shell(uv:*)`, which allows any Python. Its auto-build needed `git add` and `git commit`. The allowlist rules in 9.1 refuse `uv:*`. So BMad cannot run until OQ 43 is solved.
- Internal, workshop template spike: total credits for spec plus builds were about 65 (OpenSpec), 84 (Spec Kit) and 197 (BMad) on one ticket.

*Spec Kit and BMad columns: [ext-frameworks.md](ext-frameworks.md#103-spec-kit-and-bmad-columns-per-framework-config-block).*

**10.4 Cost Per Framework (Internal).** Moved to [ext-frameworks.md](ext-frameworks.md#104-cost-per-framework-internal).

## 11. Cloud and Local Runtime

### 11.1 Cloud: Native Runner Only

| Runner | Trigger facts | Limits and plan facts | Secret scoping facts |
|---|---|---|---|
| GitHub Actions | `issues`, `issue_comment`, `pull_request`, `workflow_dispatch`, `pull_request_review` [S-7492]. Cron [S-7518]. Required-check workflows need `merge_group` [S-7492]. | Claude Action consumes Actions minutes on GitHub-hosted runners [S-7518]. Runner egress limits not in records (OQ 25). | `permissions:` at workflow or job level [S-7493]. Fork PRs get no secrets [S-7492]. |

Trigger paths for the core set:

| Tracker × host | Path | Evidence |
|---|---|---|
| GitHub Issues × GitHub | Native `issues` and `issue_comment` events [S-7492]. Gates 1 to 4 are label changes. PR reviews by `pull_request_review` [S-7492]. Event jobs dispatch the factory workflow (12.4). | Every trigger event has a record, including `GITHUB_TOKEN` dispatch [S-7492]. |

- **Choice:** no Azure Pipelines in the core set. No record.

*Bitbucket Pipelines, GitLab CI: [ext-bitbucket-gitlab.md](ext-bitbucket-gitlab.md#111-bitbucket-pipelines-and-gitlab-ci-cloud-native-runner-only). Jira and YouTrack paths: [ext-jira-youtrack.md](ext-jira-youtrack.md#111-jira-and-youtrack-cloud-native-runner-only).*

### 11.2 Local Mode

- Same core, same config, same checks. `factory check` runs the check step locally. Commands in [11.4](03-reference.md#114-cli).
- **Choice:** logs and state live outside the repo, under the user's home folder. Internal: the workshop template refused a log folder inside the project, because a call there would load the project's agent config.
- **Choice:** the core runs `git` without repo hooks, fsmonitor, external diff or pager, and checks `.git/config` and hooks for changes after each harness call. Internal: the workshop template did this and called it extra protection, not a boundary.
- **Choice:** local pushes go only from a host-side clone that the harness cannot write (8.3).
- Local runs have weaker guardrails than the cloud. Internal: the workshop template named these limits: the agent runs as the user, sees the user's environment, and tests run agent-written code. Section 8.3 lists the local controls.

### 11.3 Dev Container Option

- A dev container runs Claude Code in Docker, locally or in Codespaces [S-7510]. `devcontainer.json` follows the Dev Container spec [S-7513].
- Commands run inside the container, not on the host [S-7510]. The bind-mounted workspace stays writable from inside [S-7510].
- With skipped permissions, a dev container does not stop a malicious project from exfiltrating anything inside it, including `~/.claude` credentials [S-7510].
- Use dev containers only with trusted repositories [S-7510]. Avoid mounting host secrets. Prefer repository-scoped or short-lived tokens [S-7510].
- The vendor example container has a default-deny iptables firewall [S-7509]. **Choice:** the factory reuses that pattern for egress control (12.5).
- Codex: with `--sandbox danger-full-access` or `--dangerously-bypass-approvals-and-sandbox` inside the container, a malicious project can exfiltrate anything available inside the dev container, including Codex credentials [S-7471]. The docs advise `danger-full-access` inside a container that is the intended boundary. They also say to keep the Linux sandbox enabled if the profile grants the capabilities bwrap needs [S-7471]. The factory forbids `danger-full-access`. So Codex in a container depends on the container profile granting bwrap capabilities (OQ 24).
- **Choice:** for people in `gate1_actors`, `intent_approvers`, `spec_approvers`, `plan_approvers` or CODEOWNERS, the dev container or separate UID is the local boundary (8.3). For others, it is an option. The forbidden flags apply inside it too.

**11.4 CLI.** Moved to [03-reference.md](03-reference.md#114-cli).

## 12. Security and Guardrails

### 12.1 Threat Model

- **Attacker inputs:** ticket summary and description, comments, attachments, linked pages, repository content (README, AGENTS.md, code), framework templates, harness config files in the repo.
- **Assets:** tracker and Git write tokens, trigger tokens, model token, CI secrets, the default branch, the CI definitions, private code, approvers' local credentials, people's time and money.
- **Assumption:** the agent step is compromised (Principle 1).

### 12.2 Ticket Text Is Untrusted

- **Choice:** ticket text enters prompts only inside delimited data blocks, with a rule that it decides what the plan says, never which tools run. Internal: both prior-art factories did this. Nobody can verify the model obeys, so the controls below assume it does not.
- **Choice:** the plan run reads the approved spec, and the build reads the approved spec and plan, not the ticket text.
- **Choice:** ticket text over `caps.max_ticket_chars` stops the run. Internal: factory-base capped ticket text at 20,000 characters.
- Prompt injection and excessive agency are OWASP LLM01:2025 and LLM06:2025 [S-7511]. The record has titles only, no mitigation text (OQ 27).
- Codex docs: prompt injection can make the agent follow untrusted instructions [S-7471].
- MCP spec: tools represent arbitrary code execution. Tool descriptions are untrusted unless the server is trusted [S-7507]. **Choice:** all MCP servers off in the agent step.

### 12.3 Split Reading From Acting

- Evidence for the pattern: the Codex docs show a Codex job with only `contents: read` and a separate `open_pr` job with repository write but no `OPENAI_API_KEY` [S-7466]. Do not set the API key at job level, because build scripts, tests, lifecycle hooks or a compromised action in the same job can read it [S-7466].
- A practitioner post quotes a design-patterns paper: once an agent ingested untrusted input, it must be constrained so that input cannot trigger consequential actions [S-7512]. Practitioner source, not vendor docs.
- **Choice:** the step table in 6.1 and the hand-off rules in 6.7. Only publish acts on agent output.
- Internal: the workshop template's post step re-derived the run from `in/` and compared `out/` with it. Each step aborted if it saw another step's token.

### 12.4 Narrowly Scoped Tokens Per Step

| Token | Holder | Rights | Steps | Evidence |
|---|---|---|---|---|
| Model token | technical user or org key | model requests only, no repo access | agent, or the egress proxy (12.5) | Internal: factory-base used a Copilot PAT with "Copilot Requests" only. `CLAUDE_CODE_OAUTH_TOKEN` [S-7518] is tied to one person *(inference)*. |
| Tracker read token | tracker bot | browse, read comments and history | fetch | **Choice:** separate from write where the tracker allows (OQ 7). |
| Tracker read and write token | tracker bot | read, plus add comment and transition [S-7123, S-7124]. **Choice:** no admin, no approver role, no editing of own comments. | guard (all its markers and moves, 6.1), publish, failure job | Internal: factory-base's bot role. |
| Git read | runner default | read repository | guard | GitHub `permissions:` at workflow or job level [S-7493]. Internal: Bitbucket explicit read-only `auth` per step. |
| Git read and write | Git bot (GitHub App, mandatory on GitHub, 6.3) | read; push `factory/*`, open PR, request review, set status; never the default branch | publish | GitHub App installation token [S-7493]. Bitbucket scopes: OQ 16. |
| Trigger token | tracker automation | start the factory pipeline only. **Choice** and requirement; whether each host can scope a token this way is not in records. | none in the runner | GitLab: impersonates a user's project access; a leaked token can force an unscheduled deployment or try to access CI/CD variables [S-7499]. Bitbucket: the caller picks branch or commit and can send pipeline YAML [S-7112]. Internal: factory-base used a Pipelines-write-only token in a hidden header. |

Secrets only from default-branch definitions:

- **Choice:** a step that holds a secret runs only from a workflow definition on the default branch.
  - GitHub: event jobs (`issues`, `issue_comment`, `pull_request_review`) hold no secrets. They drop comments from accounts below triage access, since business approvers may lack write access (general GitHub knowledge, not in records). Then they dispatch the factory workflow on the default branch with the ticket key. The guard still decides. Factory secrets live in the environments `factory-guard`, `factory-fetch`, `factory-agent`, `factory-publish` and `factory-failure`. Each has a deployment-branch policy that allows only the default branch.
  - GitLab and Bitbucket: [ext-bitbucket-gitlab.md](ext-bitbucket-gitlab.md#124-gitlab-and-bitbucket-secret-scoping-narrowly-scoped-tokens-per-step).
  - None of these host settings, and no tier availability, is in records (OQ 39). `doctor` fails when the host tier lacks branch-restricted secret stores.
- **Choice:** treat a trigger token as equal to every secret the triggered run can read [S-7112, S-7114, S-7499]. The caller can choose the ref and the variables, and on Bitbucket can supply the pipeline YAML [S-7112]. A run on the default ref with injected YAML or overriding variables must still get no factory secret. The trigger token must not push to the default branch. **Bitbucket and GitLab stay core in name only, and do not go live, until a mechanism passes attack test 21b.**
- **Choice:** the guard asserts that the run's ref is the default branch. That is defense in depth only: a run from another ref need not run the guard at all. The host setting is the control.
- Copilot redacts the values of `GITHUB_TOKEN` and `COPILOT_GITHUB_TOKEN` by default [S-7464].
- **Choice:** the agent job gets no `id-token: write`. If a model provider needs OIDC, the trust policy binds to the agent environment. The Claude Action's OIDC federation needs `id-token: write` [S-7518].
- **Choice:** every step runs the environment allowlist of 11.4 first and aborts on unknown names. Internal: factory-base.

### 12.5 The Lethal Trifecta

- The trifecta is private data, untrusted content and external communication [S-7512]. Practitioner blog post from June 16, 2025, not vendor docs. Its advice to avoid the combination entirely addresses end users who mix tools. For developers, the post points to a design-patterns paper with six patterns [S-7512].
- In the agent step, private data (the code) and untrusted content (the ticket) are always present. So the design removes external communication:
  - No network tools, no web fetch, no MCP. **Choice:** the adapter disables harness web tools.
  - No tracker or Git tokens.
  - The model endpoint remains a channel, for example through another API key or stored files. Residual risk, narrowed by the proxy below.
  - The only output is a patch and a result file. Both pass the check step and a human gate.
- **On hosted runners the trifecta is not closed.** Shell commands can reach the network, and runner egress limits are not in records (OQ 25). The test step runs agent-written code next to the private code, with network access.
- **Choice: go-live requirements.**
  - Default-deny egress in the agent and test jobs: the dev container firewall pattern [S-7509], or a self-hosted runner with restricted egress. The agent may reach only the model endpoint. Tests reach nothing. Dependencies install at image build.
  - **Choice:** an egress proxy adds the factory's model key. It rejects requests that carry other credentials and paths other than inference. It also inspects the request body and rejects server-side tool types and MCP-server or container fields (such fields are not in records). Pattern: Claude cloud sessions keep the GitHub token in a proxy outside the sandbox [S-7509]. Whether each harness accepts such a proxy, and where it runs, is not in records (OQ 25).
  - While egress is open, `doctor` flags it, and attack test 22 fails.
  - Until egress is closed, build runs get no shell tool, and spec and plan runs only exact-argv entries with the pre-assigned change name (10.3). Pre-test (internal): `shell(uv:*)` allowed any Python.
- **Choice:** agent-written text in posted comments rejects links, code fences, HTML comments, hidden link definitions and invisible characters. A comment is a channel to people and a possible exfiltration path. Internal: the workshop template scanned for links, HTML comments, link definitions and invisible characters.
- **Choice: copy detector.** Posted text fails when it contains 40 or more consecutive non-whitespace characters that also occur in a `base.tar` file, unless they also occur in the ticket text. The detector removes whitespace and slides a 40-character window over each line.
- **Choice:** refine and intent runs get no code export, only the ticket and the readiness criteria. Only tickets whose reporter is in `reporters` may start refine or intent (OQ 32, OQ 33).
- **Choice:** tracker readers must be a subset of repo readers, since posted text may describe code. Otherwise the team records it as an accepted risk. How to check and record it is open (OQ 33).

### 12.6 Sandbox Limits Per Harness

| Harness | What the sandbox covers | What it misses |
|---|---|---|
| Claude Code Bash sandbox | Shell commands. Linux and WSL2 use a namespace; macOS uses Seatbelt. A proxy with an empty domain allowlist [S-7508]. Linux needs `bubblewrap` and `socat` [S-7508]. | Off by default. Falls back to unsandboxed on failure by default. File tools, MCP servers and hooks run outside it. Reads the whole computer except denied dirs, including credential files. Inherits environment variables. Proxy does not inspect TLS. Broad domains enable exfiltration. `docker` commands are incompatible with the sandbox. In an unprivileged container, bubblewrap cannot mount a fresh `/proc`; the weaker `enableWeakerNestedSandbox` mode is for use only when the outer container isolates [S-7508]. An allow rule also approves an unsandboxed retry [S-7508]. |
| Claude `srt` runtime | Constrains tools, hooks and MCP. Network denied by default. Denies `.git/hooks`, `.mcp.json`, `.claude/commands`, `.claude/agents` [S-7509]. | Not what the session creates later, such as a `git clone`. Not on native Windows [S-7509]. |
| Claude cloud sessions | Managed VM, egress allowlist proxy, GitHub token in a separate proxy [S-7509]. | Needs a Claude subscription [S-7509]. Not a runner the factory controls *(inference)*. |
| Codex | OS sandbox, network off by default [S-7471]. | Proxy does not filter web search, MCP or connectors. Project MCP servers can run commands outside the sandbox [S-7466]. May not work in Docker when the host or container blocks namespace, setuid bwrap or seccomp operations [S-7471]. |
| Cursor CLI | `--sandbox enabled`; `sandbox run --network` defaults to false [S-7481]. | `sandbox disable` switches to allowlist mode [S-7481]. Scope not in records. |
| Copilot CLI | With assisted approval, sandbox protections still apply [S-7464]. S-7465 advises local or cloud sandboxing before allow-all. | Scope not described. A shell command can do anything the user account can [S-7465]. (OQ 20) |
| OpenCode | Policies [S-7475]. | Shell runs with the host user's authority [S-7475]. |

- **Choice:** the runner container, its egress rules and its credentials are the boundary, not the harness sandbox. Blueprint v1 (internal) reached the same conclusion from the pre-test.
- **Choice:** the agent and the test step run as an unprivileged user, without sudo. Afterwards, the core kills all their processes. The PATH directories and the extracted core sit outside the writable workspace. Internal: factory-base's agent step did this and kept root's environment out of reach.
- **Choice:** keep harness sandboxes on wherever they work. A sandbox failure fails the run.

### 12.7 Webhook Signature Verification Per Host

Used by `verify_delivery` (see 6.6). In the core set, no raw delivery reaches the core.

| Source | Header | Algorithm | Secret | Replay and dedupe |
|---|---|---|---|---|
| GitHub | `X-Hub-Signature-256`; `X-Hub-Signature` is SHA-1 [S-7490] | HMAC SHA-256 recommended [S-7490] | sent only if configured [S-7490] | No timestamp in records. Retries not in records (OQ 15). |

*Other rows: Jira Cloud and YouTrack in [ext-jira-youtrack.md](ext-jira-youtrack.md#127-jira-cloud-and-youtrack-rows-webhook-signature-verification-per-host). Bitbucket Cloud and GitLab in [ext-bitbucket-gitlab.md](ext-bitbucket-gitlab.md#127-bitbucket-cloud-and-gitlab-rows-webhook-signature-verification-per-host). Linear and Azure DevOps in [ext-later.md](ext-later.md#127-linear-and-azure-devops-rows-webhook-signature-verification-per-host).*

- **Choice:** verify on the raw body before parsing. Constant-time compare, as GitLab's docs say [S-7497].
- **Choice:** require a secret everywhere, even where the source makes it optional.
- **Choice:** take the algorithm from adapter config, never from the header name.
- **Choice:** a later receiver keeps a dedupe store of delivery IDs wherever the source gives no freshness rule (Jira, GitHub, Bitbucket). Where it does (GitLab, Linear), the receiver also rejects stale deliveries.

### 12.8 Deterministic Checks

The check step (no secrets) runs every row offline over `in/` and `out/`, except rows that need live state: Kill switch (with the ticket's stopped state), Ticket hash, and the run counts under Caps. Those run in guard and publish only. Publish re-runs every row.

| Check | Phase | Rule |
|---|---|---|
| Key pattern | all | Ticket key matches `key_pattern` before any use. Branch names come only from the checked key. |
| `init` complete | all | The three conditions of 13.8, on the default branch. First check of every command. |
| Kill switch | all | `enabled` on the default branch and the ticket's stopped state. At start and before each write. |
| Ref | all | The run's ref is the default branch (12.4). |
| Ticket hash | intent, spec, plan, build, test | Summary and description match the `gate1` marker. |
| Forbidden flags and env | all | Matching rules in 8.6, before start. |
| Harness config scan | all | Config that would loosen permissions stops the run, for example a project policy that allows all, or Cursor `approvalMode: unrestricted` [S-7477]. Claude without `--bare`: any MCP server, and any hook not in `harness.project_config_allow` (9.3). A link named `.claude` stops the run too, since the scan cannot look into it (ADR-0057). **Choice.** |
| Patch-only hand-off | all | Only a patch leaves the agent step. Never `.git`. Applied to a fresh export of the input commit (6.7). Internal: factory-base. |
| Patch validation | all | Paths, modes. Each applied file keeps every line: old count, plus added, minus removed. No control character or `"` in a path. ASCII digits in hunk headers. A `\ No newline` line only after the last line of its side, in the last hunk. An added file has no old mode, a deleted file no new mode. No symlinks, submodules, binary hunks or new executable bits. Apply rules in 6.7. Internal: factory-base checked file modes. |
| Protected paths | all | Any change under `protected_paths` fails, except `doc_paths` in spec and plan runs. Harness config names fail even there (8.6). |
| Spec and plan scope | spec, plan | An intent run writes no file: it returns the text in a result file, and the core writes `intent.md` (7.7). Only added files in one change folder of the chosen framework, matching `spec_files` or `plan_files`, with the required files. File names match `^[a-z0-9._/-]+$`, case-insensitive. Or only a result file. Internal: factory-base. |
| Build and test scope | build, test | Only `build_paths`. A `build` result changes at least one file. A test run may also add `test.md`. No spec or plan change beyond task check-offs that keep their line in place. |
| Rendered content | intent, spec, plan, test | No remote images, raw HTML, HTML comments, link reference definitions or links to other hosts in any deliverable file. A hit rejects the patch. Approvers get plain-view links. |
| Secret scan | all | Known token patterns and the values of the step's own secrets. |
| Invisible characters | all | Invisible, bidi and control characters in the patch and in posted text. |
| Posted text | all | Rules and copy detector in 12.5 (no copy check in refine, which has no `base.tar`). Questions within `max_question_chars`. |
| Marker forgery | all | No line in agent-written text starts with `FACTORY v` or `[AI]`. |
| Size | all | Patch size and comment size caps. |
| Test command | build, test | Named command only, split with `shlex.split`. No shell metacharacters, inline code or wrappers. Internal: the workshop template parsed it, and called it a config check, not a boundary. |
| Tests | build, test | Test step without secrets and, once in place, without egress. |
| Events | all | Usage and final text from harness events (6.4). Denied calls go to the log only. Unknown event format is a warning, then a stop in the cloud. **Choice.** |
| Result schema | all | `out/result.json` matches 8.9. |
| Caps | all | `caps.step_minutes` per job, `caps.max_turns`, runs per ticket and per repo per day, harness credit caps where they exist. |

### 12.9 Caps on Time and Cost

- **Choice:** every step has a timeout. Internal: Blueprint v1 used 30 minutes or less; its longest pre-test run took 3.3 minutes.
- Harness caps: Claude `--max-turns` [S-7518]. Copilot credit cap is soft, per pre-test (internal). Codex, Cursor and OpenCode caps are not in records.
- **Choice:** run caps count only runs that posted a `start` marker, so ignored triggers (exit 10) cost nothing. Per ticket, the guard counts markers. Per repo, it lists runs through the runner API, filtered by the key input; per-host support is not in records (OQ 10). Crashed runs count once they posted `start`. A ticket that loops hits a hard stop.
- **Go-live requirement:** a provider-side budget on the model token. Not in records (OQ 10).

### 12.10 Kill Switch

- **Choice:** two stops with different speeds.
  - **Fast, one ticket:** any person with tracker rights sets the ticket to stopped (Jira status or GitHub label). It takes effect at the next check: run start or before the next write.
  - **Slow, global:** `enabled: false` in `.factory/config.json` needs a reviewed PR to the default branch. It takes effect for runs that start after the merge.
- Revoking the model token stops all agent steps at once, outside the factory.
- Only a person leaves the stopped state.
- Internal: factory-base's "Factory gestoppt" status worked this way.

### 12.11 Branch Protection and Human Approval Before Merge

- Facts on required checks, status pinning, code-owner review and admins are in 6.3 and 7.4.
- A protected branch can require the branch to be up to date with the base branch before merging [S-7519]. Protected branches block force pushes by default [S-7519]. Only one branch-protection rule applies at a time [S-7519]. Rulesets are an alternative [S-7505].
- Claude on GitLab: every change flows through an MR, so approvals still apply [S-5049]. Jira vendor statement: keep a human in the loop where you need one [S-7486].
- **Choice:** the factory never pushes the default branch. Only people merge. Bitbucket and GitLab enforcement is OQ 3.
- **Choice:** project checks run on factory PRs and are never skipped. Skipped required checks count as passing [S-7519]. The required set is the factory status plus the project's checks.
- **Choice (go-live blocker): project CI runs agent code.** Every workflow or pipeline that can run on `factory/*` or `factory-local/*` must do one of two things. It runs on the same egress-restricted runner. Or it waits until a person approves the run. Either way, it gets no secrets and a read-only token (`contents: read`). An approval lifts only the egress limit, and only after a Gate 5 reviewer has read the diff. The approval mechanism per host is not in records. `doctor` checks secrets and the token through the host API and fails on any finding (13.3). Attack tests 22 and 27 cover project jobs.
- Avoid `pull_request_target` for anything that runs PR code. Running untrusted code there can cause cache poisoning and unintended write or secret access [S-7492].
- **Choice:** no CI caches and no cache credentials in factory jobs. Internal: Blueprint v1 noted caches are shared across the repository. Caches written by default-branch runs can reach other runs (general CI knowledge, not in records).

### 12.12 Supply Chain and Release

- **Choice:** pin core, harness and framework versions. Upgrades go through a reviewed PR. The agent step downloads nothing.
- **Choice:** workflows pin third-party actions by full commit SHA. `doctor` rejects unpinned `uses:` lines.
- **Choice: release distribution.** The core ships as one compiled file per OS and CPU, `factory`, run as `factory <cmd>` (17.1). The download step in the workflow file holds its version and the file's sha256 as literals, never as a pipeline variable. Every job re-verifies the sha256 before it runs the file. Local installs download the file for their OS and CPU, with its own sha256. Releases are GitHub Releases of the factory's repo, which holds the source (ADR-0059). Signing beyond the attestation is open (OQ 42).
- **Choice:** the project builds its runner image from lockfiles, with harness and framework at pinned versions. It references the image by digest. The image build checks installers by hash and runs pipe-to-shell installers only there.
- Internal: Blueprint v1 required pinned versions, lockfiles, checksums and an image by digest.
- Installer facts: Copilot via `npm install -g @github/copilot@VERSION` [S-7464]. Cursor via `curl ... | bash` [S-7477]. Claude Code can be pinned with `npm install -g @anthropic-ai/claude-code@X.Y.Z` in a Dockerfile [S-7510].

**12.13 Tests Before Go-Live.** Moved to [03-reference.md](03-reference.md#1213-tests-before-go-live).

**12.14 Threat Table.** Moved to [03-reference.md](03-reference.md#1214-threat-table).

## 13. Plug-In Effort

### 13.1 What a Project Adds

Nine setup items: five committed files (the first five rows) and four items outside the repo. `init` also commits its report, `.factory/assessment.md`, which is not a setup item. Go-live adds four more items: closed egress with the proxy, a provider budget, passed attack tests, and data-protection sign-off (13.2 steps 9, 10, 12).

| Artifact | Content | Who owns it |
|---|---|---|
| `.factory/config.json` | Section 8.6 | factory owners via CODEOWNERS |
| `.factory/dod/*.md` | Definition of done per phase. The intent file holds the ticket readiness criteria (13.4). Internal idea from both prior-art factories. | factory owners |
| Runner workflow | `.github/workflows/factory.yml`, a `bitbucket-pipelines.yml` section, or a `.gitlab-ci.yml` include. Pins the core release by sha256 in its download step, the image by digest and actions by commit SHA. | factory owners |
| CODEOWNERS entries | Code paths (Gate 5), `.factory/`, CI files, lockfiles (a named group), and CODEOWNERS itself, as S-7505 recommends | repo admins |
| SDD framework setup | For example `specify init --here --force --non-interactive --integration claude` [S-0008] | project team |
| Bot accounts | One tracker bot. One Git identity (GitHub App, mandatory on GitHub, 6.3 [S-7493]). | org admins |
| Secrets | Model token, tracker read and write tokens, Git write token, in environments limited to the default branch; trigger token in the tracker automation | org admins |
| Tracker setup | States or labels, gate restrictions, approver groups, stopped state, automation rules | tracker admins |
| Branch protection | Required factory status and project checks, code-owner review, no direct pushes; `factory/*` excluded | repo admins |

### 13.2 Install Checklist

1. Create the bot accounts, the tracker states or labels, and the approver groups. Give approvers read access to the repo, or triage access on GitHub Issues (7.3).
2. Run `factory init` locally. Read the assessment (13.5, 13.6). Run `factory init --apply <hash>` and open a PR with the new files.
3. Install the framework setup files and commit them.
4. Add the CODEOWNERS entries of 13.1.
5. Create secrets, one environment per step (`factory-guard`, `factory-fetch`, `factory-agent`, `factory-publish`, `factory-failure`), limited to the default branch. No repository-wide secrets.
6. Add the runner workflow. Protect it with CODEOWNERS.
7. Set branch protection or rulesets on the default branch. Exclude `factory/*`.
8. Restrict the gate moves where the tracker allows it. Add the automation rule with the trigger token.
9. Close egress for the agent, test and project jobs on factory branches, behind the proxy (12.5, 12.11). Set a provider-side budget on the model token.
10. Confirm data-protection approval for sending ticket text and code to the model provider. Internal: both prior-art factories required this.
11. Rerun `factory init` until no `null` value remains, so it completes (13.8). Set `enabled: true` by hand. Merge both through a PR. Run `factory doctor` and fix every finding. Start the trial test run (`factory run-tests --trial`, 11.4) in the real runner. It must pass without egress, within `step_minutes`.
12. Run the attack tests (12.13) on a throwaway ticket.
13. Name a person who owns `.factory/` and decides on new tool allowances.

### 13.3 `doctor`: Setup Check

**Choice:** a deterministic, read-only command. No harness call. It checks:

- Config schema and forbidden lists present.
- CODEOWNERS on the default branch covers code paths, `.factory/`, CI files and itself [S-7505]. `doctor` reads it as GitHub does and reads unclear syntax against coverage. The check fails after 500,000,000 matching steps. In Python, `build_paths` matching in `init` and `doctor` stops after 10 seconds (ADR-0055).
- Required factory status, project checks and code-owner review configured, where the host API shows it.
- The six definition-of-done files exist in `.factory/dod/` and parse. Each `[auto]` name is known (7.9).
- With `debug.trace`: the agent job holds no model key, and the repo is not public (16.2).
- Through the host API: no secrets at repository or org level outside default-branch-only environments [S-7114], and a read-only default workflow token. Fails when the host tier lacks branch-restricted secret stores (OQ 39).
- Stale-approval dismissal and approval of the most recent push on the default branch. Without them, or if `doctor` cannot verify them, revise-build refuses while the build PR has any approval (7.6). Host settings not in records (OQ 5).
- Factory workflows: each equals the template that the running program ships. Only the placeholders differ (ADR-0054). Nobody edits these files by hand.
- The text lint on them: the core pinned by sha256, the image by digest, actions by commit SHA, `permissions:` set [S-7493], and the 12.11 rules for jobs on `factory/*` or `factory-local/*`. These are text heuristics, since the standard library has no YAML parser. Its warnings are not a boundary. The project's other workflows stay unchecked.
- Egress from the agent, test and project jobs on factory branches is closed, and the proxy is in place.
- Any other check that `doctor` cannot verify fails.
- `gates.spec_approvers` and `gates.plan_approvers` are set. On GitHub Issues, each approver has triage access.
- Bot ID matches `whoami()`.
- `init` completed (13.8), and no assessment blocker (13.6).
- Harness and framework versions match the pins.

### 13.4 Ticket Readiness Check

- Internal: one read-only harness call writes a verdict with `ready` or `not_ready`, reason IDs and questions. Reason IDs come from headings in the readiness file.
- **Choice:** it is the model part of the intent check (7.7). It runs at the start of the intent phase and in refine runs. In a refine run, a not-ready verdict posts an `[AI]` comment only; the ticket stays in backlog. In an intent run, it posts the comment and moves the ticket to intent waiting. The criteria sit in `.factory/dod/intent.md`.

### 13.5 `init`: Setup and Configuration

**Choice.** A person runs `factory init` in the project repo on a developer machine. With no `.factory/config.json`, it sets the project up:

1. Detect what the repo shows.
2. Ask the configuration questions, with detected values as defaults.
3. Assess the project from the repo and the answers (13.6).
4. Show the report and the proposed files as a diff.
5. `factory init --apply <hash>` writes exactly that diff, named by the hash shown with it. The change goes through a PR.

`factory init --scan` asks nothing and prints what the repo alone shows.

| Question | Detected default | Config key (8.6) |
|---|---|---|
| Where do the tickets live? Jira site or GitHub repo | GitHub Issues for a GitHub remote | `tracker.type`, `.site` or `.repo` |
| What do ticket keys look like? | Jira: candidates from commit subjects, with counts; a person confirms. GitHub Issues: `^[0-9]+$` | `key_pattern` |
| Which status or label marks each state? | GitHub Issues: `factory:*` labels. Jira: none | `tracker.states` |
| Which account is the bot? | none | `tracker.bot_account_id` |
| Who passes Gate 1, starts runs and comments? | none | `tracker.gate1_actors`, `.reporters`, `.comment_authors` |
| Which tracker account is which host user? | none | `identities` |
| Which Git host and default branch? | Git remote | `git_host.*` |
| Which harness, version and model? | installed harness CLIs and their versions; no default model | `harness.*` |
| Allow the hooks found in harness config? | no | `harness.project_config_allow` |
| Which SDD frameworks, and which by default? | existing artifacts (13.6) | `frameworks.enabled`, `.default` |
| Which command runs the tests? Which paths may a build change? | build files, source and test folders | `test_command`, `build_paths` |
| Who approves specs, and who approves plans? Four eyes? If not, who accepts the risk? | none | `gates.*` |
| How eager are questions in each phase? | shipped defaults | `phases.*` |
| Codex only: any fallback instruction file names? [S-5074] | none | entries in `protected_paths` |

Everything else keeps its shipped default.

Rules, all **Choice**:

- **A new config always says `enabled: false`.** A person turns it on by hand, in a PR (13.2 step 11).
- "Not known yet" is a valid answer. `init` writes `null`, which is legal only while `enabled` is `false`. A rerun asks for the `null` values only.
- Each other answer must pass the 8.6 schema. Otherwise `init` asks again.
- `init` asks for no tracker or Git token and calls no tracker or host API. It installs no framework (`config` does, 13.9), creates no account and changes no host or tracker setting.
- The report ends with the open steps, grouped by who can do them: tracker admin, org admin, repo admin.
- One repo has one `test_command` and one `build_paths` list. With several build roots, `init` warns. A wrapper script that runs all tests belongs in `protected_paths`.
- `--apply` writes `.factory/config.json`, the six `.factory/dod/*.md` files (only those that do not exist yet) and `.factory/assessment.md`. All sit under a protected path. The report has no timestamps. With no `null` value left, the config also gets the `init` block (13.8).
- Answers and the proposed diff stay in a draft under the user's home folder. `--apply` scans again. With no draft, another hash, or a changed `HEAD` or target file, it writes nothing (exit 2).
- Questions need a terminal (exit 4 without one). `--scan` and `--apply` do not.
- The vertical slice (Section 1) builds everything here except the model review (13.6).

**Choice: the repo is hostile input.**

- No repo code runs: no build, test, hook or package manager.
- `init` reads committed files as Git blobs, never through the work tree. It does not follow committed symlinks.
- A committed config that exists but cannot be read safely stops `init` before any question (exit 4). It never counts as absent (ADR-0053).
- The repo listing has limits on records, bytes and time. Above them, or with a path listed twice, the command stops with exit 1 (ADR-0058).
- Git runs plumbing commands in a temporary Git directory without the repo's config, hooks or attributes, with system and global config off. `init` reads the remote URL from `.git/config` as data and keeps only owner and repo, never credentials in the URL.
- Child processes get the 11.4 environment allowlist. `init` resolves each program to an absolute path and refuses one inside the repo, from a relative `PATH` entry or from a world-writable folder.
- `--apply` refuses a symlink or special file at a target or its parent folders.
- Repo text gets escaped where people read it: control, format, private and line-separator characters, and invalid bytes. This covers the report, the diff of `init`, `doctor`, `config validate`, `config show` and error lines. JSON output and written files hold the raw text (ADR-0056). The 12.8 invisible-character and marker checks run on the report.

### 13.6 Project Assessment

How well does the project suit agentic development? This is not the ticket readiness check (13.4).

**Choice: a deterministic scan.** It measures names, counts, bytes and lines, and matches fixed patterns. No model call. It skips vendored and generated files in size measures. The same commit, answers and version give the same report.

**Choice: findings, no score.**

| Level | Meaning |
|---|---|
| `blocker` | The factory cannot go live. `doctor` fails. |
| `gap` | Likely quality or safety risk. A person decides. |
| `info` | A measurement. |

Records hold no named, primary study of how size, tests or documentation affect agent success. BMad's docs report effects of documentation without naming the studies [S-0156] (OQ 47). So the report opens with the number of blockers and gaps and what it did not assess. It gives no score.

**Choice: dimensions.**

| Dimension | Measures | Blocker | Gap |
|---|---|---|---|
| Size | tracked files, lines, languages by extension, export size (OQ 44) | none | none: `info` only, until real projects give thresholds (OQ 46) |
| Build and tests | build files, lockfiles, test files, linter and formatter config, CI definitions | no test command or build path | no test files, lockfile, linter or formatter config, or CI definition |
| Application documentation | README, docs folder, architecture and decision records by file name, line counts | none | none: `info` only (OQ 46) |
| Agent instructions and rules | instruction files and rules folders (below) | none | see below |
| Existing SDD artifacts | framework folders (below) | none | see below |
| Factory fit | tracker-host pair, CODEOWNERS, harness config, symlinks, submodules, secret patterns | GitHub Issues with Bitbucket or GitLab (4.3); Jira (OQ 45); Bitbucket or GitLab (12.4); `codeowners` in `comment_authors` without a CODEOWNERS file (8.2); harness config that the 12.8 scan rejects; a link or submodule named `.claude` (ADR-0057) | a harness outside the vertical slice; symlinks or submodules in build paths (12.8); a tracked file that matches a secret pattern (path only, never the value) |

A scan cannot show that tests pass offline. The trial test run does (13.2 step 11).

**Instruction files.** The report lists each file with its size. It judges what the factory run loads, not only what a developer session loads.

| Harness | Loads on its own | Gap when |
|---|---|---|
| Claude Code | `CLAUDE.md`, `.claude/CLAUDE.md`, `CLAUDE.local.md`, `.claude/rules/`, and `@` imports up to four hops. By default, `AGENTS.md` only with none of the three `CLAUDE` files in the working directory or above; this needs v2.1.277+, and v2.1.281+ in some sessions, such as on Amazon Bedrock or with telemetry disabled. A setting can change the default [S-5045]. | `AGENTS.md` exists, and `CLAUDE.md` or `.claude/CLAUDE.md` neither imports nor links to it; a `CLAUDE.md` has 200 lines or more (vendor target: under 200 [S-5045, S-7241]) |
| Codex | `AGENTS.override.md`, else `AGENTS.md`, else fallback names, joined from the root down, up to 32 KiB by default [S-5074] | an override file hides an `AGENTS.md`; the longest chain exceeds 32 KiB |
| Copilot CLI | `AGENTS.md`, `CLAUDE.md`, `GEMINI.md`, `.github/copilot-instructions.md`, `.github/instructions/**/*.instructions.md` and `.claude/rules/**/*.md`, in the Git root and working directory, all merged [S-8104] | no further rule |

- **Choice:** for every harness, it is a gap when the factory run gets no instruction file.
- Claude's bare mode skips `CLAUDE.md` [S-7463]. The factory run then gets only what the adapter passes (9.3). Rules folders and subfolder files count as not loaded.
- Claude Code treats instruction files as context, not enforced configuration [S-5045]. **Choice:** the factory counts no rule in them as a guardrail.
- **Choice:** `init` writes no instruction file and no documentation. BMad's docs say most documentation written for agents makes them worse, and overview documents "were measured to hurt" [S-0156]. The same page limits its studies to context that code already shows, and reports gains from a short index of knowledge the model lacked. A person writes what is missing.

**Existing SDD artifacts.**

| Found | Framework | `init` |
|---|---|---|
| `openspec/specs/`, `openspec/changes/` [S-0026, S-0028] | OpenSpec | proposes `openspec`; counts changes outside `archive/` [S-0029] as `info` |
| `.specify/` [S-0008] | Spec Kit | `gap`: config block not filled yet (10.3) |
| `_bmad/` [S-0040], `_bmad-output/` (internal) | BMad | `gap`: cannot run yet (OQ 43) |
| `aidlc/` [S-0057, S-0058] | AWS AI-DLC | `gap`: out of scope (3) |
| `.kittify/` [S-7309] | Spec Kitty | `gap`: no adapter |
| `.kiro/` without `aidlc/`. AI-DLC also installs there [S-0296] | Kiro | `gap`: no adapter |

- Tessl and GSD: no artifact path in records, so no detection (OQ 48).
- **Choice:** artifacts of two or more frameworks are a `gap`: two sources of specs.
- **Choice:** `init` proposes only a framework with a filled config block, today OpenSpec (10.3).
- **Choice:** adapters own per-tool knowledge. Framework blocks list the folders that mark them, harness adapters implement `instruction_files`, and tracker and host adapters supply question defaults. The core keeps one data table for tools without an adapter.
- **Choice:** `init` never moves, converts or deletes another framework's files.

**Report.** One line per finding: level, dimension, path, fixed text from the core.

```
blockers: 1  gaps: 1  not assessed: whether tests pass offline
blocker  build         -            No test command.
gap      instructions  `AGENTS.md`  Claude Code skips it: CLAUDE.md does not import it.
info     size          -            1240 files, 96000 lines.
```

**Open question:** the exact patterns behind each finding, such as test files and secret patterns. The slice fixes them in one rule table with a test fixture per rule (OQ 50).

**Choice: optional model review, after the slice.** The scan cannot judge content. `factory init --review-docs` adds one model call. Until it ships, the flag exits 4.

- Needs the data-protection approval first (13.2 step 10), and the model credential. `init` passes that credential to the harness only.
- Runs in the 8.3 container or separate UID, in an empty folder, with every tool off and no user-level harness config. A harness that cannot do this is refused (OQ 49).
- Input, all inline as data blocks: README, architecture documents, instruction files, build files and the proposed config. `init` lists them and asks first.
- Fixed questions: Do rules contradict each other or the config? Do the named build and test commands match the build files? Does a document describe the architecture? Which files hold style rules? BMad's docs put style rules in a formatter, linter, hook or CI check [S-0281].
- **The answer holds no free text:** question ID, `yes`, `no` or `unsure`, and numbers of input files. So the call cannot carry file content into the report.
- It removes no scan finding, sets no blocker and changes no config.

### 13.7 `init` on an Existing Config Only Tightens

With a committed `.factory/config.json`, `init` asks only for `null` values. It reruns the assessment and updates the report. An invalid config stops it (exit 4).

**Choice:** it may propose only these changes. They come from the scan and the shipped lists, never from a model or from text in the repo.

- A person's answers for `null` values, and the `init` block once none remains.
- `enabled` to `false`, for a new blocker.
- New entries in `protected_paths`, as escaped literal file names.
- New `forbidden_env` entries with an empty value (the variable must be unset).
- New `forbidden_flags` entries that match no flag the adapter itself passes.

A person changes anything else by hand, through a PR.

- Internal: the workshop template's `init` read project docs in a read-only call. It proposed a test command, new tools, protected paths and deny rules. It refused anything that loosened the config. It never touched forbidden flags, prompts or caps. `--apply` wrote exactly the reviewed diff, and the change went through a PR.
- **Choice:** this design keeps the reviewed diff and drops the model proposals. A new tool or test command widens what runs, and project docs can carry prompt injection.

### 13.8 No Run Before `init` Completes

**Choice.** Every command except `init`, `doctor` and `config` first checks that `init` completed. `config` has to run on an unfinished config, since it fixes one. All three must hold on the default branch:

1. `.factory/config.json` passes the 8.6 schema and holds no `null` value.
2. It holds the `init` block.
3. `.factory/assessment.md` exists.

Otherwise the command exits 7 and says to run `factory init`. It posts nothing and moves no ticket, since the tracker settings may be missing. `doctor` reports what is missing.

- Completion is not approval to run. `enabled` must also be `true`, and `doctor` still fails on an open blocker (13.6). Blockers do not stop completion.
- The check stops a skipped setup, not an attacker: a person can write the `init` block by hand. CODEOWNERS review on `.factory/` is the control.

### 13.9 `config`: Show, Change, Validate, Install

**Choice.** `factory config` reads and changes `.factory/config.json`. A person runs it locally. It never runs in a cloud job.

Subcommands:

- `config show [--effective] [--json]`: prints the config. `--effective` adds shipped defaults and names the source of each value: file, framework block or default. The config holds no secrets, so nothing needs hiding.
- `config validate`: offline checks, listed below. Exit 0 or 4. Each failure names its key path.
- `config set <key> <value>`: proposes one change. Shows the diff and a hash. `config set --apply <hash>` writes exactly that diff to the working tree. The person commits it in a PR. Same pattern as `init` (13.5).
- `config framework add <name>`: adds the framework to `frameworks.enabled`, and installs it when missing.
- `config framework status`: lists each enabled framework as installed or missing, with its version and the pinned one.

Rules for `set`:

- The value arrives as JSON. It must pass the 8.6 schema. Unknown keys and bad values exit 4. No shell, no expansion.
- Only a change on the tightening list of 13.7 (a stricter value only) goes unflagged. Every other change is flagged as loosening, for example a change to `build_paths`, `comment_authors`, `identities`, `bot_account_id`, `key_pattern`, `project_config_allow`, `test_command`, framework tools, prompts and `doc_paths`, `intake.*`, `gates.readiness_*`, `artifacts.*`, `debug.trace`, `default_branch` and `tracker.states`. `--apply` on a flagged diff needs `--accept-loosening`. CODEOWNERS review on `.factory/` is the real control (13.8). The flag only makes the person read.
- `set` cannot write the `init` block. Only `init` does. It cannot shorten the core protected list (8.6).
- It writes the working tree only. It never pushes and never calls the tracker or the host.

`validate` checks the file, offline, with no token:

1. Schema: types, enums, required keys, no unknown keys (8.6).
2. Every regex compiles.
3. `tracker.states` maps every state of 7.1. No two states share a status or label.
4. Approver lists parse. `four_eyes: false` has a `risk_acceptance`.
5. Each enabled framework has a block. Its `spec_change_re` and `doc_paths` compile.
6. The six definition-of-done files exist and parse (7.9).
7. No `null` value is left, and the `init` block exists (13.8), once `enabled` is true.
8. No shipped `forbidden_flags` or `forbidden_env` entry is missing.

`doctor` stays the check for everything around the file: tokens, tracker states and groups, host settings, the runner (13.3).

Framework install:

- **When:** `config framework add`, or a `config set` that makes `frameworks.enabled` or `.default` name a framework that is not installed.
- **Installed means both:** the framework's marker folder exists in the repo (`openspec/`, `.specify/`, `_bmad/`, 13.6), and its CLI reports the pinned version (10.1).
- **Choice:** the install argv comes from a table shipped in the core: an exact argv and a sha256 for each download, per framework and version. Config names only the framework and the version. A config `install` field is never read. The core reads the framework block from the default-branch blob, never from the working tree. A version that is not in the table is refused. A floating version (`latest`, a range, none) is refused too.
- **Choice:** the install runs in a scratch copy of the tracked files. It uses the clean environment of 11.4 and runs in the 8.3 container or separate UID with no home folder mounted, so it cannot read `~/.ssh`, the host's CLI tokens or browser data. The network is on for the installer only. No token is present. `config` shows the file diff and a hash. `--apply <hash>` copies exactly that diff into the working tree. Stale draft, changed `HEAD` or unsafe target: exit 2.
- **Choice:** an installer is third-party code. `config` prints the exact command and runs it only after the person confirms, each time. It refuses an installer from inside the repo, from a relative `PATH` entry or from a world-writable folder, as 13.5 does.
- **Choice:** `--apply` refuses a symlink, a special file and any path under `.factory/`. It flags files outside the framework's own folders, such as harness commands. It writes them only with `--accept-outside`. Such files, for example `.claude/commands/*`, become prompts in every run. `config` lists each one with its hash in the diff, and `doctor` warns about harness command files that the framework did not ship.
- Install files land under protected paths (`.specify/`, `_bmad/`, `openspec/config.yaml`, harness folders). So CODEOWNERS review in the PR is the control.
- The agent step installs nothing (10.2). The cloud runner image gets the same pinned version from the project's image build (17).
- A framework that is installed at another version: `framework status` says so. `config` never upgrades alone. A bump is a `config set` of the pin, then a new install that shows its diff.
- Unattended install commands: Spec Kit has `specify init --here --force --non-interactive --integration claude` [S-0008]. OpenSpec and BMad have none in records (OQ 58).

`init` creates the config and tightens it. `config` makes explicit edits. A rerun of `init` and a `config set` can touch the same key. Whoever runs second sees the other's change in the diff.

**14. Comparable Systems.** Moved to [ext-later.md](ext-later.md#14-comparable-systems).

**15. Data Flow Summary Per Phase.** Moved to [03-reference.md](03-reference.md#15-data-flow-summary-per-phase).

## 16. Operations

- **Choice:** every bot comment names the run ID and links the run log.
- **Choice:** refusals post a `stop` marker with the reason and move the ticket to stopped (7.6). Ignored triggers log one line, exit 10 and post nothing. A ticket already in stopped gets no further markers. Internal: factory-base posted `FACTORY-STOP v1` and stayed silent in "Factory gestoppt".
- **Choice:** the core logs denied tool calls per project, redacted. Internal: the workshop template's `blocked.jsonl` fed `init`.

**16.1 Debugging a Run With Claude.** Moved to [ext-debugging.md](ext-debugging.md#161-debugging-a-run-with-claude).

**16.2 Run Trace.** Moved to [ext-debugging.md](ext-debugging.md#162-run-trace).

## 17. Dependencies

| Component | Needs | Evidence |
|---|---|---|
| Core | The compiled `factory` file (Go, standard library only), `git` | **Choice.** 17.1. |
| Core HTTP | Standard-library HTTPS client, no `curl` | **Choice.** Internal: prior art used the standard library. |
| Tracker and host adapters | Nothing beyond the core | **Choice.** REST over HTTPS. |
| Claude Code | Native binary *(inference: S-7508 says ripgrep is bundled with the native binary)*. Linux sandbox needs `bubblewrap` and `socat`; optional `@anthropic-ai/sandbox-runtime` via npm [S-7508, S-7509]. Dev-container Feature installs Node.js [S-7510]. | |
| Copilot CLI | Node and npm: `npm install -g @github/copilot@VERSION` [S-7464] | |
| Codex | A Git repo [S-7466]. Linux sandbox uses bwrap and seccomp [S-7471]. | Install method not in records |
| Cursor CLI | Shell installer on macOS, Linux, WSL; PowerShell installer [S-7477] | |
| Spec Kit, OpenSpec, BMad | See [10.1](#101-runtime-needs) | |
| Claude Action | Claude GitHub App, admin to install [S-7518]. `/install-github-app` only on github.com [S-7518]. | Not used by the core. Listed for comparison. |
| Runner | GitHub Actions, Bitbucket Pipelines or GitLab CI | [S-7492, S-7112, S-7499] |

The core stays small. The runner image does not: a harness plus one framework adds Node, Python or both.

**17.1 Core Language.** Moved to [ext-compiled-core.md](ext-compiled-core.md#171-core-language).

## 18. Challenge the Assumptions

1. **Is "ticket as channel" safe?** It mixes untrusted content with control. Anyone who can comment can put text into a prompt. The author rule stops forged `[AI]` results. `comment_authors` limits whose comments count, but not injection through their comments. Mitigation: the agent never acts, gates bind to commits, and the guard ignores comment text for decisions. Who may comment on factory tickets is OQ 33.
2. **Are comments a reliable queue?** No. Deliveries repeat [S-7487]. GitHub comments can be edited or deleted [S-7492]. Ordering guarantees are not in records. Comments have a size limit (internal: the template capped Jira comments at 30,000 characters). So the design never treats comments as a queue. Each run re-derives state from markers, history and commits, and is idempotent.
3. **Is one bot account per tracker enough?** For identity, yes. For least privilege, maybe not. One account means the guard's tokens and publish's tokens belong to the same identity. **Choice:** separate read and write tokens for the one bot, where the tracker allows. Seats and licensing are OQ 6.
4. **Do wrappers over three SDD frameworks add value?** The frameworks already reach many agents [S-0007, S-0017]. The factory adds gates, ticket I/O, guardrails and checks, not framework logic. The risk: framework internals (folder names, prompts, env switches) live in the factory config and break on upgrades. The prompt names in 10.3 already differ from the records. Pre-test (internal) showed different unattended behavior per framework. Keep blocks small, pinned and tested per version.
5. **Is the stdlib-only claim true?** Only for the core, and NFKC may need one Go module (17.1). The runner image needs Node, Python and `uv` for the frameworks and harnesses. "Few dependencies" is a property of the core, not the whole system.
6. **Is "native runner, no service" enough for all pairs?** Not in the records. Bitbucket and GitLab have no native runner trigger on issue events in the records (OQ 14). So gate moves there need tracker automation or a manual start, with the guard deciding (4.3).
7. **Is a status move a good approval?** It happens where business people already work. It names no version and follows no CODEOWNERS rule. The guard binds it to the files in the latest marker and checks the actor against a list (7.3, OQ 1).
8. **Is eagerness enforceable?** Only partly. What counts as a blocker is the model's judgment. The core enforces counts, rounds and the `never` level.
9. **Does effortless switching weaken the gates?** Local runs have weaker guardrails. A local spec or plan reaches its gate only after a CI promote run re-checks it and the bot posts the marker (8.4). A person still approves.
10. **One record or two?** The ticket holds the conversation. The repo holds the plan. The brief says the ticket stays the one record for Q&A. Principle 9 states which wins where.
11. **Does the harness sandbox protect the factory?** Not alone. Sandbox scopes are partial or undocumented [S-7508, S-7465]. The runner container and its egress rules are the boundary, and hosted runners do not close egress yet (12.5).
