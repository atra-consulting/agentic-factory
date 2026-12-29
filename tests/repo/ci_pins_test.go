// Package repo checks the repo's own CI and its check script.
package repo

// The repo's own CI names every action by commit SHA (GH-54).

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

var (
	// The only accepted spelling: a plain `uses:` step with a full SHA and its version.
	pinned = regexp.MustCompile(`^\s*(?:- )?uses: ([A-Za-z0-9_./-]+)@([0-9a-f]{40}) # v\d+\.\d+\.\d+$`)
	// YAML has many spellings of a key: flow, quoted, explicit, anchored, tagged.
	// So every line that mentions `uses` must be the pinned one. A string escape
	// could hide the word, so escapes that can do that are refused too.
	mentions = regexp.MustCompile(`\buses\b`)
	hides    = regexp.MustCompile(`\\[xuU]|"[^"]*\\$`)
)

// lines splits at every character that may end a line in YAML.
func lines(text string) []string {
	return strings.FieldsFunc(text, func(r rune) bool { return strings.ContainsRune("\n\r\v\f\u001c\u001d\u001e\u0085\u2028\u2029", r) })
}

func unpinned(text string) []string {
	var out []string
	for _, line := range lines(text) {
		if !strings.HasPrefix(strings.TrimLeft(line, " \t"), "#") &&
			(hides.MatchString(line) || mentions.MatchString(line) && !pinned.MatchString(line)) {
			out = append(out, strings.TrimSpace(line))
		}
	}
	return out
}

// pins are the commits by which text names action.
func pins(text, action string) []string {
	var out []string
	for _, line := range lines(text) {
		if m := pinned.FindStringSubmatch(line); m != nil && m[1] == action && !slices.Contains(out, m[2]) {
			out = append(out, m[2])
		}
	}
	return out
}

// read takes a path from the repo root, or an absolute one.
func read(t *testing.T, path string) string {
	t.Helper()
	if !filepath.IsAbs(path) {
		path = filepath.Join("..", "..", path)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

func workflows(t *testing.T) []string {
	t.Helper()
	var out []string
	for _, pattern := range []string{"*.yml", "*.yaml"} {
		found, err := filepath.Glob(filepath.Join("..", "..", ".github", "workflows", pattern))
		if err != nil {
			t.Fatal(err)
		}
		for _, path := range found {
			out = append(out, filepath.Join(".github", "workflows", filepath.Base(path)))
		}
	}
	if len(out) == 0 {
		t.Fatal("no workflow found")
	}
	return out
}

func TestEveryActionIsPinned(t *testing.T) {
	for _, path := range workflows(t) {
		text := read(t, path)
		if bad := unpinned(text); len(bad) != 0 {
			t.Error(path, bad)
		}
		if !slices.ContainsFunc(lines(text), pinned.MatchString) {
			t.Error(path, "names no action")
		}
	}
}

func TestCheckoutIsTheShippedOne(t *testing.T) {
	shipped := pins(read(t, "internal/shipped/files/workflows/factory.yml"), "actions/checkout")
	if len(shipped) != 1 {
		t.Fatal(shipped)
	}
	for _, path := range workflows(t) {
		for _, sha := range pins(read(t, path), "actions/checkout") {
			if sha != shipped[0] {
				t.Error(path, sha)
			}
		}
	}
}

func TestThePinRuleRejects(t *testing.T) {
	sha := strings.Repeat("0", 40)
	for _, line := range []string{"      - uses: actions/checkout@v4", "      - uses: actions/checkout@" + sha,
		"      - uses: actions/checkout@0000000 # v4.0.0", "      - 'uses': a/b@" + sha + " # v1.0.0",
		"      - {uses: a/b@main}", "      - { name: x, uses: a/b@main }", "      - ? uses",
		"      - &x uses: a/b@main", "      - !!str uses: a/b@main", `      - "u\x73es": a/b@main`,
		`      - "\u0075ses": a/b@main`, `      - "us\`, "    steps: [uses: a/b@main]", "      - {? uses : a/b@main}",
		"      - {&k uses: a/b@main}"} {
		if got := unpinned(line); !slices.Equal(got, []string{strings.TrimSpace(line)}) {
			t.Errorf("%q: %v", line, got)
		}
	}
	// A line break other than \n still ends a comment.
	if got := unpinned("# a\ruses: a/b@main"); len(got) != 1 {
		t.Error(got)
	}
	for _, line := range []string{"# uses: a/b@main", "        uses: actions/checkout@" + sha + " # v7.0.1"} {
		if got := unpinned(line); len(got) != 0 {
			t.Errorf("%q: %v", line, got)
		}
	}
}
