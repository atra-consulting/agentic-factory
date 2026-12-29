# ADR-0059: Releases Are Built in CI From a Tag, and Python Goes

- **Status:** Proposed
- **Date:** 2026-12-29
- **Design source:** `docs/factory/02b-slice-runtime.md`, section 12.12, and `docs/factory/ext-compiled-core.md`, section 17.1
- **First slice:** yes
- **Changes:** ADR-0028: hosting, the attestation gate and the release jobs for the compiled files. ADR-0035: which hash the workflow pins, and the outside-in tests move to Go.
- **Approved by:** Karsten Silz, 2026-12-29. The `run` job under Release Workflow, added during implementation: Karsten Silz, 2026-12-29.

## Context

Go now does everything Python did (ADR-0035). The workflow templates still run `factory.pyz`, and nothing publishes a compiled file. Every job runs the core, so a swapped file runs attacker code. The repo is private, and the templates download without a token.

## Decision

We release the Go program from CI, switch the templates to it, and remove Python.

**Hosting**

- Releases are GitHub Releases of this repo. The owner makes the repo public, so a download needs no token. No agent changes the visibility.

**Files**

- Four files: `factory-linux-amd64`, `factory-linux-arm64`, `factory-darwin-amd64`, `factory-darwin-arm64`, and `SHA256SUMS`. No Windows.
- One script builds them, for CI and developers: `CGO_ENABLED=0`, `GOTOOLCHAIN=local`, `-trimpath`, `-buildvcs=false`, an empty build ID, and the version set at link time.
- `go.mod` names an exact Go version.
- CI builds twice from different folders, each with its own empty build cache, on every pull request and compares.

**Release Workflow**

- It starts on a `vX.Y.Z` tag. It refuses any other tag form, and a commit that is not on `main`.
- The check job has `contents: read` and runs `scripts/check.sh`.
- The build job has `contents: read`, a fresh runner and no cache. It runs no tests. It builds twice, compares and uploads the files.
- A `run` job starts each file on a runner of its kind (Linux and macOS, `amd64` and `arm64`) and checks the version it reports. It has no permissions and runs no tests. The publish job waits for it, and checks the files against the build job's hash.
- The tag reaches a step only through `env:`, after a full match on its form.
- The publish job checks out nothing, runs no repo code and uses no cache. It alone has `contents`, `attestations` and `id-token` write.
- It attests every file first, then creates the release. A failed attestation fails the job and leaves nothing to download.
- The release text says which files ran and which were only built.
- A tag runs the workflow of the tagged commit, so these checks do not stop a person who can push a tag. Before the first tag, the owner adds a ruleset that lets only the owner create, move or delete `v*`, and turns on immutable releases.

**Trust in a Hash**

- A person pins `core_sha256` only after the tagged commit is on `main`, and `gh attestation verify` passes with this repo, `release.yml` as signer workflow, the tag as source ref and that commit as source digest. The signer workflow alone does not prove the commit was reviewed. The setup doc gives the commands.
- Each job still checks the sha256. No job checks the attestation.

**Templates**

- The jobs run on `ubuntu-24.04` x86-64. So `core_url` and `core_sha256` keep their names and pin the `linux/amd64` file only.
- A job downloads it, checks the hash, then sets the execute bit. Containers mount it read-only.
- No image needs Python for the core. The proxy image needs CA certificates.

**Tests**

- The outside-in tests are rewritten in Go. Offline commands run the built program. Commands that reach the network run inside the test-only probe, which redirects the API. A test shows that the release file holds no redirect variable name.
- The probe keeps its operations, so tests and reviewers can still feed internal parts. No test needs Python, and the fake harness is not a Python script.
- A test pins the shipped lists, because nothing generates them any more.
- Before Python goes, we freeze golden files that hold the inputs and Python's answers: the generated parity cases, the cases recorded from the Python tests, and the hand-written ones. Cases that depend on the templates become hand-written Go cases.
- A test map in `docs/notes/` names the Go twin of every Python test, or why there is none. A script check proves that no Python test name is missing.

**Removal**

- `factory/`, the Python tests and scripts, `factory.pyz` and the parity reviewer go. The security reviewer keeps the sandbox wrapper, and tests web behavior only through the probe.
- `internal/shipped/` becomes the only source of the shipped lists, templates and definition-of-done files.
- The YouTrack probe becomes a separate test-only Go command, never released.
- The config regex subset (ADR-0038, ADR-0043) stays. The config contract does not change.
- CI keeps one job, `go`.

## Consequences

- One program to change. Runners and laptops need no Python for the core.
- Without Python there is no second program to compare with. Golden files hold what it answered on the day it left.
- The owner must change the required checks on `main`. `test (3.12)` and `test (3.13)` no longer report, so no pull request can merge until then.
- A public repo exposes all history, branches, issues, pull requests and Actions logs. This cannot be undone in practice.
- GitHub may refuse attestations for the plan or visibility. Then nothing can be released until this decision changes.
- Doctor fails a rendered workflow from an older factory. Render both again.
- No license file exists. That stays the owner's call.

## Open Questions

- `OQ 42`: hosting is answered here. Signing beyond the attestation stays open.
- `OQ 53`: Apple and Windows signing stay open. macOS installs use `curl` and need none (ADR-0028).
