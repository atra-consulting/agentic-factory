package httpclient

import (
	"bytes"
	"compress/gzip"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/strictjson"
)

const (
	api   = "https://api.github.com"
	token = "ghs_FAKEtoken0123456789abcdefSECRET"
)

type answer struct {
	status int
	body   string
	header map[string]string
	err    error // no response
}

type fake struct {
	answers []answer
	sent    []*Request
}

func (f *fake) Send(r *Request) (*Response, error) {
	f.sent = append(f.sent, r)
	if len(f.answers) == 0 {
		return nil, errors.New("no more answers")
	}
	a := f.answers[0]
	f.answers = f.answers[1:]
	if a.err != nil {
		return nil, a.err
	}
	header := map[string]string{}
	for k, v := range a.header {
		header[strings.ToLower(k)] = v
	}
	return &Response{a.status, header, io.NopCloser(strings.NewReader(a.body))}, nil
}

type run struct {
	*Client
	fake   *fake
	logs   []string
	sleeps []float64
}

func newRun(t *testing.T, o Options, answers ...answer) *run {
	t.Helper()
	r := &run{fake: &fake{answers: answers}}
	o.Sleep = func(s float64) { r.sleeps = append(r.sleeps, s) }
	o.Log = func(s string) { r.logs = append(r.logs, s) }
	o.Now = func() float64 { return 1_800_000_000 }
	c, err := New(api, token, r.fake, o)
	if err != nil {
		t.Fatal(err)
	}
	r.Client = c
	return r
}

func (r *run) wantError(t *testing.T, err error, kind, says string) {
	t.Helper()
	var e *Error
	if !errors.As(err, &e) || e.Kind != kind || !strings.Contains(e.Message, says) {
		t.Fatalf("got %v (%s), want %s with %q", err, kindOf(err), kind, says)
	}
	for _, text := range append(r.logs, e.Message) {
		if strings.Contains(text, token) || strings.Contains(text, "SECRET") {
			t.Fatalf("the token shows in %q", text)
		}
	}
}

func TestSetupRefusals(t *testing.T) {
	for _, c := range []struct{ base, token string }{
		{"http://api.github.com", token}, {"https://", token}, {api + "?x=1", token},
		{api, ""}, {api, token + "\r\nX-Evil: 1"}, {api, "a b"}, {"https://api.g\u0130thub.com", token},
	} {
		if _, err := New(c.base, c.token, &fake{}, Options{}); err == nil || strings.Contains(err.Error(), "SECRET") {
			t.Errorf("New(%q) = %v", c.base, err)
		}
	}
}

func TestTheTokenNeverPrints(t *testing.T) {
	r := newRun(t, Options{})
	req := Request{Method: "GET", URL: api + "/x?token=SECRET", Headers: hidden([][2]string{{"Authorization", "Bearer " + token}})}
	for _, text := range []string{fmt.Sprint(r.Client), fmt.Sprintf("%v %+v %#v", r.Client, r.Client, r.Client),
		fmt.Sprintf("%v %+v %#v %v", req, req, req, &req)} {
		if strings.Contains(text, "SECRET") {
			t.Errorf("the token shows in %q", text)
		}
	}
}

func TestRetries(t *testing.T) {
	bad, good := answer{status: 502, body: "{}"}, answer{status: 200, body: `["a"]`}
	for _, c := range []struct {
		name, method string
		answers      []answer
		sleeps       []float64
		says         string
	}{
		{"502 then success", "GET", []answer{bad, good}, []float64{1}, ""},
		{"gives up", "GET", []answer{bad, bad, bad, bad}, []float64{1, 2, 4}, "status 502"},
		{"post on 502", "POST", []answer{bad}, nil, "status 502"},
		{"post on 429", "POST", []answer{{status: 429, header: map[string]string{"Retry-After": "2"}}, good}, []float64{2}, ""},
		{"date", "GET", []answer{{status: 429, header: map[string]string{"Retry-After": "Fri, 15 Jan 2027 08:00:05 GMT"}}, good}, []float64{5}, ""},
		{"reset", "GET", []answer{{status: 403, header: map[string]string{"x-ratelimit-remaining": "0", "x-ratelimit-reset": "1800000010"}}, good}, []float64{11}, ""},
		{"over the cap", "GET", []answer{{status: 429, header: map[string]string{"Retry-After": "3600"}}}, nil, "asks to wait 3600 s"},
		{"connection errors", "GET", []answer{{err: &SendError{"ConnectionResetError"}}, {err: &SendError{"TimeoutError"}}, good}, []float64{1, 2}, ""},
		{"post on a connection error", "POST", []answer{{err: &SendError{"ConnectionResetError"}}}, nil, "no response (ConnectionResetError)"},
	} {
		t.Run(c.name, func(t *testing.T) {
			r := newRun(t, Options{}, c.answers...)
			_, err := r.RequestJSON(c.method, "/x", Call{})
			if c.says == "" && err != nil {
				t.Fatal(err)
			}
			if c.says != "" {
				r.wantError(t, err, KindHTTP, c.says)
			}
			if !slices.Equal(r.sleeps, c.sleeps) {
				t.Errorf("slept %v, want %v", r.sleeps, c.sleeps)
			}
			if len(r.fake.answers) != 0 {
				t.Errorf("%d answers left", len(r.fake.answers))
			}
		})
	}
}

func TestWaitBudget(t *testing.T) {
	limited := answer{status: 429, header: map[string]string{"Retry-After": "50"}}
	r := newRun(t, Options{WaitBudget: 80}, limited, limited)
	_, err := r.Get("/x", nil)
	r.wantError(t, err, KindHTTP, "gave up")
}

func TestStatusKinds(t *testing.T) {
	for status, kind := range map[int]string{404: KindNotFound, 410: KindNotFound, 403: KindAccessDenied, 401: KindHTTP} {
		r := newRun(t, Options{}, answer{status: status, body: `{"message":"no ` + token + `"}`})
		_, err := r.Get("/x", nil)
		r.wantError(t, err, kind, "no [redacted]")
	}
}

func TestBodies(t *testing.T) {
	for _, c := range []struct {
		name, body, says string
		max              int64
	}{
		{"over the cap", "[1,2,3]", "over the cap", 3},
		{"duplicate key", `{"a":1,"a":2}`, "duplicate key", 0},
		{"truncated", `{"a":`, "not valid JSON", 0},
		{"not UTF-8", "[\"\xff\"]", "not UTF-8", 0},
	} {
		r := newRun(t, Options{MaxBytes: c.max}, answer{status: 200, body: c.body})
		_, err := r.Get("/x", nil)
		r.wantError(t, err, KindHTTP, c.says)
	}
	r := newRun(t, Options{MaxBytes: 3}, answer{status: 200, body: "[1]", header: map[string]string{"Content-Length": "99"}})
	_, err := r.Get("/x", nil)
	r.wantError(t, err, KindHTTP, "response is 99 bytes")
}

func TestLinkHeader(t *testing.T) {
	links := ParseLinkHeader(`<https://a/2>; rel="next", <https://a/5>; rel="last"`)
	if links["next"] != "https://a/2" || links["last"] != "https://a/5" {
		t.Error(links)
	}
	if len(ParseLinkHeader("garbage")) != 0 {
		t.Error("garbage gave a link")
	}
	both := ParseLinkHeader(`<https://a/x>; rel="prev first"`)
	if both["prev"] != "https://a/x" || both["first"] != "https://a/x" {
		t.Error(both)
	}
}

func TestRedirects(t *testing.T) {
	moved := func(to string) answer { return answer{status: 302, header: map[string]string{"Location": to}} }
	r := newRun(t, Options{}, moved(api+"/moved"), answer{status: 200, body: "1"})
	if _, err := r.Get("/x", nil); err != nil {
		t.Fatal(err)
	}
	if got, _ := r.fake.sent[1].Header("authorization"); got != "Bearer "+token {
		t.Error("the token is gone after a redirect on the same host")
	}
	for _, to := range []string{"https://evil.example/r?token=abc", "http://api.github.com/x",
		"https://user:pw@api.github.com/x", "https://api.github.com:8443/x", "https://api.github.com:99999/x",
		`https://evil.example\@api.github.com/x`, "https://@api.github.com/x", "https://api.github.com/a b",
		"https://api.github.com.evil.example/x", "//evil.example/x",
		"https://api.g\u0130thub.com/x", "https://api.g%C4%B0thub.com/x", "https://api.github.co\uff4d/x"} {
		r := newRun(t, Options{}, moved(to))
		_, err := r.Get("/x", nil)
		r.wantError(t, err, KindHTTP, "")
		if len(r.fake.sent) != 1 || strings.Contains(err.Error(), "abc") || strings.Contains(err.Error(), "pw") {
			t.Errorf("%s: %v after %d requests", to, err, len(r.fake.sent))
		}
	}
	r = newRun(t, Options{}, moved(api+"/y"))
	_, err := r.RequestJSON("POST", "/x", Call{Body: strictjson.NewObject()})
	r.wantError(t, err, KindHTTP, "refused a redirect")
}

func TestDownload(t *testing.T) {
	pack := func(data []byte) string {
		var b bytes.Buffer
		w := gzip.NewWriter(&b)
		w.Write(data)
		w.Close()
		return b.String()
	}
	dest := filepath.Join(t.TempDir(), "out")
	r := newRun(t, Options{}, answer{status: 200, body: pack([]byte("hello"))})
	_, written, err := r.Download("/x", dest, Download{MaxBytes: 1000, Gunzip: true})
	if got, _ := os.ReadFile(dest); err != nil || written != 5 || string(got) != "hello" {
		t.Fatal(written, string(got), err)
	}
	for _, c := range []struct {
		body, says string
		max        int64
	}{
		{pack(make([]byte, 5_000_000)), "unpacked size", 100_000},
		{pack([]byte("x")) + "junk", "data follows", 1000},
		{pack([]byte("x"))[:10], "truncated", 1000},
		{"plain text, not gzip", "not a valid gzip stream", 1000},
		{pack([]byte("x")), "over the cap", 5},
	} {
		r := newRun(t, Options{}, answer{status: 200, body: c.body})
		_, _, err := r.Download("/x", dest, Download{MaxBytes: c.max, Gunzip: true})
		r.wantError(t, err, KindHTTP, c.says)
		if _, err := os.Stat(dest); !os.IsNotExist(err) {
			t.Errorf("%s: the file stayed", c.says)
		}
	}
}

// Python fails on any true value of `errors`, whatever its shape.
func TestGraphQLErrorsOfAnyShape(t *testing.T) {
	for _, value := range []string{`"boom"`, `{"message":"x"}`, "true", "1", "1.5"} {
		r := newRun(t, Options{}, answer{status: 200, body: `{"errors":` + value + `,"data":{"a":1}}`})
		_, err := r.GraphQL("query", nil)
		r.wantError(t, err, KindHTTP, "POST /graphql: error")
	}
	for _, value := range []string{"null", "false", "0", "0.0", `""`, "[]", "{}"} {
		r := newRun(t, Options{}, answer{status: 200, body: `{"errors":` + value + `,"data":{"a":1}}`})
		if _, err := r.GraphQL("query", nil); err != nil {
			t.Error(value, err)
		}
	}
}

func TestAClientValueDoesNotPrintTheToken(t *testing.T) {
	c := *newRun(t, Options{}).Client
	for _, text := range []string{fmt.Sprint(c), fmt.Sprintf("%v %+v %#v", c, c, c)} {
		if strings.Contains(text, "SECRET") {
			t.Errorf("the token shows in %q", text)
		}
	}
}

func TestAFailedDownloadKeepsADirectory(t *testing.T) {
	dest := t.TempDir()
	r := newRun(t, Options{}, answer{status: 200, body: "x"})
	if _, _, err := r.Download("/x", dest, Download{MaxBytes: 10}); err == nil {
		t.Fatal("wrote over a directory")
	}
	if _, err := os.Stat(dest); err != nil {
		t.Error("the directory is gone:", err)
	}
}

func TestNoPrintShowsTheToken(t *testing.T) {
	const token = "ghs_SECRET"
	c, err := New("https://api.github.com", token, &fake{}, Options{})
	if err != nil {
		t.Fatal(err)
	}
	r := Request{Method: "GET", URL: "https://api.github.com/x", Headers: hidden([][2]string{{"Authorization", "Bearer " + token}})}
	type holder struct {
		c Client
		p *Client
	}
	// Hex of "SECRET" and its decimal bytes: what %x and %d would show.
	leaks := []string{"SECRET", "534543524554", "83 69 67 82 69 84"}
	for _, verb := range []string{"%v", "%+v", "%#v", "%s", "%q", "%x", "%d", "%t"} {
		for _, value := range []any{c, *c, holder{*c, c}, r, &r, struct{ r Request }{r}} {
			out := fmt.Sprintf(verb, value)
			for _, leak := range leaks {
				if strings.Contains(out, leak) {
					t.Errorf("%s of %T shows the token: %s", verb, value, out)
				}
			}
		}
	}
	out, err := json.Marshal(r)
	if err != nil || strings.Contains(string(out), "SECRET") {
		t.Errorf("JSON of a Request: %s %v", out, err)
	}
}

// Carried over from tests/test_http.py.
func TestManyOpenBracketsTakeLinearTime(t *testing.T) {
	start := time.Now()
	if links := ParseLinkHeader(strings.Repeat("<", 1_000_000)); len(links) != 0 {
		t.Error(links)
	}
	if took := time.Since(start); took > 2*time.Second {
		t.Error("took", took)
	}
}

type brokenBody struct{}

func (brokenBody) Read([]byte) (int, error) { return 0, errors.New("broken") }
func (brokenBody) Close() error             { return nil }

type brokenRead struct{}

func (brokenRead) Send(*Request) (*Response, error) {
	return &Response{200, map[string]string{}, brokenBody{}}, nil
}

func TestAReadThatFailsIsATransportError(t *testing.T) {
	c, err := New(api, token, brokenRead{}, Options{Sleep: func(float64) {}})
	if err != nil {
		t.Fatal(err)
	}
	_, err = c.Get("/x", nil)
	var e *Error
	if !errors.As(err, &e) || !strings.Contains(e.Message, "read failed") {
		t.Error(err)
	}
}

func TestTheLogNamesEachRequestAndNoEchoedToken(t *testing.T) {
	r := newRun(t, Options{}, answer{status: 200, body: `[]`})
	if _, err := r.Get("/x", nil); err != nil {
		t.Fatal(err)
	}
	if got := []string{"GET api.github.com/x -> 200 (attempt 1)"}; !slices.Equal(r.logs, got) {
		t.Error(r.logs)
	}
	// An answer that echoes the token: `wantError` fails on a leak.
	r = newRun(t, Options{}, answer{status: 200, body: `{"` + token + `":1,"` + token + `":2}`})
	_, err := r.Get("/x", nil)
	r.wantError(t, err, KindHTTP, "duplicate key")
	r = newRun(t, Options{}, answer{status: 200, body: `{"errors":[{"type":"X","message":"token ` + token + ` is bad"}]}`})
	_, err = r.GraphQL("query { x }", nil)
	r.wantError(t, err, KindHTTP, "token [redacted] is bad")
}
