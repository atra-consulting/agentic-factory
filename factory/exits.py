"""Exit codes. Design 11.4. Part of the stable contract (ADR-0027)."""

from enum import IntEnum


class Exit(IntEnum):
    OK = 0
    CRASH = 1          # "other" in 11.4. Also used for commands not built yet.
    REFUSED = 2        # refused; in cloud runs the guard posted `stop`
    CHECK_FAILED = 3
    CONFIG_INVALID = 4
    TRANSPORT = 5      # tracker, host or model API
    TESTS_FAILED = 6   # tests failed twice (7.1)
    INIT_INCOMPLETE = 7  # 13.8
    IGNORED = 10       # duplicate run key, live lock, bot input (7.6)


class FactoryExit(Exception):
    """Raise to leave the CLI with a given exit code and message."""

    def __init__(self, code: Exit, message: str):
        super().__init__(message)
        self.code = code
        self.message = message
