"""`factory doctor` (13.3): a deterministic, read-only setup check.

No harness call, no write. Reads committed files as Git blobs. Checks what
it can from the repo alone; every check that needs the host or tracker API
fails as "cannot verify here", since 13.3 says a check doctor cannot verify
fails. Exit 0 when all pass, 3 when any fails.
"""

from __future__ import annotations

import fnmatch
from dataclasses import dataclass
from pathlib import Path

from factory import assess, config, dod, shipped, workflow
from factory.exits import Exit
from factory.paths import printable
from factory.repoblob import Blobs

CODEOWNERS = (".github/CODEOWNERS", "CODEOWNERS", "docs/CODEOWNERS")
WORKFLOWS = (".github/workflows/factory.yml", ".github/workflows/factory-events.yml")
# What CODEOWNERS must cover (13.1): code, the factory folder, CI files, and itself.
MUST_OWN = ("src/example.txt", ".factory/config.json", ".github/workflows/factory.yml")

HOST_ONLY = (
    "Required factory status, project checks and code-owner review on the default branch",
    "No repo or org secrets outside default-branch-only environments; read-only default workflow token",
    "Stale-approval dismissal and approval of the most recent push",
    "Egress from the agent, test and project jobs on factory branches is closed, behind the proxy",
    "Each spec and plan approver has triage access",
    "The bot ID matches the tracker's whoami",
    "Harness and framework versions in the images match the pins",
)


@dataclass(frozen=True)
class Result:
    ok: bool
    check: str
    detail: str = ""


def _owner_matches(pattern: str, path: str) -> bool:
    """CODEOWNERS patterns, gitignore-like, simplified and fail-closed."""
    anchored = pattern.startswith("/")
    pat = pattern.lstrip("/")
    if pat.endswith("/"):
        pat += "**"
    if pat in ("*", "**"):
        return True
    candidates = [path] if anchored or "/" in pat.rstrip("*") else [path] + [path.split("/", i)[-1]
                                                                            for i in range(1, path.count("/") + 1)]
    for cand in candidates:
        if fnmatch.fnmatchcase(cand, pat) or (pat.endswith("/**") and cand.startswith(pat[:-2])):
            return True
    return False


def codeowners_cover(text: str, path: str) -> bool:
    """The last matching line wins; it must name at least one owner."""
    owners = None
    for line in text.splitlines():
        line = line.split("#", 1)[0].strip()
        if not line:
            continue
        parts = line.split()
        if _owner_matches(parts[0], path):
            owners = parts[1:]
    return bool(owners)


def checks(repo: Path) -> list[Result]:
    out: list[Result] = []
    with Blobs(repo) as blobs:
        found, cfg, refusal = blobs.committed_json(config.CONFIG_REL.as_posix())
        if refusal:
            out.append(Result(False, "config", refusal.replace("the committed config is not JSON", "not JSON")))
        elif not found:
            out.append(Result(False, "config", "no committed .factory/config.json"))
        if cfg is not None:
            report = config.validate(cfg)
            out.append(Result(not report.problems, "config schema",
                              "; ".join(f"{p.path}: {p.message}" for p in report.problems[:5])))
            eff, _ = config.effective(cfg) if not report.problems else (None, None)
            if eff is not None:
                present = eff.get("forbidden_flags") and eff.get("forbidden_env") is not None
                out.append(Result(bool(present), "forbidden lists present"))
                gates = cfg.get("gates") or {}
                missing = [k for k in ("spec_approvers", "plan_approvers") if not gates.get(k)]
                out.append(Result(not missing, "spec and plan approvers set", ", ".join(missing)))
            out.append(Result(cfg.get("enabled") is True, "enabled", "enabled is not true"
                              if cfg.get("enabled") is not True else ""))

        # 13.8 on the committed files.
        missing = []
        if cfg is None or "init" not in cfg:
            missing.append("init block")
        if cfg is not None and config.validate(cfg).nulls:
            missing.append("null values: " + ", ".join(config.validate(cfg).nulls[:5]))
        if blobs.read(config.ASSESSMENT_REL.as_posix()) is None:
            missing.append(".factory/assessment.md")
        out.append(Result(not missing, "init completed (13.8)", "; ".join(missing)))
        if cfg is not None:
            found = assess.blockers(assess.assess(blobs, cfg))
            out.append(Result(not found, "no assessment blocker (13.6)", "; ".join(f.text for f in found[:3])))

        # Definition-of-done files (7.9).
        bad = []
        for name in shipped.DOD_FILES:
            body = blobs.read_text(f".factory/dod/{name}")
            if body is None:
                bad.append(f"{name} missing")
                continue
            try:
                dod.parse(body)
            except dod.DodError as exc:
                bad.append(f"{name}: {exc}")
        out.append(Result(not bad, "definition-of-done files", "; ".join(bad[:5])))

        # CODEOWNERS on the default branch (13.1).
        owners_text = next((t for t in (blobs.read_text(p) for p in CODEOWNERS) if t is not None), None)
        if owners_text is None:
            out.append(Result(False, "CODEOWNERS", "no CODEOWNERS file"))
        else:
            own_path = next(p for p in CODEOWNERS if blobs.read(p) is not None)
            uncovered = [p for p in (*MUST_OWN, own_path) if not codeowners_cover(owners_text, p)]
            out.append(Result(not uncovered, "CODEOWNERS covers code, .factory/, CI files and itself",
                              ", ".join(uncovered)))

        # Workflow files (text lint). The events workflow turns GitHub issue
        # events into runs; YouTrack runs start by hand, so it has none.
        github_tickets = not isinstance(cfg, dict) or (cfg.get("tracker") or {}).get("type") != "youtrack"
        for wf in WORKFLOWS if github_tickets else WORKFLOWS[:1]:
            body = blobs.read_text(wf)
            if body is None:
                out.append(Result(False, f"workflow {wf}", "missing"))
                continue
            lint = workflow.lint(body, factory_workflow=wf.endswith("/factory.yml"))
            out.append(Result(not lint.failures, f"workflow {wf}", "; ".join(lint.failures[:5])))
            for w in lint.warnings:
                out.append(Result(True, f"workflow {wf}", f"warning: {w}"))

    for item in HOST_ONLY:
        if not github_tickets and "triage access" in item:
            continue  # approvers are YouTrack users; repo roles do not apply
        out.append(Result(False, item, "cannot verify here: needs the host or tracker API (13.3)"))
    return out


def run(repo: Path, out) -> Exit:
    results = checks(repo)
    for r in results:
        line = f"{r.check}" + (f": {r.detail}" if r.detail else "")
        out.write(f"{'ok  ' if r.ok else 'FAIL'}  {printable(line)}\n")
    failed = sum(not r.ok for r in results)
    out.write(f"{failed} check(s) failed.\n" if failed else "All checks passed.\n")
    return Exit.CHECK_FAILED if failed else Exit.OK
