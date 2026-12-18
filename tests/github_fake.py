"""A fake HTTP transport that serves fixture files. No network, no urllib."""

from __future__ import annotations

import io
import json
from dataclasses import dataclass, field
from typing import Callable

from factory.http import HttpClient, Request

from .helpers import FIXTURES

GITHUB = FIXTURES / "github"
API = "https://api.github.com"
REPO = "example-org/example-repo"
BASE = f"{API}/repos/{REPO}"
TOKEN = "ghs_FAKEtoken0123456789abcdefSECRET"


def fixture(name: str) -> bytes:
    return (GITHUB / name).read_bytes()


@dataclass
class FakeResponse:
    status: int
    body: bytes = b""
    headers: dict[str, str] = field(default_factory=dict)
    fail_read: bool = False

    def __post_init__(self):
        self.headers = {k.lower(): v for k, v in self.headers.items()}
        self._stream = io.BytesIO(self.body)
        self.closed = False

    def read(self, n: int) -> bytes:
        if self.fail_read:
            raise ConnectionResetError("reset")
        return self._stream.read(n)

    def close(self) -> None:
        self.closed = True


def ok(name: str, status: int = 200, headers: dict[str, str] | None = None) -> FakeResponse:
    return FakeResponse(status, fixture(name), headers or {})


def error(status: int, name: str = "error-not-found.json", headers: dict[str, str] | None = None) -> FakeResponse:
    return FakeResponse(status, fixture(name), headers or {})


class FakeTransport:
    """Routes (method, url) or a body match to a queue of responses."""

    def __init__(self):
        self.routes: list[tuple[str, str, Callable[[bytes], bool] | None, list]] = []
        self.requests: list[Request] = []

    def add(self, method: str, url: str, *responses, body_has: str | None = None) -> "FakeTransport":
        match = (lambda b, s=body_has: s.encode() in (b or b"")) if body_has else None
        self.routes.append((method, url, match, list(responses)))
        return self

    def send(self, request: Request):
        self.requests.append(request)
        for method, url, match, queue in self.routes:
            if method == request.method and url == request.url and (match is None or match(request.body)):
                if not queue:
                    raise AssertionError(f"no more responses for {method} {url}")
                item = queue.pop(0)
                if isinstance(item, BaseException):
                    raise item
                return item
        raise AssertionError(f"unexpected request {request.method} {request.url}")

    def bodies(self) -> list[dict]:
        return [json.loads(r.body) for r in self.requests if r.body]


def client(transport: FakeTransport, **kw) -> tuple[HttpClient, list[str], list[float]]:
    logs: list[str] = []
    sleeps: list[float] = []
    kw.setdefault("now", lambda: 1_800_000_000.0)
    c = HttpClient(API, TOKEN, transport, sleep=sleeps.append, log=logs.append, **kw)
    return c, logs, sleeps
