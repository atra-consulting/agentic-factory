"""`factory publish --failure`: the exit table of 11.4."""

import io
import unittest
from dataclasses import replace

from factory import cli, effects, failure, markers
from factory.adapters.types import Comment
from factory.exits import Exit, FactoryExit
from tests.helpers import TempRepo, slice_config
from tests.test_guard_cmd import WritableTracker
from tests.test_snapshot import BOT, T, RemoteFixture

LBL = slice_config()["tracker"]["states"]
RUNKEY = "0123456789abcdef"


def issue(state="build"):
    return replace(RemoteFixture.issue(None), labels=(LBL[state],))


class OrderTracker(WritableTracker):
    def __init__(self, *a, fail_add=False):
        super().__init__(*a)
        self.order, self.fail_add = [], fail_add

    def add_label(self, n, label):
        self.order.append("+" + label)
        if self.fail_add:
            raise FactoryExit(Exit.TRANSPORT, "no label today")
        return super().add_label(n, label)

    def remove_label(self, n, label):
        self.order.append("-" + label)
        return super().remove_label(n, label)

    def add_comment(self, n, body):
        self.order.append("comment")
        return super().add_comment(n, body)


class FailureJobTest(unittest.TestCase):
    def call(self, exits, tracker=None, runkey=RUNKEY, phase="build", cfg=None, **extra):
        tracker = tracker or WritableTracker(issue(phase if phase in LBL else "build"), (), ())
        env = {"FACTORY_KEY": "123", "FACTORY_TRACKER_TOKEN": "t", "PATH": "/usr/bin", "GITHUB_RUN_ID": "9",
               "FACTORY_EXITS": exits, "FACTORY_RUNKEY": runkey, "FACTORY_PHASE": phase} | extra
        err = io.StringIO()
        with TempRepo(cfg or slice_config()) as repo:
            try:
                code = cli.cmd_failure(repo, env, err, make_tracker=lambda cfg, environ: tracker)
            except FactoryExit as exc:
                code = exc.code
                err.write(str(exc))
        return code, tracker, err.getvalue()

    def posted(self, tracker):
        return [markers.extract(b) for b in tracker.posted]

    def test_check_failed_stops(self):
        code, tr, _ = self.call("guard=0,fetch=0,agent=0,check=3,test=-,publish=-")
        self.assertEqual(code, Exit.OK)
        m = self.posted(tr)[0]
        self.assertEqual((m.kind, m.get("reason"), m.get("runkey")), ("stop", "check_failed", RUNKEY))
        self.assertEqual(tr.issue.labels, (LBL["stopped"],))

    def test_tests_failed_go_to_build_failed(self):
        code, tr, _ = self.call("guard=0,fetch=0,agent=0,check=0,test=6,publish=-")
        self.assertEqual(self.posted(tr)[0].get("reason"), "test_failed")
        self.assertEqual(tr.issue.labels, (LBL["build_failed"],))

    def test_unfinished_job_is_a_crash(self):
        _, tr, _ = self.call("guard=0,fetch=0,agent=")
        self.assertEqual(self.posted(tr)[0].get("reason"), "crash")

    def test_silent_codes(self):
        for exits in ("guard=2", "guard=0,fetch=0,agent=0,check=0,test=-,publish=2", "guard=7", "guard=10",
                      "guard=0,fetch=7"):
            with self.subTest(exits):
                code, tr, _ = self.call(exits)
                self.assertEqual((code, tr.posted), (Exit.OK, []))

    def test_no_run_key_posts_nothing(self):
        _, tr, err = self.call("guard=5", runkey="", phase="")
        self.assertEqual(tr.posted, [])
        self.assertIn("started no run", err)

    def test_result_already_posted(self):
        body = effects.comment_body("build", {"key": "123", "phase": "build", "run": "r", "runkey": RUNKEY,
                                              "commit": "a" * 40, "plan": "b" * 40})
        tr = WritableTracker(issue(), (), (Comment(5, "IC5", BOT, body, T, T, None),))
        _, tr, err = self.call("guard=0,fetch=0,agent=0,check=0,test=0,publish=1", tracker=tr)
        self.assertEqual(tr.posted, [])
        self.assertIn("already has a build marker", err)

    def test_moved_away_ends_in_stopped(self):
        tr = WritableTracker(issue("code_review"), (), ())
        _, tr, _ = self.call("guard=0,fetch=0,agent=5", tracker=tr)
        self.assertEqual(self.posted(tr)[0].get("reason"), "transport_error")
        self.assertEqual(tr.issue.labels, (LBL["stopped"],))

    def test_the_label_is_added_first(self):
        tr = OrderTracker(issue(), (), ())
        self.call("guard=0,fetch=0,agent=5", tracker=tr)
        self.assertEqual(tr.order, ["+" + LBL["stopped"], "comment", "-" + LBL["build"]])

    def test_a_failed_label_add_still_posts_the_stop(self):
        tr = OrderTracker(issue(), (), (), fail_add=True)
        code, tr, _ = self.call("guard=0,fetch=0,agent=5", tracker=tr)
        self.assertEqual(code, Exit.TRANSPORT)
        self.assertEqual(self.posted(tr)[0].get("reason"), "transport_error")
        self.assertIn("-" + LBL["build"], tr.order)

    def test_build_failed_leaves_a_stopped_ticket_alone(self):
        tr = WritableTracker(issue("stopped"), (), ())
        _, tr, err = self.call("guard=0,fetch=0,agent=0,check=0,test=6,publish=-", tracker=tr)
        self.assertEqual(tr.issue.labels, (LBL["stopped"],))
        self.assertIn("refused", err)

    def test_bad_inputs(self):
        for kw in ({"exits": "guard=0,guard=3"}, {"exits": "nope=1"}, {"exits": "guard=0,check=x"},
                   {"exits": "check=3", "runkey": "../evil"}, {"exits": "check=3", "phase": "deploy"},
                   {"exits": "check=3", "FACTORY_KEY": "1;2"}):
            with self.subTest(kw):
                code, tr, _ = self.call(**kw)
                self.assertNotEqual(code, Exit.OK)
                self.assertEqual(tr.posted, [])

    def test_failure_inputs_only_in_failure_job(self):
        from factory import envcheck
        self.assertTrue(envcheck.check_job_env("publish", {"FACTORY_EXITS": "guard=0"}))
        self.assertEqual(envcheck.check_job_env("failure", {"FACTORY_EXITS": "guard=0"}), [])

    def test_first_failure_order(self):
        self.assertEqual(failure.first_failure({"guard": 0, "fetch": 5, "agent": 3}), 5)
        self.assertIsNone(failure.first_failure({"guard": 0, "fetch": 0}))
        self.assertEqual(failure.first_failure(failure.parse_exits("guard=0,test=-,publish=")), Exit.CRASH)


if __name__ == "__main__":
    unittest.main()
