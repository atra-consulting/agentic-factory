# YouTrack Setup

Tickets in YouTrack, code and runs on GitHub. Do the GitHub steps in [github.md](github.md) first. Skip `factory-events.yml`: YouTrack runs start by hand for now.

Status: built and tested against a fake YouTrack. The REST shapes come from JetBrains' docs, not records (OQ 55). The first live run checks them.

## 0. Check the Adapter Live

Read-only. Use any token that can read the project, and a ticket whose `State` has changed:

```bash
YT_TOKEN=perm:... go run ./cmd/probe-youtrack https://example.youtrack.cloud AH-16 --field State
```

It prints the field's history and comment counts, never comment text. A shape error here means the adapter needs a fix before anything else.

## 1. The Factory Field

The factory keeps its state in a field of its own. `State` and your boards stay as they are.

1. Add a custom field to the project: type **enum**, single value, name **Factory**. Another name works: set `tracker.state_field`.
2. Give it these 14 values. The names are yours, as long as `tracker.states` maps to them:
   Intent, Intent Waiting, Intent Review, Spec, Spec Waiting, Spec Review, Plan, Plan Waiting, Plan Review, Build, Build Waiting, Build Failed, Code Review, Stopped.
3. Leave it empty by default. Empty means "not in the factory" (backlog or done).
4. **No workflow rule may change this field.** YouTrack credits a rule's change to the person whose action fired it. The factory can't tell the two apart (T27, OQ 55).

## 2. The Bot User

1. Create a YouTrack user, for example `factory-bot`. Nobody else uses it.
2. Give it, in the project: read issues, read comments, add comments, update the Factory field.
3. It must see comments of every visibility group. A comment it can't see never reaches the factory.
4. Create a permanent token for it (scope: YouTrack). Store it as the GitHub secret `FACTORY_TRACKER_TOKEN` in the environments `factory-guard`, `factory-fetch`, `factory-publish` and `factory-failure`.
5. Find its user ID:

   ```bash
   curl -s -H "Authorization: Bearer $YT_BOT_TOKEN" "https://example.youtrack.cloud/api/users/me?fields=id,login"
   ```

   Put the `id` (it looks like `1-9`) into `tracker.bot_account_id`.

## 3. People

Approvers are `users:` lists of YouTrack user IDs. Not logins: logins can change. Find yours:

```bash
curl -s -H "Authorization: Bearer $YT_TOKEN" "https://example.youtrack.cloud/api/users/me?fields=id,login"
```

`group:` and `codeowners` don't work with YouTrack. Both name GitHub accounts, and a YouTrack login could fake one. The config refuses them.

## 4. Config

`factory init` asks GitHub Issues questions only. Write `.factory/config.json` by hand. An example for `accounting_helper` is below. Replace each `<...>`. Then run `factory config validate`.

- `key_pattern` limits runs to one project: `^AH-[0-9]+$`.
- `tracker.states` leaves out `backlog` and `done`: an empty field means those.
- Alone, you can't pass Gate 4 with four-eyes on. You'd also be the Gate 1 and Gate 3 approver. Turn it off with a written risk acceptance, as below, or add a second approver.
- `enabled` stays `false` until `doctor` passes.

```json
{
  "version": 1,
  "enabled": false,
  "key_pattern": "^AH-[0-9]+$",
  "tracker": {
    "type": "youtrack",
    "site": "https://example.youtrack.cloud",
    "state_field": "Factory",
    "bot_account_id": "<bot user ID>",
    "states": {
      "intent": "Intent", "intent_waiting": "Intent Waiting", "intent_review": "Intent Review",
      "spec": "Spec", "spec_waiting": "Spec Waiting", "spec_review": "Spec Review",
      "plan": "Plan", "plan_waiting": "Plan Waiting", "plan_review": "Plan Review",
      "build": "Build", "build_waiting": "Build Waiting", "build_failed": "Build Failed",
      "code_review": "Code Review", "stopped": "Stopped"
    },
    "gate1_actors": "users:<your user ID>",
    "comment_authors": ["gate1_actors", "intent_approvers", "spec_approvers", "plan_approvers"]
  },
  "gates": {
    "four_eyes": false,
    "risk_acceptance": {"who": "<your name>", "date": "<YYYY-MM-DD>", "reason": "<why one person approves alone>"},
    "intent_approvers": "users:<your user ID>",
    "spec_approvers": "users:<your user ID>",
    "plan_approvers": "users:<your user ID>"
  },
  "git_host": {"type": "github", "repo": "better-projects-faster/accounting_helper", "default_branch": "main"},
  "test_command": "./gradlew test --offline",
  "build_paths": ["^src/"]
}
```

Add `harness`, `frameworks` and `phases` as in [the slice fixture](../../tests/fixtures/github-slice.json).

## 5. Running

There is no YouTrack trigger yet. After each move in YouTrack, start a run by hand:

```bash
gh workflow run factory.yml --repo better-projects-faster/accounting_helper --ref main -f key=AH-12
```

The flow:

1. **Gate 1:** set Factory to Intent. Start a run. The guard posts Gate 1 and starts the intent run.
2. **Intent:** with a complete `## Intent` section, the factory copies it and moves the ticket to Spec. Start a run again: Gate 2 passes by itself, and the spec run starts.
3. **Gates 3 and 4:** review the file, set Factory to Plan or Build, and start a run.
4. **Gate 5:** review and merge the PR on GitHub. The factory never merges.

## Known Limits

- **Tests run offline.** The test job has no network. `./gradlew test --offline` needs JDK 25 and every Gradle dependency in the test image. Build that image from the project first, or the test job fails.
- **Rule-made changes:** see step 1.4.
- **Description edits after Gate 1** stop Gate 2's auto-pass. Fix the Intent section, then set Factory to Stopped and back to Intent.
- **Field history:** the guard reads the Factory field's activity history. It's read 100 entries per page, at most 20 pages.
