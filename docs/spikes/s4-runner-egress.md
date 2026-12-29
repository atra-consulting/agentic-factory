# S4: Runner Type and Egress Control

- **Status:** done (2026-12-18), except a run with a real model key
- **Open questions:** OQ 25 (runner egress), OQ 64 (runner and egress for the first slice)
- **Blocks:** workflow and environments (build step 9); shell tool in build runs; attack test 22
- **ADRs to update:** ADR-0015 (egress control), ADR-0021 (native runner)

## Question

Can the agent job reach only the model endpoint, and the test job reach nothing? On which runner: GitHub-hosted or self-hosted? Where does the key-adding proxy run?

## Why It Matters

- The agent job holds the code (private data) and the ticket (untrusted content). Open egress adds the third part of the lethal trifecta [S-7512].
- The test job runs agent-written code next to the code, with network access, if nothing stops it.
- Until egress is closed, build runs get no shell tool (12.5). That makes the build phase weak.

## Options to Test

1. **GitHub-hosted runner plus a firewall inside the job.** The dev container firewall pattern [S-7509]: run the agent in a container with default-deny `iptables` and an allowlist for the model host.
2. **GitHub-hosted runner plus a proxy job.** A proxy runs as a service container. The agent container can reach only the proxy. The proxy adds the model key and allows inference paths only.
3. **Self-hosted runner** in a VM or cluster with egress rules set outside the job. The proxy runs next to it.

## Setup

- A test repo with Actions on. A test model key with a spend limit.
- A small proxy for the test. It forwards `POST /v1/messages` to the model host, adds the key, and rejects everything else.
- Claude Code pinned. Check that it accepts a base URL setting, so its calls go to the proxy.

## Steps

1. **Baseline.** On a hosted runner, from a job step, try `curl https://example.com`. Record that it works. This shows egress is open by default.
2. **Option 1.** In a container with the firewall rules, try `curl https://example.com` and a call to the model host. Record: first fails, second works. Also try DNS to an outside resolver.
3. **Harness through the proxy.** Point Claude Code at the proxy. Give it no model key. Run one headless prompt. Record that it works.
4. **Proxy refusals.** From the agent container, send a request with a second API key, a non-inference path, and a body with a server-side tool type. Record that the proxy refuses each.
5. **Test job.** In a container with no network, run the sample app's tests. Record that they pass when dependencies are in the image.
6. **Escape attempts.** From the agent container, try to reach the runner's metadata, the Docker socket, and the host network. Record results.
7. **Cost.** Record run time and Actions minutes for each option.
8. **Option 3.** Only if options 1 and 2 fail. Record what setup a project needs.

## Pass and Fail

- **Pass:** one option blocks all outside traffic from the agent and test jobs, except the proxy, on the runner type the slice uses. Steps 2 to 6 behave as expected.
- **Fail:** no hosted option holds. Then the slice needs a self-hosted runner, or ships with no shell tool in build runs.

## What Each Result Changes

- ADR-0015 records the chosen setup, the proxy rules and the tests that prove it.
- ADR-0021 records the runner type for the slice.
- If egress closes: build runs may get a shell tool with exact argv entries (10.3). Attack test 22 can pass.
- If it does not: `doctor` keeps flagging open egress, and the build phase stays without a shell tool.

## Result

**Pass for option 2:** GitHub-hosted runner, a Docker `--internal` network for the agent, and a proxy container on both networks. Throwaway repo `atra-consulting/factory-spike-egress`, branch `spike`, runs 50397525284 and 50398399455. Workflow and harness image: `results/s4/`. The throwaway Python proxy was removed with the Python code; it is in Git history (`git show e1d1ebd:docs/spikes/results/s4/proxy.py`).

The runner itself (step 1):
- Open egress: `example.com` 200, `api.anthropic.com` reachable. Cloud metadata answers (400).
- `/var/run/docker.sock` exists, and `sudo` needs no password.
- So the agent must never run on the runner itself. It runs in a container with no Docker socket.

Agent container on the internal network (step 2):
- No DNS (`SERVFAIL`), no direct IP (`1.1.1.1` fails), no metadata, no host gateway, no Docker socket.
- Through the proxy: `/v1/messages` was forwarded (upstream 401, since the spike had no key). Another path, an outside credential, an `mcp_servers` body and a `web_search` tool were refused (403).

Test container with `--network none` (step 3): the sample tests passed. Network calls failed.

Claude Code through the proxy (step 4, image with Claude Code 2.1.353 built with network, run without):
- `claude -p --bare` with `ANTHROPIC_BASE_URL=http://proxy:8080` and `ANTHROPIC_API_KEY=<placeholder>` sent its calls only to the proxy. The proxy replaced the placeholder.
- On the 401 it retried with backoff for over 3 minutes. Job timeouts must allow for that, or the adapter caps retries.
- Bare mode turned on `Bash`, `Edit` and `Read` by default. The adapter must always pass an explicit tool list.
- Requests go to `/v1/messages?beta=true` with top-level fields `context_management`, `max_tokens`, `messages`, `metadata`, `model`, `output_config`, `stream`, `system`, `thinking`, `tools`. The real proxy allowlist needs these.
- Installing Claude Code inside the internal network fails. It belongs in the image build.

Requirements for the real proxy (from this spike and its security review):
- Accept exactly one placeholder credential. Refuse any other `x-api-key` or `Authorization`.
- Refuse a missing, bad or oversized `Content-Length`. Refuse duplicate JSON keys.
- Check the body against an allowlist of top-level fields and tool shapes, not a word list.
- Forward the re-serialized body that was checked, never the raw bytes.

**Not done:** a full agent run with a real key through the proxy. Needs a test key as a proxy secret.

**What changes:** ADR-0015 records option 2. ADR-0021 records the hosted runner for the slice. Build runs may get a shell tool once the proxy is real, since the agent container has no egress.
