package export

import (
	"archive/tar"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
)

func archive(t *testing.T, headers ...tar.Header) string {
	t.Helper()
	name := filepath.Join(t.TempDir(), "b.tar")
	file, err := os.Create(name)
	if err != nil {
		t.Fatal(err)
	}
	w := tar.NewWriter(file)
	for _, h := range headers {
		if h.Typeflag == 0 {
			h.Typeflag = tar.TypeReg
		}
		if err := w.WriteHeader(&h); err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write(make([]byte, h.Size)); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Close(); err != nil || file.Close() != nil {
		t.Fatal(err)
	}
	return name
}

func link(name, target string) tar.Header {
	return tar.Header{Name: "top/" + name, Linkname: target, Typeflag: tar.TypeSymlink}
}

func TestUnpack(t *testing.T) {
	name := archive(t, tar.Header{Name: "top/", Typeflag: tar.TypeDir, Mode: 0o755},
		tar.Header{Name: "top/src/a", Size: 2, Mode: 0o4777}, tar.Header{Name: "top/./b", Mode: 0o411},
		link("l", "./src/a"))
	dest := t.TempDir()
	count, err := Unpack(name, dest)
	if err != nil || count != 3 {
		t.Fatal(count, err)
	}
	for path, want := range map[string]fs.FileMode{"src/a": 0o755, "b": 0o600} {
		info, err := os.Stat(filepath.Join(dest, path))
		if err != nil || info.Mode() != want {
			t.Errorf("%s: %v, %v", path, info.Mode(), err)
		}
	}
	if target, _ := os.Readlink(filepath.Join(dest, "l")); target != "src/a" {
		t.Errorf("link target %q", target)
	}
}

// No archive may write outside the export, also where names differ in case.
func TestUnpackRefuses(t *testing.T) {
	outside := t.TempDir()
	for name, headers := range map[string][]tar.Header{
		"dotdot":             {{Name: "top/../x"}},
		"absolute":           {{Name: "/etc/x"}},
		"two tops":           {{Name: "top/a"}, {Name: "other/x"}},
		"link out":           {link("l", "../..")},
		"absolute link":      {link("l", outside)},
		"below a link":       {link("l", "."), {Name: "top/l/x"}},
		"other case":         {link("l", outside), {Name: "top/L/x"}},
		"link to the parent": {link("d/l", "../../x")},
		"global path":        {{Typeflag: tar.TypeXGlobalHeader, Name: "g", PAXRecords: map[string]string{"path": "top/e"}}},
		"file over a link":   {{Name: "top/f"}, link("l", "f"), {Name: "top/l"}},
		"hard link":          {{Name: "top/a"}, {Name: "top/h", Linkname: "top/a", Typeflag: tar.TypeLink}},
		"fifo":               {{Name: "top/p", Typeflag: tar.TypeFifo}},
		"device":             {{Name: "top/dev", Typeflag: tar.TypeChar}},
	} {
		parent := t.TempDir()
		dest := filepath.Join(parent, "export")
		if err := os.Mkdir(dest, 0o777); err != nil {
			t.Fatal(err)
		}
		if _, err := Unpack(archive(t, headers...), dest); err == nil {
			t.Errorf("%s: unpacked", name)
		}
		if entries, _ := os.ReadDir(parent); len(entries) != 1 {
			t.Errorf("%s: wrote outside the export", name)
		}
		if entries, _ := os.ReadDir(outside); len(entries) != 0 {
			t.Errorf("%s: wrote through a link", name)
		}
	}
}

// A rule that reads file content must see what was left out.
func TestReadFilesNamesLinksAndOversizedFiles(t *testing.T) {
	name := archive(t, tar.Header{Name: "top/a.txt", Size: 1},
		tar.Header{Name: "top/.claude/settings.json", Size: MaxFile + 1},
		link(".claude/settings.local.json", "../a.txt"))
	files, skipped, links, err := ReadFiles(name)
	if err != nil || len(files) != 1 || files[0].Name != "a.txt" {
		t.Fatal(files, err)
	}
	if want := []string{".claude/settings.json", ".claude/settings.local.json"}; !slices.Equal(skipped, want) {
		t.Errorf("skipped %v", skipped)
	}
	if want := []string{".claude/settings.local.json"}; !slices.Equal(links, want) {
		t.Errorf("links %v", links)
	}
}

// A chain of links: the unpack refuses it, or every link resolves inside.
func TestUnpackLinkChainStaysInside(t *testing.T) {
	dest := t.TempDir()
	if _, err := Unpack(archive(t, tar.Header{Name: "top/a"}, link("top", "."), link("evil", "top/..")), dest); err != nil {
		return
	}
	root, err := filepath.EvalSymlinks(dest)
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"a", "top", "evil"} {
		real, err := filepath.EvalSymlinks(filepath.Join(dest, name))
		if err != nil || (real != root && !strings.HasPrefix(real, root+string(filepath.Separator))) {
			t.Errorf("%s resolves to %s, %v", name, real, err)
		}
	}
}

// The size caps of an export. The names come from the headers alone.
func TestUnpackRefusesTooMuch(t *testing.T) {
	// One entry that claims more than the cap. Its content is never written.
	huge := filepath.Join(t.TempDir(), "huge.tar")
	file, err := os.Create(huge)
	if err != nil {
		t.Fatal(err)
	}
	if err := tar.NewWriter(file).WriteHeader(&tar.Header{Name: "top/big", Size: maxBytes + 1, Mode: 0o644,
		Typeflag: tar.TypeReg}); err != nil || file.Close() != nil {
		t.Fatal(err)
	}
	if _, err := Unpack(huge, filepath.Join(t.TempDir(), "out")); err == nil || !strings.Contains(err.Error(), "too large") {
		t.Error("bytes:", err)
	}

	many := make([]tar.Header, maxFiles+1)
	for i := range many {
		many[i] = tar.Header{Name: "top/f" + strconv.Itoa(i)}
	}
	if _, err := Unpack(archive(t, many...), filepath.Join(t.TempDir(), "out")); err == nil ||
		!strings.Contains(err.Error(), "too large") {
		t.Error("files:", err)
	}
}
