package adapters

import (
	"errors"
	"fmt"
	"io"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/httpclient"
	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/strictjson"
)

// fake serves one queued body per request, whatever the request is.
type fake struct {
	answers []answer
	sent    []*httpclient.Request
}

type answer struct {
	status int
	body   string
}

func (f *fake) Send(r *httpclient.Request) (*httpclient.Response, error) {
	a := f.answers[len(f.sent)]
	f.sent = append(f.sent, r)
	return &httpclient.Response{Status: a.status, Header: map[string]string{},
		Body: io.NopCloser(strings.NewReader(a.body))}, nil
}

func fixture(t *testing.T, name string) answer {
	t.Helper()
	raw, err := os.ReadFile("../../tests/fixtures/github/" + name)
	if err != nil {
		t.Fatal(err)
	}
	return answer{200, string(raw)}
}

func client(t *testing.T, base string, answers ...answer) (*httpclient.Client, *fake) {
	t.Helper()
	f := &fake{answers: answers}
	c, err := httpclient.New(base, "t0ken", f, httpclient.Options{Sleep: func(float64) {}})
	if err != nil {
		t.Fatal(err)
	}
	return c, f
}

func tracker(t *testing.T, answers ...answer) (*GitHubTracker, *fake) {
	t.Helper()
	c, f := client(t, "https://api.github.com", answers...)
	tr, err := NewGitHubTracker(c, "example-org/example-repo", 0)
	if err != nil {
		t.Fatal(err)
	}
	return tr, f
}

func host(t *testing.T, answers ...answer) *GitHubHost {
	t.Helper()
	c, _ := client(t, "https://api.github.com", answers...)
	h, err := NewGitHubHost(c, "example-org/example-repo", DefaultStatusContext, 0)
	if err != nil {
		t.Fatal(err)
	}
	return h
}

func must[T any](t *testing.T) func(T, error) T {
	return func(v T, err error) T {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
}

func TestGitHubTrackerReads(t *testing.T) {
	tr, _ := tracker(t, fixture(t, "issue-graphql.json"))
	issue := must[*Issue](t)(tr.GetIssue(7))
	if issue.Number != 7 || issue.State != "open" || !issue.Author.IsPerson() || issue.LastEditedAt != nil {
		t.Error(issue)
	}
	tr, f := tracker(t, fixture(t, "comments-graphql-page1.json"), fixture(t, "comments-graphql-page2.json"))
	comments := must[[]Comment](t)(tr.ListComments(7))
	if len(f.sent) != 2 || len(comments) < 2 {
		t.Error(len(f.sent), comments)
	}
	tr, _ = tracker(t, fixture(t, "timeline-page1.json"))
	events := must[[]LabelEvent](t)(tr.ListLabelEvents(7))
	if len(events) == 0 {
		t.Error("no events")
	}
}

func TestGitHubTeamAndPermission(t *testing.T) {
	tr, _ := tracker(t, fixture(t, "team.json"), fixture(t, "team-membership-active.json"))
	if m := must[*TeamMembership](t)(tr.TeamMembership("o", "t", "alice", nil)); m.Answer != Yes {
		t.Error(m)
	}
	tr, _ = tracker(t, fixture(t, "team.json"), fixture(t, "team-membership-pending.json"))
	if m := must[*TeamMembership](t)(tr.TeamMembership("o", "t", "alice", nil)); m.Answer != No {
		t.Error(m)
	}
	tr, _ = tracker(t, answer{404, "{}"})
	if m := must[*TeamMembership](t)(tr.TeamMembership("o", "t", "alice", nil)); m.Answer != CannotTell {
		t.Error("a team that cannot be read must not answer no:", m)
	}
	other := "1"
	tr, _ = tracker(t, fixture(t, "team.json"), fixture(t, "team-membership-active.json"), fixture(t, "user.json"))
	if m := must[*TeamMembership](t)(tr.TeamMembership("o", "t", "alice", &other)); m.Answer != CannotTell {
		t.Error(m)
	}
	for name, want := range map[string]Answer{"permission-triage.json": Yes, "permission-read.json": No,
		"permission-custom-read.json": CannotTell, "permission-custom-write.json": Yes} {
		tr, _ := tracker(t, fixture(t, name))
		if p := must[*RepoPermission](t)(tr.UserPermission("alice", nil)); p.AtLeastTriage != want {
			t.Error(name, p)
		}
	}
}

func TestGitHubWrites(t *testing.T) {
	tr, f := tracker(t, fixture(t, "labels-after-add.json"), fixture(t, "labels-after-remove.json"),
		fixture(t, "comment-created.json"), answer{502, "{}"})
	must[[]string](t)(tr.AddLabel(7, "factory:spec"))
	must[[]string](t)(tr.RemoveLabel(7, "a b/c"))
	must[*Comment](t)(tr.AddComment(7, "hi"))
	if !strings.HasSuffix(f.sent[1].URL, "/labels/a%20b%2Fc") {
		t.Error(f.sent[1].URL)
	}
	if _, err := tr.AddComment(7, "again"); err == nil || len(f.sent) != 4 {
		t.Error("a comment must not be sent twice", err, len(f.sent))
	}
}

func TestGitHubHost(t *testing.T) {
	h := host(t, fixture(t, "repo.json"), fixture(t, "ref-main.json"))
	if head := must[*BranchHead](t)(h.DefaultBranchHead()); head.Name != "main" {
		t.Error(head)
	}
	h = host(t, answer{404, "{}"})
	if head := must[*BranchHead](t)(h.BranchHead("factory/7")); head != nil {
		t.Error(head)
	}
	h = host(t, fixture(t, "pull.json"), fixture(t, "pull-merged.json"), fixture(t, "pulls-for-head.json"),
		fixture(t, "reviews.json"), fixture(t, "status-created.json"), fixture(t, "pull-created.json"))
	if pr := must[*PullRequest](t)(h.GetPull(1)); pr.Merged {
		t.Error(pr)
	}
	if pr := must[*PullRequest](t)(h.GetPull(2)); !pr.Merged {
		t.Error(pr)
	}
	for _, pr := range must[[]PullRequest](t)(h.ListPullsForHead("factory/7")) {
		if *pr.HeadRepo != "example-org/example-repo" {
			t.Error("a fork slipped in:", *pr.HeadRepo)
		}
	}
	must[[]Review](t)(h.ListReviews(1))
	must[*CommitStatus](t)(h.SetStatus(strings.Repeat("a", 40), "success", "ok", nil))
	must[*PullRequest](t)(h.CreatePull("T", "B", "factory/7", "main"))
}

func TestBadInputsSendNothing(t *testing.T) {
	tr, f := tracker(t)
	h := host(t)
	for name, err := range map[string]error{
		"number":  second(tr.GetIssue(0)),
		"label":   second(tr.AddLabel(1, "a\nb")),
		"login":   second(tr.UserPermission("a b", nil)),
		"org":     second(tr.TeamMembership("a/b", "t", "alice", nil)),
		"comment": second(tr.AddComment(1, "")),
		"branch":  second(h.BranchHead("a..b")),
		"sha":     second(h.DownloadTarball("abc", "x", 1)),
		"state":   second(h.SetStatus(strings.Repeat("a", 40), "green", "", nil)),
		"pulls":   second(h.CreatePull("T", "B", "main", "main")),
	} {
		if _, ok := err.(ValueError); !ok {
			t.Errorf("%s: %v", name, err)
		}
	}
	if len(f.sent) != 0 {
		t.Error("something was sent")
	}
}

func second[T any](_ T, err error) error { return err }

func TestYouTrack(t *testing.T) {
	c, f := client(t, "https://yt.example",
		answer{200, `{"id":"2-77","idReadable":"AH-12","summary":"S","description":null,"created":1,"updated":2,
			"resolved":null,"reporter":{"id":"1-9","login":"bot"},
			"customFields":[{"name":"Factory","value":{"name":"factory:spec"}}]}`},
		answer{200, "[]"},
		answer{200, `[{"id":"c2","timestamp":2,"author":null,"field":{"presentation":"Factory"},
			"removed":[{"name":"a"}],"added":[{"name":"b"}]}]`})
	tr, err := NewYouTrackTracker(c, "Factory", "1-9", 0)
	if err != nil {
		t.Fatal(err)
	}
	issue := must[*Issue](t)(tr.GetIssue("AH-12"))
	if issue.Number != 12 || issue.Body != "" || issue.Author.Kind != Bot || issue.LastEditedAt != nil {
		t.Error(issue)
	}
	events := must[[]LabelEvent](t)(tr.ListLabelEvents("AH-12"))
	if len(events) != 2 || events[0].Action != Unlabeled || events[1].ID != "c2/added" {
		t.Error(events)
	}
	if _, err := tr.GetIssue("AH-12/../x"); err == nil || len(f.sent) != 3 {
		t.Error("a bad key was used", err)
	}
}

// Carried over from tests/test_github_tracker.py.
func TestGitHubCommentAuthorsAndEdits(t *testing.T) {
	tr, _ := tracker(t, fixture(t, "comments-graphql-page1.json"), fixture(t, "comments-graphql-page2.json"))
	comments := must[[]Comment](t)(tr.ListComments(7))
	if len(comments) != 4 {
		t.Fatal(comments)
	}
	person, bot, edited, ghost := comments[0], comments[1], comments[2], comments[3]
	for i, c := range comments {
		if fmt.Sprint(c.ID) != fmt.Sprint(2500000001+i) {
			t.Error("order:", c.ID)
		}
	}
	if *person.Author.ID != "1001" || person.Author.Login != "alice" || !person.Author.IsPerson() || person.Edited() {
		t.Error(person)
	}
	if *bot.Author.ID != "41898282" || bot.Author.Kind != Bot || bot.Author.IsPerson() ||
		!strings.Contains(bot.Body, "FACTORY v1 kind=start") {
		t.Error(bot)
	}
	if !edited.Edited() || edited.LastEditedAt.UTC().Format(time.RFC3339) != "2026-12-01T10:30:00Z" {
		t.Error(edited)
	}
	if ghost.Author.Kind != Ghost || ghost.Author.ID != nil {
		t.Error(ghost)
	}
	// Either signal counts as an edit.
	at := time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)
	if !(Comment{CreatedAt: at, UpdatedAt: at.Add(time.Second)}).Edited() {
		t.Error("a later update is an edit")
	}
}

func TestGitHubLabelEventActors(t *testing.T) {
	tr, _ := tracker(t, fixture(t, "timeline-page1.json"), fixture(t, "timeline-page2.json"))
	// page1 alone has no Link header here, so both pages are asked for by hand.
	events := map[string]LabelEvent{}
	for range 2 {
		for _, e := range must[[]LabelEvent](t)(tr.ListLabelEvents(7)) {
			events[fmt.Sprint(e.ID)] = e
		}
	}
	var ids []string
	for id := range events {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	want := []string{"9000000002", "9000000003", "9000000010", "9000000011", "9000000012", "9000000013", "9000000015"}
	if !slices.Equal(ids, want) {
		t.Fatal(ids)
	}
	gate1, app, gate3, gh := events["9000000003"], events["9000000011"], events["9000000012"], events["9000000013"]
	if gate1.Action != Labeled || gate1.Label != "factory:intent" || *gate1.Actor.ID != "1003" ||
		gate1.Actor.Kind != User || gate1.ViaApp != nil {
		t.Error(gate1)
	}
	if app.Action != Unlabeled || app.Actor.Kind != Bot || app.ViaApp == nil || *app.ViaApp != "atra-factory" {
		t.Error(app)
	}
	if *gate3.Actor.ID != "1002" || gate3.Label != "factory:plan" {
		t.Error(gate3)
	}
	if gh.Actor.Login != "github-actions[bot]" || gh.Actor.Kind != Bot || events["9000000015"].Actor.Kind != Ghost {
		t.Error(gh, events["9000000015"])
	}
}

func TestGitHubACommentThatIsForbidden(t *testing.T) {
	tr, _ := tracker(t, answer{403, `{"message":"Resource not accessible"}`})
	_, err := tr.AddComment(7, "hi")
	var e *httpclient.Error
	if !errors.As(err, &e) || e.Kind != httpclient.KindAccessDenied {
		t.Error(err)
	}
}

// Carried over from tests/test_youtrack_tracker.py: an account with an odd ID
// is no person.
func TestYouTrackOddUserIDsAreNoPeople(t *testing.T) {
	c, _ := client(t, "https://yt.example")
	tr, err := NewYouTrackTracker(c, "Factory", "1-9", 0)
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range []any{"../x", "1-2\n", "12", "", nil, 7} {
		user := strictjson.NewObject()
		user.Set("id", id)
		user.Set("login", "a")
		var s shape
		if a := tr.actor(&s, user, "u"); a.ID != nil || a.Kind != Other || a.IsPerson() {
			t.Errorf("%q: %v", id, a)
		}
	}
}

// Only a 404 means "no such branch". A refusal must not read as none.
func TestGitHubHostAForbiddenBranchIsAnError(t *testing.T) {
	for _, status := range []int{401, 403} {
		h := host(t, answer{status, "{}"})
		if head, err := h.BranchHead("factory/7"); err == nil {
			t.Error(status, head)
		}
	}
}

// An empty history would hide a past stop.
func TestGitHubAMissingTimelineIsAnError(t *testing.T) {
	tr, _ := tracker(t, answer{404, "{}"})
	if events, err := tr.ListLabelEvents(7); err == nil {
		t.Error(events)
	}
}

func TestGitHubHostStatusUsesTheConfiguredContext(t *testing.T) {
	c, f := client(t, "https://api.github.com", fixture(t, "status-created.json"))
	h, err := NewGitHubHost(c, "example-org/example-repo", "ci/other", 0)
	if err != nil {
		t.Fatal(err)
	}
	must[*CommitStatus](t)(h.SetStatus(strings.Repeat("a", 40), "success", "ok", nil))
	if body := string(f.sent[0].Body); !strings.Contains(body, `"context": "ci/other"`) &&
		!strings.Contains(body, `"context":"ci/other"`) {
		t.Error(body)
	}
}

func TestGitHubHostReviewStatesAndAuthors(t *testing.T) {
	var got []string
	for _, r := range must[[]Review](t)(host(t, fixture(t, "reviews.json")).ListReviews(12)) {
		author := "none"
		if r.Author.ID != nil {
			author = *r.Author.ID
		}
		got = append(got, r.State+" "+author)
	}
	if len(got) < 2 || !slices.Equal(got[:2], []string{"CHANGES_REQUESTED 1002", "APPROVED 1001"}) {
		t.Error(got)
	}
}
