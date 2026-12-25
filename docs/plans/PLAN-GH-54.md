# Implementation Plan: GH-54

## Business Summary
Our own test pipeline runs third-party actions by movable tags. A moved tag can run other code in our pipeline. We fix each action to one exact version, and a test keeps it that way.

## Technical Summary
Pin every `uses:` line in `.github/workflows/` to a 40-character commit SHA with a version comment. `actions/checkout` uses the same SHA as `factory/templates/github/factory.yml`. A new unit test rejects anything else. Risk: the newer major versions of `setup-python` and `setup-go` behave differently; CI on the ticket PR shows that.

## Test Command
`scripts/check.sh`

## Tasks
### 1. Workflow
**Agent:** direct
**Model:** n/a

- [ ] `actions/checkout@v4` -> `3d3c42e5aac5ba805825da76410c181273ba90b1 # v7.0.1`
- [ ] `actions/setup-python@v5` -> `6d4fd22b20465ccc0f7354476588e8df7c9ca0e0 # v7.1.0`
- [ ] `actions/setup-go@v5` -> `d8cbb8045d7f43706b9177cceb36c1f91a6644d5 # v7.1.0`

### 2. Test Implementation
**Agent:** direct
**Model:** n/a

- [ ] `tests/test_ci_pins.py`: every `uses:` names a 40-hex SHA with a `# vX.Y.Z` comment
- [ ] Same file: the checkout SHA equals the template's
- [ ] Same file: the rule itself rejects a tag, a short SHA, a missing comment and a flow-style step

### 3. Verification
**Agent:** direct
**Model:** n/a

- [ ] `scripts/check.sh`, then CI on the PR

## Tests
### Edge Cases
- [ ] Quoted keys and flow mappings cannot hide a `uses:`: any line with `uses` as a key must match the pinned form
