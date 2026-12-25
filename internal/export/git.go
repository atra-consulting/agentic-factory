package export

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/exits"
	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/pycompat"
)

// Look finds program on pathEnv. Relative entries do not count: the program
// must not come from the work folder.
func Look(program, pathEnv string) (string, error) {
	for _, dir := range filepath.SplitList(pathEnv) {
		if !filepath.IsAbs(dir) {
			continue
		}
		name := filepath.Join(dir, program)
		if info, err := os.Stat(name); err == nil && info.Mode().IsRegular() && info.Mode().Perm()&0o111 != 0 {
			return name, nil
		}
	}
	return "", errors.New(program + " is not on PATH")
}

// Git has an outside Git folder and no user, system or repo config.
type Git struct {
	worktree, program string
	env               []string
}

// NewGit prepares Git for a worktree.
func NewGit(gitdir, worktree, home, pathEnv string) (*Git, error) {
	program, err := Look("git", pathEnv)
	if err != nil {
		return nil, exits.Fail(exits.Crash, "%s", err)
	}
	return &Git{worktree: worktree, program: program, env: []string{"PATH=" + pathEnv, "HOME=" + home,
		"GIT_DIR=" + gitdir, "GIT_WORK_TREE=" + worktree, "GIT_CONFIG_NOSYSTEM=1",
		"GIT_CONFIG_GLOBAL=" + os.DevNull, "LC_ALL=C"}}, nil
}

func (g *Git) run(args ...string) ([]byte, error) {
	full := append([]string{"-c", "core.hooksPath=" + os.DevNull, "-c", "core.autocrlf=false", "-c",
		"core.fsmonitor=false", "-c", "core.excludesFile=" + os.DevNull, "-c", "core.quotepath=false"}, args...)
	command := exec.CommandContext(context.Background(), g.program, full...)
	command.Dir, command.Env = g.worktree, g.env
	var stdout, stderr bytes.Buffer
	command.Stdout, command.Stderr = &stdout, &stderr
	if err := command.Run(); err != nil {
		text := stderr.String()
		if !utf8.ValidString(text) {
			text = strings.ToValidUTF8(text, "\ufffd")
		}
		return nil, exits.Fail(exits.Crash, "git %s failed: %s", args[0], pycompat.Truncate(pycompat.Strip(text), 300))
	}
	return stdout.Bytes(), nil
}

// Baseline records the export and returns its tree.
func (g *Git) Baseline() (string, error) {
	if _, err := g.run("init", "-q"); err != nil {
		return "", err
	}
	// Every exported file is tracked, ignored or not.
	if _, err := g.run("add", "-A", "--force"); err != nil {
		return "", err
	}
	out, err := g.run("write-tree")
	return strings.TrimSpace(string(out)), err
}

// Patch is the binary diff of the worktree against tree. New files follow the
// repo's .gitignore, as a commit would.
func (g *Git) Patch(tree string) ([]byte, error) {
	if _, err := g.run("add", "-A"); err != nil {
		return nil, err
	}
	return g.run("diff", "--cached", "--binary", "--full-index", "--no-renames", "--no-ext-diff",
		"--no-textconv", tree)
}
