"""Port ticket #36: markers (8.8), run files (8.9) and path rules (8.6).

The cases in `cases/` hold literal expected answers from the Python core.
They run through the test-only probe, see `harness.probe_program`.
"""

import json
import unittest
from pathlib import Path

from .harness import probe

CASES = Path(__file__).with_name("cases")


class FormatsTest(unittest.TestCase):
    def check(self, name):
        cases = json.loads((CASES / f"{name}.json").read_text(encoding="utf-8"))
        answers = probe([c["request"] for c in cases])
        for case, got in zip(cases, answers, strict=True):
            with self.subTest(case=case["name"]):
                self.assertEqual(got, case["expect"])

    def test_markers(self):
        self.check("markers")

    def test_run_files(self):
        self.check("runfiles")

    def test_paths_and_dod(self):
        self.check("paths")
