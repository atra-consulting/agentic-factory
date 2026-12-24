# ADR-0019: Small Core With Four Adapter Types

- **Status:** Proposed
- **Date:** 2026-12-18
- **Design source:** `docs/factory/02a-slice-lifecycle.md`, sections 6.1 to 6.5
- **First slice:** yes
- **Changed by:** ADR-0035: the core is Go, not Python

## Context

The factory must work with many trackers, Git hosts, harnesses and SDD frameworks (brief requirements R1, R3, R7). It must also stay small and safe. Ticket text can carry prompt injections, so no adapter may decide anything that matters. One core must hold all decisions.

## Decision

We build a small core and four adapter types: tracker, Git host, harness and SDD framework.

- The core is Python 3.12 or newer, standard library only. The language stays open after the slice (OQ 53).
- The core holds all decisions. Adapters translate. An adapter never decides whether a gate passed.
- Each step runs in its own runner job with its own secret. Only named artifacts cross between jobs. Every job re-verifies the core's sha256.
- Steps: guard, fetch, agent, check, test, publish, and a failure job. Only the agent step holds the model token. Check and test hold no token.
- The test step runs in build and test phases only.

What each contract holds:

- **Tracker (6.2):** `get_ticket`, `list_comments`, `get_history`, `add_comment`, `transition`, `whoami`, `link`, `attach` (optional), `parse_event`, `verify_delivery`. The last two are unused in the core set. Write operations are for guard, publish and the failure job only.
- **Git host (6.3):** `read_file`, `branch_head`, `diff_raw`, `push`, `open_pr`, `file_url`, `tag`, `merge_commit`, `request_review`, `list_reviews`, `set_status`, `user_permission`. Push never targets the default branch.
- **Harness (6.4):** `argv`, `env`, `check_forbidden`, `parse_events`, `interactive_argv` (local only), `version`, `instruction_files`. See ADR-0023.
- **SDD framework (6.5):** data, not code. Spec paths, required files, prompts per phase, tool allowlists, environment and the install command. See ADR-0024.

The guard derives events from tracker and host history, never from the trigger (6.2, 6.6).

## Consequences

- A new adapter means a new column in a contract, not new core logic.
- Many jobs mean more workflow code and more artifacts to hand off (6.7).
- Python 3.12 is a floor above what both prior-art factories claim. The design calls that claim unverified (6.1).
- Builders must write the guard as a pure function and test it against every row of 7.6 (OQ 61).
- The contracts for later adapters are designed but not tested (ADR-0020).

## Open Questions

- OQ 53: core language after the slice (Python or compiled).
- OQ 61: the guard as a pure function, with a snapshot schema.
- OQ 44: artifact size limits per host. Not in records.
