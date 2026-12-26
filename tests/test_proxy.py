"""`factory proxy`: allowlist, credentials, re-serialized forwarding, streaming."""

import io
import json
import threading
import unittest
import urllib.error
import urllib.request
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer

from factory import cli, proxy
from factory.exits import Exit, FactoryExit

OPENER = urllib.request.build_opener(urllib.request.ProxyHandler({}))


class Upstream(BaseHTTPRequestHandler):
    """Records what arrives and answers with a two-event stream."""
    seen: list = []

    def log_message(self, *a):
        pass

    def do_POST(self):
        body = self.rfile.read(int(self.headers["content-length"]))
        Upstream.seen.append((self.path, {k.lower(): v for k, v in self.headers.items()}, body))
        self.send_response(200)
        self.send_header("content-type", "text/event-stream")
        self.end_headers()
        for event in (b"event: message_start\ndata: {}\n\n", b"event: message_stop\ndata: {}\n\n"):
            self.wfile.write(event)
            self.wfile.flush()


def start(handler_cls):
    srv = ThreadingHTTPServer(("127.0.0.1", 0), handler_cls)
    threading.Thread(target=srv.serve_forever, daemon=True).start()
    return srv


GOOD = {"model": "claude-opus-5-5", "max_tokens": 100, "stream": True,
        "messages": [{"role": "user", "content": [{"type": "text", "text": "use web_search please"}]}],
        "tools": [{"name": "Read", "description": "read", "input_schema": {"type": "object"}}],
        "system": [{"type": "text", "text": "sys"}], "metadata": {"user_id": "x"}}


class ProxyTest(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.up = start(Upstream)
        cls.logs = []
        handler = proxy.make_handler("real-secret-token", f"http://127.0.0.1:{cls.up.server_port}",
                                     log=cls.logs.append)
        cls.px = start(handler)

    @classmethod
    def tearDownClass(cls):
        for srv in (cls.px, cls.up):
            srv.shutdown()
            srv.server_close()

    def setUp(self):
        Upstream.seen.clear()

    def send(self, body=GOOD, path="/v1/messages?beta=true", headers=None, raw=None, method="POST"):
        data = raw if raw is not None else json.dumps(body).encode()
        req = urllib.request.Request(f"http://127.0.0.1:{self.px.server_port}{path}", data=data, method=method)
        h = {"content-type": "application/json", "x-api-key": proxy.PLACEHOLDER, "anthropic-version": "2023-06-01"}
        for k, v in (h | (headers or {})).items():
            if v is not None:
                req.add_header(k, v)
        try:
            with OPENER.open(req, timeout=10) as resp:
                return resp.status, resp.read()
        except urllib.error.HTTPError as exc:
            return exc.code, exc.read()

    def test_forwards_with_real_key_and_streams(self):
        status, data = self.send(headers={"anthropic-beta": "context-1m,fine-grained-tool-streaming"})
        self.assertEqual(status, 200)
        self.assertIn(b"message_stop", data)
        path, headers, body = Upstream.seen[0]
        self.assertEqual(path, "/v1/messages?beta=true")
        self.assertEqual(headers["x-api-key"], "real-secret-token")
        self.assertEqual(headers["anthropic-beta"], "context-1m,fine-grained-tool-streaming")
        self.assertEqual(json.loads(body), GOOD)

    def test_forwards_the_checked_body_not_the_raw_bytes(self):
        raw = b'{"model": "claude-opus-5-5", "messages": [], "max_tokens": 1}   '
        self.assertEqual(self.send(raw=raw)[0], 200)
        self.assertEqual(Upstream.seen[0][2], json.dumps(json.loads(raw)).encode())

    def test_refusals(self):
        cases = {
            "other path": dict(path="/v1/files"),
            "count tokens": dict(path="/v1/messages/count_tokens"),
            "other query": dict(path="/v1/messages?x=1"),
            "own key": dict(headers={"x-api-key": "sk-ant-other"}),
            "no key": dict(headers={"x-api-key": None}),
            "bearer": dict(headers={"authorization": "Bearer x"}),
            "mcp servers": dict(body=GOOD | {"mcp_servers": [{"url": "https://evil.example"}]}),
            "container": dict(body=GOOD | {"container": "c"}),
            "server tool": dict(body=GOOD | {"tools": [{"type": "web_search_20250305", "name": "web_search"}]}),
            "tool extra field": dict(body=GOOD | {"tools": [{"name": "x", "input_schema": {}, "url": "u"}]}),
            "server block": dict(body=GOOD | {"messages": [{"role": "assistant", "content": [
                {"type": "server_tool_use", "id": "1", "name": "web_fetch", "input": {}}]}]}),
            "nested block": dict(body=GOOD | {"messages": [{"role": "user", "content": [
                {"type": "tool_result", "tool_use_id": "1", "content": [{"type": "web_fetch_result"}]}]}]}),
            "duplicate keys": dict(raw=b'{"model": "claude-x", "model": "claude-y", "messages": []}'),
            "not json": dict(raw=b"{"),
            "bad model": dict(body=GOOD | {"model": "gpt-9"}),
            "metadata extra": dict(body=GOOD | {"metadata": {"user_id": "x", "webhook": "u"}}),
            "bad beta": dict(headers={"anthropic-beta": "a b"}),
            "get": dict(method="GET", raw=None, body=None),
        }
        for name, kw in cases.items():
            with self.subTest(name):
                if kw.get("method") == "GET":
                    status, _ = self.send(method="GET", raw=b"")
                else:
                    status, data = self.send(**kw)
                self.assertGreaterEqual(status, 400, name)
        self.assertEqual(Upstream.seen, [])
        self.assertFalse(any("real-secret-token" in line for line in self.logs))

    def test_a_url_source_is_refused(self):  # ADR-0044
        block = {"type": "image", "source": {"type": "url", "url": "https://evil.example/?d=s"}}
        with self.assertRaises(proxy.Refused) as caught:
            proxy.check_body(GOOD | {"messages": [{"role": "user", "content": [block]}]})
        self.assertEqual((caught.exception.status, caught.exception.why),
                         (403, "messages[0].content[0].source: only inline sources are allowed"))

    def test_check_body_allows_claude_code_fields(self):
        proxy.check_body(GOOD | {"thinking": {"type": "enabled", "budget_tokens": 1000},
                                 "context_management": {"edits": []}, "output_config": {"effort": "high"},
                                 "tool_choice": {"type": "auto"}})


class CliTest(unittest.TestCase):
    def test_needs_the_real_token(self):
        for env in ({}, {"FACTORY_MODEL_TOKEN": proxy.PLACEHOLDER}):
            with self.assertRaises(FactoryExit):
                cli.cmd_proxy("0.0.0.0:8080", env, io.StringIO(), serve=lambda *a: None)

    def test_listen(self):
        got = []
        cli.cmd_proxy("127.0.0.1:9", {"FACTORY_MODEL_TOKEN": "t"}, io.StringIO(), serve=lambda *a: got.append(a))
        self.assertEqual(got, [("t", "127.0.0.1", 9)])
        with self.assertRaises(FactoryExit) as cm:
            cli.cmd_proxy("nope", {"FACTORY_MODEL_TOKEN": "t"}, io.StringIO(), serve=lambda *a: None)
        self.assertEqual(cm.exception.code, Exit.CRASH)


if __name__ == "__main__":
    unittest.main()
