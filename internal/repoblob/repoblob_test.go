package repoblob

import (
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"
)

// repo is a repo with two files in one folder.
func repo(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	git := func(args ...string) {
		t.Helper()
		command := exec.Command("git", args...)
		command.Dir = dir
		command.Env = []string{"PATH=" + os.Getenv("PATH"), "HOME=" + dir, "GIT_CONFIG_NOSYSTEM=1",
			"GIT_CONFIG_GLOBAL=" + os.DevNull, "GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@example.invalid",
			"GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@example.invalid"}
		if out, err := command.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v: %s", args, err, out)
		}
	}
	git("init", "-q", "-b", "main")
	if err := os.Mkdir(dir+"/d", 0o777); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"d/a", "d/b"} {
		if err := os.WriteFile(dir+"/"+name, []byte("x\n"), 0o666); err != nil {
			t.Fatal(err)
		}
	}
	git("add", "-A")
	git("-c", "commit.gpgsign=false", "commit", "-q", "-m", "c")
	return dir
}

func open(t *testing.T, dir string) (*Blobs, error) {
	t.Helper()
	return Open(dir, map[string]string{"PATH": os.Getenv("PATH")})
}

func TestIndexHoldsFoldersAndEntriesDoNot(t *testing.T) {
	blobs, err := open(t, repo(t))
	if err != nil {
		t.Fatal(err)
	}
	defer blobs.Close()
	if len(blobs.Entries) != 2 || len(blobs.Index) != 3 || blobs.Index["d"].Mode != "040000" {
		t.Fatalf("entries %v, index %v", blobs.Entries, blobs.Index)
	}
	if _, found, err := blobs.Read("d", MaxBlob); found || err != nil {
		t.Fatalf("a folder reads as a file: %v %v", found, err)
	}
}

func TestListingLimits(t *testing.T) {
	dir := repo(t)
	records, listing, limit := maxRecords, maxListing, listTime
	for _, c := range []struct {
		name           string
		records, bytes int
		time           time.Duration
		message        string
	}{
		{"records", 2, listing, limit, "more than 2 records"},
		{"bytes", records, 40, limit, "more than 40 bytes"},
		{"first crossed", 2, 10, limit, "more than 10 bytes"},
		{"time", records, listing, time.Nanosecond, "took more than 0 seconds"},
	} {
		t.Run(c.name, func(t *testing.T) {
			defer func() { maxRecords, maxListing, listTime = records, listing, limit }()
			maxRecords, maxListing, listTime = c.records, c.bytes, c.time
			temp := t.TempDir()
			t.Setenv("TMPDIR", temp)
			defer func() {
				if left, err := os.ReadDir(temp); err != nil || len(left) != 0 {
					t.Error("a stopped listing left a temp folder:", left, err)
				}
			}()
			blobs, err := open(t, dir)
			if err == nil {
				blobs.Close()
				t.Fatal("no limit")
			}
			if !strings.Contains(err.Error(), c.message) {
				t.Fatalf("got %q, want %q", err, c.message)
			}
		})
	}
}
