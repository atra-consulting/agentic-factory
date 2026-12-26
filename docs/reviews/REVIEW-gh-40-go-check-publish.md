# Review: gh-40-go-check-publish

## Summary

One review round by `parity-reviewer` (opus) and `security-reviewer` (opus) on `main...HEAD`. A commit security check added three findings. Port errors are fixed. Gaps that Python also has are not changed.

## Fixed

| Severity | Finding | Found by |
|---|---|---|
| CRITICAL | `internal/check/content.go`: ASCII `K` for the Kelvin sign, so Go passed links Python fails | parity, security |
| CRITICAL | `internal/export/files.go`: global PAX headers ignored, so the settings scan could be bypassed | parity, security |
| WARNING | `internal/check/content.go`: quadratic run time in the scheme check | security |
| WARNING | Relative `--workdir`: Go passed where Python refuses | parity |
| WARNING | Large exports: Go had lower limits than Python | parity |
| SUGGESTION | Turn count cut to 100 digits; an empty folder `out/test.log` was removed | parity |

## Remaining Issues

- **CRITICAL, in Python too:** TAB or CR in a patch path lets a patch change a protected file. See ADR-0049 (Proposed).
- **WARNING, in Python too:** `old mode` on an added file adds an executable file. See ADR-0049.
- **WARNING, in Python too:** an empty `build` patch gets the success status with no test run. See ADR-0049.
- **WARNING, in Python:** a relative `--workdir` refuses every non-empty patch.
- **SUGGESTION, in Python too:** agent text with control characters reaches the log unescaped.
- **SUGGESTION:** small differences on input that no real run produces. See `docs/notes/go-port-choices.md`.

## Next Steps

- A person reviews ADR-0049. Build it before the pilot (#6, #7).
