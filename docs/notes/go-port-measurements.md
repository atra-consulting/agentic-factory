# Go Port: Run Time and Memory

**History.** Written while the Python core existed. It was removed on 2026-12-29 (ADR-0059), so paths under `factory/` and `tests/*.py` are gone.

Ticket #42, plan group 3. Measured on 2026-12-29, before the Python code was removed.

## Result

- Go is never slower than Python.
- A command with little work (`--version`, `config`, `fetch`, `publish --failure`) takes 0.01 s or less in Go and 0.07 to 0.10 s in Python.
- A command that runs Git or does more work (`init`, `guard`, `check`, `run-tests`, `publish`) takes 0.08 to 0.15 s less.
- Go needs about half to two thirds of the memory: medians of 15 to 23 MiB against 31 to 36 MiB.
- No command of either program passes 40 MiB.

## Numbers

Each cell is the median, with the maximum in parentheses. Only runs with exit code 0 count.

| Command | Runs Python / Go | Wall s Python | Wall s Go | Peak MiB Python | Peak MiB Go |
|---|---|---|---|---|---|
| `--version` | 1/1 | 0.07 (0.07) | 0.00 (0.00) | 31 (31) | 15 (15) |
| `config validate` | 18/18 | 0.07 (0.08) | 0.00 (0.00) | 31 (32) | 16 (16) |
| `config show` | 11/11 | 0.07 (0.08) | 0.00 (0.00) | 32 (32) | 15 (16) |
| `init --scan` | 31/31 | 0.27 (0.46) | 0.17 (0.36) | 33 (33) | 17 (18) |
| `init (ask)` | 35/35 | 0.27 (0.33) | 0.17 (0.23) | 34 (34) | 17 (18) |
| `init --apply` | 22/22 | 0.28 (0.33) | 0.17 (0.27) | 33 (34) | 17 (18) |
| `guard` | 57/57 | 0.32 (0.43) | 0.21 (0.38) | 36 (36) | 18 (19) |
| `fetch` | 52/52 | 0.09 (0.11) | 0.00 (0.01) | 34 (34) | 17 (18) |
| `agent` | 62/62 | 0.09 (7.31) | 0.00 (7.21) | 33 (33) | 16 (18) |
| `check` | 43/43 | 0.14 (0.21) | 0.05 (0.09) | 33 (34) | 18 (25) |
| `run-tests` | 8/8 | 0.18 (0.42) | 0.10 (0.31) | 32 (32) | 17 (17) |
| `publish` | 37/37 | 0.63 (0.94) | 0.48 (0.76) | 36 (37) | 20 (20) |
| `publish --failure` | 39/39 | 0.10 (0.11) | 0.00 (0.01) | 34 (34) | 17 (18) |
| `proxy` | 3 / 3 | not timed | not timed | 34 (34) | 23 (24) |

## Method

- Machine: Apple M5 Max, 64 GiB, macOS 27.3.1, darwin/arm64. Go 1.27.5, Python 3.13.18, Git 2.98.0.
- `/usr/bin/time -l` wrapped every run of the program. It reports wall time in steps of 0.01 s. Its "maximum resident set size" is the largest single process of the command and the children it waited for.
- The runs are those of the Go outside-in tests in `tests/blackbox/`, once on each program. The inputs are small test repos and tickets. Trackers, code host and model API are local fakes, so no time goes to a real network.
- Go: a build like the release build (`CGO_ENABLED=0`, `-trimpath`). `guard`, `fetch` and `publish` ran in the test build (`cmd/factory-probe cli`), which has the same code and sends requests to the fakes.
- Python: `factory.pyz` as a release file, started through `tests/blackbox/launch_py.py`.
- `proxy`: 50 requests of 500 kB each, three times.
- `agent` and `run-tests` include the time of a fake coding agent and a fake test command. Their maximum comes from a time-out test.
- Not measured: linux/amd64, linux/arm64 and darwin/amd64, a real coding agent, and large repos or tickets.

## Size

The Go program for darwin/arm64 is 12.5 MB and needs no runtime. `factory.pyz` is 0.15 MB and needs Python 3.12 or later.
