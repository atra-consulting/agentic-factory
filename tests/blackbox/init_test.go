package blackbox

// `factory init` (scan, questions, draft, apply) and the init gate.

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"syscall"
	"testing"

	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/strictjson"
)

var initFiles = []string{".factory/assessment.md", ".factory/config.json", ".factory/dod/build.md",
	".factory/dod/intent.md", ".factory/dod/plan.md", ".factory/dod/pr.md", ".factory/dod/spec.md",
	".factory/dod/test.md"}

const noInstructions = "gap      instructions  -                              " +
	"The factory run loads no instruction file: bare mode skips CLAUDE.md (9.3)."

var secretToken = "ghp_" + strings.Repeat("a", 36)

// existingConfig passes the schema but has no `init` block.
func existingConfig(t testing.TB, changes ...any) *strictjson.Object {
	cfg := sliceConfig(t)
	cfg.Delete("init")
	cfg.Set("enabled", false)
	for i := 0; i < len(changes); i += 2 {
		cfg.Set(changes[i].(string), changes[i+1])
	}
	return cfg
}

// initBox is a box whose repo is a healthy project.
type initBox struct{ *box }

func newInitBox(t *testing.T) initBox {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is needed")
	}
	b := initBox{newBox(t)}
	makeRepo(t, b.repo, healthy(), origin)
	return b
}

type initRun struct {
	tty  []byte
	repo string // "": the box's repo
	env  map[string]string
}

func (b initBox) initWith(o initRun, args ...string) result {
	b.t.Helper()
	if o.repo == "" {
		o.repo = b.repo
	}
	return b.exec(runOpts{env: o.env, tty: o.tty}, append([]string{"--repo", o.repo, "init"}, args...)...)
}

func (b initBox) init(args ...string) result { b.t.Helper(); return b.initWith(initRun{}, args...) }

func (b initBox) typed(tty []byte, args ...string) result {
	b.t.Helper()
	return b.initWith(initRun{tty: tty}, args...)
}

// hashFrom is the hash that `init` printed.
func hashFrom(t testing.TB, out string) string {
	t.Helper()
	i := strings.LastIndex(out, "factory init --apply ")
	if i < 0 {
		t.Fatalf("no hash in:\n%s", out)
	}
	return strings.Fields(out[i+len("factory init --apply "):])[0]
}

// draft asks all questions and returns the hash of the draft.
func (b initBox) draft(repo string) string {
	b.t.Helper()
	r := b.exit(b.initWith(initRun{tty: answers(nil), repo: repo}), 0)
	return hashFrom(b.t, r.out)
}

func (b initBox) drafts() []string {
	b.t.Helper()
	out, err := filepath.Glob(filepath.Join(b.home, ".factory", "drafts", "*"))
	must(b.t, err)
	return out
}

func draftName(repo string) string { return "init-" + sha256Hex(repo)[:16] + ".json" }

func (b initBox) config() *strictjson.Object {
	b.t.Helper()
	return parseJSON(b.t, readFile(b.t, filepath.Join(b.repo, ".factory", "config.json"))).(*strictjson.Object)
}

func (b initBox) refused(r result, code int, message string) {
	b.t.Helper()
	b.exit(r, code)
	same(b.t, r.err, "factory: "+message+"\n")
}

func permOf(t testing.TB, path string) os.FileMode {
	t.Helper()
	info, err := os.Stat(path)
	must(t, err)
	return info.Mode().Perm()
}

func matches(t testing.TB, text, pattern string) {
	t.Helper()
	if !regexp.MustCompile(pattern).MatchString(text) {
		t.Errorf("%q does not match:\n%s", pattern, text)
	}
}

// --- the init gate -------------------------------------------------------------

func TestInitGateCloudCommandBeforeInit(t *testing.T) {
	b := newBox(t)
	b.projectFiles(false)
	b.writeConfig(toJSON(t, sliceConfig(t)))
	fake := b.github()
	r := b.exit(b.factory("--repo", b.repo, "guard"), 7)
	same(t, len(strings.Split(strings.TrimSpace(r.err), "\n")), 1) // 11.4: one log line
	contains(t, r.err, "assessment.md")
	equal(t, fake.routes(), []any(nil)) // nothing posted or moved
}

func TestInitGateApplyWithABadHashIsRefused(t *testing.T) {
	b := newBox(t)
	b.project(sliceConfig(t))
	b.exit(b.factory("--repo", b.repo, "init", "--apply", "nothex"), 2)
}

// --- ADR-0058: a small object store can list very much ------------------------

func (b initBox) bomb(leaf []treeEntry, width, levels int, name string) {
	b.t.Helper()
	tree := makeTree(b.t, b.repo, leaf)
	for range levels {
		var entries []treeEntry
		for i := range width {
			entries = append(entries, treeEntry{"040000", tree, name + itoa(i)})
		}
		tree = makeTree(b.t, b.repo, entries)
	}
	setHead(b.t, b.repo, tree)
}

func (b initBox) blob() string {
	b.t.Helper()
	return strings.TrimSpace(repoGit(b.t, b.repo, "x\n", "hash-object", "-w", "--stdin"))
}

func (b initBox) assertLimit(message string) {
	b.t.Helper()
	for _, args := range [][]string{{"init", "--scan"}, {"doctor"}} {
		r := b.exit(b.factory(append([]string{"--repo", b.repo}, args...)...), 1)
		same(b.t, r.out, "")
		same(b.t, r.err, "factory: repo: "+message+"\n")
	}
}

func files10(blob, name string) []treeEntry {
	var out []treeEntry
	for i := range 10 {
		out = append(out, treeEntry{"100644", blob, name + itoa(i)})
	}
	return out
}

func TestInitLimitsTooManyFiles(t *testing.T) {
	b := newInitBox(t)
	b.bomb(files10(b.blob(), "f"), 10, 5, "d")
	b.assertLimit("the commit lists more than 200000 records")
}

func TestInitLimitsTooManyEmptyFolders(t *testing.T) {
	b := newInitBox(t)
	b.bomb(nil, 100, 3, "d")
	b.assertLimit("the commit lists more than 200000 records")
}

func TestInitLimitsTooManyBytes(t *testing.T) {
	b := newInitBox(t)
	long := strings.Repeat("n", 250)
	b.bomb(files10(b.blob(), long), 10, 4, long)
	b.assertLimit("the commit lists more than 32000000 bytes")
}

func TestInitLimitsAPathListedTwice(t *testing.T) {
	b := newInitBox(t)
	entry := treeEntry{"100644", b.blob(), "Makefile"}
	setHead(t, b.repo, makeTree(t, b.repo, []treeEntry{entry, entry}))
	b.assertLimit("a path is listed twice")
}

// --- the scan ------------------------------------------------------------------

func TestInitScanHealthyRepo(t *testing.T) {
	b := newInitBox(t)
	r := b.exit(b.init("--scan"), 0)
	same(t, r.err, "")
	same(t, r.out, strings.Join([]string{
		"# Project Assessment", "",
		"blockers: 0  gaps: 1  not assessed: whether tests pass offline (run `factory run-tests --trial`)", "",
		"```", noInstructions,
		"info     docs          -                              " +
			"1 documentation files (README, docs, architecture and decision records).",
		"info     size          -                              9 files, 10 lines in non-vendored text files.",
		"info     size          -                              Most common extensions: .py 2, .toml 2, " +
			".lock 1, .md 1, .yml 1.", "```", ""}, "\n"))
	noFile(t, filepath.Join(b.repo, ".factory"))
}

func TestInitScanRules(t *testing.T) {
	b := newInitBox(t)
	must(t, os.Remove(filepath.Join(b.repo, "uv.lock")))
	commitAll(t, b.repo, file{"AGENTS.md", "rules\n"}, file{"CLAUDE.md", strings.Repeat("x\n", 210)},
		file{".specify/a", "x"}, file{"openspec/changes/1/a.md", "x"},
		file{"openspec/changes/archive/2/a.md", "x"}, file{"_bmad-output/x", "x"},
		file{"vendor/key.txt", secretToken}, file{"conf/key.txt", secretToken + "\n"},
		file{".claude/settings.json", `{"permissions": {"defaultMode": "bypass\u0050ermissions"}}`})
	r := b.exit(b.init("--scan"), 0)
	for _, row := range []string{
		"blockers: 1  gaps: 8",
		"blocker  fit           `.claude/settings.json`        Harness config that the 12.8 scan rejects",
		"gap      fit           `conf/key.txt`                 Matches a secret pattern. Value not shown.",
		"gap      instructions  `AGENTS.md`                    Claude Code skips it",
		"gap      instructions  `CLAUDE.md`                    210 lines; the vendor target is under 200.",
		"gap      build         -                              Build files but no lockfile.",
		"gap      sdd           `.specify/`                    Spec Kit artifacts found",
		"gap      sdd           `_bmad/`                       BMad artifacts found",
		"gap      sdd           -                              Artifacts of two or more frameworks",
		"info     sdd           `openspec/`                    OpenSpec found; 1 open changes."} {
		contains(t, r.out, row)
	}
	lacks(t, r.out, "vendor/key.txt")
	lacks(t, r.out, "ghp_")
}

func symlink(t testing.TB, target, path string) {
	t.Helper()
	must(t, os.Symlink(target, path))
}

func TestInitScanSymlinksAndSubmodulesInBuildPaths(t *testing.T) {
	b := newInitBox(t)
	symlink(t, "/etc/passwd", filepath.Join(b.repo, "src", "link"))
	commitAll(t, b.repo)
	sha := strings.TrimSpace(repoGit(t, b.repo, "", "rev-parse", "HEAD"))
	addEntry(t, b.repo, "src/sub", sha, "160000")
	r := b.exit(b.init("--scan"), 0)
	contains(t, r.out, "`src/link`                     A symlink in build paths (12.8).")
	contains(t, r.out, "`src/sub`                      A submodule in build paths (12.8).")
}

func TestInitScanHarnessSettingsThatAreALinkOrTooLarge(t *testing.T) {
	b := newInitBox(t)
	must(t, os.Mkdir(filepath.Join(b.repo, ".claude"), 0o755))
	symlink(t, "/etc/hosts", filepath.Join(b.repo, ".claude", "settings.json"))
	commitAll(t, b.repo, file{"a/.claude/settings.local.json", strings.Repeat(" ", 1_000_001) + "{}"})
	contains(t, b.exit(b.init("--scan"), 0).out, "blockers: 2")
}

func TestInitScanALinkedClaudeFolderBlocks(t *testing.T) {
	b := newInitBox(t)
	symlink(t, "cfg", filepath.Join(b.repo, ".claude"))
	commitAll(t, b.repo, file{"cfg/settings.json", `{"permissions": {"defaultMode": "bypassPermissions"}}`})
	addEntry(t, b.repo, "a/.Claude", "../cfg", "120000")
	addEntry(t, b.repo, "b/.claude", strings.Repeat("1", 40), "160000")
	r := b.exit(b.init("--scan"), 0)
	contains(t, r.out, "blockers: 3")
	for _, path := range []string{".claude", "a/.Claude", "b/.claude"} {
		contains(t, r.out, "`"+path+"`")
	}
	contains(t, r.out, "A link or submodule named .claude hides harness config (12.8).")
}

func TestInitScanHostilePathsAreEscaped(t *testing.T) {
	b := newInitBox(t)
	for _, path := range []string{"c/k\xffy", "c/a\u202eb", "c/n\nl", "c/e\x1bs", "c/t`ick\\"} {
		addEntry(t, b.repo, path, secretToken, "100644")
	}
	r := b.exit(b.init("--scan"), 0)
	for _, shown := range []string{"`c/k\\udcffy`", "`c/a\\u202eb`", "`c/n\\u000al`", "`c/e\\u001bs`",
		"`c/t\\u0060ick\\u005c`"} {
		contains(t, r.out, shown)
	}
	lacks(t, r.out+r.err, "ghp_")
}

// other is a second repo with these files and no origin.
func (b initBox) other(name string, files ...file) string {
	b.t.Helper()
	path := filepath.Join(b.tmp, name)
	makeRepo(b.t, path, files, "")
	return path
}

func (b initBox) scan(repo string) result {
	b.t.Helper()
	return b.initWith(initRun{repo: repo}, "--scan")
}

func TestInitScanAnExtensionThatIsNotUTF8(t *testing.T) {
	b := newInitBox(t)
	other := b.other("binary")
	addEntry(t, other, "c/x.\xff", "x\n", "100644")
	contains(t, b.exit(b.scan(other), 0).out, "Most common extensions: .\\udcff 1.")
}

func TestInitScanAnExtensionCannotCloseTheFence(t *testing.T) {
	b := newInitBox(t)
	other := b.other("forged")
	addEntry(t, other, "a.x\n```\n# forged\u2028", "x\n", "100644")
	r := b.exit(b.scan(other), 0)
	contains(t, r.out, ".x\\u000a\\u0060\\u0060\\u0060\\u000a# forged\\u2028 1.")
	lacks(t, r.out, "\n# forged")
}

func TestInitScanGreekFinalSigma(t *testing.T) {
	b := newInitBox(t)
	other := b.other("greek", file{"a.\u039f\u0394\u039f\u03a3", "x"})
	contains(t, b.scan(other).out, "Most common extensions: .\u03bf\u03b4\u03bf\u03c2 1.")
}

func TestInitScanGitReadsNothingHostile(t *testing.T) {
	b := newInitBox(t)
	pwned := filepath.Join(b.tmp, "pwned")
	touch := "#!/bin/sh\ntouch " + pwned + "\n"
	for _, planted := range []string{filepath.Join(b.repo, ".git", "hooks", "post-checkout"),
		filepath.Join(b.tmp, "git"), filepath.Join(b.repo, "git")} {
		must(t, os.MkdirAll(filepath.Dir(planted), 0o755))
		must(t, os.WriteFile(planted, []byte(touch), 0o755))
	}
	repoGit(t, b.repo, "", "config", "core.fsmonitor", "touch "+pwned)
	config := filepath.Join(b.tmp, "gitconfig")
	writeFile(t, config, "[core]\n\tfsmonitor = touch "+pwned+"\n")
	clean := b.init("--scan")
	hostile := b.exit(b.initWith(initRun{env: map[string]string{"PATH": ".::" + os.Getenv("PATH"),
		"GIT_DIR": "/nonexistent", "GIT_CONFIG_GLOBAL": config, "GIT_CONFIG_COUNT": "1",
		"GIT_CONFIG_KEY_0": "core.fsmonitor", "GIT_CONFIG_VALUE_0": "touch " + pwned,
		"GIT_ALTERNATE_OBJECT_DIRECTORIES": "/nonexistent", "GIT_OBJECT_DIRECTORY": "/nonexistent"}}, "--scan"), 0)
	same(t, hostile.out, clean.out)
	noFile(t, pwned)
}

// --- the questions --------------------------------------------------------------

func TestInitAskWritesOnlyTheDraft(t *testing.T) {
	b := newInitBox(t)
	before := snapshot(t, b.repo)
	r := b.exit(b.typed(answers(nil)), 0)
	same(t, r.err, "")
	start := "Which GitHub repo holds the tickets (owner/repo)? [example-org/app; ? = not known yet] " +
		"What do ticket keys look like (a regex)? [^[0-9]+$; ? = not known yet] " +
		"Which account ID is the bot (a number)? [none; ? = not known yet] "
	if !strings.HasPrefix(r.out, start) {
		t.Error(r.out[:min(300, len(r.out))])
	}
	contains(t, r.out,
		"Which paths may a build change (regexes, comma-separated)? [^src/,^tests/; ? = not known yet] ")
	for _, path := range initFiles {
		contains(t, r.out, "--- a/"+path+"\n+++ b/"+path+"\n@@ -0,0 ")
	}
	matches(t, r.out, `\nReview the diff, then run: factory init --apply [0-9a-f]{16}\n\z`)
	equal(t, snapshot(t, b.repo), before)
	drafts := b.drafts()
	equal(t, drafts, []string{filepath.Join(b.home, ".factory", "drafts", draftName(b.repo))})
	same(t, permOf(t, drafts[0]), 0o600)
	draft := readFile(t, drafts[0])
	same(t, strings.ContainsFunc(draft, func(r rune) bool { return r > 127 }), false)
	if !strings.HasPrefix(draft, `{"version": 1, "head": "`) {
		t.Error(draft[:min(80, len(draft))])
	}
	contains(t, draft, `"hash": "`+hashFrom(t, r.out)+`", "config": {"version": 1, "enabled": false`)
}

func TestInitAskTheDiffEscapesTheOldFile(t *testing.T) {
	b := newInitBox(t)
	writeFile(t, filepath.Join(b.repo, ".factory", "assessment.md"), "a\x1b[2J\r\nb\rc\td\xff\xe2\x80\xa8e\nlast")
	r := b.exit(b.typed(answers(nil)), 0)
	contains(t, r.out, "\n-a\\u001b[2J\n-b\\u000dc\td\ufffd\\u2028e\n-last\n\\ No newline at end of file\n")
}

func TestInitAskApplyWritesTheFiles(t *testing.T) {
	b := newInitBox(t)
	r := b.exit(b.init("--apply", b.draft("")), 0)
	wrote := ""
	for _, path := range initFiles {
		wrote += "wrote " + path + "\n"
	}
	same(t, r.out, wrote+"Open a PR with these files. Set `enabled: true` by hand once no blocker is left.\n")
	same(t, len(b.drafts()), 0)
	raw := readFile(t, filepath.Join(b.repo, ".factory", "config.json"))
	cfg := b.config()
	same(t, raw, strictjson.Dumps(cfg, strictjson.Style{Indent: true})+"\n")
	equal(t, cfg.Keys, []string{"version", "enabled", "key_pattern", "tracker", "identities", "git_host",
		"harness", "frameworks", "gates", "test_command", "build_paths", "init"})
	equal(t, dig(cfg, "gates").(*strictjson.Object).Keys,
		[]string{"spec_approvers", "plan_approvers", "intent_approvers"})
	equal(t, cfg.Value("enabled"), false)
	equal(t, dig(cfg, "tracker", "repo"), "example-org/app")
	equal(t, cfg.Value("test_command"), "make test")
	equal(t, cfg.Value("build_paths"), []string{"^src/", "^tests/"})
	lacks(t, raw, "secret")
	for _, path := range initFiles {
		same(t, permOf(t, filepath.Join(b.repo, path)), 0o644)
	}
	equal(t, listDir(t, filepath.Join(b.repo, ".factory")), []string{"assessment.md", "config.json", "dod"})
	b.exit(b.factory("--repo", b.repo, "config", "validate"), 0)
}

func TestInitAskModesUnderAnotherUmask(t *testing.T) {
	b := newInitBox(t)
	old := syscall.Umask(0o027)
	defer syscall.Umask(old)
	b.exit(b.init("--apply", b.draft("")), 0)
	same(t, permOf(t, filepath.Join(b.repo, ".factory")), 0o750)
	same(t, permOf(t, filepath.Join(b.repo, ".factory", "config.json")), 0o644)
	same(t, permOf(t, filepath.Join(b.home, ".factory")), 0o750)
	same(t, permOf(t, filepath.Join(b.home, ".factory", "drafts")), 0o700)
}

func TestInitAskUnknownAnswersLeaveNullsAndNoInitBlock(t *testing.T) {
	b := newInitBox(t)
	r := b.exit(b.typed(answers(map[int]string{2: "?", 5: "?", 10: "?"})), 0)
	if !strings.HasSuffix(r.out, "Not known yet (1): tracker.bot_account_id. Rerun init later.\n") {
		t.Error(r.out)
	}
	b.exit(b.init("--apply", hashFrom(t, r.out)), 0)
	cfg := b.config()
	equal(t, dig(cfg, "tracker", "bot_account_id"), nil)
	same(t, cfg.Has("init"), false)
	same(t, dig(cfg, "git_host").(*strictjson.Object).Has("default_branch"), false)
	same(t, dig(cfg, "gates").(*strictjson.Object).Has("intent_approvers"), false)
}

func TestInitAskBadAnswersAreAskedAgain(t *testing.T) {
	b := newInitBox(t)
	lines := strings.Split(string(answers(nil)), "\n")
	lines = slices.Replace(lines, 2, 3, "x", "12 3", "  41898282\u00a0")
	r := b.exit(b.typed([]byte(strings.Join(lines, "\n"))), 0)
	same(t, strings.Count(r.out, "Which account ID is the bot"), 3)
}

func TestInitAskFiveBadAnswers(t *testing.T) {
	b := newInitBox(t)
	b.refused(b.typed([]byte("\n\n"+strings.Repeat("x\n", 5))), 4, "no valid answer for tracker.bot_account_id")
	same(t, len(b.drafts()), 0)
}

func TestInitAskBadListAndKeyPattern(t *testing.T) {
	b := newInitBox(t)
	b.refused(b.typed([]byte("\n(\n"+strings.Repeat("(\n", 4))), 4, "no valid answer for key_pattern")
}

// Go refuses a key pattern that Python's `re` and RE2 read differently.
func TestInitAskARegexOutsideTheSubsetIsAskedAgain(t *testing.T) {
	for _, pattern := range []string{"^src/(?=x)", `\d+`} {
		b := newInitBox(t)
		r := b.typed([]byte("\n" + pattern + "\n" + strings.Repeat("\n", 40)))
		if n := strings.Count(r.out, "What do ticket keys look like"); n < 2 {
			t.Error(pattern, "was asked", n, "time(s):", r.out)
		}
	}
}

func TestInitAskHomeMustBeAbsolute(t *testing.T) {
	b := newInitBox(t)
	for _, home := range []string{"", "rel"} {
		r := b.initWith(initRun{tty: answers(nil), env: map[string]string{"HOME": home}})
		b.exit(r, 2)
		contains(t, r.err, "HOME must be an absolute path")
	}
}

// The draft is written through a temp file with a random name, so a link
// planted next to the draft gets nothing.
func TestInitAskWritesThroughNoLinkPlantedByTheDraft(t *testing.T) {
	b := newInitBox(t)
	victim := filepath.Join(b.tmp, "victim")
	writeFile(t, victim, "keep")
	b.draft(b.repo)
	drafts := b.drafts()
	same(t, len(drafts), 1)
	must(t, os.Symlink(victim, strings.TrimSuffix(drafts[0], ".json")+".tmp"))
	b.draft(b.repo)
	same(t, readFile(t, victim), "keep")
}

func TestInitAskEndOfInputTakesTheDefault(t *testing.T) {
	b := newInitBox(t)
	r := b.exit(b.typed(append([]byte("\x04"), answers(nil)[1:]...)), 0)
	same(t, strings.Count(r.out, "Which GitHub repo holds the tickets"), 1)
}

func TestInitAskNoTerminal(t *testing.T) {
	b := newInitBox(t)
	b.refused(b.init(), 4, "init asks questions and needs a terminal; try --scan")
}

func nullModel(t testing.TB) *strictjson.Object {
	return set(existingConfig(t), nil, "harness", "model")
}

func TestInitAskExistingConfigAsksOnlyNulls(t *testing.T) {
	b := newInitBox(t)
	commitAll(t, b.repo, file{".factory/config.json", toJSON(t, nullModel(t))})
	r := b.exit(b.typed([]byte("claude-opus-5-5\n")), 0)
	same(t, strings.Count(r.out, "; ? = not known yet]"), 1)
	if !strings.HasPrefix(r.out, "Which model? [none; ? = not known yet] ") {
		t.Error(r.out)
	}
	contains(t, r.out, "--- a/.factory/config.json\n+++ b/.factory/config.json\n@@ -1 +1,")
	b.exit(b.init("--apply", hashFrom(t, r.out)), 0)
	same(t, b.config().Has("init"), true)
}

func TestInitAskABlockerTurnsTheFactoryOff(t *testing.T) {
	b := newInitBox(t)
	commitAll(t, b.repo, file{".factory/config.json", toJSON(t, sliceConfig(t))},
		file{".claude/settings.json", `{"a": "--dangerously-skip-permissions"}`})
	r := b.exit(b.typed([]byte{}), 0)
	b.exit(b.init("--apply", hashFrom(t, r.out)), 0)
	equal(t, b.config().Value("enabled"), false)
}

func TestInitAskCRLFConfigIsRewritten(t *testing.T) {
	b := newInitBox(t)
	text := strictjson.Dumps(nullModel(t), strictjson.Style{ASCII: true, Indent: true})
	commitAll(t, b.repo, file{".factory/config.json", strings.ReplaceAll(text, "\n", "\r\n")})
	lacks(t, b.exit(b.typed([]byte("claude-opus-5-5\n")), 0).out, "\r")
}

// assertNoConfigRead: ADR-0053, exit 4, no question, no write.
func (b initBox) assertNoConfigRead(message string) {
	b.t.Helper()
	before := snapshot(b.t, b.repo)
	for _, r := range []result{b.init("--scan"), b.typed(answers(nil))} {
		b.refused(r, 4, message)
		same(b.t, r.out, "")
	}
	equal(b.t, snapshot(b.t, b.repo), before)
	same(b.t, len(b.drafts()), 0)
}

func TestInitAskASymlinkedCommittedConfigIsRefused(t *testing.T) {
	b := newInitBox(t)
	commitAll(t, b.repo, file{"real.json", toJSON(t, existingConfig(t))})
	must(t, os.Mkdir(filepath.Join(b.repo, ".factory"), 0o755))
	symlink(t, "../real.json", filepath.Join(b.repo, ".factory", "config.json"))
	commitAll(t, b.repo)
	b.assertNoConfigRead("the committed config is a link or not a file")
}

func TestInitAskRefusedCommittedConfigs(t *testing.T) {
	config := toJSON(t, existingConfig(t))
	for _, x := range []struct {
		name    string
		file    file
		message string
	}{
		{"too large", file{".factory/config.json", config + strings.Repeat(" ", 1_000_000)},
			"the committed config is over 1000000 bytes"},
		{"not UTF-8", file{".factory/config.json", config + "\xff"}, "the committed config is not UTF-8"},
		{"a factory folder that is a file", file{".factory", "x\n"}, ".factory is not a folder"},
		{"a folder", file{".factory/config.json/x", "x\n"}, "the committed config is a link or not a file"},
	} {
		t.Run(x.name, func(t *testing.T) {
			b := newInitBox(t)
			commitAll(t, b.repo, x.file)
			b.assertNoConfigRead(x.message)
		})
	}
}

func TestInitAskAConfigNameThatMacOSReadsAsTheConfig(t *testing.T) {
	b := newInitBox(t)
	names := []string{".Factory/config.json", ".factory/Config.json", ".factory/con\ufb01g.json",
		".factory/config.j\u017fon", ".fac\u200ctory/config.json", ".FACTORY/notes.md/x"}
	for i, name := range names {
		other := filepath.Join(b.tmp, "name"+itoa(i))
		makeRepo(t, other, healthy(), origin)
		addEntry(t, other, name, toJSON(t, existingConfig(t)), "100644")
		b.refused(b.scan(other), 4, "a committed path differs from .factory/config.json "+
			"only in how its name is written")
	}
}

func TestInitAskANullConfigFailsTheSchema(t *testing.T) {
	b := newInitBox(t)
	commitAll(t, b.repo, file{".factory/config.json", "null"})
	b.refused(b.init("--scan"), 4, "the committed config fails the schema (1 problem(s))")
}

func TestInitAskAConfigThatTheStrictReaderRefuses(t *testing.T) {
	text := toJSON(t, existingConfig(t))
	lone := strings.Replace(toJSON(t, existingConfig(t, "test_command", "make LONE")), "LONE", `\ud800`, 1)
	for i, raw := range []string{`{"version": 99, ` + text[1:], `{"x": NaN, ` + text[1:], lone,
		`{"protected_paths": [], "protected_paths": [], ` + text[1:]} {
		t.Run(itoa(i), func(t *testing.T) {
			b := newInitBox(t)
			commitAll(t, b.repo, file{".factory/config.json", raw})
			b.assertNoConfigRead("the committed config is not JSON")
		})
	}
}

func TestInitAskAnAnswerThatIsNotUTF8Crashes(t *testing.T) {
	b := newInitBox(t)
	b.exit(b.typed(answers(map[int]string{8: "make caf\xe9"})), 1)
	same(t, len(b.drafts()), 0)
}

func TestInitAskTheDraftNameFollowsLinks(t *testing.T) {
	b := newInitBox(t)
	link, inner := filepath.Join(b.tmp, "link"), filepath.Join(b.tmp, "inner")
	symlink(t, b.repo, link)
	symlink(t, filepath.Join(b.repo, "src"), inner)
	hash := ""
	for _, spelled := range []string{link, inner + "/.."} {
		hash = b.draft(spelled)
		equal(t, b.drafts(), []string{filepath.Join(b.home, ".factory", "drafts", draftName(b.repo))})
	}
	b.exit(b.initWith(initRun{repo: link}, "--apply", hash), 0)
	if info, err := os.Stat(filepath.Join(b.repo, ".factory", "config.json")); err != nil ||
		!info.Mode().IsRegular() {
		t.Error("no config file")
	}
}

// --- the order of errors ---------------------------------------------------------

func (b initBox) plain() string {
	b.t.Helper()
	path := filepath.Join(b.tmp, "plain")
	must(b.t, os.Mkdir(path, 0o755))
	return path
}

func TestInitErrorsArgumentsBeforeTheRepo(t *testing.T) {
	b := newInitBox(t)
	plain := initRun{repo: b.plain()}
	b.refused(b.initWith(plain, "--review-docs"), 4, "--review-docs is not built yet (13.6)")
	b.refused(b.initWith(plain, "--scan", "--apply", strings.Repeat("0", 16)), 1,
		"--scan and --apply do not go together")
	for _, args := range [][]string{{"--apply", "nothex"}, {"--scan", "--apply", ""},
		{"--apply", strings.Repeat("0", 17)}, {"--apply=A" + strings.Repeat("0", 15)}} {
		b.refused(b.initWith(plain, args...), 2, "--apply takes the 16-digit hash that init printed")
	}
	b.exit(b.initWith(plain, "--apply"), 1)
}

func TestInitErrorsTheRepoBeforeTheTerminal(t *testing.T) {
	b := newInitBox(t)
	plain := b.plain()
	b.refused(b.initWith(initRun{repo: plain}), 1,
		"repo: .git must be a folder (worktrees and .git files are not read)")
	repoGit(t, plain, "", "init", "-q", "-b", "main")
	b.refused(b.initWith(initRun{repo: plain}), 1, "repo: refs/heads/main has no commit yet")
}

func TestInitErrorsTheCommittedConfigBeforeTheTerminal(t *testing.T) {
	b := newInitBox(t)
	commitAll(t, b.repo, file{".factory/config.json", "{"})
	b.refused(b.init(), 4, "the committed config is not JSON")
	commitAll(t, b.repo, file{".factory/config.json", `{"version": 99}`})
	r := b.exit(b.init("--scan"), 4)
	matches(t, r.err, `^factory: the committed config fails the schema \(\d+ problem\(s\)\)\n$`)
}

func TestInitErrorsPackedRefsAndADetachedHead(t *testing.T) {
	b := newInitBox(t)
	repoGit(t, b.repo, "", "pack-refs", "--all")
	b.exit(b.init("--scan"), 0)
	repoGit(t, b.repo, "", "checkout", "-q", "--detach")
	b.exit(b.init("--scan"), 0)
}

// --- refusals of --apply --------------------------------------------------------

func (b initBox) nothingWritten() {
	b.t.Helper()
	noFile(b.t, filepath.Join(b.repo, ".factory", "config.json"))
}

func TestInitApplyNoDraft(t *testing.T) {
	b := newInitBox(t)
	b.refused(b.init("--apply", strings.Repeat("0", 16)), 2, "no init draft; run factory init first")
}

func TestInitApplyAnotherHashOrHead(t *testing.T) {
	b := newInitBox(t)
	hash := b.draft("")
	const differs = "the hash or HEAD differs from the draft; run factory init again"
	b.refused(b.init("--apply", strings.Repeat("0", 16)), 2, differs)
	commitAll(t, b.repo, file{"new.txt", "x"})
	b.refused(b.init("--apply", hash), 2, differs)
	b.nothingWritten()
}

func TestInitApplyAnEditedTarget(t *testing.T) {
	b := newInitBox(t)
	hash := b.draft("")
	writeFiles(t, b.repo, file{".factory/assessment.md", "edited meanwhile\n"})
	b.refused(b.init("--apply", hash), 2,
		"a target file or the scan changed since the draft; run factory init again")
	b.nothingWritten()
}

func TestInitApplyAnEditedDraft(t *testing.T) {
	b := newInitBox(t)
	hash := b.draft("")
	path := b.drafts()[0]
	draft := parseJSON(t, readFile(t, path)).(*strictjson.Object)
	for _, x := range []struct {
		key   string
		value any
		code  int
	}{{"config", existingConfig(t), 2}, {"head", strings.Repeat("0", 40), 2}, {"config", nil, 1},
		{"config", arr(), 1}, {"config", "x", 1}} {
		changed := strictjson.Copy(draft).(*strictjson.Object)
		changed.Set(x.key, x.value)
		writeFile(t, path, toJSON(t, changed))
		b.exit(b.init("--apply", hash), x.code)
		b.nothingWritten()
	}
	for _, text := range []string{toJSON(t, obj("hash", hash, "head", draft.Value("head"))), "{", "[]"} {
		writeFile(t, path, text)
		b.exit(b.init("--apply", hash), 1)
		b.nothingWritten()
	}
}

func TestInitApplyALinkedFolder(t *testing.T) {
	b := newInitBox(t)
	hash := b.draft("")
	symlink(t, b.tmp, filepath.Join(b.repo, ".factory"))
	b.refused(b.init("--apply", hash), 2, ".factory is a link or not a folder")
	noFile(t, filepath.Join(b.tmp, "config.json"))
}

func TestInitApplyATargetThatIsALinkOrAFolder(t *testing.T) {
	b := newInitBox(t)
	hash := b.draft("")
	config := filepath.Join(b.repo, ".factory", "config.json")
	must(t, os.Mkdir(filepath.Dir(config), 0o755))
	symlink(t, filepath.Join(b.tmp, "victim"), config)
	b.refused(b.init("--apply", hash), 2, "config.json is a symlink; init writes no file through a link")
	must(t, os.Remove(config))
	must(t, os.Mkdir(config, 0o755))
	b.refused(b.init("--apply", hash), 2, b.repo+"/.factory/config.json is not a regular file")
}

func TestInitApplyADanglingLinkInTheDefinitionOfDone(t *testing.T) {
	b := newInitBox(t)
	must(t, os.MkdirAll(filepath.Join(b.repo, ".factory", "dod"), 0o755))
	symlink(t, filepath.Join(b.tmp, "nowhere"), filepath.Join(b.repo, ".factory", "dod", "spec.md"))
	b.refused(b.typed(answers(nil)), 2, "spec.md is a symlink; init writes no file through a link")
}

func TestInitApplyNoPlantedTempLinkIsFollowed(t *testing.T) {
	b := newInitBox(t)
	hash := b.draft("")
	must(t, os.Mkdir(filepath.Join(b.repo, ".factory"), 0o755))
	victim := filepath.Join(b.tmp, "victim.txt")
	writeFile(t, victim, "keep\n")
	for _, name := range []string{".config.json.factory-tmp", ".assessment.md.factory-tmp"} {
		symlink(t, victim, filepath.Join(b.repo, ".factory", name))
	}
	b.exit(b.init("--apply", hash), 0)
	same(t, readFile(t, victim), "keep\n")
	info, err := os.Lstat(filepath.Join(b.repo, ".factory", "config.json"))
	must(t, err)
	same(t, info.Mode().IsRegular(), true)
}
