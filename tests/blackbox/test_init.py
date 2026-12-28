"""Port ticket #41: `factory init` (scan, questions, draft, apply) and the init gate."""

import hashlib
import json
import os
import unittest

from . import repos
from .harness import BlackBoxTest, slice_config

QUESTIONS = 13
FILES = [".factory/assessment.md", ".factory/config.json"] + [
    f".factory/dod/{name}.md" for name in ("build", "intent", "plan", "pr", "spec", "test")]
NO_INSTRUCTIONS = ("gap      instructions  -                              "
                   "The factory run loads no instruction file: bare mode skips CLAUDE.md (9.3).")
SECRET = "ghp_" + "a" * 36


def existing(**change) -> dict:
    """A config that passes the schema but has no `init` block."""
    cfg = slice_config()
    del cfg["init"]
    cfg["enabled"] = False
    cfg.update(change)
    return cfg


class InitCase(BlackBoxTest):
    def setUp(self):
        super().setUp()
        repos.make(self.repo)

    def init(self, *args, tty=None, repo=None, env=None):
        return self.factory("--repo", str(repo or self.repo), "init", *args, tty=tty, env=env)

    def draft(self, **kw):
        """Ask all questions; return the hash of the draft."""
        result = self.init(tty=repos.answers(), **kw)
        self.assertExit(result, 0)
        return self.hash_from(result.out)

    def hash_from(self, out):
        return out.rsplit("factory init --apply ", 1)[1].split()[0]

    def drafts(self):
        return sorted((self.home / ".factory" / "drafts").glob("*"))

    def config(self):
        return json.loads((self.repo / ".factory" / "config.json").read_bytes())

    def assertRefused(self, result, code, message):
        self.assertExit(result, code)
        self.assertEqual(result.err, f"factory: {message}\n")


class InitGateTest(BlackBoxTest):
    def test_cloud_command_before_init(self):
        self.project(slice_config(), assessment=False)
        fake = self.github()
        result = self.factory("--repo", str(self.repo), "guard")
        self.assertExit(result, 7)
        self.assertEqual(len(result.err.strip().splitlines()), 1)  # 11.4: one log line
        self.assertIn("assessment.md", result.err)
        self.assertEqual(fake.seen, [])  # nothing posted or moved

    def test_apply_with_a_bad_hash_is_refused(self):
        self.project(slice_config())
        self.assertExit(self.factory("--repo", str(self.repo), "init", "--apply", "nothex"), 2)


class ListingLimitsTest(InitCase):
    """ADR-0058: a small object store can list very much."""

    def bomb(self, leaf: list, width: int, levels: int, name: str = "d"):
        tree = repos.mktree(self.repo, leaf)
        for _ in range(levels):
            tree = repos.mktree(self.repo, [("040000", tree, f"{name}{i}") for i in range(width)])
        repos.set_head(self.repo, tree)

    def blob(self):
        return repos.git(self.repo, "hash-object", "-w", "--stdin", data=b"x\n").strip()

    def assertLimit(self, message):
        for args in (("init", "--scan"), ("doctor",)):
            with self.subTest(args=args):
                result = self.factory("--repo", str(self.repo), *args)
                self.assertExit(result, 1)
                self.assertEqual(result.out, "")
                self.assertEqual(result.err, f"factory: repo: {message}\n")

    def test_too_many_files(self):
        blob = self.blob()
        self.bomb([("100644", blob, f"f{i}") for i in range(10)], 10, 5)
        self.assertLimit("the commit lists more than 200000 records")

    def test_too_many_empty_folders(self):
        self.bomb([], 100, 3)
        self.assertLimit("the commit lists more than 200000 records")

    def test_too_many_bytes(self):
        blob = self.blob()
        long = "n" * 250
        self.bomb([("100644", blob, f"{long}{i}") for i in range(10)], 10, 4, long)
        self.assertLimit("the commit lists more than 32000000 bytes")

    def test_a_path_listed_twice(self):
        blob = self.blob()
        repos.set_head(self.repo, repos.mktree(self.repo, [("100644", blob, "Makefile")] * 2))
        self.assertLimit("a path is listed twice")


class ScanTest(InitCase):
    def test_healthy_repo(self):
        result = self.init("--scan")
        self.assertExit(result, 0)
        self.assertEqual(result.err, "")
        self.assertEqual(result.out, "\n".join([
            "# Project Assessment", "",
            "blockers: 0  gaps: 1  not assessed: whether tests pass offline (run `factory run-tests --trial`)", "",
            "```", NO_INSTRUCTIONS,
            "info     docs          -                              "
            "1 documentation files (README, docs, architecture and decision records).",
            "info     size          -                              9 files, 10 lines in non-vendored text files.",
            "info     size          -                              Most common extensions: .py 2, .toml 2, "
            ".lock 1, .md 1, .yml 1.", "```", ""]))
        self.assertFalse((self.repo / ".factory").exists())

    def test_rules(self):
        (self.repo / "uv.lock").unlink()
        repos.commit(self.repo, {
            "AGENTS.md": "rules\n", "CLAUDE.md": "x\n" * 210, ".specify/a": "x", "openspec/changes/1/a.md": "x",
            "openspec/changes/archive/2/a.md": "x", "_bmad-output/x": "x", "vendor/key.txt": SECRET,
            "conf/key.txt": SECRET + "\n", ".claude/settings.json": '{"permissions": {"defaultMode": "bypass\\u0050ermissions"}}'})
        result = self.init("--scan")
        self.assertExit(result, 0)
        for row in (
                "blockers: 1  gaps: 8",
                "blocker  fit           `.claude/settings.json`        Harness config that the 12.8 scan rejects",
                "gap      fit           `conf/key.txt`                 Matches a secret pattern. Value not shown.",
                "gap      instructions  `AGENTS.md`                    Claude Code skips it",
                "gap      instructions  `CLAUDE.md`                    210 lines; the vendor target is under 200.",
                "gap      build         -                              Build files but no lockfile.",
                "gap      sdd           `.specify/`                    Spec Kit artifacts found",
                "gap      sdd           `_bmad/`                       BMad artifacts found",
                "gap      sdd           -                              Artifacts of two or more frameworks",
                "info     sdd           `openspec/`                    OpenSpec found; 1 open changes."):
            self.assertIn(row, result.out)
        self.assertNotIn("vendor/key.txt", result.out)
        self.assertNotIn("ghp_", result.out)

    def test_symlinks_and_submodules_in_build_paths(self):
        os.symlink("/etc/passwd", self.repo / "src" / "link")
        repos.commit(self.repo)
        sha = repos.git(self.repo, "rev-parse", "HEAD").strip()
        repos.add_entry(self.repo, b"src/sub", sha, "160000")
        result = self.init("--scan")
        self.assertExit(result, 0)
        self.assertIn("`src/link`                     A symlink in build paths (12.8).", result.out)
        self.assertIn("`src/sub`                      A submodule in build paths (12.8).", result.out)

    def test_harness_settings_that_are_a_link_or_too_large(self):
        os.symlink("/etc/hosts", self.repo / "settings.json")
        (self.repo / ".claude").mkdir()
        os.rename(self.repo / "settings.json", self.repo / ".claude" / "settings.json")
        repos.commit(self.repo, {"a/.claude/settings.local.json": " " * 1_000_001 + "{}"})
        result = self.init("--scan")
        self.assertExit(result, 0)
        self.assertIn("blockers: 2", result.out)

    def test_a_linked_claude_folder_blocks(self):
        os.symlink("cfg", self.repo / ".claude")
        repos.commit(self.repo, {"cfg/settings.json": '{"permissions": {"defaultMode": "bypassPermissions"}}'})
        repos.add_entry(self.repo, b"a/.Claude", b"../cfg", mode="120000")
        repos.add_entry(self.repo, b"b/.claude", b"1" * 40, mode="160000")
        result = self.init("--scan")
        self.assertExit(result, 0)
        self.assertIn("blockers: 3", result.out)
        for path in (".claude", "a/.Claude", "b/.claude"):
            self.assertIn(f"`{path}`", result.out)
        self.assertIn("A link or submodule named .claude hides harness config (12.8).", result.out)

    def test_hostile_paths_are_escaped(self):
        for path in (b"c/k\xffy", "c/a\u202eb".encode(), b"c/n\nl", b"c/e\x1bs", b"c/t`ick\\"):
            repos.add_entry(self.repo, path, SECRET.encode())
        result = self.init("--scan")
        self.assertExit(result, 0)
        for shown in ("`c/k\\udcffy`", "`c/a\\u202eb`", "`c/n\\u000al`", "`c/e\\u001bs`", "`c/t\\u0060ick\\u005c`"):
            self.assertIn(shown, result.out)
        self.assertNotIn("ghp_", result.out + result.err)

    def test_an_extension_that_is_not_utf8(self):
        other = self.tmp / "binary"
        repos.make(other, {}, origin=None)
        repos.add_entry(other, b"c/x.\xff")
        result = self.init("--scan", repo=other)
        self.assertExit(result, 0)
        self.assertIn("Most common extensions: .\\udcff 1.", result.out)

    def test_an_extension_cannot_close_the_fence(self):
        other = self.tmp / "forged"
        repos.make(other, {}, origin=None)
        repos.add_entry(other, "a.x\n```\n# forged\u2028".encode())
        result = self.init("--scan", repo=other)
        self.assertExit(result, 0)
        self.assertIn(".x\\u000a\\u0060\\u0060\\u0060\\u000a# forged\\u2028 1.", result.out)
        self.assertNotIn("\n# forged", result.out)

    def test_greek_final_sigma(self):
        other = self.tmp / "greek"
        repos.make(other, {"a.\u039f\u0394\u039f\u03a3": "x"}, origin=None)
        self.assertIn("Most common extensions: .\u03bf\u03b4\u03bf\u03c2 1.", self.init("--scan", repo=other).out)

    def test_git_reads_nothing_hostile(self):
        pwned = self.tmp / "pwned"
        hook = self.repo / ".git" / "hooks" / "post-checkout"
        hook.write_text(f"#!/bin/sh\ntouch {pwned}\n")
        hook.chmod(0o755)
        repos.git(self.repo, "config", "core.fsmonitor", f"touch {pwned}")
        for planted in (self.tmp / "git", self.repo / "git"):
            planted.write_text(f"#!/bin/sh\ntouch {pwned}\n")
            planted.chmod(0o755)
        config = self.tmp / "gitconfig"
        config.write_text(f"[core]\n\tfsmonitor = touch {pwned}\n")
        clean = self.init("--scan")
        hostile = self.init("--scan", env={
            "PATH": ".::" + os.environ["PATH"], "GIT_DIR": "/nonexistent", "GIT_CONFIG_GLOBAL": str(config),
            "GIT_CONFIG_COUNT": "1", "GIT_CONFIG_KEY_0": "core.fsmonitor", "GIT_CONFIG_VALUE_0": f"touch {pwned}",
            "GIT_ALTERNATE_OBJECT_DIRECTORIES": "/nonexistent", "GIT_OBJECT_DIRECTORY": "/nonexistent"})
        self.assertExit(hostile, 0)
        self.assertEqual(hostile.out, clean.out)
        self.assertFalse(pwned.exists())


class AskTest(InitCase):
    def test_ask_writes_only_the_draft(self):
        before = repos.snapshot(self.repo)
        result = self.init(tty=repos.answers())
        self.assertExit(result, 0)
        self.assertEqual(result.err, "")
        self.assertTrue(result.out.startswith(
            "Which GitHub repo holds the tickets (owner/repo)? [example-org/app; ? = not known yet] "
            "What do ticket keys look like (a regex)? [^[0-9]+$; ? = not known yet] "
            "Which account ID is the bot (a number)? [none; ? = not known yet] "), result.out[:300])
        self.assertIn("Which paths may a build change (regexes, comma-separated)? [^src/,^tests/; ? = not known yet] ",
                      result.out)
        for path in FILES:
            self.assertIn(f"--- a/{path}\n+++ b/{path}\n@@ -0,0 ", result.out)
        self.assertRegex(result.out, r"\nReview the diff, then run: factory init --apply [0-9a-f]{16}\n\Z")
        self.assertEqual(repos.snapshot(self.repo), before)
        tag = hashlib.sha256(str(self.repo.resolve()).encode()).hexdigest()[:16]
        self.assertEqual([p.name for p in self.drafts()], [f"init-{tag}.json"])
        self.assertEqual(self.drafts()[0].stat().st_mode & 0o777, 0o600)
        draft = self.drafts()[0].read_text(encoding="ascii")
        self.assertTrue(draft.startswith('{"version": 1, "head": "'), draft[:80])
        self.assertIn(f'"hash": "{self.hash_from(result.out)}", "config": {{"version": 1, "enabled": false', draft)

    def test_the_diff_escapes_the_old_file(self):
        (self.repo / ".factory").mkdir()
        (self.repo / ".factory" / "assessment.md").write_bytes(
            b"a\x1b[2J\r\nb\rc\td\xff\xe2\x80\xa8e\nlast")
        result = self.init(tty=repos.answers())
        self.assertExit(result, 0)
        self.assertIn("\n-a\\u001b[2J\n-b\\u000dc\td\ufffd\\u2028e\n-last\n\\ No newline at end of file\n",
                      result.out)

    def test_apply_writes_the_files(self):
        h = self.draft()
        result = self.init("--apply", h)
        self.assertExit(result, 0)
        self.assertEqual(result.out, "".join(f"wrote {path}\n" for path in FILES) +
                         "Open a PR with these files. Set `enabled: true` by hand once no blocker is left.\n")
        self.assertEqual(self.drafts(), [])
        raw = (self.repo / ".factory" / "config.json").read_text(encoding="utf-8")
        cfg = json.loads(raw)
        self.assertEqual(raw, json.dumps(cfg, indent=2, ensure_ascii=False) + "\n")
        self.assertEqual(list(cfg), ["version", "enabled", "key_pattern", "tracker", "identities", "git_host",
                                     "harness", "frameworks", "gates", "test_command", "build_paths", "init"])
        self.assertEqual(list(cfg["gates"]), ["spec_approvers", "plan_approvers", "intent_approvers"])
        self.assertIs(cfg["enabled"], False)
        self.assertEqual(cfg["tracker"]["repo"], "example-org/app")
        self.assertEqual(cfg["test_command"], "make test")
        self.assertEqual(cfg["build_paths"], ["^src/", "^tests/"])
        self.assertNotIn("secret", raw)
        for path in FILES:
            self.assertEqual((self.repo / path).stat().st_mode & 0o777, 0o644, path)
        self.assertEqual(sorted(p.name for p in (self.repo / ".factory").iterdir()),
                         ["assessment.md", "config.json", "dod"])
        validate = self.factory("--repo", str(self.repo), "config", "validate")
        self.assertExit(validate, 0)

    def test_modes_under_another_umask(self):
        old = os.umask(0o027)
        try:
            self.assertExit(self.init("--apply", self.draft()), 0)
        finally:
            os.umask(old)
        mode = lambda path: path.stat().st_mode & 0o777
        self.assertEqual(mode(self.repo / ".factory"), 0o750)
        self.assertEqual(mode(self.repo / ".factory" / "config.json"), 0o644)
        self.assertEqual(mode(self.home / ".factory"), 0o750)
        self.assertEqual(mode(self.home / ".factory" / "drafts"), 0o700)

    def test_unknown_answers_leave_nulls_and_no_init_block(self):
        result = self.init(tty=repos.answers((2, "?"), (5, "?"), (10, "?")))
        self.assertExit(result, 0)
        self.assertTrue(result.out.endswith("Not known yet (1): tracker.bot_account_id. Rerun init later.\n"))
        self.assertExit(self.init("--apply", self.hash_from(result.out)), 0)
        cfg = self.config()
        self.assertIsNone(cfg["tracker"]["bot_account_id"])
        self.assertNotIn("init", cfg)
        self.assertNotIn("default_branch", cfg["git_host"])
        self.assertNotIn("intent_approvers", cfg["gates"])

    def test_bad_answers_are_asked_again(self):
        lines = repos.answers().decode().split("\n")
        lines[2:3] = ["x", "12 3", "  41898282\u00a0"]
        result = self.init(tty="\n".join(lines).encode())
        self.assertExit(result, 0)
        self.assertEqual(result.out.count("Which account ID is the bot"), 3)

    def test_five_bad_answers(self):
        result = self.init(tty=b"\n\n" + b"x\n" * 5)
        self.assertRefused(result, 4, "no valid answer for tracker.bot_account_id")
        self.assertEqual(self.drafts() if (self.home / ".factory").exists() else [], [])

    def test_bad_list_and_key_pattern(self):
        result = self.init(tty=b"\n(\n" + b"(\n" * 4)
        self.assertRefused(result, 4, "no valid answer for key_pattern")

    def test_end_of_input_takes_the_default(self):
        result = self.init(tty=b"\x04" + repos.answers()[1:])
        self.assertExit(result, 0)
        self.assertEqual(result.out.count("Which GitHub repo holds the tickets"), 1)

    def test_no_terminal(self):
        self.assertRefused(self.init(), 4, "init asks questions and needs a terminal; try --scan")

    def test_existing_config_asks_only_nulls(self):
        cfg = existing()
        cfg["harness"]["model"] = None
        repos.commit(self.repo, {".factory/config.json": json.dumps(cfg)})
        result = self.init(tty=b"claude-opus-5-5\n")
        self.assertExit(result, 0)
        self.assertEqual(result.out.count("; ? = not known yet]"), 1)
        self.assertTrue(result.out.startswith("Which model? [none; ? = not known yet] "))
        self.assertIn("--- a/.factory/config.json\n+++ b/.factory/config.json\n@@ -1 +1,", result.out)
        self.assertExit(self.init("--apply", self.hash_from(result.out)), 0)
        self.assertIn("init", self.config())

    def test_a_blocker_turns_the_factory_off(self):
        repos.commit(self.repo, {".factory/config.json": json.dumps(slice_config()),
                                 ".claude/settings.json": '{"a": "--dangerously-skip-permissions"}'})
        result = self.init(tty=b"")
        self.assertExit(result, 0)
        self.assertExit(self.init("--apply", self.hash_from(result.out)), 0)
        self.assertIs(self.config()["enabled"], False)

    def test_crlf_config_is_rewritten(self):
        cfg = existing()
        cfg["harness"]["model"] = None
        repos.commit(self.repo, {".factory/config.json": json.dumps(cfg, indent=2).replace("\n", "\r\n")})
        result = self.init(tty=b"claude-opus-5-5\n")
        self.assertExit(result, 0)
        self.assertNotIn("\r", result.out)

    def test_a_symlinked_committed_config_is_refused(self):
        repos.commit(self.repo, {"real.json": json.dumps(existing())})
        (self.repo / ".factory").mkdir()
        os.symlink("../real.json", self.repo / ".factory" / "config.json")
        repos.commit(self.repo)
        self.assertNoConfigRead("the committed config is a link or not a file")

    def assertNoConfigRead(self, message):
        """ADR-0053: exit 4, no question, no write."""
        before = repos.snapshot(self.repo)
        for args, tty in ((("--scan",), None), ((), repos.answers())):
            with self.subTest(args=args):
                result = self.init(*args, tty=tty)
                self.assertRefused(result, 4, message)
                self.assertEqual(result.out, "")
        self.assertEqual(repos.snapshot(self.repo), before)
        self.assertEqual(self.drafts(), [])

    def test_a_committed_config_that_is_too_large(self):
        repos.commit(self.repo, {".factory/config.json": json.dumps(existing()) + " " * 1_000_000})
        self.assertNoConfigRead("the committed config is over 1000000 bytes")

    def test_a_committed_config_that_is_not_utf8(self):
        repos.commit(self.repo, {".factory/config.json": json.dumps(existing()).encode() + b"\xff"})
        self.assertNoConfigRead("the committed config is not UTF-8")

    def test_a_factory_folder_that_is_a_file(self):
        repos.commit(self.repo, {".factory": "x\n"})
        self.assertNoConfigRead(".factory is not a folder")

    def test_a_config_that_is_a_folder(self):
        repos.commit(self.repo, {".factory/config.json/x": "x\n"})
        self.assertNoConfigRead("the committed config is a link or not a file")

    def test_a_config_name_that_macos_reads_as_the_config(self):
        names = (".Factory/config.json", ".factory/Config.json", ".factory/con\ufb01g.json",
                 ".factory/config.j\u017fon", ".fac\u200ctory/config.json", ".FACTORY/notes.md/x")
        for i, name in enumerate(names):
            with self.subTest(name=ascii(name)):
                other = self.tmp / f"name{i}"
                repos.make(other)
                repos.add_entry(other, name.encode(), json.dumps(existing()).encode())
                result = self.init("--scan", repo=other)
                if name == ".FACTORY/notes.md/x":
                    name = ".FACTORY"
                self.assertRefused(result, 4, "a committed path differs from .factory/config.json "
                                              "only in how its name is written")

    def test_a_null_config_fails_the_schema(self):
        repos.commit(self.repo, {".factory/config.json": "null"})
        self.assertRefused(self.init("--scan"), 4, "the committed config fails the schema (1 problem(s))")

    def test_a_config_that_the_strict_reader_refuses(self):
        text = json.dumps(existing())
        lone = json.dumps(existing(test_command="make \ud800"))
        for i, raw in enumerate(('{"version": 99, ' + text[1:], '{"x": NaN, ' + text[1:], lone,
                                 '{"protected_paths": [], "protected_paths": [], ' + text[1:])):
            with self.subTest(i):
                repos.commit(self.repo, {".factory/config.json": raw})
                self.assertNoConfigRead("the committed config is not JSON")

    def test_an_answer_that_is_not_utf8_crashes(self):
        result = self.init(tty=repos.answers((8, "make caf\udce9")))
        self.assertExit(result, 1)
        self.assertEqual(list((self.home / ".factory").glob("drafts/*.json")), [])

    def test_the_draft_name_follows_links(self):
        link, inner = self.tmp / "link", self.tmp / "inner"
        os.symlink(self.repo, link)
        os.symlink(self.repo / "src", inner)
        for spelled in (link, f"{inner}/.."):
            h = self.draft(repo=spelled)
            tag = hashlib.sha256(str(self.repo.resolve()).encode()).hexdigest()[:16]
            self.assertEqual([p.name for p in self.drafts()], [f"init-{tag}.json"])
        self.assertExit(self.init("--apply", h, repo=link), 0)
        self.assertTrue((self.repo / ".factory" / "config.json").is_file())


class ErrorOrderTest(InitCase):
    def test_arguments_before_the_repo(self):
        plain = self.tmp / "plain"
        plain.mkdir()
        self.assertRefused(self.init("--review-docs", repo=plain), 4, "--review-docs is not built yet (13.6)")
        self.assertRefused(self.init("--scan", "--apply", "0" * 16, repo=plain), 1, "--scan and --apply do not go together")
        for args in (("--apply", "nothex"), ("--scan", "--apply", ""), ("--apply", "0" * 17), ("--apply=A" + "0" * 15,)):
            self.assertRefused(self.init(*args, repo=plain), 2, "--apply takes the 16-digit hash that init printed")
        self.assertExit(self.init("--apply", repo=plain), 1)

    def test_the_repo_before_the_terminal(self):
        plain = self.tmp / "plain"
        plain.mkdir()
        self.assertRefused(self.init(repo=plain), 1,
                           "repo: .git must be a folder (worktrees and .git files are not read)")
        repos.git(plain, "init", "-q", "-b", "main")
        self.assertRefused(self.init(repo=plain), 1, "repo: refs/heads/main has no commit yet")

    def test_the_committed_config_before_the_terminal(self):
        repos.commit(self.repo, {".factory/config.json": "{"})
        self.assertRefused(self.init(), 4, "the committed config is not JSON")
        repos.commit(self.repo, {".factory/config.json": '{"version": 99}'})
        result = self.init("--scan")
        self.assertExit(result, 4)
        self.assertRegex(result.err, r"^factory: the committed config fails the schema \(\d+ problem\(s\)\)\n$")

    def test_packed_refs_and_a_detached_head(self):
        repos.git(self.repo, "pack-refs", "--all")
        self.assertExit(self.init("--scan"), 0)
        repos.git(self.repo, "checkout", "-q", "--detach")
        self.assertExit(self.init("--scan"), 0)


class ApplyRefusalTest(InitCase):
    def assertNothingWritten(self):
        self.assertFalse((self.repo / ".factory" / "config.json").exists())

    def test_no_draft(self):
        self.assertRefused(self.init("--apply", "0" * 16), 2, "no init draft; run factory init first")

    def test_another_hash_or_head(self):
        h = self.draft()
        differs = "the hash or HEAD differs from the draft; run factory init again"
        self.assertRefused(self.init("--apply", "0" * 16), 2, differs)
        repos.commit(self.repo, {"new.txt": "x"})
        self.assertRefused(self.init("--apply", h), 2, differs)
        self.assertNothingWritten()

    def test_an_edited_target(self):
        h = self.draft()
        repos.write(self.repo, {".factory/assessment.md": "edited meanwhile\n"})
        self.assertRefused(self.init("--apply", h), 2,
                           "a target file or the scan changed since the draft; run factory init again")
        self.assertNothingWritten()

    def test_an_edited_draft(self):
        h = self.draft()
        path = self.drafts()[0]
        draft = json.loads(path.read_text())
        for name, change, code in (("config", {"config": existing()}, 2), ("head", {"head": "0" * 40}, 2),
                                   ("no config", {"config": None}, 1), ("list", {"config": []}, 1),
                                   ("text", {"config": "x"}, 1)):
            with self.subTest(name):
                path.write_text(json.dumps({**draft, **change}))
                self.assertExit(self.init("--apply", h), code)
                self.assertNothingWritten()
        for name, text in (("missing key", json.dumps({"hash": h, "head": draft["head"]})), ("not JSON", "{"),
                           ("a list", "[]")):
            with self.subTest(name):
                path.write_text(text)
                self.assertExit(self.init("--apply", h), 1)
                self.assertNothingWritten()

    def test_a_linked_folder(self):
        h = self.draft()
        os.symlink(self.tmp, self.repo / ".factory")
        self.assertRefused(self.init("--apply", h), 2, ".factory is a link or not a folder")
        self.assertFalse((self.tmp / "config.json").exists())

    def test_a_target_that_is_a_link_or_a_folder(self):
        h = self.draft()
        (self.repo / ".factory").mkdir()
        os.symlink(self.tmp / "victim", self.repo / ".factory" / "config.json")
        self.assertRefused(self.init("--apply", h), 2, "config.json is a symlink; init writes no file through a link")
        (self.repo / ".factory" / "config.json").unlink()
        (self.repo / ".factory" / "config.json").mkdir()
        self.assertRefused(self.init("--apply", h), 2, f"{self.repo}/.factory/config.json is not a regular file")

    def test_a_dangling_link_in_the_definition_of_done(self):
        (self.repo / ".factory" / "dod").mkdir(parents=True)
        os.symlink(self.tmp / "nowhere", self.repo / ".factory" / "dod" / "spec.md")
        self.assertRefused(self.init(tty=repos.answers()), 2,
                           "spec.md is a symlink; init writes no file through a link")

    def test_no_planted_temp_link_is_followed(self):
        h = self.draft()
        (self.repo / ".factory").mkdir()
        victim = self.tmp / "victim.txt"
        victim.write_text("keep\n")
        for name in (".config.json.factory-tmp", ".assessment.md.factory-tmp"):
            os.symlink(victim, self.repo / ".factory" / name)
        self.assertExit(self.init("--apply", h), 0)
        self.assertEqual(victim.read_text(), "keep\n")
        self.assertFalse((self.repo / ".factory" / "config.json").is_symlink())


if __name__ == "__main__":
    unittest.main()
