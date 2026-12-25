package export

import (
	"archive/tar"
	"io/fs"
	"os"
	"path/filepath"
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
