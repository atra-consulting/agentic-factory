package initcmd_test

import (
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/assess"
	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/exits"
	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/initcmd"
	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/repoblob"
	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/repotest"
	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/strictjson"
)

var answers = map[string]string{
	"bot": "41898282", "Gate 1": "users:1001,1002", "Claude Code version": "2.1.353", "model": "claude-opus-5-5",
	"intents": "users:1001", "specs": "users:1001,1003", "plans": "users:1002,1004",
}

func answer(prompt string) (string, error) {
	for key, value := range answers {
		if strings.Contains(prompt, key) {
			return value + "\n", nil
		}
	}
	return "\n", nil
}

func command(t *testing.T, r *repotest.Repo) (initcmd.Command, *strings.Builder) {
	var out strings.Builder
	return initcmd.Command{Repo: r.Dir, Environ: r.Env, Home: t.TempDir(), Version: "v", Out: &out}, &out
}

func code(err error) int {
	if e, ok := err.(*exits.Error); ok {
		return e.Code
	}
	if err != nil {
		return -1
	}
	return 0
}

func hashFrom(t *testing.T, out string) string {
	t.Helper()
	_, rest, found := strings.Cut(out, "factory init --apply ")
	if !found {
		t.Fatalf("no hash in %q", out)
	}
	return rest[:16]
}

func slice(t *testing.T) *strictjson.Object {
	t.Helper()
	cfg, err := strictjson.LoadFile("../../tests/fixtures/github-slice.json")
	if err != nil {
		t.Fatal(err)
	}
	return cfg.(*strictjson.Object)
}

func findings(t *testing.T, r *repotest.Repo, cfg any) []assess.Finding {
	t.Helper()
	blobs, err := repoblob.Open(r.Dir, r.Env)
	if err != nil {
		t.Fatal(err)
	}
	defer blobs.Close()
	found, err := assess.Assess(blobs, cfg)
	if err != nil {
		t.Fatal(err)
	}
	return found
}

func TestBlobsReadCommittedFilesOnly(t *testing.T) {
	r := repotest.New(t)
	r.Write(map[string]string{"untracked.txt": "x"})
	if err := os.Symlink("/etc/passwd", r.Path("link")); err != nil {
		t.Fatal(err)
	}
	r.Git("add", "link")
	r.Git("commit", "-q", "-m", "c")
	blobs, err := repoblob.Open(r.Dir, r.Env)
	if err != nil {
		t.Fatal(err)
	}
	defer blobs.Close()
	for _, e := range blobs.Files() {
		if e.Path == "link" || e.Path == "untracked.txt" {
			t.Errorf("%s is listed as a file", e.Path)
		}
	}
	if _, found, _ := blobs.Read("link", repoblob.MaxBlob); found {
		t.Error("a symlink was read")
	}
	if text, _, _ := blobs.ReadText("README.md"); text != "# App\n" {
		t.Errorf("README = %q", text)
	}
	if remote, _ := repoblob.RemoteRepo(r.Dir); remote != "example-org/app" { // no credentials kept
		t.Errorf("remote = %q", remote)
	}
}

func TestRepoConfigAndHooksDoNotLoad(t *testing.T) {
	r := repotest.New(t)
	pwned := filepath.Join(t.TempDir(), "pwned")
	r.Write(map[string]string{".git/hooks/post-checkout": "#!/bin/sh\ntouch " + pwned + "\n"})
	if err := os.Chmod(r.Path(".git/hooks/post-checkout"), 0o755); err != nil {
		t.Fatal(err)
	}
	r.Git("config", "core.fsmonitor", "touch "+pwned)
	blobs, err := repoblob.Open(r.Dir, r.Env)
	if err != nil {
		t.Fatal(err)
	}
	defer blobs.Close()
	if _, _, err := blobs.Read("README.md", repoblob.MaxBlob); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(pwned); err == nil {
		t.Error("repo code ran")
	}
}

func TestHeadFromPackedRefs(t *testing.T) {
	r := repotest.New(t)
	want, err := repoblob.HeadCommit(r.Dir)
	if err != nil {
		t.Fatal(err)
	}
	r.Git("pack-refs", "--all")
	if got, err := repoblob.HeadCommit(r.Dir); got != want {
		t.Errorf("got %s %v, want %s", got, err, want)
	}
}

func TestHealthyRepo(t *testing.T) {
	r := repotest.New(t)
	found := findings(t, r, slice(t))
	if b := assess.Blockers(found); len(b) > 0 {
		t.Errorf("blockers: %v", b)
	}
	for _, f := range found {
		if f.Level == "gap" && !strings.HasPrefix(f.Text, "The factory run loads no instruction file") {
			t.Errorf("gap: %v", f)
		}
	}
	if assess.Report(found) != assess.Report(findings(t, r, slice(t))) {
		t.Error("the report is not the same twice")
	}
}

func TestAssessmentRules(t *testing.T) {
	r := repotest.New(t)
	r.Write(map[string]string{"AGENTS.md": "rules\n", "CLAUDE.md": strings.Repeat("x\n", 210), ".specify/a": "x",
		"openspec/changes/1/a.md": "x", "conf/key.txt": "ghp_" + strings.Repeat("a", 36) + "\n",
		".claude/settings.json": `{"permissions": {"defaultMode": "bypassPermissions"}}`})
	if err := os.Remove(r.Path("uv.lock")); err != nil {
		t.Fatal(err)
	}
	r.Commit()
	cfg := slice(t)
	cfg.Set("test_command", nil)
	report := assess.Report(findings(t, r, cfg))
	for _, want := range []string{"blockers: 2  gaps: ", "No test command.", "Harness config that the 12.8 scan rejects",
		"Claude Code skips it", "210 lines", "Spec Kit artifacts found", "Build files but no lockfile.",
		"Artifacts of two or more frameworks", "`conf/key.txt`                 Matches a secret pattern."} {
		if !strings.Contains(report, want) {
			t.Errorf("the report has no %q:\n%s", want, report)
		}
	}
	if strings.Contains(report, "ghp_") {
		t.Error("the report shows the secret")
	}
}

func TestEscape(t *testing.T) {
	if got := assess.Escape("a\u202eb`c\xff"); got != `a\u202eb\u0060c\udcff` {
		t.Error(got)
	}
}

func TestAskThenApply(t *testing.T) {
	r := repotest.New(t)
	c, out := command(t, r)
	if err := c.Ask(answer); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "+++ b/.factory/config.json") {
		t.Error("no diff")
	}
	if _, err := os.Stat(r.Path(".factory")); err == nil {
		t.Fatal("ask wrote into the repo")
	}
	if err := c.Apply(hashFrom(t, out.String())); err != nil {
		t.Fatal(err)
	}
	cfg, err := strictjson.LoadFile(r.Path(".factory/config.json"))
	if err != nil {
		t.Fatal(err)
	}
	o := cfg.(*strictjson.Object)
	if o.Value("enabled") != false || !o.Has("init") || o.Value("test_command") != "make test" {
		t.Errorf("config: %s", strictjson.Dumps(o, strictjson.Style{}))
	}
	if got := strictjson.Dumps(o.Value("build_paths"), strictjson.Style{}); got != `["^src/", "^tests/"]` {
		t.Error(got)
	}
	dod, _ := os.ReadDir(r.Path(".factory/dod"))
	if len(dod) != 6 {
		t.Errorf("%d definition of done files", len(dod))
	}
}

func TestUnknownAnswerLeavesNullAndNoInitBlock(t *testing.T) {
	r := repotest.New(t)
	c, out := command(t, r)
	err := c.Ask(func(prompt string) (string, error) {
		if strings.Contains(prompt, "bot") {
			return "?\n", nil
		}
		return answer(prompt)
	})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "Not known yet (1): tracker.bot_account_id") {
		t.Error(out.String())
	}
	if err := c.Apply(hashFrom(t, out.String())); err != nil {
		t.Fatal(err)
	}
	cfg, _ := os.ReadFile(r.Path(".factory/config.json"))
	if !strings.Contains(string(cfg), `"bot_account_id": null`) || strings.Contains(string(cfg), `"init"`) {
		t.Errorf("%s", cfg)
	}
}

func TestApplyRefusesChanges(t *testing.T) {
	r := repotest.New(t)
	c, out := command(t, r)
	c.Out = out
	if err := c.Ask(answer); err != nil {
		t.Fatal(err)
	}
	h := hashFrom(t, out.String())
	refused := func(step, hash string) {
		t.Helper()
		if got := code(c.Apply(hash)); got != exits.Refused {
			t.Errorf("%s: code %d", step, got)
		}
	}
	refused("another hash", strings.Repeat("0", 16))
	r.Write(map[string]string{".factory/assessment.md": "edited meanwhile\n"})
	refused("edited target", h)
	if err := os.RemoveAll(r.Path(".factory")); err != nil {
		t.Fatal(err)
	}
	other := t.TempDir()
	if err := os.Symlink(other, r.Path(".factory")); err != nil {
		t.Fatal(err)
	}
	refused("symlinked folder", h)
	if left, _ := os.ReadDir(other); len(left) > 0 {
		t.Error("wrote through a link")
	}
	if err := os.Remove(r.Path(".factory")); err != nil {
		t.Fatal(err)
	}
	r.Write(map[string]string{"new.txt": "x"})
	r.Commit()
	refused("HEAD moved", h)
}

func TestApplyWritesThroughNoPlantedLink(t *testing.T) {
	r := repotest.New(t)
	c, out := command(t, r)
	if err := c.Ask(answer); err != nil {
		t.Fatal(err)
	}
	victim := filepath.Join(t.TempDir(), "victim.txt")
	if err := os.WriteFile(victim, []byte("keep\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(r.Path(".factory"), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{".config.json.factory-tmp", ".assessment.md.factory-tmp"} {
		if err := os.Symlink(victim, r.Path(".factory/"+name)); err != nil {
			t.Fatal(err)
		}
	}
	if err := c.Apply(hashFrom(t, out.String())); err != nil {
		t.Fatal(err)
	}
	if kept, _ := os.ReadFile(victim); string(kept) != "keep\n" {
		t.Errorf("victim: %q", kept)
	}
}

func TestNoTerminalAndInvalidConfig(t *testing.T) {
	r := repotest.New(t)
	c, _ := command(t, r)
	if got := code(c.Ask(nil)); got != exits.ConfigInvalid {
		t.Errorf("no terminal: %d", got)
	}
	r.Write(map[string]string{".factory/config.json": `{"version": 99}`})
	r.Commit()
	c.Out = io.Discard
	if got := code(c.Scan()); got != exits.ConfigInvalid {
		t.Errorf("invalid config: %d", got)
	}
}

func TestExistingConfigAsksOnlyNulls(t *testing.T) {
	r := repotest.New(t)
	cfg := slice(t)
	cfg.Set("enabled", false)
	cfg.Delete("init")
	cfg.Value("harness").(*strictjson.Object).Set("model", nil)
	r.Write(map[string]string{".factory/config.json": strictjson.Dumps(cfg, strictjson.Style{})})
	r.Commit()
	c, _ := command(t, r)
	var asked []string
	err := c.Ask(func(prompt string) (string, error) {
		asked = append(asked, prompt)
		return "claude-opus-5-5\n", nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(asked) != 1 || !strings.Contains(asked[0], "Which model?") {
		t.Errorf("asked: %q", asked)
	}
}

type closed struct{}

func (closed) Write([]byte) (int, error) { return 0, os.ErrClosed }

func TestLostOutputIsNoSuccess(t *testing.T) {
	r := repotest.New(t)
	c, _ := command(t, r)
	c.Out = closed{}
	if err := c.Ask(answer); err == nil {
		t.Error("ask: no error")
	}
	if err := c.Scan(); err == nil {
		t.Error("scan: no error")
	}
	if drafts, _ := filepath.Glob(c.Home + "/.factory/drafts/*.json"); len(drafts) > 0 {
		t.Error("a draft was kept for output nobody saw")
	}
}

// A lost output line must not leave the repo half written.
func TestApplyWritesEveryFileWhenOutputIsLost(t *testing.T) {
	r := repotest.New(t)
	c, out := command(t, r)
	if err := c.Ask(answer); err != nil {
		t.Fatal(err)
	}
	hash := regexp.MustCompile(`--apply ([0-9a-f]{16})`).FindStringSubmatch(out.String())[1]
	c.Out = closed{}
	if err := c.Apply(hash); err == nil {
		t.Error("no error")
	}
	for _, rel := range []string{".factory/config.json", ".factory/dod/test.md"} {
		if _, err := os.Stat(filepath.Join(r.Dir, rel)); err != nil {
			t.Error(err)
		}
	}
	if drafts, _ := filepath.Glob(c.Home + "/.factory/drafts/*.json"); len(drafts) > 0 {
		t.Error("the draft is still there")
	}
}
