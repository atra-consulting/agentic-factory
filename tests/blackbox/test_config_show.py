"""Port ticket #36: `config show`, the exact output (`expected/`)."""

from pathlib import Path

from .harness import BlackBoxTest, slice_config

EXPECTED = Path(__file__).with_name("expected")
FLAGS = {"show.txt": (), "show.json": ("--json",), "effective.txt": ("--effective",),
         "effective.json": ("--effective", "--json")}


def show_config() -> dict:
    """The slice config plus what tests key order, merging and escapes."""
    cfg = slice_config()
    cfg["identities"] = {"zed": "2", "amy": "1"}
    cfg["caps"] = {"max_turns": 7}
    cfg["protected_paths"] = ["^secret/", r"^\.github/"]
    cfg["forbidden_flags"] = {"claude-code": ["--x"], "other": ["--y"]}
    cfg["forbidden_env"] = {"COPILOT_ALLOW_ALL": "", "OPENSPEC_X": "1"}
    cfg["frameworks"]["openspec"]["env"] = {"DO_NOT_TRACK": "1"}
    cfg["harness"]["model"] = 'modél "x" \u2028 \x7f 😀 <&>'
    cfg["debug"] = {}
    return cfg


class ConfigShowTest(BlackBoxTest):
    def test_output(self):
        self.project(show_config())
        for name, flags in FLAGS.items():
            with self.subTest(flags=flags):
                result = self.factory("--repo", str(self.repo), "config", "show", *flags)
                self.assertExit(result, 0)
                self.assertEqual(result.out, (EXPECTED / name).read_text(encoding="utf-8"))

    def test_broken_json_says_where(self):
        self.project(raw='{\n  "a": 1\n} x')
        result = self.factory("--repo", str(self.repo), "config", "show")
        self.assertExit(result, 4)
        self.assertEqual(result.err, "factory: .factory/config.json: not valid JSON: Extra data at line 3, column 3\n")

    def test_numbers(self):
        self.project(raw='{"a": 1.0, "b": -0, "c": 1e16, "d": 1.5e-7, "e": 123456789012345678901234567890,'
                         ' "f": -0.0, "g": 100.0, "h": [[], {}]}')
        result = self.factory("--repo", str(self.repo), "config", "show")
        self.assertExit(result, 0)
        self.assertEqual(result.out, "a = 1.0\nb = 0\nc = 1e+16\nd = 1.5e-07\ne = 123456789012345678901234567890\n"
                                     "f = -0.0\ng = 100.0\nh = [[], {}]\n")

    def test_effective_needs_an_object(self):
        self.project(raw="[1]")
        result = self.factory("--repo", str(self.repo), "config", "show", "--effective")
        self.assertExit(result, 4)
        self.assertEqual(result.out, "")
