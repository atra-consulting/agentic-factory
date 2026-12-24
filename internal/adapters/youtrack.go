package adapters

// YouTrack tracker adapter (REST). Design 6.2, ext-jira-youtrack.md; OQ 55.
//
// The factory state lives in one single-value enum field of its own (default
// `Factory`). Its history stands in for GitHub's label events: a change from A
// to B reads as "A removed" then "B added". An empty field means "not in the
// factory". Enum values are read by name, never by localizedName.

import (
	"fmt"
	"math/big"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/httpclient"
	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/pycompat"
	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/strictjson"
)

var (
	youTrackKey  = regexp.MustCompile(`^[A-Z][A-Z0-9_]{0,19}-[1-9][0-9]{0,9}$`)
	youTrackUser = regexp.MustCompile(`^[0-9]{1,20}-[0-9]{1,20}$`)
)

const (
	valueMax = 100
	pageSize = 100

	userFields  = "id,login,ringId,$type"
	issueFields = "id,idReadable,summary,description,created,updated,resolved,reporter(" + userFields + ")," +
		"customFields(name,$type,value(name,$type))"
	commentFields = "id,text,created,updated,deleted,author(" + userFields + ")"
	fieldActivity = "id,timestamp,author(" + userFields + "),field(name,presentation,customField(name))," +
		"added(name,$type),removed(name,$type)"
	editActivity = "id,timestamp,author(" + userFields + ")"

	lastMillisecond = 253402300799999 // 9999-12-31, where Python's datetime ends
)

func checkKey(value string) error {
	if !youTrackKey.MatchString(value) {
		return ValueError("a YouTrack key looks like AH-12")
	}
	return nil
}

func checkValue(name string) error {
	if !printableName(name, valueMax) {
		return ValueError("a field value is 1 to 100 printable characters")
	}
	return nil
}

func (s *shape) millis(o *strictjson.Object, key, what string) time.Time {
	v, ok := o.Value(key).(*big.Int)
	if !ok || v.Sign() < 0 {
		s.fail(what + "." + key + " is not a time in milliseconds")
		return time.Time{}
	}
	if !v.IsInt64() || v.Int64() > lastMillisecond {
		if s.err == nil {
			s.err = ValueError("year is out of range")
		}
		return time.Time{}
	}
	return time.UnixMilli(v.Int64()).UTC()
}

func (s *shape) optMillis(o *strictjson.Object, key, what string) *time.Time {
	if o.Value(key) == nil {
		return nil
	}
	v := s.millis(o, key, what)
	return &v
}

// YouTrackTracker is the adapter for one YouTrack site. Keys carry the project.
type YouTrackTracker struct {
	Client     *httpclient.Client
	StateField string
	botID      string // "": no bot
	maxPages   int
}

// NewYouTrackTracker takes the factory field and the bot's account ID, which
// may be empty. maxPages 0 means the default.
func NewYouTrackTracker(client *httpclient.Client, stateField, botID string, maxPages int) (*YouTrackTracker, error) {
	if err := checkValue(stateField); err != nil {
		return nil, err
	}
	if maxPages == 0 {
		maxPages = httpclient.DefaultMaxPages
	}
	return &YouTrackTracker{client, stateField, botID, maxPages}, nil
}

func (t *YouTrackTracker) actor(s *shape, v any, what string) Actor {
	if v == nil {
		return Actor{Login: "deleted", Kind: Ghost}
	}
	o := s.obj(v, what)
	login, _ := o.Value("login").(string)
	id, ok := o.Value("id").(string)
	if !ok || !youTrackUser.MatchString(id) {
		if login == "" {
			login = "unknown"
		}
		return Actor{Login: login, Kind: Other}
	}
	k := User
	if t.botID != "" && id == t.botID {
		k = Bot
	}
	return Actor{&id, login, k}
}

func (t *YouTrackTracker) pages(path, fields, categories string) ([]any, error) {
	out := []any{}
	for page := range t.maxPages {
		params := object("fields", fields)
		if categories != "" {
			params.Set("categories", categories)
		}
		params.Set("$skip", page*pageSize)
		params.Set("$top", pageSize)
		v, err := t.Client.Get(path, params)
		if err != nil {
			return nil, err
		}
		s := &shape{}
		items := s.list(v, path)
		if s.err != nil {
			return nil, s.err
		}
		out = append(out, items...)
		if len(items) < pageSize {
			return out, nil
		}
	}
	return nil, shapeError(fmt.Sprintf("more than %d pages from %s", t.maxPages, path))
}

func (t *YouTrackTracker) path(key, tail string) (string, error) {
	if err := checkKey(key); err != nil {
		return "", err
	}
	return "/api/issues/" + pycompat.Quote(key) + tail, nil
}

// GetIssue reads one issue. The factory field's value is its only label.
func (t *YouTrackTracker) GetIssue(key string) (*Issue, error) {
	path, err := t.path(key, "")
	if err != nil {
		return nil, err
	}
	v, err := t.Client.Get(path, object("fields", issueFields))
	if err != nil {
		return nil, err
	}
	s := &shape{}
	o := s.obj(v, "issue")
	got := s.str(o, "idReadable", "issue")
	if got != key {
		s.fail("issue.idReadable differs from the key asked for")
	}
	labels := []string{}
	found := false
	for _, x := range s.list(o.Value("customFields"), "issue.customFields") {
		f := s.obj(x, "customField")
		if name, ok := f.Value("name").(string); !ok || name != t.StateField {
			continue
		}
		found = true
		value := f.Value("value")
		if _, many := value.([]any); many {
			s.fail("field " + t.StateField + " holds more than one value: it must be a single enum")
		}
		if value != nil {
			labels = []string{s.str(s.obj(value, "value"), "name", "value")}
		}
	}
	if !found {
		s.fail("the project has no field " + pycompat.Repr(t.StateField) + ", or the token cannot see it")
	}
	if s.err != nil {
		return nil, s.err
	}
	edits, err := t.pages(path+"/activities", editActivity, "SummaryCategory,DescriptionCategory")
	if err != nil {
		return nil, err
	}
	var last *time.Time
	for _, a := range edits {
		at := s.millis(s.obj(a, "activity"), "timestamp", "activity")
		if last == nil || at.After(*last) {
			last = &at
		}
	}
	number, _ := strconv.ParseInt(key[strings.LastIndexByte(key, '-')+1:], 10, 64)
	state := "open"
	if o.Value("resolved") != nil {
		state = "closed"
	}
	body := ""
	if b := s.optStr(o, "description", "issue"); b != nil {
		body = *b
	}
	out := &Issue{
		Number:       number,
		NodeID:       s.str(o, "id", "issue"),
		Title:        s.str(o, "summary", "issue"),
		Body:         body,
		Labels:       labels,
		State:        state,
		Author:       t.actor(s, o.Value("reporter"), "issue.reporter"),
		CreatedAt:    s.millis(o, "created", "issue"),
		UpdatedAt:    s.millis(o, "updated", "issue"),
		LastEditedAt: last,
		EditCount:    int64(len(edits)),
		Key:          &got,
	}
	if s.err != nil {
		return nil, s.err
	}
	return out, nil
}

func (t *YouTrackTracker) comment(s *shape, o *strictjson.Object) Comment {
	id := s.str(o, "id", "comment")
	body := ""
	if b := s.optStr(o, "text", "comment"); b != nil {
		body = *b
	}
	return Comment{ID: id, NodeID: id, Body: body, Author: t.actor(s, o.Value("author"), "comment.author")}
}

// ListComments reads all comments, oldest first. Deleted ones are left out. A
// comment the token cannot see is not here at all.
func (t *YouTrackTracker) ListComments(key string) ([]Comment, error) {
	path, err := t.path(key, "/comments")
	if err != nil {
		return nil, err
	}
	items, err := t.pages(path, commentFields, "")
	if err != nil {
		return nil, err
	}
	s := &shape{}
	out := []Comment{}
	for _, item := range items {
		o := s.obj(item, "comment")
		if o.Value("deleted") == true {
			continue
		}
		created := s.millis(o, "created", "comment")
		updated := s.optMillis(o, "updated", "comment")
		c := t.comment(s, o)
		c.CreatedAt, c.UpdatedAt, c.LastEditedAt = created, created, updated
		if updated != nil {
			c.UpdatedAt = *updated
		}
		out = append(out, c)
	}
	if s.err != nil {
		return nil, s.err
	}
	slices.SortStableFunc(out, func(a, b Comment) int { return a.CreatedAt.Compare(b.CreatedAt) })
	return out, nil
}

// ListLabelEvents reads changes of the factory field, oldest first. Within one
// change the removal comes before the addition.
func (t *YouTrackTracker) ListLabelEvents(key string) ([]LabelEvent, error) {
	path, err := t.path(key, "/activities")
	if err != nil {
		return nil, err
	}
	items, err := t.pages(path, fieldActivity, "CustomFieldCategory")
	if err != nil {
		return nil, err
	}
	s := &shape{}
	events := []LabelEvent{}
	for _, item := range items {
		o := s.obj(item, "activity")
		field, _ := o.Value("field").(*strictjson.Object)
		custom, _ := field.Value("customField").(*strictjson.Object)
		if !slices.Contains([]any{field.Value("name"), field.Value("presentation"), custom.Value("name")},
			any(t.StateField)) {
			continue
		}
		id := s.str(o, "id", "activity")
		at := s.millis(o, "timestamp", "activity")
		actor := t.actor(s, o.Value("author"), "activity.author")
		for _, change := range [][2]string{{Unlabeled, "removed"}, {Labeled, "added"}} {
			values := []any{}
			switch v := o.Value(change[1]).(type) {
			case nil:
			case []any:
				values = v
			default:
				values = []any{v}
			}
			for _, v := range values {
				events = append(events, LabelEvent{ID: id + "/" + change[1], NodeID: id, Action: change[0],
					Label: s.str(s.obj(v, "value"), "name", "value"), Actor: actor, CreatedAt: at})
			}
		}
	}
	if s.err != nil {
		return nil, s.err
	}
	// Stable: keeps removal before addition.
	slices.SortStableFunc(events, func(a, b LabelEvent) int { return a.CreatedAt.Compare(b.CreatedAt) })
	return events, nil
}

// TeamMembership is never true on YouTrack: `group:` approvers are GitHub teams.
func (t *YouTrackTracker) TeamMembership(org, team, login string, expectID *string) (*TeamMembership, error) {
	return &TeamMembership{org, team, login, CannotTell, nil, "YouTrack has no GitHub teams"}, nil
}

// UserPermission cannot tell: YouTrack users hold no repo role.
func (t *YouTrackTracker) UserPermission(login string, expectID *string) (*RepoPermission, error) {
	return &RepoPermission{Login: login, AtLeastTriage: CannotTell, Detail: "YouTrack users hold no repo role"}, nil
}

// set writes the factory field and returns its value after the call. A nil
// value clears it.
func (t *YouTrackTracker) set(key string, value *string) ([]string, error) {
	var v any
	if value != nil {
		if err := checkValue(*value); err != nil {
			return nil, err
		}
		v = object("name", *value)
	}
	path, err := t.path(key, "")
	if err != nil {
		return nil, err
	}
	body := object("customFields", []any{object("name", t.StateField, "$type", "SingleEnumIssueCustomField",
		"value", v)})
	if _, err := t.Client.RequestJSON("POST", path, httpclient.Call{Params: object("fields", "id"), Body: body,
		Idempotent: httpclient.Idempotent()}); err != nil {
		return nil, err
	}
	issue, err := t.GetIssue(key)
	if err != nil {
		return nil, err
	}
	return issue.Labels, nil
}

// AddLabel sets the factory field.
func (t *YouTrackTracker) AddLabel(key, label string) ([]string, error) { return t.set(key, &label) }

// RemoveLabel clears the field if it holds label. NotFound otherwise, as on GitHub.
func (t *YouTrackTracker) RemoveLabel(key, label string) ([]string, error) {
	issue, err := t.GetIssue(key)
	if err != nil {
		return nil, err
	}
	if !slices.Contains(issue.Labels, label) {
		return nil, &httpclient.Error{Kind: httpclient.KindNotFound, Status: 404,
			Message: key + " does not hold " + label}
	}
	return t.set(key, nil)
}

// AddComment posts a comment. It is never retried after a server error.
func (t *YouTrackTracker) AddComment(key, body string) (*Comment, error) {
	if body == "" {
		return nil, ValueError("a comment needs a body")
	}
	path, err := t.path(key, "/comments")
	if err != nil {
		return nil, err
	}
	resp, err := t.Client.RequestJSON("POST", path,
		httpclient.Call{Params: object("fields", commentFields), Body: object("text", body)})
	if err != nil {
		return nil, err
	}
	s := &shape{}
	o := s.obj(resp.Data, "comment")
	created := s.millis(o, "created", "comment")
	c := t.comment(s, o)
	c.CreatedAt, c.UpdatedAt = created, created
	if updated := s.optMillis(o, "updated", "comment"); updated != nil {
		c.UpdatedAt = *updated
	}
	if s.err != nil {
		return nil, s.err
	}
	return &c, nil
}
