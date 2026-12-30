# ADR-0060: The Factory Pins the Proxy Image and Projects Build the Other Two

- **Status:** Proposed
- **Date:** 2026-12-29
- **Design source:** `docs/factory/02b-slice-runtime.md`, sections 12.5, 12.12 and 13.2
- **First slice:** yes
- **Changes:** ADR-0012: the job token of the agent and test jobs can also read packages. ADR-0054: `doctor` also compares the image workflow.
- **Approved by:** Karsten Silz, 2026-12-29 (also the `main` commit and public repo rules, added after review)

## Context

The workflow runs three images and pins each by digest: proxy, harness and test. The proxy container holds the real model token and reaches the internet. An image can carry a health check that runs inside the container and reads its variables (tested with Docker 29.10.1). The test image holds a project's toolchain and dependencies, and a project may be private. A private image needs a registry login, and the workflow templates have none. The Claude Code package says "All rights reserved", so a public image that holds it may break its terms.

## Decision

We pin the proxy image in the shipped workflow template. Each project builds the harness and test images and pushes them to its own private registry. The factory publishes no image.

**Proxy Image**

- The template names `gcr.io/distroless/static-debian12:nonroot` by digest. A project cannot choose it, and `proxy_image` is no longer a value to render.
- Nobody builds or publishes it. A new digest is a factory release.

**Health Checks**

- Every `docker run` in the templates passes `--no-healthcheck`.

**Recipes**

- The factory repo holds the harness recipe under `images/`. Its CI builds it on every pull request and pushes nothing.
- The project team writes and owns one thing: the test image recipe, `.github/images/test/Dockerfile`, with its helper files next to it. That is a protected path.
- Other files that the image build runs or trusts, such as the Gradle wrapper jar or `buildSrc/`, go into the project's `protected_paths`.

**The Image Workflow**

- The factory ships it as a third workflow template, `factory-images.yml`. A project renders it and does not edit it.
- Its values are the default branch, the core's URL and sha256, and a commit SHA of the factory repo. It takes the harness recipe from that commit, and only if the commit is on the factory's `main`.
- `doctor` fails the file if the commit has it and it differs from the template.
- It builds both images. It starts when the test recipe or the workflow itself changes on the default branch, or by hand. Every job refuses any other ref.
- Build and check jobs have `contents: read` and check out with `persist-credentials: false`. They hold no secrets.
- A separate push job alone has `packages: write`. It checks out nothing and runs no image and no repo code. It pushes the checked image files after it compares their hashes.
- It pushes to `ghcr.io` under the project's account and prints each `name@sha256:...`.
- The build and push jobs refuse a public repo. A package pushed from one can come out public, and every signed-in user can download its build artifacts. Neither can be undone.
- The ref check does not stop a person with write access who pushes another workflow. So the trust check is where a digest came from (Pins).

**Builds**

- `linux/amd64` only. Every base image is pinned by digest.
- Harness: `node:22-slim`, then `npm ci` from a committed lockfile, which holds a hash for every package and for the Claude Code binary. It starts at Claude Code 2.1.353 and OpenSpec 2.0.0. No pipe-to-shell installer.
- `git` and `ca-certificates` come from Debian's signed packages, without version pins. The pushed digest fixes the result.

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
- A harness or test image on another registry must be public.
- This changes the shipped templates, so it needs release `v0.1.2`. The owner pushes the tag.

**Pins**

- A person renders `factory.yml` with the two digests and merges it through a pull request.
- That pull request links the build run. The reviewer confirms that the image workflow ran on the default branch at a reviewed commit, and that the printed digests equal the pinned ones. We require no attestation.
- A new harness or framework version is a factory pull request. Each project then renders the image workflow with the new commit, builds, and renders `factory.yml` with the new digests.

## Consequences

- No project can put its own code next to the real model token through the image value.
- No private project data and no Claude Code binary becomes public.
- A project that cannot reach `gcr.io` cannot run the factory.
- The factory cannot vouch for a project's harness or test image. A bad harness image can read the code and write a bad patch. A bad test image can fake passing tests. Neither gets a real secret or the internet.
- A project writes only the test recipe. A recipe or workflow fix reaches it only when it renders again.
- A project cannot add its own steps to the image workflow. They belong in the test recipe or in its own workflow files.
- A project whose tools need variables changes its `test_command` to the wrapper script.
- A project rebuilds its test image when its dependencies change. Until then, tests that need a new one fail.
- `v0.1.1` cannot run these images. Projects render both workflows again with `v0.1.2`.
- The job token of the agent and test jobs can read the packages that the repo can read. The test job still holds no secret.
- Issue #6 asks to build all three images. The proxy image is pinned, not built.
- Issue #6 spans two repos. Its pinned `factory.yml` lands in the repo of the pilot project, `<project>`.
- Not yet tested: whether a toolchain such as Java with Gradle finds its caches under an unknown user ID. The trial run must show it.
- Not yet tested: whether a large test image fits the artifact limits on its way from the build job to the push job.
- Rejected: the project picks the proxy image. Its health check or certificates would sit next to the real token.
- Rejected: a public harness image from the factory repo. It redistributes Claude Code, and Anthropic's pages do not clearly allow that.
- Rejected: public packages for the harness and test images, which need no login. A test image shows a private project's dependencies, and GitHub does not let a public package become private again.
- Rejected: the factory repo builds test images. A public repo would have to read private project files.

## Open Questions

None.
