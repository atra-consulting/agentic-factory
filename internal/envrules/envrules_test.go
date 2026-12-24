package envrules

// The expected texts must match factory/envcheck.py word for word.

import (
	"strings"
	"testing"
)

const (
	badName = "must be an upper-case variable name"
	secret  = "looks like a secret; frameworks get no secrets"
	core    = "is set by the harness adapter"
	unset   = "may only be unset (\"\"): no framework allowlist accepts it"
)

func TestFrameworkAccepts(t *testing.T) {
	for _, c := range [][2]string{
		{"openspec", "OPENSPEC_X"}, {"openspec", "OPENSPEC_TELEMETRY"}, {"openspec", "DO_NOT_TRACK"},
		{"speckit", "SPECKIT_X"}, {"speckit", "SPECIFY_X"}, {"bmad", "BMAD_X"}, {"unknown", "DO_NOT_TRACK"},
		{"openspec", "OPENSPEC_" + strings.Repeat("A", 55)}, // 64 characters
		{"openspec", "OPENSPEC_TOKENIZER"},
		// As in SECRET_LIKE: only one segment may follow the secret word.
		{"openspec", "OPENSPEC_TOKEN_A_B"},
	} {
		if why := Framework(c[0], c[1]); why != "" {
			t.Errorf("Framework(%q, %q) = %q, want none", c[0], c[1], why)
		}
	}
}

func TestFrameworkRefuses(t *testing.T) {
	const openspec = "is not a openspec variable (allowed: OPENSPEC_*, DO_NOT_TRACK)"
	for _, c := range []struct{ framework, name, why string }{
		{"openspec", "", badName},
		{"openspec", "openspec_x", badName},
		{"openspec", "OPENSPEC_x", badName},
		{"openspec", "_OPENSPEC", badName},
		{"openspec", "1OPENSPEC", badName},
		{"openspec", "OPENSPEC-X", badName},
		{"openspec", "OPENSPEC_X ", badName},
		{"openspec", "OPENSPEC_X\n", badName},
		{"openspec", "OPENSPEC_X=1", badName},
		{"openspec", "OPENSPEC_\nOPENSPEC_X", badName},
		{"openspec", "OPENSPEC_\u00c9", badName},
		{"openspec", "OPENSPEC_" + strings.Repeat("A", 56), badName}, // 65 characters
		{"openspec", "OPENSPEC_TOKEN", secret},
		{"openspec", "OPENSPEC_TOKEN_2", secret},
		{"openspec", "OPENSPEC_SECRET", secret},
		{"openspec", "OPENSPEC_PASSWORD", secret},
		{"openspec", "OPENSPEC_PASSWD", secret},
		{"openspec", "OPENSPEC_CREDENTIAL_FILE", secret},
		{"openspec", "OPENSPEC_API_KEY", secret},
		{"openspec", "GITHUB_TOKEN", secret},
		{"openspec", "OPENSPEC_", openspec},
		{"openspec", "OPENSPEC", openspec},
		{"openspec", "PATH", openspec},
		// The prefix counts only at the start.
		{"openspec", "LD_OPENSPEC_X", openspec},
		{"openspec", "NODE_OPTIONS", openspec},
		{"openspec", "LD_PRELOAD", openspec},
		{"openspec", "SPECKIT_X", openspec},
		{"openspec", "DO_NOT_TRACK_X", openspec},
		{"speckit", "OPENSPEC_X", "is not a speckit variable (allowed: SPECKIT_*, SPECIFY_*, DO_NOT_TRACK)"},
		{"bmad", "BMAD_", "is not a bmad variable (allowed: BMAD_*, DO_NOT_TRACK)"},
		{"unknown", "OPENSPEC_X", "is not a unknown variable (allowed: DO_NOT_TRACK)"},
		{"Openspec", "OPENSPEC_X", "is not a Openspec variable (allowed: DO_NOT_TRACK)"},
		{"", "OPENSPEC_X", "is not a  variable (allowed: DO_NOT_TRACK)"},
	} {
		if why := Framework(c.framework, c.name); why != c.why {
			t.Errorf("Framework(%q, %q) = %q, want %q", c.framework, c.name, why, c.why)
		}
	}
}

func TestForbidden(t *testing.T) {
	both := []string{"openspec", "speckit"}
	for _, c := range []struct {
		name, value string
		frameworks  []string
		why         string
	}{
		{"MY_TOOL_YOLO", "", nil, ""},
		{"LD_PRELOAD", "", both, ""},
		{"OPENSPEC_X", "1", both, ""},
		{"SPECKIT_X", "1", both, ""}, // one accepting framework is enough
		{"DO_NOT_TRACK", "1", both, ""},
		{"SPECKIT_X", "1", []string{"openspec"}, unset},
		{"SPECKIT_COPILOT_ALLOW_ALL_TOOLS", "1", []string{"openspec"}, unset},
		{"OPENSPEC_X", "1", nil, unset},
		{"DO_NOT_TRACK", "1", nil, unset},
		{"MY_VAR", "1", both, unset},
		{"MY_VAR", " ", both, unset},
		{"MY_VAR", "\n", both, unset},
		{"NODE_OPTIONS", "--require x", both, unset},
		{"HTTPS_PROXY", "http://x", both, unset},
		{"GIT_CONFIG_COUNT", "1", both, unset},
		{"OPENSPEC_TOKEN", "1", both, unset},
		{"openspec_x", "1", both, unset},
		// Unsetting is allowed for any other name, even a malformed one.
		{"", "", nil, ""},
		{"a=b", "", nil, ""},
	} {
		if why := Forbidden(c.name, c.value, c.frameworks); why != c.why {
			t.Errorf("Forbidden(%q, %q, %v) = %q, want %q", c.name, c.value, c.frameworks, why, c.why)
		}
	}
}

// Config may neither set nor unset the harness's own names.
func TestForbiddenCoreNames(t *testing.T) {
	for _, name := range []string{"HOME", "PATH", "ANTHROPIC_API_KEY", "ANTHROPIC_BASE_URL",
		"CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC", "DISABLE_AUTOUPDATER", "DISABLE_TELEMETRY"} {
		for _, value := range []string{"", "1"} {
			if why := Forbidden(name, value, []string{"openspec"}); why != core {
				t.Errorf("Forbidden(%q, %q) = %q, want %q", name, value, why, core)
			}
		}
	}
}
