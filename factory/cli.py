"""Command line. Design 11.4 (commands, exit codes), 13.8, 13.9.

Built in step 1: `config show` and `config validate`, the exit codes, the
init-complete check (13.8) and the command surface. Every other command
says which build step adds it and exits 1.
"""

from __future__ import annotations

import argparse
import json
import os
import re
import sys
from pathlib import Path
from typing import Sequence, TextIO

from factory import __version__, config, jsonio
from factory.exits import Exit, FactoryExit

LOCAL_PHASES = ("refine", "intent", "spec", "plan", "build", "test")

# command -> (build step or later feature, needs init complete)
NOT_BUILT: dict[str, tuple[str, bool]] = {
    "publish": ("--local is later (local mode)", True),
    "answer": ("later (local mode)", True),
    "assess": ("build step 4 or later (readiness check)", True),
    "config set": ("later (design 4.4)", False),
    "config framework": ("later (design 4.4, framework installer)", False),
    **{phase: ("later (local mode)", True) for phase in LOCAL_PHASES},
}


class _Parser(argparse.ArgumentParser):
    """Usage errors exit 1, not argparse's 2: exit 2 means 'refused' (11.4)."""

    def error(self, message: str):  # type: ignore[override]
        self.print_usage(sys.stderr)
        sys.stderr.write(f"{self.prog}: error: {message}\n")
        sys.exit(int(Exit.CRASH))


def build_parser() -> argparse.ArgumentParser:
    p = _Parser(prog="factory", description="atra agent factory core")
    p.add_argument("--version", action="version", version=f"factory {__version__}")
    p.add_argument("--repo", default=".", help="repo root (default: current folder)")
    sub = p.add_subparsers(dest="command", metavar="<command>", parser_class=_Parser)
    sub.required = True

    gd = sub.add_parser("guard", help="cloud: re-read tracker and host, evaluate 7.6, post start")
    gd.add_argument("--workdir", default=None,
                    help="folder for in/ and the Git mirror (default: $FACTORY_WORKDIR, else the current folder)")
    fe = sub.add_parser("fetch", help="cloud: read ticket and authorized comments")
    fe.add_argument("--workdir", default=None,
                    help="folder holding in/ and out/ (default: $FACTORY_WORKDIR, else the current folder)")
    ag = sub.add_parser("agent", help="cloud: run the harness headless")
    ag.add_argument("--workdir", default=None,
                    help="folder holding in/ and out/ (default: $FACTORY_WORKDIR, else the current folder)")
    ck = sub.add_parser("check", help="cloud and local: run the checks of 12.8")
    ck.add_argument("--workdir", default=None,
                    help="folder holding in/ and out/ (default: $FACTORY_WORKDIR, else the current folder)")
    px = sub.add_parser("proxy", help="cloud: the agent job's model proxy (12.5); holds FACTORY_MODEL_TOKEN")
    px.add_argument("--listen", default="0.0.0.0:8080", help="host:port to listen on")
    rt = sub.add_parser("run-tests", help="cloud: run test_command on base plus patch")
    rt.add_argument("--trial", action="store_true", help="base commit only, no patch")
    rt.add_argument("--workdir", default=None,
                    help="folder holding in/ and out/ (default: $FACTORY_WORKDIR, else the current folder)")
    pub = sub.add_parser("publish", help="re-verify, push, comment, move state")
    mode = pub.add_mutually_exclusive_group()
    mode.add_argument("--local", action="store_true")
    mode.add_argument("--failure", action="store_true")
    pub.add_argument("--workdir", default=None,
                     help="folder with in/, out/ and the Git mirror (default: $FACTORY_WORKDIR, else the current folder)")

    for phase in LOCAL_PHASES:
        lp = sub.add_parser(phase, help=f"local: interactive {phase} session")
        lp.add_argument("key", nargs="?")
        lp.add_argument("--no-ticket", action="store_true")
        lp.add_argument("--text")
    sub.add_parser("answer", help="local: answer open cloud questions").add_argument("key")
    sub.add_parser("assess", help="readiness check only").add_argument("key")

    ini = sub.add_parser("init", help="local: assess the project and set up config")
    ini.add_argument("--scan", action="store_true")
    ini.add_argument("--apply", metavar="HASH")
    ini.add_argument("--review-docs", action="store_true")
    sub.add_parser("doctor", help="read-only setup check")

    cfg = sub.add_parser("config", help="local: show, validate and change .factory/config.json")
    csub = cfg.add_subparsers(dest="config_command", metavar="<subcommand>", parser_class=_Parser)
    csub.required = True
    show = csub.add_parser("show", help="print the config")
    show.add_argument("--effective", action="store_true", help="add shipped defaults and name each source")
    show.add_argument("--json", action="store_true", help="print JSON")
    val = csub.add_parser("validate", help="offline checks; exit 0 or 4")
    val.add_argument("--json", action="store_true", help="print problems as JSON")
    cset = csub.add_parser("set", help="propose one change (later)")
    cset.add_argument("key", nargs="?")
    cset.add_argument("value", nargs="?")
    cset.add_argument("--apply", metavar="HASH")
    cset.add_argument("--accept-loosening", action="store_true")
    fw = csub.add_parser("framework", help="add a framework or show its status (later)")
    fwsub = fw.add_subparsers(dest="framework_command", metavar="<add|status>", parser_class=_Parser)
    fwsub.required = True
    fadd = fwsub.add_parser("add")
    fadd.add_argument("name")
    fadd.add_argument("--apply", metavar="HASH")
    fadd.add_argument("--accept-outside", action="store_true")
    fwsub.add_parser("status")
    return p


# --- config ----------------------------------------------------------------------

def _load_config(repo: Path):
    path = repo / config.CONFIG_REL
    if not path.is_file():
        raise FactoryExit(Exit.CONFIG_INVALID, f"{config.CONFIG_REL.as_posix()} is missing; run `factory init`")
    try:
        return config.load(path)
    except jsonio.StrictJSONError as exc:
        raise FactoryExit(Exit.CONFIG_INVALID, f"{config.CONFIG_REL.as_posix()}: {exc}") from None


def _init_gate(repo: Path, err: TextIO) -> None:
    missing = config.init_problems(repo)
    if missing:
        # 11.4: exit 7 writes one log line.
        raise FactoryExit(Exit.INIT_INCOMPLETE, "init is not complete; run `factory init`: " + "; ".join(missing))


def _github_tracker(cfg: dict, token: str):
    from factory.adapters.github_tracker import GitHubTracker
    from factory.http import HttpClient
    # The API URL is fixed: a runner variable must not redirect the token (12.4).
    return GitHubTracker(HttpClient("https://api.github.com", token), cfg["tracker"]["repo"])


def cmd_fetch(repo: Path, workdir: str | None, environ, err: TextIO, make_tracker=None) -> Exit:
    from factory import fetch
    from factory.http import HttpError
    _init_gate(repo, err)
    cfg = _load_config(repo)
    tracker = cfg.get("tracker") if isinstance(cfg, dict) else None
    if not isinstance(tracker, dict) or tracker.get("type") != "github-issues":
        raise FactoryExit(Exit.CONFIG_INVALID, "fetch supports tracker type github-issues only (first slice)")
    wd = Path(workdir or environ.get("FACTORY_WORKDIR") or ".")
    try:
        return fetch.run(cfg, repo, wd, environ, make_tracker or _github_tracker)
    except HttpError as exc:
        raise FactoryExit(Exit.TRANSPORT, f"tracker: {exc}") from None


def cmd_agent(repo: Path, workdir: str | None, environ, err: TextIO, **hooks) -> Exit:
    from factory import agent
    _init_gate(repo, err)
    cfg = _load_config(repo)
    wd = Path(workdir or environ.get("FACTORY_WORKDIR") or ".")
    return agent.run(cfg, repo, wd, environ, log=lambda line: err.write(f"factory agent: {line}\n"), **hooks)


def github_sources(cfg: dict, environ, workdir: Path):
    """Real adapters: tracker with the tracker token, host and mirror with the Git token."""
    from factory.adapters.github_host import GitHubHost
    from factory.adapters.github_tracker import GitHubTracker
    from factory.gitrepo import GitRepo
    from factory.http import HttpClient
    from factory.snapshot import Sources
    tracker_token, git_token = environ.get("FACTORY_TRACKER_TOKEN"), environ.get("FACTORY_GIT_TOKEN")
    if not tracker_token or not git_token:
        raise FactoryExit(Exit.CRASH, "FACTORY_TRACKER_TOKEN and FACTORY_GIT_TOKEN must be set")
    repo_name = cfg["git_host"]["repo"]
    tracker = GitHubTracker(HttpClient("https://api.github.com", tracker_token), cfg["tracker"]["repo"])
    host = GitHubHost(HttpClient("https://api.github.com", git_token), repo_name, cfg["git_host"]["status_context"])
    mirror = GitRepo(workdir / "mirror.git", f"https://github.com/{repo_name}.git", token=git_token)
    return Sources(tracker, host, mirror)


def cmd_guard(repo: Path, workdir: str | None, environ, err: TextIO, **hooks) -> Exit:
    from factory import guard_cmd
    _init_gate(repo, err)
    cfg = _load_config(repo)
    wd = Path(workdir or environ.get("FACTORY_WORKDIR") or ".")
    return guard_cmd.run(cfg, repo, wd, environ, hooks.pop("make_sources", github_sources),
                         log=lambda line: err.write(f"factory guard: {line}\n"), **hooks)


def cmd_publish(repo: Path, workdir: str | None, environ, err: TextIO, **hooks) -> Exit:
    from factory import publish
    _init_gate(repo, err)
    cfg = _load_config(repo)
    wd = Path(workdir or environ.get("FACTORY_WORKDIR") or ".")
    return publish.run(cfg, repo, wd, environ, hooks.pop("make_sources", github_sources),
                       log=lambda line: err.write(f"factory publish: {line}\n"), **hooks)


def cmd_init(repo: Path, scan: bool, apply_hash: str | None, review_docs: bool, environ, out: TextIO,
             err: TextIO, ask=None, stdin=None) -> Exit:
    """No init gate: init is what completes it (13.8)."""
    from factory import init_cmd
    if review_docs:
        raise FactoryExit(Exit.CONFIG_INVALID, "--review-docs is not built yet (13.6)")
    if scan and apply_hash:
        raise FactoryExit(Exit.CRASH, "--scan and --apply do not go together")
    if apply_hash is not None and not re.fullmatch(r"[0-9a-f]{16}", apply_hash):
        raise FactoryExit(Exit.REFUSED, "--apply takes the 16-digit hash that init printed")
    home = Path(environ.get("HOME") or "~").expanduser()
    if scan:
        return init_cmd.run(repo, "scan", home, out)
    if apply_hash:
        return init_cmd.run(repo, "apply", home, out, apply_hash=apply_hash)
    stdin = stdin or sys.stdin
    if ask is None and stdin.isatty():
        def ask(prompt: str) -> str:
            out.write(prompt)
            out.flush()
            return stdin.readline()
    return init_cmd.run(repo, "ask", home, out, ask=ask)


def cmd_proxy(listen: str, environ, err: TextIO, serve=None) -> Exit:
    """No repo and no env allowlist: it runs in a stock Python container whose
    image variables are not the runner's. It reads one variable."""
    from factory import proxy
    token = environ.get("FACTORY_MODEL_TOKEN", "")
    if not token or token == proxy.PLACEHOLDER:
        raise FactoryExit(Exit.CRASH, "FACTORY_MODEL_TOKEN must hold the real model token")
    host, sep, port = listen.rpartition(":")
    if not sep or not port.isdigit() or not host:
        raise FactoryExit(Exit.CRASH, f"--listen {listen!r} is not host:port")
    err.write(f"factory proxy: listening on {host}:{port}\n")
    err.flush()
    (serve or proxy.serve)(token, host, int(port))
    return Exit.OK


def cmd_run_tests(repo: Path, workdir: str | None, trial: bool, environ, err: TextIO, **hooks) -> Exit:
    from factory import run_tests
    _init_gate(repo, err)
    cfg = _load_config(repo)
    wd = Path(workdir or environ.get("FACTORY_WORKDIR") or ".")
    return run_tests.run(cfg, repo, wd, environ, trial=trial,
                         log=lambda line: err.write(f"factory run-tests: {line}\n"), **hooks)


def github_tracker_for_failure(cfg: dict, environ):
    from factory.adapters.github_tracker import GitHubTracker
    from factory.http import HttpClient
    token = environ.get("FACTORY_TRACKER_TOKEN")
    if not token:
        raise FactoryExit(Exit.CRASH, "FACTORY_TRACKER_TOKEN must be set")
    return GitHubTracker(HttpClient("https://api.github.com", token), cfg["tracker"]["repo"])


def cmd_failure(repo: Path, environ, err: TextIO, **hooks) -> Exit:
    from factory import failure
    _init_gate(repo, err)  # exit 7: nothing posted, also not by the failure job (11.4)
    cfg = _load_config(repo)
    return failure.run(cfg, repo, environ, hooks.pop("make_tracker", github_tracker_for_failure),
                       log=lambda line: err.write(f"factory publish --failure: {line}\n"))


def cmd_check(repo: Path, workdir: str | None, environ, err: TextIO) -> Exit:
    from factory import check
    _init_gate(repo, err)
    cfg = _load_config(repo)
    wd = Path(workdir or environ.get("FACTORY_WORKDIR") or ".")
    code = check.run(cfg, repo, wd, environ)
    if code != Exit.OK:
        verdict = jsonio.load_file(wd / "out" / "verdict.json")
        for f in verdict["failures"][:20]:
            err.write(f"factory check: {f['check']}: {f['detail']}\n")
    return code


def cmd_config_validate(repo: Path, as_json: bool, out: TextIO) -> Exit:
    cfg = _load_config(repo)
    try:
        report = config.validate(cfg, repo=repo)
    except Exception as exc:  # fail closed: a validator bug is still "invalid"
        raise FactoryExit(Exit.CONFIG_INVALID, f"the config could not be checked ({type(exc).__name__})") from None
    if as_json:
        out.write(json.dumps({
            "ok": report.ok,
            "problems": [{"path": p.path, "message": p.message} for p in report.problems],
            "nulls": report.nulls,
        }, indent=2) + "\n")
    else:
        for problem in report.problems:
            out.write(f"{problem}\n")
        if report.ok:
            out.write(f"ok: {config.CONFIG_REL.as_posix()} passes all checks\n")
            if report.nulls and not report.enabled:
                out.write(f"note: {len(report.nulls)} required value(s) still null; allowed while `enabled` is false\n")
        else:
            out.write(f"{len(report.problems)} problem(s)\n")
    return Exit.OK if report.ok else Exit.CONFIG_INVALID


def cmd_config_show(repo: Path, effective: bool, as_json: bool, out: TextIO) -> Exit:
    cfg = _load_config(repo)
    if not effective:
        if as_json:
            out.write(jsonio.dumps(cfg))
        else:
            for path, value in config.flatten(cfg):
                out.write(f"{path} = {json.dumps(value, ensure_ascii=False)}\n")
        return Exit.OK
    try:
        report = config.validate(cfg)
    except Exception as exc:
        raise FactoryExit(Exit.CONFIG_INVALID, f"the config could not be checked ({type(exc).__name__})") from None
    if not isinstance(cfg, dict) or any(p.path == "(root)" for p in report.problems):
        raise FactoryExit(Exit.CONFIG_INVALID, "the config is not an object; run `factory config validate`")
    try:
        eff, sources = config.effective(cfg)
    except (AttributeError, TypeError, ValueError):
        raise FactoryExit(Exit.CONFIG_INVALID, "the config is too broken to fill defaults; run `factory config validate`") from None
    rows = []
    for path, value in config.flatten(eff):
        rows.append((path, value, _source_for(path, sources)))
    if as_json:
        out.write(json.dumps([{"key": k, "value": v, "source": s} for k, v, s in rows],
                             indent=2, ensure_ascii=False) + "\n")
    else:
        for path, value, source in rows:
            out.write(f"{path} = {json.dumps(value, ensure_ascii=False)}  ({source})\n")
    if not report.ok:
        sys.stderr.write(f"warning: the config has {len(report.problems)} problem(s); run `factory config validate`\n")
    return Exit.OK


def _source_for(path: str, sources: dict[str, str]) -> str:
    while path:
        if path in sources:
            return sources[path]
        path = path.rpartition(".")[0]
    return config.SOURCE_FILE


# --- main ------------------------------------------------------------------------

def _command_name(args: argparse.Namespace) -> str:
    if args.command == "config":
        if args.config_command == "framework":
            return "config framework"
        return f"config {args.config_command}"
    return args.command


def run(argv: Sequence[str] | None = None, out: TextIO | None = None, err: TextIO | None = None) -> int:
    out = out or sys.stdout
    err = err or sys.stderr
    args = build_parser().parse_args(argv)
    repo = Path(args.repo)
    name = _command_name(args)
    try:
        if name == "config validate":
            return int(cmd_config_validate(repo, args.json, out))
        if name == "config show":
            return int(cmd_config_show(repo, args.effective, args.json, out))
        if name == "fetch":
            return int(cmd_fetch(repo, args.workdir, os.environ, err))
        if name == "publish" and args.failure:
            return int(cmd_failure(repo, os.environ, err))
        if name == "publish" and not args.local:
            return int(cmd_publish(repo, args.workdir, os.environ, err))
        if name == "init":
            return int(cmd_init(repo, args.scan, args.apply, args.review_docs, os.environ, out, err))
        if name == "doctor":
            from factory import doctor
            return int(doctor.run(repo, out))
        if name == "proxy":
            return int(cmd_proxy(args.listen, os.environ, err))
        if name == "run-tests":
            return int(cmd_run_tests(repo, args.workdir, args.trial, os.environ, err))
        if name == "guard":
            return int(cmd_guard(repo, args.workdir, os.environ, err))
        if name == "check":
            return int(cmd_check(repo, args.workdir, os.environ, err))
        if name == "agent":
            return int(cmd_agent(repo, args.workdir, os.environ, err))
        step, needs_init = NOT_BUILT[name]
        if needs_init:
            missing = config.init_problems(repo)
            if missing:
                # 11.4: exit 7 writes one log line.
                err.write("factory: init is not complete; run `factory init`: " + "; ".join(missing) + "\n")
                return int(Exit.INIT_INCOMPLETE)
        err.write(f"factory {name}: not built yet ({step})\n")
        return int(Exit.CRASH)
    except FactoryExit as exc:
        err.write(f"factory: {exc.message}\n")
        return int(exc.code)


def main(argv: Sequence[str] | None = None) -> int:
    if sys.version_info < (3, 12):
        sys.stderr.write("factory needs Python 3.12 or newer\n")
        return int(Exit.CRASH)
    return run(argv)
