# atra Agentic Factory Blueprint: Generic Design

- **Status:** draft
- **As of:** 2026-12-18
- **Prepared for Karsten (atra)**
- **Replaces:** `docs/atra-agentic-factory-blueprint.md` (Nov 15, 2026, two gates). Where the two differ, this document wins. The old file is now a stub that points here.

**Reading order:** this index, then `01-front.md`, then section 7.1 in `02a-slice-lifecycle.md` (the flow from ticket to pull request), then the rest. Open questions are in `04-open-questions.md`. Implementation repo: `ksilz-atra-agent-factory`, a local repo next to this one. Its ADRs record the decisions of this design.

The design is split into several files. Section numbers did not change, so a reference like "7.5" or "OQ 12" points to the same section as before. Look it up in the map below.

## Terms

| Term | Meaning |
|---|---|
| SDD | Spec-driven development. A framework (OpenSpec, Spec Kit, BMad) that writes specs and plans. |
| Slice | The first part to build: GitHub Issues, GitHub, Claude Code, OpenSpec (4.4). |
| Gate | A point where a person approves. Gates 1 to 5 (7.1). |
| Guard | The step that re-reads the tracker and host and decides if a run may start (6.1, 7.5). |
| Marker | A line in a bot comment that records a fact: `gate3`, `plan`, `stop` (8.8). |
| Run key | A hash that stops the same run from starting twice (8.8). |
| `init`, `doctor`, `config` | Commands: set up the project, check the setup, show and change the config (13.3, 13.5, 13.9). |
| Refine | An optional step before Gate 1 that asks questions in a ticket. |
| OQ n | Open question n in `04-open-questions.md`. |
| CODEOWNERS | A host file that names who must review changes to a path. |

## Files

| File | Holds | For |
|---|---|---|
| [01-front.md](01-front.md) | Goal, scope, non-goals, requirements, deviations, first slice and build order (4.4), principles (1 to 5) | The requester |
| [02a-slice-lifecycle.md](02a-slice-lifecycle.md) | Slice part 1: adapter contracts (6), lifecycle and gates (7), interviews and channels (8) | Builders |
| [02b-slice-runtime.md](02b-slice-runtime.md) | Slice part 2: harness (9), frameworks (10), runtime (11), security (12), setup and `init` (13), operations, dependencies, challenges (16 to 18) | Builders |
| [03-reference.md](03-reference.md) | Tables to look up: brief traceability (4.2), transitions (7.6), config (8.6), markers (8.8), file schemas (8.9), CLI (11.4), tests (12.13), threats (12.14), data flow (15) | Builders, reviewers |
| [04-open-questions.md](04-open-questions.md) | Conflicts and source flags (19), open questions (20) | Everyone |
| [05-sources.md](05-sources.md) | Source list and internal sources | Reviewers |
| [ext-jira-youtrack.md](ext-jira-youtrack.md) | Jira and YouTrack adapters and trigger paths | Later |
| [ext-bitbucket-gitlab.md](ext-bitbucket-gitlab.md) | Bitbucket Cloud and GitLab host contract, runners, secrets | Later |
| [ext-harnesses.md](ext-harnesses.md) | Copilot CLI, Codex, Claude Desktop and other harnesses | Later |
| [ext-frameworks.md](ext-frameworks.md) | Spec Kit and BMad, and framework costs | Later |
| [ext-compiled-core.md](ext-compiled-core.md) | Core language, the switch to Go, compiled releases (17.1) | Slice (since 2026-12-22) |
| [ext-debugging.md](ext-debugging.md) | Debugging a run with Claude, run trace (16.1, 16.2) | Later |
| [ext-later.md](ext-later.md) | Later trackers, comparable systems (14) | Later |

Each `ext-` file starts with a "Waits on" line. It names what must run before anyone writes or reviews that file.

## Where a Section Lives

| Section | File |
|---|---|
| 1 to 3, 4.1, 4.3, 4.4, 5 | 01-front.md |
| 4.2, 7.6, 8.6, 8.8, 8.9, 11.4, 12.13, 12.14, 15 | 03-reference.md |
| 6, 7 (except 7.6), 8 (except 8.6, 8.8, 8.9) | 02a-slice-lifecycle.md |
| 9, 10 (except 10.4), 11 (except 11.4), 12 (except 12.13, 12.14), 13, 16 intro, 17 (except 17.1), 18 | 02b-slice-runtime.md |
| 19, 20 | 04-open-questions.md |
| Sources | 05-sources.md |
| 14 | ext-later.md |
| 16.1, 16.2 | ext-debugging.md |
| 17.1 | ext-compiled-core.md |
| 10.4, Spec Kit and BMad parts of 10.1 and 10.3 | ext-frameworks.md |
| Other harnesses in 9.2 | ext-harnesses.md |
| Jira and YouTrack parts of 6.2, 11.1, 12.7 | ext-jira-youtrack.md |
| Bitbucket and GitLab parts of 6.3, 8.7, 11.1, 12.4, 12.7 | ext-bitbucket-gitlab.md |
| Later tracker parts of 6.2, 12.7 | ext-later.md |

## How to Read This Document

Four labels mark every statement that is not plain design prose.

| Label | Meaning |
|---|---|
| `[S-xxxx]` | Fact from a quote-checked record in the Almanach repo, `records/`. Vendor-reported unless the Sources section says otherwise. Most records are undated page snapshots. |
| **Choice:** | A design decision made in this document. It can change. |
| **Internal:** | Design input from atra's prior art. Not quote-checked. **Pre-test (internal)** marks atra's own lab runs. |
| **Open question:** | Unresolved. `(OQ n)` after a statement points to one. [Open Questions](04-open-questions.md#20-open-questions) numbers and lists them all. |

Two plain markers qualify facts. *(inference)* marks a conclusion drawn from a record but not stated in it. "Not in records" marks behavior that no record covers.

Short names for internal sources:

- **factory-base (internal):** the Bitbucket pipeline factory, Jira plus Bitbucket Pipelines plus Copilot CLI, two gates.
- **Workshop template (internal):** the local-first successor, stdlib Python, Jira plus Copilot CLI, `[KI]` and `[Mensch]` comments.
- **Blueprint v1 (internal):** the Nov 15, 2026 draft with principles and pre-test results.

Paths are in [Internal Sources](05-sources.md#internal-sources-not-quote-checked).
