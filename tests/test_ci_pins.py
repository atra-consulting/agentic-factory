"""The repo's own CI names every action by commit SHA (GH-54)."""

import re
import unittest

from tests.helpers import ROOT

WORKFLOWS = ROOT / ".github" / "workflows"
TEMPLATE = ROOT / "factory" / "templates" / "github" / "factory.yml"
# The only accepted spelling: a plain `uses:` step with a full SHA and its version.
PINNED = re.compile(r"\s*(?:- )?uses: (?P<action>[A-Za-z0-9_./-]+)@(?P<sha>[0-9a-f]{40}) # v\d+\.\d+\.\d+")
# `uses` as a key in any YAML spelling: block, flow or quoted.
USES_KEY = re.compile(r"(?:^\s*(?:-\s+)?|[{,]\s*)['\"]?uses['\"]?\s*:")


def unpinned(text: str) -> list[str]:
    return [line.strip() for line in text.splitlines() if USES_KEY.search(line) and not PINNED.fullmatch(line)]


def pins(text: str, action: str) -> set[str]:
    return {m["sha"] for m in map(PINNED.fullmatch, text.splitlines()) if m and m["action"] == action}


class CiPinTest(unittest.TestCase):
    def files(self):
        found = sorted([*WORKFLOWS.glob("*.yml"), *WORKFLOWS.glob("*.yaml")])
        self.assertTrue(found)
        return found

    def test_every_action_is_pinned(self):
        for path in self.files():
            with self.subTest(path.name):
                text = path.read_text(encoding="utf-8")
                self.assertEqual(unpinned(text), [])
                self.assertTrue(any(PINNED.fullmatch(line) for line in text.splitlines()))

    def test_checkout_is_the_shipped_one(self):
        shipped = pins(TEMPLATE.read_text(encoding="utf-8"), "actions/checkout")
        self.assertEqual(len(shipped), 1)
        for path in self.files():
            self.assertLessEqual(pins(path.read_text(encoding="utf-8"), "actions/checkout"), shipped, path.name)

    def test_the_rule_rejects(self):
        sha = "0" * 40
        for line in ("      - uses: actions/checkout@v4", f"      - uses: actions/checkout@{sha}",
                     "      - uses: actions/checkout@0000000 # v4.0.0", f"      - 'uses': a/b@{sha} # v1.0.0",
                     "      - {uses: a/b@main}", "      - { name: x, uses: a/b@main }"):
            with self.subTest(line):
                self.assertEqual(unpinned(line), [line.strip()])
        self.assertEqual(unpinned(f"        uses: actions/checkout@{sha} # v7.0.1"), [])


if __name__ == "__main__":
    unittest.main()
