# Extension: Bitbucket Cloud and GitLab

Part of the atra Agentic Factory design. Start at the [index](00-index.md).

Not part of the first slice. Design only. Section numbers match the slice files ([02a-slice-lifecycle.md](02a-slice-lifecycle.md) and [02b-slice-runtime.md](02b-slice-runtime.md)).

**Waits on:** The slice runs on GitHub. Then use a test repo on each host to answer OQ 3, 14, 16, 26, 38 and 39 (branch-only secrets, status pinning, runner triggers).

### 6.3 (Bitbucket Cloud and GitLab columns): Git Host Adapter Contract

| Contract field | Bitbucket Cloud (core) | GitLab (core) |
| --- | --- | --- |
| Runner trigger | Custom pipeline by `POST /repositories/{workspace}/{repo_slug}/pipelines`. Branch or commit as query parameters. YAML as the request body [S-7112]. Only custom pipelines take variables. Requester needs branch write access, else 403 [S-7112]. A sidebar teaser on that page mentions triggers for custom pipelines on key pull request events (not extracted; approval not named) [S-7112]. | `POST` pipeline trigger with token and ref [S-7499]. |
| Review events | PR approved, approval removed, changes request created, merged, declined, comment events [S-7494, S-7495]. Approval trigger for Pipelines not confirmed. | MR created and more [S-7497]. MR approval event not in records. |
| Merge enforcement | Not in records (OQ 3). | MR approvals apply to Claude's MRs [S-5049]. Enforcement details not in records (OQ 3). |
| Status check | Not in records (OQ 38). | Not in records (OQ 38). |
| Auth | Token types and scopes not in records (OQ 16). Internal: factory-base used repository read and write plus pull request read and write. | Trigger token needs Maintainer or Owner to create; it "impersonates a user's project access" [S-7499]. |
| Author identity | Payload author fields not in records (OQ 26). | Not in records. |
| Tier | Pipelines minutes: Free 50, Standard 2,500, Premium 3,500 per month [S-7119]. | Project webhooks on all tiers, group webhooks Premium and Ultimate [S-7497]. Trigger on all tiers [S-7499]. |

### 11.1 (Bitbucket Pipelines and GitLab CI): Cloud: Native Runner Only

| Runner | Trigger facts | Limits and plan facts | Secret scoping facts |
|---|---|---|---|
| Bitbucket Pipelines | Custom pipeline by REST `POST` with variables [S-7112]. Requester needs branch write, else 403 [S-7112]. | Free 50, Standard 2,500, Premium 3,500 minutes per month. Up to 100 steps. IPv4 only [S-7119]. Variable limit of 50 variables and 10,240 bytes is forum-reported and unverified [S-7113]. | Precedence Pipeline > Deployment > Repository > Workspace. Repository variables are available to users with write access; managing them needs repository admin. Secured variables are masked and cannot be edited, only replaced [S-7114]. Secured and runtime variables are not supported in YAML templating [S-7114]. |
| GitLab CI | Trigger `POST` with token and ref [S-7499]. | Free, Premium, Ultimate [S-7499]. Claude on GitLab consumes runner compute minutes [S-5049]. | Masked variables "help improve the security of trigger tokens" [S-7499]. Per-job secret scoping not in records. |

Trigger paths:

| Tracker × host | Path | Evidence |
|---|---|---|
| any tracker × Bitbucket or GitLab, comment-driven loops | No native runner trigger on comments in records (OQ 14). Tracker automation or a person starts each run. | Evidence-limited |

### 12.4 (GitLab and Bitbucket secret scoping): Narrowly Scoped Tokens Per Step

Secrets only from default-branch definitions. Same rule as in 12.4, for these hosts.

  - GitLab: protected variables and protected environments, limited to the default branch.
  - Bitbucket: deployment environments whose deployment permissions allow only the default branch. Deployment variables override repository and workspace variables [S-7114]. With these controls, everyone who can start a factory pipeline on the default branch holds the factory secrets *(inference from S-7112, S-7114)*.
- Bitbucket secured variables are masked in logs and cannot be edited [S-7114]. **Choice:** no repository or workspace variables. Deployment variables only, one environment per step.

### 12.7 (Bitbucket Cloud and GitLab rows): Webhook Signature Verification Per Host

| Source | Header | Algorithm | Secret | Replay and dedupe |
|---|---|---|---|---|
| Bitbucket Cloud | `X-Hub-Signature` | HMAC, sha256 "right now" [S-7494] | recommended [S-7494] | No timestamp in records. `X-Attempt-Number`; two more attempts [S-7495]. |
| GitLab | `webhook-signature` (`v1,{base64}`), `webhook-id`, `webhook-timestamp` | HMAC-SHA256, Standard Webhooks; key is the base64-decoded `whsec_` token [S-7497] | signing token; legacy plain `X-Gitlab-Token` not recommended [S-7497] | Check `webhook-timestamp` against replay. `Idempotency-Key` constant across retries. Auto-disable after 4 consecutive failures, permanent after 40 [S-7497]. |

### 8.7 (GitLab loop rule): Concurrency, Idempotency and Loop Prevention

- GitLab: avoid trigger loops by not triggering on pipeline events [S-7499].
