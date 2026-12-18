"""`factory publish` (6.1, 6.7, 7): the only step that acts on agent output.

Trusts only `out/patch` and `out/result.json`, as data. Re-derives the rest:
a fresh snapshot and `guard.reverify`, then every 12.8 check again (with its
own secrets in the scan). Effect order (6.7): push the branch with a lease,
open or find the PR (build), post the result marker, move the state last.

The slice publishes spec, plan and build runs. Intent copies, test runs,
tags (7.11) and the failure job come later.
"""

from __future__ import annotations

import time
from pathlib import Path
from typing import Any, Callable, Mapping

from factory import check, config, effects, envcheck, export, guard, guard_cmd, jsonio, markers, runfiles, snapshot
from factory.exits import Exit, FactoryExit

REVIEW_STATE = {"spec": "spec_review", "plan": "plan_review", "build": "code_review"}
STATUS_TEXT = "factory checks and tests passed"  # publish runs only after the test job passed (11.4)


def _load(path: Path, check_fn, name: str) -> Any:
    try:
        doc = jsonio.load_file(path)
    except (OSError, jsonio.StrictJSONError) as exc:
        raise FactoryExit(Exit.CRASH, f"{name}: {exc}") from None
    problems = check_fn(doc)
    if problems:
        raise FactoryExit(Exit.CHECK_FAILED, f"{name}: " + "; ".join(problems[:5]))
    return doc


def _reason(problem: str) -> str:
    for prefix, reason in (("tickethash", "ticket_changed"), ("head_changed", "head_changed"),
                           ("marker_edited", "marker_edited"), ("kill_switch", "kill_switch")):
        if problem.startswith(prefix):
            return reason
    return "bad_transition"


def items_text(result: dict) -> str:
    """Questions and assumptions as plain lines. The 12.8 posted-text rows checked them."""
    lines = []
    for q in result.get("questions") or []:
        extra = f" Suggested: {q['suggested']}" if q.get("suggested") else ""
        lines.append(f"- {q['id']}: {q['text']}{extra}")
    if result.get("assumptions"):
        lines.append("Assumptions:")
        lines += [f"- {a['id']}: {a['text']}" for a in result["assumptions"]]
    return "\n".join(lines)


def _round(snap: guard.Snapshot, phase: str, bot: str) -> int:
    n = 0
    for c in snap.comments:
        if c.author == bot and c.author_is_bot and not c.edited:
            try:
                m = markers.extract(c.body)
            except markers.MarkerError:
                continue
            if m is not None and m.kind == "questions" and m.get("phase") == phase:
                n += 1
    return n + 1


def run(cfg_raw: Any, repo: Path, workdir: Path, environ: Mapping[str, str],
        make_sources: Callable[[dict, Mapping[str, str], Path], snapshot.Sources],
        now: Callable[[], float] = time.time, log: Callable[[str], None] = lambda line: None) -> Exit:
    problems = envcheck.check_job_env("publish", environ)
    if problems:
        more = f"; and {len(problems) - 5} more" if len(problems) > 5 else ""
        raise FactoryExit(Exit.CRASH, "environment refused: " + "; ".join(problems[:5]) + more)
    report = config.validate(cfg_raw, repo)
    if report.problems:
        raise FactoryExit(Exit.CONFIG_INVALID, f"config invalid: {len(report.problems)} problem(s)")
    cfg, _ = config.effective(cfg_raw)

    indir, outdir = workdir / "in", workdir / "out"
    gdoc = _load(indir / "guard.json", runfiles.validate_guard, "in/guard.json")
    phase, key = gdoc["phase"], gdoc["key"]
    if phase not in REVIEW_STATE:
        raise FactoryExit(Exit.CRASH, f"factory publish: the {phase} phase is not built yet")
    ticket = _load(indir / "ticket.json", runfiles.validate_ticket, "in/ticket.json")
    comments = _load(indir / "comments.json", runfiles.validate_comments, "in/comments.json")
    result = _load(outdir / "result.json", lambda d: runfiles.validate_result(d, cfg["caps"]["max_question_chars"]),
                   "out/result.json")
    patch = (outdir / "patch").read_bytes() if (outdir / "patch").is_file() else None
    if patch is None:
        raise FactoryExit(Exit.CHECK_FAILED, "out/patch is missing")

    number = int(key)
    run_id = f"{environ.get('GITHUB_RUN_ID', 'local')}-{environ.get('GITHUB_RUN_ATTEMPT', '1')}"
    ref = environ.get("GITHUB_REF_NAME", "")
    src = make_sources(cfg, environ, workdir)

    def fresh() -> guard.Snapshot:
        return snapshot.build(cfg, key, run_id, ref, int(now()), src)

    def stop_if(snap: guard.Snapshot) -> None:
        found = guard.reverify(snap, gdoc)
        if not found:
            return
        log("re-verification failed: " + "; ".join(found[:5]))
        fields = {"key": key, "phase": phase, "run": run_id, "runkey": gdoc["runkey"], "reason": _reason(found[0])}
        if snap.config.get("enabled") is True:
            effects.apply_actions(src.tracker, number, cfg, (guard.Action("post_marker", "stop", fields),
                                                              guard.Action("set_state", state="stopped")))
        raise FactoryExit(Exit.REFUSED, found[0])

    snap = fresh()
    stop_if(snap)

    # Every 12.8 row again, with this step's own secrets in the scan.
    secrets = tuple(v for k, v in environ.items() if k in envcheck.FACTORY_SECRETS and v)
    base_tar = indir / "base.tar"
    apply_err = check.apply_error(base_tar, outdir / "patch", workdir) if patch else None
    rep = check.evaluate(check.Inputs(cfg, gdoc, ticket, comments, patch, result,
                                      jsonio.load_file(outdir / "harness.json") if (outdir / "harness.json").is_file()
                                      else None, export.read_files(base_tar), apply_err, secrets,
                                      base_skipped=export.skipped_names(base_tar)))
    if rep.failures:
        for f in rep.failures[:10]:
            log(f"check failed: {f['check']}: {f['detail']}")
        raise FactoryExit(Exit.CHECK_FAILED, f"{len(rep.failures)} check(s) failed at publish")

    bot = str(cfg["tracker"]["bot_account_id"])
    base_fields = {"key": key, "phase": phase, "run": run_id, "runkey": gdoc["runkey"]}
    text = items_text(result)

    if result["kind"] == "questions":
        fields = base_fields | {"round": str(_round(snap, phase, bot)),
                                "asks": [q["id"] for q in result["questions"]],
                                "assumes": [a["id"] for a in result.get("assumptions") or []]}
        src.tracker.add_comment(number, effects.comment_body("questions", fields, text))
        effects.set_state(src.tracker, number, cfg, f"{phase}_waiting", expect_from=(phase,))
        return Exit.OK

    # A deliverable: commit on the input commit, push with a lease.
    parent = guard_cmd.input_commit(gdoc)
    branch = snapshot.branch_name(key)
    observed = snap.branch_head
    message = f"factory: {phase} for ticket {key}\n\nRun {run_id}, run key {gdoc['runkey']}.\n"
    sha = src.repo.commit_patch(parent, patch, message, at=int(now()))
    commit = src.repo.commit(sha)
    fields = dict(base_fields)
    if phase in ("spec", "plan"):
        if commit.changed or not commit.added:
            raise FactoryExit(Exit.CHECK_FAILED, f"the {phase} commit must only add files")
        digest = src.repo.files_hash(sha, commit.added)
        if digest is None:
            raise FactoryExit(Exit.CHECK_FAILED, f"the {phase} files are not regular files")
        fields |= {"commit": sha, "base": gdoc["base"], "framework": gdoc["framework"], "change": gdoc["change"],
                   "hash": digest, "assumes": [a["id"] for a in result.get("assumptions") or []]}
        if phase == "spec":
            fields["source"] = "drafted"
    else:
        fields |= {"commit": sha, "plan": gdoc["plan"]}

    # 6.7: re-check the approval and the source state right before the push.
    stop_if(fresh())
    src.repo.push(branch, sha, expected=observed)
    log(f"pushed {sha} to {branch}")

    if phase == "build":
        pulls = [p for p in src.host.list_pulls_for_head(branch) if p.state.value == "open"]
        pr = pulls[-1] if pulls else src.host.create_pull(
            f"factory: {ticket['title'][:200]}", f"Built by the factory for ticket #{key}. Review the intent, spec, "
            "plan and code here. The factory never merges.", branch, cfg["git_host"]["default_branch"])
        fields["pr"] = str(pr.number)
        src.host.set_status(sha, "success", STATUS_TEXT)

    src.tracker.add_comment(number, effects.comment_body(phase, fields, text))
    effects.set_state(src.tracker, number, cfg, REVIEW_STATE[phase], expect_from=(phase,))
    return Exit.OK
