"""`factory init` (13.5, 13.7, 13.8): set up or complete a project's config.

- `--scan`: ask nothing; print the assessment of what the repo shows.
- no flag: ask the questions (a terminal is needed), show the report and the
  proposed files as a diff, keep answers and diff in a draft under the home
  folder, and print the hash that names them.
- `--apply <hash>`: scan again and write exactly that diff. With no draft,
  another hash, a changed HEAD or a changed target: write nothing, exit 2.

The repo is hostile input: committed files are read as Git blobs, no repo
code runs, no token is asked for, no tracker or host API is called.
An existing config is only completed and tightened, never loosened.
"""

from __future__ import annotations

import copy
import difflib
import hashlib
import json
import os
import re
import tempfile
from dataclasses import dataclass, field
from importlib import resources
from pathlib import Path
from typing import Any, Callable

from factory import __version__, assess, config, shipped
from factory.exits import Exit, FactoryExit
from factory.paths import printable
from factory.repoblob import Blobs, head_commit, remote_repo

# Optional keys that may not be null: unknown means left out (the shipped default holds).
OMIT_WHEN_UNKNOWN = {("gates", "intent_approvers"), ("git_host", "default_branch")}
UNKNOWN = "?"  # the answer for "not known yet": writes null (13.5)
LABELS = {s: f"factory:{s.replace('_', '-')}" for s in (
    "intent", "intent_waiting", "intent_review", "spec", "spec_waiting", "spec_review", "plan", "plan_waiting",
    "plan_review", "build", "build_waiting", "build_failed", "code_review", "stopped")}


@dataclass(frozen=True)
class Question:
    path: tuple[str, ...]
    text: str
    kind: str = "str"          # str, list, bool
    pattern: str | None = None


QUESTIONS = (
    Question(("tracker", "repo"), "Which GitHub repo holds the tickets (owner/repo)?", pattern=r"[A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+"),
    Question(("key_pattern",), "What do ticket keys look like (a regex)?"),
    Question(("tracker", "bot_account_id"), "Which account ID is the bot (a number)?", pattern=r"[0-9]{1,20}"),
    Question(("tracker", "gate1_actors"), "Who passes Gate 1 (users:<id>,<id>)?", pattern=r"users:[0-9]+(,[0-9]+)*"),
    Question(("git_host", "repo"), "Which GitHub repo holds the code (owner/repo)?", pattern=r"[A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+"),
    Question(("git_host", "default_branch"), "Which branch is the default branch?", pattern=r"[A-Za-z0-9._/-]{1,100}"),
    Question(("harness", "version"), "Which Claude Code version, exactly?", pattern=r"[0-9]+\.[0-9]+\.[0-9]+"),
    Question(("harness", "model"), "Which model?", pattern=r"[a-z0-9][a-z0-9.-]{1,63}"),
    Question(("test_command",), "Which command runs the tests?"),
    Question(("build_paths",), "Which paths may a build change (regexes, comma-separated)?", kind="list"),
    Question(("gates", "intent_approvers"), "Who approves intents (users:<id>,<id>)?", pattern=r"users:[0-9]+(,[0-9]+)*"),
    Question(("gates", "spec_approvers"), "Who approves specs (users:<id>,<id>)?", pattern=r"users:[0-9]+(,[0-9]+)*"),
    Question(("gates", "plan_approvers"), "Who approves plans (users:<id>,<id>)?", pattern=r"users:[0-9]+(,[0-9]+)*"),
)


# --- detection ------------------------------------------------------------------------

def _branch_of_head(repo: Path) -> str | None:
    head = (repo / ".git" / "HEAD").read_text(encoding="ascii", errors="replace").strip()
    m = re.fullmatch(r"ref: refs/heads/([A-Za-z0-9._/-]{1,100})", head)
    return m.group(1) if m else None


def detect(repo: Path, blobs: Blobs) -> dict[tuple[str, ...], Any]:
    """Defaults from what the repo shows. Never from file contents beyond fixed names."""
    paths = {e.path for e in blobs.files()}
    remote = remote_repo(repo)
    out: dict[tuple[str, ...], Any] = {("key_pattern",): "^[0-9]+$"}
    if remote:
        out[("tracker", "repo")] = remote
        out[("git_host", "repo")] = remote
    if (branch := _branch_of_head(repo)):
        out[("git_host", "default_branch")] = branch
    makefile = blobs.read_text("Makefile") or ""
    if re.search(r"^test\s*:", makefile, re.MULTILINE):
        out[("test_command",)] = "make test"
    elif "go.mod" in paths:
        out[("test_command",)] = "go test ./..."
    elif "Cargo.toml" in paths:
        out[("test_command",)] = "cargo test"
    elif "package.json" in paths and '"test"' in (blobs.read_text("package.json") or ""):
        out[("test_command",)] = "npm test"
    tops = sorted({p.split("/", 1)[0] for p in paths if "/" in p})
    build = [f"^{t}/" for t in tops if t in ("src", "lib", "app", "pkg", "cmd", "internal", "tests", "test", "spec")]
    if build:
        out[("build_paths",)] = build
    return out


# --- config -------------------------------------------------------------------------

def skeleton() -> dict:
    """A new config: every slice key, `enabled: false`, nulls where unknown."""
    return {
        "version": 1, "enabled": False, "key_pattern": None,
        "tracker": {"type": "github-issues", "repo": None, "bot_account_id": None, "states": dict(LABELS),
                    "gate1_actors": None},
        "identities": {},
        "git_host": {"type": "github", "repo": None},
        "harness": {"type": "claude-code", "version": None, "model": None},
        "frameworks": {"enabled": ["openspec"],
                       "openspec": {"version": shipped.SHIPPED_FRAMEWORK_BLOCKS["openspec"]["version"]}},
        "gates": {"spec_approvers": None, "plan_approvers": None},
        "test_command": None, "build_paths": None,
    }


def _get(cfg: dict, path: tuple[str, ...]) -> Any:
    cur: Any = cfg
    for k in path:
        if not isinstance(cur, dict) or k not in cur:
            return None
        cur = cur[k]
    return cur


def _set(cfg: dict, path: tuple[str, ...], value: Any) -> None:
    cur = cfg
    for k in path[:-1]:
        cur = cur.setdefault(k, {})
    cur[path[-1]] = value


def null_paths(cfg: Any, prefix: tuple[str, ...] = ()) -> list[tuple[str, ...]]:
    if isinstance(cfg, dict):
        out = []
        for k, v in cfg.items():
            out += null_paths(v, (*prefix, k))
        return out
    return [prefix] if cfg is None else []


def parse_answer(q: Question, raw: str, default: Any) -> tuple[bool, Any]:
    """(ok, value). Empty takes the default; `?` means not known yet (null)."""
    raw = raw.strip()
    if raw == UNKNOWN:
        return True, None
    if raw == "":
        return (True, default) if default is not None else (False, None)
    if q.kind == "list":
        items = [x.strip() for x in raw.split(",") if x.strip()]
        for item in items:
            try:
                re.compile(item)
            except re.error:
                return False, None
        return bool(items), items
    if q.pattern and not re.fullmatch(q.pattern, raw):
        return False, None
    if q.path == ("key_pattern",):
        try:
            re.compile(raw)
        except re.error:
            return False, None
    return True, raw


def ask_all(cfg: dict, defaults: dict, ask: Callable[[str], str], only: set[tuple[str, ...]] | None) -> dict:
    """Ask each question whose path is in `only` (None: all). Re-ask until valid (13.5)."""
    cfg = copy.deepcopy(cfg)
    for q in QUESTIONS:
        if only is not None and q.path not in only:
            continue
        default = defaults.get(q.path)
        shown = ",".join(default) if isinstance(default, list) else default
        for _ in range(5):
            ok, value = parse_answer(q, ask(f"{q.text} [{shown if shown is not None else 'none'}; {UNKNOWN} = not known yet] "),
                                     default)
            if ok:
                if value is None and q.path in OMIT_WHEN_UNKNOWN:
                    _get(cfg, q.path[:-1]).pop(q.path[-1], None)
                else:
                    _set(cfg, q.path, value)
                break
        else:
            raise FactoryExit(Exit.CONFIG_INVALID, f"no valid answer for {'.'.join(q.path)}")
    return cfg


# --- proposal, draft and apply ------------------------------------------------------

@dataclass
class Proposal:
    head: str
    files: dict[str, str]                 # repo-relative path -> new content
    bases: dict[str, str]                 # path -> sha256 of the current file, or "-"
    findings: list = field(default_factory=list)

    @property
    def hash(self) -> str:
        h = hashlib.sha256(f"init v1\n{self.head}\n".encode())
        for path in sorted(self.files):
            h.update(f"{path}\0{self.bases[path]}\0".encode())
            h.update(hashlib.sha256(self.files[path].encode()).hexdigest().encode() + b"\n")
        return h.hexdigest()[:16]


def _dod_defaults() -> dict[str, str]:
    root = resources.files("factory") / "defaults" / "dod"
    return {f".factory/dod/{name}": (root / name).read_text(encoding="utf-8") for name in shipped.DOD_FILES}


def _file_sha(path: Path) -> str:
    if path.is_symlink():
        raise FactoryExit(Exit.REFUSED, f"{path.name} is a symlink; init writes no file through a link")
    if not path.exists():
        return "-"
    if not path.is_file():
        raise FactoryExit(Exit.REFUSED, f"{path} is not a regular file")
    return hashlib.sha256(path.read_bytes()).hexdigest()


def _safe_target(repo: Path, rel: str) -> Path:
    target = repo / rel
    cur = repo
    for part in Path(rel).parts[:-1]:
        cur = cur / part
        if cur.is_symlink() or (cur.exists() and not cur.is_dir()):
            raise FactoryExit(Exit.REFUSED, f"{cur.relative_to(repo)} is a link or not a folder")
    return target


def _write_new(repo: Path, rel: str, text: str) -> None:
    """Write through no link: a fresh O_EXCL temp file with a random name in
    the checked folder, then a rename (which replaces a link, never follows it)."""
    target = _safe_target(repo, rel)
    target.parent.mkdir(parents=True, exist_ok=True)
    _safe_target(repo, rel)  # again, after mkdir
    fd, tmp = tempfile.mkstemp(prefix=".factory-init-", dir=target.parent)
    try:
        with os.fdopen(fd, "w", encoding="utf-8") as fh:
            fh.write(text)
        os.chmod(tmp, 0o644)
        _safe_target(repo, rel)
        if target.is_symlink():
            raise FactoryExit(Exit.REFUSED, f"{rel} became a link")
        os.replace(tmp, target)
    except BaseException:
        Path(tmp).unlink(missing_ok=True)
        raise


def propose(repo: Path, answered: dict, existing: dict | None, blobs: Blobs) -> Proposal:
    cfg = copy.deepcopy(answered)
    findings = assess.assess(blobs, cfg)
    if assess.blockers(findings):
        cfg["enabled"] = False  # 13.7: a new blocker only ever turns the factory off
    if not null_paths(cfg):
        cfg["init"] = {"completed_by": __version__}
    else:
        cfg.pop("init", None)
    files = {config.CONFIG_REL.as_posix(): json.dumps(cfg, indent=2, ensure_ascii=False) + "\n",
             config.ASSESSMENT_REL.as_posix(): assess.report(findings)}
    for rel, text in _dod_defaults().items():
        if not (repo / rel).exists() and blobs.read(rel) is None:
            files[rel] = text  # only those that do not exist yet
    bases = {rel: _file_sha(_safe_target(repo, rel)) for rel in files}
    return Proposal(blobs.commit, files, bases, findings)


def _lf_lines(text: str) -> list[str]:
    """Split after each LF only, so no other character starts a line (ADR-0056)."""
    *lines, last = text.split("\n")
    return [line + "\n" for line in lines] + ([last] if last else [])


def shown_diff(old: str, new: str, rel: str) -> str:
    """The diff as a person reads it: repo text is escaped, tabs stay."""
    out = []
    for line in difflib.unified_diff(_lf_lines(old), _lf_lines(new), f"a/{rel}", f"b/{rel}"):
        body = line.removesuffix("\n")
        out.append("\t".join(printable(part) for part in body.split("\t")) + "\n")
        if body == line:
            out.append("\\ No newline at end of file\n")
    return "".join(out)


def diff(repo: Path, p: Proposal) -> str:
    out = []
    for rel in sorted(p.files):
        path = repo / rel
        old = path.read_bytes().decode("utf-8", "replace").replace("\r\n", "\n") if path.is_file() else ""
        out.append(shown_diff(old, p.files[rel], rel))
    return "".join(out)


def draft_path(repo: Path, home: Path) -> Path:
    tag = hashlib.sha256(str(repo.resolve()).encode()).hexdigest()[:16]
    return home / ".factory" / "drafts" / f"init-{tag}.json"


def save_draft(repo: Path, home: Path, answered: dict, p: Proposal) -> None:
    path = draft_path(repo, home)
    path.parent.mkdir(parents=True, exist_ok=True, mode=0o700)
    tmp = path.with_suffix(".tmp")
    fd = os.open(tmp, os.O_WRONLY | os.O_CREAT | os.O_TRUNC, 0o600)
    with os.fdopen(fd, "w", encoding="utf-8") as fh:
        json.dump({"version": 1, "head": p.head, "hash": p.hash, "config": answered}, fh)
    os.replace(tmp, path)


def _existing(blobs: Blobs) -> dict | None:
    found, cfg, refusal = blobs.committed_json(config.CONFIG_REL.as_posix())
    if refusal:
        raise FactoryExit(Exit.CONFIG_INVALID, refusal)
    if not found:
        return None
    report = config.validate(cfg)
    if report.problems:
        raise FactoryExit(Exit.CONFIG_INVALID, f"the committed config fails the schema ({len(report.problems)} problem(s))")
    return cfg


def run(repo: Path, mode: str, home: Path, out, ask: Callable[[str], str] | None = None,
        apply_hash: str | None = None) -> Exit:
    with Blobs(repo) as blobs:
        existing = _existing(blobs)
        defaults = detect(repo, blobs)

        if mode == "scan":
            base = existing or skeleton()
            for path, value in defaults.items():
                if _get(base, path) is None:
                    _set(base, path, value)
            out.write(assess.report(assess.assess(blobs, base)))
            return Exit.OK

        if mode == "ask":
            if ask is None:
                raise FactoryExit(Exit.CONFIG_INVALID, "init asks questions and needs a terminal; try --scan")
            base = existing if existing is not None else skeleton()
            only = set(null_paths(base)) if existing is not None else None
            answered = ask_all(base, defaults, ask, only)
            p = propose(repo, answered, existing, blobs)
            out.write(assess.report(p.findings))
            out.write(diff(repo, p))
            save_draft(repo, home, answered, p)
            out.write(f"\nReview the diff, then run: factory init --apply {p.hash}\n")
            left = null_paths(answered)
            if left:
                out.write(f"Not known yet ({len(left)}): {', '.join('.'.join(x) for x in left)}. Rerun init later.\n")
            return Exit.OK

        # apply
        path = draft_path(repo, home)
        if not path.is_file():
            raise FactoryExit(Exit.REFUSED, "no init draft; run factory init first")
        draft = json.loads(path.read_text(encoding="utf-8"))
        if draft.get("hash") != apply_hash or draft.get("head") != blobs.commit:
            raise FactoryExit(Exit.REFUSED, "the hash or HEAD differs from the draft; run factory init again")
        p = propose(repo, draft["config"], existing, blobs)
        if p.hash != apply_hash:
            raise FactoryExit(Exit.REFUSED, "a target file or the scan changed since the draft; run factory init again")
        for rel, text in sorted(p.files.items()):
            _write_new(repo, rel, text)
            out.write(f"wrote {rel}\n")
        path.unlink()
        out.write("Open a PR with these files. Set `enabled: true` by hand once no blocker is left.\n")
        return Exit.OK
