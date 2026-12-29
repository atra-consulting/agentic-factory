package patch_test

// Patches come from the same Git code the agent step uses (internal/export), so
// they have the exact shape the check sees in a run.

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/export"
	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/patch"
)

func write(t *testing.T, root, name, text string) {
	t.Helper()
	path := filepath.Join(root, name)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

func makePatch(t *testing.T, edit func(root string)) []byte {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is needed")
	}
	tmp := t.TempDir()
	root := filepath.Join(tmp, "export")
	write(t, root, "src/app.py", "print('hi')\n")
	write(t, root, "README.md", "# App\n")
	write(t, root, "run.sh", "echo\n")
	git, err := export.NewGit(filepath.Join(tmp, "git"), root, t.TempDir(), os.Getenv("PATH"))
	if err != nil {
		t.Fatal(err)
	}
	tree, err := git.Baseline()
	if err != nil {
		t.Fatal(err)
	}
	edit(root)
	out, err := git.Patch(tree)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func changes(t *testing.T, data []byte) map[string]patch.FileChange {
	t.Helper()
	list, err := patch.Parse(data)
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]patch.FileChange{}
	for _, c := range list {
		out[c.Path] = c
	}
	return out
}

func TestParseGitKinds(t *testing.T) {
	got := changes(t, makePatch(t, func(root string) {
		write(t, root, "src/app.py", "print('health')\n")
		write(t, root, "src/new.py", "x = 1\n")
		os.Remove(filepath.Join(root, "README.md"))
		os.Chmod(filepath.Join(root, "run.sh"), 0o755)
	}))
	if c := got["src/app.py"]; c.Status != "modified" || !slices.Equal(c.Added, []string{"print('health')"}) {
		t.Errorf("app.py: %+v", c)
	}
	if got["src/new.py"].Status != "added" || got["README.md"].Status != "deleted" {
		t.Errorf("new and deleted: %+v", got)
	}
	if c := got["run.sh"]; c.OldMode != "100644" || c.NewMode != "100755" {
		t.Errorf("run.sh: %+v", c)
	}
}

func TestParseGitBinaryAndSymlink(t *testing.T) {
	got := changes(t, makePatch(t, func(root string) {
		write(t, root, "src/logo.bin", strings.Repeat("\x00\x01\x02", 100))
		os.Symlink("app.py", filepath.Join(root, "src", "link.py"))
	}))
	if !got["src/logo.bin"].Binary || got["src/link.py"].NewMode != "120000" {
		t.Errorf("%+v", got)
	}
}

func TestParseGitOddNamesAndEmptyFile(t *testing.T) {
	got := changes(t, makePatch(t, func(root string) {
		write(t, root, "src/a b.py", "1\n")
		write(t, root, "src/empty.py", "")
		write(t, root, "src/no-newline.py", "x")
	}))
	if _, ok := got["src/a b.py"]; !ok || got["src/empty.py"].Status != "added" ||
		!slices.Equal(got["src/no-newline.py"].Added, []string{"x"}) {
		t.Errorf("%+v", got)
	}
}

func TestParseGitRefuses(t *testing.T) {
	good := makePatch(t, func(root string) { write(t, root, "src/app.py", "a\nb\n") })
	lying := bytes.Replace(good, []byte("+1,2 @@"), []byte("+1,3 @@"), 1)
	if bytes.Equal(lying, good) {
		t.Fatal("no hunk header to change")
	}
	for _, data := range [][]byte{
		makePatch(t, func(root string) { write(t, root, `src/q"uote.py`, "1\n") }),
		[]byte("hello\n"), []byte("diff --git a/x b/y\n"), []byte("\xff\n"), []byte("diff --git a/x b/x\n"), lying,
	} {
		if _, err := patch.Parse(data); err == nil {
			t.Errorf("%q: parsed", data)
		}
	}
}
