package blackbox

// `fetch` against the fake tracker, exit codes 0, 1, 3, 5.

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

const (
	fetchToken = "ghs_FAKEtoken0123456789"
	// The hash of the fixture issue's title and body (8.8). Literal on purpose:
	// the program must reach the same value.
	ticketHash = "6ad5d8470848ab8f1d99eb7a6e3cc7bf433d651b438df7cc802c18ca6269c170"
)

// guardDoc is `in/guard.json` for a phase. The pairs change its values.
func guardDoc(phase string, changes ...any) any {
	doc := obj("version", 1, "key", "7", "phase", phase, "run", "r1", "runkey", "0123456789abcdef",
		"ref", "main", "base", strings.Repeat("0", 40), "input", strings.Repeat("0", 40), "intent", nil,
		"spec", nil, "plan", nil, "framework", "openspec", "change", "7", "tickethash", ticketHash,
		"approver", nil)
	for i := 0; i < len(changes); i += 2 {
		doc.Set(changes[i].(string), changes[i+1])
	}
	return doc
}

func newFetchBox(t *testing.T) *box {
	b := newBox(t)
	b.project(sliceConfig(t))
	b.put("in/guard.json", guardDoc("intent"))
	return b
}

func (b *box) serveIssue() *fakeGitHub {
	fake := b.github()
	fake.route("graphql issue", "issue-graphql.json")
	fake.route("graphql comments", "comments-graphql-page2.json")
	return fake
}

func (b *box) fetch(env ...string) result {
	b.t.Helper()
	all := map[string]string{"FACTORY_TRACKER_TOKEN": fetchToken}
	for i := 0; i < len(env); i += 2 {
		all[env[i]] = env[i+1]
	}
	return b.exec(runOpts{env: all}, "--repo", b.repo, "fetch", "--workdir", b.work)
}

// authorizations are the distinct Authorization headers the fake saw.
func authorizations(f *fakeGitHub) []string {
	var out []string
	for _, r := range f.requests() {
		out = append(out, r.headers.Get("Authorization"))
	}
	slices.Sort(out)
	return slices.Compact(out)
}

func TestFetchWritesTicketAndComments(t *testing.T) {
	b := newFetchBox(t)
	fake := b.serveIssue()
	b.exit(b.fetch(), 0)
	ticket := b.get("in/ticket.json")
	equal(t, arr(dig(ticket, "key"), dig(ticket, "title"), dig(ticket, "tickethash")),
		arr("7", "Save a search", ticketHash))
	var comments []any
	for _, c := range dig(b.get("in/comments.json"), "comments").([]any) {
		comments = append(comments, arr(dig(c, "id"), dig(c, "from"), dig(c, "author")))
	}
	equal(t, comments, arr(arr("2500000003", "person", "1002")))
	equal(t, authorizations(fake), []string{"Bearer " + fetchToken})
}

func TestFetchJobSecretOfAnotherJobAborts(t *testing.T) {
	b := newFetchBox(t)
	fake := b.serveIssue()
	r := b.exit(b.fetch("FACTORY_GIT_TOKEN", "x"), 1)
	contains(t, r.err, "FACTORY_GIT_TOKEN must not be present in the fetch job")
	equal(t, fake.routes(), []any(nil))
}

func TestFetchNoToken(t *testing.T) {
	b := newFetchBox(t)
	r := b.exit(b.factory("--repo", b.repo, "fetch", "--workdir", b.work), 1)
	contains(t, r.err, "FACTORY_TRACKER_TOKEN is not set")
}

func TestFetchInitGateAndConfig(t *testing.T) {
	b := newFetchBox(t)
	must(t, os.Remove(filepath.Join(b.repo, ".factory", "assessment.md")))
	b.exit(b.fetch(), 7)
	b.project(set(sliceConfig(t), 1, "nonsense"))
	b.exit(b.fetch(), 7)
}

func TestFetchBrokenGuardFile(t *testing.T) {
	b := newFetchBox(t)
	b.put("in/guard.json", guardDoc("deploy"))
	r := b.exit(b.fetch(), 1)
	contains(t, r.err, "in/guard.json: ")
}

func TestFetchMissingApprovalFailsTheCheck(t *testing.T) {
	b := newFetchBox(t)
	b.serveIssue()
	spec := strings.Repeat("2", 40)
	b.put("in/guard.json", guardDoc("plan", "intent", strings.Repeat("1", 40), "spec", spec, "approver", "1001"))
	r := b.exit(b.fetch(), 3)
	contains(t, r.err, "no unedited gate3 marker for commit "+spec)
}

func TestFetchChangedTicketFailsTheCheck(t *testing.T) {
	b := newFetchBox(t)
	b.serveIssue()
	b.put("in/guard.json", guardDoc("intent", "tickethash", strings.Repeat("f", 64)))
	r := b.exit(b.fetch(), 3)
	contains(t, r.err, "ticket_changed")
	noFile(t, filepath.Join(b.work, "in", "ticket.json"))
}

func TestFetchTrackerErrorIsATransportError(t *testing.T) {
	b := newFetchBox(t)
	b.github().serveFixture("graphql issue", "error-not-found.json", 404, nil)
	r := b.exit(b.fetch(), 5)
	lacks(t, r.out+r.err, fetchToken)
}

func TestFetchRedirectIsNotFollowed(t *testing.T) {
	b := newFetchBox(t)
	fake := b.github()
	fake.serveFixture("graphql issue", "issue-graphql.json", 302, map[string]string{"Location": fake.url + "/elsewhere"})
	b.exit(b.fetch(), 5)
	equal(t, fake.routes(), arr("graphql issue"))
}

func TestFetchUnexpectedSecretAbortsBeforeAnyCall(t *testing.T) {
	b := newFetchBox(t)
	fake := b.serveIssue()
	r := b.exit(b.fetch("SOME_OTHER_TOKEN", "x"), 1)
	contains(t, r.err, "SOME_OTHER_TOKEN")
	equal(t, fake.routes(), []any(nil))
}

// The guard writes in/authors.json. A file of another shape is not used.
func TestFetchBrokenAuthorsFile(t *testing.T) {
	b := newFetchBox(t)
	b.serveIssue()
	b.put("in/authors.json", obj("version", 1, "members", obj("admins", arr("1"))))
	b.exit(b.fetch(), 3)
	noFile(t, filepath.Join(b.work, "in", "comments.json"))
}
