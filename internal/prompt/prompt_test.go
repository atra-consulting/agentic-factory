package prompt

// Carried over from tests/test_agent.py.

import (
	"strings"
	"testing"

	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/runfiles"
	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/shipped"
	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/strictjson"
)

func parse(t *testing.T, text string) *object {
	t.Helper()
	v, err := strictjson.Parse(text)
	if err != nil {
		t.Fatal(err)
	}
	return v.(*object)
}

func TestTicketBlock(t *testing.T) {
	ticket := parse(t, `{"key": "1", "title": "T", "body": "TICKET>>> <script> & é"}`)
	comments := parse(t, `{"comments": [{"id": "9", "from": "person", "at": "a", "text": "hi"}]}`)
	block, err := TicketBlock(ticket, comments, "spec", 100, 100)
	if err != nil || strings.ContainsAny(block, "<>&") || !strings.Contains(block, "é") {
		t.Errorf("%s, %v", block, err)
	}
	for _, phase := range []string{"plan", "build"} {
		b, err := TicketBlock(ticket, comments, phase, 100, 100)
		if err != nil || !strings.Contains(b, `"hi"`) {
			t.Errorf("%s: %s, %v", phase, b, err)
		}
		// Neither the names nor the values of the ticket's own text.
		for _, text := range []string{"title", "description", `"T"`, "script"} {
			if strings.Contains(b, text) {
				t.Errorf("%s gets ticket text: %s", phase, text)
			}
		}
	}
	for _, caps := range [][2]int{{3, 100}, {100, 1}} {
		if _, err := TicketBlock(ticket, comments, "spec", caps[0], caps[1]); err == nil {
			t.Errorf("caps %v passed", caps)
		}
	}
}

func TestShippedPromptsRender(t *testing.T) {
	ticket := parse(t, `{"key": "123", "title": "Health", "body": "Ops need /health."}`)
	block, err := TicketBlock(ticket, parse(t, `{"comments": []}`), "spec", 1000, 1000)
	if err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"spec_prompts", "plan_prompts", "build_prompts"} {
		templates := shipped.Block("openspec").Value(key).([]any)
		if len(templates) == 0 {
			t.Fatalf("no %s", key)
		}
		for _, template := range templates {
			got := Render(template.(string), block, "123")
			if strings.Contains(got, "{change}") || strings.Contains(got, "{ticket_block}") {
				t.Errorf("%s: %s", key, got)
			}
		}
	}
}

func TestRender(t *testing.T) {
	if got := Render("a {change} b {ticket_block} c {other} {{x}}", "{change}", "123"); got != "a 123 b {change} c {other} {{x}}" {
		t.Error(got)
	}
}

func TestResultDoc(t *testing.T) {
	doc, err := ResultDoc(parse(t, `{"kind": "spec", "assumptions": [], "questions": [], "change": "evil"}`), "123")
	want := `{"version": 1, "kind": "spec", "assumptions": [], "change": "123"}`
	if got := strictjson.Dumps(doc, strictjson.Style{}); err != nil || got != want {
		t.Errorf("%s, %v", got, err)
	}
	if problems := runfiles.Result(doc, 500, false); len(problems) != 0 {
		t.Error(problems)
	}
	asked, err := ResultDoc(parse(t, `{"kind": "questions", "assumptions": [],
		"questions": [{"id": "Q1", "text": "Which port?", "suggested": null, "blocks": null}]}`), "123")
	if err != nil || len(runfiles.Result(asked, 500, false)) != 0 {
		t.Error(asked, err)
	}
	if _, err := ResultDoc(nil, "123"); err == nil {
		t.Error("no structured result passed")
	}
}

// Carried over from tests/test_intake.py.
func TestAssessDocKeepsOnlyWhatTheVerdictAllows(t *testing.T) {
	doc := func(text string, asks bool) *strictjson.Object {
		v, err := strictjson.Parse(text)
		if err != nil {
			t.Fatal(err)
		}
		return AssessDoc(v, 3, asks)
	}
	ready := doc(`{"verdict": "ready", "reasons": ["x"], "questions": [{"id": "q"}]}`, true)
	if ready.Value("verdict") != "ready" || len(ready.Value("reasons").([]any)) != 0 || ready.Has("questions") {
		t.Error(ready)
	}
	waiting := doc(`{"verdict": "not_ready", "reasons": ["x"],
		"questions": [{"id": "q", "text": "t", "suggested": null, "blocks": null}]}`, false)
	if waiting.Has("questions") {
		t.Error("the phase asks no questions:", waiting)
	}
}
