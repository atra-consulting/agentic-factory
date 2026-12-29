# Go Port Choices

**History.** Written while the Python core existed. It was removed on 2026-12-29 (ADR-0059), so paths under `factory/` and `tests/*.py` are gone.

What the port decided where ADR-0035 and the design are silent. Review these.

The regex rule is ADR-0038. The one library is ADR-0037.

## Config Regexes: One Syntax for Both Programs

Python's `re` and Go's RE2 read some patterns differently. `config validate` in both programs rejects what they do not share. The rule lives in `factory/regexsubset.py` and `internal/pattern`.

- Rejected: `\d`, `\w`, `\s`, `\b` (Unicode in Python, ASCII in Go), look-around, back references, named groups, inline flags, possessive and atomic forms, `{,n}`, a literal `{` without a backslash, repeats over 1000, and set operations inside `[...]`.
- `$` must be last on every way to the end of the pattern (ADR-0043). Go has to consume the final newline that Python only looks at.
- A class range that holds `İ` or `ı` is rejected (ADR-0043).
- One exception: the shipped prefix `^openspec/changes/(?!archive/)`. Go checks it in code. It may not be repeated.
- In a search, Go reads `$` as `(?:\n?\z)`. A full match keeps `$`.
- A case-insensitive match maps `İ` and `ı` to `i` first, as Python does.

A project whose config uses a rejected form gets a problem from `config validate` and must rewrite the pattern. The shipped patterns and the fixtures pass.

## Test-Only Probe

No command shows markers, run files or path rules yet. `cmd/factory-probe` and `tests/blackbox/probe.py` answer the same JSON requests, so one set of cases judges both. `tests/blackbox/test_parity.py` sends generated input to both. Neither probe is released.

## Own JSON Reader

`internal/strictjson` replaces `encoding/json`. It keeps key order, rejects duplicate keys, `NaN` and lone surrogates, keeps big integers, and writes JSON as Python's `json.dumps` does.

## Errors

- Exit codes are the same. Messages are the same, except where Python quotes a library error or an exception type: a regex that does not compile, and a config too broken to check. Broken JSON gets the message and position of Python 3.13; Python 3.12 words a trailing comma differently. One exception: where an open string ends right after `\uXXXX`, Python 3.13 says `Unterminated string starting at`; for some of these texts Go says `Invalid \uXXXX escape`.
- Where the Python core ends in `TypeError` or `AttributeError` on a broken shape, Go exits 4 with the same name.
- A command that Python has built and Go has not prints `not built yet in Go` and exits 1.

## Init Gate Ported Early

`publish --local` must exit 7 when `init` is not complete, and an outside-in test needs it. So the gate is ported now.

## Web Requests

Ticket #37. The Go client uses `net/http`; Python uses `urllib`. Limits, retries, redirect rules, size caps, messages and exit codes are the same. Go differs only where the network or the server misbehaves, and there it refuses:

| Case | Python | Go |
|---|---|---|
| Body shorter than `Content-Length` | takes what came | exit 5, `read failed (IncompleteRead)` |
| Chunked body cut off, or no status line | exit 1, crash | exit 5 |
| Redirect or next link with a space or control character | exit 1, or drops the character | exit 5, `refused a malformed URL` |
| URL with an empty `@` | cannot connect to it | exit 5, refused |
| GitHub ID over 64 bits | keeps it | exit 5 |
| Redirect or next link with a non-ASCII character | refuses the host, or cannot send it | exit 5, `refused a malformed URL` |
| Configured base (`tracker.site`) with a non-ASCII host | accepts it and tries to connect | exit 5; write it as `xn--` |
| GraphQL `errors` that is an object, a number or `true` | exit 1, crash | exit 5 |
| Redirect to `https:` with no host, such as `https:/z` or `https:z` | follows on the same host, or exit 5 | exit 5, `refused host ` |
| Redirect or next link with a broken `%` escape | follows it | exit 5, `refused a malformed URL` |
| Redirect with a first segment like `1:2` | follows it | exit 5, `refused a malformed URL` |
| Redirect with a broken `[` or `]` in the host | `no response (ValueError)`, after retries | exit 5 at once, `refused a malformed URL` or `refused host …` |
| Redirect with dot segments, `///z`, a lone `?` or an empty `;` | joins the path its own way | normalizes it, on the same host |
| Redirect with `<`, `>` or a backtick; redirect or next link with one of `` \|"{}^ `` or a backslash | sends it as written | percent-encodes it, on the same host |
| Redirect or next link to `mailto:x` or a host with a `%` escape, or a next link `1:2` | `refused a URL that is not https: x`, `refused host …` | exit 5 too, with a shorter or other message |
| Configured base with a broken `%` escape, `\|` or `\` in the host | accepts it and tries to connect | exit 5 |
| Control character other than tab in any response header | ignores it, or refuses a next link | exit 5, `no response (URLError)` |
| `Content-Length` that is not a number, such as `+5` or `5, 5` | reads the body | exit 5, `no response (URLError)` |
| `Retry-After` or `x-ratelimit-reset` with `²` or over 308 digits, or `Content-Length` with `²` | exit 1, crash | exit 5 |
| Gzip file name or comment of 512 bytes or more | unpacks it | exit 5, `not a valid gzip stream` |
| Download destination with a NUL byte | `ValueError` | another error |

Go's `strings.ToLower` turns `İ` into `i`. So a host is checked for ASCII before it is lower-cased.

- One timer covers connect and response headers. After that, each read restarts it. `urllib` times each socket step.
- Go speaks HTTP/1.1 only, with one connection per request, as `urllib` does.
- The release program has no switch to redirect API calls. The test probe supplies its own transport. For `guard` and `fetch`, see below.

## Guard and Fetch

Ticket #38. The guard gives the same decision, reason, marker fields and `guard.json` in both programs.

- The command line moved to `internal/cli`. `cmd/factory` only calls it with the real network. `factory-probe cli ...` calls the same code with calls to `api.github.com` sent to the local fake, as `launch_py.py` does for Python. So the release program still has no switch.
- The outside-in tests of `guard` and `fetch` run Go through the probe, also without a fake. A bug in a test run then cannot reach GitHub.
- Git redirects to a local bare repository through a `git` script on `PATH`. No program needs a test switch for it.
- `tests/blackbox/test_guard_parity.py` records what the Python unit tests ask `decide`, `reverify` and `fetch.build`, and replays it on Go. It adds random ticket histories. So Go has no second copy of those tests. When Python goes (ADR-0035), save the recorded cases as Go test data first.
- Go finds `git` only in absolute `PATH` entries. Python also follows relative ones.
- The text after "cannot read" in an `in/*.json` error differs: each language words the system error itself.
- Where Python ends in an uncaught exception, it prints a traceback and Go prints one `factory: ...` line. Both exit 1.
- Bytes that are not UTF-8 show differently in messages on stderr. Exit codes are the same.
- `fetch` with an `in/authors.json` that is a symlink loop: Python reads it as missing, Go exits 3.
- Both programs crash on a login with `_` (GitHub Enterprise Managed Users) when a `group:` role is set.

## Check, Test, Publish and Failure

Ticket #40. Both programs give the same verdict, markers, writes and exit codes on the cases in `tests/blackbox/`. The check matchers that need look-behind or look-ahead are hand-written or rewritten for RE2.

- A relative `--workdir` with a non-empty patch fails in both programs: Git runs in the export and cannot open `out/patch`. The workflows pass absolute paths. Fix both together.
- Go refuses with exit 3 where Python passes: a damaged entry in `in/base.tar` that Python skips.
- Go exits 0 where Python crashes: `.claude/settings.json` nested 500 levels or more. Go still reads every level.
- Go refuses (2 or 3) where Python crashes (1): a bad `in/base.tar` with an empty patch in `publish`, a hunk count of thousands of digits, and a bad key in `in/guard.json`.
- `run-tests` in Go starts the first executable file of that name on `PATH`. Python tries the next entry when the start fails. A NUL in `test_command` gives 6 in Go and 1 in Python.
- The words after `cannot start <program>:` in `out/test.log` differ.
- Both programs print agent text, such as an unknown key of `out/result.json`, to the log without escaping control characters.
- ADR-0049 is built in both programs (GH-95). `check` refuses control characters in a path, an old mode on an added file, a new mode on a deleted file and a `build` result with an empty patch. `publish` compares its commit with the parsed patch before the push.
- `check` still passes a changed file that claims `old mode 100755` but is `100644`. `publish` refuses it, after `run-tests` applied it.
- ADR-0050 is built in both programs (GH-95). The parser refuses a `\ No newline` line out of place, a non-ASCII digit in a hunk header and a `"` in a `diff --git` path.
- ADR-0051 and ADR-0052 are built in both programs (GH-95). `check` and `publish` apply the patch in a scratch export. Each file must keep every line, and a checked-off task must keep its place. `publish` runs the rows a second time on its own commit, before the push.
- Open, in both programs: with a `text` rule in `.gitattributes`, the export of `check` and `run-tests` turns CRLF into LF. So `run-tests` can test other content than `publish` commits. `publish` judges its own commit.
- Open, in both programs: a hunk count of thousands of digits crashes Python. The parser takes an `old mode` line without a `new mode` line. Both fail closed or are refused by `publish`.

## Init, Doctor and Workflow Files

Ticket #41. Both programs write the same files, draft hash and output, and give the same exit codes, on the cases in `tests/blackbox/`. A draft of one program applies with the other. One exception: with a `build_paths` lookaround and a committed symlink or submodule, Go refuses a Python draft (exit 2).

Go differs only here, and there it refuses or is safer:

| Case | Python | Go |
|---|---|---|
| `key_pattern` or `build_paths` answer outside the shared regex subset | takes it; `config validate` rejects it later | asks again |
| `init` with an empty or relative `HOME` | writes the draft under `/` or the work folder | exit 2 |
| Planted link at the draft's temp name | writes through it | writes a fresh temp file |
| Answer that is not UTF-8, under a locale that takes the bytes | asks again when the pattern refuses it | exit 1 |
| `build_paths` regex in `doctor` that only one side reads, other than a lookaround (backreference, possessive, `\Z`, `\z`, `\pL`) | exit 3 or 1 | exit 1 or 3 |
| `build_paths` regex over 1,000 characters that RE2 cannot compile, in `doctor` | exit 3 | exit 1 |
| `build_paths` lookaround that `re` also refuses, such as `(?<=a*)b`, in `doctor` | exit 1 | exit 3 |
| `build_paths` regex that takes more than 10 seconds to match, in `init` or `doctor` (ADR-0055) | exit 1 | matches it |
| `base.tar` with the same link name twice, in `check` | writes `verdict.json`, exit 3 | refuses the tar, no `verdict.json`, exit 3 |
| File name that is not UTF-8, under a `build_paths` pattern that names U+FFFD or a range around it, such as `^q[^\ufffd]/`, in `init` and `doctor` | matches the byte as U+DCxx | matches it as U+FFFD; a `doctor` row can differ |
| `TMPDIR` that is not a folder | uses another temp folder | exit 1 |
| `.claude/settings.json` nested deeper than about 500 levels | exit 1 | reads it |
| `Infinity` in a hand-made draft | keeps it | writes `NaN`; exit 2 |
| `--` after `init` or `doctor`, `-hx`, or a value that starts with `-` and holds a space | refuses, prints help, takes the value | the other way around |
| A file extension with `Σ` after U+02B0 or U+037A | writes `σ` | writes `ς`; another draft hash |
| Standard input closed | exit 1 | exit 4: needs a terminal |
| Standard output is a closed pipe | exit 120 or 1 | exit 1; `init --apply` still writes every file |
| Standard output is closed (`>&-`) | exit 1; `init --apply` stops after one file | writes to `/dev/null`; the normal exit code |
| Ctrl-C at a question | removes the temporary Git folder | leaves it, with no secret in it |

- A committed `build_paths` pattern outside the subset is compiled with RE2 alone. If that fails on a lookaround, `doctor` leaves the pattern out. It only drives a `gap`, and the schema row already fails. Any other pattern that does not compile crashes the program, as in Python.
- The templates and definition-of-done files of the Go program are copies in `internal/shipped/files/`, written by `scripts/export_shipped.py`.
- `difflib` is ported into `internal/pycompat`.

GH-99 fixed the gaps that both programs had in `init`, `doctor` and the workflow lint (ADR-0053 to ADR-0058). What stays:

- **Accepted:** `init` follows symlinks at `.git/HEAD`, `.git/config` and `.git/objects`. `git clone` creates none (ADR-0057).
- **Accepted:** Go has no limit on `build_paths` matching, so a config with very many patterns is slow (ADR-0055).
- **Accepted:** the differences in the table above. No row weakens a trust rule, and the Python program will be removed.

## Agent and Model Proxy

Ticket #39. Both programs give the same patch, result, harness record, command and child environment. Go differs only on input that no real run produces, and there it refuses:

| Case | Python | Go |
|---|---|---|
| Upstream answers with a redirect | follows 301, 302 and 303, with the real token | passes the redirect on |
| Proxy body with `NaN`, a lone surrogate, over 64 levels, a byte order mark or UTF-16 | forwards it | 400 |
| Proxy body with a type that cannot be compared, or `tools` that is a number | drops the connection | 403 or 400 |
| Proxy request that the HTTP server itself cannot read, or a bad `Content-Length` | its own answer, or 411 | Go's own answer (400, 501) |
| Method other than `POST`, `GET`, `PUT`, `DELETE`, `PATCH`, `HEAD` or `OPTIONS` | 501 | 405 |
| Harness output with a duplicate key, `NaN` or over 64 levels | takes it | `printed no JSON result` |
| Archive entry that replaces a link or a folder of the same name | extracts it | exit 3 |
| Archive that is cut off or damaged after its first entry, or has a bad PAX record | uses the entries it could read | exit 3 |
| Global PAX header with more than a comment | applies it to the files | exit 3 |
| Harness output with a lone surrogate or a number such as `1e400` | takes it | `printed no JSON result` |
| Proxy body with a number such as `1e400` | forwards `Infinity` | 400 |
| Proxy body that ends before its `Content-Length` | forwards it | 400 |
| Spaces at the end of a proxy header value | refused | cut off by the HTTP server, then checked |

- The harness runs in its own process group. Go ends the group when the harness and all holders of its output are done, or on the time limit.
- Files in the export get the time of extraction; Python keeps the time from the archive.
- Upstream answers that are broken or have no `content-type` are passed on a little differently. So are a `--listen` port with leading zeros or other digits.
- The proxy sends the response with chunked coding; Python closes the connection. Both stream.
- The proxy listens on IPv4, as Python does.
- `claude` and `git` are found only in absolute `PATH` entries.
- The texts after `body is not strict JSON:`, `upstream unreachable:`, `cannot start the harness:` and `in/base.tar:` (library errors) differ.
- The adapter refuses the flags it ships and those of `forbidden_flags.claude-code`. Both programs do (GH-83).
- Upstream is fixed in the release program. Only the test probe replaces it, as for GitHub.

## Unicode Versions

| Program | Unicode |
|---|---|
| Python 3.12 | 15.0 |
| Python 3.13 | 15.1 |
| Go 1.27, `golang.org/x/text` v0.45.0 | 17.0 |

NFKC, case folding, "is whitespace" and "is printable" (quoted text in messages) can differ for characters added after Python's version. This affects ticket keys, labels and paths only if they use such a new character.

## Python Core Changes

- `config validate` applies the regex rule above.
- A missing marker field is reported in name order, so the message is stable.
- `config show --effective` rejects a `forbidden_env` that is a list of pairs, like any other broken shape.

## Found Before the Python Code Was Removed

A last comparison of both programs (ticket #42) found these.

Fixed in Go, with tests:

- A cap beyond 64 bits wrapped round. It now stays at the largest number (`tests/blackbox/limits_test.go`).
- A panic ended with exit 2, which means "refused", so the failure job posted nothing. It is exit 1 now.
- `publish --failure` logged every error of the move to `build_failed` and exited 0. Only a refusal or a tracker answer is logged now.
- `publish` read `out/harness.json` before the base archive, so two broken files gave another exit code.

Accepted. Go is stricter, or only the words differ:

- An account `type` that is a list or an object: Python crashes; Go reads the account as no person.
- A timestamp with a digit that is not ASCII: Python takes it; Go refuses it.
- When an answer has two bad fields, the message can name the other one.
- Words for a proxy tool `type` that is a list or an object, and for a `permission_denials` that is no list.
