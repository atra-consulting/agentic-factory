"""Port ticket #37: web requests, the trackers and the GitHub code host.

Each test runs calls in the program's probe against a scripted local fake, then
checks results, errors, log lines, waits and the requests the fake saw. The
same expectations judge Python and Go.
"""

from __future__ import annotations

import gzip
import hashlib
import io
import json
import tarfile
import tempfile
import unittest
import urllib.parse
from pathlib import Path

from .fake_api import Answer, FakeApi
from .harness import FIXTURES, probe, slice_config

API = "https://api.github.com"
GH = "api.github.com"
REPO = "example-org/example-repo"
BASE = f"{GH}/repos/{REPO}"
ORG = f"{GH}/orgs/example-org/teams/spec-approvers"
TOKEN = "ghs_FAKEtoken0123456789abcdefSECRET"
NOW = 1_800_000_000
SHA = "aa218f56b14c9653891f9e74264a383fa43fefbd"
SITE = "https://yt.example"
YT = "yt.example/api/issues/AH-12"
BOT = "1-9"
MS = 1_800_000_000_000
USER = "id%2Clogin%2CringId%2C%24type"


def fixture(name: str) -> bytes:
    return (FIXTURES / "github" / name).read_bytes()


def served(name: str, status: int = 200, headers: dict[str, str] | None = None) -> Answer:
    return Answer(status, fixture(name), headers or {})


def doc(value, status: int = 200, headers: dict[str, str] | None = None) -> Answer:
    return Answer(status, json.dumps(value).encode(), headers or {})


class Connected(unittest.TestCase):
    base = API
    token = TOKEN

    def setUp(self):
        self.fake = FakeApi()
        self.addCleanup(self._close)
        self.expect_unknown: list[str] = []

    def _close(self):
        self.fake.close()
        self.assertEqual(self.fake.unknown, self.expect_unknown, "asked for something the fake does not serve")

    def run_calls(self, *calls, adapter="client", options=None, **client) -> dict:
        request = {"op": "connect", "fake": self.fake.url, "base": self.base, "token": self.token,
                   "adapter": adapter, "options": options or {}, "client": client, "now": NOW,
                   "calls": [list(c) for c in calls]}
        answer = probe([request])[0]
        self.assertIn("ok", answer, answer)
        out = answer["ok"]
        for text in [json.dumps(out["results"]), *out["log"]]:
            self.assertNotIn(self.token or TOKEN, text)
        return out

    def one(self, *call, **kw) -> dict:
        return self.run_calls(call, **kw)["results"][0]

    def ok(self, *call, **kw):
        result = self.one(*call, **kw)
        self.assertIn("ok", result, result)
        return result["ok"]

    def refused(self, *call, kind="HttpError", says="", status="unset", **kw) -> dict:
        result = self.one(*call, **kw)
        self.assertEqual(result.get("kind"), kind, result)
        self.assertIn(says, result["error"])
        if kind != "ValueError":
            self.assertEqual(result["exit"], 5)
        if status != "unset":
            self.assertEqual(result["status"], status)
        return result

    def routes(self) -> list[str]:
        return [s.route for s in self.fake.seen]


class ClientTest(Connected):
    def test_refuses_a_base_or_a_token(self):
        for base in ("http://api.github.com", "https://", "https://api.github.com?x=1", "https://api.github.com#f"):
            self.base = base
            with self.subTest(base):
                self.refused("get", "/x", says="plain https://")
        self.base = API
        for token in ("", "a b", "abc\r\nX-Evil: 1", "é"):
            self.token = token
            with self.subTest(token):
                result = self.run_calls(["get", "/x"])["results"][0]
                self.assertIn("the token is empty", result["error"])
        self.assertEqual(self.routes(), [])

    def test_headers(self):
        self.fake.on(f"GET {BASE}", served("repo.json"))
        self.assertEqual(self.ok("get", f"/repos/{REPO}")["default_branch"], "main")
        sent = self.fake.seen[0].headers
        self.assertEqual(sent["authorization"], f"Bearer {TOKEN}")
        self.assertEqual(sent["accept"], "application/vnd.github+json")
        self.assertEqual(sent["x-github-api-version"], "2022-11-28")
        self.assertEqual(sent["user-agent"], "atra-agent-factory")
        self.assertEqual(sent["accept-encoding"], "identity")
        self.assertNotIn("content-type", sent)

    def test_params_and_body_encoding(self):
        self.fake.json(f"GET {GH}/x?q=a+b%26c%2Fd%3A%24~&n=7", {})
        self.fake.json(f"POST {GH}/x", {}, 201)
        out = self.run_calls(["get", "/x", {"q": "a b&c/d:$~", "n": 7}],
                             ["request_json", "POST", "/x", {"body": {"a": "é<", "b": [1, 2.5, None, True]}}])
        self.assertEqual(out["results"][1], {"ok": {"status": 201, "data": {}}})
        self.assertEqual(self.fake.seen[1].body, '{"a": "é<", "b": [1, 2.5, null, true]}'.encode())
        self.assertEqual(self.fake.seen[1].headers["content-type"], "application/json")

    def test_a_path_must_start_with_one_slash(self):
        for path in ("x", "//evil.example/x"):
            self.refused("get", path, says="single /")
        self.assertEqual(self.routes(), [])

    def test_statuses(self):
        for status, name, kind in ((404, "error-not-found.json", "NotFound"), (410, "error-not-found.json", "NotFound"),
                                   (403, "error-forbidden.json", "AccessDenied"),
                                   (401, "error-forbidden.json", "HttpError"),
                                   (422, "error-forbidden.json", "HttpError")):
            self.fake.on(f"GET {GH}/x{status}", served(name, status))
            with self.subTest(status):
                self.refused("get", f"/x{status}", kind=kind, status=status, says=f"GET api.github.com/x{status}: ")
        self.fake.on(f"DELETE {GH}/gone", Answer(204))
        self.assertEqual(self.ok("request_json", "DELETE", "/gone", {}), {"status": 204, "data": None})

    def test_error_detail_is_short_one_line_and_redacted(self):
        self.fake.json(f"GET {GH}/x", {"message": f"bad\n{TOKEN} é" + "y" * 300}, 401)
        result = self.refused("get", "/x", status=401)
        self.assertTrue(result["error"].startswith("GET api.github.com/x: status 401: bad?[redacted] ?yyy"), result)
        self.assertLess(len(result["error"]), 280)

    def test_server_error_retried(self):
        self.fake.on(f"GET {BASE}", served("error-server.json", 502), served("repo.json"))
        out = self.run_calls(["get", f"/repos/{REPO}"])
        self.assertEqual(out["sleeps"], [1.0])
        self.assertEqual(out["log"], [f"GET {GH}/repos/{REPO} -> 502 (attempt 1)",
                                      f"GET {GH}/repos/{REPO}: status 502; retrying in 1.0 s",
                                      f"GET {GH}/repos/{REPO} -> 200 (attempt 2)"])

    def test_server_error_gives_up(self):
        self.fake.on(f"GET {GH}/x", served("error-server.json", 500))
        out = self.run_calls(["get", "/x"])
        self.assertEqual((out["sleeps"], out["results"][0]["status"]), ([1.0, 2.0, 4.0], 500))
        self.assertEqual(len(self.routes()), 4)

    def test_post_is_not_sent_twice_after_a_server_error(self):
        self.fake.on(f"POST {GH}/x", served("error-server.json", 502))
        self.refused("request_json", "POST", "/x", {"body": {}}, status=502)
        self.assertEqual(len(self.routes()), 1)

    def test_post_is_retried_after_429(self):
        self.fake.on(f"POST {GH}/x", served("error-rate-limited.json", 429, {"Retry-After": "2"}),
                     served("comment-created.json", 201))
        out = self.run_calls(["request_json", "POST", "/x", {"body": {}}])
        self.assertEqual((out["sleeps"], out["results"][0]["ok"]["status"]), ([2.0], 201))

    def test_waits_from_headers(self):
        cases = {"date": (429, {"Retry-After": "Fri, 15 Jan 2027 08:00:05 GMT"}, [5.0]),
                 "past": (429, {"Retry-After": "Fri, 15 Jan 2027 07:00:00 GMT"}, [0.0]),
                 "junk": (429, {"Retry-After": "soon"}, [1.0]),
                 "reset": (403, {"x-ratelimit-remaining": "0", "x-ratelimit-reset": str(NOW + 10)}, [11.0]),
                 "secondary": (403, {"Retry-After": "5"}, [5.0]),
                 "rfc850": (429, {"Retry-After": "Friday, 15-Jan-27 08:00:30 GMT"}, [30.0]),
                 "asctime": (429, {"Retry-After": "Fri Jan 15 08:00:30 2027"}, [30.0]),
                 "no zone": (429, {"Retry-After": "Fri, 15 Jan 2027 08:00:30"}, [30.0]),
                 "us zone": (429, {"Retry-After": "Fri, 15 Jan 2027 03:00:30 EST"}, [30.0]),
                 "bare429": (429, {}, [1.0])}
        for name, (status, headers, sleeps) in cases.items():
            path = name.replace(" ", "-")
            self.fake.on(f"GET {GH}/{path}", served("error-rate-limited.json", status, headers), doc([]))
            with self.subTest(name):
                self.assertEqual(self.run_calls(["get", f"/{path}"])["sleeps"], sleeps)

    def test_wait_over_the_cap_fails_at_once(self):
        for name, status, headers in (("a", 429, {"Retry-After": "3600"}),
                                      ("b", 403, {"x-ratelimit-remaining": "0", "x-ratelimit-reset": str(NOW + 3000)})):
            self.fake.on(f"GET {GH}/{name}", served("error-rate-limited.json", status, headers))
            with self.subTest(name):
                self.refused("get", f"/{name}", says="rate limited; the server asks to wait", status=status)
        self.assertEqual(len(self.routes()), 2)

    def test_rate_limit_on_the_last_attempt(self):
        self.fake.on(f"GET {GH}/x", served("error-rate-limited.json", 429, {"Retry-After": "1"}))
        self.refused("get", "/x", says="rate limited (status 429)", status=429, attempts=2)

    def test_wait_budget(self):
        self.fake.on(f"GET {GH}/x", served("error-rate-limited.json", 429, {"Retry-After": "50"}))
        out = self.run_calls(["get", "/x"], wait_budget=80)
        self.assertEqual(out["sleeps"], [50.0])
        self.assertIn("gave up after waiting 50 s (status 429)", out["results"][0]["error"])

    def test_dropped_connection(self):
        self.fake.on(f"GET {GH}/x", Answer(drop=True), Answer(drop=True), doc(["a"]))
        out = self.run_calls(["get", "/x"])
        self.assertEqual((out["sleeps"], out["results"][0]), ([1.0, 2.0], {"ok": ["a"]}))
        self.fake.on(f"POST {GH}/y", Answer(drop=True))
        self.refused("request_json", "POST", "/y", {"body": {}}, status=None,
                     says="POST api.github.com/y: no response (RemoteDisconnected) after 1 attempt(s)")

    def test_size_caps(self):
        self.fake.on(f"GET {GH}/declared", Answer(200, b"[1,2,3,4]"))
        self.refused("get", "/declared", says="response is 9 bytes, over the cap of 5", max_bytes=5)
        self.fake.on(f"GET {GH}/streamed", Answer(200, b"[1,2,3,4]", length=False))
        self.refused("get", "/streamed", says="response is over the cap of 5 bytes", max_bytes=5)
        self.fake.on(f"GET {GH}/fits", Answer(200, b"[123]"))
        self.assertEqual(self.ok("get", "/fits", max_bytes=5), [123])

    def test_bad_json(self):
        for name, body, says in (("dup", fixture("invalid-json.txt"), "duplicate key"),
                                 ("cut", fixture("truncated-json.txt"), "not valid JSON"),
                                 ("latin", b'["\xff"]', "response is not UTF-8")):
            self.fake.on(f"GET {GH}/{name}", Answer(200, body))
            with self.subTest(name):
                self.refused("get", f"/{name}", says=says, status=200)
        self.fake.on(f"GET {GH}/empty", Answer(200))
        self.assertIsNone(self.ok("get", "/empty"))


class PaginationTest(Connected):
    def test_follows_next(self):
        next_url = f"{API}/repositories/123/timeline?per_page=100&page=2"
        self.fake.on(f"GET {GH}/t?per_page=100", served("timeline-page1.json", headers={
            "Link": f'<{next_url}>; rel="next", <{next_url}>; rel="last"'}))
        self.fake.on(f"GET {GH}/repositories/123/timeline?per_page=100&page=2", served("timeline-page2.json"))
        self.assertEqual(len(self.ok("paginate", "/t", None, 20)), 9)

    def test_a_next_link_elsewhere_is_refused(self):
        self.fake.json(f"GET {GH}/t?per_page=100", [], headers={"Link": '<https://evil.example/x>; rel="next"'})
        self.refused("paginate", "/t", None, 20, says="refused host evil.example")

    def test_an_empty_next_link_never_truncates(self):
        self.fake.json(f"GET {GH}/t?per_page=100", [1], headers={"Link": '<>; rel="next"'})
        self.refused("paginate", "/t", None, 3, says="refused a URL that is not https")

    def test_odd_white_space_in_a_link_never_truncates(self):
        for n, space in enumerate(("\xa0", "\x85")):   # one Latin-1 byte each, white space to Python
            self.fake.json(f"GET {GH}/s{n}?per_page=100", [1], headers={"Link": f'<{API}/p{n}>;{space}rel="next"'})
            self.fake.json(f"GET {GH}/p{n}", [2])
            with self.subTest(space=space):
                self.assertEqual(self.ok("paginate", f"/s{n}", None, 3), [1, 2])

    def test_page_cap_and_shape(self):
        self.fake.json(f"GET {GH}/t?per_page=100", [], headers={"Link": f'<{API}/t?per_page=100>; rel="next"'})
        self.refused("paginate", "/t", None, 3, says="more than 3 pages")
        self.fake.json(f"GET {GH}/o?per_page=100", {})
        self.refused("paginate", "/o", None, 3, says="expected a list")


class RedirectTest(Connected):
    def test_same_host_keeps_the_token(self):
        for n, location in enumerate((f"{API}/moved", "/moved", "moved")):
            self.fake.on(f"GET {GH}/r{n}", Answer(301, headers={"Location": location}))
            self.fake.json(f"GET {GH}/moved", ["ok"])
            with self.subTest(location):
                self.assertEqual(self.ok("get", f"/r{n}"), ["ok"])
                self.assertEqual(self.fake.seen[-1].headers["authorization"], f"Bearer {TOKEN}")

    def test_refused_targets(self):
        cases = {"https://evil.example/r?token=abc": "refused host evil.example",
                 "http://api.github.com/x": "not https: api.github.com/x",
                 "https://api.github.com:8443/x": "credentials or a port",
                 "https://user:pw@api.github.com/x": "credentials or a port",
                 "https://api.github.com:99999/x": "malformed URL",
                 "https://api.github.com:abc/x": "malformed URL"}
        for n, (location, says) in enumerate(cases.items()):
            self.fake.on(f"GET {GH}/r{n}", Answer(302, headers={"Location": location}))
            with self.subTest(location):
                result = self.refused("get", f"/r{n}", says=says)
                self.assertNotIn("abc", result["error"])
                self.assertNotIn("pw", result["error"])
        self.assertEqual(len(self.routes()), len(cases))

    def test_a_look_alike_host_gets_nothing(self):
        # U+0130 lower-cases to a plain `i` in some languages: the host would pass as api.github.com.
        for n, host in enumerate(("api.g\u0130thub.com", "api.g%C4%B0thub.com", "api.github.co\uff4d")):
            link = f"<https://{host}/x>; rel=\"next\""
            sent = link.encode("utf-8").decode("latin-1")   # the header carries the UTF-8 bytes
            self.fake.json(f"GET {GH}/t{n}?per_page=100", [], headers={"Link": sent})
            with self.subTest(host):
                self.refused("paginate", f"/t{n}", None, 3)
        self.assertEqual(len(self.routes()), 3)

    def test_a_post_is_never_redirected(self):
        self.fake.on(f"POST {GH}/x", Answer(307, headers={"Location": f"{API}/y"}))
        self.refused("request_json", "POST", "/x", {"body": {}}, says="refused a redirect of a POST", status=307)

    def test_loop_and_missing_location(self):
        self.fake.on(f"GET {GH}/loop", Answer(302, headers={"Location": f"{API}/loop"}))
        self.refused("get", "/loop", says="too many redirects", status=302)
        self.assertEqual(len(self.routes()), 4)
        self.fake.on(f"GET {GH}/none", Answer(302))
        self.refused("get", "/none", says="no Location")


class SecondReviewTest(Connected):
    """GitHub issue #52: the second review of the GH-37 fixes."""

    def test_a_cut_error_message_keeps_no_part_of_the_token(self):
        message = "a" * 170 + TOKEN + "tail"
        self.fake.json(f"GET {GH}/x", {"message": message}, 404)
        self.fake.json(f"POST {GH}/graphql", {"errors": [{"message": message}]})
        for call in (["get", "/x"], ["graphql", "q", {}]):
            with self.subTest(call[0]):
                result = self.run_calls(call)["results"][0]
                self.assertIn("a" * 170 + "[redacted]tail", result["error"])
                self.assertNotIn(TOKEN[:12], result["error"])

    def test_a_redirect_with_a_non_ascii_path_is_not_followed(self):
        self.fake.on(f"GET {GH}/r", Answer(302, headers={"Location": f"{API}/\xe4"}))
        self.refused("get", "/r")
        self.assertEqual(self.routes(), [f"GET {GH}/r"])

    def test_date_forms_of_retry_after(self):
        # NOW is Fri, 15 Jan 2027 08:00:00 GMT.
        day = "Fri, 15 Jan 2027"
        cases = {
            f"{day} 08:00:30 Z": 30, f"{day} 08:00:30 CET": 30, f"{day} 08:00:30 JST": 30,
            "Fri, 15-Jan-2027 08:00:30 GMT": 30, "Fri, 15-Jan-27 08:00:30 GMT": 30,
            "Fri, 15 January 2027 08:00:30 GMT": 30, "Fri Jan 15 08:00:30 GMT 2027": 30,
            "Fri 15 Jan 2027 08:00:30 GMT": 30, f"{day} 08:00:30 +01:00": 30,
            f"{day} 08.00.30 GMT": 30, f"{day} 09:00:30 +0100": 30,
            "Jan 15 2027 08:00:30": 30,
            # Not a date: the normal backoff.
            f"{day} 08:00:30.5 GMT": 1, f"{day} 08:00:30 +2400": 1, "Fri, 30 Feb 2027 08:00:30 GMT": 1,
            f"{day} 24:00:00 GMT": 1, "soon": 1,
        }
        for number, (value, wait) in enumerate(cases.items()):
            self.fake.on(f"GET {GH}/d{number}", Answer(429, headers={"Retry-After": value}), doc({}))
            with self.subTest(value):
                self.assertEqual(self.run_calls(["get", f"/d{number}"])["sleeps"], [wait])

    def test_other_forms_of_a_next_link_never_truncate(self):
        forms = ('Rel="next"', "REL=next", 'rel="NEXT"', '''title*=UTF-8''a; rel="next"''',
                 'x1=a; rel="next"', 'title="a\\"b"; rel="next"', ';; rel="next"', 'crossorigin; rel="next"')
        for number, params in enumerate(forms):
            path = f"/l{number}"
            link = f"<{API}{path}?page=2>; {params}"
            self.fake.on(f"GET {GH}{path}?per_page=100", doc([1], headers={"Link": link}))
            self.fake.on(f"GET {GH}{path}?page=2", doc([2]))
            with self.subTest(params):
                self.assertEqual(self.ok("paginate", path, None, 5), [1, 2])

    def test_a_graphql_error_type_that_is_no_text_is_ignored(self):
        for kind in ([1], {}, ["NOT_FOUND"]):
            self.fake.json(f"POST {GH}/graphql", {"errors": [{"type": kind, "message": "odd"}]})
            with self.subTest(kind):
                self.refused("graphql", "q", {}, says="POST /graphql: odd")

    def test_bytes_that_are_not_utf8_in_an_error_message(self):
        for number, (raw, shown) in enumerate(((b"a\xff\xffb", "a??b"), (b"a\xe2\x82b", "a?b"),
                                               (b"a\xed\xa0\x80b", "a???b"), (b"a\xf0\x9f\x98b", "a?b"))):
            self.fake.on(f"GET {GH}/u{number}", Answer(401, b'{"message":"' + raw + b'"}'))
            with self.subTest(raw):
                result = self.refused("get", f"/u{number}")
                self.assertTrue(result["error"].endswith(f": status 401: {shown}"), result)

    def test_a_byte_order_mark(self):
        self.fake.on(f"GET {GH}/x", Answer(200, b"\xef\xbb\xbf{}"))
        self.refused("get", "/x", says="GET api.github.com/x: not valid JSON: Unexpected UTF-8 BOM (decode using utf-8-sig) "
                                    "at line 1, column 1")

    def test_a_short_body_that_is_no_gzip(self):
        with tempfile.TemporaryDirectory() as tmp:
            for number, body in enumerate((b"xy", b"abc", b"\x1fx")):
                self.fake.on(f"GET {GH}/g{number}", Answer(200, body))
                dest = Path(tmp) / f"d{number}"
                with self.subTest(body):
                    self.refused("download", f"/g{number}", str(dest), 100, [], True,
                                 says="not a valid gzip stream")
                    self.assertFalse(dest.exists())


class HostLookAlikeTest(Connected):
    def test_a_fork_spelled_with_the_kelvin_sign_is_dropped(self):
        first = json.loads(fixture("pulls-for-head.json"))[0]
        first["head"].update(ref="factory/7", repo={"full_name": "example-org/\u212ait"})
        query = urllib.parse.urlencode([("per_page", 100), ("head", "example-org:factory/7"),
                                        ("state", "all"), ("sort", "created"), ("direction", "asc")])
        self.fake.on(f"GET {GH}/repos/example-org/kit/pulls?{query}", doc([first]))
        out = self.run_calls(["list_pulls_for_head", "factory/7"], adapter="host",
                             options={"repo": "example-org/kit"})["results"][0]
        self.assertEqual(out, {"ok": []})


class GraphQLTest(Connected):
    route = f"POST {GH}/graphql"

    def test_errors(self):
        for answer, kind, says in (
                (served("issue-graphql-not-found.json"), "NotFound", "POST /graphql: not found: "),
                (served("graphql-forbidden.json"), "AccessDenied", "access denied"),
                (doc({"errors": [{"type": "RATE_LIMITED", "message": "slow\ndown"}]}), "HttpError",
                 "POST /graphql: slow?down"),
                (doc({"errors": [1]}), "HttpError", "POST /graphql: error"),
                (doc({"errors": "boom", "data": {"a": 1}}), "HttpError", "POST /graphql: error"),
                (doc([]), "HttpError", "expected an object"),
                (doc({"data": None}), "HttpError", "no data")):
            self.fake.on(self.route, answer)
            with self.subTest(says):
                self.refused("graphql", "query { x }", {}, kind=kind, says=says)

    def test_a_query_is_retried(self):
        self.fake.on(self.route, served("error-server.json", 502), served("issue-graphql.json"))
        self.assertIn("repository", self.ok("graphql", "query { x }", {"a": 1}))
        self.assertEqual(json.loads(self.fake.seen[1].body), {"query": "query { x }", "variables": {"a": 1}})


def tar_gz(size: int = 2048) -> tuple[bytes, bytes]:
    buf = io.BytesIO()
    with tarfile.open(fileobj=buf, mode="w", format=tarfile.PAX_FORMAT) as tf:
        info = tarfile.TarInfo("example-repo-aa218f5/README.md")
        info.size = size
        tf.addfile(info, io.BytesIO(b"x" * size))
    return buf.getvalue(), gzip.compress(buf.getvalue(), mtime=0)


class DownloadTest(Connected):
    route = f"GET {BASE}/tarball/{SHA}"
    loader = f"codeload.github.com/{REPO}/legacy.tar.gz/{SHA}?token=abc"
    host = {"adapter": "host", "options": {"repo": REPO}}

    def setUp(self):
        super().setUp()
        tmp = tempfile.TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        self.dest = Path(tmp.name) / "base.tar"
        self.fake.on(self.route, Answer(302, headers={"Location": f"https://{self.loader}"}))

    def test_tarball_from_codeload_without_the_token(self):
        tar, packed = tar_gz()
        self.fake.on(f"GET {self.loader}", Answer(200, packed))
        got = self.ok("download_tarball", SHA, str(self.dest), 1_000_000, **self.host)
        self.assertEqual(got, {"path": str(self.dest), "sha": SHA, "received_bytes": len(packed),
                               "tar_bytes": len(tar), "sha256": hashlib.sha256(tar).hexdigest()})
        self.assertEqual(self.dest.read_bytes(), tar)
        self.assertNotIn("authorization", self.fake.seen[1].headers)

    def test_refused_downloads_leave_no_file(self):
        tar, packed = tar_gz()
        cases = {"bomb": (gzip.compress(b"\0" * 5_000_000), 100_000, "unpacked size is over the cap"),
                 "declared": (packed, 10, f"download is {len(packed)} bytes, over the cap of 10"),
                 "cut": (packed[:-4], 1_000_000, "the gzip stream is truncated"),
                 "trailing": (packed + b"junk", 1_000_000, "data follows the gzip stream"),
                 "two members": (packed + packed, 1_000_000, "data follows the gzip stream"),
                 "plain": (tar, 1_000_000, "not a valid gzip stream"),
                 "empty": (b"", 1_000_000, "the gzip stream is truncated"),
                 "reserved flag": (packed[:3] + b"\x20" + packed[4:], 1_000_000, "not a valid gzip stream"),
                 "not a tar": (gzip.compress(b"hello"), 1_000_000, "the tarball is not a tar file")}
        for name, (body, cap, says) in cases.items():
            self.fake.on(f"GET {self.loader}", Answer(200, body))
            with self.subTest(name):
                kind = "ShapeError" if name == "not a tar" else "HttpError"
                result = self.refused("download_tarball", SHA, str(self.dest), cap, kind=kind, says=says, **self.host)
                self.assertNotIn("abc", result["error"])
                self.assertFalse(self.dest.exists())

    def test_streamed_download_over_the_cap(self):
        self.fake.on(f"GET {self.loader}", Answer(200, tar_gz()[1], length=False))
        self.refused("download_tarball", SHA, str(self.dest), 10, says="download is over the cap", **self.host)

    def test_other_hosts_are_refused(self):
        for location in ("https://evil.example/a", f"http://{self.loader}"):
            self.fake.on(self.route, Answer(302, headers={"Location": location}))
            with self.subTest(location):
                self.refused("download_tarball", SHA, str(self.dest), 1000, **self.host)
        self.assertEqual(self.routes(), [self.route, self.route])

    def test_full_sha_only(self):
        self.refused("download_tarball", "aa218f5", str(self.dest), 1000, kind="ValueError", says="40-digit",
                     **self.host)

    def test_download_without_gunzip(self):
        self.fake.on(f"GET {GH}/raw", Answer(200, b"abcdef"))
        self.assertEqual(self.ok("download", "/raw", str(self.dest), 100, [], False), [6, 6])
        self.assertEqual(self.dest.read_bytes(), b"abcdef")


class TrackerTest(Connected):
    tracker = {"adapter": "tracker", "options": {"repo": REPO}}

    def call(self, *call, **kw):
        return self.ok(*call, **self.tracker, **kw)

    def test_issue(self):
        self.fake.on(f"POST {GH}/graphql", served("issue-graphql.json"))
        issue = self.call("get_issue", 7)
        self.assertEqual(issue, {
            "number": 7, "node_id": "I_kwDOAAAAAAAAAAc", "title": "Save a search",
            "body": "## Intent\n\nLet customers save a search, so they find it again faster.\n",
            "labels": ["enhancement", "factory:intent"], "state": "open",
            "author": {"id": "1003", "login": "carol", "kind": "User", "is_person": True},
            "created_at": "2026-12-01T09:00:00+00:00", "updated_at": "2026-12-02T10:00:00+00:00",
            "last_edited_at": None, "edit_count": 0, "key": None, "ticket_key": "7"})
        sent = json.loads(self.fake.seen[0].body)
        self.assertEqual(sent["variables"], {"owner": "example-org", "name": "example-repo", "number": 7})
        self.assertIn("userContentEdits(first: 1)", sent["query"])

    def test_edited_issue_and_refusals(self):
        self.fake.on(f"POST {GH}/graphql", served("issue-graphql-edited.json"))
        edited = self.ok("get_issue", 7, **self.tracker)
        self.assertIsNotNone(edited["last_edited_at"])
        self.assertEqual(edited["author"]["kind"], "Ghost")
        good = json.loads(fixture("issue-graphql.json"))
        for name, change, says in (
                ("number", lambda i: i.update(number=8), "issue.number differs"),
                ("state", lambda i: i.update(state="MERGED"), "neither OPEN nor CLOSED"),
                ("labels", lambda i: i["labels"]["pageInfo"].update(hasNextPage=True), "more than 100 labels"),
                ("title", lambda i: i.update(title=None), "unexpected response shape: issue.title is not a string"),
                ("time", lambda i: i.update(createdAt="2026-12-01 09:00"), "not a UTC timestamp")):
            bad = json.loads(json.dumps(good))
            change(bad["data"]["repository"]["issue"])
            self.fake.on(f"POST {GH}/graphql", doc(bad))
            with self.subTest(name):
                self.refused("get_issue", 7, kind="ShapeError", says=says, **self.tracker)
        self.fake.json(f"POST {GH}/graphql", {"data": {"repository": None}})
        self.refused("get_issue", 7, kind="NotFound", says="repository not found", **self.tracker)
        self.fake.json(f"POST {GH}/graphql", {"data": {"repository": {"issue": None}}})
        self.refused("get_issue", 7, kind="NotFound", says="issue 7 not found", **self.tracker)

    def test_bad_inputs_send_nothing(self):
        for call in (("get_issue", 0), ("get_issue", True), ("add_label", 7, "x" * 51), ("add_label", 7, "a\nb"),
                     ("add_comment", 7, ""), ("user_permission", "a b"),
                     ("team_membership", "o/x", "t", "alice")):
            with self.subTest(call):
                self.refused(*call, kind="ValueError", **self.tracker)
        for repo in ("x", "a/b/c", "a/..", ""):
            with self.subTest(repo):
                self.refused("get_issue", 1, kind="ValueError", says="owner/name", adapter="tracker",
                             options={"repo": repo})
        self.assertEqual(self.routes(), [])

    def test_comments_over_two_pages(self):
        self.fake.on(f"POST {GH}/graphql", served("comments-graphql-page1.json"),
                     served("comments-graphql-page2.json"))
        comments = self.call("list_comments", 7)
        self.assertEqual([c["id"] for c in comments], sorted(c["id"] for c in comments))
        self.assertIn(True, [c["edited"] for c in comments])
        self.assertIn(False, [c["edited"] for c in comments])
        self.assertIsNotNone(json.loads(self.fake.seen[1].body)["variables"]["after"])
        self.fake.on(f"POST {GH}/graphql", served("comments-graphql-page1.json"))
        self.refused("list_comments", 7, kind="ShapeError", says="more than 1 pages of comments",
                     adapter="tracker", options={"repo": REPO, "max_pages": 1})

    def test_label_events(self):
        next_url = f"{API}/repos/{REPO}/issues/7/timeline?per_page=100&page=2"
        self.fake.on(f"GET {BASE}/issues/7/timeline?per_page=100",
                     served("timeline-page1.json", headers={"Link": f'<{next_url}>; rel="next"'}))
        self.fake.on(f"GET {BASE}/issues/7/timeline?per_page=100&page=2", served("timeline-page2.json"))
        events = self.call("list_label_events", 7)
        self.assertEqual({e["action"] for e in events}, {"labeled", "unlabeled"})
        self.assertEqual([(e["created_at"], e["id"]) for e in events],
                         sorted((e["created_at"], e["id"]) for e in events))
        self.assertEqual(sorted(events[0]), ["action", "actor", "created_at", "id", "label", "node_id", "via_app"])

    def team(self, state="active", expect_id=None, user=None):
        self.fake.on(f"GET {ORG}", served("team.json"))
        self.fake.json(f"GET {ORG}/memberships/alice", {"state": state})
        if user is not None:
            self.fake.on(f"GET {GH}/users/alice", user)
        return self.call("team_membership", "example-org", "spec-approvers", "alice", expect_id)

    def test_team_membership(self):
        self.assertEqual(self.team(), {"org": "example-org", "team": "spec-approvers", "login": "alice",
                                       "answer": "yes", "state": "active", "detail": "active member"})
        self.assertEqual(self.team("pending")["answer"], "no")
        self.assertEqual(self.team("odd")["answer"], "cannot_tell")
        uid = str(json.loads(fixture("user.json"))["id"])
        self.assertEqual(self.team(expect_id=uid, user=served("user.json"))["answer"], "yes")
        other = self.team(expect_id="1", user=served("user.json"))
        self.assertEqual((other["answer"], other["detail"]),
                         ("cannot_tell", "the login names another account than expected"))
        gone = self.team(expect_id="1", user=served("error-not-found.json", 404))
        self.assertEqual(gone["detail"], "cannot read user alice (status 404)")

    def test_team_that_cannot_be_read(self):
        self.fake.on(f"GET {ORG}", served("team.json"))
        for status, name, answer, detail in ((404, "error-not-found.json", "no", "no membership"),
                                             (403, "error-forbidden.json", "cannot_tell",
                                              "access denied (status 403)")):
            self.fake.on(f"GET {ORG}/memberships/alice", served(name, status))
            with self.subTest(status):
                got = self.call("team_membership", "example-org", "spec-approvers", "alice")
                self.assertEqual((got["answer"], got["detail"]), (answer, detail))
        self.fake.on(f"GET {ORG}", served("error-not-found.json", 404))
        got = self.call("team_membership", "example-org", "spec-approvers", "alice")
        self.assertEqual((got["answer"], got["detail"]),
                         ("cannot_tell", "cannot read team example-org/spec-approvers (status 404)"))

    def test_user_permission(self):
        route = f"GET {BASE}/collaborators/alice/permission"
        for role, legacy, answer, detail in (
                ("triage", "read", "yes", "role triage"), ("admin", "admin", "yes", "role admin"),
                ("read", "read", "no", "role read"), ("", "none", "no", "role none"),
                ("boss", "write", "yes", "custom role boss on write"),
                ("boss", "read", "cannot_tell", "custom role boss: read or triage"),
                ("boss", "none", "no", "custom role boss with no access"),
                ("boss", "odd", "cannot_tell", "unknown permission odd")):
            self.fake.json(route, {"role_name": role, "permission": legacy,
                                   "user": {"login": "alice", "id": 5, "type": "User"}})
            with self.subTest(role=role, legacy=legacy):
                got = self.call("user_permission", "alice")
                self.assertEqual(got, {"login": "alice", "user_id": "5", "role": role, "permission": legacy,
                                       "at_least_triage": answer, "detail": detail})
        self.assertEqual(self.call("user_permission", "alice", "6")["at_least_triage"], "cannot_tell")
        self.fake.on(route, served("error-forbidden.json", 403))
        self.assertEqual(self.call("user_permission", "alice")["detail"], "status 403")
        self.fake.on(route, served("error-server.json", 500))
        self.refused("user_permission", "alice", status=500, **self.tracker)

    def test_bot_login_is_encoded(self):
        self.fake.on(f"GET {BASE}/collaborators/github-actions%5Bbot%5D/permission",
                     served("permission-read.json"))
        self.assertEqual(self.call("user_permission", "github-actions[bot]")["at_least_triage"], "no")

    def test_labels(self):
        self.fake.on(f"POST {BASE}/issues/7/labels", served("error-server.json", 502),
                     served("labels-after-add.json"))
        self.assertIn("factory:spec", self.call("add_label", 7, "factory:spec"))
        self.assertEqual(self.fake.seen[-1].body, b'{"labels": ["factory:spec"]}')
        self.fake.on(f"DELETE {BASE}/issues/7/labels/a%20b%2Fc%3A%3F", served("labels-after-remove.json"))
        self.assertIsInstance(self.call("remove_label", 7, "a b/c:?"), list)
        self.fake.on(f"DELETE {BASE}/issues/7/labels/x", served("error-not-found.json", 404))
        self.refused("remove_label", 7, "x", kind="NotFound", **self.tracker)

    def test_comment_is_posted_once(self):
        route = f"POST {BASE}/issues/7/comments"
        self.fake.on(route, served("comment-created.json", 201))
        made = self.call("add_comment", 7, "[AI] hi")
        self.assertIsNone(made["last_edited_at"])
        self.assertEqual(self.fake.seen[-1].body, b'{"body": "[AI] hi"}')
        self.fake.on(route, served("error-server.json", 502))
        self.refused("add_comment", 7, "again", status=502, **self.tracker)
        self.assertEqual(self.routes().count(route), 2)


class HostTest(Connected):
    host = {"adapter": "host", "options": {"repo": REPO}}

    def call(self, *call):
        return self.ok(*call, **self.host)

    def test_branch_head(self):
        self.fake.on(f"GET {BASE}/git/ref/heads/main", served("ref-main.json"))
        self.assertEqual(self.call("branch_head", "main")["name"], "main")
        self.fake.on(f"GET {BASE}/git/ref/heads/factory/spec/7", served("error-not-found.json", 404))
        self.assertIsNone(self.call("branch_head", "factory/spec/7"))
        self.fake.on(f"GET {BASE}/git/ref/heads/other", served("ref-main.json"))
        self.refused("branch_head", "other", kind="ShapeError", says="ref names another branch", **self.host)
        for name in ("../x", "a..b", "-a", ".a", "a/.b", "a.lock", "a b", ""):
            with self.subTest(name):
                self.refused("branch_head", name, kind="ValueError", says="not a branch name", **self.host)

    def test_default_branch_head(self):
        self.fake.on(f"GET {BASE}", served("repo.json"))
        self.fake.on(f"GET {BASE}/git/ref/heads/main", served("ref-main.json"))
        self.assertEqual(self.call("default_branch_head")["name"], "main")
        self.fake.on(f"GET {BASE}/git/ref/heads/main", served("error-not-found.json", 404))
        self.refused("default_branch_head", kind="NotFound", says="default branch main has no head", **self.host)

    def test_pulls(self):
        self.fake.on(f"GET {BASE}/pulls/12", served("pull.json"))
        pull = self.call("get_pull", 12)
        self.assertEqual((pull["state"], pull["merged"], pull["merged_at"]), ("open", False, None))
        self.fake.on(f"GET {BASE}/pulls/13", served("pull-merged.json"))
        self.assertTrue(self.call("get_pull", 13)["merged"])
        bad = json.loads(fixture("pull-merged.json"))
        bad["merged"] = False
        self.fake.on(f"GET {BASE}/pulls/14", doc(bad))
        self.refused("get_pull", 14, kind="ShapeError", says="disagree", **self.host)

    def test_pulls_for_head_drops_forks(self):
        query = urllib.parse.urlencode([("per_page", 100), ("head", "example-org:factory/7"),
                                        ("state", "all"), ("sort", "created"), ("direction", "asc")])
        self.fake.on(f"GET {BASE}/pulls?{query}", served("pulls-for-head.json"))
        pulls = self.call("list_pulls_for_head", "factory/7")
        self.assertEqual({p["head_repo"].lower() for p in pulls}, {REPO})
        self.assertLess(len(pulls), len(json.loads(fixture("pulls-for-head.json"))))

    def test_reviews(self):
        self.fake.on(f"GET {BASE}/pulls/12/reviews?per_page=100", served("reviews.json"))
        reviews = self.call("list_reviews", 12)
        self.assertEqual(sorted(reviews[0]), ["author", "commit_id", "id", "node_id", "state", "submitted_at"])

    def test_create_pull(self):
        self.fake.on(f"POST {BASE}/pulls", served("pull-created.json", 201))
        self.assertEqual(self.call("create_pull", "T", "B", "factory/spec/7", "main")["state"], "open")
        self.assertEqual(json.loads(self.fake.seen[0].body), {
            "title": "T", "body": "B", "head": "factory/spec/7", "base": "main", "draft": False,
            "maintainer_can_modify": False})
        self.refused("create_pull", "T", "B", "main", "main", kind="ValueError", says="differ", **self.host)
        self.refused("create_pull", " ", "B", "a", "main", kind="ValueError", says="title", **self.host)
        self.fake.on(f"POST {BASE}/pulls", served("error-server.json", 502))
        self.refused("create_pull", "T", "B", "a", "main", status=502, **self.host)
        self.assertEqual(len(self.routes()), 2)

    def test_status(self):
        route = f"POST {BASE}/statuses/{SHA}"
        self.fake.on(route, served("error-server.json", 502), served("status-created.json", 201))
        got = self.call("set_status", SHA, "success", "ok", "https://example.com/run")
        self.assertIn("creator", got)
        self.assertEqual(json.loads(self.fake.seen[-1].body), {
            "state": "success", "description": "ok", "context": "factory/check",
            "target_url": "https://example.com/run"})
        for call, says in ((("set_status", SHA, "green", "ok"), "is not a valid CommitState"),
                           (("set_status", SHA, "success", "x" * 141), "at most 140"),
                           (("set_status", SHA, "success", "ok", "http://x"), "must be https"),
                           (("set_status", "main", "success", "ok"), "40-digit")):
            with self.subTest(says):
                self.refused(*call, kind="ValueError", says=says, **self.host)
        self.refused("set_status", SHA, "success", "ok", kind="ValueError", says="status_context",
                     adapter="host", options={"repo": REPO, "status_context": " "})

    def test_pusher_is_open(self):
        result = self.one("commit_pusher", "main", SHA, **self.host)
        self.assertEqual(result, {"error": "crash", "kind": "crash"})


def person(uid="1-2", login="alice"):
    return {"id": uid, "login": login, "ringId": "r", "$type": "User"}


def issue_doc(value="factory:intent", body="## Intent\n\nGoal.", resolved=None):
    fields = [{"name": "State", "$type": "StateIssueCustomField", "value": {"name": "To do"}},
              {"name": "Factory", "$type": "SingleEnumIssueCustomField",
               "value": None if value is None else {"name": value}}]
    return {"id": "2-77", "idReadable": "AH-12", "summary": "Health", "description": body, "created": MS,
            "updated": MS + 5123, "resolved": resolved, "reporter": person(), "customFields": fields}


ISSUE_Q = urllib.parse.urlencode({"fields": "id,idReadable,summary,description,created,updated,resolved,"
                                            "reporter(id,login,ringId,$type),"
                                            "customFields(name,$type,value(name,$type))"})


def activities(fields: str, categories: str, skip: int = 0) -> str:
    query = urllib.parse.urlencode([("fields", fields), ("categories", categories), ("$skip", skip), ("$top", 100)])
    return f"GET {YT}/activities?{query}"


EDITS = activities("id,timestamp,author(id,login,ringId,$type)", "SummaryCategory,DescriptionCategory")
CHANGE_FIELDS = ("id,timestamp,author(id,login,ringId,$type),field(name,presentation,customField(name)),"
                 "added(name,$type),removed(name,$type)")
CHANGES = activities(CHANGE_FIELDS, "CustomFieldCategory")
COMMENT_FIELDS = "id,text,created,updated,deleted,author(id,login,ringId,$type)"
COMMENTS = f"GET {YT}/comments?" + urllib.parse.urlencode([("fields", COMMENT_FIELDS), ("$skip", 0), ("$top", 100)])


def change(aid, at, removed, added, author=None, field="Factory"):
    return {"id": aid, "timestamp": at, "author": author or person(), "field": {"presentation": field},
            "removed": [{"name": n} for n in removed], "added": [{"name": n} for n in added]}


class YouTrackTest(Connected):
    base = SITE
    token = "perm:FAKE.token.0123456789"

    def run_calls(self, *calls, **kw):
        kw.setdefault("adapter", "youtrack")
        kw.setdefault("options", {"state_field": "Factory", "bot_id": BOT})
        kw.setdefault("github", False)
        return super().run_calls(*calls, **kw)

    def test_issue(self):
        self.fake.json(f"GET {YT}?{ISSUE_Q}", issue_doc())
        self.fake.json(EDITS, [{"id": "a1", "timestamp": MS + 1000, "author": person()},
                               {"id": "a2", "timestamp": MS + 3001, "author": person()}])
        issue = self.ok("get_issue", "AH-12")
        self.assertEqual(issue, {
            "number": 12, "node_id": "2-77", "title": "Health", "body": "## Intent\n\nGoal.",
            "labels": ["factory:intent"], "state": "open",
            "author": {"id": "1-2", "login": "alice", "kind": "User", "is_person": True},
            "created_at": "2027-01-15T08:00:00+00:00", "updated_at": "2027-01-15T08:00:05.123000+00:00",
            "last_edited_at": "2027-01-15T08:00:03.001000+00:00", "edit_count": 2, "key": "AH-12",
            "ticket_key": "AH-12"})
        sent = self.fake.seen[0].headers
        self.assertEqual((sent["accept"], sent["authorization"]), ("application/json", f"Bearer {self.token}"))
        self.assertNotIn("x-github-api-version", sent)

    def test_empty_field_and_resolved(self):
        self.fake.json(f"GET {YT}?{ISSUE_Q}", issue_doc(None, None, resolved=MS))
        self.fake.json(EDITS, [])
        issue = self.ok("get_issue", "AH-12")
        self.assertEqual((issue["labels"], issue["body"], issue["last_edited_at"], issue["state"]),
                         ([], "", None, "closed"))

    def test_issue_refusals(self):
        missing = issue_doc()
        missing["customFields"] = missing["customFields"][:1]
        many = issue_doc()
        many["customFields"][1]["value"] = []
        for name, answer, says in (("field", missing, "has no field 'Factory'"),
                                   ("many", many, "more than one value"),
                                   ("key", issue_doc() | {"idReadable": "AH-13"}, "differs from the key"),
                                   ("time", issue_doc() | {"created": -1}, "not a time in milliseconds")):
            self.fake.json(f"GET {YT}?{ISSUE_Q}", answer)
            self.fake.json(EDITS, [])
            with self.subTest(name):
                self.refused("get_issue", "AH-12", kind="ShapeError", says=says)
        for bad in ("12", "AH-12/../x", "ah-12", "AH-0", "AH-12 "):
            with self.subTest(bad):
                self.refused("get_issue", bad, kind="ValueError", says="YouTrack key")

    def test_comments(self):
        self.fake.json(COMMENTS, [
            {"id": "4-2", "text": "[Human] ok", "created": MS + 2, "updated": None, "deleted": False,
             "author": person()},
            {"id": "4-1", "text": "x", "created": MS + 1, "updated": MS + 9, "author": person(BOT, "bot")},
            {"id": "4-3", "text": "gone", "created": MS + 3, "deleted": True, "author": person()},
            {"id": "4-4", "text": None, "created": MS + 4, "author": None},
            {"id": "4-5", "text": "y", "created": MS + 5, "author": {"id": "../x", "login": "a"}}])
        comments = self.ok("list_comments", "AH-12")
        self.assertEqual([(c["id"], c["edited"], c["author"]["kind"]) for c in comments],
                         [("4-1", True, "Bot"), ("4-2", False, "User"), ("4-4", False, "Ghost"),
                          ("4-5", False, "Other")])

    def test_field_history_as_label_events(self):
        self.fake.json(CHANGES, [
            change("c2", MS + 20, ["factory:intent"], ["factory:spec"], author=person(BOT, "bot")),
            change("x", MS + 11, ["To do"], ["In Progress"], field="State"),
            change("c1", MS + 10, [], ["factory:intent"])])
        events = self.ok("list_label_events", "AH-12")
        self.assertEqual([(e["id"], e["action"], e["label"], e["actor"]["kind"]) for e in events], [
            ("c1/added", "labeled", "factory:intent", "User"),
            ("c2/removed", "unlabeled", "factory:intent", "Bot"), ("c2/added", "labeled", "factory:spec", "Bot")])

    def test_pages(self):
        items = [change(f"c{i}", MS + i, [], ["v"]) for i in range(150)]
        self.fake.json(CHANGES, items[:100])
        self.fake.json(activities(CHANGE_FIELDS, "CustomFieldCategory", 100), items[100:])
        self.assertEqual(len(self.ok("list_label_events", "AH-12")), 150)
        self.fake.json(CHANGES, items[:100])
        self.refused("list_label_events", "AH-12", kind="ShapeError", says="more than 1 pages from",
                     options={"state_field": "Factory", "bot_id": BOT, "max_pages": 1})

    def test_no_teams_and_no_roles(self):
        out = self.run_calls(["team_membership", "o", "t", "a"], ["user_permission", "a"])
        self.assertEqual([r["ok"]["detail"] for r in out["results"]],
                         ["YouTrack has no GitHub teams", "YouTrack users hold no repo role"])
        self.assertEqual(self.routes(), [])

    def test_writes(self):
        self.fake.json(f"POST {YT}?fields=id", {"id": "2-77"})
        self.fake.json(f"GET {YT}?{ISSUE_Q}", issue_doc("factory:spec"))
        self.fake.json(EDITS, [])
        self.assertEqual(self.ok("add_label", "AH-12", "factory:spec"), ["factory:spec"])
        self.assertEqual(json.loads(self.fake.seen[0].body), {"customFields": [
            {"name": "Factory", "$type": "SingleEnumIssueCustomField", "value": {"name": "factory:spec"}}]})
        self.refused("remove_label", "AH-12", "factory:plan", kind="NotFound",
                     says="AH-12 does not hold factory:plan", status=404)
        self.fake.seen.clear()
        self.assertEqual(self.ok("remove_label", "AH-12", "factory:spec"), ["factory:spec"])
        posted = [s for s in self.fake.seen if s.route.startswith("POST")]
        self.assertIsNone(json.loads(posted[0].body)["customFields"][0]["value"])

    def test_comment_is_posted_once(self):
        route = f"POST {YT}/comments?" + urllib.parse.urlencode({"fields": COMMENT_FIELDS})
        self.fake.json(route, {"id": "4-9", "text": "[AI] hi", "created": MS, "author": person(BOT, "bot")})
        made = self.ok("add_comment", "AH-12", "[AI] hi")
        self.assertEqual((made["id"], made["author"]["kind"], made["updated_at"]),
                         ("4-9", "Bot", made["created_at"]))
        self.fake.on(route, Answer(503, b"{}"))
        self.refused("add_comment", "AH-12", "again", status=503)
        self.assertEqual(self.routes().count(route), 2)


class TrackerChoiceTest(unittest.TestCase):
    def ask(self, cfg, keys, token="t0ken"):
        answer = probe([{"op": "tracker_key", "config": cfg, "keys": keys, "token": token}])[0]
        self.assertIn("ok", answer, answer)
        return answer["ok"]

    def test_github(self):
        got = self.ask(slice_config(), ["7", "07", "AH-1", "7\n", "12345678901"])
        self.assertEqual(got["keys"][0], {"ok": 7})
        self.assertEqual({k.get("exit") for k in got["keys"][1:]}, {2})
        self.assertEqual(got["make"], {"ok": [API, True]})

    def test_youtrack(self):
        cfg = slice_config()
        cfg["tracker"] = {"type": "youtrack", "site": SITE, "bot_account_id": BOT,
                          "states": cfg["tracker"]["states"], "gate1_actors": "users:1-2"}
        cfg["key_pattern"] = "^AH-[0-9]+$"
        got = self.ask(cfg, ["AH-12", "XY-1", "12"])
        self.assertEqual(got["keys"][0], {"ok": "AH-12"})
        self.assertEqual(got["keys"][1], {"error": "key 'XY-1' does not match key_pattern", "kind": "FactoryExit",
                                          "exit": 2})
        self.assertEqual(got["make"], {"ok": [SITE, False]})

    def test_refusals(self):
        self.assertEqual(self.ask(slice_config(), [], token="")["make"],
                         {"error": "FACTORY_TRACKER_TOKEN must be set", "kind": "FactoryExit", "exit": 1})
        cfg = slice_config()
        cfg["tracker"]["type"] = "jira-cloud"
        got = self.ask(cfg, ["7"])
        self.assertEqual(got["keys"][0]["exit"], 4)
        self.assertIn("tracker type jira-cloud is not built yet", got["make"]["error"])


if __name__ == "__main__":
    unittest.main()
