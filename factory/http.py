"""JSON over HTTPS on urllib. Design 6.1, 11.4, 12.4.

The client holds all policy: https only, allowed hosts, retries, size caps,
redirects, token redaction. A `Transport` only moves bytes. It never follows
redirects and never retries, so tests inject a fake that serves fixtures.

Every failure raises `HttpError`, a `FactoryExit` with exit code 5. Callers
that must tell "not found" or "no access" apart catch `NotFound` or
`AccessDenied`, both subclasses, so an uncaught one still exits 5.
"""

from __future__ import annotations

import email.utils
import json
import os
import re
import ssl
import time
import urllib.error
import urllib.parse
import urllib.request
import zlib
from dataclasses import dataclass, field
from datetime import timezone
from typing import Any, BinaryIO, Callable, Iterable, Mapping, Protocol

from . import jsonio
from .exits import Exit, FactoryExit

DEFAULT_MAX_BYTES = 10 * 1024 * 1024     # JSON responses
DEFAULT_TIMEOUT = 30.0                   # seconds per attempt
DEFAULT_ATTEMPTS = 4                     # first try plus three retries
DEFAULT_MAX_WAIT = 60.0                  # longest single wait for Retry-After or a rate-limit reset
DEFAULT_WAIT_BUDGET = 120.0              # total waiting across retries of one call
DEFAULT_MAX_PAGES = 20
MAX_REDIRECTS = 3
CHUNK = 64 * 1024
USER_AGENT = "atra-agent-factory"
API_VERSION = "2022-11-28"

RETRY_STATUSES = frozenset({429, 500, 502, 503, 504})
IDEMPOTENT = frozenset({"GET", "HEAD", "PUT", "DELETE", "OPTIONS"})
_TOKEN_OK = re.compile(r"[\x21-\x7e]+")


# --- Errors -----------------------------------------------------------------


class HttpError(FactoryExit):
    """A transport failure. Exit 5. `status` is None when no response came."""

    def __init__(self, message: str, status: int | None = None):
        super().__init__(Exit.TRANSPORT, message)
        self.status = status


class NotFound(HttpError):
    """404 or 410: the resource does not exist, or the token cannot see it."""


class AccessDenied(HttpError):
    """403 that is not a rate limit: the token may not do this."""


# --- Transport --------------------------------------------------------------


@dataclass(frozen=True)
class Request:
    method: str
    url: str
    headers: tuple[tuple[str, str], ...] = field(repr=False)
    body: bytes | None = field(default=None, repr=False)
    timeout: float = DEFAULT_TIMEOUT

    def header(self, name: str) -> str | None:
        for k, v in self.headers:
            if k.lower() == name.lower():
                return v
        return None


class Response(Protocol):
    status: int
    headers: Mapping[str, str]   # lower-case names

    def read(self, n: int) -> bytes: ...

    def close(self) -> None: ...


class Transport(Protocol):
    def send(self, request: Request) -> Response:
        """Send one request. Return any status, 3xx included. Never follow a redirect.

        Raise OSError (or a subclass) when no response arrives.
        """
        ...


class _NoRedirect(urllib.request.HTTPRedirectHandler):
    def redirect_request(self, req, fp, code, msg, headers, newurl):  # noqa: D401
        return None   # urllib then raises HTTPError, which we turn into a response


class _UrllibResponse:
    def __init__(self, raw):
        self._raw = raw
        self.status = raw.status if hasattr(raw, "status") else raw.code
        merged: dict[str, str] = {}
        for k, v in raw.headers.items():
            key = k.lower()
            merged[key] = f"{merged[key]}, {v}" if key in merged else v
        self.headers = merged

    def read(self, n: int) -> bytes:
        return self._raw.read(n)

    def close(self) -> None:
        self._raw.close()


class UrllibTransport:
    """The real transport. No proxies, default TLS, no redirects, https only."""

    def __init__(self) -> None:
        context = ssl.create_default_context()
        self.opener = urllib.request.OpenerDirector()
        # ProxyHandler({}) means "no proxy". The design drops proxy variables (11.4).
        for handler in (urllib.request.ProxyHandler({}), urllib.request.HTTPSHandler(context=context),
                        urllib.request.HTTPDefaultErrorHandler(), _NoRedirect(),
                        urllib.request.HTTPErrorProcessor()):
            self.opener.add_handler(handler)

    def send(self, request: Request) -> Response:
        if urllib.parse.urlsplit(request.url).scheme != "https":
            raise OSError("refused a URL that is not https")
        req = urllib.request.Request(request.url, data=request.body, method=request.method)
        for k, v in request.headers:
            # Unredirected: never sent again, even if urllib were to follow a redirect.
            req.add_unredirected_header(k, v)
        try:
            raw = self.opener.open(req, timeout=request.timeout)
        except urllib.error.HTTPError as exc:
            return _UrllibResponse(exc)
        if raw is None:
            raise OSError("no handler for this URL")
        return _UrllibResponse(raw)


# --- Helpers ----------------------------------------------------------------


_PARAM_NAME = r'[^;,=\s"<>]+'
_QUOTED = r'"(?:[^"\\]|\\.)*"'


def parse_link_header(value: str | None) -> dict[str, str]:
    """`<url>; rel="next", <url>; rel="last"` to {"next": url, "last": url}."""
    out: dict[str, str] = {}
    if not value:
        return out
    # All well-formed parameter forms are read, so that none hides a `rel`. A
    # malformed header is read as far as it goes and can still end a list early.
    for part in re.finditer(rf'<([^<>]*)>((?:\s*;(?:\s*{_PARAM_NAME}(?:\s*=\s*(?:{_QUOTED}|[^;,\s]*))?)?)*)', value):
        url, params = part.group(1), part.group(2)
        for m in re.finditer(rf';\s*({_PARAM_NAME})\s*=\s*(?:({_QUOTED})|([^;,\s]+))', params):
            if m.group(1).lower() != "rel":
                continue
            for rel in (m.group(2)[1:-1] if m.group(2) else m.group(3)).split():
                out.setdefault(rel.lower(), url)
    return out


def _path_only(url: str) -> str:
    """Host and path, never the query: codeload URLs carry a token there."""
    parts = urllib.parse.urlsplit(url)
    return f"{parts.hostname or ''}{parts.path}"   # hostname: never user info


@dataclass(frozen=True)
class JsonResponse:
    status: int
    headers: Mapping[str, str]
    data: Any


# --- Client -----------------------------------------------------------------


class HttpClient:
    """One API base, one token. Sends the token only to the base host."""

    def __init__(self, base_url: str, token: str, transport: Transport | None = None, *,
                 max_bytes: int = DEFAULT_MAX_BYTES, timeout: float = DEFAULT_TIMEOUT,
                 attempts: int = DEFAULT_ATTEMPTS, max_wait: float = DEFAULT_MAX_WAIT,
                 wait_budget: float = DEFAULT_WAIT_BUDGET,
                 sleep: Callable[[float], None] = time.sleep, now: Callable[[], float] = time.time,
                 log: Callable[[str], None] | None = None, github: bool = True):
        """`github=False`: a plain JSON API (YouTrack). No GitHub media type or version header."""
        parts = urllib.parse.urlsplit(base_url)
        if parts.scheme != "https" or not parts.hostname or parts.query or parts.fragment:
            raise HttpError("the API base URL must be a plain https:// URL")
        if not isinstance(token, str) or not _TOKEN_OK.fullmatch(token):
            raise HttpError("the token is empty or holds characters a header cannot carry")
        self.base_url = base_url.rstrip("/")
        self.host = parts.hostname.lower()
        self._token = token
        self.transport = transport if transport is not None else UrllibTransport()
        self.max_bytes = max_bytes
        self.timeout = timeout
        self.attempts = max(1, attempts)
        self.max_wait = max_wait
        self.wait_budget = wait_budget
        self._sleep = sleep
        self._now = now
        self._log = log
        self.github = github
        self.json_accept = "application/vnd.github+json" if github else "application/json"

    def __repr__(self) -> str:
        return f"HttpClient({self.base_url!r})"

    # Redaction. Every message and log line passes through here.
    def redact(self, text: str) -> str:
        return text.replace(self._token, "[redacted]") if self._token else text

    def _emit(self, line: str) -> None:
        if self._log is not None:
            self._log(self.redact(line))

    def _fail(self, cls: type[HttpError], message: str, status: int | None = None) -> HttpError:
        return cls(self.redact(message), status)

    def url(self, path: str, params: Mapping[str, Any] | None = None) -> str:
        if not path.startswith("/") or path.startswith("//"):
            raise self._fail(HttpError, "an API path must start with a single /")
        url = self.base_url + path
        if params:
            url += "?" + urllib.parse.urlencode([(k, str(v)) for k, v in params.items()])
        return url

    def _check_url(self, url: str, allowed_hosts: Iterable[str]) -> str:
        try:
            parts = urllib.parse.urlsplit(url)
            port = parts.port
        except ValueError:
            raise self._fail(HttpError, "refused a malformed URL") from None
        host = (parts.hostname or "").lower()
        if parts.scheme != "https":
            raise self._fail(HttpError, f"refused a URL that is not https: {_path_only(url)}")
        if parts.username or parts.password or (port not in (None, 443)):
            raise self._fail(HttpError, f"refused a URL with credentials or a port: {host}")
        if host not in {h.lower() for h in allowed_hosts}:
            raise self._fail(HttpError, f"refused host {host}")
        return host

    def _headers(self, host: str, accept: str, has_body: bool) -> tuple[tuple[str, str], ...]:
        headers = [("Accept", accept), ("User-Agent", USER_AGENT), ("Accept-Encoding", "identity")]
        if self.github:
            headers.insert(2, ("X-GitHub-Api-Version", API_VERSION))
        if has_body:
            headers.append(("Content-Type", "application/json"))
        if host == self.host:
            headers.append(("Authorization", f"Bearer {self._token}"))
        return tuple(headers)

    # --- Waiting ---

    def _wait_for(self, resp: Response) -> float | None:
        """Seconds to wait before a retry, from Retry-After or rate-limit headers."""
        h = resp.headers
        retry_after = h.get("retry-after")
        if retry_after is not None:
            text = retry_after.strip()
            if text.isdigit():
                return float(int(text))
            try:
                when = email.utils.parsedate_to_datetime(text)
            except (TypeError, ValueError):
                return None
            if when.tzinfo is None:
                when = when.replace(tzinfo=timezone.utc)
            return max(0.0, when.timestamp() - self._now())
        if h.get("x-ratelimit-remaining", "").strip() == "0":
            reset = h.get("x-ratelimit-reset", "").strip()
            if reset.isdigit():
                return max(0.0, int(reset) - self._now()) + 1.0
        return None

    def _is_rate_limited(self, resp: Response) -> bool:
        if resp.status == 429:
            return True
        if resp.status != 403:
            return False
        h = resp.headers
        return "retry-after" in h or h.get("x-ratelimit-remaining", "").strip() == "0"

    # --- Core send loop ---

    def _send(self, method: str, url: str, body: bytes | None, accept: str, idempotent: bool,
              allowed_hosts: frozenset[str], timeout: float) -> Response:
        """Send with retries and redirects. Return a 2xx response; raise for anything else."""
        waited = 0.0
        hops = 0
        attempt = 0
        what = f"{method} {_path_only(url)}"
        while True:
            attempt += 1
            host = self._check_url(url, allowed_hosts)
            request = Request(method, url, self._headers(host, accept, body is not None), body, timeout)
            resp = None
            try:
                resp = self.transport.send(request)
            except (OSError, ValueError) as exc:
                # URLError, timeouts, TLS and connection errors are OSError.
                # Keep only the type name: the message may hold a URL or worse.
                reason = type(exc).__name__
            if resp is None:
                # Outside the except block, so no error chains the original exception.
                if idempotent and attempt < self.attempts:
                    delay = min(2.0 ** (attempt - 1), self.max_wait)
                    waited = self._pause(what, delay, waited, f"{reason}, no response")
                    continue
                raise self._fail(HttpError, f"{what}: no response ({reason}) after {attempt} attempt(s)")
            self._emit(f"{what} -> {resp.status} (attempt {attempt})")
            status = resp.status
            if 200 <= status < 300:
                return resp
            if status in (301, 302, 303, 307, 308):
                location = resp.headers.get("location")
                resp.close()
                hops += 1
                if not location or hops > MAX_REDIRECTS:
                    raise self._fail(HttpError, f"{what}: too many redirects or no Location", status)
                if method != "GET":
                    raise self._fail(HttpError, f"{what}: refused a redirect of a {method} request", status)
                new_url = urllib.parse.urljoin(url, location)
                self._check_url(new_url, allowed_hosts)
                url = new_url
                attempt = 0
                continue
            rate_limited = self._is_rate_limited(resp)
            retryable = rate_limited or (status in RETRY_STATUSES and idempotent)
            if retryable and attempt < self.attempts:
                delay = self._wait_for(resp)
                if delay is None:
                    delay = min(2.0 ** (attempt - 1), self.max_wait)
                if delay > self.max_wait:
                    resp.close()
                    raise self._fail(HttpError, f"{what}: rate limited; the server asks to wait {int(delay)} s, "
                                                f"more than the cap of {int(self.max_wait)} s", status)
                resp.close()
                waited = self._pause(what, delay, waited, f"status {status}")
                continue
            detail = self._error_detail(resp)
            if rate_limited:
                raise self._fail(HttpError, f"{what}: rate limited (status {status}){detail}", status)
            if status in (404, 410):
                raise self._fail(NotFound, f"{what}: not found (status {status}){detail}", status)
            if status == 403:
                raise self._fail(AccessDenied, f"{what}: access denied (status 403){detail}", status)
            raise self._fail(HttpError, f"{what}: status {status}{detail}", status)

    def _pause(self, what: str, delay: float, waited: float, why: str) -> float:
        if waited + delay > self.wait_budget:
            raise self._fail(HttpError, f"{what}: gave up after waiting {int(waited)} s ({why})")
        self._emit(f"{what}: {why}; retrying in {delay:.1f} s")
        self._sleep(delay)
        return waited + delay

    def _error_detail(self, resp: Response) -> str:
        """GitHub's `message` field, short and on one line. Data, never trusted."""
        try:
            raw = resp.read(4096)
        except OSError:
            raw = b""
        finally:
            resp.close()
        try:
            msg = jsonio.loads(raw.decode("utf-8", "replace")).get("message")
        except (ValueError, AttributeError):
            return ""
        if not isinstance(msg, str):
            return ""
        return f": {self._short(msg)}"

    def _short(self, message: str) -> str:
        """One line of at most 200 characters. Redacted before the cut: a cut token no longer matches."""
        return re.sub(r"[^\x20-\x7e]", "?", self.redact(message))[:200]

    # --- Reading ---

    def _read_capped(self, resp: Response, cap: int, what: str) -> bytes:
        try:
            length = resp.headers.get("content-length")
            if length is not None and length.strip().isdigit() and int(length) > cap:
                raise self._fail(HttpError, f"{what}: response is {int(length)} bytes, over the cap of {cap}")
            chunks: list[bytes] = []
            total = 0
            while True:
                try:
                    chunk = resp.read(CHUNK)
                except OSError as exc:
                    raise self._fail(HttpError, f"{what}: read failed ({type(exc).__name__})") from None
                if not chunk:
                    break
                total += len(chunk)
                if total > cap:
                    raise self._fail(HttpError, f"{what}: response is over the cap of {cap} bytes")
                chunks.append(chunk)
            return b"".join(chunks)
        finally:
            resp.close()

    def _decode_json(self, raw: bytes, what: str, status: int) -> Any:
        if not raw:
            return None
        try:
            text = raw.decode("utf-8")
        except UnicodeDecodeError:
            raise self._fail(HttpError, f"{what}: response is not UTF-8", status) from None
        try:
            return jsonio.loads(text)
        except jsonio.StrictJSONError as exc:
            raise self._fail(HttpError, f"{what}: {exc}", status) from None

    def request_json(self, method: str, path_or_url: str, *, params: Mapping[str, Any] | None = None,
                     body: Any = None, idempotent: bool | None = None,
                     max_bytes: int | None = None) -> JsonResponse:
        """One JSON call. `path_or_url` is a path on the base, or a full URL on the base host."""
        method = method.upper()
        url = path_or_url if path_or_url.startswith("https://") else self.url(path_or_url, params)
        data = None if body is None else json.dumps(body, ensure_ascii=False).encode("utf-8")
        if idempotent is None:
            idempotent = method in IDEMPOTENT
        resp = self._send(method, url, data, self.json_accept, idempotent,
                          frozenset({self.host}), self.timeout)
        what = f"{method} {_path_only(url)}"
        raw = self._read_capped(resp, max_bytes or self.max_bytes, what)
        return JsonResponse(resp.status, dict(resp.headers), self._decode_json(raw, what, resp.status))

    def get(self, path: str, params: Mapping[str, Any] | None = None) -> Any:
        return self.request_json("GET", path, params=params).data

    def paginate(self, path: str, params: Mapping[str, Any] | None = None, *,
                 max_pages: int = DEFAULT_MAX_PAGES) -> list[Any]:
        """Follow `Link: rel="next"`. More pages than `max_pages` fails; it never truncates."""
        query = {"per_page": 100, **(params or {})}
        url = self.url(path, query)
        items: list[Any] = []
        pages = 0
        while url:
            pages += 1
            if pages > max_pages:
                raise self._fail(HttpError, f"GET {_path_only(url)}: more than {max_pages} pages")
            resp = self.request_json("GET", url)
            page = resp.data
            if not isinstance(page, list):
                raise self._fail(HttpError, f"GET {_path_only(url)}: expected a list")
            items.extend(page)
            nxt = parse_link_header(resp.headers.get("link")).get("next")
            if nxt is not None:
                self._check_url(nxt, {self.host})
            url = nxt
        return items

    def graphql(self, query: str, variables: Mapping[str, Any]) -> Any:
        """A read-only GraphQL query. Returns `data`. Errors map to NotFound, AccessDenied or HttpError."""
        resp = self.request_json("POST", "/graphql", body={"query": query, "variables": dict(variables)},
                                 idempotent=True)
        payload = resp.data
        if not isinstance(payload, dict):
            raise self._fail(HttpError, "POST /graphql: expected an object")
        errors = payload.get("errors")
        if errors:
            types = {e["type"] for e in errors if isinstance(e, dict) and isinstance(e.get("type"), str)}
            first = errors[0].get("message") if isinstance(errors[0], dict) else None
            detail = self._short(first) if isinstance(first, str) else "error"
            if "NOT_FOUND" in types:
                raise self._fail(NotFound, f"POST /graphql: not found: {detail}")
            if "FORBIDDEN" in types:
                raise self._fail(AccessDenied, f"POST /graphql: access denied: {detail}")
            raise self._fail(HttpError, f"POST /graphql: {detail}")
        data = payload.get("data")
        if not isinstance(data, dict):
            raise self._fail(HttpError, "POST /graphql: no data")
        return data

    def download(self, path: str, dest: str | os.PathLike, *, max_bytes: int,
                 allowed_hosts: Iterable[str], gunzip: bool = False, timeout: float | None = None) -> tuple[int, int]:
        """Stream a GET to `dest`. Follow redirects only to `allowed_hosts`.

        The token goes only to the base host. With `gunzip`, the file holds the
        decompressed bytes, and both sizes are capped at `max_bytes`.
        Returns (bytes received, bytes written). A failure removes `dest`.
        """
        url = self.url(path)
        hosts = frozenset({self.host, *(h.lower() for h in allowed_hosts)})
        resp = self._send("GET", url, None, "application/vnd.github+json", True, hosts,
                          timeout if timeout is not None else max(self.timeout, 120.0))
        what = f"GET {_path_only(url)}"
        received = written = 0
        ok = False
        try:
            length = resp.headers.get("content-length")
            if length is not None and length.strip().isdigit() and int(length) > max_bytes:
                raise self._fail(HttpError, f"{what}: download is {int(length)} bytes, over the cap of {max_bytes}")
            inflater = zlib.decompressobj(wbits=31) if gunzip else None
            with open(dest, "wb") as out:
                while True:
                    try:
                        chunk = resp.read(CHUNK)
                    except OSError as exc:
                        raise self._fail(HttpError, f"{what}: read failed ({type(exc).__name__})") from None
                    if not chunk:
                        break
                    received += len(chunk)
                    if received > max_bytes:
                        raise self._fail(HttpError, f"{what}: download is over the cap of {max_bytes} bytes")
                    written += _write_chunk(out, chunk, inflater, max_bytes - written, self, what)
                if inflater is not None:
                    if not inflater.eof:
                        raise self._fail(HttpError, f"{what}: the gzip stream is truncated")
                    if inflater.unused_data:
                        raise self._fail(HttpError, f"{what}: data follows the gzip stream")
            ok = True
        finally:
            resp.close()
            if not ok:
                try:
                    os.unlink(dest)
                except OSError:
                    pass
        return received, written


def _write_chunk(out: BinaryIO, chunk: bytes, inflater, room: int, client: HttpClient, what: str) -> int:
    if inflater is None:
        out.write(chunk)
        return len(chunk)
    if inflater.eof:
        raise client._fail(HttpError, f"{what}: data follows the gzip stream")
    try:
        # max_length caps memory and output: a gzip bomb stops at room + 1 bytes.
        data = inflater.decompress(chunk, room + 1)
    except zlib.error:
        raise client._fail(HttpError, f"{what}: not a valid gzip stream") from None
    if len(data) > room or inflater.unconsumed_tail:
        raise client._fail(HttpError, f"{what}: unpacked size is over the cap")
    out.write(data)
    return len(data)


__all__ = ["AccessDenied", "HttpClient", "HttpError", "JsonResponse", "NotFound", "Request", "Response",
           "Transport", "UrllibTransport", "parse_link_header"]
