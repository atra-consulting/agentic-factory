"""`factory publish` (6.1, 6.7, 7): the only step that acts on agent output.

Trusts only `out/patch` and `out/result.json`, as data. Re-derives the rest:
a fresh snapshot and `guard.reverify`, then every 12.8 check again (with its
own secrets in the scan). Effect order (6.7): push the branch with a lease,
open or find the PR (build), post the result marker, move the state last.

The slice publishes intent, spec, plan and build runs. An intent run (7.7)
posts its `assess` verdict. On `ready`, publish copies the ticket's Intent
section word for word into the intent file, commits it on the default-branch
base, posts an `intent` marker with `source=ticket` and moves the ticket to
spec. The next guard run verifies Gate 2 (auto-pass). Test runs and tags
(7.11) come later; the failure job is `factory publish --failure`.
"""

from __future__ import annotations

import dataclasses
import re
import time
from pathlib import Path
from typing import Any, Callable, Mapping

from factory import (agent, check, config, effects, envcheck, export, guard, guard_cmd, intake, jsonio, markers,
                     runfiles, snapshot, trackers)
from factory.exits import Exit, FactoryExit
from factory.patch import FileChange, parse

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
    for x in result.get("reasons") or []:
        lines.append(f"- {x}")
    for q in result.get("questions") or []:
        extra = f" Suggested: {q['suggested']}" if q.get("suggested") else ""
        lines.append(f"- {q['id']}: {q['text']}{extra}")
    if result.get("assumptions"):
        lines.append("Assumptions:")
        lines += [f"- {a['id']}: {a['text']}" for a in result["assumptions"]]
    return "\n".join(lines)


def commit_differs(changes: list[FileChange], commit: set[tuple[str, str, str, str]]) -> list[str]:
    """The paths where a commit and the parsed patch differ in change kind or mode (ADR-0049)."""
    none = "000000"
    want = set()
    for ch in changes:
        old = none if ch.status == "added" else ch.old_mode
        new = none if ch.status == "deleted" else ch.new_mode
        want.add((ch.status[0].upper(), str(old), str(new), ch.path))
    return sorted({row[3] for row in want ^ commit})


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


def _refuse(rep: check.Report, log: Callable[[str], None]) -> None:
    if rep.failures:
        for f in rep.failures[:10]:
            log(f"check failed: {f['check']}: {f['detail']}")
        raise FactoryExit(Exit.CHECK_FAILED, f"{len(rep.failures)} check(s) failed at publish")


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
    if phase not in REVIEW_STATE and phase != "intent":
        raise FactoryExit(Exit.CRASH, f"factory publish: the {phase} phase is not built yet")
    ticket = _load(indir / "ticket.json", runfiles.validate_ticket, "in/ticket.json")
    comments = _load(indir / "comments.json", runfiles.validate_comments, "in/comments.json")
    result = _load(outdir / "result.json", lambda d: runfiles.validate_result(d, cfg["caps"]["max_question_chars"]),
                   "out/result.json")
    patch = (outdir / "patch").read_bytes() if (outdir / "patch").is_file() else None
    if patch is None:
        raise FactoryExit(Exit.CHECK_FAILED, "out/patch is missing")

    number = trackers.ref(cfg, key)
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
            effects.apply_actions(src.tracker, number, cfg, (guard.Action("set_state", state="stopped"),
                                                              guard.Action("post_marker", "stop", fields)))
        raise FactoryExit(Exit.REFUSED, found[0])

    snap = fresh()
    stop_if(snap)

    # Every 12.8 row again, with this step's own secrets in the scan.
    secrets = tuple(v for k, v in environ.items() if k in envcheck.FACTORY_SECRETS and v)
    base_tar = indir / "base.tar" if phase != "intent" else None
    apply_err, applied = (check.apply_patch(base_tar, outdir / "patch", workdir) if patch and base_tar
                          else (None, {}))
    checked = check.Inputs(cfg, gdoc, ticket, comments, patch, result,
                                      jsonio.load_file(outdir / "harness.json") if (outdir / "harness.json").is_file()
                                      else None, export.read_files(base_tar) if base_tar else {}, apply_err, secrets,
                                      base_skipped=export.skipped_names(base_tar) if base_tar else (),
                                      base_links=export.linked_names(base_tar) if base_tar else (),
                                      applied=applied)
    _refuse(check.evaluate(checked), log)

    bot = str(cfg["tracker"]["bot_account_id"])
    base_fields = {"key": key, "phase": phase, "run": run_id, "runkey": gdoc["runkey"]}
    text = items_text(result)

    if phase == "intent":
        return _publish_intent(cfg, repo, src, snap, gdoc, ticket, result, base_fields, text, fresh, stop_if, now, log)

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
    if differs := commit_differs(parse(patch), src.repo.changes(sha)):
        raise FactoryExit(Exit.CHECK_FAILED, "the commit does not match the patch: " + ", ".join(differs[:5]))
    # The rows again, on the files as this commit holds them: the check's export can
    # convert line ends, so Git can apply a hunk elsewhere there (ADR-0051, ADR-0052).
    paths_ = check.compared(parse(patch))
    before, after = src.repo.blobs(parent, paths_), src.repo.blobs(sha, paths_)
    real = dataclasses.replace(checked, apply_error=None, applied={p: (before[p], after[p]) for p in paths_})
    _refuse(check.evaluate(real), log)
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
            f"factory: {ticket['title'][:200]}", f"Built by the factory for ticket {'#' if key.isdigit() else ''}{key}. Review the intent, spec, "
            "plan and code here. The factory never merges.", branch, cfg["git_host"]["default_branch"])
        fields["pr"] = str(pr.number)
        src.host.set_status(sha, "success", STATUS_TEXT)

    src.tracker.add_comment(number, effects.comment_body(phase, fields, text))
    effects.set_state(src.tracker, number, cfg, REVIEW_STATE[phase], expect_from=(phase,))
    return Exit.OK


def intent_path(block: dict, change: str) -> str:
    """The intent file's path: the change folder of `spec_change_re` plus
    `intent_file`. Refuses a pattern it cannot turn into a plain path."""
    rx = block["spec_change_re"].lstrip("^")
    rx = re.sub(r"\(\?![^()]*\)", "", rx)          # drop look-aheads such as (?!archive/)
    rx = rx.replace("([a-z0-9-]+)", change, 1).replace("\\.", ".")
    path = rx + block["intent_file"]
    if not re.fullmatch(r"[A-Za-z0-9._/-]+", path) or not guard._file_of_kind(block, change, "intent", path):
        raise FactoryExit(Exit.CONFIG_INVALID, "cannot place the intent file from spec_change_re")
    return path


def new_file_patch(path: str, text: str) -> bytes:
    """A Git patch that adds one text file. `text` ends with one newline."""
    lines = text.split("\n")[:-1]
    head = (f"diff --git a/{path} b/{path}\nnew file mode 100644\n--- /dev/null\n+++ b/{path}\n"
            f"@@ -0,0 +1,{len(lines)} @@\n")
    return (head + "".join(f"+{ln}\n" for ln in lines)).encode("utf-8")


def _publish_intent(cfg, repo, src, snap, gdoc, ticket, result, base_fields, text, fresh, stop_if, now, log) -> Exit:
    key = gdoc["key"]
    number = trackers.ref(cfg, key)
    assess = base_fields | {"verdict": result["verdict"], "reasons": list(result.get("reason_ids") or [])}
    if result["verdict"] != "ready":
        src.tracker.add_comment(number, effects.comment_body("assess", assess, text))
        effects.set_state(src.tracker, number, cfg, "intent_waiting", expect_from=("intent",))
        return Exit.OK

    # `ready` is the model's half. The fixed half runs here again, on the
    # ticket text re-verified above: the model alone can never complete it.
    heading, cap = cfg["intake"]["intent_heading"], int(cfg["caps"]["max_intent_chars"])
    section, reason = intake.extract(ticket["body"], heading, cap)
    if reason is not None:
        raise FactoryExit(Exit.CHECK_FAILED, f"ready verdict, but the intent section fails: {reason}")
    block = cfg["frameworks"][gdoc["framework"]]
    _, failed = agent.intent_auto_lines(repo, section, block["intent_file"])
    if failed:
        raise FactoryExit(Exit.CHECK_FAILED, "ready verdict, but the intent fails its definition of done")
    path = intent_path(block, gdoc["change"])
    base = gdoc["base"]
    if not base:
        raise FactoryExit(Exit.CRASH, "in/guard.json names no base commit")
    branch = snapshot.branch_name(key)
    observed = snap.branch_head
    message = f"factory: intent for ticket {key}\n\nCopied from the ticket. Run {gdoc['run']}, run key {gdoc['runkey']}.\n"
    sha = src.repo.commit_patch(base, new_file_patch(path, section + "\n"), message, at=int(now()))
    commit = src.repo.commit(sha)
    if commit.changed or tuple(commit.added) != (path,):
        raise FactoryExit(Exit.CHECK_FAILED, "the intent commit must add exactly the intent file")
    digest = src.repo.files_hash(sha, commit.added)
    if digest is None:
        raise FactoryExit(Exit.CHECK_FAILED, "the intent file is not a regular file")

    stop_if(fresh())
    src.repo.push(branch, sha, expected=observed)
    log(f"pushed {sha} to {branch}")
    src.tracker.add_comment(number, effects.comment_body("assess", assess))
    fields = base_fields | {"commit": sha, "base": base, "framework": gdoc["framework"], "change": gdoc["change"],
                            "hash": digest, "assumes": [], "source": "ticket"}
    src.tracker.add_comment(number, effects.comment_body("intent", fields))
    # Publish moves; the next guard run verifies Gate 2 (7.7). Nobody makes a second move.
    effects.set_state(src.tracker, number, cfg, "spec", expect_from=("intent",))
    return Exit.OK

