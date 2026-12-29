package gitrepo

import (
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// As tests/test_gitrepo.py: a local bare remote over file://, no network.
func git(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-c", "commit.gpgsign=false"}, args...)...)
	cmd.Dir = dir
	cmd.Env = []string{"PATH=" + os.Getenv("PATH"), "HOME=" + dir, "GIT_CONFIG_NOSYSTEM=1",
		"GIT_CONFIG_GLOBAL=" + os.DevNull, "GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@example.invalid",
		"GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@example.invalid"}
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

func TestMirror(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not installed")
	}
	tmp := t.TempDir()
	source, remote := filepath.Join(tmp, "source"), filepath.Join(tmp, "remote.git")
	if err := os.Mkdir(source, 0o777); err != nil {
		t.Fatal(err)
	}
	write := func(name, content string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(source, name), []byte(content), 0o666); err != nil {
			t.Fatal(err)
		}
	}
	git(t, source, "init", "-q", "-b", "main")
	write("app.py", "print(1)\n")
	git(t, source, "add", "-A")
	git(t, source, "commit", "-q", "-m", "base")
	base := git(t, source, "rev-parse", "HEAD")
	write("new.txt", "new\n")
	write("app.py", "print(2)\n")
	if err := os.Symlink("app.py", filepath.Join(source, "link")); err != nil {
		t.Fatal(err)
	}
	git(t, source, "add", "-A")
	git(t, source, "commit", "-q", "-m", "next")
	next := git(t, source, "rev-parse", "HEAD")
	git(t, tmp, "init", "-q", "--bare", remote)
	git(t, source, "push", "-q", remote, "main")

	url := "file://" + remote
	if _, err := Open(filepath.Join(tmp, "m.git"), url, Options{PathEnv: os.Getenv("PATH")}); err == nil {
		t.Fatal("a file remote needs AllowFile")
	}
	r, err := Open(filepath.Join(tmp, "m.git"), url, Options{AllowFile: true, PathEnv: os.Getenv("PATH")})
	if err != nil {
		t.Fatal(err)
	}
	if err := r.Fetch("+refs/heads/main:refs/factory/default"); err != nil {
		t.Fatal(err)
	}
	if got, err := r.Resolve("refs/factory/default"); err != nil || got != next {
		t.Fatal("resolve", got, err)
	}
	if got, err := r.Resolve("refs/heads/none"); err != nil || got != "" {
		t.Fatal("resolve missing", got, err)
	}
	c, err := r.Commit(next)
	if err != nil || !slices.Equal(c.Parents, []string{base}) || !slices.Equal(c.Added, []string{"link", "new.txt"}) ||
		!slices.Equal(c.Changed, []string{"app.py"}) {
		t.Fatalf("commit %+v %v", c, err)
	}
	if _, ok, err := r.FilesHash(next, []string{"new.txt"}); !ok || err != nil {
		t.Fatal("hash", err)
	}
	for _, p := range []string{"link", "missing", "bad\xff"} {
		if _, ok, err := r.FilesHash(next, []string{p}); ok || err != nil {
			t.Fatal("hash of", p, ok, err)
		}
	}
	if data, found, err := r.ReadFile(next, "new.txt"); err != nil || !found || string(data) != "new\n" {
		t.Fatal("read", found, err)
	}
	if _, found, err := r.ReadFile(next, "link"); err != nil || found {
		t.Fatal("a symlink is not a file", err)
	}
	for _, tc := range []struct {
		older, newer string
		want         bool
	}{{base, next, true}, {next, base, false}} {
		if got, err := r.IsAncestor(tc.older, tc.newer); err != nil || got != tc.want {
			t.Fatal("ancestor", got, err)
		}
	}
	if _, err := r.IsAncestor(strings.Repeat("1", 40), next); err == nil {
		t.Fatal("an unknown commit is an error")
	}

	patch := "diff --git a/p.txt b/p.txt\nnew file mode 100644\n--- /dev/null\n+++ b/p.txt\n@@ -0,0 +1 @@\n+patched\n"
	sha, err := r.CommitPatch(next, []byte(patch), "feat: patch\n", 1_700_000_000)
	if err != nil {
		t.Fatal(err)
	}
	if c, err := r.Commit(sha); err != nil || !slices.Equal(c.Added, []string{"p.txt"}) {
		t.Fatal("patched", c, err)
	}
	if err := r.Push("main", sha, next); err == nil {
		t.Fatal("only factory/* branches")
	}
	if err := r.Push("factory/7", sha, ""); err != nil {
		t.Fatal(err)
	}
	if got := git(t, remote, "rev-parse", "refs/heads/factory/7"); got != sha {
		t.Fatal("pushed", got)
	}
	if err := r.Push("factory/7", next, ""); err == nil {
		t.Fatal("the lease must refuse a branch that exists")
	}
	if err := r.Push("factory/7", next, base); err == nil {
		t.Fatal("the lease must refuse a branch that moved")
	}
	if again, err := r.CommitPatch(next, []byte(patch), "feat: patch\n", 1_700_000_000); err != nil || again != sha {
		t.Fatal("the same input gives the same commit", again, err)
	}
	if _, err := r.CommitPatch(next, []byte("diff --git a/x b/x\nnonsense\n"), "m\n", 1); err == nil {
		t.Fatal("a bad patch is an error")
	}
	for _, branch := range []string{"main", "refs/heads/main", "factory/../main", "release/1", "factory/"} {
		if err := r.Push(branch, next, ""); err == nil {
			t.Error("pushed", branch)
		}
	}
	for _, other := range []string{"http://github.com/o/r.git", "ssh://git@github.com/o/r.git", "file:///tmp/x",
		"ext::sh"} {
		if _, err := Open(filepath.Join(tmp, "m2.git"), other, Options{PathEnv: os.Getenv("PATH")}); err == nil {
			t.Error("opened", other)
		}
	}
}

func TestToken(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not installed")
	}
	r, err := Open(filepath.Join(t.TempDir(), "m.git"), "https://github.com/o/r.git",
		Options{Token: "secret-token", PathEnv: os.Getenv("PATH")})
	if err != nil {
		t.Fatal(err)
	}
	joined := strings.Join(r.env, "\n")
	if strings.Contains(joined, "secret-token") || !strings.Contains(joined, "=http.https://github.com/.extraHeader") ||
		!strings.Contains(joined, "Authorization: Basic ") {
		t.Fatal(joined)
	}
}

func TestProgramMustBeOnAnAbsolutePath(t *testing.T) {
	// The work folder holds a `git` that relative entries would find.
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "bin"), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"git", filepath.Join("bin", "git")} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("#!/bin/sh\n"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	t.Chdir(dir)
	if found, err := lookGit(".:bin:"); err == nil {
		t.Fatal("relative PATH entries do not count:", found)
	}
	if found, err := lookGit(dir); err != nil || found != filepath.Join(dir, "git") {
		t.Fatal(found, err)
	}
}

// The settings that keep a mirror from running or following anything.
func TestTheMirrorsGitIsHardened(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not installed")
	}
	// No remote to reach: the folder looks like a mirror, so Open only prepares.
	mirror := filepath.Join(t.TempDir(), "m.git")
	git(t, t.TempDir(), "init", "-q", "--bare", mirror)
	repo, err := Open(mirror, "https://github.com/example-org/app.git", Options{PathEnv: os.Getenv("PATH")})
	if err != nil {
		t.Fatal(err)
	}
	env := map[string]string{}
	for _, line := range repo.env {
		name, value, _ := strings.Cut(line, "=")
		env[name] = value
	}
	settings := map[string]string{}
	for i := range 20 {
		if key := env["GIT_CONFIG_KEY_"+strconv.Itoa(i)]; key != "" {
			settings[key] = env["GIT_CONFIG_VALUE_"+strconv.Itoa(i)]
		}
	}
	want := map[string]string{"core.hooksPath": os.DevNull, "core.symlinks": "false", "core.autocrlf": "false",
		"core.fsmonitor": "false", "protocol.allow": "never", "protocol.https.allow": "always",
		"credential.helper": "", "http.followRedirects": "false"}
	if !maps.Equal(settings, want) {
		t.Errorf("settings %v", settings)
	}
	for name, value := range map[string]string{"GIT_CONFIG_NOSYSTEM": "1", "GIT_CONFIG_GLOBAL": os.DevNull,
		"GIT_TERMINAL_PROMPT": "0", "GIT_CONFIG_COUNT": strconv.Itoa(len(want))} {
		if env[name] != value {
			t.Errorf("%s=%q", name, env[name])
		}
	}
}
