"""`factory proxy` (12.5, spike S4): the model proxy of the agent job.

The agent container sits on an internal Docker network with no other way
out. This proxy is on that network and the outside one. It holds the real
model token; the harness holds only a placeholder. It forwards one thing:
`POST /v1/messages`, with a body that passes an allowlist. It forwards the
re-serialized body it checked, never the raw bytes, and streams the answer.

Refused: any other path or method; any credential but the placeholder; a
missing, bad or oversized Content-Length; duplicate JSON keys; top-level
fields outside the allowlist (`mcp_servers`, `container`, ...); server-side
tools (any tool with a `type` but `custom`); server-tool content blocks;
an image or document block whose source is not in the request (ADR-0044).
"""

from __future__ import annotations

import json
import re
import sys
import urllib.error
import urllib.request
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from typing import Any, Callable

PLACEHOLDER = "factory-proxy-placeholder"
UPSTREAM = "https://api.anthropic.com"
MAX_BODY = 20_000_000
TIMEOUT = 600

TOP_FIELDS = frozenset({
    "model", "max_tokens", "messages", "system", "tools", "tool_choice", "metadata", "stream", "thinking",
    "temperature", "top_p", "top_k", "stop_sequences", "context_management", "output_config",
})
TOOL_FIELDS = frozenset({"name", "description", "input_schema", "cache_control", "type"})
BLOCK_TYPES = frozenset({"text", "image", "document", "tool_use", "tool_result", "thinking", "redacted_thinking"})
MODEL_RE = re.compile(r"claude-[a-z0-9.-]{1,64}")
BETA_RE = re.compile(r"[a-z0-9-]{1,64}(,[a-z0-9-]{1,64}){0,31}")
VERSION_RE = re.compile(r"[0-9]{4}-[0-9]{2}-[0-9]{2}")


class Refused(Exception):
    def __init__(self, status: int, why: str):
        super().__init__(why)
        self.status, self.why = status, why


def _no_dup(pairs):
    out = {}
    for k, v in pairs:
        if k in out:
            raise ValueError(f"duplicate key {k!r}")
        out[k] = v
    return out


def _inline(block: dict, where: str) -> None:
    """The content of an image or document block is in the request itself
    (ADR-0044). The model API gets no address to fetch and no file to read."""
    refused = Refused(403, f"{where}.source: only inline sources are allowed")
    source = block.get("source")
    if not isinstance(source, dict):
        raise refused
    kind = source.get("type")
    if block["type"] == "document" and kind == "content":
        if set(source) != {"type", "content"}:
            raise refused
        content = source["content"]
        if isinstance(content, str):
            return
        if not isinstance(content, list) or \
                any(not isinstance(b, dict) or b.get("type") not in ("text", "image") for b in content):
            raise refused
        _blocks(content, f"{where}.source.content")
        return
    if kind != "base64" and not (block["type"] == "document" and kind == "text"):
        raise refused
    if set(source) != {"type", "media_type", "data"} or \
            not all(isinstance(source[k], str) for k in ("media_type", "data")):
        raise refused


def _blocks(content: Any, where: str) -> None:
    if isinstance(content, str):
        return
    if not isinstance(content, list):
        raise Refused(400, f"{where}: content must be a string or a list")
    for i, block in enumerate(content):
        if not isinstance(block, dict) or block.get("type") not in BLOCK_TYPES:
            kind = block.get("type") if isinstance(block, dict) else type(block).__name__
            raise Refused(403, f"{where}[{i}]: block type {kind!r} is not allowed")
        if block["type"] in ("image", "document"):
            _inline(block, f"{where}[{i}]")
        if block["type"] == "tool_result" and "content" in block:
            _blocks(block["content"], f"{where}[{i}].content")


def check_body(body: Any) -> None:
    """Raise Refused unless the body is a plain messages request."""
    if not isinstance(body, dict):
        raise Refused(400, "body must be a JSON object")
    extra = sorted(set(body) - TOP_FIELDS)
    if extra:
        raise Refused(403, f"top-level field {extra[0]!r} is not allowed")
    if not isinstance(body.get("model"), str) or not MODEL_RE.fullmatch(body["model"]):
        raise Refused(400, "model must name a Claude model")
    for i, tool in enumerate(body.get("tools") or []):
        if not isinstance(tool, dict) or set(tool) - TOOL_FIELDS:
            raise Refused(403, f"tools[{i}]: only name, description, input_schema and cache_control")
        if tool.get("type", "custom") != "custom":
            raise Refused(403, f"tools[{i}]: server-side tool {tool['type']!r}")
        if not isinstance(tool.get("name"), str):
            raise Refused(400, f"tools[{i}]: name missing")
    if body.get("tools") is not None and not isinstance(body["tools"], list):
        raise Refused(400, "tools must be a list")
    messages = body.get("messages")
    if not isinstance(messages, list):
        raise Refused(400, "messages must be a list")
    for i, m in enumerate(messages):
        if not isinstance(m, dict) or set(m) - {"role", "content"} or m.get("role") not in ("user", "assistant"):
            raise Refused(400, f"messages[{i}]: only role user or assistant, and content")
        _blocks(m.get("content"), f"messages[{i}].content")
    system = body.get("system")
    if system is not None:
        _blocks(system, "system")
    meta = body.get("metadata")
    if meta is not None and (not isinstance(meta, dict) or set(meta) - {"user_id"}):
        raise Refused(403, "metadata may hold user_id only")


def make_handler(token: str, upstream: str = UPSTREAM, opener=None, log: Callable[[str], None] = print):
    opener = opener or urllib.request.build_opener(urllib.request.ProxyHandler({}))

    class Handler(BaseHTTPRequestHandler):
        server_version = "factory-proxy"
        sys_version = ""

        def log_message(self, fmt, *args):  # no request lines with paths or headers in logs
            pass

        def _refuse(self, status: int, why: str) -> None:
            data = json.dumps({"type": "error", "error": {"type": "proxy_refused", "message": why}}).encode()
            self.send_response(status)
            self.send_header("content-type", "application/json")
            self.send_header("content-length", str(len(data)))
            self.end_headers()
            self.wfile.write(data)
            log(f"refused {status}: {why}")

        def do_GET(self):
            self._refuse(405, "only POST /v1/messages")

        do_PUT = do_DELETE = do_PATCH = do_HEAD = do_OPTIONS = do_GET

        def do_POST(self):
            try:
                self._forward()
            except Refused as exc:
                self._refuse(exc.status, exc.why)

        def _forward(self) -> None:
            path, _, query = self.path.partition("?")
            if path != "/v1/messages" or query not in ("", "beta=true"):
                raise Refused(403, "only POST /v1/messages")
            if self.headers.get("authorization") is not None or self.headers.get("x-api-key") != PLACEHOLDER:
                raise Refused(403, "only the placeholder credential is accepted")
            raw_len = self.headers.get("content-length", "")
            if not raw_len.isdigit() or int(raw_len) > MAX_BODY or self.headers.get("transfer-encoding"):
                raise Refused(411, "missing, bad or oversized content-length")
            try:
                body = json.loads(self.rfile.read(int(raw_len)), object_pairs_hook=_no_dup)
            except (ValueError, UnicodeDecodeError) as exc:
                raise Refused(400, f"body is not strict JSON: {exc}") from None
            check_body(body)
            version = self.headers.get("anthropic-version") or "2023-06-01"
            beta = self.headers.get("anthropic-beta")
            if not VERSION_RE.fullmatch(version) or (beta is not None and not BETA_RE.fullmatch(beta)):
                raise Refused(400, "bad anthropic-version or anthropic-beta header")

            req = urllib.request.Request(f"{upstream}/v1/messages" + (f"?{query}" if query else ""),
                                         data=json.dumps(body).encode(), method="POST")
            req.add_header("content-type", "application/json")
            req.add_header("anthropic-version", version)
            if beta:
                req.add_header("anthropic-beta", beta)
            req.add_header("x-api-key", token)
            try:
                resp = opener.open(req, timeout=TIMEOUT)
            except urllib.error.HTTPError as exc:
                resp = exc
            except (urllib.error.URLError, OSError) as exc:
                raise Refused(502, f"upstream unreachable: {type(exc).__name__}") from None
            with resp:
                status = resp.status if hasattr(resp, "status") else resp.code
                self.send_response(status)
                self.send_header("content-type", resp.headers.get("content-type", "application/json"))
                self.send_header("connection", "close")
                self.end_headers()
                while chunk := resp.read1(65536) if hasattr(resp, "read1") else resp.read(65536):
                    self.wfile.write(chunk)
                    self.wfile.flush()
            log(f"forwarded: upstream {status}")

    return Handler


def serve(token: str, host: str = "0.0.0.0", port: int = 8080, upstream: str = UPSTREAM) -> None:
    ThreadingHTTPServer((host, port), make_handler(token, upstream, log=lambda line: print(
        f"factory proxy: {line}", file=sys.stderr, flush=True))).serve_forever()
