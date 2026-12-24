package strictjson

import (
	"strings"
	"testing"
)

// Carried over from tests/test_runfiles_env_dod.py.
func TestParseRefuses(t *testing.T) {
	for _, text := range []string{
		`{"a": 1, "a": 2}`, `{"a": NaN}`, `{"a": ` + strings.Repeat("9", 5000) + "}",
		strings.Repeat("[", 100000), `{"a": 1e400}`, `{"\ud800": 1}`, `{"a": }`,
	} {
		if _, err := Parse(text); err == nil {
			t.Errorf("accepted %.20q", text)
		}
	}
}

// The expected texts come from Python's json.dumps.
func TestDumps(t *testing.T) {
	v, err := Parse(`{"b": [1.0, -0, 1e16, 1.5e-7, -0.0, 100.0, 12345678901234567890, [], {}], "a": "é\u0001\u007f😀"}`)
	if err != nil {
		t.Fatal(err)
	}
	for style, want := range map[Style]string{
		{}: `{"b": [1.0, 0, 1e+16, 1.5e-07, -0.0, 100.0, 12345678901234567890, [], {}], "a": "é\u0001` + "\x7f" + `😀"}`,
		{ASCII: true}: `{"b": [1.0, 0, 1e+16, 1.5e-07, -0.0, 100.0, 12345678901234567890, [], {}], ` +
			`"a": "\u00e9\u0001\u007f\ud83d\ude00"}`,
	} {
		if got := Dumps(v, style); got != want {
			t.Errorf("%+v:\n got %s\nwant %s", style, got, want)
		}
	}
}
