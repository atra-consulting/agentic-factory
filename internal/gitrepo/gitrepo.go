// Package gitrepo is a local bare mirror of the project repo, for guard and
// publish (6.7, 7.5), as factory/gitrepo.py.
//
// Reads: commits, parents, added and changed files, file hashes, ancestry.
// Writes (publish only): a commit built from a validated patch on a temporary
// index, and a push with a lease to `factory/*` only.
//
// Git runs with no system, global or repo hooks and config. The token never
// appears in the arguments: it goes in through GIT_CONFIG_* variables as an
// HTTP header for the host only.
package gitrepo

import (
	"bytes"
	"encoding/base64"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/export"
	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/guard"
	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/markers"
	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/pycompat"
)

var (
	shaRE       = regexp.MustCompile(`\A[0-9a-f]{40}\z`)
	branchRE    = regexp.MustCompile(`\Afactory/[A-Za-z0-9][A-Za-z0-9._-]{0,99}\z`)
	hostRE      = regexp.MustCompile(`\Ahttps://([^/]+)/`)
	treeEntryRE = regexp.MustCompile(`(?s)\A([0-9]{6}) blob ([0-9a-f]{40})\t(.*)\x00\z`)
	treeSizeRE  = regexp.MustCompile(`(?s)\A(100644|100755) blob ([0-9a-f]{40}) +([0-9]+)\t(.*)\x00\z`)
)

// The author and committer of the factory's commits.
const (
	botName  = "atra factory"
	botEmail = "factory@users.noreply.github.com"
)

// MaxFile is the largest file ReadFile returns.
const MaxFile = 1_000_000

// Error is a Git failure: exit 5.
type Error struct{ Message string }

func (e *Error) Error() string { return e.Message }

// Options change how Open sets up the mirror. AllowFile is for tests.
type Options struct {
	Token     string
	AllowFile bool
	PathEnv   string // PATH of the Git process; also where `git` is looked up. Empty finds nothing.
}

// Repo is the mirror.
type Repo struct {
	path, remote string
	program      string
	env          []string
}

// lookGit finds `git` on path, the PATH the child gets. Relative entries do
// not count: the program must not come from the work folder.
func lookGit(path string) (string, error) {
	for _, dir := range filepath.SplitList(path) {
		if !filepath.IsAbs(dir) {
			continue
		}
		name := filepath.Join(dir, "git")
		if info, err := os.Stat(name); err == nil && info.Mode().IsRegular() && info.Mode().Perm()&0o111 != 0 {
			return name, nil
		}
	}
	return "", errors.New("git is not on PATH")
}

// Open sets up the mirror at path for remote, and creates it if needed.
func Open(path, remote string, o Options) (*Repo, error) {
	if !(strings.HasPrefix(remote, "https://") || (o.AllowFile && strings.HasPrefix(remote, "file://"))) {
		return nil, &Error{"the remote must be an https URL"}
	}
	path, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	home := filepath.Join(filepath.Dir(path), "."+filepath.Base(path)+"-home")
	if err := os.MkdirAll(home, 0o777); err != nil {
		return nil, err
	}
	program, err := lookGit(o.PathEnv)
	if err != nil {
		return nil, err
	}
	r := &Repo{path: path, remote: remote, program: program, env: []string{"PATH=" + o.PathEnv, "HOME=" + home,
		"GIT_DIR=" + path, "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=" + os.DevNull, "GIT_TERMINAL_PROMPT=0",
		"LC_ALL=C"}}
	config := [][2]string{{"core.hooksPath", os.DevNull}, {"core.symlinks", "false"}, {"core.autocrlf", "false"},
		{"core.fsmonitor", "false"}, {"protocol.allow", "never"}, {"protocol.https.allow", "always"},
		{"credential.helper", ""}, {"http.followRedirects", "false"}}
	if o.AllowFile {
		config = append(config, [2]string{"protocol.file.allow", "always"})
	}
	if o.Token != "" {
		host := hostRE.FindStringSubmatch(remote)
		if host == nil {
			return nil, &Error{"cannot read the host from the remote URL"}
		}
		basic := base64.StdEncoding.EncodeToString([]byte("x-access-token:" + o.Token))
		config = append(config, [2]string{"http.https://" + host[1] + "/.extraHeader", "Authorization: Basic " + basic})
	}
	r.env = append(r.env, "GIT_CONFIG_COUNT="+strconv.Itoa(len(config)))
	for i, kv := range config {
		n := strconv.Itoa(i)
		r.env = append(r.env, "GIT_CONFIG_KEY_"+n+"="+kv[0], "GIT_CONFIG_VALUE_"+n+"="+kv[1])
	}
	if _, err := os.Stat(filepath.Join(path, "HEAD")); err != nil {
		if _, err := r.git("init", "-q", "--bare", path); err != nil {
			return nil, err
		}
	}
	return r, nil
}

type call struct {
	env   []string
	input []byte
	ok    []int // exit codes besides 0
}

func (r *Repo) run(c call, args ...string) ([]byte, int, error) {
	cmd := exec.Command(r.program, args...)
	cmd.Env = append(slices.Clone(r.env), c.env...)
	cmd.Stdin = bytes.NewReader(c.input)
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err := cmd.Run()
	var failed *exec.ExitError
	if err != nil && !errors.As(err, &failed) {
		return nil, 0, err
	}
	code := cmd.ProcessState.ExitCode()
	if code != 0 && !slices.Contains(c.ok, code) {
		message := pycompat.Strip(strings.ToValidUTF8(stderr.String(), "\ufffd"))
		return nil, code, &Error{"git " + args[0] + " failed: " + pycompat.Truncate(message, 300)}
	}
	return stdout.Bytes(), code, nil
}

func (r *Repo) git(args ...string) ([]byte, error) {
	out, _, err := r.run(call{}, args...)
	return out, err
}

// --- reads ---------------------------------------------------------------------

// Fetch fetches the refspecs from the remote.
func (r *Repo) Fetch(refspecs ...string) error {
	_, err := r.git(append([]string{"fetch", "-q", "--no-tags", "--no-recurse-submodules", r.remote}, refspecs...)...)
	return err
}

// Resolve is the commit a ref points at, or "".
func (r *Repo) Resolve(ref string) (string, error) {
	out, _, err := r.run(call{ok: []int{1}}, "rev-parse", "-q", "--verify", ref+"^{commit}")
	sha := pycompat.Strip(string(out))
	if err != nil || !shaRE.MatchString(sha) {
		return "", err
	}
	return sha, nil
}

func checkSHA(sha string) error {
	if !shaRE.MatchString(sha) {
		return errors.New("not a commit ID: " + pycompat.Repr(sha))
	}
	return nil
}

// Commit reads a commit. Added and changed files only for one parent.
func (r *Repo) Commit(sha string) (guard.Commit, error) {
	none := guard.Commit{}
	if err := checkSHA(sha); err != nil {
		return none, err
	}
	out, err := r.git("rev-list", "--parents", "-n", "1", sha)
	if err != nil {
		return none, err
	}
	c := guard.Commit{SHA: sha}
	if fields := pycompat.Fields(string(out)); len(fields) > 0 {
		c.Parents = fields[1:]
	}
	if len(c.Parents) != 1 {
		return c, nil
	}
	out, err = r.git("diff-tree", "-r", "-z", "--no-commit-id", "--no-renames", "--name-status", c.Parents[0], sha)
	if err != nil {
		return none, err
	}
	parts := strings.Split(string(out), "\x00")
	for i := 0; i+1 < len(parts); i += 2 {
		if parts[i] == "A" {
			c.Added = append(c.Added, parts[i+1])
		} else {
			c.Changed = append(c.Changed, parts[i+1])
		}
	}
	return c, nil
}

// Change is one file a commit changes: its status letter and both modes.
type Change struct{ Status, OldMode, NewMode, Path string }

// Changes are the files a one-parent commit changes.
func (r *Repo) Changes(sha string) ([]Change, error) {
	if err := checkSHA(sha); err != nil {
		return nil, err
	}
	out, err := r.git("diff-tree", "-r", "-z", "--no-commit-id", "--no-renames", "--raw", sha+"^", sha)
	if err != nil {
		return nil, err
	}
	var changes []Change
	parts := strings.Split(string(out), "\x00")
	for i := 0; i+1 < len(parts); i += 2 {
		head := strings.Split(strings.TrimPrefix(parts[i], ":"), " ")
		if len(head) != 5 {
			return nil, &Error{"diff-tree returned an unknown line"}
		}
		changes = append(changes, Change{head[4], head[0], head[1], parts[i+1]})
	}
	return changes, nil
}

// Blobs is each file at sha, or nothing if the commit has no such file.
func (r *Repo) Blobs(sha string, paths []string) (map[string][]byte, error) {
	if err := checkSHA(sha); err != nil {
		return nil, err
	}
	out, _, err := r.run(call{input: export.BatchRequest(sha, paths)}, "cat-file", "--batch")
	if err != nil {
		return nil, err
	}
	return export.BatchBlobs(out, paths)
}

// FilesHash is markers.FilesHash over paths at sha. ok is false if any path is
// not a regular file or has a name the hash cannot hold.
func (r *Repo) FilesHash(sha string, paths []string) (hash string, ok bool, err error) {
	files := []markers.File{}
	for _, p := range paths {
		if !utf8.ValidString(p) {
			return "", false, nil
		}
		out, err := r.git("ls-tree", "-z", sha, "--", p)
		if err != nil {
			return "", false, err
		}
		m := treeEntryRE.FindStringSubmatch(string(out))
		if m == nil || m[3] != p || (m[1] != "100644" && m[1] != "100755") {
			return "", false, nil
		}
		content, err := r.git("cat-file", "blob", m[2])
		if err != nil {
			return "", false, err
		}
		files = append(files, markers.File{Path: p, Mode: m[1], Content: content})
	}
	hash, err = markers.FilesHash(files)
	if err != nil {
		return "", false, nil
	}
	return hash, true, nil
}

// ReadFile reads a regular file at sha. found is false if it is missing, not a
// file or too large.
func (r *Repo) ReadFile(sha, path string) (data []byte, found bool, err error) {
	if err := checkSHA(sha); err != nil {
		return nil, false, err
	}
	out, err := r.git("ls-tree", "-z", "-l", sha, "--", path)
	if err != nil {
		return nil, false, err
	}
	m := treeSizeRE.FindStringSubmatch(string(out))
	if m == nil || m[4] != path {
		return nil, false, nil
	}
	if size, err := strconv.ParseInt(m[3], 10, 64); err != nil || size > MaxFile {
		return nil, false, nil
	}
	data, err = r.git("cat-file", "blob", m[2])
	return data, err == nil, err
}

// IsAncestor says whether older is newer or one of its ancestors.
func (r *Repo) IsAncestor(older, newer string) (bool, error) {
	_, code, err := r.run(call{ok: []int{1}}, "merge-base", "--is-ancestor", older, newer)
	return err == nil && code == 0, err
}

// --- writes (publish) ----------------------------------------------------------

// CommitPatch applies a validated patch to parent on a temporary index and
// returns the new commit.
func (r *Repo) CommitPatch(parent string, patch []byte, message string, at int64) (string, error) {
	if err := checkSHA(parent); err != nil {
		return "", err
	}
	tmp, err := os.MkdirTemp(filepath.Dir(r.path), "tmp")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(tmp)
	index := []string{"GIT_INDEX_FILE=" + filepath.Join(tmp, "index")}
	if _, _, err := r.run(call{env: index}, "read-tree", parent); err != nil {
		return "", err
	}
	if len(patch) > 0 {
		if _, _, err := r.run(call{env: index, input: patch}, "apply", "--cached", "--whitespace=nowarn", "-"); err != nil {
			return "", err
		}
	}
	tree, _, err := r.run(call{env: index}, "write-tree")
	if err != nil {
		return "", err
	}
	date := "@" + strconv.FormatInt(at, 10) + " +0000"
	who := []string{"GIT_AUTHOR_NAME=" + botName, "GIT_AUTHOR_EMAIL=" + botEmail, "GIT_COMMITTER_NAME=" + botName,
		"GIT_COMMITTER_EMAIL=" + botEmail, "GIT_AUTHOR_DATE=" + date, "GIT_COMMITTER_DATE=" + date}
	out, _, err := r.run(call{env: who, input: []byte(message)}, "commit-tree", pycompat.Strip(string(tree)),
		"-p", parent, "-F", "-")
	if err != nil {
		return "", err
	}
	sha := pycompat.Strip(string(out))
	if !shaRE.MatchString(sha) {
		return "", &Error{"commit-tree returned no commit"}
	}
	return sha, nil
}

// Push pushes sha to branch only if the remote branch is still expected
// ("": absent).
func (r *Repo) Push(branch, sha, expected string) error {
	if !branchRE.MatchString(branch) {
		return errors.New("refusing to push " + pycompat.Repr(branch) + ": only factory/* branches")
	}
	lease := "--force-with-lease=refs/heads/" + branch + ":" + expected
	_, err := r.git("push", "-q", "--no-verify", lease, r.remote, sha+":refs/heads/"+branch)
	return err
}
