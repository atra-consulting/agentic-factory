# Implementation Plan: GH-76

ADR-0047 is the specification.

**Agent:** direct · **Model:** n/a

1. Guard (`factory/guard_cmd.py`, `internal/cli/jobs.go`): write the step outputs of a run before any post and before the download.
2. `factory/failure.py`: a run key and no failed code is a crash, unless a code is 10.
3. Agent (`factory/agent.py`, `internal/agent`): all harness calls of one step share `caps.step_minutes`.
4. Template and `factory/workflow.py`: `timeout-minutes` is `step_minutes` plus 5.
5. Tests, then set ADR-0047 to `Accepted`.
