import unittest


class Probe(unittest.TestCase):
    def test_fails(self):
        self.fail("GH-49 probe: this check must fail")
