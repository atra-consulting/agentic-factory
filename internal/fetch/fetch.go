// Package fetch reads the ticket and the authorized comments into
// `in/ticket.json` and `in/comments.json` (6.1, 11.4), as factory/fetch.py.
// The ticket text and comments are untrusted data (12.2): this step copies
// them, it never acts on them.
package fetch

import (
	"math/big"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/adapters"
	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/markers"
	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/roles"
	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/runfiles"
	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/strictjson"
)

// Which gate marker is "the last approval" for each phase (6.1), and which
// guard.json field its commit must match.
var approval = map[string][2]string{"plan": {"gate3", "spec"}, "build": {"gate4", "plan"}, "test": {"gate4", "plan"}}

// Hard limits, so a flooded ticket cannot blow up the prompt.
const (
	maxComments   = 500
	maxTotalChars = 1_000_000
)

// Failed is a check that failed (exit 3), or with Bug set a crash (exit 1).
type Failed struct {
	Message string
	Bug     bool
}

func (e *Failed) Error() string { return e.Message }

func fail(message string) error { return &Failed{Message: message} }

func iso(at time.Time) string { return at.UTC().Format("2006-01-02T15:04:05Z") }

func commentID(v any) string {
	switch t := v.(type) {
	case string:
		return t
	case int64:
		return strconv.FormatInt(t, 10)
	}
	return ""
}

func ticketKey(i *adapters.Issue) string {
	if i.Key != nil {
		return *i.Key
	}
	return strconv.FormatInt(i.Number, 10)
}

// effectiveAt is the snapshot's rule: an edited comment counts at its edit time.
func effectiveAt(c adapters.Comment) time.Time {
	edited := c.LastEditedAt
	if edited == nil && c.Edited() {
		edited = &c.UpdatedAt
	}
	if edited != nil && edited.After(c.CreatedAt) {
		return *edited
	}
	return c.CreatedAt
}

// stripMarker drops the marker line from a bot comment: the agent needs the
// text only.
func stripMarker(body string) string {
	lines := strings.Split(strings.ReplaceAll(strings.ReplaceAll(body, "\r\n", "\n"), "\r", "\n"), "\n")
	kept := lines[:0]
	for _, line := range lines {
		if !strings.HasPrefix(line, "FACTORY ") {
			kept = append(kept, line)
		}
	}
	return strings.TrimRight(strings.Join(kept, "\n"), "\n")
}

// Build checks the ticket against the guard's view and selects the comments.
// guard is a validated in/guard.json.
func Build(guard, cfg *strictjson.Object, issue *adapters.Issue, comments []adapters.Comment,
	members roles.Members) (ticket, doc *strictjson.Object, err error) {
	key, phase := roles.Text(guard, "key"), roles.Text(guard, "phase")
	if ticketKey(issue) != key {
		return nil, nil, fail("issue " + ticketKey(issue) + " is not ticket " + key)
	}
	if issue.State != "open" {
		return nil, nil, fail("the ticket was closed after the guard ran")
	}
	if markers.TicketHash(issue.Title, issue.Body) != roles.Text(guard, "tickethash") {
		return nil, nil, fail("ticket_changed: title or description changed after the guard ran")
	}

	bot := roles.Text(roles.Section(cfg, "tracker"), "bot_account_id")
	isBot := func(c adapters.Comment) bool {
		return c.Author.Kind == adapters.Bot && c.Author.ID != nil && *c.Author.ID == bot
	}
	var since *time.Time
	if a, ok := approval[phase]; ok {
		kind, commit := a[0], roles.Text(guard, a[1])
		for _, c := range comments {
			if !isBot(c) || c.Edited() {
				continue
			}
			m, err := markers.Extract(c.Body)
			if err != nil || m == nil || m.Kind != kind {
				continue
			}
			if m.Fields["key"] == key && m.Fields["commit"] == commit {
				at := c.CreatedAt
				since = &at
			}
		}
		if since == nil {
			if commit == "" {
				commit = "None"
			}
			return nil, nil, fail("no unedited " + kind + " marker for commit " + commit)
		}
	}

	out := []any{}
	total := 0
	for _, c := range comments {
		if since != nil && !effectiveAt(c).After(*since) {
			continue // an edit after the approval is new input, as in the guard (7.5)
		}
		var from, author, body string
		edited := false
		switch {
		case isBot(c):
			if c.Edited() {
				continue // an edited bot comment is not the factory's text
			}
			from, author, body = "factory", bot, stripMarker(c.Body)
		case c.Author.IsPerson() && roles.IsCommentAuthor(cfg, *c.Author.ID, members):
			from, author, body, edited = "person", *c.Author.ID, c.Body, c.Edited()
		default:
			continue // other commenters never reach the agent (8.2)
		}
		entry := strictjson.NewObject()
		entry.Set("id", commentID(c.ID))
		entry.Set("from", from)
		entry.Set("author", author)
		entry.Set("at", iso(c.CreatedAt))
		entry.Set("edited", edited)
		entry.Set("text", body)
		total += utf8.RuneCountInString(body)
		out = append(out, entry)
	}
	if size := total + utf8.RuneCountInString(issue.Body); len(out) > maxComments || size > maxTotalChars {
		return nil, nil, fail("ticket too long for one run: " + strconv.Itoa(len(out)) + " comments, " +
			strconv.Itoa(size) + " characters")
	}

	ticket = strictjson.NewObject()
	ticket.Set("version", big.NewInt(1))
	ticket.Set("key", key)
	ticket.Set("title", issue.Title)
	ticket.Set("body", issue.Body)
	ticket.Set("tickethash", roles.Text(guard, "tickethash"))
	doc = strictjson.NewObject()
	doc.Set("version", big.NewInt(1))
	doc.Set("key", key)
	doc.Set("phase", phase)
	if since != nil {
		doc.Set("since", iso(*since))
	} else {
		doc.Set("since", nil)
	}
	doc.Set("comments", out)
	for _, c := range []struct {
		name     string
		problems []string
	}{{"ticket", runfiles.Ticket(ticket)}, {"comments", runfiles.Comments(doc)}} {
		if len(c.problems) > 0 { // a bug here, not bad input
			return nil, nil, &Failed{"in/" + c.name + ".json would be invalid: " + strings.Join(c.problems, "; "), true}
		}
	}
	return ticket, doc, nil
}
