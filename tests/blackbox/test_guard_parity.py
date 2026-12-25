"""Port ticket #38: the guard and fetch logic, Python against Go.

Two sources of cases, both sent to both probes:

* every call the Python unit tests make to `decide`, `reverify` and
  `fetch.build`, recorded while those tests run here, and
* random ticket histories.

So the Go core carries the unit tests without a second copy of them.
"""

import io
import json
import os
import random
import unittest

from factory import config, fetch, guard, markers
from tests import test_guard as stories

from .harness import probe
from .probe_guard import encode
from .test_parity import PY_PROBE, comparable

UNIT_TESTS = ("tests.test_guard", "tests.test_fetch", "tests.test_snapshot")


def recorded() -> list[dict]:
    """Run the unit tests and keep what they asked the pure functions."""
    seen: list[dict] = []
    real = guard.decide, guard.reverify, fetch.build

    def decide(s):
        seen.append({"op": "decide", "snapshot": encode(s)})
        return real[0](s)

    def reverify(s, doc):
        seen.append({"op": "reverify", "snapshot": encode(s), "doc": encode(doc)})
        return real[1](s, doc)

    def build(doc, cfg, issue, comments, members):
        seen.append({"op": "fetch_build", "guard": encode(doc), "cfg": encode(cfg), "issue": encode(issue),
                     "comments": encode(comments), "members": encode(members)})
        return real[2](doc, cfg, issue, comments, members)

    guard.decide, guard.reverify, fetch.build = decide, reverify, build
    try:
        suite = unittest.defaultTestLoader.loadTestsFromNames(UNIT_TESTS)
        result = unittest.TextTestRunner(stream=io.StringIO()).run(suite)
    finally:
        guard.decide, guard.reverify, fetch.build = real
    if not result.wasSuccessful():
        raise AssertionError("the unit tests failed while recording")
    return seen


ACTORS = (stories.BOT, stories.GATE1, stories.PLAN1, stories.SPEC2, stories.PLAN2, stories.STRANGER)
STATES = tuple(stories.LBL)
BODIES = ("[Human] please change X", "no prefix", "FACTORY v1 kind=local-answer key=123", "[Human] x\n\nFACTORY v1 junk")


class Random:
    def __init__(self, seed: int):
        self.r = random.Random(seed)

    def story(self) -> stories.Story:
        r = self.r
        cfg = stories.slice_config()
        if r.random() < 0.3:
            cfg["gates"]["four_eyes"] = True
        if r.random() < 0.1:
            cfg["tracker"]["comment_authors"] = ["gate1_actors", "codeowners", "group:org/devs"]
        if r.random() < 0.1:
            cfg.setdefault("caps", {})["max_runs_per_ticket_per_day"] = r.randrange(1, 4)
        s = stories.Story(cfg)
        start = r.choice(("empty", "gate1", "at_intent_review", "at_spec_review", "at_plan_review"))
        if start != "empty":
            getattr(s, start)()
        for _ in range(r.randrange(0, 5)):
            self.step(s)
        return s

    def step(self, s: stories.Story) -> None:
        r = self.r
        actor = r.choice(ACTORS)
        what = r.choice(("move", "move", "move", "human", "bot", "bot", "gate", "doc", "unstop", "edit", "text"))
        if what == "move":
            s.move(r.choice(STATES), actor, bot=actor == stories.BOT, keep=r.random() < 0.15)
        elif what == "human":
            s.human(actor, r.choice(BODIES), edited=r.random() < 0.2)
        elif what == "unstop":
            s.unstop(actor)
        elif what == "gate":
            kind, commit = r.choice((("gate2", stories.INTENT_C), ("gate3", stories.SPEC_C), ("gate4", stories.PLAN_C)))
            extra = {"auto": r.choice("01")} if kind == "gate2" else {}
            s.bot(kind, phase={"gate2": "spec", "gate3": "plan", "gate4": "build"}[kind], commit=commit,
                  approver=actor, **extra)
        elif what == "doc":
            getattr(s, r.choice(("intent_doc", "spec_doc", "plan_doc")))()
        elif what == "bot":
            self.bot(s)
        elif what == "edit" and s.comments:
            i = r.randrange(len(s.comments))
            c = s.comments[i]
            s.comments[i] = guard.Comment(c.id, c.author, c.author_is_bot,
                                          r.choice((c.body, c.body + "x", "[AI] gone")), c.at, True,
                                          edited_at=s.tick())
        elif what == "text":
            if r.random() < 0.5:
                s.body = s.body + "more"
            else:
                s.body_edited_at = s.tick()

    def bot(self, s: stories.Story) -> None:
        r = self.r
        kind = r.choice(("start", "start", "stop", "assess", "questions", "assumptions", "build", "gate1"))
        runkey = r.choice(("0123456789abcdef", self.current_runkey(s)))
        if kind == "start":
            s.bot("start", runkey=runkey, attempt=str(r.randrange(1, 4)),
                  expires=str(r.choice((1, s.t + 99999, 10**30))))
        elif kind == "stop":
            s.bot("stop", reason=r.choice(("test_failed", "bad_transition")), runkey=runkey)
        elif kind == "assess":
            s.bot("assess", runkey=runkey, verdict=r.choice(("ready", "not_ready")), reasons=[])
        elif kind == "gate1":
            s.bot("gate1", actor=r.choice(ACTORS), tickethash=markers.ticket_hash(s.title, s.body))
        else:
            try:
                s.bot(kind, runkey=runkey)
            except markers.MarkerError:
                s.human()

    def current_runkey(self, s: stories.Story) -> str:
        d = s.decide()
        return dict(d.guard_file or {}).get("runkey", "0123456789abcdef")

    def snapshot(self, s: stories.Story) -> guard.Snapshot:
        r = self.r
        over = {}
        changes = r.sample(("head", "hashes", "pr", "closed", "label", "ref", "key", "hint", "default", "commit",
                            "enabled", "now", "reporter", "groups"), r.choice((0, 0, 0, 1, 1, 2)))
        if "head" in changes:
            over["branch_head"] = r.choice((None, "f" * 40, stories.INTENT_C, stories.SPEC_C))
        if "hashes" in changes:
            over["files_hashes"] = {}
        if "pr" in changes:
            over["pr"] = guard.PullRequest(5, r.random() < 0.5, r.random() < 0.3)
        if "closed" in changes:
            over["issue_open"] = False
        if "label" in changes:
            over["labels"] = frozenset(s.labels | {r.choice(("factory:zzz", "bug", stories.LBL["code_review"],
                                                              stories.LBL["build"]))})
        if "ref" in changes:
            over["ref"] = "feature"
        if "key" in changes:
            over["key"] = r.choice(("x/../y", "07", "123\n"))
        if "hint" in changes:
            over["framework_hint"] = r.choice(("openspec", "speckit"))
        if "default" in changes:
            over["on_default_branch"] = frozenset()
        if "commit" in changes and s.commits:
            commits = dict(s.commits)
            sha = r.choice(sorted(commits))
            c = commits[sha]
            commits[sha] = r.choice((
                guard.Commit(sha, c.parents + ("e" * 40,), c.added),
                guard.Commit(sha, ("e" * 40,), c.added),
                guard.Commit(sha, c.parents, c.added, ("app.py",)),
                guard.Commit(sha, c.parents, c.added + ("src/app.py", "openspec/changes/archive/123/a.md")),
                guard.Commit(sha, c.parents, ("OpenSpec/Changes/123/Tasks.md",)),
                guard.Commit(sha, c.parents, ())))
            over["commits"] = commits
        if "enabled" in changes:
            over["config"] = dict(s.cfg, enabled=False)
        if "now" in changes:
            over["now"] = s.t + r.choice((0, 90000, 10**6))
        if "reporter" in changes:
            over["reporter"] = r.choice(ACTORS)
        if "groups" in changes:
            over["group_members"] = {"codeowners": frozenset({stories.STRANGER}),
                                     "group:org/devs": frozenset({stories.PLAN2})}
        return s.snap(**over)

    def cases(self, n: int):
        for _ in range(n):
            s = self.story()
            snap = self.snapshot(s)
            yield {"op": "decide", "snapshot": encode(snap)}
            d = guard.decide(s.snap())
            if d.guard_file is not None:
                doc = dict(d.guard_file)
                if self.r.random() < 0.5:
                    doc[self.r.choice(sorted(doc))] = self.r.choice((None, "x", "intent"))
                    doc["phase"] = doc["phase"] or "intent"
                    doc["ref"] = doc["ref"] or "main"
                    doc["run"] = doc["run"] or "r2"
                    doc["runkey"] = doc["runkey"] or "0" * 16
                yield {"op": "reverify", "snapshot": encode(snap), "doc": doc}


def small_cases() -> list[dict]:
    names = ("GITHUB_SHA", "CI", "PATH", "FACTORY_KEY", "FACTORY_GIT_TOKEN", "FACTORY_MODEL_TOKEN", "FACTORY_EXITS",
             "FACTORY_RUN", "GH_TOKEN", "API_KEY_2", "JAVA_HOME_21_X64", "GOROOT_1_22_X64", "JAVA_HOME_21_ARM", "SURPRISE", "",
             "FACTORY_TRACKER_TOKEN", "x_TOKEN", "TOKEN\n", "Ünknown")
    out = [{"op": "job_env", "job": job, "env": {n: "1" for n in names}}
           for job in ("guard", "fetch", "agent", "check", "test", "publish", "failure", "nope")]
    out += [{"op": "codeowners", "text": text} for text in (
        "* @Alice @org/team a@b.example\n# @bob\n/src @carol-1 # @dave", "@first @second\r\n*\t@x\x0b*\u2028* @y\u00a0@z",
        "* @" + "a" * 40, "* @-a @a_b @", "")]
    fields = [["key", "7"], ["phase", "intent"], ["run", "1-1"], ["runkey", "0" * 16]]
    for kind, extra in (("start", [["attempt", "1"], ["expires", "9"]]), ("stop", [["reason", "label_mix"]]),
                        ("gate1", [["actor", "1001"], ["tickethash", "a" * 64]]), ("assess", [["verdict", "ready"]]),
                        ("assess", [["verdict", "not_ready"]])):
        out += [{"op": "comment_body", "kind": kind, "fields": fields + extra, "extra": e}
                for e in ("", "  \n ", " More text.\n\nAnd more. ")]
    out += [{"op": "change_name", "key": k} for k in ("7", "ABC-12", "a b/c", "İ-1")]
    out += [{"op": "codeowners", "text": "* @İvan @IVAN"}]
    return out


@unittest.skipUnless(os.environ.get("FACTORY_PROBE"), "needs FACTORY_PROBE (the Go probe)")
class GuardParityTest(unittest.TestCase):
    def same(self, requests: list[dict]) -> list[dict]:
        theirs = probe(requests, PY_PROBE)
        ours = probe(requests)
        differences = [(q, p, g) for q, p, g in zip(requests, theirs, ours, strict=True)
                       if comparable(q, p) != comparable(q, g)]
        shown = "\n".join(f"{json.dumps(q)[:3000]}\n  python: {json.dumps(p)[:900]}\n  go:     {json.dumps(g)[:900]}"
                          for q, p, g in differences[:3])
        self.assertEqual(len(differences), 0, f"{len(differences)} of {len(requests)} differ:\n{shown}")
        return theirs

    def test_recorded_unit_test_cases(self):
        requests = recorded()
        counts = {op: sum(q["op"] == op for q in requests) for op in ("decide", "reverify", "fetch_build")}
        self.assertGreater(counts["decide"], 80, counts)
        self.assertGreater(counts["reverify"], 3, counts)
        self.assertGreater(counts["fetch_build"], 8, counts)
        self.same(requests)

    def test_random_histories(self):
        requests = list(Random(int(os.environ.get("FACTORY_PARITY_SEED", "38"))).cases(2500))
        answers = self.same(requests)
        reasons = {a["ok"]["reason"].split(":")[0] for q, a in zip(requests, answers) if q["op"] == "decide"
                   and "ok" in a}
        outcomes = {a["ok"]["outcome"] for q, a in zip(requests, answers) if q["op"] == "decide" and "ok" in a}
        if "FACTORY_PARITY_SEED" not in os.environ:  # coverage is checked for the fixed seed only
            self.assertEqual(outcomes, {"run", "move", "ignore", "refuse"})
            self.assertGreater(len(reasons), 25, sorted(reasons))

    def test_small_functions(self):
        self.same(small_cases())
