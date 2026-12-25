"""Run the `factory` program as a separate process and read what it did.

`FACTORY_UNDER_TEST=<path>` runs that program. Unset builds the zipapp into a
temp folder and runs it through `launch_py.py`. No import of `factory` here:
these tests judge the Python and the Go program alike.
"""

from __future__ import annotations

import atexit
import json
import os
import shutil
import subprocess
import sys
import tempfile
import unittest
from dataclasses import dataclass
from pathlib import Path

from .fake_github import FakeGitHub

ROOT = Path(__file__).resolve().parents[2]
FIXTURES = ROOT / "tests" / "fixtures"
LAUNCHER = Path(__file__).with_name("launch_py.py")
TIMEOUT = 60
NO_GITHUB = "http://127.0.0.1:9"  # nothing listens: a test without a fake reaches no one

_program: list[str] | None = None


def program() -> list[str]:
    """The command that starts the program under test."""
    global _program
    if _program is None:
        chosen = os.environ.get("FACTORY_UNDER_TEST")
        if chosen:
            path = Path(chosen).resolve()
            if not (path.is_file() and os.access(path, os.X_OK)):
                raise RuntimeError(f"FACTORY_UNDER_TEST is not an executable file: {chosen}")
            _program = [str(path)]
        else:
            tmp = tempfile.mkdtemp(prefix="factory-blackbox-")
            atexit.register(shutil.rmtree, tmp, ignore_errors=True)
            pyz = Path(tmp) / "factory.pyz"
            subprocess.run([sys.executable, "-I", str(ROOT / "scripts" / "build_pyz.py"), "--out", str(pyz)],
                           check=True, capture_output=True, timeout=TIMEOUT)
            _program = [sys.executable, "-I", str(LAUNCHER), str(pyz)]
    return _program


def redirectable_program() -> list[str]:
    """The command for a test with a fake API.

    The Python starter redirects by itself. The compiled release has no such
    switch, so the Go code runs inside the test-only probe: `probe cli ...`.
    """
    if not os.environ.get("FACTORY_UNDER_TEST"):
        return program()
    if not os.environ.get("FACTORY_PROBE"):
        raise RuntimeError("tests with a fake API need FACTORY_PROBE next to FACTORY_UNDER_TEST")
    return [*probe_program(), "cli"]


def probe_program() -> list[str]:
    """The test-only probe: `FACTORY_PROBE=<path>` (Go), else the Python one."""
    chosen = os.environ.get("FACTORY_PROBE")
    if not chosen:
        return [sys.executable, "-I", str(Path(__file__).with_name("probe.py"))]
    path = Path(chosen).resolve()
    if not (path.is_file() and os.access(path, os.X_OK)):
        raise RuntimeError(f"FACTORY_PROBE is not an executable file: {chosen}")
    return [str(path)]


def probe(requests: list[dict], program_: list[str] | None = None) -> list[dict]:
    proc = subprocess.run(program_ or probe_program(), input=json.dumps(requests), capture_output=True,
                          encoding="utf-8", timeout=TIMEOUT)
    if proc.returncode != 0:
        raise AssertionError(f"probe exit {proc.returncode}: {proc.stderr}")
    return json.loads(proc.stdout)


def slice_config() -> dict:
    return json.loads((FIXTURES / "github-slice.json").read_text(encoding="utf-8"))


@dataclass
class Result:
    code: int
    out: str
    err: str


class BlackBoxTest(unittest.TestCase):
    """One temp folder per test: `repo/` (the project), `work/` (in, out), `home/`."""

    def setUp(self):
        tmp = tempfile.TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        self.tmp = Path(tmp.name).resolve()
        self.repo, self.work, self.home = self.tmp / "repo", self.tmp / "work", self.tmp / "home"
        for path in (self.repo, self.work / "in", self.work / "out", self.home):
            path.mkdir(parents=True)
        self.fake: FakeGitHub | None = None

    def project(self, cfg: dict | None = None, *, raw: str | None = None, assessment: bool = True) -> None:
        """Write `.factory/`: config, definition-of-done files and assessment."""
        fac = self.repo / ".factory"
        fac.mkdir(exist_ok=True)
        if raw is not None or cfg is not None:
            (fac / "config.json").write_text(raw if raw is not None else json.dumps(cfg), encoding="utf-8")
        shutil.copytree(ROOT / "factory" / "defaults" / "dod", fac / "dod", dirs_exist_ok=True)
        if assessment:
            (fac / "assessment.md").write_text("# Assessment\n", encoding="utf-8")

    def github(self) -> FakeGitHub:
        self.fake = FakeGitHub(FIXTURES / "github")
        self.addCleanup(self._stop_fake)
        return self.fake

    def _stop_fake(self) -> None:
        self.fake.close()
        self.assertEqual(self.fake.unknown, [], "the program asked the fake for something it does not serve")

    def put(self, name: str, doc: dict) -> None:
        (self.work / name).write_text(json.dumps(doc), encoding="utf-8")

    def get(self, name: str) -> dict:
        return json.loads((self.work / name).read_text(encoding="utf-8"))

    def factory(self, *args: str, env: dict[str, str] | None = None) -> Result:
        """Run with a clean environment: the program refuses unknown variables."""
        full = {"PATH": os.environ.get("PATH", os.defpath), "HOME": str(self.home),
                "TMPDIR": str(self.tmp), "LANG": "C.UTF-8", **(env or {})}
        # `guard` and `fetch` call the tracker: without a redirect, a bug in a
        # test run could reach the real api.github.com.
        calls_out = self.fake is not None or any(c in args for c in ("guard", "fetch", "publish", "proxy"))
        command = redirectable_program() if calls_out else program()
        # The Python starter and the probe take the variable out again. The
        # release program refuses it, as any unknown FACTORY_* name.
        if calls_out or not os.environ.get("FACTORY_UNDER_TEST"):
            full["FACTORY_TEST_GITHUB"] = self.fake.url if self.fake is not None else NO_GITHUB
        proc = subprocess.run([*command, *args], cwd=self.tmp, env=full, stdin=subprocess.DEVNULL,
                              capture_output=True, encoding="utf-8", timeout=TIMEOUT)
        return Result(proc.returncode, proc.stdout, proc.stderr)

    def assertExit(self, result: Result, code: int) -> None:
        self.assertEqual(result.code, code, f"stdout:\n{result.out}\nstderr:\n{result.err}")
