# ADR-0015: Egress Control for Agent and Test Jobs

- **Status:** Proposed
- **Date:** 2026-12-18
- **Design source:** `docs/factory/02b-slice-runtime.md`, sections 12.5, 12.11 and 11.3
- **First slice:** later (go-live item). The first slice has no egress control yet.
- **Note:** the Spike Results below add egress control to the slice. Go-live still needs the full decision.

## Context

The "lethal trifecta" is private data, untrusted content and external communication [S-7512]. It comes from a practitioner blog post (June 16, 2025), not vendor docs. In the agent step, private data (the code) and untrusted content (the ticket) are always present. So the design removes the third part. On hosted runners it is not removed. Shell commands can reach the network, and runner egress limits are not in records. The test step runs agent-written code next to the private code, with network access.

## Decision

We require default-deny egress for the agent and test jobs before go-live.

- The agent may reach only the model endpoint. Tests reach nothing. Dependencies install at image build.
- Mechanism: the dev container firewall pattern [S-7509], or a self-hosted runner with restricted egress.
- An egress proxy adds the factory's model key. It rejects requests with other credentials and paths other than inference. It inspects the body and rejects server-side tool types and MCP-server or container fields. Such fields are not in records. Pattern: Claude cloud sessions keep the GitHub token in a proxy outside the sandbox [S-7509].
- Project jobs on `factory/*` and `factory-local/*` run on the same restricted runner, or wait for a person to approve (12.11).
- Posted text is a channel too. Comments reject links, code fences, HTML comments, hidden link definitions and invisible characters. A copy detector rejects 40 or more characters that occur in `base.tar` and not in the ticket (ADR-0017).
- While egress is open:
  - `doctor` flags it. Attack test 22 fails.
  - Build runs get no shell tool. Spec and plan runs get only exact-argv entries with the pre-assigned change name.
  - The core refuses all prefix allowlist entries (9.1). Pre-test (internal): `shell(uv:*)` allowed any Python.
- Attack test 22 passes when a connection to another host, another credential or a non-inference path fails or is rejected.

## Consequences

- The slice is not go-live. It runs with these limits and without egress control.
- The model endpoint remains a channel, for example through another API key. The proxy narrows it.
- The runner type decides the effort. Hosted runners may not offer this. A self-hosted runner is still the host's runner product.
- Builders must not assume the proxy exists. They build the shell restrictions first.
- Whether each harness accepts a key-injecting proxy is not in records.

## Open Questions

- `OQ 25`: can any core-set runner restrict the agent and test steps without self-hosting? Can each harness use a key-injecting proxy, and where does it run?
- `OQ 64`: hosted or self-hosted runner for the first slice, the proxy technology and where it runs.

## Spike Results (2026-12-18)

Spike S4 tested the hosted GitHub runner:

- The runner has open egress, a Docker socket and passwordless `sudo`. So the agent never runs on the runner itself.
- The agent runs in a container on a Docker `--internal` network. It had no DNS, no direct IP, no metadata and no Docker socket. Its only route out was a proxy container on both networks.
- The proxy accepted one placeholder key, added the real one, and refused other paths, other credentials, MCP fields and server-side tools.
- The test job runs in a container with `--network none`. Tests passed with dependencies in the image.
- Real-proxy rules: an allowlist of top-level fields and tool shapes, strict `Content-Length`, no duplicate JSON keys, and the checked body re-serialized before forwarding.

Decision for the slice: hosted runner, internal Docker network, proxy container. Not yet run with a real key.
