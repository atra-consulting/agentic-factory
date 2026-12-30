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

// ADR-0061: a job that ran a container uploads only after out/ passed.
func TestAJobThatRanAContainerChecksOutBeforeItUploads(t *testing.T) {
	checks := outChecks(t)
	if len(checks) != 2 || checks["agent"] == "" || checks["agent"] != checks["test"] {
		t.Fatalf("want the same check in agent and test, got %q", checks)
	}
	_, bodies := bodiesOf(t, "factory.yml")
	// A failed test run still uploads test.log, so the check must run then.
	steps := stepsOf(bodies["test"])
	check := slices.IndexFunc(steps, func(s []string) bool { return holds(s, "id: out") })
	if !holds(steps[check], "if: always()") {
		t.Error("test skips the check when its tests fail")
	}
	if !strings.Contains(bodies["test"], "      - if: always() && steps.out.outcome == 'success'\n") {
		t.Error("test does not upload test.log when its tests fail")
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
			// `bash -e` is what GitHub uses for a `run` step on Linux.
			command := exec.Command("bash", "-e", "-c", check)
			command.Env = append(os.Environ(), "RUNNER_TEMP="+temp)
			said, err := command.CombinedOutput()
			if passed := err == nil; passed != c.passes {
				t.Errorf("passed = %v: %v: %s", passed, err, said)
			}
		})
	}
}
