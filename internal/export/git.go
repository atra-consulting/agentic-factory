package export

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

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

// exec runs Git with the -c settings and args.
func (g *Git) exec(settings, args []string, input []byte) (stdout []byte, stderr string, err error) {
	var full []string
	for _, setting := range settings {
		full = append(full, "-c", setting)
	}
	command := exec.CommandContext(context.Background(), g.program, append(full, args...)...)
	command.Dir, command.Env = g.worktree, g.env
	command.Stdin = bytes.NewReader(input)
	var out, errOut bytes.Buffer
	command.Stdout, command.Stderr = &out, &errOut
	err = command.Run()
	return out.Bytes(), pycompat.Truncate(pycompat.Strip(strings.ToValidUTF8(errOut.String(), "\ufffd")), 300), err
}

var applySettings = []string{"core.hooksPath=" + os.DevNull, "core.autocrlf=false"}

func (g *Git) run(args ...string) ([]byte, error) { return g.feed(nil, args...) }

func (g *Git) feed(input []byte, args ...string) ([]byte, error) {
	stdout, stderr, err := g.exec(append(slices.Clone(applySettings), "core.fsmonitor=false",
		"core.excludesFile="+os.DevNull, "core.quotepath=false"), args, input)
	if err != nil {
		return nil, exits.Fail(exits.Crash, "git %s failed: %s", args[0], stderr)
	}
	return stdout, nil
}

// Blobs is each file in the index, or nothing if the index has no such file.
func (g *Git) Blobs(paths []string) (map[string][]byte, error) {
	out, err := g.feed(BatchRequest(":0", paths), "cat-file", "--batch")
	if err != nil {
		return nil, err
	}
	return BatchBlobs(out, paths)
}

// BatchRequest is the input of `git cat-file --batch`. A path holds no newline:
// the parser refuses it.
func BatchRequest(rev string, paths []string) []byte {
	var in bytes.Buffer
	for _, path := range paths {
		in.WriteString(rev + ":" + path + "\n")
	}
	return in.Bytes()
}

// BatchBlobs reads the answer of `git cat-file --batch`.
func BatchBlobs(out []byte, paths []string) (map[string][]byte, error) {
	blobs := map[string][]byte{}
	for _, path := range paths {
		head, rest, ok := bytes.Cut(out, []byte("\n"))
		if !ok {
			return nil, exits.Fail(exits.Crash, "git cat-file returned too little")
		}
		if out = rest; bytes.HasSuffix(head, []byte(" missing")) {
			blobs[path] = nil
			continue
		}
		fields := strings.Fields(string(head))
		size, err := -1, error(nil)
		if len(fields) == 3 && (fields[1] == "blob" || fields[1] == "tree") {
			size, err = strconv.Atoi(fields[2])
		}
		if err != nil || size < 0 || size >= len(out) {
			return nil, exits.Fail(exits.Crash, "git cat-file returned an unknown line")
		}
		// A folder under this name is no file: the patch turns one into the other.
		if fields[1] == "blob" {
			blobs[path] = out[:size]
		}
		out = out[size+1:]
	}
	return blobs, nil
}

// Apply applies the patch to the worktree and the index. It returns Git's
// reason, or "" on success.
func (g *Git) Apply(patchPath string) string {
	args := []string{"apply", "--index", "--whitespace=nowarn", patchPath}
	_, stderr, err := g.exec(applySettings, args, nil)
	if err == nil {
		return ""
	}
	if stderr == "" {
		return err.Error()
	}
	return stderr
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
