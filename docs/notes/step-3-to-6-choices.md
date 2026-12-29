# Steps 3 to 6: Choices Where the Design Is Silent

**History.** Written while the Python core existed. It was removed on 2026-12-29 (ADR-0059), so paths under `factory/` and `tests/*.py` are gone.

Review these. Each one is provisional until a person agrees.

## Step 3: The Guard

1. **Pure function.** `guard.decide(snapshot) -> decision`. The snapshot holds everything the guard reads. The decision lists markers to post and states to set. The CLI wiring (`factory guard`) comes with the workflow, step 9.
2. **`enabled: false` gives "ignore"** (exit 10), not "refuse". Nothing is posted, so a switched-off factory stays quiet.
3. **Gate 2 auto-pass (OQ 65).** Publish moves the ticket from intent to spec as the bot. The guard then sees the bot's labeled event and posts `gate2 auto=1`, if every 7.7 condition holds. Any failed condition gives `approval_void`.
4. **Reset.** Only a Gate 1 actor who removes `stopped` resets a ticket. Label moves and bot markers older than the reset never count.
5. **Edits.** An edited comment counts at its edit time. A description edited after the Gate 1 move gives `ticket_changed`.
6. **Malformed markers.** A person's comment with a malformed marker line still counts as a comment. Only a valid `local-*` marker hides a comment.
7. **A gate move in progress.** A GitHub label move is "add, then remove". If the guard sees both labels, and the pair is a review state plus the next gate state, it treats this as the gate move, not as a label mix.
8. **Change name.** `<key-lower>`, no prefix. Spike S1 showed OpenSpec accepts `123`.
9. **Intent base.** The snapshot carries `default_head`, the default-branch head. It is the base of an intent run.

## Step 4: `fetch`

10. **File fields.** The design names `in/ticket.json` and `in/comments.json`, not their fields:
    - `ticket.json`: `version`, `key`, `title`, `body` (raw, as served), `tickethash`.
    - `comments.json`: `version`, `key`, `phase`, `since` (UTC time of the last approval, or null), `comments[]` with `id`, `from` (`person` or `factory`), `author` (account ID), `at`, `edited`, `text`.
11. **New file `in/authors.json`.** The guard resolves `codeowners`, `write` and `group:` members, since it holds the tokens for that. Fetch reads the result. Fields: `version`, `members` (keys `codeowners`, `write`, `group:<name>`; values are lists of account IDs). A missing file means those entries match nobody.
12. **Ticket changed since the guard.** Fetch recomputes the ticket hash and compares it with `in/guard.json`. A difference is exit 3, so the failure job posts `stop`. Line-ending changes alone do not count (8.8 hash rule).
13. **"After the last approval" (6.1).** Plan: after the newest unedited bot `gate3` marker whose `commit` is the guard's `spec`. Build and test: after the newest `gate4` whose `commit` is the guard's `plan`. No such marker: exit 3.
14. **Bot comments.** Unedited bot comments go in as `from: factory`, with the marker line removed. The agent needs its earlier questions. An edited bot comment is dropped: its text is no longer the factory's.
15. **Person comments.** Only authors in `comment_authors`, matched by account ID, never by login. Edited ones stay in, with `edited: true`.
16. **Size caps.** At most 500 comments and one million characters (ticket plus comments). Over that: exit 3. Fetch never drops comments silently.
17. **API URL.** Fixed to `https://api.github.com`. A runner variable such as `GITHUB_API_URL` cannot redirect the token. GitHub Enterprise Server is later.
18. **Exit codes.** An env violation or a bad `in/guard.json` is exit 1. A tracker error is exit 5. A changed or closed ticket, a missing approval or a bad `in/authors.json` is exit 3.

## Step 5: Harness Adapter and `factory agent`

19. **Claude Code flags.** `-p --bare --restricted --strict-mcp-config --no-session-persistence --output-format json --tools <list>`, with `--disallowedTools WebFetch WebSearch` and `--allowedTools` last. `--restricted` ignores user, project and local settings, so a user's allow rules cannot widen the list (spike S1 finding). `--tools` names only the built-in tools the entries need, since bare mode turns on Bash, Edit and Read by default (S4).
20. **Prompt on stdin.** No argv length limit, no clash with the variadic `--allowedTools`. Checked: `claude -p` reads stdin.
21. **Tool mapping.** `read` gives Read, Glob and Grep. `edit` gives Edit. `write` gives Write. `shell(<argv>)` gives `Bash(<argv>)`. After `{change}` expands, an argv may hold only letters, digits, space and `._/=-`, single spaces, and must start with a framework CLI. Anything else is exit 4.
22. **Egress counts as open** until `doctor` can prove it closed (step 10). So build runs drop all shell entries, and prefix entries are dropped everywhere (12.5). The adapter logs each dropped entry. The OpenSpec build still works: its apply skill reads `tasks.md` with file tools.
23. **The ticket data block is JSON** with `<`, `>` and `&` escaped. Ticket text can then never write the template's closing marker. Plan and build blocks hold only the comments since the approval, no title or description (12.2). Over `max_ticket_chars` or `max_comment_chars`: exit 3.
24. **Result through `--json-schema`.** The last prompt of a phase gets a fixed instruction and a JSON schema: kind (the phase's kind or `questions`), questions, assumptions. The core adds `version` and `change`; the model never names the change. Several prompts in a phase run in order on one export; only the last returns the result.
25. **Export and patch.** `in/base.tar` unpacks with tarfile's `data` filter plus own checks: one top folder (dropped), no `..`, no absolute paths, no hard links, no devices, size and count caps. Git runs with its Git folder outside the export and no system, global or repo hooks. The baseline force-adds every exported file. After the run, `git add -A` follows the repo's `.gitignore`, as a commit would. `out/patch` is `git diff --cached --binary --full-index --no-renames` against the baseline tree. No commit is made.
26. **`out/harness.json`** (new file): harness version, tested version, mode, mapped tools, dropped tools, and per call the exit code, cost, turns, denial count and end reason. Never the model's text.
27. **Clean HOME.** The harness runs with an empty temporary HOME (S2) and only the child env allowlist plus the model key. `CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC`, `DISABLE_AUTOUPDATER` and `DISABLE_TELEMETRY` are set.
28. **Framework `env` is an allowlist.** A block may set only its own prefixed names (`OPENSPEC_*`, `SPECKIT_*` and `SPECIFY_*`, `BMAD_*`) and `DO_NOT_TRACK`. Config validation and the adapter both refuse other names.
29. **New input `FACTORY_MODEL_URL`.** The egress proxy's address (S4). Optional; `http(s)://host[:port]` only. It becomes `ANTHROPIC_BASE_URL`. The design's env list (11.4) needs this name added.
30. **Not done in step 5:** refine, intent (the 7.7 model check) and test runs; `CLAUDE.md` through `--append-system-prompt-file` (9.3); the cost cap (no `--max-budget-usd` until caps name a cost limit); `--max-turns` (not in this version's help).

## Step 6: `factory check`

31. **Patch parser.** Strict: it reads only what `factory agent` writes (`git diff --cached --binary --full-index --no-renames`). Quoted paths (unusual characters) are refused. Hunk counts must add up. Anything unexpected fails the check.
32. **Patch applies.** The check unpacks `in/base.tar` again and runs `git apply --check --index` against a fresh baseline (6.7, patch-only hand-off).
33. **Spec and plan scope.** Only added files, in the guard's change folder, matching `spec_files` or `plan_files`, names in `[a-z0-9._/-]`. The required files must be there when the result is the phase's kind. A `questions` result needs an empty patch.
34. **Build scope.** Every path matches `build_paths`. The one exception is the change's `tasks.md`, where each changed line may only turn `- [ ]` into `- [x]`.
35. **Rendered content** (spec and plan files; `.md` in test runs): remote images, raw HTML, HTML comments, link reference definitions and links to any host other than `github.com` fail.
36. **Posted text** is the questions' and assumptions' text. It may hold no link, code fence, HTML, link definition, marker-like line, secret or invisible character. The copy detector compares 40-character windows (whitespace removed) with every UTF-8 base file up to 1 MB, minus windows that also occur in the ticket.
37. **Secret scan.** Public token shapes (GitHub, Anthropic, AWS, Slack, Google, GitLab, Atlassian, OpenAI-style, npm, private keys) plus the running step's own secret values, 8 characters or longer. The check step holds no secrets; publish passes its own.
38. **Invisible characters.** Unicode categories Cc (except tab, LF, CR), Cf, Co, Cs, Zl, Zp, and the soft hyphen.
39. **Events and caps.** `out/harness.json` must list at least one call. Each call stays within `caps.max_turns`. Its tool list must equal what the config maps to today.
40. **Questions rules.** A phase with eagerness `never` asks none. The count stays within `max_questions`. With eagerness `blockers`, each question names what it blocks.
41. **Harness config scan.** Runs are bare and restricted, so project hooks, MCP servers and settings do not load. A `.claude/settings*.json` in the base that turns permissions off still fails the run.
42. **Exit codes.** All rows pass: exit 0. Any failure: exit 3, and `out/verdict.json` lists every failure, not just the first. Broken `in/` files: exit 1.

## Step 7: `factory guard` and `factory publish`

43. **`factory guard`.** Checks the env and the key (digits only, before any read), builds the snapshot, runs the pure guard, posts its markers, makes its moves. For a run it writes `in/guard.json`, `in/authors.json` and `in/base.tar` (not for intent), plus the step outputs `proceed` and `phase`.
44. **`guard.json` `ref`** is the workflow's ref (the default branch), not the factory branch. Check and publish compare it.
45. **State moves** remove the old factory label first, then add the new one. A concurrent guard then sees no factory label (ignored), never two (a label mix stops the ticket). Publish's moves name the source state and refuse if the ticket left it.
46. **Comment text.** `[AI] <fixed text per kind>`, then checked agent text, then the marker as the last line.
47. **`guard.reverify` (6.7).** Recomputes the 6.7 field list from fresh state and compares it with `in/guard.json`. Also: the run's own `start`, no result for the run key yet, the working state, the entry move, the input comment, and the 7.5 chain. Newer comments do not stop a run.
48. **`factory publish` order.** Reverify, then every 12.8 check again with publish's own secrets in the scan. Then commit the patch on the input commit, reverify once more, push with a lease on the head the first snapshot saw, open or find the PR (build) with a pending status, post the result marker, move the state last.
49. **Questions** post a `questions` marker with the round number and move to `<phase>_waiting`. No push.
50. **A failed reverify** posts `stop` with a fixed reason (`ticket_changed`, `head_changed`, `marker_edited`, `kill_switch`, else `bad_transition`) and moves to stopped. With the kill switch off, it posts nothing.
51. **Not done in step 7:** intent publishing (the intent copy, 7.7), test runs, tags (7.11), `--failure` (step 8) and `--local`.

## Review Fixes (2026-12-18)

A review of guard, fetch, agent, check and export found 14 problems. All are fixed, each with a test that fails on the old code.

52. **Entry moves.** A working state may be entered only by our bot or by the gate move the guard verified. Any other person's move stops the ticket. Before, a stranger could move a ticket from code review back to build and start a run.
53. **Chain on every gated run.** Runs in spec, plan and build check the 7.5 chain, from work and review states. The head may be the approved document or this phase's latest output on top of it. Before, `reverify` used the strict rule and would have stopped every re-run from a review state.
54. **Open comments.** A comment posted between the document and the gate move voids the move, even if edited later.
55. **Voided move with a taken run key** only moves back. No second `start`.
56. **`test_failed` is not terminal.** It sends the ticket to `build_failed`, which resumes on a comment.
57. **Caps** count only when a run would start. Ignored triggers cost nothing (12.9).
58. **Gate 2 auto-pass** needs our bot's move, not any bot's.
59. **Link definitions** fail anywhere in a deliverable, inside quotes and lists too.
60. **Build scope.** Build and test may not change any change folder or doc path, whatever `build_paths` says. Only `tasks.md` check-offs pass.
61. **Paths** with invisible characters, or that change under NFKC, fail.
62. **Posted text** uses the marker parser's own line rule. File content keeps the narrower `FACTORY v` rule, since code may say `FACTORY = ...`.
63. **`forbidden_env`** may unset any name but set only names a framework allowlist accepts. Names the harness sets itself are refused both ways.
64. **Group keys** keep their `group:` prefix, so a group named `write` never meets the built-in `write` set.
65. **fetch** counts an edited comment at its edit time, as the guard does. A malformed `in/authors.json` exits 3.
66. **Export links.** No entry may sit below a symlink, and every link must resolve inside the export after unpacking. This holds even on Python versions whose `data` filter had bypasses.

## Step 8: Test Job and Failure Job

67. **`factory run-tests`.** Unpacks `in/base.tar`, applies `out/patch` with `git apply --index`, runs `test_command` (split with `shlex`) in that tree. At most two tries sharing `step_minutes`; the first gets half. A timeout kills the whole process group. Exit 0 on a pass, 6 when both fail.
68. **Test env.** The child allowlist plus `HOME` (tool caches baked into the image) and `CI=true`. No factory variable, no secret.
69. **Empty patch.** A build that asked questions has nothing to test: exit 0, and publish posts the questions.
70. **Test log** goes to `out/test.log`, capped at 2 MB, for people only. It never enters `in/` or a prompt.
71. **`--trial`** runs the command in the checked-out repo with no patch.
72. **Build status.** Publish runs only after the test job passed (11.4), so a build's commit status is `success`.
73. **Failure job inputs.** GitHub's job results say only success or failure. So the workflow passes `FACTORY_EXITS` (`job=code` pairs; `-` for skipped, empty for not finished), plus the guard's `FACTORY_RUNKEY` and `FACTORY_PHASE` outputs. These names are allowed in the failure job only. The design's env list (11.4) needs them added. Changed by ADR-0042: the job also gets `FACTORY_RUN`, the guard's `run_value` output.
74. **Failure job rules.** The first non-zero code in job order decides. 2, 7 and 10 post nothing. A job that started but did not finish counts as a crash. No run key (the guard started no run): nothing posted. A run key that already has a result marker: nothing posted, since the next guard run finishes an unfinished move. Otherwise: `stop` with `check_failed`, `config_invalid`, `transport_error`, `test_failed` or `crash`, then the move to `build_failed` (exit 6) or stopped. If the ticket left the run's state, the stop stays but the move is skipped. Changed by ADR-0042: only a result posted after this run's own `start` marker counts.
75. **Kill switch.** With `enabled: false` the failure job posts nothing.

## Step 9: Workflow and Environments

76. **Templates** ship in the core (`factory/templates/github/`). `factory.workflow.render` fills `{{name}}` values; each value must match a strict pattern, since values land in shell single quotes and YAML. Images must be pinned by digest.
77. **`factory.yml`.** Seven jobs, `permissions: {}` at the top and `contents: read` per job, one concurrency group per key. Every job downloads the core and checks its sha256 before running it. Inputs reach steps only through `env:`. Each job writes its exit code as an output for the failure job.
78. **Agent job (12.5, S4).** An internal Docker network. The proxy container joins both networks and holds the model token. The harness container runs as the runner's UID, with no capabilities, `no-new-privileges`, a PID limit, `env -i` with only `PATH`, `HOME`, the placeholder token and `FACTORY_MODEL_URL`. It mounts only `.factory/` (read-only), the work folder and the core.
79. **Test job.** `--network none`, same container limits, no secrets, no environment.
80. **`factory-events.yml`.** No secrets. Label events only for labels with the factory prefix. PR comments and reviews map to the key through a same-repo `factory/<key>` head. Comments and reviews from accounts below triage access are dropped (`role_name`). It dispatches `factory.yml` on the default branch.
81. **New command `factory proxy`** (not in the design's command list). It reads only `FACTORY_MODEL_TOKEN` and skips the env allowlist, since it runs in a stock Python image.
82. **Lint** (`factory.workflow.lint`, for `doctor`). Fails: an action not pinned by commit SHA, a docker action not pinned by digest, an expression inside `run:`, a leftover placeholder, a job naming a secret its step may not hold, a secret job without its `factory-<step>` environment. Warns: no top-level `permissions:`, `pull_request_target`.
83. **Pinned actions:** `actions/checkout` v7.0.1, `actions/upload-artifact` v7.0.2, `actions/download-artifact` v8.0.2, by commit SHA.

## Step 10: `init` and `doctor`

84. **Blob reader.** Git runs in a temporary bare folder that borrows the repo's objects through `alternates`. The repo's config, hooks and attributes never load. HEAD and refs are read as data, loose or packed. Symlinks and submodules are listed, never read. The remote keeps only `owner/repo`.
85. **Assessment rules** (13.6, OQ 50): fixed regexes for test files, lockfiles, build files, linter and formatter configs, CI files and docs; framework folders; Claude Code instruction files; the 12.8 harness-config rule and secret patterns, shared with `check`. Vendored folders are left out of size measures. Paths are escaped.
86. **Questions** cover the slice's keys. `?` means not known yet and writes `null`; for the two optional keys that may not be null (`gates.intent_approvers`, `git_host.default_branch`) it leaves the key out. Each answer is re-asked until it passes its pattern, up to five times (then exit 4).
87. **Detected defaults:** remote `owner/repo`, the current branch, `key_pattern` `^[0-9]+$`, a test command from fixed build-file names (`make test`, `go test ./...`, `cargo test`, `npm test`), build paths from fixed top folder names.
88. **Draft and hash.** The draft holds the answers, HEAD and hash, in `~/.factory/drafts/`, mode 0600. The 16-digit hash covers HEAD, each target's current sha256 and each proposed file. `--apply` scans again and refuses (exit 2) on another hash, a moved HEAD, an edited target, or a symlink at a target or a parent.
89. **Existing config:** read from the committed blob. Schema problems: exit 4. Only `null` values are asked. A blocker sets `enabled: false`; nothing else changes beyond the answers and the `init` block.
90. **`init` writes no workflow file.** The design gives the runner workflow to the factory owners (13.1). They render it with `factory.workflow.render`.
91. **`doctor`** reads committed files. Local checks: schema, forbidden lists, approvers set, `enabled`, 13.8 completion, assessment blockers, DoD files, CODEOWNERS coverage (code, `.factory/`, CI files, itself; last match wins and must name an owner), and the workflow lint. Every host or tracker check fails as "cannot verify here" (13.3). Exit 3 on any failure.
92. **Not done in step 10:** `--review-docs` (exit 4), host and tracker API checks in `doctor`.

## First-Slice Intent: The Copy and the Gate 2 Model Check (7.7)

93. **Intake** (`factory/intake.py`): exactly one ATX heading equal to `intake.intent_heading` (case-insensitive) outside fences and HTML blocks. The section runs to the next heading of the same or a higher level. CRLF becomes LF; trailing spaces go. Refused: no section, two, empty, over `caps.max_intent_chars`, raw HTML, HTML comments, link definitions, remote images, invisible characters, marker-like or `[AI]` lines. Setext headings do not count (fail closed: the ticket counts as incomplete).
94. **`[auto]` DoD lines run** (`dod.evaluate_auto`): `file-exists`, `one-sentence` (one sentence end, at the end, no blank line), `max-chars`, `has-heading`. Used for the intent now; spec, plan and build still only parse theirs.
95. **The intent run** gets no code and no `base.tar`. Fixed checks first; a failure is `not_ready` with no model call. Otherwise one call: no tools (`--tools ""`), an empty folder, the DoD file and the section as escaped JSON data blocks, a fixed schema. An error, a missing or odd answer: `not_ready` (`model_no_answer`). Result kind `assess`, with `reason_ids` for the marker and `reasons` as checked posted text. The patch is empty.
96. **check for intent:** kind `assess` only; at most one call; read-only and no tools; `ready` needs a successful call; questions only with eagerness on and within `max_questions`; the patch must be empty.
97. **publish for intent:** `not_ready` posts `assess` and moves to `intent_waiting`. `ready` runs the fixed checks again on the re-verified ticket text, writes the section plus one newline to `<change folder>/<intent_file>` on the `base` commit, pushes with a lease, posts `assess` (ready), then `intent` (`source=ticket`), and moves to spec. The bot's label move fires the events workflow (the tracker token is not `GITHUB_TOKEN`), and the next guard run verifies Gate 2 (auto-pass).
98. **The intent path** comes from `spec_change_re` with look-aheads dropped and the change group filled in. A pattern that does not yield a plain path that `_file_of_kind` accepts: exit 4.
99. **OpenSpec finding:** `openspec new change <name>` fails when the folder exists ("Change '42' already exists"). `instructions` and `status` work without `.openspec.yaml`. So the shipped spec prompt now says the folder exists and holds `intent.md`, and `openspec new change` left the tool list.
100. **Design gap: retry after `not_ready`.** The slice cannot draft, and the review sees only the section, not comments. So answers change nothing. A fixed description voids auto-pass ("edited after Gate 1"). The only path: edit the section, then Gate 1 again (stopped, then intent). The posted text says so. Drafted intent (later) closes this.
101. **Gap: a crash between the `assess` and `intent` markers** leaves the run key processed with no move. The failure job posts nothing for a processed run key. A person resets. Crash recovery by `attempt` is later.

## YouTrack Tracker (Ahead of the Design's Order)

Asked for by the user to test on a real YouTrack project. The design puts YouTrack after the slice (ext-jira-youtrack.md, OQ 55).

102. **Code on GitHub, tickets in YouTrack.** Only the tracker adapter is new. Host, runner and mirror stay GitHub.
103. **State in a field of its own** (`tracker.state_field`, default `Factory`, single-value enum). The user chose this over `State` and over tags: `State` and boards stay untouched. Field history stands in for label events: A→B reads as "A removed", then "B added", in one activity. Empty means backlog or done, as with GitHub labels.
104. **Manual start.** No YouTrack trigger. `gh workflow run factory.yml -f key=AH-12` after each move. The guard derives everything from history anyway.
105. **Keys** carry the project: `[A-Z][A-Z0-9_]{0,19}-[1-9][0-9]{0,9}`, plus `key_pattern`. `trackers.py` checks keys and builds adapters for both trackers; `ref()` gives the GitHub number or the YouTrack key. Change name: `ah-12`. Branch: `factory/AH-12`.
106. **Identity.** Account IDs are YouTrack user IDs (`1-5`), never logins. The bot is the user whose ID is `bot_account_id`; its activities and comments read as `Bot`. `group:` and `codeowners` are refused with YouTrack: both name GitHub accounts, which a YouTrack login could fake.
107. **REST.** `GET /api/issues/{key}` with `customFields(name,value(name))`; enum values by `name`, never `localizedName` (project AH shows "Done" as "Erledigt"). Edit times from `SummaryCategory` and `DescriptionCategory` activities. Field history from `CustomFieldCategory` activities, matched on the field's name. Comments, deleted ones left out. Writes: `POST /api/issues/{key}` with the field, `POST .../comments`. Pages by `$skip`/`$top`, 100 at a time. `HttpClient(github=False)` sends plain JSON headers.
108. **Not verified live** (OQ 55): activity shapes, whether a workflow rule's change is told apart (T27), comment visibility. Tested against an in-memory YouTrack: Gate 1, fetch, the intent copy, Gate 2 auto-pass, wrong actors, bot moves.

## Design Points Found

- **Team membership by login (fixed in step 2's adapter).** Logins can be renamed and reused. Team membership now checks that the login still names the account ID the guard saw.
- **Child teams.** GitHub counts child-team members as team members. The design is silent on whether they should count as approvers.
- **Triage access.** GitHub's legacy `permission` field reports triage as `read`. The event job (step 9) must use `role_name`.
- **Comment edit detection (6.2).** The adapter treats `updatedAt != createdAt` as an edit, which fails closed. If GitHub moves `updatedAt` for other reasons (for example reactions), a bot marker reads as edited and the run stops. Spike S3 should check this.
