import os
import unittest

from factory import dod, envcheck, jsonio, runfiles

C40 = "c" * 40


def guard_doc(**over):
    d = {"version": 1, "key": "123", "phase": "plan", "run": "77", "runkey": "0123456789abcdef",
         "ref": "factory/123", "base": C40, "input": None, "intent": C40, "spec": C40, "plan": None,
         "framework": "openspec", "change": "t-123", "tickethash": "d" * 64, "approver": "1001"}
    d.update(over)
    return d


class GuardFileTest(unittest.TestCase):
    def test_valid(self):
        self.assertEqual(runfiles.validate_guard(guard_doc()), [])

    def test_unknown_field(self):
        self.assertTrue(runfiles.validate_guard(guard_doc(extra=1)))

    def test_approver_only_plan_and_build(self):
        self.assertTrue(runfiles.validate_guard(guard_doc(approver=None)))
        self.assertTrue(runfiles.validate_guard(guard_doc(phase="spec", approver="1001")))
        self.assertEqual(runfiles.validate_guard(guard_doc(phase="spec", approver=None)), [])

    def test_phase_needs_approved_commits(self):
        self.assertTrue(runfiles.validate_guard(guard_doc(phase="build")))
        self.assertEqual(runfiles.validate_guard(guard_doc(phase="build", plan=C40)), [])

    def test_version(self):
        self.assertTrue(runfiles.validate_guard(guard_doc(version=2)))


class ResultFileTest(unittest.TestCase):
    def q(self, **over):
        d = {"id": "Q1", "text": "Which users?", "suggested": "all", "blocks": None}
        d.update(over)
        return d

    def test_questions(self):
        doc = {"version": 1, "kind": "questions", "questions": [self.q()]}
        self.assertEqual(runfiles.validate_result(doc), [])
        self.assertTrue(runfiles.validate_result(doc, require_blocks=True))
        doc["questions"][0]["blocks"] = "BAC-1"
        self.assertEqual(runfiles.validate_result(doc, require_blocks=True), [])

    def test_question_length_cap(self):
        doc = {"version": 1, "kind": "questions", "questions": [self.q(text="x" * 501)]}
        self.assertTrue(runfiles.validate_result(doc))

    def test_duplicate_ids(self):
        doc = {"version": 1, "kind": "questions", "questions": [self.q(), self.q()]}
        self.assertTrue(runfiles.validate_result(doc))

    def test_kind_fields(self):
        self.assertTrue(runfiles.validate_result({"version": 1, "kind": "assess", "verdict": "ready"}))
        self.assertEqual(runfiles.validate_result(
            {"version": 1, "kind": "assess", "verdict": "ready", "reasons": []}), [])
        self.assertTrue(runfiles.validate_result(
            {"version": 1, "kind": "build", "verdict": "ready"}))
        self.assertEqual(runfiles.validate_result({"version": 1, "kind": "spec", "change": "t-1"}), [])

    def test_stop_is_not_an_agent_kind(self):
        self.assertTrue(runfiles.validate_result({"version": 1, "kind": "stop"}))


class VerdictFileTest(unittest.TestCase):
    def test_ok_matches_failures(self):
        self.assertEqual(runfiles.validate_verdict({"version": 1, "ok": True, "failures": []}), [])
        self.assertTrue(runfiles.validate_verdict({"version": 1, "ok": True,
                                                   "failures": [{"check": "paths", "detail": "x"}]}))
        self.assertTrue(runfiles.validate_verdict({"version": 1, "ok": False, "failures": []}))


class QaFileTest(unittest.TestCase):
    def test_valid(self):
        doc = {"version": 1, "key": "1", "phase": "spec", "asked_run": "5",
               "answers": [{"id": "Q1", "text": "all"}], "confirms": ["A1"],
               "localonly": [{"question": "x?", "answer": "y"}]}
        self.assertEqual(runfiles.validate_qa(doc), [])
        doc["answers"][0]["extra"] = 1
        self.assertTrue(runfiles.validate_qa(doc))


class StrictJsonTest(unittest.TestCase):
    def test_duplicate_keys(self):
        with self.assertRaises(jsonio.StrictJSONError):
            jsonio.loads('{"a": 1, "a": 2}')

    def test_nan(self):
        with self.assertRaises(jsonio.StrictJSONError):
            jsonio.loads('{"a": NaN}')

    def test_huge_numbers_and_depth(self):
        for text in ('{"a": ' + "9" * 5000 + "}", "[" * 100000, '{"a": 1e400}', '{"\\ud800": 1}'):
            with self.assertRaises(jsonio.StrictJSONError, msg=text[:20]):
                jsonio.loads(text)

    def test_bad_json(self):
        with self.assertRaises(jsonio.StrictJSONError):
            jsonio.loads('{"a": }')


class EnvCheckTest(unittest.TestCase):
    def test_agent_job(self):
        env = {"PATH": "/usr/bin", "HOME": "/home/runner", "GITHUB_SHA": "x",
               "FACTORY_MODEL_TOKEN": "t", "FACTORY_KEY": "1"}
        self.assertEqual(envcheck.check_job_env("agent", env), [])

    def test_wrong_secret_for_job(self):
        env = {"FACTORY_GIT_TOKEN": "t"}
        self.assertTrue(envcheck.check_job_env("agent", env))
        self.assertTrue(envcheck.check_job_env("check", {"FACTORY_MODEL_TOKEN": "t"}))

    def test_extra_pipeline_variable(self):
        self.assertTrue(envcheck.check_job_env("guard", {"FACTORY_EXTRA": "1"}))
        self.assertTrue(envcheck.check_job_env("guard", {"MY_VAR": "1"}))

    def test_secret_like_runner_variable(self):
        for name in ("GITHUB_TOKEN", "ACTIONS_RUNTIME_TOKEN", "ACTIONS_ID_TOKEN_REQUEST_TOKEN", "NPM_TOKEN"):
            self.assertTrue(envcheck.check_job_env("check", {name: "x"}), name)

    def test_no_wildcard_runner_variables(self):
        for name in ("DOTNET_STARTUP_HOOKS", "ACTIONS_STEP_DEBUG", "GITHUB_EVIL", "LD_PRELOAD"):
            self.assertTrue(envcheck.check_job_env("agent", {name: "x"}), name)

    def test_child_env(self):
        env = {"PATH": "/bin", "HTTPS_PROXY": "x", "GIT_CONFIG_GLOBAL": "y", "SSL_CERT_FILE": "z",
               "FACTORY_MODEL_TOKEN": "t", "HOME": "/root"}
        self.assertEqual(envcheck.child_env(env, {"OPENSPEC_TELEMETRY": "0"}),
                         {"PATH": "/bin", "OPENSPEC_TELEMETRY": "0"})


class DodTest(unittest.TestCase):
    def test_parse(self):
        lines = dod.parse("# Title\n\n- [auto] max-chars 300\n- [auto] has-heading \"Acceptance Criteria\"\n"
                          "- [review] Names no solution.\n")
        self.assertEqual([ln.kind for ln in lines], ["auto", "auto", "review"])
        self.assertEqual(lines[1].args, ("Acceptance Criteria",))

    def test_errors(self):
        for bad in ("- [auto] vibes\n", "- [auto] max-chars\n", "- [auto] max-chars -3\n", "- [auto] max-chars \u00b2\n",
                    "plain text\n", "- [review]   \n", "# only a heading\n", "- [auto] has-heading \"open\n"):
            with self.assertRaises(dod.DodError, msg=bad):
                dod.parse(bad)



class HostedRunnerEnvTest(unittest.TestCase):
    def test_real_hosted_runner_env_passes(self):
        # Names captured from an ubuntu-24.04 hosted runner in spike S4.
        path = os.path.join(os.path.dirname(__file__), "fixtures", "hosted-runner-env-names.txt")
        with open(path, encoding="utf-8") as fh:
            names = [n.strip() for n in fh if n.strip()]
        self.assertGreater(len(names), 100)
        self.assertEqual(envcheck.check_job_env("check", {n: "x" for n in names}), [])

    def test_versioned_pattern_is_narrow(self):
        self.assertTrue(envcheck.check_job_env("check", {"JAVA_HOME_21_X64_TOKEN": "x"}))
        self.assertTrue(envcheck.check_job_env("check", {"GOROOT_EVIL": "x"}))


if __name__ == "__main__":
    unittest.main()
