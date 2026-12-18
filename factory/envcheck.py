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

# A provisional list of the GitHub runner's own variables. The host adapter
# owns the final list (build step 2). Patterns are full matches.
GITHUB_RUNNER_VARS = (
    r"GITHUB_[A-Z0-9_]+", r"RUNNER_[A-Z0-9_]+", r"ACTIONS_[A-Z0-9_]+", r"CI",
    r"HOME", r"PATH", r"SHELL", r"USER", r"LOGNAME", r"LANG", r"LC_[A-Z_]+", r"TZ",
    r"PWD", r"OLDPWD", r"SHLVL", r"TMPDIR", r"TERM", r"HOSTNAME", r"_",
    r"ImageOS", r"ImageVersion", r"AGENT_TOOLSDIRECTORY", r"DEBIAN_FRONTEND",
    r"JAVA_HOME[A-Z0-9_]*", r"ANDROID_[A-Z0-9_]+", r"GOROOT[A-Z0-9_]*", r"PIPX_[A-Z0-9_]+",
    r"XDG_[A-Z_]+", r"DOTNET_[A-Z0-9_]+", r"POWERSHELL_[A-Z0-9_]+", r"CONDA", r"VCPKG_INSTALLATION_ROOT",
    r"SELENIUM_JAR_PATH", r"CHROMEWEBDRIVER", r"EDGEWEBDRIVER", r"GECKOWEBDRIVER", r"BOOTSTRAP_HASKELL_NONINTERACTIVE",
    r"GHCUP_INSTALL_BASE_PREFIX", r"NVM_DIR", r"SWIFT_PATH", r"ACCEPT_EULA", r"AZURE_EXTENSION_DIR",
    r"GRADLE_HOME", r"ANT_HOME", r"M2_HOME", r"LEIN_HOME", r"LEIN_JAR", r"HOMEBREW_[A-Z0-9_]+",
    r"INVOCATION_ID", r"JOURNAL_STREAM", r"SYSTEMD_EXEC_PID", r"MEMORY_PRESSURE_[A-Z_]+",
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
    runner = [re.compile(p) for p in runner_vars]
    problems = []
    for name in sorted(environ):
        if name in FACTORY_ALLOWED:
            if name in FACTORY_SECRETS and name not in JOB_SECRETS[job]:
                problems.append(f"{name} must not be present in the {job} job")
            continue
        if SECRET_LIKE.fullmatch(name):
            problems.append(f"{name} looks like a secret and is not on the factory allowlist")
            continue
        if any(p.fullmatch(name) for p in runner):
            continue
        problems.append(f"{name} is neither a runner variable nor on the factory allowlist")
    return problems


def child_env(environ: Mapping[str, str], extra: Mapping[str, str] | None = None) -> dict[str, str]:
    """Environment for a child process: a few safe variables plus `extra`."""
    out = {k: environ[k] for k in CHILD_KEEP if k in environ and not CHILD_DROP.fullmatch(k)}
    out.update(extra or {})
    return out
