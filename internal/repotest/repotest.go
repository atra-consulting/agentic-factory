// Package repotest builds the small project repo of the `init` and `doctor`
// tests, as tests/test_init_doctor.py. Test only.
package repotest

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// Repo is a committed project repo with an `origin` on GitHub.
type Repo struct {
	Dir string
	Env map[string]string
	t   *testing.T
}

// New builds the repo. It skips the test without git.
func New(t *testing.T) *Repo {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not installed")
	}
	r := &Repo{Dir: t.TempDir(), Env: map[string]string{"PATH": os.Getenv("PATH")}, t: t}
	r.Git("init", "-q", "-b", "main")
	r.Git("remote", "add", "origin", "https://user:secret@github.com/example-org/app.git")
	r.Write(map[string]string{"Makefile": "test:\n\tpython3 -m unittest\n", "src/app.py": "print(1)\n",
		"tests/test_app.py": "import unittest\n", "pyproject.toml": "[project]\n", "uv.lock": "x\n",
		"ruff.toml": "\n", ".github/workflows/ci.yml": "on: push\n", "README.md": "# App\n",
		".github/CODEOWNERS": "* @owner\n"})
	r.Commit()
	return r
}

// Git runs git in the repo, without user or system config.
func (r *Repo) Git(args ...string) {
	r.t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = r.Dir
	cmd.Env = append(os.Environ(), "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL="+os.DevNull,
		"GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@example.com", "GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@example.com")
	if out, err := cmd.CombinedOutput(); err != nil {
		r.t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}

// Path is the path of rel in the work tree.
func (r *Repo) Path(rel string) string { return filepath.Join(r.Dir, rel) }

// Write puts files into the work tree.
func (r *Repo) Write(files map[string]string) {
	r.t.Helper()
	for rel, text := range files {
		if err := os.MkdirAll(filepath.Dir(r.Path(rel)), 0o755); err != nil {
			r.t.Fatal(err)
		}
		if err := os.WriteFile(r.Path(rel), []byte(text), 0o644); err != nil {
			r.t.Fatal(err)
		}
	}
}

// Commit commits everything.
func (r *Repo) Commit() {
	r.t.Helper()
	r.Git("add", "-A")
	r.Git("commit", "-q", "-m", "c")
}
