package blackbox

// Web requests, the trackers and the GitHub code host. Each test runs calls in
// the program's probe against a scripted local fake, then checks results,
// errors, log lines, waits and the requests the fake saw.

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/strictjson"
)

const (
	apiBase   = "https://api.github.com"
	gh        = "api.github.com"
	ghRepo    = "example-org/example-repo"
	ghBase    = gh + "/repos/" + ghRepo
	ghOrg     = gh + "/orgs/example-org/teams/spec-approvers"
	fakeToken = "ghs_FAKEtoken0123456789abcdefSECRET"
	fakeNow   = 1_800_000_000
	fakeSHA   = "aa218f56b14c9653891f9e74264a383fa43fefbd"
	ytSite    = "https://yt.example"
	ytIssue   = "yt.example/api/issues/AH-12"
	ytBot     = "1-9"
	ytMS      = 1_800_000_000_000
)

type connected struct {
	t           *testing.T
	fake        *fakeAPI
	base, token string
}

func newConnected(t *testing.T) *connected {
	c := &connected{t: t, fake: newFakeAPI(t), base: apiBase, token: fakeToken}
	t.Cleanup(func() {
		if unknown := c.fake.unknownRoutes(); len(unknown) > 0 {
			t.Errorf("asked for something the fake does not serve: %q", unknown)
		}
	})
	return c
}

// opts choose the adapter. `client` sets limits of the HTTP client.
type opts struct {
	adapter         string
	options, client map[string]any
}

var (
	trackerOpts = opts{adapter: "tracker", options: map[string]any{"repo": ghRepo}}
	hostOpts    = opts{adapter: "host", options: map[string]any{"repo": ghRepo}}
)

func (c *connected) with(t *testing.T) *connected {
	d := *c
	d.t = t
	return &d
}

func (c *connected) fixture(name string) string {
	return readFile(c.t, filepath.Join(fixtures, "github", name))
}

func (c *connected) served(name string, status int, headers ...string) answer {
	return answer{status: status, body: c.fixture(name), headers: pairs(headers)}
}

func (c *connected) doc(v any, status int, headers ...string) answer {
	return answer{status: status, body: toJSON(c.t, v), headers: pairs(headers)}
}

func pairs(p []string) map[string]string {
	m := map[string]string{}
	for i := 0; i < len(p); i += 2 {
		m[p[i]] = p[i+1]
	}
	return m
}

func (c *connected) run(o opts, calls ...[]any) *strictjson.Object {
	c.t.Helper()
	if o.adapter == "" {
		o.adapter = "client"
	}
	list := []any{}
	for _, call := range calls {
		list = append(list, call)
	}
	request := obj("op", "connect", "fake", c.fake.url, "base", c.base, "token", c.token, "adapter", o.adapter,
		"options", orEmpty(o.options), "client", orEmpty(o.client), "now", fakeNow, "calls", list)
	got := probe(c.t, []any{request})[0].(*strictjson.Object)
	out, ok := got.Value("ok").(*strictjson.Object)
	if !ok {
		c.t.Fatalf("the probe failed: %s", canon(got))
	}
	secret := c.token
	if secret == "" {
		secret = fakeToken
	}
	lacks(c.t, canon(out.Value("results")), secret)
	lacks(c.t, canon(out.Value("log")), secret)
	return out
}

func orEmpty(m map[string]any) map[string]any {
	if m == nil {
		return map[string]any{}
	}
	return m
}

func (c *connected) one(o opts, call ...any) *strictjson.Object {
	c.t.Helper()
	return dig(c.run(o, call), "results", 0).(*strictjson.Object)
}

func (c *connected) okWith(o opts, call ...any) any {
	c.t.Helper()
	got := c.one(o, call...)
	v, ok := got.Get("ok")
	if !ok {
		c.t.Fatalf("%v: %s", call, canon(got))
	}
	return v
}

func (c *connected) ok(call ...any) any {
	c.t.Helper()
	return c.okWith(opts{}, call...)
}

// refusal is what an expected error says. Kind "" means HttpError. Status nil
// is not checked, noStatus means the error has none.
type refusal struct {
	kind, says string
	status     any
}

const noStatus = "no status"

func (c *connected) refusedWith(o opts, want refusal, call ...any) *strictjson.Object {
	c.t.Helper()
	got := c.one(o, call...)
	if want.kind == "" {
		want.kind = "HttpError"
	}
	if got.Value("kind") != want.kind {
		c.t.Errorf("%v: %s, want kind %s", call, canon(got), want.kind)
		return got
	}
	text, _ := got.Value("error").(string)
	contains(c.t, text, want.says)
	if want.kind != "ValueError" {
		equal(c.t, got.Value("exit"), 5)
	}
	switch want.status {
	case nil:
	case noStatus:
		equal(c.t, got.Value("status"), nil)
	default:
		equal(c.t, got.Value("status"), want.status)
	}
	return got
}

func (c *connected) refused(want refusal, call ...any) *strictjson.Object {
	c.t.Helper()
	return c.refusedWith(opts{}, want, call...)
}

func errorText(o *strictjson.Object) string {
	s, _ := o.Value("error").(string)
	return s
}

func sleeps(out *strictjson.Object) any { return out.Value("sleeps") }

func calls(call ...any) []any { return call }

// --- the client --------------------------------------------------------------

func TestClientRefusesABaseOrAToken(t *testing.T) {
	c := newConnected(t)
	for _, base := range []string{"http://api.github.com", "https://", "https://api.github.com?x=1",
		"https://api.github.com#f"} {
		c.base = base
		c.refused(refusal{says: "plain https://"}, "get", "/x")
	}
	c.base = apiBase
	for _, token := range []string{"", "a b", "abc\r\nX-Evil: 1", "é"} {
		c.token = token
		contains(t, errorText(c.one(opts{}, "get", "/x")), "the token is empty")
	}
	equal(t, c.fake.routes(), []any(nil))
}

func TestClientHeaders(t *testing.T) {
	c := newConnected(t)
	c.fake.on("GET "+ghBase, c.served("repo.json", 200))
	equal(t, dig(c.ok("get", "/repos/"+ghRepo), "default_branch"), "main")
	sent := c.fake.requests()[0].headers
	for name, want := range map[string]string{"Authorization": "Bearer " + fakeToken,
		"Accept": "application/vnd.github+json", "X-Github-Api-Version": "2022-11-28",
		"User-Agent": "atra-agent-factory", "Accept-Encoding": "identity", "Content-Type": ""} {
		same(t, sent.Get(name), want)
	}
}

func TestClientParamsAndBodyEncoding(t *testing.T) {
	c := newConnected(t)
	c.fake.json(t, "GET "+gh+"/x?q=a+b%26c%2Fd%3A%24~&n=7", obj(), 200, nil)
	c.fake.json(t, "POST "+gh+"/x", obj(), 201, nil)
	out := c.run(opts{}, calls("get", "/x", obj("q", "a b&c/d:$~", "n", 7)),
		calls("request_json", "POST", "/x", obj("body", obj("a", "é<", "b", arr(1, 2.5, nil, true)))))
	equal(t, dig(out, "results", 1), obj("ok", obj("status", 201, "data", obj())))
	sent := c.fake.requests()[1]
	same(t, string(sent.body), `{"a": "é<", "b": [1, 2.5, null, true]}`)
	same(t, sent.headers.Get("Content-Type"), "application/json")
}

func TestClientAPathMustStartWithOneSlash(t *testing.T) {
	c := newConnected(t)
	for _, path := range []string{"x", "//evil.example/x"} {
		c.refused(refusal{says: "single /"}, "get", path)
	}
	equal(t, c.fake.routes(), []any(nil))
}

func TestClientStatuses(t *testing.T) {
	c := newConnected(t)
	for _, s := range []struct {
		status     int
		name, kind string
	}{{404, "error-not-found.json", "NotFound"}, {410, "error-not-found.json", "NotFound"},
		{403, "error-forbidden.json", "AccessDenied"}, {401, "error-forbidden.json", ""},
		{422, "error-forbidden.json", ""}} {
		path := fmt.Sprintf("/x%d", s.status)
		c.fake.on("GET "+gh+path, c.served(s.name, s.status))
		c.refused(refusal{kind: s.kind, status: s.status, says: "GET api.github.com" + path + ": "}, "get", path)
	}
	c.fake.on("DELETE "+gh+"/gone", answer{status: 204})
	equal(t, c.ok("request_json", "DELETE", "/gone", obj()), obj("status", 204, "data", nil))
}

func TestClientErrorDetailIsShortOneLineAndRedacted(t *testing.T) {
	c := newConnected(t)
	c.fake.json(t, "GET "+gh+"/x", obj("message", "bad\n"+fakeToken+" é"+strings.Repeat("y", 300)), 401, nil)
	text := errorText(c.refused(refusal{status: 401}, "get", "/x"))
	if !strings.HasPrefix(text, "GET api.github.com/x: status 401: bad?[redacted] ?yyy") || len([]rune(text)) >= 280 {
		t.Error(text)
	}
}

func TestClientServerErrorRetried(t *testing.T) {
	c := newConnected(t)
	c.fake.on("GET "+ghBase, c.served("error-server.json", 502), c.served("repo.json", 200))
	out := c.run(opts{}, calls("get", "/repos/"+ghRepo))
	equal(t, sleeps(out), arr(1.0))
	line := "GET " + gh + "/repos/" + ghRepo
	equal(t, out.Value("log"), arr(line+" -> 502 (attempt 1)", line+": status 502; retrying in 1.0 s",
		line+" -> 200 (attempt 2)"))
}

func TestClientServerErrorGivesUp(t *testing.T) {
	c := newConnected(t)
	c.fake.on("GET "+gh+"/x", c.served("error-server.json", 500))
	out := c.run(opts{}, calls("get", "/x"))
	equal(t, sleeps(out), arr(1.0, 2.0, 4.0))
	equal(t, dig(out, "results", 0, "status"), 500)
	same(t, len(c.fake.routes()), 4)
}

func TestClientPostIsNotSentTwiceAfterAServerError(t *testing.T) {
	c := newConnected(t)
	c.fake.on("POST "+gh+"/x", c.served("error-server.json", 502))
	c.refused(refusal{status: 502}, "request_json", "POST", "/x", obj("body", obj()))
	same(t, len(c.fake.routes()), 1)
}

func TestClientPostIsRetriedAfter429(t *testing.T) {
	c := newConnected(t)
	c.fake.on("POST "+gh+"/x", c.served("error-rate-limited.json", 429, "Retry-After", "2"),
		c.served("comment-created.json", 201))
	out := c.run(opts{}, calls("request_json", "POST", "/x", obj("body", obj())))
	equal(t, sleeps(out), arr(2.0))
	equal(t, dig(out, "results", 0, "ok", "status"), 201)
}

func TestClientWaitsFromHeaders(t *testing.T) {
	reset := fmt.Sprint(fakeNow + 10)
	for _, w := range []struct {
		name    string
		status  int
		headers []string
		sleeps  float64
	}{
		{"date", 429, []string{"Retry-After", "Fri, 15 Jan 2027 08:00:05 GMT"}, 5},
		{"past", 429, []string{"Retry-After", "Fri, 15 Jan 2027 07:00:00 GMT"}, 0},
		{"junk", 429, []string{"Retry-After", "soon"}, 1},
		{"reset", 403, []string{"x-ratelimit-remaining", "0", "x-ratelimit-reset", reset}, 11},
		{"secondary", 403, []string{"Retry-After", "5"}, 5},
		{"rfc850", 429, []string{"Retry-After", "Friday, 15-Jan-27 08:00:30 GMT"}, 30},
		{"asctime", 429, []string{"Retry-After", "Fri Jan 15 08:00:30 2027"}, 30},
		{"no zone", 429, []string{"Retry-After", "Fri, 15 Jan 2027 08:00:30"}, 30},
		{"us zone", 429, []string{"Retry-After", "Fri, 15 Jan 2027 03:00:30 EST"}, 30},
		{"bare429", 429, nil, 1},
	} {
		t.Run(w.name, func(t *testing.T) {
			c := newConnected(t)
			path := "/" + strings.ReplaceAll(w.name, " ", "-")
			c.fake.on("GET "+gh+path, c.served("error-rate-limited.json", w.status, w.headers...), c.doc(arr(), 200))
			equal(t, sleeps(c.run(opts{}, calls("get", path))), arr(w.sleeps))
		})
	}
}

func TestClientWaitOverTheCapFailsAtOnce(t *testing.T) {
	c := newConnected(t)
	for _, w := range []struct {
		name    string
		status  int
		headers []string
	}{{"a", 429, []string{"Retry-After", "3600"}},
		{"b", 403, []string{"x-ratelimit-remaining", "0", "x-ratelimit-reset", fmt.Sprint(fakeNow + 3000)}}} {
		c.fake.on("GET "+gh+"/"+w.name, c.served("error-rate-limited.json", w.status, w.headers...))
		c.refused(refusal{says: "rate limited; the server asks to wait", status: w.status}, "get", "/"+w.name)
	}
	same(t, len(c.fake.routes()), 2)
}

func TestClientRateLimitOnTheLastAttempt(t *testing.T) {
	c := newConnected(t)
	c.fake.on("GET "+gh+"/x", c.served("error-rate-limited.json", 429, "Retry-After", "1"))
	c.refusedWith(opts{client: map[string]any{"attempts": 2}},
		refusal{says: "rate limited (status 429)", status: 429}, "get", "/x")
}

func TestClientWaitBudget(t *testing.T) {
	c := newConnected(t)
	c.fake.on("GET "+gh+"/x", c.served("error-rate-limited.json", 429, "Retry-After", "50"))
	out := c.run(opts{client: map[string]any{"wait_budget": 80}}, calls("get", "/x"))
	equal(t, sleeps(out), arr(50.0))
	contains(t, dig(out, "results", 0, "error").(string), "gave up after waiting 50 s (status 429)")
}

func TestClientDroppedConnection(t *testing.T) {
	c := newConnected(t)
	c.fake.on("GET "+gh+"/x", answer{drop: true}, answer{drop: true}, c.doc(arr("a"), 200))
	out := c.run(opts{}, calls("get", "/x"))
	equal(t, sleeps(out), arr(1.0, 2.0))
	equal(t, dig(out, "results", 0), obj("ok", arr("a")))
	c.fake.on("POST "+gh+"/y", answer{drop: true})
	c.refused(refusal{status: noStatus,
		says: "POST api.github.com/y: no response (RemoteDisconnected) after 1 attempt(s)"},
		"request_json", "POST", "/y", obj("body", obj()))
}

func TestClientSizeCaps(t *testing.T) {
	c := newConnected(t)
	small := opts{client: map[string]any{"max_bytes": 5}}
	c.fake.on("GET "+gh+"/declared", answer{body: "[1,2,3,4]"})
	c.refusedWith(small, refusal{says: "response is 9 bytes, over the cap of 5"}, "get", "/declared")
	c.fake.on("GET "+gh+"/streamed", answer{body: "[1,2,3,4]", noLength: true})
	c.refusedWith(small, refusal{says: "response is over the cap of 5 bytes"}, "get", "/streamed")
	c.fake.on("GET "+gh+"/fits", answer{body: "[123]"})
	equal(t, c.okWith(small, "get", "/fits"), arr(123))
}

func TestClientBadJSON(t *testing.T) {
	c := newConnected(t)
	for _, bad := range []struct{ name, body, says string }{
		{"dup", c.fixture("invalid-json.txt"), "duplicate key"},
		{"cut", c.fixture("truncated-json.txt"), "not valid JSON"},
		{"latin", "[\"\xff\"]", "response is not UTF-8"},
	} {
		c.fake.on("GET "+gh+"/"+bad.name, answer{body: bad.body})
		c.refused(refusal{says: bad.says, status: 200}, "get", "/"+bad.name)
	}
	c.fake.on("GET "+gh+"/empty", answer{})
	equal(t, c.ok("get", "/empty"), nil)
}

// --- pagination and redirects -------------------------------------------------

func TestPaginationFollowsNext(t *testing.T) {
	c := newConnected(t)
	next := apiBase + "/repositories/123/timeline?per_page=100&page=2"
	c.fake.on("GET "+gh+"/t?per_page=100", c.served("timeline-page1.json", 200,
		"Link", "<"+next+`>; rel="next", <`+next+`>; rel="last"`))
	c.fake.on("GET "+gh+"/repositories/123/timeline?per_page=100&page=2", c.served("timeline-page2.json", 200))
	same(t, len(c.ok("paginate", "/t", nil, 20).([]any)), 9)
}

func TestPaginationANextLinkElsewhereIsRefused(t *testing.T) {
	c := newConnected(t)
	c.fake.json(t, "GET "+gh+"/t?per_page=100", arr(), 200,
		map[string]string{"Link": `<https://evil.example/x>; rel="next"`})
	c.refused(refusal{says: "refused host evil.example"}, "paginate", "/t", nil, 20)
}

func TestPaginationAnEmptyNextLinkNeverTruncates(t *testing.T) {
	c := newConnected(t)
	c.fake.json(t, "GET "+gh+"/t?per_page=100", arr(1), 200, map[string]string{"Link": `<>; rel="next"`})
	c.refused(refusal{says: "refused a URL that is not https"}, "paginate", "/t", nil, 3)
}

func TestPaginationOddWhiteSpaceInALinkNeverTruncates(t *testing.T) {
	c := newConnected(t)
	// One Latin-1 byte each, white space to Python.
	for n, space := range []string{"\xa0", "\x85"} {
		first, next := fmt.Sprintf("/s%d", n), fmt.Sprintf("/p%d", n)
		c.fake.json(t, "GET "+gh+first+"?per_page=100", arr(1), 200,
			map[string]string{"Link": "<" + apiBase + next + ">;" + space + `rel="next"`})
		c.fake.json(t, "GET "+gh+next, arr(2), 200, nil)
		equal(t, c.ok("paginate", first, nil, 3), arr(1, 2))
	}
}

func TestPaginationPageCapAndShape(t *testing.T) {
	c := newConnected(t)
	c.fake.json(t, "GET "+gh+"/t?per_page=100", arr(), 200,
		map[string]string{"Link": "<" + apiBase + `/t?per_page=100>; rel="next"`})
	c.refused(refusal{says: "more than 3 pages"}, "paginate", "/t", nil, 3)
	c.fake.json(t, "GET "+gh+"/o?per_page=100", obj(), 200, nil)
	c.refused(refusal{says: "expected a list"}, "paginate", "/o", nil, 3)
}

func TestRedirectSameHostKeepsTheToken(t *testing.T) {
	c := newConnected(t)
	for n, location := range []string{apiBase + "/moved", "/moved", "moved"} {
		path := fmt.Sprintf("/r%d", n)
		c.fake.on("GET "+gh+path, answer{status: 301, headers: map[string]string{"Location": location}})
		c.fake.json(t, "GET "+gh+"/moved", arr("ok"), 200, nil)
		equal(t, c.ok("get", path), arr("ok"))
		sent := c.fake.requests()
		same(t, sent[len(sent)-1].headers.Get("Authorization"), "Bearer "+fakeToken)
	}
}

func TestRedirectRefusedTargets(t *testing.T) {
	c := newConnected(t)
	cases := [][2]string{
		{"https://evil.example/r?token=abc", "refused host evil.example"},
		{"http://api.github.com/x", "not https: api.github.com/x"},
		{"https://api.github.com:8443/x", "credentials or a port"},
		{"https://user:pw@api.github.com/x", "credentials or a port"},
		{"https://api.github.com:99999/x", "malformed URL"},
		{"https://api.github.com:abc/x", "malformed URL"},
	}
	for n, x := range cases {
		path := fmt.Sprintf("/r%d", n)
		c.fake.on("GET "+gh+path, answer{status: 302, headers: map[string]string{"Location": x[0]}})
		text := errorText(c.refused(refusal{says: x[1]}, "get", path))
		lacks(t, text, "abc")
		lacks(t, text, "pw")
	}
	same(t, len(c.fake.routes()), len(cases))
}

func TestRedirectALookAlikeHostGetsNothing(t *testing.T) {
	c := newConnected(t)
	// U+0130 lower-cases to a plain `i` in some languages: the host would pass
	// as api.github.com. The header carries the UTF-8 bytes.
	for n, host := range []string{"api.g\u0130thub.com", "api.g%C4%B0thub.com", "api.github.co\uff4d"} {
		path := fmt.Sprintf("/t%d", n)
		c.fake.json(t, "GET "+gh+path+"?per_page=100", arr(), 200,
			map[string]string{"Link": "<https://" + host + `/x>; rel="next"`})
		c.refused(refusal{}, "paginate", path, nil, 3)
	}
	same(t, len(c.fake.routes()), 3)
}

func TestRedirectAPostIsNeverRedirected(t *testing.T) {
	c := newConnected(t)
	c.fake.on("POST "+gh+"/x", answer{status: 307, headers: map[string]string{"Location": apiBase + "/y"}})
	c.refused(refusal{says: "refused a redirect of a POST", status: 307},
		"request_json", "POST", "/x", obj("body", obj()))
}

func TestRedirectLoopAndMissingLocation(t *testing.T) {
	c := newConnected(t)
	c.fake.on("GET "+gh+"/loop", answer{status: 302, headers: map[string]string{"Location": apiBase + "/loop"}})
	c.refused(refusal{says: "too many redirects", status: 302}, "get", "/loop")
	same(t, len(c.fake.routes()), 4)
	c.fake.on("GET "+gh+"/none", answer{status: 302})
	c.refused(refusal{says: "no Location"}, "get", "/none")
}

// --- GitHub issue #52: the second review of the GH-37 fixes ------------------

func TestReviewACutErrorMessageKeepsNoPartOfTheToken(t *testing.T) {
	c := newConnected(t)
	message := strings.Repeat("a", 170) + fakeToken + "tail"
	c.fake.json(t, "GET "+gh+"/x", obj("message", message), 404, nil)
	c.fake.json(t, "POST "+gh+"/graphql", obj("errors", arr(obj("message", message))), 200, nil)
	for _, call := range [][]any{calls("get", "/x"), calls("graphql", "q", obj())} {
		text := dig(c.run(opts{}, call), "results", 0, "error").(string)
		contains(t, text, strings.Repeat("a", 170)+"[redacted]tail")
		lacks(t, text, fakeToken[:12])
	}
}

func TestReviewARedirectWithANonASCIIPathIsNotFollowed(t *testing.T) {
	c := newConnected(t)
	c.fake.on("GET "+gh+"/r", answer{status: 302, headers: map[string]string{"Location": apiBase + "/\xe4"}})
	c.refused(refusal{}, "get", "/r")
	equal(t, c.fake.routes(), arr("GET "+gh+"/r"))
}

func TestReviewDateFormsOfRetryAfter(t *testing.T) {
	// Now is Fri, 15 Jan 2027 08:00:00 GMT.
	const day = "Fri, 15 Jan 2027"
	c := newConnected(t)
	number := 0
	check := func(value string, wait float64) {
		path := fmt.Sprintf("/d%d", number)
		number++
		c.fake.on("GET "+gh+path, answer{status: 429, headers: map[string]string{"Retry-After": value}},
			c.doc(obj(), 200))
		t.Run(value, func(t *testing.T) {
			equal(t, sleeps(c.with(t).run(opts{}, calls("get", path))), arr(wait))
		})
	}
	for _, value := range []string{day + " 08:00:30 Z", day + " 08:00:30 CET", day + " 08:00:30 JST",
		"Fri, 15-Jan-2027 08:00:30 GMT", "Fri, 15-Jan-27 08:00:30 GMT", "Fri, 15 January 2027 08:00:30 GMT",
		"Fri Jan 15 08:00:30 GMT 2027", "Fri 15 Jan 2027 08:00:30 GMT", day + " 08:00:30 +01:00",
		day + " 08.00.30 GMT", day + " 09:00:30 +0100", "Jan 15 2027 08:00:30"} {
		check(value, 30)
	}
	// Not a date: the normal backoff.
	for _, value := range []string{day + " 08:00:30.5 GMT", day + " 08:00:30 +2400", "Fri, 30 Feb 2027 08:00:30 GMT",
		day + " 24:00:00 GMT", "soon"} {
		check(value, 1)
	}
}

func TestReviewOtherFormsOfANextLinkNeverTruncate(t *testing.T) {
	c := newConnected(t)
	for number, params := range []string{`Rel="next"`, "REL=next", `rel="NEXT"`, `title*=UTF-8''a; rel="next"`,
		`x1=a; rel="next"`, `title="a\"b"; rel="next"`, `;; rel="next"`, `crossorigin; rel="next"`} {
		path := fmt.Sprintf("/l%d", number)
		c.fake.on("GET "+gh+path+"?per_page=100",
			c.doc(arr(1), 200, "Link", "<"+apiBase+path+"?page=2>; "+params))
		c.fake.on("GET "+gh+path+"?page=2", c.doc(arr(2), 200))
		equal(t, c.ok("paginate", path, nil, 5), arr(1, 2))
	}
}

func TestReviewAGraphQLErrorTypeThatIsNoTextIsIgnored(t *testing.T) {
	c := newConnected(t)
	for _, kind := range []any{arr(1), obj(), arr("NOT_FOUND")} {
		c.fake.json(t, "POST "+gh+"/graphql", obj("errors", arr(obj("type", kind, "message", "odd"))), 200, nil)
		c.refused(refusal{says: "POST /graphql: odd"}, "graphql", "q", obj())
	}
}

func TestReviewBytesThatAreNotUTF8InAnErrorMessage(t *testing.T) {
	c := newConnected(t)
	for number, x := range [][2]string{{"a\xff\xffb", "a??b"}, {"a\xe2\x82b", "a?b"},
		{"a\xed\xa0\x80b", "a???b"}, {"a\xf0\x9f\x98b", "a?b"}} {
		path := fmt.Sprintf("/u%d", number)
		c.fake.on("GET "+gh+path, answer{status: 401, body: `{"message":"` + x[0] + `"}`})
		text := errorText(c.refused(refusal{}, "get", path))
		if !strings.HasSuffix(text, ": status 401: "+x[1]) {
			t.Error(text)
		}
	}
}

func TestReviewAByteOrderMark(t *testing.T) {
	c := newConnected(t)
	c.fake.on("GET "+gh+"/x", answer{body: "\xef\xbb\xbf{}"})
	c.refused(refusal{says: "GET api.github.com/x: not valid JSON: Unexpected UTF-8 BOM (decode using utf-8-sig) " +
		"at line 1, column 1"}, "get", "/x")
}

func TestReviewAShortBodyThatIsNoGzip(t *testing.T) {
	c := newConnected(t)
	tmp := t.TempDir()
	for number, body := range []string{"xy", "abc", "\x1fx"} {
		path, dest := fmt.Sprintf("/g%d", number), filepath.Join(tmp, fmt.Sprintf("d%d", number))
		c.fake.on("GET "+gh+path, answer{body: body})
		c.refused(refusal{says: "not a valid gzip stream"}, "download", path, dest, 100, arr(), true)
		noFile(t, dest)
	}
}

func noFile(t testing.TB, path string) {
	t.Helper()
	if _, err := os.Stat(path); err == nil {
		t.Errorf("%s must not exist", path)
	}
}

func TestHostAForkSpelledWithTheKelvinSignIsDropped(t *testing.T) {
	c := newConnected(t)
	first := parseJSON(t, c.fixture("pulls-for-head.json")).([]any)[0].(*strictjson.Object)
	head := first.Value("head").(*strictjson.Object)
	head.Set("ref", "factory/7")
	head.Set("repo", obj("full_name", "example-org/\u212ait"))
	c.fake.on("GET "+gh+"/repos/example-org/kit/pulls?"+pullsQuery(), c.doc(arr(first), 200))
	got := c.one(opts{adapter: "host", options: map[string]any{"repo": "example-org/kit"}},
		"list_pulls_for_head", "factory/7")
	equal(t, got, obj("ok", arr()))
}

// urlencode is Python's urlencode: the pairs in this order.
func urlencode(p ...string) string {
	var out []string
	for i := 0; i < len(p); i += 2 {
		out = append(out, url.QueryEscape(p[i])+"="+url.QueryEscape(p[i+1]))
	}
	return strings.Join(out, "&")
}

func pullsQuery() string {
	return urlencode("per_page", "100", "head", "example-org:factory/7", "state", "all", "sort", "created",
		"direction", "asc")
}

// --- GraphQL -----------------------------------------------------------------

func TestGraphQLErrors(t *testing.T) {
	c := newConnected(t)
	for _, x := range []struct {
		answer     answer
		kind, says string
	}{
		{c.served("issue-graphql-not-found.json", 200), "NotFound", "POST /graphql: not found: "},
		{c.served("graphql-forbidden.json", 200), "AccessDenied", "access denied"},
		{c.doc(obj("errors", arr(obj("type", "RATE_LIMITED", "message", "slow\ndown"))), 200), "",
			"POST /graphql: slow?down"},
		{c.doc(obj("errors", arr(1)), 200), "", "POST /graphql: error"},
		{c.doc(obj("errors", "boom", "data", obj("a", 1)), 200), "", "POST /graphql: error"},
		{c.doc(arr(), 200), "", "expected an object"},
		{c.doc(obj("data", nil), 200), "", "no data"},
	} {
		c.fake.on("POST "+gh+"/graphql", x.answer)
		c.refused(refusal{kind: x.kind, says: x.says}, "graphql", "query { x }", obj())
	}
}

func TestGraphQLAQueryIsRetried(t *testing.T) {
	c := newConnected(t)
	c.fake.on("POST "+gh+"/graphql", c.served("error-server.json", 502), c.served("issue-graphql.json", 200))
	got := c.ok("graphql", "query { x }", obj("a", 1)).(*strictjson.Object)
	same(t, got.Has("repository"), true)
	equal(t, parseJSON(t, string(c.fake.requests()[1].body)), obj("query", "query { x }", "variables", obj("a", 1)))
}

// --- downloads ---------------------------------------------------------------

func gzipped(t testing.TB, data []byte) string {
	t.Helper()
	var out bytes.Buffer
	w := gzip.NewWriter(&out)
	_, err := w.Write(data)
	must(t, err)
	must(t, w.Close())
	return out.String()
}

func tarGz(t testing.TB) (string, string) {
	t.Helper()
	var out bytes.Buffer
	w := tar.NewWriter(&out)
	must(t, w.WriteHeader(&tar.Header{Name: "example-repo-aa218f5/README.md", Size: 2048, Mode: 0o644,
		Typeflag: tar.TypeReg, Format: tar.FormatPAX}))
	_, err := w.Write(bytes.Repeat([]byte("x"), 2048))
	must(t, err)
	must(t, w.Close())
	return out.String(), gzipped(t, out.Bytes())
}

const (
	tarballRoute = "GET " + ghBase + "/tarball/" + fakeSHA
	loader       = "codeload.github.com/" + ghRepo + "/legacy.tar.gz/" + fakeSHA + "?token=abc"
)

func newDownload(t *testing.T) (*connected, string) {
	c := newConnected(t)
	c.fake.on(tarballRoute, answer{status: 302, headers: map[string]string{"Location": "https://" + loader}})
	return c, filepath.Join(t.TempDir(), "base.tar")
}

func TestDownloadTarballFromCodeloadWithoutTheToken(t *testing.T) {
	c, dest := newDownload(t)
	plainTar, packed := tarGz(t)
	c.fake.on("GET "+loader, answer{body: packed})
	got := c.okWith(hostOpts, "download_tarball", fakeSHA, dest, 1_000_000)
	sum := sha256.Sum256([]byte(plainTar))
	equal(t, got, obj("path", dest, "sha", fakeSHA, "received_bytes", len(packed), "tar_bytes", len(plainTar),
		"sha256", hex.EncodeToString(sum[:])))
	same(t, readFile(t, dest), plainTar)
	same(t, c.fake.requests()[1].headers.Get("Authorization"), "")
}

func TestDownloadRefusedLeavesNoFile(t *testing.T) {
	plainTar, packed := tarGz(t)
	cases := []struct {
		name, body string
		cap        int
		says       string
	}{
		{"bomb", gzipped(t, make([]byte, 5_000_000)), 100_000, "unpacked size is over the cap"},
		{"declared", packed, 10, fmt.Sprintf("download is %d bytes, over the cap of 10", len(packed))},
		{"cut", packed[:len(packed)-4], 1_000_000, "the gzip stream is truncated"},
		{"trailing", packed + "junk", 1_000_000, "data follows the gzip stream"},
		{"two members", packed + packed, 1_000_000, "data follows the gzip stream"},
		{"plain", plainTar, 1_000_000, "not a valid gzip stream"},
		{"empty", "", 1_000_000, "the gzip stream is truncated"},
		{"reserved flag", packed[:3] + "\x20" + packed[4:], 1_000_000, "not a valid gzip stream"},
		{"not a tar", gzipped(t, []byte("hello")), 1_000_000, "the tarball is not a tar file"},
	}
	for _, x := range cases {
		t.Run(x.name, func(t *testing.T) {
			c, dest := newDownload(t)
			c.fake.on("GET "+loader, answer{body: x.body})
			kind := ""
			if x.name == "not a tar" {
				kind = "ShapeError"
			}
			got := c.refusedWith(hostOpts, refusal{kind: kind, says: x.says}, "download_tarball", fakeSHA, dest, x.cap)
			lacks(t, errorText(got), "abc")
			noFile(t, dest)
		})
	}
}

func TestDownloadStreamedOverTheCap(t *testing.T) {
	c, dest := newDownload(t)
	_, packed := tarGz(t)
	c.fake.on("GET "+loader, answer{body: packed, noLength: true})
	c.refusedWith(hostOpts, refusal{says: "download is over the cap"}, "download_tarball", fakeSHA, dest, 10)
}

func TestDownloadOtherHostsAreRefused(t *testing.T) {
	c, dest := newDownload(t)
	for _, location := range []string{"https://evil.example/a", "http://" + loader} {
		c.fake.on(tarballRoute, answer{status: 302, headers: map[string]string{"Location": location}})
		c.refusedWith(hostOpts, refusal{}, "download_tarball", fakeSHA, dest, 1000)
	}
	equal(t, c.fake.routes(), arr(tarballRoute, tarballRoute))
}

func TestDownloadFullSHAOnly(t *testing.T) {
	c := newConnected(t)
	c.refusedWith(hostOpts, refusal{kind: "ValueError", says: "40-digit"}, "download_tarball", "aa218f5",
		filepath.Join(t.TempDir(), "base.tar"), 1000)
}

func TestDownloadWithoutGunzip(t *testing.T) {
	c := newConnected(t)
	dest := filepath.Join(t.TempDir(), "raw")
	c.fake.on("GET "+gh+"/raw", answer{body: "abcdef"})
	equal(t, c.ok("download", "/raw", dest, 100, arr(), false), arr(6, 6))
	same(t, readFile(t, dest), "abcdef")
}

// --- the GitHub tracker ------------------------------------------------------

func TestTrackerIssue(t *testing.T) {
	c := newConnected(t)
	c.fake.on("POST "+gh+"/graphql", c.served("issue-graphql.json", 200))
	equal(t, c.okWith(trackerOpts, "get_issue", 7), obj(
		"number", 7, "node_id", "I_kwDOAAAAAAAAAAc", "title", "Save a search",
		"body", "## Intent\n\nLet customers save a search, so they find it again faster.\n",
		"labels", arr("enhancement", "factory:intent"), "state", "open",
		"author", obj("id", "1003", "login", "carol", "kind", "User", "is_person", true),
		"created_at", "2026-12-01T09:00:00+00:00", "updated_at", "2026-12-02T10:00:00+00:00",
		"last_edited_at", nil, "edit_count", 0, "key", nil, "ticket_key", "7"))
	sent := parseJSON(t, string(c.fake.requests()[0].body))
	equal(t, dig(sent, "variables"), obj("owner", "example-org", "name", "example-repo", "number", 7))
	contains(t, dig(sent, "query").(string), "userContentEdits(first: 1)")
}

func TestTrackerEditedIssueAndRefusals(t *testing.T) {
	c := newConnected(t)
	c.fake.on("POST "+gh+"/graphql", c.served("issue-graphql-edited.json", 200))
	edited := c.okWith(trackerOpts, "get_issue", 7)
	if dig(edited, "last_edited_at") == nil {
		t.Error("no last_edited_at")
	}
	equal(t, dig(edited, "author", "kind"), "Ghost")
	for _, x := range []struct {
		name   string
		change func(issue *strictjson.Object)
		says   string
	}{
		{"number", func(i *strictjson.Object) { i.Set("number", 8) }, "issue.number differs"},
		{"state", func(i *strictjson.Object) { i.Set("state", "MERGED") }, "neither OPEN nor CLOSED"},
		{"labels", func(i *strictjson.Object) { set(i, true, "labels", "pageInfo", "hasNextPage") },
			"more than 100 labels"},
		{"title", func(i *strictjson.Object) { i.Set("title", nil) },
			"unexpected response shape: issue.title is not a string"},
		{"time", func(i *strictjson.Object) { i.Set("createdAt", "2026-12-01 09:00") }, "not a UTC timestamp"},
	} {
		bad := parseJSON(t, c.fixture("issue-graphql.json"))
		x.change(dig(bad, "data", "repository", "issue").(*strictjson.Object))
		c.fake.on("POST "+gh+"/graphql", c.doc(bad, 200))
		c.refusedWith(trackerOpts, refusal{kind: "ShapeError", says: x.says}, "get_issue", 7)
	}
	c.fake.json(t, "POST "+gh+"/graphql", obj("data", obj("repository", nil)), 200, nil)
	c.refusedWith(trackerOpts, refusal{kind: "NotFound", says: "repository not found"}, "get_issue", 7)
	c.fake.json(t, "POST "+gh+"/graphql", obj("data", obj("repository", obj("issue", nil))), 200, nil)
	c.refusedWith(trackerOpts, refusal{kind: "NotFound", says: "issue 7 not found"}, "get_issue", 7)
}

func TestTrackerBadInputsSendNothing(t *testing.T) {
	c := newConnected(t)
	for _, call := range [][]any{calls("get_issue", 0), calls("get_issue", true),
		calls("add_label", 7, strings.Repeat("x", 51)), calls("add_label", 7, "a\nb"), calls("add_comment", 7, ""),
		calls("user_permission", "a b"), calls("team_membership", "o/x", "t", "alice")} {
		c.refusedWith(trackerOpts, refusal{kind: "ValueError"}, call...)
	}
	for _, repo := range []string{"x", "a/b/c", "a/..", ""} {
		c.refusedWith(opts{adapter: "tracker", options: map[string]any{"repo": repo}},
			refusal{kind: "ValueError", says: "owner/name"}, "get_issue", 1)
	}
	equal(t, c.fake.routes(), []any(nil))
}

func each(list any, key string) []any {
	var out []any
	for _, item := range list.([]any) {
		out = append(out, dig(item, key))
	}
	return out
}

func TestTrackerCommentsOverTwoPages(t *testing.T) {
	c := newConnected(t)
	c.fake.on("POST "+gh+"/graphql", c.served("comments-graphql-page1.json", 200),
		c.served("comments-graphql-page2.json", 200))
	comments := c.okWith(trackerOpts, "list_comments", 7)
	var ids []string
	for _, id := range each(comments, "id") {
		ids = append(ids, canon(id))
	}
	same(t, slices.IsSorted(ids), true)
	edited := each(comments, "edited")
	same(t, slices.Contains(edited, any(true)) && slices.Contains(edited, any(false)), true)
	if dig(parseJSON(t, string(c.fake.requests()[1].body)), "variables", "after") == nil {
		t.Error("the second page has no cursor")
	}
	c.fake.on("POST "+gh+"/graphql", c.served("comments-graphql-page1.json", 200))
	c.refusedWith(opts{adapter: "tracker", options: map[string]any{"repo": ghRepo, "max_pages": 1}},
		refusal{kind: "ShapeError", says: "more than 1 pages of comments"}, "list_comments", 7)
}

func keysOf(v any) []string { return slices.Sorted(slices.Values(v.(*strictjson.Object).Keys)) }

func TestTrackerLabelEvents(t *testing.T) {
	c := newConnected(t)
	next := apiBase + "/repos/" + ghRepo + "/issues/7/timeline?per_page=100&page=2"
	c.fake.on("GET "+ghBase+"/issues/7/timeline?per_page=100",
		c.served("timeline-page1.json", 200, "Link", "<"+next+`>; rel="next"`))
	c.fake.on("GET "+ghBase+"/issues/7/timeline?per_page=100&page=2", c.served("timeline-page2.json", 200))
	events := c.okWith(trackerOpts, "list_label_events", 7).([]any)
	actions := map[any]bool{}
	var order []string
	for _, e := range events {
		actions[dig(e, "action")] = true
		order = append(order, dig(e, "created_at").(string)+" "+fmt.Sprintf("%020s", canon(dig(e, "id"))))
	}
	same(t, len(actions) == 2 && actions["labeled"] && actions["unlabeled"], true)
	same(t, slices.IsSorted(order), true)
	equal(t, keysOf(events[0]), []string{"action", "actor", "created_at", "id", "label", "node_id", "via_app"})
}

func TestTrackerTeamMembership(t *testing.T) {
	c := newConnected(t)
	team := func(state string, expectID any, user *answer) any {
		c.fake.on("GET "+ghOrg, c.served("team.json", 200))
		c.fake.json(t, "GET "+ghOrg+"/memberships/alice", obj("state", state), 200, nil)
		if user != nil {
			c.fake.on("GET "+gh+"/users/alice", *user)
		}
		return c.okWith(trackerOpts, "team_membership", "example-org", "spec-approvers", "alice", expectID)
	}
	equal(t, team("active", nil, nil), obj("org", "example-org", "team", "spec-approvers", "login", "alice",
		"answer", "yes", "state", "active", "detail", "active member"))
	equal(t, dig(team("pending", nil, nil), "answer"), "no")
	equal(t, dig(team("odd", nil, nil), "answer"), "cannot_tell")
	uid := canon(dig(parseJSON(t, c.fixture("user.json")), "id"))
	user := c.served("user.json", 200)
	equal(t, dig(team("active", uid, &user), "answer"), "yes")
	other := team("active", "1", &user)
	equal(t, dig(other, "answer"), "cannot_tell")
	equal(t, dig(other, "detail"), "the login names another account than expected")
	missing := c.served("error-not-found.json", 404)
	equal(t, dig(team("active", "1", &missing), "detail"), "cannot read user alice (status 404)")
}

func TestTrackerTeamThatCannotBeRead(t *testing.T) {
	c := newConnected(t)
	c.fake.on("GET "+ghOrg, c.served("team.json", 200))
	ask := func() any {
		return c.okWith(trackerOpts, "team_membership", "example-org", "spec-approvers", "alice")
	}
	for _, x := range []struct {
		status               int
		name, answer, detail string
	}{{404, "error-not-found.json", "no", "no membership"},
		{403, "error-forbidden.json", "cannot_tell", "access denied (status 403)"}} {
		c.fake.on("GET "+ghOrg+"/memberships/alice", c.served(x.name, x.status))
		got := ask()
		equal(t, dig(got, "answer"), x.answer)
		equal(t, dig(got, "detail"), x.detail)
	}
	c.fake.on("GET "+ghOrg, c.served("error-not-found.json", 404))
	got := ask()
	equal(t, dig(got, "answer"), "cannot_tell")
	equal(t, dig(got, "detail"), "cannot read team example-org/spec-approvers (status 404)")
}

func TestTrackerUserPermission(t *testing.T) {
	c := newConnected(t)
	route := "GET " + ghBase + "/collaborators/alice/permission"
	for _, x := range [][4]string{
		{"triage", "read", "yes", "role triage"}, {"admin", "admin", "yes", "role admin"},
		{"read", "read", "no", "role read"}, {"", "none", "no", "role none"},
		{"boss", "write", "yes", "custom role boss on write"},
		{"boss", "read", "cannot_tell", "custom role boss: read or triage"},
		{"boss", "none", "no", "custom role boss with no access"},
		{"boss", "odd", "cannot_tell", "unknown permission odd"},
	} {
		c.fake.json(t, route, obj("role_name", x[0], "permission", x[1],
			"user", obj("login", "alice", "id", 5, "type", "User")), 200, nil)
		equal(t, c.okWith(trackerOpts, "user_permission", "alice"), obj("login", "alice", "user_id", "5",
			"role", x[0], "permission", x[1], "at_least_triage", x[2], "detail", x[3]))
	}
	equal(t, dig(c.okWith(trackerOpts, "user_permission", "alice", "6"), "at_least_triage"), "cannot_tell")
	c.fake.on(route, c.served("error-forbidden.json", 403))
	equal(t, dig(c.okWith(trackerOpts, "user_permission", "alice"), "detail"), "status 403")
	c.fake.on(route, c.served("error-server.json", 500))
	c.refusedWith(trackerOpts, refusal{status: 500}, "user_permission", "alice")
}

func TestTrackerBotLoginIsEncoded(t *testing.T) {
	c := newConnected(t)
	c.fake.on("GET "+ghBase+"/collaborators/github-actions%5Bbot%5D/permission",
		c.served("permission-read.json", 200))
	equal(t, dig(c.okWith(trackerOpts, "user_permission", "github-actions[bot]"), "at_least_triage"), "no")
}

func TestTrackerLabels(t *testing.T) {
	c := newConnected(t)
	c.fake.on("POST "+ghBase+"/issues/7/labels", c.served("error-server.json", 502),
		c.served("labels-after-add.json", 200))
	added := c.okWith(trackerOpts, "add_label", 7, "factory:spec").([]any)
	same(t, slices.Contains(added, any("factory:spec")), true)
	sent := c.fake.requests()
	same(t, string(sent[len(sent)-1].body), `{"labels": ["factory:spec"]}`)
	c.fake.on("DELETE "+ghBase+"/issues/7/labels/a%20b%2Fc%3A%3F", c.served("labels-after-remove.json", 200))
	if _, list := c.okWith(trackerOpts, "remove_label", 7, "a b/c:?").([]any); !list {
		t.Error("remove_label gives no list")
	}
	c.fake.on("DELETE "+ghBase+"/issues/7/labels/x", c.served("error-not-found.json", 404))
	c.refusedWith(trackerOpts, refusal{kind: "NotFound"}, "remove_label", 7, "x")
}

func count(list []string, item string) int {
	n := 0
	for _, x := range list {
		if x == item {
			n++
		}
	}
	return n
}

func TestTrackerCommentIsPostedOnce(t *testing.T) {
	c := newConnected(t)
	route := "POST " + ghBase + "/issues/7/comments"
	c.fake.on(route, c.served("comment-created.json", 201))
	made := c.okWith(trackerOpts, "add_comment", 7, "[AI] hi")
	equal(t, dig(made, "last_edited_at"), nil)
	sent := c.fake.requests()
	same(t, string(sent[len(sent)-1].body), `{"body": "[AI] hi"}`)
	c.fake.on(route, c.served("error-server.json", 502))
	c.refusedWith(trackerOpts, refusal{status: 502}, "add_comment", 7, "again")
	same(t, count(c.fake.routes(), route), 2)
}

// --- the GitHub code host ----------------------------------------------------

func TestHostBranchHead(t *testing.T) {
	c := newConnected(t)
	c.fake.on("GET "+ghBase+"/git/ref/heads/main", c.served("ref-main.json", 200))
	equal(t, dig(c.okWith(hostOpts, "branch_head", "main"), "name"), "main")
	c.fake.on("GET "+ghBase+"/git/ref/heads/factory/spec/7", c.served("error-not-found.json", 404))
	equal(t, c.okWith(hostOpts, "branch_head", "factory/spec/7"), nil)
	c.fake.on("GET "+ghBase+"/git/ref/heads/other", c.served("ref-main.json", 200))
	c.refusedWith(hostOpts, refusal{kind: "ShapeError", says: "ref names another branch"}, "branch_head", "other")
	for _, name := range []string{"../x", "a..b", "-a", ".a", "a/.b", "a.lock", "a b", ""} {
		c.refusedWith(hostOpts, refusal{kind: "ValueError", says: "not a branch name"}, "branch_head", name)
	}
}

func TestHostDefaultBranchHead(t *testing.T) {
	c := newConnected(t)
	c.fake.on("GET "+ghBase, c.served("repo.json", 200))
	c.fake.on("GET "+ghBase+"/git/ref/heads/main", c.served("ref-main.json", 200))
	equal(t, dig(c.okWith(hostOpts, "default_branch_head"), "name"), "main")
	c.fake.on("GET "+ghBase+"/git/ref/heads/main", c.served("error-not-found.json", 404))
	c.refusedWith(hostOpts, refusal{kind: "NotFound", says: "default branch main has no head"},
		"default_branch_head")
}

func TestHostPulls(t *testing.T) {
	c := newConnected(t)
	c.fake.on("GET "+ghBase+"/pulls/12", c.served("pull.json", 200))
	pull := c.okWith(hostOpts, "get_pull", 12)
	equal(t, arr(dig(pull, "state"), dig(pull, "merged"), dig(pull, "merged_at")), arr("open", false, nil))
	c.fake.on("GET "+ghBase+"/pulls/13", c.served("pull-merged.json", 200))
	equal(t, dig(c.okWith(hostOpts, "get_pull", 13), "merged"), true)
	bad := parseJSON(t, c.fixture("pull-merged.json")).(*strictjson.Object)
	bad.Set("merged", false)
	c.fake.on("GET "+ghBase+"/pulls/14", c.doc(bad, 200))
	c.refusedWith(hostOpts, refusal{kind: "ShapeError", says: "disagree"}, "get_pull", 14)
}

func TestHostPullsForHeadDropsForks(t *testing.T) {
	c := newConnected(t)
	c.fake.on("GET "+ghBase+"/pulls?"+pullsQuery(), c.served("pulls-for-head.json", 200))
	pulls := c.okWith(hostOpts, "list_pulls_for_head", "factory/7").([]any)
	for _, p := range pulls {
		same(t, strings.ToLower(dig(p, "head_repo").(string)), ghRepo)
	}
	same(t, len(pulls) > 0 && len(pulls) < len(parseJSON(t, c.fixture("pulls-for-head.json")).([]any)), true)
}

func TestHostReviews(t *testing.T) {
	c := newConnected(t)
	c.fake.on("GET "+ghBase+"/pulls/12/reviews?per_page=100", c.served("reviews.json", 200))
	reviews := c.okWith(hostOpts, "list_reviews", 12).([]any)
	equal(t, keysOf(reviews[0]), []string{"author", "commit_id", "id", "node_id", "state", "submitted_at"})
}

func TestHostCreatePull(t *testing.T) {
	c := newConnected(t)
	c.fake.on("POST "+ghBase+"/pulls", c.served("pull-created.json", 201))
	equal(t, dig(c.okWith(hostOpts, "create_pull", "T", "B", "factory/spec/7", "main"), "state"), "open")
	equal(t, parseJSON(t, string(c.fake.requests()[0].body)), obj("title", "T", "body", "B",
		"head", "factory/spec/7", "base", "main", "draft", false, "maintainer_can_modify", false))
	c.refusedWith(hostOpts, refusal{kind: "ValueError", says: "differ"}, "create_pull", "T", "B", "main", "main")
	c.refusedWith(hostOpts, refusal{kind: "ValueError", says: "title"}, "create_pull", " ", "B", "a", "main")
	c.fake.on("POST "+ghBase+"/pulls", c.served("error-server.json", 502))
	c.refusedWith(hostOpts, refusal{status: 502}, "create_pull", "T", "B", "a", "main")
	same(t, len(c.fake.routes()), 2)
}

func TestHostStatus(t *testing.T) {
	c := newConnected(t)
	route := "POST " + ghBase + "/statuses/" + fakeSHA
	c.fake.on(route, c.served("error-server.json", 502), c.served("status-created.json", 201))
	got := c.okWith(hostOpts, "set_status", fakeSHA, "success", "ok", "https://example.com/run")
	same(t, got.(*strictjson.Object).Has("creator"), true)
	sent := c.fake.requests()
	equal(t, parseJSON(t, string(sent[len(sent)-1].body)), obj("state", "success", "description", "ok",
		"context", "factory/check", "target_url", "https://example.com/run"))
	for _, x := range []struct {
		call []any
		says string
	}{
		{calls("set_status", fakeSHA, "green", "ok"), "is not a valid CommitState"},
		{calls("set_status", fakeSHA, "success", strings.Repeat("x", 141)), "at most 140"},
		{calls("set_status", fakeSHA, "success", "ok", "http://x"), "must be https"},
		{calls("set_status", "main", "success", "ok"), "40-digit"},
	} {
		c.refusedWith(hostOpts, refusal{kind: "ValueError", says: x.says}, x.call...)
	}
	c.refusedWith(opts{adapter: "host", options: map[string]any{"repo": ghRepo, "status_context": " "}},
		refusal{kind: "ValueError", says: "status_context"}, "set_status", fakeSHA, "success", "ok")
}

func TestHostPusherIsOpen(t *testing.T) {
	c := newConnected(t)
	equal(t, c.one(hostOpts, "commit_pusher", "main", fakeSHA), obj("error", "crash", "kind", "crash"))
}

// --- the YouTrack tracker ----------------------------------------------------

func person(uid, login string) any {
	return obj("id", uid, "login", login, "ringId", "r", "$type", "User")
}

func alice() any { return person("1-2", "alice") }

// issueDoc is a YouTrack issue. A nil value: the factory field is empty.
func issueDoc(value, body, resolved any) *strictjson.Object {
	var field any
	if value != nil {
		field = obj("name", value)
	}
	fields := arr(obj("name", "State", "$type", "StateIssueCustomField", "value", obj("name", "To do")),
		obj("name", "Factory", "$type", "SingleEnumIssueCustomField", "value", field))
	return obj("id", "2-77", "idReadable", "AH-12", "summary", "Health", "description", body, "created", int64(ytMS),
		"updated", int64(ytMS+5123), "resolved", resolved, "reporter", alice(), "customFields", fields)
}

func goodIssue() *strictjson.Object { return issueDoc("factory:intent", "## Intent\n\nGoal.", nil) }

var issueQuery = urlencode("fields", "id,idReadable,summary,description,created,updated,resolved,"+
	"reporter(id,login,ringId,$type),customFields(name,$type,value(name,$type))")

func activities(fields, categories string, skip int) string {
	return "GET " + ytIssue + "/activities?" + urlencode("fields", fields, "categories", categories,
		"$skip", fmt.Sprint(skip), "$top", "100")
}

const (
	changeFields = "id,timestamp,author(id,login,ringId,$type),field(name,presentation,customField(name))," +
		"added(name,$type),removed(name,$type)"
	commentFields = "id,text,created,updated,deleted,author(id,login,ringId,$type)"
)

var (
	editsRoute    = activities("id,timestamp,author(id,login,ringId,$type)", "SummaryCategory,DescriptionCategory", 0)
	changesRoute  = activities(changeFields, "CustomFieldCategory", 0)
	commentsRoute = "GET " + ytIssue + "/comments?" + urlencode("fields", commentFields, "$skip", "0", "$top", "100")
)

func fieldChange(id string, at int64, removed, added []string, author any, field string) any {
	if author == nil {
		author = alice()
	}
	names := func(list []string) []any {
		out := []any{}
		for _, n := range list {
			out = append(out, obj("name", n))
		}
		return out
	}
	return obj("id", id, "timestamp", at, "author", author, "field", obj("presentation", field),
		"removed", names(removed), "added", names(added))
}

type youtrack struct{ *connected }

func newYouTrack(t *testing.T) youtrack {
	c := newConnected(t)
	c.base, c.token = ytSite, "perm:FAKE.token.0123456789"
	return youtrack{c}
}

func ytOpts(extra ...any) opts {
	o := opts{adapter: "youtrack", options: map[string]any{"state_field": "Factory", "bot_id": ytBot},
		client: map[string]any{"github": false}}
	for i := 0; i < len(extra); i += 2 {
		o.options[extra[i].(string)] = extra[i+1]
	}
	return o
}

func (y youtrack) ok(call ...any) any { y.t.Helper(); return y.okWith(ytOpts(), call...) }

func (y youtrack) refused(want refusal, call ...any) {
	y.t.Helper()
	y.refusedWith(ytOpts(), want, call...)
}

func (y youtrack) serve(route string, doc any) { y.fake.json(y.t, route, doc, 200, nil) }

func TestYouTrackIssue(t *testing.T) {
	y := newYouTrack(t)
	y.serve("GET "+ytIssue+"?"+issueQuery, goodIssue())
	y.serve(editsRoute, arr(obj("id", "a1", "timestamp", int64(ytMS+1000), "author", alice()),
		obj("id", "a2", "timestamp", int64(ytMS+3001), "author", alice())))
	equal(t, y.ok("get_issue", "AH-12"), obj(
		"number", 12, "node_id", "2-77", "title", "Health", "body", "## Intent\n\nGoal.",
		"labels", arr("factory:intent"), "state", "open",
		"author", obj("id", "1-2", "login", "alice", "kind", "User", "is_person", true),
		"created_at", "2027-01-15T08:00:00+00:00", "updated_at", "2027-01-15T08:00:05.123000+00:00",
		"last_edited_at", "2027-01-15T08:00:03.001000+00:00", "edit_count", 2, "key", "AH-12",
		"ticket_key", "AH-12"))
	sent := y.fake.requests()[0].headers
	same(t, sent.Get("Accept"), "application/json")
	same(t, sent.Get("Authorization"), "Bearer "+y.token)
	same(t, sent.Get("X-Github-Api-Version"), "")
}

func TestYouTrackEmptyFieldAndResolved(t *testing.T) {
	y := newYouTrack(t)
	y.serve("GET "+ytIssue+"?"+issueQuery, issueDoc(nil, nil, int64(ytMS)))
	y.serve(editsRoute, arr())
	issue := y.ok("get_issue", "AH-12")
	equal(t, arr(dig(issue, "labels"), dig(issue, "body"), dig(issue, "last_edited_at"), dig(issue, "state")),
		arr(arr(), "", nil, "closed"))
}

func TestYouTrackIssueRefusals(t *testing.T) {
	y := newYouTrack(t)
	missing := goodIssue()
	missing.Set("customFields", missing.Value("customFields").([]any)[:1])
	many := goodIssue()
	many.Value("customFields").([]any)[1].(*strictjson.Object).Set("value", arr())
	wrongKey := goodIssue()
	wrongKey.Set("idReadable", "AH-13")
	badTime := goodIssue()
	badTime.Set("created", int64(-1))
	for _, x := range []struct {
		doc  any
		says string
	}{{missing, "has no field 'Factory'"}, {many, "more than one value"}, {wrongKey, "differs from the key"},
		{badTime, "not a time in milliseconds"}} {
		y.serve("GET "+ytIssue+"?"+issueQuery, x.doc)
		y.serve(editsRoute, arr())
		y.refused(refusal{kind: "ShapeError", says: x.says}, "get_issue", "AH-12")
	}
	for _, bad := range []string{"12", "AH-12/../x", "ah-12", "AH-0", "AH-12 "} {
		y.refused(refusal{kind: "ValueError", says: "YouTrack key"}, "get_issue", bad)
	}
}

func TestYouTrackComments(t *testing.T) {
	y := newYouTrack(t)
	y.serve(commentsRoute, arr(
		obj("id", "4-2", "text", "[Human] ok", "created", int64(ytMS+2), "updated", nil, "deleted", false,
			"author", alice()),
		obj("id", "4-1", "text", "x", "created", int64(ytMS+1), "updated", int64(ytMS+9),
			"author", person(ytBot, "bot")),
		obj("id", "4-3", "text", "gone", "created", int64(ytMS+3), "deleted", true, "author", alice()),
		obj("id", "4-4", "text", nil, "created", int64(ytMS+4), "author", nil),
		obj("id", "4-5", "text", "y", "created", int64(ytMS+5), "author", obj("id", "../x", "login", "a"))))
	var got []any
	for _, c := range y.ok("list_comments", "AH-12").([]any) {
		got = append(got, arr(dig(c, "id"), dig(c, "edited"), dig(c, "author", "kind")))
	}
	equal(t, got, arr(arr("4-1", true, "Bot"), arr("4-2", false, "User"), arr("4-4", false, "Ghost"),
		arr("4-5", false, "Other")))
}

func TestYouTrackFieldHistoryAsLabelEvents(t *testing.T) {
	y := newYouTrack(t)
	y.serve(changesRoute, arr(
		fieldChange("c2", ytMS+20, []string{"factory:intent"}, []string{"factory:spec"}, person(ytBot, "bot"),
			"Factory"),
		fieldChange("x", ytMS+11, []string{"To do"}, []string{"In Progress"}, nil, "State"),
		fieldChange("c1", ytMS+10, nil, []string{"factory:intent"}, nil, "Factory")))
	var got []any
	for _, e := range y.ok("list_label_events", "AH-12").([]any) {
		got = append(got, arr(dig(e, "id"), dig(e, "action"), dig(e, "label"), dig(e, "actor", "kind")))
	}
	equal(t, got, arr(arr("c1/added", "labeled", "factory:intent", "User"),
		arr("c2/removed", "unlabeled", "factory:intent", "Bot"),
		arr("c2/added", "labeled", "factory:spec", "Bot")))
}

func TestYouTrackPages(t *testing.T) {
	y := newYouTrack(t)
	var items []any
	for i := range 150 {
		items = append(items, fieldChange(fmt.Sprintf("c%d", i), ytMS+int64(i), nil, []string{"v"}, nil, "Factory"))
	}
	y.serve(changesRoute, items[:100])
	y.serve(activities(changeFields, "CustomFieldCategory", 100), items[100:])
	same(t, len(y.ok("list_label_events", "AH-12").([]any)), 150)
	y.serve(changesRoute, items[:100])
	y.refusedWith(ytOpts("max_pages", 1), refusal{kind: "ShapeError", says: "more than 1 pages from"},
		"list_label_events", "AH-12")
}

func TestYouTrackNoTeamsAndNoRoles(t *testing.T) {
	y := newYouTrack(t)
	out := y.run(ytOpts(), calls("team_membership", "o", "t", "a"), calls("user_permission", "a"))
	equal(t, arr(dig(out, "results", 0, "ok", "detail"), dig(out, "results", 1, "ok", "detail")),
		arr("YouTrack has no GitHub teams", "YouTrack users hold no repo role"))
	equal(t, y.fake.routes(), []any(nil))
}

func TestYouTrackWrites(t *testing.T) {
	y := newYouTrack(t)
	y.serve("POST "+ytIssue+"?fields=id", obj("id", "2-77"))
	y.serve("GET "+ytIssue+"?"+issueQuery, issueDoc("factory:spec", "## Intent\n\nGoal.", nil))
	y.serve(editsRoute, arr())
	equal(t, y.ok("add_label", "AH-12", "factory:spec"), arr("factory:spec"))
	equal(t, parseJSON(t, string(y.fake.requests()[0].body)), obj("customFields", arr(obj("name", "Factory",
		"$type", "SingleEnumIssueCustomField", "value", obj("name", "factory:spec")))))
	y.refused(refusal{kind: "NotFound", says: "AH-12 does not hold factory:plan", status: 404},
		"remove_label", "AH-12", "factory:plan")
	before := len(y.fake.requests())
	equal(t, y.ok("remove_label", "AH-12", "factory:spec"), arr("factory:spec"))
	for _, r := range y.fake.requests()[before:] {
		if strings.HasPrefix(r.route, "POST") {
			equal(t, dig(parseJSON(t, string(r.body)), "customFields", 0, "value"), nil)
			return
		}
	}
	t.Error("nothing was posted")
}

func TestYouTrackCommentIsPostedOnce(t *testing.T) {
	y := newYouTrack(t)
	route := "POST " + ytIssue + "/comments?" + urlencode("fields", commentFields)
	y.serve(route, obj("id", "4-9", "text", "[AI] hi", "created", int64(ytMS), "author", person(ytBot, "bot")))
	made := y.ok("add_comment", "AH-12", "[AI] hi")
	equal(t, arr(dig(made, "id"), dig(made, "author", "kind"), dig(made, "updated_at")),
		arr("4-9", "Bot", dig(made, "created_at")))
	y.fake.on(route, answer{status: 503, body: "{}"})
	y.refused(refusal{status: 503}, "add_comment", "AH-12", "again")
	same(t, count(y.fake.routes(), route), 2)
}

// --- the tracker choice ------------------------------------------------------

func askTracker(t *testing.T, cfg any, keys []string, token string) any {
	t.Helper()
	got := probe(t, []any{obj("op", "tracker_key", "config", cfg, "keys", keys, "token", token)})[0]
	if !got.(*strictjson.Object).Has("ok") {
		t.Fatal(canon(got))
	}
	return dig(got, "ok")
}

func TestTrackerChoiceGitHub(t *testing.T) {
	got := askTracker(t, sliceConfig(t), []string{"7", "07", "AH-1", "7\n", "12345678901"}, "t0ken")
	equal(t, dig(got, "keys", 0), obj("ok", 7))
	exits := map[string]bool{}
	for _, k := range dig(got, "keys").([]any)[1:] {
		exits[canon(dig(k, "exit"))] = true
	}
	same(t, len(exits) == 1 && exits["2"], true)
	equal(t, dig(got, "make"), obj("ok", arr(apiBase, true)))
}

func TestTrackerChoiceYouTrack(t *testing.T) {
	cfg := sliceConfig(t)
	cfg.Set("tracker", obj("type", "youtrack", "site", ytSite, "bot_account_id", ytBot,
		"states", dig(cfg, "tracker", "states"), "gate1_actors", "users:1-2"))
	cfg.Set("key_pattern", "^AH-[0-9]+$")
	got := askTracker(t, cfg, []string{"AH-12", "XY-1", "12", "AH-12\n", "ah-12"}, "t0ken")
	equal(t, dig(got, "keys", 0), obj("ok", "AH-12"))
	equal(t, dig(got, "keys", 1), obj("error", "key 'XY-1' does not match key_pattern", "kind", "FactoryExit",
		"exit", 2))
	for i := 2; i < 5; i++ {
		equal(t, dig(got, "keys", i, "exit"), 2)
	}
	equal(t, dig(got, "make"), obj("ok", arr(ytSite, false)))
}

func TestTrackerChoiceRefusals(t *testing.T) {
	equal(t, dig(askTracker(t, sliceConfig(t), []string{}, ""), "make"),
		obj("error", "FACTORY_TRACKER_TOKEN must be set", "kind", "FactoryExit", "exit", 1))
	got := askTracker(t, set(sliceConfig(t), "jira-cloud", "tracker", "type"), []string{"7"}, "t0ken")
	equal(t, dig(got, "keys", 0, "exit"), 4)
	contains(t, dig(got, "make", "error").(string), "tracker type jira-cloud is not built yet")
}
