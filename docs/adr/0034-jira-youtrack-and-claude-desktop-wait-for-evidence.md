# ADR-0034: Jira, YouTrack and Claude Desktop Wait for Evidence

- **Status:** Proposed
- **Date:** 2026-12-18
- **Design source:** `docs/factory/ext-jira-youtrack.md`, section 6.2, and `docs/factory/ext-harnesses.md`, section 9.2. Also `docs/factory/01-front.md`, section 4.3, and `docs/factory/02a-slice-lifecycle.md`, section 8.3.
- **First slice:** later
- **Changed by:** ADR-0039 (proposed): the YouTrack adapter is built

## Context

The core set names Jira Cloud and YouTrack as trackers and Claude Desktop as a local, interactive harness. The first slice uses GitHub Issues and Claude Code. YouTrack and Claude Desktop have no quote-checked records. Jira has records for events, comments and transitions, but gaps remain. A wrong guess here could let a rule-made change pass as a person's approval.

## Decision

We keep all three in the core set by name. We do not build or enable them until the conditions below hold.

**Jira Cloud.**

- Starts after the slice runs end to end on GitHub Issues. Then check the 6.2 contract against a real Jira Cloud project.
- Jira does not go live until the rule for turning ADF into plain text is fixed. It drives marker extraction and `tickethash`.
- Web-request rules need a plan check: which plan, custom URL, headers and body.

**YouTrack.**

- All facts are "Not in records": web search on 2026-12-18, not quote-checked. Each is a lead to verify.
- It does not go live until the adapter tells a change made by a workflow rule from one made by a person.
- It does not go live until the adapter sees comments of every visibility.
- It also needs the event list, trigger path, token scopes and endpoints.

**Claude Desktop.**

- No headless command in records. Desktop scheduled tasks start fresh sessions on a timer while the app runs. No way for a script to start or read a session was found.
- It is a local, interactive channel only. Cloud runs use Claude Code.
- It is refused for anyone in `gate1_actors`, `intent_approvers`, `spec_approvers`, `plan_approvers` or CODEOWNERS. It runs as the user, loads user-level MCP connectors and has no flags. `doctor` checks this. A test covers it (12.13, test 50).

## Consequences

- The core set stays honest: named, not promised.
- The agent never gets Jira's Rovo MCP tools (**Choice**).
- Builders must not claim support for these three until the gates above are closed.
- Each later adapter needs its own record-backed contract file.

## Open Questions

- `OQ 7`: Jira bot token scopes and rate limits.
- `OQ 8`: Jira Automation plans, custom URL, headers and body, comment triggers.
- `OQ 45`: Jira ADF to plain text.
- `OQ 54`: Claude Desktop as a harness. Local channel only, or can it run phases?
- `OQ 55`: YouTrack adapter: events, payloads, tokens, endpoints, rule-made changes, comment visibility.
