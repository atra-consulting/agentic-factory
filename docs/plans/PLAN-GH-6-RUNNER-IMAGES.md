# Implementation Plan: GH-6-RUNNER-IMAGES

## Business Summary

The factory's container jobs get fixed, checked images. The most sensitive one no longer depends on what a project chooses. A project gets a ready workflow that builds its other two images.

## Technical Summary

Builds ADR-0060. `factory.yml` pins the proxy image, turns health checks off and pulls private images with the job token. A new template, `factory-images.yml`, builds and pushes the harness and test images in the project's repo. The harness recipe moves to `images/harness/` with a lockfile. Main risk: neither workflow can run before a real project uses it, so we try the image workflow from `main` before the `v0.1.2` tag.

## Test Command

`scripts/check.sh`

## Scope

This PR is the factory side. It is **part of** #6 and does not close it. #6 closes when a project's `factory.yml` pins all images (Phase 2).

## Tasks

### 1. Job Workflow (`internal/shipped/files/workflows/factory.yml`)
**Agent:** direct
**Model:** n/a

- [ ] Replace `{{proxy_image}}` with `gcr.io/distroless/static-debian12:nonroot@sha256:<digest>`. Resolve the digest from the registry.
- [ ] Add `--no-healthcheck` and `--pull never` to all three `docker run` calls.
- [ ] `agent` and `test` jobs: `permissions: { contents: read, packages: read }`.
- [ ] In both, one "Pull the images" step before any container: `github.token` through `env:`, `docker login ghcr.io`, `docker pull` each image, `docker logout` in an `EXIT` trap.

### 2. Image Workflow (new `factory-images.yml`)
**Agent:** direct
**Model:** n/a

- [ ] Triggers: push to `{{default_branch}}` on `.github/images/**` and the workflow itself, plus `workflow_dispatch`. `permissions: {}` at the top.
- [ ] Every job: `if:` refuses any other ref.
- [ ] `build` (`contents: read`): check out the project. Build the test image with `docker build -f .github/images/test/Dockerfile .` (context: repo root). Then check out the factory at `{{factory_commit}}` and build the harness. `persist-credentials: false` on both. `docker save`, upload. The file hashes are **job outputs**, not files.
- [ ] `check` (`needs: build`, `contents: read`): check out the project (`persist-credentials: false`). Download the core and check its sha256. Verify the image hashes, load.
  - Harness: `claude --version`, `openspec --version` with the job flags.
  - Test: copy the project to the `/work` folder, make the copy writable for any user (`chmod -R a+rwX`), then `git --version` and `factory run-tests --trial` with an unknown user ID and no network.
- [ ] `push` (`needs: [build, check]`, `packages: write`): no checkout, no `docker run`. Verify hashes, load, push to `ghcr.io/<owner>/<repo>-factory-{harness,test}` in lower case. Print `name@sha256:...` to the run summary.
- [ ] Every `docker run` in this file also has `--no-healthcheck`.

### 3. Renderer and `doctor`
**Agent:** direct
**Model:** n/a

- [ ] `internal/workflow/workflow.go`: drop `proxy_image`. Add `factory_commit` (40 hex digits).
- [ ] `internal/doctor/doctor.go`: compare and lint `factory-images.yml` when the commit has it, for every tracker.

### 4. Harness Recipe and CI
**Agent:** direct
**Model:** n/a

- [ ] `images/harness/Dockerfile`: `node:22-slim` by digest, `git`, `ca-certificates`, `npm ci`, links for `claude` and `openspec` in `/usr/local/bin`.
- [ ] `package.json` with exact versions (Claude Code 2.1.353, OpenSpec 2.0.0) and `package-lock.json`.
- [ ] The Dockerfile ends with `RUN claude --version && openspec --version && git --version`.
- [ ] `.github/workflows/test.yml`: build the harness in the required `go` job. Push nothing.
- [ ] Delete `docs/setup/harness.Dockerfile`.

### 5. Docs
**Agent:** direct
**Model:** n/a

- [ ] `docs/setup/github.md`: three workflows, pin `v0.1.2`, render values, images, test image contract (build context is the repo root), package permissions. `factory_commit` comes from the "Pin a Release" block, which checks that the commit is on `main`.
- [ ] `README.md`: "Runner Images" says what exists now. Add `images/` to the layout.

### 6. Test Implementation
**Agent:** direct
**Model:** n/a

- [ ] Write the tests below first where they can fail first.
- [ ] Update `workflow_test.go`, `doctor_test.go`, `shipped_test.go` (new template digests), and the blackbox workflow and doctor tests.

### 7. Verification
**Agent:** direct
**Model:** n/a

- [ ] `scripts/check.sh` and `scripts/build.sh dev dist/local`.
- [ ] Local Docker: build the harness and run its checks with the job flags.
- [ ] Local Docker: start the proxy image with a Linux core, the template flags and a fake token. It must listen.
- [ ] `bash -n` on every `run:` script of both templates.

### 8. Review
**Agent:** security-reviewer
**Model:** opus — new token use and a workflow with `packages: write`

- [ ] Review the diff. Fix findings.

## Phase 2: First Project (After the Merge, With You)

Not part of this PR. It needs your decisions and a second repo.

1. You name the project. It needs `factory init` done and a `test_command`.
2. Write its test recipe. Prove that the tools find their caches under an unknown user ID.
3. Render `factory-images.yml` from `main` (core `v0.1.1` is enough for the trial). Merge it in the project. Run it.
4. Fix what fails in the factory. Then you tag `v0.1.2`.
5. Render `factory-images.yml` again with the `v0.1.2` core and commit. Run it.
6. Render both job workflows with `v0.1.2`, with the two digests from step 5. Merge. Close #6.
7. Add the example test recipe to the docs, now proven.

## Tests

### Unit Tests
- [ ] Both job templates and the image template render and pass the lint with no failure.
- [ ] A short or upper-case `factory_commit` is refused.
- [ ] Each `docker run` in every template has `--no-healthcheck`. Each one in `factory.yml` also has `--pull never`.
- [ ] Only `agent` and `test` have `packages: read`. Login comes before the first container.
- [ ] The proxy image is a literal with a digest.
- [ ] In the image template only `push` has `packages: write`, and it has no checkout and no `docker run`. `push` needs `build` and `check`, and takes the hashes from `build` outputs. Every job has the ref guard.
- [ ] No template has a secret in the image workflow or an expression inside `run:`.

### Integration Tests
- [ ] `doctor`: no image workflow gives no row. An equal one passes. A changed one fails with the line number. Same with a YouTrack tracker.
- [ ] Repo test: the harness base is pinned by digest, versions are exact, every lockfile package has a hash.

### Edge Cases
- [ ] A repo name with upper-case letters gives a lower-case package name.
- [ ] A failed pull still logs out.

## Not Tested Before Phase 2

- The two workflows on real GitHub runners.
- Package permissions on `ghcr.io`.
- The size of a test image in the artifact step.
