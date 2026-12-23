# Extension: Later Trackers and Comparable Systems

Part of the atra Agentic Factory design. Start at the [index](00-index.md).

Not part of the first slice. Design only. Section numbers match the slice files ([02a-slice-lifecycle.md](02a-slice-lifecycle.md) and [02b-slice-runtime.md](02b-slice-runtime.md)).

**Waits on:** The core set works: GitHub Issues, Jira and YouTrack; GitHub, Bitbucket and GitLab. Then re-check each later tracker (OQ 14).

### 6.2 (later trackers): Tracker Adapter Contract

Later tracker adapters:

| Tracker | Evidence | Gaps |
|---|---|---|
| Azure DevOps | Event names in a per-target table, not a full list: work item created, updated, commented on; PR merge attempted; code pushed [S-7501]. The Copilot cloud agent lists Azure Boards as an entry point [S-7483]. | Payload fields, signature, retry. Inbound IP ranges must be allowed (page note, not extracted) [S-7501 flag]. |
| Linear | Issue and Issue comment events with create, update, remove. Payload has `actor` (User, OAuth client or Integration, may be null) and `updatedFrom` [S-7502]. Header `Linear-Signature`: hex HMAC-SHA256 of the raw body. Body field `webhookTimestamp`; verify it is within a minute [S-7502]. 3 retries after 1 minute, 1 hour, 6 hours; 5-second timeout [S-7502]. Only workspace admins or admin-scope OAuth apps can create or read webhooks [S-7502]. | No PR events listed in the S-7502 snapshot. |
| GitLab Issues | "Posting a comment on an issue" is a webhook event [S-7497]. | No native CI trigger on issue comments in records (OQ 14). |
| Bitbucket issues | `issue:comment_created`, issue created and updated [S-7494, S-7495]. | No native Pipelines trigger on issue events in records (OQ 14). |

## 14. Comparable Systems

| System | Facts | Production or demo |
|---|---|---|
| OpenHands | MIT license; "more than 2.1K contributions from over 188 contributors", per the arXiv paper abstract, v3 revised Apr 18, 2025, which may be out of date [S-7515]. Triggers from GitHub, Slack, Jira, Linear [S-7516, vendor marketing]. Label-triggered PR review. Sandboxed agent execution, per the marketing page [S-7516]. | Not stated. Paper abstract and marketing page. |
| SWE-agent | No record. | Not stated (gap) |
| factory-agent (PyPI) | Empty snapshot [S-7517]. | Not stated (gap) |
| Copilot cloud agent | All paid Copilot plans. All repositories, except those owned by managed user accounts and where explicitly disabled. Entry points: GitHub issues, Jira, Azure Boards, Linear, failing Actions runs. Some entry points open a PR automatically [S-7483]. | Not stated |
| Jira coding-agent actions | Beta [S-7485]. Copilot, Cursor and Claude natively; third-party agent is "just another action step"; invocations logged in the audit trail [S-7486, vendor marketing]. | Beta |
| Claude Code GitHub Action | Turns issues into pull requests, per the docs. Results in a comment or the run log [S-7518]. | Not stated. Documented product feature. |
| Claude Code on GitLab | `@claude` in an issue or MR; creates or updates MRs; container with strict network and filesystem rules [S-5049]. | Beta [S-5049] |
| Codex autofix CI | Example with a separate job that opens the PR [S-7466]. | Documentation example |
| Cursor Cloud Agents on Bitbucket | PRs attributed to the person who started the agent [S-5104]. | Public beta [S-5104] |

What this design takes from them: the separate PR job (Codex), bot-actor rejection (Claude Action), MR approvals as the merge gate (Claude on GitLab). In this document's view, it adds five gates, a spec and a plan in the repo, guard re-verification, and harness and framework neutrality. That view is unchecked against SWE-agent, which has no record.

### 12.7 (Linear and Azure DevOps rows): Webhook Signature Verification Per Host

| Source | Header | Algorithm | Secret | Replay and dedupe |
|---|---|---|---|---|
| Linear (later) | `Linear-Signature` [S-7502] | hex HMAC-SHA256 of the raw body [S-7502] | webhook signing secret [S-7502] | `webhookTimestamp` body field, verify within a minute; 3 retries [S-7502] |
| Azure DevOps (later) | not in records | not in records | not in records | not in records [S-7501] |
