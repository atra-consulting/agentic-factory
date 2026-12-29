package blackbox

// Markers (8.8), run files (8.9) and path rules (8.6). The cases in `cases/`
// hold literal expected answers. They run through the test-only probe.

import (
	"path/filepath"
	"testing"

	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/strictjson"
)

func TestFormats(t *testing.T) {
	for _, name := range []string{"markers", "runfiles", "paths"} {
		t.Run(name, func(t *testing.T) {
			cases := parseJSON(t, readFile(t, filepath.Join("cases", name+".json"))).([]any)
			var requests []any
			for _, c := range cases {
				requests = append(requests, c.(*strictjson.Object).Value("request"))
			}
			answers := probe(t, requests)
			same(t, len(answers), len(cases))
			for i, c := range cases {
				t.Run(c.(*strictjson.Object).Value("name").(string), func(t *testing.T) {
					equal(t, answers[i], c.(*strictjson.Object).Value("expect"))
				})
			}
		})
	}
}
