// Package envrules holds the config rules for environment variables
// (factory/envcheck.py). The job environment checks come with the jobs.
package envrules

import (
	"regexp"
	"slices"
	"strings"
)

var (
	envName    = regexp.MustCompile(`\A[A-Z][A-Z0-9_]{0,63}\z`)
	secretLike = regexp.MustCompile(`\A.*(TOKEN|SECRET|PASSWORD|PASSWD|CREDENTIAL|_KEY)(_[A-Z0-9]+)?\z`)

	frameworkPrefixes = map[string][]string{"openspec": {"OPENSPEC_"}, "speckit": {"SPECKIT_", "SPECIFY_"}, "bmad": {"BMAD_"}}
	genericEnv        = []string{"DO_NOT_TRACK"}
	harnessCore       = []string{"HOME", "ANTHROPIC_API_KEY", "ANTHROPIC_BASE_URL", "PATH",
		"CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC", "DISABLE_AUTOUPDATER", "DISABLE_TELEMETRY"}
)

// Framework says why the env block of a framework may not set name, or "".
func Framework(framework, name string) string {
	if !envName.MatchString(name) {
		return "must be an upper-case variable name"
	}
	if secretLike.MatchString(name) {
		return "looks like a secret; frameworks get no secrets"
	}
	prefixes := frameworkPrefixes[framework]
	if slices.Contains(genericEnv, name) {
		return ""
	}
	var allowed []string
	for _, p := range prefixes {
		if strings.HasPrefix(name, p) && len(name) > len(p) {
			return ""
		}
		allowed = append(allowed, p+"*")
	}
	allowed = append(allowed, genericEnv...)
	return "is not a " + framework + " variable (allowed: " + strings.Join(allowed, ", ") + ")"
}

// Forbidden checks one `forbidden_env` entry: "" unsets a name; a value may
// only go to a name that a framework accepts, never to a core name.
func Forbidden(name, value string, frameworks []string) string {
	if slices.Contains(harnessCore, name) {
		return "is set by the harness adapter"
	}
	if value != "" && !slices.ContainsFunc(frameworks, func(fw string) bool { return Framework(fw, name) == "" }) {
		return "may only be unset (\"\"): no framework allowlist accepts it"
	}
	return ""
}
