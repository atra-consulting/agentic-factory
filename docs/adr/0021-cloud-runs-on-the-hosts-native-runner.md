# ADR-0021: Cloud Runs on the Host's Native Runner

- **Status:** Proposed
- **Date:** 2026-12-18
- **Design source:** `docs/factory/02b-slice-runtime.md`, section 11.1; `docs/factory/03-reference.md`, section 11.4 (workflow outline)
- **First slice:** yes (GitHub Actions only)
- **Changed by:** [ADR-0048](0048-publish-needs-a-passed-check-and-test.md): the failure job also runs after a job timeout.

## Context

The brief forbids a hosted service. Cloud runs need a place to run each step with separate secrets. Each Git host has its own runner product. The design must also work with the triggers that each tracker offers.

## Decision

We run cloud steps only on the Git host's native runner. No webhook receiver in the core set. No Azure Pipelines (no record).

- **Slice:** GitHub Actions. Triggers: `issues`, `issue_comment`, `pull_request`, `workflow_dispatch`, `pull_request_review` [S-7492]. Cron [S-7518]. Required-check workflows need `merge_group` [S-7492].
- **Path, GitHub Issues with GitHub:** native `issues` and `issue_comment` events. Gates 1 to 4 are label changes. PR reviews come from `pull_request_review`. Event jobs hold no secrets. They dispatch the factory workflow on the default branch with the ticket key (12.4).
- **Later paths:** Jira and YouTrack through Automation or workflow rules (`ext-jira-youtrack.md`). Bitbucket Pipelines and GitLab CI (`ext-bitbucket-gitlab.md`).
- **Workflow outline** (a template, not a tested file): `workflow_dispatch` with inputs `key`, `phase_hint`, `framework`. Jobs: guard, fetch, agent, check, test, publish, failure. Each secret-holding job has its own environment: `factory-guard`, `factory-fetch`, `factory-agent`, `factory-publish`, `factory-failure`.
- Inputs reach `run:` steps only through `env:`. Core version and sha256 are literals in the download step.
- Each job aborts on any variable outside the environment allowlist.
- The failure job runs `if: failure()` and calls `factory publish --failure`.

**Evidence limits.**

- Every GitHub trigger event has a record [S-7492].
- The Actions syntax in the outline is general GitHub usage, not in records.
- Runner egress limits: not in records.
- Per-host artifact size limits: not in records.
- Whether a run dispatched by `GITHUB_TOKEN` gets environment secrets: not in records.

## Consequences

- No server to run. Each host's limits and tiers apply.
- Default-deny egress is a go-live need. Hosted runners may not give it. A self-hosted runner is still the host's runner product (4.3).
- Jira trigger paths are evidence-limited. Bitbucket and GitLab do not go live until attack test 21b passes.
- Builders must write the environments and their branch policies. `doctor` must check them.

## Open Questions

- OQ 25: runner egress, and where a key-injecting proxy runs.
- OQ 64: runner type and egress for the slice.
- OQ 39: default-branch-only secrets per host, and secrets for a `GITHUB_TOKEN` dispatch.
- OQ 44: artifact size limits per host.
- OQ 14: webhook receiver for Bitbucket and GitLab comments.
- OQ 8: Jira Automation limits.

## Spike Results (2026-12-18)

Spike S4: the GitHub-hosted runner works for the slice when the agent and test steps run in containers (ADR-0015). No self-hosted runner is needed for the slice.
