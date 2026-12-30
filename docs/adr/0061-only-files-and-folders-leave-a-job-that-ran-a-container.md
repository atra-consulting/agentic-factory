# ADR-0061: Only Files and Folders Leave a Job That Ran a Container

- **Status:** Proposed
- **Date:** 2026-12-30
- **Design source:** `docs/factory/02a-slice-lifecycle.md`, section 6.7; `docs/factory/02b-slice-runtime.md`, section 12.3
- **First slice:** yes
- **Changes:** ADR-0013: the `agent` and `test` jobs check `out/` before they upload from it.
- **Approved by:** Karsten Silz, 2026-12-30. The removal of the container, added after the security review: Karsten Silz, 2026-12-30.

## Context

The `agent` and `test` containers can write to `out/`. A hijacked agent can control the first. Code that the agent wrote runs in the second. Both jobs upload from `out/` on the runner, after the container ends. `upload-artifact` follows symbolic links at the commit that we pin, and it has no input that stops this. So a link in `out/` puts a file of the runner into an artifact. Everyone who can read the repo can download it. We know of no secret that such a link reaches today. The job boundary must not depend on that.

## Decision

We check `out/` on the runner, in the `factory.yml` template, before each of these uploads.

- In `agent` and `test`, a step checks `out/` after the container step and before the upload.
- That step first removes the job's container, and fails unless Docker confirms that it is gone. A cancelled or timed-out step can leave the container running.
- It passes only when `out/` is a folder, not a link, and holds only files and folders. Links, pipes, sockets and devices fail it. A folder that it cannot read fails it too.
- Each upload runs only after that step passes. The `test` job still uploads `test.log` when tests fail.
- A failed check fails the job. When no job reported another exit code, the `failure` job reports a crash and stops the ticket (ADR-0047).
- The check runs on the runner, not in the core inside the container. We do not trust the container.

## Consequences

- A planted link fails the job before anything leaves it.
- The container has ended when the check runs, so nothing changes `out/` between the check and the upload.
- The factory writes only plain files to `out/`. A project test that leaves a link or a socket there fails the run.
- `factory.yml` changes, so this needs a factory release. Each project then renders its workflows again with that release. Until then, `doctor` of the new release fails the old file (ADR-0054).
- Rejected: a check inside the core. It runs in the container.
- Rejected: a copy of the plain files to a clean folder. It hides the attempt.
- **Not covered:** the project's other workflows (12.11).

## Open Questions

None.
