// Package export is the throwaway export of the input commit (6.7), and Git
// without config, as factory/export.py. The archive is untrusted input.
package export

import (
	"archive/tar"
	"errors"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/exits"
	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/pycompat"
	"golang.org/x/text/unicode/norm"
)

const (
	maxBytes = 2_000_000_000
	maxFiles = 200_000
	maxLinks = 255 // hops while a link target is resolved
)

type member struct {
	name, link string
	kind       byte
	mode       fs.FileMode
	offset     int64
	size       int64
}

func bad(format string, a ...any) error {
	return exits.Fail(exits.CheckFailed, "in/base.tar: "+format, a...)
}

// parts splits a name as Python's PurePosixPath does: no empty and no `.` parts.
func parts(name string) []string {
	return slices.DeleteFunc(strings.Split(name, "/"), func(p string) bool { return p == "" || p == "." })
}

type counter struct {
	r io.Reader
	n int64
}

func (c *counter) Read(p []byte) (int, error) {
	n, err := c.r.Read(p)
	c.n += int64(n)
	return n, err
}

// hfsIgnored are the characters HFS+ ignores in a name.
func hfsIgnored(r rune) bool {
	return r >= 0x200c && r <= 0x200f || r >= 0x202a && r <= 0x202e || r >= 0x206a && r <= 0x206f || r == 0xfeff
}

// Folded is the name as a filesystem that ignores case may read it (ADR-0053),
// as folded() in factory/paths.py.
func Folded(name string) string {
	return pycompat.Casefold(norm.NFKC.String(strings.Map(func(r rune) rune {
		if hfsIgnored(r) {
			return -1
		}
		return r
	}, name)))
}

// isGitName says whether a name is `.git` on Linux, macOS or Windows. Git
// would read its config (ADR-0045). Only ASCII letters change case, as Python.
func isGitName(part string) bool {
	name, _, _ := strings.Cut(strings.Map(func(r rune) rune {
		switch {
		case hfsIgnored(r):
			return -1
		case r >= 'A' && r <= 'Z':
			return r + 'a' - 'A'
		}
		return r
	}, part), ":")
	name = strings.TrimRight(name, ". ")
	return name == ".git" || name == "git~1"
}

// CheckNoGit refuses a Git entry anywhere below root. A folder it cannot read fails.
func CheckNoGit(root string) error {
	// Git follows a link here, and the walk must search what Git reads.
	if info, err := os.Lstat(root); err != nil || !info.IsDir() {
		return exits.Fail(exits.CheckFailed, "export: not a folder")
	}
	var hits []string
	err := filepath.WalkDir(root, func(name string, _ fs.DirEntry, err error) error {
		if err != nil {
			return exits.Fail(exits.CheckFailed, "export: cannot read a folder")
		}
		if name != root && isGitName(filepath.Base(name)) {
			rel, err := filepath.Rel(root, name)
			if err != nil {
				return err
			}
			hits = append(hits, rel)
		}
		return nil
	})
	if err != nil {
		return err
	}
	if len(hits) > 0 {
		return exits.Fail(exits.CheckFailed, "export: Git folder %s", pycompat.Repr(slices.Min(hits)))
	}
	return nil
}

// list reads the archive and applies the checks that need no file system.
func list(file io.Reader) (members []member, count int, err error) {
	source := &counter{r: file}
	reader := tar.NewReader(source)
	top, total := "", int64(0)
	for {
		header, err := reader.Next()
		if errors.Is(err, io.EOF) {
			if source.n == 0 {
				return nil, 0, bad("empty file")
			}
			return members, count, nil
		}
		if err != nil {
			return nil, 0, bad("%s", err)
		}
		if header.Typeflag == tar.TypeXGlobalHeader {
			// Python applies these records to every entry. GitHub sends the
			// commit as a comment, and nothing else.
			for key := range header.PAXRecords {
				if key != "comment" {
					return nil, 0, bad("global header %s", pycompat.Repr(key))
				}
			}
			continue
		}
		if header.Name == "pax_global_header" {
			continue
		}
		// Go keeps the trailing slash of a folder; Python drops it.
		p := parts(header.Name)
		if len(p) == 0 || strings.HasPrefix(header.Name, "/") || slices.Contains(p, "..") ||
			strings.ContainsRune(header.Name, 0) {
			return nil, 0, bad("bad path %s", pycompat.Repr(header.Name))
		}
		if top == "" {
			top = p[0]
		}
		if p[0] != top {
			return nil, 0, exits.Fail(exits.CheckFailed, "in/base.tar: more than one top folder")
		}
		if len(p) == 1 {
			continue
		}
		if slices.ContainsFunc(p[1:], isGitName) {
			return nil, 0, bad("Git folder %s", pycompat.Repr(header.Name))
		}
		switch header.Typeflag {
		case tar.TypeReg, tar.TypeDir, tar.TypeSymlink, tar.TypeCont, tar.TypeGNUSparse:
		default:
			return nil, 0, bad("unsupported entry %s", pycompat.Repr(header.Name))
		}
		count++
		total += max(header.Size, 0)
		if count > maxFiles || total > maxBytes {
			return nil, 0, bad("too large")
		}
		members = append(members, member{name: strings.Join(p[1:], "/"), link: header.Linkname,
			kind: header.Typeflag, mode: fs.FileMode(header.Mode), size: header.Size})
	}
}

// inside resolves target, relative to the export root, through the links that
// exist now. Parts that are missing count as plain folders, as Python's
// realpath does. It says whether the result stays in the export.
func inside(root *os.Root, target string) bool {
	todo := strings.Split(target, "/")
	var done []string
	for hops := 0; len(todo) > 0; {
		part := todo[0]
		todo = todo[1:]
		switch part {
		case "", ".":
			continue
		case "..":
			if len(done) == 0 {
				return false
			}
			done = done[:len(done)-1]
			continue
		}
		name := path.Join(append(slices.Clone(done), part)...)
		link, err := root.Readlink(name)
		if err != nil {
			done = append(done, part)
			continue
		}
		if path.IsAbs(link) {
			return false
		}
		if hops++; hops > maxLinks {
			return true // a loop: nothing can be read through it
		}
		todo = append(strings.Split(link, "/"), todo...)
	}
	return true
}

// Unpack unpacks a GitHub tarball into dest, dropping its one top folder. It
// returns the number of entries. It refuses absolute paths, `..`, links that
// leave the export, device files and anything outside the top folder.
func Unpack(tarPath, dest string) (int, error) {
	file, err := os.Open(tarPath)
	if err != nil {
		return 0, exits.Fail(exits.Crash, "cannot read %s: %s", tarPath, err)
	}
	defer file.Close()
	members, count, err := list(file)
	if err != nil {
		return 0, err
	}
	// No entry may sit below a symlink, so nothing is written through one.
	links := map[string]bool{}
	for _, m := range members {
		if m.kind == tar.TypeSymlink {
			links[m.name] = true
		}
	}
	for _, m := range members {
		for dir := path.Dir(m.name); dir != "."; dir = path.Dir(dir) {
			if links[dir] {
				return 0, bad("%s sits below a symlink", pycompat.Repr(m.name))
			}
		}
	}
	// os.Root refuses every write that would leave dest, also on file systems
	// that ignore case.
	root, err := os.OpenRoot(dest)
	if err != nil {
		return 0, err
	}
	defer root.Close()
	if _, err := file.Seek(0, io.SeekStart); err != nil {
		return 0, err
	}
	if err := write(root, file, members); err != nil {
		return 0, err
	}
	// Every link must resolve inside the export, so nothing reads through one.
	names := make([]string, 0, len(links))
	for name := range links {
		names = append(names, name)
	}
	slices.Sort(names)
	for _, name := range names {
		if !inside(root, name) {
			return 0, bad("link %s leaves the export", pycompat.Repr(name))
		}
	}
	return count, nil
}

// write extracts the listed members, in their order.
func write(root *os.Root, file io.Reader, members []member) error {
	reader := tar.NewReader(file)
	for _, m := range members {
		// Skip the headers that list left out.
		for {
			header, err := reader.Next()
			if err != nil {
				return bad("%s", err)
			}
			p := parts(header.Name)
			if header.Typeflag != tar.TypeXGlobalHeader && header.Name != "pax_global_header" && len(p) > 1 {
				break
			}
		}
		name := filepath.FromSlash(m.name)
		if dir := filepath.Dir(name); dir != "." {
			if err := root.MkdirAll(dir, 0o777); err != nil {
				return bad("%s", err)
			}
		}
		old, err := root.Lstat(name)
		exists := err == nil
		// A second entry of one name may replace a file, never a link or a folder.
		if exists && !(m.kind == tar.TypeDir && old.IsDir()) && !(old.Mode().IsRegular() && m.kind != tar.TypeDir) {
			return bad("%s comes twice", pycompat.Repr(m.name))
		}
		switch m.kind {
		case tar.TypeDir:
			if !exists {
				if err := root.Mkdir(name, 0o777); err != nil {
					return bad("%s", err)
				}
			}
		case tar.TypeSymlink:
			if path.IsAbs(m.link) || strings.ContainsRune(m.link, 0) {
				return bad("%s is a link to an absolute path", pycompat.Repr(m.name))
			}
			// Python's `data` filter stores the normalized target.
			target := path.Clean(m.link)
			if !inside(root, path.Dir(m.name)+"/"+target) {
				return bad("link %s leaves the export", pycompat.Repr(m.name))
			}
			if exists {
				if err := root.Remove(name); err != nil {
					return bad("%s", err)
				}
			}
			if err := root.Symlink(target, name); err != nil {
				return bad("%s", err)
			}
		default:
			// The `data` filter: no special bits, no write for others, exec
			// only when the owner may, and the owner reads and writes.
			mode := m.mode & 0o755
			if mode&0o100 == 0 {
				mode &^= 0o111
			}
			mode |= 0o600
			out, err := root.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o600)
			if err != nil {
				return bad("%s", err)
			}
			_, err = io.Copy(out, reader)
			if err := errors.Join(err, out.Chmod(mode), out.Close()); err != nil {
				return bad("%s", err)
			}
		}
	}
	return nil
}
