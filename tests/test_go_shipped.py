import importlib.util
import unittest
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]


class GoShippedTest(unittest.TestCase):
    def test_go_copy_is_current(self):
        spec = importlib.util.spec_from_file_location("export_shipped", ROOT / "scripts" / "export_shipped.py")
        export = importlib.util.module_from_spec(spec)
        spec.loader.exec_module(export)
        self.assertEqual(export.OUT.read_text(encoding="utf-8"), export.render(),
                         "run: python3 -I scripts/export_shipped.py")
        self.assertEqual(export.current(), export.copies(), "run: python3 -I scripts/export_shipped.py")
