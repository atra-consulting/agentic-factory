package blackbox

// Project repos for the tests of `init` and `doctor`. Names, dates and file
// contents are fixed, so HEAD and the init hash are the same in every run.

import (
	"bytes"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/strictjson"
)

const origin = "https://user:secret@github.com/example-org/app.git"

func healthy() []file {
	return []file{{"Makefile", "test:\n\tpython3 -m unittest\n"}, {"src/app.py", "print(1)\n"},
		{"tests/test_app.py", "import unittest\n"}, {"pyproject.toml", "[project]\n"}, {"uv.lock", "x\n"},
		{"ruff.toml", "\n"}, {".github/workflows/ci.yml", "on: push\n"}, {"README.md", "# App\n"},
		{".github/CODEOWNERS", "* @owner\n"}}
}

// answers are the answers to the questions of a new project, in their order;
// empty takes the default. `replace` changes some, by index.
func answers(replace map[int]string) []byte {
	lines := []string{"", "", "41898282", "users:1001,1002", "", "", "2.1.353", "claude-opus-5-5", "", "",
		"users:1001", "users:1001,1003", "users:1002,1004"}
	for i, value := range replace {
		lines[i] = value
	}
	return []byte(strings.Join(lines, "\n") + "\n")
}

// repoGit runs Git in `repo` with fixed names and dates.
func repoGit(t testing.TB, repo string, data string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = repo
	cmd.Env = []string{"PATH=" + os.Getenv("PATH"), "HOME=" + repo, "GIT_CONFIG_NOSYSTEM=1",
		"GIT_CONFIG_GLOBAL=" + os.DevNull, "GIT_AUTHOR_NAME=Test", "GIT_AUTHOR_EMAIL=test@example.invalid",
		"GIT_COMMITTER_NAME=Test", "GIT_COMMITTER_EMAIL=test@example.invalid",
		"GIT_AUTHOR_DATE=2026-01-01T00:00:00+00:00", "GIT_COMMITTER_DATE=2026-01-01T00:00:00+00:00"}
	cmd.Stdin = strings.NewReader(data)
	var out, errOut bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errOut
	if err := cmd.Run(); err != nil {
		t.Fatalf("git %q: %v: %s", args, err, &errOut)
	}
	return out.String()
}

func writeFiles(t testing.TB, root string, files ...file) {
	t.Helper()
	for _, f := range files {
		writeFile(t, filepath.Join(root, f.name), f.text)
	}
}

func commitAll(t testing.TB, repo string, files ...file) {
	t.Helper()
	writeFiles(t, repo, files...)
	repoGit(t, repo, "", "add", "-A")
	repoGit(t, repo, "", "commit", "-q", "--allow-empty", "-m", "c")
}

// makeRepo makes a repo with one commit. from "": no origin.
func makeRepo(t testing.TB, repo string, files []file, from string) {
	t.Helper()
	must(t, os.MkdirAll(repo, 0o755))
	repoGit(t, repo, "", "init", "-q", "-b", "main")
	if from != "" {
		repoGit(t, repo, "", "remote", "add", "origin", from)
	}
	commitAll(t, repo, files...)
}

// addEntry commits a path without a file in the work tree: for names a disk may
// refuse. A submodule's content is its commit.
func addEntry(t testing.TB, repo, path, content, mode string) {
	t.Helper()
	sha := content
	if mode != "160000" {
		sha = strings.TrimSpace(repoGit(t, repo, content, "hash-object", "-w", "--stdin"))
	}
	repoGit(t, repo, mode+" "+sha+"\t"+path+"\x00", "update-index", "-z", "--index-info")
	repoGit(t, repo, "", "commit", "-q", "--allow-empty", "-m", "entry")
}

type treeEntry struct{ mode, sha, name string }

// makeTree is a tree object. Git takes a name twice here.
func makeTree(t testing.TB, repo string, entries []treeEntry) string {
	t.Helper()
	kinds := map[string]string{"040000": "tree", "160000": "commit"}
	var lines strings.Builder
	for _, e := range entries {
		kind, ok := kinds[e.mode]
		if !ok {
			kind = "blob"
		}
		lines.WriteString(e.mode + " " + kind + " " + e.sha + "\t" + e.name + "\n")
	}
	return strings.TrimSpace(repoGit(t, repo, lines.String(), "mktree", "--missing"))
}

// setHead commits `tree` on the current branch. The work tree stays as it is.
func setHead(t testing.TB, repo, tree string) {
	t.Helper()
	sha := strings.TrimSpace(repoGit(t, repo, "", "commit-tree", tree, "-m", "tree"))
	repoGit(t, repo, "", "update-ref", "HEAD", sha)
}

// youTrackConfig is the slice config with a YouTrack tracker.
func youTrackConfig(t testing.TB) *strictjson.Object {
	cfg := sliceConfig(t)
	cfg.Set("tracker", obj("type", "youtrack", "site", "https://example.youtrack.cloud", "bot_account_id", "1-7",
		"states", dig(cfg, "tracker", "states"), "gate1_actors", "users:1-2",
		"comment_authors", arr("gate1_actors", "intent_approvers"), "state_field", "Factory"))
	cfg.Set("key_pattern", "^AH-[0-9]+$")
	for _, key := range []string{"intent_approvers", "spec_approvers", "plan_approvers"} {
		set(cfg, "users:1-2,1-3", "gates", key)
	}
	return cfg
}

// snapshot is every file under `folder` with its mode, links with their target.
func snapshot(t testing.TB, folder string) map[string]string {
	t.Helper()
	out := map[string]string{}
	must(t, filepath.WalkDir(folder, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if d.Name() == ".git" {
				return filepath.SkipDir
			}
			return nil
		}
		rel, err := filepath.Rel(folder, path)
		must(t, err)
		if d.Type()&fs.ModeSymlink != 0 {
			target, err := os.Readlink(path)
			must(t, err)
			out[rel] = "link " + target
			return nil
		}
		info, err := d.Info()
		must(t, err)
		out[rel] = strconv.FormatUint(uint64(info.Mode().Perm()), 8) + " " + readFile(t, path)
		return nil
	}))
	return out
}
