Follow-up for: GH-74 — https://github.com/atra-consulting/ksilz-atra-agent-factory/issues/74
Branch: gh-74-failure-job-own-run-result
PR: none

Blocker:
  Reason: unexpected-pause
  Step: 8.1
  Details: ADR-0042 is Proposed and needs a person's approval before implementation (ADR-0036, AGENTS.md). No code changed.
  Attempted: Wrote the specification, ADR-0042 and the plan. One security review; the decision was rewritten from its findings and not reviewed again.

Run unattended via /bpf-do-fully-automatic. Run key: GH-74.

## Next

1. Approve or change ADR-0042 (`docs/adr/0042-the-failure-job-counts-only-results-of-its-own-run.md`).
2. Implement `docs/plans/PLAN-GH-74-FAILURE-JOB-OWN-RUN-RESULT.md`.

## Found by the Review, Outside GH-74

Both let a crashed run go unrecorded today. No ticket filed.

- The guard posts `start`, then fails before it writes its outputs (`factory/guard_cmd.py`, code download). The failure job has no run key. Confirmed by reading the code, not reproduced.
- An artifact upload fails after `exit=0` (`factory/templates/github/factory.yml`). The failure job sees no failed code (`first_failure` in `factory/failure.py`). Confirmed by reading the code, not reproduced.

## Later, Same Day

Karsten Silz approved ADR-0042 as written. The run resumed and implemented the plan. The blocker above is resolved.
