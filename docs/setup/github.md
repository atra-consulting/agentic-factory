# GitHub Setup for the First Slice

What a person sets up once per repo, after `factory init` (13.2). `init` writes no workflow file: the factory owners render the two templates with `factory.workflow.render` and merge them through a PR. `factory doctor` lints them.

## Workflows

- `.github/workflows/factory.yml`: the seven jobs of 11.4. Dispatched with the ticket key.
- `.github/workflows/factory-events.yml`: turns label moves, ticket edits, comments and PR reviews into a dispatch. No secrets. Drops comments from accounts below triage access.

Both pin actions by commit SHA, the core by sha256, and images by digest. `factory doctor` lints them (`factory.workflow.lint`).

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
