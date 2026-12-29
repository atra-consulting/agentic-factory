// Command probe-youtrack is a read-only live check of the YouTrack adapter
// (OQ 55). It writes nothing and is never released.
//
//	YT_TOKEN=perm:... go run ./cmd/probe-youtrack https://example.youtrack.cloud AH-1 --field State
//
// It reads one issue, the history of one enum field and the comments, through
// the real adapter. It prints shapes and counts, never comment text or the
// token. Use `--field State` before the Factory field exists: its history has
// the same shape.
package main

import (
	"fmt"
	"io"
	"os"
	"slices"
	"strings"

	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/adapters"
	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/httpclient"
	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/pycompat"
	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/strictjson"
)

const usage = "usage: probe-youtrack SITE KEY [--field NAME]"

func main() {
	os.Exit(run(os.Args[1:], os.Getenv("YT_TOKEN"), nil, os.Stdout, os.Stderr))
}

// run takes a nil transport for the real one.
func run(args []string, token string, transport httpclient.Transport, out, errOut io.Writer) int {
	field := "Factory"
	var plain []string
	for i := 0; i < len(args); i++ {
		switch name, value, inline := strings.Cut(args[i], "="); {
		case name == "--field" && inline:
			field = value
		case name == "--field" && i+1 < len(args):
			i++
			field = args[i]
		case strings.HasPrefix(args[i], "-"):
			fmt.Fprintln(errOut, usage)
			return 1
		default:
			plain = append(plain, args[i])
		}
	}
	if len(plain) != 2 {
		fmt.Fprintln(errOut, usage)
		return 1
	}
	if token == "" {
		fmt.Fprintln(errOut, "set YT_TOKEN")
		return 2
	}
	if err := probe(plain[0], plain[1], field, token, transport, out); err != nil {
		fmt.Fprintln(errOut, "probe-youtrack: "+pycompat.Printable(err.Error()))
		return 1
	}
	return 0
}

func probe(site, key, field, token string, transport httpclient.Transport, out io.Writer) error {
	client, err := httpclient.New(site, token, transport, httpclient.Options{Plain: true})
	if err != nil {
		return err
	}
	params := strictjson.NewObject()
	params.Set("fields", "id,login")
	answer, err := client.Get("/api/users/me", params)
	if err != nil {
		return err
	}
	me, ok := answer.(*strictjson.Object)
	if !ok {
		return fmt.Errorf("/api/users/me is not an object")
	}
	id, _ := me.Value("id").(string)
	login, _ := me.Value("login").(string)
	fmt.Fprintf(out, "token user: id=%q login=%q\n", id, login)

	tracker, err := adapters.NewYouTrackTracker(client, field, id, 0)
	if err != nil {
		return err
	}
	issue, err := tracker.GetIssue(key)
	if err != nil {
		return err
	}
	edited := "never"
	if issue.LastEditedAt != nil {
		edited = issue.LastEditedAt.Format("2006-01-02 15:04")
	}
	fmt.Fprintf(out, "issue %s: %s=%q state=%s reporter=%s edits=%d last_edit=%s\n", key, field, issue.Labels,
		issue.State, accountID(issue.Author), issue.EditCount, edited)

	events, err := tracker.ListLabelEvents(key)
	if err != nil {
		return err
	}
	fmt.Fprintf(out, "%d %s events:\n", len(events), field)
	for _, e := range events[max(0, len(events)-10):] {
		own := ""
		if accountID(e.Actor) == id {
			own = " (token user)"
		}
		fmt.Fprintf(out, "  %s %-9s %q by %s%s\n", e.CreatedAt.Format("2006-01-02 15:04"), e.Action, e.Label,
			accountID(e.Actor), own)
	}

	comments, err := tracker.ListComments(key)
	if err != nil {
		return err
	}
	changed := 0
	var authors []string
	for _, c := range comments {
		if c.Edited() {
			changed++
		}
		if author := accountID(c.Author); !slices.Contains(authors, author) {
			authors = append(authors, author)
		}
	}
	slices.Sort(authors)
	fmt.Fprintf(out, "%d comments; edited: %d; authors: %q\n", len(comments), changed, authors)
	return nil
}

// accountID is "?" for a deleted account or one of an unknown form.
func accountID(a adapters.Actor) string {
	if a.ID == nil {
		return "?"
	}
	return *a.ID
}
