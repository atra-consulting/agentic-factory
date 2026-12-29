# GitHub Setup for the First Slice

What a person sets up once per repo, after `factory init` (13.2). `init` writes no workflow file: the factory owners render the two templates and merge them through a PR. `factory doctor` compares them with the templates it ships and lints them.

## Workflows

- `.github/workflows/factory.yml`: the seven jobs of 11.4. Dispatched with the ticket key.
- `.github/workflows/factory-events.yml`: turns label moves, ticket edits, comments and PR reviews into a dispatch. No secrets. Drops comments from accounts below triage access.

Both pin actions by commit SHA, the core by sha256, and images by digest. Do not edit them by hand: `factory doctor` fails a file that differs from its shipped template (ADR-0054). Put own steps in own workflow files, or in the test image. After a factory update, render both again. The job limit follows `caps.step_minutes`.

## Pin a Release

The jobs download the `linux/amd64` file of a release and check its sha256. Pin a hash only after these checks. Replace `vX.Y.Z`.

```bash
(
  set -euo pipefail
  repo=atra-consulting/agentic-factory
  tag=vX.Y.Z
  git fetch --no-tags "https://github.com/$repo.git" +refs/heads/main:refs/pin/main "+refs/tags/${tag}:refs/pin/tag"
  commit=$(git rev-parse 'refs/pin/tag^{commit}')
  git merge-base --is-ancestor "$commit" refs/pin/main || { echo "STOP: not on main" >&2; exit 1; }
  gh release download "$tag" -R "$repo" -p factory-linux-amd64 --clobber
  gh attestation verify factory-linux-amd64 --repo "$repo" \
    --signer-workflow "$repo/.github/workflows/release.yml" \
    --source-ref "refs/tags/$tag" --source-digest "$commit" --deny-self-hosted-runners
  shasum -a 256 factory-linux-amd64
)
```

- Run it in a clone of the factory repo. It prints the hash only if every check passed.
- It fetches into its own ref names, from the factory's own URL, so a tag cannot stand in for `main`.
- Pin `v0.1.1` or later. `v0.1.0` was built while the repo was named `ksilz-atra-agent-factory`, so these commands fail for it.
- The signer workflow alone does not prove that the commit was reviewed. That is why the commands check `main` too.
- `core_url` is `https://github.com/<repo>/releases/download/<tag>/factory-linux-amd64`. `core_sha256` is the printed hash.
- Each job checks the sha256. No job checks the attestation.

## Render the Workflows

Run this in the clone where you pinned the release, so the templates match the program. The block first checks out the commit you verified, because a local tag of the same name may point elsewhere. `step_minutes` is `caps.step_minutes`.

```bash
cat > values.json <<'EOF'
[{"op": "workflow_render", "name": "factory.yml", "values": {
  "core_url": "https://github.com/atra-consulting/agentic-factory/releases/download/vX.Y.Z/factory-linux-amd64",
  "core_sha256": "<64 hex digits>",
  "harness_image": "<name>@sha256:<digest>",
  "proxy_image": "<name>@sha256:<digest>",
  "test_image": "<name>@sha256:<digest>",
  "step_minutes": "20"}}]
EOF
(
  set -euo pipefail
  git checkout --detach refs/pin/tag
  go run ./cmd/factory-probe < values.json | jq -j '.[0] | .ok // error(.error)' > factory.yml.new
  mv factory.yml.new factory.yml
)
```

For `factory-events.yml`, the values are `default_branch` and `label_prefix`. Also replace both `factory.yml` output names in the block, or it overwrites the job workflow. `factory-probe` is a test tool of this repo. It is never released.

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

- **The run log says `the stopped label was added after the last reset`:** this is the message for every stopped ticket, with or without the label.
- **The label is gone, but the ticket stays stopped:** a person outside `gate1_actors` removed it. A Gate 1 actor removes every other `factory:` label, adds the stopped label and removes it again. Then they pass Gate 1 again. A leftover working label stops the ticket again.
- **After an update to a release with ADR-0041:** a ticket that someone restarted without such a reset halts at its next trigger, and a run in flight fails at publish. Recover it the same way.
- Do not delete the stopped label from the repo. If a Gate 1 actor deletes it, every ticket that carries it is reset. After a rename, restore the name before you remove it from a ticket.
- Use only ASCII letters in the stopped label name. The guard ignores letter case for ASCII only.
- Use a dedicated bot account. An edit of any of its comments stops a factory ticket.

## Images

| Value | What |
|---|---|
| `harness_image` | Claude Code, OpenSpec and Git, with CA certificates. See `harness.Dockerfile`. |
| `proxy_image` | Any image with CA certificates, for example `gcr.io/distroless/static-debian12`. It runs `factory proxy`. |
| `test_image` | The project's toolchain plus Git, with dependencies baked in. Tests run with no network. |

Pin each by digest (`name@sha256:...`). The renderer refuses tags alone.

## The Factory's Own Repo

The owner sets this once, before the first release tag:

- The repo is public, so a job downloads a release without a token. This shows all history, branches, issues, pull requests and Actions logs.
- A tag ruleset for `v*`: only the owner creates, moves or deletes such a tag. A tag runs the workflow of the tagged commit.
- Immutable releases are on.
- A pull request from a fork needs approval before its workflows run.
- The default workflow token is read-only.
- Secret scanning and push protection are on.
- `main` requires the check `go`.

## Open

- Spike S3: whether the event job's `GITHUB_TOKEN` may read a user's permission, and who may move labels.
- A full agent run with a real key through the proxy (S4).
