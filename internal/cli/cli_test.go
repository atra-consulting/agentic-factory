package cli

import (
	"bytes"
	"strings"
	"testing"
)

func TestRun(t *testing.T) {
	for _, tc := range []struct {
		args        []string
		code        int
		out, errOut string
	}{
		{[]string{"--version"}, 0, "factory 0.1.0.dev0\n", ""},
		{[]string{"build"}, 7, "", "factory: init is not complete; run `factory init`: .factory/config.json is missing\n"},
		{nil, 1, "", "usage: factory [-h] [--version] [--repo] {guard,fetch,agent,check,proxy,run-tests,publish,refine,intent," +
			"spec,plan,build,test,answer,assess,init,doctor,config} ...\nfactory: error: the following arguments are required: <command>\n"},
	} {
		var out, errOut bytes.Buffer
		code := Run(tc.args, nil, &out, &errOut, Options{})
		if code != tc.code || out.String() != tc.out || errOut.String() != tc.errOut {
			t.Errorf("Run(%q) = %d, %q, %q", tc.args, code, out.String(), errOut.String())
		}
	}
}

// A built command has no entry; a command that is not built has one.
func TestNotBuilt(t *testing.T) {
	for _, name := range []string{"guard", "fetch", "agent", "check", "run-tests", "init", "doctor"} {
		if _, ok := notBuilt[name]; ok {
			t.Errorf("%s is built", name)
		}
	}
	for _, name := range []string{"publish --local", "answer", "assess", "refine", "intent", "spec", "plan", "build",
		"test"} {
		if !notBuilt[name] {
			t.Errorf("%s needs a completed init", name)
		}
	}
}

type panics struct{}

func (panics) Write([]byte) (int, error) { panic("boom\x1b[2J") }

// Go ends a panic with exit 2, which here means "refused": the failure job
// would post nothing. A crash is exit 1.
func TestAPanicIsACrashNotARefusal(t *testing.T) {
	var errOut bytes.Buffer
	if code := Run([]string{"--version"}, nil, panics{}, &errOut, Options{}); code != 1 {
		t.Error("exit", code)
	}
	text := errOut.String()
	if !strings.HasPrefix(text, "factory: crash: boom\\u001b[2J\n") || !strings.Contains(text, "goroutine ") {
		t.Error(text)
	}
}
