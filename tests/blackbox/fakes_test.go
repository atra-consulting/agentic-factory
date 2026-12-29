package blackbox

// Local stand-ins for the hosts the factory talks to.

import (
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/strictjson"
)

type seen struct {
	route   string
	headers http.Header
	body    []byte
}

type answer struct {
	status   int // 0 means 200
	body     string
	headers  map[string]string
	drop     bool // close the connection without any response
	noLength bool // send no Content-Length
}

// send writes the answer on the raw connection, as HTTP/1.0: the close ends a
// body without a length.
func send(w http.ResponseWriter, a answer) {
	conn, buf, err := w.(http.Hijacker).Hijack()
	if err != nil {
		return
	}
	defer conn.Close()
	if a.drop {
		return
	}
	if a.status == 0 {
		a.status = 200
	}
	fmt.Fprintf(buf, "HTTP/1.0 %d %s\r\n", a.status, http.StatusText(a.status))
	if !a.noLength {
		fmt.Fprintf(buf, "Content-Length: %d\r\n", len(a.body))
	}
	for _, name := range slices.Sorted(maps.Keys(a.headers)) {
		fmt.Fprintf(buf, "%s: %s\r\n", name, a.headers[name])
	}
	fmt.Fprintf(buf, "\r\n%s", a.body)
	buf.Flush() // the program may stop reading at a cap
}

type server struct {
	mu      sync.Mutex
	url     string
	log     []seen
	unknown []string
}

func (s *server) start(t testing.TB, serve func(http.ResponseWriter, *http.Request, []byte)) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		serve(w, r, body)
	}))
	t.Cleanup(srv.Close)
	s.url = srv.URL
}

func (s *server) requests() []seen {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.log)
}

// forget drops the requests seen so far.
func (s *server) forget() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.log = nil
}

func (s *server) routes() []string {
	var out []string
	for _, r := range s.requests() {
		out = append(out, r.route)
	}
	return out
}

func (s *server) unknownRoutes() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.unknown)
}

const notFound = `{"message": "Not Found"}`

// fakeAPI is a scripted stand-in for every API host. A route is
// `"GET api.github.com/repos/o/r"`: method, host, path and query. Each route
// holds a queue of answers; the last one repeats. Anything else gets a 404 and
// lands in `unknown`. The probe sends `https://host/path` to `<fake>/host/path`.
type fakeAPI struct {
	server
	queue map[string][]answer
}

func newFakeAPI(t testing.TB) *fakeAPI {
	f := &fakeAPI{queue: map[string][]answer{}}
	f.start(t, func(w http.ResponseWriter, r *http.Request, body []byte) {
		route := r.Method + " " + strings.TrimPrefix(r.RequestURI, "/")
		f.mu.Lock()
		f.log = append(f.log, seen{route, r.Header.Clone(), body})
		queue, ok := f.queue[route]
		a := answer{status: 404, body: notFound}
		if !ok {
			f.unknown = append(f.unknown, route)
		} else {
			a = queue[0]
			if len(queue) > 1 {
				f.queue[route] = queue[1:]
			}
		}
		f.mu.Unlock()
		send(w, a)
	})
	return f
}

func (f *fakeAPI) on(route string, answers ...answer) *fakeAPI {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.queue[route] = answers
	return f
}

func (f *fakeAPI) json(t testing.TB, route string, doc any, status int, headers map[string]string) *fakeAPI {
	return f.on(route, answer{status: status, body: toJSON(t, doc), headers: headers})
}

// fakeGitHub is GitHub's API, as tracker and as code host. Routes are
// `"GET /repos/o/r/issues/7"` or, for GraphQL, `"graphql issue"` and
// `"graphql comments"`. Anything else gets a 404 and lands in `unknown`, so no
// test depends on an unnoticed miss.
type fakeGitHub struct {
	server
	t     testing.TB
	table map[string]answer
	later map[string]answer // replaces a route's answer after its next request
}

func newFakeGitHub(t testing.TB) *fakeGitHub {
	f := &fakeGitHub{t: t, table: map[string]answer{}}
	f.start(t, func(w http.ResponseWriter, r *http.Request, body []byte) {
		route := r.Method + " " + r.RequestURI
		if route == "POST /graphql" {
			var q struct{ Query string }
			json.Unmarshal(body, &q)
			route = "graphql issue"
			if strings.Contains(q.Query, "comments(first") {
				route = "graphql comments"
			}
		}
		f.mu.Lock()
		f.log = append(f.log, seen{route, r.Header.Clone(), body})
		a, ok := f.table[route]
		if !ok { // a route ending in `*` serves every route with that start
			for key, v := range f.table {
				if prefix, star := strings.CutSuffix(key, "*"); star && strings.HasPrefix(route, prefix) {
					a, ok = v, true
				}
			}
		}
		if !ok {
			f.unknown = append(f.unknown, route)
			a = answer{status: 404, body: notFound}
		}
		f.mu.Unlock()
		if next, change := f.later[route]; change {
			f.table[route] = next
			delete(f.later, route)
		}
		headers := map[string]string{"Content-Type": "application/json"}
		maps.Copy(headers, a.headers)
		a.headers = headers
		send(w, a)
	})
	return f
}

// afterNext changes a route's answer once the next request has had the old one:
// someone edits the ticket or a team while a command runs.
func (f *fakeGitHub) afterNext(route string, a answer) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.later = map[string]answer{route: a}
}

// route serves a fixture file.
func (f *fakeGitHub) route(route, fixture string) { f.serveFixture(route, fixture, 200, nil) }

func (f *fakeGitHub) serveFixture(route, fixture string, status int, headers map[string]string) {
	body := readFile(f.t, filepath.Join(fixtures, "github", fixture))
	f.mu.Lock()
	defer f.mu.Unlock()
	f.table[route] = answer{status: status, body: body, headers: headers}
}

// serve is an answer made by the test: bytes as they are, anything else as JSON.
func (f *fakeGitHub) serve(route string, data any, status int) {
	body, ok := data.([]byte)
	if !ok {
		body = []byte(toJSON(f.t, data))
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.table[route] = answer{status: status, body: string(body)}
}

// The fake itself, on a code host route that no other test uses.
func TestFakeGitHubServesACodeHostRouteAndLogsIt(t *testing.T) {
	b := newBox(t)
	fake := b.github()
	const route = "GET /repos/example-org/example-repo/git/ref/heads/main"
	fake.route(route, "ref-main.json")
	client := &http.Client{Timeout: 5 * time.Second, Transport: &http.Transport{Proxy: nil}}
	resp, err := client.Get(fake.url + "/repos/example-org/example-repo/git/ref/heads/main")
	must(t, err)
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	must(t, err)
	same(t, parseJSON(t, string(body)).(*strictjson.Object).Has("object"), true)
	equal(t, fake.routes(), arr(route))
}
