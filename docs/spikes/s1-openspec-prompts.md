# S1: OpenSpec Prompts Per Phase

- **Status:** planned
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

Not run yet.
