"""`factory agent` (6.1, 6.7, 9.1): run the harness on a throwaway export.

Steps: check the env, unpack `in/base.tar` into a fresh folder, record a
baseline in a Git folder outside the export, run the phase's prompts, then
write `out/patch` (binary Git diff against the baseline), `out/result.json`
and `out/harness.json`. Holds only the model token.

The slice runs spec, plan and build. Refine, intent (the 7.7 model check)
and test come later.
"""

from __future__ import annotations

import os
import re
import shutil
import subprocess
import tarfile
import tempfile
from pathlib import Path, PurePosixPath
from typing import Any, Callable, Mapping

from factory import config, envcheck, jsonio, prompt, runfiles
from factory.exits import Exit, FactoryExit
from factory.harness import claude_code

PHASE_MODE = {"spec": ("plan", "spec_prompts", "plan_tools"),
              "plan": ("plan", "plan_prompts", "plan_tools"),
              "build": ("build", "build_prompts", "build_tools")}
MODEL_URL = re.compile(r"https?://[a-z0-9.-]{1,253}(:[0-9]{1,5})?/?")
MAX_EXPORT_BYTES = 2_000_000_000
MAX_EXPORT_FILES = 200_000

# 12.5: egress counts as open until `doctor` can prove it closed (step 10).
# So build runs get no shell tool, and other runs only exact argv entries.
EGRESS_CLOSED = False


def _fail(code: Exit, message: str) -> FactoryExit:
    return FactoryExit(code, message)


# --- export ------------------------------------------------------------------------

def unpack(tar_path: Path, dest: Path) -> int:
    """Unpack a GitHub tarball, dropping its one top folder. Returns the file count.

    Refuses absolute paths, `..`, links that leave the export, device files and
    anything outside the top folder (tarfile's `data` filter plus own checks).
    """
    count = 0
    total = 0
    top: str | None = None
    try:
        with tarfile.open(tar_path, "r:") as tar:
            members = []
            for m in tar:
                if m.type == tarfile.XGLTYPE or m.name == "pax_global_header":
                    continue
                parts = PurePosixPath(m.name).parts
                if not parts or m.name.startswith("/") or ".." in parts:
                    raise _fail(Exit.CHECK_FAILED, f"in/base.tar: bad path {m.name!r}")
                if top is None:
                    top = parts[0]
                if parts[0] != top:
                    raise _fail(Exit.CHECK_FAILED, "in/base.tar: more than one top folder")
                if len(parts) == 1:
                    continue  # the top folder itself
                if not (m.isfile() or m.isdir() or m.issym()):
                    raise _fail(Exit.CHECK_FAILED, f"in/base.tar: unsupported entry {m.name!r}")
                count += 1
                total += max(m.size, 0)
                if count > MAX_EXPORT_FILES or total > MAX_EXPORT_BYTES:
                    raise _fail(Exit.CHECK_FAILED, "in/base.tar: too large")
                m.name = "/".join(parts[1:])
                members.append(m)
            tar.extractall(dest, members=members, filter="data")
    except tarfile.TarError as exc:
        raise _fail(Exit.CHECK_FAILED, f"in/base.tar: {exc}") from None
    return count


# --- baseline and patch ------------------------------------------------------------

class Git:
    """Git with an outside Git folder and no user, system or repo config."""

    def __init__(self, gitdir: Path, worktree: Path, home: Path, path_env: str, runner=subprocess.run):
        self.env = {"PATH": path_env, "HOME": str(home), "GIT_DIR": str(gitdir), "GIT_WORK_TREE": str(worktree),
                    "GIT_CONFIG_NOSYSTEM": "1", "GIT_CONFIG_GLOBAL": os.devnull, "LC_ALL": "C"}
        self.worktree = worktree
        self.runner = runner

    def __call__(self, *args: str) -> bytes:
        cmd = ["git", "-c", f"core.hooksPath={os.devnull}", "-c", "core.autocrlf=false", "-c", "core.fsmonitor=false",
               "-c", f"core.excludesFile={os.devnull}", "-c", "core.quotepath=false", *args]
        proc = self.runner(cmd, cwd=self.worktree, env=self.env, capture_output=True, check=False)
        if proc.returncode != 0:
            raise _fail(Exit.CRASH, f"git {args[0]} failed: {proc.stderr.decode('utf-8', 'replace').strip()[:300]}")
        return proc.stdout

    def baseline(self) -> str:
        self("init", "-q")
        self("add", "-A", "--force")  # every exported file is tracked, ignored or not
        return self("write-tree").decode().strip()

    def patch(self, tree: str) -> bytes:
        self("add", "-A")  # new files follow the repo's .gitignore, as a commit would
        return self("diff", "--cached", "--binary", "--full-index", "--no-renames", "--no-ext-diff",
                    "--no-textconv", tree)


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
    if phase not in PHASE_MODE:
        raise _fail(Exit.CRASH, f"factory agent: the {phase} phase is not built yet")
    ticket = _load(indir / "ticket.json", runfiles.validate_ticket, "in/ticket.json")
    comments = _load(indir / "comments.json", runfiles.validate_comments, "in/comments.json")
    if ticket["key"] != guard["key"] or comments["key"] != guard["key"] or comments["phase"] != phase:
        raise _fail(Exit.CRASH, "in/ files belong to different runs")
    if ticket["tickethash"] != guard["tickethash"]:
        raise _fail(Exit.CHECK_FAILED, "ticket_changed: in/ticket.json differs from in/guard.json")

    framework = guard["framework"]
    block_cfg = cfg["frameworks"][framework]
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
                                    cfg.get("forbidden_env", {}) | block_cfg.get("forbidden_env", {}))
        got = harness_version(env)
        if got != cfg["harness"]["version"]:
            log(f"warning: Claude Code {got} differs from the pinned {cfg['harness']['version']}")
        schema = prompt.result_schema(phase, caps["max_question_chars"])
        timeout = int(caps["step_minutes"]) * 60
        calls = []
        last = None
        for i, template in enumerate(templates):
            final = i == len(templates) - 1
            text = prompt.render(template, block, change)
            if final:
                done = {"spec": "spec", "plan": "plan", "build": "build"}[phase]
                text += prompt.RESULT_INSTRUCTION.replace("{done}", done)
            cmd = claude_code.build_command(plan, cfg["harness"]["model"], schema if final else None,
                                            cfg.get("forbidden_flags", ()))
            last = harness_run(cmd, text, str(export), env, timeout)
            calls.append(last.record())
            log(f"harness call {i + 1}/{len(templates)}: exit {last.exit_code}, "
                f"{last.turns} turns, {len(last.denials)} denials")
            if last.is_error and not final:
                break
        patch = git.patch(tree)

        harness_doc = {"version": 1, "harness": "claude-code", "harness_version": got,
                       "tested_version": claude_code.TESTED_VERSION, "mode": mode,
                       "tools": list(plan.allowed), "dropped_tools": list(plan.dropped), "calls": calls}
        _write(outdir / "harness.json", jsonio.dumps(harness_doc).encode("utf-8"))
        _write(outdir / "patch", patch)
        if last is None or last.is_error:
            raise _fail(Exit.CHECK_FAILED, "the harness call failed")
        result = prompt.result_doc(last.structured, phase, change)
        _write(outdir / "result.json", jsonio.dumps(result).encode("utf-8"))
    finally:
        shutil.rmtree(scratch, ignore_errors=True)
    return Exit.OK


def _write(path: Path, data: bytes) -> None:
    tmp = path.with_name(f".{path.name}.tmp")
    with open(tmp, "wb") as fh:
        fh.write(data)
    os.replace(tmp, path)
