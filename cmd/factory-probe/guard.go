package main

// The probe ops of the guard and fetch, and `factory-probe cli`: the command
// line with calls to api.github.com and to the test's YouTrack site sent to
// local fakes. The Python twins are tests/blackbox/probe_guard.py and
// launch_py.py.

import (
	"errors"
	"math/big"
	"net/http"
	"net/url"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/adapters"
	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/cli"
	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/effects"
	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/envcheck"
	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/fetch"
	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/guard"
	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/httpclient"
	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/markers"
	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/roles"
	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/snapshot"
	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/strictjson"
)

// testHosts are the hosts a test may fake, by the variable that names the fake.
var testHosts = map[string]string{"FACTORY_TEST_GITHUB": "api.github.com",
	"FACTORY_TEST_YOUTRACK": "yt.example.test"}

// toFakes sends `https://<host>/path` to `<fake of the host>/path`. It knows
// no other host.
type toFakes map[string]*url.URL

func (f toFakes) RoundTrip(r *http.Request) (*http.Response, error) {
	fake := f[r.URL.Host]
	if r.URL.Scheme != "https" || fake == nil {
		return nil, errors.New("the test starter does not know " + r.URL.Host)
	}
	out := r.Clone(r.Context())
	out.URL = &url.URL{Scheme: fake.Scheme, Host: fake.Host, Path: r.URL.Path, RawPath: r.URL.RawPath,
		RawQuery: r.URL.RawQuery}
	out.Host = ""
	return httpclient.DefaultRoundTripper().RoundTrip(out)
}

func runCLI(args []string) int {
	var environ []string
	var options cli.Options
	fakes := toFakes{}
	for _, line := range os.Environ() {
		name, value, _ := strings.Cut(line, "=")
		if name == "FACTORY_TEST_ANTHROPIC" {
			options.ModelUpstream = value
			continue
		}
		host := testHosts[name]
		if host == "" { // unknown FACTORY_* names abort a job
			environ = append(environ, line)
			continue
		}
		fake, err := url.Parse(value)
		if err != nil {
			os.Stderr.WriteString("bad " + name + "\n")
			return 1
		}
		fakes[host] = fake
	}
	options.Transport = httpclient.NewTransport(fakes)
	if fakes["api.github.com"] == nil { // fail closed: a test starter never uses the real network
		os.Stderr.WriteString("factory-probe cli needs FACTORY_TEST_GITHUB\n")
		return 1
	}
	if options.ModelUpstream == "" { // fail closed, as for GitHub
		options.ModelUpstream = "http://127.0.0.1:9"
	}
	return cli.Run(args, environ, os.Stdout, os.Stderr, options)
}

// --- decoding ------------------------------------------------------------------

func object1(v any) *strictjson.Object {
	o, _ := v.(*strictjson.Object)
	return o
}

func text(o *strictjson.Object, key string) string {
	s, _ := o.Value(key).(string)
	return s
}

func flag(o *strictjson.Object, key string) bool { return o.Value(key) == true }

func intOf(o *strictjson.Object, key string) int64 {
	n, ok := o.Value(key).(*big.Int)
	if !ok {
		return 0
	}
	return n.Int64()
}

func optionalNumber(o *strictjson.Object, key string) *int64 {
	if _, ok := o.Value(key).(*big.Int); !ok {
		return nil
	}
	n := intOf(o, key)
	return &n
}

func each(v any) []*strictjson.Object {
	list, _ := v.([]any)
	out := []*strictjson.Object{}
	for _, e := range list {
		out = append(out, object1(e))
	}
	return out
}

func set(v any) map[string]bool {
	out := map[string]bool{}
	list, _ := v.([]any)
	for _, e := range list {
		s, _ := e.(string)
		out[s] = true
	}
	return out
}

func memberSets(v any) roles.Members {
	o, out := object1(v), roles.Members{}
	if o != nil {
		for _, name := range o.Keys {
			out[name] = set(o.Value(name))
		}
	}
	return out
}

func decodeSnapshot(o *strictjson.Object) *guard.Snapshot {
	s := &guard.Snapshot{Key: text(o, "key"), RunID: text(o, "run_id"), Ref: text(o, "ref"), Now: intOf(o, "now"),
		Config: object1(o.Value("config")), Title: text(o, "title"), Body: text(o, "body"), Reporter: text(o, "reporter"),
		IssueOpen: flag(o, "issue_open"), Labels: roles.Strings(o, "labels"),
		BodyEditedAt: optionalNumber(o, "body_edited_at"), GroupMembers: memberSets(o.Value("group_members")),
		BranchHead: text(o, "branch_head"), Commits: map[string]guard.Commit{},
		OnDefaultBranch: set(o.Value("on_default_branch")), FilesHashes: map[string]string{},
		DefaultHead: text(o, "default_head"), PhaseHint: text(o, "phase_hint"), FrameworkHint: text(o, "framework_hint")}
	for _, e := range each(o.Value("label_events")) {
		s.LabelEvents = append(s.LabelEvents, guard.LabelEvent{ID: text(e, "id"), Actor: text(e, "actor"),
			ActorIsBot: flag(e, "actor_is_bot"), Label: text(e, "label"), Added: flag(e, "added"), At: intOf(e, "at")})
	}
	for _, c := range each(o.Value("comments")) {
		s.Comments = append(s.Comments, guard.Comment{ID: text(c, "id"), Author: text(c, "author"),
			AuthorIsBot: flag(c, "author_is_bot"), Body: text(c, "body"), At: intOf(c, "at"), Edited: flag(c, "edited"),
			EditedAt: optionalNumber(c, "edited_at")})
	}
	commits := object1(o.Value("commits"))
	for _, sha := range commits.Keys {
		c := object1(commits.Value(sha))
		s.Commits[sha] = guard.Commit{SHA: text(c, "sha"), Parents: roles.Strings(c, "parents"),
			Added: roles.Strings(c, "added"), Changed: roles.Strings(c, "changed")}
	}
	hashes := object1(o.Value("files_hashes"))
	for _, sha := range hashes.Keys {
		s.FilesHashes[sha] = text(hashes, sha)
	}
	if pr := object1(o.Value("pr")); pr != nil {
		s.PR = &guard.PullRequest{Number: intOf(pr, "number"), Open: flag(pr, "open"), Merged: flag(pr, "merged")}
	}
	return s
}

func orNil(s string) any {
	if s == "" {
		return nil
	}
	return s
}

func pairs(fields []markers.Field) any {
	if fields == nil {
		return nil
	}
	out := []any{}
	for _, f := range fields {
		out = append(out, []any{f.Name, f.Value})
	}
	return out
}

func decision(d guard.Decision) any {
	actions := []any{}
	for _, a := range d.Actions {
		actions = append(actions, object("kind", a.Kind, "marker_kind", orNil(a.MarkerKind), "state", orNil(a.State),
			"fields", pairs(a.Fields)))
	}
	var file any
	if d.GuardFile != nil {
		items := []any{}
		for _, key := range d.GuardFile.Keys {
			items = append(items, []any{key, d.GuardFile.Value(key)})
		}
		file = items
	}
	return object("outcome", d.Outcome, "exit_code", big.NewInt(int64(d.ExitCode)), "reason", d.Reason,
		"phase", orNil(d.Phase), "actions", actions, "guard_file", file)
}

func optionalTime(o *strictjson.Object, key string) *time.Time {
	if o.Value(key) == nil {
		return nil
	}
	at, err := time.Parse(time.RFC3339Nano, text(o, key))
	if err != nil {
		panic(err)
	}
	return &at
}

func actorOf(v any) adapters.Actor {
	o := object1(v)
	a := adapters.Actor{Login: text(o, "login"), Kind: adapters.ActorKind(text(o, "kind"))}
	if id, ok := o.Value("id").(string); ok {
		a.ID = &id
	}
	return a
}

func fetchBuild(q request) (any, error) {
	i := object1(q.Value("issue"))
	issue := &adapters.Issue{Number: intOf(i, "number"), Title: text(i, "title"), Body: text(i, "body"),
		State: text(i, "state"), Author: actorOf(i.Value("author"))}
	if key, ok := i.Value("key").(string); ok {
		issue.Key = &key
	}
	var comments []adapters.Comment
	for _, c := range each(q.Value("comments")) {
		var id any = text(c, "id")
		if _, ok := c.Value("id").(*big.Int); ok {
			id = intOf(c, "id")
		}
		comments = append(comments, adapters.Comment{ID: id, Author: actorOf(c.Value("author")), Body: text(c, "body"),
			CreatedAt: *optionalTime(c, "created_at"), UpdatedAt: *optionalTime(c, "updated_at"),
			LastEditedAt: optionalTime(c, "last_edited_at")})
	}
	ticket, doc, err := fetch.Build(object1(q.Value("guard")), object1(q.Value("cfg")), issue, comments,
		memberSets(q.Value("members")))
	var failed *fetch.Failed
	if errors.As(err, &failed) {
		code := int64(3)
		if failed.Bug {
			code = 1
		}
		return object("exit", big.NewInt(code), "message", failed.Message), nil
	}
	if err != nil {
		return nil, err
	}
	dump := func(v any) string { return strictjson.Dumps(v, strictjson.Style{Indent: true}) + "\n" }
	return object("ticket", dump(ticket), "comments", dump(doc)), nil
}

// guardOp answers the ops of this file. ok is false for any other op.
func guardOp(q request) (value any, ok bool, err error) {
	switch q.str("op") {
	case "decide":
		d, err := guard.Decide(decodeSnapshot(object1(q.Value("snapshot"))))
		if err != nil {
			return nil, true, err
		}
		return decision(d), true, nil
	case "reverify":
		problems, err := guard.Reverify(decodeSnapshot(object1(q.Value("snapshot"))), object1(q.Value("doc")))
		return append([]string{}, problems...), true, err
	case "fetch_build":
		v, err := fetchBuild(q)
		return v, true, err
	case "job_env":
		env := map[string]string{}
		for _, name := range object1(q.Value("env")).Keys {
			env[name] = "1"
		}
		return append([]string{}, envcheck.Check(q.str("job"), env)...), true, nil
	case "codeowners":
		out := []string{}
		for owner := range snapshot.CodeownerLogins(q.str("text")) {
			out = append(out, owner)
		}
		slices.Sort(out)
		return out, true, nil
	case "comment_body":
		var fields []markers.Field
		list, _ := q.Value("fields").([]any)
		for _, e := range list {
			pair := toStrings(e)
			fields = append(fields, markers.Field{Name: pair[0], Value: pair[1]})
		}
		body, err := effects.CommentBody(q.str("kind"), fields, q.str("extra"))
		return body, true, err
	case "change_name":
		return guard.ChangeName(q.str("key")), true, nil
	}
	return nil, false, nil
}
