# ADR-0030: Config File and Schema

- **Status:** Proposed
- **Date:** 2026-12-18
- **Design source:** `docs/factory/03-reference.md`, sections 8.6 and 8.9
- **First slice:** yes (build step 1). Some keys are for later features (see Consequences).
- **Changed by:** ADR-0035: core language; ADR-0038 (proposed): regex syntax

## Context

Each project must tell the factory its tracker, host, harness, approvers and limits. The agent must not be able to widen its own rights through this file. Both prior-art factories read JSON config with the standard library (internal).

## Decision

We keep project config in `.factory/config.json`, on the default branch. JSON, with `"version": 1`.

- **Key groups:** `init`, `enabled`, `key_pattern`, `tracker`, `identities`, `git_host`, `harness`, `frameworks`, `phases`, `gates`, `debug`, `intake`, `artifacts`, `test_command`, `build_paths`, `protected_paths`, `caps`, `forbidden_flags`, `forbidden_env`.
- **Strict:** unknown keys and unknown enum values fail closed (exit 4). Run files use the same rule (8.9): JSON, `"version": 1`, unknown fields fail.
- **Defaults:** shipped defaults fill optional keys. Examples: `gates.four_eyes` is `true`. `phases.*.eagerness` is `never`. `debug.trace` is `false`. `artifacts` is `tag: false`, `attach: none`, `post_merge_links: false`. `enabled` is `false`. Caps are defaults, not measured values.
- **`enabled` is `false` at start.** `init` writes it (see ADR-0029). While it is `false`, a required key may be `null`.
- **Approvers:** `gates.spec_approvers` and `gates.plan_approvers` are required. They are `group:<name>` or `users:<ids>`. `intent_approvers` defaults to `tracker.gate1_actors`. `four_eyes: false` needs a `risk_acceptance` with who, date and reason.
- **State mapping:** `tracker.states` maps every state of 7.1 to a tracker status or a GitHub label. On GitHub Issues, `backlog` and `done` are not label-mapped. No two states share a status or label.
- **What is protected:**
  - `protected_paths` adds to a shipped list. The harness config names in it are a core list that config cannot shorten.
  - `forbidden_flags` and `forbidden_env` add to shipped lists and never remove.
  - Framework blocks cannot set `install`. The argv comes from the core's table (ADR-0031).
  - `init` writes `init.completed_by`. Nothing else may.
- **Path regexes:** Python `re.search`, case-insensitive, after NFKC normalization.

## Consequences

- A config change is a PR. CODEOWNERS on `.factory/` is the real control.
- The schema is part of the stable contract (ADR-0027). A second core must read the same file.
- JSON has no comments. Whether users accept it is open.
- A missing `enabled` key counts as `false`. `init` always writes `false` explicitly.
- `artifacts.*` keys are later features (4.4). The slice validates them and does nothing with them.
- Builders must write the full schema, the shipped lists and a validator before the guard.

## Open Questions

- `OQ 29`: Is JSON acceptable, or are YAML or TOML worth a parser dependency?
- `OQ 5`: Stale-approval dismissal per host is not in records. It decides how revise-build works.
