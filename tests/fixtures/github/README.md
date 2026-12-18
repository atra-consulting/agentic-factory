# GitHub Fixtures

hand-written from docs; replace with recorded responses from spike S3.

Each file is one response body, shaped as in GitHub's REST and GraphQL docs. The tests set status codes and headers (`Link`, `Retry-After`, `x-ratelimit-*`, `Location`). The tests build the oversized body and the tarball in memory. Spike S3 (`docs/spikes/s3-github-gate-actors.md`) records real responses. Replace each file with its recorded twin, then fix whatever breaks.

Accounts: `alice` (1001), `bob` (1002), `carol` (1003), `github-actions[bot]` (41898282, GraphQL login `github-actions`), `atra-factory[bot]` (149000001, the factory's App), `ghost` (deleted account), `mallory` (6666, a fork owner).

| File | Endpoint | Covers |
|---|---|---|
| `issue-graphql.json` | GraphQL `repository.issue` | An unedited issue with labels. |
| `issue-graphql-edited.json` | GraphQL `repository.issue` | An edited body (`lastEditedAt`, two edits) by a deleted author. |
| `issue-graphql-not-found.json` | GraphQL `repository.issue` | `NOT_FOUND` error, for example a PR number. |
| `graphql-forbidden.json` | GraphQL | `FORBIDDEN` error. |
| `comments-graphql-page1.json` | GraphQL `issue.comments` | Page 1 of 2: a person's comment and a bot comment with a marker. |
| `comments-graphql-page2.json` | GraphQL `issue.comments` | Page 2 of 2: an edited comment and a deleted author. |
| `timeline-page1.json` | `GET /repos/{owner}/{repo}/issues/{n}/timeline` | Page 1 of 2: a `commented` item, two `labeled` events with the same time. |
| `timeline-page2.json` | same | Page 2 of 2: App-made moves, a person's `labeled`, a `github-actions[bot]` `unlabeled`, a `renamed` event, a ghost. |
| `team.json` | `GET /orgs/{org}/teams/{slug}` | The team exists and is visible. |
| `team-membership-active.json` | `GET /orgs/{org}/teams/{slug}/memberships/{user}` | Active member. |
| `team-membership-pending.json` | same | Pending invitation. |
| `permission-triage.json` | `GET /repos/{owner}/{repo}/collaborators/{user}/permission` | Triage role; legacy `permission` says `read`. |
| `permission-read.json` | same | Read role. |
| `permission-custom-read.json` | same | Custom role on `read`: read or triage, cannot tell. |
| `permission-custom-write.json` | same | Custom role on `write`. |
| `labels-after-add.json` | `POST /repos/{owner}/{repo}/issues/{n}/labels` | Labels after adding one. |
| `labels-after-remove.json` | `DELETE /repos/{owner}/{repo}/issues/{n}/labels/{name}` | Labels left after removing one. |
| `comment-created.json` | `POST /repos/{owner}/{repo}/issues/{n}/comments` | The new comment, made by the App. |
| `error-not-found.json` | any | 404 body. |
| `error-forbidden.json` | any | 403 body that is no rate limit. |
| `error-rate-limited.json` | any | 403 or 429 rate-limit body. |
| `error-server.json` | any | 502 body. |
| `invalid-json.txt` | any | Duplicate key: strict JSON refuses it. |
| `truncated-json.txt` | any | Cut-off JSON. |
| `ref-branch.json` | `GET /repos/{owner}/{repo}/git/ref/heads/factory/7` | A branch head. |
| `ref-main.json` | `GET /repos/{owner}/{repo}/git/ref/heads/main` | The default branch head. |
| `repo.json` | `GET /repos/{owner}/{repo}` | `default_branch`. |
| `pull.json` | `GET /repos/{owner}/{repo}/pulls/{n}` | An open PR (single result, has `merged`). |
| `pull-merged.json` | same | A merged PR. |
| `pulls-for-head.json` | `GET /repos/{owner}/{repo}/pulls?head=...` | A closed PR, a fork PR with the same branch name, an open PR. |
| `pull-created.json` | `POST /repos/{owner}/{repo}/pulls` | The new PR. |
| `reviews.json` | `GET /repos/{owner}/{repo}/pulls/{n}/reviews` | Changes requested, approved, a ghost comment, dismissed. |
| `status-created.json` | `POST /repos/{owner}/{repo}/statuses/{sha}` | The new status, made by the App. |
| `user.json` | `GET /users/{login}` | The account behind a login, for the ID check on team membership. |
