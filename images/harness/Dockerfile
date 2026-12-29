# The agent job's harness image (12.5, ADR-0060). Each project builds it with the
# factory's image workflow. At run time it has no network but the proxy.
FROM node:22-slim@sha256:c88745c2d38bc82ba20d2bdfdb18423b1d2b8968dbcfc6dbae140044ed14b31e
RUN apt-get update && apt-get install -y --no-install-recommends git ca-certificates \
 && rm -rf /var/lib/apt/lists/*
# Exact versions and a hash for every package (ADR-0016). No pipe-to-shell installer.
COPY package.json package-lock.json /opt/harness/
RUN cd /opt/harness && npm ci --omit=dev --no-audit --no-fund && npm cache clean --force \
 && ln -s /opt/harness/node_modules/.bin/claude /opt/harness/node_modules/.bin/openspec /usr/local/bin/
# No user of its own: the workflow runs it as the runner's UID with no capabilities.
RUN claude --version && openspec --version && git --version
WORKDIR /work
