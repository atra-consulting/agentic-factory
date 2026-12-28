"""`factory doctor` (13.3): a deterministic, read-only setup check.

No harness call, no write. Reads committed files as Git blobs. Checks what
it can from the repo alone; every check that needs the host or tracker API
fails as "cannot verify here", since 13.3 says a check doctor cannot verify
fails. Exit 0 when all pass, 3 when any fails.
"""

from __future__ import annotations

import re
import unicodedata
from dataclasses import dataclass
from pathlib import Path

from factory import assess, config, dod, paths, shipped, workflow
from factory.exits import Exit
from factory.paths import printable
from factory.repoblob import MAX_BLOB, Blobs

CODEOWNERS = (".github/CODEOWNERS", "CODEOWNERS", "docs/CODEOWNERS")
WORKFLOWS = (".github/workflows/factory.yml", ".github/workflows/factory-events.yml")
# What CODEOWNERS must cover (13.1): code, the factory folder and CI files. Then
# itself, and every committed file of those kinds.
MUST_OWN = ("src/example.txt", "src/a/example.txt", ".factory/config.json", ".factory/dod/build.md", *WORKFLOWS)
_OWNER = re.compile(r"@[A-Za-z0-9][A-Za-z0-9_-]*|@[A-Za-z0-9][A-Za-z0-9-]*/[A-Za-z0-9._-]+"
                    r"|[A-Za-z0-9._%+-]+@[A-Za-z0-9.-]+\.[A-Za-z]{2,}")
_ODD = ("Cc", "Zs", "Zl", "Zp")  # control and whitespace characters
MAX_STEPS = 500_000_000  # work of the CODEOWNERS matcher (ADR-0055)
_TOO_MUCH = f"more than {MAX_STEPS} matching steps"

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


@dataclass(frozen=True)
class Rule:
    """One CODEOWNERS line: the pattern's parts, and whether it names owners."""
    parts: tuple[str, ...]
    folder_only: bool
    owned: bool
    wild: bool  # the last part has `*` or `?`; found once, not at each match


def codeowners_rules(text: str) -> list[Rule]:
    """CODEOWNERS as GitHub reads it (ADR-0055). Unclear syntax raises."""
    rules = []
    for number, line in enumerate(text.split("\n"), 1):
        code = line.removesuffix("\r").split("#", 1)[0]
        if any(ch in "![\\" or ch not in " \t" and unicodedata.category(ch) in _ODD for ch in code):
            raise ValueError(f"line {number} is not supported")
        words = [w for w in code.replace("\t", " ").split(" ") if w]
        if not words:
            continue
        pattern, owners = words[0], words[1:]
        parts = pattern.removeprefix("/").removesuffix("/").split("/")
        if any(part == "" or "**" in part and part != "**" for part in parts):
            raise ValueError(f"line {number} is not supported")
        if not pattern.startswith("/") and len(parts) == 1:
            parts.insert(0, "**")  # no leading or inner slash: at any depth
        owned = bool(owners) and all(_OWNER.fullmatch(o) for o in owners)
        rules.append(Rule(tuple(parts), pattern.endswith("/"), owned, "*" in parts[-1] or "?" in parts[-1]))
    return rules


def _segment_matches(pattern: str, name: str, left: list[int]) -> bool:
    """`*` and `?` inside one path part. Goes back to the last `*` only. Each
    turn costs one step of `left`."""
    i = j = mark = 0
    star = -1
    steps = left[0]
    while j < len(name):
        steps -= 1
        if steps < 0:
            raise ValueError(_TOO_MUCH)
        if i < len(pattern) and pattern[i] == "*":
            star, mark, i = i, j, i + 1
        elif i < len(pattern) and pattern[i] in ("?", name[j]):
            i, j = i + 1, j + 1
        elif star >= 0:
            i, mark = star + 1, mark + 1
            j = mark
        else:
            left[0] = steps
            return False
    left[0] = steps
    while i < len(pattern) and pattern[i] == "*":
        i += 1
    return i == len(pattern)


def _rule_matches(rule: Rule, names: list[str], left: list[int]) -> bool:
    ends = {0}  # how many leading path parts the pattern parts so far can cover
    for i, part in enumerate(rule.parts):
        if not ends:
            return False
        left[0] -= len(names)  # a pattern part walked over the path
        if left[0] < 0:
            raise ValueError(_TOO_MUCH)
        if part == "**":  # at the end it needs at least one part
            ends = set(range(min(ends) + (i == len(rule.parts) - 1), len(names) + 1))
        else:
            ends = {k + 1 for k in ends if k < len(names) and _segment_matches(part, names[k], left)}
    if rule.folder_only:
        return any(k < len(names) for k in ends)
    if rule.owned and rule.wild:
        return len(names) in ends  # a wildcard names files; without owner, folders too
    return bool(ends)


def _covered(rules: list[Rule], path: str, left: list[int]) -> bool:
    """The last matching line wins; it must name an owner."""
    names = path.split("/")
    return next((rule.owned for rule in reversed(rules) if _rule_matches(rule, names, left)), False)


def codeowners_cover(text: str, path: str) -> bool:
    return _covered(codeowners_rules(text), path, [MAX_STEPS])


def _codeowners(blobs: Blobs, cfg, problems) -> Result:
    """CODEOWNERS on the default branch (13.1). The first one there counts."""
    own = next((p for p in CODEOWNERS if p in blobs.index), None)
    if own is None:
        return Result(False, "CODEOWNERS", "no CODEOWNERS file")
    check = "CODEOWNERS covers code, .factory/, CI files and itself"
    text = blobs.read_text(own)
    if text is None:
        return Result(False, check, f"{own} is not a UTF-8 file of at most {MAX_BLOB} bytes")
    if any(p.path.split("[")[0].split(".")[0] == "build_paths" for p in problems):
        return Result(False, check, "build_paths is not valid")
    build = [paths.compile_path_regex(p) for p in (cfg or {}).get("build_paths") or ()]
    built = blobs.build_matches([e.path for e in blobs.entries], lambda name: paths.matches_any(name, build))
    committed = [e.path for e in blobs.entries
                 if e.path.startswith((".factory/", ".github/workflows/")) or e.path in built]
    uncovered, left = [], [MAX_STEPS]  # one budget for the whole row
    try:
        rules = codeowners_rules(text)
        for path in dict.fromkeys((*MUST_OWN, own, *committed)):
            if not _covered(rules, path, left):
                uncovered.append(path)
                if len(uncovered) == 5:
                    break
    except ValueError as exc:
        return Result(False, check, f"{own}: {exc}")
    return Result(not uncovered, check, ", ".join(uncovered))


def _shaped(cfg: dict) -> dict:
    """The config without sections of the wrong type, which the assessment
    cannot read. The schema row reports them."""
    out = {k: v for k, v in cfg.items()
           if not (k in ("tracker", "git_host", "harness") and v and not isinstance(v, dict))
           and not (k == "build_paths" and v and not isinstance(v, list))}
    tracker = out.get("tracker")
    if tracker and not isinstance(tracker.get("comment_authors") or [], list):
        out["tracker"] = {k: v for k, v in tracker.items() if k != "comment_authors"}
    return out


def checks(repo: Path) -> list[Result]:
    out: list[Result] = []
    job_minutes = None  # known only from a config that passes the schema
    with Blobs(repo) as blobs:
        found, cfg, refusal = blobs.committed_json(config.CONFIG_REL.as_posix())
        if refusal:
            out.append(Result(False, "config", refusal.replace("the committed config is not JSON", "not JSON")))
        elif not found:
            out.append(Result(False, "config", "no committed .factory/config.json"))
        elif not isinstance(cfg, dict):
            out.append(Result(False, "config", "not a JSON object"))
            cfg = None
        if cfg is not None:
            report = config.validate(cfg)
            out.append(Result(not report.problems, "config schema",
                              "; ".join(f"{p.path}: {p.message}" for p in report.problems[:5])))
            eff, _ = config.effective(cfg) if not report.problems else (None, None)
            if eff is not None:
                job_minutes = str(eff["caps"]["step_minutes"] + workflow.JOB_MARGIN)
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
            found = assess.blockers(assess.assess(blobs, _shaped(cfg)))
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

        out.append(_codeowners(blobs, cfg, report.problems if cfg is not None else ()))

        # Workflow files: the shipped template (ADR-0054), then the text lint.
        # The events workflow turns GitHub issue events into runs; YouTrack runs
        # start by hand, so it needs none. One that is there runs all the same.
        github_tickets = not isinstance(cfg, dict) or (_shaped(cfg).get("tracker") or {}).get("type") != "youtrack"
        for wf in WORKFLOWS:
            if wf != WORKFLOWS[0] and not github_tickets and wf not in blobs.index:
                continue
            body = blobs.read_text(wf)
            if body is None:
                out.append(Result(False, f"workflow {wf}", "missing"))
                continue
            name = wf.rsplit("/", 1)[-1]
            failures = []
            if name == "factory.yml" and job_minutes is None:
                failures.append("the job limit needs a config that passes the schema")
            line = workflow.first_mismatch(name, body, job_minutes)
            if line is not None:
                failures.insert(0, f"line {line} differs from the shipped template")
            lint = workflow.lint(body, factory_workflow=name == "factory.yml")
            failures += lint.failures
            out.append(Result(not failures, f"workflow {wf}", "; ".join(failures[:5])))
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
