Follow-up for: GH-68 — https://github.com/atra-consulting/ksilz-atra-agent-factory/issues/68
Branch: gh-68-stop-survives-comment-changes
PR: none

Blocker:
  Reason: unexpected-pause
  Step: 8.1
  Details: ADR-0041 is Proposed and needs a person's approval before implementation (ADR-0036, AGENTS.md). No code changed.
  Attempted: Wrote the specification, ADR-0041 and the plan. One security review of the ADR; the decision was rewritten from its findings and not reviewed again.

Run unattended via /bpf-do-fully-automatic. Run key: GH-68.

## Next

1. GitHub label rename and delete: tested, see ADR-0041. YouTrack rename: not tested.
2. Approve or change ADR-0041 (`docs/adr/0041-a-stop-survives-changed-or-deleted-comments.md`).
3. Implement `docs/plans/PLAN-GH-68-STOP-BYPASS.md`.
