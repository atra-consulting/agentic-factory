import unittest

from factory import config, regexsubset, shipped


class SubsetTest(unittest.TestCase):
    def test_shipped_patterns_pass(self):
        block = shipped.SHIPPED_FRAMEWORK_BLOCKS["openspec"]
        for p in [*shipped.SHIPPED_PROTECTED_PATHS, *block["doc_paths"], *block["spec_files"],
                  *block["plan_files"], block["spec_change_re"]]:
            with self.subTest(pattern=p):
                self.assertEqual(regexsubset.problem(p), "")

    def test_accepted(self):
        for p in (r"^[0-9]+$", r"^AH-[0-9]{1,6}$", r"(?:a|b)+?", r"[^]a-z-]", r"\.\x41\ \n", "(a{10}){100}",
                  "a$|b", "(a$)", "(a$|b)", "((a$))|b", "(a$|(b|c)[)]\\))|d", "[ıx]", "[İ-]", "[a-z-İ]", "[a-c-ı]",
                  r"[\x41-\x5a]", "[Ā-į]", "[Ĳ-ſ]"):
            with self.subTest(pattern=p):
                self.assertEqual(regexsubset.problem(p), "")

    def test_rejected(self):
        for p in (r"\d", r"\w+", r"\bx", r"(a)\1", "(?i)a", "(?=a)", "(?P<x>a)", "a{,3}", "a{01}", "a{", "a**",
                  "^*", "x{2}+", "(a{100}){100}", "a{1001}", "[[:alpha:]]", "[a&&b]", "[a--b]", "\\",
                  r"^openspec/changes/(?!archive/)a|b", r"x(?!archive/)",
                  "$^", "a$b", "(a$)c",
                  # Issue #64 (ADR-0043).
                  "(a$|b)\\n", "a(?:$|/)\\n", "(a$|b)c", "(a$|b)+", "(a$)?", "((a$)|b)c", "(a$|(b|c))d",
                  "[ı-ʒ]", "^[İ-ʒ]$", "^[Ā-ſ]$", "[^Ā-ſ]", r"[\x41-ʒ]", r"[]-ʒ]", "^[ı-z]$", "[İ-z]",
                  "^openspec/changes/(?!archive/)?"):
            with self.subTest(pattern=p):
                self.assertNotEqual(regexsubset.problem(p), "")

    def test_config_refuses_them(self):
        compiled, error = config._safe_compile(r"\d+")
        self.assertIsNone(compiled)
        self.assertIn("Go and Python", error)


if __name__ == "__main__":
    unittest.main()
