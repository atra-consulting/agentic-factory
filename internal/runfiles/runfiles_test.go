package runfiles

// Carried over from tests/test_runfiles_env_dod.py.

import (
	"strings"
	"testing"

	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/strictjson"
)

func doc(t *testing.T, text string) *strictjson.Object {
	t.Helper()
	v, err := strictjson.Parse(text)
	if err != nil {
		t.Fatalf("%s: %v", text, err)
	}
	return v.(*strictjson.Object)
}

func expect(t *testing.T, name string, problems []string, valid bool) {
	t.Helper()
	if (len(problems) == 0) != valid {
		t.Errorf("%s: valid=%v, problems %q", name, valid, problems)
	}
}

func TestGuard(t *testing.T) {
	c40 := `"` + strings.Repeat("c", 40) + `"`
	guard := func(over ...string) []string {
		d := doc(t, `{"version": 1, "key": "123", "phase": "plan", "run": "77", "runkey": "0123456789abcdef",
			"ref": "factory/123", "base": `+c40+`, "input": null, "intent": `+c40+`, "spec": `+c40+`, "plan": null,
			"framework": "openspec", "change": "t-123", "tickethash": "`+strings.Repeat("d", 64)+`", "approver": "1001"}`)
		for i := 0; i < len(over); i += 2 {
			d.Set(over[i], doc(t, `{"v": `+over[i+1]+`}`).Value("v"))
		}
		return Guard(d)
	}
	expect(t, "valid", guard(), true)
	expect(t, "unknown field", guard("extra", "1"), false)
	expect(t, "plan needs approver", guard("approver", "null"), false)
	expect(t, "spec has no approver", guard("phase", `"spec"`), false)
	expect(t, "spec", guard("phase", `"spec"`, "approver", "null"), true)
	expect(t, "build needs plan", guard("phase", `"build"`), false)
	expect(t, "build", guard("phase", `"build"`, "plan", c40), true)
	expect(t, "version", guard("version", "2"), false)
}

func TestResult(t *testing.T) {
	question := func(text, blocks string) string {
		return `{"id": "Q1", "text": "` + text + `", "suggested": "all", "blocks": ` + blocks + `}`
	}
	questions := func(entries ...string) *strictjson.Object {
		return doc(t, `{"version": 1, "kind": "questions", "questions": [`+strings.Join(entries, ",")+`]}`)
	}
	open := question("Which users?", "null")
	expect(t, "questions", Result(questions(open), 500, false), true)
	expect(t, "blocks required", Result(questions(open), 500, true), false)
	expect(t, "blocks given", Result(questions(question("Which users?", `"BAC-1"`)), 500, true), true)
	expect(t, "too long", Result(questions(question(strings.Repeat("x", 501), "null")), 500, false), false)
	expect(t, "length in characters", Result(questions(question(strings.Repeat("é", 500), "null")), 500, false), true)
	expect(t, "duplicate IDs", Result(questions(open, open), 500, false), false)
	for text, valid := range map[string]bool{
		`{"version": 1, "kind": "assess", "verdict": "ready"}`:                false,
		`{"version": 1, "kind": "assess", "verdict": "ready", "reasons": []}`: true,
		`{"version": 1, "kind": "build", "verdict": "ready"}`:                 false,
		`{"version": 1, "kind": "spec", "change": "t-1"}`:                     true,
		`{"version": 1, "kind": "stop"}`:                                      false,
	} {
		expect(t, text, Result(doc(t, text), 500, false), valid)
	}
}

func TestVerdictAndQA(t *testing.T) {
	expect(t, "ok", Verdict(doc(t, `{"version": 1, "ok": true, "failures": []}`)), true)
	expect(t, "ok with failures",
		Verdict(doc(t, `{"version": 1, "ok": true, "failures": [{"check": "paths", "detail": "x"}]}`)), false)
	expect(t, "not ok without", Verdict(doc(t, `{"version": 1, "ok": false, "failures": []}`)), false)
	qa := `{"version": 1, "key": "1", "phase": "spec", "asked_run": "5", "answers": [{"id": "Q1", "text": "all"%s}],
		"confirms": ["A1"], "localonly": [{"question": "x?", "answer": "y"}]}`
	expect(t, "qa", QA(doc(t, strings.Replace(qa, "%s", "", 1))), true)
	expect(t, "qa extra", QA(doc(t, strings.Replace(qa, "%s", `, "extra": 1`, 1))), false)
}
