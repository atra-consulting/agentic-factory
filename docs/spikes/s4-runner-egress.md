# S4: Runner Type and Egress Control

- **Status:** planned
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

Not run yet.
