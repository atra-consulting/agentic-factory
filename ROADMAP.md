# Roadmap

The open tickets in planned order, as of 2026-12-29. The issues are the source of truth for scope and status. Update this file when the order changes.

## Next Up

Work through these steps in order.

### 1. Runner Images

- [#6](https://github.com/atra-consulting/agentic-factory/issues/6) Build and pin the runner images: proxy, harness, test. The pilot waits for it.

### 2. Trust Rules

One batch. Each ticket needs an approved ADR before any code.

- [#93](https://github.com/atra-consulting/agentic-factory/issues/93) Agent step: a harness with shell commands can edit the factory's Git folder
- [#71](https://github.com/atra-consulting/agentic-factory/issues/71) Guard: a deleted start or test_failed comment lifts the daily run cap or repeats a run

### 3. Local Mode

- [#13](https://github.com/atra-consulting/agentic-factory/issues/13) Local mode and promotion to CI. Needs an approved ADR and answers to OQ 11, 12 and 13.

### 4. Pilot

One live session. The pilot run also checks the YouTrack adapter.

- [#7](https://github.com/atra-consulting/agentic-factory/issues/7) Pilot: first live run on accounting_helper. Needs #6.
- [#12](https://github.com/atra-consulting/agentic-factory/issues/12) YouTrack: verify the REST shapes live and handle rule-made changes

### 5. Go-Live

- [#10](https://github.com/atra-consulting/agentic-factory/issues/10) Close egress for the agent, test and project jobs. Needs the proxy image from #6 and a choice of runner type.
- [#33](https://github.com/atra-consulting/agentic-factory/issues/33) Go-live gates. Needs #10. It closes go-live.

## After Go-Live

### Recovery

Do this after #71, because both touch the `start` marker.

- [#24](https://github.com/atra-consulting/agentic-factory/issues/24) Crash recovery by `attempt`
- [#9](https://github.com/atra-consulting/agentic-factory/issues/9) A crash between the assess and intent markers leaves the ticket stuck. #24 fixes it.

### Intent

- [#18](https://github.com/atra-consulting/agentic-factory/issues/18) Drafted intent
- [#8](https://github.com/atra-consulting/agentic-factory/issues/8) Retry after a not-ready intent changes nothing. #18 fixes it.

## Later

These tickets have no planned order yet. They are sorted by number.

### Adapters

- [#11](https://github.com/atra-consulting/agentic-factory/issues/11) YouTrack: start runs automatically
- [#27](https://github.com/atra-consulting/agentic-factory/issues/27) Jira Cloud tracker adapter
- [#28](https://github.com/atra-consulting/agentic-factory/issues/28) Later trackers: Linear, Azure DevOps, GitLab Issues, Bitbucket issues
- [#29](https://github.com/atra-consulting/agentic-factory/issues/29) GitLab and Bitbucket Cloud as Git hosts
- [#30](https://github.com/atra-consulting/agentic-factory/issues/30) GitHub Enterprise Server
- [#31](https://github.com/atra-consulting/agentic-factory/issues/31) More harnesses: Copilot CLI, Codex, Cursor CLI, Claude Desktop
- [#32](https://github.com/atra-consulting/agentic-factory/issues/32) SDD frameworks: Spec Kit and BMad

### Features

- [#14](https://github.com/atra-consulting/agentic-factory/issues/14) Refine step before Gate 1
- [#15](https://github.com/atra-consulting/agentic-factory/issues/15) Runs without a ticket (`--no-ticket`)
- [#16](https://github.com/atra-consulting/agentic-factory/issues/16) `config set` and the framework installer
- [#17](https://github.com/atra-consulting/agentic-factory/issues/17) `[review]` definition-of-done lines
- [#19](https://github.com/atra-consulting/agentic-factory/issues/19) Copy a complete spec from the ticket
- [#20](https://github.com/atra-consulting/agentic-factory/issues/20) The test phase
- [#21](https://github.com/atra-consulting/agentic-factory/issues/21) Tags, post-merge links and attachments
- [#22](https://github.com/atra-consulting/agentic-factory/issues/22) `group:` approvers
- [#23](https://github.com/atra-consulting/agentic-factory/issues/23) Revise a build from a PR comment
- [#25](https://github.com/atra-consulting/agentic-factory/issues/25) Debugging with Claude and the run trace
- [#26](https://github.com/atra-consulting/agentic-factory/issues/26) Ticket readiness check (`factory assess`)
