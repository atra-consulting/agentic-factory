# ADR-0014: Deterministic Checks Decide, the Model Can Only Block

- **Status:** Proposed
- **Date:** 2026-12-18
- **Design source:** `docs/factory/02b-slice-runtime.md`, section 12.8; `docs/factory/02a-slice-lifecycle.md`, sections 7.7 and 7.9 (Almanach repo)
- **First slice:** yes (`[review]` definition-of-done lines are later)

## Context

Nobody can verify that a model obeys its prompt. The agent output is untrusted. Principle 3 says the factory judges success itself. A model that can clear a check can be talked into it by ticket text.

## Decision

We let code decide and let the model only object.

- A check step runs with no secrets. It posts nothing. It writes `out/verdict.json` (`ok`, `failures[]`).
- It runs every row of 12.8 offline over `in/` and `out/`. Rows that need live state run in guard and publish only: kill switch, ticket hash, run counts. Publish re-runs every row.
- Rows, in groups:
  - Identity and config: key pattern, `init` complete, ref, forbidden flags and env, harness config scan (ADR-0016).
  - Patch: patch-only hand-off, patch validation, protected paths, spec and plan scope, build and test scope, size.
  - Content: rendered content, invisible characters, posted text, marker forgery, secret scan (ADR-0017).
  - Run: test command (named command only, split with `shlex.split`), tests, events, result schema, caps.
- A fail row stops the run. Exit 3 sends the failure job to post a `stop` marker.
- Agents can block but never clear. Intent check: a deterministic part plus one read-only model call. The call may return `not_ready` with questions. It can never make an intent complete alone (7.7).
- Gate 2 auto-pass needs an explicit `ready`. A timeout, an error or an unparsable answer counts as not ready.
- Definition-of-done files: `[auto]` lines name a fixed check in the core. An unknown name fails closed. A failed `[review]` line blocks and sends questions. It never clears anything (7.9).
- The core has a minimum no file can remove: file exists, size caps, marker and invisible-character checks, protected paths.
- Unknown harness event format: a warning, then a stop in the cloud.

## Consequences

- A fooled model can delay a run. It cannot approve one.
- Every row needs a passing and a failing test case (12.13).
- Users can add definition-of-done lines but cannot remove the minimum.
- Checks are text rules, not proof. Plausible but wrong code reaches Gate 5, the last control.
- Builders keep the check list as one table in code, so tests can walk it.

## Open Questions

- `OQ 50`: the exact patterns behind each finding and rule are not written yet.
- `OQ 60`: the definition-of-done line grammar, the fixed `[auto]` list and how a `[review]` line is judged.
- `OQ 61`: the guard as a pure function, so every row gets a pass and a fail case.
