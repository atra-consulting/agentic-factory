package adapters

import (
	"io"
	"os"
	"strings"
	"testing"

	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/httpclient"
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
