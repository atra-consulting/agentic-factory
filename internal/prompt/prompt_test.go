package prompt

// Carried over from tests/test_agent.py.

import (
	"strings"
	"testing"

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
		if b, _ := TicketBlock(ticket, comments, phase, 100, 100); strings.Contains(b, "title") {
			t.Errorf("%s gets ticket text", phase)
		}
	}
	for _, caps := range [][2]int{{3, 100}, {100, 1}} {
		if _, err := TicketBlock(ticket, comments, "spec", caps[0], caps[1]); err == nil {
			t.Errorf("caps %v passed", caps)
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
	if _, err := ResultDoc(nil, "123"); err == nil {
		t.Error("no structured result passed")
	}
}
