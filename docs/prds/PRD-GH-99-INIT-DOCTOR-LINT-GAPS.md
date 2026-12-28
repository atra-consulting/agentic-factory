# PRD: GH-99-INIT-DOCTOR-LINT-GAPS

## Business Summary

The factory's setup tools can tell a project owner that a repo is safe when it is not. A hostile repo can also fake lines in the output a person reads. This work closes those holes, or records that we accept them. It matters before anyone relies on `init` and `doctor` to go live.

## Technical Summary

Fix gaps in `init`, `doctor`, the assessment, the harness config scan, the blob reader and the output of the `config` command, the same way in Python and Go. `doctor` stops trusting a text lint alone: the factory workflows must match the shipped templates. Each fix makes a check stricter and needs an approved ADR (ADR-0036). Outside-in tests come first.

## Source

GitHub issue #99: https://github.com/atra-consulting/ksilz-atra-agent-factory/issues/99

## Problem Statement

I reproduced the gaps on `main` (3f89f88). Two reviewers then attacked the first draft of this PRD. The Go program showed the same results for every probe of gaps 1 to 5a that was run on it.

1. **`init` drops `protected_paths`.** A committed config over 1 MB or not UTF-8 is read as "no config". So is `.Factory/config.json` on macOS. A duplicate `protected_paths` key can empty the list. A symlink already stops with exit 2.
2. **The workflow lint passes bad workflows.** All forms in the ticket pass. So do many more: a comment after `jobs:`, `run :`, a form feed inside a block, `permissions: write-all` on the agent job, a local `./` action beside the tokens, `${{ Secrets.X }}`, and any secret in `factory-events.yml`.
3. **`doctor` passes `CODEOWNERS` that protect nothing.** `src/*`, `[s]rc`, `* nobody` and a symlinked first file pass. A later `/.factory` line without an owner removes all owners on GitHub and still passes.
4. **Repo text forges output.** File extensions can close the code fence in `.factory/assessment.md` and add a fake `blocker` line. Config keys reach `doctor`, `config validate` and `config show` raw.
5. **Links are followed.** A linked `.claude` or `.Claude` folder with `bypassPermissions` gives no blocker. `init` follows links inside `.git`.
6. **Git output has no cap.** A 970-byte object store gives 1,000,000 entries, about 500 MB and 22 seconds. A store of empty trees prints nothing but keeps `git` running for minutes. Only `init` and `doctor` use this reader.

## Business Requirements

### Decision per Gap (Please Confirm or Change)

1. **Fix.** A committed config that exists but cannot be read safely stops `init` before any question. Nothing is written.
2. **Fix.** `doctor` fails unless the factory workflows match the shipped templates. Only the template values may differ. **Cost:** nobody can hand-edit these two files. After a factory update, a project renders them again.
3. **Fix.** `doctor` reads `CODEOWNERS` as GitHub does, and checks the real files. When in doubt, the check fails.
4. **Fix.** Repo text never adds a line or a terminal control sequence to output or to the assessment.
5. - a) Linked `.claude` folder: **fix**.
   - b) Links inside `.git`: **accept**. `git clone` creates none. An unpacked archive can, but it can also carry a `.git` with any content.
6. **Fix.** A repo that lists too many entries, or too slowly, stops `init` and `doctor` with a clear message.

### Also Open

- **Linux terminal check: close.** CI ran the `init` tests on the Go program on Ubuntu (42 tests, no failures).
- **Automated security findings: close.** The last push review shows 3 of its 6 findings. I found no record of the other 3. An earlier review of the same code listed 7, all under gaps 2 to 4. I cannot prove the hidden 3 are among them.
- **Go and Python differences: accept all.** No row weakens a trust rule, and the Python program will be removed.

### Found, Not Covered

- `init --scan` is already slow: about 60 seconds for 2,000 files. Accept for now.
- The `check` and `publish` logs print agent text raw. That is outside this ticket.

## Special Instructions

- No code before a person approves the ADRs.
- One ADR per fix, ADR-0053 to ADR-0058 (gaps 1, 2, 3, 4, 5a, 6). You can approve them in one go.
- One branch and one pull request, one commit per gap.

## Implementation Approach

1. Write the ADRs as `Proposed`. Get approval.
2. Per gap: write outside-in tests, fix Python, fix Go.
3. Record accepted gaps in `docs/notes/go-port-choices.md`. Update the design and setup text where a rule changes.

## Test Strategy

- Outside-in tests in `tests/blackbox/`: same output and exit code from both programs.
- Unit tests for template matching, `CODEOWNERS` patterns and escaping.
- Rendered shipped templates pass. Each bypass above fails.
- Tests that pin today's gap behavior change with the fix.
- `scripts/check.sh` passes. `parity-reviewer` and `security-reviewer` review the change.

## Non-Functional Requirements

- Fail closed.
- No new dependency. Standard library only (ADR-0037).
- No network in tests.
- A repo that passes today and follows the new rules gets the same files, draft hash and output.

## Success Criteria

- Every gap has a recorded decision.
- Each fix has an approved ADR, outside-in tests and the same behavior in Python and Go.
- Each probe from the Problem Statement now fails closed.
- Accepted gaps are in the docs.

## Technical Requirements

**Gap 1**

- `init` and `init --scan` exit 4 when `.factory` is not a folder, or `.factory/config.json` exists and is not a readable regular UTF-8 file within 1 MB.
- Also exit 4 for a path that matches either name only by letter case.
- Parse the committed config with the strict JSON reader in `init` and `doctor`.

**Gap 2**

- `doctor` compares `factory.yml` and `factory-events.yml` with the shipped template, line by line. Each placeholder is a hole that takes only its value pattern. The same name holds the same value. LF or CRLF.
- The existing lint stays for its messages. A mismatch names the first differing line.

**Gap 3**

- Split lines at `\n` only, words at space and tab.
- `*` and `?` stop at `/`. `**` crosses it. `**/` also matches no folder. A pattern that names a folder covers its content. `dir/` without a leading `/` matches at any depth.
- A line with `!`, `[` or `\` fails the check.
- An owner is `@user`, `@org/team` or an email (ASCII patterns). A last matching line with any other owner leaves the path unowned.
- The first location that exists counts. If it cannot be read, the check fails.
- Keep today's three sample paths. Add nested samples, every committed file under `.factory/` and `.github/workflows/`, and every file in `build_paths`.

**Gap 4**

- Escape exactly the categories Cc, Cf, Co, Cs, Zl and Zp, so spaces stay. In the `init` diff keep newline, tab and the CR of a CRLF. Split the diff at LF only.
- Escape extensions when the finding is built, so `assessment.md` is safe.
- Cover `init`, `doctor`, `config validate`, `config show` (not `--json`) and messages that quote config keys. Go must print lone surrogates as Python does.

**Gap 5a**

- A link named `.claude`, in any letter case and at any depth, fails the check and the assessment.
- A submodule of that name fails the assessment only. `check` cannot see it in the export.

**Gap 6**

- List with `git ls-tree -r -t` and count every record, folders included. Stop above 200,000 records, 32,000,000 bytes or 60 seconds. Kill `git`. Exit 1.
- Look up paths by index. The first entry wins.
