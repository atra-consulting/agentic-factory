# Step 2 Choices

**History.** Written while the Python core existed. It was removed on 2026-12-29 (ADR-0059), so paths under `factory/` and `tests/*.py` are gone.

Build step 2 adds the HTTPS client and the GitHub tracker and host adapters. The design leaves many details open. Each item says what the code does now and where the design stands. Review them. The fixtures are hand-written from GitHub's docs. Spike S3 replaces them with recorded responses, and some items below may change then.

## Transport

1. **No proxies.** The real transport builds its own opener with `ProxyHandler({})` and an HTTPS handler only. It never reads `HTTPS_PROXY` or `ALL_PROXY`. A test proves it with a fake proxy on loopback. Design: 11.4 drops proxy variables for children. The core now ignores them too.
2. **Default TLS context.** OpenSSL still reads `SSL_CERT_FILE` and `SSL_CERT_DIR`. The environment allowlist aborts any job that holds them, since they are not runner variables.
3. **https only, one host for the token.** The client refuses `http://` URLs, URLs with a port or user info, and hosts outside its list. It sends the token only to the API host. A `Link` header or redirect to another host fails.
4. **The token.** The caller passes it in. It goes in `Authorization: Bearer`. A token with spaces, control characters or non-ASCII fails. Every error message and log line is redacted. Errors from the transport keep only the exception type, never its text. No error chains an earlier exception.
5. **Retries.** At most 4 attempts. Backoff 1, 2, 4 seconds. `Retry-After` and `x-ratelimit-reset` win, up to 60 seconds per wait and 120 seconds per call. A longer wait fails at once with exit 5.
6. **What is retried.** GET, PUT, DELETE, GraphQL queries, add label and set status retry on 5xx, 429 and connection errors. Post comment and create PR retry only on rate limits, since a retry after a 502 could post twice. A rate-limited request was not processed.
7. **403 has two meanings.** With `Retry-After` or `x-ratelimit-remaining: 0`, it is a rate limit (`HttpError`). Without, it is `AccessDenied`. 404 and 410 are `NotFound`. 401 is a plain `HttpError`. All exit 5 when uncaught.
8. **Size caps.** JSON responses: 10 MB, checked while reading. The tarball: 200 MB, for the gzip bytes and again for the unpacked tar. OQ 44 (artifact limits per host) is still open.
9. **Strict JSON.** Responses parse with `jsonio.loads`. Duplicate keys, NaN and lone surrogates fail. A response with a shape the code does not expect is a `ShapeError`, exit 5. The adapters never guess.
10. **Redirects.** JSON calls follow a redirect only for GET, only on the API host (renamed repos answer 301), at most 3 hops. Any POST redirect fails.
11. **Pagination fails, never truncates.** 100 items per page, 20 pages at most. A 21st page fails with exit 5. `next` links must stay on the API host.
12. **Headers.** `User-Agent: atra-agent-factory`, `X-GitHub-Api-Version: 2022-11-28`, `Accept-Encoding: identity`.
13. **The API base is `https://api.github.com`.** GitHub Enterprise Server is not in the slice.

## Tracker (GitHub Issues)

14. **GraphQL for the issue and its comments, REST for the rest.** REST has no edit time for an issue body or a comment. GraphQL has `lastEditedAt`. Design 7.7 says the last-edit time for GitHub is "not in records".
15. **Issue edits.** `Issue.last_edited_at` and `Issue.edit_count` (from `userContentEdits`). Title changes show up as `renamed` timeline events, not in `lastEditedAt` (GitHub docs; S3 confirms). The ticket hash catches both.
16. **Comment edits fail closed.** `Comment.edited` is true when `lastEditedAt` is set or `updatedAt` differs from `createdAt`. Design 6.2 uses the second rule only. If something other than an edit moves `updatedAt`, a bot marker counts as edited and the run stops. S3 checks this.
17. **Comment IDs are REST IDs.** The query reads `fullDatabaseId`, since `databaseId` is a 32-bit Int and comment IDs outgrew it. Run keys use these IDs (8.8).
18. **IDs are strings, compare IDs, never logins.** Bot logins differ: REST says `github-actions[bot]`, GraphQL says `github-actions`. A deleted account (`ghost`, or no author) has no ID and kind `Ghost`. `Actor.is_person` is true only for a `User` with an ID.
19. **Label events come from the timeline.** `GET /issues/{n}/timeline`, `labeled` and `unlabeled` only, sorted by time and then event ID. `via_app` holds the App slug from `performed_via_github_app`. Spike S3 step 3 names this call.
20. **Team membership reads the team first.** The membership call answers 404 for "not a member" and for "team not visible". So a team that cannot be read gives `cannot_tell`. A membership 404 after that gives `no`. A pending invitation is `no`. GitHub counts members of child teams.
21. **Repo permission uses `role_name`.** The legacy `permission` field maps triage to read. Triage, write, maintain and admin are `yes`. Read is `no`. A custom role on `write` is `yes`. A custom role on `read` is `cannot_tell`, since it may be read or triage. 403 and 404 are `cannot_tell`. With `expect_id`, a login that now names another account is `cannot_tell`.
22. **`transition` is two calls.** The adapter offers add label and remove label. The guard composes them (step 3). Adding a label that does not exist creates it on GitHub, so `init` must create the factory labels first.
23. **`whoami` is not built.** An App installation token cannot call `GET /user`. The config's `tracker.bot_account_id` names the bot.

## Host (GitHub)

24. **Branch heads use `git/ref/heads/<name>`.** That matches the exact ref. The branches endpoint follows renamed branches. A missing branch gives `None`.
25. **Branch names.** Letters, digits, `.`, `_`, `-` and `/` between segments. No `..`, no leading `-` or `.`, no `.lock` suffix.
26. **`in/base.tar` is a plain tar.** GitHub serves a gzip tar from `codeload.github.com`. The adapter follows that redirect only, sends no token there, and never logs its query (it carries a temporary token). It unpacks the gzip while it streams and checks the tar header. The top folder `<owner>-<repo>-<sha7>/` stays. Step 4 strips it. Only a full 40-digit SHA is accepted, so the file binds to one commit.
27. **`merged` comes from `merged_at`.** The list endpoint has no `merged` field. When the single-PR result has both and they disagree, the call fails.
28. **PRs for a head branch** drop PRs from forks with the same branch name.
29. **New PRs** are ready for review (`draft: false`) with `maintainer_can_modify: false`.
30. **Commit status** uses `git_host.status_context`. The description has at most 140 characters. `target_url` must be https. Setting a status is retried, since a repeat is harmless.
31. **The pusher of a commit** is open (OQ 63). `commit_pusher` raises `NotImplementedError` and points at spike S3, step 7.

## Not Done in Step 2

- Host `read_file`, `diff_raw`, `push`, `file_url`, `tag`, `merge_commit` and `request_review`, and tracker `link` and `attach`. Later steps need them.
- The init check still reads the working tree (step 1, item 4).
- The runner variable list stays in `factory/envcheck.py` until spike S4 records a real runner.
- No call has run against GitHub. Every shape comes from the docs.

## Design Points to Settle

- **A label move is not atomic.** On GitHub, `transition` is add, then remove. Between the two calls the issue has two factory labels. 7.3 says any other mix of factory labels stops the ticket. A concurrent guard run could see the mix and stop it. Step 3 must define the order and how the guard treats its own half-done move.
- **Triage and the legacy permission.** 7.3 and 12.4 rely on triage access. GitHub's legacy `permission` reports triage as `read`. The event job (step 9) must use `role_name` too.
- **Child teams.** With `group:org/team`, members of child teams count as approvers. The design does not say whether that is wanted.
- **`base.tar` naming.** The design calls the file a tar. GitHub serves gzip. The adapter unpacks it. If the check step wants the gzip bytes, change item 26.
