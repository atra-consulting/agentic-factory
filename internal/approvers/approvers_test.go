package approvers

// Same grammar and error texts as factory/approvers.py.

import (
	"reflect"
	"strings"
	"testing"
)

const (
	notString = "must be a string"
	twice     = "lists a user twice"
	badSpec   = "must be `group:<name>` or `users:<id>,<id>`, with no spaces"
)

func TestParse(t *testing.T) {
	for value, want := range map[string]Spec{
		"group:spec-approvers": {Group: "spec-approvers"},
		"group:org/team_1.x":   {Group: "org/team_1.x"},
		"users:1":              {Users: []string{"1"}},
		"users:a:b,c@d,e.f-g":  {Users: []string{"a:b", "c@d", "e.f-g"}},
		"users:alice,Alice":    {Users: []string{"alice", "Alice"}}, // exact match only
		"users:group:x":        {Users: []string{"group:x"}},
	} {
		got, err := Parse(value)
		if err != nil || !reflect.DeepEqual(got, want) {
			t.Errorf("Parse(%q) = %+v, %v, want %+v", value, got, err, want)
		}
	}
}

func TestParseRefuses(t *testing.T) {
	for _, c := range []struct {
		value any
		why   string
	}{
		{nil, notString},
		{true, notString},
		{1.0, notString},
		{[]any{"users:1"}, notString},
		{map[string]any{"group": "x"}, notString},
		{[]byte("users:1"), notString},
		{"users:1,1", twice},
		{"users:a,b,a", twice},
		{"", badSpec},
		{"everyone", badSpec},
		{"users", badSpec},
		{"users:", badSpec},
		{"group:", badSpec},
		{"team:x", badSpec},
		{"Users:1", badSpec},
		{"GROUP:x", badSpec},
		{"users:1, 2", badSpec},
		{"users: 1", badSpec},
		{" users:1", badSpec},
		{"users:1 ", badSpec},
		{"users:1\n", badSpec},
		{"group:x\n", badSpec},
		{"x\nusers:1", badSpec},
		{"users:1,", badSpec},
		{"users:,1", badSpec},
		{"users:1,,2", badSpec},
		{"users:1;2", badSpec},
		{"users:a/b", badSpec},
		{"users:*", badSpec},
		{"users:\u00e9", badSpec},
		{"group:*", badSpec},
		{"group:a:b", badSpec},
		{"group:a,b", badSpec},
		{"group:a@b", badSpec},
		{"group:a b", badSpec},
		{"group:t\u00e9am", badSpec},
		{"users:\uff11", badSpec},
		{"users:1\x00", badSpec},
	} {
		got, err := Parse(c.value)
		if err == nil || err.Error() != c.why {
			t.Errorf("Parse(%#v) error = %v, want %q", c.value, err, c.why)
		}
		if !reflect.DeepEqual(got, Spec{}) {
			t.Errorf("Parse(%#v) = %+v, want an empty spec", c.value, got)
		}
	}
}

// These specs say who may approve, so no other ASCII character may pass.
func TestParseCharacterSets(t *testing.T) {
	for c := rune(0); c < 128; c++ {
		if c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' {
			continue
		}
		for prefix, allowed := range map[string]string{"group:a": "._/-", "users:a": "._:@-,"} {
			value := prefix + string(c) + "b"
			if _, err := Parse(value); (err == nil) != strings.ContainsRune(allowed, c) {
				t.Errorf("Parse(%q) error = %v", value, err)
			}
		}
	}
}
