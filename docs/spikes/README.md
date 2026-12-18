# Spikes

A spike is a short, throwaway experiment. It answers one open question. Its code is never shipped. Its result goes into an ADR.

The four spikes below block build step 5 (harness adapter and OpenSpec block). Steps 1 to 4 do not wait for them. Source: design `01-front.md`, section 4.4, "Spikes before step 5" (Almanach repo).

| Spike | Question | Blocks | Needs |
|---|---|---|---|
| [S1](s1-openspec-prompts.md) | Which OpenSpec prompt writes only the spec, and which only the plan? (OQ 2) | Framework block, step 5 | OpenSpec, Claude Code, model key, sample repo |
| [S2](s2-claude-bare-mode.md) | Does `claude -p --bare` load OpenSpec commands? (OQ 23, 9.1) | Harness adapter, config scan, step 5 | Claude Code, OpenSpec, model key |
| [S3](s3-github-gate-actors.md) | Who may move a ticket on GitHub, and how does the guard check it? (OQ 36, OQ 63) | Guard, step 3 rows; GitHub adapter, step 2 | Test org, test repo, two test users, one team |
| [S4](s4-runner-egress.md) | Which runner and egress setup closes the agent and test jobs? (OQ 25, OQ 64) | Workflow, step 9; shell tool in build runs | Test repo with Actions, model key |

## Rules for Every Spike

- Run in a throwaway test repo or org. Never in a project repo.
- Use a test model key with a small spend limit. Never a personal key.
- Record versions: Claude Code, OpenSpec, runner image, date.
- Save raw output (logs, `git status`, API responses) under `docs/spikes/results/<spike>/`. Redact tokens and account IDs first.
- Write the result as a short "Result" section at the end of the spike file. Then update the ADRs the spike names.
- Time box: one working day each. Past that, stop and write down what is still unknown.

## Order

1. S2 first. If bare mode cannot load framework commands, S1 runs without `--bare`, and the config scan grows.
2. S1 next, in the mode S2 picked.
3. S3 and S4 in parallel. They need GitHub setup, not the harness.

## Status

| Spike | Status | Result |
|---|---|---|
| S1 | done | Pass. Spec, plan and build stay apart with factory prompts that drive `openspec instructions`. Digit-only change names work. |
| S2 | partly done | Bare mode needs an API key; skills still load in bare mode. Without bare, repo hooks and `.mcp.json` servers run (confirmed). |
| S3 | blocked | Needs test accounts and `gh api`, which the session's rules deny. Commands for a person are in the file. |
| S4 | done | Hosted runner works: agent in a Docker internal network, key-adding proxy, tests with `--network none`. Claude Code `--bare` works through the proxy. |
