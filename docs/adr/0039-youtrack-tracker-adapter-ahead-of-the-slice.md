# ADR-0039: YouTrack Tracker Adapter Built Ahead of the Slice

- **Status:** Proposed
- **Date:** 2026-12-24
- **Design source:** `docs/factory/ext-jira-youtrack.md`
- **First slice:** partial
- **Changes:** [ADR-0034](0034-jira-youtrack-and-claude-desktop-wait-for-evidence.md): "we do not build or enable them", for YouTrack only
- **Approved by:** Karsten Silz, 2026-12-24

## Context

ADR-0034 holds YouTrack back until its facts are checked. The design owner asked for the adapter anyway, to test on a real project. It exists in the Python core, tested against an in-memory YouTrack.

## Decision

We keep the adapter, for tests on a real project. It is not ready to go live.

- Tickets live in YouTrack. Code, runner and pull requests stay on GitHub.
- The factory state is a single-value enum field of its own (`tracker.state_field`, default `Factory`). Field history stands in for label events. `State` and boards stay untouched.
- A person starts each run by hand (`gh workflow run factory.yml -f key=<KEY>`). There is no YouTrack trigger.
- Identities are YouTrack user IDs. `group:` and `codeowners` are refused, since both name GitHub accounts.
- The go-live conditions of ADR-0034 stay. Jira and Claude Desktop stay as ADR-0034 says.

## Consequences

- The Go port has to carry the adapter (ticket #37).
- Not verified live: activity shapes, rule-made changes and comment visibility. A rule-made change could pass as a person's approval. So nobody relies on a gate with YouTrack yet.

## Open Questions

`OQ 55`: events, payloads, tokens, endpoints, rule-made changes, comment visibility.
