"""`factory check` (12.8): deterministic checks over `in/` and `out/`.

No secrets, no network. Rows that need live state (kill switch on the
ticket, ticket hash against the tracker, run counts) run in guard and
publish. Publish re-runs every row here.

`evaluate()` is pure and returns every failure, not just the first.
"""

from __future__ import annotations

import os
import json
import re
import shlex
import shutil
import subprocess
import tempfile
import unicodedata
import urllib.parse
from dataclasses import dataclass, field
from pathlib import Path, PurePosixPath
from typing import Any, Iterable, Mapping

from factory import config, envcheck, export, jsonio, markers, paths, runfiles, shipped
from factory.exits import Exit, FactoryExit
from factory.harness import claude_code
from factory.patch import FileChange, PatchError, parse

ALLOWED_MODES = ("100644", "100755")
NAME_RE = re.compile(r"^[a-z0-9._/-]+$", re.IGNORECASE)
COPY_WINDOW = 40

# Known token shapes (Secret scan). Public formats only.
SECRET_PATTERNS = tuple(re.compile(p) for p in (
    r"gh[pousr]_[A-Za-z0-9]{36,}", r"github_pat_[A-Za-z0-9_]{60,}", r"sk-ant-[A-Za-z0-9_-]{20,}",
    r"AKIA[0-9A-Z]{16}", r"ASIA[0-9A-Z]{16}", r"-----BEGIN [A-Z ]*PRIVATE KEY-----", r"xox[abposr]-[A-Za-z0-9-]{10,}",
    r"AIza[0-9A-Za-z_-]{35}", r"glpat-[A-Za-z0-9_-]{20,}", r"ATATT[A-Za-z0-9_=-]{20,}", r"sk-[A-Za-z0-9]{32,}",
    r"npm_[A-Za-z0-9]{36}",
))

# Rendered content (spec, plan): what a Markdown viewer would fetch or hide.
REMOTE_IMAGE = re.compile(r"!\[[^\]]*\]\(\s*<?\s*(//|\\\\|[a-z][a-z0-9+.-]*:)", re.IGNORECASE)
REMOTE_LINK = re.compile(r"\]\(\s*<?\s*(//|\\\\)")          # protocol-relative link destination
# Strict rules instead of a Markdown parser (stdlib only): every inline link
# destination must be a plain relative path or a strict github.com URL; no
# entity references; no `scheme:/` or `scheme:\` outside an allowed URL.
LINK_DEST = re.compile(r"\]\(\s*<?\s*([^)\s>]*)")
SAFE_RELATIVE = re.compile(r"(?!/)[A-Za-z0-9._~/#-]*")
STRICT_GITHUB = re.compile(r"https://github\.com/[A-Za-z0-9._~/#=-]*")
ENTITY = re.compile(r"&(#[0-9]+|#x[0-9a-f]+|[a-z][a-z0-9]*);", re.IGNORECASE)
ANY_SCHEME = re.compile(r"(?<![A-Za-z0-9+.-])([a-z][a-z0-9+.-]*):\s*([/\\]|(?<=javascript:)|(?<=data:)|(?<=vbscript:))",
                        re.IGNORECASE)
WWW_AUTOLINK = re.compile(r"(^|[\s(*_~])www\.", re.IGNORECASE)
RAW_HTML = re.compile(r"<\s*/?\s*[a-z!?][^>]*>", re.IGNORECASE)
# A tag may span lines. No space after `<`, so "a < b" and a later ">" stay legal.
SPLIT_HTML = re.compile(r"<(?:/?[a-z][a-z0-9-]*(?=[\s/>])|[!?])[^>]*>", re.IGNORECASE)
# CommonMark opens an HTML block without any ">", also inside quotes and lists.
HTML_OPENER = re.compile(r"^(?:[ \t>*+-]|\d+[.)])*</?[a-z!?]", re.IGNORECASE | re.MULTILINE)
# Posted fields are joined into one comment, so no field may even open a tag.
POSTED_TAG = re.compile(r"<[a-z/!?]", re.IGNORECASE)
LINK_DEF = re.compile(r"^ {0,3}\[[^\]]+\]:\s*\S")
URL = re.compile(r"\b([a-z][a-z0-9+.-]*)://([^/\s)>\]\"']+)", re.IGNORECASE)
CODE_FENCE = re.compile(r"^\s*(```|~~~)")
SHELL_META = re.compile(r"[;&|<>$`(){}\[\]*?!~#\\'\"\n]")
INLINE_CODE_FLAGS = {"-c", "-e", "--eval", "-Command", "/c", "-r", "--exec"}


@dataclass
class Inputs:
    cfg: dict                       # effective config
    guard: dict
    ticket: dict
    comments: dict
    patch: bytes
    result: Any                     # parsed out/result.json, or None if missing
    harness: Any                    # parsed out/harness.json, or None if missing
    base_files: Mapping[str, bytes]  # regular files of in/base.tar
    apply_error: str | None = None  # from `git apply`, or None
    secrets: tuple[str, ...] = ()   # the running step's own secret values (publish passes them)
    base_skipped: tuple[str, ...] = ()  # entries of in/base.tar that read_files left out (links, oversized)
    base_links: tuple[str, ...] = ()  # the links of in/base.tar
    # path -> content before and after the patch, as Git writes it
    applied: Mapping[str, tuple[bytes, bytes]] = field(default_factory=dict)


@dataclass
class Report:
    failures: list[dict] = field(default_factory=list)

    def fail(self, check: str, detail: str) -> None:
        try:
            detail.encode("utf-8")
        except UnicodeEncodeError:  # a repo path that verdict.json cannot hold
            detail = paths.printable(detail)
        self.failures.append({"check": check, "detail": detail[:500]})

    def verdict(self) -> dict:
        return {"version": 1, "ok": not self.failures, "failures": self.failures}


# --- helpers -------------------------------------------------------------------------

def _compiled(patterns: Iterable[str]) -> list[re.Pattern]:
    return [paths.compile_path_regex(p) for p in patterns]


def _posted_texts(result: Any) -> list[str]:
    """Agent text that publish would post: question and assumption texts, and assess reasons."""
    if not isinstance(result, dict):
        return []
    out = [x for x in result.get("reasons") or [] if isinstance(x, str)]
    for name in ("questions", "assumptions"):
        for item in result.get(name) or []:
            if isinstance(item, dict):
                for key in ("text", "suggested", "blocks"):
                    if isinstance(item.get(key), str):
                        out.append(item[key])
    return out


def _bad_chars(text: str) -> str | None:
    for ch in text:
        if ch in "\t\n\r":
            continue
        cat = unicodedata.category(ch)
        if cat in ("Cc", "Cf", "Co", "Cs", "Zl", "Zp") or ch == "\u00ad":
            return f"U+{ord(ch):04X}"
    return None


def _copy_windows(text: str) -> set[str]:
    out = set()
    for line in text.split("\n"):
        squeezed = "".join(line.split())
        for j in range(len(squeezed) - COPY_WINDOW + 1):
            out.add(squeezed[j:j + COPY_WINDOW])
    return out


def _squeezed_lines(data: str) -> str:
    return "\n".join("".join(line.split()) for line in data.split("\n"))


# --- rows ----------------------------------------------------------------------------

def _row_key_and_ref(inp: Inputs, r: Report) -> None:
    if not re.fullmatch(inp.cfg["key_pattern"], inp.guard["key"]):
        r.fail("key_pattern", f"key {inp.guard['key']!r} does not match key_pattern")
    if inp.guard["ref"] != inp.cfg["git_host"]["default_branch"]:
        r.fail("ref", f"run ref {inp.guard['ref']} is not the default branch")
    if not inp.cfg.get("enabled"):
        r.fail("kill_switch", "enabled is false")
    if inp.ticket["tickethash"] != inp.guard["tickethash"] or \
            markers.ticket_hash(inp.ticket["title"], inp.ticket["body"]) != inp.guard["tickethash"]:
        r.fail("ticket_hash", "in/ticket.json does not match the hash in in/guard.json")


def _row_harness(inp: Inputs, r: Report, phase: str) -> None:
    """Events and caps: out/harness.json must exist and stay within limits."""
    h = inp.harness
    if phase == "intent":
        # 7.7: one read-only call with no tools. No call at all only when a
        # fixed check already said not_ready: `ready` needs the model's answer.
        if not isinstance(h, dict) or not isinstance(h.get("calls"), list) or len(h["calls"]) > 1:
            r.fail("events", "out/harness.json is missing or holds more than one call")
            return
        if h.get("tools") != [] or h.get("mode") != "read_only":
            r.fail("forbidden_flags", "the intent review runs read-only with no tools")
        ready = isinstance(inp.result, dict) and inp.result.get("verdict") == "ready"
        if ready and not h["calls"]:
            r.fail("events", "a ready verdict with no model call")
        for call in h["calls"]:
            if not isinstance(call, dict):
                r.fail("events", "unknown call record format")
            elif ready and call.get("is_error") is not False:
                r.fail("events", "a ready verdict from a failed call")
        return
    if not isinstance(h, dict) or not isinstance(h.get("calls"), list) or not h["calls"]:
        r.fail("events", "out/harness.json is missing or has no calls")
        return
    for k, call in enumerate(h["calls"]):
        if not isinstance(call, dict) or not isinstance(call.get("turns"), (int, type(None))):
            r.fail("events", f"call {k + 1}: unknown record format")
            continue
        if call.get("turns") is not None and call["turns"] > inp.cfg["caps"]["max_turns"]:
            r.fail("caps", f"call {k + 1}: {call['turns']} turns; the cap is {inp.cfg['caps']['max_turns']}")
    # The tools the run used must be exactly what this config maps to (forbidden
    # flags and env are fixed in the adapter, so the tool list is what can drift).
    block = inp.cfg["frameworks"][inp.guard["framework"]]
    mode = "build" if phase in ("build", "test") else "plan"
    key = "build_tools" if mode == "build" else "plan_tools"
    try:
        want = claude_code.map_tools(block[key], inp.guard["change"], mode, egress_closed=False)
    except Exception as exc:  # a config the adapter refuses
        r.fail("forbidden_flags", f"tool entries do not map: {exc}")
        return
    if list(want.allowed) != h.get("tools"):
        r.fail("forbidden_flags", "out/harness.json tools differ from the config's tool list")


def _row_result(inp: Inputs, r: Report, phase: str) -> None:
    res = inp.result
    if res is None:
        r.fail("result_schema", "out/result.json is missing")
        return
    ph = inp.cfg["phases"].get(phase, {})
    problems = runfiles.validate_result(res, inp.cfg["caps"]["max_question_chars"],
                                        require_blocks=ph.get("eagerness") == "blockers")
    for p in problems:
        r.fail("result_schema", p)
    if problems:
        return
    allowed = {"intent": ("assess",), "spec": ("spec", "questions"), "plan": ("plan", "questions"),
               "build": ("build", "questions")}
    if res["kind"] not in allowed.get(phase, ()):
        r.fail("result_schema", f"kind {res['kind']} is not allowed in the {phase} phase")
    if res["kind"] == "assess":
        if res.get("questions"):
            if ph.get("eagerness", "never") == "never":
                r.fail("result_schema", f"the {phase} phase asks no questions (eagerness never)")
            if len(res["questions"]) > ph.get("max_questions", 0):
                r.fail("result_schema", f"{len(res['questions'])} questions; the cap is {ph.get('max_questions')}")
        if inp.patch:
            r.fail("spec_plan_scope", "an intent run writes no file: the core copies the section")
    if res["kind"] == "questions":
        if ph.get("eagerness", "never") == "never":
            r.fail("result_schema", f"the {phase} phase asks no questions (eagerness never)")
        if len(res["questions"]) > ph.get("max_questions", 0):
            r.fail("result_schema", f"{len(res['questions'])} questions; the cap is {ph.get('max_questions')}")
        if inp.patch:
            r.fail("spec_plan_scope", "a questions result must come with an empty patch")
    if res["kind"] == "build" and not inp.patch:
        r.fail("build_scope", "a build result needs a patch that changes a file")
    if res.get("change") not in (None, inp.guard["change"]):
        r.fail("result_schema", "change differs from the guard's change name")


def _row_patch_shape(inp: Inputs, r: Report, changes: list[FileChange]) -> None:
    for ch in changes:
        if not paths.is_safe_relative(ch.path):
            r.fail("patch_validation", f"{ch.path}: unsafe path")
        if (bad := _bad_chars(ch.path)) is not None:
            r.fail("invisible_characters", f"{ch.path!r}: path holds {bad}")
        elif paths.normalize(ch.path) != ch.path:
            r.fail("patch_validation", f"{ch.path!r}: path changes under NFKC")
        if ch.binary:
            r.fail("patch_validation", f"{ch.path}: binary change")
        for mode in (ch.old_mode, ch.new_mode):
            if mode is not None and mode not in ALLOWED_MODES:
                kind = {"120000": "symlink", "160000": "submodule"}.get(mode, f"mode {mode}")
                r.fail("patch_validation", f"{ch.path}: {kind}")
        if ch.status == "added" and ch.old_mode is not None:
            r.fail("patch_validation", f"{ch.path}: an added file has an old mode")
        if ch.status == "deleted" and ch.new_mode is not None:
            r.fail("patch_validation", f"{ch.path}: a deleted file has a new mode")
        if ch.new_mode == "100755" and ch.old_mode != "100755":
            r.fail("patch_validation", f"{ch.path}: new executable bit")
        # Git can join lines that the checks see apart. A join loses a line (ADR-0051).
        if ch.path in inp.applied:
            before, after = inp.applied[ch.path]
            want = _line_count(before) + len(ch.added) - len(ch.removed)
            if _line_count(after) != want:
                r.fail("patch_validation", f"{ch.path}: {_line_count(after)} lines after the patch, not {want}")
    if inp.apply_error:
        r.fail("patch_only", f"the patch does not apply to a fresh export: {inp.apply_error}")
    if len(inp.patch) > inp.cfg["caps"]["max_patch_bytes"]:
        r.fail("size", f"patch is {len(inp.patch)} bytes; the cap is {inp.cfg['caps']['max_patch_bytes']}")


def _row_scope(inp: Inputs, r: Report, phase: str, changes: list[FileChange]) -> None:
    cfg = inp.cfg
    block = cfg["frameworks"][inp.guard["framework"]]
    change = inp.guard["change"]
    protected = _compiled(cfg["protected_paths"])
    harness_paths = _compiled(shipped.CORE_HARNESS_PATHS)
    doc_paths = _compiled(block["doc_paths"])
    change_re = re.compile(block["spec_change_re"])

    for ch in changes:
        p = ch.path
        if paths.matches_any(p, harness_paths):
            r.fail("protected_paths", f"{p}: harness config")
            continue
        in_docs = phase in ("spec", "plan") and paths.matches_any(p, doc_paths)
        if paths.matches_any(p, protected) and not in_docs:
            r.fail("protected_paths", f"{p}: protected path")

    if phase in ("spec", "plan"):
        files_key, req_key = ("spec_files", "spec_required") if phase == "spec" else ("plan_files", "plan_required")
        wanted = _compiled(block[files_key])
        added = set()
        for ch in changes:
            m = change_re.match(ch.path)
            if not m or m.group(1) != change:
                r.fail("spec_plan_scope", f"{ch.path}: outside the change folder of {change}")
                continue
            rel = ch.path[m.end():]
            if ch.status != "added":
                r.fail("spec_plan_scope", f"{ch.path}: a {phase} run only adds files")
            if not NAME_RE.fullmatch(ch.path):
                r.fail("spec_plan_scope", f"{ch.path}: file name outside [a-z0-9._/-]")
            if not paths.matches_any(rel, wanted):
                r.fail("spec_plan_scope", f"{ch.path}: not a {phase} file")
            added.add(rel)
        if changes or (isinstance(inp.result, dict) and inp.result.get("kind") in ("spec", "plan")):
            for name in block[req_key]:
                if name not in added:
                    r.fail("spec_plan_scope", f"required file {name} is missing")
    elif phase in ("build", "test"):
        build = _compiled(cfg["build_paths"])
        tasks = f"openspec/changes/{change}/tasks.md" if inp.guard["framework"] == "openspec" else None
        for ch in changes:
            if ch.path == tasks and block.get("build_writable_spec") == "task check-offs" and _only_checkoffs(ch, inp.applied.get(ch.path)):
                continue
            if change_re.match(ch.path) or paths.matches_any(ch.path, doc_paths):
                r.fail("build_scope", f"{ch.path}: approved intent, spec and plan files stay as approved (7.4)")
                continue
            if not paths.matches_any(ch.path, build):
                r.fail("build_scope", f"{ch.path}: outside build_paths")


def _line_count(data: bytes) -> int:
    return data.count(b"\n") + (1 if data and not data.endswith(b"\n") else 0)


def _only_checkoffs(ch: FileChange, texts: tuple[bytes, bytes] | None) -> bool:
    """Each line stays in its place: unchanged, or checked off (ADR-0052)."""
    if ch.status != "modified" or texts is None:
        return False
    before, after = (t.decode("utf-8", "surrogateescape").split("\n") for t in texts)
    if len(before) != len(after):
        return False
    box = re.compile(r"^(\s*[-*] )\[( |x|X)\](.*)$")
    for old, new in zip(before, after):
        if old == new:
            continue
        mo, mn = box.match(old), box.match(new)
        if not mo or not mn or mo.group(1) != mn.group(1) or mo.group(3) != mn.group(3) or mo.group(2) != " ":
            return False
    return True


def _allowed_url(text: str, host: str) -> bool:
    """Only plain https links to `host`: no userinfo, no port, exact host name."""
    url = re.match(r"[^\s)>\]\"'<]+", text).group(0)
    try:
        parts = urllib.parse.urlsplit(url)
        port = parts.port
    except ValueError:
        return False
    return (parts.scheme.lower() == "https" and parts.hostname == host and port is None
            and "@" not in parts.netloc and parts.netloc.lower() == host)


def _row_content(inp: Inputs, r: Report, phase: str, changes: list[FileChange]) -> None:
    host = "github.com"
    tokens = tuple(s for s in inp.secrets if len(s) >= 8)
    for ch in changes:
        deliverable = phase in ("spec", "plan") or ch.path.lower().endswith(".md") and phase == "test"
        for n, line in enumerate(ch.added, 1):
            where = f"{ch.path} (added line {n})"
            if (bad := _bad_chars(line)) is not None:
                r.fail("invisible_characters", f"{where}: {bad}")
            if any(p.search(line) for p in SECRET_PATTERNS) or any(t in line for t in tokens):
                r.fail("secret_scan", f"{where}: looks like a secret")
            if line.lstrip().startswith(("FACTORY v", "[AI]")):
                r.fail("marker_forgery", f"{where}: starts like a factory marker")
            if deliverable:
                if "<!--" in line:
                    r.fail("rendered_content", f"{where}: HTML comment")
                elif RAW_HTML.search(line):
                    r.fail("rendered_content", f"{where}: raw HTML")
                if ENTITY.search(line):
                    r.fail("rendered_content", f"{where}: HTML entity reference")
                if WWW_AUTOLINK.search(line):
                    r.fail("rendered_content", f"{where}: link to another host")
                for m in ANY_SCHEME.finditer(line):
                    if not STRICT_GITHUB.match(line[m.start():]):
                        r.fail("rendered_content", f"{where}: link to another host")
        if deliverable:
            text = _lf("\n".join(ch.added))
            _link_rules(text, ch.path, r)
            if _has_split_html(text):
                r.fail("rendered_content", f"{ch.path}: raw HTML")


def _lf(text: str) -> str:
    """Markdown also ends a line at a bare CR; the line rules must see it too."""
    return text.replace("\r\n", "\n").replace("\r", "\n")


def _has_split_html(text: str) -> bool:
    return bool(SPLIT_HTML.search(text) or HTML_OPENER.search(text))


def _link_rules(text: str, where: str, r: Report) -> None:
    """Link syntax may span lines (CommonMark allows a newline after `](`),
    so these rules run on a file's added text as one block."""
    if REMOTE_IMAGE.search(text):
        r.fail("rendered_content", f"{where}: remote image")
    if re.search(r"\[[^\]]*\]:", text):  # also inside quotes and lists; definitions are document-wide
        r.fail("rendered_content", f"{where}: link reference definition")
    if REMOTE_LINK.search(text):
        r.fail("rendered_content", f"{where}: link to another host")
    for m in LINK_DEST.finditer(text):
        dest = m.group(1)
        if not (SAFE_RELATIVE.fullmatch(dest) or STRICT_GITHUB.fullmatch(dest)):
            r.fail("rendered_content", f"{where}: link destination is not a plain path or github.com")


def _row_posted(inp: Inputs, r: Report) -> None:
    texts = _posted_texts(inp.result)
    total = sum(len(t) for t in texts)
    if total > inp.cfg["caps"]["max_comment_chars"]:
        r.fail("size", f"posted text is {total} characters; the cap is {inp.cfg['caps']['max_comment_chars']}")
    tokens = tuple(s for s in inp.secrets if len(s) >= 8)
    for t in map(_lf, texts):
        if (bad := _bad_chars(t)) is not None:
            r.fail("invisible_characters", f"posted text: {bad}")
        if URL.search(t) or ANY_SCHEME.search(t) or "](" in t or ENTITY.search(t) or \
                re.search(r"\bwww\.", t, re.IGNORECASE):
            r.fail("posted_text", "posted text holds a link")
        if any(CODE_FENCE.match(line) for line in t.split("\n")):
            r.fail("posted_text", "posted text holds a code fence")
        if POSTED_TAG.search(t) or RAW_HTML.search(t):
            r.fail("posted_text", "posted text holds HTML")
        if any(LINK_DEF.match(line) for line in t.split("\n")):
            r.fail("posted_text", "posted text holds a link definition")
        if any(markers.starts_like_marker(line) or line.lstrip().startswith("[AI]") for line in t.split("\n")):
            r.fail("marker_forgery", "posted text starts a line like a factory marker")
        if any(p.search(t) for p in SECRET_PATTERNS) or any(tok in t for tok in tokens):
            r.fail("secret_scan", "posted text looks like it holds a secret")
    # Copy detector (12.5): 40 non-whitespace characters from a base file,
    # unless they also occur in the ticket text.
    windows = set()
    for t in texts:
        windows |= _copy_windows(t)
    if windows:
        ticket = _squeezed_lines(inp.ticket["title"] + "\n" + inp.ticket["body"])
        windows = {w for w in windows if w not in ticket}
    if windows:
        for name, data in inp.base_files.items():
            try:
                text = _squeezed_lines(data.decode("utf-8"))
            except UnicodeDecodeError:
                continue
            hit = next((w for w in windows if w in text), None)
            if hit is not None:
                r.fail("posted_text", f"posted text copies code from {name}")
                break


def _row_test_command(inp: Inputs, r: Report, phase: str) -> None:
    if phase not in ("build", "test"):
        return
    cmd = inp.cfg.get("test_command")
    if not isinstance(cmd, str) or not cmd.strip():
        r.fail("test_command", "test_command is not set")
        return
    if SHELL_META.search(cmd):
        r.fail("test_command", "test_command holds shell metacharacters")
        return
    try:
        argv = shlex.split(cmd)
    except ValueError:
        r.fail("test_command", "test_command does not split")
        return
    prog = PurePosixPath(argv[0]).name.lower() if argv else ""
    if prog in ("sh", "bash", "zsh", "dash", "fish", "env", "sudo", "xargs", "eval", "exec", "nohup", "timeout") \
            or any(a in INLINE_CODE_FLAGS for a in argv[1:]):
        r.fail("test_command", "test_command uses a wrapper or inline code")


def _row_config_scan(inp: Inputs, r: Report) -> None:
    """Harness config in the base export that would loosen permissions (9.3).

    Runs are bare and restricted, so project settings, hooks and MCP servers
    do not load. A setting that turns permissions off still fails: it shows
    an intent the factory should not run under.
    """
    for name, data in inp.base_files.items():
        if harness_config_loosens(name, data):
            r.fail("harness_config_scan", f"{name}: loosens permissions")
    for name in inp.base_skipped:
        if harness_config_loosens(name, None):
            r.fail("harness_config_scan", f"{name}: harness settings that are a link or too large to read")
    for name in inp.base_links:
        if is_claude_folder(name):
            r.fail("harness_config_scan", f"{name}: a link named .claude hides harness settings")


def is_claude_folder(path: str) -> bool:
    """The last part is `.claude`, however a filesystem may write it (ADR-0057)."""
    return paths.folded(path.rsplit("/", 1)[-1]) == ".claude"


HARNESS_SETTINGS = re.compile(r"(^|/)\.claude/settings(\.local)?\.json$", re.IGNORECASE)


def harness_config_loosens(name: str, data: bytes | None) -> bool:
    """One rule for check (12.8) and the assessment (13.6). Parses the JSON,
    so escapes cannot hide a value. `data` None means a link or other
    non-file at the path: that fails too. So does JSON that does not parse."""
    if not HARNESS_SETTINGS.search(name):
        return False
    if data is None:
        return True
    try:
        doc = json.loads(data.decode("utf-8"))
    except (UnicodeDecodeError, ValueError):
        return True

    def walk(v) -> bool:
        if isinstance(v, dict):
            return any(walk(k) or walk(x) for k, x in v.items())
        if isinstance(v, list):
            return any(walk(x) for x in v)
        return isinstance(v, str) and ("dangerously" in v.casefold() or "bypasspermissions" in v.casefold())

    perms = doc.get("permissions") if isinstance(doc, dict) else None
    mode = perms.get("defaultMode") if isinstance(perms, dict) else None
    return walk(doc) or (isinstance(mode, str) and mode.casefold() in ("bypasspermissions", "acceptedits"))


# --- entry -----------------------------------------------------------------------------

def evaluate(inp: Inputs) -> Report:
    r = Report()
    phase = inp.guard["phase"]
    _row_key_and_ref(inp, r)
    _row_config_scan(inp, r)
    _row_harness(inp, r, phase)
    _row_result(inp, r, phase)
    try:
        changes = parse(inp.patch)
    except PatchError as exc:
        r.fail("patch_validation", f"cannot read the patch: {exc}")
        changes = []
    _row_patch_shape(inp, r, changes)
    _row_scope(inp, r, phase, changes)
    _row_content(inp, r, phase, changes)
    _row_posted(inp, r)
    _row_test_command(inp, r, phase)
    return r


# --- the step ------------------------------------------------------------------------

def _load_required(path: Path, check, name: str) -> dict:
    try:
        doc = jsonio.load_file(path)
    except (OSError, jsonio.StrictJSONError) as exc:
        raise FactoryExit(Exit.CRASH, f"{name}: {exc}") from None
    problems = check(doc)
    if problems:
        raise FactoryExit(Exit.CRASH, f"{name}: " + "; ".join(problems[:5]))
    return doc


def _load_optional(path: Path) -> Any:
    """Agent output: missing or unreadable is a check failure, not a crash."""
    try:
        return jsonio.load_file(path)
    except FileNotFoundError:
        return None
    except (OSError, jsonio.StrictJSONError):
        return {"unreadable": True}


def compared(changes: list[FileChange]) -> list[str]:
    """The paths whose lines can be compared. A binary change, another mode or an unsafe
    path fails the shape row."""
    return [ch.path for ch in changes
            if not ch.binary and paths.is_safe_relative(ch.path) and all(m is None or m in ALLOWED_MODES for m in (ch.old_mode, ch.new_mode))]


def _index_blobs(git: export.Git, paths_: list[str]) -> dict[str, bytes]:
    """One Git process for all files."""
    out = git("cat-file", "--batch", input_bytes=export.batch_request(":0", paths_))
    return export.batch_blobs(out, paths_)


def apply_patch(base_tar: Path, patch_path: Path, scratch_parent: Path,
                runner=subprocess.run) -> tuple[str | None, dict[str, tuple[bytes, bytes]]]:
    """Apply the patch to a fresh export of the input commit (6.7). Returns Git's
    reason if it does not apply, else each text file before and after."""
    scratch = Path(tempfile.mkdtemp(prefix="factory-check-", dir=scratch_parent))
    try:
        exp, gitdir, home = scratch / "export", scratch / "git", scratch / "home"
        exp.mkdir()
        home.mkdir()
        export.unpack(base_tar, exp)
        git = export.Git(gitdir, exp, home, os.environ.get("PATH", os.defpath), runner)
        git.baseline()
        try:
            changes = parse(patch_path.read_bytes())
        except PatchError:
            changes = []
        paths_ = compared(changes)
        before = _index_blobs(git, paths_)
        err = git.apply(patch_path)
        if err:
            return err, {}
        after = _index_blobs(git, paths_)
        return None, {p: (before[p], after[p]) for p in paths_}
    finally:
        shutil.rmtree(scratch, ignore_errors=True)


def run(cfg_raw: Any, repo: Path, workdir: Path, environ: Mapping[str, str], runner=subprocess.run) -> Exit:
    problems = envcheck.check_job_env("check", environ)
    if problems:
        more = f"; and {len(problems) - 5} more" if len(problems) > 5 else ""
        raise FactoryExit(Exit.CRASH, "environment refused: " + "; ".join(problems[:5]) + more)
    report = config.validate(cfg_raw, repo)
    if report.problems:
        raise FactoryExit(Exit.CONFIG_INVALID, f"config invalid: {len(report.problems)} problem(s)")
    cfg, _ = config.effective(cfg_raw)

    indir, outdir = workdir / "in", workdir / "out"
    guard = _load_required(indir / "guard.json", runfiles.validate_guard, "in/guard.json")
    if guard["phase"] not in ("intent", "spec", "plan", "build"):
        raise FactoryExit(Exit.CRASH, f"factory check: the {guard['phase']} phase is not built yet")
    ticket = _load_required(indir / "ticket.json", runfiles.validate_ticket, "in/ticket.json")
    comments = _load_required(indir / "comments.json", runfiles.validate_comments, "in/comments.json")
    base_tar = indir / "base.tar"
    if guard["phase"] == "intent":
        base_tar = None  # an intent run gets no code (7.7)
    elif not base_tar.is_file():
        raise FactoryExit(Exit.CRASH, "in/base.tar is missing")

    patch_path = outdir / "patch"
    patch_bytes = patch_path.read_bytes() if patch_path.is_file() else None
    result = _load_optional(outdir / "result.json")
    harness = _load_optional(outdir / "harness.json")
    try:
        base_files = export.read_files(base_tar) if base_tar else {}
        base_skipped = export.skipped_names(base_tar) if base_tar else ()
        base_links = export.linked_names(base_tar) if base_tar else ()
    except Exception as exc:  # a broken tar fails the check, never passes it
        raise FactoryExit(Exit.CHECK_FAILED, f"in/base.tar: {type(exc).__name__}") from None

    err, applied = None, {}
    if patch_bytes and base_tar:
        err, applied = apply_patch(base_tar, patch_path, workdir, runner)
    inp = Inputs(cfg, guard, ticket, comments, patch_bytes or b"", result, harness, base_files, err,
                 base_skipped=base_skipped, base_links=base_links, applied=applied)
    rep = evaluate(inp)
    if patch_bytes is None:
        rep.fail("patch_only", "out/patch is missing")
    verdict = rep.verdict()
    outdir.mkdir(parents=True, exist_ok=True)
    tmp = outdir / ".verdict.json.tmp"
    tmp.write_text(jsonio.dumps(verdict), encoding="utf-8")
    os.replace(tmp, outdir / "verdict.json")
    return Exit.OK if verdict["ok"] else Exit.CHECK_FAILED
