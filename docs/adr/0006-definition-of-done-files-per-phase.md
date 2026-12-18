# ADR-0006: Definition-of-Done Files Per Phase

- **Status:** Proposed
- **Date:** 2026-12-18
- **Design source:** `docs/factory/02a-slice-lifecycle.md`, section 7.9 (Almanach repo)
- **First slice:** yes for fixed `[auto]` lines. `[review]` lines: later (design 4.4).

## Context

Each phase needs a clear test for "done". The test must be visible to people, editable by the project, and safe from the agent. A rule the agent can edit is no rule.

## Decision

We keep one definition-of-done file per phase in `.factory/dod/`: `intent.md`, `spec.md`, `plan.md`, `build.md`, `test.md` and `pr.md`.

- **Choice:** `init` copies the shipped defaults (13.5). Users edit them in a PR.
- **Choice:** the files sit under the protected path `.factory/`. CODEOWNERS review applies and no agent patch can change them (attack test 40).
- **Choice: format.** Markdown. One checklist per file. Each line starts with `[auto]` or `[review]`.
  - `[auto]`: names a check from a fixed list in the core, with parameters. Examples: file exists, one sentence, at most N characters, has the heading X. An unknown name fails closed.
  - `[review]`: free text. A model judges each line. A failed line blocks the phase and sends questions or a revision. It never clears anything.
- **Choice: fixed core minimum.** A file cannot remove: the file exists, the size caps, the marker and invisible-character checks (12.8), and the protected paths. Users add lines only.
- **Choice:** the bot posts the result with each deliverable: which lines passed, which blocked.
- **Trust:** the guard reads the files from the default branch only. They are config, not ticket data. `doctor` reports every difference from the shipped defaults.
- Shipped defaults, in brief:
  - Intent: one sentence, goal and reason, no solution.
  - Spec: business acceptance criteria in domain words, each testable, no implementation detail.
  - Plan: testable acceptance criteria, tasks, files and risks, each criterion traces to a spec criterion.
  - Build: checks and tests pass, changes stay in `build_paths`, plan tasks done.
  - Test: each criterion has a test or a named manual step, results listed.
  - PR: links intent, spec, plan and test; lists assumptions and results.

## Consequences

- Projects can tighten the rules without code changes. A loosening edit still needs a code-owner review (threat T25).
- The first slice has no `[review]` lines (4.4). But the Gate 2 auto-pass of ADR-0004 needs one model review (7.7). The design does not say how the slice does this (see Open Questions).
- A builder must write the fixed list of `[auto]` checks and the line parser before `init` can ship defaults.
- The default `.factory/dod/intent.md` text is not written yet.

## Open Questions

- `OQ 60`: line grammar, the fixed `[auto]` list and its parameters, how a `[review]` line is judged (one call or one per line), and the result schema.
- `OQ 50`: scan rules and shipped default text.
- No `OQ` number: 4.4 puts `[review]` lines later, but 7.7 needs a model review for the Gate 2 auto-pass. The design does not say which one wins in the first slice.
