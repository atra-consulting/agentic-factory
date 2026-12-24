package pycompat

import (
	"slices"
	"testing"
)

// The expected values come from Python: shlex.split, urllib.parse.quote with
// safe="", repr, str.splitlines, str.strip and str.casefold.

func TestShlexSplit(t *testing.T) {
	for in, want := range map[string][]string{
		"a 'b c' d": {"a", "b c", "d"}, `x "a\"b" \ y`: {"x", `a"b`, " y"}, "a#b c": {"a#b", "c"},
		"a''": {"a"}, "  ": {},
	} {
		got, err := ShlexSplit(in)
		if err != nil || !slices.Equal(got, want) {
			t.Errorf("%q: %q, %v", in, got, err)
		}
	}
	for in, want := range map[string]string{
		"a'": "No closing quotation", `a\`: "No escaped character", `"x`: "No closing quotation",
	} {
		if _, err := ShlexSplit(in); err == nil || err.Error() != want {
			t.Errorf("%q: %v", in, err)
		}
	}
}

func TestText(t *testing.T) {
	for in, want := range map[string]string{
		"a b,c/é": "a%20b%2Cc%2F%C3%A9", "A-z_0.9~": "A-z_0.9~", "-": "-", "%": "%25",
	} {
		if got := Quote(in); got != want {
			t.Errorf("Quote(%q) = %s", in, got)
		}
	}
	for in, want := range map[string]string{
		"a'b": `"a'b"`, `a'b"c`: `'a\'b"c'`, "x\n\t\\": `'x\n\t\\'`, "é\u00a0\u200b\x1c": `'é\xa0\u200b\x1c'`,
	} {
		if got := Repr(in); got != want {
			t.Errorf("Repr(%q) = %s, want %s", in, got, want)
		}
	}
	lines := SplitLines("a\rb\r\nc\vd\x1ce\u2028f")
	if !slices.Equal(lines, []string{"a", "b", "c", "d", "e", "f"}) {
		t.Errorf("SplitLines = %q", lines)
	}
	if got := Strip(" \x1c\u00a0x\u3000"); got != "x" {
		t.Errorf("Strip = %q", got)
	}
	if got := Casefold("ẞİ"); got != "ssi\u0307" {
		t.Errorf("Casefold = %q", got)
	}
}
