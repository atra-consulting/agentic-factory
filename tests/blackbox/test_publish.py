"""Port ticket #40: `factory publish` against a fake GitHub and a local Git remote.

Each run goes through `guard` and `fetch` of the same program first. The test
writes what the agent would write, then calls `publish`. The fake ticket takes
over every comment and label the program writes, so one run follows the other.
"""

import gzip
import json
import shutil
import subprocess
import unittest
from urllib.parse import unquote

from . import jobfiles, test_guard
from .jobfiles import TOOLS
from .test_guard import BODY, BOT, GIT, LABEL, REPO, TITLE, TRACKER, person

CH = "openspec/changes/7"
CALL = {"exit_code": 0, "is_error": False, "cost_usd": 0.1, "turns": 8, "denials": 0, "terminal_reason": "completed"}
INTENT_HARNESS = {"version": 1, "calls": [CALL], "tools": [], "mode": "read_only"}
READY = {"version": 1, "kind": "assess", "verdict": "ready", "reasons": []}
PUSH_TOKENS = {f"Bearer {TRACKER}", f"Bearer {GIT}"}


@unittest.skipUnless(shutil.which("git"), "git is not installed")
class PublishTest(test_guard.GuardFixture):
    def setUp(self):
        super().setUp()
        # A ticket run starts without a factory branch: publish makes it.
        self.git(self.tmp, "--git-dir", str(self.remote), "update-ref", "-d", "refs/heads/factory/7")
        self.labels, self.events, self.comments = [], [], []
        self.minute, self.read = 0, 0
        self.title, self.body = TITLE, BODY
        self.pulls = []
        self.person(1001, "intent")

    # --- the simulated ticket --------------------------------------------------------

    def tick(self) -> int:
        self.minute += 1
        return self.minute

    def person(self, uid: int, state: str) -> None:
        """A person moves the ticket."""
        self.absorb()
        for old in self.labels:
            self.events.append((self.tick(), person(uid), "-", old))
        self.labels = [state]
        self.events.append((self.tick(), person(uid), "+", state))

    def head(self) -> str | None:
        proc = subprocess.run(["git", "--git-dir", str(self.remote), "rev-parse", "-q", "--verify",
                               "refs/heads/factory/7"], capture_output=True, text=True)
        return proc.stdout.strip() or None

    def absorb(self) -> None:
        """Take over what the program wrote since the last call."""
        if self.fake is None:
            return
        state_of = {label: state for state, label in LABEL.items()}
        for seen in self.fake.seen[self.read:]:
            method, path = seen.route.split(" ", 1)
            if seen.route == f"POST {REPO}/issues/7/comments":
                self.comments.append((self.tick(), BOT, json.loads(seen.body)["body"]))
            elif seen.route == f"POST {REPO}/issues/7/labels":
                for label in json.loads(seen.body)["labels"]:
                    self.labels.append(state_of[label])
                    self.events.append((self.tick(), BOT, "+", state_of[label]))
            elif method == "DELETE" and "/issues/7/labels/" in path:
                state = state_of[unquote(path.rsplit("/", 1)[1])]
                self.labels.remove(state)
                self.events.append((self.tick(), BOT, "-", state))
        self.read = len(self.fake.seen)

    def serve(self):
        self.absorb()
        head = self.head()
        fake = self.ticket(self.labels, self.events, self.comments, branch=head)
        if self.title != TITLE or self.body != BODY:
            issue = json.loads(fake.routes["graphql issue"][1])
            issue["data"]["repository"]["issue"].update(title=self.title, body=self.body)
            fake.serve("graphql issue", issue)
        if head is None:
            fake.serve(f"GET {REPO}/git/ref/heads/factory/7", {"message": "Not Found"}, 404)
        for sha in {self.base, head} - {None}:
            tar = subprocess.run(["git", "--git-dir", str(self.remote), "archive", "--format=tar",
                                  f"--prefix=repo-{sha[:7]}/", sha], check=True, capture_output=True).stdout
            fake.serve(f"GET {REPO}/tarball/{sha}", gzip.compress(tar))
        fake.serve(f"GET {REPO}/pulls?per_page=100&head=example-org%3Afactory%2F7&state=all&sort=created&direction=asc",
                   self.pulls)
        fake.serve(f"POST {REPO}/pulls", self.pull(), 201)
        fake.serve(f"POST {REPO}/statuses/*", {
            "id": 1, "state": "success", "context": "factory/check", "description": "d", "target_url": None,
            "creator": BOT}, 201)
        return fake

    def pull(self) -> dict:
        ref = lambda name: {"ref": name, "sha": self.base, "repo": {"full_name": "example-org/example-repo"}}
        return {"number": 12, "title": "factory: x", "state": "open", "merged_at": None, "merged": False,
                "merge_commit_sha": None, "draft": False, "head": ref("factory/7"), "base": ref("main"), "user": BOT,
                "html_url": "https://github.com/example-org/example-repo/pull/12"}

    def start(self, run_id="77") -> dict:
        """`guard` and `fetch`: the run is ready for the agent."""
        self.serve()
        shutil.rmtree(self.work)
        (self.work / "in").mkdir(parents=True)
        (self.work / "out").mkdir()
        self.assertExit(self.guard(GITHUB_RUN_ID=run_id), 0)
        self.serve()
        self.assertExit(self.factory("--repo", str(self.repo), "fetch", "--workdir", str(self.work),
                                     env={"FACTORY_TRACKER_TOKEN": TRACKER}), 0)
        self.run_id = run_id
        return self.get("in/guard.json")

    def agent(self, result: dict, patch: bytes = b"", harness=None) -> None:
        phase = self.get("in/guard.json")["phase"]
        if harness is None:
            harness = INTENT_HARNESS if phase == "intent" else {
                "version": 1, "calls": [CALL], "tools": TOOLS["build" if phase == "build" else "plan"]}
        self.put("out/result.json", result)
        self.put("out/harness.json", harness)
        (self.work / "out" / "patch").write_bytes(patch)

    def publish(self, **env):
        self.serve()
        self.seen_before = len(self.fake.seen)
        base = {"FACTORY_TRACKER_TOKEN": TRACKER, "FACTORY_GIT_TOKEN": GIT, "GITHUB_REF_NAME": "main",
                "GITHUB_RUN_ID": getattr(self, "run_id", "77"),
                "PATH": f"{self.bin}:/usr/bin:/bin"}
        return self.factory("--repo", str(self.repo), "publish", "--workdir", str(self.work), env=base | env)

    def writes_now(self) -> list[str]:
        """The tracker and host writes of the last publish, in order."""
        out = []
        for seen in self.fake.seen[self.seen_before:]:
            method, path = seen.route.split(" ", 1)
            if method not in ("POST", "DELETE") or path == "/graphql":
                continue
            if "/statuses/" in path:
                out.append("status")
            elif method == "DELETE":
                out.append("-" + unquote(path.rsplit("/", 1)[1]))
            elif path.endswith("/labels"):
                out.append("+" + json.loads(seen.body)["labels"][0])
            elif path.endswith("/comments"):
                out.append("comment " + json.loads(seen.body)["body"].rsplit("kind=", 1)[1].split()[0])
            else:
                out.append(path.rsplit("/", 1)[1])
        return out

    def marker(self, kind: str) -> dict:
        self.absorb()
        body = [b for _, _, b in self.comments if f" kind={kind} " in b][-1]
        return dict(part.split("=", 1) for part in body.rstrip("\n").split("\n")[-1].split()[2:])

    def files(self, sha: str) -> list[str]:
        return self.git(self.tmp, "--git-dir", str(self.remote), "diff-tree", "-r", "--name-only", "--no-commit-id",
                        sha).split()

    def log(self, sha: str, form: str) -> str:
        return self.git(self.tmp, "--git-dir", str(self.remote), "log", "-1", f"--format={form}", sha)

    # --- tests -----------------------------------------------------------------------

    def intent_run(self) -> None:
        self.start()
        self.agent(READY)
        self.assertExit(self.publish(), 0)

    def test_a_ticket_goes_from_intent_to_pull_request(self):
        # Intent: the section is copied word for word, Gate 2 passes by itself.
        run = self.start()
        self.agent(READY)
        result = self.publish()
        self.assertExit(result, 0)
        sha = self.head()
        self.assertIn(f"factory publish: pushed {sha} to factory/7\n", result.err)
        self.assertEqual(self.writes_now(), ["comment assess", "comment intent", "-factory:intent", "+factory:spec"])
        self.assertEqual(self.files(sha), [f"{CH}/intent.md"])
        self.assertEqual(self.log(sha, "%P|%an <%ae>|%s"),
                         f"{self.base}|atra factory <factory@users.noreply.github.com>|factory: intent for ticket 7")
        self.assertEqual(self.log(sha, "%b"), f"Copied from the ticket. Run {run['run']}, run key {run['runkey']}.")
        marker = self.marker("intent")
        self.assertEqual((marker["commit"], marker["base"], marker["source"], marker["assumes"]),
                         (sha, self.base, "ticket", "-"))
        self.assertIn("[AI] Intent check passed: the Intent section is complete.\n\nFACTORY v1 kind=assess",
                      self.comments_after_absorb()[-2])

        # Spec.
        run = self.start("78")
        self.assertEqual(run["phase"], "spec")
        spec = {f"{CH}/.openspec.yaml": "schema: spec-driven\n", f"{CH}/proposal.md": "# Proposal\n\nSave.\n"}
        self.agent({"version": 1, "kind": "spec", "change": "7", "assumptions": [{"id": "A1", "text": "One."}]},
                   jobfiles.adds(spec))
        self.assertExit(self.publish(), 0)
        parent, sha = sha, self.head()
        self.assertEqual((self.log(sha, "%P"), sorted(self.files(sha))), (parent, sorted(spec)))
        self.assertEqual(self.writes_now(), ["comment spec", "-factory:spec", "+factory:spec-review"])
        self.assertRegex(self.comments_after_absorb()[-1], r"^\[AI\] Spec written\. Please review it\.\n\nAssumptions:\n- A1: One\."
                         r"\n\nFACTORY v1 kind=spec key=7 phase=spec run=78-1 [^\n]*assumes=A1 source=drafted\n$")

        # Plan.
        self.person(1001, "plan")
        run = self.start("79")
        self.assertEqual(run["phase"], "plan")
        self.agent({"version": 1, "kind": "plan", "change": "7"},
                   jobfiles.adds({f"{CH}/tasks.md": "- [ ] Save the search\n"}))
        self.assertExit(self.publish(), 0)
        parent, sha = sha, self.head()
        self.assertEqual((self.log(sha, "%P"), self.files(sha)), (parent, [f"{CH}/tasks.md"]))
        self.assertEqual(self.writes_now(), ["comment plan", "-factory:plan", "+factory:plan-review"])

        # Build: the pull request and the status.
        self.person(1002, "build")
        run = self.start("80")
        self.assertEqual(run["phase"], "build")
        self.agent({"version": 1, "kind": "build"}, jobfiles.adds({"src/search.py": "SAVED = []\n"}))
        self.assertExit(self.publish(), 0)
        parent, sha = sha, self.head()
        self.assertEqual((self.log(sha, "%P"), self.files(sha)), (parent, ["src/search.py"]))
        self.assertEqual(self.writes_now(),
                         ["pulls", "status", "comment build", "-factory:build", "+factory:code-review"])
        sent = {s.route: json.loads(s.body) for s in self.fake.seen if s.route.startswith("POST ") and s.body}
        self.assertEqual(sent[f"POST {REPO}/pulls"], {
            "title": f"factory: {TITLE}", "head": "factory/7", "base": "main", "draft": False,
            "maintainer_can_modify": False, "body": "Built by the factory for ticket #7. Review the intent, spec, "
            "plan and code here. The factory never merges."})
        self.assertEqual(sent[f"POST {REPO}/statuses/{sha}"], {
            "state": "success", "context": "factory/check", "description": "factory checks and tests passed"})
        marker = self.marker("build")
        self.assertEqual((marker["commit"], marker["plan"], marker["pr"]), (sha, parent, "12"))
        self.assertEqual({s.authorization for s in self.fake.seen}, PUSH_TOKENS)

    def test_questions_wait_and_push_nothing(self):
        self.intent_run()
        head = self.head()
        self.start("78")
        self.agent({"version": 1, "kind": "questions",
                    "questions": [{"id": "Q1", "text": "Which one?", "suggested": "The first.", "blocks": "spec"}],
                    "assumptions": [{"id": "A1", "text": "Only people search."}]})
        self.assertExit(self.publish(), 0)
        self.assertEqual(self.head(), head)
        self.assertEqual(self.writes_now(), ["comment questions", "-factory:spec", "+factory:spec-waiting"])
        self.assertIn("\n\n- Q1: Which one? Suggested: The first.\nAssumptions:\n- A1: Only people search.\n\n",
                      self.comments_after_absorb()[-1])
        marker = self.marker("questions")
        self.assertEqual((marker["round"], marker["asks"], marker["assumes"]), ("1", "Q1", "A1"))

    def comments_after_absorb(self) -> list[str]:
        self.absorb()
        return [body for _, _, body in self.comments]

    def test_not_ready_waits(self):
        self.start()
        self.agent({"version": 1, "kind": "assess", "verdict": "not_ready", "reasons": ["No goal."],
                    "reason_ids": ["model_not_ready"]})
        self.assertExit(self.publish(), 0)
        self.assertEqual(self.writes_now(), ["comment assess", "-factory:intent", "+factory:intent-waiting"])
        self.assertIn("\n\n- No goal.\n\nFACTORY v1 kind=assess ", self.comments_after_absorb()[-1])
        self.assertEqual(self.marker("assess")["reasons"], "model_not_ready")
        self.assertIsNone(self.head())

    def test_ready_with_a_bad_section_is_refused(self):
        self.body = "No intent here.\n"
        self.start()
        self.agent(READY)
        result = self.publish()
        self.assertExit(result, 3)
        self.assertIn("ready verdict, but the intent section fails: no_intent_section", result.err)
        self.assertEqual((self.writes_now(), self.head()), ([], None))

    def test_ticket_edited_during_the_run_stops(self):
        self.start()
        self.agent(READY)
        self.body = BODY + "More.\n"
        result = self.publish()
        self.assertExit(result, 2)
        self.assertIn("factory publish: re-verification failed: ", result.err)
        self.assertEqual(self.writes_now(), ["+factory:stopped", "comment stop", "-factory:intent"])
        self.assertEqual(self.comments_after_absorb()[-1].split("\n")[0],
                         "[AI] Stopped (ticket_changed). A person must look at this ticket.")
        self.assertIsNone(self.head())

    def test_a_stop_in_the_label_history_stops(self):  # ADR-0041
        self.start()
        self.agent(READY)
        self.events.append((self.tick(), person(1001), "+", "stopped"))
        self.events.append((self.tick(), BOT, "-", "stopped"))  # only a person's removal resets
        result = self.publish()
        self.assertExit(result, 2)
        self.assertIn("the stopped label was added after the last reset", result.err)
        self.assertIsNone(self.head())

    def test_a_disabled_factory_writes_nothing(self):
        self.start()
        self.agent(READY)
        self.project(test_guard.slice_config() | {"enabled": False})
        result = self.publish()
        self.assertExit(result, 2)
        self.assertIn("kill_switch: enabled is false", result.err)
        self.assertEqual(self.writes_now(), [])

    def test_the_checks_run_again_with_the_own_secrets(self):
        self.intent_run()
        head = self.head()
        self.start("78")
        self.agent({"version": 1, "kind": "spec", "change": "7"},
                   jobfiles.adds({f"{CH}/proposal.md": f"token {GIT}\n", "src/x.py": "x\n"}))
        result = self.publish()
        self.assertExit(result, 3)
        self.assertIn("factory publish: check failed: secret_scan: ", result.err)
        self.assertIn("factory publish: check failed: spec_plan_scope: src/x.py: ", result.err)
        self.assertIn("check(s) failed at publish", result.err)
        self.assertNotIn(GIT, result.err)
        self.assertEqual((self.writes_now(), self.head()), ([], head))

    # --- ADR-0049: the commit holds what the parsed patch says -----------------------

    def build_run(self, tasks: str = "- [ ] Save\n") -> str:
        """A ticket up to the build run. The build may change `app.py`."""
        self.project(test_guard.slice_config() | {"build_paths": ["^app\\.py$", "^src/"]})
        self.intent_run()
        self.start("78")
        self.agent({"version": 1, "kind": "spec", "change": "7"},
                   jobfiles.adds({f"{CH}/.openspec.yaml": "schema: spec-driven\n", f"{CH}/proposal.md": "# P\n"}))
        self.assertExit(self.publish(), 0)
        self.person(1001, "plan")
        self.start("79")
        self.agent({"version": 1, "kind": "plan", "change": "7"}, jobfiles.adds({f"{CH}/tasks.md": tasks}))
        self.assertExit(self.publish(), 0)
        self.person(1002, "build")
        self.assertEqual(self.start("80")["phase"], "build")
        return self.head()

    def assert_commit_refused(self, patch: bytes) -> None:
        head = self.build_run()
        self.agent({"version": 1, "kind": "build"}, patch)
        self.assertExit(self.factory("--repo", str(self.repo), "check", "--workdir", str(self.work)), 0)
        result = self.publish()
        self.assertExit(result, 3)
        self.assertIn("factory: the commit does not match the patch: app.py\n", result.err)
        self.assertEqual((self.writes_now(), self.head()), ([], head))

    def app_patch(self, header: str, new: str) -> bytes:
        return (f"diff --git a/app.py b/app.py\n{header}--- a/app.py\n+++ b/app.py\n@@ -1 +1 @@\n"
                f"-print('hi')\n+{new}\n").encode()

    def test_a_checked_off_task_is_published(self):
        # Publish reads the file as Git writes it, as check does (ADR-0052).
        self.build_run()
        tasks = f"{CH}/tasks.md"
        patch = (f"diff --git a/{tasks} b/{tasks}\nindex {'1' * 40}..{'2' * 40} 100644\n--- a/{tasks}\n"
                 f"+++ b/{tasks}\n@@ -1 +1 @@\n-- [ ] Save\n+- [x] Save\n").encode()
        self.agent({"version": 1, "kind": "build"}, patch)
        self.assertExit(self.publish(), 0)

    def test_the_rules_judge_the_commit_not_a_converted_copy(self):
        # `text=auto` turns CRLF into LF in the check's export. The commit keeps the CR, so Git
        # applies the hunk elsewhere and joins two tasks (ADR-0051, ADR-0052).
        self.main_with({".gitattributes": "* text=auto\n"})
        head = self.build_run("- [ ] run\n- [ ] commit\n- [ ] review\n- [ ] run\r\n- [ ] commit")
        tasks = f"{CH}/tasks.md"
        patch = (f"diff --git a/{tasks} b/{tasks}\nindex {'1' * 40}..{'2' * 40} 100644\n--- a/{tasks}\n"
                 f"+++ b/{tasks}\n@@ -4,2 +4,2 @@\n-- [ ] run\n+- [x] run\n - [ ] commit\n"
                 "\\ No newline at end of file\n").encode()
        self.agent({"version": 1, "kind": "build"}, patch)
        result = self.publish()
        self.assertExit(result, 3)
        self.assertIn(f"check failed: patch_validation: {tasks}: 4 lines after the patch, not 5", result.err)
        self.assertEqual((self.writes_now(), self.head()), ([], head))

    def main_with(self, files: dict) -> None:
        """Add a commit with `files` to main, before the first run."""
        source = self.tmp / "source"
        self.git(source, "checkout", "-q", "-B", "more", self.base)
        for rel, text in files.items():
            jobfiles.write(source, rel, text)
        self.base = self.commit(source, "more")
        self.git(source, "push", "-q", "-f", str(self.remote), f"{self.base}:refs/heads/main")

    def test_a_folder_and_a_file_may_swap(self):
        # `cat-file` names a folder as a tree: that is no file, not lines to count.
        self.main_with({"src/d/x": "a\n", "src/f": "a\n"})
        self.build_run()

        def new(path):
            return f"diff --git a/{path} b/{path}\nnew file mode 100644\n--- /dev/null\n+++ b/{path}\n@@ -0,0 +1 @@\n+b\n"

        def gone(path):
            return (f"diff --git a/{path} b/{path}\ndeleted file mode 100644\n--- a/{path}\n+++ /dev/null\n"
                    "@@ -1 +0,0 @@\n-a\n")

        self.agent({"version": 1, "kind": "build"}, (new("src/d") + gone("src/d/x") + gone("src/f") + new("src/f/x")).encode())
        self.assertExit(self.publish(), 0)

    def test_a_claimed_executable_mode_is_refused(self):
        # The check sees 100755 to 100755. Git adds the executable bit to a 100644 file.
        self.assert_commit_refused(self.app_patch("old mode 100755\nnew mode 100755\n", "print(2)"))

    def test_a_patch_that_changes_nothing_is_refused(self):
        self.assert_commit_refused(self.app_patch(f"index {'1' * 40}..{'1' * 40} 100644\n", "print('hi')"))

    def test_a_quote_in_a_header_path_is_not_pushed(self):
        # Without hunks Git takes the shorter name after the quote. The parser refuses it (ADR-0050).
        head = self.build_run()
        self.agent({"version": 1, "kind": "build"},
                   b'diff --git a/src/t "b/src/t" b/src/t "b/src/t"\nnew file mode 100644\n')
        result = self.publish()
        self.assertExit(result, 3)
        self.assertIn("quoted path in ", result.err)
        self.assertEqual((self.writes_now(), self.head()), ([], head))

    def test_an_empty_build_is_refused(self):
        head = self.build_run()
        self.agent({"version": 1, "kind": "build"})
        result = self.publish()
        self.assertExit(result, 3)
        self.assertIn("factory publish: check failed: build_scope: a build result needs a patch", result.err)
        self.assertEqual((self.writes_now(), self.head()), ([], head))

    def test_a_build_that_edits_and_deletes_is_published(self):
        self.build_run()
        self.agent({"version": 1, "kind": "build"}, jobfiles.make_patch(
            lambda root: ((root / "app.py").unlink(), jobfiles.write(root, "src/a b.py", ""),
                          jobfiles.write(root, "src/new.py", "x\n")), base={"app.py": "print('hi')\n"}))
        self.assertExit(self.publish(), 0)

    def test_missing_outputs(self):
        self.start()
        self.agent(READY)
        (self.work / "out" / "patch").unlink()
        result = self.publish()
        self.assertExit(result, 3)
        self.assertIn("out/patch is missing", result.err)
        (self.work / "out" / "result.json").write_text("{}")
        self.assertExit(self.publish(), 3)
        (self.work / "out" / "result.json").unlink()
        result = self.publish()
        self.assertExit(result, 1)
        self.assertIn("out/result.json: ", result.err)
        self.assertEqual(self.writes_now(), [])

    def test_gates_of_the_command(self):
        self.start()
        self.agent(READY)
        result = self.publish(FACTORY_MODEL_TOKEN="x")
        self.assertExit(result, 1)
        self.assertIn("FACTORY_MODEL_TOKEN must not be present in the publish job", result.err)
        self.assertExit(self.publish(FACTORY_GIT_TOKEN=""), 1)
        (self.repo / ".factory" / "assessment.md").unlink()
        self.assertExit(self.publish(), 7)
