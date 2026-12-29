package proxy

// Carried over from tests/test_proxy.py. The request cases run outside-in in
// tests/blackbox/test_proxy.py.

import (
	"net/http"
	"strings"
	"testing"

	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/strictjson"
)

func check(t *testing.T, text string) *refused {
	t.Helper()
	body, err := strictjson.Parse(text)
	if err != nil {
		t.Fatal(err)
	}
	return checkBody(body)
}

func TestCheckBody(t *testing.T) {
	ok := `{"model": "claude-x", "messages": [], "thinking": {"type": "enabled", "budget_tokens": 1000},
		"context_management": {"edits": []}, "output_config": {"effort": "high"}, "tool_choice": {"type": "auto"},
		"tools": null, "system": "s", "metadata": null}`
	if r := check(t, ok); r != nil {
		t.Errorf("%d %s", r.status, r.why)
	}
	for _, more := range []string{`"mcp_servers": []`, `"container": "c"`, `"tools": [{"type": "bash_20250124", "name": "bash"}]`,
		`"tools": 1`, `"tools": true`, `"system": [{"type": "mcp_tool_use"}]`, `"metadata": "x"`} {
		if check(t, `{"model": "claude-x", "messages": [], `+more+`}`) == nil {
			t.Errorf("%s passed", more)
		}
	}
}

func TestBetaList(t *testing.T) {
	many := strings.Repeat("a,", 31) + "a"
	for value, want := range map[string]bool{"a": true, "a-1,b": true, many: true, many + ",a": false, "": false,
		"a,": false, "a b": false, "a\n": false, strings.Repeat("a", 65): false} {
		if betaList(value) != want {
			t.Errorf("betaList(%q) != %v", value, want)
		}
	}
}

// The calls carry the real model token: no proxy from the environment.
func TestTheUpstreamCallUsesNoProxy(t *testing.T) {
	transport, ok := New("t", "https://api.anthropic.com", nil).(*handler).client.(*http.Transport)
	if !ok || transport.Proxy != nil {
		t.Errorf("%#v", transport)
	}
}
