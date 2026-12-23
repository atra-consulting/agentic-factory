# Extension: Jira and YouTrack

Part of the atra Agentic Factory design. Start at the [index](00-index.md).

Not part of the first slice. Design only. Section numbers match the slice files ([02a-slice-lifecycle.md](02a-slice-lifecycle.md) and [02b-slice-runtime.md](02b-slice-runtime.md)).

**Waits on:** The slice runs end to end on GitHub Issues. Then check the 6.2 contract against a real Jira Cloud project and a real YouTrack project. Close OQ 7, 8, 26 and 55 first. YouTrack and Jira Automation do not go live until the adapter tells a change made by a workflow rule from one made by a person, and sees comments of every visibility (OQ 55).

### 6.2 (Jira Cloud column): Tracker Adapter Contract

| Contract field | Jira Cloud (core) |
| --- | --- |
| Events | `jira:issue_created`, `jira:issue_updated` (changelog only here), `comment_created` [S-7487]. Automation coding-agent triggers, beta: work item and field-based triggers only [S-7485]. Assigning or @mentioning the agent is a manual authorization test [S-7485], not an Automation trigger *(inference)*. Vendor marketing also names event-based and scheduled triggers [S-7486]. See [19](04-open-questions.md#19-conflicts-and-source-flags). |
| Trigger into the runner | Automation has a "Send web request" action [S-7120]. Its example payload is the full issue in Jira format [S-7121]. Not available in Atlassian Government environments [S-7120, S-7121]. Cloud custom URL, body and headers: not in records; only Data Center has a Bearer PAT record [S-7122] (OQ 8). |
| Auth | Bot account with scoped API token. Internal: factory-base used `read:jira-work` and `write:jira-work`. Scopes and limits: OQ 7. |
| Author identity | Bot account id. Payload author field not in records (OQ 26). Person mapping through `identities` (8.2). |
| Comment read and write | `POST /rest/api/3/issue/{key}/comment` needs Browse projects and Add comments [S-7123]. |
| State transition | `POST .../transitions` needs Browse and Transition issues. Scopes `write:issue:jira`, `write:issue.property:jira`. No permission, no listed transitions [S-7124]. |
| Other | REST-registered webhooks expire after 30 days unless refreshed [S-7487]. Rovo MCP tools exist [S-7239]. **Choice:** the agent never gets them. Signatures and retries: [12.7](02b-slice-runtime.md#127-webhook-signature-verification-per-host). |

**YouTrack (core).** Not in records. Source: vendor docs seen by web search on 2026-12-18, not quote-checked. Every field below is a lead to verify (OQ 55).

| Contract field | YouTrack |
|---|---|
| Events | The Webhook Triggers app sends event notifications for issue, comment, work item and attachment changes, on Cloud and Server. Workflow rules can also call an external URL when an issue changes, a comment arrives or a field changes. A guard such as `ctx.issue.isChanged('State')` limits it to state changes. Event list and payload: not confirmed. |
| Trigger into the runner | Same pattern as Jira: a workflow rule or the webhook app calls the runner's API. The webhook app sends a token in a header. Target URL and body for each host: not confirmed. |
| Auth | Not researched. |
| Comment read and write | REST API. Not researched. |
| State transition | The `State` custom field, set by REST or workflow. Names with spaces need quoting in workflows. Not researched further. |
| Attachments | Not confirmed. |
| Evidence limit | Evidence-limited, like Jira. The slice does not use it. |

### 11.1 (Jira and YouTrack): Cloud: Native Runner Only

Trigger paths:

| Tracker × host | Path | Evidence |
|---|---|---|
| Jira × GitHub | The Send web request action exists [S-7120]. Target: a workflow dispatch [S-7492]; the REST endpoint and its token are not in records. Cloud custom URL, body and headers: not in records (OQ 8). PR reviews by `pull_request_review` [S-7492]. | Evidence-limited |
| Jira × Bitbucket | The action exists [S-7120]. Target: the Pipelines REST API [S-7112]. Cloud custom URL, body and headers: not in records (OQ 8). Internal: factory-base did this with a trigger token in a hidden header. | Evidence-limited |
| Jira × GitLab | The action exists [S-7120]. Target: the pipeline trigger [S-7499]. Cloud custom URL, body and headers: not in records (OQ 8). | Evidence-limited |
| YouTrack × any host | A workflow rule or the Webhook Triggers app calls the host's runner API, as for Jira. Not in records (OQ 55). | Evidence-limited |

- Jira Automation requirements: S-7485, a beta page and likely the earlier one, requires AI features in the space. S-7486, vendor marketing, requires a paid plan with Rovo. Both can apply. Both cover Jira's coding-agent actions. Whether plain web-request rules need them is OQ 8.

### 12.7 (Jira Cloud and YouTrack rows): Webhook Signature Verification Per Host

| Source | Header | Algorithm | Secret | Replay and dedupe |
|---|---|---|---|---|
| Jira Cloud | `X-Hub-Signature` | HMAC over the body; Jira's examples assume sha256 [S-7487] | optional for REST-registered webhooks [S-7487] | `timestamp` is a body field, so the HMAC covers it [S-7487]. No replay window or freshness guidance in the source. `X-Atlassian-Webhook-Identifier`; up to 5 retries, 5 to 15 minutes apart, so duplicates happen [S-7487]. |
| YouTrack | no record | no record | no record | no record |
