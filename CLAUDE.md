@AGENTS.md

## Agents

Project reviewers in `.claude/agents/`. Both report findings and are told to change nothing. They have no edit tool, but `Bash` can write, so this is an instruction, not a lock.

| Agent | Scope | When to use |
|---|---|---|
| `parity-reviewer` | `factory/`, `internal/`, `cmd/`, `tests/blackbox/` | Changes to behavior that the Python and Go programs share |
| `security-reviewer` | `factory/`, `internal/`, `cmd/`, `scripts/`, `.github/workflows/`, `.claude/`, `CLAUDE.md`, `AGENTS.md` | Changes to tokens, hosts, paths, environment, guard or workflows |
