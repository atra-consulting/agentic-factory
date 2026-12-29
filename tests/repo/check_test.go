package repo

// scripts/check.sh: every step runs, and any failing step fails the script.
// Stub `go` and `gofmt` log their calls. No real check runs here.

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

const stub = `#!/bin/sh
tool=${0##*/}
call="$tool $*"
case "$call" in
  "go test"*) call="$call under=${FACTORY_UNDER_TEST##*/} probe=${FACTORY_PROBE##*/}" ;;
esac
echo "$call" >> "$STUB_LOG"
if [ "$tool" = gofmt ] && [ -n "$STUB_UNFORMATTED" ]; then echo "$STUB_UNFORMATTED"; fi
if [ -n "$STUB_FAIL" ]; then
  case "$call" in *"$STUB_FAIL"*) exit 1 ;; esac
fi
exit 0
`

func runScript(t *testing.T, fail, unformatted string, args ...string) (int, []string) {
	t.Helper()
	tmp := t.TempDir()
	for _, name := range []string{"go", "gofmt"} {
		if err := os.WriteFile(filepath.Join(tmp, name), []byte(stub), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	log := filepath.Join(tmp, "calls")
	if err := os.WriteFile(log, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	script, err := filepath.Abs("../../scripts/check.sh")
	if err != nil {
		t.Fatal(err)
	}
	command := exec.Command(script, args...)
	command.Dir = tmp
	command.Env = []string{"PATH=" + tmp + ":/usr/bin:/bin", "TMPDIR=" + tmp, "STUB_LOG=" + log, "STUB_FAIL=" + fail,
		"STUB_UNFORMATTED=" + unformatted, "FACTORY_UNDER_TEST=leftover", "FACTORY_PROBE=leftover"}
	code := 0
	if err := command.Run(); err != nil {
		var exit *exec.ExitError
		if !errors.As(err, &exit) {
			t.Fatal(err)
		}
		code = exit.ExitCode()
	}
	raw, err := os.ReadFile(log)
	if err != nil {
		t.Fatal(err)
	}
	return code, strings.Split(strings.TrimSuffix(string(raw), "\n"), "\n")
}

func TestCheckRunsEveryStep(t *testing.T) {
	code, calls := runScript(t, "", "")
	// The tests run against the program the script built, not a leftover one.
	want := []string{"gofmt -l .", "go vet ./...", "/factory ./cmd/factory", "./cmd/factory-probe",
		"go test -count=1 ./... under=factory probe=factory-probe"}
	if code != 0 || len(calls) != len(want) {
		t.Fatal(code, calls)
	}
	for i, step := range want {
		if !strings.HasSuffix(calls[i], step) {
			t.Error(i, calls[i])
		}
	}
	// The release flags.
	if !strings.HasPrefix(calls[2], "go build -trimpath -o ") {
		t.Error(calls[2])
	}
}

func TestCheckFailsWithEachFailingStep(t *testing.T) {
	for _, step := range []string{"gofmt -l", "go vet", "/factory ./cmd/factory", "./cmd/factory-probe", "go test"} {
		code, calls := runScript(t, step, "")
		// Nothing runs after the failure.
		if last := calls[len(calls)-1] + "\n"; code == 0 || !strings.Contains(last, step) {
			t.Error(step, code, calls)
		}
	}
}

func TestCheckAnUnformattedFileFails(t *testing.T) {
	code, calls := runScript(t, "", "internal/x.go")
	if code != 1 || len(calls) != 1 || calls[0] != "gofmt -l ." {
		t.Error(code, calls)
	}
}

func TestCheckAnArgumentRunsNothing(t *testing.T) {
	for _, args := range [][]string{{"go"}, {"python"}, {""}, {"a", "b"}} {
		code, calls := runScript(t, "", "", args...)
		if code != 1 || len(calls) != 1 || calls[0] != "" {
			t.Error(args, code, calls)
		}
	}
}

func TestCIUsesTheCheckScript(t *testing.T) {
	workflow := read(t, ".github/workflows/test.yml")
	if !strings.Contains(workflow, "run: scripts/check.sh\n") || strings.Contains(workflow, "FACTORY_UNDER_TEST") {
		t.Error(workflow)
	}
}
