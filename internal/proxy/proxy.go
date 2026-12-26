// Package proxy is `factory proxy` (12.5, spike S4): the model proxy of the
// agent job, as factory/proxy.py.
//
// The agent container has no other way out. This proxy holds the real model
// token; the harness holds only a placeholder. It forwards one thing: `POST
// /v1/messages`, with a body that passes an allowlist. It forwards the
// re-serialized body it checked, never the raw bytes, and streams the answer.
package proxy

import (
	"bytes"
	"io"
	"math/big"
	"net"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/pycompat"
	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/strictjson"
)

const (
	// Placeholder is the only credential the proxy accepts.
	Placeholder = "factory-proxy-placeholder"
	// Upstream is where checked requests go.
	Upstream = "https://api.anthropic.com"
	maxBody  = 20_000_000
	timeout  = 600 * time.Second
)

var (
	topFields = []string{"model", "max_tokens", "messages", "system", "tools", "tool_choice", "metadata",
		"stream", "thinking", "temperature", "top_p", "top_k", "stop_sequences", "context_management",
		"output_config"}
	toolFields = []string{"name", "description", "input_schema", "cache_control", "type"}
	blockTypes = []string{"text", "image", "document", "tool_use", "tool_result", "thinking", "redacted_thinking"}
	modelRE    = regexp.MustCompile(`\Aclaude-[a-z0-9.-]{1,64}\z`)
	betaRE     = regexp.MustCompile(`\A[a-z0-9-]{1,64}\z`) // one name of anthropic-beta
	versionRE  = regexp.MustCompile(`\A[0-9]{4}-[0-9]{2}-[0-9]{2}\z`)
)

// betaList says whether value is 1 to 32 names with commas between them. RE2
// cannot repeat that far in one pattern.
func betaList(value string) bool {
	names := strings.Split(value, ",")
	return len(names) <= 32 && !slices.ContainsFunc(names, func(n string) bool { return !betaRE.MatchString(n) })
}

type object = strictjson.Object

type refused struct {
	status int
	why    string
}

func no(status int, why string) *refused { return &refused{status, why} }

// typeName is Python's name of a JSON value's type.
func typeName(v any) string {
	switch v.(type) {
	case nil:
		return "NoneType"
	case bool:
		return "bool"
	case string:
		return "str"
	case *big.Int:
		return "int"
	case float64:
		return "float"
	case []any:
		return "list"
	}
	return "dict"
}

// repr is Python's repr of a type field.
func repr(v any) string {
	switch t := v.(type) {
	case nil:
		return "None"
	case string:
		return pycompat.Repr(t)
	case bool:
		if t {
			return "True"
		}
		return "False"
	case *big.Int:
		return t.String()
	case float64:
		return strictjson.FloatRepr(t)
	}
	return "a " + typeName(v)
}

// extra is the first key of o, in sorted order, that is not allowed.
func extra(o *object, allowed []string) (string, bool) {
	var out []string
	for _, k := range o.Keys {
		if !slices.Contains(allowed, k) {
			out = append(out, k)
		}
	}
	if len(out) == 0 {
		return "", false
	}
	slices.Sort(out)
	return out[0], true
}

// inline says that the content of an image or document block is in the request
// itself (ADR-0044): no address to fetch and no file to read.
func inline(block *object, kind, where string) *refused {
	deny := no(403, where+".source: only inline sources are allowed")
	source, ok := block.Value("source").(*object)
	if !ok {
		return deny
	}
	sourceType, _ := source.Value("type").(string)
	if kind == "document" && sourceType == "content" {
		content, has := source.Get("content")
		if _, more := extra(source, []string{"type", "content"}); more || !has {
			return deny
		}
		if _, ok := content.(string); ok {
			return nil
		}
		list, ok := content.([]any)
		if !ok {
			return deny
		}
		for _, e := range list {
			inner, ok := e.(*object)
			if !ok || (inner.Value("type") != "text" && inner.Value("type") != "image") {
				return deny
			}
		}
		return blocks(content, where+".source.content")
	}
	if sourceType != "base64" && (kind != "document" || sourceType != "text") {
		return deny
	}
	if _, more := extra(source, []string{"type", "media_type", "data"}); more {
		return deny
	}
	for _, key := range []string{"media_type", "data"} {
		if _, ok := source.Value(key).(string); !ok {
			return deny
		}
	}
	return nil
}

func blocks(content any, where string) *refused {
	if _, ok := content.(string); ok {
		return nil
	}
	list, ok := content.([]any)
	if !ok {
		return no(400, where+": content must be a string or a list")
	}
	for i, e := range list {
		at := where + "[" + strconv.Itoa(i) + "]"
		block, isObject := e.(*object)
		var kind any = typeName(e)
		if isObject {
			kind = block.Value("type")
		}
		name, _ := kind.(string)
		if !isObject || !slices.Contains(blockTypes, name) {
			return no(403, at+": block type "+repr(kind)+" is not allowed")
		}
		if name == "image" || name == "document" {
			if r := inline(block, name, at); r != nil {
				return r
			}
		}
		if inner, has := block.Get("content"); name == "tool_result" && has {
			if r := blocks(inner, at+".content"); r != nil {
				return r
			}
		}
	}
	return nil
}

func tools(v any) *refused {
	list, isList := v.([]any)
	switch t := v.(type) {
	case nil, []any:
	case string:
		if t != "" { // Python walks the characters, and none is an object
			return no(403, "tools[0]: only name, description, input_schema and cache_control")
		}
	case *object:
		if t.Len() > 0 {
			return no(403, "tools[0]: only name, description, input_schema and cache_control")
		}
	case bool:
		if t {
			return no(400, "tools must be a list")
		}
	case *big.Int:
		if t.Sign() != 0 {
			return no(400, "tools must be a list")
		}
	case float64:
		if t != 0 {
			return no(400, "tools must be a list")
		}
	}
	for i, e := range list {
		at := "tools[" + strconv.Itoa(i) + "]"
		tool, ok := e.(*object)
		if ok {
			_, ok = extra(tool, toolFields)
			ok = !ok
		}
		if !ok {
			return no(403, at+": only name, description, input_schema and cache_control")
		}
		if kind, has := tool.Get("type"); has && kind != "custom" {
			return no(403, at+": server-side tool "+repr(kind))
		}
		if _, ok := tool.Value("name").(string); !ok {
			return no(400, at+": name missing")
		}
	}
	if v != nil && !isList {
		return no(400, "tools must be a list")
	}
	return nil
}

// checkBody refuses every body but a plain messages request.
func checkBody(value any) *refused {
	body, ok := value.(*object)
	if !ok {
		return no(400, "body must be a JSON object")
	}
	if name, found := extra(body, topFields); found {
		return no(403, "top-level field "+pycompat.Repr(name)+" is not allowed")
	}
	if model, ok := body.Value("model").(string); !ok || !modelRE.MatchString(model) {
		return no(400, "model must name a Claude model")
	}
	if r := tools(body.Value("tools")); r != nil {
		return r
	}
	messages, ok := body.Value("messages").([]any)
	if !ok {
		return no(400, "messages must be a list")
	}
	for i, e := range messages {
		at := "messages[" + strconv.Itoa(i) + "]"
		m, ok := e.(*object)
		if ok {
			role, _ := m.Value("role").(string)
			_, more := extra(m, []string{"role", "content"})
			ok = !more && (role == "user" || role == "assistant")
		}
		if !ok {
			return no(400, at+": only role user or assistant, and content")
		}
		if r := blocks(m.Value("content"), at+".content"); r != nil {
			return r
		}
	}
	if system := body.Value("system"); system != nil {
		if r := blocks(system, "system"); r != nil {
			return r
		}
	}
	if meta := body.Value("metadata"); meta != nil {
		o, ok := meta.(*object)
		if ok {
			_, more := extra(o, []string{"user_id"})
			ok = !more
		}
		if !ok {
			return no(403, "metadata may hold user_id only")
		}
	}
	return nil
}

type handler struct {
	token, upstream string
	client          http.RoundTripper
	log             func(string)
}

// New is the handler of the proxy. log gets one line per request, and never a
// path, a header or the token.
func New(token, upstream string, log func(string)) http.Handler {
	// No proxy from the environment, no compression of its own, and no
	// redirect: the token goes to upstream only.
	return &handler{token, upstream, &http.Transport{Proxy: nil, DisableCompression: true,
		DisableKeepAlives: true, ResponseHeaderTimeout: timeout,
		DialContext: (&net.Dialer{Timeout: timeout}).DialContext, ForceAttemptHTTP2: false}, log}
}

func (h *handler) refuse(w http.ResponseWriter, r *refused) {
	detail := strictjson.NewObject()
	detail.Set("type", "proxy_refused")
	detail.Set("message", r.why)
	doc := strictjson.NewObject()
	doc.Set("type", "error")
	doc.Set("error", detail)
	data := []byte(strictjson.Dumps(doc, strictjson.Style{ASCII: true}))
	w.Header().Set("content-type", "application/json")
	w.Header().Set("content-length", strconv.Itoa(len(data)))
	w.WriteHeader(r.status)
	w.Write(data)
	h.log("refused " + strconv.Itoa(r.status) + ": " + r.why)
}

func (h *handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("server", "factory-proxy")
	if r.Method != http.MethodPost {
		h.refuse(w, no(405, "only POST /v1/messages"))
		return
	}
	if refusal := h.forward(w, r); refusal != nil {
		h.refuse(w, refusal)
	}
}

func (h *handler) forward(w http.ResponseWriter, r *http.Request) *refused {
	path, query, _ := strings.Cut(r.RequestURI, "?")
	if strings.HasPrefix(path, "//") { // http.server folds leading slashes
		path = "/" + strings.TrimLeft(path, "/")
	}
	if path != "/v1/messages" || (query != "" && query != "beta=true") {
		return no(403, "only POST /v1/messages")
	}
	if _, has := r.Header["Authorization"]; has || r.Header.Get("x-api-key") != Placeholder {
		return no(403, "only the placeholder credential is accepted")
	}
	length, err := strconv.Atoi(r.Header.Get("content-length"))
	if err != nil || length < 0 || length > maxBody || len(r.TransferEncoding) > 0 {
		return no(411, "missing, bad or oversized content-length")
	}
	raw, err := io.ReadAll(io.LimitReader(r.Body, int64(length)))
	if err != nil {
		return no(400, "body is not strict JSON: the body is cut off")
	}
	if !utf8.Valid(raw) {
		return no(400, "body is not strict JSON: not UTF-8")
	}
	body, err := strictjson.Parse(string(raw))
	if err != nil {
		return no(400, "body is not strict JSON: "+err.Error())
	}
	if refusal := checkBody(body); refusal != nil {
		return refusal
	}
	version := r.Header.Get("anthropic-version")
	if version == "" {
		version = "2023-06-01"
	}
	beta, hasBeta := r.Header["Anthropic-Beta"]
	if !versionRE.MatchString(version) || (hasBeta && !betaList(beta[0])) {
		return no(400, "bad anthropic-version or anthropic-beta header")
	}

	url := h.upstream + "/v1/messages"
	if query != "" {
		url += "?" + query
	}
	out, err := http.NewRequestWithContext(r.Context(), http.MethodPost, url,
		bytes.NewReader([]byte(strictjson.Dumps(body, strictjson.Style{ASCII: true}))))
	if err != nil {
		return no(502, "upstream unreachable: URLError")
	}
	out.Header.Set("content-type", "application/json")
	out.Header.Set("accept-encoding", "identity")
	out.Header.Set("anthropic-version", version)
	if hasBeta {
		out.Header.Set("anthropic-beta", beta[0])
	}
	out.Header.Set("x-api-key", h.token)
	resp, err := h.client.RoundTrip(out)
	if err != nil {
		return no(502, "upstream unreachable: URLError")
	}
	defer resp.Body.Close()
	kind := resp.Header.Get("content-type")
	if kind == "" {
		kind = "application/json"
	}
	w.Header().Set("content-type", kind)
	w.Header().Set("connection", "close")
	w.WriteHeader(resp.StatusCode)
	flusher, _ := w.(http.Flusher)
	buffer := make([]byte, 65536)
	for {
		n, err := resp.Body.Read(buffer)
		if n > 0 {
			if _, werr := w.Write(buffer[:n]); werr != nil {
				break
			}
			if flusher != nil {
				flusher.Flush()
			}
		}
		if err != nil {
			break
		}
	}
	h.log("forwarded: upstream " + strconv.Itoa(resp.StatusCode))
	return nil
}
