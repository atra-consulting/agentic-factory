package workflow

import (
	"slices"
	"strings"
	"testing"

	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/shipped"
)

func good() map[string]any {
	digest := "@sha256:" + strings.Repeat("a", 64)
	return map[string]any{
		"core_url":      "https://github.com/example-org/factory/releases/download/v0.1.0/factory.pyz",
		"core_sha256":   strings.Repeat("b", 64),
		"harness_image": "ghcr.io/example-org/factory-harness:1" + digest, "proxy_image": "python:3.12-slim" + digest,
		"test_image": "ghcr.io/example-org/app-test" + digest, "default_branch": "main", "label_prefix": "factory:",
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
	for _, name := range []string{"factory.yml", "factory-events.yml"} {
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
		{"factory.yml", "core_url", "https://x.example/f.pyz' ; curl evil '"}, {"factory.yml", "core_url", "http://x/f"},
		{"factory.yml", "core_sha256", strings.Repeat("B", 64)}, {"factory.yml", "harness_image", "x:latest"},
		{"factory-events.yml", "default_branch", "main'\nevil"},
		{"factory-events.yml", "label_prefix", "x' || true || '"}, {"factory.yml", "step_minutes", "0"},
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
		{`run: python3 -I "$RUNNER_TEMP/factory.pyz" publish --failure`, "run: echo ${{ inputs.key }}",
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
