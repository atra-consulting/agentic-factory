import gzip
import os
import tempfile
import traceback
import time
import unittest
import urllib.request
from pathlib import Path
from unittest import mock

from factory import http
from factory.exits import Exit, FactoryExit
from factory.http import AccessDenied, HttpClient, HttpError, NotFound, Request, parse_link_header

from .github_fake import API, BASE, TOKEN, FakeResponse, FakeTransport, client, error, fixture, ok


def _secret_free(test: unittest.TestCase, exc: BaseException, logs: list[str]) -> None:
    text = "".join(traceback.format_exception(exc)) + str(exc) + repr(exc) + "\n".join(logs)
    test.assertNotIn(TOKEN, text)
    test.assertNotIn("SECRET", text)


class LinkHeaderTimeTest(unittest.TestCase):
    def test_many_open_brackets_take_linear_time(self):
        start = time.monotonic()
        self.assertEqual(http.parse_link_header("<" * 64_000), {})
        self.assertLess(time.monotonic() - start, 2)


class ClientSetupTest(unittest.TestCase):
    def test_refuses_plain_http_base(self):
        with self.assertRaises(HttpError):
            HttpClient("http://api.github.com", TOKEN, FakeTransport())

    def test_refuses_token_with_newline(self):
        with self.assertRaises(HttpError) as ctx:
            HttpClient(API, TOKEN + "\r\nX-Evil: 1", FakeTransport())
        self.assertNotIn(TOKEN, str(ctx.exception))

    def test_refuses_empty_token(self):
        with self.assertRaises(HttpError):
            HttpClient(API, "", FakeTransport())

    def test_repr_hides_token(self):
        c, _, _ = client(FakeTransport())
        self.assertNotIn(TOKEN, repr(c))
        req = Request("GET", API, (("Authorization", f"Bearer {TOKEN}"),))
        self.assertNotIn(TOKEN, repr(req))

    def test_errors_exit_5(self):
        self.assertTrue(issubclass(NotFound, FactoryExit))
        self.assertEqual(NotFound("x").code, Exit.TRANSPORT)
        self.assertEqual(AccessDenied("x").code, Exit.TRANSPORT)


class RequestTest(unittest.TestCase):
    def test_get_sends_headers(self):
        t = FakeTransport().add("GET", f"{BASE}", ok("repo.json"))
        c, logs, _ = client(t)
        data = c.get("/repos/example-org/example-repo")
        self.assertEqual(data["default_branch"], "main")
        req = t.requests[0]
        self.assertEqual(req.header("Authorization"), f"Bearer {TOKEN}")
        self.assertEqual(req.header("X-GitHub-Api-Version"), "2022-11-28")
        self.assertEqual(req.header("Accept"), "application/vnd.github+json")
        self.assertTrue(req.header("User-Agent"))
        self.assertEqual(logs, ["GET api.github.com/repos/example-org/example-repo -> 200 (attempt 1)"])

    def test_absolute_url_on_other_host_refused(self):
        c, _, _ = client(FakeTransport())
        with self.assertRaises(HttpError) as ctx:
            c.request_json("GET", "https://evil.example/repos")
        self.assertIn("refused host", str(ctx.exception))

    def test_absolute_http_url_refused(self):
        c, _, _ = client(FakeTransport())
        with self.assertRaises(HttpError):
            c.request_json("GET", "http://api.github.com/repos")

    def test_path_must_be_absolute(self):
        c, _, _ = client(FakeTransport())
        with self.assertRaises(HttpError):
            c.get("//evil.example/x")

    def test_404_is_not_found(self):
        t = FakeTransport().add("GET", f"{BASE}/pulls/9", error(404))
        c, _, _ = client(t)
        with self.assertRaises(NotFound) as ctx:
            c.get("/repos/example-org/example-repo/pulls/9")
        self.assertEqual(ctx.exception.status, 404)
        self.assertEqual(ctx.exception.code, Exit.TRANSPORT)
        self.assertIn("Not Found", str(ctx.exception))

    def test_403_is_access_denied(self):
        t = FakeTransport().add("GET", f"{BASE}", error(403, "error-forbidden.json"))
        c, _, sleeps = client(t)
        with self.assertRaises(AccessDenied) as ctx:
            c.get("/repos/example-org/example-repo")
        self.assertEqual(ctx.exception.status, 403)
        self.assertEqual(sleeps, [])

    def test_401_is_plain_transport_error(self):
        t = FakeTransport().add("GET", f"{BASE}", FakeResponse(401, b'{"message":"Bad credentials"}'))
        c, _, _ = client(t)
        with self.assertRaises(HttpError) as ctx:
            c.get("/repos/example-org/example-repo")
        self.assertNotIsInstance(ctx.exception, (NotFound, AccessDenied))

    def test_204_gives_none(self):
        t = FakeTransport().add("DELETE", f"{BASE}/x", FakeResponse(204))
        c, _, _ = client(t)
        self.assertIsNone(c.request_json("DELETE", "/repos/example-org/example-repo/x").data)


class RetryTest(unittest.TestCase):
    def test_502_then_success(self):
        t = FakeTransport().add("GET", BASE, error(502, "error-server.json"), ok("repo.json"))
        c, logs, sleeps = client(t)
        self.assertEqual(c.get("/repos/example-org/example-repo")["default_branch"], "main")
        self.assertEqual(sleeps, [1.0])
        self.assertEqual(len(t.requests), 2)
        self.assertTrue(any("retrying" in line for line in logs))

    def test_502_gives_up_after_attempts(self):
        t = FakeTransport().add("GET", BASE, *[error(502, "error-server.json") for _ in range(4)])
        c, _, sleeps = client(t)
        with self.assertRaises(HttpError) as ctx:
            c.get("/repos/example-org/example-repo")
        self.assertEqual(ctx.exception.status, 502)
        self.assertEqual(sleeps, [1.0, 2.0, 4.0])

    def test_post_not_retried_on_502(self):
        t = FakeTransport().add("POST", f"{BASE}/issues/7/comments", error(502, "error-server.json"))
        c, _, sleeps = client(t)
        with self.assertRaises(HttpError):
            c.request_json("POST", "/repos/example-org/example-repo/issues/7/comments", body={"body": "x"})
        self.assertEqual(len(t.requests), 1)
        self.assertEqual(sleeps, [])

    def test_post_retried_on_429(self):
        t = FakeTransport().add("POST", f"{BASE}/issues/7/comments",
                                error(429, "error-rate-limited.json", {"Retry-After": "2"}),
                                ok("comment-created.json", 201))
        c, _, sleeps = client(t)
        resp = c.request_json("POST", "/repos/example-org/example-repo/issues/7/comments", body={"body": "x"})
        self.assertEqual(resp.status, 201)
        self.assertEqual(sleeps, [2.0])

    def test_429_retry_after_seconds(self):
        t = FakeTransport().add("GET", BASE, error(429, "error-rate-limited.json", {"Retry-After": "3"}),
                                ok("repo.json"))
        c, _, sleeps = client(t)
        c.get("/repos/example-org/example-repo")
        self.assertEqual(sleeps, [3.0])

    def test_retry_after_http_date(self):
        t = FakeTransport().add("GET", BASE, error(429, "error-rate-limited.json",
                                                  {"Retry-After": "Fri, 15 Jan 2027 08:00:05 GMT"}),
                                ok("repo.json"))
        c, _, sleeps = client(t)   # now is 2027-01-15T08:00:00Z
        c.get("/repos/example-org/example-repo")
        self.assertEqual(sleeps, [5.0])

    def test_retry_after_over_cap_fails_fast(self):
        t = FakeTransport().add("GET", BASE, error(429, "error-rate-limited.json", {"Retry-After": "3600"}))
        c, _, sleeps = client(t)
        with self.assertRaises(HttpError) as ctx:
            c.get("/repos/example-org/example-repo")
        self.assertNotIsInstance(ctx.exception, AccessDenied)
        self.assertIn("rate limited", str(ctx.exception))
        self.assertEqual(sleeps, [])

    def test_primary_rate_limit_403_waits_for_reset(self):
        headers = {"x-ratelimit-remaining": "0", "x-ratelimit-reset": str(1_800_000_000 + 10)}
        t = FakeTransport().add("GET", BASE, error(403, "error-rate-limited.json", headers), ok("repo.json"))
        c, _, sleeps = client(t)
        c.get("/repos/example-org/example-repo")
        self.assertEqual(sleeps, [11.0])

    def test_rate_limit_reset_far_away_fails(self):
        headers = {"x-ratelimit-remaining": "0", "x-ratelimit-reset": str(1_800_000_000 + 3000)}
        t = FakeTransport().add("GET", BASE, error(403, "error-rate-limited.json", headers))
        c, _, _ = client(t)
        with self.assertRaises(HttpError) as ctx:
            c.get("/repos/example-org/example-repo")
        self.assertNotIsInstance(ctx.exception, AccessDenied)

    def test_secondary_rate_limit_403_with_retry_after(self):
        t = FakeTransport().add("GET", BASE, error(403, "error-rate-limited.json", {"Retry-After": "5"}),
                                ok("repo.json"))
        c, _, sleeps = client(t)
        c.get("/repos/example-org/example-repo")
        self.assertEqual(sleeps, [5.0])

    def test_wait_budget(self):
        t = FakeTransport().add("GET", BASE, *[error(429, "error-rate-limited.json", {"Retry-After": "50"})
                                               for _ in range(4)])
        c, _, sleeps = client(t, wait_budget=80)
        with self.assertRaises(HttpError) as ctx:
            c.get("/repos/example-org/example-repo")
        self.assertIn("gave up", str(ctx.exception))
        self.assertEqual(sleeps, [50.0])

    def test_connection_error_retried_for_get(self):
        t = FakeTransport().add("GET", BASE, ConnectionResetError("reset"), TimeoutError("timed out"),
                                ok("repo.json"))
        c, _, sleeps = client(t)
        c.get("/repos/example-org/example-repo")
        self.assertEqual(sleeps, [1.0, 2.0])

    def test_connection_error_not_retried_for_post(self):
        t = FakeTransport().add("POST", f"{BASE}/pulls", ConnectionResetError("reset"))
        c, _, _ = client(t)
        with self.assertRaises(HttpError) as ctx:
            c.request_json("POST", "/repos/example-org/example-repo/pulls", body={})
        self.assertIsNone(ctx.exception.status)
        self.assertEqual(len(t.requests), 1)


class BodyTest(unittest.TestCase):
    def test_content_length_over_cap(self):
        t = FakeTransport().add("GET", BASE, FakeResponse(200, b"[]", {"Content-Length": "20000000"}))
        c, _, _ = client(t)
        with self.assertRaises(HttpError) as ctx:
            c.get("/repos/example-org/example-repo")
        self.assertIn("over the cap", str(ctx.exception))

    def test_streamed_body_over_cap(self):
        big = b"[" + b'"aaaaaaaaaa",' * 200_000 + b'"a"]'   # about 2.6 MB, no Content-Length
        t = FakeTransport().add("GET", BASE, FakeResponse(200, big))
        c, _, _ = client(t, max_bytes=1_000_000)
        with self.assertRaises(HttpError) as ctx:
            c.get("/repos/example-org/example-repo")
        self.assertIn("over the cap", str(ctx.exception))
        self.assertTrue(t.requests)

    def test_body_under_cap_parses(self):
        t = FakeTransport().add("GET", BASE, FakeResponse(200, b'["a"]'))
        c, _, _ = client(t, max_bytes=5)
        self.assertEqual(c.get("/repos/example-org/example-repo"), ["a"])

    def test_duplicate_key_refused(self):
        t = FakeTransport().add("GET", BASE, ok("invalid-json.txt"))
        c, _, _ = client(t)
        with self.assertRaises(HttpError) as ctx:
            c.get("/repos/example-org/example-repo")
        self.assertIn("duplicate key", str(ctx.exception))

    def test_truncated_json_refused(self):
        t = FakeTransport().add("GET", BASE, ok("truncated-json.txt"))
        c, _, _ = client(t)
        with self.assertRaises(HttpError) as ctx:
            c.get("/repos/example-org/example-repo")
        self.assertIn("not valid JSON", str(ctx.exception))

    def test_non_utf8_refused(self):
        t = FakeTransport().add("GET", BASE, FakeResponse(200, b'["\xff"]'))
        c, _, _ = client(t)
        with self.assertRaises(HttpError):
            c.get("/repos/example-org/example-repo")

    def test_read_error_is_transport_error(self):
        t = FakeTransport().add("GET", BASE, FakeResponse(200, b"[]", fail_read=True))
        c, _, _ = client(t)
        with self.assertRaises(HttpError) as ctx:
            c.get("/repos/example-org/example-repo")
        self.assertIn("read failed", str(ctx.exception))


class PaginationTest(unittest.TestCase):
    def test_link_parser(self):
        value = ('<https://api.github.com/repositories/123/issues/7/timeline?per_page=100&page=2>; rel="next", '
                 '<https://api.github.com/repositories/123/issues/7/timeline?per_page=100&page=5>; rel="last"')
        links = parse_link_header(value)
        self.assertEqual(links["next"], "https://api.github.com/repositories/123/issues/7/timeline?per_page=100&page=2")
        self.assertIn("last", links)
        self.assertEqual(parse_link_header(None), {})
        self.assertEqual(parse_link_header("garbage"), {})
        self.assertEqual(parse_link_header('<https://a/x>; rel="prev first"'), {"prev": "https://a/x", "first": "https://a/x"})

    def test_follows_next(self):
        page2 = "https://api.github.com/repositories/123/issues/7/timeline?per_page=100&page=2"
        t = (FakeTransport()
             .add("GET", f"{BASE}/issues/7/timeline?per_page=100",
                  ok("timeline-page1.json", headers={"Link": f'<{page2}>; rel="next", <{page2}>; rel="last"'}))
             .add("GET", page2, ok("timeline-page2.json")))
        c, _, _ = client(t)
        items = c.paginate("/repos/example-org/example-repo/issues/7/timeline")
        self.assertEqual(len(items), 9)

    def test_next_on_other_host_refused(self):
        t = FakeTransport().add("GET", f"{BASE}/issues/7/timeline?per_page=100",
                                ok("timeline-page1.json", headers={"Link": '<https://evil.example/x>; rel="next"'}))
        c, _, _ = client(t)
        with self.assertRaises(HttpError) as ctx:
            c.paginate("/repos/example-org/example-repo/issues/7/timeline")
        self.assertIn("refused host", str(ctx.exception))
        self.assertEqual(len(t.requests), 1)

    def test_max_pages(self):
        url = f"{BASE}/issues/7/timeline?per_page=100"
        t = FakeTransport().add("GET", url, *[FakeResponse(200, b"[]", {"Link": f'<{url}>; rel="next"'})
                                              for _ in range(3)])
        c, _, _ = client(t)
        with self.assertRaises(HttpError) as ctx:
            c.paginate("/repos/example-org/example-repo/issues/7/timeline", max_pages=3)
        self.assertIn("more than 3 pages", str(ctx.exception))

    def test_page_must_be_list(self):
        t = FakeTransport().add("GET", f"{BASE}/pulls?per_page=100", ok("repo.json"))
        c, _, _ = client(t)
        with self.assertRaises(HttpError):
            c.paginate("/repos/example-org/example-repo/pulls")


class RedirectTest(unittest.TestCase):
    def test_same_host_redirect_followed(self):
        moved = "https://api.github.com/repositories/123"
        t = (FakeTransport().add("GET", BASE, FakeResponse(301, b"", {"Location": moved}))
             .add("GET", moved, ok("repo.json")))
        c, _, _ = client(t)
        self.assertEqual(c.get("/repos/example-org/example-repo")["default_branch"], "main")
        self.assertEqual(t.requests[1].header("Authorization"), f"Bearer {TOKEN}")

    def test_cross_host_redirect_refused_for_json(self):
        t = FakeTransport().add("GET", BASE, FakeResponse(302, b"", {"Location": "https://evil.example/r?token=abc"}))
        c, _, _ = client(t)
        with self.assertRaises(HttpError) as ctx:
            c.get("/repos/example-org/example-repo")
        self.assertNotIn("token=abc", str(ctx.exception))
        self.assertEqual(len(t.requests), 1)

    def test_post_redirect_refused(self):
        t = FakeTransport().add("POST", f"{BASE}/pulls", FakeResponse(307, b"", {"Location": f"{BASE}/pulls2"}))
        c, _, _ = client(t)
        with self.assertRaises(HttpError):
            c.request_json("POST", "/repos/example-org/example-repo/pulls", body={})

    def test_redirect_loop(self):
        t = FakeTransport().add("GET", BASE, *[FakeResponse(302, b"", {"Location": BASE}) for _ in range(4)])
        c, _, _ = client(t)
        with self.assertRaises(HttpError) as ctx:
            c.get("/repos/example-org/example-repo")
        self.assertIn("too many redirects", str(ctx.exception))

    def test_redirect_with_bad_port_or_userinfo_refused(self):
        for location in ("https://api.github.com:99999/x", "https://user:pw@api.github.com/x",
                         "https://api.github.com:8443/x"):
            t = FakeTransport().add("GET", BASE, FakeResponse(302, b"", {"Location": location}))
            c, _, _ = client(t)
            with self.subTest(location=location), self.assertRaises(HttpError) as ctx:
                c.get("/repos/example-org/example-repo")
            self.assertNotIn("pw", str(ctx.exception))

    def test_redirect_to_http_refused(self):
        t = FakeTransport().add("GET", BASE, FakeResponse(302, b"", {"Location": "http://api.github.com/x"}))
        c, _, _ = client(t)
        with self.assertRaises(HttpError):
            c.get("/repos/example-org/example-repo")


class GraphQLTest(unittest.TestCase):
    def test_not_found(self):
        t = FakeTransport().add("POST", f"{API}/graphql", ok("issue-graphql-not-found.json"))
        c, _, _ = client(t)
        with self.assertRaises(NotFound):
            c.graphql("query { x }", {})

    def test_forbidden(self):
        t = FakeTransport().add("POST", f"{API}/graphql", ok("graphql-forbidden.json"))
        c, _, _ = client(t)
        with self.assertRaises(AccessDenied):
            c.graphql("query { x }", {})

    def test_other_error(self):
        t = FakeTransport().add("POST", f"{API}/graphql",
                                FakeResponse(200, b'{"errors":[{"type":"RATE_LIMITED","message":"slow down"}]}'))
        c, _, _ = client(t)
        with self.assertRaises(HttpError) as ctx:
            c.graphql("query { x }", {})
        self.assertNotIsInstance(ctx.exception, (NotFound, AccessDenied))

    def test_query_retried_on_502(self):
        t = FakeTransport().add("POST", f"{API}/graphql", error(502, "error-server.json"), ok("issue-graphql.json"))
        c, _, _ = client(t)
        data = c.graphql("query { x }", {"a": 1})
        self.assertIn("repository", data)
        self.assertEqual(t.bodies()[0], {"query": "query { x }", "variables": {"a": 1}})


def _tar_gz(size: int = 2048) -> bytes:
    import io
    import tarfile
    buf = io.BytesIO()
    with tarfile.open(fileobj=buf, mode="w", format=tarfile.PAX_FORMAT) as tf:
        data = b"x" * size
        info = tarfile.TarInfo("example-org-example-repo-aa218f5/README.md")
        info.size = len(data)
        tf.addfile(info, io.BytesIO(data))
    return gzip.compress(buf.getvalue())


class DownloadTest(unittest.TestCase):
    def setUp(self):
        self.dir = tempfile.TemporaryDirectory()
        self.dest = Path(self.dir.name) / "base.tar"

    def tearDown(self):
        self.dir.cleanup()

    def test_gunzip_and_caps(self):
        t = FakeTransport().add("GET", f"{BASE}/tarball/x", FakeResponse(200, _tar_gz()))
        c, _, _ = client(t)
        received, written = c.download("/repos/example-org/example-repo/tarball/x", self.dest,
                                       max_bytes=1_000_000, allowed_hosts=(), gunzip=True)
        self.assertGreater(written, received)
        self.assertEqual(self.dest.stat().st_size, written)

    def test_gzip_bomb_stops_at_cap(self):
        bomb = gzip.compress(b"\0" * 5_000_000)
        t = FakeTransport().add("GET", f"{BASE}/tarball/x", FakeResponse(200, bomb))
        c, _, _ = client(t)
        with self.assertRaises(HttpError) as ctx:
            c.download("/repos/example-org/example-repo/tarball/x", self.dest, max_bytes=100_000,
                       allowed_hosts=(), gunzip=True)
        self.assertIn("unpacked size", str(ctx.exception))
        self.assertFalse(self.dest.exists())

    def test_compressed_over_cap(self):
        t = FakeTransport().add("GET", f"{BASE}/tarball/x", FakeResponse(200, os.urandom(50_000)))
        c, _, _ = client(t)
        with self.assertRaises(HttpError):
            c.download("/repos/example-org/example-repo/tarball/x", self.dest, max_bytes=10_000, allowed_hosts=())
        self.assertFalse(self.dest.exists())

    def test_not_gzip(self):
        t = FakeTransport().add("GET", f"{BASE}/tarball/x", FakeResponse(200, b"plain text, not gzip"))
        c, _, _ = client(t)
        with self.assertRaises(HttpError) as ctx:
            c.download("/repos/example-org/example-repo/tarball/x", self.dest, max_bytes=10_000,
                       allowed_hosts=(), gunzip=True)
        self.assertIn("gzip", str(ctx.exception))
        self.assertFalse(self.dest.exists())

    def test_truncated_gzip(self):
        t = FakeTransport().add("GET", f"{BASE}/tarball/x", FakeResponse(200, _tar_gz()[:-20]))
        c, _, _ = client(t)
        with self.assertRaises(HttpError):
            c.download("/repos/example-org/example-repo/tarball/x", self.dest, max_bytes=1_000_000,
                       allowed_hosts=(), gunzip=True)
        self.assertFalse(self.dest.exists())

    def test_trailing_data_after_gzip(self):
        t = FakeTransport().add("GET", f"{BASE}/tarball/x", FakeResponse(200, _tar_gz() + b"extra"))
        c, _, _ = client(t)
        with self.assertRaises(HttpError):
            c.download("/repos/example-org/example-repo/tarball/x", self.dest, max_bytes=1_000_000,
                       allowed_hosts=(), gunzip=True)


class SecretTest(unittest.TestCase):
    """The token never shows up in an exception, a traceback or a log line."""

    def _scenarios(self):
        echo = FakeResponse(401, f'{{"message":"Bad credentials: Bearer {TOKEN}"}}'.encode())
        yield "echo", FakeTransport().add("GET", BASE, echo)
        yield "404", FakeTransport().add("GET", BASE, error(404))
        yield "403", FakeTransport().add("GET", BASE, error(403, "error-forbidden.json"))
        yield "429", FakeTransport().add("GET", BASE, error(429, "error-rate-limited.json", {"Retry-After": "999"}))
        yield "502", FakeTransport().add("GET", BASE, *[error(502, "error-server.json") for _ in range(4)])
        yield "conn", FakeTransport().add("GET", BASE, *[ConnectionResetError(f"reset {TOKEN}") for _ in range(4)])
        yield "json", FakeTransport().add("GET", BASE, FakeResponse(200, f'{{"a": "{TOKEN}", "a": 1}}'.encode()))
        yield "redirect", FakeTransport().add("GET", BASE, FakeResponse(302, b"", {"Location": f"https://evil.example/?t={TOKEN}"}))
        yield "big", FakeTransport().add("GET", BASE, FakeResponse(200, b"[" + b"1," * 600_000 + b"1]"))

    def test_token_never_leaks(self):
        for name, t in self._scenarios():
            with self.subTest(name):
                c, logs, _ = client(t, max_bytes=1_000_000)
                with self.assertRaises(HttpError) as ctx:
                    c.get("/repos/example-org/example-repo")
                _secret_free(self, ctx.exception, logs)

    def test_wait_budget_after_connection_error_does_not_chain(self):
        t = FakeTransport().add("GET", BASE, *[ConnectionResetError(f"reset {TOKEN}") for _ in range(3)])
        c, logs, _ = client(t, wait_budget=2.5)
        with self.assertRaises(HttpError) as ctx:
            c.get("/repos/example-org/example-repo")
        self.assertIn("gave up", str(ctx.exception))
        self.assertIsNone(ctx.exception.__context__)
        _secret_free(self, ctx.exception, logs)

    def test_graphql_error_message_redacted(self):
        body = f'{{"errors":[{{"type":"SOMETHING","message":"token {TOKEN} is bad"}}]}}'.encode()
        t = FakeTransport().add("POST", f"{API}/graphql", FakeResponse(200, body))
        c, logs, _ = client(t)
        with self.assertRaises(HttpError) as ctx:
            c.graphql("query { x }", {})
        _secret_free(self, ctx.exception, logs)

    def test_token_not_sent_to_redirect_host(self):
        t = (FakeTransport()
             .add("GET", f"{BASE}/tarball/x",
                  FakeResponse(302, b"", {"Location": "https://codeload.github.com/example-org/example-repo/legacy.tar.gz/x?token=TMP"}))
             .add("GET", "https://codeload.github.com/example-org/example-repo/legacy.tar.gz/x?token=TMP",
                  FakeResponse(200, _tar_gz())))
        c, logs, _ = client(t)
        with tempfile.TemporaryDirectory() as d:
            c.download("/repos/example-org/example-repo/tarball/x", Path(d) / "t", max_bytes=1_000_000,
                       allowed_hosts=("codeload.github.com",), gunzip=True)
        self.assertEqual(t.requests[0].header("Authorization"), f"Bearer {TOKEN}")
        self.assertIsNone(t.requests[1].header("Authorization"))
        self.assertFalse(any("TMP" in line for line in logs))


class ProxyTest(unittest.TestCase):
    """The real transport ignores proxy variables. Checked without a network call."""

    ENV = {"HTTPS_PROXY": "http://proxy.example:3128", "https_proxy": "http://proxy.example:3128",
           "ALL_PROXY": "http://proxy.example:3128", "HTTP_PROXY": "http://proxy.example:3128"}

    def test_proxies_in_environment_are_ignored(self):
        with mock.patch.dict(os.environ, self.ENV):
            transport = http.UrllibTransport()
        # ProxyHandler({}) registers no proxy opener, so none is left in the chain,
        # and the default env-reading ProxyHandler never gets added.
        self.assertFalse(any(isinstance(h, urllib.request.ProxyHandler) and h.proxies
                             for h in transport.opener.handlers))
        self.assertEqual(set(transport.opener.handle_open), {"https"})
        # No handler opens plain http, so no request can bypass TLS.
        self.assertFalse(any(isinstance(h, urllib.request.HTTPHandler) for h in transport.opener.handlers))
        self.assertFalse(any(isinstance(h, urllib.request.HTTPRedirectHandler) and not isinstance(h, http._NoRedirect)
                             for h in transport.opener.handlers))

    def test_proxy_listener_gets_no_connection(self):
        """Loopback only: a fake proxy listens; the request must go direct and fail."""
        import socket
        proxy = socket.socket()
        proxy.bind(("127.0.0.1", 0))
        proxy.listen(1)
        proxy.settimeout(0.3)
        closed = socket.socket()
        closed.bind(("127.0.0.1", 0))
        target_port = closed.getsockname()[1]
        closed.close()   # nothing listens there now
        env = {k: f"http://127.0.0.1:{proxy.getsockname()[1]}" for k in self.ENV}
        env["NO_PROXY"] = ""
        env["no_proxy"] = ""
        try:
            with mock.patch.dict(os.environ, env):
                transport = http.UrllibTransport()
                with self.assertRaises(OSError):
                    transport.send(Request("GET", f"https://127.0.0.1:{target_port}/", (), timeout=2))
            with self.assertRaises(TimeoutError):
                proxy.accept()
        finally:
            proxy.close()

    def test_default_client_uses_urllib_transport(self):
        with mock.patch.dict(os.environ, self.ENV):
            c = HttpClient(API, TOKEN)
        self.assertIsInstance(c.transport, http.UrllibTransport)

    def test_transport_refuses_plain_http(self):
        transport = http.UrllibTransport()
        with self.assertRaises(OSError):
            transport.send(Request("GET", "http://api.github.com/", ()))


if __name__ == "__main__":
    unittest.main()
