# Implementation Plan: GH-81

ADR-0045 is the specification.

**Agent:** direct · **Model:** n/a

1. `factory/export.py`, `internal/export`: one name test (ASCII case only, so both programs agree). Unpack refuses a hit, exit 3.
2. `factory/agent.py`, `internal/agent`: walk the export before the patch. A hit, or an unreadable folder, is exit 3 with no patch.
3. Tests: names, archive entries, a repository the harness makes.
4. Set ADR-0045 to `Accepted`.
