package workflow

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// stepsOf gives the steps of a job, each as its lines.
func stepsOf(body string) (steps [][]string) {
	for _, line := range strings.Split(body, "\n") {
		if strings.HasPrefix(line, "      - ") {
			steps = append(steps, nil)
		}
		if len(steps) > 0 {
			steps[len(steps)-1] = append(steps[len(steps)-1], line)
		}
	}
	return steps
}

// holds tells whether a step holds this line, as its first key or a later one.
func holds(step []string, line string) bool {
	return slices.Contains(step, "      - "+line) || slices.Contains(step, "        "+line)
}

// runBlock is the `run: |` block of a step.
func runBlock(step []string) string {
	start := slices.Index(step, "        run: |")
	if start < 0 {
		return ""
	}
	var out []string
	for _, line := range step[start+1:] {
		if !strings.HasPrefix(line, "          ") {
			break
		}
		out = append(out, strings.TrimPrefix(line, "          "))
	}
	return strings.Join(out, "\n")
}

// outChecks gives the script that checks out/ in each job that runs a container
// and uploads, and holds each such job to the order of ADR-0061.
func outChecks(t *testing.T) map[string]string {
	t.Helper()
	names, bodies := bodiesOf(t, "factory.yml")
	checks := map[string]string{}
	for _, name := range names {
		if len(dockerRuns(bodies[name])) == 0 || !strings.Contains(bodies[name], "uses: actions/upload-artifact@") {
			continue
		}
		steps := stepsOf(bodies[name])
		container := slices.IndexFunc(steps, func(s []string) bool { return holds(s, "id: run") })
		check := slices.IndexFunc(steps, func(s []string) bool { return holds(s, "id: out") })
		if container < 0 || check <= container {
			t.Errorf("%s has no check of out/ after its container", name)
			continue
		}
		checks[name] = runBlock(steps[check])
		for i, step := range steps {
			if !strings.Contains(strings.Join(step, "\n"), "uses: actions/upload-artifact@") {
				continue
			}
			if i < check {
				t.Error(name, "uploads before it checks out/")
			}
			// A step without a condition runs only when all earlier ones passed.
			// One with `always()` must name the check.
			conditions := slices.DeleteFunc(slices.Clone(step), func(l string) bool {
				return !strings.HasPrefix(l, "      - if:") && !strings.HasPrefix(l, "        if:")
			})
			if len(conditions) > 0 && !holds(step, "if: always() && steps.out.outcome == 'success'") {
				t.Error(name, "uploads without a passed check:", conditions)
			}
		}
	}
	return checks
}

// The whole step: one more key, such as `if: false`, `continue-on-error` or
// `shell`, could switch it off.
const agentOutCheck = `      - id: out
        name: Check out/ before the upload
        run: |
          set -euo pipefail
          docker rm -f factory-work > /dev/null 2>&1 || true
          left=$(docker ps -aq --filter 'name=^factory-work$')
          test -z "$left"
          out="$RUNNER_TEMP/factory/out"
          test -d "$out"
          test ! -L "$out"
          odd=$(find "$out" ! -type f ! -type d -print -quit)
          test -z "$odd"`

// ADR-0061: a job that ran a container uploads only after out/ passed.
func TestAJobThatRanAContainerChecksOutBeforeItUploads(t *testing.T) {
	checks := outChecks(t)
	if len(checks) != 2 || checks["agent"] == "" || checks["agent"] != checks["test"] {
		t.Fatalf("want the same check in agent and test, got %q", checks)
	}
	_, bodies := bodiesOf(t, "factory.yml")
	// A failed test run still uploads test.log, so its check must run then.
	for name, want := range map[string]string{
		"agent": agentOutCheck,
		"test":  strings.Replace(agentOutCheck, "id: out\n", "id: out\n        if: always()\n", 1),
	} {
		steps := stepsOf(bodies[name])
		check := slices.IndexFunc(steps, func(s []string) bool { return holds(s, "id: out") })
		if got := strings.TrimRight(strings.Join(steps[check], "\n"), "\n"); got != want {
			t.Errorf("%s checks out/ another way:\n%s", name, got)
		}
		// The check removes the container by this name.
		for _, run := range dockerRuns(bodies[name]) {
			if strings.Contains(run, `:/work"`) && !strings.Contains(run, " --name factory-work ") {
				t.Errorf("%s: the check cannot remove %s", name, run)
			}
		}
	}
	if !strings.Contains(bodies["test"], "      - if: always() && steps.out.outcome == 'success'\n") {
		t.Error("test does not upload test.log when its tests fail")
	}
}

// runCheck runs the check as GitHub does a `run` step on Linux, with a stand-in
// for docker that runs `rm` and `ps` as given. It gives docker's arguments.
func runCheck(t *testing.T, check, temp, rm, ps string) (called string, said []byte, err error) {
	t.Helper()
	bin := t.TempDir()
	calls := filepath.Join(bin, "calls")
	stub := "#!/bin/sh\necho \"$*\" >> \"$STUB_CALLS\"\n" +
		"case $1 in\nrm) eval \"$STUB_RM\" ;;\nps) eval \"$STUB_PS\" ;;\n*) exit 9 ;;\nesac\n"
	if err := os.WriteFile(filepath.Join(bin, "docker"), []byte(stub), 0o700); err != nil {
		t.Fatal(err)
	}
	command := exec.Command("bash", "-e", "-c", check)
	command.Env = append(os.Environ(), "PATH="+bin+string(os.PathListSeparator)+os.Getenv("PATH"),
		"RUNNER_TEMP="+temp, "STUB_CALLS="+calls, "STUB_RM="+rm, "STUB_PS="+ps)
	said, err = command.CombinedOutput()
	seen, _ := os.ReadFile(calls)
	return string(seen), said, err
}

// A cancelled or timed-out step can leave its container running, and a running
// container can change out/ after the check.
func TestTheOutCheckEndsTheContainerFirst(t *testing.T) {
	check := outChecks(t)["test"]
	for _, c := range []struct {
		name   string
		passes bool
		rm, ps string
	}{
		{"the container is gone", true, "exit 1", "true"},
		{"its last write is a link", false, `ln -s /etc/hosts "$RUNNER_TEMP/factory/out/test.log"`, "true"},
		{"it stays", false, "exit 1", "echo 0123456789ab"},
		{"docker does not answer", false, "exit 1", "exit 1"},
	} {
		t.Run(c.name, func(t *testing.T) {
			temp := t.TempDir()
			if err := os.MkdirAll(filepath.Join(temp, "factory", "out"), 0o700); err != nil {
				t.Fatal(err)
			}
			called, said, err := runCheck(t, check, temp, c.rm, c.ps)
			if passed := err == nil; passed != c.passes {
				t.Errorf("passed = %v: %v: %s", passed, err, said)
			}
			if want := "rm -f factory-work\nps -aq --filter name=^factory-work$\n"; called != want {
				t.Errorf("docker got %q", called)
			}
		})
	}
}

func TestTheOutCheckPassesOnlyFilesAndFolders(t *testing.T) {
	check := outChecks(t)["agent"]
	if check == "" {
		t.Fatal("no check to run")
	}
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	write := func(path string) {
		t.Helper()
		must(os.WriteFile(path, []byte("x"), 0o600))
	}
	for _, c := range []struct {
		name   string
		passes bool
		make   func(out, outside string)
	}{
		{"no entry", true, func(out, _ string) { must(os.Mkdir(out, 0o700)) }},
		{"files and folders", true, func(out, _ string) {
			must(os.MkdirAll(filepath.Join(out, "a", ".b"), 0o700))
			write(filepath.Join(out, "result.json"))
			write(filepath.Join(out, "a", ".b", "file with\nnewline"))
		}},
		{"no out", false, func(_, _ string) {}},
		{"out is a file", false, func(out, _ string) { write(out) }},
		{"out is a link to a folder", false, func(out, outside string) { must(os.Symlink(outside, out)) }},
		{"a link to a file", false, func(out, outside string) {
			must(os.Mkdir(out, 0o700))
			must(os.Symlink(filepath.Join(outside, "secret"), filepath.Join(out, "test.log")))
		}},
		{"a link deeper down", false, func(out, outside string) {
			must(os.MkdirAll(filepath.Join(out, "a", "b"), 0o700))
			must(os.Symlink(outside, filepath.Join(out, "a", "b", "c")))
		}},
		{"a link to nothing", false, func(out, _ string) {
			must(os.Mkdir(out, 0o700))
			must(os.Symlink("nothing", filepath.Join(out, "patch")))
		}},
		{"a pipe", false, func(out, _ string) {
			must(os.Mkdir(out, 0o700))
			must(exec.Command("mkfifo", filepath.Join(out, "patch")).Run())
		}},
		{"a folder that it cannot read", false, func(out, outside string) {
			must(os.MkdirAll(filepath.Join(out, "a"), 0o700))
			must(os.Symlink(outside, filepath.Join(out, "a", "c")))
			must(os.Chmod(filepath.Join(out, "a"), 0))
		}},
		{"out that it cannot read", false, func(out, _ string) {
			must(os.Mkdir(out, 0o700))
			must(os.Chmod(out, 0))
		}},
	} {
		t.Run(c.name, func(t *testing.T) {
			if strings.Contains(c.name, "cannot read") && os.Geteuid() == 0 {
				t.Skip("root reads each folder")
			}
			temp, outside := t.TempDir(), t.TempDir()
			write(filepath.Join(outside, "secret"))
			must(os.Mkdir(filepath.Join(temp, "factory"), 0o700))
			out := filepath.Join(temp, "factory", "out")
			c.make(out, outside)
			// Lets the test folder be removed again.
			t.Cleanup(func() {
				for _, path := range []string{out, filepath.Join(out, "a")} {
					if info, err := os.Lstat(path); err == nil && info.IsDir() {
						_ = os.Chmod(path, 0o700)
					}
				}
			})
			_, said, err := runCheck(t, check, temp, "true", "true")
			if passed := err == nil; passed != c.passes {
				t.Errorf("passed = %v: %v: %s", passed, err, said)
			}
		})
	}
}
