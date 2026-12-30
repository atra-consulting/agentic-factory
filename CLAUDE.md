@AGENTS.md

## Agents

Project reviewer in `.claude/agents/`. It reports findings and is told to change nothing. It has no edit tool, but `Bash` can write, so this is an instruction, not a lock.

| Agent | Scope | When to use |
|---|---|---|
| `security-reviewer` | `internal/`, `cmd/`, `tests/`, `scripts/`, `images/`, `.github/workflows/`, `.claude/`, `CLAUDE.md`, `AGENTS.md` | Changes to tokens, hosts, paths, environment, guard or workflows |
