// Package httpclient is JSON over HTTPS, as factory/http.py. Design 6.1,
// 11.4, 12.4.
//
// The client holds all policy: https only, allowed hosts, retries, size caps,
// redirects, token redaction. A Transport only moves bytes.
//
// Every failure of a call is an *Error, which means exit code 5.
package httpclient

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"math"
	"math/big"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/pycompat"
	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/strictjson"
)

// Limits and fixed values, the same as in factory/http.py.
const (
	DefaultMaxBytes   = 10 * 1024 * 1024 // JSON responses
	DefaultTimeout    = 30 * time.Second // per step of one attempt
	DefaultAttempts   = 4                // first try plus three retries
	DefaultMaxWait    = 60.0             // seconds: longest single wait
	DefaultWaitBudget = 120.0            // seconds: total wait of one call
	DefaultMaxPages   = 20
	MaxRedirects      = 3
	chunkSize         = 64 * 1024
	userAgent         = "atra-agent-factory"
	apiVersion        = "2022-11-28"
)

// Kinds of *Error. NotFound and AccessDenied let a caller tell "not there" and
// "no access" apart.
const (
	KindHTTP         = "HttpError"
	KindNotFound     = "NotFound"     // 404 or 410
	KindAccessDenied = "AccessDenied" // 403 that is not a rate limit
	KindShape        = "ShapeError"   // the response did not have the documented shape
)

// ExitTransport is exit code 5 of design 11.4.
const ExitTransport = 5

// Error is a transport failure. Status is 0 when no response came.
type Error struct {
	Kind, Message string
	Status        int
}

func (e *Error) Error() string { return e.Message }

// IsNotFound says whether err is a NotFound error.
func IsNotFound(err error) bool { return kindOf(err) == KindNotFound }

// IsAccessDenied says whether err is an AccessDenied error.
func IsAccessDenied(err error) bool { return kindOf(err) == KindAccessDenied }

func kindOf(err error) string {
	var e *Error
	if errors.As(err, &e) {
		return e.Kind
	}
	return ""
}

// Options changes a limit. A zero value means the default.
type Options struct {
	MaxBytes   int64
	Timeout    time.Duration
	Attempts   int
	MaxWait    float64 // seconds
	WaitBudget float64 // seconds
	Sleep      func(seconds float64)
	Now        func() float64 // Unix time in seconds
	Log        func(string)
	Plain      bool // a plain JSON API (YouTrack): no GitHub media type or version header
}

// Client is one API base and one token. It sends the token only to the base host.
type Client struct {
	BaseURL   string
	GitHub    bool
	host      string
	token     func() string // a func, so that no print of the client can show it
	transport Transport
	o         Options
}

var tokenOK = regexp.MustCompile(`^[\x21-\x7e]+$`)

// New checks the base URL and the token. A nil transport means the real one.
func New(baseURL, token string, transport Transport, o Options) (*Client, error) {
	u, err := url.Parse(baseURL)
	if err != nil || u.Scheme != "https" || u.Hostname() == "" || !ascii(u.Hostname()) || u.RawQuery != "" || u.Fragment != "" {
		return nil, &Error{Kind: KindHTTP, Message: "the API base URL must be a plain https:// URL"}
	}
	if !tokenOK.MatchString(token) {
		return nil, &Error{Kind: KindHTTP, Message: "the token is empty or holds characters a header cannot carry"}
	}
	if transport == nil {
		transport = NewTransport(nil)
	}
	if o.MaxBytes == 0 {
		o.MaxBytes = DefaultMaxBytes
	}
	if o.Timeout == 0 {
		o.Timeout = DefaultTimeout
	}
	if o.Attempts == 0 {
		o.Attempts = DefaultAttempts
	}
	if o.MaxWait == 0 {
		o.MaxWait = DefaultMaxWait
	}
	if o.WaitBudget == 0 {
		o.WaitBudget = DefaultWaitBudget
	}
	if o.Sleep == nil {
		o.Sleep = func(s float64) { time.Sleep(time.Duration(s * float64(time.Second))) }
	}
	if o.Now == nil {
		o.Now = func() float64 { return float64(time.Now().UnixNano()) / 1e9 }
	}
	return &Client{strings.TrimRight(baseURL, "/"), !o.Plain, strings.ToLower(u.Hostname()), func() string { return token }, transport, o}, nil
}

// String and GoString keep the token out of every print.
func (c Client) String() string { return "HttpClient(" + pycompat.Repr(c.BaseURL) + ")" }

// GoString is String.
func (c Client) GoString() string { return c.String() }

// Redact removes the token. Every message and log line passes through here.
func (c *Client) Redact(text string) string { return strings.ReplaceAll(text, c.token(), "[redacted]") }

func (c *Client) emit(format string, a ...any) {
	if c.o.Log != nil {
		c.o.Log(c.Redact(fmt.Sprintf(format, a...)))
	}
}

func (c *Client) fail(kind string, status int, format string, a ...any) *Error {
	return &Error{kind, c.Redact(fmt.Sprintf(format, a...)), status}
}

func (c *Client) failf(format string, a ...any) *Error { return c.fail(KindHTTP, 0, format, a...) }

// Query encodes parameters in their order, as urllib.parse.urlencode does.
func Query(params *strictjson.Object) string {
	if params == nil {
		return ""
	}
	pairs := make([]string, 0, params.Len())
	for _, k := range params.Keys {
		pairs = append(pairs, url.QueryEscape(k)+"="+url.QueryEscape(paramText(params.Value(k))))
	}
	return strings.Join(pairs, "&")
}

// paramText is str(v) for the values the factory sends.
func paramText(v any) string {
	switch t := v.(type) {
	case nil:
		return "None"
	case bool:
		if t {
			return "True"
		}
		return "False"
	case string:
		return t
	}
	return strictjson.Dumps(v, strictjson.Style{})
}

// URL is the base plus path and parameters.
func (c *Client) URL(path string, params *strictjson.Object) (string, error) {
	if !strings.HasPrefix(path, "/") || strings.HasPrefix(path, "//") {
		return "", c.failf("an API path must start with a single /")
	}
	out := c.BaseURL + path
	if params.Len() > 0 {
		out += "?" + Query(params)
	}
	return out, nil
}

// pathOnly is host and path, never the query: codeload URLs carry a token there.
func pathOnly(raw string) string {
	u, err := url.Parse(raw)
	if err != nil {
		return ""
	}
	return strings.ToLower(u.Hostname()) + u.EscapedPath()
}

// plainText says whether s holds printable ASCII only, and no space.
func plainText(s string) bool {
	return !strings.ContainsFunc(s, func(r rune) bool { return r <= ' ' || r > '~' })
}

// ascii says whether s holds ASCII only.
func ascii(s string) bool {
	return !strings.ContainsFunc(s, func(r rune) bool { return r > unicode.MaxASCII })
}

func (c *Client) checkURL(raw string, allowed []string) (string, error) {
	// url.Parse would escape a space or a non-ASCII byte. urllib sends nothing
	// for such a URL.
	u, err := url.Parse(raw)
	if err != nil || !plainText(raw) {
		return "", c.failf("refused a malformed URL")
	}
	port := u.Port()
	number := 443
	if port != "" {
		if number, err = strconv.Atoi(port); err != nil || number > 65535 {
			return "", c.failf("refused a malformed URL")
		}
	}
	// Checked before lower-casing: ToLower turns U+0130 into "i", so another
	// domain would pass for an allowed one and get the token.
	if !ascii(u.Hostname()) {
		return "", c.failf("refused a malformed URL")
	}
	host := strings.ToLower(u.Hostname())
	if u.Scheme != "https" {
		return "", c.failf("refused a URL that is not https: %s", pathOnly(raw))
	}
	if u.User != nil || number != 443 {
		return "", c.failf("refused a URL with credentials or a port: %s", host)
	}
	if !slices.Contains(allowed, host) {
		return "", c.failf("refused host %s", host)
	}
	return host, nil
}

func (c *Client) headers(host, accept string, hasBody bool) [][2]string {
	headers := [][2]string{{"Accept", accept}, {"User-Agent", userAgent}}
	if c.GitHub {
		headers = append(headers, [2]string{"X-GitHub-Api-Version", apiVersion})
	}
	headers = append(headers, [2]string{"Accept-Encoding", "identity"})
	if hasBody {
		headers = append(headers, [2]string{"Content-Type", "application/json"})
	}
	if host == c.host {
		headers = append(headers, [2]string{"Authorization", "Bearer " + c.token()})
	}
	return headers
}

var digits = regexp.MustCompile(`^[0-9]+$`)

// wait is the seconds to wait before a retry, from Retry-After or the
// rate-limit headers.
func (c *Client) wait(r *Response) (float64, bool) {
	if after, ok := r.Header["retry-after"]; ok {
		text := pycompat.Strip(after)
		if digits.MatchString(text) {
			n, err := strconv.ParseFloat(text, 64)
			if err != nil {
				n = math.Inf(1)
			}
			return n, true
		}
		when, ok := httpDate(text)
		if !ok {
			return 0, false
		}
		return math.Max(0, float64(when)-c.o.Now()), true
	}
	if pycompat.Strip(r.Header["x-ratelimit-remaining"]) == "0" {
		reset := pycompat.Strip(r.Header["x-ratelimit-reset"])
		if digits.MatchString(reset) {
			n, err := strconv.ParseFloat(reset, 64)
			if err != nil {
				n = math.Inf(1)
			}
			return math.Max(0, n-c.o.Now()) + 1, true
		}
	}
	return 0, false
}

func rateLimited(r *Response) bool {
	if r.Status == 429 {
		return true
	}
	if r.Status != 403 {
		return false
	}
	_, after := r.Header["retry-after"]
	return after || pycompat.Strip(r.Header["x-ratelimit-remaining"]) == "0"
}

func (c *Client) pause(what string, delay, waited float64, why string) (float64, error) {
	if waited+delay > c.o.WaitBudget {
		return 0, c.failf("%s: gave up after waiting %d s (%s)", what, int(waited), why)
	}
	c.emit("%s: %s; retrying in %.1f s", what, why, delay)
	c.o.Sleep(delay)
	return waited + delay, nil
}

// send sends with retries and redirects. It returns a 2xx response, or fails.
func (c *Client) send(method, target string, body []byte, accept string, idempotent bool,
	allowed []string, timeout time.Duration) (*Response, error) {
	waited, hops, attempt := 0.0, 0, 0
	what := method + " " + pathOnly(target)
	backoff := func() float64 { return math.Min(math.Pow(2, float64(attempt-1)), c.o.MaxWait) }
	for {
		attempt++
		host, err := c.checkURL(target, allowed)
		if err != nil {
			return nil, err
		}
		resp, err := c.transport.Send(&Request{method, target, hidden(c.headers(host, accept, body != nil)), body, timeout})
		if err != nil {
			reason := errorName(err)
			if idempotent && attempt < c.o.Attempts {
				if waited, err = c.pause(what, backoff(), waited, reason+", no response"); err != nil {
					return nil, err
				}
				continue
			}
			return nil, c.failf("%s: no response (%s) after %d attempt(s)", what, reason, attempt)
		}
		c.emit("%s -> %d (attempt %d)", what, resp.Status, attempt)
		status := resp.Status
		if status >= 200 && status < 300 {
			return resp, nil
		}
		switch status {
		case 301, 302, 303, 307, 308:
			location := resp.Header["location"]
			resp.Body.Close()
			hops++
			if location == "" || hops > MaxRedirects {
				return nil, c.fail(KindHTTP, status, "%s: too many redirects or no Location", what)
			}
			if method != "GET" {
				return nil, c.fail(KindHTTP, status, "%s: refused a redirect of a %s request", what, method)
			}
			from, err := url.Parse(target)
			// Checked before the join: Parse would escape a non-ASCII character.
			if err != nil || !plainText(location) {
				return nil, c.failf("refused a malformed URL")
			}
			next, err := from.Parse(location)
			if err != nil {
				return nil, c.failf("refused a malformed URL")
			}
			if _, err := c.checkURL(next.String(), allowed); err != nil {
				return nil, err
			}
			target, attempt = next.String(), 0
			continue
		}
		limited := rateLimited(resp)
		if (limited || idempotent && slices.Contains([]int{429, 500, 502, 503, 504}, status)) && attempt < c.o.Attempts {
			delay, ok := c.wait(resp)
			if !ok {
				delay = backoff()
			}
			resp.Body.Close()
			if delay > c.o.MaxWait {
				return nil, c.fail(KindHTTP, status, "%s: rate limited; the server asks to wait %.0f s, "+
					"more than the cap of %d s", what, math.Trunc(delay), int(c.o.MaxWait))
			}
			if waited, err = c.pause(what, delay, waited, "status "+strconv.Itoa(status)); err != nil {
				return nil, err
			}
			continue
		}
		detail := c.errorDetail(resp)
		switch {
		case limited:
			return nil, c.fail(KindHTTP, status, "%s: rate limited (status %d)%s", what, status, detail)
		case status == 404 || status == 410:
			return nil, c.fail(KindNotFound, status, "%s: not found (status %d)%s", what, status, detail)
		case status == 403:
			return nil, c.fail(KindAccessDenied, status, "%s: access denied (status 403)%s", what, detail)
		}
		return nil, c.fail(KindHTTP, status, "%s: status %d%s", what, status, detail)
	}
}

// short is one line of at most 200 characters: every rune outside space to
// tilde is replaced. It redacts before the cut: a cut token no longer matches.
func (c *Client) short(s string) string {
	out := []byte{}
	for _, r := range c.Redact(s) {
		if len(out) == 200 {
			break
		}
		if r < 0x20 || r > 0x7e {
			r = '?'
		}
		out = append(out, byte(r))
	}
	return string(out)
}

// replaceInvalid is Python's decode("utf-8", "replace"): one U+FFFD for each
// longest start of a sequence that goes wrong. ToValidUTF8 merges whole runs.
func replaceInvalid(raw []byte) string {
	var out strings.Builder
	for len(raw) > 0 {
		r, n := utf8.DecodeRune(raw)
		if r == utf8.RuneError && n == 1 {
			n = brokenLength(raw)
		}
		out.WriteRune(r)
		raw = raw[n:]
	}
	return out.String()
}

// brokenLength is how many bytes of an invalid sequence belong together.
func brokenLength(raw []byte) int {
	lead, low, high, size := raw[0], byte(0x80), byte(0xbf), 0
	switch {
	case lead >= 0xc2 && lead <= 0xdf:
		size = 2
	case lead >= 0xe0 && lead <= 0xef:
		size = 3
	case lead >= 0xf0 && lead <= 0xf4:
		size = 4
	}
	switch lead {
	case 0xe0:
		low = 0xa0
	case 0xed:
		high = 0x9f
	case 0xf0:
		low = 0x90
	case 0xf4:
		high = 0x8f
	}
	n := 1
	for n < size && n < len(raw) && raw[n] >= low && raw[n] <= high {
		n, low, high = n+1, 0x80, 0xbf
	}
	return n
}

// errorDetail is GitHub's `message` field, short and on one line. Data, never trusted.
func (c *Client) errorDetail(r *Response) string {
	defer r.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(r.Body, 4096))
	if err != nil {
		return ""
	}
	v, err := strictjson.Parse(replaceInvalid(raw))
	if err != nil {
		return ""
	}
	o, _ := v.(*strictjson.Object)
	msg, ok := o.Value("message").(string)
	if !ok {
		return ""
	}
	return ": " + c.short(msg)
}

func declaredLength(r *Response) (int64, bool) {
	text := pycompat.Strip(r.Header["content-length"])
	if !digits.MatchString(text) {
		return 0, false
	}
	n, err := strconv.ParseInt(text, 10, 64)
	if err != nil {
		n = math.MaxInt64
	}
	return n, true
}

func (c *Client) readCapped(r *Response, limit int64, what string) ([]byte, error) {
	defer r.Body.Close()
	if n, ok := declaredLength(r); ok && n > limit {
		return nil, c.failf("%s: response is %d bytes, over the cap of %d", what, n, limit)
	}
	raw, err := io.ReadAll(io.LimitReader(r.Body, limit+1))
	if err != nil {
		return nil, c.failf("%s: read failed (%s)", what, errorName(err))
	}
	if int64(len(raw)) > limit {
		return nil, c.failf("%s: response is over the cap of %d bytes", what, limit)
	}
	return raw, nil
}

// Response data of a JSON call.
type JSONResponse struct {
	Status int
	Header map[string]string
	Data   any // a strictjson value
}

// Call is what a request may carry. A nil Body sends none.
type Call struct {
	Params     *strictjson.Object
	Body       any
	Idempotent *bool // nil: by the method
	MaxBytes   int64
}

// Idempotent marks a call that is safe to send again.
func Idempotent() *bool { yes := true; return &yes }

// RequestJSON is one JSON call. target is a path on the base, or a full URL on
// the base host.
func (c *Client) RequestJSON(method, target string, call Call) (*JSONResponse, error) {
	method = strings.ToUpper(method)
	if !strings.HasPrefix(target, "https://") {
		var err error
		if target, err = c.URL(target, call.Params); err != nil {
			return nil, err
		}
	}
	var data []byte
	if call.Body != nil {
		data = []byte(strictjson.Dumps(call.Body, strictjson.Style{}))
	}
	idempotent := slices.Contains([]string{"GET", "HEAD", "PUT", "DELETE", "OPTIONS"}, method)
	if call.Idempotent != nil {
		idempotent = *call.Idempotent
	}
	accept := "application/json"
	if c.GitHub {
		accept = "application/vnd.github+json"
	}
	resp, err := c.send(method, target, data, accept, idempotent, []string{c.host}, c.o.Timeout)
	if err != nil {
		return nil, err
	}
	what := method + " " + pathOnly(target)
	limit := call.MaxBytes
	if limit == 0 {
		limit = c.o.MaxBytes
	}
	raw, err := c.readCapped(resp, limit, what)
	if err != nil {
		return nil, err
	}
	out := &JSONResponse{Status: resp.Status, Header: resp.Header}
	if len(raw) == 0 {
		return out, nil
	}
	if !utf8.Valid(raw) {
		return nil, c.fail(KindHTTP, resp.Status, "%s: response is not UTF-8", what)
	}
	if bytes.HasPrefix(raw, []byte("\uFEFF")) {
		return nil, c.fail(KindHTTP, resp.Status, "%s: not valid JSON: Unexpected UTF-8 BOM (decode using utf-8-sig) "+
			"at line 1, column 1", what)
	}
	if out.Data, err = strictjson.Parse(string(raw)); err != nil {
		return nil, c.fail(KindHTTP, resp.Status, "%s: %s", what, err)
	}
	return out, nil
}

// Get returns the data of a GET.
func (c *Client) Get(path string, params *strictjson.Object) (any, error) {
	resp, err := c.RequestJSON("GET", path, Call{Params: params})
	if err != nil {
		return nil, err
	}
	return resp.Data, nil
}

// All well-formed parameter forms are read, so that none hides a `rel`. A
// malformed header is read as far as it goes and can still end a list early.
var (
	space     = "[" + pycompat.SpaceClass + "]*"
	paramName = `[^;,="<>` + pycompat.SpaceClass + `]+`
	quoted    = `"(?:[^"\\]|\\(?-s:.))*"`
	bare      = `[^;,` + pycompat.SpaceClass + `]`
	linkPart  = regexp.MustCompile(`<([^<>]*)>((?:` + space + `;(?:` + space + paramName + `(?:` + space + `=` + space +
		`(?:` + quoted + `|` + bare + `*))?)?)*)`)
	linkParam = regexp.MustCompile(`;` + space + `(` + paramName + `)` + space + `=` + space +
		`(?:(` + quoted + `)|(` + bare + `+))`)
)

// ParseLinkHeader turns `<url>; rel="next"` into {"next": url}.
func ParseLinkHeader(value string) map[string]string {
	out := map[string]string{}
	for _, part := range linkPart.FindAllStringSubmatch(value, -1) {
		for _, m := range linkParam.FindAllStringSubmatch(part[2], -1) {
			if strings.ToLower(m[1]) != "rel" {
				continue
			}
			value := m[3]
			if m[2] != "" {
				value = m[2][1 : len(m[2])-1]
			}
			for _, rel := range pycompat.Fields(value) {
				rel = strings.ToLower(rel)
				if _, seen := out[rel]; !seen {
					out[rel] = part[1]
				}
			}
		}
	}
	return out
}

// Paginate follows `Link: rel="next"`. More pages than maxPages fails; it
// never truncates.
func (c *Client) Paginate(path string, params *strictjson.Object, maxPages int) ([]any, error) {
	query := strictjson.NewObject()
	query.Set("per_page", 100)
	if params != nil {
		for _, k := range params.Keys {
			query.Set(k, params.Value(k))
		}
	}
	next, err := c.URL(path, query)
	if err != nil {
		return nil, err
	}
	items := []any{}
	for pages, more := 1, true; more; pages++ {
		if pages > maxPages {
			return nil, c.failf("GET %s: more than %d pages", pathOnly(next), maxPages)
		}
		resp, err := c.RequestJSON("GET", next, Call{})
		if err != nil {
			return nil, err
		}
		page, ok := resp.Data.([]any)
		if !ok {
			return nil, c.failf("GET %s: expected a list", pathOnly(next))
		}
		items = append(items, page...)
		next, more = ParseLinkHeader(resp.Header["link"])["next"]
		if more {
			if _, err := c.checkURL(next, []string{c.host}); err != nil {
				return nil, err
			}
		}
	}
	return items, nil
}

// truthy is Python's bool() of a JSON value.
func truthy(v any) bool {
	switch t := v.(type) {
	case nil:
		return false
	case bool:
		return t
	case string:
		return t != ""
	case *big.Int:
		return t.Sign() != 0
	case float64:
		return t != 0
	case []any:
		return len(t) > 0
	case *strictjson.Object:
		return t.Len() > 0
	}
	return true
}

// GraphQL runs a read-only query and returns `data`. Errors map to NotFound,
// AccessDenied or HttpError.
func (c *Client) GraphQL(query string, variables *strictjson.Object) (*strictjson.Object, error) {
	body := strictjson.NewObject()
	body.Set("query", query)
	if variables == nil {
		variables = strictjson.NewObject()
	}
	body.Set("variables", variables)
	resp, err := c.RequestJSON("POST", "/graphql", Call{Body: body, Idempotent: Idempotent()})
	if err != nil {
		return nil, err
	}
	payload, ok := resp.Data.(*strictjson.Object)
	if !ok {
		return nil, c.failf("POST /graphql: expected an object")
	}
	if value := payload.Value("errors"); truthy(value) {
		errs, _ := value.([]any)
		types := map[string]bool{}
		for _, e := range errs {
			o, _ := e.(*strictjson.Object)
			kind, _ := o.Value("type").(string)
			types[kind] = true
		}
		detail := "error"
		var first *strictjson.Object
		if len(errs) > 0 {
			first, _ = errs[0].(*strictjson.Object)
		}
		if msg, ok := first.Value("message").(string); ok {
			detail = c.short(msg)
		}
		switch {
		case types["NOT_FOUND"]:
			return nil, c.fail(KindNotFound, 0, "POST /graphql: not found: %s", detail)
		case types["FORBIDDEN"]:
			return nil, c.fail(KindAccessDenied, 0, "POST /graphql: access denied: %s", detail)
		}
		return nil, c.failf("POST /graphql: %s", detail)
	}
	data, ok := payload.Value("data").(*strictjson.Object)
	if !ok {
		return nil, c.failf("POST /graphql: no data")
	}
	return data, nil
}
