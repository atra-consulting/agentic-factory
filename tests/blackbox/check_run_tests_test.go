package blackbox

// `check` (exit 3) and `run-tests` (exits 0 and 6).

import (
	"path/filepath"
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

func TestCheckMissingPatchFails(t *testing.T) {
	b := newBox(t)
	b.project(sliceConfig(t))
	b.put("in/guard.json", guardDoc("intent", "tickethash", strings.Repeat("a", 64)))
	b.put("in/ticket.json", obj("version", 1, "key", "7", "title", "t", "body", "b",
		"tickethash", strings.Repeat("a", 64)))
	b.put("in/comments.json", obj("version", 1, "key", "7", "phase", "intent", "since", nil, "comments", arr()))
	b.exit(b.factory("--repo", b.repo, "check", "--workdir", b.work), 3)
	verdict := b.get("out/verdict.json")
	equal(t, dig(verdict, "ok"), false)
	var checks []string
	for _, f := range dig(verdict, "failures").([]any) {
		checks = append(checks, dig(f, "check").(string))
	}
	contains(t, strings.Join(checks, " "), "patch_only")
}

func (b *box) runTests(command string) result {
	b.t.Helper()
	b.project(set(sliceConfig(b.t), command, "test_command"))
	b.put("in/guard.json", guardDoc("build", "input", strings.Repeat("3", 40), "intent", strings.Repeat("1", 40),
		"spec", strings.Repeat("2", 40), "plan", strings.Repeat("3", 40), "approver", "1002"))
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
