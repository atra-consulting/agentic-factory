"""The fake itself, on a code host route that no outside test uses yet."""

import json
import urllib.request

from .harness import BlackBoxTest


class FakeGitHubTest(BlackBoxTest):
    def test_serves_a_code_host_route_and_logs_it(self):
        fake = self.github()
        fake.route("GET /repos/example-org/example-repo/git/ref/heads/main", "ref-main.json")
        opener = urllib.request.build_opener(urllib.request.ProxyHandler({}))
        with opener.open(fake.url + "/repos/example-org/example-repo/git/ref/heads/main", timeout=5) as resp:
            self.assertIn("object", json.load(resp))
        self.assertEqual([s.route for s in fake.seen], ["GET /repos/example-org/example-repo/git/ref/heads/main"])
