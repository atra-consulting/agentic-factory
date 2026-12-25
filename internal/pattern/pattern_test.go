package pattern

// Carried over from tests/test_regexsubset.py. The reasons must match
// factory/regexsubset.py word for word (ADR-0038).

import (
	"strings"
	"testing"

	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/shipped"
)

func reason(why string) string {
	return "regex uses " + why + "; Go and Python do not both read it the same way"
}

func compile(t *testing.T, p string, ignoreCase bool) *Regex {
	t.Helper()
	r, why := Compile(p, ignoreCase)
	if why != "" {
		t.Fatalf("Compile(%q): %s", p, why)
	}
	return r
}

func TestProblemAccepts(t *testing.T) {
	for _, p := range []string{
		"", `^[0-9]+$`, `^AH-[0-9]{1,6}$`, `(?:a|b)+?`, `[^]a-z-]`, `[]a]`, `\.\x41\ \n\r\t\f\v`, `[\]\x41]`,
		`(a{10}){100}`, `a{1000}`, `a{2,}`, `a{0}`, `a\{`, `[{}]`, `a$|b`, `(a$)`, `((a$))|b`, `[$]a`, `\$a`,
		// A `]` right after `[` or `[^` is a member of the class.
		`[]**]`, `[^]a**]`, `\x4A\x4a`, `\~`,
		`(a$|b)`, "(a$|(b|c)[)]\\))|d", `[ıx]`, `[İ-]`, `[a-z-İ]`, `[a-c-ı]`, `[\x41-\x5a]`, `[Ā-į]`, `[Ĳ-ſ]`,
		ShippedLookahead, ShippedLookahead + `(a|b)`, ShippedLookahead + `[|]`, ShippedLookahead + `\|`,
	} {
		if why := Problem(p); why != "" {
			t.Errorf("Problem(%q) = %q, want none", p, why)
		}
	}
}

func TestProblemRejects(t *testing.T) {
	const (
		onlyNonCapture = " (only `(?:` is allowed)"
		badBrace       = "`{` that is not a repeat such as {2}, {2,} or {2,5} (write `\\{`)"
		tooMany        = "a repeat count over 1000"
		twice          = "a repeat of a repeat"
		dollar         = "`$` with more after it (write it last in the pattern, group or branch)"
		innerClass     = "`[` inside a class (write `\\[`)"
		topBar         = "`|` outside a group next to the archive lookahead"
		dotRange       = "a class range that holds İ or ı (write the letters one by one)"
	)
	for _, c := range []struct{ pattern, why string }{
		// Class and anchor escapes.
		{`\d`, "the escape `\\d`"}, {`\D`, "the escape `\\D`"}, {`\w+`, "the escape `\\w`"},
		{`\s`, "the escape `\\s`"}, {`\bx`, "the escape `\\b`"}, {`\B`, "the escape `\\B`"},
		{`\A`, "the escape `\\A`"}, {`\z`, "the escape `\\z`"}, {`\Z`, "the escape `\\Z`"},
		{`\pL`, "the escape `\\p`"}, {`\0`, "the escape `\\0`"}, {`\a`, "the escape `\\a`"},
		{`\é`, "the escape `\\é`"}, {`[\d]`, "the escape `\\d`"}, {`\x4`, "the escape `\\x`"},
		{`\xzz`, "the escape `\\x`"}, {`\x{41}`, "the escape `\\x`"}, {`a\`, "the escape `\\`"},
		{`[\`, "the escape `\\`"},
		{`\x4z`, "the escape `\\x`"}, {"\\\x01", "the escape `\\\x01`"},
		// A closed class does not hide what follows it.
		{`[a]\d`, "the escape `\\d`"}, {`[a]**`, twice},
		// Backreferences.
		{`(a)\k`, "the escape `\\k`"},
		{`(a)\1`, "the escape `\\1`"}, {`(?P<x>a)\k<x>`, "`(?P`" + onlyNonCapture},
		// Lookaround, named groups, inline flags, atomic groups.
		{`(?=a)`, "`(?=`" + onlyNonCapture}, {`(?!a)`, "`(?!`" + onlyNonCapture},
		{`(?<=a)`, "`(?<`" + onlyNonCapture}, {`(?<!a)`, "`(?<`" + onlyNonCapture},
		{`(?P<x>a)`, "`(?P`" + onlyNonCapture}, {`(?<x>a)`, "`(?<`" + onlyNonCapture},
		{`(?i)a`, "`(?i`" + onlyNonCapture}, {`(?s:a)`, "`(?s`" + onlyNonCapture},
		{`(?>a)`, "`(?>`" + onlyNonCapture}, {`(?#c)`, "`(?#`" + onlyNonCapture},
		{`x(?!archive/)`, "`(?!`" + onlyNonCapture},
		// Repeats.
		{`a{,3}`, badBrace}, {`a{01}`, badBrace}, {`a{`, badBrace}, {`a{x}`, badBrace},
		{`a{ 2}`, badBrace}, {`a{1000000000}`, badBrace},
		{`a{1001}`, tooMany}, {`a{1,1001}`, tooMany}, {`a{1001,}`, tooMany},
		{`(a{100}){100}`, tooMany}, {`(a{100}b){11}`, tooMany}, {`((a{10}){10}){11}`, tooMany}, {`(?:b|a{100}){11}`, tooMany},
		{`a**`, twice}, {`a*?+`, twice}, {`a*??`, twice}, {`a+*`, twice}, {`a?{2}`, twice}, {`a{2}{2}`, twice},
		{`a*+`, "a possessive repeat"}, {`a++`, "a possessive repeat"}, {`x{2}+`, "a possessive repeat"},
		{`*a`, "`*` with nothing to repeat"}, {`^*`, "`*` with nothing to repeat"},
		{`a|+`, "`+` with nothing to repeat"}, {`(?:?)`, "`?` with nothing to repeat"},
		{`^{2}`, "`{` with nothing to repeat"},
		// Set operations and nested classes.
		{`[[:alpha:]]`, innerClass}, {`[a[b]`, innerClass},
		{`[a&&b]`, "`&&` inside a class"}, {`[a--b]`, "`--` inside a class"},
		{`[a~~b]`, "`~~` inside a class"}, {`[a||b]`, "`||` inside a class"},
		// `$` in the middle.
		{`$^`, dollar}, {`a$b`, dollar}, {`(a$)c`, dollar}, {`a$$`, dollar},
		// Issue #64 (ADR-0043).
		{`(a$|b)\n`, dollar}, {`a(?:$|/)\n`, dollar}, {`(a$|b)c`, dollar}, {`(a$|b)+`, dollar}, {`(a$)?`, dollar},
		{`((a$)|b)c`, dollar}, {`(a$|(b|c))d`, dollar},
		{`[ı-ʒ]`, dotRange}, {`^[İ-ʒ]$`, dotRange}, {`^[Ā-ſ]$`, dotRange}, {`[^Ā-ſ]`, dotRange},
		{`[\x41-ʒ]`, dotRange}, {`[]-ʒ]`, dotRange}, {`^[ı-z]$`, dotRange}, {`[İ-z]`, dotRange},
		// The one lookahead: only as shipped.
		{ShippedLookahead + "?", "a repeat of the archive lookahead"},
		{ShippedLookahead + "*", "a repeat of the archive lookahead"},
		{ShippedLookahead + "+", "a repeat of the archive lookahead"},
		{ShippedLookahead + "{2}", "a repeat of the archive lookahead"},
		{ShippedLookahead + "a|b", topBar},
		{ShippedLookahead + "(a)|b", topBar},
		{"x" + ShippedLookahead, "`(?!`" + onlyNonCapture},
		{ShippedLookahead + `(?!x)`, "`(?!`" + onlyNonCapture},
		{"^openspec/changes/(?!other/)", "`(?!`" + onlyNonCapture},
	} {
		if got := Problem(c.pattern); got != reason(c.why) {
			t.Errorf("Problem(%q) = %q, want %q", c.pattern, got, reason(c.why))
		}
		if r, got := Compile(c.pattern, false); r != nil || got != reason(c.why) {
			t.Errorf("Compile(%q) = %v, %q, want no regex", c.pattern, r, got)
		}
	}
}

func TestShippedPatternsCompile(t *testing.T) {
	block := shipped.Block("openspec")
	all := append([]string{block.Value("spec_change_re").(string)}, shipped.ProtectedPaths...)
	for _, key := range []string{"doc_paths", "spec_files", "plan_files"} {
		for _, p := range block.Value(key).([]any) {
			all = append(all, p.(string))
		}
	}
	for _, p := range all {
		compile(t, p, true)
	}
}

func TestCompileRefuses(t *testing.T) {
	for _, p := range []string{strings.Repeat("a", 1001), "(", "a)", "[", "[z-a]", "a{3,2}"} {
		if r, why := Compile(p, false); r != nil || why == "" {
			t.Errorf("Compile(%q) = %v, %q, want a problem", p, r, why)
		}
	}
	// The limit counts characters, not bytes.
	compile(t, strings.Repeat("é", 1000), false)
}

func TestMatching(t *testing.T) {
	for _, c := range []struct {
		pattern      string
		ignoreCase   bool
		text         string
		search, full bool
	}{
		{`b`, false, "abc", true, false},
		{`abc`, false, "abc", true, true},
		{`a|b`, false, "ab", true, false},
		{`abc`, false, "ABC", false, false},
		{`abc`, true, "ABC", true, true},
		// Python's `$` also matches before one last newline.
		{`a$`, false, "a\n", true, false},
		{`a$`, false, "a\n\n", false, false},
		{`a$`, false, "a\nb", false, false},
		{`(a$)|b$`, false, "b\n", true, false},
		{`a[$]`, false, "a$", true, true},
		{`a\$`, false, "a$", true, true},
		// Only a newline: no other space may follow.
		{`a$`, false, "a ", false, false},
		{`a$`, false, "a\r", false, false},
		// Python's IGNORECASE: İ and ı match i.
		{`^ci$`, true, "cİ", true, true},
		{`^ci$`, true, "cı", true, true},
		{`^ci$`, false, "cı", false, false},
		{`^cİ$`, true, "ci", true, true},
		// Case folds that Python and Go share (path rules ignore case).
		{`^s$`, true, "\u017f", true, true},
		{`^k$`, true, "\u212a", true, true},
		{`^\x41$`, true, "a", true, true},
		// `.` does not match a newline; a negated class does.
		{`a.`, false, "a\n", false, false},
		{`a.`, false, "a\r", true, true},
		{`a[^b]`, false, "a\n", true, true},
		// The archive lookahead.
		{ShippedLookahead, true, "openspec/changes/arch\u0130ve/a", false, false},
		{ShippedLookahead, true, "openspec/changes/arch\u0131ve/a", false, false},
		{ShippedLookahead, false, "openspec/changes/x/a", true, false},
		{ShippedLookahead, false, "openspec/changes/archived/a", true, false},
		// Only the archive folder at the start of the path is excluded.
		{ShippedLookahead, false, "openspec/changes/x/openspec/changes/archive/a", true, false},
		{ShippedLookahead, false, "openspec/changes/archive/a", false, false},
		{ShippedLookahead, false, "openspec/changes/Archive/a", true, false},
		{ShippedLookahead, true, "openspec/changes/Archive/a", false, false},
		{ShippedLookahead + ".*", false, "openspec/changes/x", true, true},
		{ShippedLookahead + ".*", false, "openspec/changes/archive/x", false, false},
	} {
		r := compile(t, c.pattern, c.ignoreCase)
		if got := r.Search(c.text); got != c.search {
			t.Errorf("%q Search(%q) = %v", c.pattern, c.text, got)
		}
		if got := r.FullMatch(c.text); got != c.full {
			t.Errorf("%q FullMatch(%q) = %v", c.pattern, c.text, got)
		}
	}
}

func TestGroups(t *testing.T) {
	if got := compile(t, `(a)(?:b)((c))`, false).Groups; got != 3 {
		t.Errorf("Groups = %d, want 3", got)
	}
}

func TestMatchesAny(t *testing.T) {
	patterns := []*Regex{compile(t, `^\.github/`, true), compile(t, `(^|/)claude\.md$`, true)}
	for path, want := range map[string]bool{
		".github/x": true, ".GitHub/x": true, "a/CLAUDE.md": true,
		"\uff0egithub/a": true, // full-width dot
		"\uff41/\uff43\uff4c\uff41\uff55\uff44\uff45.md": true, // full-width letters
		"\u017frc/claude.md":                             true,
		"claude.mdx":                                     false, "src/a.go": false,
	} {
		if got := MatchesAny(path, patterns); got != want {
			t.Errorf("MatchesAny(%q) = %v", path, got)
		}
	}
	if MatchesAny(".github/x", nil) {
		t.Error("no patterns must match nothing")
	}
}

// The archive folder stays excluded after NFKC.
func TestMatchesAnyArchive(t *testing.T) {
	patterns := []*Regex{compile(t, ShippedLookahead, true)}
	if MatchesAny("openspec/changes/\uff41\uff52\uff43\uff48\uff49\uff56\uff45/a", patterns) {
		t.Error("a full-width archive folder must stay excluded")
	}
}

func TestIsSafeRelative(t *testing.T) {
	for _, p := range []string{"a", "a/b", "..a", "a..", ".github/x",
		"\uff0e\uff0e/a", "a\uff0f.."} {
		if !IsSafeRelative(p) {
			t.Errorf("IsSafeRelative(%q) = false", p)
		}
	}
	for _, p := range []string{"", "/", "/a", "a/", "a//b", ".", "..", "./a", "../a", "a/..", "a/./b",
		`a\b`, "a\x00"} {
		if IsSafeRelative(p) {
			t.Errorf("IsSafeRelative(%q) = true", p)
		}
	}
}
