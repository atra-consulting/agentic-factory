"""Ticket #42, plan group 3: freeze what Python answers, for the Go tests to replay.

Run once, on Python 3.13, from the repo root:

    python3 -I -m unittest discover -s tests -t . -p freeze_golden.py

It writes `tests/blackbox/testdata/golden/`. `golden_test.go` replays the files.
It goes away with the Python code.
"""

from __future__ import annotations

import gzip
import json
import os
import random
import shutil
import sys
import unittest

from . import repos
from .harness import FIXTURES, ROOT, probe
from .test_guard_parity import Random, recorded, small_cases
from .test_parity import PY_PROBE, WORDS, Gen
from .test_setup_parity import ANSWERS, QUESTIONS, REPOS, SEED, ProbeParityTest, ProgramParityTest

OUT = ROOT / "tests" / "blackbox" / "testdata" / "golden"


def pack(name: str, value) -> None:
    OUT.mkdir(parents=True, exist_ok=True)
    data = json.dumps(value).encode()
    (OUT / f"{name}.json.gz").write_bytes(gzip.compress(data, 9, mtime=0))


def freeze(name: str, requests: list[dict]) -> None:
    """The requests as the probe reads them, and Python's answer to each."""
    pack(f"{name}.requests", requests)
    pack(f"{name}.answers", probe(requests, PY_PROBE))


@unittest.skipUnless(sys.version_info[:2] == (3, 13), "the answers are frozen on Python 3.13")
class FreezeProbes(unittest.TestCase):
    def test_parity(self):
        freeze("parity", list(Gen(36).requests()))

    def test_guard(self):
        seen = recorded()
        freeze("guard_recorded", [q for q in seen if q["op"] != "fetch_build"])
        freeze("fetch_recorded", [q for q in seen if q["op"] == "fetch_build"])
        freeze("guard_random", list(Random(38).cases(2500)))
        freeze("small", small_cases())

    def test_markers(self):
        """The functions that define markers, hashes and ticket keys."""
        gen = Gen(42)
        parts = ["a", "A", "1", " ", "-", ".", "_", "/", "..", "\\", "~", "%", "=", ",", "é", "İ", "\n", "\t", "\x00", ""]
        fields = {"key": ["1", "AH-12", "a b", "é", ""], "phase": ["intent", "spec", "x"], "run": ["1-1", "2", "-"],
                  "runkey": ["0" * 16, "0" * 15, "F" * 16], "reason": ["crash", "label_mix", "no"],
                  "commit": ["a" * 40, "a" * 39], "answers": ["a,b", "-", ["Q1", "Q2"], [], None],
                  "Bad Name": ["1"]}  # a field "kind" is a mistake only the Python call can make
        requests = []
        lines = [gen.marker() for _ in range(600)]
        for _ in range(600):
            names = gen.rnd.sample(sorted(fields), gen.pick([1, 3, 4, 5]))
            requests.append({"op": "marker_format", "kind": gen.pick(["stop", "start", "gate2", "local-qa", "x y", ""]),
                             "fields": {n: gen.pick(fields[n]) for n in names}})
            requests.append({"op": "marker_format", "kind": "stop", "fields": {
                "key": gen.text(parts, 4) or "1", "phase": "spec", "run": "1-1", "runkey": "0" * 16,
                "reason": "crash"}})
        requests += [{"op": "marker_parse", "line": line} for line in lines]
        requests += [{"op": "marker_like", "line": line} for line in lines]
        for _ in range(400):
            requests.append({"op": "run_key", "key": gen.text(WORDS, 3), "phase": gen.pick(["intent", "spec", ""]),
                             "input": gen.pick([None, "", "-", "5", "é"]), "approved": gen.pick([None, "", "a" * 40])})
            requests.append({"op": "files_hash", "files": [
                [gen.text(parts, 4), gen.pick(["100644", "100755", "120000"]), gen.text(WORDS, 4)]
                for _ in range(gen.rnd.randrange(4))]})
            requests.append({"op": "safe_relative", "paths": [gen.text(parts) for _ in range(4)]})
            requests.append({"op": "dod", "text": gen.dod()["dod"]})
        slice_cfg = json.loads((FIXTURES / "github-slice.json").read_text(encoding="utf-8"))
        youtrack = dict(slice_cfg, key_pattern="^AH-[0-9]+$", tracker={
            "type": "youtrack", "site": "https://example.youtrack.cloud", "bot_account_id": "1-7",
            "states": slice_cfg["tracker"]["states"], "gate1_actors": "users:1-2",
            "comment_authors": ["gate1_actors"], "state_field": "Factory"})
        keys = ["1", "07", "0", "-1", "12\n", " 1", "1 ", "١", "AH-12", "ah-12", "AH-012", "AH-12\n", "AH-", "x/../1", "",
                "9" * 30]
        requests += [{"op": "tracker_key", "config": c, "keys": keys, "token": t}
                     for c in (slice_cfg, youtrack) for t in (None, "", "tok")]
        freeze("markers", requests)

    def test_setup(self):
        seen: list[dict] = []

        class Record(ProbeParityTest):
            def both(self, requests):
                seen.extend(requests)

        for name in ("test_unified_diff", "test_codeowners", "test_lint", "test_escape"):
            getattr(Record(name), name)()
        freeze("setup", seen)


class FreezeProgram(ProgramParityTest):
    """`init`, `doctor` and `--apply` of the Python program on fixed repos."""

    __unittest_skip__ = False

    def setUp(self):
        super().setUp()
        self.log: list[list] = []
        self.cases: list[dict] = []
        real = repos.make, repos.commit, repos.add_entry

        def make(repo, files=None, origin=repos.ORIGIN):
            self.log.append(["make", repos.HEALTHY if files is None else files, origin])
            # `make` commits through `commit`, which must not log a second time.
            repos.commit = real[1]
            try:
                real[0](repo, files, origin)
            finally:
                repos.commit = commit

        def commit(repo, files=None):
            self.log.append(["commit", files or {}])
            real[1](repo, files)

        def add_entry(repo, path, content=b"x\n", mode="100644"):
            self.log.append(["entry", path.decode(), content.decode(), mode])
            real[2](repo, path, content, mode)

        repos.make, repos.commit, repos.add_entry = make, commit, add_entry
        self.addCleanup(lambda: (setattr(repos, "make", real[0]), setattr(repos, "commit", real[1]),
                                 setattr(repos, "add_entry", real[2])))

    def plain(self, text: str, repo) -> str:
        """Without the paths of this run."""
        for path, name in ((repo, "<REPO>"), (self.home, "<HOME>"), (self.tmp, "<TMP>")):
            for spelled in (os.path.realpath(path), str(path)):
                text = text.replace(spelled, name)
        return text

    def run_one(self, repo, *args, tty=None) -> dict:
        result = self.factory("--repo", str(repo), *args, tty=tty)
        # After a crash the words may differ.
        return {"args": list(args), "code": result.code, "out": self.plain(result.out, repo),
                "err": "" if result.code == 1 else self.plain(result.err, repo)}

    def test_scan_and_doctor(self):
        rnd = random.Random(SEED)
        dod = {f".factory/dod/{p.name}": p.read_text(encoding="utf-8")
               for p in (ROOT / "factory" / "defaults" / "dod").glob("*.md")}
        for i in range(REPOS * 2):
            repo = self.tmp / f"r{i}"
            self.log = []
            self.random_repo(rnd, repo)
            if rnd.random() < 0.7:
                files = {".factory/config.json": json.dumps(self.random_config(rnd), indent=rnd.choice((None, 2)))}
                files.update({k: v for k, v in dod.items() if rnd.random() < 0.9})
                if rnd.random() < 0.7:
                    files[".factory/assessment.md"] = "# A\n"
                repos.commit(repo, files)
            steps = self.log
            self.cases.append({"repo": steps, "runs": [self.run_one(repo, *c) for c in (("init", "--scan"),
                                                                                           ("doctor",))]})
        pack("scan_doctor", self.cases)

    def test_ask_and_apply(self):
        rnd = random.Random(SEED)
        applied = 0
        for i in range(REPOS):
            repo = self.tmp / f"a{i}"
            self.log = []
            self.random_repo(rnd, repo, origin=rnd.choice((repos.ORIGIN, None)))
            answers = [value for _, value in QUESTIONS]
            if rnd.random() < 0.4:
                cfg, answers = self.some_nulls(rnd)
                if rnd.random() < 0.2:
                    cfg = self.random_config(rnd)
                repos.commit(repo, {".factory/config.json": json.dumps(cfg)})
            if rnd.random() < 0.3:
                (repo / ".factory").mkdir(exist_ok=True)
                content = rnd.choice((b"old\r\nlines\r", b"\xff\xfe\n", b""))
                (repo / ".factory" / "assessment.md").write_bytes(content)
                self.log.append(["write", ".factory/assessment.md", content.hex()])
            typed = "".join((rnd.choice(ANSWERS) if rnd.random() < 0.15 else a) + "\n" for a in answers)
            typed = (typed + "\n" * 40).encode()
            shutil.rmtree(self.home / ".factory", ignore_errors=True)
            ask = self.run_one(repo, "init", tty=typed)
            path, raw = self.draft()
            case = {"repo": self.log, "typed": typed.hex(), "ask": ask,
                    "draft": None if raw is None else self.plain(raw.decode("utf-8", "surrogateescape"), repo)}
            self.cases.append(case)
            if ask["code"] != 0:
                continue
            h = ask["out"].rsplit("factory init --apply ", 1)[1].split()[0]
            case["apply"] = self.run_one(repo, "init", "--apply", h)
            case["files"] = {name: [mode, data.hex()] for name, (mode, data) in self.snapshot(repo).items()}
            applied += case["apply"]["code"] == 0
        self.assertGreater(applied, REPOS // 4, "too few rounds reached apply")
        pack("ask_apply", self.cases)

    test_go_refuses_what_it_cannot_do_safely = None


if __name__ == "__main__":
    unittest.main()
