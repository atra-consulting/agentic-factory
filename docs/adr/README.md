# Architectural Decision Records

One file per decision. Format and rules: [ADR-0001](0001-record-decisions-as-adrs.md). Template: [template.md](template.md).

All ADRs except 0001 and 0027 are `Proposed`: nothing has run live yet. Since ADR-0036, a person approves an ADR before the work starts. ADR-0036 to ADR-0041 are approved. They stay `Proposed` until built and checked (ADR-0001). The design is in [`docs/factory/00-index.md`](../factory/00-index.md).

**First slice:** `yes` = in the first slice. `partial` = some parts in, some later. `later` = after the first slice. The ADR says which parts.

| ADR | Title | Status | First slice |
|---|---|---|---|
| [0001](0001-record-decisions-as-adrs.md) | Record Decisions as ADRs | Accepted | yes |
| [0002](0002-people-approve-factory-never-merges.md) | People Approve, the Factory Never Merges | Proposed | yes |
| [0003](0003-six-phases-with-file-deliverables.md) | Six Phases With File Deliverables | Proposed | partial |
| [0004](0004-gate-2-intent-approval-can-pass-automatically.md) | Gate 2 Intent Approval Can Pass Automatically | Proposed | partial |
| [0005](0005-intake-copies-complete-intent-and-spec.md) | Intake Copies a Complete Intent and Spec | Proposed | partial |
| [0006](0006-definition-of-done-files-per-phase.md) | Definition-of-Done Files Per Phase | Proposed | partial |
| [0007](0007-business-and-technical-acceptance-criteria.md) | Business and Technical Acceptance Criteria | Proposed | partial |
| [0008](0008-test-phase-is-optional-and-off-by-default.md) | The Test Phase Is Optional and Off by Default | Proposed | later |
| [0009](0009-question-eagerness-rounds-and-caps.md) | Question Eagerness, Rounds and Caps | Proposed | partial |
| [0010](0010-guard-re-verifies-every-approval.md) | Guard Re-Verifies Every Approval | Proposed | partial |
| [0011](0011-markers-and-run-keys.md) | Markers and Run Keys | Proposed | partial |
| [0012](0012-split-reading-from-acting-with-scoped-tokens.md) | Split Reading From Acting With Scoped Tokens | Proposed | partial |
| [0013](0013-agent-gets-only-the-model-token-and-returns-a-patch.md) | Agent Gets Only the Model Token and Returns a Patch | Proposed | yes |
| [0014](0014-deterministic-checks-decide-the-model-can-only-block.md) | Deterministic Checks Decide, the Model Can Only Block | Proposed | partial |
| [0015](0015-egress-control-for-agent-and-test-jobs.md) | Egress Control for Agent and Test Jobs | Proposed | partial |
| [0016](0016-protected-paths-forbidden-flags-and-config-scan.md) | Protected Paths, Forbidden Flags and Config Scan | Proposed | yes |
| [0017](0017-ban-hidden-and-rendered-content-in-copied-and-deliverable-files.md) | Ban Hidden and Rendered Content in Copied and Deliverable Files | Proposed | yes |
| [0018](0018-caps-kill-switch-and-branch-protection.md) | Caps, Kill Switch and Branch Protection | Proposed | partial |
| [0019](0019-small-core-with-four-adapter-types.md) | Small Core With Four Adapter Types | Proposed | yes |
| [0020](0020-first-slice-github-issues-github-claude-code-openspec.md) | First Slice Is GitHub Issues, GitHub, Claude Code and OpenSpec | Proposed | yes |
| [0021](0021-cloud-runs-on-the-hosts-native-runner.md) | Cloud Runs on the Host's Native Runner | Proposed | partial |
| [0022](0022-github-issues-gates-are-label-moves.md) | GitHub Issues Gates Are Label Moves | Proposed | yes |
| [0023](0023-harness-contract-and-claude-code-headless.md) | Harness Contract and Claude Code Headless | Proposed | partial |
| [0024](0024-sdd-framework-encapsulation-and-thin-binding.md) | SDD Framework Encapsulation and Thin Binding | Proposed | partial |
| [0025](0025-ticket-is-the-channel-in-cloud-and-optional-locally.md) | The Ticket Is the Channel in Cloud and Optional Locally | Proposed | partial |
| [0026](0026-local-mode-dedicated-clone-container-and-promotion.md) | Local Mode Uses a Dedicated Clone, a Container and Promotion | Proposed | later |
| [0027](0027-core-language-python-312-standard-library-for-the-slice.md) | Core Language Is Python 3.12 With the Standard Library for the Slice | Superseded by 0035 | yes |
| [0028](0028-releases-from-ci-with-checksums-and-notarization.md) | Releases Come From CI With Checksums and Notarization Rules | Proposed | partial |
| [0029](0029-init-assesses-the-project-and-gates-every-run.md) | `init` Assesses the Project and Gates Every Run | Proposed | partial |
| [0030](0030-config-file-and-schema.md) | Config File and Schema | Proposed | partial |
| [0031](0031-config-command-and-framework-installer.md) | `config` Command and Framework Installer | Proposed | partial |
| [0032](0032-durable-links-tags-post-merge-links-and-attachments.md) | Durable Links With Tags, Post-Merge Links and Attachments | Proposed | later |
| [0033](0033-debugging-with-claude-and-the-run-trace.md) | Debugging With Claude and the Run Trace | Proposed | later |
| [0034](0034-jira-youtrack-and-claude-desktop-wait-for-evidence.md) | Jira, YouTrack and Claude Desktop Wait for Evidence | Proposed | later |
| [0035](0035-core-language-is-go-full-switch-now.md) | Core Language Is Go, Full Switch Now | Proposed | yes |
| [0036](0036-bigger-changes-need-an-approved-adr.md) | Bigger Changes Need an Approved ADR First | Proposed | yes |
| [0037](0037-go-core-uses-golang-org-x-text.md) | The Go Core Uses `golang.org/x/text` | Proposed | yes |
| [0038](0038-config-regexes-use-a-stated-common-subset.md) | Config Regexes Use a Stated Common Subset | Proposed | yes |
| [0039](0039-youtrack-tracker-adapter-ahead-of-the-slice.md) | YouTrack Tracker Adapter Built Ahead of the Slice | Proposed | partial |
| [0040](0040-guard-rules-where-the-design-is-silent.md) | Guard Rules Where the Design Is Silent | Proposed | yes |
| [0041](0041-a-stop-survives-changed-or-deleted-comments.md) | A Stop Survives Changed or Deleted Comments | Proposed | yes |
| [0042](0042-the-failure-job-counts-only-results-of-its-own-run.md) | The Failure Job Counts Only Results of Its Own Run | Proposed | yes |
| [0043](0043-reject-two-regex-forms-the-engines-read-differently.md) | Reject Two More Regex Forms That the Engines Read Differently | Accepted | yes |
| [0044](0044-the-proxy-forwards-only-inline-sources.md) | The Proxy Forwards Only Inline Sources | Accepted | yes |
| [0045](0045-the-export-and-the-patch-hold-no-git-folder.md) | The Export and the Patch Step Allow No Git Folder | Accepted | yes |
| [0046](0046-a-copied-section-holds-only-safe-images.md) | A Copied Ticket Section Holds Only Safe Images | Accepted | yes |
| [0047](0047-a-crashed-run-always-records-a-stop.md) | A Run That Crashes After the Guard Decided Records a Stop | Accepted | yes |
| [0048](0048-publish-needs-a-passed-check-and-test.md) | Publish Runs Only After a Passed Check and Test | Accepted | yes |
| [0049](0049-the-checks-read-a-patch-as-git-does.md) | The Checks Read a Patch as Git Does | Accepted | yes |
| [0050](0050-the-patch-parser-takes-only-what-git-diff-writes.md) | The Patch Parser Takes Only What `git diff` Writes | Accepted | yes |
| [0051](0051-an-applied-patch-keeps-every-line.md) | An Applied Patch Keeps Every Line | Accepted | yes |
| [0052](0052-a-check-off-keeps-its-line-in-place.md) | A Check-Off Keeps Its Line in Place | Accepted | yes |
| [0053](0053-init-refuses-a-committed-config-it-cannot-read.md) | `init` Refuses a Committed Config It Cannot Read | Accepted | yes |
| [0054](0054-factory-workflows-must-match-the-shipped-templates.md) | The Factory Workflows Must Match the Shipped Templates | Accepted | yes |
| [0055](0055-doctor-reads-codeowners-as-github-does.md) | `doctor` Reads CODEOWNERS as GitHub Does | Accepted | yes |
| [0056](0056-repo-text-is-escaped-where-people-read-it.md) | Repo Text Is Escaped Where People Read It | Accepted | yes |
| [0057](0057-a-linked-claude-folder-fails-the-config-scan.md) | A Linked `.claude` Folder Fails the Config Scan | Accepted | yes |
| [0058](0058-the-repo-listing-has-limits.md) | The Repo Listing Has Limits | Accepted | yes |
| [0059](0059-releases-are-built-in-ci-from-a-tag-and-python-goes.md) | Releases Are Built in CI From a Tag, and Python Goes | Accepted | yes |
| [0060](0060-the-factory-pins-the-proxy-image.md) | The Factory Pins the Proxy Image and Projects Build the Other Two | Proposed | yes |
| [0061](0061-only-files-and-folders-leave-a-job-that-ran-a-container.md) | Only Files and Folders Leave a Job That Ran a Container | Proposed | yes |
