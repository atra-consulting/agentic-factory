package repo

// images/: the harness recipe that each project builds (ADR-0060).

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/atra-consulting/agentic-factory/internal/workflow"
)

func harnessFile(t *testing.T, name string) string {
	t.Helper()
	return read(t, "images/harness/"+name)
}

func TestTheHarnessRecipeIsPinned(t *testing.T) {
	dockerfile := harnessFile(t, "Dockerfile")
	from := regexp.MustCompile(`(?m)^FROM .*$`).FindAllString(dockerfile, -1)
	if len(from) != 1 || !regexp.MustCompile(`\AFROM node:22-slim@sha256:[0-9a-f]{64}\z`).MatchString(from[0]) {
		t.Error("the base is not pinned by digest:", from)
	}
	if !strings.Contains(dockerfile, "npm ci") || strings.Contains(dockerfile, "npm install") {
		t.Error("the recipe does not install from the lockfile")
	}
	// A broken link or a missing native binary fails the build.
	if !strings.HasSuffix(dockerfile, "RUN claude --version && openspec --version && git --version\nWORKDIR /work\n") {
		t.Error("the recipe does not check what it built")
	}
}

func TestTheHarnessLockfileHoldsAHashForEveryPackage(t *testing.T) {
	var manifest struct{ Dependencies map[string]string }
	var lock struct {
		Packages map[string]struct{ Version, Integrity string }
	}
	if err := json.Unmarshal([]byte(harnessFile(t, "package.json")), &manifest); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal([]byte(harnessFile(t, "package-lock.json")), &lock); err != nil {
		t.Fatal(err)
	}
	exact := regexp.MustCompile(`\A[0-9]+\.[0-9]+\.[0-9]+\z`)
	if len(manifest.Dependencies) != 2 {
		t.Fatal(manifest.Dependencies)
	}
	for name, version := range manifest.Dependencies {
		if !exact.MatchString(version) || lock.Packages["node_modules/"+name].Version != version {
			t.Errorf("%s is not pinned to %q", name, version)
		}
	}
	for name, p := range lock.Packages {
		if name != "" && !strings.HasPrefix(p.Integrity, "sha512-") {
			t.Error(name, "has no hash")
		}
	}
	if lock.Packages["node_modules/@anthropic-ai/claude-code-linux-x64"].Integrity == "" {
		t.Error("the Linux binary of Claude Code is not in the lockfile")
	}
}

// The required check builds the recipe, so a broken one cannot merge.
func TestCIBuildsTheHarness(t *testing.T) {
	if !strings.Contains(read(t, ".github/workflows/test.yml"), "docker build images/harness") {
		t.Error("CI does not build the harness")
	}
}

// stepScript is the `run:` script of one step of a rendered workflow.
func stepScript(t *testing.T, name, step string, set ...string) string {
	t.Helper()
	digest := "@sha256:" + strings.Repeat("a", 64)
	values := map[string]any{
		"core_url":       "https://github.com/example-org/factory/releases/download/v0.1.0/factory-linux-amd64",
		"core_sha256":    strings.Repeat("b", 64),
		"harness_image":  "ghcr.io/example-org/factory-harness" + digest,
		"factory_commit": strings.Repeat("c", 40),
		"test_image":     "ghcr.io/example-org/app-test" + digest, "default_branch": "main", "step_minutes": "20"}
	for i := 0; i+1 < len(set); i += 2 {
		values[set[i]] = set[i+1]
	}
	text, err := workflow.Render(name, values)
	if err != nil {
		t.Fatal(err)
	}
	_, after, found := strings.Cut(text, "- name: "+step+"\n")
	if found {
		_, after, found = strings.Cut(after, "        run: |\n")
	}
	if !found {
		t.Fatalf("%s has no step %q", name, step)
	}
	var script []string
	for _, line := range strings.Split(after, "\n") {
		if line != "" && !strings.HasPrefix(line, "          ") {
			break
		}
		script = append(script, strings.TrimPrefix(line, "          "))
	}
	return strings.Join(script, "\n")
}

// run runs a step with fake programs. It returns what they were called with.
func run(t *testing.T, script string, fakes map[string]string, env ...string) (string, error) {
	t.Helper()
	if _, err := exec.LookPath("bash"); err != nil {
		t.Skip("bash is needed")
	}
	dir := t.TempDir()
	calls := filepath.Join(dir, "calls")
	for name, body := range fakes {
		text := "#!/bin/sh\necho \"" + name + " $*\" >> \"$CALLS\"\n" + body + "\n"
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	cmd := exec.Command("bash", "-c", script)
	cmd.Dir = dir
	cmd.Env = append([]string{"PATH=" + dir + string(os.PathListSeparator) + os.Getenv("PATH"),
		"CALLS=" + calls, "RUNNER_TEMP=" + dir, "GITHUB_ACTOR=someone", "REGISTRY_TOKEN=fake-test-value"}, env...)
	out, err := cmd.CombinedOutput()
	logged, _ := os.ReadFile(calls)
	return string(logged) + string(out), err
}

func TestAFailedPullStillLogsOut(t *testing.T) {
	out, err := run(t, stepScript(t, "factory.yml", "Pull the images"),
		map[string]string{"docker": `[ "$1" != pull ] || exit 1`})
	if err == nil || !strings.HasSuffix(strings.TrimSpace(out), "docker logout ghcr.io") {
		t.Error(err, out)
	}
	if strings.Contains(out, "fake-test-value") {
		t.Error("the token is an argument:", out)
	}
}

// The pushed name is lower case, and the printed digest is the one of that
// name, also when the image carries the digest of another name first.
func TestThePushStepNamesEachImageAsItPushedIt(t *testing.T) {
	images := t.TempDir()
	if err := os.Mkdir(filepath.Join(images, "images"), 0o755); err != nil {
		t.Fatal(err)
	}
	// The hash check has its own job shape test; here it passes.
	out, err := run(t, stepScript(t, "factory-images.yml", "Push the checked images"), map[string]string{
		"sha256sum": "cat > /dev/null",
		"gh":        "echo true",
		"docker": `if [ "$1" = image ]; then
  for last; do :; done
  echo "other/name@sha256:1111"
  echo "${last%:*}@sha256:2222"
fi`,
	}, "RUNNER_TEMP="+images, "GITHUB_REPOSITORY=Example-Org/My.App", "GITHUB_SHA=abc",
		"GITHUB_STEP_SUMMARY="+filepath.Join(images, "summary"), "HARNESS_SUM=x", "TEST_SUM=y",
		"GITHUB_RUN_ID=7", "GITHUB_RUN_ATTEMPT=1")
	if err != nil {
		t.Fatal(err, out)
	}
	for _, want := range []string{
		"harness_image: ghcr.io/example-org/my.app-factory-harness@sha256:2222",
		"test_image: ghcr.io/example-org/my.app-factory-test@sha256:2222",
		// A rebuild of one commit must not move an earlier tag.
		"docker push ghcr.io/example-org/my.app-factory-test:abc-7-1",
		"docker logout ghcr.io"} {
		if !strings.Contains(out, want) {
			t.Errorf("no %q in %s", want, out)
		}
	}
}

// A package of a public repo can come out public, and a public repo's artifact
// is open to every signed-in user. Neither can be undone, so the build stops
// before it makes an image, and the push checks again. Both ask GitHub now: a
// re-run carries the event of the first run.
func TestAPublicRepoBuildsAndPushesNothing(t *testing.T) {
	for _, step := range []string{"Refuse a public repo", "Push the checked images"} {
		for _, answer := range []string{"echo false", "echo", "echo true; exit 1"} {
			out, err := run(t, stepScript(t, "factory-images.yml", step),
				map[string]string{"gh": answer, "docker": "", "sha256sum": "cat > /dev/null"},
				"GITHUB_REPOSITORY=o/r")
			if err == nil || strings.Contains(out, "docker ") || !strings.Contains(out, "private repo") {
				t.Errorf("%s, %q: %v %s", step, answer, err, out)
			}
		}
	}
	out, err := run(t, stepScript(t, "factory-images.yml", "Refuse a public repo"),
		map[string]string{"gh": "echo true"}, "GITHUB_REPOSITORY=o/r")
	if err != nil || !strings.Contains(out, "gh api repos/o/r --jq .private") {
		t.Error(err, out)
	}
}

// GitHub serves a fork's commit through the parent repo, so the recipe comes
// only from a commit on main.
func TestTheHarnessRecipeComesFromMain(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is needed")
	}
	dir := t.TempDir()
	repo := filepath.Join(dir, "factory-recipes")
	git := func(args ...string) string {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", repo, "-c", "user.name=t", "-c", "user.email=t@example.invalid",
			"-c", "commit.gpgsign=false"}, args...)...)
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatal(args, err, string(out))
		}
		return strings.TrimSpace(string(out))
	}
	if err := os.MkdirAll(repo, 0o755); err != nil {
		t.Fatal(err)
	}
	git("init", "-q", "-b", "main")
	git("commit", "-q", "--allow-empty", "-m", "one")
	onMain := git("rev-parse", "HEAD")
	git("checkout", "-q", "-b", "other")
	git("commit", "-q", "--allow-empty", "-m", "two")
	elsewhere := git("rev-parse", "HEAD")
	for commit, want := range map[string]bool{onMain: true, elsewhere: false, strings.Repeat("d", 40): false} {
		git("checkout", "-q", "main")
		script := "cd '" + dir + "'\n" + stepScript(t, "factory-images.yml", "Build the harness image", "factory_commit", commit)
		out, err := run(t, script, map[string]string{"docker": ""})
		if (err == nil) != want || strings.Contains(out, "docker build") != want {
			t.Errorf("%s: %v %s", commit, err, out)
		}
	}
}

// The test container owns the folder of the trial: the runner prints a log
// only when it is a real file.
func TestTheTrialLogIsNeverALink(t *testing.T) {
	for _, link := range []string{`ln -s "$SECRET" "$out/test.log"`, `rmdir "$out"; ln -s "$(dirname "$SECRET")" "$out"`} {
		dir := t.TempDir()
		for _, sub := range []string{"images", "project", "host"} {
			if err := os.Mkdir(filepath.Join(dir, sub), 0o755); err != nil {
				t.Fatal(err)
			}
		}
		secret := filepath.Join(dir, "host", "test.log")
		if err := os.WriteFile(secret, []byte("host-only-text\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		out, err := run(t, stepScript(t, "factory-images.yml", "Check both images (no network)"), map[string]string{
			"sha256sum": "cat > /dev/null",
			"docker":    `case "$*" in *run-tests*) out="$RUNNER_TEMP/factory/out"; mkdir -p "$out"; ` + link + ` ;; esac`,
		}, "RUNNER_TEMP="+dir, "GITHUB_WORKSPACE="+filepath.Join(dir, "project"), "SECRET="+secret,
			"HARNESS_SUM=x", "TEST_SUM=y")
		if err != nil || strings.Contains(out, "host-only-text") {
			t.Error(link, err, out)
		}
	}
}
