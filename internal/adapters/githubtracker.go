package adapters

// GitHub Issues tracker adapter. Design 6.2, 7.2, 7.3; ADR-0022.
//
// Reads use GraphQL where REST lacks a field (edit times), and REST elsewhere.
// Writes are add label, remove label and post comment. Nothing else is edited.

import (
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/httpclient"
	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/pycompat"
	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/strictjson"
)

var (
	repoShape  = regexp.MustCompile(`^([A-Za-z0-9_.-]+)/([A-Za-z0-9_.-]+)$`)
	loginShape = regexp.MustCompile(`^[A-Za-z0-9](?:[A-Za-z0-9-]{0,38})(?:\[bot\])?$`)
	slugShape  = regexp.MustCompile(`^[A-Za-z0-9_.-]+$`)
)

const labelMax = 50 // GitHub's label name limit

const actorFields = "author { __typename login ... on User { databaseId } ... on Bot { databaseId } " +
	"... on Mannequin { databaseId } ... on Organization { databaseId } }"

const issueQuery = "query($owner: String!, $name: String!, $number: Int!) { repository(owner: $owner, name: $name) { " +
	"issue(number: $number) { id number title body state createdAt updatedAt lastEditedAt " +
	actorFields + " " +
	"labels(first: 100) { totalCount pageInfo { hasNextPage } nodes { name } } " +
	"userContentEdits(first: 1) { totalCount } } } }"

const commentsQuery = "query($owner: String!, $name: String!, $number: Int!, $after: String) { " +
	"repository(owner: $owner, name: $name) { issue(number: $number) { " +
	"comments(first: 100, after: $after) { pageInfo { hasNextPage endCursor } " +
	"nodes { id fullDatabaseId body createdAt updatedAt lastEditedAt " + actorFields + " } } } } }"

type repository struct {
	Client      *httpclient.Client
	owner, name string
	maxPages    int
}

func newRepository(client *httpclient.Client, repo string, maxPages int) (repository, error) {
	m := repoShape.FindStringSubmatch(repo)
	if m == nil || m[2] == "." || m[2] == ".." {
		return repository{}, ValueError("repo must be `owner/name`")
	}
	if maxPages == 0 {
		maxPages = httpclient.DefaultMaxPages
	}
	return repository{client, m[1], m[2], maxPages}, nil
}

func (r repository) base() string {
	return "/repos/" + pycompat.Quote(r.owner) + "/" + pycompat.Quote(r.name)
}

func checkNumber(n int64) error {
	if n < 1 {
		return ValueError("an issue number is a positive integer")
	}
	return nil
}

func printableName(name string, limit int) bool {
	n := utf8.RuneCountInString(name)
	return n > 0 && n <= limit && !strings.ContainsFunc(name, func(c rune) bool { return c < 32 || c == 0x7f })
}

func checkLabel(name string) error {
	if !printableName(name, labelMax) {
		return ValueError("a label name is 1 to 50 printable characters")
	}
	return nil
}

func checkLogin(login string) error {
	if !loginShape.MatchString(login) {
		return ValueError("not a GitHub login")
	}
	return nil
}

// GitHubTracker is the tracker adapter for one repository's issues.
type GitHubTracker struct{ repository }

// NewGitHubTracker takes a repo as `owner/name`. maxPages 0 means the default.
func NewGitHubTracker(client *httpclient.Client, repo string, maxPages int) (*GitHubTracker, error) {
	r, err := newRepository(client, repo, maxPages)
	if err != nil {
		return nil, err
	}
	return &GitHubTracker{r}, nil
}

func notFound(format string, a ...any) error {
	return &httpclient.Error{Kind: httpclient.KindNotFound, Message: fmt.Sprintf(format, a...)}
}

// GetIssue reads the issue with its raw body and the body's last edit time.
// REST has no edit time, so this is one GraphQL query. A pull request number
// gives NotFound.
func (t *GitHubTracker) GetIssue(number int64) (*Issue, error) {
	if err := checkNumber(number); err != nil {
		return nil, err
	}
	data, err := t.Client.GraphQL(issueQuery, object("owner", t.owner, "name", t.name, "number", int(number)))
	if err != nil {
		return nil, err
	}
	repo := data.Value("repository")
	if repo == nil {
		return nil, notFound("POST /graphql: repository not found")
	}
	s := &shape{}
	issue := s.obj(repo, "repository").Value("issue")
	if s.err != nil {
		return nil, s.err
	}
	if issue == nil {
		return nil, notFound("POST /graphql: issue %d not found", number)
	}
	o := s.obj(issue, "issue")
	labels := s.obj(o.Value("labels"), "issue.labels")
	if s.boolean(s.obj(labels.Value("pageInfo"), "labels.pageInfo"), "hasNextPage", "labels.pageInfo") {
		s.fail("issue has more than 100 labels")
	}
	names := []string{}
	for _, x := range s.list(labels.Value("nodes"), "labels.nodes") {
		names = append(names, s.str(s.obj(x, "label"), "name", "label"))
	}
	edits := s.obj(o.Value("userContentEdits"), "issue.userContentEdits")
	state := s.str(o, "state", "issue")
	if state != "OPEN" && state != "CLOSED" {
		s.fail("issue.state is neither OPEN nor CLOSED")
	}
	got := s.integer(o, "number", "issue")
	if got != number {
		s.fail("issue.number differs from the number asked for")
	}
	out := &Issue{
		Number:       got,
		NodeID:       s.str(o, "id", "issue"),
		Title:        s.str(o, "title", "issue"),
		Body:         s.str(o, "body", "issue"),
		Labels:       names,
		State:        strings.ToLower(state),
		Author:       s.graphqlActor(o.Value("author"), "issue.author"),
		CreatedAt:    s.time(o, "createdAt", "issue"),
		UpdatedAt:    s.time(o, "updatedAt", "issue"),
		LastEditedAt: s.optTime(o, "lastEditedAt", "issue"),
		EditCount:    s.integer(edits, "totalCount", "userContentEdits"),
	}
	if s.err != nil {
		return nil, s.err
	}
	return out, nil
}

// ListComments reads all comments, oldest first, with GraphQL lastEditedAt.
// IDs are REST numeric IDs (fullDatabaseId).
func (t *GitHubTracker) ListComments(number int64) ([]Comment, error) {
	if err := checkNumber(number); err != nil {
		return nil, err
	}
	out := []Comment{}
	var after any
	for range t.maxPages {
		data, err := t.Client.GraphQL(commentsQuery,
			object("owner", t.owner, "name", t.name, "number", int(number), "after", after))
		if err != nil {
			return nil, err
		}
		s := &shape{}
		var issue any
		if repo := data.Value("repository"); repo != nil {
			issue = s.obj(repo, "repository").Value("issue")
		}
		if s.err != nil {
			return nil, s.err
		}
		if issue == nil {
			return nil, notFound("POST /graphql: issue %d not found", number)
		}
		conn := s.obj(s.obj(issue, "issue").Value("comments"), "issue.comments")
		for _, node := range s.list(conn.Value("nodes"), "comments.nodes") {
			out = append(out, s.graphqlComment(node))
		}
		page := s.obj(conn.Value("pageInfo"), "comments.pageInfo")
		more := s.boolean(page, "hasNextPage", "pageInfo")
		if more {
			after = s.str(page, "endCursor", "pageInfo")
		}
		if s.err != nil {
			return nil, s.err
		}
		if !more {
			return out, nil
		}
	}
	return nil, shapeError(fmt.Sprintf("more than %d pages of comments", t.maxPages))
}

// ListLabelEvents reads labeled and unlabeled events from the issue timeline,
// oldest first. The guard re-reads this to learn who moved a gate.
func (t *GitHubTracker) ListLabelEvents(number int64) ([]LabelEvent, error) {
	if err := checkNumber(number); err != nil {
		return nil, err
	}
	items, err := t.Client.Paginate(fmt.Sprintf("%s/issues/%d/timeline", t.base(), number), nil, t.maxPages)
	if err != nil {
		return nil, err
	}
	s := &shape{}
	events := []LabelEvent{}
	for _, item := range items {
		o := s.obj(item, "timeline event")
		action, _ := o.Value("event").(string)
		if action != Labeled && action != Unlabeled {
			continue
		}
		var via *string
		if app := o.Value("performed_via_github_app"); app != nil {
			slug := s.str(s.obj(app, "performed_via_github_app"), "slug", "app")
			via = &slug
		}
		events = append(events, LabelEvent{
			ID:        s.integer(o, "id", "event"),
			NodeID:    s.str(o, "node_id", "event"),
			Action:    action,
			Label:     s.str(s.obj(o.Value("label"), "event.label"), "name", "event.label"),
			Actor:     s.restActor(o.Value("actor"), "event.actor"),
			CreatedAt: s.time(o, "created_at", "event"),
			ViaApp:    via,
		})
	}
	if s.err != nil {
		return nil, s.err
	}
	slices.SortStableFunc(events, func(a, b LabelEvent) int {
		if c := a.CreatedAt.Compare(b.CreatedAt); c != 0 {
			return c
		}
		x, _ := a.ID.(int64)
		y, _ := b.ID.(int64)
		switch {
		case x < y:
			return -1
		case x > y:
			return 1
		}
		return 0
	})
	return events, nil
}

func status(err error) string {
	if e, ok := err.(*httpclient.Error); ok && e.Status != 0 {
		return strconv.Itoa(e.Status)
	}
	return "None"
}

func noAccess(err error) bool { return httpclient.IsNotFound(err) || httpclient.IsAccessDenied(err) }

func (t *GitHubTracker) getObject(path, what string) (*strictjson.Object, error) {
	v, err := t.Client.Get(path, nil)
	if err != nil {
		return nil, err
	}
	s := &shape{}
	o := s.obj(v, what)
	return o, s.err
}

// TeamMembership asks whether login is an active member of org/team.
//
// The membership call answers 404 both for "not a member" and for "team not
// visible". So the team is read first: if that fails, the answer is
// CANNOT_TELL, never NO. With expectID (the account ID on the event), an active
// membership counts only if the login still names that account.
func (t *GitHubTracker) TeamMembership(org, team, login string, expectID *string) (*TeamMembership, error) {
	if !slugShape.MatchString(org) || !slugShape.MatchString(team) {
		return nil, ValueError("org and team must be slugs")
	}
	if err := checkLogin(login); err != nil {
		return nil, err
	}
	base := "/orgs/" + pycompat.Quote(org) + "/teams/" + pycompat.Quote(team)
	var state *string
	answer := func(a Answer, detail string) (*TeamMembership, error) {
		return &TeamMembership{org, team, login, a, state, detail}, nil
	}
	if _, err := t.Client.Get(base, nil); err != nil {
		if noAccess(err) {
			return answer(CannotTell, fmt.Sprintf("cannot read team %s/%s (status %s)", org, team, status(err)))
		}
		return nil, err
	}
	data, err := t.getObject(base+"/memberships/"+pycompat.Quote(login), "membership")
	switch {
	case httpclient.IsNotFound(err):
		return answer(No, "no membership")
	case httpclient.IsAccessDenied(err):
		return answer(CannotTell, "access denied (status 403)")
	case err != nil:
		return nil, err
	}
	s := &shape{}
	value := s.str(data, "state", "membership")
	if s.err != nil {
		return nil, s.err
	}
	state = &value
	switch value {
	case "active":
		if expectID == nil {
			return answer(Yes, "active member")
		}
		user, err := t.Client.Get("/users/"+pycompat.Quote(login), nil)
		if noAccess(err) {
			return answer(CannotTell, fmt.Sprintf("cannot read user %s (status %s)", login, status(err)))
		}
		if err != nil {
			return nil, err
		}
		actor := s.restActor(user, "user")
		if s.err != nil {
			return nil, s.err
		}
		if actor.ID == nil || *actor.ID != *expectID {
			return answer(CannotTell, "the login names another account than expected")
		}
		return answer(Yes, "active member")
	case "pending":
		return answer(No, "invitation pending")
	}
	return answer(CannotTell, "unknown membership state")
}

// UserPermission asks whether login holds triage or more on the repo.
//
// It uses role_name, since the legacy permission maps triage to read. A custom
// role whose legacy permission is read may be based on read or triage, so that
// is CANNOT_TELL. With expectID, a login that now names another account is
// CANNOT_TELL too.
func (t *GitHubTracker) UserPermission(login string, expectID *string) (*RepoPermission, error) {
	if err := checkLogin(login); err != nil {
		return nil, err
	}
	data, err := t.getObject(t.base()+"/collaborators/"+pycompat.Quote(login)+"/permission", "permission")
	if noAccess(err) {
		return &RepoPermission{Login: login, AtLeastTriage: CannotTell, Detail: "status " + status(err)}, nil
	}
	if err != nil {
		return nil, err
	}
	s := &shape{}
	role := s.str(data, "role_name", "permission")
	legacy := s.str(data, "permission", "permission")
	var uid *string
	if user := data.Value("user"); user != nil {
		uid = s.restActor(user, "permission.user").ID
	}
	if s.err != nil {
		return nil, s.err
	}
	answer := func(a Answer, detail string) (*RepoPermission, error) {
		return &RepoPermission{login, uid, &role, &legacy, a, detail}, nil
	}
	if expectID != nil && (uid == nil || *uid != *expectID) {
		return answer(CannotTell, "the login names another account than expected")
	}
	switch {
	case slices.Contains([]string{"triage", "write", "maintain", "admin"}, role):
		return answer(Yes, "role "+role)
	case role == "read" || role == "none" || role == "":
		if role == "" {
			return answer(No, "role none")
		}
		return answer(No, "role "+role)
	case legacy == "write" || legacy == "admin":
		return answer(Yes, "custom role "+role+" on "+legacy)
	case legacy == "none":
		return answer(No, "custom role "+role+" with no access")
	case legacy == "read":
		return answer(CannotTell, "custom role "+role+": read or triage")
	}
	return answer(CannotTell, "unknown permission "+legacy)
}

func labelNames(data any) ([]string, error) {
	s := &shape{}
	out := []string{}
	for _, x := range s.list(data, "labels") {
		out = append(out, s.str(s.obj(x, "label"), "name", "label"))
	}
	return out, s.err
}

// AddLabel adds one label and returns the issue's labels after the call.
func (t *GitHubTracker) AddLabel(number int64, label string) ([]string, error) {
	if err := checkNumber(number); err != nil {
		return nil, err
	}
	if err := checkLabel(label); err != nil {
		return nil, err
	}
	resp, err := t.Client.RequestJSON("POST", fmt.Sprintf("%s/issues/%d/labels", t.base(), number),
		httpclient.Call{Body: object("labels", []string{label}), Idempotent: httpclient.Idempotent()})
	if err != nil {
		return nil, err
	}
	return labelNames(resp.Data)
}

// RemoveLabel removes one label and returns the labels left. NotFound if the
// issue lacks it.
func (t *GitHubTracker) RemoveLabel(number int64, label string) ([]string, error) {
	if err := checkNumber(number); err != nil {
		return nil, err
	}
	if err := checkLabel(label); err != nil {
		return nil, err
	}
	resp, err := t.Client.RequestJSON("DELETE",
		fmt.Sprintf("%s/issues/%d/labels/%s", t.base(), number, pycompat.Quote(label)), httpclient.Call{})
	if err != nil {
		return nil, err
	}
	return labelNames(resp.Data)
}

// AddComment posts a comment. It is never retried after a server error: a
// retry could post twice.
func (t *GitHubTracker) AddComment(number int64, body string) (*Comment, error) {
	if err := checkNumber(number); err != nil {
		return nil, err
	}
	if body == "" {
		return nil, ValueError("a comment needs a body")
	}
	resp, err := t.Client.RequestJSON("POST", fmt.Sprintf("%s/issues/%d/comments", t.base(), number),
		httpclient.Call{Body: object("body", body)})
	if err != nil {
		return nil, err
	}
	return restComment(resp.Data)
}

func (s *shape) graphqlComment(node any) Comment {
	o := s.obj(node, "comment")
	return Comment{
		ID:           s.bigInt(o, "fullDatabaseId", "comment"),
		NodeID:       s.str(o, "id", "comment"),
		Author:       s.graphqlActor(o.Value("author"), "comment.author"),
		Body:         s.str(o, "body", "comment"),
		CreatedAt:    s.time(o, "createdAt", "comment"),
		UpdatedAt:    s.time(o, "updatedAt", "comment"),
		LastEditedAt: s.optTime(o, "lastEditedAt", "comment"),
	}
}

// restComment reads a REST issue comment. REST has no edit time.
func restComment(data any) (*Comment, error) {
	s := &shape{}
	o := s.obj(data, "comment")
	c := &Comment{
		ID:        s.integer(o, "id", "comment"),
		NodeID:    s.str(o, "node_id", "comment"),
		Author:    s.restActor(o.Value("user"), "comment.user"),
		Body:      s.str(o, "body", "comment"),
		CreatedAt: s.time(o, "created_at", "comment"),
		UpdatedAt: s.time(o, "updated_at", "comment"),
	}
	if s.err != nil {
		return nil, s.err
	}
	return c, nil
}
