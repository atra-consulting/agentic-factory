package blackbox

// Files of the `check`, `run-tests` and `publish` jobs: `in/base.tar` and
// `out/patch`.

import (
	"archive/tar"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

type file struct{ name, text string }

var baseFiles = []file{{"src/app.py", "print('hi')\n"}, {"README.md", "# App\n"}, {"run.sh", "echo\n"}}

var tools = map[string][]string{
	"plan": {"Read", "Glob", "Grep", "Edit", "Write",
		"Bash(openspec instructions proposal --change 7 --json)",
		"Bash(openspec instructions specs --change 7 --json)",
		"Bash(openspec instructions design --change 7 --json)",
		"Bash(openspec instructions tasks --change 7 --json)",
		"Bash(openspec status --change 7 --json)", "Bash(openspec validate 7)"},
	"build": {"Read", "Glob", "Grep", "Edit", "Write"},
}

func jobGit(t testing.TB, cwd, home string, args ...string) []byte {
	t.Helper()
	full := append([]string{"-c", "commit.gpgsign=false", "-c", "core.autocrlf=false",
		"-c", "core.quotepath=false"}, args...)
	cmd := exec.Command("git", full...)
	cmd.Dir = cwd
	cmd.Env = []string{"PATH=" + os.Getenv("PATH"), "HOME=" + home, "GIT_CONFIG_NOSYSTEM=1",
		"GIT_CONFIG_GLOBAL=" + os.DevNull, "GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@example.invalid",
		"GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@example.invalid", "LC_ALL=C"}
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("git %q: %v", args, err)
	}
	return out
}

// makePatch is the patch `factory agent` would write for `edit` on the files
// `base` (nil: baseFiles).
func makePatch(t testing.TB, edit func(root string), base []file) string {
	t.Helper()
	tmp := t.TempDir()
	tree := filepath.Join(tmp, "tree")
	must(t, os.Mkdir(tree, 0o755))
	if base == nil {
		base = baseFiles
	}
	for _, f := range base {
		writeFile(t, filepath.Join(tree, f.name), f.text)
	}
	jobGit(t, tree, tmp, "init", "-q")
	jobGit(t, tree, tmp, "add", "-A", "--force")
	jobGit(t, tree, tmp, "commit", "-q", "--allow-empty", "-m", "base")
	edit(tree)
	jobGit(t, tree, tmp, "add", "-A")
	return string(jobGit(t, tree, tmp, "diff", "--cached", "--binary", "--full-index", "--no-renames"))
}

// adds is a patch that writes these files.
func adds(t testing.TB, files ...file) string {
	t.Helper()
	return makePatch(t, func(root string) {
		for _, f := range files {
			writeFile(t, filepath.Join(root, f.name), f.text)
		}
	}, nil)
}

const tarTop = "example-org-example-repo-abc1234"

// makeTar writes a base tarball (nil files: baseFiles). `links` are symlinks,
// as name and target.
func makeTar(t testing.TB, path string, files []file, links ...file) {
	t.Helper()
	if files == nil {
		files = baseFiles
	}
	out, err := os.Create(path)
	must(t, err)
	defer out.Close()
	w := tar.NewWriter(out)
	for _, f := range files {
		must(t, w.WriteHeader(&tar.Header{Name: tarTop + "/" + f.name, Mode: 0o644, Size: int64(len(f.text)),
			Typeflag: tar.TypeReg}))
		_, err := w.Write([]byte(f.text))
		must(t, err)
	}
	for _, l := range links {
		must(t, w.WriteHeader(&tar.Header{Name: tarTop + "/" + l.name, Linkname: l.text, Mode: 0o644,
			Typeflag: tar.TypeSymlink}))
	}
	must(t, w.Close())
}
