"""Shipped lists and defaults. Design 8.6, 7.1, 7.9, 10.3.

Config adds to these lists. It never removes from them.
"""

# States of 7.1. `test` only when phases.test.enabled is true.
STATES = (
    "backlog", "intent", "intent_waiting", "intent_review",
    "spec", "spec_waiting", "spec_review",
    "plan", "plan_waiting", "plan_review",
    "build", "build_waiting", "build_failed",
    "test", "code_review", "done", "stopped",
)
# On GitHub Issues these two are not label-mapped (8.6).
GITHUB_UNMAPPED_STATES = ("backlog", "done")

TRACKER_TYPES = ("jira-cloud", "github-issues", "youtrack")
HOST_TYPES = ("github", "bitbucket-cloud", "gitlab")
HARNESS_TYPES = ("claude-code", "copilot-cli", "codex")
FRAMEWORKS = ("openspec", "speckit", "bmad")
PHASES = ("refine", "intent", "spec", "plan", "build", "test")
QUESTION_PHASES = ("refine", "intent", "spec", "plan", "build")
EAGERNESS = ("never", "blockers", "unclear", "interview")
COMMENT_AUTHOR_NAMES = (
    "gate1_actors", "intent_approvers", "spec_approvers",
    "plan_approvers", "codeowners", "write",
)
ATTACH_MODES = ("none", "copy")

DOD_FILES = ("intent.md", "spec.md", "plan.md", "build.md", "test.md", "pr.md")

# Harness config names. A core list that config cannot shorten, and that
# stays protected even inside a framework's doc_paths (8.6).
CORE_HARNESS_PATHS = (
    r"(^|/)agents(\.override)?\.md$", r"(^|/)\.agents/", r"(^|/)claude(\.local)?\.md$",
    r"(^|/)gemini\.md$", r"(^|/)\.claude/", r"(^|/)\.mcp\.json$",
    r"(^|/)\.cursor/", r"(^|/)\.cursorrules$", r"(^|/)\.windsurfrules$", r"(^|/)\.codex/",
    r"(^|/)\.gemini/", r"(^|/)opencode\.json$", r"(^|/)\.opencode/", r"(^|/)\.windsurf/",
    r"(^|/)\.clinerules", r"(^|/)\.kiro/",
)

SHIPPED_PROTECTED_PATHS = (
    r"^\.factory/", r"^\.github/", r"^\.gitlab/", r"^\.gitlab-ci\.yml$", r"^bitbucket-pipelines\.yml$",
    r"(^|/)jenkinsfile$", r"^\.circleci/", r"^azure-pipelines\.yml$", r"^\.buildkite/",
    r"^\.pre-commit-config\.yaml$", r"^\.husky/", r"(^|/)codeowners$",
    *CORE_HARNESS_PATHS,
    r"^\.specify/", r"^_bmad/", r"^openspec/config\.yaml$", r"(^|/)(docker|container)file[^/]*$",
    r"(^|/)docker-compose[^/]*$", r"(^|/)compose\.ya?ml$",
    r"(^|/)\.devcontainer(/|\.json$)", r"(^|/)\.vscode/", r"^\.gitmodules$", r"(^|/)\.gitattributes$",
    r"(^|/)\.pnpmfile\.cjs$", r"(^|/)\.tool-versions$", r"(^|/)gradle\.properties$", r"(^|/)\.env",
    r"(^|/)(gnu)?makefile$",
    r"(^|/)lefthook[^/]*\.ya?ml$", r"(^|/)\.githooks/", r"(^|/)\.?mise\.toml$",
    r"(^|/)\.cargo/config(\.toml)?$", r"(^|/)directory\.build\.[^/]*$",
    r"(^|/)package\.json$", r"(^|/)pyproject\.toml$",
    r"(^|/)(package-lock\.json|yarn\.lock|pnpm-lock\.yaml|uv\.lock|poetry\.lock)$",
    r"(^|/)(go\.mod|go\.sum|cargo\.toml|cargo\.lock|gemfile|gemfile\.lock)$",
    r"(^|/)requirements[^/]*\.txt$", r"(^|/)pipfile(\.lock)?$", r"(^|/)composer\.(json|lock)$",
    r"(^|/)bun\.lockb?$", r"(^|/)libs\.versions\.toml$", r"(^|/)nuget\.config$",
    r"(^|/)directory\.packages\.props$",
    r"(^|/)\.npmrc$", r"(^|/)\.yarnrc\.yml$", r"(^|/)gradle-wrapper\.properties$", r"(^|/)\.mvn/",
    r"(^|/)(build|settings)\.gradle", r"(^|/)pom\.xml$",
    r"(^|/)(gradlew|mvnw)(\.bat|\.cmd)?$", r"(^|/)(setup\.py|setup\.cfg|tox\.ini|noxfile\.py|build\.rs)$",
)

SHIPPED_FORBIDDEN_FLAGS = {
    "claude-code": ("--dangerously-skip-permissions", "--permission-mode=bypassPermissions",
                    "--permission-prompt-tool"),
    "copilot-cli": ("--allow-all", "--yolo", "--allow-all-tools", "--allow-all-paths",
                    "--allow-all-urls", "--assisted-approval", "--trust-folder"),
    "codex": ("--sandbox=danger-full-access", "--dangerously-bypass-approvals-and-sandbox",
              "--yolo", "--full-auto"),
    "cursor-cli": ("--force", "-f", "--yolo", "--sandbox=disabled", "--approve-mcps"),
}

SHIPPED_FORBIDDEN_ENV = {
    "COPILOT_ALLOW_ALL": "",
    "COPILOT_ASSISTED_APPROVAL": "",
    "SPECKIT_COPILOT_ALLOW_ALL_TOOLS": "0",
}

CAP_DEFAULTS = {
    "max_runs_per_ticket_per_day": 10,
    "max_runs_per_repo_per_day": 50,
    "max_patch_bytes": 500000,
    "step_minutes": 20,
    "max_turns": 50,
    "max_intent_chars": 300,
    "max_comment_chars": 30000,
    "max_ticket_chars": 20000,
    "max_question_chars": 500,
}

DEFAULT_COMMENT_AUTHORS = ("gate1_actors", "intent_approvers", "spec_approvers",
                           "plan_approvers", "codeowners")

# Interpreters, runners, shells and wrappers: no `shell(prefix:...)` entry
# may name them (9.1). The design lists examples; this list is wider on
# purpose. Names compare case-insensitively, without `.exe`. Any name that
# starts with one of PREFIX_REFUSED_STEMS is refused too.
PREFIX_REFUSED = (
    # the design's examples
    "python", "python3", "uv", "node", "npx", "bash", "sh",
    # shells
    "zsh", "dash", "ksh", "mksh", "fish", "csh", "tcsh", "ash", "busybox", "pwsh", "powershell", "cmd",
    # wrappers that run another program
    "env", "xargs", "sudo", "doas", "su", "nohup", "timeout", "nice", "ionice", "exec", "command",
    "eval", "time", "stdbuf", "setsid", "chroot", "unshare", "nsenter", "script", "watch", "parallel",
    "find", "git", "ssh", "docker", "podman", "kubectl",
    # interpreters
    "pypy", "perl", "ruby", "php", "lua", "luajit", "deno", "bun", "java", "jshell", "groovy", "kotlin",
    "scala", "osascript", "rscript", "tclsh", "wish", "awk", "gawk", "mawk", "nawk", "sed", "expect",
    "dotnet", "pwsh-preview", "julia", "elixir", "erl", "ghc", "runghc", "swift", "go",
    # package and task runners
    "uvx", "pipx", "pip", "pip3", "poetry", "pdm", "hatch", "tox", "nox", "conda", "mamba",
    "npm", "pnpm", "pnpx", "yarn", "bunx", "corepack", "cargo", "rustc", "gradle", "gradlew", "mvn",
    "mvnw", "make", "gmake", "cmake", "ninja", "bazel", "just", "task", "rake", "bundle", "gem",
    "composer", "mix", "sbt", "lein",
)
# Shell entries are an allowlist (9.1: "Shell only for exact framework
# commands"): every shell entry names one of these framework CLIs. A prefix
# entry also needs at least one fixed subcommand. The denylist above stays
# as a second layer.
FRAMEWORK_PROGRAMS = ("openspec", "specify")
PREFIX_REFUSED_STEMS = ("python", "pypy", "node", "perl", "ruby", "php", "pip", "lua", "java", "bash")

PROMPT_PLACEHOLDERS = ("ticket_block", "change")

# Shipped framework blocks (10.3). Only OpenSpec has a filled block today.
# Spec and plan prompts and the tool lists wait for spike S1. The version
# pin is null: a project sets it before `enabled` turns true.
SHIPPED_FRAMEWORK_BLOCKS = {
    "openspec": {
        "version": None,
        "spec_change_re": r"^openspec/changes/(?!archive/)([a-z0-9-]+)/",
        "doc_paths": [r"^openspec/changes/(?!archive/)"],
        "spec_files": [r"^proposal\.md$", r"^specs/"],
        "plan_files": [r"^design\.md$", r"^tasks\.md$"],
        "spec_required": ["proposal.md"],
        "plan_required": ["tasks.md"],
        "spec_main": "proposal.md",
        "intent_skill": None,
        "spec_skill": "/opsx:propose",
        "plan_skill": None,
        "test_skill": None,
        "intent_file": "intent.md",
        "test_file": "test.md",
        "spec_prompts": [],
        "plan_prompts": [],
        "build_prompts": ["/openspec-apply-change {change}"],
        "revise_prompt": None,
        "plan_tools": [],
        "build_tools": [],
        "build_writable_spec": "task check-offs",
        "env": {"OPENSPEC_TELEMETRY": "0"},
        "forbidden_env": {},
    },
}

# Marker folders that show a framework is present in a repo (13.6, 13.9).
FRAMEWORK_MARKER_DIRS = {"openspec": "openspec", "speckit": ".specify", "bmad": "_bmad"}
