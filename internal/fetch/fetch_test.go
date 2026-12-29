package fetch

import (
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/adapters"
	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/markers"
	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/strictjson"
)

// A flooded ticket cannot blow up the prompt.
func TestBuildRefusesAFloodedTicket(t *testing.T) {
	parsed, err := strictjson.Parse(`{"tracker": {"bot_account_id": "1", "comment_authors": ["gate1_actors"],
		"gate1_actors": "users:2"}}`)
	if err != nil {
		t.Fatal(err)
	}
	guard, err := strictjson.Parse(`{"key": "7", "phase": "intent"}`)
	if err != nil {
		t.Fatal(err)
	}
	doc := guard.(*strictjson.Object)
	doc.Set("tickethash", markers.TicketHash("T", "body"))
	issue := &adapters.Issue{Number: 7, Title: "T", Body: "body", State: "open"}
	person := "2"
	at := time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)
	comments := func(n, size int) []adapters.Comment {
		var out []adapters.Comment
		for i := range n {
			out = append(out, adapters.Comment{ID: strconv.Itoa(i), Body: strings.Repeat("é", size),
				Author: adapters.Actor{ID: &person, Kind: adapters.User}, CreatedAt: at, UpdatedAt: at})
		}
		return out
	}
	build := func(c []adapters.Comment) error {
		_, _, err := Build(doc, parsed.(*strictjson.Object), issue, c, nil)
		return err
	}
	// The caps count comments, and characters of the comments and the body.
	for name, c := range map[string][]adapters.Comment{"500 comments": comments(500, 1),
		"a million characters": comments(1, 1_000_000-len("body"))} {
		if err := build(c); err != nil {
			t.Error(name, err)
		}
	}
	for name, c := range map[string][]adapters.Comment{"501 comments": comments(501, 1),
		"one character more": comments(1, 1_000_001-len("body"))} {
		if err := build(c); err == nil || !strings.Contains(err.Error(), "ticket too long for one run: ") {
			t.Error(name, err)
		}
	}
}
