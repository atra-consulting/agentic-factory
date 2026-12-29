# ADR-0060: Each Project Builds Its Runner Images in Its Own Registry

- **Status:** Proposed
- **Date:** 2026-12-29
- **Design source:** `docs/factory/02b-slice-runtime.md`, sections 12.12 and 13.2
- **First slice:** yes
- **Changes:** ADR-0012: the job token of the agent and test jobs can also read packages.
- **Approved by:** not yet

## Context

The workflow runs three images and pins each by digest: proxy, harness and test. The test image holds a project's toolchain and dependencies, and a project may be private. A private image needs a registry login, and the workflow templates have none. The Claude Code package says "All rights reserved", so a public image that holds it may break its terms.

## Decision

We build all three images in the project's repo and push them to the project's own private registry. The factory publishes no image.

**Recipes**

- The factory repo holds the harness and proxy recipes under `images/`. Its CI builds them on every pull request and pushes nothing.
- The project team writes and owns the test image recipe and its helper files, under `.github/images/`. That is a protected path.
- Other files that the image build runs or trusts, such as the Gradle wrapper jar or `buildSrc/`, go into the project's `protected_paths`.

**The Project's Image Workflow**

- One workflow builds all three. It takes the factory recipes from a pinned commit SHA.
- It starts on a recipe change on the default branch, or by hand. Every job refuses any other ref.
- Build and check jobs have `contents: read` and check out with `persist-credentials: false`. They hold no secrets.
- A separate push job alone has `packages: write`. It checks out nothing and runs no image and no repo code. It pushes the checked image files after it compares their hashes.
- It pushes to `ghcr.io` under the project's account and prints each `name@sha256:...`.
- The ref check does not stop a person with write access who pushes another workflow. So the trust check is where a digest came from (Pins).

**Builds**

- `linux/amd64` only. Every base image is pinned by digest.
- Harness: `node:22-slim`, then `npm ci` from a committed lockfile, which holds a hash for every package and for the Claude Code binary. It starts at Claude Code 2.1.353 and OpenSpec 2.0.0. No pipe-to-shell installer.
- `git` and `ca-certificates` come from Debian's signed packages, without version pins. The pushed digest fixes the result.
- Proxy: `gcr.io/distroless/static-debian12:nonroot`, with nothing added.

**Test Image Contract**

- It holds `git`, the toolchain and every dependency. Tests run with no network.
- It works as any user ID, with `HOME=/tmp` and `PATH=/usr/local/bin:/usr/bin:/bin`. The job drops all other variables, the image's own too.
- Tools are on that `PATH`. Caches are writable by any user ID.
- A tool that needs another variable gets it from a wrapper script in the image. `test_command` calls that script.

**Checks Before a Push**

- Each image starts with the flags of its job.
- The test image passes two checks with the job's flags, no network and a user ID it does not know: `git --version`, and `factory run-tests --trial` on a fresh copy of the project under `/work`.
- The trial alone uses neither `git` nor the folder of a real run.

**How Jobs Get the Images**

- The agent and test jobs add `packages: read`.
- In each, one step logs in to `ghcr.io` with `github.token`, pulls the pinned digests and logs out. It runs before any container. Later `docker run` calls use `--pull never`.
- No other job logs in. No container gets the token or the Docker config.
- An image on another registry must be public.
- This changes the shipped templates, so it needs release `v0.1.2`. The owner pushes the tag.

**Pins**

- A person renders `factory.yml` with the three digests and merges it through a pull request.
- That pull request links the build run. The reviewer confirms that the image workflow ran on the default branch at a reviewed commit, and that the printed digests equal the pinned ones. We require no attestation.
- A new harness or framework version is a factory pull request. Each project then moves its pinned SHA, builds and renders again.

## Consequences

- No private project data and no Claude Code binary becomes public.
- Each project maintains one more workflow. A recipe fix reaches it only when it moves its SHA.
- A project whose tools need variables changes its `test_command` to the wrapper script.
- A project rebuilds its test image when its dependencies change. Until then, tests that need a new one fail.
- `v0.1.1` cannot run these images. Projects render both workflows again with `v0.1.2`.
- The job token of the agent and test jobs can read the packages that the repo can read. The test job still holds no secret.
- Issue #6 spans two repos. Its pinned `factory.yml` lands in the repo of the pilot project, `<project>`.
- Not yet tested: whether a toolchain such as Java with Gradle finds its caches under an unknown user ID. The trial run must show it.
- Not yet tested: whether a large test image fits the artifact limits on its way from the build job to the push job.
- Rejected: public proxy and harness images from the factory repo. It redistributes Claude Code, and Anthropic's pages do not clearly allow that.
- Rejected: public packages for all three, which would work with `v0.1.1`. They show a private project's dependencies, and GitHub does not let a public package become private again.
- Rejected: the factory repo builds test images. A public repo would have to read private project files.

## Open Questions

None.
