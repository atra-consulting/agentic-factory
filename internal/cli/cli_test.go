package cli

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
		{[]string{"proxy", "--listen", "h:1"}, 1, "", "factory proxy: not built yet in Go\n"},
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
