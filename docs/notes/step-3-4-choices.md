# Steps 3 and 4: Choices Where the Design Is Silent

Review these. Each one is provisional until a person agrees.

## Step 3: The Guard

1. **Pure function.** `guard.decide(snapshot) -> decision`. The snapshot holds everything the guard reads. The decision lists markers to post and states to set. The CLI wiring (`factory guard`) comes with the workflow, step 9.
2. **`enabled: false` gives "ignore"** (exit 10), not "refuse". Nothing is posted, so a switched-off factory stays quiet.
3. **Gate 2 auto-pass (OQ 65).** Publish moves the ticket from intent to spec as the bot. The guard then sees the bot's labeled event and posts `gate2 auto=1`, if every 7.7 condition holds. Any failed condition gives `approval_void`.
4. **Reset.** Only a Gate 1 actor who removes `stopped` resets a ticket. Label moves and bot markers older than the reset never count.
5. **Edits.** An edited comment counts at its edit time. A description edited after the Gate 1 move gives `ticket_changed`.
6. **Malformed markers.** A person's comment with a malformed marker line still counts as a comment. Only a valid `local-*` marker hides a comment.
7. **A gate move in progress.** A GitHub label move is "add, then remove". If the guard sees both labels, and the pair is a review state plus the next gate state, it treats this as the gate move, not as a label mix.
8. **Change name.** `<key-lower>`, no prefix. Spike S1 showed OpenSpec accepts `123`.
9. **Intent base.** The snapshot carries `default_head`, the default-branch head. It is the base of an intent run.

## Step 4: `fetch`

10. **File fields.** The design names `in/ticket.json` and `in/comments.json`, not their fields:
    - `ticket.json`: `version`, `key`, `title`, `body` (raw, as served), `tickethash`.
    - `comments.json`: `version`, `key`, `phase`, `since` (UTC time of the last approval, or null), `comments[]` with `id`, `from` (`person` or `factory`), `author` (account ID), `at`, `edited`, `text`.
11. **New file `in/authors.json`.** The guard resolves `codeowners`, `write` and `group:` members, since it holds the tokens for that. Fetch reads the result. Fields: `version`, `members` (keys `codeowners`, `write`, `group:<name>`; values are lists of account IDs). A missing file means those entries match nobody.
12. **Ticket changed since the guard.** Fetch recomputes the ticket hash and compares it with `in/guard.json`. A difference is exit 3, so the failure job posts `stop`. Line-ending changes alone do not count (8.8 hash rule).
13. **"After the last approval" (6.1).** Plan: after the newest unedited bot `gate3` marker whose `commit` is the guard's `spec`. Build and test: after the newest `gate4` whose `commit` is the guard's `plan`. No such marker: exit 3.
14. **Bot comments.** Unedited bot comments go in as `from: factory`, with the marker line removed. The agent needs its earlier questions. An edited bot comment is dropped: its text is no longer the factory's.
15. **Person comments.** Only authors in `comment_authors`, matched by account ID, never by login. Edited ones stay in, with `edited: true`.
16. **Size caps.** At most 500 comments and one million characters (ticket plus comments). Over that: exit 3. Fetch never drops comments silently.
17. **API URL.** Fixed to `https://api.github.com`. A runner variable such as `GITHUB_API_URL` cannot redirect the token. GitHub Enterprise Server is later.
18. **Exit codes.** An env violation or a bad `in/guard.json` is exit 1. A tracker error is exit 5. A changed or closed ticket, a missing approval or a bad `in/authors.json` is exit 3.

## Design Points Found

- **Team membership by login (fixed in step 2's adapter).** Logins can be renamed and reused. Team membership now checks that the login still names the account ID the guard saw.
- **Child teams.** GitHub counts child-team members as team members. The design is silent on whether they should count as approvers.
- **Triage access.** GitHub's legacy `permission` field reports triage as `read`. The event job (step 9) must use `role_name`.
- **Comment edit detection (6.2).** The adapter treats `updatedAt != createdAt` as an edit, which fails closed. If GitHub moves `updatedAt` for other reasons (for example reactions), a bot marker reads as edited and the run stops. Spike S3 should check this.
