# ADR-0038: Config Regexes Use a Stated Common Subset

- **Status:** Proposed
- **Date:** 2026-12-24
- **Design source:** `docs/factory/03-reference.md`, section 8.6
- **First slice:** yes
- **Changes:** [ADR-0035](0035-core-language-is-go-full-switch-now.md) (which syntax is rejected; "no project changes its setup"), [ADR-0016](0016-protected-paths-forbidden-flags-and-config-scan.md) and [ADR-0030](0030-config-file-and-schema.md) (Python `re`)
- **Changed by:** [ADR-0043](0043-reject-two-regex-forms-the-engines-read-differently.md): where `$` may stand, and class ranges that hold `İ` or `ı`.
- **Approved by:** Karsten Silz, 2026-12-24

## Context

Python `re` and Go RE2 both accept some patterns and read them differently. A path rule that matches in one program and not in the other is a security hole. ADR-0035 names only lookaround and backreferences.

## Decision

We accept only syntax that both engines read the same way. `config validate` in both programs rejects the rest.

- Rejected: `\d`, `\w`, `\s`, `\b` and other class or anchor escapes; lookaround; backreferences; named groups; inline flags; possessive and atomic forms; `{,n}`; a literal `{` without a backslash; repeats over 1000; set operations inside `[...]`.
- `$` comes last in its pattern, group or branch.
- One exception: the shipped prefix `^openspec/changes/(?!archive/)`. The Go core checks it in code.
- Matching stays as before: search, case-insensitive for paths, after NFKC.
- The rule lives in `factory/regexsubset.py` and `internal/pattern`. Parity tests compare the two.

## Consequences

- **A project that uses a rejected form must rewrite it,** for example `[0-9]` for `\d`. This is an exception to "no project changes its setup". Shipped patterns and fixtures pass. No project runs the factory in production yet.
- Rejected: making Go copy Python's Unicode classes. It is more code, and each gap would be silent.

## Open Questions

None.
