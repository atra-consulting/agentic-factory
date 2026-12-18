# ksilz-atra-agent-factory

A project-neutral agent factory. It takes a ticket, interviews people, writes intent, spec and plan with a spec-driven development (SDD) framework, builds the code with a coding agent, and opens a pull request. People approve at five gates. The factory never merges.

**Status:** design only. Nothing is built yet.

## Where the Design Lives

The full design is in the Almanach repo: `docs/factory/00-index.md` (branch `blueprint-factory-init`, PR #28). This repo holds the decisions as architectural decision records (ADRs) and, later, the code.

- `docs/adr/`: one file per decision. Start at `docs/adr/README.md`.

## First Slice

GitHub Issues, GitHub, Claude Code and OpenSpec. Cloud only. See design section 4.4 for the cut and the build order.

## Rules

- Python 3.12 or newer, standard library only, for the first slice (ADR-0027).
- Run Python as `python3 -I`.
- Docs use US English, short sentences, active voice, and Title Case headings.
- A decision change is a new ADR that supersedes the old one. Old ADRs stay.
