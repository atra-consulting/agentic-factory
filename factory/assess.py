"""Project assessment (13.6): a deterministic scan of committed files.

No model call, no score. Findings only: `blocker` (the factory cannot go
live; `doctor` fails), `gap` (a person decides), `info` (a measurement).
Same commit, answers and version: same report. Text is fixed per rule;
only escaped paths and numbers vary.
"""

from __future__ import annotations

import re
import unicodedata
from collections import Counter
from dataclasses import dataclass
from typing import Any, Iterable, Mapping

from factory import check
from factory.paths import UNPRINTABLE
from factory.repoblob import Blobs, Entry

LEVELS = ("blocker", "gap", "info")
VENDORED = re.compile(r"(^|/)(node_modules|vendor|third_party|dist|build|target|out|\.venv|venv)/|\.min\.(js|css)$")
TEST_FILE = re.compile(r"(^|/)(tests?|spec|__tests__)/|(^|/)test_[^/]+\.py$|_test\.(py|go)$|\.(test|spec)\.[jt]sx?$"
                       r"|Tests?\.(java|kt|cs)$|_spec\.rb$")
LOCKFILES = {"package-lock.json", "yarn.lock", "pnpm-lock.yaml", "poetry.lock", "uv.lock", "Pipfile.lock", "go.sum",
             "Cargo.lock", "Gemfile.lock", "gradle.lockfile", "composer.lock", "bun.lockb", "mix.lock"}
BUILD_FILES = {"Makefile", "package.json", "pyproject.toml", "setup.py", "go.mod", "Cargo.toml", "pom.xml",
               "build.gradle", "build.gradle.kts", "Gemfile", "composer.json", "CMakeLists.txt", "mix.exs"}
LINT_FILE = re.compile(r"(^|/)(\.eslintrc[^/]*|eslint\.config\.[^/]+|\.prettierrc[^/]*|prettier\.config\.[^/]+|"
                       r"ruff\.toml|\.ruff\.toml|\.flake8|\.pylintrc|\.golangci\.ya?ml|\.rubocop\.yml|biome\.jsonc?|"
                       r"checkstyle[^/]*\.xml|\.editorconfig|\.clang-format|rustfmt\.toml|\.swiftlint\.yml)$")
CI_FILE = re.compile(r"^(\.github/workflows/(?!factory)[^/]+\.ya?ml|\.gitlab-ci\.yml|Jenkinsfile|bitbucket-pipelines\.yml|"
                     r"\.circleci/config\.yml|azure-pipelines\.yml)$")
DOC_FILE = re.compile(r"(^|/)(README[^/]*|ARCHITECTURE[^/]*)$|^docs?/|(^|/)(adr|adrs|decisions)/", re.IGNORECASE)
FRAMEWORK_DIRS = (("openspec/", "openspec"), (".specify/", "speckit"), ("_bmad/", "bmad"), ("_bmad-output/", "bmad"),
                  ("aidlc/", "aidlc"), (".kittify/", "spec-kitty"), (".kiro/", "kiro"))
FRAMEWORK_GAP = {"speckit": "Spec Kit artifacts found; its config block is not filled yet (10.3).",
                 "bmad": "BMad artifacts found; BMad cannot run yet (OQ 43).",
                 "aidlc": "AWS AI-DLC artifacts found; out of scope (3).",
                 "spec-kitty": "Spec Kitty artifacts found; no adapter.",
                 "kiro": "Kiro artifacts found; no adapter."}


@dataclass(frozen=True)
class Finding:
    level: str
    dimension: str
    path: str
    text: str


def escape(path: str) -> str:
    """Control, format and separator characters and invalid bytes become \\u escapes (13.5)."""
    out = []
    for ch in path:
        cat = unicodedata.category(ch)
        if cat in UNPRINTABLE or ch in "`\\":
            out.append(f"\\u{ord(ch):04x}")
        else:
            out.append(ch)
    return "".join(out)


def _code(path: str) -> str:
    return f"`{escape(path)}`"


def assess(blobs: Blobs, cfg: Mapping[str, Any] | None) -> list[Finding]:
    cfg = cfg or {}
    out: list[Finding] = []
    add = lambda level, dim, path, text: out.append(Finding(level, dim, path, text))
    files = blobs.files()
    paths = [e.path for e in files]
    names = {p.rsplit("/", 1)[-1] for p in paths}
    own = [e for e in files if not VENDORED.search(e.path)]

    # Size: info only (OQ 46).
    lines = 0
    for e in own:
        if e.size <= 200_000:
            data = blobs.read(e.path, 200_000) or b""
            if b"\0" not in data[:8000]:
                lines += data.count(b"\n")
    langs = Counter(p.rsplit(".", 1)[-1].lower() for p in (e.path for e in own) if "." in p.rsplit("/", 1)[-1])
    top = ", ".join(f".{escape(ext)} {n}" for ext, n in sorted(langs.items(), key=lambda kv: (-kv[1], kv[0]))[:5])
    add("info", "size", "-", f"{len(files)} files, {lines} lines in non-vendored text files.")
    if top:
        add("info", "size", "-", f"Most common extensions: {top}.")

    # Build and tests.
    if not cfg.get("test_command"):
        add("blocker", "build", "-", "No test command.")
    if not cfg.get("build_paths"):
        add("blocker", "build", "-", "No build paths.")
    if not any(TEST_FILE.search(p) for p in paths):
        add("gap", "build", "-", "No test files found.")
    if names & BUILD_FILES and not names & LOCKFILES:
        add("gap", "build", "-", "Build files but no lockfile.")
    if not any(LINT_FILE.search(p) for p in paths):
        add("gap", "build", "-", "No linter or formatter config found.")
    if not any(CI_FILE.match(p) for p in paths):
        add("gap", "build", "-", "No CI definition found.")

    # Application documentation: info only (OQ 46).
    docs = sorted(p for p in paths if DOC_FILE.search(p))
    add("info", "docs", "-", f"{len(docs)} documentation files (README, docs, architecture and decision records).")

    # Agent instructions (Claude Code; bare mode skips CLAUDE.md, 9.3).
    claude = [p for p in ("CLAUDE.md", ".claude/CLAUDE.md") if p in paths]
    if "AGENTS.md" in paths:
        linked = any("AGENTS.md" in (blobs.read_text(p) or "") for p in claude)
        if not linked:
            add("gap", "instructions", "AGENTS.md", "Claude Code skips it: CLAUDE.md does not import or link it.")
    for p in claude:
        n = (blobs.read_text(p) or "").count("\n")
        if n >= 200:
            add("gap", "instructions", p, f"{n} lines; the vendor target is under 200.")
    add("gap", "instructions", "-", "The factory run loads no instruction file: bare mode skips CLAUDE.md (9.3).")

    # Existing SDD artifacts.
    found = []
    for prefix, fw in FRAMEWORK_DIRS:
        if any(p.startswith(prefix) for p in paths) and fw not in found:
            if fw == "kiro" and any(p.startswith("aidlc/") for p in paths):
                continue
            found.append(fw)
    for fw in found:
        if fw == "openspec":
            changes = {p.split("/")[2] for p in paths if p.startswith("openspec/changes/") and p.count("/") >= 3
                       and p.split("/")[2] != "archive"}
            add("info", "sdd", "openspec/", f"OpenSpec found; {len(changes)} open changes.")
        else:
            add("gap", "sdd", f"{[d for d, f in FRAMEWORK_DIRS if f == fw][0]}", FRAMEWORK_GAP[fw])
    if len(found) >= 2:
        add("gap", "sdd", "-", "Artifacts of two or more frameworks: two sources of specs.")

    # Factory fit.
    tracker = (cfg.get("tracker") or {}).get("type")
    host = (cfg.get("git_host") or {}).get("type")
    if tracker not in (None, "github-issues", "youtrack"):
        add("blocker", "fit", "-", "Only GitHub Issues and YouTrack trackers are built (4.3, OQ 45).")
    if host not in (None, "github"):
        add("blocker", "fit", "-", "Only GitHub runs in the first slice (12.4).")
    comment_authors = (cfg.get("tracker") or {}).get("comment_authors") or []
    has_codeowners = any(p in paths for p in (".github/CODEOWNERS", "CODEOWNERS", "docs/CODEOWNERS"))
    if "codeowners" in comment_authors and not has_codeowners:
        add("blocker", "fit", "-", "comment_authors names codeowners, but there is no CODEOWNERS file (8.2).")
    for e in blobs.entries:
        data = blobs.read(e.path) if e.mode in ("100644", "100755") else None
        if check.harness_config_loosens(e.path, data):
            add("blocker", "fit", e.path, "Harness config that the 12.8 scan rejects: it loosens permissions.")
    for e in blobs.entries:
        if e.mode in ("120000", "160000") and check.is_claude_folder(e.path):
            add("blocker", "fit", e.path, "A link or submodule named .claude hides harness config (12.8).")
    harness = (cfg.get("harness") or {}).get("type")
    if harness not in (None, "claude-code"):
        add("gap", "fit", "-", "A harness outside the first slice.")
    build_res = [re.compile(p, re.IGNORECASE) for p in cfg.get("build_paths") or [] if isinstance(p, str)]
    linked = [e for e in blobs.entries if e.mode in ("120000", "160000")]
    built = blobs.build_matches([e.path for e in linked], lambda name: any(rx.search(name) for rx in build_res))
    for e in linked:
        if e.path in built:
            kind = "symlink" if e.mode == "120000" else "submodule"
            add("gap", "fit", e.path, f"A {kind} in build paths (12.8).")
    for e in own:
        if e.size <= 200_000:
            text = (blobs.read(e.path, 200_000) or b"").decode("utf-8", "replace")
            if any(rx.search(text) for rx in check.SECRET_PATTERNS):
                add("gap", "fit", e.path, "Matches a secret pattern. Value not shown.")
    order = {lv: i for i, lv in enumerate(LEVELS)}
    return sorted(out, key=lambda f: (order[f.level], f.dimension, f.path, f.text))


def blockers(findings: Iterable[Finding]) -> list[Finding]:
    return [f for f in findings if f.level == "blocker"]


def report(findings: list[Finding]) -> str:
    """The assessment text (`.factory/assessment.md`). No timestamps."""
    b = sum(f.level == "blocker" for f in findings)
    g = sum(f.level == "gap" for f in findings)
    lines = ["# Project Assessment", "",
             f"blockers: {b}  gaps: {g}  not assessed: whether tests pass offline (run `factory run-tests --trial`)",
             "", "```"]
    for f in findings:
        path = "-" if f.path == "-" else _code(f.path)
        lines.append(f"{f.level:<8} {f.dimension:<13} {path:<30} {f.text}")
    lines += ["```", ""]
    return "\n".join(lines)
