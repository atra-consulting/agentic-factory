package repo

// .github/workflows/release.yml: who may write, and what that job may run
// (ADR-0059).

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/workflow"
)

// releaseDigest pins the whole workflow: it alone may publish. Read the diff of
// release.yml, then update the digest.
const releaseDigest = "31a3095d53155706"

func TestTheReleaseWorkflowKeepsItsShape(t *testing.T) {
	text := read(t, ".github/workflows/release.yml")
	sum := sha256.Sum256([]byte(text))
	if got := hex.EncodeToString(sum[:8]); got != releaseDigest {
		t.Errorf("release.yml changed: its digest is %q", got)
	}
	// A step that may fail would let a release appear without its attestation.
	if strings.Contains(text, "continue-on-error") {
		t.Error("a step or a job may fail quietly")
	}
	// Actions pinned, no expression inside run.
	if report := workflow.Lint(text, false); len(report.Failures) != 0 {
		t.Error(report.Failures)
	}
	head, rest, _ := strings.Cut(text, "\njobs:\n")
	if !strings.Contains(head, "\non:\n  push:\n    tags: [\"v*\"]\n\npermissions: {}\n") {
		t.Error("another trigger or default permission:", head)
	}
	name := regexp.MustCompile(`(?m)^  ([a-z]+):\n`)
	var names []string
	jobs := map[string]string{}
	at := name.FindAllStringSubmatchIndex(rest, -1)
	for i, m := range at {
		end := len(rest)
		if i+1 < len(at) {
			end = at[i+1][0]
		}
		job := rest[m[2]:m[3]]
		names, jobs[job] = append(names, job), rest[m[0]:end]
	}
	if !slices.Equal(names, []string{"check", "build", "run", "publish"}) {
		t.Fatal(names)
	}
	allowed := map[string]string{"check": "{ contents: read }", "build": "{ contents: read }", "run": "{}",
		"publish": "{ contents: write, attestations: write, id-token: write }"}
	for job, body := range jobs {
		if strings.Count(body, "permissions:") != 1 || !strings.Contains(body, "    permissions: "+allowed[job]+"\n") {
			t.Error(job, "holds other permissions")
		}
		if strings.Contains(body, "secrets.") || strings.Contains(body, "environment:") {
			t.Error(job, "holds a secret or an environment")
		}
	}
	publish := jobs["publish"]
	// The job that may write runs no code of the repo and no cache.
	for _, part := range []string{"actions/checkout", "actions/setup-", "actions/cache", "scripts/", "go build", "go run"} {
		if strings.Contains(publish, part) {
			t.Error("publish holds", part)
		}
	}
	attest, release := strings.Index(publish, "actions/attest-build-provenance@"), strings.Index(publish, "gh release create")
	if attest < 0 || release < attest {
		t.Error("the release does not wait for the attestation")
	}
	for job, needs := range map[string]string{"build": "needs: check", "run": "needs: [check, build]",
		"publish": "needs: [check, build, run]"} {
		if !strings.Contains(jobs[job], "    "+needs+"\n") {
			t.Error(job, "does not wait")
		}
		// No condition may let a job run after a failed one.
		if strings.Contains(jobs[job], "if:") {
			t.Error(job, "has a condition")
		}
	}
	for _, part := range []string{`[[ $TAG =~ $form ]] ||`, "git merge-base --is-ancestor HEAD refs/remotes/origin/main ||",
		"run: scripts/check.sh\n"} {
		if !strings.Contains(jobs["check"], part) {
			t.Error("check has no", part)
		}
	}
	// The files are checked against the build job's hash before they are attested.
	if check := strings.Index(publish, `echo "$SUMS  SHA256SUMS" | sha256sum -c --strict`); check < 0 || attest < check {
		t.Error("publish does not check the files first")
	}
	if !strings.Contains(publish, `subject-path: "${{ runner.temp }}/release/*"`) ||
		!strings.Contains(publish, "--verify-tag") {
		t.Error("publish does not attest every file of an existing tag")
	}
	// Each build target starts somewhere, and nothing else does.
	for _, file := range []string{"factory-linux-amd64", "factory-linux-arm64", "factory-darwin-amd64",
		"factory-darwin-arm64"} {
		if !strings.Contains(jobs["run"], "file: "+file+" }") || !strings.Contains(publish, file) {
			t.Error(file, "is not started or not released")
		}
	}
}

// The tag step itself, run in a small repo with an `origin/main`.
func TestTheReleaseRefusesBadTagsAndCommitsOffMain(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not installed")
	}
	_, step, found := strings.Cut(read(t, ".github/workflows/release.yml"), "      - id: tag\n")
	_, step, run := strings.Cut(step, "        run: |\n")
	step, _, ends := strings.Cut(step, "      - uses:")
	if !found || !run || !ends {
		t.Fatal("no tag step")
	}
	dir := t.TempDir()
	env := []string{"PATH=" + os.Getenv("PATH"), "HOME=" + dir, "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=" + os.DevNull,
		"GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@example.test", "GIT_COMMITTER_NAME=t",
		"GIT_COMMITTER_EMAIL=t@example.test"}
	git := func(args ...string) {
		t.Helper()
		command := exec.Command("git", args...)
		command.Dir, command.Env = dir, env
		if out, err := command.CombinedOutput(); err != nil {
			t.Fatal(args, err, string(out))
		}
	}
	output := filepath.Join(t.TempDir(), "output")
	release := func(tag string) (bool, string) {
		t.Helper()
		if err := os.WriteFile(output, nil, 0o644); err != nil {
			t.Fatal(err)
		}
		command := exec.Command("bash", "-c", step)
		command.Dir, command.Env = dir, append(slices.Clone(env), "TAG="+tag, "GITHUB_OUTPUT="+output)
		err := command.Run()
		return err == nil, read(t, output)
	}
	git("init", "-q")
	git("commit", "-q", "--allow-empty", "-m", "a")
	git("update-ref", "refs/remotes/origin/main", "HEAD")
	if ok, out := release("v1.20.3"); !ok || out != "tag=v1.20.3\nversion=1.20.3\n" {
		t.Error("a good tag:", ok, out)
	}
	for _, tag := range []string{"", "1.2.3", "v1.2", "v1.2.3.4", "v01.2.3", "v1.2.3-rc1", "v1.2.3 ", "va.b.c",
		"v1.2.3;true", "v1.2.3\nversion=9.9.9"} {
		if ok, out := release(tag); ok || out != "" {
			t.Errorf("%q passed: %q", tag, out)
		}
	}
	git("commit", "-q", "--allow-empty", "-m", "b") // not on main
	if ok, out := release("v1.2.3"); ok || out != "" {
		t.Error("a commit off main passed:", out)
	}
	// Git reads the short name `origin/main` as a tag of that name first.
	git("tag", "origin/main")
	if ok, out := release("v1.2.3"); ok || out != "" {
		t.Error("a tag named origin/main stood in for main:", out)
	}
}
