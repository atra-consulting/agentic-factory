# Implementation Plan: GH-49-PROTECT-MAIN-BRANCH

## Business Summary
The main line of the project gets a safety net. Changes arrive through a pull request with passing tests. Nobody, admins included, can skip this.

## Technical Summary
Classic branch protection on `main`, set with `gh api`. No application code changes. A short section in `AGENTS.md` records the settings. Main risk: a wrong check name blocks every merge.

## Test Command
`python3 -I -m unittest discover -s tests -t . && test -z "$(gofmt -l .)" && go vet ./... && go test ./...`

## Decisions
- **No required approving review.** `required_approving_review_count: 0`. A pull request is still required. The author cannot approve their own pull request, so one required approval would stop the maintainer's solo and unattended runs. A person can raise it later.
- **Admins are bound** (`enforce_admins: true`). Otherwise an admin's direct push passes, and "Done when" fails. Answers ADR-0018 OQ 30 for this repo only.
- **Branches need not be up to date** (`strict: false`).
- **Checks pinned to GitHub Actions** (app 15368).
- **No ADR.** ADR-0036 covers changes to the application. This is a repo setting that applies ADR-0018.

## Tasks
### 1. Apply Protection
**Agent:** direct
**Model:** n/a

- [ ] `PUT repos/atra-consulting/ksilz-atra-agent-factory/branches/main/protection`: pull request required, checks `test (3.12)`, `test (3.13)`, `go`, no force push, no deletion, admins bound.
- [ ] Read the settings back.

### 2. Document
**Agent:** direct
**Model:** n/a

- [ ] `AGENTS.md`: new "Protected Main Branch" section. Settings, and: run summaries and reports need a branch and a pull request.

### 3. Verification
**Agent:** direct
**Model:** n/a

- [ ] Run the test command.
- [ ] Push an empty commit straight to `main`: refused.
- [ ] Open a throwaway pull request with a failing test, try to merge: refused. Close it, delete its branch.

## Tests
- [ ] Direct push to `main` is refused.
- [ ] Merge with a failing check is refused.
- [ ] Merge with all checks green works (this ticket's own pull request).
- Force push and deletion: checked from the settings only. A live try risks `main`.
