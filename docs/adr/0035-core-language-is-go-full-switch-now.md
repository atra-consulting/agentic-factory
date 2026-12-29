# ADR-0035: Core Language Is Go, Full Switch Now

- **Status:** Proposed
- **Date:** 2026-12-22
- **Design source:** `docs/factory/ext-compiled-core.md`, section 17.1
- **First slice:** yes
- **Changed by:** ADR-0037: one dependency; ADR-0038: regex syntax; ADR-0059: pinned hash and tests
- **Supersedes:** [ADR-0027](0027-core-language-python-312-standard-library-for-the-slice.md)

## Context

ADR-0027 kept the slice on Python 3.12 and put a Go prototype after it. The Python core now covers steps 1 to 10 of the slice. The design owner decided on 2026-12-22 to switch to Go now, with no prototype first. Go needs no runtime on the runner or the laptop, and gives one file per OS and CPU to hash. Python needs an interpreter everywhere, and stock macOS ships 3.9 (not in records).

## Decision

We write the core in Go 1.27, with the standard library only.

- **The contract is the stable part.** The CLI and exit codes (11.4), the marker grammar (8.8), the file schemas (8.9) and the config schema (8.6) define the core. No project changes its setup because of the switch.
- **Contract tests come first, part by part.** Most Python tests call functions in-process, so they cannot judge a Go core. Before we port a part, we write its black-box tests. They run the `factory` command on fixture `in/` files and a fake tracker and host. They compare `out/` files, exit codes, markers, file schemas and config errors. They pass on the Python core first, then they are the bar for Go. We do not write all of them before the port starts.
- **We port in job order.** Config and markers, then guard, fetch, agent, check, test, publish and failure, then `init`, `doctor` and the workflow render. Each part passes its contract tests before the next starts.
- **The Python core stays as the reference** until the Go core passes every contract test. Then we remove it. Nothing ships it.
- **Config regexes use the syntax both cores accept.** Go's `regexp` is RE2: no lookaround, no backreferences. `config validate` rejects the rest.
- **Targets.** The first release builds Linux and macOS, each on `amd64` and `arm64` (decided by the design owner, 2026-12-23). Linux runs the cloud jobs. macOS lets the core run on a developer's machine. The Windows files follow.
- **Release.** CI builds every file, never a laptop. The workflow file pins one sha256 per file, and every job re-verifies it. Each file gets a GitHub artifact attestation. macOS installs use `curl`, so they need no notarization. The release job builds twice from different folders and compares the files.
- **Rust is not chosen.** It needs crates for HTTP and JSON and extra tools to cross-compile. Its speed edge does not matter: the core mostly waits on APIs, `git` and the agent *(inference)*.
- **Evidence label: "Not in records".** All language facts come from vendor pages seen by web search on 2026-12-18. Nothing is quote-checked.

## Consequences

- Runners and laptops need no Python for the core. The runner image still needs Node, Python or `uv` for some harnesses and frameworks.
- The port is a rewrite of about 30 modules. New slice features wait, or get built twice.
- The workflow template, its lint, `doctor` and the setup docs change from `python3 -I factory.pyz` to the compiled file.
- Go's standard library has no Unicode NFKC, which the path checks use. That needs a decision before `check` is ported.
- ADR-0027 is superseded. Its contract rule carries over unchanged.

## Open Questions

- `OQ 53`: NFKC without leaving the standard library (`golang.org/x/text` or another rule for non-ASCII paths); limits for memory and run time, if any; Apple and Windows signing (with OQ 42); how a local run on Windows gets its boundary (8.3).
- `OQ 42`: release hosting and signing for the compiled files, and where the core source lives.
