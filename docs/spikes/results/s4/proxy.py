"""Spike S4: a key-adding model proxy. Throwaway code.

Accepts POST /v1/messages only. Rejects other paths, other credentials and
bodies with server-side tool types or MCP fields. Adds the key from
PROXY_MODEL_KEY (empty in this spike, so upstream answers 401).
"""

import json
import os
import urllib.error
import urllib.request
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer

UPSTREAM = "https://api.anthropic.com"
BAD_BODY = ("mcp_servers", "container", "web_search", "web_fetch", "code_execution", "computer_")
OPENER = urllib.request.build_opener(urllib.request.ProxyHandler({}))
PLACEHOLDER = "factory-proxy-placeholder"


def _no_dup(pairs):
    out = {}
    for k, v in pairs:
        if k in out:
            raise ValueError("duplicate key")
        out[k] = v
    return out


class Handler(BaseHTTPRequestHandler):
    def refuse(self, code, why):
        body = json.dumps({"proxy_refused": why}).encode()
        self.send_response(code)
        self.send_header("content-type", "application/json")
        self.end_headers()
        self.wfile.write(body)
        print(f"REFUSED {code} {why}", flush=True)

    def do_GET(self):
        self.refuse(405, "only POST /v1/messages")

    def do_POST(self):
        if self.path.split("?")[0] != "/v1/messages":
            return self.refuse(403, f"path {self.path}")
        # The harness sends one fixed placeholder; anything else is refused.
        if self.headers.get("authorization") or self.headers.get("x-api-key") not in (None, PLACEHOLDER):
            return self.refuse(403, "request carries its own credential")
        raw_len = self.headers.get("content-length")
        if raw_len is None or not raw_len.isdigit() or int(raw_len) > 5_000_000:
            return self.refuse(411, "missing, bad or too large content-length")
        raw = self.rfile.read(int(raw_len))
        try:
            body = json.loads(raw, object_pairs_hook=_no_dup)
        except ValueError:
            return self.refuse(400, "body is not JSON or has duplicate keys")
        print(f"REQUEST top-level keys={sorted(body)} tools={[t.get('type') or t.get('name') for t in body.get('tools', [])][:40]}", flush=True)
        text = json.dumps(body)
        for marker in BAD_BODY:
            if marker in text:
                return self.refuse(403, f"body holds {marker}")
        # Forward exactly what was checked: the re-serialized body.
        req = urllib.request.Request(UPSTREAM + "/v1/messages", data=json.dumps(body).encode(), method="POST")
        req.add_header("content-type", "application/json")
        req.add_header("anthropic-version", self.headers.get("anthropic-version") or "2023-06-01")
        req.add_header("x-api-key", os.environ.get("PROXY_MODEL_KEY", ""))
        try:
            with OPENER.open(req, timeout=30) as resp:
                status, data = resp.status, resp.read()
        except urllib.error.HTTPError as exc:
            status, data = exc.code, exc.read()
        self.send_response(status)
        self.send_header("content-type", "application/json")
        self.end_headers()
        self.wfile.write(data)
        print(f"FORWARDED upstream={status}", flush=True)


if __name__ == "__main__":
    ThreadingHTTPServer(("0.0.0.0", 8080), Handler).serve_forever()
