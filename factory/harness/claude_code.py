"""Claude Code adapter (9.1, 9.2, ADR-0023).

Maps factory tool entries to Claude Code flags, builds the command, runs it
and reads its JSON output. The exit code is recorded, never trusted alone:
the check step decides.

Flags, from Claude Code 2.1.353 and spikes S2 and S4:
- `--bare`: no hooks, skills from plugins, MCP, CLAUDE.md or memory from
  discovery. Auth only from ANTHROPIC_API_KEY.
- `--restricted`: ignores user, project and local settings, so a user's
  allow rules cannot widen the tool list (S1 finding). Confines file tools
  to the working folder.
- `--strict-mcp-config` with no `--mcp-config`: no MCP servers.
- `--tools`: only the built-in tools the entries need. Bare mode would
  otherwise turn on Bash, Edit and Read (S4).
- The prompt goes in on stdin: no argv length limit, and no clash with the
  variadic `--allowedTools` (S2).
"""

from __future__ import annotations

import json
import re
import shlex
import subprocess
from dataclasses import dataclass, field
from typing import Any, Mapping, Sequence

from factory import envcheck, shipped
from factory.exits import Exit, FactoryExit

PROGRAM = "claude"
TESTED_VERSION = "2.1.353"

NAMED = {"read": ("Read", "Glob", "Grep"), "edit": ("Edit",), "write": ("Write",)}
SHELL_RE = re.compile(r"shell\((prefix:)?(.+)\)")
# After `{change}` expands, an argv may hold only these characters. No shell
# operators, quotes, globs or rule syntax.
SAFE_ARGV = re.compile(r"[A-Za-z0-9 ._/=-]+")
ALWAYS_DENIED = ("WebFetch", "WebSearch")
MODES = ("read_only", "plan", "build")


def _cfg_error(message: str) -> FactoryExit:
    return FactoryExit(Exit.CONFIG_INVALID, message)


@dataclass(frozen=True)
class ToolPlan:
    tools: tuple[str, ...]          # for --tools
    allowed: tuple[str, ...]        # for --allowedTools
    dropped: tuple[str, ...] = ()   # shell entries dropped while egress is open (12.5)


def map_tools(entries: Sequence[str], change: str, mode: str, egress_closed: bool) -> ToolPlan:
    """Factory entries (9.1) to Claude Code tools. Refuse what cannot map."""
    if mode not in MODES:
        raise ValueError(mode)
    if mode == "read_only":
        return ToolPlan((), ())
    tools: list[str] = []
    allowed: list[str] = []
    dropped: list[str] = []
    for entry in entries:
        if entry in NAMED:
            for name in NAMED[entry]:
                if name not in tools:
                    tools.append(name)
                    allowed.append(name)
            continue
        m = SHELL_RE.fullmatch(entry)
        if not m:
            raise _cfg_error(f"tool entry {entry!r} has no Claude Code mapping")
        prefix, argv = bool(m.group(1)), m.group(2).replace("{change}", change)
        if not SAFE_ARGV.fullmatch(argv) or argv != " ".join(argv.split()):
            raise _cfg_error(f"tool entry {entry!r} holds characters the adapter will not map")
        words = shlex.split(argv)
        if not words or words[0] not in shipped.FRAMEWORK_PROGRAMS:
            raise _cfg_error(f"tool entry {entry!r} does not name a framework CLI")
        # 12.5: while egress is open, build runs get no shell tool, and
        # other runs only exact argv entries.
        if not egress_closed and (mode == "build" or prefix):
            dropped.append(entry)
            continue
        allowed.append(f"Bash({argv}:*)" if prefix else f"Bash({argv})")
        if "Bash" not in tools:
            tools.append("Bash")
    return ToolPlan(tuple(tools), tuple(allowed), tuple(dropped))


def build_command(plan: ToolPlan, model: str, json_schema: dict | None,
                  forbidden_flags: Sequence[str] = ()) -> list[str]:
    cmd = [PROGRAM, "-p", "--bare", "--restricted", "--strict-mcp-config", "--no-session-persistence",
           "--output-format", "json", "--model", model, "--tools", ",".join(plan.tools)]
    if json_schema is not None:
        cmd += ["--json-schema", json.dumps(json_schema, separators=(",", ":"))]
    cmd += ["--disallowedTools", *ALWAYS_DENIED]
    if plan.allowed:
        cmd += ["--allowedTools", *plan.allowed]
    banned = (*shipped.SHIPPED_FORBIDDEN_FLAGS["claude-code"], *forbidden_flags)
    for arg in cmd:
        for flag in banned:
            name = flag.split("=", 1)[0]
            if arg == flag or arg == name or arg.startswith(name + "="):
                raise FactoryExit(Exit.CRASH, f"adapter bug: forbidden flag {flag} in the command")
    return cmd


def build_env(base: Mapping[str, str], home: str, model_token: str, model_url: str | None,
              framework_env: Mapping[str, str], forbidden_env: Mapping[str, str],
              framework: str = "openspec") -> dict[str, str]:
    """`base` is already the child allowlist (envcheck.child_env)."""
    env = dict(base)
    for name, value in framework_env.items():
        why = envcheck.framework_env_problem(framework, name)
        if why is not None:  # config validation refuses these too
            raise FactoryExit(Exit.CONFIG_INVALID, f"framework env {name} {why}")
        env[name] = value
    env.update({
        "HOME": home,                      # empty: no user settings, no login (S2)
        "ANTHROPIC_API_KEY": model_token,  # the real key, or the proxy placeholder (S4)
        "CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC": "1",
        "DISABLE_AUTOUPDATER": "1",
        "DISABLE_TELEMETRY": "1",
    })
    env.pop("ANTHROPIC_BASE_URL", None)
    if model_url:
        env["ANTHROPIC_BASE_URL"] = model_url
    for name, must in forbidden_env.items():
        why = envcheck.forbidden_env_problem(name, must, shipped.FRAMEWORKS)
        if why is not None:
            raise FactoryExit(Exit.CONFIG_INVALID, f"forbidden_env {name} {why}")
        if must == "":
            env.pop(name, None)
        else:
            env[name] = must
    return env


@dataclass
class HarnessRun:
    exit_code: int
    is_error: bool
    cost_usd: float | None
    turns: int | None
    denials: list[Any] = field(default_factory=list)
    structured: Any = None
    terminal_reason: str | None = None
    text: str = ""

    def record(self) -> dict:
        """For `out/harness.json`: what the run did, never the model text."""
        return {"exit_code": self.exit_code, "is_error": self.is_error, "cost_usd": self.cost_usd,
                "turns": self.turns, "denials": len(self.denials), "terminal_reason": self.terminal_reason}


def parse_output(exit_code: int, stdout: bytes) -> HarnessRun:
    try:
        data = json.loads(stdout.decode("utf-8"))
    except (UnicodeDecodeError, ValueError):
        raise FactoryExit(Exit.TRANSPORT if exit_code else Exit.CRASH,
                          f"the harness printed no JSON result (exit {exit_code})") from None
    if not isinstance(data, dict):
        raise FactoryExit(Exit.CRASH, "the harness result is not a JSON object")
    run = HarnessRun(
        exit_code=exit_code,
        is_error=bool(data.get("is_error")) or exit_code != 0,
        cost_usd=data.get("total_cost_usd") if isinstance(data.get("total_cost_usd"), (int, float)) else None,
        turns=data.get("num_turns") if isinstance(data.get("num_turns"), int) else None,
        denials=list(data.get("permission_denials") or []),
        structured=data.get("structured_output"),
        terminal_reason=data.get("terminal_reason") if isinstance(data.get("terminal_reason"), str) else None,
        text=data.get("result") if isinstance(data.get("result"), str) else "",
    )
    if run.terminal_reason == "api_error":
        raise FactoryExit(Exit.TRANSPORT, "model API error")
    return run


def version(env: Mapping[str, str]) -> str | None:
    try:
        out = subprocess.run([PROGRAM, "--version"], capture_output=True, env=dict(env), timeout=60, check=False)
    except (OSError, subprocess.TimeoutExpired):
        return None
    m = re.match(rb"\s*([0-9]+\.[0-9]+\.[0-9]+)", out.stdout)
    return m.group(1).decode() if m else None


def run(cmd: Sequence[str], prompt: str, cwd: str, env: Mapping[str, str], timeout_s: int,
        runner=subprocess.run) -> HarnessRun:
    try:
        proc = runner(list(cmd), input=prompt.encode("utf-8"), capture_output=True, cwd=cwd, env=dict(env),
                      timeout=timeout_s, check=False)
    except subprocess.TimeoutExpired:
        raise FactoryExit(Exit.CRASH, f"the harness ran longer than {timeout_s} s") from None
    except OSError as exc:
        raise FactoryExit(Exit.CRASH, f"cannot start the harness: {exc.strerror}") from None
    return parse_output(proc.returncode, proc.stdout)
