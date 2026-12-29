package dod

// Carried over from tests/test_runfiles_env_dod.py.

import (
	"slices"
	"strings"
	"testing"
)

func TestParse(t *testing.T) {
	lines, err := Parse("# Title\n\n- [auto] max-chars 300\n- [auto] has-heading \"Acceptance Criteria\"\n" +
		"- [review] Names no solution.\n")
	if err != nil {
		t.Fatal(err)
	}
	var kinds []string
	for _, l := range lines {
		kinds = append(kinds, l.Kind)
	}
	if !slices.Equal(kinds, []string{"auto", "auto", "review"}) ||
		!slices.Equal(lines[1].Args, []string{"Acceptance Criteria"}) {
		t.Error(lines)
	}
}

func TestParseRefuses(t *testing.T) {
	for _, bad := range []string{"- [auto] vibes\n", "- [auto] max-chars\n", "- [auto] max-chars -3\n",
		"- [auto] max-chars \u00b2\n", "plain text\n", "- [review]   \n", "# only a heading\n",
		"- [auto] has-heading \"open\n"} {
		if _, err := Parse(bad); err == nil {
			t.Errorf("accepted %q", bad)
		}
	}
}

// Carried over from tests/test_intake.py.
func TestEvaluateAuto(t *testing.T) {
	lines, err := Parse("- [auto] file-exists intent.md\n- [auto] one-sentence\n- [auto] max-chars 40\n" +
		"- [review] Names no solution.\n")
	if err != nil {
		t.Fatal(err)
	}
	heading, err := Parse("- [auto] has-heading Goal\n")
	if err != nil {
		t.Fatal(err)
	}
	present := []string{"intent.md"}
	for _, c := range []struct {
		lines    []Line
		text     string
		files    []string
		failures int
	}{
		{lines, "Save searches, so users find them.", present, 0},
		{lines, "One. Two.", present, 1},
		{lines, "No end mark", present, 1},
		{lines, "A.\n\nB.", nil, 2},
		{lines, strings.Repeat("x", 41) + ".", present, 1},
		{heading, "## Goal\nx", nil, 0},
		{heading, "Goal", nil, 1},
	} {
		if got := EvaluateAuto(c.lines, c.text, c.files); len(got) != c.failures {
			t.Errorf("%q: %v", c.text, got)
		}
	}
}
