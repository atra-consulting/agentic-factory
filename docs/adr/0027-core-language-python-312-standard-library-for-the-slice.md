# ADR-0027: Core Language Is Python 3.12 With the Standard Library for the Slice

- **Status:** Superseded by [ADR-0035](0035-core-language-is-go-full-switch-now.md)
- **Date:** 2026-12-18
- **Design source:** `docs/factory/ext-compiled-core.md`, section 17.1 (Almanach repo)
- **First slice:** yes

## Context

The brief names no language. Three requirements apply. The core runs on a cloud runner, most likely Linux. It runs on macOS and Windows for local use. The cloud version may be compiled to machine code later. The core also keeps few dependencies (R4) and ships as one pinned file that every job checks by hash (12.12).

## Decision

We write the core in Python 3.12 or newer, with the standard library only. We run it as `python3 -I`. The design and the prior art are written for it. A rewrite first would delay the slice.

- **The contract is the stable part.** The CLI and exit codes (11.4), the marker grammar (8.8), the file schemas (8.9) and the config schema (8.6) define the core. A second implementation must pass the same tests. So the language can change later, and no project changes its setup.
- **Go is the candidate for a compiled core.** It needs no runtime on the runner or the laptop. It gives one file per OS to hash. Rust is not chosen: it needs more dependencies for HTTP and JSON, and no need in this design points to it.
- **Alternatives, in brief.** Node.js 22 or 24 needs Node on each machine. Its single-executable feature is "active development". Deno and Bun bundle a runtime with the script *(inference)*. Rust, Bash and Java are not assessed beyond that.
- **The slice stays on Python. The Go prototype comes later** (decided by the design owner, 2026-12-18). It builds the guard's JSON-and-HTTP path in Go for six targets: Linux, macOS and Windows, each on amd64 and arm64. It measures memory and run time, and it must pass the slice's contract tests. If it passes, a compiled core may replace Python after the slice. Otherwise Python stays.
- **Evidence label: "Not in records".** All language facts (support dates, default Python per distribution, Node and Go release rules) come from vendor pages seen by web search on 2026-12-18. Nothing is quote-checked. Do not cite them as facts. Treat each as a lead to verify.
- **Windows is not designed.** A separate UID (8.3) is a Unix idea. Local runs on Windows probably need a dev container *(inference)*. The command name `python3` on Windows is not verified.

## Consequences

- The slice starts at once with prior-art code and patterns.
- Every machine needs Python 3.12 or newer. Stock macOS ships 3.9 (not in records), so local installs need a newer Python.
- Whether Python can be compiled is not researched. A compiled core may mean a rewrite in Go.
- Every test of the contract must run against any later implementation. Builders keep the CLI, exit codes, markers and schemas free of Python-only behavior.
- The design's timing conflict is settled: Python for the slice, the Go prototype after it. Section 17.1 of the design says the same.

## Open Questions

- `OQ 53`: Core language. Go prototype result. Whether Python can be compiled. Who holds the Developer ID certificate and the Windows signing account (with OQ 42). The `python3` command name on Windows. How a local run on Windows gets its boundary (8.3).
- Resolved 2026-12-18: the slice stays on Python, and the Go prototype comes later. Section 17.1 of the design matches.
