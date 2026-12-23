"""The local mirror (factory.gitrepo) against a local bare "remote". No network."""

import os
import shutil
import subprocess
import tempfile
import unittest
from pathlib import Path

from factory import markers
from factory.exits import FactoryExit
from factory.gitrepo import GitError, GitRepo

HAS_GIT = shutil.which("git") is not None


def git(cwd, *args, env=None):
    base = {"PATH": os.environ.get("PATH", "/usr/bin:/bin"), "HOME": str(cwd), "GIT_CONFIG_NOSYSTEM": "1",
            "GIT_CONFIG_GLOBAL": os.devnull, "GIT_AUTHOR_NAME": "t", "GIT_AUTHOR_EMAIL": "t@example.invalid",
            "GIT_COMMITTER_NAME": "t", "GIT_COMMITTER_EMAIL": "t@example.invalid"}
    out = subprocess.run(["git", "-c", "commit.gpgsign=false", *args], cwd=cwd, env=base | (env or {}),
                         capture_output=True, check=True)
    return out.stdout.decode().strip()


@unittest.skipUnless(HAS_GIT, "git is not installed")
class GitRepoTest(unittest.TestCase):
    def setUp(self):
        self.tmp = Path(tempfile.mkdtemp())
        self.addCleanup(shutil.rmtree, self.tmp)
        # A "remote" with main and a factory branch holding one intent commit.
        work = self.tmp / "work"
        work.mkdir()
        git(work, "init", "-q", "-b", "main")
        (work / "app.py").write_text("print('hi')\n")
        git(work, "add", "-A")
        git(work, "commit", "-q", "-m", "base")
        self.base = git(work, "rev-parse", "HEAD")
        (work / "openspec" / "changes" / "123").mkdir(parents=True)
        (work / "openspec" / "changes" / "123" / "intent.md").write_text("# Intent\n")
        git(work, "add", "-A")
        git(work, "commit", "-q", "-m", "intent")
        self.intent = git(work, "rev-parse", "HEAD")
        git(self.tmp, "init", "-q", "--bare", "remote.git")
        git(work, "push", "-q", str(self.tmp / "remote.git"), f"{self.base}:refs/heads/main",
            f"{self.intent}:refs/heads/factory/123")
        self.remote = f"file://{self.tmp / 'remote.git'}"
        self.repo = GitRepo(self.tmp / "mirror.git", self.remote, allow_file=True)
        self.repo.fetch("+refs/heads/main:refs/remotes/origin/main",
                        "+refs/heads/factory/123:refs/remotes/origin/factory/123")

    def test_reads(self):
        self.assertEqual(self.repo.resolve("refs/remotes/origin/factory/123"), self.intent)
        self.assertIsNone(self.repo.resolve("refs/remotes/origin/nope"))
        c = self.repo.commit(self.intent)
        self.assertEqual(c.parents, (self.base,))
        self.assertEqual(c.added, ("openspec/changes/123/intent.md",))
        self.assertEqual(c.changed, ())
        self.assertTrue(self.repo.is_ancestor(self.base, self.intent))
        self.assertFalse(self.repo.is_ancestor(self.intent, self.base))
        want = markers.files_hash([("openspec/changes/123/intent.md", "100644", b"# Intent\n")])
        self.assertEqual(self.repo.files_hash(self.intent, ["openspec/changes/123/intent.md"]), want)
        self.assertIsNone(self.repo.files_hash(self.intent, ["missing.md"]))

    def test_commit_and_push_with_lease(self):
        patch = (b"diff --git a/openspec/changes/123/proposal.md b/openspec/changes/123/proposal.md\n"
                 b"new file mode 100644\nindex " + b"0" * 40 + b"..e69de29bb2d1d6434b8b29ae775ad8c2e48c5391\n")
        sha = self.repo.commit_patch(self.intent, patch, "factory: spec for 123\n", at=1_800_000_000)
        c = self.repo.commit(sha)
        self.assertEqual((c.parents, c.added), ((self.intent,), ("openspec/changes/123/proposal.md",)))
        # Reproducible: same input, same commit.
        self.assertEqual(self.repo.commit_patch(self.intent, patch, "factory: spec for 123\n", 1_800_000_000), sha)
        with self.assertRaises(GitError):  # stale lease
            self.repo.push("factory/123", sha, expected=self.base)
        self.repo.push("factory/123", sha, expected=self.intent)
        self.repo.fetch("+refs/heads/factory/123:refs/remotes/origin/factory/123")
        self.assertEqual(self.repo.resolve("refs/remotes/origin/factory/123"), sha)

    def test_new_branch_lease(self):
        sha = self.repo.commit_patch(self.base, b"", "empty\n", at=1)
        self.repo.push("factory/new-1", sha, expected=None)
        other = self.repo.commit_patch(self.base, b"", "other\n", at=2)
        with self.assertRaises(GitError):  # it exists now: an "absent" lease fails
            self.repo.push("factory/new-1", other, expected=None)

    def test_never_pushes_other_branches(self):
        for branch in ("main", "refs/heads/main", "factory/../main", "release/1", "factory/"):
            with self.subTest(branch), self.assertRaises(FactoryExit):
                self.repo.push(branch, self.intent, expected=None)

    def test_bad_patch_is_an_error(self):
        with self.assertRaises(GitError):
            self.repo.commit_patch(self.intent, b"diff --git a/x b/x\nnonsense\n", "m\n", at=1)

    def test_remote_must_be_https(self):
        for url in ("http://github.com/o/r.git", "ssh://git@github.com/o/r.git", "file:///tmp/x", "ext::sh"):
            with self.subTest(url), self.assertRaises(GitError):
                GitRepo(self.tmp / "m2.git", url)

    def test_token_not_in_argv(self):
        seen = []

        def spy(cmd, **kw):
            seen.append((cmd, kw["env"]))
            return subprocess.CompletedProcess(cmd, 0, b"", b"")
        GitRepo(self.tmp / "m3.git", "https://github.com/o/r.git", token="sekrit-token-value", runner=spy)
        argv = " ".join(" ".join(c) for c, _ in seen)
        self.assertNotIn("sekrit", argv)
        env = seen[0][1]
        headers = [env[k.replace("KEY", "VALUE")] for k, v in env.items()
                   if k.startswith("GIT_CONFIG_KEY_") and v.endswith(".extraHeader")]
        self.assertEqual(len(headers), 1)
        self.assertTrue(headers[0].startswith("Authorization: Basic "))


if __name__ == "__main__":
    unittest.main()
