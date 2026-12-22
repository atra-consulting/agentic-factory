# S1: OpenSpec Prompts Per Phase

- **Status:** done (2026-12-18)
- **Open questions:** OQ 2 (separate spec and plan steps), OQ 62 (digit-only change names)
- **Blocks:** OpenSpec framework block (design 10.3), build step 5
- **ADRs to update:** ADR-0024 (framework encapsulation), ADR-0003 (six phases)
- **Run after:** S2, in the mode S2 picked (bare or not)

## Question

Can OpenSpec write the spec files without the plan files? Which exact prompts give the factory three separate runs: spec, plan and build?

## Why It Matters

- The design splits spec (Gate 3, business people approve) from plan (Gate 4, developers approve).
- For OpenSpec, `proposal.md` and `specs/` are the spec, and `design.md` and `tasks.md` are the plan (10.3).
- `/opsx:propose` may write all four at once. Then the spec run would also write the plan, and the check step (12.8) would refuse the patch.
- The block has the build prompt (`/openspec-apply-change {change}`), but spec and plan prompts are open.

## Setup

- The sample repo and versions from S2.
- One sample ticket text, saved as a file. Use a small feature: "Add a health endpoint that returns the app version."
- The change name the factory assigns: `<key-lower>`, for example `abc-123`. Also try `123` (digit only, OQ 62).

## Steps

1. **List commands.** Record every command and skill OpenSpec generates for Claude Code at the pinned version. Note the real names. The design cites `/opsx:propose` and `/opsx:apply` [S-0017, S-0029], and the workshop used `/openspec-apply-change`.
2. **Propose as is.** Run `/opsx:propose` with the ticket text and change name `abc-123`. Record which files it writes.
3. **Spec only, by prompt.** Run `/opsx:propose` with an added instruction: "Write only `proposal.md` and `specs/`. Do not write `design.md` or `tasks.md`." Record the files. Run it three times. The result must be the same each time.
4. **Plan only.** On top of step 3's files, run a prompt that writes `design.md` and `tasks.md` from the existing proposal and specs. Try the OpenSpec command for this if one exists. Record if it changes the spec files. It must not.
5. **Build.** On top of step 4, run the build prompt. Record that it changes only code and task check-offs in `tasks.md` (`build_writable_spec`).
6. **Change name.** Repeat step 3 with change name `123`. Record if OpenSpec accepts it.
7. **Validate.** Run OpenSpec's own validate command after each step, if it has one. Record its exit code.

## Pass and Fail

- **Pass:** step 3 writes only spec files in three runs out of three. Step 4 writes only plan files. Step 5 keeps to code and check-offs.
- **Partial:** step 3 sometimes writes plan files. Then the spec run must delete them before the patch, or the check step refuses. Record how often.
- **Fail:** no prompt keeps spec and plan apart. Then OpenSpec runs spec and plan in one run, and the design must merge Gates 3 and 4 for OpenSpec, or pick another split.

## What Each Result Changes

- **Pass:** fill `spec_prompts`, `plan_prompts`, `build_prompts`, `spec_skill`, `plan_skill` in the shipped OpenSpec block. ADR-0024 records the exact prompts and the OpenSpec version they were tested with.
- **Partial:** ADR-0024 records a cleanup step. The check step test list (12.13) gets a test for stray plan files in a spec patch.
- **Fail:** ADR-0003 and ADR-0024 need a design decision from a person. Stop and ask.
- **Digit-only name refused:** the change name becomes `<prefix>-<key-lower>`, for example `t-123`. Update the change-name rule (10.3) and ADR-0024.

## Result

**Pass.** Run on OpenSpec 2.0.0, Claude Code 2.1.353, model `sonnet`, not in bare mode (see S2). Raw output: `results/s1/`.

- **Commands differ from the design.** OpenSpec 2.0.0 installs skills, not slash commands: `/openspec-propose`, `/openspec-apply-change`, `/openspec-explore`, `/openspec-update-change`, `/openspec-sync-specs`, `/openspec-archive-change`. The design's `/opsx:propose` is an alias in the skill text only.
- **`/openspec-propose` writes spec and plan together:** `proposal.md`, `specs/`, `tasks.md` (and `design.md` when needed). So it cannot be the spec prompt.
- **The CLI builds one artifact at a time.** `openspec new change <name>`, then `openspec instructions <artifact> --change <name> --json` for `proposal`, `specs`, `design`, `tasks`. The factory's own prompts drive it.
- **Spec only:** 3 of 3 runs with the spec prompt wrote only `proposal.md`, `specs/<capability>/spec.md` and `.openspec.yaml`. Same files each time. About 0.18 USD and 8 to 9 turns each.
- **Plan only:** the plan prompt on top wrote only `design.md` and `tasks.md`. It changed no spec file. 0.18 USD.
- **Build:** `/openspec-apply-change t-123` changed `src/`, its test, and check-offs in `tasks.md` (3 lines). 0.29 USD. It asked a question at the end (a port was busy), so build prompts must say "ask nothing; write assumptions".
- **Digit-only change names work.** OpenSpec accepted `123`. The change name stays `<key-lower>` with no prefix.
- **`.openspec.yaml`:** `openspec new change` writes it into the change folder. The spec file list must allow it, or the check step refuses the spec patch.
- **The build ran Python and probed a local port,** although `--allowedTools` allowed only `openspec` shell commands. It reported no permission denial. Most likely cause: without `--bare`, `claude -p` also applies the user-level allow rules from `~/.claude/settings.json` (not verified: the spike could not read that folder). So `--allowedTools` is not a boundary on a developer machine. See S2.

Prompts used: `spec-prompt.tmpl` and `plan-prompt.tmpl` in `results/s1/`. They become the shipped `spec_prompts` and `plan_prompts` after review.

Tool allowlist that worked for spec and plan runs: `Read`, `Write`, `Edit`, `Glob`, `Grep`, `Bash(openspec new change:*)`, `Bash(openspec instructions:*)`, `Bash(openspec status:*)`, `Bash(openspec validate:*)`, `Bash(openspec context:*)`, `Bash(openspec list:*)`. The skills themselves declare `allowed-tools: Bash(openspec:*)`, which would also allow `openspec feedback` (network), `openspec install` (download) and `openspec archive`.
