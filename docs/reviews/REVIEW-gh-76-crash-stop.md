# Review: GH-76, a Crashed Run Always Records a Stop

Reviewers: `security-reviewer` (opus), `parity-reviewer` (sonnet). One round. No critical finding in the change. No new difference between the programs.

## Fixed

- **Suggestion:** a template test now pins the job conditions that keep later jobs off after a failed guard.

## Left Open, for a Person

- **Warning, older, not verified on a runner:** `publish` may run after the `test` job reaches its time limit. Its condition is `!failure() && !cancelled()`, and a job timeout may be neither. `publish` reads no test evidence, yet it sets the status "factory checks and tests passed". A fix changes a gate, so it needs an ADR.
- **Suggestion:** re-running only an old `failure` job after a ticket reset can post a second stop. It can only block.
- **Warning, older:** `config validate` accepts a huge `caps.step_minutes`. Python then crashes and Go may run. An upper bound would close this.
