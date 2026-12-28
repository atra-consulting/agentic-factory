// Package repoblob reads a repo's committed files as Git blobs, as
// factory/repoblob.py (13.5: the repo is hostile input).
//
// Git runs in a temporary bare Git folder that borrows the repo's objects
// through `alternates`. So the repo's config, hooks and attributes never load,
// and system and global config are off. HEAD and refs are read as data.
// Symlinks and submodules are listed, never followed. Only plumbing runs.
// The listing has limits (ADR-0058).
package repoblob

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"
	"unicode/utf8"

	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/exits"
	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/export"
	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/pycompat"
	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/strictjson"
)

// MaxBlob is the largest file that Read gives.
const MaxBlob = 1_000_000

// Limits of the listing (ADR-0058). A record is one file or folder. Variables,
// so that a test can lower them.
var (
	maxRecords = 200_000
	maxListing = 32_000_000
	listTime   = 60 * time.Second
)

var (
	hex40    = regexp.MustCompile(`\A[0-9a-f]{40}\z`)
	headRef  = regexp.MustCompile(`\Aref: (refs/heads/[A-Za-z0-9._/-]{1,200})\z`)
	urlLine  = regexp.MustCompile(`\Aurl[` + pycompat.SpaceClass + `]*=`)
	github   = regexp.MustCompile(`github\.com[:/]([A-Za-z0-9_.-]+)/([A-Za-z0-9_.-]+?)(?:\.git)?/?(?:\n?\z)`)
	treeSize = regexp.MustCompile(`\A[0-9]+\z`)
)

// Entry is one path of the commit. Path holds the bytes Git gave.
type Entry struct {
	Path, Mode, SHA string
	Size            int
}

// Regular says whether the entry is a file, not a symlink or submodule.
func (e Entry) Regular() bool { return e.Mode == "100644" || e.Mode == "100755" }

func fail(format string, a ...any) error { return exits.Fail(exits.Crash, "repo: "+format, a...) }

// Lstat is os.lstat with Python's answer for a path that is not there.
// Another error is an error, as in Python, not "missing".
func Lstat(path string) (fs.FileInfo, error) { return missing(os.Lstat(path)) }

// Stat follows links, as Path.is_file and Path.exists do.
func Stat(path string) (fs.FileInfo, error) { return missing(os.Stat(path)) }

func missing(info fs.FileInfo, err error) (fs.FileInfo, error) {
	if err == nil {
		return info, nil
	}
	for _, gone := range []error{syscall.ENOENT, syscall.ENOTDIR, syscall.EBADF, syscall.ELOOP} {
		if errors.Is(err, gone) {
			return nil, nil
		}
	}
	return nil, err
}

// GitDir is the .git folder of repo: a real folder.
func GitDir(repo string) (string, error) {
	dir := pycompat.PathJoin(repo, ".git")
	info, err := Lstat(dir)
	if err != nil {
		return "", err
	}
	if info == nil || !info.IsDir() {
		return "", fail(".git must be a folder (worktrees and .git files are not read)")
	}
	return dir, nil
}

// ASCII reads a file as Python does with encoding="ascii", errors="replace".
func ASCII(path string) (string, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	var out strings.Builder
	for _, b := range raw {
		if b < utf8.RuneSelf {
			out.WriteByte(b)
		} else {
			out.WriteRune(utf8.RuneError)
		}
	}
	return pycompat.Newlines(out.String()), nil
}

// HeadCommit is HEAD as data: a detached SHA, or a branch ref from loose refs
// or packed-refs.
func HeadCommit(repo string) (string, error) {
	gitDir, err := GitDir(repo)
	if err != nil {
		return "", err
	}
	head, err := ASCII(gitDir + "/HEAD")
	if err != nil {
		return "", err
	}
	if head = pycompat.Strip(head); hex40.MatchString(head) {
		return head, nil
	}
	m := headRef.FindStringSubmatch(head)
	if m == nil || strings.Contains(m[1], "..") {
		return "", fail("HEAD is neither a commit nor a branch ref")
	}
	ref := m[1]
	loose := pycompat.PathJoin(gitDir, ref)
	info, err := Lstat(loose)
	if err != nil {
		return "", err
	}
	if info != nil && info.Mode().IsRegular() {
		sha, err := ASCII(loose)
		if err != nil {
			return "", err
		}
		if sha = pycompat.Strip(sha); hex40.MatchString(sha) {
			return sha, nil
		}
	}
	packed := gitDir + "/packed-refs"
	if info, err = Stat(packed); err != nil {
		return "", err
	}
	if info != nil && info.Mode().IsRegular() {
		text, err := ASCII(packed)
		if err != nil {
			return "", err
		}
		for _, line := range pycompat.SplitLines(text) {
			sha, name, found := strings.Cut(line, " ")
			if found && name == ref && hex40.MatchString(sha) {
				return sha, nil
			}
		}
	}
	return "", fail("%s has no commit yet", ref)
}

// RemoteRepo is `owner/repo` of the `origin` remote, read from .git/config as
// data, or "". Never credentials.
func RemoteRepo(repo string) (string, error) {
	gitDir, err := GitDir(repo)
	if err != nil {
		return "", err
	}
	config := gitDir + "/config"
	info, err := Stat(config)
	if err != nil || info == nil || !info.Mode().IsRegular() {
		return "", err
	}
	raw, err := os.ReadFile(config)
	if err != nil {
		return "", err
	}
	section, url := "", ""
	for _, line := range pycompat.SplitLines(pycompat.DecodeReplace(raw)) {
		s := pycompat.Strip(line)
		if strings.HasPrefix(s, "[") {
			section = s
		} else if section == `[remote "origin"]` && urlLine.MatchString(s) {
			_, value, _ := strings.Cut(s, "=")
			url = pycompat.Strip(value)
		}
	}
	if m := github.FindStringSubmatch(url); url != "" && m != nil {
		return m[1] + "/" + m[2], nil
	}
	return "", nil
}

// Blobs is a temporary, isolated view of one commit. Close it.
type Blobs struct {
	Commit string
	// Entries are every path but the folders, in Git's order.
	Entries []Entry
	// Index is every path, folders included (mode 040000).
	Index map[string]Entry

	program, tmp string
	env          []string
}

// Open shows the HEAD commit of repo. environ gives PATH.
func Open(repo string, environ map[string]string) (blobs *Blobs, err error) {
	commit, err := HeadCommit(repo)
	if err != nil {
		return nil, err
	}
	pathEnv, set := environ["PATH"]
	if !set {
		pathEnv = "/bin:/usr/bin"
	}
	program, err := export.Look("git", pathEnv)
	if err != nil {
		return nil, exits.Fail(exits.Crash, "%s", err)
	}
	tmp, err := os.MkdirTemp("", "factory-blobs-")
	if err != nil {
		return nil, err
	}
	if tmp, err = filepath.Abs(tmp); err != nil { // Git runs in tmp
		return nil, err
	}
	b := &Blobs{Commit: commit, program: program, tmp: tmp, env: []string{"PATH=" + pathEnv, "HOME=" + tmp,
		"GIT_DIR=" + tmp + "/g", "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=" + os.DevNull, "LC_ALL=C",
		"GIT_ATTR_NOSYSTEM=1", "GIT_NO_REPLACE_OBJECTS=1"}}
	defer func() {
		if err != nil {
			b.Close()
		}
	}()
	if _, err = b.git("init", "-q", "--bare", tmp+"/g"); err != nil {
		return nil, err
	}
	gitDir, err := GitDir(repo)
	if err != nil {
		return nil, err
	}
	objects, err := Resolve(gitDir + "/objects")
	if err != nil {
		return nil, err
	}
	if err = os.WriteFile(tmp+"/g/objects/info/alternates", []byte(objects+"\n"), 0o666); err != nil {
		return nil, err
	}
	return b, b.lsTree()
}

// Resolve is str(Path(p).resolve()): absolute, with the links followed. A part
// that is not there stays as it is.
func Resolve(path string) (string, error) {
	if !strings.HasPrefix(path, "/") {
		wd, err := syscall.Getwd()
		if err != nil {
			return "", err
		}
		path = wd + "/" + path
	}
	done := "/"
	left := strings.Split(path, "/")
	for links := 0; len(left) > 0; {
		part := left[0]
		left = left[1:]
		switch part {
		case "", ".":
			continue
		case "..":
			done = filepath.Dir(done)
			continue
		}
		next := filepath.Join(done, part)
		info, err := os.Lstat(next)
		if err != nil || info.Mode()&fs.ModeSymlink == 0 {
			done = next
			continue
		}
		if links++; links > 40 {
			return "", fail("too many links in %s", path)
		}
		target, err := os.Readlink(next)
		if err != nil {
			return "", err
		}
		if strings.HasPrefix(target, "/") {
			done = "/"
		}
		left = append(strings.Split(target, "/"), left...)
	}
	return done, nil
}

// Close removes the temporary Git folder.
func (b *Blobs) Close() { os.RemoveAll(b.tmp) }

func (b *Blobs) git(args ...string) ([]byte, error) {
	command := exec.Command(b.program, append([]string{"-c", "core.hooksPath=" + os.DevNull, "-c",
		"core.fsmonitor=false"}, args...)...)
	command.Dir, command.Env = b.tmp, b.env
	var out, errOut bytes.Buffer
	command.Stdout, command.Stderr = &out, &errOut
	if err := command.Run(); err != nil {
		text := pycompat.Truncate(pycompat.Strip(pycompat.DecodeReplace(errOut.Bytes())), 200)
		return nil, fail("git %s failed: %s", args[0], text)
	}
	return out.Bytes(), nil
}

// listing is the output of `ls-tree`, read until a limit. Git is killed then.
func (b *Blobs) listing() ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), listTime)
	defer cancel()
	command := exec.CommandContext(ctx, b.program, "-c", "core.hooksPath="+os.DevNull, "-c", "core.fsmonitor=false",
		"ls-tree", "-r", "-t", "-z", "--long", b.Commit)
	command.Dir, command.Env = b.tmp, b.env
	// A file, not a pipe: Git could block on a pipe that nobody reads.
	errFile, err := os.CreateTemp(b.tmp, "stderr-")
	if err != nil {
		return nil, err
	}
	defer errFile.Close()
	command.Stderr = errFile
	pipe, err := command.StdoutPipe()
	if err != nil {
		return nil, err
	}
	late := func() error {
		if ctx.Err() == nil {
			return nil
		}
		return fail("listing the commit took more than %d seconds", int(listTime/time.Second))
	}
	if err := command.Start(); err != nil {
		if e := late(); e != nil {
			return nil, e
		}
		return nil, fail("git ls-tree failed: %s", err)
	}
	// Ends Git on every return. A second Wait only reports an error.
	defer func() {
		cancel()
		_ = command.Wait()
	}()
	var out bytes.Buffer
	chunk := make([]byte, 65536)
	records := 0
	for {
		n, err := pipe.Read(chunk)
		if n > 0 {
			if e := checkLimits(chunk[:n], out.Len(), records); e != nil {
				return nil, e
			}
			records += bytes.Count(chunk[:n], []byte{0})
			out.Write(chunk[:n])
		}
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			if e := late(); e != nil {
				return nil, e
			}
			return nil, fail("git ls-tree failed: %s", err)
		}
	}
	waitErr := command.Wait()
	if e := late(); e != nil {
		return nil, e
	}
	if waitErr != nil {
		message, _ := os.ReadFile(errFile.Name())
		return nil, fail("git ls-tree failed: %s",
			pycompat.Truncate(pycompat.Strip(pycompat.DecodeReplace(message)), 200))
	}
	return out.Bytes(), nil
}

// checkLimits fails at the first limit that chunk crosses, in stream order.
func checkLimits(chunk []byte, size, records int) error {
	overBytes := maxListing - size // the index of the first byte too many
	overRecords := -1
	if records+bytes.Count(chunk, []byte{0}) > maxRecords {
		for range maxRecords + 1 - records {
			overRecords += 1 + bytes.IndexByte(chunk[overRecords+1:], 0)
		}
	}
	if overBytes < len(chunk) && (overRecords < 0 || overBytes <= overRecords) {
		return fail("the commit lists more than %d bytes", maxListing)
	}
	if overRecords >= 0 {
		return fail("the commit lists more than %d records", maxRecords)
	}
	return nil
}

func (b *Blobs) lsTree() error {
	raw, err := b.listing()
	if err != nil {
		return err
	}
	b.Index = map[string]Entry{}
	for _, rec := range bytes.Split(raw, []byte{0}) {
		if len(rec) == 0 {
			continue
		}
		meta, path, _ := bytes.Cut(rec, []byte("\t"))
		fields := strings.Fields(string(meta))
		if len(fields) != 4 {
			return fail("git ls-tree returned an unknown line")
		}
		size := 0
		if treeSize.MatchString(fields[3]) {
			if size, err = strconv.Atoi(fields[3]); err != nil {
				return fail("git ls-tree returned an unknown size")
			}
		}
		entry := Entry{Path: string(path), Mode: fields[0], SHA: fields[2], Size: size}
		if _, twice := b.Index[entry.Path]; twice {
			return fail("a path is listed twice")
		}
		b.Index[entry.Path] = entry
		if fields[1] != "tree" {
			b.Entries = append(b.Entries, entry)
		}
	}
	return nil
}

// CommittedJSON reads a config file in a folder (ADR-0053). A file that is
// there and cannot be read safely is refused, never absent.
func (b *Blobs) CommittedJSON(rel string) (found bool, value any, refusal string, err error) {
	folder, _, _ := strings.Cut(rel, "/")
	for path := range b.Index {
		if name := export.Folded(path); (name == folder || name == rel) && path != name {
			return false, nil, "a committed path differs from " + rel + " only in how its name is written", nil
		}
	}
	if e, listed := b.Index[folder]; listed && e.Mode != "040000" {
		return false, nil, folder + " is not a folder", nil
	}
	entry, listed := b.Index[rel]
	switch {
	case !listed:
		return false, nil, "", nil
	case !entry.Regular():
		return false, nil, "the committed config is a link or not a file", nil
	case entry.Size > MaxBlob:
		return false, nil, fmt.Sprintf("the committed config is over %d bytes", MaxBlob), nil
	}
	data, err := b.git("cat-file", "blob", entry.SHA)
	if err != nil {
		return false, nil, "", err
	}
	if !utf8.Valid(data) {
		return false, nil, "the committed config is not UTF-8", nil
	}
	if value, err = strictjson.Parse(string(data)); err != nil {
		return false, nil, "the committed config is not JSON", nil
	}
	return true, value, "", nil
}

// Files are the regular files.
func (b *Blobs) Files() []Entry {
	return slices.DeleteFunc(slices.Clone(b.Entries), func(e Entry) bool { return !e.Regular() })
}

// Read is the content of the regular file at path, of at most max bytes.
// found is false when there is none.
func (b *Blobs) Read(path string, max int) (data []byte, found bool, err error) {
	e, listed := b.Index[path]
	if !listed || !e.Regular() || e.Size > max {
		return nil, false, nil
	}
	data, err = b.git("cat-file", "blob", e.SHA)
	return data, err == nil, err
}

// ReadText is Read for a UTF-8 file. found is also false for other bytes.
func (b *Blobs) ReadText(path string) (text string, found bool, err error) {
	data, found, err := b.Read(path, MaxBlob)
	if !found || !utf8.Valid(data) {
		return "", false, err
	}
	return string(data), true, nil
}
