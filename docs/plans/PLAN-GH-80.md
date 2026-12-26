# Implementation Plan: GH-80

ADR-0044 is the specification.

**Agent:** direct · **Model:** n/a

1. `factory/proxy.py` and `internal/proxy/proxy.go`: check the source of each `image` and `document` block. One message for every refusal, status 403.
2. Tests in `tests/test_proxy.py` and `tests/blackbox/test_proxy.py`: each allowed source, each refused one, nested in `tool_result`, `content` sources and `system`.
3. Set ADR-0044 to `Accepted`.
