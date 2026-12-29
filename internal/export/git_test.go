package export

// The export's Git runs nothing that a config could name. The harness writes in
// the work tree; the settings here hold even if a config were planted.

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestTheExportsGitIsHardened(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not installed")
	}
	tmp := t.TempDir()
	gitdir, work, home := filepath.Join(tmp, "git"), filepath.Join(tmp, "work"), filepath.Join(tmp, "home")
	for _, dir := range []string{work, home} {
		must(t, os.Mkdir(dir, 0o755))
	}
	write := func(path, text string, mode os.FileMode) {
		must(t, os.WriteFile(path, []byte(text), mode))
	}
	// A global config is not read.
	write(filepath.Join(home, ".gitconfig"), "[core]\n\tautocrlf = true\n", 0o644)
	ran := filepath.Join(tmp, "ran")
	tool := filepath.Join(tmp, "tool.sh")
	write(tool, "#!/bin/sh\ntouch '"+ran+"'\nexit 0\n", 0o755)
	write(filepath.Join(work, "a.txt"), "one\n", 0o644)
	write(filepath.Join(work, ".gitattributes"), "*.txt diff=conv\n", 0o644)

	g, err := NewGit(gitdir, work, home, os.Getenv("PATH"))
	must(t, err)
	for name, value := range map[string]string{"GIT_CONFIG_NOSYSTEM": "1", "GIT_CONFIG_GLOBAL": os.DevNull} {
		if !slices.Contains(g.env, name+"="+value) {
			t.Error("not set:", name)
		}
	}
	tree, err := g.Baseline()
	must(t, err)
	config, err := os.OpenFile(filepath.Join(gitdir, "config"), os.O_APPEND|os.O_WRONLY, 0)
	must(t, err)
	_, err = config.WriteString("[core]\n\tfsmonitor = " + tool + "\n[diff]\n\texternal = " + tool +
		"\n[diff \"conv\"]\n\ttextconv = " + tool + "\n")
	must(t, err)
	must(t, config.Close())
	hooks := filepath.Join(gitdir, "hooks")
	must(t, os.MkdirAll(hooks, 0o755))
	write(filepath.Join(hooks, "post-index-change"), "#!/bin/sh\ntouch '"+ran+"'\n", 0o755)

	write(filepath.Join(work, "a.txt"), "two\n", 0o644)
	patch, err := g.Patch(tree)
	must(t, err)
	if !strings.Contains(string(patch), "-one\n+two\n") {
		t.Errorf("%s", patch)
	}
	if _, err := os.Stat(ran); err == nil {
		t.Error("a program of the Git folder ran")
	}
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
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
	if found, err := Look("git", ".:bin:"); err == nil {
		t.Fatal("relative PATH entries do not count:", found)
	}
	if found, err := Look("git", dir); err != nil || found != filepath.Join(dir, "git") {
		t.Fatal(found, err)
	}
}
