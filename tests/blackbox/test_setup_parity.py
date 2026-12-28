"""Port ticket #41: `init`, `doctor` and their helpers, Python and Go side by side.

Needs `FACTORY_UNDER_TEST` and `FACTORY_PROBE`; skips without them. The seed is
fixed, so a failure repeats. `FACTORY_PARITY_ROUNDS` runs more rounds,
`FACTORY_PARITY_SEED` other input.
"""

import json
import os
import random
import shutil
import unittest

from . import repos
from .harness import ROOT, BlackBoxTest, probe, python_program, slice_config
from .test_parity import PY_PROBE, ROUNDS
from .test_workflow import VALUES

SEED = int(os.environ.get("FACTORY_PARITY_SEED", "41"))
REPOS = max(1, ROUNDS // 16)
GO = os.environ.get("FACTORY_UNDER_TEST") and os.environ.get("FACTORY_PROBE")

LINES = ["a", "b", "c", "x: 1", "", "  }", "é", "- [ ] done", "\t", "{", "#", "\x1b[2J", "a\u202eb\tc", "\ufffd"]
ENDS = ["\n"] * 12 + ["\r\n", "\r", "\u2028", "\x0c", ""]
GLOB = ["a", "b", "c", ".", "/", "*", "**", "?", "[", "]", "!", "-", "^", "\\", "{", "é", "\n", "[!", "a-", "-z", "[[]"]
LINT = [
    "permissions:", "jobs:", "  guard:", "  check:", "  publish:", "  other:", "    steps:", "      - run: |", "  x:",
    "        echo ${{ a }}", "      - run: echo ${{ a }}", "    run: >-", "      - uses: a/b@v1", "uses: './x'",
    "      uses: docker://a", "      - uses: a/b@" + "0" * 40, '      - uses: "a/b@' + "0" * 39 + '"', "  pattern: x",
    "xpattern: 1", "épattern: 1", "    environment: factory-guard", "    environment:", "      factory-publish",
    "    env: { A: \"${{ secrets.FACTORY_GIT_TOKEN }}\" }", "    y: secrets.X_1 secrets.FACTORY_TRACKER_TOKEN",
    "on: pull_request_target", "{{a}}", "${{ b }}", "{{{c}}}", "$ {{d}}", "{{ E }}", "", "   ", "\u00a0run: x",
    "\trun: |", "          ${{", "- run: |+2", "run:|", "jobs: # c",
]
PATH_PARTS = [
    "src", "lib", "test", "tests", "spec", "docs", "doc", "adr", "node_modules", "openspec", "changes", "archive",
    ".specify", ".kiro", "aidlc", "_bmad-output", ".claude", ".github", "workflows", "ADR", "a b", "é", "ΟΔΟΣ",
]
NAMES = [
    "README.md", "readme", "ARCHITECTURE", "CLAUDE.md", "AGENTS.md", "settings.json", "settings.local.json", "Makefile",
    "package.json", "go.mod", "go.sum", "uv.lock", "Cargo.toml", "ruff.toml", ".editorconfig", "a.min.js", "x.test.ts",
    "test_a.py", "a_test.go", "FooTest.java", "ci.yml", "factory-x.yaml", "Jenkinsfile", "CODEOWNERS", "x.ΟΔΟΣ",
    "x.PY", "a.b.c", "noext", "bad\u202e.md", "tick`.py", "new\nline.py", "esc\x1b.txt",
]
CONTENT = [
    "", "x\n", "x\n" * 201, "test:\n\ttrue\n", "test :\n", '{"scripts": {"test": "x"}}', "see AGENTS.md\n", "a\r\nb\rc",
    "ghp_" + "a" * 36, "-----BEGIN RSA PRIVATE KEY-----", "\0binary\n", "* @o\n", "/src/ @o\n.factory/ @p # q\n",
    '{"permissions": {"defaultMode": "acceptEdits"}}', '{"a": "\\u0062ypassPermissions"}', "{}", "{",
]
ANSWERS = [
    "", "?", "x", "1", "example-org/app", "a/b", "users:1", "users:1,2", "users:", "2.1.353", "claude-opus-5-5",
    "make test", "^src/", "^src/,^tests/", "(", " , ", "main", "  ?  ", "é", "a b", "[0-9]+", "A-[0-9]+",
]
# Each question's config path and a valid answer, in the order init asks.
QUESTIONS = [(tuple(path.split(".")), answer) for path, answer in (
    ("tracker.repo", "a/b"), ("key_pattern", ""), ("tracker.bot_account_id", "41898282"),
    ("tracker.gate1_actors", "users:1001,1002"), ("git_host.repo", "a/b"), ("git_host.default_branch", "main"),
    ("harness.version", "2.1.353"), ("harness.model", "claude-opus-5-5"), ("test_command", "make test"),
    ("build_paths", "^src/,^tests/"), ("gates.intent_approvers", "users:1001"),
    ("gates.spec_approvers", "users:1001,1003"), ("gates.plan_approvers", "users:1002,1004"))]


@unittest.skipUnless(GO, "needs FACTORY_UNDER_TEST and FACTORY_PROBE")
class ProbeParityTest(unittest.TestCase):
    def both(self, requests):
        want, got = probe(requests, PY_PROBE), probe(requests)
        for request, a, b in zip(requests, want, got):
            if a != b:
                self.fail(f"Python and Go differ\nrequest: {json.dumps(request)}\nPython: {a}\nGo:     {b}")

    def test_unified_diff(self):
        rnd = random.Random(SEED)

        def text(n):
            return "".join(rnd.choice(LINES) + rnd.choice(ENDS) for _ in range(n))

        requests = []
        for i in range(ROUNDS):
            old = text(rnd.choice((0, 1, 3, 8, 20)) if i % 20 else rnd.randrange(190, 420))
            new = old
            for _ in range(rnd.randrange(6)):
                lines = new.splitlines(keepends=True)
                at = rnd.randrange(len(lines) + 1)
                lines[at:at + rnd.randrange(4)] = [text(rnd.randrange(4))]
                new = "".join(lines)
            requests.append({"op": "udiff", "old": old, "new": new})
        self.both(requests)

    def test_codeowners(self):
        rnd = random.Random(SEED)
        plain = ["a", "b", "c", ".", "/", "/", "*", "*", "**", "?", "x.py", "src", ".factory", "é", "-", "{"]
        parts = [*plain, " ", " ", "\n", " @a", " @a", " @o/t", " a@b.example", " b", " #", "\t", "\r\n"]
        odd = [*GLOB, *parts, "\u2028", "\x1c", "\xa0", "\r", "\ufeff"]
        paths = ["src/x.py", ".factory/config.json", ".github/CODEOWNERS", "a/b/c", "x", "a", "[", "é/a.b"]
        self.both([{"op": "codeowners_cover", "paths": paths,
                    "text": "".join(rnd.choice(parts if i % 4 else odd) for _ in range(rnd.randrange(14)))}
                   for i in range(ROUNDS * 4)])

    def test_first_mismatch(self):
        rnd = random.Random(SEED)
        requests = []
        for name in ("factory.yml", "factory-events.yml"):
            rendered = probe([{"op": "workflow_render", "name": name, "values": VALUES}], PY_PROBE)[0]["ok"]
            for _ in range(ROUNDS):
                lines = rendered.split("\n")
                for _ in range(rnd.randrange(3)):
                    at = rnd.randrange(len(lines))
                    lines[at] = rnd.choice((lines[at] + " ", lines[at] + "\r", lines[at].replace("a", "b", 1),
                                            lines[at].replace("25", "7"), "", lines[at - 1],
                                            lines[at].replace("main", "dev"), lines[at] + "\u2028x"))
                requests.append({"op": "first_mismatch", "name": name, "job_minutes": rnd.choice((None, "25", "7")),
                                 "text": rnd.choice(("\n", "\r\n")).join(lines)})
        self.both(requests)

    def test_lint(self):
        rnd = random.Random(SEED)
        rendered = probe([{"op": "workflow_render", "name": "factory.yml", "values": VALUES}], PY_PROBE)[0]["ok"]
        requests = []
        for i in range(ROUNDS * 2):
            lines = rendered.splitlines() if i % 4 == 0 else [rnd.choice(LINT) for _ in range(rnd.randrange(14))]
            for _ in range(rnd.randrange(4) if i % 4 == 0 else 0):
                lines.insert(rnd.randrange(len(lines) + 1), rnd.choice(LINT))
            end = rnd.choice(("\n", "\n", "\r\n", "\u2028"))
            requests.append({"op": "workflow_lint", "factory": rnd.random() < 0.8, "text": end.join(lines)})
        self.both(requests)

    def test_render(self):
        rnd = random.Random(SEED)
        atoms = ["a", "1", "0", "-", "/", ".", ":", "@", "'", "\n", " ", "https://", "sha256:", "a" * 64, "%", "é"]
        requests = []
        for _ in range(ROUNDS):
            values = dict(VALUES)
            key = rnd.choice(list(VALUES))
            values[key] = rnd.choice(["".join(rnd.choice(atoms) for _ in range(rnd.randrange(5))), None, True, 5,
                                      VALUES[key] + rnd.choice(atoms), rnd.choice(atoms) + VALUES[key]])
            if rnd.random() < 0.1:
                del values[key]
            requests.append({"op": "workflow_render", "name": rnd.choice(("factory.yml", "factory-events.yml")),
                             "values": values})
        self.both(requests)

    def test_escape(self):
        rnd = random.Random(SEED)
        atoms = [b"a", b"/", b"`", b"\\", b"\n", b"\x00", b"\x7f", "é".encode(), "\u202e".encode(), "\u2028".encode(),
                 "\ue000".encode(), "\U000e0001".encode(), "\u00ad".encode(), b"\xff", b"\xc3", b"\xed\xa0\x80"]
        self.both([{"op": op, "hex": b"".join(rnd.choice(atoms) for _ in range(rnd.randrange(8))).hex()}
                   for op in ("escape", "printable") for _ in range(ROUNDS)])


@unittest.skipUnless(GO, "needs FACTORY_UNDER_TEST and FACTORY_PROBE")
class ProgramParityTest(BlackBoxTest):
    def both(self, *args, tty=None, env=None, note=""):
        """Run Python, then Go. Same code and output; after a crash the words may differ."""
        python = self.factory(*args, tty=tty, env=env, program_=python_program())
        go = self.factory(*args, tty=tty, env=env)
        where = f"{note}\nargs: {args}\nPython: {python}\nGo: {go}"
        self.assertEqual(go.code, python.code, where)
        if python.code != 1:
            self.assertEqual((go.out, go.err), (python.out, python.err), where)
        return python

    def random_repo(self, rnd, at, origin=None):
        files = {}
        for _ in range(rnd.randrange(14)):
            parts = [rnd.choice(PATH_PARTS) for _ in range(rnd.choice((0, 0, 1, 1, 2, 3)))]
            files["/".join([*parts, rnd.choice(NAMES)])] = rnd.choice(CONTENT)
        # A name cannot be both a file and a folder.
        files = {k: v for k, v in files.items() if not any(o.startswith(k + "/") for o in files)}
        repos.make(at, files, origin=origin or rnd.choice(
            (repos.ORIGIN, "git@github.com:a/b.git", "https://x.example/a", None)))
        for _ in range(rnd.randrange(3)):
            mode = rnd.choice(("120000", "160000"))
            content = b"target" if mode == "120000" else b"1" * 40
            path = "/".join((rnd.choice(("src", "tests", ".claude", "docs")), rnd.choice(NAMES[:8]) + "-l"))
            repos.add_entry(at, path.encode(), content, mode)

    def random_config(self, rnd):
        cfg = slice_config()
        for _ in range(rnd.choice((0, 1, 1, 2, 4))):
            where = cfg
            while True:
                key = rnd.choice(list(where))
                if isinstance(where[key], dict) and where[key] and rnd.random() < 0.6:
                    where = where[key]
                    continue
                break
            what = rnd.random()
            if what < 0.5:
                where[key] = None
            elif what < 0.65:
                del where[key]
                if not where:
                    break
            else:
                where[key] = rnd.choice(("", "x", True, False, 0, [], ["^src/"], {}, "youtrack", ["codeowners"]))
        if rnd.random() < 0.3:
            cfg.pop("init", None)
        return cfg

    def test_scan_and_doctor(self):
        rnd = random.Random(SEED)
        dod = {f".factory/dod/{p.name}": p.read_text(encoding="utf-8")
               for p in (ROOT / "factory" / "defaults" / "dod").glob("*.md")}
        for i in range(REPOS * 2):
            repo = self.tmp / f"r{i}"
            self.random_repo(rnd, repo)
            if rnd.random() < 0.7:
                files = {".factory/config.json": json.dumps(self.random_config(rnd), indent=rnd.choice((None, 2)))}
                files.update({k: v for k, v in dod.items() if rnd.random() < 0.9})
                if rnd.random() < 0.7:
                    files[".factory/assessment.md"] = "# A\n"
                repos.commit(repo, files)
            for command in (("init", "--scan"), ("doctor",)):
                self.both("--repo", str(repo), *command, note=f"round {i}")

    def snapshot(self, repo):
        return {k: v for k, v in repos.snapshot(repo).items() if not k.startswith(".git" + os.sep)}

    def some_nulls(self, rnd):
        """A valid config with nulls, and the answers to its questions, in order."""
        cfg = slice_config()
        cfg["enabled"] = False
        del cfg["init"]
        asked = []
        for (path, value) in QUESTIONS:
            where = cfg
            for key in path[:-1]:
                where = where[key]
            if path[-1] in where and rnd.random() < 0.3:
                where[path[-1]] = None
                asked.append(value)
        return cfg, asked

    def draft(self):
        found = list((self.home / ".factory" / "drafts").glob("*.json"))
        return (found[0], found[0].read_bytes()) if found else (None, None)

    def test_ask_and_apply(self):
        rnd = random.Random(SEED)
        applied = 0
        for i in range(REPOS):
            repo, copy = self.tmp / f"a{i}", self.tmp / f"a{i}-before"
            self.random_repo(rnd, repo, origin=rnd.choice((repos.ORIGIN, None)))
            answers = [value for _, value in QUESTIONS]
            if rnd.random() < 0.4:
                cfg, answers = self.some_nulls(rnd)
                if rnd.random() < 0.2:
                    cfg = self.random_config(rnd)
                repos.commit(repo, {".factory/config.json": json.dumps(cfg)})
            if rnd.random() < 0.3:  # a work file that init must diff against, but not commit
                (repo / ".factory").mkdir(exist_ok=True)
                (repo / ".factory" / "assessment.md").write_bytes(rnd.choice((b"old\r\nlines\r", b"\xff\xfe\n", b"")))
            typed = "".join((rnd.choice(ANSWERS) if rnd.random() < 0.15 else a) + "\n" for a in answers)
            typed = (typed + "\n" * 40).encode()
            shutil.rmtree(self.home / ".factory", ignore_errors=True)
            python = self.factory("--repo", str(repo), "init", tty=typed, program_=python_program())
            path, want = self.draft()
            shutil.rmtree(self.home / ".factory", ignore_errors=True)
            go = self.factory("--repo", str(repo), "init", tty=typed)
            where = f"round {i}\ntyped: {typed!r}\nPython: {python}\nGo: {go}"
            self.assertEqual(go.code, python.code, where)
            if python.code != 1:
                self.assertEqual((go.out, go.err), (python.out, python.err), where)
            self.assertEqual(self.draft(), (path, want), where)
            if python.code != 0:
                continue
            h = python.out.rsplit("factory init --apply ", 1)[1].split()[0]
            shutil.copytree(repo, copy, symlinks=True)
            results = []
            for program_ in (python_program(), None):  # the same draft, applied by each
                shutil.rmtree(repo)
                shutil.copytree(copy, repo, symlinks=True)
                path.write_bytes(want)
                result = self.factory("--repo", str(repo), "init", "--apply", h, program_=program_)
                results.append((result.code, result.out, result.err if result.code != 1 else "", self.snapshot(repo)))
            self.assertEqual(results[1], results[0], where)
            applied += results[0][0] == 0
        self.assertGreater(applied, REPOS // 4, "too few rounds reached apply")

    def test_go_refuses_what_it_cannot_do_safely(self):  # differences, on purpose
        repos.make(self.repo)
        for home in ("", "rel"):
            result = self.factory("--repo", str(self.repo), "init", tty=repos.answers(), env={"HOME": home})
            self.assertExit(result, 2)
            self.assertIn("HOME must be an absolute path", result.err)
        for pattern in ("^src/(?=x)", r"\d+"):
            typed = "\n" + pattern + "\n" * 1 + "\n" * 40
            result = self.factory("--repo", str(self.repo), "init", tty=typed.encode())
            self.assertGreater(result.out.count("What do ticket keys look like"), 1, pattern)
        victim = self.tmp / "victim"
        victim.write_text("keep")
        self.assertExit(self.factory("--repo", str(self.repo), "init", tty=repos.answers()), 0)
        path, _ = self.draft()
        os.symlink(victim, path.with_suffix(".tmp"))
        self.assertExit(self.factory("--repo", str(self.repo), "init", tty=repos.answers()), 0)
        self.assertEqual(victim.read_text(), "keep")


if __name__ == "__main__":
    unittest.main()
