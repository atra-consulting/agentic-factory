"""Port ticket #36: Python and Go side by side on generated input.

Needs `FACTORY_PROBE=<go probe>`; skips without it. The seed is fixed, so a
failure repeats. `FACTORY_PARITY_ROUNDS` runs more rounds, `FACTORY_PARITY_SEED` other input.
"""

import json
import os
import random
import sys
import unittest
from pathlib import Path

from .harness import FIXTURES, probe

PY_PROBE = [sys.executable, "-I", str(Path(__file__).with_name("probe.py"))]
ROUNDS = int(os.environ.get("FACTORY_PARITY_ROUNDS", "400"))

WORDS = [
    "", " ", "a", "x y", "0", "1", "-", "null", "true", "é", "ß", "SS", "İ", "ı", "K", "ſ", "ﬁ", "😀", "\x1c",
    "\u00a0", "\u2028", "\n", "a\n", "\t", "'", '"', "\\", "#", "{change}", "{ticket_block}", "{x}", "{{", "}",
    "{change!r}", "{change:>{x}}", "owner/repo", "https://h.example/p", "1.2.3", "2.0.0", "users:1,2", "users:1,1",
    "group:a/b", "codeowners", "write", "gate1_actors", "openspec", "speckit", "bmad", "youtrack", "github-issues",
    "jira-cloud", "read", "edit", "shell(openspec validate {change})", "shell(prefix:openspec status)",
    "shell(npm test)", "shell(specify 'a b')", "shell(openspec a\\ )", "make test", "openspec x", "^src/", "(", "[",
    r"\d", "a{2,}", "OPENSPEC_X", "OPENSPEC_TELEMETRY", "COPILOT_ALLOW_ALL", "HOME", "DO_NOT_TRACK", "A_TOKEN",
    ".factory/dod/x.md", "../x", "a/b", "2026-01-01", "--x", "-a b", "Intent", "1-5", "41898282",
]
REGEX_ATOMS = [
    "a", "b", "i", "k", "s", "ß", "İ", ".", "^", "$", "|", "(", "(?:", ")", "[", "]", "[^", "-", "*", "+", "?",
    "{", "}", "{2}", "{1,3}", "{,2}", "{2,1}", "{900}", ",", "\\", r"\.", r"\n", r"\x41", r"\d", r"\ ", r"\-",
    r"\]", "&&", "--", "/", " ", "\n", "0", "9", "z", ":", "=", "!", "<", "(?i)", "(?!archive/)",
    "^openspec/changes/", "openspec/changes/", "archive/",
]
SUBJECTS = [
    "", "a", "ab", "aab", "abb", "A", "İ", "ı", "I", "i", "K", "ſ", "ss", "ẞ", "ß", "a\n", "a\n\n", "\n", "b a",
    "openspec/changes/x/y", "openspec/changes/archive/y", "OpenSpec/Changes/Archive/", "-", "0", "aaaa", "]",
    "[", "a-b", "a.b", "ａｂ", "&", "{2}", "a}", "z:", " ", ".",
]
TOKENS = ["a", "b", " ", "\t", "'", '"', "\\", "#", "{", "}", "!", ":", "[", "]", "r", "é", "\n", "\u00a0"]


def config_paths(value, prefix=()):
    yield prefix
    items = value.items() if isinstance(value, dict) else enumerate(value) if isinstance(value, list) else ()
    for key, child in items:
        yield from config_paths(child, (*prefix, key))


class Gen:
    def __init__(self, seed: int):
        self.rnd = random.Random(seed)
        self.base = json.loads((FIXTURES / "github-slice.json").read_text(encoding="utf-8"))
        cases = Path(__file__).with_name("cases")
        self.keys = sorted({k for p in config_paths(self.base) for k in p if isinstance(k, str)})
        for case in json.loads((cases / "config.json").read_text(encoding="utf-8")):
            self.keys += [k for path, _ in case.get("set", []) for k in path]
        self.keys = sorted(set(self.keys))
        self.values = []
        for case in json.loads((cases / "config.json").read_text(encoding="utf-8")):
            self.values += [v for _, v in case.get("set", [])]

    def pick(self, items):
        return self.rnd.choice(items)

    def value(self, depth=0):
        r = self.rnd.random()
        if r < 0.40:
            return self.pick(WORDS)
        if r < 0.55:
            return json.loads(json.dumps(self.pick(self.values)))
        if r < 0.65:
            return self.pick([None, True, False, 0, 1, -1, 2, 1.0, 10**30])
        if r < 0.80 or depth > 2:
            return [self.value(depth + 1) for _ in range(self.rnd.randrange(3))]
        return {self.pick(self.keys): self.value(depth + 1) for _ in range(self.rnd.randrange(3))}

    def config(self) -> str:
        cfg = json.loads(json.dumps(self.base))
        for _ in range(self.pick([1, 1, 2, 3, 6])):
            path = self.pick([p for p in config_paths(cfg) if p])
            node = cfg
            for part in path[:-1]:
                node = node[part]
            action = self.rnd.random()
            if action < 0.55:
                node[path[-1]] = self.value()
            elif action < 0.65:
                del node[path[-1]]
            elif isinstance(node, dict):
                node[self.pick(self.keys)] = self.value()
            else:
                node.append(self.value())
        return json.dumps(cfg)

    def text(self, atoms, most=8) -> str:
        return "".join(self.pick(atoms) for _ in range(self.rnd.randrange(most)))

    def marker(self) -> str:
        fields = ["kind=stop", "key=1", "phase=spec", "run=2", "runkey=0123456789abcdef", "reason=crash"]
        if self.rnd.random() < 0.5:
            fields = ["kind=local-qa", "key=1", "phase=intent", "asked_run=5", "answers=a,b", "confirms=-",
                      "localonly=-"]
        for _ in range(self.pick([1, 1, 2, 3])):
            at = self.rnd.randrange(len(fields))
            action = self.rnd.random()
            if action < 0.2:
                del fields[at]
            elif action < 0.4:
                fields.insert(at, self.pick(fields))
            else:
                name = fields[at].split("=")[0]
                fields[at] = name + "=" + self.text(["a", "1", "%20", "%2C", "%c3%a9", "%C3%A9", "%FF", "%",
                                                     ",", "-", "~", ".", "=", "/", "é", "%ED%A0%80"], 5)
            if not fields:
                fields = ["kind=stop"]
        line = "FACTORY v1 " + " ".join(fields)
        if self.rnd.random() < 0.3:
            line = self.pick(["", " ", "\n", "x\n", "\u00a0"]) + line + self.pick(["", " ", "\n", "\r\nx", "\n\x1c"])
        return line

    def run_file(self) -> dict:
        cases = json.loads((Path(__file__).with_name("cases") / "runfiles.json").read_text(encoding="utf-8"))
        request = dict(self.pick(cases)["request"])
        doc = json.loads(json.dumps(request["doc"]))
        for _ in range(self.pick([1, 2, 3])):
            where = [p for p in config_paths(doc) if p]
            if not where:
                break
            path = self.pick(where)
            node = doc
            for part in path[:-1]:
                node = node[part]
            if self.rnd.random() < 0.8:
                node[path[-1]] = self.value()
            else:
                del node[path[-1]]
        request["doc"] = doc
        return request

    def dod(self) -> dict:
        starts = ["- [auto] ", "- [auto] file-exists ", "- [auto] max-chars ", "- [auto] has-heading ",
                  "- [auto] one-sentence", "- [review] ", "#", "", "- ", "## "]
        lines = [self.pick(starts) + self.text(TOKENS + ["1", "0", "Goal", ".", "?", " "], 6) for _ in range(3)]
        text = self.text(["Goal", ".", "!", " ", "  ", "\n", "\n\n", "# ", "## Goal", "a", "\u00a0", "\x1c"], 8)
        return {"op": "dod_auto", "dod": self.pick(["\n", "\r\n", "\u2028"]).join(lines), "text": text,
                "files": ["a", "Goal"]}

    def broken_json(self) -> str:
        atoms = ["{", "}", "[", "]", ",", ":", " ", "\n", '"', '"a"', "\\", "\\u", "d800", "12", "-", ".", "e", "+",
                 "true", "nul", "NaN", "é", "😀", "\t"]
        text = json.dumps({"a": [1, "é\n", 1.5, {"b": None}], "c": "x"}, indent=self.pick([None, 2]),
                          ensure_ascii=self.pick([True, False]))
        for _ in range(self.pick([1, 1, 2, 4])):
            at = self.rnd.randrange(len(text) + 1)
            text = text[:at] + self.pick([self.pick(atoms), ""]) + text[at + self.pick([0, 0, 1, 3]):]
        return text if self.rnd.random() < 0.8 else self.text(atoms, 10)

    def requests(self):
        # The rows of issue #64.
        for pattern, subject in ((r"(a$|b)\n", "a\n"), (r"a(?:$|/)\n", "a\n"), ("[ı-ʒ]", "z"), ("^[İ-ʒ]$", "x"),
                                 ("^[Ā-ſ]$", "ı"), ("^[ı-z]$", "j"), ("(a$|b)", "a\n"), ("[ıx]", "I")):
            yield {"op": "path_match", "patterns": [pattern], "paths": [subject]}
        for _ in range(ROUNDS):
            yield {"op": "config", "text": self.config()}
        for _ in range(ROUNDS * 4):
            yield {"op": "path_match", "patterns": [self.text(REGEX_ATOMS)], "paths": SUBJECTS}
            yield {"op": "marker_extract", "comment": self.marker()}
            yield {"op": "shlex", "text": self.text(TOKENS, 12)}
            yield {"op": "format_fields", "text": self.text(TOKENS, 12)}
            yield self.run_file()
            broken = self.broken_json()
            if sys.version_info >= (3, 13):  # 3.12 words a trailing comma differently
                yield {"op": "json", "text": broken}
            yield self.dod()
            yield {"op": "ticket_hash", "summary": self.text(WORDS), "description": self.text(WORDS)}


def comparable(request: dict, answer: dict):
    """Cut the parts that quote a library's own error text."""
    text = json.dumps(answer, ensure_ascii=False, sort_keys=True)
    if "regex does not compile:" not in text:
        return answer
    if request["op"] == "path_match":
        return "does not compile"
    ok = answer["ok"]
    ok["problems"] = [p.split("regex does not compile:")[0] for p in ok["problems"]]
    return answer


@unittest.skipUnless(os.environ.get("FACTORY_PROBE"), "needs FACTORY_PROBE (the Go probe)")
class ParityTest(unittest.TestCase):
    def test_python_and_go_answer_alike(self):
        requests = list(Gen(int(os.environ.get("FACTORY_PARITY_SEED", "36"))).requests())
        theirs = probe(requests, PY_PROBE)
        ours = probe(requests)
        differences = [(q, p, g) for q, p, g in zip(requests, theirs, ours, strict=True)
                       if comparable(q, p) != comparable(q, g)]
        shown = "\n".join(f"{json.dumps(q)[:600]}\n  python: {json.dumps(p)[:600]}\n  go:     {json.dumps(g)[:600]}"
                          for q, p, g in differences[:8])
        self.assertEqual(len(differences), 0, f"{len(differences)} of {len(requests)} differ:\n{shown}")
