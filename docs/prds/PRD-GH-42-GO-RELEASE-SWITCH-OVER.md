# PRD: GH-42 Go Port 8/8, Release and Switch-Over

## Business Summary

The factory ships as one compiled Go program, released by CI, that anyone can download and check. Projects no longer need Python to run it. The old Python program goes away, so every change is made once.

## Technical Summary

CI builds reproducible files for linux and darwin on amd64 and arm64, publishes them with sha256 sums and artifact attestations, and the workflow templates run the linux/amd64 file. The outside-in tests move from Python to Go. Then `factory/`, the zipapp build and all other Python go.

## Source

GitHub issue #42, part of epic #2. ADR-0035 (Go, full switch) and ADR-0028 (releases from CI). Design 12.12 and 17.1. Needs #41, which is merged.

## Problem Statement

- Two programs do the same job. Each change is made twice.
- The workflow templates still download and run `factory.pyz`.
- There is no release process. Nothing publishes a file or a hash.
- Runner images need Python only because of the factory core.

## Business Requirements

1. A release comes from CI only, never from a laptop.
2. Every released file can be checked: one sha256 per file, plus a GitHub attestation that names the workflow that built it.
3. No attestation means no release.
4. The same source gives the same bytes.
5. The release says which files were run and which were only built.
6. Projects need no change to their config.
7. No test coverage is lost in the switch.
8. Memory and run time of the Go program are measured against Python and recorded.
9. No Python is left in the repo.

## Special Instructions

Decisions by the owner on 2026-12-29:

- The repo becomes public, so workflows can download releases without a token. **The owner changes the visibility.** No agent does.
- If GitHub refuses the attestation, the release job fails.
- The outside-in tests are rewritten in Go.

## Implementation Approach

Order matters, because Python is the reference until the last step.

1. **Decide.** A new ADR covers release, hosting, tests and removal. A person approves it before any code (ADR-0036).
2. **Tests first.** Rewrite the outside-in tests in Go. Run them next to the Python ones against the Go program. Map each Python test to its Go test. Do the same for behavior that only the in-process Python tests cover.
3. **Last parity check and measurement,** while both programs exist. Freeze Python's answers for fixed seeds of the generated parity tests as golden files for Go tests.
4. **Remove.** Delete the Python code and tests. Move the shipped lists, templates and definition-of-done files to their new single home. Update CI, `scripts/check.sh`, reviewer agents, `CLAUDE.md`.
5. **Switch.** Templates, lint, setup docs, Dockerfile and the YouTrack probe use the Go program.
6. **Release.** A build script and a release workflow that runs on a version tag. Then `AGENTS.md`, `README.md` and the design docs.

## Test Strategy

- A test map: every Python test name, its Go test, or the reason it is dropped. A Python-Go comparison may drop only when golden files hold its cases, so the generated guard and config cases stay.
- The Go suite passes against the built program, and fails when the behavior is broken.
- The release build runs twice from different folders. The files must be equal.
- The darwin/arm64 file runs on an Apple Silicon Mac. CI runs the linux/amd64 file.
- A render and lint test covers the new templates.
- Network commands run inside the test-only probe, which redirects the API. So one test runs the release file itself and shows it has no redirect.
- No test uses the network.

## Non-Functional Requirements

- Fail closed: a bad tag, a hash mismatch or a failed attestation stops the release.
- Least privilege, in two jobs. The build job runs `scripts/check.sh` and builds, with read access only. The publish job runs no repo code, uses no cache, and alone may write releases and attestations.
- The publish job attests first and makes the release public last. A failed attestation leaves nothing to download.
- An exact Go version, `GOTOOLCHAIN=local` and `-buildvcs=false`, so a later build gives the same bytes.
- Actions pinned by commit SHA.
- Standard library plus `golang.org/x/text`. No new dependency.

## Success Criteria

- All four targets build reproducibly in CI.
- The darwin/arm64 file runs on this Mac. Targets built but never run are named.
- A version tag on `main` publishes four files, their sha256 sums and attestations.
- The setup docs say how to check a file before pinning its hash: `gh attestation verify` with the release workflow and the tag named, not the repo alone.
- The templates download one file, check its hash and run it. No `python` in them.
- `git ls-files '*.py'` is empty.
- Memory and run time are recorded in `docs/notes/`.
- `scripts/check.sh` passes, and CI passes.

### Owner Steps Outside the Pull Request

- Approve the ADR.
- Change the required checks on `main`: `test (3.12)` and `test (3.13)` go away with Python. The pull request cannot merge before that.
- Make the repo public. See the note below first.
- Before the first tag: a tag ruleset that limits who may create, move or delete `v*`, and immutable releases. A tag runs the workflow of the tagged commit, so the tag rule is the real control.
- On going public: require approval for fork pull request runs, keep the default workflow token read-only, and turn on secret scanning with push protection.
- After the merge, push the first version tag. The first release is the first real proof that the attestation works.

### Before the Repo Goes Public

- Making it public cannot be undone in practice: clones and caches keep what they saw.
- It exposes all history and pushed branches, issues, pull requests, past Actions logs and artifacts, the design documents, and `docs/profiles/` and `docs/state/`, which hold a personal email address. Commit authors show it too.
- Anyone can then write issue and pull request comments that development agents may read.
- A pattern scan of the history found only fake test tokens. It is not a full audit.
- There is no license file. Public without a license means others may read the code but not use it.

## Technical Requirements

- **Targets:** `linux/amd64`, `linux/arm64`, `darwin/amd64`, `darwin/arm64`. `CGO_ENABLED=0`, `-trimpath`, fixed version string. No Windows.
- **Release trigger:** a `vX.Y.Z` tag. The workflow refuses a commit that is not on `main`. The version in the file matches the tag.
- **Templates:** `core_url` and `core_sha256` keep their names and name the linux/amd64 file. The other hashes are in the release.
- **Containers:** the proxy, agent and test containers mount the file read-only and run it. Images no longer need Python for the core. The proxy image needs CA certificates. The job sets the execute bit only after the hash check.
- **Tests:** Go, outside-in. Offline commands run the built file, network commands run the test-only probe. The YouTrack probe becomes its own test-only command. Neither is ever released.
- **Reviewers:** `security-reviewer` keeps the sandbox wrapper that now lives in `parity-reviewer`, which goes.
- **Shipped files:** `scripts/export_shipped.py` goes. The Go tree becomes the only source.
