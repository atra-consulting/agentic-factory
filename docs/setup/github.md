# GitHub Setup for the First Slice

What a person sets up once per repo, after `factory init` (13.2). `init` writes no workflow file: the factory owners render the two templates with `factory.workflow.render` and merge them through a PR. `factory doctor` compares them with the templates it ships and lints them.

## Workflows

- `.github/workflows/factory.yml`: the seven jobs of 11.4. Dispatched with the ticket key.
- `.github/workflows/factory-events.yml`: turns label moves, ticket edits, comments and PR reviews into a dispatch. No secrets. Drops comments from accounts below triage access.

Both pin actions by commit SHA, the core by sha256, and images by digest. Do not edit them by hand: `factory doctor` fails a file that differs from its shipped template (ADR-0054). Put own steps in own workflow files, or in the test image. After a factory update, render both again. The job limit follows `caps.step_minutes`.

## Environments

Create five environments. Each allows only the default branch (deployment-branch policy). No repository or org secrets.

| Environment | Secrets |
|---|---|
| `factory-guard` | `FACTORY_TRACKER_TOKEN`, `FACTORY_GIT_TOKEN` |
| `factory-fetch` | `FACTORY_TRACKER_TOKEN` (read-only token if the tracker allows) |
| `factory-agent` | `FACTORY_MODEL_TOKEN` |
| `factory-publish` | `FACTORY_TRACKER_TOKEN`, `FACTORY_GIT_TOKEN` |
| `factory-failure` | `FACTORY_TRACKER_TOKEN` |

The check and test jobs use no environment and hold no secret.

## Tokens

- `FACTORY_TRACKER_TOKEN`: issues read and write, for the bot account in `tracker.bot_account_id`. It posts every marker. No admin.
- `FACTORY_GIT_TOKEN`: contents read and write, pull requests write, commit statuses write. Branch protection keeps it off the default branch; the core pushes only `factory/*`.
- `FACTORY_MODEL_TOKEN`: the model key. Only the proxy container sees it.

## Stopped Tickets

A stop holds even if someone edits or deletes its comment, or removes the label (ADR-0041). Only a person in `gate1_actors` ends it, by removing the stopped label.

- **The run log says `the stopped label was added after the last reset`:** this is the message for every stopped ticket, with or without the label.\n- **The label is gone, but the ticket stays stopped:** a person outside `gate1_actors` removed it. A Gate 1 actor removes every other `factory:` label, adds the stopped label and removes it again. Then they pass Gate 1 again. A leftover working label stops the ticket again.
- **After an update to a release with ADR-0041:** a ticket that someone restarted without such a reset halts at its next trigger, and a run in flight fails at publish. Recover it the same way.
- Do not delete the stopped label from the repo. If a Gate 1 actor deletes it, every ticket that carries it is reset. After a rename, restore the name before you remove it from a ticket.
- Use only ASCII letters in the stopped label name. The guard ignores letter case for ASCII only.\n- Use a dedicated bot account. An edit of any of its comments stops a factory ticket.

## Images

| Value | What |
|---|---|
| `harness_image` | Claude Code, OpenSpec, Python 3.12+ and Git. See `harness.Dockerfile`. |
| `proxy_image` | Any Python 3.12+ image, for example `python:3.12-slim`. It runs `factory proxy`. |
| `test_image` | The project's toolchain plus Python 3.12+ and Git, with dependencies baked in. Tests run with no network. |

Pin each by digest (`name@sha256:...`). The renderer refuses tags alone.

## Open

- Spike S3: whether the event job's `GITHUB_TOKEN` may read a user's permission, and who may move labels.
- A full agent run with a real key through the proxy (S4).
