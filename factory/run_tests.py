"""`factory run-tests [--trial]` (7.1, 11.4): the test job.

Runs `test_command` on a fresh export of the input commit plus `out/patch`.
At most twice, for flake tolerance (7.1). No secrets, no egress (12.5): the
workflow gives this job none. The agent never sees the result; the log goes
to `out/test.log` for people only, never into `in/`.

`--trial` runs the command on the checked-out repo with no patch, from a
manual workflow, to prove the tests pass in the real runner (13.8).
"""

from __future__ import annotations

import os
import shlex
import shutil
import signal
import subprocess
import tempfile
import time
from pathlib import Path
from typing import Any, Callable, Mapping

from factory import config, envcheck, export, jsonio, runfiles
from factory.exits import Exit, FactoryExit

ATTEMPTS = 2
MAX_LOG_BYTES = 2_000_000


def _argv(cfg: dict) -> list[str]:
    cmd = cfg.get("test_command")
    if not isinstance(cmd, str) or not cmd.strip():
        raise FactoryExit(Exit.CONFIG_INVALID, "test_command is not set")
    return shlex.split(cmd)


def _env(environ: Mapping[str, str]) -> dict[str, str]:
    """The child allowlist plus HOME (tool caches baked into the image) and CI."""
    env = envcheck.child_env(environ, {"CI": "true"})
    if environ.get("HOME"):
        env["HOME"] = environ["HOME"]
    return env


def run_once(argv: list[str], cwd: Path, env: Mapping[str, str], timeout: float, log_path: Path,
             popen=subprocess.Popen) -> int | None:
    """Exit code, or None on timeout. The whole process group dies on timeout."""
    with open(log_path, "ab") as log:
        try:
            proc = popen(argv, cwd=cwd, env=dict(env), stdin=subprocess.DEVNULL, stdout=log,
                         stderr=subprocess.STDOUT, start_new_session=True)
        except OSError as exc:
            log.write(f"factory: cannot start {argv[0]}: {exc}\n".encode())
            return 127
        try:
            return proc.wait(timeout=timeout)
        except subprocess.TimeoutExpired:
            try:
                os.killpg(proc.pid, signal.SIGKILL)
            except (ProcessLookupError, PermissionError):
                proc.kill()
            proc.wait()
            log.write(f"\nfactory: timed out after {int(timeout)} seconds\n".encode())
            return None


def _cap_log(path: Path) -> None:
    if path.exists() and path.stat().st_size > MAX_LOG_BYTES:
        with open(path, "r+b") as fh:
            fh.truncate(MAX_LOG_BYTES)
            fh.seek(0, os.SEEK_END)
            fh.write(b"\nfactory: log cut at the size cap\n")


def run_attempts(argv: list[str], cwd: Path, env: Mapping[str, str], minutes: int, log_path: Path,
                 log: Callable[[str], None], popen=subprocess.Popen) -> bool:
    """Up to two tries, sharing the step's time budget. True if one passed."""
    budget = minutes * 60
    started = time.monotonic()
    for attempt in range(1, ATTEMPTS + 1):
        left = budget - (time.monotonic() - started)
        if left <= 0:
            log(f"no time left for attempt {attempt}")
            break
        with open(log_path, "ab") as fh:
            fh.write(f"factory: attempt {attempt}: {shlex.join(argv)}\n".encode())
        code = run_once(argv, cwd, env, left if attempt == ATTEMPTS else left / 2, log_path, popen)
        log(f"attempt {attempt}: " + ("timed out" if code is None else f"exit {code}"))
        if code == 0:
            return True
    return False


def run(cfg_raw: Any, repo: Path, workdir: Path, environ: Mapping[str, str], trial: bool = False,
        runner=subprocess.run, popen=subprocess.Popen, log: Callable[[str], None] = lambda line: None) -> Exit:
    problems = envcheck.check_job_env("test", environ)
    if problems:
        more = f"; and {len(problems) - 5} more" if len(problems) > 5 else ""
        raise FactoryExit(Exit.CRASH, "environment refused: " + "; ".join(problems[:5]) + more)
    report = config.validate(cfg_raw, repo)
    if report.problems:
        raise FactoryExit(Exit.CONFIG_INVALID, f"config invalid: {len(report.problems)} problem(s)")
    cfg, _ = config.effective(cfg_raw)
    argv = _argv(cfg)
    minutes = int(cfg["caps"]["step_minutes"])
    outdir = workdir / "out"
    outdir.mkdir(parents=True, exist_ok=True)
    log_path = outdir / "test.log"
    log_path.unlink(missing_ok=True)
    env = _env(environ)

    if trial:
        ok = run_attempts(argv, repo, env, minutes, log_path, log, popen)
        _cap_log(log_path)
        return Exit.OK if ok else Exit.TESTS_FAILED

    try:
        gdoc = jsonio.load_file(workdir / "in" / "guard.json")
    except (OSError, jsonio.StrictJSONError) as exc:
        raise FactoryExit(Exit.CRASH, f"in/guard.json: {exc}") from None
    if runfiles.validate_guard(gdoc):
        raise FactoryExit(Exit.CRASH, "in/guard.json is not valid")
    if gdoc["phase"] not in ("build", "test"):
        raise FactoryExit(Exit.CRASH, f"run-tests runs for build and test, not {gdoc['phase']}")
    patch = outdir / "patch"
    if not patch.is_file():
        raise FactoryExit(Exit.CHECK_FAILED, "out/patch is missing")
    if patch.stat().st_size == 0:
        log("empty patch (a questions result): nothing to test")
        return Exit.OK

    scratch = Path(tempfile.mkdtemp(prefix="factory-test-", dir=workdir))
    try:
        tree, gitdir, home = scratch / "tree", scratch / "git", scratch / "home"
        tree.mkdir()
        home.mkdir()
        export.unpack(workdir / "in" / "base.tar", tree)
        git = export.Git(gitdir, tree, home, environ.get("PATH", os.defpath), runner)
        git.baseline()
        err = git.apply(patch)
        if err is not None:
            raise FactoryExit(Exit.CHECK_FAILED, f"the patch does not apply: {err}")
        ok = run_attempts(argv, tree, env, minutes, log_path, log, popen)
    finally:
        shutil.rmtree(scratch, ignore_errors=True)
    _cap_log(log_path)
    return Exit.OK if ok else Exit.TESTS_FAILED
