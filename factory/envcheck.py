"""Environment allowlist. Design 11.4.

Each cloud job aborts on any variable that is neither the runner's own nor
in FACTORY_ALLOWED. It also aborts on secrets the job should not hold.
Child processes get an environment built from an allowlist.
"""

from __future__ import annotations

import re
from typing import Mapping

FACTORY_INPUTS = ("FACTORY_KEY", "FACTORY_PHASE_HINT", "FACTORY_FRAMEWORK")
FACTORY_SECRETS = ("FACTORY_TRACKER_TOKEN", "FACTORY_GIT_TOKEN", "FACTORY_MODEL_TOKEN")
FACTORY_ALLOWED = (*FACTORY_SECRETS, "FACTORY_CONFIG", "FACTORY_WORKDIR", *FACTORY_INPUTS)

# Which secrets each job may hold (11.4).
JOB_SECRETS: dict[str, tuple[str, ...]] = {
    "guard": ("FACTORY_TRACKER_TOKEN", "FACTORY_GIT_TOKEN"),
    "fetch": ("FACTORY_TRACKER_TOKEN",),
    "agent": ("FACTORY_MODEL_TOKEN",),
    "check": (),
    "test": (),
    "publish": ("FACTORY_TRACKER_TOKEN", "FACTORY_GIT_TOKEN"),
    "failure": ("FACTORY_TRACKER_TOKEN",),
}

# The GitHub runner's own variables. Provisional: names only, no wildcards,
# so an unknown variable aborts the job (fail closed). Spike S4 records a
# real runner's environment, and the host adapter (step 2) owns the list.
GITHUB_RUNNER_VARS = (
    "CI", "GITHUB_ACTION", "GITHUB_ACTION_PATH", "GITHUB_ACTION_REPOSITORY", "GITHUB_ACTIONS",
    "GITHUB_ACTOR", "GITHUB_ACTOR_ID", "GITHUB_API_URL", "GITHUB_BASE_REF", "GITHUB_ENV",
    "GITHUB_EVENT_NAME", "GITHUB_EVENT_PATH", "GITHUB_GRAPHQL_URL", "GITHUB_HEAD_REF", "GITHUB_JOB",
    "GITHUB_OUTPUT", "GITHUB_PATH", "GITHUB_REF", "GITHUB_REF_NAME", "GITHUB_REF_PROTECTED",
    "GITHUB_REF_TYPE", "GITHUB_REPOSITORY", "GITHUB_REPOSITORY_ID", "GITHUB_REPOSITORY_OWNER",
    "GITHUB_REPOSITORY_OWNER_ID", "GITHUB_RETENTION_DAYS", "GITHUB_RUN_ATTEMPT", "GITHUB_RUN_ID",
    "GITHUB_RUN_NUMBER", "GITHUB_SERVER_URL", "GITHUB_SHA", "GITHUB_STATE", "GITHUB_STEP_SUMMARY",
    "GITHUB_TRIGGERING_ACTOR", "GITHUB_WORKFLOW", "GITHUB_WORKFLOW_REF", "GITHUB_WORKFLOW_SHA",
    "GITHUB_WORKSPACE",
    "RUNNER_ARCH", "RUNNER_DEBUG", "RUNNER_ENVIRONMENT", "RUNNER_NAME", "RUNNER_OS", "RUNNER_TEMP",
    "RUNNER_TOOL_CACHE", "RUNNER_WORKSPACE", "RUNNER_TRACKING_ID", "RUNNER_PERFLOG",
    "HOME", "PATH", "SHELL", "USER", "LOGNAME", "LANG", "LC_ALL", "LC_CTYPE", "TZ", "PWD", "OLDPWD",
    "SHLVL", "TMPDIR", "TERM", "HOSTNAME", "_", "ImageOS", "ImageVersion", "AGENT_TOOLSDIRECTORY",
    "DEBIAN_FRONTEND", "XDG_CONFIG_HOME", "XDG_RUNTIME_DIR", "INVOCATION_ID", "JOURNAL_STREAM",
    "SYSTEMD_EXEC_PID",
)

# Never passed to a child unless an adapter or framework `env` sets it.
CHILD_DROP = re.compile(
    r"GIT_CONFIG_.*|GIT_.*|.*_PROXY|.*_proxy|SSL_CERT_FILE|SSL_CERT_DIR|CURL_CA_BUNDLE|"
    r"REQUESTS_CA_BUNDLE|NODE_EXTRA_CA_CERTS|PYTHON.*|LD_.*|DYLD_.*|FACTORY_.*"
)
CHILD_KEEP = ("PATH", "LANG", "LC_ALL", "TZ", "TMPDIR")


# A runner variable that looks like a secret still aborts the job.
SECRET_LIKE = re.compile(r".*(TOKEN|SECRET|PASSWORD|PASSWD|CREDENTIAL|_KEY)(_[A-Z0-9]+)?")


def check_job_env(job: str, environ: Mapping[str, str], runner_vars: tuple[str, ...] = GITHUB_RUNNER_VARS) -> list[str]:
    """Return problems. Empty means the job may run."""
    if job not in JOB_SECRETS:
        return [f"unknown job {job!r}"]
    runner = set(runner_vars)
    problems = []
    for name in sorted(environ):
        if name in FACTORY_ALLOWED:
            if name in FACTORY_SECRETS and name not in JOB_SECRETS[job]:
                problems.append(f"{name} must not be present in the {job} job")
            continue
        if SECRET_LIKE.fullmatch(name):
            problems.append(f"{name} looks like a secret and is not on the factory allowlist")
            continue
        if name in runner:
            continue
        problems.append(f"{name} is neither a runner variable nor on the factory allowlist")
    return problems


def child_env(environ: Mapping[str, str], extra: Mapping[str, str] | None = None) -> dict[str, str]:
    """Environment for a child process: a few safe variables plus `extra`."""
    out = {k: environ[k] for k in CHILD_KEEP if k in environ and not CHILD_DROP.fullmatch(k)}
    out.update(extra or {})
    return out
