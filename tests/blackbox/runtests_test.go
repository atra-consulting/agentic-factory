package blackbox

// `factory run-tests`, exit codes 0, 1, 3, 4, 6, 7. `test_command` is
// `make test`. A `make` script on PATH stands in for it. The timeout needs a
// minute per attempt pair, so unit tests cover it.

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

const newFilePatch = `diff --git a/flag b/flag
new file mode 100644
--- /dev/null
+++ b/flag
@@ -0,0 +1 @@
+ok
`

// runTests runs a build whose `test_command` is this command.
func (b *box) runTests(command string) result {
	b.t.Helper()
	b.project(set(sliceConfig(b.t), command, "test_command"))
	b.put("in/guard.json", guardDoc("build", "input", strings.Repeat("3", 40), "intent", strings.Repeat("1", 40),
		"spec", strings.Repeat("2", 40), "plan", strings.Repeat("3", 40), "approver", "1002",
		"tickethash", strings.Repeat("a", 64)))
	makeTar(b.t, filepath.Join(b.work, "in", "base.tar"), []file{{"README.md", "hi\n"}})
	b.put("out/patch", newFilePatch)
	return b.factory("--repo", b.repo, "run-tests", "--workdir", b.work)
}

func TestRunTestsPassingTestsSeeThePatch(t *testing.T) {
	b := newBox(t)
	b.exit(b.runTests("test -f flag"), 0)
}

func TestRunTestsFailingTwice(t *testing.T) {
	b := newBox(t)
	b.exit(b.runTests("test -f no-such-file"), 6)
	contains(t, readFile(t, filepath.Join(b.work, "out", "test.log")), "attempt 2")
}

type makeBox struct {
	*box
	bin string
}

func newMakeBox(t *testing.T) *makeBox {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is needed")
	}
	m := &makeBox{box: newBox(t)}
	m.project(sliceConfig(t))
	m.bin = filepath.Join(m.tmp, "bin")
	must(t, os.Mkdir(m.bin, 0o755))
	m.make("grep -q SAVED src/app.py")
	m.put("in/guard.json", checkGuard("build"))
	makeTar(t, filepath.Join(m.work, "in", "base.tar"), nil)
	m.put("out/patch", adds(t, file{"src/app.py", "SAVED = 1\n"}))
	return m
}

func (m *makeBox) make(body string) {
	m.t.Helper()
	script := "#!/bin/sh\necho \"args: $*\"\nenv | sort | sed -n 's/^\\([A-Z_]*\\)=.*/env \\1/p'\n" + body + "\n"
	must(m.t, os.WriteFile(filepath.Join(m.bin, "make"), []byte(script), 0o755))
}

func (m *makeBox) run(env map[string]string, args ...string) result {
	m.t.Helper()
	full := map[string]string{"PATH": m.bin + ":/usr/bin:/bin"}
	for k, v := range env {
		full[k] = v
	}
	return m.exec(runOpts{env: full},
		append([]string{"--repo", m.repo, "run-tests", "--workdir", m.work}, args...)...)
}

func (m *makeBox) log() string {
	m.t.Helper()
	return readFile(m.t, filepath.Join(m.work, "out", "test.log"))
}

func TestRunTestsThePatchMakesTheTestsPass(t *testing.T) {
	m := newMakeBox(t)
	r := m.exit(m.run(nil), 0)
	same(t, r.err, "factory run-tests: attempt 1: exit 0\n")
	log := m.log()
	if !strings.HasPrefix(log, "factory: attempt 1: make test\nargs: test\n") {
		t.Error(log)
	}
	contains(t, log, "env CI\n")
	contains(t, log, "env HOME\n")
	lacks(t, log, "env FACTORY_")
}

func TestRunTestsTheChildGetsNoRunnerVariables(t *testing.T) {
	m := newMakeBox(t)
	m.exit(m.run(map[string]string{"GITHUB_RUN_ID": "1", "RUNNER_TEMP": "/tmp"}), 0)
	lacks(t, m.log(), "env GITHUB_")
	lacks(t, m.log(), "env RUNNER_")
}

func TestRunTestsFailingTwiceIsExit6(t *testing.T) {
	m := newMakeBox(t)
	m.put("out/patch", adds(t, file{"src/app.py", "nothing\n"}))
	r := m.exit(m.run(nil), 6)
	same(t, r.err, "factory run-tests: attempt 1: exit 1\nfactory run-tests: attempt 2: exit 1\n")
	same(t, strings.Count(m.log(), "factory: attempt "), 2)
}

func TestRunTestsAFlakyTestPassesOnRetry(t *testing.T) {
	m := newMakeBox(t)
	m.make("test -f '" + m.tmp + "/ran' && exit 0; touch '" + m.tmp + "/ran'; exit 2")
	r := m.exit(m.run(nil), 0)
	contains(t, r.err, "attempt 2: exit 0")
}

func TestRunTestsAnOldLogIsReplaced(t *testing.T) {
	m := newMakeBox(t)
	m.put("out/test.log", "old\n")
	m.exit(m.run(nil), 0)
	lacks(t, m.log(), "old")
}

func TestRunTestsTheLogIsCut(t *testing.T) {
	m := newMakeBox(t)
	m.make("head -c 2100000 /dev/zero | tr '\\000' a")
	m.exit(m.run(nil), 0)
	const mark = "\nfactory: log cut at the size cap\n"
	data := m.log()
	same(t, len(data), 2_000_000+len(mark))
	same(t, strings.HasSuffix(data, "a"+mark), true)
}

func TestRunTestsAnEmptyPatchHasNothingToTest(t *testing.T) {
	m := newMakeBox(t)
	m.put("out/patch", "")
	r := m.exit(m.run(nil), 0)
	contains(t, r.err, "empty patch (a questions result): nothing to test")
	noFile(t, filepath.Join(m.work, "out", "test.log"))
}

func TestRunTestsAMissingOrBrokenPatchFailsTheCheck(t *testing.T) {
	m := newMakeBox(t)
	must(t, os.Remove(filepath.Join(m.work, "out", "patch")))
	r := m.exit(m.run(nil), 3)
	contains(t, r.err, "out/patch is missing")
	m.put("out/patch", "nonsense\n")
	r = m.exit(m.run(nil), 3)
	contains(t, r.err, "the patch does not apply: ")
	if left := slices.DeleteFunc(listDir(t, m.work), func(n string) bool {
		return !strings.HasPrefix(n, "factory-test-")
	}); len(left) != 0 {
		t.Errorf("left over: %v", left)
	}
}

func TestRunTestsAMissingProgramIs127(t *testing.T) {
	m := newMakeBox(t)
	must(t, os.Remove(filepath.Join(m.bin, "make")))
	// A folder with git and nothing else, so `make` is not found.
	gitOnly := filepath.Join(m.tmp, "git-only")
	must(t, os.Mkdir(gitOnly, 0o755))
	git, err := exec.LookPath("git")
	must(t, err)
	must(t, os.Symlink(git, filepath.Join(gitOnly, "git")))
	r := m.exit(m.run(map[string]string{"PATH": filepath.Join(m.tmp, "none") + ":" + gitOnly}), 6)
	contains(t, r.err, "attempt 2: exit 127")
	contains(t, m.log(), "factory: cannot start make: ")
}

func TestRunTestsTrialRunsTheRepoWithoutAPatch(t *testing.T) {
	m := newMakeBox(t)
	app := filepath.Join(m.repo, "src", "app.py")
	writeFile(t, app, "SAVED\n")
	must(t, os.Remove(filepath.Join(m.work, "out", "patch")))
	m.exit(m.run(nil, "--trial"), 0)
	writeFile(t, app, "no\n")
	m.exit(m.run(nil, "--trial"), 6)
}

func TestRunTestsGatesOfTheCommand(t *testing.T) {
	m := newMakeBox(t)
	r := m.exit(m.run(map[string]string{"FACTORY_GIT_TOKEN": "x"}), 1)
	contains(t, r.err, "FACTORY_GIT_TOKEN must not be present in the test job")
	m.put("in/guard.json", checkGuard("spec"))
	r = m.exit(m.run(nil), 1)
	contains(t, r.err, "run-tests runs for build and test, not spec")
	m.put("in/guard.json", obj("version", 1))
	r = m.exit(m.run(nil), 1)
	contains(t, r.err, "in/guard.json is not valid")
	must(t, os.Remove(filepath.Join(m.work, "in", "guard.json")))
	m.exit(m.run(nil), 1)
	must(t, os.Remove(filepath.Join(m.repo, ".factory", "assessment.md")))
	m.exit(m.run(nil), 7)
}
