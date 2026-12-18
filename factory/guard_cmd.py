"""`factory guard` (6.1, 7.6, 11.4): read, decide, act, hand off.

Reads the ticket, the host and the local mirror into a snapshot. The pure
guard decides. This step posts the decision's markers, makes its moves,
and for a run writes `in/guard.json`, `in/authors.json` and `in/base.tar`.

Inputs: FACTORY_KEY (required), FACTORY_PHASE_HINT, FACTORY_FRAMEWORK.
Tokens: FACTORY_TRACKER_TOKEN and FACTORY_GIT_TOKEN.
"""

from __future__ import annotations

import os
import re
import time
from pathlib import Path
from typing import Any, Callable, Mapping

from factory import config, effects, envcheck, guard, jsonio, snapshot
from factory.exits import Exit, FactoryExit

# The input commit each phase works on (6.7), from in/guard.json fields.
INPUT_COMMIT = {"intent": "base", "spec": "intent", "plan": "spec", "build": "plan", "test": "plan"}


def input_commit(guard_doc: Mapping[str, Any]) -> str | None:
    field = INPUT_COMMIT.get(guard_doc["phase"])
    return guard_doc.get(field) if field else None


def _write_json(path: Path, doc: Any) -> None:
    tmp = path.with_name(f".{path.name}.tmp")
    tmp.write_text(jsonio.dumps(doc), encoding="utf-8")
    os.replace(tmp, path)


def _outputs(environ: Mapping[str, str], **values: str) -> None:
    """GitHub step outputs (`proceed`, `phase`), when the runner gives a file."""
    path = environ.get("GITHUB_OUTPUT")
    if not path:
        return
    with open(path, "a", encoding="utf-8") as fh:
        for k, v in values.items():
            if "\n" in v:
                raise FactoryExit(Exit.CRASH, "step output holds a newline")
            fh.write(f"{k}={v}\n")


def run(cfg_raw: Any, repo: Path, workdir: Path, environ: Mapping[str, str],
        make_sources: Callable[[dict, Mapping[str, str], Path], snapshot.Sources],
        now: Callable[[], float] = time.time, log: Callable[[str], None] = lambda line: None) -> Exit:
    problems = envcheck.check_job_env("guard", environ)
    if problems:
        more = f"; and {len(problems) - 5} more" if len(problems) > 5 else ""
        raise FactoryExit(Exit.CRASH, "environment refused: " + "; ".join(problems[:5]) + more)
    report = config.validate(cfg_raw, repo)
    if report.problems:
        raise FactoryExit(Exit.CONFIG_INVALID, f"config invalid: {len(report.problems)} problem(s)")
    cfg, _ = config.effective(cfg_raw)
    if cfg["tracker"]["type"] != "github-issues":
        raise FactoryExit(Exit.CONFIG_INVALID, "the first slice runs on GitHub Issues only")

    key = environ.get("FACTORY_KEY", "")
    # Key pattern before any use (12.8). Branch names come only from the checked key.
    if not re.fullmatch(cfg["key_pattern"], key) or not key.isdigit():
        raise FactoryExit(Exit.REFUSED, f"key {key!r} does not match key_pattern")
    run_id = f"{environ.get('GITHUB_RUN_ID', 'local')}-{environ.get('GITHUB_RUN_ATTEMPT', '1')}"
    ref = environ.get("GITHUB_REF_NAME", "")
    phase_hint = environ.get("FACTORY_PHASE_HINT") or None
    framework_hint = environ.get("FACTORY_FRAMEWORK") or None

    indir = workdir / "in"
    indir.mkdir(parents=True, exist_ok=True)
    src = make_sources(cfg, environ, workdir)
    snap = snapshot.build(cfg, key, run_id, ref, int(now()), src, phase_hint, framework_hint)
    decision = guard.decide(snap)
    log(f"{decision.outcome}: {decision.reason}")

    effects.apply_actions(src.tracker, int(key), cfg, decision.actions)

    if decision.outcome == "run" and decision.guard_file is not None:
        doc = dict(decision.guard_file)
        _write_json(indir / "guard.json", doc)
        _write_json(indir / "authors.json", snapshot.authors_doc(dict(snap.group_members)))
        commit = input_commit(doc)
        if commit and doc["phase"] not in ("refine", "intent"):  # 6.1: no code export for those
            src.host.download_tarball(commit, indir / "base.tar")
        _outputs(environ, proceed="true", phase=doc["phase"], runkey=doc["runkey"])
    else:
        _outputs(environ, proceed="false", phase=decision.phase or "", runkey="")
    return decision.exit_code
