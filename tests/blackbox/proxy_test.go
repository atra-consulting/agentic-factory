package blackbox

// `factory proxy` against a fake model API.

import (
	"bufio"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/strictjson"
)

const (
	realModelToken = "sk-ant-FAKE-real-model-token"
	placeholder    = "factory-proxy-placeholder"
	modelEvents    = "event: message_start\ndata: {}\n\nevent: message_stop\ndata: {}\n\n"
)

// upstream is the fake model API.
type upstream struct {
	url    string
	mu     sync.Mutex
	status int
	log    []seen // route is the path with the query
}

func newUpstream(t *testing.T) *upstream {
	u := &upstream{status: 200}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		u.mu.Lock()
		u.log = append(u.log, seen{r.RequestURI, r.Header.Clone(), body})
		status := u.status
		u.mu.Unlock()
		w.Header().Set("content-type", "text/event-stream")
		w.WriteHeader(status)
		io.WriteString(w, modelEvents)
	}))
	t.Cleanup(srv.Close)
	u.url = srv.URL
	return u
}

func (u *upstream) seen() []seen {
	u.mu.Lock()
	defer u.mu.Unlock()
	return append([]seen(nil), u.log...)
}

type proxyBox struct {
	*box
	up        *upstream
	addr, log string
}

func freeAddr(t *testing.T) string {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	must(t, err)
	defer l.Close()
	return l.Addr().String()
}

// startProxy starts the proxy in front of `target` ("": the fake model API).
func startProxy(t *testing.T, target string) *proxyBox {
	t.Helper()
	p := &proxyBox{box: newBox(t), up: newUpstream(t), addr: freeAddr(t)}
	if target == "" {
		target = p.up.url
	}
	p.log = filepath.Join(p.tmp, "proxy.log")
	log, err := os.Create(p.log)
	must(t, err)
	defer log.Close()
	cmd := exec.Command(probeBin, "cli", "proxy", "--listen", p.addr)
	cmd.Dir = p.tmp
	cmd.Env = []string{"PATH=/usr/bin:/bin", "HOME=" + p.home, "TMPDIR=" + p.tmp,
		"FACTORY_MODEL_TOKEN=" + realModelToken, "FACTORY_TEST_GITHUB=" + noGitHub,
		"FACTORY_TEST_ANTHROPIC=" + target}
	cmd.Stdout, cmd.Stderr = log, log
	must(t, cmd.Start())
	done := make(chan struct{})
	go func() {
		cmd.Wait()
		close(done)
	}()
	t.Cleanup(func() {
		cmd.Process.Kill()
		<-done
	})
	deadline := time.Now().Add(30 * time.Second)
	for {
		conn, err := net.DialTimeout("tcp", p.addr, time.Second)
		if err == nil {
			conn.Close()
			return p
		}
		select {
		case <-done:
		default:
			if time.Now().Before(deadline) {
				time.Sleep(50 * time.Millisecond)
				continue
			}
		}
		t.Fatalf("the proxy did not start:\n%s", readFile(t, p.log))
	}
}

// request is one request to the proxy. Zero values give a good one.
type request struct {
	method, path string
	body         any               // nil: the good body
	raw          *string           // instead of body
	headers      map[string]string // "-" removes a header
}

type response struct {
	status       int
	header, body string
}

func goodBody() *strictjson.Object {
	return obj("model", "claude-opus-5-5", "max_tokens", 100, "stream", true,
		"messages", arr(obj("role", "user", "content", arr(obj("type", "text",
			"text", "use web_search please é <>")))),
		"tools", arr(obj("name", "Read", "description", "read", "input_schema", obj("type", "object"))),
		"system", arr(obj("type", "text", "text", "sys")), "metadata", obj("user_id", "x"))
}

// with is the good body with some fields changed or added.
func with(pairs ...any) *strictjson.Object {
	o := goodBody()
	for i := 0; i < len(pairs); i += 2 {
		o.Set(pairs[i].(string), pairs[i+1])
	}
	return o
}

func raw(text string) *string { return &text }

func (p *proxyBox) send(x request) response {
	p.t.Helper()
	if x.method == "" {
		x.method = "POST"
	}
	if x.path == "" {
		x.path = "/v1/messages?beta=true"
	}
	var data string
	switch {
	case x.raw != nil:
		data = *x.raw
	case x.body != nil:
		data = toJSON(p.t, x.body)
	default:
		data = toJSON(p.t, goodBody())
	}
	names := []string{"content-type", "x-api-key", "anthropic-version", "content-length"}
	values := map[string]string{"content-type": "application/json", "x-api-key": placeholder,
		"anthropic-version": "2023-06-01", "content-length": fmt.Sprint(len(data))}
	for name, value := range x.headers {
		if _, known := values[name]; !known {
			names = append(names, name)
		}
		values[name] = value
	}
	conn, err := net.DialTimeout("tcp", p.addr, timeout)
	must(p.t, err)
	defer conn.Close()
	must(p.t, conn.SetDeadline(time.Now().Add(30*time.Second)))
	text := x.method + " " + x.path + " HTTP/1.1\r\nHost: " + p.addr + "\r\n"
	for _, name := range names {
		if values[name] != "-" {
			text += name + ": " + values[name] + "\r\n"
		}
	}
	_, err = io.WriteString(conn, text+"\r\n"+data)
	must(p.t, err)
	got, err := http.ReadResponse(bufio.NewReader(conn), &http.Request{Method: x.method})
	must(p.t, err)
	defer got.Body.Close()
	body, err := io.ReadAll(got.Body)
	must(p.t, err)
	return response{got.StatusCode, got.Header.Get("content-type"), string(body)}
}

func TestProxyForwardsTheCheckedBodyWithTheRealKey(t *testing.T) {
	p := startProxy(t, "")
	const beta = "context-1m,fine-grained-tool-streaming"
	got := p.send(request{headers: map[string]string{"anthropic-beta": beta}})
	same(t, got, response{200, "text/event-stream", modelEvents})
	sent := p.up.seen()[0]
	same(t, sent.route, "/v1/messages?beta=true")
	for name, want := range map[string]string{"x-api-key": realModelToken, "content-type": "application/json",
		"anthropic-version": "2023-06-01", "anthropic-beta": beta, "authorization": ""} {
		same(t, sent.headers.Get(name), want)
	}
	same(t, string(sent.body), toJSON(t, goodBody()))
}

func TestProxyReserializesAndDefaults(t *testing.T) {
	p := startProxy(t, "")
	body := `{ "model":"claude-x","messages":[],"max_tokens":1,"temperature":1.50,` +
		`"top_p":1e-7,"top_k":123456789012345678901234567890}   `
	got := p.send(request{raw: &body, path: "/v1/messages", headers: map[string]string{"anthropic-version": "-"}})
	same(t, got.status, 200)
	sent := p.up.seen()[0]
	same(t, sent.route, "/v1/messages")
	same(t, sent.headers.Get("anthropic-version"), "2023-06-01")
	same(t, sent.headers.Get("anthropic-beta"), "")
	same(t, string(sent.body), `{"model": "claude-x", "messages": [], "max_tokens": 1, "temperature": 1.5, `+
		`"top_p": 1e-07, "top_k": 123456789012345678901234567890}`)
}

func TestProxyLeadingSlashesCollapseAsInHTTPServer(t *testing.T) {
	p := startProxy(t, "")
	same(t, p.send(request{path: "//v1/messages"}).status, 200)
	same(t, p.up.seen()[0].route, "/v1/messages")
}

func TestProxyOptionsForTheWholeServerIsRefused(t *testing.T) {
	p := startProxy(t, "")
	conn, err := net.DialTimeout("tcp", p.addr, timeout)
	must(t, err)
	defer conn.Close()
	must(t, conn.SetDeadline(time.Now().Add(10*time.Second)))
	_, err = io.WriteString(conn, "OPTIONS * HTTP/1.1\r\nHost: x\r\nConnection: close\r\n\r\n")
	must(t, err)
	line, err := bufio.NewReader(conn).ReadString('\n')
	must(t, err)
	contains(t, line, " 405 ")
}

func TestProxyPassesAnUpstreamErrorOn(t *testing.T) {
	p := startProxy(t, "")
	p.up.status = 429
	got := p.send(request{})
	same(t, got.status, 429)
	same(t, got.body, modelEvents)
}

func TestProxyUnreachableUpstream(t *testing.T) {
	p := startProxy(t, noGitHub)
	got := p.send(request{})
	same(t, got.status, 502)
	contains(t, got.body, "upstream unreachable")
}

func TestProxyOnlyInlineSources(t *testing.T) { // ADR-0044
	p := startProxy(t, "")
	b64 := func(pairs ...any) *strictjson.Object {
		o := obj("type", "base64", "media_type", "image/png", "data", "AAAA")
		for i := 0; i < len(pairs); i += 2 {
			o.Set(pairs[i].(string), pairs[i+1])
		}
		return o
	}
	text := obj("type", "text", "media_type", "text/plain", "data", "x")
	url := obj("type", "url", "url", "https://evil.example/?d=secret")
	image := func(source any) any { return obj("type", "image", "source", source) }
	document := func(source any) any { return obj("type", "document", "source", source, "title", "t") }
	content := func(c any) any { return obj("type", "content", "content", c) }
	body := func(block any) *strictjson.Object {
		return with("messages", arr(obj("role", "user", "content", arr(block))))
	}
	result := func(block any) *strictjson.Object {
		return body(obj("type", "tool_result", "tool_use_id", "1", "content", arr(block)))
	}
	good := []any{image(b64()), document(b64()), document(text), document(content("words")),
		document(content(arr(obj("type", "text", "text", "t"), image(b64()))))}
	for _, block := range good {
		for _, sent := range []any{body(block), result(block)} {
			if got := p.send(request{body: sent}); got.status != 200 {
				t.Errorf("%s: status %d", canon(sent), got.status)
			}
		}
	}
	forwarded := len(p.up.seen())
	bad := []any{image(url), document(url), image(obj("type", "file", "file_id", "f")), image(text), image(nil),
		image("x"), obj("type", "image"), image(obj()), image(obj("type", arr("base64"))), image(b64("url", "u")),
		image(obj("type", "base64", "data", "AAAA")), image(b64("data", 1)), image(b64("media_type", nil)),
		document(obj("type", "content")), document(content(1)), document(content(arr("x"))),
		document(obj("type", "content", "content", "c", "url", "u")), document(content(arr(document(text)))),
		document(content(arr(image(url))))}
	for _, block := range bad {
		for _, sent := range []any{body(block), result(block), with("system", arr(block))} {
			got := p.send(request{body: sent})
			if got.status != 403 || !strings.Contains(got.body, "only inline sources are allowed") {
				t.Errorf("%s: %d %s", canon(sent), got.status, got.body)
			}
		}
	}
	same(t, len(p.up.seen()), forwarded)
}

func TestProxyRefusals(t *testing.T) {
	p := startProxy(t, "")
	tools := func(v any) request { return request{body: with("tools", v)} }
	messages := func(v any) request { return request{body: with("messages", v)} }
	message := func(role string, content any) request { return messages(arr(obj("role", role, "content", content))) }
	path := func(v string) request { return request{path: v} }
	header := func(name, value string) request { return request{headers: map[string]string{name: value}} }
	noLength := func(method string) request {
		return request{method: method, raw: raw(""), headers: map[string]string{"content-length": "-"}}
	}
	const (
		route      = "only POST /v1/messages"
		credential = "only the placeholder credential is accepted"
		version    = "bad anthropic-version"
		notStrict  = "body is not strict JSON"
	)
	cases := []struct {
		status int
		why    string
		send   request
	}{
		{403, route, path("/v1/files")},
		{403, route, path("/v1/messages/count_tokens")},
		{403, route, path("/v1/messages?x=1")},
		{403, route, path("/v1/%6dessages")},
		{403, credential, header("x-api-key", "sk-ant-other")},
		{403, credential, header("x-api-key", "-")},
		{403, credential, header("authorization", "Bearer x")},
		{403, credential, header("authorization", "")},
		{411, "content-length", noLength("POST")},
		{411, "content-length", request{raw: raw(""), headers: map[string]string{"content-length": "20000001"}}},
		{403, "top-level field 'container' is not allowed",
			request{body: with("mcp_servers", arr(), "container", "c")}},
		{400, "model must name a Claude model", request{body: with("model", "gpt-9")}},
		{400, "model must name a Claude model", request{body: with("model", "claude-x\n")}},
		{400, "body must be a JSON object", request{body: arr(1)}},
		{403, "tools[0]: server-side tool 'web_search_20250305'",
			tools(arr(obj("type", "web_search_20250305", "name", "web_search")))},
		{403, "tools[0]: server-side tool None", tools(arr(obj("type", nil, "name", "x")))},
		{403, "tools[0]: only name", tools(arr(obj("name", "x", "url", "u")))},
		{403, "tools[0]: only name", tools(obj("name", "x"))},
		{403, "tools[0]: only name", tools("x")},
		{400, "tools[0]: name missing", tools(arr(obj("description", "d")))},
		{400, "tools must be a list", tools("")},
		{400, "tools must be a list", tools(obj())},
		{400, "messages must be a list", messages(nil)},
		{400, "messages[0]: only role", message("system", "x")},
		{400, "messages[0]: only role", messages(arr(obj("role", "user", "content", "x", "id", 1)))},
		{400, "messages[0].content: content must be", messages(arr(obj("role", "user")))},
		{403, "messages[0].content[0]: block type 'server_tool_use' is not allowed",
			message("assistant", arr(obj("type", "server_tool_use")))},
		{403, "messages[0].content[0].content[0]: block type 'web_fetch_result' is not allowed",
			message("user", arr(obj("type", "tool_result", "content", arr(obj("type", "web_fetch_result")))))},
		{403, "messages[0].content[0]: block type 'str' is not allowed", message("user", arr("x"))},
		{403, "system[0]: block type None is not allowed", request{body: with("system", arr(obj()))}},
		{403, "metadata may hold user_id only", request{body: with("metadata", obj("user_id", "x", "webhook", "u"))}},
		{403, "metadata may hold user_id only", request{body: with("metadata", arr())}},
		{400, "body is not strict JSON: duplicate key 'model'",
			request{raw: raw(`{"model": "claude-x", "model": "claude-y", "messages": []}`)}},
		{400, notStrict, request{raw: raw("{")}},
		{400, notStrict, request{raw: raw("{\"a\": \"\xff\"}")}},
		{400, version, header("anthropic-beta", "a b")},
		{400, version, header("anthropic-beta", "")},
		{400, version, header("anthropic-version", "latest")},
		{405, route, noLength("GET")},
		{405, route, noLength("DELETE")},
	}
	for i, x := range cases {
		got := p.send(x.send)
		if got.status != x.status || got.header != "application/json" {
			t.Errorf("case %d (%s): %d %q %s", i, x.why, got.status, got.header, got.body)
			continue
		}
		doc := parseJSON(t, got.body)
		equal(t, dig(doc, "error", "type"), "proxy_refused")
		contains(t, dig(doc, "error", "message").(string), x.why)
	}
	same(t, len(p.up.seen()), 0)
	log := readFile(t, p.log)
	contains(t, log, "factory proxy: refused 405: only POST /v1/messages")
	lacks(t, log, realModelToken)
}

func TestProxyNeedsTheRealTokenAndAListenAddress(t *testing.T) {
	b := newBox(t)
	for _, env := range []map[string]string{{}, {"FACTORY_MODEL_TOKEN": placeholder}} {
		r := b.exit(b.exec(runOpts{env: env}, "proxy", "--listen", "127.0.0.1:1"), 1)
		contains(t, r.err, "FACTORY_MODEL_TOKEN must hold the real model token")
	}
	for _, listen := range []string{"nope", ":80", "127.0.0.1:", "127.0.0.1:http"} {
		r := b.exit(b.exec(runOpts{env: map[string]string{"FACTORY_MODEL_TOKEN": realModelToken}},
			"proxy", "--listen", listen), 1)
		contains(t, r.err, "is not host:port")
	}
}
