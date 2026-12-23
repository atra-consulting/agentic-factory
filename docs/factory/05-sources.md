# Sources

Part of the atra Agentic Factory design. Start at the [index](00-index.md).

One source list for the whole design.

## Sources

Quote-checked records in the Almanach repo, `records/`. Vendor docs unless noted.

| ID | Description |
|---|---|
| S-0001 | GitHub Spec Kit repository: license, runtime, install, `bug` extension |
| S-0007 | Spec Kit integrations list and install command |
| S-0008 | Spec Kit installation and init docs: runtime, brownfield non-interactive init, scripts, commands |
| S-0017 | OpenSpec repository: license, Node requirement, install, artifacts, commands |
| S-0024 | OpenSpec installation doc: standalone and package-manager installs |
| S-0026 | OpenSpec on existing projects: `openspec/` folder |
| S-0028 | OpenSpec change folders |
| S-0029 | OpenSpec supported assistants, command flow, archive folder |
| S-0034 | BMad Method: license, runtime, install command |
| S-0039 | BMad skills across agents |
| S-0040 | BMad installation requirements |
| S-0043 | BMad agent support and installer |
| S-0057 | AWS AI-DLC artifact folders |
| S-0058 | AWS AI-DLC install and `aidlc/` workspace |
| S-0156 | BMad docs on writing project context for agents |
| S-0281 | BMad docs: style rules belong in tools |
| S-0296 | AWS AI-DLC docs: Kiro hooks folder |
| S-5045 | Claude Code memory docs: instruction files, `AGENTS.md`, size |
| S-5049 | Claude Code GitLab CI/CD: beta, `@claude` trigger, MR approvals, permissions |
| S-5074 | Codex instruction files: order, fallback names, size limit |
| S-5076 | Codex GitLab MR code review |
| S-5103 | Cursor GitLab integration |
| S-5104 | Cursor Cloud Agents for Bitbucket Cloud: public beta, PR attribution |
| S-5133 | Antigravity rules files |
| S-7112 | Bitbucket Pipelines REST: trigger a custom pipeline with variables |
| S-7113 | Atlassian Developer Community forum post on Pipelines API variable limits (forum, unverified) |
| S-7114 | Bitbucket Pipelines variables and secrets: precedence, access, secured variables |
| S-7119 | Bitbucket Pipelines limitations: minutes, steps, IPv4 |
| S-7120 | Jira Automation: Send web request not available in Atlassian Government environments |
| S-7121 | Jira Automation: Send web request payload example and Government restriction |
| S-7122 | Jira Data Center web request with Bearer PAT |
| S-7123 | Jira Cloud REST: issue comments |
| S-7124 | Jira Cloud REST: issue transitions and scopes |
| S-7239 | Atlassian Rovo MCP Jira tools |
| S-7241 | Claude blog: steering Claude Code, `CLAUDE.md` size |
| S-7309 | Spec Kitty releases: `.kittify/` |
| S-7463 | Claude Code headless and CLI reference: `-p`, permissions, exit codes, CI |
| S-7464 | Copilot CLI programmatic reference: flags, tokens, install |
| S-7465 | Copilot CLI tool permissions |
| S-7466 | Codex non-interactive mode, CI action, key handling, autofix example |
| S-7471 | Codex sandbox and approvals |
| S-7472 | Gemini CLI trusted folders (replaced banner) |
| S-7473 | OpenCode CLI `run` |
| S-7474 | Gemini CLI headless mode (replaced banner) |
| S-7475 | OpenCode permissions and policies |
| S-7477 | Cursor CLI headless and permissions |
| S-7481 | Cursor CLI parameters |
| S-7483 | GitHub Copilot cloud agent: plans, availability, entry points |
| S-7485 | Jira coding-agent automation (beta) requirements and triggers |
| S-7486 | Atlassian blog on coding agents in Jira (vendor marketing, July 29, 2026) |
| S-7487 | Jira Cloud webhooks: events, signature, retries, dedupe header |
| S-7490 | GitHub webhook events and payloads: `sender`, signatures |
| S-7492 | GitHub Actions events that trigger workflows |
| S-7493 | GitHub `GITHUB_TOKEN` and permissions |
| S-7494 | Bitbucket Cloud webhooks: events, signature |
| S-7495 | Bitbucket Cloud event payloads: states, draft flag, retry header |
| S-7497 | GitLab webhooks: events, signing, retries, idempotency |
| S-7499 | GitLab pipeline trigger tokens |
| S-7501 | Azure DevOps service hooks events |
| S-7502 | Linear webhooks |
| S-7505 | GitHub CODEOWNERS |
| S-7507 | MCP specification overview (2026-07-28) |
| S-7508 | Claude Code Bash sandbox |
| S-7509 | Claude Code sandboxing and isolation |
| S-7510 | Claude Code dev containers |
| S-7511 | OWASP LLM Top 10 navigation page (teasers only) |
| S-7512 | Simon Willison, "The lethal trifecta" (practitioner blog, June 16, 2025) |
| S-7513 | Dev Container Specification |
| S-7514 | Dev Container metadata reference (off-topic snapshot, no records, not cited) |
| S-7515 | OpenHands paper abstract on arXiv (v3, revised Apr 18, 2025) |
| S-7516 | OpenHands product page (vendor marketing) |
| S-7517 | factory-agent on PyPI (empty snapshot) |
| S-7518 | Claude Code GitHub Action |
| S-7519 | GitHub protected branches |
| S-8104 | GitHub Copilot CLI command reference: instruction locations |

Analysis used: `briefs/agentic-factory-blueprint.research.md`.

### Internal Sources (Not Quote-Checked)

- `/Users/karsten/workspaces/claude/prior-art/lekkerland/02-agent-factory/einrichtung/template/` (workshop template: README.md, aufbau.md, agentic-factory.py, config.json, pipelines.example.yml, readiness.md)
- `/Users/karsten/workspaces/claude/prior-art/factory-lab/factory/` (factory-base: README.md, agent.py, guard.py, check.py, prepare.py, publish.py, local.py, pipelines.template.yml, readiness.md)
- `/Users/karsten/workspaces/claude/almanach/docs/atra-agentic-factory-blueprint.md` (Blueprint v1, Nov 15, 2026, with pre-test results)
