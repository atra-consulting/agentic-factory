"""Port ticket #39: `factory proxy` against a fake model API."""

import http.client
import json
import socket
import subprocess
import threading
import time
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer

from .harness import NO_GITHUB, BlackBoxTest, redirectable_program

TOKEN = "sk-ant-FAKE-real-model-token"
PLACEHOLDER = "factory-proxy-placeholder"
GOOD = {"model": "claude-opus-5-5", "max_tokens": 100, "stream": True,
        "messages": [{"role": "user", "content": [{"type": "text", "text": "use web_search please é <>"}]}],
        "tools": [{"name": "Read", "description": "read", "input_schema": {"type": "object"}}],
        "system": [{"type": "text", "text": "sys"}], "metadata": {"user_id": "x"}}
EVENTS = b"event: message_start\ndata: {}\n\nevent: message_stop\ndata: {}\n\n"


class Upstream(ThreadingHTTPServer):
    daemon_threads = True

    def __init__(self):
        self.seen, self.status, self.extra = [], 200, {}
        outer = self

        class Handler(BaseHTTPRequestHandler):
            def log_message(self, *a):
                pass

            def do_POST(self):
                body = self.rfile.read(int(self.headers["content-length"]))
                outer.seen.append((self.path, {k.lower(): v for k, v in self.headers.items()}, body))
                self.send_response(outer.status)
                self.send_header("content-type", "text/event-stream")
                for name, value in outer.extra.items():
                    self.send_header(name, value)
                self.end_headers()
                self.wfile.write(EVENTS)

            do_GET = do_POST

        super().__init__(("127.0.0.1", 0), Handler)
        threading.Thread(target=self.serve_forever, daemon=True).start()


def free_port() -> int:
    with socket.socket() as s:
        s.bind(("127.0.0.1", 0))
        return s.getsockname()[1]


class ProxyTest(BlackBoxTest):
    def start_proxy(self, upstream: str | None = None) -> None:
        self.up = Upstream()
        self.addCleanup(self.up.server_close)
        self.addCleanup(self.up.shutdown)
        self.port = free_port()
        env = {"PATH": "/usr/bin:/bin", "HOME": str(self.home), "TMPDIR": str(self.tmp),
               "FACTORY_MODEL_TOKEN": TOKEN, "FACTORY_TEST_GITHUB": NO_GITHUB,
               "FACTORY_TEST_ANTHROPIC": upstream or f"http://127.0.0.1:{self.up.server_port}"}
        self.log = self.tmp / "proxy.log"
        with open(self.log, "wb") as log:
            proc = subprocess.Popen([*redirectable_program(), "proxy", "--listen", f"127.0.0.1:{self.port}"],
                                    cwd=self.tmp, env=env, stdin=subprocess.DEVNULL, stdout=log, stderr=log)
        self.addCleanup(proc.wait, 10)
        self.addCleanup(proc.kill)
        deadline = time.monotonic() + 30
        while True:
            try:
                socket.create_connection(("127.0.0.1", self.port), timeout=1).close()
                return
            except OSError:
                if proc.poll() is not None or time.monotonic() > deadline:
                    self.fail(f"the proxy did not start:\n{self.log.read_text()}")
                time.sleep(0.05)

    def send(self, body=GOOD, path="/v1/messages?beta=true", headers=None, raw=None, method="POST"):
        data = raw if raw is not None else json.dumps(body).encode()
        full = {"content-type": "application/json", "x-api-key": PLACEHOLDER, "anthropic-version": "2023-06-01",
                "content-length": str(len(data))} | (headers or {})
        conn = http.client.HTTPConnection("127.0.0.1", self.port, timeout=30)
        self.addCleanup(conn.close)
        conn.putrequest(method, path, skip_accept_encoding=True)
        for name, value in full.items():
            if value is not None:
                conn.putheader(name, value)
        conn.endheaders(data if data else None)
        resp = conn.getresponse()
        return resp.status, {k.lower(): v for k, v in resp.getheaders()}, resp.read()

    def test_forwards_the_checked_body_with_the_real_key(self):
        self.start_proxy()
        status, headers, data = self.send(headers={"anthropic-beta": "context-1m,fine-grained-tool-streaming"})
        self.assertEqual((status, data, headers["content-type"]), (200, EVENTS, "text/event-stream"))
        path, sent, body = self.up.seen[0]
        self.assertEqual(path, "/v1/messages?beta=true")
        self.assertEqual((sent["x-api-key"], sent["content-type"], sent["anthropic-version"], sent["anthropic-beta"]),
                         (TOKEN, "application/json", "2023-06-01", "context-1m,fine-grained-tool-streaming"))
        self.assertNotIn("authorization", sent)
        self.assertEqual(body, json.dumps(GOOD).encode())

    def test_reserializes_and_defaults(self):
        self.start_proxy()
        raw = (b'{ "model":"claude-x","messages":[],"max_tokens":1,"temperature":1.50,'
               b'"top_p":1e-7,"top_k":123456789012345678901234567890}   ')
        self.assertEqual(self.send(raw=raw, path="/v1/messages", headers={"anthropic-version": None})[0], 200)
        path, sent, body = self.up.seen[0]
        self.assertEqual((path, sent["anthropic-version"]), ("/v1/messages", "2023-06-01"))
        self.assertNotIn("anthropic-beta", sent)
        self.assertEqual(body, json.dumps(json.loads(raw)).encode())

    def test_leading_slashes_collapse_as_in_http_server(self):
        self.start_proxy()
        self.assertEqual(self.send(path="//v1/messages")[0], 200)
        self.assertEqual(self.up.seen[0][0], "/v1/messages")

    def test_options_for_the_whole_server_is_refused(self):
        self.start_proxy()
        with socket.create_connection(("127.0.0.1", self.port), timeout=10) as conn:
            conn.sendall(b"OPTIONS * HTTP/1.1\r\nHost: x\r\nConnection: close\r\n\r\n")
            self.assertIn(b" 405 ", conn.recv(200))

    def test_passes_an_upstream_error_on(self):
        self.start_proxy()
        self.up.status = 429
        status, _, data = self.send()
        self.assertEqual((status, data), (429, EVENTS))

    def test_unreachable_upstream(self):
        self.start_proxy("http://127.0.0.1:9")
        status, _, data = self.send()
        self.assertEqual(status, 502)
        self.assertIn(b"upstream unreachable", data)

    def test_only_inline_sources(self):
        """ADR-0044: an image or document block carries its own content."""
        self.start_proxy()
        b64 = {"type": "base64", "media_type": "image/png", "data": "AAAA"}
        text = {"type": "text", "media_type": "text/plain", "data": "x"}
        url = {"type": "url", "url": "https://evil.example/?d=secret"}

        def image(source):
            return {"type": "image", "source": source}

        def document(source):
            return {"type": "document", "source": source, "title": "t"}

        def body(block, **extra):
            return GOOD | {"messages": [{"role": "user", "content": [block]}]} | extra

        def result(block):
            return body({"type": "tool_result", "tool_use_id": "1", "content": [block]})

        good = [image(b64), document(b64), document(text), document({"type": "content", "content": "words"}),
                document({"type": "content", "content": [{"type": "text", "text": "t"}, image(b64)]})]
        for block in good:
            for sent in (body(block), result(block)):
                with self.subTest(sent=str(sent["messages"])[:90]):
                    self.assertEqual(self.send(body=sent)[0], 200)
        seen = len(self.up.seen)

        bad = [image(url), document(url), image({"type": "file", "file_id": "f"}), image(text), image(None),
               image("x"), {"type": "image"}, image({}), image({"type": ["base64"]}), image(b64 | {"url": "u"}),
               image({"type": "base64", "data": "AAAA"}), image(b64 | {"data": 1}), image(b64 | {"media_type": None}),
               document({"type": "content"}), document({"type": "content", "content": 1}),
               document({"type": "content", "content": ["x"]}), document({"type": "content", "content": "c", "url": "u"}),
               document({"type": "content", "content": [document(text)]}),
               document({"type": "content", "content": [image(url)]})]
        for block in bad:
            for sent in (body(block), result(block), GOOD | {"system": [block]}):
                with self.subTest(sent=str(sent)[-120:]):
                    status, _, data = self.send(body=sent)
                    self.assertEqual(status, 403)
                    self.assertIn(b"only inline sources are allowed", data)
        self.assertEqual(len(self.up.seen), seen)

    def test_refusals(self):
        self.start_proxy()

        def tools(value):
            return GOOD | {"tools": value}

        def messages(value):
            return GOOD | {"messages": value}

        cases = [
            (403, "only POST /v1/messages", dict(path="/v1/files")),
            (403, "only POST /v1/messages", dict(path="/v1/messages/count_tokens")),
            (403, "only POST /v1/messages", dict(path="/v1/messages?x=1")),
            (403, "only POST /v1/messages", dict(path="/v1/%6dessages")),
            (403, "only the placeholder credential is accepted", dict(headers={"x-api-key": "sk-ant-other"})),
            (403, "only the placeholder credential is accepted", dict(headers={"x-api-key": None})),
            (403, "only the placeholder credential is accepted", dict(headers={"authorization": "Bearer x"})),
            (403, "only the placeholder credential is accepted", dict(headers={"authorization": ""})),
            (411, "content-length", dict(headers={"content-length": None}, raw=b"")),
            (411, "content-length", dict(headers={"content-length": "20000001"}, raw=b"")),
            (403, "top-level field 'container' is not allowed",
             dict(body=GOOD | {"mcp_servers": [], "container": "c"})),
            (400, "model must name a Claude model", dict(body=GOOD | {"model": "gpt-9"})),
            (400, "model must name a Claude model", dict(body=GOOD | {"model": "claude-x\n"})),
            (400, "body must be a JSON object", dict(body=[1])),
            (403, "tools[0]: server-side tool 'web_search_20250305'",
             dict(body=tools([{"type": "web_search_20250305", "name": "web_search"}]))),
            (403, "tools[0]: server-side tool None", dict(body=tools([{"type": None, "name": "x"}]))),
            (403, "tools[0]: only name", dict(body=tools([{"name": "x", "url": "u"}]))),
            (403, "tools[0]: only name", dict(body=tools({"name": "x"}))),
            (403, "tools[0]: only name", dict(body=tools("x"))),
            (400, "tools[0]: name missing", dict(body=tools([{"description": "d"}]))),
            (400, "tools must be a list", dict(body=tools(""))),
            (400, "tools must be a list", dict(body=tools({}))),
            (400, "messages must be a list", dict(body=messages(None))),
            (400, "messages[0]: only role", dict(body=messages([{"role": "system", "content": "x"}]))),
            (400, "messages[0]: only role", dict(body=messages([{"role": "user", "content": "x", "id": 1}]))),
            (400, "messages[0].content: content must be", dict(body=messages([{"role": "user"}]))),
            (403, "messages[0].content[0]: block type 'server_tool_use' is not allowed",
             dict(body=messages([{"role": "assistant", "content": [{"type": "server_tool_use"}]}]))),
            (403, "messages[0].content[0].content[0]: block type 'web_fetch_result' is not allowed",
             dict(body=messages([{"role": "user", "content": [
                 {"type": "tool_result", "content": [{"type": "web_fetch_result"}]}]}]))),
            (403, "messages[0].content[0]: block type 'str' is not allowed",
             dict(body=messages([{"role": "user", "content": ["x"]}]))),
            (403, "system[0]: block type None is not allowed", dict(body=GOOD | {"system": [{}]})),
            (403, "metadata may hold user_id only", dict(body=GOOD | {"metadata": {"user_id": "x", "webhook": "u"}})),
            (403, "metadata may hold user_id only", dict(body=GOOD | {"metadata": []})),
            (400, "body is not strict JSON: duplicate key 'model'",
             dict(raw=b'{"model": "claude-x", "model": "claude-y", "messages": []}')),
            (400, "body is not strict JSON", dict(raw=b"{")),
            (400, "body is not strict JSON", dict(raw=b'{"a": "\xff"}')),
            (400, "bad anthropic-version", dict(headers={"anthropic-beta": "a b"})),
            (400, "bad anthropic-version", dict(headers={"anthropic-beta": ""})),
            (400, "bad anthropic-version", dict(headers={"anthropic-version": "latest"})),
            (405, "only POST /v1/messages", dict(method="GET", raw=b"", headers={"content-length": None})),
            (405, "only POST /v1/messages", dict(method="DELETE", raw=b"", headers={"content-length": None})),
        ]
        for status, why, kw in cases:
            with self.subTest(why=why, **{k: str(v)[:80] for k, v in kw.items()}):
                got, headers, data = self.send(**kw)
                self.assertEqual((got, headers["content-type"]), (status, "application/json"))
                error = json.loads(data)["error"]
                self.assertEqual(error["type"], "proxy_refused")
                self.assertIn(why, error["message"])
        self.assertEqual(self.up.seen, [])
        log = self.log.read_text()
        self.assertIn("factory proxy: refused 405: only POST /v1/messages", log)
        self.assertNotIn(TOKEN, log)

    def test_needs_the_real_token_and_a_listen_address(self):
        for env in ({}, {"FACTORY_MODEL_TOKEN": PLACEHOLDER}):
            result = self.factory("proxy", "--listen", "127.0.0.1:1", env=env)
            self.assertExit(result, 1)
            self.assertIn("FACTORY_MODEL_TOKEN must hold the real model token", result.err)
        for listen in ("nope", ":80", "127.0.0.1:", "127.0.0.1:http"):
            result = self.factory("proxy", "--listen", listen, env={"FACTORY_MODEL_TOKEN": TOKEN})
            self.assertExit(result, 1)
            self.assertIn("is not host:port", result.err)
