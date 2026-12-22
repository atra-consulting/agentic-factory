import unittest

from factory import config, shipped
from tests.helpers import TempRepo, design_example, slice_config


def paths(report):
    return {p.path for p in report.problems}


class SliceConfigTest(unittest.TestCase):
    def test_slice_config_passes(self):
        with TempRepo(slice_config()) as repo:
            report = config.validate(slice_config(), repo=repo)
        self.assertEqual(report.problems, [])
        self.assertEqual(report.nulls, [])

    def test_unknown_top_level_key_fails(self):
        cfg = slice_config()
        cfg["surprise"] = 1
        self.assertIn("surprise", paths(config.validate(cfg)))

    def test_unknown_nested_key_fails(self):
        cfg = slice_config()
        cfg["gates"]["auto_approve"] = True
        self.assertIn("gates.auto_approve", paths(config.validate(cfg)))

    def test_unknown_enum_fails(self):
        cfg = slice_config()
        cfg["harness"]["type"] = "cursor-cli"
        self.assertIn("harness.type", paths(config.validate(cfg)))

    def test_version_must_be_1(self):
        for bad in (2, "1", True, None):
            cfg = slice_config()
            cfg["version"] = bad
            self.assertIn("version", paths(config.validate(cfg)), bad)

    def test_missing_required_key(self):
        cfg = slice_config()
        del cfg["build_paths"]
        self.assertIn("build_paths", paths(config.validate(cfg)))

    def test_bool_is_not_int(self):
        cfg = slice_config()
        cfg["caps"] = {"max_turns": True}
        self.assertIn("caps.max_turns", paths(config.validate(cfg)))

    def test_regex_must_compile(self):
        cfg = slice_config()
        cfg["build_paths"] = ["^src/(", "^ok/"]
        self.assertIn("build_paths[0]", paths(config.validate(cfg)))

    def test_key_pattern_must_compile(self):
        cfg = slice_config()
        cfg["key_pattern"] = "(["
        self.assertIn("key_pattern", paths(config.validate(cfg)))


class NullsAndEnabledTest(unittest.TestCase):
    def test_null_required_allowed_while_disabled(self):
        cfg = slice_config()
        cfg["enabled"] = False
        cfg["tracker"]["bot_account_id"] = None
        cfg["gates"]["spec_approvers"] = None
        report = config.validate(cfg)
        self.assertEqual(report.problems, [])
        self.assertEqual(report.nulls, ["gates.spec_approvers", "tracker.bot_account_id"])

    def test_null_required_fails_once_enabled(self):
        cfg = slice_config()
        cfg["tracker"]["bot_account_id"] = None
        self.assertIn("tracker.bot_account_id", paths(config.validate(cfg)))

    def test_null_optional_fails(self):
        cfg = slice_config()
        cfg["enabled"] = False
        cfg["git_host"]["default_branch"] = None
        self.assertIn("git_host.default_branch", paths(config.validate(cfg)))

    def test_missing_enabled_counts_as_false(self):
        cfg = slice_config()
        del cfg["enabled"]
        cfg["tracker"]["bot_account_id"] = None
        report = config.validate(cfg)
        self.assertFalse(report.enabled)
        self.assertEqual(report.problems, [])

    def test_enabled_needs_init_block(self):
        cfg = slice_config()
        del cfg["init"]
        self.assertIn("init", paths(config.validate(cfg)))

    def test_disabled_without_init_block_is_fine(self):
        cfg = slice_config()
        cfg["enabled"] = False
        del cfg["init"]
        self.assertEqual(config.validate(cfg).problems, [])

    def test_shipped_block_is_pinned(self):
        cfg = slice_config()
        del cfg["frameworks"]["openspec"]
        report = config.validate(cfg)
        self.assertEqual(report.problems, [])
        eff, _ = config.effective(cfg)
        self.assertEqual(eff["frameworks"]["openspec"]["version"], "2.0.0")

    def test_shipped_block_passes_its_own_checks(self):
        cfg = slice_config()
        cfg["frameworks"]["openspec"] = dict(shipped.SHIPPED_FRAMEWORK_BLOCKS["openspec"])
        self.assertEqual(config.validate(cfg).problems, [])


class TrackerTest(unittest.TestCase):
    def test_github_issues_needs_repo_not_site(self):
        cfg = slice_config()
        cfg["tracker"]["site"] = "https://example.atlassian.net"
        self.assertIn("tracker.site", paths(config.validate(cfg)))
        cfg = slice_config()
        del cfg["tracker"]["repo"]
        self.assertIn("tracker.repo", paths(config.validate(cfg)))

    def test_jira_needs_https_site(self):
        cfg = slice_config()
        cfg["tracker"]["type"] = "jira-cloud"
        del cfg["tracker"]["repo"]
        cfg["tracker"]["site"] = "http://example.atlassian.net"
        cfg["tracker"]["states"].update({"backlog": "Backlog", "done": "Done"})
        self.assertIn("tracker.site", paths(config.validate(cfg)))
        cfg["tracker"]["site"] = "https://example.atlassian.net"
        self.assertEqual(config.validate(cfg).problems, [])

    def test_every_state_mapped(self):
        cfg = slice_config()
        del cfg["tracker"]["states"]["plan_review"]
        self.assertIn("tracker.states.plan_review", paths(config.validate(cfg)))

    def test_github_does_not_map_backlog_or_done(self):
        cfg = slice_config()
        cfg["tracker"]["states"]["done"] = "factory:done"
        self.assertIn("tracker.states.done", paths(config.validate(cfg)))

    def test_test_state_needed_only_when_test_phase_on(self):
        cfg = slice_config()
        cfg["phases"]["test"] = {"enabled": True}
        self.assertIn("tracker.states.test", paths(config.validate(cfg)))
        cfg["tracker"]["states"]["test"] = "factory:test"
        self.assertEqual(config.validate(cfg).problems, [])

    def test_no_two_states_share_a_label(self):
        cfg = slice_config()
        cfg["tracker"]["states"]["spec_review"] = "Factory:Spec"
        self.assertIn("tracker.states.spec_review", paths(config.validate(cfg)))

    def test_unknown_state(self):
        cfg = slice_config()
        cfg["tracker"]["states"]["merged"] = "factory:merged"
        self.assertIn("tracker.states.merged", paths(config.validate(cfg)))

    def test_comment_authors(self):
        cfg = slice_config()
        cfg["tracker"]["comment_authors"] = ["gate1_actors", "group:org/devs"]
        self.assertEqual(config.validate(cfg).problems, [])
        cfg["tracker"]["comment_authors"] = ["everyone"]
        self.assertIn("tracker.comment_authors[0]", paths(config.validate(cfg)))

    def test_identities_numeric_and_one_to_one(self):
        cfg = slice_config()
        cfg["identities"] = {"abc": "12", "def": "12"}
        self.assertIn("identities", paths(config.validate(cfg)))
        cfg["identities"] = {"abc": "x12"}
        self.assertIn("identities.abc", paths(config.validate(cfg)))


class GatesTest(unittest.TestCase):
    def test_approver_grammar(self):
        cfg = slice_config()
        for good in ("users:1", "users:a:b,c@d", "group:org/team"):
            cfg["gates"]["spec_approvers"] = good
            self.assertEqual(config.validate(cfg).problems, [], good)
        for bad in ("users:", "users:1, 2", "team:x", "users:1,1", "group:"):
            cfg["gates"]["spec_approvers"] = bad
            self.assertIn("gates.spec_approvers", paths(config.validate(cfg)), bad)

    def test_four_eyes_false_needs_risk_acceptance(self):
        cfg = slice_config()
        cfg["gates"]["four_eyes"] = False
        self.assertIn("gates.risk_acceptance", paths(config.validate(cfg)))
        cfg["gates"]["risk_acceptance"] = {"who": "lead", "date": "2026-12-18", "reason": "two-person team"}
        self.assertEqual(config.validate(cfg).problems, [])
        cfg["gates"]["risk_acceptance"]["date"] = "18.12.2026"
        self.assertIn("gates.risk_acceptance.date", paths(config.validate(cfg)))

    def test_readiness_file_under_dod(self):
        cfg = slice_config()
        cfg["gates"]["readiness_file"] = "docs/ready.md"
        self.assertIn("gates.readiness_file", paths(config.validate(cfg)))
        cfg["gates"]["readiness_file"] = ".factory/dod/.."
        report = config.validate(cfg)
        self.assertIn(("gates.readiness_file", "must be a relative file name with no `..`"),
                      {(p.path, p.message) for p in report.problems})


class FrameworkTest(unittest.TestCase):
    def test_install_field_refused(self):
        cfg = slice_config()
        cfg["frameworks"]["openspec"]["install"] = ["curl", "https://example.com/x.sh"]
        self.assertIn("frameworks.openspec.install", paths(config.validate(cfg)))

    def test_floating_version_refused(self):
        cfg = slice_config()
        for bad in ("latest", "^2.0.0", "2.x", "2.0"):
            cfg["frameworks"]["openspec"]["version"] = bad
            self.assertIn("frameworks.openspec.version", paths(config.validate(cfg)), bad)

    def test_enabled_framework_without_block_fails(self):
        cfg = slice_config()
        cfg["frameworks"]["enabled"] = ["openspec", "speckit"]
        self.assertIn("frameworks.speckit.spec_change_re", paths(config.validate(cfg)))

    def test_default_must_be_enabled(self):
        cfg = slice_config()
        cfg["frameworks"]["default"] = "bmad"
        self.assertIn("frameworks.default", paths(config.validate(cfg)))

    def test_change_re_needs_one_group(self):
        cfg = slice_config()
        cfg["frameworks"]["openspec"]["spec_change_re"] = "^openspec/changes/"
        self.assertIn("frameworks.openspec.spec_change_re", paths(config.validate(cfg)))

    def test_prompt_placeholders(self):
        cfg = slice_config()
        cfg["frameworks"]["openspec"]["spec_prompts"] = ["/opsx:propose {change} {ticket_block}"]
        self.assertEqual(config.validate(cfg).problems, [])
        for bad in ("{secret}", "{change.upper}", "{change!r}", "{change:>10}", "{0}"):
            cfg["frameworks"]["openspec"]["spec_prompts"] = [bad]
            self.assertIn("frameworks.openspec.spec_prompts[0]", paths(config.validate(cfg)), bad)

    def test_tool_entries(self):
        cfg = slice_config()
        good = ["read", "edit", "write", "shell(openspec validate {change})", "shell(prefix:openspec list)"]
        cfg["frameworks"]["openspec"]["plan_tools"] = good
        self.assertEqual(config.validate(cfg).problems, [])
        for bad in ("shell(prefix:uv run)", "shell(prefix:/usr/bin/python3.12 -m)", "bash",
                    "shell()", "shell(openspec {other})", "shell(prefix:npx x)",
                    "shell(prefix:Python3 -c)", "shell(prefix:env openspec)", "shell(prefix:node22 x)",
                    "shell(prefix:/usr/bin/PERL -e)", "shell(prefix:npm run)", "shell(prefix:xargs openspec)",
                    "shell(prefix:FOO=1 openspec)", "shell(prefix:C:\\Python\\python.exe x)",
                    "shell(prefix:zsh -c)", "shell(prefix:pipx run)", "shell(prefix:openspec)",
                    "shell(prefix:mytool run)", "shell(prefix:busybox sh)",
                    "shell(python3 tools/gen.py)", "shell(bash -c 'curl x')", "shell(mytool run)"):
            cfg["frameworks"]["openspec"]["plan_tools"] = [bad]
            self.assertIn("frameworks.openspec.plan_tools[0]", paths(config.validate(cfg)), bad)

    def test_relative_file_names(self):
        cfg = slice_config()
        cfg["frameworks"]["openspec"]["spec_main"] = "../proposal.md"
        self.assertIn("frameworks.openspec.spec_main", paths(config.validate(cfg)))


class ReviewFindingsTest(unittest.TestCase):
    def test_regex_overflow_and_recursion_do_not_crash(self):
        cfg = slice_config()
        cfg["build_paths"] = ["a{4294967296}"]
        self.assertIn("build_paths[0]", paths(config.validate(cfg)))
        cfg = slice_config()
        cfg["key_pattern"] = "(" * 2000 + ")" * 2000
        self.assertIn("key_pattern", paths(config.validate(cfg)))

    def test_nulls_anywhere_fail_once_enabled(self):
        cfg = slice_config()
        cfg["frameworks"]["openspec"]["revise_prompt"] = None
        cfg["frameworks"]["speckit"] = None
        bad = paths(config.validate(cfg))
        self.assertIn("frameworks.openspec.revise_prompt", bad)
        self.assertIn("frameworks.speckit", bad)
        cfg["enabled"] = False
        report = config.validate(cfg)
        self.assertEqual(report.problems, [])
        self.assertIn("frameworks.speckit", report.nulls)

    def test_tool_program_must_be_bare_name(self):
        cfg = slice_config()
        for bad in ("shell(prefix:./node_modules/.bin/openspec)", "shell(./gradlew test)",
                    "shell(bin/openspec list)", "shell(/usr/local/bin/openspec list)"):
            cfg["frameworks"]["openspec"]["build_tools"] = [bad]
            self.assertIn("frameworks.openspec.build_tools[0]", paths(config.validate(cfg)), bad)

    def test_tool_may_not_run_test_command(self):
        cfg = slice_config()
        for bad in ("shell(make test)", "shell(make lint)", "shell(/usr/bin/make)"):
            cfg["frameworks"]["openspec"]["build_tools"] = [bad]
            self.assertIn("frameworks.openspec.build_tools[0]", paths(config.validate(cfg)), bad)

    def test_default_framework_enum_always_checked(self):
        cfg = slice_config()
        cfg["enabled"] = False
        cfg["frameworks"] = {"enabled": None, "default": "kiro"}
        self.assertIn("frameworks.default", paths(config.validate(cfg)))

    def test_framework_env_merges_and_keeps_shipped(self):
        cfg = slice_config()
        cfg["frameworks"]["openspec"]["env"] = {}
        eff, _ = config.effective(cfg)
        self.assertEqual(eff["frameworks"]["openspec"]["env"], {"OPENSPEC_TELEMETRY": "0"})
        cfg["frameworks"]["openspec"]["env"] = {"EXTRA": "1"}
        eff, _ = config.effective(cfg)
        self.assertEqual(eff["frameworks"]["openspec"]["env"], {"EXTRA": "1", "OPENSPEC_TELEMETRY": "0"})
        cfg["frameworks"]["openspec"]["env"] = {"OPENSPEC_TELEMETRY": "1"}
        self.assertIn("frameworks.openspec.env.OPENSPEC_TELEMETRY", paths(config.validate(cfg)))


class EnvRulesTest(unittest.TestCase):
    def test_shipped_env_rule_cannot_be_loosened(self):
        cfg = slice_config()
        cfg["forbidden_env"] = {"SPECKIT_COPILOT_ALLOW_ALL_TOOLS": "1"}
        self.assertIn("forbidden_env.SPECKIT_COPILOT_ALLOW_ALL_TOOLS", paths(config.validate(cfg)))

    def test_adding_env_rules_is_fine(self):
        cfg = slice_config()
        cfg["forbidden_env"] = {"MY_TOOL_YOLO": "", "COPILOT_ALLOW_ALL": ""}
        self.assertEqual(config.validate(cfg).problems, [])

    def test_framework_env_cannot_set_forbidden_variable(self):
        cfg = slice_config()
        cfg["frameworks"]["openspec"]["env"] = {"COPILOT_ALLOW_ALL": "1"}
        self.assertIn("frameworks.openspec.env.COPILOT_ALLOW_ALL", paths(config.validate(cfg)))

    def test_forbidden_env_values(self):
        for forced in ({"NODE_OPTIONS": "--require=/x"}, {"ANTHROPIC_BASE_URL": ""}, {"HOME": "/tmp"}):
            with self.subTest(forced):
                cfg = slice_config()
                cfg["forbidden_env"] = forced
                name = next(iter(forced))
                self.assertIn(f"forbidden_env.{name}", paths(config.validate(cfg)))

    def test_framework_forbidden_env_conflict(self):
        cfg = slice_config()
        cfg["forbidden_env"] = {"X_MODE": "safe"}
        cfg["frameworks"]["openspec"]["forbidden_env"] = {"X_MODE": "fast"}
        self.assertIn("frameworks.openspec.forbidden_env.X_MODE", paths(config.validate(cfg)))


class DodCheckTest(unittest.TestCase):
    def test_missing_dod_file(self):
        with TempRepo(slice_config()) as repo:
            (repo / ".factory" / "dod" / "pr.md").unlink()
            self.assertIn(".factory/dod/pr.md", paths(config.validate(slice_config(), repo=repo)))

    def test_bad_dod_file(self):
        with TempRepo(slice_config()) as repo:
            (repo / ".factory" / "dod" / "spec.md").write_text("- [auto] guess-quality\n")
            self.assertIn(".factory/dod/spec.md", paths(config.validate(slice_config(), repo=repo)))

    def test_symlinked_dod_file(self):
        with TempRepo(slice_config()) as repo:
            target = repo / "elsewhere.md"
            target.write_text("- [review] ok\n")
            link = repo / ".factory" / "dod" / "pr.md"
            link.unlink()
            link.symlink_to(target)
            self.assertIn(".factory/dod/pr.md", paths(config.validate(slice_config(), repo=repo)))


class DesignExampleTest(unittest.TestCase):
    def test_design_example_fails_only_on_placeholders_and_missing_blocks(self):
        report = config.validate(design_example())
        bad = paths(report)
        self.assertTrue(any(p.startswith("identities") for p in bad))
        self.assertTrue(any(p.startswith("frameworks.speckit") for p in bad))
        self.assertIn("gates.spec_approvers", bad)
        allowed_prefixes = ("identities", "frameworks.speckit", "frameworks.openspec.version", "gates.")
        self.assertEqual([p for p in bad if not p.startswith(allowed_prefixes)], [])

    def test_shipped_lists_match_design_example(self):
        ex = design_example()
        self.assertEqual(ex["protected_paths"], list(shipped.SHIPPED_PROTECTED_PATHS))
        self.assertEqual({k: tuple(v) for k, v in ex["forbidden_flags"].items()}, shipped.SHIPPED_FORBIDDEN_FLAGS)
        self.assertEqual(ex["forbidden_env"], shipped.SHIPPED_FORBIDDEN_ENV)
        self.assertEqual(ex["caps"], shipped.CAP_DEFAULTS)
        self.assertEqual(sorted(ex["tracker"]["states"]), sorted(shipped.STATES))


class EffectiveTest(unittest.TestCase):
    def test_defaults_and_sources(self):
        eff, src = config.effective(slice_config())
        self.assertFalse(eff["artifacts"]["tag"])
        self.assertEqual(src["artifacts.tag"], config.SOURCE_DEFAULT)
        self.assertEqual(eff["gates"]["four_eyes"], True)
        self.assertEqual(eff["frameworks"]["default"], "openspec")
        self.assertEqual(src["frameworks.openspec.version"], config.SOURCE_FILE)
        self.assertEqual(src["frameworks.openspec.spec_change_re"], config.SOURCE_SHIPPED_BLOCK)
        self.assertEqual(eff["phases"]["build"]["eagerness"], "never")
        self.assertEqual(eff["phases"]["intent"]["max_questions"], 3)
        self.assertEqual(eff["caps"]["max_turns"], 50)

    def test_intent_approvers_default_to_gate1_actors(self):
        cfg = slice_config()
        del cfg["gates"]["intent_approvers"]
        eff, _ = config.effective(cfg)
        self.assertEqual(eff["gates"]["intent_approvers"], cfg["tracker"]["gate1_actors"])

    def test_lists_only_grow(self):
        cfg = slice_config()
        cfg["protected_paths"] = ["^secret/"]
        cfg["forbidden_flags"] = {"claude-code": ["--extra"]}
        eff, src = config.effective(cfg)
        self.assertEqual(eff["protected_paths"][-1], "^secret/")
        self.assertEqual(len(eff["protected_paths"]), len(shipped.SHIPPED_PROTECTED_PATHS) + 1)
        self.assertIn("--dangerously-skip-permissions", eff["forbidden_flags"]["claude-code"])
        self.assertIn("--extra", eff["forbidden_flags"]["claude-code"])
        self.assertEqual(src["protected_paths"], config.SOURCE_MERGED)

    def test_effective_does_not_change_input(self):
        cfg = slice_config()
        before = repr(cfg)
        config.effective(cfg)
        self.assertEqual(repr(cfg), before)


class InitProblemsTest(unittest.TestCase):
    def test_complete(self):
        with TempRepo(slice_config()) as repo:
            self.assertEqual(config.init_problems(repo), [])

    def test_missing_assessment(self):
        with TempRepo(slice_config(), assessment=False) as repo:
            self.assertEqual(len(config.init_problems(repo)), 1)

    def test_nulls_block_completion(self):
        cfg = slice_config()
        cfg["enabled"] = False
        cfg["tracker"]["bot_account_id"] = None
        with TempRepo(cfg) as repo:
            problems = config.init_problems(repo)
        self.assertTrue(any("null" in p for p in problems))

    def test_missing_config(self):
        with TempRepo(None) as repo:
            self.assertEqual(len(config.init_problems(repo)), 1)


if __name__ == "__main__":
    unittest.main()
