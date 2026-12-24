package httpclient

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"syscall"
	"time"
)

// Request is one attempt. Headers keep their order.
type Request struct {
	Method, URL string
	Headers     func() [][2]string // a func, so that no print can show the token
	Body        []byte             // nil: no body
	Timeout     time.Duration
}

func hidden(headers [][2]string) func() [][2]string {
	return func() [][2]string { return headers }
}

// Header returns the first value of name, ignoring case.
func (r *Request) Header(name string) (string, bool) {
	for _, h := range r.Headers() {
		if strings.EqualFold(h[0], name) {
			return h[1], true
		}
	}
	return "", false
}

// String leaves out headers and body: they can hold the token.
// Limit: fmt calls no method on an unexported field, so a Request held in one
// still prints its URL, and a codeload URL has a token in its query.
func (r Request) String() string { return r.Method + " " + pathOnly(r.URL) }

// Format prints String for every verb: %d and %t would show the fields.
func (r Request) Format(f fmt.State, _ rune) { io.WriteString(f, r.String()) }

// MarshalJSON keeps headers and body out of JSON and of structured logs.
func (r Request) MarshalJSON() ([]byte, error) { return json.Marshal(r.String()) }

// Response is what came back. Header names are lower case.
type Response struct {
	Status int
	Header map[string]string
	Body   io.ReadCloser
}

// Transport moves bytes. It never follows a redirect and never retries, so
// tests inject a fake.
type Transport interface {
	Send(*Request) (*Response, error)
}

// SendError says that no response came, or that a read failed. Name is the
// Python exception type for the same event. It holds no detail: a library
// message may hold a URL or worse.
type SendError struct{ Name string }

func (e *SendError) Error() string { return e.Name }

func errorName(err error) string {
	var named *SendError
	var network net.Error
	switch {
	case errors.As(err, &named):
		return named.Name
	case errors.Is(err, context.DeadlineExceeded), errors.As(err, &network) && network.Timeout():
		return "TimeoutError"
	case errors.Is(err, syscall.ECONNRESET):
		return "ConnectionResetError"
	case errors.Is(err, io.EOF):
		return "RemoteDisconnected"
	}
	return "URLError"
}

type netTransport struct{ rt http.RoundTripper }

// DefaultRoundTripper is the one real way out: no proxies, default TLS,
// HTTP/1.1, one connection per request, and bytes as the server sent them.
func DefaultRoundTripper() *http.Transport {
	protocols := new(http.Protocols)
	protocols.SetHTTP1(true)
	return &http.Transport{
		Proxy:              nil, // 11.4: proxy variables are not used
		DisableKeepAlives:  true,
		DisableCompression: true,
		Protocols:          protocols,
	}
}

// NewTransport sends over rt; nil means DefaultRoundTripper. A RoundTripper
// never follows redirects. The transport refuses every URL that is not https.
func NewTransport(rt http.RoundTripper) Transport {
	if rt == nil {
		rt = DefaultRoundTripper()
	}
	return &netTransport{rt}
}

// idleBody restarts the clock on each read, as a socket timeout does.
type idleBody struct {
	body    io.ReadCloser
	ctx     context.Context
	cancel  context.CancelFunc
	timer   *time.Timer
	timeout time.Duration
}

func (b *idleBody) Read(p []byte) (int, error) {
	b.timer.Reset(b.timeout)
	n, err := b.body.Read(p)
	if err != nil && !errors.Is(err, io.EOF) {
		name := errorName(err)
		if b.ctx.Err() != nil {
			name = "TimeoutError"
		} else if errors.Is(err, io.ErrUnexpectedEOF) {
			name = "IncompleteRead"
		}
		return n, &SendError{name}
	}
	return n, err
}

func (b *idleBody) Close() error {
	b.timer.Stop()
	defer b.cancel()
	return b.body.Close()
}

// latin1 reads header bytes as http.client does: one byte, one character.
func latin1(s string) string {
	out := make([]rune, len(s))
	for i := range len(s) {
		out[i] = rune(s[i])
	}
	return string(out)
}

func (t *netTransport) Send(r *Request) (*Response, error) {
	if !strings.HasPrefix(strings.ToLower(r.URL), "https://") {
		return nil, &SendError{"OSError"}
	}
	ctx, cancel := context.WithCancel(context.Background())
	timer := time.AfterFunc(r.Timeout, cancel)
	stop := func() {
		timer.Stop()
		cancel()
	}
	var body io.Reader
	if r.Body != nil {
		body = bytes.NewReader(r.Body)
	}
	req, err := http.NewRequestWithContext(ctx, r.Method, r.URL, body)
	if err != nil {
		stop()
		return nil, &SendError{"ValueError"}
	}
	for _, h := range r.Headers() {
		req.Header.Set(h[0], h[1])
	}
	raw, err := t.rt.RoundTrip(req)
	if err != nil {
		name := errorName(err)
		if ctx.Err() != nil {
			name = "TimeoutError"
		}
		stop()
		return nil, &SendError{name}
	}
	header := map[string]string{}
	for name, values := range raw.Header {
		header[strings.ToLower(name)] = latin1(strings.Join(values, ", "))
	}
	// net/http takes Content-Length out of the headers of some responses.
	return &Response{raw.StatusCode, header, &idleBody{raw.Body, ctx, cancel, timer, r.Timeout}}, nil
}
