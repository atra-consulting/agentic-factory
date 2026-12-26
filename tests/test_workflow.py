"""Workflow templates and their lint."""

import re
import unittest

from factory import workflow

D = "sha256:" + "a" * 64
VALUES = {
    "core_url": "https://github.com/example-org/factory/releases/download/v0.1.0/factory.pyz",
    "core_sha256": "b" * 64,
    "harness_image": f"ghcr.io/example-org/factory-harness:1@{D}",
    "proxy_image": f"python:3.12-slim@{D}",
    "test_image": f"ghcr.io/example-org/app-test@{D}",
    "default_branch": "main",
    "label_prefix": "factory:",
    "step_minutes": "20",
}


class RenderTest(unittest.TestCase):
    def test_templates_render_and_pass_the_lint(self):
        for name in workflow.TEMPLATES:
            with self.subTest(name):
                text = workflow.render(name, VALUES)
                report = workflow.lint(text, factory_workflow=name == "factory.yml")
                self.assertEqual(report.failures, [])
                self.assertEqual(report.warnings, [])
                self.assertNotRegex(text, workflow.PLACEHOLDER)

    def test_bad_values_refused(self):
        for key, value in (("core_url", "https://x.example/f.pyz' ; curl evil '"), ("core_url", "http://x/f"),
                           ("core_sha256", "B" * 64), ("harness_image", "ghcr.io/x/harness:latest"),
                           ("default_branch", "main'\nevil"), ("label_prefix", "x' || true || '"),
                           ("step_minutes", "0")):
            with self.subTest(key=key, value=value), self.assertRaises(ValueError):
                name = "factory-events.yml" if key in ("label_prefix", "default_branch") else "factory.yml"
                self.assertIn("{{" + key.replace("step_", "job_") + "}}", workflow.template(name))
                workflow.render(name, VALUES | {key: value})

    def test_missing_value_refused(self):
        with self.assertRaises(ValueError):
            workflow.render("factory.yml", {k: v for k, v in VALUES.items() if k != "core_sha256"})

    def test_job_limits_and_the_failure_condition(self):  # ADR-0047
        jobs = workflow._jobs(workflow.render("factory.yml", VALUES).splitlines())
        for job, body in jobs.items():
            self.assertIn("    timeout-minutes: 25", body, job)
        # The guard writes `proceed` before it can fail, so these conditions keep later jobs off.
        self.assertIn("    if: needs.guard.outputs.proceed == 'true'", jobs["fetch"])
        self.assertIn("    if: needs.guard.outputs.phase == 'build' || needs.guard.outputs.phase == 'test'",
                      jobs["test"])
        for job in ("agent", "check"):
            self.assertFalse([line for line in jobs[job] if line.startswith("    if:")], job)
        # publish names the results it needs: a timed-out job is `cancelled`, not `failure` (ADR-0048).
        start = jobs["publish"].index("    if: >-")
        self.assertEqual(" ".join(line.strip() for line in jobs["publish"][start + 1:start + 4]),
                         "${{ !cancelled() && needs.guard.outputs.proceed == 'true' && "
                         "needs.check.result == 'success' && (needs.test.result == 'success' || "
                         "(needs.test.result == 'skipped' && needs.guard.outputs.phase != 'build' && "
                         "needs.guard.outputs.phase != 'test')) }}")
        # Every phase that runs tests must be named in the publish condition.
        tested = re.findall(r"phase == '(\w+)'", "\n".join(jobs["test"]))
        excluded = re.findall(r"phase != '(\w+)'", "\n".join(jobs["publish"]))
        self.assertEqual(tested, excluded)
        # The failure job records a crash when no job says why: after a failure or a job timeout.
        self.assertIn("    if: ${{ failure() || (!cancelled() && contains(needs.*.result, 'cancelled')) }}",
                      jobs["failure"])

    def test_structure(self):
        text = workflow.render("factory.yml", VALUES)
        jobs = workflow._jobs(text.splitlines())
        self.assertEqual(list(jobs), ["guard", "fetch", "agent", "check", "test", "publish", "failure"])
        self.assertIn("run_value: ${{ steps.run.outputs.run_value }}", "\n".join(jobs["guard"]))
        self.assertIn("FACTORY_RUN: ${{ needs.guard.outputs.run_value }}", "\n".join(jobs["failure"]))
        agent = "\n".join(jobs["agent"])
        self.assertIn("--network factory-net", agent)
        self.assertIn("FACTORY_MODEL_TOKEN=factory-proxy-placeholder", agent)
        self.assertIn("--internal", agent)
        self.assertIn("--network none", "\n".join(jobs["test"]))
        for job in ("check", "test"):
            self.assertNotIn("secrets.", "\n".join(jobs[job]))
            self.assertNotIn("environment:", "\n".join(jobs[job]))
        # Every job verifies the core before running it.
        for job, body in jobs.items():
            self.assertIn("sha256sum -c", "\n".join(body), job)


class LintTest(unittest.TestCase):
    def setUp(self):
        self.good = workflow.render("factory.yml", VALUES)

    def test_unpinned_action(self):
        bad = self.good.replace("actions/checkout@3d3c42e5aac5ba805825da76410c181273ba90b1", "actions/checkout@v7", 1)
        self.assertTrue(any("not pinned" in f for f in workflow.lint(bad).failures))

    def test_expression_in_run(self):
        inline = self.good.replace('run: python3 -I "$RUNNER_TEMP/factory.pyz" publish --failure',
                                   'run: python3 -I factory.pyz publish --failure ${{ inputs.key }}')
        block = self.good.replace('          set +e\n          python3 -I "$RUNNER_TEMP/factory.pyz" guard',
                                  '          set +e\n          echo "${{ inputs.key }}"\n'
                                  '          python3 -I "$RUNNER_TEMP/factory.pyz" guard', 1)
        for text in (inline, block):
            self.assertTrue(any("expression inside run" in f for f in workflow.lint(text).failures))

    def test_wrong_secret_in_job(self):
        bad = self.good.replace("FACTORY_TRACKER_TOKEN: ${{ secrets.FACTORY_TRACKER_TOKEN }}\n        run: |\n"
                                "          set +e\n          python3 -I \"$RUNNER_TEMP/factory.pyz\" fetch",
                                "FACTORY_TRACKER_TOKEN: ${{ secrets.FACTORY_GIT_TOKEN }}\n        run: |\n"
                                "          set +e\n          python3 -I \"$RUNNER_TEMP/factory.pyz\" fetch")
        self.assertNotEqual(bad, self.good)
        self.assertTrue(any("FACTORY_GIT_TOKEN" in f for f in workflow.lint(bad).failures))

    def test_artifact_pattern_refused(self):
        bad = self.good.replace("with: { name: factory-in-fetch,", 'with: { pattern: "factory-in-*", merge-multiple: true,', 1)
        self.assertNotEqual(bad, self.good)
        self.assertTrue(any("by pattern" in f for f in workflow.lint(bad).failures))

    def test_wrong_environment(self):
        bad = self.good.replace("environment: factory-agent", "environment: production")
        self.assertTrue(any("factory-agent" in f for f in workflow.lint(bad).failures))

    def test_leftover_placeholder(self):
        raw = workflow.template("factory.yml")
        self.assertTrue(any("placeholder" in f for f in workflow.lint(raw).failures))

    def test_warnings(self):
        text = "on: pull_request_target\njobs:\n  x:\n    steps: []\n"
        self.assertEqual(len(workflow.lint(text, factory_workflow=False).warnings), 2)


if __name__ == "__main__":
    unittest.main()
