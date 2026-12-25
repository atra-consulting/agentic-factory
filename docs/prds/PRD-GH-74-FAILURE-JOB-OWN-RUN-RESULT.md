# PRD: A Crashed Run Is Always Recorded (GH-74)

## Business Summary

When a run crashes, the ticket must show it as stopped. Today an old result from an earlier run can hide the crash. The ticket then looks busy, although nothing runs. People who watch the ticket need the truth.

## Technical Summary

The failure job skips its `stop` comment when any unedited bot result marker has the same run key. It will count only results that belong to the current workflow run. ADR-0042 decides how.

## Source

https://github.com/atra-consulting/ksilz-atra-agent-factory/issues/74

## Problem Statement

A person can stop a ticket and reset it. The next run can have the same run key as the old one, for example with no new human comment. If that run crashes, the failure job finds the old result and posts nothing. No gate passes. The start lock holds until it expires.

## Business Requirements

- A crashed run is recorded as a stop, also when an older result has the same run key.
- A run that already posted its result gets no second stop, as long as its `start` comment is intact.
- When the factory cannot tell, it records the stop.
- A person approves the decision before anyone builds it (ADR-0036).

## Implementation Approach

The guard writes a `start` comment for every run it starts. The failure job finds the `start` of its own workflow run. Only results written after it count. The guard passes its `run` value to the failure job. No new token, permission or read.

## Test Strategy

Tests for the failure job: old result, result of this run, repeated job attempt, missing or edited `start`.

## Non-Functional Requirements

- Fail closed.
- No new dependency, marker field or exit code. One new job input, `FACTORY_RUN`.
- Both programs behave the same. The Go port of the failure job is #40.

## Success Criteria

- The two paths in #74 end in a `stop` comment and the stopped label.
- `scripts/check.sh` passes.

## Technical Requirements

- Change the failure job, the guard outputs, the workflow template and the env allowlist, with tests and design 11.4.
- Own run: `start` marker by the bot, unedited, same run key, `run` = `FACTORY_RUN`, exactly.
- A result counts only if it comes after the newest such `start` in the comment list.
