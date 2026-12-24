package dod

// Carried over from tests/test_runfiles_env_dod.py.

import (
	"slices"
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
