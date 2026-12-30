package workflow

import (
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/atra-consulting/agentic-factory/internal/shipped"
)

func good() map[string]any {
	digest := "@sha256:" + strings.Repeat("a", 64)
	return map[string]any{
		"core_url":       "https://github.com/example-org/factory/releases/download/v0.1.0/factory-linux-amd64",
		"core_sha256":    strings.Repeat("b", 64),
		"harness_image":  "ghcr.io/example-org/factory-harness:1" + digest,
		"factory_commit": strings.Repeat("c", 40),
		"test_image":     "ghcr.io/example-org/app-test" + digest, "default_branch": "main", "label_prefix": "factory:",
		"step_minutes": "20"}
}

func render(t *testing.T, name string) string {
	t.Helper()
	text, err := Render(name, good())
	if err != nil {
		t.Fatal(err)
	}
	return text
}

func TestTemplatesRenderAndPassTheLint(t *testing.T) {
	for _, name := range []string{"factory.yml", "factory-events.yml", "factory-images.yml"} {
		report := Lint(render(t, name), name == "factory.yml")
		if len(report.Failures)+len(report.Warnings) > 0 {
			t.Errorf("%s: %v", name, report)
		}
		if placeholders(render(t, name)) != nil {
			t.Errorf("%s: placeholder left", name)
		}
	}
}

func TestBadAndMissingValuesAreRefused(t *testing.T) {
	for _, c := range [][3]string{
		{"factory.yml", "core_url", "https://x.example/f' ; curl evil '"}, {"factory.yml", "core_url", "http://x/f"},
		{"factory.yml", "core_sha256", strings.Repeat("B", 64)}, {"factory.yml", "harness_image", "x:latest"},
		{"factory-events.yml", "default_branch", "main'\nevil"},
		{"factory-events.yml", "label_prefix", "x' || true || '"}, {"factory.yml", "step_minutes", "0"},
		{"factory-images.yml", "factory_commit", "abc1234"}, {"factory-images.yml", "factory_commit", "main"},
		{"factory-images.yml", "factory_commit", strings.Repeat("C", 40)},
	} {
		given := good()
		given[c[1]] = c[2]
		if _, err := Render(c[0], given); err == nil || !strings.HasPrefix(err.Error(), c[1]+": ") {
			t.Errorf("%v: %v", c, err)
		}
	}
	given := good()
	delete(given, "core_sha256")
	if _, err := Render("factory.yml", given); err == nil || err.Error() != "core_sha256: None is not a valid value" {
		t.Error(err)
	}
}

func TestLintFailures(t *testing.T) {
	good := render(t, "factory.yml")
	for _, c := range []struct{ old, new, want string }{
		{"actions/checkout@3d3c42e5aac5ba805825da76410c181273ba90b1", "actions/checkout@v7", "not pinned by commit SHA"},
		{`"$RUNNER_TEMP/factory-core" publish --failure`, "echo ${{ inputs.key }}",
			"expression inside run"},
		{"          set +e\n", "          set +e\n          echo \"${{ inputs.key }}\"\n", "expression inside run"},
		{"secrets.FACTORY_TRACKER_TOKEN", "secrets.FACTORY_MODEL_TOKEN", "FACTORY_MODEL_TOKEN"},
		{"with: { name: factory-in-fetch,", `with: { pattern: "factory-in-*",`, "by pattern"},
		{"environment: factory-agent", "environment: production", "factory-agent"},
	} {
		bad := strings.Replace(good, c.old, c.new, 1)
		failures := Lint(bad, true).Failures
		if bad == good || !slices.ContainsFunc(failures, func(f string) bool { return strings.Contains(f, c.want) }) {
			t.Errorf("%s: %v", c.new, failures)
		}
	}
	raw, _ := shipped.Template("factory.yml")
	if f := Lint(raw, true).Failures; len(f) == 0 || !strings.Contains(f[0], "placeholder") {
		t.Errorf("placeholder: %v", f)
	}
	warned := Lint("on: pull_request_target\njobs:\n  x:\n    steps: []\n", false).Warnings
	if len(warned) != 2 {
		t.Error(warned)
	}
}

// Carried over from tests/test_workflow.py: what the lint does not check.
func TestTheFactoryWorkflowKeepsItsShape(t *testing.T) {
	bodies, names := map[string]string{}, []string{}
	lines := map[string][]string{}
	for _, j := range jobs(strings.Split(render(t, "factory.yml"), "\n")) {
		names = append(names, j.name)
		lines[j.name], bodies[j.name] = j.body, strings.Join(j.body, "\n")
	}
	if want := []string{"guard", "fetch", "agent", "check", "test", "publish", "failure"}; !slices.Equal(names, want) {
		t.Fatal(names)
	}
	for name, body := range bodies {
		if !slices.Contains(lines[name], "    timeout-minutes: 25") {
			t.Error(name, "has no job limit")
		}
		// Every job verifies the core before it can run it.
		check := strings.Index(body, `sha256sum -c --quiet -`)
		mode := strings.Index(body, `chmod 0755 "$RUNNER_TEMP/factory-core"`)
		first := slices.IndexFunc(lines[name], func(l string) bool {
			return strings.HasPrefix(strings.TrimSpace(l), `"$RUNNER_TEMP/factory-core" `)
		})
		if check < 0 || mode < check || first >= 0 && first < slices.IndexFunc(lines[name], func(l string) bool {
			return strings.Contains(l, "chmod 0755")
		}) {
			t.Error(name, "does not check the core before it runs it")
		}
		// A container gets the checked file, and only to read and run it.
		if mounts := strings.Count(body, "factory-core:"); mounts !=
			strings.Count(body, `-v "$RUNNER_TEMP/factory-core:/opt/factory/factory:ro"`) {
			t.Error(name, "mounts the core another way")
		}
	}
	has := func(job, part string) {
		t.Helper()
		if !strings.Contains(bodies[job], part) {
			t.Errorf("%s has no %q", job, part)
		}
	}
	// The guard writes `proceed` before it can fail, so these keep later jobs off.
	has("fetch", "    if: needs.guard.outputs.proceed == 'true'")
	has("test", "    if: needs.guard.outputs.phase == 'build' || needs.guard.outputs.phase == 'test'")
	for _, name := range []string{"agent", "check"} {
		if slices.ContainsFunc(lines[name], func(l string) bool { return strings.HasPrefix(l, "    if:") }) {
			t.Error(name, "has a condition")
		}
	}
	// publish names the results it needs: a timed-out job is `cancelled`, not
	// `failure` (ADR-0048).
	start := slices.Index(lines["publish"], "    if: >-")
	if start < 0 {
		t.Fatal("publish has no condition")
	}
	var condition []string
	for _, line := range lines["publish"][start+1 : start+4] {
		condition = append(condition, strings.TrimSpace(line))
	}
	want := "${{ !cancelled() && needs.guard.outputs.proceed == 'true' && needs.check.result == 'success' && " +
		"(needs.test.result == 'success' || (needs.test.result == 'skipped' && " +
		"needs.guard.outputs.phase != 'build' && needs.guard.outputs.phase != 'test')) }}"
	if got := strings.Join(condition, " "); got != want {
		t.Error(got)
	}
	// A job timeout or a failure starts the failure job (ADR-0047).
	has("failure", "    if: ${{ failure() || (!cancelled() && contains(needs.*.result, 'cancelled')) }}")
	has("guard", "run_value: ${{ steps.run.outputs.run_value }}")
	has("failure", "FACTORY_RUN: ${{ needs.guard.outputs.run_value }}")
	has("agent", "--network factory-net")
	has("agent", "FACTORY_MODEL_TOKEN=factory-proxy-placeholder")
	has("agent", "--internal")
	// The image's variables must not steer the proxy, which holds the real token.
	has("agent", "-e FACTORY_MODEL_TOKEN -e GODEBUG= ")
	has("agent", "--entrypoint /opt/factory/factory \\\n")
	has("test", "--network none")
	for _, name := range []string{"check", "test"} {
		if strings.Contains(bodies[name], "secrets.") || strings.Contains(bodies[name], "environment:") {
			t.Error(name, "holds a secret or an environment")
		}
	}
}

// dockerRuns gives each `docker run` command with its continuation lines.
func dockerRuns(text string) []string {
	var out []string
	lines := strings.Split(text, "\n")
	for i := 0; i < len(lines); i++ {
		if !strings.Contains(lines[i], "docker run ") {
			continue
		}
		command := lines[i]
		for strings.HasSuffix(lines[i], `\`) && i+1 < len(lines) {
			i++
			command += "\n" + lines[i]
		}
		out = append(out, command)
	}
	return out
}

func bodiesOf(t *testing.T, name string) (names []string, bodies map[string]string) {
	t.Helper()
	bodies = map[string]string{}
	for _, j := range jobs(strings.Split(render(t, name), "\n")) {
		names = append(names, j.name)
		bodies[j.name] = strings.Join(j.body, "\n")
	}
	return names, bodies
}

// ADR-0060: no image starts its own checks or gets pulled at run time.
func TestNoContainerRunsAHealthCheckOrPulls(t *testing.T) {
	for name, want := range map[string]int{"factory.yml": 3, "factory-images.yml": 1} {
		runs := dockerRuns(render(t, name))
		if len(runs) != want {
			t.Errorf("%s has %d docker run commands, want %d", name, len(runs), want)
		}
		for _, run := range runs {
			for _, flag := range []string{"--no-healthcheck", "--pull never"} {
				if !strings.Contains(run, flag) {
					t.Errorf("%s: no %s in %s", name, flag, run)
				}
			}
		}
	}
}

// ADR-0060: the template names the proxy image, so no project can.
func TestTheProxyImageIsFixed(t *testing.T) {
	proxy := regexp.MustCompile(`'gcr\.io/distroless/static-debian12:nonroot@sha256:[0-9a-f]{64}' proxy `)
	raw, _ := shipped.Template("factory.yml")
	if !proxy.MatchString(raw) || strings.Contains(raw, "proxy_image") {
		t.Error("the proxy image is not a fixed digest")
	}
}

// ADR-0060: the agent and test jobs read packages, and log out before any
// container starts.
func TestOnlyAgentAndTestReadPackages(t *testing.T) {
	names, bodies := bodiesOf(t, "factory.yml")
	for _, name := range names {
		body, reads := bodies[name], name == "agent" || name == "test"
		want := "    permissions: { contents: read }"
		if reads {
			want = "    permissions: { contents: read, packages: read }"
		}
		if !strings.Contains(body, want) || strings.Contains(body, "docker login") != reads {
			t.Error(name, "has other package rights")
		}
		if !reads {
			continue
		}
		trap := strings.Index(body, "trap 'docker logout ghcr.io > /dev/null' EXIT")
		login := strings.Index(body, "docker login ghcr.io")
		if trap < 0 || login < trap || strings.Index(body, "docker run ") < login {
			t.Error(name, "does not log in and out before its first container")
		}
		if !strings.Contains(body, "REGISTRY_TOKEN: ${{ github.token }}") {
			t.Error(name, "does not pass the token through env:")
		}
	}
}

// Each container runs an image that its job pulled, and none gets the login.
func TestEachContainerRunsAPulledImage(t *testing.T) {
	names, bodies := bodiesOf(t, "factory.yml")
	image := regexp.MustCompile(`'([^'\s]+@sha256:[0-9a-f]{64})'`)
	pull := regexp.MustCompile(`docker pull '([^']+)'`)
	for _, name := range names {
		used := map[string]bool{}
		for _, m := range pull.FindAllStringSubmatch(bodies[name], -1) {
			used[m[1]] = false
		}
		for _, run := range dockerRuns(bodies[name]) {
			m := image.FindStringSubmatch(run)
			if m == nil {
				t.Errorf("%s: no pinned image in %s", name, run)
				continue
			}
			if _, pulled := used[m[1]]; !pulled {
				t.Errorf("%s runs %s and does not pull it", name, m[1])
			}
			used[m[1]] = true
			for _, part := range []string{"REGISTRY_TOKEN", ".docker", "DOCKER_CONFIG"} {
				if strings.Contains(run, part) {
					t.Errorf("%s: a container gets %s", name, part)
				}
			}
		}
		for ref, run := range used {
			if !run {
				t.Errorf("%s pulls %s and does not run it", name, ref)
			}
		}
	}
}

// ADR-0060: only the push job writes packages, and it runs nothing of the repo.
func TestTheImageWorkflowKeepsItsShape(t *testing.T) {
	names, bodies := bodiesOf(t, "factory-images.yml")
	if want := []string{"build", "check", "push"}; !slices.Equal(names, want) {
		t.Fatal(names)
	}
	for _, name := range names {
		if !strings.Contains(bodies[name], "    if: github.ref == 'refs/heads/main'") {
			t.Error(name, "runs on any ref")
		}
		if strings.Contains(bodies[name], "packages: write") != (name == "push") {
			t.Error(name, "has other package rights")
		}
		checkouts := strings.Count(bodies[name], "actions/checkout@")
		if checkouts != strings.Count(bodies[name], "persist-credentials: false") {
			t.Error(name, "keeps the checkout token")
		}
	}
	// Nothing is built or uploaded before the public-repo check.
	refuse := strings.Index(bodies["build"], "- name: Refuse a public repo")
	if refuse < 0 || refuse > strings.Index(bodies["build"], "uses:") {
		t.Error("build does not refuse a public repo first")
	}
	push := bodies["push"]
	for _, part := range []string{"    needs: [build, check]", "    permissions: { packages: write }",
		"needs.build.outputs.harness_sum", "needs.build.outputs.test_sum", "sha256sum -c --strict"} {
		if !strings.Contains(push, part) {
			t.Errorf("push has no %q", part)
		}
	}
	for _, part := range []string{"actions/checkout", "docker run", "docker build"} {
		if strings.Contains(push, part) {
			t.Errorf("push has %q", part)
		}
	}
	text := render(t, "factory-images.yml")
	if strings.Contains(text, "secrets.") || strings.Contains(text, "environment:") {
		t.Error("the image workflow holds a secret or an environment")
	}
}

func TestFirstMismatch(t *testing.T) {
	for _, name := range []string{"factory.yml", "factory-events.yml", "factory-images.yml"} {
		lines := strings.Split(render(t, name), "\n")
		check := func(what, text, minutes string, want int) {
			t.Helper()
			got, err := FirstMismatch(name, text, minutes)
			if err != nil || got != want {
				t.Errorf("%s, %s: line %d, want %d (%v)", name, what, got, want, err)
			}
		}
		with := func(at int, line string) string {
			changed := slices.Clone(lines)
			changed[at] = line
			return strings.Join(changed, "\n")
		}
		check("as rendered", strings.Join(lines, "\n"), "", 0)
		check("with CRLF", strings.Join(lines, "\r\n"), "", 0)
		for _, at := range []int{0, len(lines) / 2, len(lines) - 2} {
			check("a space more", with(at, lines[at]+" "), "", at+1)
			check("a bare CR", with(at, lines[at]+"\r\r"), "", at+1)
			check("a line separator", with(at, lines[at]+"\u2028x"), "", at+1)
		}
		check("a line more", strings.Join(lines, "\n")+"\n", "", len(lines)+1)
		check("a line less", strings.Join(lines[:len(lines)-1], "\n"), "", len(lines))
	}
}

// The job time limit comes from the config, and one name holds one value.
func TestFirstMismatchHoldsValuesEqual(t *testing.T) {
	text := render(t, "factory.yml")
	limit := "timeout-minutes: 25"
	if strings.Count(text, limit) < 2 {
		t.Fatal("the test needs two job limits")
	}
	line := 1 + strings.Count(text[:strings.Index(text, limit)], "\n")
	if got, err := FirstMismatch("factory.yml", text, "25"); err != nil || got != 0 {
		t.Error(got, err)
	}
	if got, err := FirstMismatch("factory.yml", text, "7"); err != nil || got != line {
		t.Error("another limit than the config says:", got, line, err)
	}
	last := strings.LastIndex(text, limit)
	other := text[:last] + "timeout-minutes: 26" + text[last+len(limit):]
	lastLine := 1 + strings.Count(text[:last], "\n")
	if got, err := FirstMismatch("factory.yml", other, ""); err != nil || got != lastLine {
		t.Error("two job limits differ:", got, lastLine, err)
	}
	if _, err := FirstMismatch("other.yml", text, ""); err == nil {
		t.Error("an unknown template")
	}
}
