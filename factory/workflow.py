"""Workflow templates (11.4, 12.6) and their text lint (13.x `doctor`).

The standard library has no YAML parser, so the lint reads text. Its
warnings are not a boundary. Its failures are: an unpinned `uses:`, an
expression inside `run:`, a placeholder left over, and a job that names a
secret its step may not hold (11.4).
"""

from __future__ import annotations

import re
from dataclasses import dataclass, field
from importlib import resources
from typing import Mapping

from factory import envcheck

TEMPLATES = {"factory.yml": "github/factory.yml", "factory-events.yml": "github/factory-events.yml"}
PLACEHOLDER = re.compile(r"(?<!\$)\{\{\s*([a-z0-9_]+)\s*\}\}")

IMAGE = re.compile(r"[a-z0-9][a-z0-9./_-]{0,200}(:[A-Za-z0-9._-]{1,128})?@sha256:[0-9a-f]{64}")
VALUES = {
    "core_url": re.compile(r"https://[A-Za-z0-9.-]+(:[0-9]{1,5})?/[A-Za-z0-9._~/%+-]*"),
    "core_sha256": re.compile(r"[0-9a-f]{64}"),
    "harness_image": IMAGE,
    "proxy_image": IMAGE,
    "test_image": IMAGE,
    "default_branch": re.compile(r"[A-Za-z0-9._/-]{1,100}"),
    "label_prefix": re.compile(r"[A-Za-z0-9 ._:/-]{1,40}"),
    "step_minutes": re.compile(r"[1-9][0-9]{0,2}"),
    "job_minutes": re.compile(r"[1-9][0-9]{0,3}"),  # derived: step_minutes plus JOB_MARGIN
}
# Which job runs which step, for the secrets rule.
JOB_STEP = {"guard": "guard", "fetch": "fetch", "agent": "agent", "check": "check", "test": "test",
            "publish": "publish", "failure": "failure"}


def template(name: str) -> str:
    return (resources.files("factory") / "templates" / TEMPLATES[name]).read_text(encoding="utf-8")


# A job runs this much longer than the factory's own limit. A job that reaches
# its limit is `cancelled`, and the failure job does not run (ADR-0047).
JOB_MARGIN = 5


def render(name: str, values: Mapping[str, str]) -> str:
    """Fill a template. Every value must match its strict pattern: values
    land inside shell single quotes and YAML, so no quotes, no newlines."""
    text = template(name)
    wanted = set(PLACEHOLDER.findall(text))
    unknown = wanted - set(VALUES)
    if unknown:
        raise ValueError(f"template {name} names unknown values {sorted(unknown)}")
    if "job_minutes" in wanted:
        step = values.get("step_minutes")
        if not isinstance(step, str) or not VALUES["step_minutes"].fullmatch(step):
            raise ValueError(f"step_minutes: {step!r} is not a valid value")
        values = {**values, "job_minutes": str(int(step) + JOB_MARGIN)}
    for key in sorted(wanted):
        value = values.get(key)
        if not isinstance(value, str) or not VALUES[key].fullmatch(value):
            raise ValueError(f"{key}: {value!r} is not a valid value")
    return PLACEHOLDER.sub(lambda m: values[m.group(1)], text)


def first_mismatch(name: str, text: str, job_minutes: str | None) -> int | None:
    """The first line that differs from the shipped template, or None (ADR-0054).

    Only the placeholders differ. Each takes a value the renderer accepts, and
    one name holds one value. `job_minutes` is given when the config says it."""
    want = template(name).replace("\r\n", "\n").split("\n")
    got = text.replace("\r\n", "\n").split("\n")
    held = {} if job_minutes is None else {"job_minutes": job_minutes}
    for number, (wanted, line) in enumerate(zip(want, got), 1):
        parts = PLACEHOLDER.split(wanted)  # literal, name, literal, ...
        pattern = "".join(f"(?P<{part}>{VALUES[part].pattern})" if i % 2 else re.escape(part)
                          for i, part in enumerate(parts))
        match = re.fullmatch(pattern, line)
        if match is None or any(held.setdefault(k, v) != v for k, v in match.groupdict().items()):
            return number
    return None if len(want) == len(got) else min(len(want), len(got)) + 1


@dataclass
class LintReport:
    failures: list[str] = field(default_factory=list)
    warnings: list[str] = field(default_factory=list)


def _run_blocks(lines: list[str]):
    """Yield (line number, script text) for every `run:` value."""
    i = 0
    while i < len(lines):
        m = re.match(r"^(\s*)(?:- )?(run):\s*(.*)$", lines[i])
        if not m:
            i += 1
            continue
        key_col = lines[i].index("run:")
        rest = m.group(3).strip()
        if re.fullmatch(r"[|>][+-]?[0-9]?", rest):
            body, j = [], i + 1
            while j < len(lines) and (not lines[j].strip() or len(lines[j]) - len(lines[j].lstrip()) > key_col):
                body.append(lines[j])
                j += 1
            yield i + 1, "\n".join(body)
            i = j
        else:
            yield i + 1, rest
            i += 1


def _jobs(lines: list[str]) -> dict[str, list[str]]:
    out: dict[str, list[str]] = {}
    in_jobs, current = False, None
    for line in lines:
        if re.match(r"^jobs:\s*$", line):
            in_jobs = True
            continue
        if in_jobs and re.match(r"^\S", line):
            in_jobs = False
        if not in_jobs:
            continue
        m = re.match(r"^  ([A-Za-z0-9_-]+):\s*$", line)
        if m:
            current = m.group(1)
            out[current] = []
        elif current:
            out[current].append(line)
    return out


def lint(text: str, factory_workflow: bool = True) -> LintReport:
    r = LintReport()
    lines = text.splitlines()
    for n, line in enumerate(lines, 1):
        if PLACEHOLDER.search(line):
            r.failures.append(f"line {n}: template placeholder left: {PLACEHOLDER.search(line).group(0)}")
        m = re.match(r"^\s*(?:- )?uses:\s*['\"]?([^\s'\"#]+)", line)
        if m:
            ref = m.group(1)
            if ref.startswith("./"):
                continue
            if ref.startswith("docker://"):
                if "@sha256:" not in ref:
                    r.failures.append(f"line {n}: docker action not pinned by digest: {ref}")
            elif not re.fullmatch(r"[A-Za-z0-9_.-]+/[A-Za-z0-9_./-]+@[0-9a-f]{40}", ref):
                r.failures.append(f"line {n}: action not pinned by commit SHA: {ref}")
    for n, script in _run_blocks(lines):
        if "${{" in script:
            r.failures.append(f"line {n}: expression inside run: (pass it through env:)")
    if any(re.search(r"\bpattern:", ln) for ln in lines):
        r.failures.append("artifact download by pattern: name each artifact, so no job can shadow another's")
    if not any(re.match(r"^permissions:", ln) for ln in lines):
        r.warnings.append("no top-level permissions: block")
    if any("pull_request_target" in ln for ln in lines):
        r.warnings.append("pull_request_target runs with secrets on outside code")
    if factory_workflow:
        for job, body in _jobs(lines).items():
            step = JOB_STEP.get(job)
            allowed = set(envcheck.JOB_SECRETS.get(step, ())) if step else set()
            for name in sorted(set(re.findall(r"secrets\.([A-Za-z0-9_]+)", "\n".join(body)))):
                if name not in allowed:
                    r.failures.append(f"job {job}: holds secret {name}, which its step may not hold (11.4)")
            if step in ("guard", "fetch", "agent", "publish", "failure"):
                env = re.search(r"^[^\S\n]+environment:\s*(\S+)", "\n".join(body), re.MULTILINE)
                if not env or env.group(1) != f"factory-{step}":
                    r.failures.append(f"job {job}: must use environment factory-{step}")
    return r
