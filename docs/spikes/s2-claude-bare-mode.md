# S2: Claude Code Bare Mode and Framework Commands

- **Status:** planned
- **Open questions:** OQ 23 (`--bare` loads framework commands?), design 9.1 and 9.3
- **Blocks:** harness adapter (build step 5), config scan (12.8)
- **ADRs to update:** ADR-0023 (harness contract), ADR-0016 (config scan)

## Question

Can `claude -p --bare` run OpenSpec's commands? If yes, through which flag: `--plugin-dir`, `--append-system-prompt-file` or `--add-dir`?

## Why It Matters

- Without `--bare`, `claude -p` loads the project's hooks, skills, commands and `.mcp.json`, with no trust prompt [S-7463]. A project hook could approve tool calls that headless mode would deny *(inference)*.
- With `--bare`, none of that loads. So it is the safe mode. But the framework's commands may not load either.
- Design rule (9.3): try bare first. If commands do not load, run without `--bare`, and the config scan must also fail on any MCP server and on any hook not in `harness.project_config_allow`.

## Setup

- A throwaway repo with a small sample app. A Python or Node app with 3 to 5 files is enough.
- OpenSpec at the pinned version, installed by hand into the sample repo (`openspec/` exists, Claude commands generated).
- Claude Code at the pinned version. Note its version.
- A test model key in `ANTHROPIC_API_KEY`. Spend limit set.
- A clean home: run with `HOME` set to an empty temp folder, so `~/.claude` cannot add commands.

## Steps

1. **Baseline, no bare.** In the sample repo, run `claude -p "/opsx:propose add a health endpoint" --output-format json --max-turns 10` with a fixed `--allowedTools` list. Record: did the command resolve, which files changed, exit code.
2. **Bare, no extras.** Same call with `--bare`. Expect: the slash command is unknown. Record the exact error text.
3. **Bare plus `--plugin-dir`.** Point it at the folder OpenSpec generated (for example `.claude/commands/` or a plugin folder). Record if the command resolves.
4. **Bare plus `--add-dir`.** Point it at a folder with OpenSpec as skills in `.claude/skills/`. The docs say skills load from `--add-dir` but commands and agents do not [S-7463].
5. **Bare plus `--append-system-prompt-file`.** Put the text of the OpenSpec command into a file. Call with a plain prompt that asks for the steps in that file. Record if the output matches step 1.
6. **Settings still read.** In bare mode, add a deny rule in the sample repo's `.claude/settings.json`. Check that it still applies. The design assumes so *(inference)*.
7. **Hooks do not run.** In bare mode, add a `PreToolUse` hook that writes a file. Check that the file is not written.
8. **Without bare, hooks run.** Same hook, no `--bare`. Check that the file is written. This confirms the threat the config scan must cover.

## Pass and Fail

- **Pass (bare works):** at least one of steps 3 to 5 produces the same OpenSpec files as step 1. Step 6 applies the deny rule. Step 7 writes no file.
- **Fail (bare does not work):** none of steps 3 to 5 produces the files. Then the slice runs without `--bare`.

## What Each Result Changes

- **Bare works:** ADR-0023 records the flag that loads commands. The framework block gets a field for it (for example `harness_load: plugin-dir`). The config scan stays as it is.
- **Bare fails:** ADR-0023 records "no bare for framework phases". The config scan (ADR-0016) must read the base export's `.claude/settings.json` and `.mcp.json` and fail on any MCP server and on any hook not in `harness.project_config_allow`. Attack test 19 (repo config that loosens harness permissions) must cover a project hook and an `.mcp.json` server.
- **Step 6 fails:** settings are not read in bare mode. Then deny rules must come from flags only. ADR-0023 records it.

## Result

Not run yet.
