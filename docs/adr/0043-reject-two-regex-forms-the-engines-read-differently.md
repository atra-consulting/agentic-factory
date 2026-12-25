# ADR-0043: Reject Two More Regex Forms That the Engines Read Differently

- **Status:** Accepted
- **Date:** 2026-12-25
- **Design source:** `docs/factory/03-reference.md`, section 8.6
- **First slice:** yes
- **Changes:** [ADR-0038](0038-config-regexes-use-a-stated-common-subset.md): narrows where `$` may stand and which class ranges are allowed.
- **Approved by:** Karsten Silz, 2026-12-25

## Context

ADR-0038 accepts only syntax that Python `re` and Go RE2 read the same way. Issue #64 shows two accepted forms that they read differently. Go reads `$` as `(?:\n?\z)`, which consumes the newline that Python only looks at. Go maps `İ` and `ı` to `i` for ignore case, which changes what a class range holds. Path rules ignore case, so this can change a path decision.

## Decision

We reject both forms in both programs.

- **`$`:** nothing may follow a `$` on any way to the end of the pattern. After `$` come only closing groups, the other branches of an enclosing group, and the end. A repeat, an atom or an anchor after any enclosing group is rejected. So `(a$|b)\n` and `a(?:$|/)\n` fail, and `(a$|b)`, `a$|b` and `((a$))|b` stay.
- **Ranges:** a class range that holds U+0130 (`İ`) or U+0131 (`ı`) is rejected, negated classes included. So `[ı-ʒ]`, `[İ-ʒ]` and `[Ā-ſ]` fail. Single members such as `[ıx]` stay.
- The rule applies with and without ignore case, so one pattern means one thing everywhere.
- The rule stays in `factory/regexsubset.py` and `internal/pattern`, with the same reason texts.

## Consequences

- A project that uses a rejected form must rewrite it. `config validate` names the pattern. Shipped patterns are not affected.
- Other ranges that hold these two letters, such as a wide Unicode range, need to be split.
- The builder adds every row of issue #64 to the unit tests and the parity tests.
- Rejected: making Go copy Python. RE2 has no look-ahead, so `$` in the middle needs a second engine. Ranges would need Python's case tables in Go. Each gap would be silent.

## Open Questions

The approval of 2026-12-25 covers the decision above. It does not cover the three additions below. They stay open.

The rule above closes issue #64 for whether a pattern matches. A security review found differences it does not close. The review reported them. A fix needs failing tests first.

| Case | Python | Go | Proposed addition |
|---|---|---|---|
| `spec_change_re` `^openspec/changes/([a-z]*)+/`, `spec_files` `spec\.md$`, path `openspec/changes/foo/spec.md` | no match of a spec file | match | reject a repeated group that can match nothing in `spec_change_re` |
| `spec_change_re` `^openspec/changes/([a-z]+$)`, path `openspec/changes/foo` plus newline; the same with `([a-z]+)$` followed by `^\n` | match | no match | reject `$` in `spec_change_re`, or keep Go's `$` from consuming the newline |
| Ignore case range that ends above U+FFFF, such as `^[ʀ-😀]$` on `ŉ` | match | no match | reject such ranges |

Should a later ADR add these? Path rules that go through NFKC are safe in the last case. `spec_change_re` and `spec_files` skip NFKC.
