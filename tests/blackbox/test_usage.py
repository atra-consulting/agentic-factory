"""Port ticket #36: usage errors and unbuilt commands exit 1 (11.4)."""

from .harness import BlackBoxTest, slice_config


class UsageTest(BlackBoxTest):
    def test_usage_errors_exit_1_not_2(self):
        for args in ((), ("no-such-command",), ("config",), ("publish", "--local", "--failure")):
            with self.subTest(args=args):
                result = self.factory(*args)
                self.assertExit(result, 1)
                self.assertIn("usage:", result.err)

    def test_not_built_command_exits_1(self):
        self.project(slice_config())
        result = self.factory("--repo", str(self.repo), "publish", "--local")
        self.assertExit(result, 1)
        self.assertIn("not built yet", result.err)

    def test_option_forms(self):
        self.project(slice_config())
        for args in ((f"--repo={self.repo}", "config", "validate"), ("--re", str(self.repo), "config", "validate"),
                     ("--repo", str(self.repo), "config", "show", "--eff", "--js")):
            with self.subTest(args=args):
                self.assertExit(self.factory(*args), 0)

    def test_help_exits_0(self):
        for args in (("--help",), ("config", "show", "-h")):
            with self.subTest(args=args):
                result = self.factory(*args)
                self.assertExit(result, 0)
                self.assertIn("usage:", result.out)

    def test_not_built_needs_init(self):
        self.project()
        result = self.factory("--repo", str(self.repo), "publish", "--local")
        self.assertExit(result, 7)
        self.assertEqual(len(result.err.splitlines()), 1)
        self.assertIn(".factory/config.json is missing", result.err)
