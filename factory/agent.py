"""`factory agent` (6.1, 6.7, 9.1): run the harness on a throwaway export.

Steps: check the env, unpack `in/base.tar` into a fresh folder, record a
baseline in a Git folder outside the export, run the phase's prompts, then
write `out/patch` (binary Git diff against the baseline), `out/result.json`
and `out/harness.json`. Holds only the model token.

The slice runs intent, spec, plan and build. Refine and test come later.

The intent run (7.7) gets no code and writes no file. It finds the intent
section in the ticket (`intake`) and, if that passes, makes one read-only
model call with no tools. It writes an `assess` result and an empty patch.
Publish copies the section; the model never writes it.
"""

from __future__ import annotations

import math
import os
import re
import shutil
import subprocess
import tempfile
import time
from pathlib import Path
from typing import Any, Callable, Mapping

from factory import config, dod, envcheck, intake, jsonio, prompt, runfiles
from factory.export import Git, check_no_git, unpack
from factory.exits import Exit, FactoryExit
from factory.harness import claude_code

PHASE_MODE = {"spec": ("plan", "spec_prompts", "plan_tools"),
              "plan": ("plan", "plan_prompts", "plan_tools"),
              "build": ("build", "build_prompts", "build_tools")}
MODEL_URL = re.compile(r"https?://[a-z0-9.-]{1,253}(:[0-9]{1,5})?/?")

# 12.5: egress counts as open until `doctor` can prove it closed (step 10).
# So build runs get no shell tool, and other runs only exact argv entries.
EGRESS_CLOSED = False


def _fail(code: Exit, message: str) -> FactoryExit:
    return FactoryExit(code, message)


# --- the step ----------------------------------------------------------------------

def _load(path: Path, check: Callable[[Any], list[str]], name: str) -> dict:
    try:
        doc = jsonio.load_file(path)
    except (OSError, jsonio.StrictJSONError) as exc:
        raise _fail(Exit.CRASH, f"{name}: {exc}") from None
    problems = check(doc)
    if problems:
        raise _fail(Exit.CRASH, f"{name}: " + "; ".join(problems[:5]))
    return doc


def run(cfg_raw: Any, repo: Path, workdir: Path, environ: Mapping[str, str],
        harness_run=claude_code.run, git_runner=subprocess.run, harness_version=claude_code.version,
        log: Callable[[str], None] = lambda line: None) -> Exit:
    problems = envcheck.check_job_env("agent", environ)
    if problems:
        more = f"; and {len(problems) - 5} more" if len(problems) > 5 else ""
        raise _fail(Exit.CRASH, "environment refused: " + "; ".join(problems[:5]) + more)
    token = environ.get("FACTORY_MODEL_TOKEN")
    if not token:
        raise _fail(Exit.CRASH, "FACTORY_MODEL_TOKEN is not set")
    model_url = environ.get("FACTORY_MODEL_URL") or None
    if model_url is not None and not MODEL_URL.fullmatch(model_url):
        raise _fail(Exit.CRASH, "FACTORY_MODEL_URL must be http(s)://host[:port] with no path")

    report = config.validate(cfg_raw, repo)
    if report.problems:
        raise _fail(Exit.CONFIG_INVALID, f"config invalid: {len(report.problems)} problem(s)")
    cfg, _ = config.effective(cfg_raw)
    if cfg["harness"]["type"] != "claude-code":
        raise _fail(Exit.CONFIG_INVALID, "the first slice runs Claude Code only")

    indir, outdir = workdir / "in", workdir / "out"
    guard = _load(indir / "guard.json", runfiles.validate_guard, "in/guard.json")
    phase = guard["phase"]
    if phase not in PHASE_MODE and phase != "intent":
        raise _fail(Exit.CRASH, f"factory agent: the {phase} phase is not built yet")
    ticket = _load(indir / "ticket.json", runfiles.validate_ticket, "in/ticket.json")
    comments = _load(indir / "comments.json", runfiles.validate_comments, "in/comments.json")
    if ticket["key"] != guard["key"] or comments["key"] != guard["key"] or comments["phase"] != phase:
        raise _fail(Exit.CRASH, "in/ files belong to different runs")
    if ticket["tickethash"] != guard["tickethash"]:
        raise _fail(Exit.CHECK_FAILED, "ticket_changed: in/ticket.json differs from in/guard.json")

    framework = guard["framework"]
    block_cfg = cfg["frameworks"][framework]
    if phase == "intent":
        return _run_intent(cfg, repo, workdir, environ, ticket, block_cfg, framework, token, model_url,
                           harness_run, harness_version, log)
    mode, prompts_key, tools_key = PHASE_MODE[phase]
    change = guard["change"]
    plan = claude_code.map_tools(block_cfg[tools_key], change, mode, EGRESS_CLOSED)
    for entry in plan.dropped:
        log(f"tool entry dropped while egress is open (12.5): {entry}")
    caps = cfg["caps"]
    block = prompt.ticket_block(ticket, comments, phase, caps)
    templates = list(block_cfg[prompts_key])
    if not templates:
        raise _fail(Exit.CONFIG_INVALID, f"frameworks.{framework}.{prompts_key} is empty")

    outdir.mkdir(parents=True, exist_ok=True)
    scratch = Path(tempfile.mkdtemp(prefix="factory-agent-", dir=workdir))
    try:
        export, gitdir, home = scratch / "export", scratch / "git", scratch / "home"
        for d in (export, home):
            d.mkdir()
        files = unpack(indir / "base.tar", export)
        log(f"export: {files} entries")
        child = envcheck.child_env(environ)
        git = Git(gitdir, export, home, child.get("PATH", os.defpath), git_runner)
        tree = git.baseline()

        env = claude_code.build_env(child, str(home), token, model_url, block_cfg.get("env", {}),
                                    cfg.get("forbidden_env", {}) | block_cfg.get("forbidden_env", {}), framework)
        got = harness_version(env)
        if got != cfg["harness"]["version"]:
            log(f"warning: Claude Code {got} differs from the pinned {cfg['harness']['version']}")
        schema = prompt.result_schema(phase, caps["max_question_chars"])
        deadline = time.monotonic() + int(caps["step_minutes"]) * 60  # all calls share it (ADR-0047)
        calls = []
        last = None
        for i, template in enumerate(templates):
            final = i == len(templates) - 1
            text = prompt.render(template, block, change)
            if final:
                done = {"spec": "spec", "plan": "plan", "build": "build"}[phase]
                text += prompt.RESULT_INSTRUCTION.replace("{done}", done)
            cmd = claude_code.build_command(plan, cfg["harness"]["model"], schema if final else None,
                                            _flags(cfg))
            left = math.ceil(deadline - time.monotonic())
            if left <= 0:
                raise _fail(Exit.CRASH, "the harness ran past the step time limit")
            last = harness_run(cmd, text, str(export), env, left)
            calls.append(last.record())
            log(f"harness call {i + 1}/{len(templates)}: exit {last.exit_code}, "
                f"{last.turns} turns, {len(last.denials)} denials")
            if last.is_error and not final:
                break
        try:
            check_no_git(export)  # ADR-0045: before Git reads the tree again
        except FactoryExit as exc:
            refused, patch = exc, None
        else:
            refused, patch = None, git.patch(tree)

        harness_doc = {"version": 1, "harness": "claude-code", "harness_version": got,
                       "tested_version": claude_code.TESTED_VERSION, "mode": mode,
                       "tools": list(plan.allowed), "dropped_tools": list(plan.dropped), "calls": calls}
        _write(outdir / "harness.json", jsonio.dumps(harness_doc).encode("utf-8"))
        if refused is not None:
            raise refused
        _write(outdir / "patch", patch)
        if last is None or last.is_error:
            raise _fail(Exit.CHECK_FAILED, "the harness call failed")
        result = prompt.result_doc(last.structured, phase, change)
        _write(outdir / "result.json", jsonio.dumps(result).encode("utf-8"))
    finally:
        shutil.rmtree(scratch, ignore_errors=True)
    return Exit.OK


def _flags(cfg: dict) -> list:
    """The flags the project forbids for the running harness."""
    return cfg.get("forbidden_flags", {}).get("claude-code", [])


def _run_intent(cfg: dict, repo: Path, workdir: Path, environ: Mapping[str, str], ticket: dict, block_cfg: dict,
                framework: str, token: str, model_url: str | None, harness_run, harness_version, log) -> Exit:
    outdir = workdir / "out"
    outdir.mkdir(parents=True, exist_ok=True)
    heading, cap = cfg["intake"]["intent_heading"], int(cfg["caps"]["max_intent_chars"])
    section, reason = intake.extract(ticket["body"], heading, cap)
    calls: list[dict] = []
    got = None
    if reason is not None:
        log(f"intent section: {reason}")
        result = {"version": 1, "kind": "assess", "verdict": "not_ready",
                  "reasons": [intake.reason_text(reason, heading, cap)], "reason_ids": [reason]}
    else:
        dod_text, failed = intent_auto_lines(repo, section, block_cfg["intent_file"])
        if failed:
            log("intent definition of done: " + "; ".join(failed))
            result = {"version": 1, "kind": "assess", "verdict": "not_ready",
                      "reasons": [f"The intent fails the definition of done, {f}." for f in failed[:10]],
                      "reason_ids": ["intent_dod_failed"]}
            return _finish_intent(outdir, result, calls, got)
        scratch = Path(tempfile.mkdtemp(prefix="factory-intent-", dir=workdir))
        try:
            home, cwd = scratch / "home", scratch / "empty"
            home.mkdir()
            cwd.mkdir()
            child = envcheck.child_env(environ)
            env = claude_code.build_env(child, str(home), token, model_url, block_cfg.get("env", {}),
                                        cfg.get("forbidden_env", {}) | block_cfg.get("forbidden_env", {}), framework)
            got = harness_version(env)
            if got != cfg["harness"]["version"]:
                log(f"warning: Claude Code {got} differs from the pinned {cfg['harness']['version']}")
            plan = claude_code.map_tools((), "", "read_only", EGRESS_CLOSED)
            schema = prompt.assess_schema(cfg["caps"]["max_question_chars"])
            cmd = claude_code.build_command(plan, cfg["harness"]["model"], schema, _flags(cfg))
            run = harness_run(cmd, prompt.intent_review_prompt(section, dod_text), str(cwd), env,
                              int(cfg["caps"]["step_minutes"]) * 60)
            calls.append(run.record())
            log(f"intent review: exit {run.exit_code}, {run.turns} turns")
            ph = cfg["phases"].get("intent", {})
            result = prompt.assess_doc(None if run.is_error else run.structured, int(ph.get("max_questions", 0)),
                                       ph.get("eagerness", "never") != "never")
        finally:
            shutil.rmtree(scratch, ignore_errors=True)
    return _finish_intent(outdir, result, calls, got)


def intent_auto_lines(repo: Path, section: str, intent_file: str) -> tuple[str, list[str]]:
    """The intent DoD file from the default-branch checkout, and its failed `[auto]` lines."""
    try:
        dod_text = (repo / ".factory" / "dod" / "intent.md").read_text(encoding="utf-8")
        lines = dod.parse(dod_text)
    except (OSError, UnicodeDecodeError, ValueError) as exc:
        raise _fail(Exit.CONFIG_INVALID, f".factory/dod/intent.md: {exc}") from None
    return dod_text, dod.evaluate_auto(lines, section, {intent_file})


def _finish_intent(outdir: Path, result: dict, calls: list, got: str | None) -> Exit:
    harness_doc = {"version": 1, "harness": "claude-code", "harness_version": got,
                   "tested_version": claude_code.TESTED_VERSION, "mode": "read_only",
                   "tools": [], "dropped_tools": [], "calls": calls}
    _write(outdir / "harness.json", jsonio.dumps(harness_doc).encode("utf-8"))
    _write(outdir / "patch", b"")
    _write(outdir / "result.json", jsonio.dumps(result).encode("utf-8"))
    return Exit.OK


def _write(path: Path, data: bytes) -> None:
    tmp = path.with_name(f".{path.name}.tmp")
    with open(tmp, "wb") as fh:
        fh.write(data)
    os.replace(tmp, path)
