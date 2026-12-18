# ADR-0029: `init` Assesses the Project and Gates Every Run

- **Status:** Proposed
- **Date:** 2026-12-18
- **Design source:** `docs/factory/02b-slice-runtime.md`, sections 13.5 to 13.8 (Almanach repo)
- **First slice:** yes (`init` is build step 10). Optional model review (`--review-docs`) is later.

## Context

A project needs a valid config, a view of its fit for agents, and a guard against skipped setup. The repo is hostile input: a ticket author or a past commit may have planted code or text. A model call that proposes config would widen what runs, and project docs can carry prompt injection.

## Decision

We add `factory init`. A person runs it in the project repo on a developer machine.

- **Flow:** detect from the repo, ask questions with detected defaults, assess the project, show the report and the proposed files as a diff. `factory init --apply <hash>` writes exactly that diff. The change goes through a PR. `--scan` asks nothing.
- **New config says `enabled: false`.** A person turns it on by hand in a PR. "Not known yet" is valid: `init` writes `null`, legal only while `enabled` is `false`.
- **Hostile repo:** no repo code runs. Files are read as Git blobs. Symlinks are skipped. Git runs in a temporary directory without the repo's config or hooks. Child processes get an environment allowlist. `--apply` refuses symlinks and special files.
- **No tokens, no API calls, no framework install, no account changes.**
- **Assessment is a deterministic scan, with no model call.** The same commit, answers and version give the same report. Findings are `blocker`, `gap` or `info`. There is no score, because records hold no named, primary study of what makes a project suit agents [S-0156].
- **Report and apply hash:** `.factory/assessment.md` has no timestamps. `--apply` scans again. With no draft, another hash, or a changed `HEAD` or target file, it writes nothing (exit 2).
- **Rerun only tightens.** With a committed config, `init` asks only for `null` values. It may propose: answers for `null`, `enabled` to `false` for a new blocker, new `protected_paths`, new `forbidden_env`, new `forbidden_flags`. Nothing comes from a model or repo text. A person changes anything else by hand.
- **No run before `init` completes.** Every command except `init`, `doctor` and `config` checks: the config passes the 8.6 schema with no `null`, it holds the `init` block, and `.factory/assessment.md` exists. Otherwise it exits 7. It posts nothing and moves no ticket.
- **`init` writes no instruction file and no documentation.** A person writes what is missing.

## Consequences

- A skipped setup stops. A hand-written `init` block can fake completion. CODEOWNERS review on `.factory/` is the control.
- Completion is not approval to run. `enabled` must be `true`, and `doctor` still fails on an open blocker.
- The slice builds everything here except the model review. The slice fixes the scan patterns in one rule table, with a test fixture per rule (OQ 50).
- One repo has one `test_command` and one `build_paths` list. With several build roots, `init` warns.
- Dropping model proposals loses the convenience the workshop template had. This is on purpose.

## Open Questions

- `OQ 44`: Artifact size limits per host.
- `OQ 46`: Assessment thresholds for size and documentation.
- `OQ 47`: What makes a codebase suit agents. No named study in records.
- `OQ 48`: Artifact paths for more frameworks.
- `OQ 49`: Can each harness run with every tool off? Needed for `--review-docs`.
- `OQ 50`: The scan rule table and the default `intent.md` text are not written.
