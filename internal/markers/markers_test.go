package markers

// Carried over from tests/test_markers.py.

import (
	"crypto/sha256"
	"encoding/hex"
	"slices"
	"strings"
	"testing"
)

var (
	c40 = strings.Repeat("a", 40)
	h64 = strings.Repeat("b", 64)
)

func fields(pairs ...any) []Field {
	var out []Field
	for i := 0; i < len(pairs); i += 2 {
		name, value := pairs[i].(string), pairs[i+1]
		if at := slices.IndexFunc(out, func(f Field) bool { return f.Name == name }); at >= 0 {
			out[at].Value = value
		} else {
			out = append(out, Field{name, value})
		}
	}
	return out
}

func specFields(over ...any) []Field {
	return fields(append([]any{"key", "123", "phase", "spec", "run", "999", "runkey", "0123456789abcdef",
		"commit", c40, "base", c40, "framework", "openspec", "change", "t-123",
		"hash", h64, "assumes", []string{"A1", "A2"}, "source", "drafted"}, over...)...)
}

func format(t *testing.T, kind string, f []Field) string {
	t.Helper()
	line, err := Format(kind, f)
	if err != nil {
		t.Fatal(err)
	}
	return line
}

func parse(t *testing.T, line string) Marker {
	t.Helper()
	m, err := ParseLine(line)
	if err != nil {
		t.Fatal(err)
	}
	return m
}

func base(phase string, more ...any) []Field {
	return fields(append([]any{"key", "1", "phase", phase, "run", "1", "runkey", "0123456789abcdef"}, more...)...)
}

func TestRoundTrip(t *testing.T) {
	line := format(t, "spec", specFields())
	m := parse(t, line)
	if m.Kind != "spec" || !slices.Equal(m.Fields["assumes"].([]string), []string{"A1", "A2"}) ||
		!strings.HasPrefix(line, "FACTORY v1 kind=spec ") {
		t.Error(line, m)
	}
	line = format(t, "spec", specFields("assumes", []string{}))
	if !strings.Contains(line+" ", " assumes=- ") || len(parse(t, line).Fields["assumes"].([]string)) != 0 {
		t.Error("empty list is `-`:", line)
	}
	reasons := []string{"a b,c/é", "no goal, no why"}
	line = format(t, "assess", base("intent", "verdict", "not_ready", "reasons", reasons))
	if !strings.HasSuffix(line, " reasons=a%20b%2Cc%2F%C3%A9,no%20goal%2C%20no%20why") ||
		!slices.Equal(parse(t, line).Fields["reasons"].([]string), reasons) {
		t.Error("percent encoding:", line)
	}
	format(t, "build", base("build", "commit", c40, "plan", c40))
	format(t, "build", base("build", "commit", c40, "plan", c40, "pr", "17"))
	format(t, "stop", base("build", "reason", "check_failed"))
	local := fields("key", "1", "phase", "spec", "commit", c40)
	if parse(t, format(t, "local-spec", local)).IsBotKind() {
		t.Error("local-spec is a person's kind")
	}
}

func TestRefused(t *testing.T) {
	good := format(t, "spec", specFields())
	stop := format(t, "stop", base("spec", "reason", "crash"))
	lines := []string{
		strings.Replace(stop, "kind=stop", "kind=%73top", 1),
		strings.Replace(stop, "reason=crash", "reason=cr%61sh", 1),
		strings.Replace(format(t, "assess", base("intent", "verdict", "ready", "reasons", []string{"a b"})),
			"a%20b", "a%2fb", 1),
		strings.Replace(stop, "reason=crash", "reason=-", 1),
		"FACTORY v1 kind=gate2 key=A-1 phase=spec run=1 runkey=0123456789abcdef commit=" + c40 + " approver=- auto=-",
		strings.Replace(good, "change=t-123", "change=..%2F..%2Fetc", 1),
		strings.Replace(good, "change=t-123", "change=T-1", 1),
		strings.Replace(good, "key=123", "key=A%0A1", 1),
		strings.Replace(good, "v1", "v2", 1),
		strings.Replace(good, "kind=spec", "kind=approve", 1),
		strings.Replace(good, " source=drafted", "", 1),
		good + " extra=1",
		good + " source=ticket",
		strings.Replace(good, "commit="+c40, "commit=-", 1),
		" " + good,
		strings.Replace(good, " ", "  ", 1),
	}
	for _, bad := range []string{"t+123", "t/123", "t%zz", "", "t%ff"} {
		lines = append(lines, strings.Replace(good, "change=t-123", "change="+bad, 1))
	}
	for _, line := range lines {
		if _, err := ParseLine(line); err == nil {
			t.Errorf("accepted %q", line)
		}
	}
	for name, f := range map[string][]Field{
		"dash":      specFields("change", "-"),
		"commit":    specFields("commit", "abc"),
		"runkey":    specFields("runkey", "XYZ"),
		"source":    specFields("source", "copied"),
		"framework": specFields("framework", "kiro"),
		"phase":     specFields("phase", "deploy"),
	} {
		if _, err := Format("spec", f); err == nil {
			t.Error("formatted a bad", name)
		}
	}
	if _, err := Format("stop", base("build", "reason", "because%20I%20said%20so")); err == nil {
		t.Error("stop reasons come from a fixed list")
	}
	if _, err := Format("local-spec", fields("key", "1", "phase", "spec", "commit", c40, "run", "1")); err == nil {
		t.Error("a person's kind has no run")
	}
}

func TestExtract(t *testing.T) {
	line := format(t, "spec", specFields())
	for _, comment := range []string{"[AI] Spec ready.\n\nLinks...\n" + line + "\n\n", "text\r\n" + line + "\r\n"} {
		if m, err := Extract(comment); err != nil || m == nil || m.Kind != "spec" {
			t.Errorf("%q: %v, %v", comment, m, err)
		}
	}
	if m, err := Extract("[Human] looks good"); m != nil || err != nil {
		t.Error(m, err)
	}
	for _, comment := range []string{line + "\nmore text", line + "\n" + line, "text\n  " + line} {
		if _, err := Extract(comment); err == nil {
			t.Errorf("accepted %q", comment)
		}
	}
}

func hexSum(s string) string {
	h := sha256.Sum256([]byte(s))
	return hex.EncodeToString(h[:])
}

func TestHashes(t *testing.T) {
	if got := RunKey("123", "spec", "", c40); got != hexSum("123|spec|-|" + c40)[:16] {
		t.Error(got)
	}
	if got := RunKey("123", "intent", "IC_9", ""); got != hexSum("123|intent|IC_9|")[:16] {
		t.Error(got)
	}
	a := TicketHash("Title  ", "line one \r\nline two\t\r\n")
	if a != TicketHash("Title", "line one\nline two\n") || a != hexSum("Title\n\nline one\nline two\n") {
		t.Error("ticket hash normalizes")
	}
	if TicketHash("e\u0301", "") == TicketHash("\u00e9", "") {
		t.Error("ticket hash uses no Unicode normalization")
	}

	files := []File{{"b.md", "100644", []byte("two")}, {"a.md", "100644", []byte("one")}}
	one, _ := FilesHash(files)
	two, _ := FilesHash([]File{files[1], files[0]})
	want := hexSum("a.md\t100644\t" + hexSum("one") + "\nb.md\t100644\t" + hexSum("two") + "\n")
	if one != want || two != want {
		t.Error(one, two, want)
	}
	plain, _ := FilesHash([]File{{"a", "100644", []byte("x")}})
	exec, _ := FilesHash([]File{{"a", "100755", []byte("x")}})
	if plain == exec {
		t.Error("the mode counts")
	}
	for _, bad := range [][]File{
		{{"a\tb", "100644", nil}}, {{"a", "120000", nil}}, {{"a", "100644", nil}, {"a", "100644", nil}},
	} {
		if _, err := FilesHash(bad); err == nil {
			t.Error("accepted", bad)
		}
	}
}
