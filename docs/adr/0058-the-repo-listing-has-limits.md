# ADR-0058: The Repo Listing Has Limits

- **Status:** Proposed
- **Date:** 2026-12-28
- **Design source:** `docs/factory/02b-slice-runtime.md`, section 13.5
- **First slice:** yes
- **Approved by:** Karsten Silz, 2026-12-28

## Context

`init` and `doctor` read the output of `git ls-tree -r` without a limit. A 970-byte object store lists 1,000,000 files and takes about 500 MB. Nested empty trees print nothing and keep `git` busy for minutes. A Go program that runs out of memory exits 2, which also means "refused" (GH-99).

## Decision

We cap the listing and stop `git`.

- List with `git ls-tree -r -t -z --long`. Count every record, folders included. Folders are not files, but their paths stay known.
- Stop above 200,000 records, 32,000,000 bytes or 60 seconds. Kill `git`. Exit 1 with one message that names the limit.
- Count bytes and NULs in stream order. The limit crossed first is named: byte 32,000,001, or the NUL that ends record 200,001.
- Look up a path by an index. A path that is listed twice stops `init` and `doctor`: exit 1, one message.

## Consequences

- The memory of the program itself stays bounded. The `git` child is not limited: it loads a whole tree object before it prints the first record.
- A repo above a limit cannot use `init` or `doctor`.
- The run jobs do not use this reader. Nothing changes there.
- **Not covered:** a repo within the limits can still make the assessment slow, about 60 seconds for 2,000 files.

## Open Questions

None.
