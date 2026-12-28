package pycompat

import (
	"slices"
	"strings"
	"testing"
)

// The wanted values come from Python (difflib, fnmatch, str, pathlib).
// tests/blackbox/test_setup_parity.py compares many more.

func TestUnifiedDiff(t *testing.T) {
	old := SplitLinesKeep("a\nb\nc\nd\ne\nf\ng\nh\ni\n")
	got := strings.Join(UnifiedDiff(old, SplitLinesKeep("a\nB\nc\nd\ne\nf\ng\nh\ni"), "a/x", "b/x"), "")
	want := "--- a/x\n+++ b/x\n@@ -1,9 +1,9 @@\n a\n-b\n+B\n c\n d\n e\n f\n g\n h\n-i\n+i"
	if got != want {
		t.Errorf("%q", got)
	}
	if got := strings.Join(UnifiedDiff(nil, []string{"x\n"}, "a/x", "b/x"), ""); got != "--- a/x\n+++ b/x\n@@ -0,0 +1 @@\n+x\n" {
		t.Errorf("%q", got)
	}
	if got := strings.Join(UnifiedDiff(old, old, "a/x", "b/x"), ""); got != "" {
		t.Errorf("%q", got)
	}
}

func TestFnMatch(t *testing.T) {
	for _, c := range []struct {
		name, pattern string
		want          bool
	}{{"a/b/c.py", "*.py", true}, {"ab", "a?", true}, {"a", "[!a]", false}, {"b", "[!a]", true}, {"[", "[", true},
		{"a[x]", "a[x]", false}, {"ax", "a[x]", true}, {"m", "[a-z]", true}, {"-", "[a-]", true}, {"a", "[z-a]", false},
		{"q", "[!z-a]", true}, {"]", "[]]", true}, {`\`, `[\]`, true}, {"", "*", true}, {"ab", "*b*", true}} {
		if got := FnMatch(c.name, c.pattern); got != c.want {
			t.Errorf("%q %q: %v", c.name, c.pattern, got)
		}
	}
}

func TestTextRules(t *testing.T) {
	if got := SplitLinesKeep("a\r\nb\rc\u2028d"); !slices.Equal(got, []string{"a\r\n", "b\r", "c\u2028", "d"}) {
		t.Errorf("%q", got)
	}
	if got := Newlines("a\r\nb\rc"); got != "a\nb\nc" {
		t.Errorf("%q", got)
	}
	if got := DecodeReplace([]byte("a\xe2\x82b\xff")); got != "a\ufffdb\ufffd" {
		t.Errorf("%q", got)
	}
	if got := LowerFull("ΟΔΟΣ"); got != "οδος" {
		t.Errorf("%q", got)
	}
	if ComparePaths("\xff", "\uf000") >= 0 { // the surrogate sorts first
		t.Error("order")
	}
	for _, c := range [][3]string{{".", "a", "a"}, {"a/./b//", "../c", "a/b/../c"}, {"/r", ".git", "/r/.git"}, {"", ".", "."}} {
		if got := PathJoin(c[0], c[1]); got != c[2] {
			t.Errorf("%v: %q", c, got)
		}
	}
}
