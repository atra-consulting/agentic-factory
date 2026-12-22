import gzip
import hashlib
import io
import tarfile
import tempfile
import unittest
from pathlib import Path

from factory.adapters import types as t
from factory.adapters.github_host import GitHubHost
from factory.adapters._parse import ShapeError
from factory.http import HttpError, NotFound

from .github_fake import BASE, REPO, TOKEN, FakeResponse, FakeTransport, client, error, ok

SHA = "aa218f56b14c9653891f9e74264a383fa43fefbd"
CODELOAD = f"https://codeload.github.com/{REPO}/legacy.tar.gz/{SHA}?token=AAAATEMPTOKEN"


def host(transport: FakeTransport, **kw) -> GitHubHost:
    c, _, _ = client(transport)
    return GitHubHost(c, REPO, **kw)


def tar_gz() -> tuple[bytes, bytes]:
    buf = io.BytesIO()
    with tarfile.open(fileobj=buf, mode="w", format=tarfile.PAX_FORMAT) as tf:
        data = b"hello\n"
        info = tarfile.TarInfo(f"example-org-example-repo-{SHA[:7]}/README.md")
        info.size = len(data)
        tf.addfile(info, io.BytesIO(data))
    raw = buf.getvalue()
    return raw, gzip.compress(raw)


class BranchTest(unittest.TestCase):
    def test_branch_head(self):
        f = FakeTransport().add("GET", f"{BASE}/git/ref/heads/factory/7", ok("ref-branch.json"))
        self.assertEqual(host(f).branch_head("factory/7"), t.BranchHead("factory/7", SHA))

    def test_missing_branch_is_none(self):
        f = FakeTransport().add("GET", f"{BASE}/git/ref/heads/factory/8", error(404))
        self.assertIsNone(host(f).branch_head("factory/8"))

    def test_ref_for_other_branch_refused(self):
        f = FakeTransport().add("GET", f"{BASE}/git/ref/heads/factory/8", ok("ref-branch.json"))
        with self.assertRaises(ShapeError):
            host(f).branch_head("factory/8")

    def test_forbidden_raises(self):
        f = FakeTransport().add("GET", f"{BASE}/git/ref/heads/main", error(403, "error-forbidden.json"))
        with self.assertRaises(HttpError):
            host(f).branch_head("main")

    def test_bad_branch_names(self):
        for bad in ("", "../main", "a..b", "-x", "a/.b", "x.lock", "a b", "a//b", "/a"):
            with self.subTest(bad=bad), self.assertRaises(ValueError):
                host(FakeTransport()).branch_head(bad)

    def test_default_branch_head(self):
        f = (FakeTransport().add("GET", BASE, ok("repo.json"))
             .add("GET", f"{BASE}/git/ref/heads/main", ok("ref-main.json")))
        head = host(f).default_branch_head()
        self.assertEqual(head, t.BranchHead("main", "6dcb09b5b57875f334f61aebed695e2e4193db5e"))

    def test_default_branch_without_head(self):
        f = (FakeTransport().add("GET", BASE, ok("repo.json"))
             .add("GET", f"{BASE}/git/ref/heads/main", error(404)))
        with self.assertRaises(NotFound):
            host(f).default_branch_head()


class TarballTest(unittest.TestCase):
    def setUp(self):
        self.dir = tempfile.TemporaryDirectory()
        self.dest = Path(self.dir.name) / "base.tar"

    def tearDown(self):
        self.dir.cleanup()

    def test_download_via_codeload(self):
        raw, gz = tar_gz()
        f = (FakeTransport().add("GET", f"{BASE}/tarball/{SHA}", FakeResponse(302, b"", {"Location": CODELOAD}))
             .add("GET", CODELOAD, FakeResponse(200, gz, {"Content-Type": "application/x-gzip"})))
        result = host(f).download_tarball(SHA, self.dest)
        self.assertEqual(self.dest.read_bytes(), raw)
        self.assertEqual(result.sha256, hashlib.sha256(raw).hexdigest())
        self.assertEqual((result.received_bytes, result.tar_bytes, result.sha), (len(gz), len(raw), SHA))
        self.assertIsNone(f.requests[1].header("Authorization"))
        with tarfile.open(self.dest) as tf:
            self.assertEqual(len(tf.getnames()), 1)

    def test_redirect_to_other_host_refused(self):
        evil = "https://codeload.evil.example/x.tar.gz?token=AAAATEMPTOKEN"
        f = FakeTransport().add("GET", f"{BASE}/tarball/{SHA}", FakeResponse(302, b"", {"Location": evil}))
        with self.assertRaises(HttpError) as ctx:
            host(f).download_tarball(SHA, self.dest)
        self.assertIn("refused host codeload.evil.example", str(ctx.exception))
        self.assertNotIn("AAAATEMPTOKEN", str(ctx.exception))
        self.assertNotIn(TOKEN, str(ctx.exception))
        self.assertEqual(len(f.requests), 1)
        self.assertFalse(self.dest.exists())

    def test_redirect_to_http_refused(self):
        f = FakeTransport().add("GET", f"{BASE}/tarball/{SHA}",
                                FakeResponse(302, b"", {"Location": CODELOAD.replace("https:", "http:")}))
        with self.assertRaises(HttpError):
            host(f).download_tarball(SHA, self.dest)

    def test_size_cap(self):
        _, gz = tar_gz()
        f = (FakeTransport().add("GET", f"{BASE}/tarball/{SHA}", FakeResponse(302, b"", {"Location": CODELOAD}))
             .add("GET", CODELOAD, FakeResponse(200, gz)))
        with self.assertRaises(HttpError):
            host(f).download_tarball(SHA, self.dest, max_bytes=1000)
        self.assertFalse(self.dest.exists())

    def test_not_a_tar(self):
        f = FakeTransport().add("GET", f"{BASE}/tarball/{SHA}", FakeResponse(200, gzip.compress(b"x" * 1024)))
        with self.assertRaises(ShapeError):
            host(f).download_tarball(SHA, self.dest)
        self.assertFalse(self.dest.exists())

    def test_needs_full_sha(self):
        for bad in ("main", SHA[:7], SHA.upper(), "../" + SHA):
            with self.subTest(bad=bad), self.assertRaises(ValueError):
                host(FakeTransport()).download_tarball(bad, self.dest)


class PullTest(unittest.TestCase):
    def test_get_pull(self):
        f = FakeTransport().add("GET", f"{BASE}/pulls/12", ok("pull.json"))
        pr = host(f).get_pull(12)
        self.assertEqual((pr.number, pr.state, pr.merged, pr.draft), (12, t.PullState.OPEN, False, False))
        self.assertEqual((pr.head_ref, pr.head_repo, pr.base_ref), ("factory/7", REPO, "main"))
        self.assertEqual(pr.author.id, "149000001")

    def test_merged_pull(self):
        f = FakeTransport().add("GET", f"{BASE}/pulls/12", ok("pull-merged.json"))
        pr = host(f).get_pull(12)
        self.assertTrue(pr.merged)
        self.assertEqual(pr.merge_commit_sha, "c5bd3914e2e596debea16f433f57875b5b90bcd7")

    def test_merged_flag_disagreeing_refused(self):
        raw = ok("pull-merged.json").body.replace(b'"merged": true', b'"merged": false')
        f = FakeTransport().add("GET", f"{BASE}/pulls/12", FakeResponse(200, raw))
        with self.assertRaises(ShapeError):
            host(f).get_pull(12)

    def test_pulls_for_head_drops_forks(self):
        url = f"{BASE}/pulls?per_page=100&head=example-org%3Afactory%2F7&state=all&sort=created&direction=asc"
        f = FakeTransport().add("GET", url, ok("pulls-for-head.json"))
        pulls = host(f).list_pulls_for_head("factory/7")
        self.assertEqual([p.number for p in pulls], [10, 12])
        self.assertEqual(pulls[0].state, t.PullState.CLOSED)
        self.assertFalse(pulls[0].merged)

    def test_reviews(self):
        f = FakeTransport().add("GET", f"{BASE}/pulls/12/reviews?per_page=100", ok("reviews.json"))
        reviews = host(f).list_reviews(12)
        self.assertEqual([r.state for r in reviews], [t.ReviewState.CHANGES_REQUESTED, t.ReviewState.APPROVED,
                                                      t.ReviewState.COMMENTED, t.ReviewState.DISMISSED])
        self.assertEqual(reviews[1].author.id, "1001")
        self.assertEqual(reviews[1].commit_id, "bb218f56b14c9653891f9e74264a383fa43fefbd")
        self.assertIs(reviews[2].author.kind, t.ActorKind.GHOST)

    def test_create_pull(self):
        f = FakeTransport().add("POST", f"{BASE}/pulls", ok("pull-created.json", 201))
        pr = host(f).create_pull("Export a report", "Body", "factory/8", "main")
        self.assertEqual(pr.number, 13)
        self.assertEqual(f.bodies(), [{"title": "Export a report", "body": "Body", "head": "factory/8",
                                       "base": "main", "draft": False, "maintainer_can_modify": False}])

    def test_create_pull_not_retried(self):
        f = FakeTransport().add("POST", f"{BASE}/pulls", error(502, "error-server.json"))
        with self.assertRaises(HttpError):
            host(f).create_pull("T", "B", "factory/8", "main")
        self.assertEqual(len(f.requests), 1)

    def test_create_pull_same_branch_refused(self):
        with self.assertRaises(ValueError):
            host(FakeTransport()).create_pull("T", "B", "main", "main")


class StatusTest(unittest.TestCase):
    SHA = "bb218f56b14c9653891f9e74264a383fa43fefbd"

    def test_set_status_uses_configured_context(self):
        f = FakeTransport().add("POST", f"{BASE}/statuses/{self.SHA}", ok("status-created.json", 201))
        st = host(f, status_context="factory/check").set_status(
            self.SHA, t.CommitState.SUCCESS, "factory checks passed; tests self-reported",
            "https://github.com/example-org/example-repo/actions/runs/1")
        self.assertEqual((st.state, st.context), (t.CommitState.SUCCESS, "factory/check"))
        self.assertEqual(f.bodies()[0]["context"], "factory/check")
        self.assertEqual(st.creator.id, "149000001")

    def test_other_context(self):
        f = FakeTransport().add("POST", f"{BASE}/statuses/{self.SHA}", ok("status-created.json", 201))
        host(f, status_context="acme/factory").set_status(self.SHA, "pending", "running")
        self.assertEqual(f.bodies()[0], {"state": "pending", "description": "running", "context": "acme/factory"})

    def test_bad_inputs(self):
        h = host(FakeTransport())
        with self.assertRaises(ValueError):
            h.set_status(self.SHA, "great", "x")
        with self.assertRaises(ValueError):
            h.set_status(self.SHA, "success", "x" * 141)
        with self.assertRaises(ValueError):
            h.set_status(self.SHA, "success", "x", "http://example.org")
        with self.assertRaises(ValueError):
            h.set_status("main", "success", "x")
        with self.assertRaises(ValueError):
            GitHubHost(client(FakeTransport())[0], REPO, status_context=" ")


class PusherTest(unittest.TestCase):
    def test_pusher_is_open(self):
        with self.assertRaises(NotImplementedError) as ctx:
            host(FakeTransport()).commit_pusher("factory/7", SHA)
        self.assertIn("OQ 63", str(ctx.exception))


if __name__ == "__main__":
    unittest.main()
