# PLAN: GH-74 Failure Job Counts Only Results of Its Own Run

PRD: `docs/prds/PRD-GH-74-FAILURE-JOB-OWN-RUN-RESULT.md`. Decision: ADR-0042.

**Do not start before a person approves ADR-0042.** Then record who and when in `Approved by`.

## 1. Tests First (`tests/test_failure.py`)

**Agent:** none, direct. **Model:** sonnet.

Add a helper that builds bot `start` and result comments with a given `run`. The test env gets `FACTORY_RUN=9-1`.

| Case | Comments, in order | Expected |
|---|---|---|
| Old stop, new run (GH-74) | `stop` `8-1`, `start` `9-1` | `stop` posted, stopped label |
| Result of this run | `start` `9-1`, `build` `9-1` | nothing posted |
| Repeated failed job | `start` `9-1`, `build` `9-2` | nothing posted |
| Stop by this run's guard or publish | `start` `9-1`, `stop` `9-1` | nothing posted |
| No own start | `stop` `8-1` | `stop` posted |
| Edited own start | edited `start` `9-1`, `build` | `stop` posted |
| Older attempt does not stand in | `start` `9-1`, `stop` `9-1`, `FACTORY_RUN=9-2` | `stop` posted |
| Exact value | `start` `99-1`, `stop` | `stop` posted |
| Other run key | `start` `9-1` of another run key, `stop` | `stop` posted |
| `FACTORY_RUN` empty or malformed | `start` `9-1`, `build` | `stop` posted |

Change `test_result_already_posted`: add the `start` marker before the `build` marker.

Add tests: `guard` writes the `run` output; `FACTORY_RUN` is allowed in the failure job only; the workflow template passes it.

The new cases must fail before step 2.

## 2. Code

**Agent:** none, direct. **Model:** sonnet.

- `factory/guard_cmd.py`: add `run=<run_id>` to the outputs of a started run, empty otherwise.
- `factory/templates/github/factory.yml`: add the guard job output `run` and `FACTORY_RUN` in the failure job.
- `factory/envcheck.py`: add `FACTORY_RUN` to `FAILURE_INPUTS`.
- `factory/failure.py`: read the comment list once. Own start: the last unedited bot `start` with this run key and `run` equal to a well-formed `FACTORY_RUN`. Return silent only if a result comes after it. Update the module docstring.
- Go, already ported parts: `internal/envcheck/envcheck.go` and the guard outputs.
- If `factory/shipped.py` changes, run `python3 -I scripts/export_shipped.py`.

## 3. Docs

- `docs/factory/03-reference.md`, 11.4: add `FACTORY_RUN` to the environment list and say "posts one `stop` marker unless this workflow run already posted a result (ADR-0042)".
- Comment on #40: the Go failure job follows ADR-0042.

## 4. Verify

- `scripts/check.sh` passes, including the outside-in tests on both programs.
- Run `parity-reviewer` and `security-reviewer` on the diff.

## Out of Scope

GH-71. Guard decisions. The Go port of the failure job (#40).
