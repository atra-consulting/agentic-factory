# Implementation Plan: GH-95-PATCH-AS-GIT

## Business Summary
Close the gaps where the patch checks and Git disagree, so a crafted patch cannot pass.

## Technical Summary
Four fail-closed rules from ADR-0049 in Python and Go. Tests first. Main risk: parity of the new git read, and changed expected verdicts for build cases that used an empty patch.

## Test Command
`scripts/check.sh`

## Tasks
### 1. Outside-in tests (Python first)
**Agent:** direct
**Model:** n/a

- [ ] `test_check.py`: paths with TAB, CR, another C0, DEL, C1; added file with old mode (old/new lines and index line); deleted file with new mode; empty build patch; missing build patch
- [ ] Build cases that only need "some patch" (test command, settings) get a small valid patch; `clean empty build` becomes a failing case
- [ ] `test_publish.py`: modified file that claims `100755`, and a no-op hunk: check passes, publish exits 3, nothing pushed, no status, no marker
- [ ] See the new tests fail on `main` code

### 2. Python
**Agent:** direct
**Model:** n/a

- [ ] `factory/patch.py`: refuse `Cc` in the header path
- [ ] `factory/check.py`: mode rules in `_row_patch_shape`; empty build in `_row_result`
- [ ] `factory/gitrepo.py`: `changes(sha)` from `diff-tree -r -z --no-renames --raw`
- [ ] `factory/publish.py`: compare before any marker or push
- [ ] Regenerate `tests/blackbox/expected/verdicts.json`; read the diff

### 3. Go
**Agent:** direct
**Model:** n/a

- [ ] Same in `internal/patch`, `internal/check`, `internal/gitrepo`, `internal/publish`
- [ ] Unit test for the parser rule in `internal/patch`

### 4. Docs
**Agent:** direct
**Model:** n/a

- [ ] ADR-0049 status `Accepted`, ADR index
- [ ] `docs/notes/go-port-choices.md`: replace the "approved, not built" line
- [ ] Design 12.8 table: patch validation, build scope; publish effect order

### 5. Verification
**Agent:** direct
**Model:** n/a

- [ ] `scripts/check.sh`
- [ ] parity-reviewer and security-reviewer on the diff

## Tests
### Unit Tests / Integration Tests / Edge Cases
- [ ] TAB/CR path refused in check and publish
- [ ] Path with a space still passes (Git's trailing TAB on `---` lines)
- [ ] Added empty file, deleted file, allowed `100755` to `100755` edit still publish
