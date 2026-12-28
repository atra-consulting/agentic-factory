# Implementation Plan: GH-99-INIT-DOCTOR-LINT-GAPS

## Business Summary
This plan closes the holes in the factory's setup tools. After it, the tools stop or fail where today they report that all is well. People approve six short decision records first.

## Technical Summary
Six fixes (ADR-0053 to ADR-0058) in `factory/` and `internal/`, one commit each. Per fix: outside-in test, Python, then Go. Order: listing limits, config reading, `.claude` links, escaping, `CODEOWNERS`, workflow templates, so later fixes use the earlier ones. Main risk: Python and Go read odd input differently.

## Test Command
`scripts/check.sh`

## Tasks
### 0. ADR Gate
**Agent:** direct
**Model:** n/a

- [ ] A person approves ADR-0053 to ADR-0058. Record who and when in each `Approved by`. No code before this.
- [ ] Add `Changed by: ADR-0057` to the ADR-0016 header.

### 1. Listing Limits (ADR-0058)
**Agent:** direct
**Model:** n/a

- [ ] `factory/repoblob.py`, `internal/repoblob/repoblob.go`: `ls-tree -r -t`, stream stdout, stderr to a temp file, limits on records, bytes and time, kill `git`, exit 1.
- [ ] Index every record by path, folders included. `entries` holds no folder records. A path listed twice exits 1.
- [ ] Limits are constants that unit tests can lower.

### 2. Config Reading (ADR-0053)
**Agent:** direct
**Model:** n/a

- [ ] One function for the committed config: absent, readable or refused with a reason. Use it in `init_cmd.py`, `doctor.py` and their Go twins.
- [ ] One name-folding helper (HFS+ ignored characters, NFKC, case fold), shared with task 3. Check entry modes and variants from the index. Parse with `jsonio` / `strictjson` strict.

### 3. Linked `.claude` (ADR-0057)
**Agent:** direct
**Model:** n/a

- [ ] `factory/export.py` `skipped_names`, `internal/export/files.go` and their callers in `check` and `publish`: give the entry type, so a large regular file is not taken for a link.
- [ ] `factory/check.py` `harness_config_loosens` and `internal/check`: a link named `.claude` fails.
- [ ] `assess.py`, `internal/assess`: decide by mode 120000 or 160000. A submodule of that name is a blocker. Fix finding text for links.

### 4. Escaping (ADR-0056)
**Agent:** direct
**Model:** n/a

- [ ] `assess.py`: escape extensions. Add `printable()` for the six categories, no backslash or backtick.
- [ ] `init_cmd.py` `diff()`: split at LF, keep LF, tab, CR before LF, mark a missing final newline.
- [ ] `doctor.py` `run()`, `cli.py` `config validate` and `config show` text output, and the error writers.
- [ ] Go twins. `strictjson` duplicate-key message writes a lone surrogate as `\udXXX`.
- [ ] `tests/blackbox/probe.py`, `cmd/factory-probe/setup.go`, `test_setup_parity.py`: add `printable`; the `udiff` op uses the new split.

### 5. CODEOWNERS (ADR-0055)
**Agent:** direct
**Model:** n/a

- [ ] `doctor.py`, `internal/doctor`: segment-wise glob without regex, narrow and wide reading, owner patterns, first existing file, unsupported syntax fails.
- [ ] Required paths: samples plus committed files under `.factory/`, `.github/workflows/`, `build_paths`, and the file itself. At most 5 in the detail, escaped.
- [ ] Remove `fnmatch` from `internal/pycompat`, the probe and `setup_test.go` if nothing else uses it.

### 6. Workflow Templates (ADR-0054)
**Agent:** direct
**Model:** n/a

- [ ] `workflow.py`, `internal/workflow`: `first_mismatch(name, text)`. One regex per template line from literals and value patterns. Same name, same value. `job_minutes` check.
- [ ] `job_minutes` comes from the committed config. Probe op for `first_mismatch`.
- [ ] `doctor`: compare `factory-events.yml` whenever the commit has it.
- [ ] `doctor`: put the mismatch first in the row's failures, so the 5-item cut keeps it.

### 7. Test Implementation
**Agent:** direct
**Model:** n/a

- [ ] Written before each fix, per gap, as listed under Tests.
- [ ] Update tests that pin gap behavior: `test_a_linked_claude_folder_passes`, the two lone-surrogate `doctor` tests, extension and diff expectations.
- [ ] Also: `test_a_symlinked_committed_config_reads_as_none`, `test_duplicate_keys_count_the_last`, `test_a_lone_surrogate_crashes` (`test_init.py`), the `CODEOWNERS` table (`test_doctor.py`), `TestCodeownersMatching` (`internal/doctor`), `tests/test_init_doctor.py`.

### 8. Docs
**Agent:** direct
**Model:** n/a

- [ ] `docs/notes/go-port-choices.md`: replace the gap list with what is fixed and what is accepted.
- [ ] Design 13.3, 13.5 and 12.11 text, `docs/setup/github.md` (no hand edits of the two workflows).
- [ ] After checks and reviews pass: ADR-0053 to ADR-0058 to `Accepted`.

### 9. Verification
**Agent:** direct
**Model:** n/a

- [ ] `scripts/check.sh` passes.
- [ ] Rerun the probe for each gap on both programs. Each one fails closed.
- [ ] Review by `parity-reviewer` and `security-reviewer` through `/bpf-review`.

## Tests
### Unit Tests
- [ ] Glob matching: `src/*`, `docs/*`, `**/logs`, `a/**/b`, `/src`, `apps/`, a removal line with a wildcard, many `*` in one pattern finishes fast.
- [ ] `first_mismatch`: each rendered template passes, LF and CRLF. Every bypass from the reviews fails.
- [ ] `printable`: each category, a lone surrogate, plain spaces unchanged.
- [ ] Listing limits with low limits: records, bytes, time.

### Integration Tests (`tests/blackbox/`, Both Programs)
- [ ] `init`: oversized, non-UTF-8, linked, case-variant (also `conﬁg.json`, `config.jſon`) and duplicate-key config exit 4, write nothing and ask nothing.
- [ ] `init`, `doctor`: empty-tree bomb and file bomb exit 1.
- [ ] `check`, `init --scan`: linked `.claude` and `.Claude` fail. Submodule blocks in the assessment.
- [ ] `doctor`, `config validate`, `config show`, `init` diff: hostile keys, extensions and refs print escaped, no extra line.
- [ ] `doctor`: each `CODEOWNERS` case from the reviews.
- [ ] `doctor`: an edited factory workflow fails with the line number.

### Edge Cases
- [ ] A healthy repo gives the same files, draft hash and `doctor` rows as before.
- [ ] CRLF work-tree files leave the `init` diff unchanged.
- [ ] `CODEOWNERS` that does not exist, is a folder name, or is linked.
