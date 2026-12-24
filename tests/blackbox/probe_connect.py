"""Test-only probe op `connect`: run calls on one client or adapter.

The request names the adapter and a list of calls, `[method, *args]`. API calls
go to the local fake in `fake`. The answer holds one result per call, the log
lines and the waits. The Go twin is in `cmd/factory-probe`.
"""

from __future__ import annotations

import dataclasses
import urllib.error
import urllib.request
from datetime import datetime
from enum import Enum

from factory import config, http, trackers
from factory.adapters._parse import ShapeError
from factory.adapters.github_host import GitHubHost
from factory.adapters.github_tracker import GitHubTracker
from factory.adapters.youtrack_tracker import YouTrackTracker
from factory.exits import FactoryExit

EXTRA = ("ticket_key", "edited", "is_person")


class FakeTransport:
    """The real transport's rules, with `https://host/` sent to `<fake>/host/`."""

    def __init__(self, fake: str):
        self.fake = fake
        self.opener = urllib.request.build_opener(urllib.request.ProxyHandler({}), http._NoRedirect())

    def send(self, request):
        if not request.url.startswith("https://"):
            raise OSError("refused a URL that is not https")
        req = urllib.request.Request(f"{self.fake}/{request.url[8:]}", data=request.body,
                                     method=request.method, headers=dict(request.headers))
        try:
            return http._UrllibResponse(self.opener.open(req, timeout=request.timeout))
        except urllib.error.HTTPError as exc:
            return http._UrllibResponse(exc)


def plain(value):
    if dataclasses.is_dataclass(value):
        out = {f.name: plain(getattr(value, f.name)) for f in dataclasses.fields(value)}
        out.update({n: plain(getattr(value, n)) for n in EXTRA if hasattr(type(value), n)})
        return out
    if isinstance(value, Enum):
        return value.value
    if isinstance(value, datetime):
        return value.isoformat()
    if isinstance(value, (list, tuple)):
        return [plain(v) for v in value]
    if isinstance(value, dict):
        return {k: plain(v) for k, v in value.items()}
    return value


def problem(exc: Exception) -> dict:
    if isinstance(exc, ShapeError):
        kind = "ShapeError"
    elif isinstance(exc, (http.NotFound, http.AccessDenied, http.HttpError)):
        kind = type(exc).__name__
    elif isinstance(exc, FactoryExit):
        kind = "FactoryExit"
    elif isinstance(exc, ValueError):
        kind = "ValueError"
    else:
        return {"error": "crash", "kind": "crash"}
    out = {"error": str(exc), "kind": kind}
    if isinstance(exc, FactoryExit):
        out["exit"] = int(exc.code)
    if isinstance(exc, http.HttpError):
        out["status"] = exc.status
    return out


def client_call(client, name, args):
    if name == "get":
        return client.get(*args)
    if name == "request_json":
        method, path, options = args
        answer = client.request_json(method, path, **options)
        return {"status": answer.status, "data": answer.data}
    if name == "paginate":
        path, params, max_pages = args
        return client.paginate(path, params, max_pages=max_pages)
    if name == "graphql":
        return client.graphql(*args)
    if name == "download":
        path, dest, max_bytes, hosts, gunzip = args
        return list(client.download(path, dest, max_bytes=max_bytes, allowed_hosts=hosts, gunzip=gunzip))
    raise KeyError(name)


def connect(q):
    logs: list[str] = []
    sleeps: list[float] = []
    now = float(q.get("now", 1_800_000_000))
    out = {"results": [], "log": logs, "sleeps": sleeps}
    try:
        client = http.HttpClient(q["base"], q["token"], FakeTransport(q["fake"]), sleep=sleeps.append,
                                 log=logs.append, now=lambda: now, **q.get("client", {}))
        kind, options = q["adapter"], q.get("options", {})
        target = None
        if kind == "tracker":
            target = GitHubTracker(client, **options)
        elif kind == "host":
            target = GitHubHost(client, **options)
        elif kind == "youtrack":
            target = YouTrackTracker(client, options["state_field"], options["bot_id"],
                                     **({"max_pages": options["max_pages"]} if "max_pages" in options else {}))
    except Exception as exc:
        out["results"].append(problem(exc))
        return out
    for name, *args in q["calls"]:
        try:
            value = client_call(client, name, args) if target is None else getattr(target, name)(*args)
            out["results"].append({"ok": plain(value)})
        except Exception as exc:
            out["results"].append(problem(exc))
    return out


def tracker_key(q):
    """Which key a configured tracker accepts, and what its adapter is."""
    cfg, _ = config.effective(q["config"])
    out = []
    for key in q["keys"]:
        try:
            trackers.check_key(cfg, key)
            out.append({"ok": trackers.ref(cfg, key)})
        except FactoryExit as exc:
            out.append(problem(exc))
    try:
        tracker = trackers.make(cfg, q.get("token"))
        made = {"ok": [tracker.client.base_url, tracker.client.github]}
    except FactoryExit as exc:
        made = problem(exc)
    return {"keys": out, "make": made}
