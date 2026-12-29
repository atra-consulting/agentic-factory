package blackbox

// Rendering the workflow files and their text lint. No command shows them, so
// both go through the probe.

import (
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"github.com/atra-consulting/agentic-factory/internal/strictjson"
)

const checkout = "actions/checkout@3d3c42e5aac5ba805825da76410c181273ba90b1"

var workflowNames = []string{"factory.yml", "factory-events.yml", "factory-images.yml"}

// workflowValues are the values the tests render with, plus `changes`.
func workflowValues(changes ...any) *strictjson.Object {
	digest := "sha256:" + strings.Repeat("a", 64)
	o := obj("core_url", "https://github.com/example-org/factory/releases/download/v0.1.0/factory-linux-amd64",
		"core_sha256", strings.Repeat("b", 64),
		"harness_image", "ghcr.io/example-org/factory-harness:1@"+digest,
		"factory_commit", strings.Repeat("c", 40),
		"test_image", "ghcr.io/example-org/app-test@"+digest,
		"default_branch", "main", "label_prefix", "factory:", "step_minutes", "20")
	for i := 0; i < len(changes); i += 2 {
		o.Set(changes[i].(string), changes[i+1])
	}
	return o
}

// ask is one probe request. The error is the probe's.
func ask(t testing.TB, fields ...any) (any, error) {
	t.Helper()
	answer := probe(t, []any{obj(fields...)})[0].(*strictjson.Object)
	if answer.Has("error") {
		return nil, errors.New(answer.Value("error").(string))
	}
	return answer.Value("ok"), nil
}

func render(t testing.TB, name string) string {
	t.Helper()
	text, err := ask(t, "op", "workflow_render", "name", name, "values", workflowValues())
	must(t, err)
	return text.(string)
}

func template(t testing.TB, name string) string {
	t.Helper()
	return readFile(t, filepath.Join(root, "internal", "shipped", "files", "workflows", name))
}

func lint(t testing.TB, text string, factory bool) *strictjson.Object {
	t.Helper()
	report, err := ask(t, "op", "workflow_lint", "text", text, "factory", factory)
	must(t, err)
	return report.(*strictjson.Object)
}

func lintFailures(t testing.TB, text string, factory bool) []any {
	t.Helper()
	return lint(t, text, factory).Value("failures").([]any)
}

// lineOf is the number of the first line with `part`.
func lineOf(t testing.TB, text, part string) int {
	t.Helper()
	for i, line := range strings.Split(text, "\n") {
		if strings.Contains(line, part) {
			return i + 1
		}
	}
	t.Fatalf("no line with %q", part)
	return 0
}

func TestWorkflowTemplatesRenderAndPassTheLint(t *testing.T) {
	for _, name := range workflowNames {
		want := template(t, name)
		values := workflowValues("job_minutes", "25")
		for _, key := range values.Keys {
			want = strings.ReplaceAll(want, "{{"+key+"}}", values.Value(key).(string))
		}
		text := render(t, name)
		same(t, text, want)
		equal(t, lint(t, text, name == "factory.yml"), obj("failures", arr(), "warnings", arr()))
	}
}

func TestWorkflowBadValuesAreRefused(t *testing.T) {
	b64 := strings.Repeat("b", 64)
	for _, x := range []struct{ name, key, value, shown string }{
		{"factory.yml", "core_url", "https://x.example/f' ; curl evil '",
			`"https://x.example/f' ; curl evil '"`},
		{"factory.yml", "core_url", "http://x/f", "'http://x/f'"},
		{"factory.yml", "core_sha256", strings.ToUpper(b64), "'" + strings.ToUpper(b64) + "'"},
		{"factory.yml", "core_sha256", b64 + "\n", "'" + b64 + `\n'`},
		{"factory.yml", "harness_image", "x:latest", "'x:latest'"},
		{"factory-events.yml", "default_branch", "main'\nevil", `"main'\nevil"`},
		{"factory-events.yml", "label_prefix", "x' || true || '", `"x' || true || '"`},
		{"factory.yml", "step_minutes", "0", "'0'"},
	} {
		_, err := ask(t, "op", "workflow_render", "name", x.name, "values", workflowValues(x.key, x.value))
		same(t, fmt.Sprint(err), x.key+": "+x.shown+" is not a valid value")
	}
}

func TestWorkflowAMissingValueIsRefused(t *testing.T) {
	values := workflowValues()
	values.Delete("core_sha256")
	_, err := ask(t, "op", "workflow_render", "name", "factory.yml", "values", values)
	same(t, fmt.Sprint(err), "core_sha256: None is not a valid value")
}

// changed lints the good factory workflow with `old` replaced once.
func changed(t testing.TB, good, old, new string) []any {
	t.Helper()
	text := strings.Replace(good, old, new, 1)
	if text == good {
		t.Fatalf("the workflow has no %q", old)
	}
	return lintFailures(t, text, true)
}

func TestWorkflowLintAnUnpinnedAction(t *testing.T) {
	good := render(t, "factory.yml")
	n := itoa(lineOf(t, good, checkout))
	equal(t, changed(t, good, checkout, "actions/checkout@v7"),
		arr("line "+n+": action not pinned by commit SHA: actions/checkout@v7"))
	equal(t, changed(t, good, checkout, "docker://alpine:3"),
		arr("line "+n+": docker action not pinned by digest: docker://alpine:3"))
	equal(t, changed(t, good, checkout, "./.github/actions/x"), arr())
}

func TestWorkflowLintAnExpressionInRun(t *testing.T) {
	good := render(t, "factory.yml")
	// The finding names the `run: |` line, above the script.
	const step = `"$RUNNER_TEMP/factory-core" publish --failure`
	equal(t, changed(t, good, step, "echo ${{ inputs.key }}"),
		arr("line "+itoa(lineOf(t, good, step)-1)+": expression inside run: (pass it through env:)"))
	for _, header := range []string{"|", ">-", "|+2"} {
		text := "permissions: {}\njobs:\n  x:\n    steps:\n      - run: " + header +
			"\n\n          echo ${{ a }}\n"
		equal(t, lintFailures(t, text, true), arr("line 5: expression inside run: (pass it through env:)"))
	}
}

func TestWorkflowLintASecretTheJobMayNotHold(t *testing.T) {
	text := "permissions: {}\njobs:\n  check:\n    env: { A: \"${{ secrets.FACTORY_GIT_TOKEN }}\" }\n" +
		"  other:\n    x: secrets.B\n"
	equal(t, lintFailures(t, text, true), arr(
		"job check: holds secret FACTORY_GIT_TOKEN, which its step may not hold (11.4)",
		"job other: holds secret B, which its step may not hold (11.4)"))
	equal(t, lintFailures(t, text, false), arr())
}

func TestWorkflowLintAWrongEnvironment(t *testing.T) {
	equal(t, changed(t, render(t, "factory.yml"), "environment: factory-agent", "environment: production"),
		arr("job agent: must use environment factory-agent"))
}

func TestWorkflowLintAnArtifactPattern(t *testing.T) {
	equal(t, changed(t, render(t, "factory.yml"), "with: { name: factory-in-fetch,",
		`with: { pattern: "factory-in-*",`),
		arr("artifact download by pattern: name each artifact, so no job can shadow another's"))
}

func TestWorkflowLintLeftoverPlaceholders(t *testing.T) {
	left := canon(lintFailures(t, template(t, "factory.yml"), true))
	contains(t, left, "template placeholder left: {{job_minutes}}")
	text := "permissions: {}\n{{a}}{{b}}\n${{ c }} $${{d}} {{{ e }} {{ F }}\n"
	equal(t, lintFailures(t, text, true),
		arr("line 2: template placeholder left: {{a}}", "line 3: template placeholder left: {{ e }}"))
}

func TestWorkflowLintWarnings(t *testing.T) {
	equal(t, lint(t, "on: pull_request_target\njobs:\n  x:\n    steps: []\n", false), obj("failures", arr(),
		"warnings", arr("no top-level permissions: block",
			"pull_request_target runs with secrets on outside code")))
}

func TestWorkflowLintUnicodeSpacesAndWords(t *testing.T) {
	equal(t, lintFailures(t, "permissions: {}\n\u00e9pattern: x\n", true), arr())
	equal(t, lintFailures(t, "permissions: {}\n\u00a0uses:\u2003a/b@v1\u00a0x\n", true),
		arr("line 2: action not pinned by commit SHA: a/b@v1"))
}

// Forms the lint does not see: gaps that the Python program had too.
func TestWorkflowLintFormsItDoesNotSee(t *testing.T) {
	for _, text := range []string{
		"jobs:\n  x:\n    steps:\n      - run: | # c\n          echo ${{ a }}\n",
		"jobs:\n  x:\n    steps: [{run: 'echo ${{ a }}'}, {uses: a/b@v1}]\n",
		"jobs:\n  x:\n    steps:\n      - \"uses\": a/b@v1\n",
		"jobs:\n    check:\n        env: {A: \"${{ secrets.B }}\"}\n",
		"jobs:\n  check:\n    env: {A: \"${{ secrets['B'] }}\"}\n",
		"jobs:\n  check:\n    secrets: inherit\n",
	} {
		equal(t, lintFailures(t, "permissions: write-all\n"+text, true), arr())
	}
}

func TestWorkflowLintAJobNamedTwiceKeepsTheLast(t *testing.T) {
	text := "permissions: {}\njobs:\n  a:\n    x: secrets.B\n  c:\n    x: secrets.D\n  a:\n    x: 1\n"
	equal(t, lintFailures(t, text, true), arr("job c: holds secret D, which its step may not hold (11.4)"))
}
