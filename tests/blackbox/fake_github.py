"""A local stand-in for GitHub's API, as tracker and as code host.

Routes are `"GET /repos/o/r/issues/7"` or, for GraphQL, `"graphql issue"` and
`"graphql comments"`. Each serves a fixture file. Anything else gets a 404
and lands in `unknown`, so no test depends on an unnoticed miss.
"""

from __future__ import annotations

import json
import threading
from dataclasses import dataclass
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from pathlib import Path


@dataclass(frozen=True)
class Seen:
    route: str
    authorization: str | None
    body: bytes = b""


class FakeGitHub:
    def __init__(self, fixtures: Path):
        self.fixtures = fixtures
        self.routes: dict[str, tuple[int, bytes, dict[str, str]]] = {}
        self.seen: list[Seen] = []
        self.unknown: list[str] = []
        fake = self

        class Handler(BaseHTTPRequestHandler):
            def _serve(self):
                body = self.rfile.read(int(self.headers.get("Content-Length") or 0))
                route = f"{self.command} {self.path}"
                if route == "POST /graphql":
                    query = json.loads(body)["query"]
                    route = "graphql comments" if "comments(first" in query else "graphql issue"
                fake.seen.append(Seen(route, self.headers.get("Authorization"), body))
                # A route ending in `*` serves every route with that start.
                key = route if route in fake.routes else next(
                    (k for k in fake.routes if k.endswith("*") and route.startswith(k[:-1])), route)
                if key not in fake.routes:
                    fake.unknown.append(route)
                status, data, headers = fake.routes.get(key, (404, b'{"message": "Not Found"}', {}))
                self.send_response(status)
                self.send_header("Content-Type", "application/json")
                self.send_header("Content-Length", str(len(data)))
                for name, value in headers.items():
                    self.send_header(name, value)
                self.end_headers()
                self.wfile.write(data)

            do_GET = do_POST = do_PUT = do_PATCH = do_DELETE = _serve

            def log_message(self, *args):
                pass

        self.server = ThreadingHTTPServer(("127.0.0.1", 0), Handler)
        self.url = f"http://127.0.0.1:{self.server.server_address[1]}"
        self.thread = threading.Thread(target=self.server.serve_forever, kwargs={"poll_interval": 0.05},
                                       daemon=True)
        self.thread.start()

    def route(self, route: str, fixture: str, status: int = 200, headers: dict[str, str] | None = None) -> None:
        self.routes[route] = (status, (self.fixtures / fixture).read_bytes(), headers or {})

    def serve(self, route: str, data, status: int = 200) -> None:
        """An answer made by the test: bytes as they are, anything else as JSON."""
        self.routes[route] = (status, data if isinstance(data, bytes) else json.dumps(data).encode(), {})

    def close(self) -> None:
        self.server.shutdown()
        self.server.server_close()
        self.thread.join(timeout=5)
