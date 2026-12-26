# ADR-0048: Publish Runs Only After a Passed Check and Test

- **Status:** Accepted
- **Date:** 2026-12-26
- **Design source:** `docs/factory/03-reference.md`, section 11.4
- **First slice:** yes
- **Changes:** [ADR-0047](0047-a-crashed-run-always-records-a-stop.md): records a stop for one job timeout it lists as not covered. [ADR-0021](0021-cloud-runs-on-the-hosts-native-runner.md): the failure job also runs after a job timeout.
- **Approved by:** Karsten Silz, 2026-12-26

## Context

`publish` runs on `!failure() && !cancelled() && needs.guard.outputs.proceed == 'true'`. It asks that no job failed, not that `check` and `test` passed. A job that reaches its time limit is `cancelled`, and `failure()` is then false (ADR-0047, checked on a runner). So a timed-out `test` job does not stop `publish` (checked below). `publish` reads no test result, yet it opens the pull request with the status "factory checks and tests passed".

## Decision

We name the results that `publish` needs. Anything else keeps it off.

- **`publish`** runs only when all of these hold:
  - the guard said to proceed,
  - `check` ended in `success`,
  - `test` ended in `success`, or it was `skipped` and the phase has no tests (not `build`, not `test`).
- It keeps `!cancelled()`. Without a status function, GitHub would also skip `publish` when `test` is skipped on purpose.
- `agent` and `fetch` need no extra line. `check` cannot succeed without them.
- **`failure`** also runs when a job was `cancelled` but the run was not: `failure() || (!cancelled() && contains(needs.*.result, 'cancelled'))`. It then records a stop with the reason `crash`, as it does for any job with no exit code.
- A template test checks both conditions.

```yaml
publish:
  if: >-
    ${{ !cancelled() && needs.guard.outputs.proceed == 'true' && needs.check.result == 'success' &&
    (needs.test.result == 'success' || (needs.test.result == 'skipped' &&
    needs.guard.outputs.phase != 'build' && needs.guard.outputs.phase != 'test')) }}
```

Only the workflow template changes. The programs do not.

## Consequences

- A test job that did not finish can no longer lead to a pull request.
- A job timeout ends in a `stop` and the stopped label. A Gate 1 reset recovers.
- A new phase that runs tests must be named in the `publish` condition. The template test must fail until it is.
- An existing project renders the workflow again.
- A canceled run still posts nothing.
- **Not covered:** a changed workflow file. CODEOWNERS review is the control.
- Rejected: `publish` also checks the test result itself. The same workflow file would pass it that result.

## Check on a Runner

Checked on 2026-12-26 with a temporary workflow on `ubuntu-24.04`. Stand-in jobs played the factory jobs: one succeeded, one was skipped, and one reached `timeout-minutes: 1`.

| Condition | A needed job timed out | A person canceled the run |
|---|---|---|
| Old `publish`, the timed-out job is `test` | **ran** | did not run |
| Old `publish`, an earlier job timed out, so the next was skipped | **ran** | did not run |
| New `publish` | did not run | did not run |
| Old `failure`, `if: failure()` | did not run | did not run |
| New `failure` | ran | did not run |

The new `publish` condition also ran when `test` was skipped and `check` succeeded. The timed-out job's result was `cancelled`. The job after it was `skipped`.

## Open Questions

None.
