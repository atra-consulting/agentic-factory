"""Project config: schema, validation and effective values.

Design 8.6 (schema), 13.8 (init complete), 13.9 (`config validate`).
Unknown keys and unknown enum values fail closed (exit 4).
While `enabled` is false, a required key may be null.
"""

from __future__ import annotations

import copy
import re
import shlex
import string
from dataclasses import dataclass
from pathlib import Path
from typing import Any, Callable

from factory import approvers, dod, envcheck, jsonio, regexsubset, shipped
from factory.paths import is_safe_relative

CONFIG_REL = Path(".factory") / "config.json"
ASSESSMENT_REL = Path(".factory") / "assessment.md"
DOD_DIR_REL = Path(".factory") / "dod"


@dataclass(frozen=True)
class Problem:
    path: str
    message: str

    def __str__(self) -> str:
        return f"{self.path}: {self.message}"


class _Ctx:
    def __init__(self, enabled: bool):
        self.enabled = enabled
        self.problems: list[Problem] = []
        self.nulls: list[str] = []

    def add(self, path: str, message: str) -> None:
        self.problems.append(Problem(path, message))


# --- small type checks -------------------------------------------------------

def _is_int(v: Any) -> bool:
    return isinstance(v, int) and not isinstance(v, bool)


def _join(base: str, key: str) -> str:
    return f"{base}.{key}" if base else key


def _object(ctx: _Ctx, path: str, value: Any, allowed: dict[str, bool]) -> dict | None:
    """Check an object: known keys only, required keys present.

    `allowed` maps key -> required. Returns the dict or None.
    """
    if not isinstance(value, dict):
        ctx.add(path or "(root)", "must be an object")
        return None
    for key in value:
        if key not in allowed:
            ctx.add(_join(path, key), "unknown key")
    for key, required in allowed.items():
        if required and key not in value:
            ctx.add(_join(path, key), "required key is missing")
    return value


def _present(ctx: _Ctx, obj: dict, path: str, key: str, required: bool) -> tuple[bool, Any]:
    """Return (check_it, value). Handles absent keys and nulls."""
    if key not in obj:
        return False, None
    value = obj[key]
    full = _join(path, key)
    if value is None:
        if required:
            ctx.nulls.append(full)
            if ctx.enabled:
                ctx.add(full, "is null, but `enabled` is true")
        else:
            ctx.add(full, "may not be null")
        return False, None
    return True, value


def _str(ctx: _Ctx, path: str, v: Any, pattern: str | None = None, what: str = "") -> bool:
    if not isinstance(v, str) or not v:
        ctx.add(path, "must be a non-empty string")
        return False
    if pattern and not re.fullmatch(pattern, v):
        ctx.add(path, f"must be {what or 'well-formed'}")
        return False
    return True


def _bool(ctx: _Ctx, path: str, v: Any) -> bool:
    if not isinstance(v, bool):
        ctx.add(path, "must be true or false")
        return False
    return True


def _pos_int(ctx: _Ctx, path: str, v: Any) -> bool:
    if not _is_int(v) or v < 1:
        ctx.add(path, "must be a whole number of 1 or more")
        return False
    return True


def _enum(ctx: _Ctx, path: str, v: Any, values: tuple[str, ...]) -> bool:
    if v not in values or not isinstance(v, str):
        ctx.add(path, f"must be one of {', '.join(values)}")
        return False
    return True


REGEX_MAX_LEN = 1000


def _safe_compile(pattern: str, flags: int = 0) -> tuple[re.Pattern | None, str]:
    """Compile, catching every error `re` can raise. Returns (regex, error)."""
    if len(pattern) > REGEX_MAX_LEN:
        return None, f"regex is longer than {REGEX_MAX_LEN} characters"
    if why := regexsubset.problem(pattern):
        return None, why
    try:
        return re.compile(pattern, flags), ""
    except (re.error, OverflowError, RecursionError, ValueError, MemoryError) as exc:
        return None, f"regex does not compile: {exc or type(exc).__name__}"


def _regex(ctx: _Ctx, path: str, v: Any, groups: int | None = None) -> bool:
    if not isinstance(v, str) or not v:
        ctx.add(path, "must be a non-empty regex string")
        return False
    rx, error = _safe_compile(v, re.IGNORECASE)
    if rx is None:
        ctx.add(path, error)
        return False
    if groups is not None and rx.groups != groups:
        ctx.add(path, f"regex must have exactly {groups} capture group(s), has {rx.groups}")
        return False
    return True


def _list(ctx: _Ctx, path: str, v: Any, item: Callable[[str, Any], bool], non_empty: bool = False) -> bool:
    if not isinstance(v, list):
        ctx.add(path, "must be a list")
        return False
    if non_empty and not v:
        ctx.add(path, "must not be empty")
        return False
    ok = True
    for i, entry in enumerate(v):
        ok = item(f"{path}[{i}]", entry) and ok
    return ok


def _str_map(ctx: _Ctx, path: str, v: Any, key_re: str, key_what: str, value_re: str | None = None,
             value_what: str = "") -> bool:
    if not isinstance(v, dict):
        ctx.add(path, "must be an object")
        return False
    ok = True
    for key, value in v.items():
        if not re.fullmatch(key_re, key):
            ctx.add(_join(path, key), f"key must be {key_what}")
            ok = False
        if not isinstance(value, str):
            ctx.add(_join(path, key), "value must be a string")
            ok = False
        elif value_re and not re.fullmatch(value_re, value):
            ctx.add(_join(path, key), f"value must be {value_what}")
            ok = False
    return ok


def _approver(ctx: _Ctx, path: str, v: Any) -> bool:
    try:
        approvers.parse(v)
    except ValueError as exc:
        ctx.add(path, str(exc))
        return False
    return True


ENV_NAME = r"[A-Za-z_][A-Za-z0-9_]*"
OWNER_REPO = r"[A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+"
EXACT_VERSION = r"[0-9]+\.[0-9]+\.[0-9]+(?:[-+][0-9A-Za-z.-]+)?"


# --- sections ----------------------------------------------------------------

def _check_tracker(ctx: _Ctx, cfg: dict, test_enabled: bool) -> None:
    obj = _object(ctx, "tracker", cfg["tracker"], {
        "type": True, "site": False, "repo": False, "bot_account_id": True, "states": True,
        "gate1_actors": True, "comment_authors": False, "reporters": False, "state_field": False,
    })
    if obj is None:
        return
    ok, ttype = _present(ctx, obj, "tracker", "type", True)
    if ok and not _enum(ctx, "tracker.type", ttype, shipped.TRACKER_TYPES):
        ttype = None
    elif not ok:
        ttype = None

    # site for Jira and YouTrack, repo for GitHub Issues.
    if ttype == "github-issues":
        if "site" in obj:
            ctx.add("tracker.site", "not used by github-issues; set tracker.repo")
        if "repo" not in obj:
            ctx.add("tracker.repo", "required key is missing")
        ok, v = _present(ctx, obj, "tracker", "repo", True)
        if ok:
            _str(ctx, "tracker.repo", v, OWNER_REPO, "`owner/repo`")
    elif ttype in ("jira-cloud", "youtrack"):
        if "repo" in obj:
            ctx.add("tracker.repo", f"not used by {ttype}; set tracker.site")
        if "site" not in obj:
            ctx.add("tracker.site", "required key is missing")
        ok, v = _present(ctx, obj, "tracker", "site", True)
        if ok:
            _str(ctx, "tracker.site", v, r"https://[^\s/]+(?:/[^\s]*)?", "an https:// URL")

    ok, v = _present(ctx, obj, "tracker", "state_field", False)
    if ok:
        if ttype != "youtrack":
            ctx.add("tracker.state_field", "only youtrack keeps the factory state in a field of its own")
        else:
            _str(ctx, "tracker.state_field", v, r"[A-Za-z0-9][A-Za-z0-9 _.-]{0,59}", "a field name")

    ok, v = _present(ctx, obj, "tracker", "bot_account_id", True)
    if ok:
        _str(ctx, "tracker.bot_account_id", v)
        if ttype == "youtrack" and isinstance(v, str) and not re.fullmatch(r"[0-9]{1,20}-[0-9]{1,20}", v):
            ctx.add("tracker.bot_account_id", "a YouTrack user ID looks like 1-5")

    ok, v = _present(ctx, obj, "tracker", "gate1_actors", True)
    if ok:
        _approver(ctx, "tracker.gate1_actors", v)

    ok, v = _present(ctx, obj, "tracker", "comment_authors", False)
    if ok:
        def author(p: str, e: Any) -> bool:
            if isinstance(e, str) and e.startswith("group:"):
                return _approver(ctx, p, e)
            return _enum(ctx, p, e, shipped.COMMENT_AUTHOR_NAMES)
        if _list(ctx, "tracker.comment_authors", v, author, non_empty=True) and len(set(v)) != len(v):
            ctx.add("tracker.comment_authors", "lists an entry twice")

    ok, v = _present(ctx, obj, "tracker", "reporters", False)
    if ok and v != "gate1_actors":
        _approver(ctx, "tracker.reporters", v)

    ok, states = _present(ctx, obj, "tracker", "states", True)
    if ok:
        _check_states(ctx, states, ttype, test_enabled)


def _check_states(ctx: _Ctx, states: Any, ttype: str | None, test_enabled: bool) -> None:
    path = "tracker.states"
    if not isinstance(states, dict):
        ctx.add(path, "must be an object")
        return
    # GitHub labels and the YouTrack factory field: no value means backlog or done.
    unmapped = shipped.GITHUB_UNMAPPED_STATES if ttype in ("github-issues", "youtrack") else ()
    for key in states:
        if key not in shipped.STATES:
            ctx.add(_join(path, key), "unknown state")
        elif key in unmapped:
            ctx.add(_join(path, key), f"{ttype} does not map this state: an empty value means {key}")
    for key in shipped.STATES:
        if key in unmapped or (key == "test" and not test_enabled):
            continue
        if key not in states:
            ctx.add(_join(path, key), "state is not mapped")
    seen: dict[str, str] = {}
    for key, value in states.items():
        if value is None:
            ctx.nulls.append(_join(path, key))
            if ctx.enabled:
                ctx.add(_join(path, key), "is null, but `enabled` is true")
            continue
        if not isinstance(value, str) or not value:
            ctx.add(_join(path, key), "must be a non-empty string")
            continue
        folded = value.casefold()
        if folded in seen:
            ctx.add(_join(path, key), f"shares its status or label with `{seen[folded]}`")
        else:
            seen[folded] = key


def _check_youtrack_identities(ctx: _Ctx, cfg: dict) -> None:
    """YouTrack accounts are not GitHub accounts. GitHub teams (`group:`) and
    CODEOWNERS logins would match a YouTrack user by name only: refused."""
    tracker = cfg.get("tracker") if isinstance(cfg.get("tracker"), dict) else {}
    if tracker.get("type") != "youtrack":
        return
    authors = tracker.get("comment_authors")
    if not isinstance(authors, (list, str, dict)):  # a number or bool: the type check reports it
        authors = []
    if "codeowners" in authors:
        ctx.add("tracker.comment_authors", "codeowners names GitHub logins; not usable with youtrack")
    gates = cfg.get("gates") if isinstance(cfg.get("gates"), dict) else {}
    specs = {"tracker.gate1_actors": tracker.get("gate1_actors"), "tracker.reporters": tracker.get("reporters"),
             **{f"gates.{k}": gates.get(k) for k in ("intent_approvers", "spec_approvers", "plan_approvers")}}
    for i, e in enumerate(authors):
        specs[f"tracker.comment_authors[{i}]"] = e
    for path, v in specs.items():
        if isinstance(v, str) and v.startswith("group:"):
            ctx.add(path, "group: names a GitHub team; use users: with YouTrack user IDs")


def _check_git_host(ctx: _Ctx, cfg: dict) -> None:
    obj = _object(ctx, "git_host", cfg["git_host"], {
        "type": True, "repo": True, "default_branch": False, "status_context": False,
    })
    if obj is None:
        return
    ok, v = _present(ctx, obj, "git_host", "type", True)
    if ok:
        _enum(ctx, "git_host.type", v, shipped.HOST_TYPES)
    ok, v = _present(ctx, obj, "git_host", "repo", True)
    if ok:
        _str(ctx, "git_host.repo", v, OWNER_REPO, "`owner/repo`")
    ok, v = _present(ctx, obj, "git_host", "default_branch", False)
    if ok:
        _str(ctx, "git_host.default_branch", v, r"[A-Za-z0-9._/-]+", "a branch name")
    ok, v = _present(ctx, obj, "git_host", "status_context", False)
    if ok:
        _str(ctx, "git_host.status_context", v)


def _check_harness(ctx: _Ctx, cfg: dict) -> None:
    obj = _object(ctx, "harness", cfg["harness"], {
        "type": True, "version": True, "model": True, "project_config_allow": False,
    })
    if obj is None:
        return
    ok, v = _present(ctx, obj, "harness", "type", True)
    if ok:
        _enum(ctx, "harness.type", v, shipped.HARNESS_TYPES)
    for key in ("version", "model"):
        ok, v = _present(ctx, obj, "harness", key, True)
        if ok:
            _str(ctx, f"harness.{key}", v)
    ok, v = _present(ctx, obj, "harness", "project_config_allow", False)
    if ok:
        _list(ctx, "harness.project_config_allow", v, lambda p, e: _str(ctx, p, e))


def _refused_prefix_program(program: str) -> bool:
    """True when a `shell(prefix:...)` entry names a program that runs others."""
    name = program.replace("\\", "/").rsplit("/", 1)[-1].casefold()
    if name.endswith(".exe"):
        name = name[:-4]
    if not name or "=" in name:  # `VAR=x prog` runs prog with a changed env
        return True
    if name in shipped.PREFIX_REFUSED:
        return True
    return name.startswith(shipped.PREFIX_REFUSED_STEMS)


def _check_tool(ctx: _Ctx, path: str, entry: Any) -> bool:
    """Factory allowlist syntax (9.1)."""
    if not isinstance(entry, str):
        ctx.add(path, "must be a string")
        return False
    if entry in ("read", "edit", "write"):
        return True
    m = re.fullmatch(r"shell\((prefix:)?(.+)\)", entry)
    if not m:
        ctx.add(path, "must be read, edit, write, shell(<exact argv>) or shell(prefix:<argv prefix>)")
        return False
    try:
        argv = shlex.split(m.group(2))
    except ValueError as exc:
        ctx.add(path, f"cannot split argv: {exc}")
        return False
    if not argv:
        ctx.add(path, "argv is empty")
        return False
    for part in argv:
        if re.search(r"[{}]", part.replace("{change}", "")):
            ctx.add(path, "only the {change} placeholder is allowed")
            return False
    if not re.fullmatch(r"[A-Za-z0-9][A-Za-z0-9._+-]*", argv[0]):
        # A path such as ./gradlew or node_modules/.bin/x runs repo code (9.1).
        ctx.add(path, "the program must be a bare name found on PATH, not a path")
        return False
    if argv[0] not in shipped.FRAMEWORK_PROGRAMS or _refused_prefix_program(argv[0]):
        ctx.add(path, "shell entries must name a framework CLI ("
                + ", ".join(shipped.FRAMEWORK_PROGRAMS) + ")")
        return False
    if m.group(1) and len(argv) < 2:
        ctx.add(path, "prefix entries need a fixed subcommand")
        return False
    if m.group(1) and _refused_prefix_program(argv[0]):
        ctx.add(path, f"prefix entries may not name an interpreter, shell, wrapper or runner: `{argv[0]}`")
        return False
    return True


def _check_prompt(ctx: _Ctx, path: str, v: Any) -> bool:
    if not isinstance(v, str) or not v:
        ctx.add(path, "must be a non-empty string")
        return False
    try:
        parsed = list(string.Formatter().parse(v))
    except ValueError as exc:
        ctx.add(path, f"bad placeholder: {exc}")
        return False
    for _literal, field, spec, conv in parsed:
        if field is None:
            continue
        if field not in shipped.PROMPT_PLACEHOLDERS or spec or conv:
            ctx.add(path, f"unknown placeholder {{{field}}}; allowed: "
                    + ", ".join("{" + p + "}" for p in shipped.PROMPT_PLACEHOLDERS))
            return False
    return True


_BLOCK_FIELDS: dict[str, str] = {
    "version": "version",
    "spec_change_re": "regex1", "doc_paths": "regexes", "spec_files": "regexes",
    "plan_files": "regexes", "spec_required": "files", "plan_required": "files",
    "spec_main": "file", "intent_skill": "optstr", "spec_skill": "optstr",
    "plan_skill": "optstr", "test_skill": "optstr", "intent_file": "file", "test_file": "file",
    "spec_prompts": "prompts", "plan_prompts": "prompts", "build_prompts": "prompts",
    "revise_prompt": "optprompt", "plan_tools": "tools", "build_tools": "tools",
    "build_writable_spec": "str", "env": "env", "forbidden_env": "env",
}


def _check_block_field(ctx: _Ctx, path: str, kind: str, v: Any) -> None:
    if kind == "version":
        # Null means "not pinned yet". Floating versions (latest, ranges) fail.
        if v is not None:
            _str(ctx, path, v, EXACT_VERSION, "an exact version such as 1.2.3")
    elif kind == "regex1":
        _regex(ctx, path, v, groups=1)
    elif kind == "regexes":
        _list(ctx, path, v, lambda p, e: _regex(ctx, p, e))
    elif kind == "files":
        _list(ctx, path, v, lambda p, e: _file(ctx, p, e))
    elif kind == "file":
        _file(ctx, path, v)
    elif kind == "optstr":
        if v is not None:
            _str(ctx, path, v)
    elif kind == "str":
        _str(ctx, path, v)
    elif kind == "prompts":
        _list(ctx, path, v, lambda p, e: _check_prompt(ctx, p, e))
    elif kind == "optprompt":
        if v is not None:
            _check_prompt(ctx, path, v)
    elif kind == "tools":
        _list(ctx, path, v, lambda p, e: _check_tool(ctx, p, e))
    elif kind == "env":
        _str_map(ctx, path, v, ENV_NAME, "an environment variable name")


def _file(ctx: _Ctx, path: str, v: Any) -> bool:
    if not isinstance(v, str) or not is_safe_relative(v):
        ctx.add(path, "must be a relative file name with no `..`")
        return False
    return True


def _check_frameworks(ctx: _Ctx, cfg: dict) -> list[str]:
    """Return the enabled framework names that passed the enum check."""
    allowed = {"enabled": True, "default": False, "label_prefix": False}
    allowed.update({name: False for name in shipped.FRAMEWORKS})
    obj = _object(ctx, "frameworks", cfg["frameworks"], allowed)
    if obj is None:
        return []
    enabled: list[str] = []
    ok, v = _present(ctx, obj, "frameworks", "enabled", True)
    if ok and _list(ctx, "frameworks.enabled", v,
                    lambda p, e: _enum(ctx, p, e, shipped.FRAMEWORKS), non_empty=True):
        if len(set(v)) != len(v):
            ctx.add("frameworks.enabled", "lists a framework twice")
        enabled = list(dict.fromkeys(v))
    ok, v = _present(ctx, obj, "frameworks", "default", False)
    if ok and _enum(ctx, "frameworks.default", v, shipped.FRAMEWORKS) and enabled and v not in enabled:
        ctx.add("frameworks.default", "must be one of frameworks.enabled")
    ok, v = _present(ctx, obj, "frameworks", "label_prefix", False)
    if ok:
        _str(ctx, "frameworks.label_prefix", v, r"[a-z0-9:_-]+", "lowercase letters, digits, `:`, `_` or `-`")

    for name in shipped.FRAMEWORKS:
        path = f"frameworks.{name}"
        block = obj.get(name)
        if block is not None and not isinstance(block, dict):
            ctx.add(path, "must be an object")
            continue
        block = block or {}
        if "install" in block:
            ctx.add(f"{path}.install", "cannot be set in config; the install argv comes from the core's table (13.9)")
        for key in block:
            if key not in _BLOCK_FIELDS and key != "install":
                ctx.add(_join(path, key), "unknown key")
        shipped_block = shipped.SHIPPED_FRAMEWORK_BLOCKS.get(name)
        if name in enabled and shipped_block is None:
            for key in _BLOCK_FIELDS:
                if key not in block:
                    ctx.add(_join(path, key), "required key is missing; no shipped block exists for this framework")
        for key, kind in _BLOCK_FIELDS.items():
            if key in block:
                _check_block_field(ctx, _join(path, key), kind, block[key])
        if name in enabled and (shipped_block is not None or "version" in block):
            effective_version = block.get("version", (shipped_block or {}).get("version"))
            if effective_version is None:
                ctx.nulls.append(f"{path}.version")
                if ctx.enabled:
                    ctx.add(f"{path}.version", "no pinned version, but `enabled` is true")
    return enabled


def _check_phases(ctx: _Ctx, cfg: dict) -> bool:
    """Return whether the test phase is on."""
    if "phases" not in cfg:
        return False
    obj = _object(ctx, "phases", cfg["phases"], {p: False for p in shipped.PHASES})
    if obj is None:
        return False
    test_enabled = False
    for phase in shipped.QUESTION_PHASES:
        if phase not in obj:
            continue
        path = f"phases.{phase}"
        p = _object(ctx, path, obj[phase], {"eagerness": False, "max_rounds": False,
                                            "max_questions": False, "topics": False})
        if p is None:
            continue
        if "eagerness" in p:
            _enum(ctx, f"{path}.eagerness", p["eagerness"], shipped.EAGERNESS)
        for key in ("max_rounds", "max_questions"):
            if key in p:
                _pos_int(ctx, f"{path}.{key}", p[key])
        if "topics" in p:
            _list(ctx, f"{path}.topics", p["topics"], lambda q, e: _str(ctx, q, e))
    if "test" in obj:
        t = _object(ctx, "phases.test", obj["test"], {"enabled": False})
        if t is not None and "enabled" in t and _bool(ctx, "phases.test.enabled", t["enabled"]):
            test_enabled = t["enabled"]
    return test_enabled


def _check_gates(ctx: _Ctx, cfg: dict) -> None:
    obj = _object(ctx, "gates", cfg["gates"], {
        "four_eyes": False, "risk_acceptance": False, "intent_approvers": False,
        "spec_approvers": True, "plan_approvers": True,
        "readiness_check": False, "readiness_file": False,
    })
    if obj is None:
        return
    four_eyes = True
    ok, v = _present(ctx, obj, "gates", "four_eyes", False)
    if ok and _bool(ctx, "gates.four_eyes", v):
        four_eyes = v
    if not four_eyes:
        if "risk_acceptance" not in obj:
            ctx.add("gates.risk_acceptance", "required when gates.four_eyes is false")
    if "risk_acceptance" in obj:
        ra = _object(ctx, "gates.risk_acceptance", obj["risk_acceptance"],
                     {"who": True, "date": True, "reason": True})
        if ra is not None:
            if "who" in ra:
                _str(ctx, "gates.risk_acceptance.who", ra["who"])
            if "date" in ra:
                _str(ctx, "gates.risk_acceptance.date", ra["date"], r"[0-9]{4}-[0-9]{2}-[0-9]{2}", "a date YYYY-MM-DD")
            if "reason" in ra:
                _str(ctx, "gates.risk_acceptance.reason", ra["reason"])
    for key, required in (("intent_approvers", False), ("spec_approvers", True), ("plan_approvers", True)):
        ok, v = _present(ctx, obj, "gates", key, required)
        if ok:
            _approver(ctx, f"gates.{key}", v)
    ok, v = _present(ctx, obj, "gates", "readiness_check", False)
    if ok:
        _bool(ctx, "gates.readiness_check", v)
    ok, v = _present(ctx, obj, "gates", "readiness_file", False)
    if ok and _str(ctx, "gates.readiness_file", v, r"\.factory/dod/[^/]+", "a file under `.factory/dod/`"):
        _file(ctx, "gates.readiness_file", v)


def _check_simple_sections(ctx: _Ctx, cfg: dict) -> None:
    if "debug" in cfg:
        d = _object(ctx, "debug", cfg["debug"], {"trace": False})
        if d is not None and "trace" in d:
            _bool(ctx, "debug.trace", d["trace"])
    if "intake" in cfg:
        d = _object(ctx, "intake", cfg["intake"], {"intent_heading": False, "spec_heading": False})
        if d is not None:
            for key in ("intent_heading", "spec_heading"):
                if key in d:
                    _str(ctx, f"intake.{key}", d[key], r"[^\n#]+", "one line with no `#`")
            if d.get("intent_heading") is not None and d.get("intent_heading") == d.get("spec_heading"):
                ctx.add("intake.spec_heading", "must differ from intake.intent_heading")
    if "artifacts" in cfg:
        d = _object(ctx, "artifacts", cfg["artifacts"], {"tag": False, "attach": False, "post_merge_links": False})
        if d is not None:
            if "tag" in d:
                _bool(ctx, "artifacts.tag", d["tag"])
            if "attach" in d:
                _enum(ctx, "artifacts.attach", d["attach"], shipped.ATTACH_MODES)
            if "post_merge_links" in d:
                _bool(ctx, "artifacts.post_merge_links", d["post_merge_links"])
    if "caps" in cfg:
        d = _object(ctx, "caps", cfg["caps"], {k: False for k in shipped.CAP_DEFAULTS})
        if d is not None:
            for key, v in d.items():
                if key in shipped.CAP_DEFAULTS:
                    _pos_int(ctx, f"caps.{key}", v)


def _check_lists(ctx: _Ctx, cfg: dict) -> None:
    ok, v = _present(ctx, cfg, "", "build_paths", True)
    if ok:
        _list(ctx, "build_paths", v, lambda p, e: _regex(ctx, p, e), non_empty=True)
    ok, v = _present(ctx, cfg, "", "protected_paths", False)
    if ok:
        _list(ctx, "protected_paths", v, lambda p, e: _regex(ctx, p, e))
    ok, v = _present(ctx, cfg, "", "test_command", True)
    if ok and _str(ctx, "test_command", v):
        try:
            if not shlex.split(v):
                ctx.add("test_command", "splits into an empty argv")
        except ValueError as exc:
            ctx.add("test_command", f"cannot split with shlex: {exc}")
    ok, v = _present(ctx, cfg, "", "forbidden_flags", False)
    if ok:
        if not isinstance(v, dict):
            ctx.add("forbidden_flags", "must be an object")
        else:
            for name, flags in v.items():
                path = _join("forbidden_flags", name)
                if not re.fullmatch(r"[a-z0-9-]+", name):
                    ctx.add(path, "key must be a harness name")
                _list(ctx, path, flags, lambda p, e: _str(ctx, p, e, r"-[^\s]+", "a flag starting with `-`"))
    ok, v = _present(ctx, cfg, "", "forbidden_env", False)
    if ok:
        _str_map(ctx, "forbidden_env", v, ENV_NAME, "an environment variable name")
        if isinstance(v, dict):
            fws = shipped.FRAMEWORKS
            for name, value in v.items():
                if isinstance(value, str) and (why := envcheck.forbidden_env_problem(name, value, fws)):
                    ctx.add(_join("forbidden_env", name), why)


MERGED_BLOCK_MAPS = ("env", "forbidden_env")


def merged_block(name: str, file_block: Any) -> dict:
    """Shipped block, overridden field by field by the file block.

    `env` and `forbidden_env` merge: the file adds entries, and shipped
    entries stay (8.6: framework blocks add, never remove).
    """
    block = copy.deepcopy(shipped.SHIPPED_FRAMEWORK_BLOCKS.get(name) or {})
    if not isinstance(file_block, dict):
        return block
    for key, value in file_block.items():
        if key in MERGED_BLOCK_MAPS and isinstance(value, dict) and isinstance(block.get(key), dict):
            merged = dict(value)
            merged.update(block[key])  # shipped entries win
            block[key] = merged
        else:
            block[key] = copy.deepcopy(value)
    return block


def _check_shipped_block_maps(ctx: _Ctx, fw: dict, enabled_frameworks: list[str]) -> None:
    for name in enabled_frameworks:
        file_block = fw.get(name)
        shipped_block = shipped.SHIPPED_FRAMEWORK_BLOCKS.get(name) or {}
        if not isinstance(file_block, dict):
            continue
        for key in MERGED_BLOCK_MAPS:
            mine, theirs = file_block.get(key), shipped_block.get(key)
            if not isinstance(mine, dict) or not isinstance(theirs, dict):
                continue
            for var, value in mine.items():
                if var in theirs and theirs[var] != value:
                    ctx.add(f"frameworks.{name}.{key}.{var}",
                            f"may not change the shipped value {theirs[var]!r}")


def _check_env_rules(ctx: _Ctx, cfg: dict, enabled_frameworks: list[str]) -> None:
    """Check 8 of 13.9: shipped env rules stay; blocks add, never loosen."""
    rules: dict[str, tuple[str, str]] = {k: (v, "shipped") for k, v in shipped.SHIPPED_FORBIDDEN_ENV.items()}

    def add_rules(source: str, path: str, mapping: Any) -> None:
        if not isinstance(mapping, dict):
            return
        for name, value in mapping.items():
            if not isinstance(value, str):
                continue
            if name in rules and rules[name][0] != value:
                ctx.add(_join(path, name), f"conflicts with the {rules[name][1]} rule {name}={rules[name][0]!r}")
            else:
                rules.setdefault(name, (value, source))

    add_rules("top-level", "forbidden_env", cfg.get("forbidden_env"))
    fw = cfg.get("frameworks") if isinstance(cfg.get("frameworks"), dict) else {}
    _check_shipped_block_maps(ctx, fw, enabled_frameworks)
    for name in enabled_frameworks:
        block = merged_block(name, fw.get(name))
        add_rules(f"frameworks.{name}", f"frameworks.{name}.forbidden_env", block.get("forbidden_env"))
    for name in enabled_frameworks:
        block = merged_block(name, fw.get(name))
        env = block.get("env")
        if not isinstance(env, dict):
            continue
        for var, value in env.items():
            why = envcheck.framework_env_problem(name, var) if isinstance(var, str) else "must be a string"
            if why is not None:
                ctx.add(f"frameworks.{name}.env.{var}", why)
                continue
            if var in rules:
                want = rules[var][0]
                if want == "":
                    ctx.add(f"frameworks.{name}.env.{var}", "sets a variable that a forbidden_env rule says must be unset")
                elif value != want:
                    ctx.add(f"frameworks.{name}.env.{var}", f"must equal {want!r} by a forbidden_env rule")


def _check_tools_not_test_command(ctx: _Ctx, cfg: dict, enabled_frameworks: list[str]) -> None:
    """9.1: a shell entry never runs `test_command`; the test job does."""
    test_command = cfg.get("test_command")
    if not isinstance(test_command, str):
        return
    try:
        test_argv = shlex.split(test_command)
    except ValueError:
        return
    fw = cfg.get("frameworks") if isinstance(cfg.get("frameworks"), dict) else {}
    for name in enabled_frameworks:
        block = merged_block(name, fw.get(name))
        for key in ("plan_tools", "build_tools"):
            entries = block.get(key)
            if not isinstance(entries, list):
                continue
            for i, entry in enumerate(entries):
                m = re.fullmatch(r"shell\((prefix:)?(.+)\)", entry) if isinstance(entry, str) else None
                if not m:
                    continue
                try:
                    argv = shlex.split(m.group(2))
                except ValueError:
                    continue
                # Same program as test_command: it could run the tests, or any
                # target of the same runner. Refuse it (9.1).
                if argv and test_argv and argv[0].rsplit("/", 1)[-1].casefold() == \
                        test_argv[0].rsplit("/", 1)[-1].casefold():
                    ctx.add(f"frameworks.{name}.{key}[{i}]",
                            "uses the test_command program; only the test job runs it")


def _check_dod(ctx: _Ctx, repo: Path) -> None:
    for name in shipped.DOD_FILES:
        rel = DOD_DIR_REL / name
        path = repo / rel
        label = rel.as_posix()
        if path.is_symlink() or not path.is_file():
            ctx.add(label, "definition-of-done file is missing (or not a regular file)")
            continue
        try:
            text = path.read_text(encoding="utf-8")
        except (OSError, UnicodeDecodeError) as exc:
            ctx.add(label, f"cannot read as UTF-8: {exc}")
            continue
        try:
            dod.parse(text)
        except (dod.DodError, ValueError) as exc:
            ctx.add(label, str(exc))


# --- public API ----------------------------------------------------------------

TOP_LEVEL: dict[str, bool] = {
    "version": True, "init": False, "enabled": False, "key_pattern": True, "tracker": True,
    "identities": True, "git_host": True, "harness": True, "frameworks": True, "phases": False,
    "gates": True, "debug": False, "intake": False, "artifacts": False, "test_command": False,
    "build_paths": True, "protected_paths": False, "caps": False, "forbidden_flags": False,
    "forbidden_env": False,
}


@dataclass
class Report:
    problems: list[Problem]
    nulls: list[str]
    enabled: bool

    @property
    def ok(self) -> bool:
        return not self.problems


def validate(cfg: Any, repo: Path | None = None) -> Report:
    """Run the offline checks of 13.9. `repo` enables the DoD file check."""
    enabled = isinstance(cfg, dict) and cfg.get("enabled") is True
    ctx = _Ctx(enabled)
    if _object(ctx, "", cfg, TOP_LEVEL) is None:
        return Report(ctx.problems, ctx.nulls, enabled)

    if "version" in cfg and (not _is_int(cfg["version"]) or cfg["version"] != 1):
        ctx.add("version", "must be 1")

    if "enabled" in cfg:
        if cfg["enabled"] is None:
            ctx.add("enabled", "may not be null")
        else:
            _bool(ctx, "enabled", cfg["enabled"])

    if "init" in cfg:
        init = _object(ctx, "init", cfg["init"], {"completed_by": True})
        if init is not None and "completed_by" in init:
            _str(ctx, "init.completed_by", init["completed_by"])

    ok, v = _present(ctx, cfg, "", "key_pattern", True)
    if ok and _str(ctx, "key_pattern", v):
        rx, error = _safe_compile(v)
        if rx is None:
            ctx.add("key_pattern", error)

    ok, v = _present(ctx, cfg, "", "identities", True)
    if ok and _str_map(ctx, "identities", v, r"[A-Za-z0-9._:@-]+", "a tracker account ID",
                       r"[0-9]+", "a numeric host user ID"):
        values = list(v.values())
        if len(set(values)) != len(values):
            ctx.add("identities", "must be one-to-one; a host user ID appears twice")

    test_enabled = _check_phases(ctx, cfg)
    _check_youtrack_identities(ctx, cfg)
    for key, fn in (("tracker", lambda: _check_tracker(ctx, cfg, test_enabled)),
                    ("git_host", lambda: _check_git_host(ctx, cfg)),
                    ("harness", lambda: _check_harness(ctx, cfg)),
                    ("gates", lambda: _check_gates(ctx, cfg))):
        ok, _ = _present(ctx, cfg, "", key, True)
        if ok:
            fn()
    enabled_frameworks: list[str] = []
    ok, _ = _present(ctx, cfg, "", "frameworks", True)
    if ok:
        enabled_frameworks = _check_frameworks(ctx, cfg)
    _check_simple_sections(ctx, cfg)
    _check_lists(ctx, cfg)
    _check_env_rules(ctx, cfg, enabled_frameworks)
    _check_tools_not_test_command(ctx, cfg, enabled_frameworks)

    if enabled and "init" not in cfg:
        ctx.add("init", "the init block is missing, but `enabled` is true (13.8)")
    if repo is not None:
        _check_dod(ctx, repo)

    _walk_nulls(ctx, cfg)

    # Stable order: by path, then message.
    problems = sorted(dict.fromkeys(ctx.problems), key=lambda p: (p.path, p.message))
    return Report(problems, sorted(set(ctx.nulls)), enabled)


def _walk_nulls(ctx: _Ctx, cfg: dict) -> None:
    """13.8: once enabled, the file holds no null value anywhere."""
    flagged = {p.path for p in ctx.problems}

    def walk(value: Any, path: str) -> None:
        if value is None:
            ctx.nulls.append(path)
            if ctx.enabled and path not in flagged:
                ctx.add(path, "is null, but `enabled` is true; set a value or remove the key")
        elif isinstance(value, dict):
            for k, v in value.items():
                walk(v, _join(path, k))
        elif isinstance(value, list):
            for i, v in enumerate(value):
                walk(v, f"{path}[{i}]")

    walk(cfg, "")


def load(path: Path) -> Any:
    return jsonio.load_file(path)


# --- effective config ------------------------------------------------------------

SOURCE_FILE = "file"
SOURCE_DEFAULT = "default"
SOURCE_SHIPPED_BLOCK = "framework block (shipped)"
SOURCE_MERGED = "default + file"


def effective(cfg: dict) -> tuple[dict, dict[str, str]]:
    """Fill shipped defaults. Return (config, source per key path).

    Assumes `cfg` passed `validate` far enough to be shaped right.
    Lists that config adds to (protected paths, forbidden flags and env)
    become the union of shipped and file entries.
    """
    out = copy.deepcopy(cfg)
    src: dict[str, str] = {}

    def mark_file(prefix: str, value: Any) -> None:
        if isinstance(value, dict) and value:
            for k, v in value.items():
                mark_file(_join(prefix, k), v)
        else:
            src[prefix] = SOURCE_FILE

    mark_file("", cfg)

    def default(path: str, value: Any, source: str = SOURCE_DEFAULT) -> None:
        parts = path.split(".")
        node = out
        for part in parts[:-1]:
            node = node.setdefault(part, {})
        if parts[-1] not in node:
            node[parts[-1]] = copy.deepcopy(value)
            if isinstance(value, dict) and value:
                for k in value:
                    src[_join(path, k)] = source
            else:
                src[path] = source

    default("enabled", False)
    default("tracker.comment_authors", list(shipped.DEFAULT_COMMENT_AUTHORS))
    default("tracker.reporters", "gate1_actors")
    default("git_host.default_branch", "main")
    default("git_host.status_context", "factory/check")
    default("harness.project_config_allow", [])
    enabled_fw = list(out.get("frameworks", {}).get("enabled") or [])
    if enabled_fw:
        default("frameworks.default", enabled_fw[0])
    default("frameworks.label_prefix", "sdd-")
    for name in enabled_fw:
        block = shipped.SHIPPED_FRAMEWORK_BLOCKS.get(name)
        if block is None:
            continue
        fw = out.setdefault("frameworks", {})
        have = fw.setdefault(name, {})
        for key, value in block.items():
            if key not in have:
                have[key] = copy.deepcopy(value)
                src[f"frameworks.{name}.{key}"] = SOURCE_SHIPPED_BLOCK
            elif key in MERGED_BLOCK_MAPS and isinstance(have[key], dict) and isinstance(value, dict):
                merged = dict(have[key])
                merged.update(value)
                have[key] = merged
                for var in value:
                    src[f"frameworks.{name}.{key}.{var}"] = SOURCE_SHIPPED_BLOCK
    for phase in shipped.QUESTION_PHASES:
        default(f"phases.{phase}.eagerness", "never")
        default(f"phases.{phase}.max_rounds", 2)
        default(f"phases.{phase}.max_questions", 5)
        default(f"phases.{phase}.topics", [])
    default("phases.test.enabled", False)
    default("gates.four_eyes", True)
    if "intent_approvers" not in out.get("gates", {}):
        default("gates.intent_approvers", out.get("tracker", {}).get("gate1_actors"))
    default("gates.readiness_check", True)
    default("gates.readiness_file", ".factory/dod/intent.md")
    default("debug.trace", False)
    default("intake.intent_heading", "Intent")
    default("intake.spec_heading", "Spec")
    default("artifacts.tag", False)
    default("artifacts.attach", "none")
    default("artifacts.post_merge_links", False)
    for key, value in shipped.CAP_DEFAULTS.items():
        default(f"caps.{key}", value)

    file_paths = list(cfg.get("protected_paths") or [])
    out["protected_paths"] = list(dict.fromkeys([*shipped.SHIPPED_PROTECTED_PATHS, *file_paths]))
    src["protected_paths"] = SOURCE_MERGED if file_paths else SOURCE_DEFAULT

    flags = {k: list(v) for k, v in shipped.SHIPPED_FORBIDDEN_FLAGS.items()}
    for name, entries in (cfg.get("forbidden_flags") or {}).items():
        flags[name] = list(dict.fromkeys([*flags.get(name, []), *entries]))
    out["forbidden_flags"] = flags
    for name in flags:
        src[f"forbidden_flags.{name}"] = SOURCE_MERGED if name in (cfg.get("forbidden_flags") or {}) else SOURCE_DEFAULT

    env = dict(shipped.SHIPPED_FORBIDDEN_ENV)
    file_env = cfg.get("forbidden_env") or {}
    if not isinstance(file_env, dict):  # update() would take a list of pairs
        raise TypeError("forbidden_env must be an object")
    env.update(file_env)
    out["forbidden_env"] = env
    for name in env:
        src[f"forbidden_env.{name}"] = SOURCE_FILE if name in (cfg.get("forbidden_env") or {}) else SOURCE_DEFAULT

    # Drop markers for container keys that only hold children.
    src = {k: v for k, v in src.items() if k}
    return out, src


def flatten(value: Any, prefix: str = "") -> list[tuple[str, Any]]:
    """Leaf key paths in file order. Lists and empty objects are leaves."""
    if isinstance(value, dict) and value:
        out: list[tuple[str, Any]] = []
        for k, v in value.items():
            out.extend(flatten(v, _join(prefix, k)))
        return out
    return [(prefix, value)]


# --- init complete (13.8) --------------------------------------------------------

def init_problems(repo: Path) -> list[str]:
    """What stops 13.8 from passing. Empty means `init` completed.

    Reads the working tree. The design says the default branch; see
    docs/notes/step-1-choices.md.
    """
    out: list[str] = []
    cfg_path = repo / CONFIG_REL
    if not cfg_path.is_file():
        return [f"{CONFIG_REL.as_posix()} is missing"]
    try:
        cfg = load(cfg_path)
    except jsonio.StrictJSONError as exc:
        return [str(exc)]
    try:
        report = validate(cfg)
    except Exception as exc:  # a validator bug must still give exit 7, not a crash
        return [f"{CONFIG_REL.as_posix()} could not be checked: {type(exc).__name__}"]
    if report.problems:
        out.append(f"{CONFIG_REL.as_posix()} fails the schema ({len(report.problems)} problem(s); run `factory config validate`)")
    if report.nulls:
        out.append(f"{CONFIG_REL.as_posix()} still holds null values: {', '.join(report.nulls)}")
    if not isinstance(cfg, dict) or "init" not in cfg:
        out.append(f"{CONFIG_REL.as_posix()} has no init block")
    if not (repo / ASSESSMENT_REL).is_file():
        out.append(f"{ASSESSMENT_REL.as_posix()} is missing")
    return out
