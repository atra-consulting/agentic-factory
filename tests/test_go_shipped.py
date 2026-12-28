import importlib.util
import tempfile
import unittest
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]


def export_script():
    spec = importlib.util.spec_from_file_location("export_shipped", ROOT / "scripts" / "export_shipped.py")
    export = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(export)
    return export


class GoShippedTest(unittest.TestCase):
    def test_the_script_follows_no_link(self):
        export = export_script()
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp).resolve()
            victim, out = root / "victim", root / "shipped"
            victim.mkdir()
            (out / "files").mkdir(parents=True)
            (out / "shipped.json").write_text("{}")
            export.refuse_links([out / "shipped.json", out / "files"])
            (out / "files" / "dod").symlink_to(victim)  # a link below a folder
            (out / "dangling.json").symlink_to(root / "nowhere")  # a linked file
            (root / "linked").symlink_to(out)  # a linked parent
            for path in (out / "files", out / "files" / "dod", out / "dangling.json", root / "linked" / "shipped.json"):
                with self.subTest(path=path.name), self.assertRaises(SystemExit):
                    export.refuse_links([path])

    def test_go_copy_is_current(self):
        export = export_script()
        self.assertEqual(export.OUT.read_text(encoding="utf-8"), export.render(),
                         "run: python3 -I scripts/export_shipped.py")
        self.assertEqual(export.current(), export.copies(), "run: python3 -I scripts/export_shipped.py")
