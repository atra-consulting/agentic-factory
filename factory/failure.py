"""`factory publish --failure` (11.4): the failure job.

Reads only job results and guard outputs, never agent output:
- FACTORY_EXITS: `job=code` pairs, comma-separated, for guard, fetch, agent,
  check, test and publish. `-` means the job was skipped (`if:` false);
  an empty code means it started but did not finish.
- FACTORY_RUNKEY and FACTORY_PHASE: the guard's outputs. Empty when the
  guard started no run.

Exit table (11.4): 2 (refused, the refusing step posted `stop`) and 7 (init
incomplete) post nothing. 3, 4, 5 and crashes post `stop` and move to
stopped. 6 posts `stop` with `test_failed` and moves to `build_failed`.
Nothing is posted when the run key already has a result marker: a result
with an unfinished move is finished by the next guard run (7.6).
"""

from __future__ import annotations

import re
from typing import Any, Callable, Mapping

from factory import config, effects, envcheck, markers, shipped
from factory.exits import Exit, FactoryExit

JOBS = ("guard", "fetch", "agent", "check", "test", "publish")
REASON = {3: "check_failed", 4: "config_invalid", 5: "transport_error", 6: "test_failed"}
SILENT = {0, 2, 7, 10}


SKIPPED = -1


def parse_exits(text: str) -> dict[str, int | None]:
    out: dict[str, int | None] = {}
    for part in filter(None, (p.strip() for p in text.split(","))):
        job, sep, code = part.partition("=")
        if not sep or job not in JOBS or job in out or not re.fullmatch(r"[0-9]{0,3}|-", code):
            raise FactoryExit(Exit.CRASH, f"FACTORY_EXITS: bad entry {part!r}")
        out[job] = SKIPPED if code == "-" else int(code) if code else None
    return out


def first_failure(exits: Mapping[str, int | None]) -> int | None:
    """The code that ended the run, in job order. A job that did not finish
    after all earlier ones passed counts as a crash (1)."""
    for job in JOBS:
        if job not in exits:
            continue
        code = exits[job]
        if code == SKIPPED:
            continue
        if code is None:
            return Exit.CRASH
        if code == 10:
            return None  # the guard ignored the trigger; nothing ran
        if code != 0:
            return code
    return None


def run(cfg_raw: Any, repo, environ: Mapping[str, str], make_tracker: Callable[[dict, Mapping[str, str]], Any],
        log: Callable[[str], None] = lambda line: None) -> Exit:
    problems = envcheck.check_job_env("failure", environ)
    if problems:
        raise FactoryExit(Exit.CRASH, "environment refused: " + "; ".join(problems[:5]))
    cfg, _ = config.effective(cfg_raw)
    if cfg.get("enabled") is not True:
        log("kill switch: enabled is false; nothing posted")
        return Exit.OK

    key, runkey, phase = environ.get("FACTORY_KEY", ""), environ.get("FACTORY_RUNKEY", ""), environ.get("FACTORY_PHASE", "")
    if not re.fullmatch(cfg["key_pattern"], key) or not key.isdigit():
        raise FactoryExit(Exit.REFUSED, f"key {key!r} does not match key_pattern")
    code = first_failure(parse_exits(environ.get("FACTORY_EXITS", "")))
    if code is None or code in SILENT:
        log(f"nothing to post (exit {code})")
        return Exit.OK
    if not runkey:
        log(f"exit {code}, but the guard started no run; nothing posted")
        return Exit.OK
    if not re.fullmatch(r"[0-9a-f]{16}", runkey) or phase not in shipped.PHASES:
        raise FactoryExit(Exit.CRASH, "FACTORY_RUNKEY or FACTORY_PHASE is malformed")

    tracker = make_tracker(cfg, environ)
    number = int(key)
    bot = str(cfg["tracker"]["bot_account_id"])
    for c in tracker.list_comments(number):
        if c.author.id != bot or c.edited:
            continue
        try:
            m = markers.extract(c.body)
        except markers.MarkerError:
            continue
        if m is not None and m.get("runkey") == runkey and m.is_result:
            log(f"run key {runkey} already has a {m.kind} marker; nothing posted")
            return Exit.OK

    reason = REASON.get(code, "crash")
    run_id = f"{environ.get('GITHUB_RUN_ID', 'local')}-{environ.get('GITHUB_RUN_ATTEMPT', '1')}"
    fields = {"key": key, "phase": phase, "run": run_id, "runkey": runkey, "reason": reason}
    tracker.add_comment(number, effects.comment_body("stop", fields))
    target = "build_failed" if code == Exit.TESTS_FAILED and phase in ("build", "test") else "stopped"
    try:
        effects.set_state(tracker, number, cfg, target, expect_from=(phase,))
    except FactoryExit as exc:
        # The stop marker already halts the ticket; the guard ignores it from now on.
        log(f"stop posted, but the move to {target} was refused: {exc}")
    log(f"exit {code}: posted stop ({reason}), moved to {target}")
    return Exit.OK
