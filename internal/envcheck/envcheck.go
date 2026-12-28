// Package envcheck is the environment allowlist of the cloud jobs, as
// factory/envcheck.py. Design 11.4.
//
// Each job aborts on any variable that is neither the runner's own nor on the
// factory allowlist. It also aborts on secrets the job should not hold.
package envcheck

import (
	"regexp"
	"slices"
	"strings"

	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/shipped"
)

var (
	factorySecrets = []string{"FACTORY_TRACKER_TOKEN", "FACTORY_GIT_TOKEN", "FACTORY_MODEL_TOKEN"}
	failureInputs  = []string{"FACTORY_EXITS", "FACTORY_RUNKEY", "FACTORY_PHASE", "FACTORY_RUN"}
	factoryAllowed = slices.Concat(factorySecrets, []string{"FACTORY_CONFIG", "FACTORY_WORKDIR", "FACTORY_MODEL_URL",
		"FACTORY_KEY", "FACTORY_PHASE_HINT", "FACTORY_FRAMEWORK"}, failureInputs)

	// Which secrets each job may hold (11.4).
	jobSecrets = map[string][]string{
		"guard":   {"FACTORY_TRACKER_TOKEN", "FACTORY_GIT_TOKEN"},
		"fetch":   {"FACTORY_TRACKER_TOKEN"},
		"agent":   {"FACTORY_MODEL_TOKEN"},
		"check":   {},
		"test":    {},
		"publish": {"FACTORY_TRACKER_TOKEN", "FACTORY_GIT_TOKEN"},
		"failure": {"FACTORY_TRACKER_TOKEN"},
	}

	// Versioned tool paths on the hosted image. Narrow on purpose: digits only.
	runnerVersioned = regexp.MustCompile(`\A(?:JAVA_HOME_[0-9]{1,3}_(X64|ARM64)|GOROOT_[0-9]{1,2}_[0-9]{1,3}_(X64|ARM64))\z`)
	secretLike      = regexp.MustCompile(`\A[^\n]*(TOKEN|SECRET|PASSWORD|PASSWD|CREDENTIAL|_KEY)(_[A-Z0-9]+)?\z`)
)

// Map reads `NAME=value` lines. The first of two equal names counts.
func Map(environ []string) map[string]string {
	out := map[string]string{}
	for _, line := range environ {
		name, value, found := strings.Cut(line, "=")
		if _, seen := out[name]; found && !seen {
			out[name] = value
		}
	}
	return out
}

// Check returns the problems of a job's environment. None means the job may run.
func Check(job string, environ map[string]string) []string {
	allowed, known := jobSecrets[job]
	if !known {
		return []string{"unknown job '" + job + "'"}
	}
	names := make([]string, 0, len(environ))
	for name := range environ {
		names = append(names, name)
	}
	slices.Sort(names)
	var problems []string
	for _, name := range names {
		switch {
		case slices.Contains(factoryAllowed, name):
			if slices.Contains(factorySecrets, name) && !slices.Contains(allowed, name) {
				problems = append(problems, name+" must not be present in the "+job+" job")
			} else if slices.Contains(failureInputs, name) && job != "failure" {
				problems = append(problems, name+" belongs to the failure job only")
			}
		case secretLike.MatchString(name):
			problems = append(problems, name+" looks like a secret and is not on the factory allowlist")
		case slices.Contains(shipped.RunnerVars, name) || runnerVersioned.MatchString(name):
		default:
			problems = append(problems, name+" is neither a runner variable nor on the factory allowlist")
		}
	}
	return problems
}

var (
	childKeep = []string{"PATH", "LANG", "LC_ALL", "TZ", "TMPDIR"}
)

// ChildEnv is the environment for a child process: a few safe variables only.
func ChildEnv(environ map[string]string) map[string]string {
	out := map[string]string{}
	for _, name := range childKeep {
		if v, ok := environ[name]; ok {
			out[name] = v
		}
	}
	return out
}

// JobSecrets are the secrets a job may hold, none for an unknown job.
func JobSecrets(job string) []string { return slices.Clone(jobSecrets[job]) }
