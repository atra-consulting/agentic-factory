# Implementation Plan: GH-37-GO-CONNECTIONS

## Business Summary
The new Go program learns to talk to GitHub and YouTrack, exactly as the old program does. The same tests judge both.

## Technical Summary
Port `factory/http.py`, `factory/adapters/*` and `factory/trackers.py` to `internal/httpclient`, `internal/adapters` and `internal/trackers`. New probe op `connect` in both probes drives a scripted fake API. Main risk: small differences between `urllib` and `net/http` (redirects, timeouts, gzip, error names, URL encoding).

## Test Command
`python3 -I -m unittest discover -s tests -t . && test -z "$(gofmt -l .)" && go vet ./... && go test ./...`, then the outside-in loop from `AGENTS.md` with `test_connections` added.

## Tasks
### 1. Outside-in Tests on Python
**Agent:** orchestrator (direct mode)
**Model:** session model; no coding agents in this repo

- [ ] `tests/blackbox/fake_api.py`: routes by `METHOD host/path?query`, queued answers, dropped connections, request log.
- [ ] `tests/blackbox/probe_connect.py`: op `connect` (client, GitHub tracker, GitHub host, YouTrack, tracker keys), with a test-only transport.
- [ ] `tests/blackbox/test_connections.py`: pass on Python.

### 2. Go Port
**Agent:** orchestrator (direct mode)
**Model:** session model; trust rules (token, hosts) need care

- [ ] `internal/httpclient`: transport, client, retries, redirects, caps, pagination, GraphQL, download, redaction.
- [ ] `internal/adapters`: types, strict parsing, GitHub tracker, GitHub host, YouTrack tracker.
- [ ] `internal/trackers`: key shapes, check, factory.
- [ ] `cmd/factory-probe`: op `connect`.

### 3. Unit Tests, Docs, CI
**Agent:** orchestrator (direct mode)
**Model:** session model

- [ ] Go unit tests from `test_http`, `test_github_tracker`, `test_github_host`, `test_youtrack_tracker`, reusing `tests/fixtures/github`.
- [ ] Real-transport tests on a local TLS server.
- [ ] CI, `AGENTS.md`, `README.md`, `docs/notes/go-port-choices.md`.

### 4. Verification
**Agent:** orchestrator (direct mode)
**Model:** session model

- [ ] All test commands green. All four release targets build.

## Tests
### Unit Tests / Integration Tests / Edge Cases
- [ ] Headers; token only to the base host; `__repr__`/errors never show it.
- [ ] Retries: 5xx, 429, rate-limit 403, Retry-After date, wait cap, wait budget, dropped connection, no retry of POST.
- [ ] Redirects: same host, foreign host, http, port, userinfo, loop, POST.
- [ ] Caps: declared and streamed size, gzip bomb, truncated gzip, trailing data, page cap.
- [ ] JSON: duplicate key, truncated, not UTF-8.
- [ ] Each adapter read and write, shape errors, bad inputs, CANNOT_TELL paths.
- [ ] No proxy, even with `HTTPS_PROXY` set.
