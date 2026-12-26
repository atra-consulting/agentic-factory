# ADR-0045: The Export and the Patch Step Allow No Git Folder

- **Status:** Accepted
- **Date:** 2026-12-25
- **Design source:** `docs/factory/02a-slice-lifecycle.md`, section 6.7
- **First slice:** yes
- **Approved by:** Karsten Silz, 2026-12-26

## Context

The agent step unpacks `in/base.tar` and runs Git on it, with a Git folder outside the export. A `.git` folder inside the export is a nested repository with its own config. Its `clean` filter runs during `git add`, and its files do not show in the patch. Git will not commit such a path, so a real GitHub archive holds none. See issue #81.

## Decision

We refuse every `.git` entry, in the archive and in the worktree.

- **Which names:** any part of a path that equals `.git` or `git~1` after these steps: remove the characters HFS+ ignores (U+200C to U+200F, U+202A to U+202E, U+206A to U+206F, U+FEFF), cut at the first `:`, remove dots and spaces at the end, and ignore case.
- **Which entries:** folders, files and links.
- **Archive:** unpack refuses with exit 3 and writes nothing outside the export.
- **Worktree:** before it takes the patch, the agent step looks for such a name in the export. A hit is exit 3 and there is no patch. This covers a repository that the harness made.
- `.gitattributes`, `.gitignore`, `.gitmodules` and `.github` stay allowed. Without a nested config, an attribute cannot define a filter.
- Both programs change, with the same message.

## Consequences

- No config from the export reaches Git.
- **Not covered**, found while building: a harness that runs shell commands can edit the outside Git folder next to the export. Its config and exclude list then reach Git. A process that outlives the harness can also add a `.git` folder after the check. The check step still refuses the gitlink.
- A run fails when a harness or a test tool makes a repository inside the export. Today such a run succeeds and silently drops those files.
- The names go further than Linux needs. A patch may later be checked out on macOS or Windows.
- Rejected: deleting the `.git` folder before Git runs. It changes the input without saying so.

## Open Questions

None.
