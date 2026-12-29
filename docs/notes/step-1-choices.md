# Step 1 Choices

**History.** Written while the Python core existed. It was removed on 2026-12-29 (ADR-0059), so paths under `factory/` and `tests/*.py` are gone.

Build step 1 had to decide some things the design leaves open. Each item says what the code does now and where the design stands. Review them. A change is cheap now and costly after step 3.

## Choices Where the Design Is Silent

1. **Approver grammar.** `group:<name>` or `users:<id>,<id>`. No spaces. A user listed twice fails. Names allow letters, digits, `.`, `_`, `-`, `/` (for `org/team`). IDs also allow `:` and `@` (Jira account IDs). Design: 7.3 gives the two forms only.
2. **Definition-of-done grammar.** Provisional, because OQ 60 is open. Each item is `- [auto] <check> <args>` or `- [review] <text>`. Headings and blank lines are ignored. Any other line fails. `[auto]` checks: `file-exists`, `one-sentence`, `max-chars`, `has-heading`. The shipped files in `factory/defaults/dod/` follow the defaults in 7.9.
3. **Stop reasons.** 8.8 fixes five reasons plus "one name per 7.6 refusal". 7.6 names none. The code adds a provisional list: `actor_not_allowed`, `label_mix`, `ticket_changed`, `head_changed`, `marker_edited`, `approval_void`, `cap_reached`, `kill_switch`, `bad_transition`, `not_enabled`. Build step 3 (guard) settles it with OQ 61.
4. **The init check reads the working tree.** 13.8 says "on the default branch". Reading a Git blob needs the host adapter (cloud) or `git show` (local). Step 2 or step 10 switches it.
5. **Usage errors exit 1, not 2.** Python's `argparse` exits 2, but 2 means "refused, the guard posted `stop`". A usage error in a cloud job must make the failure job post `stop`, so it exits 1 (crash).
6. **Commands not built yet exit 1** and name their build step. Cloud commands first run the init check, so exit 7 comes before exit 1.
7. **Framework blocks merge field by field.** A config block overrides the shipped block one field at a time. An enabled framework with no shipped block (Spec Kit, BMad) needs every field in config.
8. **Framework version.** The shipped OpenSpec block has `version: null`. A project must pin an exact version (`1.2.3`) before `enabled` turns true. `latest`, ranges and `2.0` fail.
9. **Result file fields per kind.** Provisional. `assess` needs `verdict` and `reasons`. `questions` needs a non-empty `questions` list. `intent`, `spec` and `plan` need `change`. `stop` is not an agent kind.
10. **Guard file.** `approver` is set only in plan and build phases. `framework` and `change` are required in every phase but refine. A phase needs the commits of every earlier gate.
11. **Ticket hash.** Summary and description are normalized one by one (CRLF to LF, trailing whitespace off each line), then joined with two LF. No Unicode normalization.
12. **File hash modes.** Only `100644` and `100755` count as file modes. A symlink (`120000`) fails.
13. **GitHub runner variables.** An explicit list of names, no wildcards, so an unknown variable aborts the job. The list is provisional: spike S4 records a real runner's environment, and the host adapter owns the final list (step 2). Any variable that looks like a secret (`*TOKEN`, `*SECRET`, `*_KEY` and similar) aborts the job, even `GITHUB_TOKEN`.
14. **Child process environment.** Keeps `PATH`, `LANG`, `LC_ALL`, `TZ`, `TMPDIR` plus what the adapter or framework sets. `HOME` is dropped.
15. **State labels compare case-insensitively.** `Factory:Spec` and `factory:spec` count as the same label.
16. **`tracker.site` must be `https://`.**
17. **`forbidden_flags` keys** may name any harness, not only the three harness types. The shipped list has `cursor-cli`.
18. **`config show`** without `--effective` prints one line per key. With `--json` it prints the file. **`config validate --json`** is extra: it prints problems as JSON for scripts.
19. **`phases.test`** allows only `enabled`, since the test phase asks no questions.
20. **Shipped DoD defaults use `[review]` lines** where no fixed check fits. In the first slice, only fixed `[auto]` lines run (4.4). So most shipped lines do nothing yet.
21. **Marker scalars are never `-`.** 8.8 says `-` means "an empty list or no value". The code uses `-` only for empty lists. An optional scalar (`build.pr`) is left out instead. So `reason=-` or `approver=-` stops the run.
22. **Markers accept only the canonical encoding.** Each value has one spelling: `%73top` is not `stop`, and hex digits are uppercase. Field formats are checked for `key`, `change` (`[a-z0-9-]+`), `actor`, `approver`, `run` and `asked_run`, so a decoded value cannot hold a newline or `../`.
23. **Tool entries name a bare program.** `shell(...)` entries must start with a program name found on `PATH`, never a path such as `./gradlew` or `node_modules/.bin/x`, since those run repo code (9.1). No entry may use the program of `test_command` (for `make test`, any `make` entry). Every `shell(...)` entry, exact or prefix, must name a framework CLI (`openspec`, `specify`), per 9.1 "Shell only for exact framework commands". A prefix entry also needs at least one fixed subcommand. A denylist of interpreters, shells, wrappers and runners stays as a second layer. The design allows any prefix entry except interpreters and runners, so this is stricter.
24. **Framework `env` and `forbidden_env` merge.** A config block adds entries. It cannot drop or change a shipped entry (8.6: framework blocks add, never remove).
25. **The validator fails closed.** A regex that overflows or recurses, a huge number, deep nesting or a lone surrogate gives exit 4 (or exit 7 in the init check), never a crash.
26. **Exit 7 writes one log line** (11.4).

## Design Fixes Found

- ADR-0030 said `artifacts.tag` and `enabled` default to `true`. The design says `false`. Fixed in this branch.
- The design's example config (8.6) enables Spec Kit, which has no filled block. So the example fails validation. The test suite keeps that on purpose: it shows the check works.

## Not Done in Step 1

- `config set`, `config framework add` and `config framework status`: later (4.4).
- Reading the config from the default-branch blob (item 4).
- Python 3.12 was not run locally. Tests ran on 3.13 and 3.15. The CI workflow runs 3.12 and 3.13 once the branch is pushed.
