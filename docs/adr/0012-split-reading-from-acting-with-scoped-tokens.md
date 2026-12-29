# ADR-0012: Split Reading From Acting With Scoped Tokens

- **Status:** Proposed
- **Date:** 2026-12-18
- **Design source:** `docs/factory/02a-slice-lifecycle.md`, section 6.1; `docs/factory/02b-slice-runtime.md`, sections 12.3 and 12.4
- **Changed by:** [ADR-0060](0060-the-factory-pins-the-proxy-image.md): the job token of the agent and test jobs can also read packages.
- **First slice:** yes (GitLab and Bitbucket parts are later)

## Context

Principle 1 says the agent step may be compromised. Ticket text can carry prompt injection. One job with all tokens would give a hijacked agent every right. The Codex docs show the same split: a read-only job and a separate job with write rights but no model key [S-7466]. They warn that build scripts, tests or a compromised action in the same job can read a job-level key [S-7466].

## Decision

We run each step in its own runner job, on a separate VM or container, with its own secret. Only named artifacts (`in/`, `out/`) cross between jobs. Every job re-verifies the core's sha256.

- Steps: guard, fetch, agent, check, test, publish, failure job (6.1). Only publish acts on agent output. It treats the output as data.
- Check and test hold no token. They work from `in/base.tar`. A checkout step must not persist credentials.
- Tokens (12.4):

| Token | Steps | Rights |
|---|---|---|
| Model | agent (or the proxy, ADR-0015) | model requests only |
| Tracker read | fetch | browse, read comments |
| Tracker read and write | guard, publish, failure job | add comment, transition. No admin, no approver role, no editing own comments. |
| Git read | guard | read repository |
| Git read and write | publish | push `factory/*`, open PR, set status. Never the default branch. A GitHub App is mandatory on GitHub. |
| Trigger | none in the runner | start the factory pipeline only |

- Secrets only from default-branch definitions. A step that holds a secret runs only from a workflow definition on the default branch.
  - GitHub: event jobs hold no secrets. They drop comments from accounts below triage access. They dispatch the factory workflow on the default branch with the ticket key. The guard still decides.
  - Secrets live in the environments `factory-guard`, `factory-fetch`, `factory-agent`, `factory-publish` and `factory-failure`. Each allows only the default branch.
- A trigger token equals every secret the triggered run can read [S-7112, S-7114, S-7499]. Bitbucket and GitLab stay core in name only until attack test 21b passes.
- The guard asserts the run's ref is the default branch. That is defense in depth. The host setting is the control.
- The agent job gets no `id-token: write`.
- Every step first runs the environment allowlist and aborts on unknown names.

## Consequences

- A hijacked agent cannot read tracker or Git tokens.
- More jobs and more setup: five environments, one per step.
- `doctor` fails when the host tier lacks branch-restricted secret stores.
- One bot account holds both tracker tokens. The design splits read and write where the tracker allows it.
- Builders must not set the model key at job level.

## Open Questions

- `OQ 7`: can one Jira bot hold separate read and write tokens?
- `OQ 16`: Bitbucket token types and scopes.
- `OQ 39`: default-branch-only secrets per host and tier. None of it is in records.
