# agentic-factory

A project-neutral agent factory. It takes a ticket, interviews people, writes intent, spec and plan with a spec-driven development (SDD) framework, builds the code with a coding agent, and opens a pull request. People approve at five gates. The factory never merges.

**Status:** build steps 1 to 10 of 10 are done: config schema, markers, file schemas, CLI skeleton and exit codes; the HTTPS client and the GitHub adapters (hand-written fixtures); the guard as a pure function; `factory fetch`; the Claude Code adapter and `factory agent` (spec, plan and build); `factory check`; the Git mirror, the snapshot builder, `factory guard` and `factory publish` (spec, plan and build); `factory run-tests` and the failure job (`factory publish --failure`); the model proxy (`factory proxy`), the workflow templates and their lint; `factory init` and `factory doctor`. The intent copy and the Gate 2 model check (7.7) complete the first slice. A YouTrack tracker adapter (tickets in YouTrack, code on GitHub, runs started by hand) is built ahead of the design's order. Setup: `docs/setup/github.md`, `docs/setup/youtrack.md`. The core is one Go program (ADR-0059). The first release is `v0.1.0`. Spikes: S1 and S4 done, S2 partly done (needs an API key), S3 blocked (needs test accounts). See `docs/spikes/README.md`.

## Where the Design Lives

The full design is in [`docs/factory/00-index.md`](docs/factory/00-index.md). It was copied from the Almanach repo on 2026-12-23 (commit e687328), and this copy is now the source. This repo holds the decisions as architectural decision records (ADRs) and the code.

- `docs/adr/`: one file per decision. Start at `docs/adr/README.md`.
- `docs/spikes/`: experiments that answer open questions before build step 5.
- `docs/notes/step-<n>-choices.md`: what each step decided where the design is silent. Review them.
- `docs/notes/go-port-choices.md`: the same for the Go port.

## First Slice

GitHub Issues, GitHub, Claude Code and OpenSpec. Cloud only. See design section 4.4 for the cut and the build order.

## Runner Images

### Binary or Image?

The factory uses both. They are different things.

| | Factory binary | Runner image |
|---|---|---|
| What it is | one executable file, the factory itself | a Docker image: a frozen file system with the programs a container needs |
| How many | one program, built for Linux and macOS | three: proxy, harness, test |
| Who builds it | this repo, for each release | see below |
| Where it lives | GitHub Releases of this repo, public | a container registry |
| How it is pinned | URL and sha256 | `name@sha256:<digest>` |

The factory uses containers where it runs something it does not trust. There are three images, because the three containers do different work and get different rights.

| Image | Think of it as | What is inside | Which job | Network | Secret |
|---|---|---|---|---|---|
| Proxy | the gatekeeper of the model key | CA certificates, no tools | agent | internet | the real model key |
| Harness | the AI's workbench | Claude Code, OpenSpec, Git | agent | the proxy only | a placeholder key |
| Test | your project's build machine | your toolchain and dependencies, Git | test | none | none |

The factory program is in none of them. Each job downloads it, checks its hash and mounts it into the container.

### What Happens in One Run

The **agent** job starts two containers side by side:

```
harness: Claude Code  -->  proxy: factory proxy  -->  model API
placeholder key            adds the real key
```

Claude Code reads the ticket, which anyone may have written. A hidden instruction there could trick it. So it never gets the real key, and it can talk only to the proxy. It returns a patch.

The **test** job runs only in the build and test phases. It starts one test container, applies the patch and runs your test command. That code is new and written by the AI, so the container gets no network and no key.

The other jobs (guard, fetch, check, publish, failure) use no image.

### Who Provides Which Image

[ADR-0060](docs/adr/0060-the-factory-pins-the-proxy-image.md) sets this. It needs release `v0.1.2` and a private project repo. A pilot project has built both images with it. No full factory run has used them yet.

| Image | The factory | Your project |
|---|---|---|
| Proxy | fixes it in the workflow (a standard minimal image) | does nothing |
| Harness | ships the recipe and the image workflow | runs the workflow |
| Test | ships the image workflow and sets the rules the image must meet | writes the recipe and runs the workflow |

The image workflow is a template that the factory ships, like `factory.yml`. You render it and do not edit it. It builds both images.

You build an image once, not for every ticket. Build again when its recipe or your dependencies change.

### How You Get Them

**The binary, today:**

- **In CI:** you do nothing per run. Each job downloads the file that `factory.yml` names and checks its sha256. You set the URL and hash once, after you check the release (`docs/setup/github.md`, "Pin a Release").
- **On your machine,** for `factory init` and `factory doctor`: download the file for your system from the [releases](https://github.com/atra-consulting/agentic-factory/releases). Only the Linux `amd64` file is tested. The others are built and started.

**The images:**

| Image | Where it comes from | How a run gets it | What you do |
|---|---|---|---|
| Proxy | Google's public registry, `gcr.io` | Docker pulls it | nothing |
| Harness | your project's private registry on `ghcr.io` | the job logs in with its own GitHub token and pulls it | run the image workflow, then put the digest into `factory.yml` |
| Test | the same | the same | the same, plus write the recipe |

You never install an image on your machine to use the factory. The GitHub runner pulls and starts them.

## Layout

| Path | What |
|---|---|
| `cmd/factory/`, `go.mod` | The program. |
| `internal/cli/` | Commands and exit codes (11.4). |
| `internal/config/`, `internal/pattern/` | Config schema, validation and effective values (8.6, 13.8, 13.9); the config regex syntax (ADR-0038). |
| `internal/shipped/` | The shipped lists, workflow templates and definition-of-done files. |
| `internal/markers/`, `internal/runfiles/` | Marker grammar, run keys and hashes (8.8); schemas for `in/` and `out/` and the Q&A summary (8.9). |
| `internal/guard/`, `internal/snapshot/` | The guard as a pure function (7.5, 7.6, 7.7), and its snapshot from tracker, host and mirror. |
| `internal/roles/`, `internal/approvers/` | Who holds which role. |
| `internal/effects/` | Marker comments and state moves. |
| `internal/fetch/` | `factory fetch`: ticket and authorized comments into `in/` (6.1). |
| `internal/agent/`, `internal/claudecode/`, `internal/prompt/` | `factory agent`: prompts, the Claude Code adapter (9.1), `out/` (6.7). |
| `internal/proxy/` | `factory proxy`: the agent job's model proxy. |
| `internal/export/`, `internal/patch/` | Safe unpacking, Git with no user or repo config, a strict patch parser. |
| `internal/check/`, `internal/intake/` | `factory check` (12.8) and the intent copy (7.7). |
| `internal/runtests/` | `factory run-tests`: two tries, no secrets. |
| `internal/publish/`, `internal/failure/` | `factory publish` and `publish --failure`. |
| `internal/gitrepo/`, `internal/repoblob/` | The Git mirror and committed files, isolated from config and hooks. |
| `internal/httpclient/` | JSON over HTTPS: no proxies, retries, size caps, token redaction. |
| `internal/adapters/`, `internal/trackers/` | GitHub and YouTrack. |
| `internal/envcheck/`, `internal/envrules/` | Environment allowlists (11.4). |
| `internal/initcmd/`, `internal/assess/`, `internal/doctor/`, `internal/dod/` | `factory init`, the assessment (13.6), `factory doctor` (13.3), definition-of-done files (7.9). |
| `internal/workflow/` | Rendering and the text lint of the templates. |
| `images/harness/` | The harness image recipe, with its lockfile. Each project builds it (ADR-0060). |
| `internal/pycompat/`, `internal/strictjson/`, `internal/exits/`, `internal/repotest/` | Shared helpers. |
| `cmd/factory-probe/`, `cmd/probe-youtrack/` | Test tools. Never released. |
| `scripts/check.sh` | Runs every check, locally and in CI. |
| `scripts/build.sh`, `scripts/reproduce.sh` | Build the release files; build them twice and compare. |
| `.github/workflows/` | CI and the release. |
| `tests/blackbox/` | Outside-in tests of the built program against local fakes. Golden files hold the Python core's last answers. |
| `tests/repo/` | Tests of the workflows, the check script and the build. |
| `tests/fixtures/` | Hand-written inputs and GitHub responses. Spike S3 replaces the responses with recorded ones. |
| `AGENTS.md`, `CLAUDE.md` | Context and rules for coding agents. `CLAUDE.md` imports `AGENTS.md` and lists the reviewer. |
| `.claude/agents/` | A security reviewer with no edit tool. `Bash` can still write; read-only is an instruction. |

## Commands

- All checks: `scripts/check.sh`. Needs `git` and the Go version that `go.mod` names. CI runs the same script.
- Build the program: `go build -o bin/factory ./cmd/factory`
- Build the release files: `scripts/build.sh dev dist/local`
- Run: `bin/factory --repo <project> config validate`
- Show config with defaults and sources: `bin/factory --repo <project> config show --effective`

## Exit Codes

0 ok. 1 crash, usage error or not built yet. 2 refused. 3 check failed. 4 config invalid. 5 transport error. 6 tests failed twice. 7 `init` not complete. 10 ignored.

## Rules

- The core is Go, standard library only (ADR-0035), plus `golang.org/x/text` for NFKC and case folding (ADR-0037).
- Docs use US English, short sentences, active voice, and Title Case headings.
- A decision change is a new ADR that supersedes the old one. Old ADRs stay.
