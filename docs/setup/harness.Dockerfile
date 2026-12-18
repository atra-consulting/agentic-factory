# The agent job's harness image (12.5). Build it with network, push it, and pin
# the pushed digest as harness_image. At run time it has no network but the proxy.
# Pin the base by digest too; this file names tags only to stay readable.
FROM node:22-slim
RUN apt-get update && apt-get install -y --no-install-recommends python3 git ca-certificates \
 && rm -rf /var/lib/apt/lists/*
# Exact versions only (ADR-0016, S1, S2). Check the OpenSpec package name against its release notes.
RUN npm install -g @anthropic-ai/claude-code@2.1.353 @fission-ai/openspec@2.0.0 \
 && claude --version && openspec --version
# No user of its own: the workflow runs it as the runner's UID with no capabilities.
WORKDIR /work
