# Review: GH-83, Pass the Forbidden Flags of the Running Harness

Reviewers: `security-reviewer` (sonnet), `parity-reviewer` (sonnet). One round.

No difference between the programs. No way found for a forbidden flag to reach the harness. Fixed: one stale line in the port notes.

## Left Open

- **Warning, older matcher, now reachable:** an entry `--flag=value` refuses every value of the flag. The design (`03-reference.md`, "`forbidden_flags` matching") says only that value. It fails closed. Changing it loosens a guard, so a person decides.
- **Suggestion:** a collision with the adapter's own flags exits 1 as "adapter bug", not as a config error.
- **Suggestion:** a misspelled harness key passes `config validate` and has no effect.
