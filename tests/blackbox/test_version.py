"""Port ticket #36. The one module that also runs against the Go program today."""

from .harness import BlackBoxTest


class VersionTest(BlackBoxTest):
    def test_version(self):
        result = self.factory("--version")
        self.assertExit(result, 0)
        self.assertRegex(result.out, r"\Afactory [0-9]+\.[0-9]+\.[0-9]+(\.dev[0-9]+)?\n\Z")
