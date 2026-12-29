# ADR-0028: Releases Come From CI With Checksums and Notarization Rules

- **Status:** Proposed
- **Date:** 2026-12-18
- **Design source:** `docs/factory/02b-slice-runtime.md`, section 12.12, and `docs/factory/ext-compiled-core.md`, section 17.1
- **Changed by:** ADR-0059: hosting, attestation gate and release jobs
- **First slice:** yes for the Python file with its hash. Later for compiled files, attestations and signing.

## Context

Every job runs the core. If someone swaps the file, the factory runs attacker code. Releases must show who built them and be easy to verify. A compiled core adds OS signing questions, mostly for macOS. All facts about signing are "Not in records": web search on 2026-12-18, not quote-checked.

## Decision

We build every release file in CI, never on a laptop. Provenance then names a workflow and not a person.

- **Slice:** the core ships as a zipapp, `factory.pyz`, run as `python3 -I factory.pyz <cmd>`. The download step holds its version and sha256 as literals, never as a pipeline variable. Every job checks the sha256 before it runs the file (12.12).
- **Compiled core (later):** one file per OS and CPU, one sha256 each, in the workflow file. Each file gets a GitHub artifact attestation (SLSA build level 2, signed through Sigstore). Check it with `gh attestation verify <file> -R <org>/<repo>`. `cosign sign-blob --bundle` does the same outside GitHub.
- **Apple notarization only for macOS files.** Linux and Windows files never involve Apple. Cloud jobs run on Linux.
- **macOS installs use `curl`, not a browser download.** Apple's developer forum says `curl` does not set the quarantine attribute, so no notarization is needed there. The sha256 check still applies. What Terminal does with a quarantined binary is not confirmed.
- **Reproducible check:** Go builds with `-trimpath` are not guaranteed identical. The release job builds twice from different folders and compares the files.
- **Windows:** needs Authenticode. Microsoft's Artifact Signing is generally available since January 2026. Price and key rules are unconfirmed.
- **Linux:** no OS-level signing. The hash and the attestation carry the trust.

**What comes from the one-off Go trial** (internal, 2026-12-18, one run, one machine, a throwaway wrapper outside this repo):

- One script cross-compiled six files from a macOS arm64 laptop with no extra tools. Each is about 2 MB. The Linux files were static.
- The macOS arm64 file carries an ad-hoc, linker-signed signature. `codesign -v` passes. It runs without a warning on the same Mac. It names no developer and gives no tamper protection.
- Not run: the other five files. Nothing is signed beyond that.
- The trial did not test the guard, HTTP, memory or run time.

## Consequences

- Whoever can change the workflow file can change the pinned hash. CODEOWNERS on workflow files is the real control (12.11). Signing detects tampering and does not prevent it.
- A local admin can still patch a local copy.
- A compiled path needs a Developer ID certificate (paid program) and a Windows signing account. The fee is not researched.
- The Python zipapp needs hashes and attestations only. Compiling adds OS signing.

## Open Questions

- `OQ 42`: Where atra hosts and signs `factory.pyz`, and where the core source lives.
- `OQ 53`: Who holds the Developer ID certificate and the Windows signing account. Whether the core is compiled at all.
