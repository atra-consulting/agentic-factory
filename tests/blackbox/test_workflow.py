"""Port ticket #41: rendering the workflow files and their text lint.

No command shows them, so both go through the probe.
"""

import unittest

from .harness import ROOT, probe

DIGEST = "sha256:" + "a" * 64
VALUES = {
    "core_url": "https://github.com/example-org/factory/releases/download/v0.1.0/factory.pyz",
    "core_sha256": "b" * 64,
    "harness_image": f"ghcr.io/example-org/factory-harness:1@{DIGEST}",
    "proxy_image": f"python:3.12-slim@{DIGEST}",
    "test_image": f"ghcr.io/example-org/app-test@{DIGEST}",
    "default_branch": "main",
    "label_prefix": "factory:",
    "step_minutes": "20",
}
NAMES = ("factory.yml", "factory-events.yml")
CHECKOUT = "actions/checkout@3d3c42e5aac5ba805825da76410c181273ba90b1"


def one(op, **fields):
    answer = probe([{"op": op, **fields}])[0]
    if "error" in answer:
        raise ValueError(answer["error"])
    return answer["ok"]


def render(name, values=VALUES):
    return one("workflow_render", name=name, values=values)


def template(name):
    return (ROOT / "factory" / "templates" / "github" / name).read_text(encoding="utf-8")


def lint(text, factory=True):
    return one("workflow_lint", text=text, factory=factory)


def failures(text, factory=True):
    return lint(text, factory)["failures"]


class RenderTest(unittest.TestCase):
    def test_templates_render_and_pass_the_lint(self):
        for name in NAMES:
            with self.subTest(name):
                want = template(name)
                for key, value in {**VALUES, "job_minutes": "25"}.items():
                    want = want.replace("{{" + key + "}}", value)
                text = render(name)
                self.assertEqual(text, want)
                self.assertEqual(lint(text, name == "factory.yml"), {"failures": [], "warnings": []})

    def test_bad_values_are_refused(self):
        for name, key, value in (
                ("factory.yml", "core_url", "https://x.example/f.pyz' ; curl evil '"),
                ("factory.yml", "core_url", "http://x/f"), ("factory.yml", "core_sha256", "B" * 64),
                ("factory.yml", "core_sha256", "b" * 64 + "\n"), ("factory.yml", "harness_image", "x:latest"),
                ("factory-events.yml", "default_branch", "main'\nevil"),
                ("factory-events.yml", "label_prefix", "x' || true || '"), ("factory.yml", "step_minutes", "0")):
            with self.subTest(key=key, value=value):
                with self.assertRaises(ValueError) as caught:
                    render(name, {**VALUES, key: value})
                self.assertEqual(str(caught.exception), f"{key}: {value!r} is not a valid value")

    def test_a_missing_value_is_refused(self):
        with self.assertRaises(ValueError) as caught:
            render("factory.yml", {k: v for k, v in VALUES.items() if k != "core_sha256"})
        self.assertEqual(str(caught.exception), "core_sha256: None is not a valid value")


class LintTest(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.good = render("factory.yml")

    def changed(self, old, new, count=1):
        text = self.good.replace(old, new, count)
        self.assertNotEqual(text, self.good, old)
        return failures(text)

    def line_of(self, text, needle):
        return next(n for n, line in enumerate(text.splitlines(), 1) if needle in line)

    def test_an_unpinned_action(self):
        n = self.line_of(self.good, CHECKOUT)
        self.assertEqual(self.changed(CHECKOUT, "actions/checkout@v7"),
                         [f"line {n}: action not pinned by commit SHA: actions/checkout@v7"])
        self.assertEqual(self.changed(CHECKOUT, "docker://alpine:3"),
                         [f"line {n}: docker action not pinned by digest: docker://alpine:3"])
        self.assertEqual(self.changed(CHECKOUT, "./.github/actions/x"), [])

    def test_an_expression_in_run(self):
        step = 'run: python3 -I "$RUNNER_TEMP/factory.pyz" publish --failure'
        n = self.line_of(self.good, step)
        self.assertEqual(self.changed(step, "run: echo ${{ inputs.key }}"),
                         [f"line {n}: expression inside run: (pass it through env:)"])
        for header in ("|", ">-", "|+2"):
            text = f"permissions: {{}}\njobs:\n  x:\n    steps:\n      - run: {header}\n\n          echo ${{{{ a }}}}\n"
            self.assertEqual(failures(text), ["line 5: expression inside run: (pass it through env:)"], header)

    def test_a_secret_the_job_may_not_hold(self):
        text = "permissions: {}\njobs:\n  check:\n    env: { A: \"${{ secrets.FACTORY_GIT_TOKEN }}\" }\n  other:\n    x: secrets.B\n"
        self.assertEqual(failures(text), ["job check: holds secret FACTORY_GIT_TOKEN, which its step may not hold (11.4)",
                                          "job other: holds secret B, which its step may not hold (11.4)"])
        self.assertEqual(failures(text, factory=False), [])

    def test_a_wrong_environment(self):
        self.assertEqual(self.changed("environment: factory-agent", "environment: production"),
                         ["job agent: must use environment factory-agent"])

    def test_an_artifact_pattern(self):
        self.assertEqual(self.changed("with: { name: factory-in-fetch,", 'with: { pattern: "factory-in-*",'),
                         ["artifact download by pattern: name each artifact, so no job can shadow another's"])

    def test_leftover_placeholders(self):
        self.assertIn("template placeholder left: {{job_minutes}}", "; ".join(failures(template("factory.yml"))))
        text = "permissions: {}\n{{a}}{{b}}\n${{ c }} $${{d}} {{{ e }} {{ F }}\n"
        self.assertEqual(failures(text), ["line 2: template placeholder left: {{a}}",
                                          "line 3: template placeholder left: {{ e }}"])

    def test_warnings(self):
        report = lint("on: pull_request_target\njobs:\n  x:\n    steps: []\n", factory=False)
        self.assertEqual(report, {"failures": [], "warnings": [
            "no top-level permissions: block", "pull_request_target runs with secrets on outside code"]})

    def test_unicode_spaces_and_words(self):
        self.assertEqual(failures("permissions: {}\n\u00e9pattern: x\n"), [])
        self.assertEqual(failures("permissions: {}\n\u00a0uses:\u2003a/b@v1\u00a0x\n"),
                         ["line 2: action not pinned by commit SHA: a/b@v1"])

    def test_forms_the_lint_does_not_see(self):  # gaps that Python has
        for name, text in {
                "comment after |": "jobs:\n  x:\n    steps:\n      - run: | # c\n          echo ${{ a }}\n",
                "flow style": "jobs:\n  x:\n    steps: [{run: 'echo ${{ a }}'}, {uses: a/b@v1}]\n",
                "quoted key": 'jobs:\n  x:\n    steps:\n      - "uses": a/b@v1\n',
                "indented 4": "jobs:\n    check:\n        env: {A: \"${{ secrets.B }}\"}\n",
                "brackets": "jobs:\n  check:\n    env: {A: \"${{ secrets['B'] }}\"}\n",
                "inherit": "jobs:\n  check:\n    secrets: inherit\n"}.items():
            with self.subTest(name):
                self.assertEqual(failures("permissions: write-all\n" + text), [])

    def test_a_job_named_twice_keeps_the_last(self):
        text = "permissions: {}\njobs:\n  a:\n    x: secrets.B\n  c:\n    x: secrets.D\n  a:\n    x: 1\n"
        self.assertEqual(failures(text), ["job c: holds secret D, which its step may not hold (11.4)"])


if __name__ == "__main__":
    unittest.main()
