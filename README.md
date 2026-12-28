# ksilz-atra-agent-factory

A project-neutral agent factory. It takes a ticket, interviews people, writes intent, spec and plan with a spec-driven development (SDD) framework, builds the code with a coding agent, and opens a pull request. People approve at five gates. The factory never merges.

**Status:** build steps 1 to 10 of 10 are done: config schema, markers, file schemas, CLI skeleton and exit codes; the HTTPS client and the GitHub adapters (hand-written fixtures); the guard as a pure function; `factory fetch`; the Claude Code adapter and `factory agent` (spec, plan and build); `factory check`; the Git mirror, the snapshot builder, `factory guard` and `factory publish` (spec, plan and build); `factory run-tests` and the failure job (`factory publish --failure`); the model proxy (`factory proxy`), the workflow templates and their lint; `factory init` and `factory doctor`. The intent copy and the Gate 2 model check (7.7) complete the first slice. A YouTrack tracker adapter (tickets in YouTrack, code on GitHub, runs started by hand) is built ahead of the design's order. Setup: `docs/setup/github.md`, `docs/setup/youtrack.md`. Spikes: S1 and S4 done, S2 partly done (needs an API key), S3 blocked (needs test accounts). See `docs/spikes/README.md`.

## Where the Design Lives

The full design is in [`docs/factory/00-index.md`](docs/factory/00-index.md). It was copied from the Almanach repo on 2026-12-23 (commit e687328), and this copy is now the source. This repo holds the decisions as architectural decision records (ADRs) and the code.

- `docs/adr/`: one file per decision. Start at `docs/adr/README.md`.
- `docs/spikes/`: experiments that answer open questions before build step 5.
- `docs/notes/step-<n>-choices.md`: what each step decided where the design is silent. Review them.
- `docs/notes/go-port-choices.md`: the same for the Go port.

## First Slice

GitHub Issues, GitHub, Claude Code and OpenSpec. Cloud only. See design section 4.4 for the cut and the build order.

## Layout

| Path | What |
|---|---|
| `factory/cli.py` | Commands and exit codes (11.4). `config show`, `config validate`, `fetch`, `agent` and `check` work. Other commands name their build step. |
| `factory/config.py` | Config schema, validation and effective values (8.6, 13.8, 13.9). |
| `factory/regexsubset.py` | The config regex syntax that Python and Go read the same way. `config validate` rejects the rest. |
| `factory/shipped.py` | Shipped lists: protected paths, forbidden flags and env, caps, states, the OpenSpec block. |
| `factory/markers.py` | Marker grammar, run keys, ticket and file hashes (8.8). |
| `factory/runfiles.py` | Schemas for the `in/` and `out/` files and the Q&A summary (8.9). |
| `factory/guard.py` | The guard: `decide(snapshot) -> decision`, the transition table (7.5, 7.6, 7.7). Pure, no I/O. |
| `factory/roles.py` | Who holds which role. Shared by the guard and fetch. |
| `factory/fetch.py` | `factory fetch`: ticket and authorized comments into `in/` (6.1). |
| `factory/prompt.py` | Ticket data block, prompt rendering, result schema (10.3, 12.2). |
| `factory/harness/claude_code.py` | Claude Code adapter: tool mapping, command, env, output (9.1). |
| `factory/export.py` | Safe unpacking of `in/base.tar`; Git with no user or repo config. |
| `factory/patch.py` | Strict parser for the agent's patch. |
| `factory/check.py` | `factory check`: the deterministic checks of 12.8; writes `out/verdict.json`. |
| `factory/gitrepo.py` | Bare Git mirror over HTTPS: fetch, commit info, files hash, commit a patch, push with a lease (`factory/*` only). |
| `factory/snapshot.py` | Builds the guard's snapshot from tracker, host and mirror; resolves groups and CODEOWNERS. |
| `factory/effects.py` | Tracker effects: marker comments and state moves. |
| `factory/guard_cmd.py` | `factory guard`: snapshot, decide, act; writes `in/guard.json`, `in/authors.json`, `in/base.tar`. |
| `factory/publish.py` | `factory publish`: reverify, check again, push, PR, result marker, state move. |
| `factory/run_tests.py` | `factory run-tests`: `test_command` on base plus patch, two tries, no secrets. |
| `factory/failure.py` | `factory publish --failure`: one `stop` marker per the exit table of 11.4. |
| `factory/proxy.py` | `factory proxy`: the agent job's model proxy; allowlisted `/v1/messages` only. |
| `factory/workflow.py` | Workflow templates (`factory/templates/github/`), rendering and the text lint. |
| `factory/intake.py` | Finds the ticket's Intent section and checks it for the word-for-word copy (7.7, 7.8). |
| `factory/trackers.py` | Picks the tracker adapter; checks ticket keys per tracker. |
| `factory/adapters/youtrack_tracker.py` | YouTrack tracker: the factory field, its history, comments (OQ 55). |
| `factory/repoblob.py` | Reads committed files as Git blobs, isolated from the repo's config and hooks. |
| `factory/assess.py` | The project assessment (13.6): blockers, gaps, info. |
| `factory/init_cmd.py` | `factory init`: scan, questions, draft, `--apply <hash>`. |
| `factory/doctor.py` | `factory doctor`: the read-only setup check (13.3). |
| `factory/agent.py` | `factory agent`: export, baseline, harness calls, `out/patch` and `out/result.json` (6.7). |
| `factory/envcheck.py` | Environment allowlist per job and child-process environment (11.4). |
| `factory/dod.py` | Definition-of-done file parser (7.9). Provisional grammar (OQ 60). |
| `factory/http.py` | JSON over HTTPS: no proxies, https only, retries, size caps, pagination, token redaction. Failures exit 5. |
| `factory/adapters/types.py` | Typed adapter results: issues, comments, label events, permissions, branches, PRs, reviews, statuses. |
| `factory/adapters/github_tracker.py` | GitHub Issues tracker adapter (6.2): issue, comments, label events, team and repo permission, labels, comments. |
| `factory/adapters/github_host.py` | GitHub host adapter (6.3): branch heads, base tarball, PRs, reviews, commit status. |
| `factory/defaults/dod/` | Shipped definition-of-done files. `init` will copy them. |
| `scripts/check.sh` | Runs every check, locally and in CI. |
| `scripts/build_pyz.py` | Builds `dist/factory.pyz`, byte for byte reproducible. |
| `tests/` | Unit tests. No network. |
| `tests/blackbox/` | Outside-in tests: run the program against a local fake GitHub. They judge Python and Go (ADR-0035). |
| `cmd/factory/`, `go.mod` | The Go core. So far `--version`, `config show`, `config validate`, `guard`, `fetch`, `agent`, `proxy`, `check`, `run-tests`, `publish`, `init` and `doctor`. |
| `internal/` | Go packages: command line, config, markers, run files, DoD files, regex rules, strict JSON, the HTTPS client, the adapters, the guard, fetch, the agent step, the model proxy, snapshot, Git, tracker effects, the environment allowlist, the repo reader, the assessment, `init`, `doctor`, the workflow templates and lint, and the generated copies of the shipped lists, templates and definition-of-done files. |
| `cmd/factory-probe/` | Test only. Shows what no command shows yet, so outside-in tests can compare it. Not released. |
| `scripts/export_shipped.py` | Writes `internal/shipped/shipped.json` from `factory/shipped.py`, and `internal/shipped/files/` from `factory/templates/github/` and `factory/defaults/dod/`. Run it after a change there. |
| `tests/fixtures/github/` | Hand-written GitHub responses. Spike S3 replaces them with recorded ones. |
| `AGENTS.md`, `CLAUDE.md` | Context and rules for coding agents. `CLAUDE.md` imports `AGENTS.md` and lists the reviewers. |
| `.claude/agents/` | Reviewers with no edit tool: Python and Go parity, security. `Bash` can still write; read-only is an instruction. |

## Commands

- All checks: `scripts/check.sh` (`python` or `go` runs one half). Needs Python 3.12 or later and Go 1.27. CI runs the same script.
- Build the Go program: `go build -o bin/factory ./cmd/factory`
- Build: `python3 -I scripts/build_pyz.py` prints the sha256 and the path.
- Run: `python3 -I dist/factory.pyz --repo <project> config validate`
- Show config with defaults and sources: `python3 -I dist/factory.pyz --repo <project> config show --effective`

## Exit Codes

0 ok. 1 crash, usage error or not built yet. 2 refused. 3 check failed. 4 config invalid. 5 transport error. 6 tests failed twice. 7 `init` not complete. 10 ignored.

## Rules

- The core is moving to Go, standard library only (ADR-0035), plus `golang.org/x/text` for NFKC and case folding. The Python 3.12 core stays as the reference until Go passes the contract tests. Each part gets its outside-in tests before it is ported.
- Run Python as `python3 -I`.
- Docs use US English, short sentences, active voice, and Title Case headings.
- A decision change is a new ADR that supersedes the old one. Old ADRs stay.
