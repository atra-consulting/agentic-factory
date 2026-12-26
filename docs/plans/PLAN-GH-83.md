# Implementation Plan: GH-83

A bug fix toward the design and the config schema: `forbidden_flags` is an object of harness to flags. No ADR.

**Agent:** direct · **Model:** n/a

1. `factory/agent.py` and `internal/agent/agent.go`: pass the list of the `claude-code` harness to the adapter.
2. Outside-in test: a flag that a project adds under `forbidden_flags.claude-code` stops the run.
