"""Port ticket #36: the config schema (8.6, 13.9) through `config validate`.

`cases/config.json`: each case changes the slice config (`set`, `delete`) or
gives the file text (`raw`), and holds the expected exit code and output.
`paths_only` cases quote a library error, so only the key paths must match.
"""

import json
from pathlib import Path

from .harness import BlackBoxTest, slice_config

CASES = json.loads((Path(__file__).with_name("cases") / "config.json").read_text(encoding="utf-8"))


def build(case: dict) -> str:
    if "raw" in case:
        return case["raw"]
    cfg = slice_config()
    for path, value in case.get("set", []):
        node = cfg
        for part in path[:-1]:
            node = node.setdefault(part, {})
        node[path[-1]] = value
    for path in case.get("delete", []):
        node = cfg
        for part in path[:-1]:
            node = node[part]
        del node[path[-1]]
    return json.dumps(cfg)


def paths(out: str) -> list[str]:
    return [line.split(":", 1)[0] for line in out.splitlines()]


class ConfigRulesTest(BlackBoxTest):
    def validate(self, *args):
        return self.factory("--repo", str(self.repo), "config", "validate", *args)

    def test_cases(self):
        for case in CASES:
            with self.subTest(case=case["name"]):
                self.project(raw=build(case))
                result = self.validate()
                self.assertExit(result, case["code"])
                if case.get("paths_only"):
                    self.assertEqual(paths(result.out), paths(case["out"]))
                else:
                    self.assertEqual(result.out, case["out"])

    def test_json_escapes_non_ascii(self):
        cfg = slice_config()
        cfg["größe"] = 1
        self.project(cfg)
        result = self.validate("--json")
        self.assertExit(result, 4)
        self.assertIn('"path": "gr\\u00f6\\u00dfe"', result.out)

    def test_definition_of_done_files(self):
        self.project(slice_config())
        dod = self.repo / ".factory" / "dod"
        (dod / "intent.md").unlink()
        (dod / "spec.md").write_text("hello\n", encoding="utf-8")
        (dod / "plan.md").write_bytes(b"\xff")
        (dod / "build.md").unlink()
        (dod / "build.md").symlink_to(dod / "pr.md")
        result = self.validate()
        self.assertExit(result, 4)
        self.assertEqual(paths(result.out)[:4], [".factory/dod/build.md", ".factory/dod/intent.md",
                                                  ".factory/dod/plan.md", ".factory/dod/spec.md"])
        self.assertIn(".factory/dod/spec.md: line 1: must start with", result.out)
