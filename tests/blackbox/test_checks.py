"""Port ticket #40: `check` (exit 3) and `run-tests` (exits 0 and 6)."""

import io
import tarfile

from .harness import BlackBoxTest, slice_config

NEW_FILE_PATCH = """\
diff --git a/flag b/flag
new file mode 100644
--- /dev/null
+++ b/flag
@@ -0,0 +1 @@
+ok
"""


def guard_doc(phase: str, **changes) -> dict:
    doc = {"version": 1, "key": "7", "phase": phase, "run": "r1", "runkey": "0123456789abcdef",
           "ref": "main", "base": "0" * 40, "input": "0" * 40, "intent": None, "spec": None, "plan": None,
           "framework": "openspec", "change": "7", "tickethash": "a" * 64, "approver": None}
    return doc | changes


class CheckTest(BlackBoxTest):
    def test_missing_patch_fails_the_check(self):
        self.project(slice_config())
        self.put("in/guard.json", guard_doc("intent"))
        self.put("in/ticket.json", {"version": 1, "key": "7", "title": "t", "body": "b", "tickethash": "a" * 64})
        self.put("in/comments.json", {"version": 1, "key": "7", "phase": "intent", "since": None, "comments": []})
        self.assertExit(self.factory("--repo", str(self.repo), "check", "--workdir", str(self.work)), 3)
        verdict = self.get("out/verdict.json")
        self.assertFalse(verdict["ok"])
        self.assertIn("patch_only", [f["check"] for f in verdict["failures"]])


class RunTestsTest(BlackBoxTest):
    def run_tests(self, command: str):
        cfg = slice_config()
        cfg["test_command"] = command
        self.project(cfg)
        self.put("in/guard.json", guard_doc("build", input="3" * 40, intent="1" * 40, spec="2" * 40,
                                            plan="3" * 40, approver="1002"))
        with tarfile.open(self.work / "in" / "base.tar", "w") as tar:
            info = tarfile.TarInfo("repo-0000000/README.md")
            info.size = 3
            tar.addfile(info, io.BytesIO(b"hi\n"))
        (self.work / "out" / "patch").write_text(NEW_FILE_PATCH, encoding="utf-8", newline="\n")
        return self.factory("--repo", str(self.repo), "run-tests", "--workdir", str(self.work))

    def test_passing_tests_see_the_patch(self):
        self.assertExit(self.run_tests("test -f flag"), 0)

    def test_failing_twice(self):
        self.assertExit(self.run_tests("test -f no-such-file"), 6)
        log = (self.work / "out" / "test.log").read_text(encoding="utf-8")
        self.assertIn("attempt 2", log)
