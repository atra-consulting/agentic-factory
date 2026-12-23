package main

import (
	"bytes"
	"testing"
)

func TestRun(t *testing.T) {
	for _, tc := range []struct {
		args        []string
		code        int
		out, errOut string
	}{
		{[]string{"--version"}, 0, "factory 0.1.0.dev0\n", ""},
		{[]string{"guard"}, 1, "", "factory: not built yet in Go\n"},
		{nil, 1, "", "factory: not built yet in Go\n"},
	} {
		var out, errOut bytes.Buffer
		code := run(tc.args, &out, &errOut)
		if code != tc.code || out.String() != tc.out || errOut.String() != tc.errOut {
			t.Errorf("run(%q) = %d, %q, %q", tc.args, code, out.String(), errOut.String())
		}
	}
}
