# ADR-0031: `config` Command and Framework Installer

- **Status:** Proposed
- **Date:** 2026-12-18
- **Design source:** `docs/factory/02b-slice-runtime.md`, section 13.9 (Almanach repo)
- **First slice:** `config show` and `config validate`: yes. `config set` and the framework installer: later.

## Context

People need to see, check and change the config without hand edits. They also need the chosen SDD framework installed when it is missing. An installer is third-party code. A config field that names a command would let a PR author run anything.

## Decision

We add `factory config show | validate | set | framework add | framework status`. A person runs it locally. It never runs in a cloud job. It runs on an unfinished config, because it fixes one (see ADR-0029).

- **`show [--effective] [--json]`:** prints the config. `--effective` adds defaults and the source of each value. The config holds no secrets.
- **`validate`:** offline, no token. Checks: schema; regexes compile; `tracker.states` maps every state; approver lists parse; each enabled framework has a block; the six definition-of-done files exist; no `null` left once `enabled` is true; no shipped forbidden entry is missing. Exit 0 or 4, with the key path. `doctor` checks everything outside the file.
- **`set <key> <value>`:** the value is JSON and must pass the schema. It shows a diff and a hash. `--apply <hash>` writes exactly that diff to the working tree. It never pushes and never calls the tracker or host. It cannot write the `init` block or shorten the core protected list.
- **Every loosening is flagged.** `--apply` on a flagged diff needs `--accept-loosening`. The flag only makes the person read. CODEOWNERS review is the control.
- **`framework add <name>`:** adds the framework to `frameworks.enabled` and installs it when missing. Installed means the marker folder exists and the CLI reports the pinned version. `framework status` lists installed or missing, with version and pin.
- **Install argv comes from a core table:** an exact argv and a sha256 per framework and version. Config names only framework and version. A config `install` field is never read. The core reads the block from the default-branch blob. An unknown or floating version is refused.
- **Where it runs:** in a scratch copy of tracked files, with the clean environment of 11.4, in the container or separate UID of 8.3, with no home folder mounted. The network is on for the installer only. No token is present.
- **Confirm and apply:** `config` prints the exact command and runs it only after the person confirms, each time. It shows the file diff and a hash. `--apply <hash>` copies that diff. Stale draft, changed `HEAD` or unsafe target: exit 2. Files outside the framework's folders need `--accept-outside`. Symlinks, special files and paths under `.factory/` are refused.
- `config` never upgrades alone. A bump is a `config set` of the pin, then a new install.

## Consequences

- Install files land under protected paths, so CODEOWNERS review in the PR applies.
- The agent step installs nothing. The cloud image gets the same pinned version from the project's image build.
- Builders must keep the install table and its hashes current. Each framework needs an entry.
- First slice: a person installs the OpenSpec setup by hand (13.2 step 3).
- `init` and `set` can touch the same key. The second one sees the first one's change in its diff.

## Open Questions

- `OQ 58`: Unattended install commands and version checks for OpenSpec and BMad. How to limit an installer's own network use. Spec Kit has one [S-0008].
- `OQ 49`: Can each harness run with no tools? Not needed here, but the same container rule applies.
