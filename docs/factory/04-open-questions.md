# Open Questions and Conflicts

Part of the atra Agentic Factory design. Start at the [index](00-index.md).

One list for the whole design. Numbers stay fixed. Add new questions at the end.

## 19. Conflicts and Source Flags

Evidence conflicts that affect this design:

| # | Conflict | Effect on design |
|---|---|---|
| 1 | Jira triggers: S-7485, an undated beta page and likely the earlier one, supports work-item and field triggers only, no schedule. S-7486, vendor marketing from July 29, 2026, names scheduled triggers. | Do not rely on scheduled Jira triggers (OQ 8). |
| 2 | Jira plan requirement: AI features enabled [S-7485], and a paid plan with Rovo [S-7486]. Both can apply. | OQ 8. |
| 3 | OpenCode default: `ask` versus a default allow-all base policy and allowed `external_directory` [S-7475]. | OpenCode later (OQ 21). |
| 4 | Copilot: deny always wins, but `--available-tools` with `--excluded-tools` ignores the denylist [S-7465]. | Adapter never combines them (OQ 20). |
| 5 | Cursor `-p`: all tools [S-7481] versus approval rules apply [S-7477]. | Cursor later (OQ 22). |
| 6 | Gemini CLI pages carry a banner: for unpaid tier and Google One users, Antigravity CLI replaced Gemini CLI [S-7472, S-7474]. | Gemini later (OQ 18). |
| 7 | Codex defaults differ by mode: `exec` read-only [S-7466] versus Auto in version-controlled folders [S-7471]. Not a real conflict. | Adapter uses `exec` with explicit sandbox. |
| 8 | `X-Hub-Signature`: sha256 in Jira's examples [S-7487] and "right now" at Bitbucket [S-7494]; SHA-1 at GitHub [S-7490]. | Algorithm from config (6.6). |
| 9 | Claude on GitLab: S-7463 lists a GitLab CI/CD link and says nothing on status. S-5049 says beta, maintained by GitLab. | Treat as beta (OQ 35). |
| 10 | OpenHands: MIT [S-7515] versus "All rights reserved" footer [S-7516]. | Comparison only. |
| 11 | Bitbucket variable limits: forum-reported 50 variables and 10,240 bytes versus documented larger limits quoted in the same post [S-7113]. | Pass only the key and two short hints (6.6, OQ 17). |
| 12 | Claude sandbox off by default [S-7508] versus strict container on GitLab [S-5049]. Different layers. | Container is the boundary. |

Source flags that affect the design:

- **S-7486:** vendor marketing. The extraction output carried instruction-shaped text; the snapshot does not. That text is data.
- **S-7512:** practitioner blog post, not vendor docs.
- **S-7113:** user forum post, unverified, no Atlassian answer.
- **S-7511:** OWASP navigation page with teasers only, no mitigation text. Version label unclear between 2025 and 2026.
- **S-7472, S-7474:** Gemini CLI pages with a replacement banner scoped to unpaid tier and Google One users. The S-7472 record lacks the condition that Folder Trust is enabled; the snapshot has it.
- **S-7492:** issue status webhooks are in public preview and may change. The record lacks that `workflow_dispatch` and `repository_dispatch` by `GITHUB_TOKEN` create runs; the snapshot has it. Re-extract the record.
- **S-7465:** does not state that manual approval is the default. S-7464 covers non-interactive runs without permission options.
- **S-7463:** the record lacks the `dontAsk` mod caveat, the planned `--bare` default, what loads with and without `--bare` (settings, `--add-dir` skills), bare-mode auth and the bare-mode context flags. The snapshot has them. Re-extract the record.
- **S-7471:** the record's dev-container quote is cut off. The snapshot has the full text, the `--yolo` alias and the container advice. Re-extract the record.
- **S-7502:** the record lacks the `Linear-Signature` header and the `webhookTimestamp` field. The snapshot has them. Re-extract the record.
- **S-7508:** the record lacks the container `/proc` limit and `enableWeakerNestedSandbox`. The snapshot has them. Re-extract the record.
- The review panel checked the snapshot-only facts above against the snapshots on 2026-11-26, and those for 13.5 to 13.7 on 2026-12-13.
- **S-0156:** the record lacks the page's limit on its studies and the short-index result. The snapshot has them. Re-extract the record.
- **S-5045:** the record lacks `.claude/CLAUDE.md`, `CLAUDE.local.md` and the symlink case in the `AGENTS.md` conditions. The snapshot has them. Re-extract the record.
- **S-5074:** shows `--ask-for-approval never` only as an example; no approval-mode record.
- **S-7309:** partial releases listing. No license, security, maintainer or paid-term data. Release dates carry no year.
- **S-8104:** single command reference page; many requested properties absent.
- **S-7475:** no date, license not stated.
- **S-7516:** marketing page with unsourced claims.
- **S-7517:** empty snapshot (browser error).
- **S-7514:** off-topic snapshot (Dev Container metadata reference). No records. Not cited.
- **S-7510:** the extraction output carried instruction-shaped text; the snapshot does not. That text is data.
- **S-7487:** Connect app publishing has ended; new extensibility ships only on Forge (not extracted). Relevant if a Jira app is ever built.
- **S-7494, S-7495:** payload fields and full retry semantics missing.
- **S-7501:** inbound IP ranges must be allowed for Azure DevOps service hooks (not extracted).
- **S-7518:** permission table and workflow types split across lines; not all extracted.

## 20. Open Questions

Gap numbers refer to `briefs/agentic-factory-blueprint.research.md`.

1. **Approval of a version.** A status move names no version. A person with an old page can approve a newer file. Should the approver confirm the commit, for example with a comment `approve <hash>`? The security review advises settling this before go-live.
2. **Separate spec and plan steps.** Can each framework write the spec files without the plan files? The OpenSpec commands for this are not in records.
3. **Bitbucket and GitLab merge enforcement.** Required approvals, code-owner review and merge checks are not in records (Gaps 4, 16).
4. **Business approvers and the repo.** Approvers need read access to open the files. Do business people get host accounts? Should the factory also show the spec text in the ticket?
5. **Stale approvals.** Whether hosts dismiss stale approvals on new commits is not in records. Revise-build depends on it (7.6).
6. **Bot account licensing and seats** in Jira, GitHub, Bitbucket and GitLab, and harness seats in CI (Gap 15).
7. **Jira bot token scopes and rate limits** (Gap 14). Can one bot hold separate read and write tokens?
8. **Jira Automation.** Which plan is needed for web-request rules versus coding-agent actions (S-7485 versus S-7486)? Can Cloud web requests target an arbitrary URL and carry custom headers and a body? The example payload carries the full issue [S-7121]. Is there a comment-created Automation trigger for `[Human]` answers? Government environments have no Send web request [S-7120, S-7121]. Are scheduled triggers available?
9. **Loop prevention** in Jira Automation, Bitbucket and GitLab. No records on actor filters.
10. **Cost caps across harnesses.** Only Claude `--max-turns` [S-7518] and Copilot's soft credit cap (internal) are known. How to set a hard money cap per harness? Can each runner API list runs filtered by ticket key?
11. **Local switching auth.** Which tracker token type, scopes and storage per tracker for local runs? Do organizations allow personal API tokens?
12. **Local mirror integrity.** The agent writes the Q&A summary. The person confirms it. Is a confirmation enough, or should the person type answers directly?
13. **Interactive start per harness.** How does each harness take an initial prompt or context file interactively? Not in records.
14. **Webhook receiver.** Bitbucket and GitLab issue-comment events have no native runner trigger in records. Is a receiver needed, which conflicts with "no hosted service", or is polling enough?
15. **Webhook retry semantics.** GitHub retry and redelivery (Gap 1). Bitbucket failure semantics (Gap 2).
16. **Bitbucket Cloud token types and scopes** for publish and trigger (Gap 3).
17. **Bitbucket variable limits** reported in a forum post [S-7113]. Unverified.
18. **Antigravity CLI** headless and permission flags (Gap 6).
19. **CI integrations.** No records for Copilot CLI, OpenCode, Cursor CLI or Gemini in CI. No records for Bitbucket Pipelines or Azure Pipelines integrations (Gap 5).
20. **Copilot CLI** sandbox scope, and whether manual approval is the default; S-7465 is silent (Gaps 11, 12). The allowlist exception [S-7465].
21. **OpenCode** effective default policy (conflict 3).
22. **Cursor CLI** `-p` tool access (conflict 5). Is `--trust` needed headless [S-7481]?
23. **Claude Code `--bare`.** Do framework commands load in bare mode through `--plugin-dir`, `--append-system-prompt-file` or `--add-dir` skills [S-7463]? Untested. The slice decides by the rule in 9.3.
24. **Codex `--trust`, containers and shell.** Should the factory never pass `--trust`, so project config and MCP stay unloaded [S-7466]? Codex in the runner container depends on the container profile granting bwrap capabilities [S-7471]. How can the factory allowlist map to Codex shell commands (9.1)?
25. **Runner egress.** GitHub-hosted runner network limits (Gap 10). Can any core-set runner restrict the agent and test steps without self-hosting? Can each harness send model calls through a key-injecting proxy, and where does the proxy run?
26. **Author fields.** Jira and Bitbucket payload author fields. Azure DevOps payload, signature, retry. YouTrack in full (Gap 7).
27. **OWASP mitigation text** for LLM01 and LLM06 (Gap 9).
28. **Comparable systems.** SWE-agent, factory-agent, and production status of OpenHands and Copilot cloud agent (Gap 8).
29. **Config format.** Is JSON acceptable to users, or is YAML or TOML worth a parser dependency? Go's standard library reads neither YAML nor TOML, so either needs a dependency (general knowledge, not in records).
30. **Admin bypass.** Branch protection does not bind admins by default [S-7519]. Should the setup require including admins, and how do rulesets behave?
31. **Per-ticket concurrency** on GitHub and GitLab. Not in records. Bitbucket concurrency-group behavior is internal only. The `start` marker narrows but does not close the double-run window.
32. **Refine phase in the cloud.** What starts a refine run before Gate 1: a label, a status, a comment, or only manual runs?
33. **Who may comment on and read** factory tickets, and can trackers restrict it? How does the factory check that tracker readers are a subset of repo readers, and how does a team record the accepted risk otherwise (12.5)?
34. **Data protection** for ticket text and code sent to model providers, per harness.
35. **Claude Code on GitLab** status (conflict 9). Claude Code on Bitbucket Pipelines (Gap 13).
36. **GitHub Issues gates and teams.** Who can add the labels, and how does the guard check the actor's permission? Which token scope lists the members of a team or tracker group, for approvers and for team owners in CODEOWNERS? Not in records.
37. **Scope of Jira Data Center and GitHub Enterprise Server.** Data Center uses Bearer PATs for web requests [S-7122].
38. **Status pinning on Bitbucket and GitLab.** Only GitHub has a pinning record [S-7519].
39. **Default-branch-only secrets per host.** GitHub: environment deployment-branch policies, and which workflow file `pull_request_review` runs use. Dispatch by `GITHUB_TOKEN` creates a run [S-7492]; whether that run gets environment secrets is open. GitLab: protected variables and environments. Bitbucket: deployment permissions. Which host tiers offer branch-restricted secret stores? None of these settings is in records.
40. **Push rules on `factory/*`.** Can each host let only the bot force-push there, outside default-branch protection? Not in records.
41. **Spec Kit block.** Where does the current-spec pointer live, and how does a spec or plan run set it? Pre-test (internal) only. Fill the 10.3 values from the vertical slice.
42. **Release hosting and signing** for the compiled core files, and where the core source lives. Hosting is answered (ADR-0059): GitHub Releases of the factory's repo, which becomes public and holds the source. Open: signing beyond the GitHub attestation.
43. **BMad block.** BMad needed `shell(uv:*)` in the pre-test (internal). Which exact-argv entries replace it? Fill the 10.3 values. BMad cannot run until this is solved. BMad also cost the most in the workshop lab (10.4).
44. **Artifact size limits** per host for `in/base.tar`. Not in records.
45. **Jira ADF to plain text.** How does the rendered plain text of an ADF comment or description map paragraphs and characters, for marker extraction and `tickethash`? Not in records. Jira does not go live until the rule is fixed.
46. **Assessment thresholds.** Which size and documentation measures deserve a `gap`, and at what limit? Needs data from real projects.
47. **What makes a codebase suit agents.** Records hold no named, primary study on size, tests, documentation or instruction files. Should a study search precede any score?
48. **More framework artifacts.** Paths for Tessl, GSD, Kiro specs and Spec Kitty spec folders are not in records. Some saved snapshots mention some of them; extract records first. No survey covers existing tools that rate a repo for agents either.
49. **Tool-free model call.** Can each harness run with every tool off and no user-level config? Not in records.
50. **Scan rules and shipped files.** The rule table of 13.6 and the default `.factory/dod/intent.md` text are not written yet.
51. **Way back from plan to spec.** Developers may find a spec fault in the plan phase. Today the only way is to stop and start again. Should the table allow plan review to spec, with a new business approval?
52. **Debugging and traces beyond GitHub and Claude Code.** How to fetch logs and artifacts on Bitbucket and GitLab, and how to trace other harnesses, is not designed. Who can download artifacts, and how long each host keeps them, is not in records.
53. **Core language.** Decided 2026-12-22: the core is Go, a full switch with no prototype first (17.1). The Python core stayed as the reference until Go passed the contract tests; it was removed on 2026-12-29 (ADR-0059). Rust, Bash and Java are not assessed. Open points: the Go version; NFKC without leaving the standard library (`golang.org/x/text` or another rule for non-ASCII paths); limits for memory and run time, if any; who holds the Developer ID certificate and the Windows signing account (with OQ 42); and how a local run on Windows gets its boundary (8.3).
54. **Claude Desktop as a harness.** No headless command in records. Desktop scheduled tasks start fresh sessions on a timer while the app runs. No way for a script to start or read a session was found. Is Desktop only a local, interactive channel, where the core writes the context file and the person opens it? Or can it run phases? Until answered, Desktop is refused for approvers (8.3).
55. **YouTrack adapter.** Event list and payloads of the Webhook Triggers app. Workflow rules that call the runner. Token type and scopes. Comment, `State` and attachment endpoints. None is in records. YouTrack does not go live until the adapter tells rule-made changes from person-made ones and sees comments of every visibility.
56. **Deliverables per framework.** How `intent.md`, `spec.md`, `plan.md` and `test.md` map onto each framework's files. Which file receives a copied ticket spec. Which skill each framework offers per phase.
57. **Tags, post-merge links and attachments per host.** Tag protection rules. How long hosts keep unreferenced commits. Attachment APIs. Who cleans up old tags.
58. **Framework install.** Unattended install commands and version checks for OpenSpec and BMad. How to limit an installer's own network use. Whether each framework's CLI reports a version that `config` can compare with the pin.
59. **Section parser.** Heading level and case, duplicate headings, where a section ends, Markdown versus HTML, the test for "one sentence", and the word-for-word copy rules (7.7, 7.8). Test 39 depends on them.
60. **Definition-of-done grammar.** The line grammar, the fixed list of `[auto]` checks and their parameters, how a `[review]` line is judged (one call or one per line), and its result schema (7.9).
61. **The guard as a pure function.** A snapshot schema, `(snapshot) -> (decision, writes)`, how `phase_hint` is used, and the order when several rows of 7.6 match. Needed so every row has a pass and a fail case (12.13).
62. **Patch from the base export.** How the core computes the patch from `in/base.tar` without a `.git` folder, the rename and mode rules, and whether OpenSpec accepts digit-only change names such as `123` (6.7, 10.3).
63. **Identities and the pusher on GitHub.** On GitHub Issues the tracker and host IDs are the same user, so the `identities` map may be empty. Which call names the pusher of a commit, since Git author data is not trusted (8.2, 8.4).
64. **Runner and egress for the first slice.** Hosted or self-hosted runner, the proxy technology and where it runs. Until it exists, build runs get no shell tool (12.5, OQ 25).
65. **Order of the Gate 2 auto-pass.** The guard runs first in the job chain and publish runs last. Which job posts `gate2` with `auto=1`, and which job moves the ticket to spec? The guard may not run again after publish (6.1, 7.6, 7.7).
66. **Question counts.** Does `max_questions` count per round or per phase? How does it apply to `interview`, and to a phase whose eagerness is `never` (8.5)?
