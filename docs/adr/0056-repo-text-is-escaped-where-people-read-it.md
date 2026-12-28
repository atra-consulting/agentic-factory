# ADR-0056: Repo Text Is Escaped Where People Read It

- **Status:** Proposed
- **Date:** 2026-12-28
- **Design source:** `docs/factory/02b-slice-runtime.md`, section 13.5
- **First slice:** yes
- **Approved by:** Karsten Silz, 2026-12-28

## Context

A repo can forge lines that a person reads. A file extension can close the code fence in `.factory/assessment.md`. Config keys reach `doctor` and `config` raw, and so does the diff of `init` (GH-99).

## Decision

We turn characters of the Unicode categories Cc, Cf, Co, Cs, Zl and Zp, and invalid bytes, into `\u` escapes.

- **Assessment:** file extensions are escaped like paths when the finding is built. Sorting uses the raw value.
- **`init` diff:** read the file's bytes, turn CRLF into LF, split after each LF only. LF and tab stay. A lone CR prints as `\u000d`; an invalid byte shows as U+FFFD, as today. After a diff line without LF, print LF and `\ No newline at end of file`. Written files and hashes use the raw text.
- **`doctor`:** each check name and detail.
- **`config validate` and `config show`:** each text line. `--json` output is unchanged.
- **Error lines:** every message that the program prints on failure, and each printed `check` row, which can name a repo path.

An invalid byte is escaped as U+DC80 plus the byte. The duplicate-key message of `internal/strictjson` writes a lone surrogate in a key as `\udXXX`.

## Consequences

- One repo value cannot make a second line or move the cursor.
- A repo with such an extension gets another assessment and draft hash.
- A lone surrogate in a config key no longer crashes `doctor`. The row says `not JSON` (ADR-0053).
- **Not covered:** other log lines of `check` and `publish` that print agent text.

## Open Questions

None.
