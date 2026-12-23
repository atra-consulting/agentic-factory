"""Port ticket #41: the init gate (exit 7) and a refused `init` (exit 2)."""

from .harness import BlackBoxTest, slice_config


class InitTest(BlackBoxTest):
    def test_cloud_command_before_init(self):
        self.project(slice_config(), assessment=False)
        fake = self.github()
        result = self.factory("--repo", str(self.repo), "guard")
        self.assertExit(result, 7)
        self.assertEqual(len(result.err.strip().splitlines()), 1)  # 11.4: one log line
        self.assertIn("assessment.md", result.err)
        self.assertEqual(fake.seen, [])  # nothing posted or moved

    def test_apply_with_a_bad_hash_is_refused(self):
        self.project(slice_config())
        self.assertExit(self.factory("--repo", str(self.repo), "init", "--apply", "nothex"), 2)
