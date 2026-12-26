# ADR-0048: Publish Runs Only After a Passed Check and Test

- **Status:** Proposed
- **Date:** 2026-12-26
- **Design source:** `docs/factory/02b-slice-runtime.md`, section 11.4
- **First slice:** yes
- **Changes:** [ADR-0047](0047-a-crashed-run-always-records-a-stop.md): records a stop for one job timeout it lists as not covered.
- **Approved by:** not yet

## Context

`publish` runs on `!failure() && !cancelled() && needs.guard.outputs.proceed == 'true'`. It asks that no job failed, not that `check` and `test` passed. A job that reaches its time limit is `cancelled`, and `failure()` is then false (ADR-0047, checked on a runner). So a timed-out `test` job may not stop `publish`. `publish` reads no test result, yet it opens the pull request with the status "factory checks and tests passed". This is read from the workflow and the code. It is not yet seen on a runner.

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

Not done. It must be done before approval is acted on, because the second rule depends on it. Run a temporary workflow where a needed job reaches its `timeout-minutes`, then record:

- whether a job with the old `publish` condition runs,
- the value of `needs.<job>.result`,
- whether `cancelled()` is false, so that the new `failure` condition runs,
- that a run canceled by a person runs neither job.

If `cancelled()` turns out true, the old condition is safe, and the `failure` rule needs another form.

## Open Questions

None.
