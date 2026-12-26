"""Port ticket #38: `guard` against a fake GitHub and a local Git remote.

The program asks for `https://github.com/<repo>.git`. A `git` shim on PATH
sends that to a bare repository, so no test needs a switch in the program.
"""

import gzip
import hashlib
import io
import json
import os
import shutil
import subprocess
import tarfile
import unittest

from .harness import BlackBoxTest, slice_config
from .test_fetch import TICKET_HASH

TRACKER, GIT = "ghs_TRACKERtoken0123456789", "ghs_GITtoken9876543210"
REPO = "/repos/example-org/example-repo"
TITLE, BODY = "Save a search", "## Intent\n\nLet customers save a search, so they find it again faster.\n"
BOT = {"login": "github-actions[bot]", "id": 41898282, "type": "Bot"}
LABEL = slice_config()["tracker"]["states"]
INTENT_PATH, INTENT_TEXT = "openspec/changes/7/intent.md", b"# Intent\n"


def person(uid: int) -> dict:
    return {"login": f"user{uid}", "id": uid, "type": "User"}


def at(minute: int) -> str:
    return f"2026-12-01T{9 + minute // 60:02d}:{minute % 60:02d}:00Z"


class GuardFixture(BlackBoxTest):
    """A fake GitHub and a local Git remote. `test_publish.py` uses it too."""

    def setUp(self):
        super().setUp()
        self.project(slice_config())
        self.remote = self.tmp / "remote.git"
        source = self.tmp / "source"
        source.mkdir()
        self.git(source, "init", "-q", "-b", "main")
        (source / "app.py").write_text("print('hi')\n")
        (source / "CODEOWNERS").write_text("# owners\n* @User1001 @example-org/devs\n")
        self.base = self.commit(source, "base")
        (source / INTENT_PATH).parent.mkdir(parents=True)
        (source / INTENT_PATH).write_bytes(INTENT_TEXT)
        self.intent = self.commit(source, "intent")
        self.git(self.tmp, "init", "-q", "--bare", str(self.remote))
        self.git(source, "push", "-q", str(self.remote), f"{self.base}:refs/heads/main",
                 f"{self.intent}:refs/heads/factory/7")
        self.shim()

    # --- local Git -------------------------------------------------------------------

    def git(self, cwd, *args) -> str:
        env = {"PATH": os.environ.get("PATH", os.defpath), "HOME": str(self.home), "GIT_CONFIG_NOSYSTEM": "1",
               "GIT_CONFIG_GLOBAL": os.devnull, "GIT_AUTHOR_NAME": "t", "GIT_AUTHOR_EMAIL": "t@example.invalid",
               "GIT_COMMITTER_NAME": "t", "GIT_COMMITTER_EMAIL": "t@example.invalid"}
        return subprocess.run(["git", "-c", "commit.gpgsign=false", *args], cwd=cwd, env=env, check=True,
                              capture_output=True).stdout.decode().strip()

    def commit(self, source, message) -> str:
        self.git(source, "add", "-A")
        self.git(source, "commit", "-q", "-m", message)
        return self.git(source, "rev-parse", "HEAD")

    def shim(self) -> None:
        """A `git` that records its arguments and points GitHub at the local remote."""
        self.bin = self.tmp / "bin"
        self.bin.mkdir()
        self.argv_log, self.env_log = self.tmp / "git-argv", self.tmp / "git-env"
        script = self.bin / "git"
        script.write_text(
            "#!/bin/sh\n"
            f"printf '%s\\n' \"$@\" >> '{self.argv_log}'\n"
            f"env >> '{self.env_log}'\n"
            f"exec '{shutil.which('git')}' -c protocol.file.allow=always "
            f"-c 'url.file://{self.remote}.insteadOf=https://github.com/example-org/example-repo.git' \"$@\"\n")
        script.chmod(0o755)

    # --- the fake ticket -------------------------------------------------------------

    def ticket(self, labels: list[str], events: list[tuple], comments: list[tuple] = (), *, branch: str | None = None,
               state: str = "OPEN"):
        """events: (minute, actor, "+"/"-", state). comments: (minute, user, body)."""
        fake = self.fake or self.github()  # a second call changes the ticket
        fake.serve("graphql issue", {"data": {"repository": {"issue": {
            "id": "I_1", "number": 7, "title": TITLE, "body": BODY, "state": state, "createdAt": at(0),
            "updatedAt": at(0), "lastEditedAt": None, "author": self.graphql_actor(person(1001)),
            "labels": {"totalCount": len(labels), "pageInfo": {"hasNextPage": False},
                       "nodes": [{"name": LABEL.get(x, x)} for x in labels]},
            "userContentEdits": {"totalCount": 0}}}}})
        fake.serve("graphql comments", {"data": {"repository": {"issue": {"comments": {
            "pageInfo": {"hasNextPage": False, "endCursor": None},
            "nodes": [{"id": f"IC_{i}", "fullDatabaseId": str(2500000000 + i), "body": body,
                       "createdAt": at(minute), "updatedAt": at(minute), "lastEditedAt": None,
                       "author": self.graphql_actor(user)} for i, (minute, user, body) in enumerate(comments)]}}}}})
        fake.serve(f"GET {REPO}/issues/7/timeline?per_page=100", [
            {"id": 9000 + i, "node_id": f"LE_{i}", "event": "labeled" if sign == "+" else "unlabeled",
             "label": {"name": LABEL[name]}, "actor": actor, "created_at": at(minute),
             "performed_via_github_app": None} for i, (minute, actor, sign, name) in enumerate(events)])
        fake.serve(f"GET {REPO}", {"default_branch": "main"})
        fake.serve(f"GET {REPO}/git/ref/heads/main", self.ref("main", self.base))
        fake.serve(f"GET {REPO}/git/ref/heads/factory/7", *(
            (self.ref("factory/7", branch),) if branch else ({"message": "Not Found"}, 404)))
        fake.serve(f"GET {REPO}/pulls?per_page=100&head=example-org%3Afactory%2F7&state=all&sort=created&direction=asc",
                   [])
        created = {"id": 2500000099, "node_id": "IC_new", "user": BOT, "body": "x", "created_at": at(59),
                   "updated_at": at(59)}
        fake.serve(f"POST {REPO}/issues/7/comments", created, 201)
        fake.serve(f"POST {REPO}/issues/7/labels", [])
        for name in LABEL.values():
            fake.serve(f"DELETE {REPO}/issues/7/labels/{name.replace(':', '%3A')}", [])
        return fake

    @staticmethod
    def graphql_actor(user: dict) -> dict:
        login = user["login"].removesuffix("[bot]")
        return {"__typename": user["type"], "login": login, "databaseId": user["id"]}

    @staticmethod
    def ref(branch: str, sha: str) -> dict:
        return {"ref": f"refs/heads/{branch}", "object": {"type": "commit", "sha": sha}}

    def guard(self, key="7", **env):
        base = {"FACTORY_KEY": key, "FACTORY_TRACKER_TOKEN": TRACKER, "FACTORY_GIT_TOKEN": GIT,
                "GITHUB_REF_NAME": "main", "GITHUB_RUN_ID": "77", "GITHUB_OUTPUT": str(self.tmp / "gh-output"),
                "PATH": f"{self.bin}{os.pathsep}{os.environ.get('PATH', os.defpath)}"}
        return self.factory("--repo", str(self.repo), "guard", "--workdir", str(self.work), env=base | env)

    def outputs(self) -> str:
        path = self.tmp / "gh-output"
        return path.read_text() if path.exists() else ""

    def posted(self) -> list[str]:
        return [json.loads(s.body)["body"] for s in self.fake.seen if s.route == f"POST {REPO}/issues/7/comments"]

    def writes(self) -> list[str]:
        """Comment and label calls in order, as `METHOD tail`."""
        return [f"{s.route.split()[0]} {s.route.split('/issues/7/')[1]}" for s in self.fake.seen
                if s.route.split()[0] in ("POST", "DELETE") and "/issues/7/" in s.route]

    def gated_history(self):
        def bot(kind, extra):
            return (f"[AI] text\n\nFACTORY v1 kind={kind} key=7 phase={'spec' if kind == 'gate2' else 'intent'} "
                    f"run=r1 runkey=0123456789abcdef {extra}\n")

        content = hashlib.sha256(INTENT_TEXT).hexdigest()
        files = hashlib.sha256(f"{INTENT_PATH}\t100644\t{content}\n".encode()).hexdigest()
        events = [(1, person(1001), "+", "intent"), (4, BOT, "-", "intent"), (4, BOT, "+", "intent_review"),
                  (6, person(1001), "-", "intent_review"), (6, person(1001), "+", "spec")]
        comments = [(2, BOT, bot("gate1", f"actor=1001 tickethash={TICKET_HASH}")),
                    (3, BOT, bot("intent", f"commit={self.intent} base={self.base} framework=openspec change=7 "
                                           f"hash={files} assumes=- source=drafted"))]
        return events, comments

    def tarball(self, fake, data: bytes):
        fake.serve(f"GET {REPO}/tarball/{self.intent}", data)


@unittest.skipUnless(shutil.which("git"), "git is not installed")
class GuardTest(GuardFixture):

    def test_gate1_starts_an_intent_run(self):
        fake = self.ticket(["intent"], [(1, person(1001), "+", "intent")])
        result = self.guard()
        self.assertExit(result, 0)
        self.assertIn("factory guard: run: Gate 1 passed", result.err)
        gate1, start = self.posted()
        runkey = hashlib.sha256(b"7|intent|-|").hexdigest()[:16]
        self.assertEqual(gate1, "[AI] Gate 1 passed: the ticket entered the factory.\n\n"
                         f"FACTORY v1 kind=gate1 key=7 phase=intent run=77-1 runkey={runkey} actor=1001 "
                         f"tickethash={TICKET_HASH}\n")
        self.assertRegex(start, rf"^\[AI\] Run started\.\n\nFACTORY v1 kind=start key=7 phase=intent run=77-1 "
                                rf"runkey={runkey} attempt=1 expires=[0-9]{{10}}\n$")
        self.assertEqual(self.get("in/guard.json"), {
            "version": 1, "key": "7", "phase": "intent", "run": "77-1", "runkey": runkey, "ref": "main",
            "base": self.base, "input": None, "intent": None, "spec": None, "plan": None, "framework": "openspec",
            "change": "7", "tickethash": TICKET_HASH, "approver": None})
        self.assertEqual(self.get("in/authors.json"), {"version": 1, "members": {"codeowners": ["1001"]}})
        self.assertFalse((self.work / "in" / "base.tar").exists())  # intent runs get no code export
        self.assertEqual(self.outputs(), f"proceed=true\nphase=intent\nrunkey={runkey}\nrun_value=77-1\n")
        by_token = {s.authorization for s in fake.seen}
        self.assertEqual(by_token, {f"Bearer {TRACKER}", f"Bearer {GIT}"})

    def test_the_run_value_output_names_the_attempt(self):
        self.ticket(["intent"], [(1, person(1001), "+", "intent")])
        self.assertExit(self.guard(GITHUB_RUN_ATTEMPT="2"), 0)
        self.assertIn("\nrun_value=77-2\n", self.outputs())
        self.assertIn(" run=77-2 ", self.posted()[-1])

    def test_git_gets_the_token_as_a_header_only(self):
        self.ticket(["intent"], [(1, person(1001), "+", "intent")])
        self.assertExit(self.guard(), 0)
        argv, env = self.argv_log.read_text(), self.env_log.read_text()
        self.assertIn("fetch\n", argv)
        self.assertNotIn(GIT, argv)
        self.assertNotIn(TRACKER, argv + env)
        self.assertIn("extraHeader", env)
        for name in ("FACTORY_", "GITHUB_"):
            self.assertNotIn(name, env)  # Git gets an environment of its own

    def test_gate2_exports_the_approved_commit(self):
        events, comments = self.gated_history()
        fake = self.ticket(["spec"], events, comments, branch=self.intent)
        tar = io.BytesIO()
        with tarfile.open(fileobj=tar, mode="w", format=tarfile.USTAR_FORMAT) as out:
            info = tarfile.TarInfo("example/app.py")
            out.addfile(info, io.BytesIO(b""))
        self.tarball(fake, gzip.compress(tar.getvalue()))
        result = self.guard()
        self.assertExit(result, 0)
        self.assertIn("factory guard: run: gate2 passed", result.err)
        self.assertEqual([p.splitlines()[-1].split()[2] for p in self.posted()], ["kind=gate2", "kind=start"])
        doc = self.get("in/guard.json")
        self.assertEqual((doc["phase"], doc["intent"], doc["base"]), ("spec", self.intent, self.base))
        self.assertEqual((self.work / "in" / "base.tar").read_bytes(), tar.getvalue())

    def test_a_download_that_is_no_tar_file_fails(self):
        events, comments = self.gated_history()
        fake = self.ticket(["spec"], events, comments, branch=self.intent)
        self.tarball(fake, gzip.compress(b"<html>" * 200))
        self.assertExit(self.guard(), 5)
        self.assertFalse((self.work / "in" / "base.tar").exists())

    def test_moved_branch_stops_the_ticket(self):
        events, comments = self.gated_history()
        self.ticket(["spec"], events, comments, branch=self.base)
        result = self.guard()
        self.assertExit(result, 2)
        self.assertIn("head_changed: the branch head is not the commit of the latest marker", result.err)
        self.assertEqual(self.writes(), ["POST labels", "POST comments", "DELETE labels/factory%3Aspec"])

    def test_actor_not_allowed_stops_the_ticket(self):
        self.ticket(["intent"], [(1, person(9999), "+", "intent")])
        result = self.guard()
        self.assertExit(result, 2)
        self.assertEqual(self.posted()[0].splitlines()[0],
                         "[AI] Stopped (actor_not_allowed). A person must look at this ticket.")
        self.assertEqual(self.writes(), ["POST labels", "POST comments", "DELETE labels/factory%3Aintent"])
        self.assertEqual(self.outputs(), "proceed=false\nphase=intent\nrunkey=\nrun_value=\n")
        self.assertFalse((self.work / "in" / "guard.json").exists())

    def stopped_then_moved_back(self, *comments):
        """A stop, then a removal of the label by someone outside gate1_actors (ADR-0041)."""
        events = [(1, person(1001), "+", "intent"), (2, BOT, "-", "intent"), (2, BOT, "+", "stopped"),
                  (3, person(9999), "-", "stopped"), (3, person(9999), "+", "intent")]
        self.ticket(["intent"], events, [*comments, (4, person(1001), "[Human] please go on")])

    def test_a_deleted_stop_comment_does_not_restart(self):
        self.stopped_then_moved_back()
        result = self.guard()
        self.assertExit(result, 10)
        self.assertIn("the stopped label was added after the last reset", result.err)
        self.assertEqual(self.writes(), [])

    def test_an_emptied_stop_comment_does_not_restart(self):
        self.stopped_then_moved_back((2, BOT, "[AI] ok"))
        result = self.guard()
        self.assertExit(result, 10)
        self.assertEqual(self.writes(), [])

    def test_closed_ticket_is_ignored(self):
        self.ticket(["intent"], [(1, person(1001), "+", "intent")], state="CLOSED")
        self.assertExit(self.guard(), 10)
        self.assertEqual(self.writes(), [])
        self.assertEqual(self.outputs(), "proceed=false\nphase=\nrunkey=\nrun_value=\n")

    def test_other_ref_is_refused(self):
        self.ticket(["intent"], [(1, person(1001), "+", "intent")])
        result = self.guard(GITHUB_REF_NAME="feature")
        self.assertExit(result, 2)
        self.assertEqual(self.writes(), [])

    def test_bad_key_is_refused_before_any_call(self):
        fake = self.github()
        for key in ("../main", "07", "", "7;x"):
            with self.subTest(key):
                self.assertExit(self.guard(key=key), 2)
        self.assertEqual(fake.seen, [])
        self.assertFalse(self.argv_log.exists())

    def test_secret_of_another_job_aborts(self):
        fake = self.github()
        for extra in ({"FACTORY_MODEL_TOKEN": "m"}, {"GH_TOKEN": "x"}, {"FACTORY_EXITS": "1"}, {"SURPRISE": "1"}):
            with self.subTest(extra):
                result = self.guard(**extra)
                self.assertExit(result, 1)
                self.assertIn("environment refused: " + next(iter(extra)), result.err)
        self.assertEqual(fake.seen, [])

    def test_tokens_are_required(self):
        fake = self.github()
        result = self.guard(FACTORY_GIT_TOKEN="")
        self.assertExit(result, 1)
        self.assertIn("FACTORY_TRACKER_TOKEN and FACTORY_GIT_TOKEN must be set", result.err)
        self.assertEqual(fake.seen, [])

    def test_tracker_error_is_a_transport_error(self):
        fake = self.fake or self.github()  # a second call changes the ticket
        fake.serve("graphql issue", {"message": "Not Found"}, 404)
        result = self.guard()
        self.assertExit(result, 5)
        self.assertNotIn(TRACKER, result.out + result.err)

    def test_groups_and_codeowners_resolve_to_account_ids(self):
        cfg = slice_config()
        cfg["tracker"]["gate1_actors"] = "group:example-org/devs"
        cfg["tracker"]["comment_authors"] = ["gate1_actors", "codeowners"]
        self.project(cfg)
        fake = self.ticket(["intent"], [(1, person(1001), "+", "intent")], [(2, person(1002), "[Human] hi\n")])
        team = "/orgs/example-org/teams/devs"
        fake.serve(f"GET {team}", {"slug": "devs"})
        fake.serve(f"GET {team}/memberships/user1001", {"state": "active", "role": "member"})
        fake.serve(f"GET {team}/memberships/user1002", {"message": "Not Found"}, 404)
        fake.serve("GET /users/user1001", person(1001))
        result = self.guard()
        self.assertExit(result, 0)
        self.assertEqual(self.get("in/authors.json"), {"version": 1, "members": {
            "codeowners": ["1001"], "group:example-org/devs": ["1001"]}})
        self.assertIsNone(self.get("in/guard.json")["input"])  # 1002 holds no role

    def test_odd_environments_fail_closed(self):
        fake = self.ticket(["intent"], [(1, person(1001), "+", "intent")])
        with self.subTest("a variable with no name"):
            result = self.guard(**{"": "x"})
            self.assertExit(result, 1)
            self.assertIn("environment refused:  is neither", result.err)
        with self.subTest("an empty PATH finds no git"):
            self.assertExit(self.guard(PATH=""), 1)
        self.assertEqual(fake.seen, [])
        with self.subTest("a value that is not UTF-8 is not written"):
            self.assertExit(self.guard(FACTORY_FRAMEWORK="\udcff"), 1)
            self.assertFalse((self.work / "in" / "guard.json").exists())
            # The run key is out already, so the failure job can record the crash (ADR-0047).
            self.assertRegex(self.outputs(), r"\Aproceed=true\nphase=intent\nrunkey=[0-9a-f]{16}\nrun_value=77-1\n\Z")

    def test_a_failed_start_post_still_gives_the_run_key(self):  # ADR-0047
        fake = self.ticket(["intent"], [(1, person(1001), "+", "intent")])
        fake.serve("POST /repos/example-org/example-repo/issues/7/comments", {"message": "boom"}, 500)
        result = self.guard()
        self.assertExit(result, 5)
        self.assertIn("runkey=", self.outputs())

    def test_init_gate(self):
        (self.repo / ".factory" / "assessment.md").unlink()
        self.assertExit(self.guard(), 7)
