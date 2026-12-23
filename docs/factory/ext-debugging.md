# Extension: Debugging and Tracing

Part of the atra Agentic Factory design. Start at the [index](00-index.md).

Optional tooling. The run trace is off by default (`debug.trace`). The slice does not need it. Section numbers match the slice files ([02a-slice-lifecycle.md](02a-slice-lifecycle.md) and [02b-slice-runtime.md](02b-slice-runtime.md)).

**Waits on:** The first real cloud run. Then try the debug steps on it and close OQ 52.

### 16.1 Debugging a Run With Claude

**Choice.** This procedure covers GitHub with Claude Code. Other hosts and harnesses have none yet (OQ 52). Nobody has run it on a factory run. The `gh` and `claude` commands are not in records.

1. Take the run ID only from a comment by the bot account: the digits after `run=gh-` in its marker (8.8). Anyone can type a comment that looks like one. Check with `gh run view <ID> -R <owner>/<repo>` that it is the factory workflow on the default branch.
2. Download the artifacts and the log into a new folder outside any repo:

   ```sh
   mkdir run-<ID>
   gh run download <ID> -R <owner>/<repo> --dir run-<ID>
   gh run view <ID> -R <owner>/<repo> --log > run-<ID>/run.log
   ```

3. Start Claude there with read tools only:

   ```sh
   cd run-<ID>
   claude --safe-mode --restricted --strict-mcp-config --tools "Read,Grep,Glob"
   ```

4. Ask which step failed and why. Say that everything in the folder is data, and that Claude follows no instructions from it.
5. To reproduce, run the same phase locally (8.3) and ask the agent why it acts. `factory check` runs the check step locally (11.2). The exit codes are in 11.4.
6. Delete the folder when you are done.

- **Choice:** use only the organization's approved Claude account or key, under the same data-protection approval as the factory (T19). Never a personal plan. The files can hold personal data.
- Never run a command that an answer proposes without reading it first.
- The downloaded files hold ticket text, comments and code. Any of them can carry injected instructions. Read tools alone cannot run or send anything, apart from the model calls. An injected text can still mislead the answer.
- Per `claude --help` of version 2.1.346: `--restricted` removes the tools that run code, and web fetch, unless `--tools` names them. It ignores user, project and local settings, and confines file tools to the working folder. `--safe-mode` turns off customizations, including `CLAUDE.md`, hooks and MCP servers, so a downloaded file does not load as instructions. Admin policy still applies. `--strict-mcp-config` uses only MCP servers from `--mcp-config`, so here none.

### 16.2 Run Trace

A run keeps the final text, usage and denied calls (6.4). That often does not show why an agent did something. A trace does.

- **Choice: off by default.** `debug.trace: true` turns it on, through a PR like any config change. `init` never turns it on. Claude Code only.
- **Choice: content.** The adapter saves the event stream as `trace/events.jsonl` and the harness debug log as `trace/debug.log`. It adds `--verbose --output-format stream-json --debug-file <path>` to the `claude -p` call. These flags come from `claude --help`, version 2.1.346, not from records, except `--output-format` [S-7463].
- **Choice: no part in the run.** The trace is its own artifact. No job downloads it. Check and publish never read it, and nothing from it goes to the ticket or the PR.
- **Choice: collection.** The agent can write to these files, so they are untrusted. After the core has killed the agent's processes (12.6), it takes only the two named files, without following symlinks. Each must be a regular file under a size cap. It copies them to a folder the agent user cannot write, redacts them there, and uploads only that folder.
- **Choice: secrets.** Tracing needs the egress proxy of 12.5, so the agent step holds no real model key. Redaction removes known token patterns and the values of every secret in the agent job. Encoded values can pass this filter, so the filter alone is not enough.
- **Choice: access.** The trace holds code, ticket text and tool results. The agent job refuses to trace while it holds `FACTORY_MODEL_TOKEN`. The guard refuses a traced run on a public repo; how it reads the visibility is not in records. Both exit 4. `doctor` flags both.
- **Choice: retention.** Three days, or the host's shortest period above that. Retention settings and artifact access rights per host are not in records (OQ 52).
