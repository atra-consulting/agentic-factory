# ADR-0047: A Run That Crashes After the Guard Decided Records a Stop

- **Status:** Accepted
- **Date:** 2026-12-25
- **Design source:** `docs/factory/03-reference.md`, section 11.4
- **First slice:** yes
- **Changes:** [ADR-0042](0042-the-failure-job-counts-only-results-of-its-own-run.md): closes two of the cases it lists as not covered.
- **Changed by:** [ADR-0048](0048-publish-needs-a-passed-check-and-test.md): records a stop for a job timeout, listed as not covered.
- **Approved by:** Karsten Silz, 2026-12-26

## Context

Three failures leave no `stop` comment and no stopped label, so the ticket looks active (issue #76). First, the guard posts `start` and writes its step outputs only after the code download. A failed download leaves no run key. Second, a step such as an artifact upload fails after the factory step wrote `exit=0`. The failure job then finds no failed code. Third, a hung agent hits the job's time limit before the factory's own limit. Both are `caps.step_minutes`, and the job clock starts first. GitHub then cancels the job, and the failure job does not run.

## Decision

We give the failure job the run key early. We trust that it only runs after a failure. The factory's own time limit ends before the job's limit.

- **Guard:** when the decision is `run`, it writes its step outputs before it posts anything and before the download. The values do not change.
- **Failure job:** when it has a run key, and no job reports a code other than 0 or skipped, it records a stop with the reason `crash`.
- A code of 10 still posts nothing. So do the codes 2 and 7.
- A result of the same run still posts nothing (ADR-0042).
- **Job limit:** each job's `timeout-minutes` is `caps.step_minutes` plus 5. The template takes this value as `job_minutes`.
- **Agent:** all harness calls of one step share one budget of `caps.step_minutes`, as the test attempts already do. A step that uses it up exits 1.
- Both programs and the workflow template change.

## Consequences

- Both cases in issue #76 and a hung agent or test run end in a `stop` and the stopped label. A Gate 1 reset recovers.
- A multi-call phase that needs more than `caps.step_minutes` in total now fails. A project raises `caps.step_minutes` then.
- A job can now run 5 minutes longer. The lock expiry does not change. It still covers all job limits when `caps.step_minutes` is 5 or more.
- An existing project renders the workflow again to get the longer limit.
- If posting `start` itself fails, the failure job tries to post a stop without a `start`. That is wanted: the run crashed.
- The failure job now depends on its workflow condition, `if: failure()`. A changed template that runs it always would stop good runs. A template test must check the condition.
- GitHub keeps the outputs that a step wrote before it failed (checked below).
- The Go port of the failure job (#40) follows this rule.
- **Not covered:** a canceled run. `failure()` is false then.
- **Not covered:** a job that still reaches its `timeout-minutes`. GitHub marks it `cancelled`. This can happen when setup takes more than 5 minutes, such as a slow image pull. It can also happen in `guard`, `fetch`, `check` and `publish`, which have no time limit of their own.
- Rejected: run the failure job on `cancelled()` too. A person who cancels a run would then get a stop.

## Check on a Runner

Checked on 2026-12-26 with a temporary workflow on `ubuntu-24.04`. In each case a step wrote an output, then ended as follows.

| End | Job result | Output kept | `if: failure()` job ran |
|---|---|---|---|
| `exit 1` | failure | yes | yes |
| Shell killed | failure | yes | yes |
| Step timeout | failure | yes | yes |
| A later step fails | failure | yes | yes |
| Job timeout | cancelled | yes | no |

## Open Questions

None.
