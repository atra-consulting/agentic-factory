package patch

import (
	"strings"
	"testing"
)

const head = "diff --git a/a.txt b/a.txt\nnew file mode 100644\n--- /dev/null\n+++ b/a.txt\n"

func TestParseReadsAnAddedFile(t *testing.T) {
	got, err := Parse([]byte(head + "@@ -0,0 +1,2 @@\n+one\n+--- two\n"))
	if err != nil || len(got) != 1 {
		t.Fatal(got, err)
	}
	ch := got[0]
	if ch.Path != "a.txt" || ch.Status != "added" || ch.NewMode != "100644" || strings.Join(ch.Added, ",") != "one,--- two" {
		t.Errorf("got %+v", ch)
	}
}

func TestParseRefuses(t *testing.T) {
	for text, want := range map[string]string{
		"x\n": "expected a diff header",
		head + "@@ -0,0 +1,2 @@\n+a\n" + noNewline + "\n+b\n":              "not the last one",
		head + "@@ -0,0 +1 @@\n+a\n" + noNewline + "\n" + noNewline + "\n": "expected a diff header",
		head + "@@ -0,0 +1 @@\n" + noNewline + "\n+a\n":                    "bad hunk line",
		head + "@@ -0,0 +1 @@\n+a\n" + noNewline + "\n@@ -9 +9 @@\n":       "after the end of the file",
		head + "@@ -0,0 +1,\u0661 @@\n+a\n":                                "bad hunk header",
		"diff --git a/t \"b/t\" b/t \"b/t\"\n":                             "quoted path",
		head + "@@ -0,0 +1 @@\n+one":                                       "does not end with a newline",
		head + "@@ -0,0 +1,2 @@\n+one\n":                                   "hunk ends early",
		head + "@@ -0,0 +1,99999999999999999999999 @@\n+one\n":             "hunk ends early",
		head + "@@ -0,0 +1,0 @@\n+one\n":                                   "expected a diff header",
		head + "@@ -0,0 +1 @@\n one\n":                                     "hunk counts do not match",
		"diff --git a/a b/b\n":                                             "names two paths",
		"diff --git \"a/a\" \"b/a\"\n":                                     "quoted path",
		"diff --git a/a b/a\n":                                             "no mode for a changed file",
		"diff --git a/a b/a\nrename from x\n":                              "unexpected header line",
		"diff --git a/a b/a\nold mode 100644\nnew mode 100644\n":           "a change with no content",
		"diff --git a/a b/a\nnew file mode 100644\ndiff --git a/a b/a\n":   "changed twice",
		"\xff": "not UTF-8",
	} {
		if _, err := Parse([]byte(text)); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%q: got %v, want %q", text, err, want)
		}
	}
}

func TestParseRefusesAControlCharacterInAPath(t *testing.T) {
	for _, c := range []string{"\t", "\r", "\x0b", "\x7f", "\u0085"} {
		data := "diff --git a/x" + c + "y b/x" + c + "y\nnew file mode 100644\n"
		if _, err := Parse([]byte(data)); err == nil || !strings.HasPrefix(err.Error(), "control character in path ") {
			t.Errorf("%q: got %v", c, err)
		}
	}
}
