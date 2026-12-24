package main

// The probe op `connect`: run calls on one client or adapter, against the local
// fake. The Python twin is tests/blackbox/probe_connect.py.

import (
	"errors"
	"math"
	"math/big"
	"net/http"
	"net/url"
	"reflect"
	"strings"
	"time"

	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/adapters"
	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/config"
	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/httpclient"
	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/strictjson"
	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/trackers"
)

// toFake sends `https://host/path` to `<fake>/host/path`, with the real
// transport's settings. It exists in the probe only.
type toFake struct{ fake *url.URL }

func (f toFake) RoundTrip(r *http.Request) (*http.Response, error) {
	out := r.Clone(r.Context())
	raw := "/" + r.URL.Host + r.URL.EscapedPath()
	path, err := url.PathUnescape(raw)
	if err != nil {
		return nil, err
	}
	out.URL = &url.URL{Scheme: f.fake.Scheme, Host: f.fake.Host, Path: path, RawPath: raw, RawQuery: r.URL.RawQuery}
	out.Host = ""
	return httpclient.DefaultRoundTripper().RoundTrip(out)
}

func isoformat(t time.Time) string {
	s := t.Format("2006-01-02T15:04:05")
	if t.Nanosecond() >= 1000 {
		s += t.Format(".000000")
	}
	return s + "+00:00"
}

var timeType = reflect.TypeFor[time.Time]()

// plain turns a result into what the Python probe writes for its dataclass.
func plain(v any) any {
	switch t := v.(type) {
	case nil, bool, string, float64, *big.Int, *strictjson.Object:
		return t
	case []any:
		return t
	}
	r := reflect.ValueOf(v)
	switch r.Kind() {
	case reflect.Pointer:
		if r.IsNil() {
			return nil
		}
		return plain(r.Elem().Interface())
	case reflect.String:
		return r.String()
	case reflect.Int, reflect.Int64:
		return big.NewInt(r.Int())
	case reflect.Slice:
		out := []any{}
		for i := range r.Len() {
			out = append(out, plain(r.Index(i).Interface()))
		}
		return out
	case reflect.Struct:
		if r.Type() == timeType {
			return isoformat(v.(time.Time))
		}
		out := strictjson.NewObject()
		for i := range r.NumField() {
			name, _, _ := strings.Cut(r.Type().Field(i).Tag.Get("json"), ",")
			out.Set(name, plain(r.Field(i).Interface()))
		}
		switch x := v.(type) {
		case adapters.Actor:
			out.Set("is_person", x.IsPerson())
		case adapters.Comment:
			out.Set("edited", x.Edited())
		case adapters.Issue:
			key := big.NewInt(x.Number).String()
			if x.Key != nil {
				key = *x.Key
			}
			out.Set("ticket_key", key)
		}
		return out
	}
	panic("cannot write " + r.Type().String())
}

func problem(err error) *strictjson.Object {
	var transport *httpclient.Error
	var exit *trackers.ExitError
	var value adapters.ValueError
	switch {
	case errors.As(err, &transport):
		var status any
		if transport.Status != 0 {
			status = transport.Status
		}
		return object("error", transport.Message, "kind", transport.Kind, "exit", httpclient.ExitTransport,
			"status", status)
	case errors.As(err, &exit):
		return object("error", exit.Message, "kind", "FactoryExit", "exit", exit.Code)
	case errors.As(err, &value):
		return object("error", string(value), "kind", "ValueError")
	}
	return object("error", "crash", "kind", "crash")
}

// args reads the positional arguments of one call.
type args []any

func (a args) at(i int) any {
	if i < len(a) {
		return a[i]
	}
	return nil
}

func (a args) str(i int) string { s, _ := a.at(i).(string); return s }

func (a args) optStr(i int) *string {
	if s, ok := a.at(i).(string); ok {
		return &s
	}
	return nil
}

func (a args) num(i int) int64 {
	if n, ok := a.at(i).(*big.Int); ok {
		return n.Int64()
	}
	return 0
}

func (a args) obj(i int) *strictjson.Object { o, _ := a.at(i).(*strictjson.Object); return o }

func number(v any) float64 {
	switch t := v.(type) {
	case *big.Int:
		f, _ := t.Float64()
		return f
	case float64:
		return t
	}
	return 0
}

func clientCall(c *httpclient.Client, name string, a args) (any, error) {
	switch name {
	case "get":
		return c.Get(a.str(0), a.obj(1))
	case "request_json":
		o := a.obj(2)
		call := httpclient.Call{Body: o.Value("body")}
		call.Params, _ = o.Value("params").(*strictjson.Object)
		resp, err := c.RequestJSON(a.str(0), a.str(1), call)
		if err != nil {
			return nil, err
		}
		return object("status", resp.Status, "data", resp.Data), nil
	case "paginate":
		return c.Paginate(a.str(0), a.obj(1), int(a.num(2)))
	case "graphql":
		return c.GraphQL(a.str(0), a.obj(1))
	case "download":
		received, written, err := c.Download(a.str(0), a.str(1), httpclient.Download{
			MaxBytes: a.num(2), AllowedHosts: toStrings(a.at(3)), Gunzip: a.at(4) == true})
		return []any{int(received), int(written)}, err
	}
	return nil, errors.New("unknown call")
}

// issues is what both trackers do, with the key already in the adapter's type.
type issues[K any] interface {
	GetIssue(K) (*adapters.Issue, error)
	ListComments(K) ([]adapters.Comment, error)
	ListLabelEvents(K) ([]adapters.LabelEvent, error)
	TeamMembership(org, team, login string, expectID *string) (*adapters.TeamMembership, error)
	UserPermission(login string, expectID *string) (*adapters.RepoPermission, error)
	AddLabel(K, string) ([]string, error)
	RemoveLabel(K, string) ([]string, error)
	AddComment(K, string) (*adapters.Comment, error)
}

func trackerCall[K any](t issues[K], key K, name string, a args) (any, error) {
	switch name {
	case "get_issue":
		return t.GetIssue(key)
	case "list_comments":
		return t.ListComments(key)
	case "list_label_events":
		return t.ListLabelEvents(key)
	case "team_membership":
		return t.TeamMembership(a.str(0), a.str(1), a.str(2), a.optStr(3))
	case "user_permission":
		return t.UserPermission(a.str(0), a.optStr(1))
	case "add_label":
		return t.AddLabel(key, a.str(1))
	case "remove_label":
		return t.RemoveLabel(key, a.str(1))
	case "add_comment":
		return t.AddComment(key, a.str(1))
	}
	return nil, errors.New("unknown call")
}

func hostCall(h *adapters.GitHubHost, name string, a args) (any, error) {
	switch name {
	case "branch_head":
		return h.BranchHead(a.str(0))
	case "default_branch_head":
		return h.DefaultBranchHead()
	case "download_tarball":
		return h.DownloadTarball(a.str(0), a.str(1), a.num(2))
	case "get_pull":
		return h.GetPull(a.num(0))
	case "list_pulls_for_head":
		return h.ListPullsForHead(a.str(0))
	case "list_reviews":
		return h.ListReviews(a.num(0))
	case "create_pull":
		return h.CreatePull(a.str(0), a.str(1), a.str(2), a.str(3))
	case "set_status":
		return h.SetStatus(a.str(0), a.str(1), a.str(2), a.optStr(3))
	case "commit_pusher":
		return h.CommitPusher(a.str(0), a.str(1))
	}
	return nil, errors.New("unknown call")
}

func connect(q request) (any, error) {
	fake, err := url.Parse(q.str("fake"))
	if err != nil {
		return nil, err
	}
	logs, sleeps, results := []any{}, []any{}, []any{}
	now := number(q.Value("now"))
	options, _ := q.Value("options").(*strictjson.Object)
	limits, _ := q.Value("client").(*strictjson.Object)
	client, err := httpclient.New(q.str("base"), q.str("token"), httpclient.NewTransport(toFake{fake}),
		httpclient.Options{
			MaxBytes:   int64(number(limits.Value("max_bytes"))),
			Attempts:   int(number(limits.Value("attempts"))),
			MaxWait:    number(limits.Value("max_wait")),
			WaitBudget: number(limits.Value("wait_budget")),
			Plain:      limits.Value("github") == false,
			Sleep:      func(s float64) { sleeps = append(sleeps, math.Round(s*1e6)/1e6) },
			Now:        func() float64 { return now },
			Log:        func(line string) { logs = append(logs, line) },
		})
	var tracker *adapters.GitHubTracker
	var host *adapters.GitHubHost
	var youtrack *adapters.YouTrackTracker
	option := func(key string) string { s, _ := options.Value(key).(string); return s }
	pages := int(number(options.Value("max_pages")))
	if err == nil {
		switch q.str("adapter") {
		case "tracker":
			tracker, err = adapters.NewGitHubTracker(client, option("repo"), pages)
		case "host":
			context := adapters.DefaultStatusContext
			if options.Has("status_context") {
				context = option("status_context")
			}
			host, err = adapters.NewGitHubHost(client, option("repo"), context, pages)
		case "youtrack":
			youtrack, err = adapters.NewYouTrackTracker(client, option("state_field"), option("bot_id"), pages)
		}
	}
	calls, _ := q.Value("calls").([]any)
	if err != nil {
		results, calls = append(results, problem(err)), nil
	}
	for _, c := range calls {
		list, _ := c.([]any)
		name, a := args(list).str(0), args(list[1:])
		var value any
		switch {
		case tracker != nil && name != "team_membership" && name != "user_permission":
			value, err = trackerCall[int64](tracker, a.num(0), name, a)
		case tracker != nil:
			value, err = trackerCall[int64](tracker, 0, name, a)
		case host != nil:
			value, err = hostCall(host, name, a)
		case youtrack != nil:
			value, err = trackerCall[string](youtrack, a.str(0), name, a)
		default:
			value, err = clientCall(client, name, a)
		}
		if err != nil {
			results = append(results, problem(err))
		} else {
			results = append(results, object("ok", plain(value)))
		}
	}
	return object("results", results, "log", logs, "sleeps", sleeps), nil
}

// trackerKey says which keys a configured tracker accepts, and what it builds.
func trackerKey(q request) (any, error) {
	cfg, _, err := config.Effective(q.Value("config"))
	if err != nil {
		return nil, err
	}
	keys := []any{}
	for _, key := range toStrings(q.Value("keys")) {
		if _, err := trackers.CheckKey(cfg, key); err != nil {
			keys = append(keys, problem(err))
			continue
		}
		var ref any = key
		if n, ok := new(big.Int).SetString(key, 10); ok {
			ref = n
		}
		keys = append(keys, object("ok", ref))
	}
	var made any
	if _, client, err := trackers.Make(cfg, q.str("token"), nil, nil); err != nil {
		made = problem(err)
	} else {
		made = object("ok", []any{client.BaseURL, client.GitHub})
	}
	return object("keys", keys, "make", made), nil
}
