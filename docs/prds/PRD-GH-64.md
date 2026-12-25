# Specification: GH-64 Two Config Regex Forms Differ Between Go and Python

## Business Summary
Two unusual kinds of rule in a project's configuration mean one thing to the old program and another to the new one. A rule that protects files could then protect them in one program only.

## Technical Summary
`internal/pattern` and Python `re` disagree on `$` before `|` with more after the group, and on class ranges that hold `İ` or `ı` with ignore case. `config validate` accepts both today, against ADR-0038. The fix changes a check, so it needs an approved ADR first (ADR-0036).

## Source
https://github.com/atra-consulting/ksilz-atra-agent-factory/issues/64

## Problem Statement
The rows in the ticket give different match results in the two programs.

## Business Requirements
- Both programs give the same result, or both reject the pattern.
- Shipped patterns keep working.

## Implementation Approach
ADR-0043 proposes: both programs reject the two forms. A person decides.

## Test Strategy
Every row of the ticket in the unit tests of both programs and in the parity tests.

## Non-Functional Requirements
Fail closed. No new dependency.

## Success Criteria
Same result or same rejection for every row of the ticket.
