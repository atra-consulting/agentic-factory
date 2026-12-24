"""A scripted local stand-in for every API host the factory talks to.

A route is `"GET api.github.com/repos/o/r"`: method, host, path and query.
Each route holds a queue of answers; the last one repeats. Anything else gets
a 404 and lands in `unknown`. The test probes send `https://host/path` to
`<fake>/host/path`.
"""

from __future__ import annotations

import json
import threading
from dataclasses import dataclass, field
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer


@dataclass(frozen=True)
class Answer:
    status: int = 200
    body: bytes = b""
    headers: dict[str, str] = field(default_factory=dict)
    drop: bool = False   # close the connection without any response
    length: bool = True  # send Content-Length


@dataclass(frozen=True)
class Seen:
    route: str
    headers: dict[str, str]   # lower-case names
    body: bytes


class FakeApi:
    def __init__(self):
        self.routes: dict[str, list[Answer]] = {}
        self.seen: list[Seen] = []
        self.unknown: list[str] = []
        fake = self

        class Handler(BaseHTTPRequestHandler):
            def _serve(self):
                body = self.rfile.read(int(self.headers.get("Content-Length") or 0))
                route = f"{self.command} {self.path[1:]}"
                fake.seen.append(Seen(route, {k.lower(): v for k, v in self.headers.items()}, body))
                queue = fake.routes.get(route)
                if queue is None:
                    fake.unknown.append(route)
                    answer = Answer(404, b'{"message": "Not Found"}')
                else:
                    answer = queue.pop(0) if len(queue) > 1 else queue[0]
                if answer.drop:
                    self.close_connection = True
                    return
                self.send_response(answer.status)
                if answer.length:
                    self.send_header("Content-Length", str(len(answer.body)))
                for name, value in answer.headers.items():
                    self.send_header(name, value)
                self.end_headers()
                try:
                    self.wfile.write(answer.body)
                except OSError:
                    pass   # the program stopped reading at a cap

            do_GET = do_POST = do_PUT = do_PATCH = do_DELETE = _serve

            def log_message(self, *args):
                pass

        self.server = ThreadingHTTPServer(("127.0.0.1", 0), Handler)
        self.url = f"http://127.0.0.1:{self.server.server_address[1]}"
        self.thread = threading.Thread(target=self.server.serve_forever, kwargs={"poll_interval": 0.05},
                                       daemon=True)
        self.thread.start()

    def on(self, route: str, *answers: Answer) -> "FakeApi":
        self.routes[route] = list(answers)
        return self

    def json(self, route: str, doc, status: int = 200, headers: dict[str, str] | None = None) -> "FakeApi":
        return self.on(route, Answer(status, json.dumps(doc).encode(), headers or {}))

    def close(self) -> None:
        self.server.shutdown()
        self.server.server_close()
        self.thread.join(timeout=5)
