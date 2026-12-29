# Extension: Core Language and Compiled Release

Part of the atra Agentic Factory design. Start at the [index](00-index.md).

The core is written in Go and ships as one compiled file per OS and CPU. The design owner decided the full switch on 2026-12-22. It replaces the earlier plan: Python for the slice, a Go prototype after it (2026-12-18). This file holds the language research, the switch and the release plan. Section numbers match the slice files ([02a-slice-lifecycle.md](02a-slice-lifecycle.md) and [02b-slice-runtime.md](02b-slice-runtime.md)).

**Waits on:** nothing. Since the switch to Go on 2026-12-22, this file is part of the slice.

### 17.1 Core Language

The brief names no language. Three requirements apply:

- **Cloud:** it runs on a runner, most likely Linux.
- **Local:** it runs on macOS and Windows as well.
- **Later:** the cloud version may be compiled to machine code.

Two design needs come on top. The core keeps few dependencies (R4). It ships as one pinned file that every job verifies by hash (12.12).

**Not in records.** These facts come from vendor documentation seen by web search on 2026-12-18. Nothing is quote-checked.

| Option | Platforms | Compile later | Notes |
|---|---|---|---|
| Python 3.12+, as the zipapp | Linux, macOS and Windows, with an interpreter on each machine | Not researched | Upstream ended 3.9 in October 2025 and 3.10 in October 2026. 3.11 gets security fixes until October 2027. Stock macOS ships 3.9. Default `python3` is 3.10 on Ubuntu 22.04, 3.12 on Ubuntu 24.04, 3.11 on Debian 12, 3.13 on Debian 13, 3.9 on RHEL 9 and 3.12 on RHEL 10. The Bitbucket default image, version 5, has 3.12. |
| Node.js 22 or 24, as a script | Same, with Node on each machine | Single executable apps are at stability 1.1, "active development" | Node 20 ended in April 2026. Node 22 runs to April 2027, Node 24 to April 2028. Running TypeScript natively is stable but does no type check. The permission model is stable, and its docs call it a seat belt for trusted code, not a security boundary. The Bitbucket default image has Node 22. GitHub keeps the three latest LTS versions on its runners. |
| Go | One build per OS and CPU, cross-compiled from one machine. No runtime needed. | Already machine code. `CGO_ENABLED=0` gives a static binary. | Each major release is supported until two newer ones ship. Signing for macOS and Windows is covered under "Releasing a compiled core" below. |
| Deno, compiled | Not checked | Bundles the runtime with the script *(inference)* | Permission flags are fixed at compile time. Not researched further. |
| Bun, compiled | A `--target` flag picks the OS and CPU | Bundles the runtime with the script *(inference)* | No permission model found. |

Rust, Bash and Java are not assessed.

- **Choice: the core is Go, now.** The design owner decided the full switch on 2026-12-22. No prototype comes first. Go needs no runtime on the runner or the laptop, and gives one file per OS and CPU to hash *(inference)*. Python needs an interpreter everywhere, and stock macOS ships 3.9.
- **Choice: the contract is the stable part.** The CLI and exit codes (11.4), the marker grammar (8.8), the file schemas (8.9) and the config schema (8.6) define the core. A project's setup does not change with the language.
- Windows is not designed. A separate UID (8.3) is a Unix idea, so local runs on Windows probably need a dev container *(inference)*.

**Switching to Go.** The Python core was built first: steps 1 to 10 of the slice, about 30 modules and over 540 tests. Its tests mostly call Python functions in-process, so they cannot judge a Go core.

- **Choice: contract tests first.** Before porting, write black-box tests that run the `factory` command on fixture `in/` files and a fake tracker and host. They compare `out/` files, exit codes (11.4), markers (8.8), file schemas (8.9) and config errors (8.6). They pass on the Python core first. Then they are the bar for Go.
- **Choice: port in job order.** Config and markers, then guard, fetch, agent, check, test, publish and failure, then `init`, `doctor` and the workflow render. Each part passes its contract tests before the next starts.
- **Choice: the Python core stays as the reference** until the Go core passes every contract test. Then it is removed. Nothing ships it. **Done 2026-12-29:** it is removed (ADR-0059). Golden files keep its last answers.
- **Choice: standard library only,** as R4 asks. Go's standard library covers JSON, HTTPS, tar, regexes and starting processes. Two gaps need a decision (OQ 53):
  - **NFKC.** Path checks normalize paths with Unicode NFKC first (8.6 path regexes). Go's standard library has no NFKC. Options: the Go project's own `golang.org/x/text` module, pinned by `go.sum`, or a different rule for non-ASCII paths.
  - **Regex syntax.** Config regexes were Python `re`. Go's `regexp` is RE2: no lookaround, no backreferences. **Choice:** config regexes use the syntax both accept. `config validate` rejects the rest, so a config means the same in both cores.
- **Choice: targets.** The first release builds Linux and macOS, each on `amd64` and `arm64`. The design owner decided this on 2026-12-23. Linux runs the cloud jobs. macOS lets the core run on a developer's machine. It installs by `curl` and needs no notarization (below). The Windows files follow, with their signing.
- **Choice:** measure memory and run time of each job with `/usr/bin/time -l` against the Python core. No limit is set yet. Results: [`docs/notes/go-port-measurements.md`](../notes/go-port-measurements.md).
- `go.mod` names the exact Go version (ADR-0059). Go supports each major release until two newer ones ship.

**First Go trial.** Internal: a throwaway wrapper in Go (outside this repo) started `claude -p "/goal <condition>"` with a tool allowlist, edit auto-accept and a budget cap. Observed on 2026-12-18, one run, one machine:

- One script cross-compiled six files from a macOS arm64 laptop with no extra tools: Linux, macOS and Windows, each on amd64 and arm64. Each is about 2 MB. `file` showed the expected formats, and the Linux files were static.
- The macOS arm64 file ran. The run met a trivial goal and wrote the file correctly. The agent's shell call was blocked, as the allowlist intends.
- Not run: the other five files. The Intel Mac file needs Rosetta, and Linux and Windows need their own machines. Nothing is signed beyond the Go linker's ad-hoc signature.
- This shows that a compiled wrapper can start the agent and pass the result back. It does not test the guard, the HTTP path, memory or run time.

**Go or Rust.** Not in records. Sources are vendor and community pages seen on 2026-12-18.

- **Cross-compiling:** Go needs no extra tools. `GOOS` and `GOARCH` with cgo off build every target from one macOS arm64 machine. Rust needs a helper per target: a linker through `cargo-zigbuild` or a musl toolchain for Linux, `cargo-xwin` with clang for Windows MSVC. Known trouble: bindgen with newer Zig, and framework linking on macOS.
- **Dependencies:** Go's standard library covers JSON, HTTPS and starting processes. Rust's does not cover HTTP and JSON, so it would add crates (general knowledge). That weighs against R4.
- **Runtime:** Rust uses less CPU time and memory in the Benchmarks Game, and its binaries are smaller. One blog test measured idle memory at 2.6 MB for Rust and 10.6 MB for Go, and hello-world binaries at 1.6 MB and 8.0 MB. The evidence is thin. The core waits mostly on tracker APIs, `git` and the agent *(inference)*, so the gap should not matter. The switch measures it.
- **Choice:** Go is the candidate, not Rust. Rust wins only if the core must handle large diffs in memory, a native library or a hard size cap. None appears in this design.

**Releasing a compiled core.** Not in records, same date and sources. Hashes and attestations work for any file. Compiling adds OS signing only.

- **Choice:** CI builds every release file, never a laptop, so provenance names a workflow and not a person.
- **Choice (ADR-0059):** releases are GitHub Releases of the factory's own public repo, built from a `vX.Y.Z` tag on `main`. A release fails if the attestation fails. The workflow templates pin the `linux/amd64` file.
- **Choice:** one sha256 per OS and CPU in the workflow file (12.12). Every job re-verifies it.
- **Choice:** each file gets a GitHub artifact attestation (SLSA build level 2, signed through Sigstore). Check it with `gh attestation verify <file> -R <org>/<repo>`. `cosign sign-blob --bundle` does the same outside GitHub.
- Only the two macOS files can need Apple notarization. Linux and Windows files never involve Apple.
  - Gatekeeper checks files that carry the quarantine attribute, which browser downloads get. Apple's developer forum says `curl` and `scp` do not set it. `git clone` is not confirmed. Apple's forums advise signing and notarizing a command-line binary that people download in a browser. What happens when Terminal runs a quarantined binary is not confirmed.
  - **Choice:** the macOS install path is a `curl` command, not a browser download. A file fetched that way needs no notarization, and the sha256 check still applies. The cloud jobs run on Linux, so Apple plays no part there.
  - A file built on the same Mac runs without a warning. Observed: the `darwin/arm64` file from the Go linker carries an ad-hoc, linker-signed signature, and `codesign -v` passes. Apple silicon needs a signature to run a file. The ad-hoc one names no developer and anyone can re-sign the file. It is no tamper protection.
  - Notarization needs a Developer ID certificate from Apple's paid developer program. `codesign` on a Mac or `rcodesign` on Linux signs. Notarizing uses Apple's Transporter tool. The fee is not researched.
- Windows needs Authenticode. Microsoft's Artifact Signing is generally available since January 2026 and has a GitHub Actions integration. It excludes free and trial Azure subscriptions. Price, certificate lifetime and key storage rules are unconfirmed. SmartScreen reputation and `osslsigncode` are not researched.
- Linux has no OS-level signing in these sources. The hash and the attestation carry the trust.
- Go builds with `-trimpath` are not guaranteed identical. **Choice:** the release job builds twice from different folders and compares the files.
- Signing detects tampering and does not prevent it. Whoever can change the workflow file can change the pinned hash, so CODEOWNERS on workflow files is the real control (12.11). A local admin can still patch a local copy.
