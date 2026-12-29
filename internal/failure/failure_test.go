package failure

import (
	"testing"

	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/exits"
)

// Carried over from tests/test_failure.py.
func TestFirstFailureInJobOrder(t *testing.T) {
	codes := func(text string) map[string]int {
		out, err := parseExits(text)
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	for text, want := range map[string]int{"guard=0,fetch=5,agent=3": 5, "guard=0,fetch=0": none,
		"guard=0,test=-,publish=": exits.Crash} {
		if got := firstFailure(codes(text)); got != want {
			t.Errorf("%q: %d, want %d", text, got, want)
		}
	}
}
