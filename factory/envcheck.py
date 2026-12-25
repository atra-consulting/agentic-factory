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
# FACTORY_MODEL_URL: the egress proxy's address for the agent job (S4; step 5
# choice, not in the design's list).
# The failure job's inputs (step 8 choice, not in the design's list): each
# job's exit code, and the guard's run key and phase, all from job outputs.
FAILURE_INPUTS = ("FACTORY_EXITS", "FACTORY_RUNKEY", "FACTORY_PHASE", "FACTORY_RUN")
FACTORY_ALLOWED = (*FACTORY_SECRETS, "FACTORY_CONFIG", "FACTORY_WORKDIR", "FACTORY_MODEL_URL", *FACTORY_INPUTS,
                   *FAILURE_INPUTS)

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
    # Runner internals seen on ubuntu-24.04 hosted runners (spike S4).
    "ACTIONS_ORCHESTRATION_ID", "ACTIONS_RUNNER_ACTION_ARCHIVE_CACHE",
    "ACTIONS_RUNNER_RETURN_JOB_RESULT_FOR_HOSTED", "ENABLE_RUNNER_TRACING", "GITHUB_ACTION_REF",
    "GITHUB_ARTIFACTS", "GITHUB_ARTIFACTS_LIST", "HCA_CLOUD_PROVIDER", "MEMORY_PRESSURE_WATCH",
    "MEMORY_PRESSURE_WRITE",
    # Tool paths and flags of the hosted runner image (spike S4). Not secrets;
    # child processes never get them (CHILD_KEEP).
    "ACCEPT_EULA", "ANDROID_HOME", "ANDROID_NDK", "ANDROID_NDK_HOME", "ANDROID_NDK_LATEST_HOME",
    "ANDROID_NDK_ROOT", "ANDROID_SDK_ROOT", "ANT_HOME", "AZURE_EXTENSION_DIR",
    "BOOTSTRAP_HASKELL_NONINTERACTIVE", "CHROMEWEBDRIVER", "CHROME_BIN", "DOTNET_MULTILEVEL_LOOKUP",
    "DOTNET_NOLOGO", "DOTNET_SKIP_FIRST_TIME_EXPERIENCE", "EDGEWEBDRIVER", "GECKOWEBDRIVER",
    "GHCUP_INSTALL_BASE_PREFIX", "GRADLE_HOME", "HOMEBREW_CLEANUP_PERIODIC_FULL_DAYS",
    "HOMEBREW_NO_AUTO_UPDATE", "JAVA_HOME", "NVM_DIR", "PIPX_BIN_DIR", "PIPX_HOME",
    "POWERSHELL_DISTRIBUTION_CHANNEL", "PSModulePath", "SELENIUM_JAR_PATH", "SGX_AESM_ADDR",
    "SWIFT_PATH", "USE_BAZEL_FALLBACK_VERSION", "VCPKG_INSTALLATION_ROOT",
)

# Versioned tool paths on the hosted image. Narrow on purpose: digits only.
RUNNER_VERSIONED = re.compile(r"JAVA_HOME_[0-9]{1,3}_(X64|ARM64)|GOROOT_[0-9]{1,2}_[0-9]{1,3}_(X64|ARM64)")

# Never passed to a child unless an adapter or framework `env` sets it.
CHILD_DROP = re.compile(
    r"GIT_CONFIG_.*|GIT_.*|.*_PROXY|.*_proxy|SSL_CERT_FILE|SSL_CERT_DIR|CURL_CA_BUNDLE|"
    r"REQUESTS_CA_BUNDLE|NODE_EXTRA_CA_CERTS|PYTHON.*|LD_.*|DYLD_.*|FACTORY_.*"
)
CHILD_KEEP = ("PATH", "LANG", "LC_ALL", "TZ", "TMPDIR")

# A framework `env` block may set only its own variables (allowlist): names
# with the framework's prefix, plus generic telemetry opt-outs. Anything
# else could steer the harness, its runtime or the network path.
FRAMEWORK_ENV_PREFIXES = {"openspec": ("OPENSPEC_",), "speckit": ("SPECKIT_", "SPECIFY_"), "bmad": ("BMAD_",)}
GENERIC_FRAMEWORK_ENV = ("DO_NOT_TRACK",)
ENV_NAME = re.compile(r"[A-Z][A-Z0-9_]{0,63}")


# Names the harness adapter sets itself. Config may neither set nor unset them.
HARNESS_CORE_ENV = frozenset({"HOME", "ANTHROPIC_API_KEY", "ANTHROPIC_BASE_URL", "PATH",
                              "CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC", "DISABLE_AUTOUPDATER", "DISABLE_TELEMETRY"})


def forbidden_env_problem(name: str, value: str, frameworks) -> str | None:
    """`forbidden_env`: "" unsets a name; a value may only go to a name that
    the framework allowlist accepts (choice 28), never to a core name."""
    if name in HARNESS_CORE_ENV:
        return "is set by the harness adapter"
    if value != "" and all(framework_env_problem(fw, name) is not None for fw in frameworks):
        return "may only be unset (\"\"): no framework allowlist accepts it"
    return None


def framework_env_problem(framework: str, name: str) -> str | None:
    """Why `framework`'s env block may not set `name`, or None."""
    if not ENV_NAME.fullmatch(name):
        return "must be an upper-case variable name"
    if SECRET_LIKE.fullmatch(name):
        return "looks like a secret; frameworks get no secrets"
    prefixes = FRAMEWORK_ENV_PREFIXES.get(framework, ())
    if name in GENERIC_FRAMEWORK_ENV or any(name.startswith(p) and len(name) > len(p) for p in prefixes):
        return None
    allowed = ", ".join([*(f"{p}*" for p in prefixes), *GENERIC_FRAMEWORK_ENV])
    return f"is not a {framework} variable (allowed: {allowed})"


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
            elif name in FAILURE_INPUTS and job != "failure":
                problems.append(f"{name} belongs to the failure job only")
            continue
        if SECRET_LIKE.fullmatch(name):
            problems.append(f"{name} looks like a secret and is not on the factory allowlist")
            continue
        if name in runner or (runner_vars is GITHUB_RUNNER_VARS and RUNNER_VERSIONED.fullmatch(name)):
            continue
        problems.append(f"{name} is neither a runner variable nor on the factory allowlist")
    return problems


def child_env(environ: Mapping[str, str], extra: Mapping[str, str] | None = None) -> dict[str, str]:
    """Environment for a child process: a few safe variables plus `extra`."""
    out = {k: environ[k] for k in CHILD_KEEP if k in environ and not CHILD_DROP.fullmatch(k)}
    out.update(extra or {})
    return out
