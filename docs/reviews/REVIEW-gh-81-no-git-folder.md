# Review: GH-81, No Git Folder in the Export or the Worktree

Reviewers: `security-reviewer` (opus), `parity-reviewer` (sonnet). One round. The fixes after it were tested, not reviewed again.

The archive check held against every name tried.

## Fixed

- **Critical (Go):** an export swapped for a symlink was not searched, so the patch was taken. Both programs now refuse an export that is not a real folder.
- **Warning:** the "cannot read a folder" message differed between the programs.

## Left Open, for a Person

- **Warning, older:** a harness that runs shell commands can edit the factory's outside Git folder (`../git`). A filter then runs in the factory's `git add`, or a changed file drops out of the patch with no sign. A fresh Git folder after the harness would help. Noted in ADR-0045.
- **Warning:** a process that outlives the harness can add `.git` between the check and `git add`. The Python program does not end the harness process group. The check step refuses the gitlink.
- **Warning, older:** a `.gitignore` that ignores itself hides new files. This follows the design.
- **Warning, older:** an archive name with invalid UTF-8 crashes Python (exit 1) and Go exits 3, on macOS.
