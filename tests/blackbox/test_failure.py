"""Port ticket #40: `factory publish --failure`, the exit table of 11.4."""

import json
from urllib.parse import unquote

from . import test_guard
from .test_guard import BOT, LABEL, REPO, TRACKER, person

RUNKEY = "0123456789abcdef"
OTHER = "f" * 16


def marker(kind: str, run: str, runkey: str = RUNKEY, user: dict = BOT) -> tuple:
    more = {"start": "attempt=1 expires=1800000000", "stop": "reason=crash",
            "build": f"commit={'a' * 40} plan={'b' * 40}"}[kind]
    return user, f"[AI] x\n\nFACTORY v1 kind={kind} key=7 phase=build run={run} runkey={runkey} {more}\n"


class FailureTest(test_guard.GuardFixture):
    def setUp(self):
        super().setUp()
        self.fake = None

    def failure(self, exits, *comments, state="build", runkey=RUNKEY, phase="build", routes=(), **env):
        if self.fake is not None:
            self.fake.seen.clear()
        fake = self.ticket([state], [], [(i + 1, user, body) for i, (user, body) in enumerate(comments)])
        # The failure job reads comments and the labels, nothing else.
        for name, status in routes:
            fake.serve(name, {"message": "no"}, status)
        base = {"FACTORY_KEY": "7", "FACTORY_TRACKER_TOKEN": TRACKER, "FACTORY_EXITS": exits,
                "FACTORY_RUNKEY": runkey, "FACTORY_PHASE": phase, "FACTORY_RUN": "9-1", "GITHUB_RUN_ID": "9",
                "GITHUB_RUN_ATTEMPT": "1"}
        return self.factory("--repo", str(self.repo), "publish", "--failure", env=base | env)

    def done(self) -> list[str]:
        out = []
        for seen in self.fake.seen if self.fake else []:
            method, path = seen.route.split(" ", 1)
            if method == "DELETE":
                out.append("-" + unquote(path.rsplit("/", 1)[1]))
            elif method == "POST" and path.endswith("/labels"):
                out.append("+" + json.loads(seen.body)["labels"][0])
            elif method == "POST" and path.endswith("/comments"):
                out.append("comment")
        return out

    def stop(self, reason: str) -> str:
        return (f"[AI] Stopped ({reason}). A person must look at this ticket.\n\n"
                f"FACTORY v1 kind=stop key=7 phase=build run=9-1 runkey={RUNKEY} reason={reason}\n")

    def assertStopped(self, result, reason="check_failed"):
        self.assertExit(result, 0)
        self.assertEqual(self.done(), [f"+{LABEL['stopped']}", "comment", f"-{LABEL['build']}"] if
                         self.done()[-1].startswith("-") else [f"+{LABEL['stopped']}", "comment"])
        self.assertEqual(self.posted(), [self.stop(reason)])

    def test_exit_table(self):
        for code, reason in ((3, "check_failed"), (4, "config_invalid"), (5, "transport_error"), (1, "crash"),
                             (9, "crash"), (6, "crash")):
            exits, phase = f"guard=0,fetch=0,agent={code},check=-,test=-,publish=-", "build"
            if code == 6:
                phase = "spec"  # a test failure outside build is terminal
            result = self.failure(exits, phase=phase)
            self.assertExit(result, 0)
            want = "test_failed" if code == 6 else reason
            self.assertIn(f"posted stop ({want}), moved to stopped", result.err)
            self.assertIn(f"+{LABEL['stopped']}", self.done())
            self.assertIn(f" reason={want}\n", self.posted()[0])

    def test_a_terminal_stop_adds_the_label_first(self):
        self.failure("guard=0,check=3")
        self.assertEqual(self.done()[:2], [f"+{LABEL['stopped']}", "comment"])
        self.assertEqual(self.posted(), [self.stop("check_failed")])

    def test_it_moves_from_any_state(self):  # ADR-0041
        result = self.failure("guard=0,check=3", state="intent")
        self.assertExit(result, 0)
        self.assertEqual(self.done()[:2], [f"+{LABEL['stopped']}", "comment"])

    def test_tests_failed_go_to_build_failed(self):
        result = self.failure("guard=0,fetch=0,agent=0,check=0,test=6,publish=-")
        self.assertExit(result, 0)
        self.assertEqual(self.done(), ["comment", f"-{LABEL['build']}", f"+{LABEL['build_failed']}"])
        self.assertIn("exit 6: posted stop (test_failed), moved to build_failed", result.err)

    def test_build_failed_leaves_a_stopped_ticket_alone(self):
        result = self.failure("guard=0,test=6", state="stopped")
        self.assertExit(result, 0)
        self.assertEqual(self.done(), ["comment"])
        self.assertIn("stop posted, but the move to build_failed was refused", result.err)

    def test_an_unfinished_job_is_a_crash(self):
        self.failure("guard=0,fetch=0,agent=,check=-")
        self.assertEqual(self.posted(), [self.stop("crash")])

    def test_no_failed_code_with_a_run_key_is_a_crash(self):  # ADR-0047
        for exits in ("guard=0,fetch=0", "", "guard=-"):
            self.failure(exits)
            self.assertEqual(self.posted(), [self.stop("crash")], exits)

    def test_silent_cases(self):
        for exits, more in (("guard=2", {}), ("guard=0,publish=2", {}), ("guard=7", {}), ("guard=10", {}),
                            ("guard=0,fetch=10", {}), ("guard=3", {"runkey": ""}), ("", {"runkey": ""})):
            result = self.failure(exits, **more)
            self.assertExit(result, 0)
            self.assertEqual(self.done(), [], exits)
            self.assertIn("nothing posted" if "runkey" in more and exits else "nothing to post", result.err)

    def test_kill_switch(self):
        self.project(test_guard.slice_config() | {"enabled": False})
        result = self.failure("guard=0,check=3")
        self.assertExit(result, 0)
        self.assertIn("kill switch", result.err)
        self.assertEqual(self.done(), [])

    def test_a_result_of_this_run_is_enough(self):  # ADR-0042
        for result_marker in ("stop", "build"):
            result = self.failure("guard=0,check=3", marker("start", "9-1"), marker(result_marker, "9-1"))
            self.assertExit(result, 0)
            self.assertEqual(self.done(), [])
            self.assertIn(f"already has a {result_marker} marker; nothing posted", result.err)

    def test_other_markers_do_not_hide_a_crash(self):  # ADR-0042
        cases = {
            "an older stop": (marker("start", "8-1"), marker("stop", "8-1"), marker("start", "9-1")),
            "no own start": (marker("stop", "9-1"),),
            "another run key": (marker("start", "9-1"), marker("stop", "9-1", OTHER)),
            "a person": (marker("start", "9-1"), marker("stop", "9-1", user=person(1001))),
            "a second own start": (marker("start", "9-1"), marker("stop", "9-1"), marker("start", "9-1")),
            "a broken marker": (marker("start", "9-1"), (BOT, "FACTORY v1 kind=stop nonsense\n")),
        }
        for name, comments in cases.items():
            self.failure("guard=0,check=3", *comments)
            self.assertEqual(self.posted(), [self.stop("check_failed")], name)

    def test_a_bad_run_value_counts_no_result(self):
        self.failure("guard=0,check=3", marker("start", "x"), marker("stop", "x"), FACTORY_RUN="x")
        self.assertEqual(self.posted(), [self.stop("check_failed")])

    def test_a_failed_label_add_still_posts_the_stop(self):
        result = self.failure("guard=0,check=3", routes=((f"POST {REPO}/issues/7/labels", 403),))
        self.assertExit(result, 5)
        self.assertIn("comment", self.done())

    def test_bad_inputs(self):
        for env, text in (({"FACTORY_EXITS": "guard=x"}, "FACTORY_EXITS: bad entry 'guard=x'"),
                          ({"FACTORY_EXITS": "guard=0,guard=1"}, "FACTORY_EXITS: bad entry"),
                          ({"FACTORY_EXITS": "deploy=1"}, "FACTORY_EXITS: bad entry"),
                          ({"FACTORY_EXITS": "guard=1234"}, "FACTORY_EXITS: bad entry"),
                          ({"FACTORY_EXITS": "check=3", "FACTORY_RUNKEY": "zz"}, "malformed"),
                          ({"FACTORY_EXITS": "check=3", "FACTORY_PHASE": "deploy"}, "malformed")):
            result = self.failure("", **env)
            self.assertExit(result, 1)
            self.assertIn(text, result.err)
            self.assertEqual(self.done(), [])
        self.assertExit(self.failure("check=3", FACTORY_KEY="x"), 2)
        result = self.failure("check=3", FACTORY_GIT_TOKEN="x")
        self.assertExit(result, 1)
        self.assertIn("FACTORY_GIT_TOKEN must not be present in the failure job", result.err)
        (self.repo / ".factory" / "assessment.md").unlink()
        self.assertExit(self.failure("check=3"), 7)
