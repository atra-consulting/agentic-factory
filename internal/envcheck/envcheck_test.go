package envcheck

// Carried over from tests/test_runfiles_env_dod.py.

import (
	"maps"
	"os"
	"strings"
	"testing"
)

func TestCheck(t *testing.T) {
	agent := map[string]string{"PATH": "/usr/bin", "HOME": "/home/runner", "GITHUB_SHA": "x",
		"FACTORY_MODEL_TOKEN": "t", "FACTORY_KEY": "1"}
	if problems := Check("agent", agent); len(problems) != 0 {
		t.Error(problems)
	}
	refused := [][2]string{
		// A secret of another job.
		{"agent", "FACTORY_GIT_TOKEN"}, {"check", "FACTORY_MODEL_TOKEN"},
		// Another pipeline variable.
		{"guard", "FACTORY_EXTRA"}, {"guard", "MY_VAR"},
		// A runner variable that looks like a secret.
		{"check", "GITHUB_TOKEN"}, {"check", "ACTIONS_RUNTIME_TOKEN"}, {"check", "ACTIONS_ID_TOKEN_REQUEST_TOKEN"},
		{"check", "NPM_TOKEN"},
		// No wildcard passes a runner variable.
		{"agent", "DOTNET_STARTUP_HOOKS"}, {"agent", "ACTIONS_STEP_DEBUG"}, {"agent", "GITHUB_EVIL"},
		{"agent", "LD_PRELOAD"},
		// The pattern for versioned names is narrow.
		{"check", "JAVA_HOME_21_X64_TOKEN"}, {"check", "GOROOT_EVIL"},
	}
	for _, c := range refused {
		if len(Check(c[0], map[string]string{c[1]: "x"})) == 0 {
			t.Errorf("job %s accepts %s", c[0], c[1])
		}
	}
}

// Names captured from an ubuntu-24.04 hosted runner in spike S4.
func TestCheckARealHostedRunnerEnvironmentPasses(t *testing.T) {
	raw, err := os.ReadFile("../../tests/fixtures/hosted-runner-env-names.txt")
	if err != nil {
		t.Fatal(err)
	}
	env := map[string]string{}
	for name := range strings.FieldsSeq(string(raw)) {
		env[name] = "x"
	}
	if len(env) <= 100 {
		t.Fatalf("only %d names", len(env))
	}
	if problems := Check("check", env); len(problems) != 0 {
		t.Error(problems)
	}
}

func TestChildEnv(t *testing.T) {
	got := ChildEnv(map[string]string{"PATH": "/bin", "HTTPS_PROXY": "x", "GIT_CONFIG_GLOBAL": "y",
		"SSL_CERT_FILE": "z", "FACTORY_MODEL_TOKEN": "t", "HOME": "/root"})
	if want := map[string]string{"PATH": "/bin"}; !maps.Equal(got, want) {
		t.Error(got)
	}
}

// The inputs of the failure job belong to it alone.
func TestCheckFailureInputsOnlyInTheFailureJob(t *testing.T) {
	for name, value := range map[string]string{"FACTORY_EXITS": "guard=0", "FACTORY_RUN": "9-1"} {
		env := map[string]string{name: value}
		if len(Check("publish", env)) == 0 {
			t.Errorf("publish accepts %s", name)
		}
		if problems := Check("failure", env); len(problems) != 0 {
			t.Error(problems)
		}
	}
}
