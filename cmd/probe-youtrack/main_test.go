package main

import (
	"bytes"
	"io"
	"strings"
	"testing"

	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/httpclient"
)

// site answers by path and records each request.
type site struct{ sent []string }

func (s *site) Send(r *httpclient.Request) (*httpclient.Response, error) {
	url, _, _ := strings.Cut(r.URL, "?")
	s.sent = append(s.sent, r.Method+" "+strings.TrimPrefix(url, "https://yt.example.test"))
	body := "[]"
	switch {
	case strings.HasSuffix(url, "/api/users/me"):
		body = `{"id": "1-2", "login": "probe"}`
	case strings.HasSuffix(url, "/api/issues/AH-1"):
		body = `{"id": "2-7", "idReadable": "AH-1", "summary": "SECRET title", "description": "SECRET body",
			"created": 1780000000000, "updated": 1780000000000, "resolved": null,
			"reporter": {"id": "1-3", "login": "ann", "$type": "User"}, "customFields": [{"name": "State", "$type": "StateIssueCustomField",
				"value": {"name": "In Progress", "$type": "StateBundleElement"}}]}`
	case strings.HasSuffix(url, "/comments"):
		body = `[{"id": "4-1", "text": "SECRET comment", "created": 1780000000000, "updated": null, "deleted": false,
			"author": {"id": "1-3", "login": "ann", "$type": "User"}}]`
	}
	return &httpclient.Response{Status: 200, Header: map[string]string{}, Body: io.NopCloser(strings.NewReader(body))}, nil
}

func TestProbeReadsAndPrintsNoTextAndNoToken(t *testing.T) {
	var out, errOut bytes.Buffer
	s := &site{}
	code := run([]string{"https://yt.example.test", "AH-1", "--field", "State"}, "perm:SECRET", s, &out, &errOut)
	if code != 0 {
		t.Fatal(code, errOut.String())
	}
	for _, want := range []string{`token user: id="1-2"`, `issue AH-1: State=["In Progress"] state=open reporter=1-3`, "0 State events:",
		`1 comments; edited: 0; authors: ["1-3"]`} {
		if !strings.Contains(out.String(), want) {
			t.Error("missing:", want, out.String())
		}
	}
	if strings.Contains(out.String()+errOut.String(), "SECRET") {
		t.Error(out.String())
	}
	for _, request := range s.sent {
		if !strings.HasPrefix(request, "GET /api/") {
			t.Error("not a read:", request)
		}
	}
}

func TestProbeArguments(t *testing.T) {
	for _, c := range []struct {
		args  []string
		token string
		code  int
	}{
		{nil, "t", 1}, {[]string{"https://yt.example.test"}, "t", 1},
		{[]string{"https://yt.example.test", "AH-1", "--fields", "State"}, "t", 1},
		{[]string{"https://yt.example.test", "AH-1", "--field"}, "t", 1},
		{[]string{"https://yt.example.test", "AH-1"}, "", 2},
		{[]string{"http://yt.example.test", "AH-1"}, "t", 1},
		{[]string{"https://yt.example.test", "nope"}, "t", 1},
	} {
		var out, errOut bytes.Buffer
		if code := run(c.args, c.token, &site{}, &out, &errOut); code != c.code {
			t.Error(c.args, code, errOut.String())
		}
	}
}
