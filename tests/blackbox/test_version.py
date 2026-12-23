"""Port ticket #36. The one module that also runs against the Go program today."""

from .harness import BlackBoxTest


class VersionTest(BlackBoxTest):
    def test_version(self):
        result = self.factory("--version")
        self.assertExit(result, 0)
        # Literal on purpose: both programs must report the same version.
        self.assertEqual(result.out, "factory 0.1.0.dev0\n")
