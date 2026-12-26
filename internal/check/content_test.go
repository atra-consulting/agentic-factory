package check

import (
	"slices"
	"testing"
)

func TestSchemes(t *testing.T) {
	for text, want := range map[string][]int{
		"see http://x":       {4},
		"see HTTP:\\\\x":     {4},
		"a: /x":              {0},
		"javascript:alert()": {0},
		"x.data:1":           {0},
		"JAVAſCRIPT:1":       {0},
		"note: fine":         nil,
		"1http://x":          nil,
		"-http://x":          nil,
		"Key:value":          nil,
		"a:b:/c":             {2},
		"\u212a://x":         {0},
		"K://x":              {0},
	} {
		if got := schemes(text); !slices.Equal(got, want) {
			t.Errorf("%q: got %v, want %v", text, got, want)
		}
	}
}

func TestURLAndWWW(t *testing.T) {
	for text, want := range map[string]bool{
		"http://x": true, ".http://x": true, "a+http://x": true, "éhttp://x": false, "http:// x": false,
		"http:///x": false, "1http://x": false, "1.http://x": true,
	} {
		if hasURL(text) != want {
			t.Errorf("hasURL(%q) is not %v", text, want)
		}
	}
	for text, want := range map[string]bool{"www.x": true, "a WWW.x": true, "éwww.x": false, "-www.x": true, "ww.x": false} {
		if hasWWW(text) != want {
			t.Errorf("hasWWW(%q) is not %v", text, want)
		}
	}
}

func TestHiddenContent(t *testing.T) {
	for _, text := range []string{"<a\nhref=x>", "<!x\n>", "> <div", "1. </p", "<İmg src=x>"} {
		if !hasSplitHTML(text) {
			t.Errorf("%q passes", text)
		}
	}
	for _, text := range []string{"a < b\nc > d", "x <=> y"} {
		if hasSplitHTML(text) {
			t.Errorf("%q fails", text)
		}
	}
	for r, want := range map[string]string{"a\u200bb": "U+200B", "a\u00adb": "U+00AD", "a\U000e0001": "U+E0001", "a\tb": ""} {
		if got := badChar(r); got != want {
			t.Errorf("%q: got %q", r, got)
		}
	}
}

func TestLoosens(t *testing.T) {
	const name = "a/.claude/settings.local.json"
	for data, want := range map[string]bool{
		`{}`: false, `{"a": NaN, "b": -Infinity, "c": 1e999}`: false, `{"a": "\ud800"}`: false,
		`{"a": "bypassPermissions", "a": ""}`: false, `{"a": "", "a": "x --DANGEROUSLY"}`: true,
		`{"permissions": {"defaultMode": "AcceptEdits"}}`: true, `{"a": [1,]}`: true, "\ufeff{}": true, "{": true,
	} {
		if got := Loosens(name, []byte(data), true); got != want {
			t.Errorf("%q: got %v", data, got)
		}
	}
	if !Loosens(".CLAUDE/SETTİNGS.json", nil, false) || Loosens("settings.json", nil, false) {
		t.Error("the name rule")
	}
}
