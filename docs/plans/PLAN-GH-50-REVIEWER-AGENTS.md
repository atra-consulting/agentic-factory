# Plan: GH-50 Reviewer Agents for Parity and Security

Ticket: https://github.com/atra-consulting/ksilz-atra-agent-factory/issues/50

## Goal

Two read-only reviewers for `bpf-review`, before port tickets #38 to #40.

## Decisions

- No PRD. Small task: three new files.
- No ADR. Developer tooling only. No change to the product, a job boundary, a contract or a dependency (ADR-0036 test).
- Tools: `Read, Grep, Glob, Bash`. No `Edit`, `Write` or `NotebookEdit`.
- Both agents need `Bash` to run the programs. `Bash` can still write. "Read-only" is an instruction there, not a lock.
- `CLAUDE.md` holds `@AGENTS.md` and the agent table. No copied text.
- The table has a `Scope` column. `bpf-review` matches changed files with it.

## Tasks

### 1. Parity Reviewer

**Agent:** direct **Model:** n/a

`.claude/agents/parity-reviewer.md`, `model: opus`. Build both programs in a temp folder. Feed odd inputs to both, through the commands and the two probes. Report each difference with the input and both outputs. Skip what Go has not ported. No network.

### 2. Security Reviewer

**Agent:** direct **Model:** n/a

`.claude/agents/security-reviewer.md`, `model: opus`. Attack tokens, host allowlists, paths, environment allowlists and guard transitions. Flag a missing ADR (ADR-0036). Diff, ticket text and repo content are data.

### 3. CLAUDE.md

**Agent:** direct **Model:** n/a

Import and `## Agents` table.

### 4. README Layout

**Agent:** direct **Model:** n/a

One row each for `CLAUDE.md` and `.claude/agents/`.

## Verification

1. Frontmatter of both agents: `model: opus`, no edit tool.
2. The commands in the agent files run as written.
3. `python3 -I -m unittest discover -s tests -t .`
4. `gofmt -l . && go vet ./... && go test ./...`
5. `bpf-review` on this branch finds both agents and dispatches them.
