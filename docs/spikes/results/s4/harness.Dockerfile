FROM node:22-slim
RUN npm install -g @anthropic-ai/claude-code@2.1.353 >/dev/null 2>&1 && claude --version
RUN useradd -m agent
USER agent
WORKDIR /work
