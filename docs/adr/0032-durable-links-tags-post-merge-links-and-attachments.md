# ADR-0032: Durable Links With Tags, Post-Merge Links and Attachments

- **Status:** Proposed
- **Date:** 2026-12-18
- **Design source:** `docs/factory/02a-slice-lifecycle.md`, section 7.11 (Almanach repo)
- **First slice:** later

## Context

Gate comments link to files at a commit. A squash merge leaves the branch's commits unreferenced, and a host may collect them later. A link to a deleted branch may break. Humans also want a copy of the approved text in the ticket. Trackers differ in what they allow.

**Not in records.** The research below is from web search on 2026-12-18, not quote-checked. GitHub's own statement on retention was not found.

## Decision

We keep three separate features.

- **Tags.** At each gate marker, publish pushes a tag `factory/<KEY>/<deliverable>/<sha12>` at the approved commit. The tag keeps the commit reachable. Links use the commit SHA. The bot never moves or deletes a tag. If the tag exists at another commit, publish stops with a refusal. Only the bot may create `factory/**` tags, enforced by a tag ruleset that `doctor` checks before go-live. `doctor` flags project workflows that run on tag pushes, as it does for `factory/*` branches (12.11).
- **Post-merge links.** When `artifacts.post_merge_links` is true, a job posts one `[AI]` comment with links to the files at the merge commit. It moves no state. It runs only for a PR that a person merged. It takes the key from the `pr=` field of the bot's `build` or `test` marker, never from a branch name. It runs from the default branch in its own environment.
- **Attachments, off by default.** `artifacts.attach` is `none` or `copy`. With `copy`, publish attaches a snapshot at each gate marker where the tracker has an API. The marker carries its sha256. A snapshot is for humans. The guard never reads it for a decision.
  - Jira attaches to an issue, not a comment. YouTrack is not confirmed.
  - GitHub Issues has no upload API. The fallback is the file text in a collapsed, fenced comment within `caps.max_comment_chars`, or a link only.
  - Attachments get size and type caps and the 12.8 text checks. `copy` needs `doctor` to confirm that every tracker reader is also a repo reader.

## Consequences

- Links survive branch deletion and squash.
- Tags add a ruleset to set up and old tags to clean up.
- GitHub may keep a head ref per pull request (general GitHub knowledge, not in records). Tags matter most where none exists.
- The commit is the truth. A copy in the tracker can drift or leak, so it is optional.
- Config default `artifacts.tag: true` exists, but tags are a later feature (4.4). The code must do nothing until built.
- Section 12.13 must test the post-merge job.

## Open Questions

- `OQ 33`: Who may read and comment on factory tickets. How the factory checks that tracker readers are a subset of repo readers.
- `OQ 57`: Tag protection per host. How long hosts keep unreferenced commits. Attachment APIs. Who cleans up old tags.
