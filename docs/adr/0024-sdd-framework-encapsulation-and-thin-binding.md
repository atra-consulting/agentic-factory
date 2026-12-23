# ADR-0024: SDD Framework Encapsulation and Thin Binding

- **Status:** Proposed
- **Date:** 2026-12-18
- **Design source:** `docs/factory/02b-slice-runtime.md`, sections 10.1 to 10.3; `docs/factory/01-front.md`, principle 4 (Almanach repo)
- **First slice:** yes (OpenSpec only)

## Context

The brief wants many SDD frameworks (R1), and the factory must not become a new one. Frameworks need different runtimes: Python and `uv`, none or Node, or all three. The agent step must not install anything. Framework setup files are also a path for an attacker.

## Decision

We treat each framework as an external tool, and bind it thinly through a config block.

- **Install.** The runner image or an install step installs each framework at a pinned version. Never the core. Never the agent step at run time. On a developer machine, `factory config` runs the install (ADR-0020: later).
- **Protected paths.** Framework setup files (`.specify/`, `_bmad/`, `openspec/config.yaml`) are protected. A spec or plan run may write only under the framework's `doc_paths`, and only its own spec or plan files.
- **One framework per ticket.** Order: manual run variable, then one `sdd-<name>` label, then `frameworks.default`. Plan and build take the framework only from the approved `spec` marker.
- **Config block per framework (10.3).** Fields include `spec_change_re`, `doc_paths`, `spec_files`, `plan_files`, `spec_required`, `plan_required`, `spec_main`, the four phase skills, `intent_file`, `test_file`, prompt lists, `plan_tools`, `build_tools`, `build_writable_spec`, `env`, `forbidden_env` and `install`.
- **Change name.** The factory sets it from the key, as `<key-lower>`, and passes it as `{change}`.
- **OpenSpec for the slice.** `proposal.md` and `specs/` are the spec. `design.md` and `tasks.md` are the plan. License MIT [S-0017]. Standalone install needs no Node.js [S-0024]. Build prompt: `/openspec-apply-change {change}`. Spec and plan prompts are open. Env: `OPENSPEC_TELEMETRY=0`.
- **Principle 4 exception.** The factory adds `intent.md`, `test.md` and the `BAC-n` and `AC-n` sections beside the framework's own files. Otherwise it adopts the framework unchanged.

Spec Kit and BMad blocks are partly open. BMad cannot run until OQ 43 is solved. See `ext-frameworks.md`.

## Consequences

- Adding a framework means a new block and a pinned install, not core code.
- The record names `/opsx:propose` and `/opsx:apply` for OpenSpec [S-0017, S-0029]. The example prompts come from the workshop template. Each block must pin and test its prompts.
- OpenSpec values are internal, not quote-checked. Spec Kit and BMad values are not verified.
- Builders must run the spike on OpenSpec prompts first (ADR-0020).

## Open Questions

- OQ 2: can OpenSpec write spec files without plan files? Not in records.
- OQ 56: how `intent.md`, `spec.md`, `plan.md` and `test.md` map onto each framework.
- OQ 58: unattended install commands. OpenSpec has none in records.
- OQ 41: Spec Kit current-spec pointer.
- OQ 43: BMad shell allowlist.

## Spike Results (2026-12-18)

From spike S1, OpenSpec 2.0.0:

- OpenSpec installs skills, not slash commands: `/openspec-propose`, `/openspec-apply-change` and four more. `/opsx:propose` is only an alias in the skill text.
- `/openspec-propose` writes spec and plan in one run. The factory therefore drives the CLI with its own prompts: `openspec new change <name>`, then `openspec instructions <artifact> --change <name> --json` per artifact. Spec runs write `proposal` and `specs`. Plan runs write `design` and `tasks`. Three spec runs out of three kept to their files.
- `openspec new change` also writes `.openspec.yaml` into the change folder. It belongs to the spec files.
- Digit-only change names work. The change name is `<key-lower>`.
- `openspec init --tools claude` installs without questions. It writes skills into `.agents/skills/` and symlinks them from `.claude/skills/`. The design's installer rule refuses symlinks (13.9). That rule must change for OpenSpec: for example, the installer copies the link targets, or accepts links that stay inside `.agents/skills/`.
- The skills declare `allowed-tools: Bash(openspec:*)`. That would allow `openspec feedback` (network), `openspec install` (download) and `openspec archive`. The factory passes its own exact tool list instead.
