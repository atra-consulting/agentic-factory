@AGENTS.md

## Agents

Project reviewers in `.claude/agents/`. Both report findings and change nothing.

| Agent | Scope | When to use |
|---|---|---|
| `parity-reviewer` | `factory/`, `internal/`, `cmd/`, `tests/blackbox/` | Changes to behavior that the Python and Go programs share |
| `security-reviewer` | `factory/`, `internal/`, `cmd/`, `scripts/`, `.github/workflows/` | Changes to tokens, hosts, paths, environment, guard or workflows |
